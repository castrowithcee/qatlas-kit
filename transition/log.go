package transition

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-kit/filelock"
)

// logFormat is the format number this program writes and the newest it reads.
const logFormat = 1

type logFile struct {
	Format      int        `json:"format"`
	Transitions []logEntry `json:"transitions"`
}

type logEntry struct {
	ID      string    `json:"id"`
	At      time.Time `json:"at"`
	Version string    `json:"version"`
}

func decodeLog(path string, data []byte) ([]logEntry, error) {
	damaged := func(detail string) error { return fmt.Errorf("%w: %s: %s", ErrLogDamaged, path, detail) }
	var head struct {
		Format *int `json:"format"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, damaged(err.Error())
	}
	switch {
	case head.Format == nil:
		return nil, damaged("no format number")
	case *head.Format > logFormat:
		return nil, fmt.Errorf("%w: %s has format %d, this program knows up to %d",
			ErrLogNewer, path, *head.Format, logFormat)
	case *head.Format != logFormat:
		return nil, damaged(fmt.Sprintf("unknown format %d", *head.Format))
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var f logFile
	if err := dec.Decode(&f); err != nil {
		return nil, damaged(err.Error())
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return nil, damaged("data after the log")
	}
	seen := make(map[string]bool, len(f.Transitions))
	for _, e := range f.Transitions {
		if err := checkID(e.ID); err != nil {
			return nil, damaged(err.Error())
		}
		if seen[e.ID] {
			return nil, damaged(fmt.Sprintf("transition %s is recorded twice", e.ID))
		}
		seen[e.ID] = true
		if e.At.IsZero() || e.At.Location() != time.UTC || e.Version == "" {
			return nil, damaged(fmt.Sprintf("transition %s lacks a UTC time or a version", e.ID))
		}
	}
	return f.Transitions, nil
}

func encodeLog(entries []logEntry) ([]byte, error) {
	if entries == nil {
		entries = []logEntry{}
	}
	data, err := json.MarshalIndent(logFile{Format: logFormat, Transitions: entries}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// session is one run's hold on the log: the lock is held from openSession until close, and the log is read
// under it.
type session struct {
	host    Host
	layout  layout
	version string
	lock    *os.File
	// entries is the log as read, in file order, including IDs the register does not know.
	entries []logEntry
	// before is the log file as read, nil when there was none.
	before []byte
}

// openSession checks list and o, creates the log directory, takes the lock and reads the log. A second
// session for the same log waits until the first is closed.
func openSession(list []Transition, o Options) (*session, error) {
	l, err := check(list, o)
	if err != nil {
		return nil, err
	}
	ops := o.ops
	if ops == nil {
		ops = osOps{}
	}
	if err := ops.mkdirAll(filepath.Dir(l.log), dirMode, true); err != nil {
		return nil, fmt.Errorf("create log directory: %w", err)
	}
	lock, err := openLockFile(l.lock)
	if err != nil {
		return nil, fmt.Errorf("open lock file: %w", err)
	}
	if err := filelock.Lock(lock); err != nil {
		_ = lock.Close()
		return nil, fmt.Errorf("lock %s: %w", l.lock, err)
	}
	s := &session{host: Host{root: o.Root, report: o.Report, ops: ops}, layout: l, version: o.Version, lock: lock}
	data, err := ops.readFile(l.log)
	if err == nil {
		s.entries, err = decodeLog(l.log, data)
		s.before = data
	} else if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if err != nil {
		_ = s.close()
		return nil, err
	}
	return s, nil
}

// recorded reports whether the log names id.
func (s *session) recorded(id string) bool {
	for _, e := range s.entries {
		if e.ID == id {
			return true
		}
	}
	return false
}

// save writes entries as the log and makes them the session's entries.
func (s *session) save(entries []logEntry) error {
	data, err := encodeLog(entries)
	if err != nil {
		return err
	}
	if err := s.host.files().writeFile(s.layout.log, data, fileMode, true); err != nil {
		return fmt.Errorf("write log: %w", err)
	}
	s.entries = entries
	return nil
}

// close releases the lock. The lock file stays.
func (s *session) close() error {
	err := filelock.Unlock(s.lock)
	if closeErr := s.lock.Close(); err == nil {
		err = closeErr
	}
	return err
}
