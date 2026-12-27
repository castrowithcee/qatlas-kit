package preview

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/internal/loopback"
)

var (
	// ErrPortInUse reports that the port named in Options is taken.
	ErrPortInUse = errors.New("preview: port is in use")
	// ErrPath reports a name that the server never serves.
	ErrPath = errors.New("preview: path is not served")
)

// View selects what a page may do in the browser.
type View int

const (
	// Safe shows a page with the styles, pictures and fonts of the folder, without its scripts, without
	// requests to other addresses and without forms.
	Safe View = iota
	// Normal lets a page run its scripts and reach the Internet.
	Normal
)

// Options configure a Server.
type Options struct {
	// Files is the folder to show; its root is all the browser can see. It is required.
	Files fs.FS
	// View is the same for every file of the server.
	View View
	// Port is the loopback port; 0 picks a free one.
	Port int
	// NoReload keeps an open page as it is when its files change.
	NoReload bool
}

const (
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 60 * time.Second // per write, so a large file takes as long as it needs
	idleTimeout       = 120 * time.Second
	shutdownTimeout   = 2 * time.Second
	maxHeaderBytes    = 32 << 10 // browsers send the cookies of every program on localhost
)

// Server shows the files of one folder on loopback. Listen creates it and Serve runs it.
type Server struct {
	files     fs.FS
	view      View
	port      int
	listeners []net.Listener
	server    *http.Server
	cookie    string
	reload    bool

	// ctx ends with the server; it ends the event streams and the polling.
	ctx   context.Context
	stop  context.CancelFunc
	after func(time.Duration) <-chan time.Time // replaced in tests

	mu      sync.Mutex
	keys    keys
	pages   map[*page]struct{}
	polling bool
}

// Listen checks opts and binds 127.0.0.1 and ::1. Nothing is served until Serve runs; Close frees the port.
func Listen(opts Options) (*Server, error) {
	if opts.Files == nil {
		return nil, errors.New("preview: no files")
	}
	if opts.View != Safe && opts.View != Normal {
		return nil, fmt.Errorf("preview: unknown view %d", opts.View)
	}
	if opts.Port < 0 || opts.Port > 65535 {
		return nil, fmt.Errorf("preview: port %d out of range", opts.Port)
	}
	listeners, err := loopback.Listen(opts.Port)
	if err != nil {
		if opts.Port != 0 && addrInUse(err) {
			return nil, fmt.Errorf("%w: %d: %w", ErrPortInUse, opts.Port, err)
		}
		return nil, fmt.Errorf("preview: listen: %w", err)
	}
	s := &Server{
		files:     opts.Files,
		view:      opts.View,
		port:      listeners[0].Addr().(*net.TCPAddr).Port,
		listeners: listeners,
		cookie:    newSecret(),
		reload:    !opts.NoReload,
		after:     time.After,
		pages:     map[*page]struct{}{},
	}
	s.ctx, s.stop = context.WithCancel(context.Background())
	s.server = &http.Server{
		Handler:           http.HandlerFunc(s.serve),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		// "OPTIONS *" would otherwise be answered without the checks.
		DisableGeneralOptionsHandler: true,
		// The default logger writes to stderr, into the terminal of the application.
		ErrorLog: log.New(io.Discard, "", 0),
	}
	return s, nil
}

// Serve answers requests until ctx ends or Close is called, and frees the port before it returns. It
// returns nil after either.
func (s *Server) Serve(ctx context.Context) error {
	errs := make(chan error, len(s.listeners))
	var wg sync.WaitGroup
	for _, l := range s.listeners {
		wg.Go(func() { errs <- s.server.Serve(l) })
	}
	var err error
	select {
	case <-ctx.Done():
		s.stop() // Shutdown would wait for the event streams
		shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		_ = s.server.Shutdown(shutdown) // Close below ends what is still running
	case err = <-errs:
	}
	s.Close()
	wg.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Close ends the server at once, with or without a running Serve, and frees the port.
func (s *Server) Close() error {
	s.stop()
	err := s.server.Close()
	// http.Server knows only the listeners Serve has already taken.
	for _, l := range s.listeners {
		_ = l.Close()
	}
	return err
}

// URL returns the address that shows the file or folder name, a slash-separated path below the root as in
// io/fs, "." for the root. The address works once; call URL again for another. Only the 64 newest unused
// addresses stay valid. A name the server never serves is refused with ErrPath.
func (s *Server) URL(name string) (string, error) {
	p := "/"
	if name != "." {
		p += name
		if !fs.ValidPath(name) || !servable(p) {
			return "", fmt.Errorf("%w: %q", ErrPath, name)
		}
	}
	key := newSecret()
	s.mu.Lock()
	s.keys.add(key)
	s.mu.Unlock()
	u := url.URL{Scheme: "http", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(s.port)), Path: p,
		RawQuery: keyParam + "=" + key}
	return u.String(), nil
}

// LocalForward returns the line for ~/.ssh/config that brings the server to the same port on the machine
// of the browser.
func (s *Server) LocalForward() string {
	return fmt.Sprintf("LocalForward %d 127.0.0.1:%d", s.port, s.port)
}
