package vaultproc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

// LongCall is a long operation that began. The caller closes it. One goroutine may read while another one
// writes, and Close may end both.
type LongCall struct {
	conn net.Conn
	data *stream
	stop func() bool
}

// CallLong runs the application's long operation op with request, which stays the caller's. It returns once
// the operation began; its data and its outcome are read from the LongCall. ctx covers the whole operation:
// its end cancels the operation, and its deadline limits the operation in the process as well. Client.Timeout
// bounds only the connection and the checks of the process, not the wait for a slot.
//
// Every error matches either ErrNotBegun or ErrOutcomeUnknown with errors.Is. Only after ErrNotBegun may the
// caller run the operation again. CallLong itself asks again only while a handover moves the vault to a
// successor, and only if the operation did not begin.
func (c *Client) CallLong(ctx context.Context, op string, request []byte) (*LongCall, error) {
	if !validOperation(op) {
		return nil, notBegun(fmt.Errorf("vaultproc: %q is not an operation a call can name", op))
	}
	var end time.Time
	for {
		call, err := c.openLong(ctx, op, request)
		if err == nil {
			return call, nil
		}
		if end.IsZero() && errors.Is(err, ErrReplaced) {
			end = time.Now().Add(replacedLimit)
		}
		again := errors.Is(err, ErrNotBegun) && (errors.Is(err, ErrReplaced) || errors.Is(err, ErrNotRunning))
		if !again || !time.Now().Add(replacedPause).Before(end) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(replacedPause):
		}
	}
}

func notBegun(err error) error       { return &causeError{kind: ErrNotBegun, cause: err} }
func outcomeUnknown(err error) error { return &causeError{kind: ErrOutcomeUnknown, cause: err} }

func (c *Client) openLong(ctx context.Context, op string, request []byte) (*LongCall, error) {
	dialCtx, cancel := context.WithDeadline(ctx, c.deadline(ctx, c.timeout()))
	defer cancel()
	conn, err := c.dial(dialCtx)
	if err != nil {
		return nil, notBegun(err)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	ran, err := c.beginLong(ctx, conn, op, request)
	if err != nil {
		err = c.named(ctx, conn, err)
		stop()
		_ = conn.Close()
		if ran {
			return nil, outcomeUnknown(err)
		}
		return nil, notBegun(err)
	}
	call := &LongCall{conn: conn, stop: stop, data: newStream(context.Background(), conn, false)}
	go func() {
		call.data.receive(func(code string, err error) error { return longOutcome(ctx, code, err) })
		_ = conn.Close()
	}()
	return call, nil
}

// beginLong announces the operation, sends the request once the process accepted it and waits until the
// handler runs. ran is whether it may have run although err is set: from the moment the client starts to send
// frameRun, only an answer of the process rules that out.
func (c *Client) beginLong(ctx context.Context, conn net.Conn, op string, body []byte) (ran bool, err error) {
	announced := request{V: ProtocolVersion, App: c.Version, Op: op, Long: &longRequest{Size: int64(len(body))}}
	if deadline, ok := ctx.Deadline(); ok {
		announced.Long.Remaining = time.Until(deadline)
		if announced.Long.Remaining <= 0 {
			return false, context.DeadlineExceeded // zero would mean no limit
		}
	}
	if err := writeMessage(conn, announced); err != nil {
		return false, failed(ctx, err)
	}
	if _, err := c.answer(ctx, byteConn{conn}); err != nil {
		return false, err
	}
	for len(body) > 0 {
		part := body[:min(len(body), maxPayload)]
		if err := writeFrame(conn, frameRequest, part); err != nil {
			// The process closed the connection; it may have said why.
			if refusal := refusedLong(conn); refusal != nil && ctx.Err() == nil {
				return false, refusal
			}
			return false, failed(ctx, err)
		}
		body = body[len(part):]
	}
	sendErr := writeFrame(conn, frameRun, nil)
	kind, size, err := readHeader(conn)
	switch {
	case err != nil && sendErr != nil:
		return true, failed(ctx, sendErr)
	case err != nil:
		return true, failed(ctx, err)
	case kind == frameBegun && size == 0:
		return false, nil
	case kind != frameEnd:
		return true, failed(ctx, errFrame)
	}
	code, err := readCode(conn, size)
	switch {
	case err != nil:
		return true, failed(ctx, err)
	case code == "":
		return true, failed(ctx, errFrame)
	}
	return false, answerError(code)
}

// refusedLong reads why the process ended an operation before it was asked to run it, or nil.
func refusedLong(conn net.Conn) error {
	kind, size, err := readHeader(conn)
	if err != nil || kind != frameEnd {
		return nil
	}
	code, err := readCode(conn, size)
	if err != nil || code == "" {
		return nil
	}
	return answerError(code)
}

// longOutcome is what Read returns after the data of an operation that began.
func longOutcome(ctx context.Context, code string, err error) error {
	if err != nil {
		return outcomeUnknown(failed(ctx, err))
	}
	if code == "" {
		return io.EOF
	}
	var own *Error
	if answer := answerError(code); !errors.As(answer, &own) {
		return outcomeUnknown(answer)
	}
	return own
}

// byteConn reads byte by byte, so readMessage takes nothing of the frames that follow the line.
type byteConn struct{ net.Conn }

func (c byteConn) Read(p []byte) (int, error) { return c.Conn.Read(p[:min(len(p), 1)]) }

// Read reads the data the operation sends and then its outcome: io.EOF if it succeeded, the *Error its
// handler answered, or an error that matches ErrOutcomeUnknown, wrapping ErrFailed, ErrTimeLimit,
// ErrNotRunning or the error of the context.
func (l *LongCall) Read(p []byte) (int, error) { return l.data.Read(p) }

// Write sends data to the running operation. It waits while the operation does not read. An operation that
// ended makes it fail; Read tells the outcome.
func (l *LongCall) Write(p []byte) (int, error) { return l.data.Write(p) }

// CloseWrite tells the operation that no more data follows.
func (l *LongCall) CloseWrite() error { return l.data.write(frameEOF, nil) }

// Close ends the connection, which cancels the operation if it still runs.
func (l *LongCall) Close() error {
	l.stop()
	_ = l.conn.Close()
	<-l.data.done
	l.data.discard()
	return nil
}
