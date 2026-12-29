package background

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
)

// Child is the side of a started process: the handover it is given and the way to report to the starter.
type Child struct {
	handover, report *os.File
	link             *os.File // nil without Options.Link
	mu               sync.Mutex
	reported         bool
}

// Inherit returns the handover and report the process inherited from Start. It reports false if the
// process was not started by Start, for instance when a person ran the subcommand by hand; it then
// touches nothing.
func Inherit() (*Child, bool) {
	handover, report, link, ok := inherited()
	if !ok {
		return nil, false
	}
	return &Child{handover: handover, report: report, link: link}, true
}

// Link returns this side of the connection the starter asked for with Options.Link, or nil without an error if it
// asked for none. The caller closes it. It exists before the process hardened itself, so a process that exchanges
// secrets on it hardens itself first. No process started from this one inherits it.
func (c *Child) Link() (*net.UnixConn, error) {
	if c.link == nil {
		return nil, nil
	}
	defer c.closeLink() // FileConn duplicates it
	conn, err := net.FileConn(c.link)
	if err != nil {
		return nil, errors.New("cannot use the link to the starter")
	}
	link, ok := conn.(*net.UnixConn)
	if !ok {
		_ = conn.Close()
		return nil, errors.New("the link to the starter is not a Unix socket")
	}
	return link, nil
}

func (c *Child) closeLink() {
	if c.link != nil {
		_ = c.link.Close()
		c.link = nil
	}
}

// ReadHandover asks the starter for the handover, reads all of it and closes its descriptor. The starter
// sends nothing before, so a process that receives a secret hardens itself first (localipc.Harden). It fails
// if the handover is longer than limit bytes. The caller owns the returned bytes and should clear them after
// use; errors never quote them.
func (c *Child) ReadHandover(limit int) ([]byte, error) {
	if limit <= 0 {
		_ = c.handover.Close()
		return nil, errors.New("no handover size limit given")
	}
	head, err := c.request()
	var data []byte
	if err == nil {
		data, err = io.ReadAll(io.LimitReader(io.MultiReader(bytes.NewReader(head), untilEnd(c.handover)), int64(limit)+1))
		clear(head)
	}
	_ = c.handover.Close()
	if err != nil {
		clear(data)
		return nil, errors.New("cannot read the handover")
	}
	if len(data) > limit {
		clear(data)
		return nil, fmt.Errorf("the handover is larger than %d bytes", limit)
	}
	return data, nil
}

// Ready reports ReportReady to the starter. Only the first report of a Child counts.
func (c *Child) Ready() { c.send(ReportReady) }

// Running reports ReportRunning: another instance already runs, so this process is about to end.
func (c *Child) Running() { c.send(ReportRunning) }

// Fail reports why the process did not start. The reason must not contain secrets; it is shortened to one
// line.
func (c *Child) Fail(reason string) { c.send(cleanReason(reason)) }

// Close reports a failure if nothing was reported yet and releases the descriptors, but not a connection Link
// returned. Defer it right after Inherit so the starter never waits for a process that ended silently.
func (c *Child) Close() {
	c.send("the process stopped before it was ready")
	_ = c.handover.Close()
	c.closeLink()
}

func (c *Child) ask() error {
	_, err := io.WriteString(c.report, askLine)
	return err
}

func (c *Child) send(word string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.reported {
		return
	}
	c.reported = true
	_, _ = fmt.Fprintln(c.report, word)
	_ = c.report.Close()
}
