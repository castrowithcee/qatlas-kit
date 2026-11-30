package docker

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sync"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"
)

// Bounds of an event stream. A zero EventOptions.MaxEventBytes or MaxEventsPerSecond selects the default.
const (
	DefaultEventBytes      = 64 << 10
	MaxEventBytes          = 1 << 20
	DefaultEventsPerSecond = 1000
)

var projectPattern = regexp.MustCompile(`^[a-z0-9_-]*$`)

// EventOptions selects and bounds the events Events returns. The zero value streams the events of all
// containers that happen from now on.
type EventOptions struct {
	// Project limits the stream to the containers of one Compose project; empty means all containers. Only
	// lowercase letters, digits, '-' and '_' are accepted.
	Project string
	// Since replays buffered events at or after this time before it streams new ones; zero means new
	// events only. Pass the time of the last event received to resume after the stream ended.
	Since time.Time
	// MaxEventBytes bounds the JSON text of one event. A larger event ends the stream with an error. Zero
	// means DefaultEventBytes; more than MaxEventBytes is refused.
	MaxEventBytes int
	// MaxEventsPerSecond bounds the delivery rate. Next waits instead of dropping events. Zero means
	// DefaultEventsPerSecond; a negative value is refused.
	MaxEventsPerSecond int
}

// Event is one container event of the Engine. Action and Attributes are untrusted: they can carry command
// lines, labels and other text that images and users control.
type Event struct {
	Time       time.Time
	Type       string // always "container"
	Action     string // for example "start", "die" or "health_status: healthy"
	ActorID    string // the container ID
	Attributes map[string]string
}

type wireEvent struct {
	Type   string `json:"Type"`
	Action string `json:"Action"`
	Actor  struct {
		ID         string            `json:"ID"`
		Attributes map[string]string `json:"Attributes"`
	} `json:"Actor"`
	Time     int64 `json:"time"`
	TimeNano int64 `json:"timeNano"`
}

var errEventsClosed = &Error{Code: output.CodeRuntime, Message: "the event stream was closed"}

func invalidEvent() *Error {
	return &Error{Code: output.CodeRuntime, Message: "the " + subject + " returned an invalid event"}
}

// EventStream delivers container events in order. Next must not be called concurrently with itself; Close
// may be called at any time from any goroutine.
type EventStream struct {
	ctx  context.Context
	body io.ReadCloser
	br   *bufio.Reader

	maxEvent int
	limiter  bucket

	line []byte
	err  error

	closed  atomic.Bool
	closeCh chan struct{}
	once    sync.Once
}

// Events opens the stream of container events, limited to one Compose project if opts.Project is set.
// The stream ends with io.EOF when the Engine ends it between two events. Request timeouts apply to the
// answer's headers only: afterwards the context and Close end the stream. Events never reconnects.
func (c *Client) Events(ctx context.Context, opts EventOptions) (*EventStream, error) {
	if opts.MaxEventBytes < 0 || opts.MaxEventBytes > MaxEventBytes || opts.MaxEventsPerSecond < 0 ||
		!projectPattern.MatchString(opts.Project) || !opts.Since.IsZero() && opts.Since.Unix() < 0 {
		return nil, &Error{Code: output.CodeInvalidRequest, Message: "the event options are not valid"}
	}
	maxEvent := opts.MaxEventBytes
	if maxEvent == 0 {
		maxEvent = DefaultEventBytes
	}
	rate := opts.MaxEventsPerSecond
	if rate == 0 {
		rate = DefaultEventsPerSecond
	}
	filters := map[string][]string{"type": {"container"}}
	if opts.Project != "" {
		filters["label"] = []string{labelProject + "=" + opts.Project}
	}
	encoded, err := json.Marshal(filters)
	if err != nil {
		return nil, &Error{Code: output.CodeInvalidRequest, Message: "the request could not be built"}
	}

	version, err := c.apiVersion(ctx)
	if err != nil {
		return nil, err
	}
	query := url.Values{"filters": {string(encoded)}}
	if !opts.Since.IsZero() {
		query.Set("since", unixStamp(opts.Since))
	}
	target := "http://" + host + "/v" + version + "/events?" + query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, &Error{Code: output.CodeInvalidRequest, Message: "the request could not be built"}
	}
	resp, err := c.stream.Do(req)
	if err != nil {
		return nil, transportError(ctx, err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, statusError(resp.StatusCode)
	}
	return &EventStream{
		ctx:      ctx,
		body:     resp.Body,
		br:       bufio.NewReaderSize(resp.Body, rawChunkSize),
		maxEvent: maxEvent,
		limiter:  newBucket(rate),
		closeCh:  make(chan struct{}),
	}, nil
}

// Next returns the next event, or io.EOF when the Engine ended the stream between two events. After an
// error every call returns it again.
func (s *EventStream) Next() (Event, error) {
	if s.err != nil {
		return Event{}, s.err
	}
	ev, err := s.next()
	if err == nil {
		err = s.limiter.wait(s.ctx, s.closeCh)
	}
	if err != nil {
		s.err = err
		return Event{}, err
	}
	return ev, nil
}

func (s *EventStream) next() (Event, error) {
	line, err := s.readLine()
	if err != nil {
		return Event{}, err
	}
	var w wireEvent
	if json.Unmarshal(line, &w) != nil || w.Type != "container" || w.TimeNano == 0 && w.Time == 0 {
		return Event{}, invalidEvent()
	}
	at := time.Unix(w.Time, 0)
	if w.TimeNano != 0 {
		at = time.Unix(0, w.TimeNano)
	}
	return Event{
		Time: at, Type: w.Type, Action: w.Action, ActorID: w.Actor.ID, Attributes: w.Actor.Attributes,
	}, nil
}

// readLine returns one line without its end, valid until the next call. JSON cannot be cut, so a line
// above the limit is an error.
func (s *EventStream) readLine() ([]byte, error) {
	s.line = s.line[:0]
	for {
		chunk, err := s.br.ReadSlice('\n')
		s.line = append(s.line, chunk...)
		if len(s.line) > s.maxEvent+1 {
			msg := "the " + subject + " returned an event above the size limit"
			return nil, &Error{Code: output.CodeRuntime, Message: msg}
		}
		switch {
		case err == nil:
			return s.line[:len(s.line)-1], nil
		case err == bufio.ErrBufferFull:
			continue
		case s.closed.Load():
			return nil, errEventsClosed
		case s.ctx.Err() != nil:
			return nil, contextError(s.ctx.Err())
		case err == io.EOF && len(s.line) == 0:
			return nil, io.EOF
		}
		return nil, &Error{Code: output.CodeRuntime, Message: "the event stream was interrupted"}
	}
}

// Close ends the stream and unblocks a pending Next. It is safe to call more than once.
func (s *EventStream) Close() error {
	s.once.Do(func() {
		s.closed.Store(true)
		close(s.closeCh)
		_ = s.body.Close()
	})
	return nil
}
