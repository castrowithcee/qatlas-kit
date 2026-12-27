package vault

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"weak"
)

// journal is what an open Checkpoint of a value with Files.Lock knows of this value's writes since, so its
// restore takes back those writes alone.
type journal struct {
	// saved holds the files the checkpoint recorded by path; a missing path did not exist.
	saved map[string][]byte
	// writes are this value's writes of the document file, oldest first.
	writes []docWrite
	// clean stays set while every write found the document file as the checkpoint or the previous write
	// left it, so nobody else wrote it in between.
	clean bool
	// switched is set by a Create, CreateUnencrypted, Encrypt, Decrypt, ChangePassphrase or ResetPassphrase of
	// this value.
	switched bool
	// left is the vault as the checkpoint or this value's last switch left it. foreign is set once a switch of
	// this value found another one, or could not tell which one it left.
	left    vaultMark
	foreign bool
	// exempt is set by a write of this value exempt from checkpoints, which counts as another writer's.
	exempt bool
	// consumed are the pending files this value removed, to be put back.
	consumed []savedFile
	// queued are the paths of the pending entries this value added.
	queued []string
	// paused while its own restore writes; ended once that restore took effect.
	paused, ended bool
}

// docWrite is one write of a document file: the file as the write found it and as it left it.
type docWrite struct {
	found, wrote savedFile
}

func sameFile(a, b savedFile) bool { return a.exists == b.exists && bytes.Equal(a.data, b.data) }

// liveJournals returns the open checkpoints and drops those that ended or whose restore nobody holds any
// more, so a checkpoint that is never restored stops recording once the application lets it go. The caller
// holds the mutex.
func (v *Vault) liveJournals() []*journal {
	var live []*journal
	v.journals = slices.DeleteFunc(v.journals, func(p weak.Pointer[journal]) bool {
		j := p.Value()
		if j == nil || j.ended {
			return true
		}
		if !j.paused {
			live = append(live, j)
		}
		return false
	})
	return live
}

func (v *Vault) openJournal(saved map[string][]byte) *journal {
	left := vaultMark{recipient: string(saved[v.recipientPath()])}
	if data, ok := saved[v.plainPath()]; ok {
		left.plain = sha256.Sum256(data)
	}
	j := &journal{saved: saved, clean: true, left: left}
	v.journals = append(v.journals, weak.Make(j))
	return j
}

// putDocument writes f, a document file, back or removes it when it did not exist, and records the write in
// every open checkpoint. An exempt write is recorded as another writer's: it ends a clean checkpoint and is
// not taken back. The caller holds the mutex and, with Files.Lock, the write lock.
func (v *Vault) putDocument(f savedFile, exempt bool) error {
	live := v.liveJournals()
	var found savedFile
	if len(live) > 0 && !exempt {
		var err error
		if found, err = v.saveFile(f.path); err != nil {
			return err
		}
	}
	var err error
	if f.exists {
		err = v.write(f.path, f.data)
	} else {
		err = v.removeAll(f.path)
	}
	if err != nil {
		return err
	}
	if exempt {
		for _, j := range live {
			j.clean, j.exempt = false, true
		}
		return nil
	}
	wrote := savedFile{path: f.path, data: slices.Clone(f.data), exists: f.exists}
	for _, j := range live {
		prev := savedFile{path: f.path}
		if n := len(j.writes); n > 0 {
			prev = j.writes[n-1].wrote
		} else if data, ok := j.saved[f.path]; ok {
			prev = savedFile{path: f.path, data: data, exists: true}
		}
		if prev.path != f.path || !sameFile(prev, found) {
			j.clean = false
		}
		j.writes = append(j.writes, docWrite{found: found, wrote: wrote})
		if f.path == v.plainPath() {
			if j.left.plain != plainMark(found) {
				j.foreign = true
			}
			j.left.plain = plainMark(wrote)
		}
	}
	return nil
}

// removeEntry removes the pending file path with remove and records it in every open checkpoint, so its
// restore can put the entry back; an exempt removal is not recorded, since the write that merged the entry
// stays. The caller holds the mutex.
func (v *Vault) removeEntry(remove func(string) error, path string, exempt bool) error {
	var live []*journal
	if !exempt {
		live = v.liveJournals()
	}
	var data []byte
	if len(live) > 0 {
		var err error
		if data, err = v.readFile(path); err != nil && !isNotExist(err) {
			return err
		}
	}
	if err := v.retry(func() error { return remove(path) }); err != nil {
		return err
	}
	if data != nil {
		for _, j := range live {
			j.consumed = append(j.consumed, savedFile{path: path, data: data, exists: true})
		}
	}
	return nil
}

// putBackEntries writes removed pending files back. It goes on after a failure. The caller holds the mutex.
func (v *Vault) putBackEntries(files []savedFile) error {
	var failed []error
	for _, f := range files {
		if err := v.write(f.path, f.data); err != nil {
			failed = append(failed, err)
			continue
		}
		for _, j := range v.liveJournals() {
			j.consumed = slices.DeleteFunc(j.consumed, func(c savedFile) bool { return c.path == f.path })
		}
	}
	return errors.Join(failed...)
}

func (v *Vault) noteQueued(path string) {
	for _, j := range v.liveJournals() {
		j.queued = append(j.queued, path)
	}
}

// noteSwitch marks a write that creates the vault, switches its mode or rewraps its key: a restore then puts
// every recorded file back. The returned function runs once the files are written and records which vault they
// are now. The caller holds the mutex and, with Files.Lock, the write lock.
func (v *Vault) noteSwitch() (done func()) {
	live := v.liveJournals()
	for _, j := range live {
		j.switched = true
		if other, err := v.isForeign(j.left); err != nil || other {
			j.foreign = true
		}
	}
	return func() { v.markLeft(live...) }
}

// vaultMark tells one vault from another without its key. Every new key replaces the recipient file. An
// unencrypted vault has no key, so only its content tells it apart, and any write of another writer counts.
type vaultMark struct {
	recipient string
	plain     [sha256.Size]byte // zero without a plain document
}

func plainMark(f savedFile) (mark [sha256.Size]byte) {
	if f.exists {
		mark = sha256.Sum256(f.data)
	}
	return mark
}

func (v *Vault) vaultMark() (m vaultMark, err error) {
	if v.opts.Files.Plain != "" {
		plain, err := v.saveFile(v.plainPath())
		if err != nil {
			return m, err
		}
		m.plain = plainMark(plain)
		clear(plain.data)
	}
	recipient, err := v.readFile(v.recipientPath())
	if err != nil && !isNotExist(err) {
		return m, fmt.Errorf("cannot read %s: %w", v.recipientPath(), err)
	}
	m.recipient = string(recipient)
	return m, nil
}

// isForeign reports whether the files on disk are a vault other than the one left. What another writer left
// without a key file and a plain document is no vault, so nothing of it can be lost.
func (v *Vault) isForeign(left vaultMark) (bool, error) {
	now, err := v.vaultMark()
	if err != nil || now == left {
		return false, err
	}
	if now.plain != (vaultMark{}).plain {
		return true, nil
	}
	return v.fileExists(v.keyPath())
}

func (v *Vault) markLeft(journals ...*journal) {
	left, err := v.vaultMark()
	for _, j := range journals {
		if err != nil {
			j.foreign = true
		}
		j.left = left
	}
}
