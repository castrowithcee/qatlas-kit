package mcpserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/redact"
)

const (
	defaultMaxMessageBytes = 1 << 20
	defaultMaxInFlight     = 16
	defaultCallTimeout     = 2 * time.Minute
)

// Config describes a server. Name and Version are required, every other field is optional.
type Config struct {
	// Name and Version identify the server to the client.
	Name, Version string
	// Instructions are the hints returned by server/discover and initialize.
	Instructions string
	// Tools are offered in this order. Each is checked by New.
	Tools []Tool
	// Redactor removes registered secrets from every result, error and diagnostic text. Default: a
	// Redactor with no secrets.
	Redactor *redact.Redactor
	// Diagnostics receives diagnostic lines, redacted. Default: none are written. It must not be the
	// protocol output.
	Diagnostics io.Writer
	// MaxMessageBytes is the longest message accepted, without its line feed. Default: 1 MiB.
	MaxMessageBytes int
	// MaxInFlight is the number of tool calls that run at once; a further call is rejected. Default: 16.
	MaxInFlight int
	// CallTimeout ends a tool call's context after this time. Default: 2 minutes.
	CallTimeout time.Duration
}

// Server speaks MCP over a byte stream. It holds no state between Serve calls.
type Server struct {
	cfg   Config
	tools map[string]Tool
}

// New checks cfg and returns a server. It fails on a missing name or version, a negative limit, and a tool
// with an invalid name, schema or function.
func New(cfg Config) (*Server, error) {
	if cfg.Name == "" || cfg.Version == "" {
		return nil, errors.New("mcpserver: Name and Version are required")
	}
	if cfg.MaxMessageBytes < 0 || cfg.MaxInFlight < 0 || cfg.CallTimeout < 0 {
		return nil, errors.New("mcpserver: limits must not be negative")
	}
	if err := checkTools(cfg.Tools); err != nil {
		return nil, err
	}
	if cfg.Redactor == nil {
		cfg.Redactor = &redact.Redactor{}
	}
	if cfg.Diagnostics == nil {
		cfg.Diagnostics = io.Discard
	}
	if cfg.MaxMessageBytes == 0 {
		cfg.MaxMessageBytes = defaultMaxMessageBytes
	}
	if cfg.MaxInFlight == 0 {
		cfg.MaxInFlight = defaultMaxInFlight
	}
	if cfg.CallTimeout == 0 {
		cfg.CallTimeout = defaultCallTimeout
	}
	cfg.Diagnostics = cfg.Redactor.Writer(&lockedWriter{w: cfg.Diagnostics})
	cfg.Tools = append([]Tool(nil), cfg.Tools...)
	tools := make(map[string]Tool, len(cfg.Tools))
	for _, tool := range cfg.Tools {
		tools[tool.Name] = tool
	}
	return &Server{cfg: cfg, tools: tools}, nil
}

// lockedWriter serializes the diagnostics of concurrent calls.
type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// pending is a running tool call.
type pending struct {
	cancel    context.CancelFunc
	cancelled bool
}

// session is the state of one Serve call.
type session struct {
	*Server
	out io.Writer

	// legacy is the version an initialize request negotiated, or empty. Only the reading loop touches it.
	legacy string

	mu      sync.Mutex // guards pending, and orders a response after its cancellation
	pending map[string]*pending
	wg      sync.WaitGroup

	outMu    sync.Mutex
	writeErr error
}

// Serve reads one JSON-RPC message per line from in and writes one per line to out, until in ends. It
// then waits for the running calls and returns nil, or the error that stopped reading or writing.
// Cancelling ctx cancels every running call; it does not interrupt a blocked read, so the caller closes
// in to stop Serve. Serve writes nothing but protocol messages to out.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	sess := &session{Server: s, out: out, pending: make(map[string]*pending)}
	go func() {
		<-ctx.Done()
		sess.cancelAll()
	}()
	reader := bufio.NewReader(in)
	for {
		if err := sess.outputError(); err != nil {
			sess.cancelAll()
			sess.wg.Wait()
			return err
		}
		line, err := readLine(reader, s.cfg.MaxMessageBytes)
		var tooLarge *tooLargeError
		switch {
		case err == nil:
			sess.handle(ctx, line)
		case errors.Is(err, io.EOF):
			sess.wg.Wait()
			return sess.outputError()
		case errors.As(err, &tooLarge):
			text := fmt.Sprintf("message exceeds %d bytes", s.cfg.MaxMessageBytes)
			if len(tooLarge.ID) > 0 {
				sess.write(errorResponse(tooLarge.ID, codeInvalidRequest, text, nil))
			} else {
				sess.write(errorResponse(nil, codeParseError, text, nil))
			}
		default:
			sess.cancelAll()
			sess.wg.Wait()
			return fmt.Errorf("mcpserver: read: %w", err)
		}
	}
}

// tooLargeError carries the request ID found while the oversized line was discarded.
type tooLargeError struct{ ID json.RawMessage }

func (*tooLargeError) Error() string { return "message exceeds size limit" }

// readLine reads one line of at most limit bytes. A longer line is discarded in fixed memory while its ID
// is scanned, and ends the read with a *tooLargeError; the next call reads the following line.
func readLine(reader *bufio.Reader, limit int) ([]byte, error) {
	var line []byte
	var scan *idScanner
	for {
		fragment, prefix, err := reader.ReadLine()
		if scan == nil && len(line)+len(fragment) > limit {
			// The ID is often behind large params, so the scan covers the kept prefix and all discarded data.
			scan = &idScanner{}
			scan.feed(line)
			line = nil
		}
		if scan != nil {
			scan.feed(fragment)
		} else {
			line = append(line, fragment...)
		}
		if err != nil {
			if errors.Is(err, io.EOF) && (len(line) > 0 || scan != nil) {
				if scan != nil {
					return nil, &tooLargeError{ID: scan.ID()}
				}
				return line, nil
			}
			return nil, err
		}
		if !prefix {
			if scan != nil {
				return nil, &tooLargeError{ID: scan.ID()}
			}
			return line, nil
		}
	}
}

func (s *session) handle(parent context.Context, line []byte) {
	msg, code, text := decodeMessage(line)
	if code != 0 {
		// A notification never receives a response, not even for malformed params.
		if len(msg.ID) == 0 && msg.Method != "" {
			return
		}
		s.write(errorResponse(msg.ID, code, text, nil))
		return
	}
	if msg.Ignored {
		return
	}
	if len(msg.ID) == 0 {
		if msg.Method == "notifications/cancelled" {
			s.cancelCall(msg.Params)
		}
		return
	}
	if msg.Method == "initialize" {
		s.write(s.initialize(msg))
		return
	}

	// After initialize, a request without a declared version belongs to the negotiated session. One that
	// declares a version is served per request, as if no session existed.
	if s.legacy == "" || declaresVersion(msg.Params) {
		requested, err := requestVersion(msg.Params)
		if err != nil {
			s.write(errorResponse(msg.ID, codeInvalidParams, err.Error(), nil))
			return
		}
		if requested != currentVersion {
			s.write(unsupportedVersion(msg.ID, requested, []string{currentVersion}))
			return
		}
	}

	switch msg.Method {
	case "ping":
		if !s.checkParams(msg, "_meta") {
			return
		}
		s.write(resultResponse(msg.ID, map[string]any{}))
	case "server/discover":
		if !s.checkParams(msg, "_meta") {
			return
		}
		s.write(resultResponse(msg.ID, map[string]any{
			"resultType":        "complete",
			"supportedVersions": []string{currentVersion},
			"capabilities":      map[string]any{"tools": map[string]any{}},
			"ttlMs":             cacheTTLMillis,
			"cacheScope":        "public",
			"instructions":      s.cfg.Instructions,
			"_meta":             s.serverMeta(),
		}))
	case "tools/list":
		if !s.checkParams(msg, "_meta") {
			return
		}
		s.write(resultResponse(msg.ID, map[string]any{
			"resultType": "complete", "tools": s.toolList(),
			"ttlMs": cacheTTLMillis, "cacheScope": "public", "_meta": s.serverMeta(),
		}))
	case "tools/call":
		s.startCall(parent, msg)
	default:
		s.write(errorResponse(msg.ID, codeMethodNotFound, "Method not found", nil))
	}
}

func (s *session) checkParams(msg message, allowed ...string) bool {
	if err := onlyParams(msg.Params, allowed...); err != nil {
		s.write(errorResponse(msg.ID, codeInvalidParams, err.Error(), nil))
		return false
	}
	return true
}

// initialize negotiates one of the legacy versions for the rest of the stream. A version the server does
// not speak is an error naming the supported ones, never a silent downgrade.
func (s *session) initialize(msg message) response {
	var params struct {
		ProtocolVersion json.RawMessage `json:"protocolVersion"`
	}
	var requested string
	if json.Unmarshal(msg.Params, &params) != nil ||
		json.Unmarshal(params.ProtocolVersion, &requested) != nil || requested == "" {
		return errorResponse(msg.ID, codeInvalidParams,
			"params.protocolVersion must be a non-empty string; "+versionHint, nil)
	}
	for _, known := range legacyVersions {
		if requested == known {
			s.legacy = known
			return resultResponse(msg.ID, map[string]any{
				"protocolVersion": known,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]string{"name": s.cfg.Name, "version": s.cfg.Version},
				"instructions":    s.cfg.Instructions,
			})
		}
	}
	return unsupportedVersion(msg.ID, requested, legacyVersions)
}

func (s *session) toolList() []map[string]any {
	list := make([]map[string]any, 0, len(s.cfg.Tools))
	for _, tool := range s.cfg.Tools {
		list = append(list, map[string]any{
			"name": tool.Name, "description": tool.Description,
			"inputSchema": tool.InputSchema, "annotations": tool.Annotations.wire(),
		})
	}
	return list
}

func (s *session) cancelCall(raw json.RawMessage) {
	var params struct {
		RequestID json.RawMessage `json:"requestId"`
	}
	// Other members, such as reason, are not needed and not read.
	if json.Unmarshal(raw, &params) != nil || len(validID(params.RequestID)) == 0 {
		return
	}
	key := string(bytes.TrimSpace(params.RequestID))
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.pending[key]; p != nil && !p.cancelled {
		p.cancelled = true
		p.cancel()
	}
}

func (s *session) cancelAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.pending {
		p.cancelled = true
		p.cancel()
	}
}

// write sends one message as one line. The first write error is kept and stops later writes.
func (s *session) write(message any) bool {
	var line bytes.Buffer
	encodeErr := json.NewEncoder(&line).Encode(message)
	s.outMu.Lock()
	defer s.outMu.Unlock()
	if s.writeErr != nil {
		return false
	}
	if encodeErr != nil {
		s.writeErr = encodeErr
		return false
	}
	if _, err := s.out.Write(line.Bytes()); err != nil {
		s.writeErr = err
		return false
	}
	return true
}

func (s *session) outputError() error {
	s.outMu.Lock()
	defer s.outMu.Unlock()
	if s.writeErr != nil {
		return fmt.Errorf("mcpserver: write: %w", s.writeErr)
	}
	return nil
}
