package preview

import (
	"crypto/subtle"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/internal/loopback"
)

const (
	keyParam     = "preview-key"
	cookiePrefix = "preview-" // followed by the port of the Host header

	safePolicy = "default-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'none'; " +
		"connect-src 'self'; form-action 'none'; frame-ancestors 'self'; base-uri 'self'"
	normalPolicy = "frame-ancestors 'self'"
)

// An 8.3 short name such as ENV~1 or GIT~1.LOC, under which Windows also opens .env or .git.
var shortName = regexp.MustCompile(`^[^.]{0,7}~[0-9]+(\.[^.]{0,3})?$`)

// servable reports whether the decoded path p may name something the server shows. It rejects instead of
// cleaning, since a browser resolves "." and ".." before it sends a request.
func servable(p string) bool {
	rest, ok := strings.CutPrefix(p, "/")
	if !ok {
		return false
	}
	if rest == "" {
		return true
	}
	for part := range strings.SplitSeq(strings.TrimSuffix(rest, "/"), "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".") ||
			strings.HasSuffix(part, " ") || strings.ContainsAny(part, `:\`) ||
			strings.ContainsFunc(part, unicode.IsControl) || shortName.MatchString(part) {
			return false
		}
	}
	return true
}

func (s *Server) serve(rw http.ResponseWriter, r *http.Request) {
	w := &writer{ResponseWriter: rw, control: http.NewResponseController(rw)}
	h := w.Header()
	policy := normalPolicy
	if s.view == Safe {
		policy = safePolicy
		h.Set("X-DNS-Prefetch-Control", "off")
	}
	h.Set("Content-Security-Policy", policy)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")

	port, ok := hostPort(r.Host)
	// The one path with a dot that is open, and only in this spelling.
	events := s.reload && r.URL.EscapedPath() == eventsPath
	switch {
	case !loopback.Host(r.Host) || !ok:
		refuse(w, http.StatusBadRequest)
		return
	case r.Method != http.MethodGet && r.Method != http.MethodHead:
		h.Set("Allow", "GET, HEAD")
		refuse(w, http.StatusMethodNotAllowed)
		return
	// A service worker would stay active on a fixed port and act in later pages.
	case r.Header.Values("Service-Worker") != nil:
		refuse(w, http.StatusForbidden)
		return
	case !events && (!servable(r.URL.Path) || strings.Contains(strings.ToLower(r.URL.EscapedPath()), "%2f")):
		refuse(w, http.StatusNotFound)
		return
	}

	name := cookiePrefix + port
	if query := r.URL.Query(); query.Has(keyParam) {
		s.enter(w, r, name, query.Get(keyParam))
		return
	}
	for _, c := range r.CookiesNamed(name) {
		if subtle.ConstantTimeCompare([]byte(c.Value), []byte(s.cookie)) == 1 {
			if events {
				s.events(w, r)
			} else {
				s.file(w, r)
			}
			return
		}
	}
	refuse(w, http.StatusForbidden)
}

// enter trades a one-time key for the cookie and sends the browser to the address without the key. HEAD
// neither uses the key up nor gets the cookie.
func (s *Server) enter(w http.ResponseWriter, r *http.Request, cookie, key string) {
	get := r.Method == http.MethodGet
	s.mu.Lock()
	valid := s.keys.check(key, get)
	s.mu.Unlock()
	if !valid {
		refuse(w, http.StatusForbidden)
		return
	}
	if get {
		http.SetCookie(w, &http.Cookie{Name: cookie, Value: s.cookie, Path: "/", HttpOnly: true,
			SameSite: http.SameSiteStrictMode})
	}
	redirect(w, r.URL.Path)
}

// redirect sends a servable path, which cannot start with "//" or hold a backslash, so it stays on this
// server.
func redirect(w http.ResponseWriter, p string) {
	w.Header().Set("Location", (&url.URL{Path: p}).EscapedPath())
	w.WriteHeader(http.StatusSeeOther)
}

func hostPort(host string) (string, bool) {
	_, port, err := net.SplitHostPort(host)
	if err != nil {
		return "80", true
	}
	_, err = strconv.ParseUint(port, 10, 16)
	return port, err == nil
}

func refuse(w http.ResponseWriter, status int) {
	http.Error(w, http.StatusText(status), status)
}

// writer renews the write deadline with every write and keeps no-store on the error answers of
// http.ServeContent, which removes it.
type writer struct {
	http.ResponseWriter
	control *http.ResponseController
}

func (w *writer) WriteHeader(status int) {
	w.Header().Set("Cache-Control", "no-store")
	w.ResponseWriter.WriteHeader(status)
}

func (w *writer) Write(p []byte) (int, error) {
	_ = w.control.SetWriteDeadline(time.Now().Add(writeTimeout))
	return w.ResponseWriter.Write(p)
}
