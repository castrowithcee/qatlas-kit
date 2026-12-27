package preview

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// contentTypes holds the types by extension; any other file is a download the browser never interprets.
var contentTypes = map[string]string{
	".html": "text/html", ".htm": "text/html", ".css": "text/css", ".js": "text/javascript",
	".mjs": "text/javascript", ".txt": "text/plain", ".md": "text/plain", ".csv": "text/plain",
	".json": "application/json", ".map": "application/json", ".webmanifest": "application/manifest+json",
	".wasm": "application/wasm", ".pdf": "application/pdf",
	".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".gif": "image/gif", ".webp": "image/webp", ".avif": "image/avif", ".bmp": "image/bmp",
	".ico":  "image/x-icon",
	".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf", ".otf": "font/otf",
	".mp4": "video/mp4", ".webm": "video/webm", ".mp3": "audio/mpeg", ".ogg": "audio/ogg",
	".wav": "audio/wav",
}

// file answers an admitted request for a servable path from the current state of the folder.
func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	name, slash := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if name == "" {
		name, slash = ".", true
	}
	// Stat first: opening a named pipe would block.
	info, err := fs.Stat(s.files, name)
	if err == nil && info.IsDir() {
		if !slash {
			// Relative links of the index page need the slash.
			redirect(w, r.URL.Path+"/")
			return
		}
		name, slash = path.Join(name, "index.html"), false
		info, err = fs.Stat(s.files, name)
	}
	if err != nil || slash || !info.Mode().IsRegular() {
		refuse(w, http.StatusNotFound)
		return
	}
	ctype, ok := contentTypes[strings.ToLower(path.Ext(name))]
	if !ok {
		ctype = "application/octet-stream"
	}
	// A navigation of the whole window gets the page around the file; a frame, a picture or a client
	// without the header gets the file itself. HTML with scripts reloads itself.
	if s.reload && r.Header.Get("Sec-Fetch-Dest") == "document" && (strings.HasPrefix(ctype, "image/") ||
		ctype == "application/pdf" || (ctype == "text/html" && s.view == Safe)) {
		s.shell(w, r, path.Base(name))
		return
	}
	f, err := s.files.Open(name)
	if err != nil {
		refuse(w, http.StatusNotFound)
		return
	}
	defer f.Close()

	var content io.Reader = f
	size := info.Size()
	if strings.HasPrefix(ctype, "text/") {
		// shortcut: a text file is held in memory to check its encoding; scan in pieces if huge ones matter.
		data, err := io.ReadAll(f)
		if err != nil {
			refuse(w, http.StatusInternalServerError)
			return
		}
		// Without a charset the declaration in the file counts.
		if utf8.Valid(data) {
			ctype += "; charset=utf-8"
		}
		if s.reload && s.view == Normal && strings.HasPrefix(ctype, "text/html") {
			data = withScript(data)
		}
		content, size = bytes.NewReader(data), int64(len(data))
	}
	h := w.Header()
	h.Set("Content-Type", ctype)
	if s.reload {
		h.Set("Server-Timing", timing(name, info))
	}
	// The sandbox stops what the other directives cannot, such as a meta refresh to another address. Only
	// documents get it, since it also disables the PDF viewer of a browser.
	if s.view == Safe && (strings.HasPrefix(ctype, "text/html") || ctype == "image/svg+xml") {
		h.Set("Content-Security-Policy", safePolicy+"; sandbox allow-same-origin")
	}
	if seeker, ok := content.(io.ReadSeeker); ok {
		http.ServeContent(w, r, "", time.Time{}, seeker)
		return
	}
	h.Set("Content-Length", strconv.FormatInt(size, 10))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = io.CopyN(w, content, size)
	}
}
