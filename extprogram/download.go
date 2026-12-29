package extprogram

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

// stallTimeout is how long a download may bring no data; a variable for tests.
var stallTimeout = 30 * time.Second

// fetch downloads the archive into file and compares its checksum.
func fetch(ctx context.Context, s Source, file *os.File, opts Options) error {
	size, err := download(ctx, s, file, opts)
	if err != nil {
		return err
	}
	// The sum is that of the file that gets unpacked, not only of what arrived.
	sum := sha256.New()
	if _, err := io.Copy(sum, io.NewSectionReader(file, 0, size)); err != nil {
		return fmt.Errorf("%w: %w", ErrStorage, err)
	}
	if !strings.EqualFold(hex.EncodeToString(sum.Sum(nil)), s.SHA256) {
		return fmt.Errorf("%w: the archive has another SHA-256", ErrChecksum)
	}
	return nil
}

func download(ctx context.Context, s Source, file io.Writer, opts Options) (int64, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var stalled atomic.Bool
	timeout := stallTimeout
	timer := time.AfterFunc(timeout, func() {
		stalled.Store(true)
		cancel()
	})
	defer timer.Stop()
	failed := func(err error) error {
		if stalled.Load() {
			return fmt.Errorf("%w: no data received for %s", ErrNetwork, timeout)
		}
		// The address of a redirect may hold a token, so it stays out of the message.
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return fmt.Errorf("%w: %w", ErrNetwork, err)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	if err != nil {
		return 0, failed(err)
	}
	// The checksum is that of the bytes as the server has them.
	request.Header.Set("Accept-Encoding", "identity")
	client := &http.Client{}
	if opts.HTTPClient != nil {
		*client = *opts.HTTPClient
	}
	// The stall timer bounds the download; a total timeout would also end a slow download that moves.
	client.Timeout = 0
	client.CheckRedirect = func(next *http.Request, previous []*http.Request) error {
		allowed := slices.ContainsFunc(opts.RedirectHosts, func(host string) bool {
			return strings.EqualFold(host, next.URL.Hostname())
		})
		if len(previous) > 10 || next.URL.Scheme != "https" || next.URL.User != nil || !allowed {
			return errors.New("redirect not allowed")
		}
		return nil
	}
	response, err := client.Do(request)
	if err != nil {
		return 0, failed(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return 0, failed(fmt.Errorf("the server answered %d", response.StatusCode))
	}
	tooLarge := fmt.Errorf("%w: larger than %d bytes", ErrArchive, s.MaxBytes)
	if response.ContentLength > s.MaxBytes {
		return 0, tooLarge
	}
	var done int64
	buf := make([]byte, 32<<10)
	for {
		n, readErr := response.Body.Read(buf)
		if n > 0 {
			timer.Reset(timeout)
			if int64(n) > s.MaxBytes-done {
				return 0, tooLarge
			}
			if _, err := file.Write(buf[:n]); err != nil {
				return 0, fmt.Errorf("%w: %w", ErrStorage, err)
			}
			done += int64(n)
			if opts.Progress != nil {
				opts.Progress(done, response.ContentLength)
			}
		}
		if readErr == io.EOF {
			// An abort can surface as a clean end of the body, which is no complete download.
			if err := ctx.Err(); err != nil {
				return 0, failed(err)
			}
			return done, nil
		}
		if readErr != nil {
			return 0, failed(readErr)
		}
	}
}
