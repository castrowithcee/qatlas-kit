package preview

import (
	"context"
	"io/fs"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	eventsPath   = "/.preview/events"
	pollInterval = time.Second
	maxStreams   = 32
	maxWatched   = 256 // files of one stream
)

// BatchStatFS is a file system that reports several files at once, which saves a round trip per file for a
// remote source. The server uses it, if Options.Files has it, to watch for changes instead of fs.Stat.
type BatchStatFS interface {
	fs.FS
	// StatBatch returns one entry per name, in the order of names, nil for a file it cannot report. Size and
	// modification time of an entry must equal those of fs.Stat, or a page reloads again and again. An error
	// reloads nothing. ctx ends with the server.
	StatBatch(ctx context.Context, names []string) ([]fs.FileInfo, error)
}

type stamp struct{ size, modified int64 }

func stampOf(info fs.FileInfo) stamp { return stamp{info.Size(), info.ModTime().UnixNano()} }

// timing is the Server-Timing value of a delivered file. The script of a page reads it and names it in its
// event stream, so a change is measured against what the browser got, also after a reconnect.
func timing(name string, info fs.FileInfo) string {
	s := stampOf(info)
	return `preview;desc="` + url.QueryEscape(name) + "/" + strconv.FormatInt(s.size, 10) + "_" +
		strconv.FormatInt(s.modified, 10) + `"`
}

// parseWatched reads the descriptions of timing and refuses any name the server would not serve.
func parseWatched(values []string) (map[string]stamp, bool) {
	if len(values) == 0 || len(values) > maxWatched {
		return nil, false
	}
	files := make(map[string]stamp, len(values))
	for _, v := range values {
		escaped, rest, _ := strings.Cut(v, "/")
		size, modified, _ := strings.Cut(rest, "_")
		name, err1 := url.QueryUnescape(escaped)
		s, err2 := strconv.ParseInt(size, 10, 64)
		m, err3 := strconv.ParseInt(modified, 10, 64)
		if err1 != nil || err2 != nil || err3 != nil || !fs.ValidPath(name) || !servable("/"+name) {
			return nil, false
		}
		files[name] = stamp{s, m}
	}
	return files, true
}

// page is one open event stream.
type page struct {
	files   map[string]stamp
	changed chan struct{} // closed once
}

// events holds the stream of one page open until one of its files differs from what the page got.
func (s *Server) events(w *writer, r *http.Request) {
	files, ok := parseWatched(r.URL.Query()["f"])
	if !ok {
		refuse(w, http.StatusBadRequest)
		return
	}
	p := &page{files: files, changed: make(chan struct{})}
	if !s.watch(p) {
		refuse(w, http.StatusServiceUnavailable)
		return
	}
	defer s.unwatch(p)

	// The timeouts of the server would cut the stream; only a write and its flush have a deadline.
	_ = w.control.SetReadDeadline(time.Time{})
	send := func(data string) bool {
		if _, err := w.Write([]byte(data)); err != nil {
			return false
		}
		if err := w.control.Flush(); err != nil {
			return false
		}
		return w.control.SetWriteDeadline(time.Time{}) == nil
	}
	w.Header().Set("Content-Type", "text/event-stream")
	if !send(": watching\n\n") {
		return
	}
	select {
	case <-r.Context().Done():
	case <-s.ctx.Done():
	case <-p.changed:
		send("data: reload\n\n")
	}
}

// watch adds p and starts the polling if none runs.
func (s *Server) watch(p *page) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.pages) >= maxStreams {
		return false
	}
	s.pages[p] = struct{}{}
	if !s.polling {
		s.polling = true
		go s.poll()
	}
	return true
}

func (s *Server) unwatch(p *page) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.pages, p)
}

// poll asks the source about the files of the open pages, one query after the other, until no page is left.
// Nothing waits for it, so a source that hangs holds up neither requests nor the end of the server.
func (s *Server) poll() {
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-s.after(pollInterval):
		}
		s.mu.Lock()
		if len(s.pages) == 0 {
			s.polling = false
			s.mu.Unlock()
			return
		}
		seen := map[string]bool{}
		var names []string
		for p := range s.pages {
			for name := range p.files {
				if !seen[name] {
					seen[name] = true
					names = append(names, name)
				}
			}
		}
		s.mu.Unlock()
		s.compare(s.stat(names))
	}
}

// stat returns the state of the files that can be read now.
func (s *Server) stat(names []string) map[string]stamp {
	found := make(map[string]stamp, len(names))
	add := func(name string, info fs.FileInfo) {
		// A missing file, as during a save by rename, counts as unchanged until it is back.
		if info != nil && info.Mode().IsRegular() {
			found[name] = stampOf(info)
		}
	}
	if batch, ok := s.files.(BatchStatFS); ok {
		infos, err := batch.StatBatch(s.ctx, names)
		if err == nil && len(infos) == len(names) {
			for i, name := range names {
				add(name, infos[i])
			}
		}
		return found
	}
	for _, name := range names {
		if s.ctx.Err() != nil {
			break
		}
		if info, err := fs.Stat(s.files, name); err == nil {
			add(name, info)
		}
	}
	return found
}

func (s *Server) compare(found map[string]stamp) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for p := range s.pages {
		for name, got := range p.files {
			if now, ok := found[name]; ok && now != got {
				close(p.changed)
				delete(s.pages, p)
				break
			}
		}
	}
}
