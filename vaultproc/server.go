package vaultproc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/vault"
)

// watchInterval is how often a server checks that its socket is still its own and its program in place.
const watchInterval = 2 * time.Second

// longGrace is how long a lock waits for long operations that still run after their contexts ended.
const longGrace = 5 * time.Second

// HandlerFunc answers one checked request of an application operation. body is the request's body as the
// client sent it, untrusted. A non-nil result is encoded as the answer's result. An *Error answers with its
// code; any other error answers with the code of ErrFailed, and its text never leaves the process. A handler
// runs alone: no other request of the application is served while it runs, so it keeps its work short. Work that
// takes longer is a LongOperation.
type HandlerFunc func(ctx context.Context, held *Held, body json.RawMessage) (any, error)

// Config is what an application chooses for its vault process. The zero value is not valid: Endpoint,
// Version and IdleTimeout are required.
type Config struct {
	// Endpoint is the channel the process serves. The application names it; see SocketBase.
	Endpoint localipc.Endpoint
	// Version is the application's protocol version, at least 1. Clients of another version are refused.
	Version int
	// ProofLabel is the prefix of the challenge proof, sha256(ProofLabel || nonce), used verbatim. It must
	// be non-empty and equal Client.ProofLabel; the kit sets no default. It separates the proof from any
	// other use of the nonce's hash, so no two applications share one.
	ProofLabel string
	// IdleTimeout is how long the process stays unlocked without a request that calls Held.Touch and without a
	// long operation that runs. It must be positive; the user chooses it, the kit sets no default.
	IdleTimeout time.Duration
	// MaxUnlock, when positive, is the longest the process stays unlocked from State.UnlockedAt, whatever
	// touches it. Zero means no limit.
	MaxUnlock time.Duration
	// RequestTimeout bounds each connection, and of a long operation each step before its handler runs except the
	// wait for a slot. Zero means DefaultRequestTimeout.
	RequestTimeout time.Duration
	// Handlers are the application's operations by name. A name matches [a-z][a-z0-9-]* and is none of
	// OpStatus, OpLock and OpHandover.
	Handlers map[string]HandlerFunc
	// LongOperations are the application's long operations by name, which follows the rules of Handlers and is
	// not one of its names. Each one names a group of LongGroups.
	LongOperations map[string]LongOperation
	// LongGroups bound the long operations: how many run at once and how long.
	LongGroups map[string]LongGroup
	// Handover lets the process hand the vault over to a successor started from the program an update
	// installed. Nil means every handover request locks the process.
	Handover *HandoverConfig
	// OnHandover, when set, is told the result of every handover this process prepared, at the moment it is
	// known: after a successor took the vault over, before the client is answered, and after a failed
	// handover locked the process and before the client is told. A request refused because another
	// handover is under way or the process is locking reports nothing. The hook reaches the vault through
	// Held as a handler does, runs alone, and must be short. A panic or an error never changes what happens
	// next; Serve returns ErrHook afterwards. The result quotes nothing of a request. It is not called for a
	// failed handover once the process gave up waiting for a long operation, as OnLock tells.
	OnHandover func(held *Held, result HandoverResult) error
	// Busy, when set, answers LongSession.PredecessorBusy of the successor while this process, which handed the
	// vault over, still runs long operations. What busy means and which names there are is the application's; name
	// comes from the successor. It runs beside the operations and never reaches the vault. An error, a panic or
	// no hook tells the successor that it is unknown.
	Busy func(name string) (bool, error)
	// OnPredecessorData, when set, takes what the predecessor sends with LongSession.TellSuccessor. It reaches the
	// vault through Held as a handler does, runs alone, and must be short. data is overwritten when it returns. An
	// *Error answers with its code, any other error or a panic with the code of ErrFailed, and without the hook
	// the predecessor gets ErrUnknownOperation.
	OnPredecessorData func(held *Held, data []byte) error
	// OnLock, when set, is called once for every lock of a process that served, after the requests in
	// flight ended and before the process overwrites what it holds, so the application can overwrite its
	// own state derived from the vault. It reaches the vault through Held as a handler does. The process
	// overwrites what it holds even if the hook fails or panics, and Serve then returns ErrHook. It is not
	// called if Serve never ran.
	//
	// The process gives up waiting for a long operation that still runs 5 s after its context ended. OnLock then
	// runs beside that operation, unless the operation is within LongSession.Vault, or a handler still runs: the
	// vault is then in use, OnLock is not called and Serve returns ErrHook.
	//
	// After a handover it runs once the last long operation ended, because those may still use that state. If any
	// ran on, the vault is overwritten by then, and Identity and Document of Held return nil.
	OnLock func(held *Held, event LockEvent) error
	// ReplacedProgram chooses when a process whose program was replaced without a handover locks. The zero
	// value is ReplacedLocksEarly. Either way the process refuses every client once its program was
	// replaced, and the first refused client locks it.
	ReplacedProgram ReplacedProgramLock
}

func (c Config) validate() error {
	if c.ProofLabel == "" {
		return errors.New("vaultproc: the proof label must not be empty")
	}
	if c.Version < 1 {
		return errors.New("vaultproc: the application protocol version must be at least 1")
	}
	if c.IdleTimeout <= 0 {
		return errors.New("vaultproc: the idle timeout must be positive")
	}
	if c.MaxUnlock < 0 || c.RequestTimeout < 0 {
		return errors.New("vaultproc: a duration must not be negative")
	}
	if c.ReplacedProgram != ReplacedLocksEarly && c.ReplacedProgram != ReplacedLocksOnClient {
		return errors.New("vaultproc: unknown ReplacedProgram value")
	}
	for op, h := range c.Handlers {
		if !validOperation(op) {
			return fmt.Errorf("vaultproc: %q is not an operation name an application can register", op)
		}
		if h == nil {
			return fmt.Errorf("vaultproc: operation %q has no handler", op)
		}
	}
	if err := c.validateLong(); err != nil {
		return err
	}
	if c.Handover != nil {
		return c.Handover.validate()
	}
	return nil
}

// Held is the vault a handler or a hook serves from. It is valid only while that call runs. A lock that gave up
// waiting for the call empties it, and so does a handover while long operations run on: Identity and Document return
// nil then, and Replace keeps nothing.
type Held struct{ s *Server }

// Identity returns the vault's key, for example to derive a key with vault.DeriveKey or to reopen the
// vault with vault.OpenWithIdentity.
func (h *Held) Identity() *vault.Key {
	h.s.mu.Lock()
	defer h.s.mu.Unlock()
	return h.s.key
}

// Document returns the held document. The bytes are the process's own copy: the handler reads them and
// must neither change nor keep them.
func (h *Held) Document() []byte {
	h.s.mu.Lock()
	defer h.s.mu.Unlock()
	return h.s.doc.bytes()
}

// Replace replaces the held document with a copy of doc and overwrites the previous one.
func (h *Held) Replace(doc []byte) {
	unused := newLocked(doc)
	h.s.mu.Lock()
	if !h.s.locked {
		unused, h.s.doc = h.s.doc, unused
	}
	h.s.mu.Unlock()
	unused.release()
}

// Touch restarts the idle period, never past the maximum unlock time.
func (h *Held) Touch() {
	h.s.mu.Lock()
	defer h.s.mu.Unlock()
	h.s.touch()
}

// Server holds an unlocked vault in memory and answers clients on one listener. Use NewServer.
type Server struct {
	cfg Config

	// program reports this process's program and whether it was replaced; start starts a successor. Both
	// are replaced in tests.
	program    func() (string, bool, error)
	start      func(ctx context.Context, program string, state []byte) (pid int, end func(), err error)
	watchEvery time.Duration
	grace      time.Duration
	// beforeAccept, if set, is called by the accept loop before each Accept. Tests hold the loop with it.
	beforeAccept func()

	// vault is held while code of the application uses the vault, and to overwrite the document. It is locked
	// before mu. mu guards the fields below and is never held while code of the application runs, so status and
	// every lock get through whatever that code does.
	vault    sync.Mutex
	mu       sync.Mutex
	key      *vault.Key
	doc      *lockedBytes
	locked   bool
	unlocked time.Time
	hardAt   time.Time
	locksAt  time.Time
	// timer locks the server; armed counts how often it was set, so one that fired too late is told apart.
	timer *time.Timer
	armed int
	// handingOver is set once a handover is committed, given once its state was taken from the vault; inFlight
	// counts requests read and not yet answered; running counts the long operations among them; pending is the
	// connection of a prepared handover.
	handingOver bool
	given       bool
	draining    bool // set once a handover is complete
	inFlight    int
	running     int
	pending     net.Conn
	// lock is why the server stopped; it is set before stopped is closed. hookFailed is set when a hook
	// failed or panicked.
	lock       LockEvent
	hookFailed bool

	// groups hold the slots of the long operations. longCtx is the parent of every group's context; it ends when
	// the server locks, and after a handover once every operation had its time. entry ends as soon as a handover is
	// committed: then no operation begins.
	groups   map[string]*longGroup
	longCtx  context.Context
	endLong  context.CancelCauseFunc
	entry    context.Context
	endEntry context.CancelFunc

	// predecessor is set before Serve in a process that took the vault over, successor under mu by a handover.
	predecessor, successor *link

	listener net.Listener
	stopped  chan struct{}
	handlers sync.WaitGroup
	// answers counts the long operations that returned and still send their outcome. graceOver is closed when the
	// grace after the end of longCtx is over.
	answers   sync.WaitGroup
	graceOver chan struct{}
	served    chan struct{} // closed when Serve is done with the vault
}

// NewServer returns a server holding state. It copies the document into memory of its own and clears
// state.Document. A successor's state must carry LocksAt.
func NewServer(cfg Config, state State, successor bool) (*Server, error) {
	defer clear(state.Document)
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if state.Identity == nil {
		return nil, errors.New("vaultproc: the state has no key")
	}
	if successor && state.LocksAt.IsZero() {
		// A successor without its predecessor's lock time would extend the unlock.
		return nil, errors.New("vaultproc: the state handed over does not say when it locks")
	}
	now := time.Now()
	s := &Server{cfg: cfg, program: localipc.ProgramReplaced, key: state.Identity, doc: newLocked(state.Document),
		unlocked: state.UnlockedAt, stopped: make(chan struct{}), served: make(chan struct{}),
		watchEvery: watchInterval, grace: longGrace, graceOver: make(chan struct{})}
	s.longCtx, s.endLong = context.WithCancelCause(context.Background())
	context.AfterFunc(s.longCtx, func() { time.AfterFunc(s.grace, func() { close(s.graceOver) }) })
	s.entry, s.endEntry = context.WithCancel(s.longCtx)
	s.groups = newLongGroups(s.longCtx, cfg.LongGroups)
	s.start = s.startSuccessor
	if s.unlocked.IsZero() || s.unlocked.After(now) {
		s.unlocked = now
	}
	maxUnlock := shorter(state.MaxUnlock, cfg.MaxUnlock)
	if maxUnlock > 0 {
		s.hardAt = s.unlocked.Add(maxUnlock)
	}
	s.locksAt = s.nextLocksAt()
	if !state.LocksAt.IsZero() && state.LocksAt.Before(s.locksAt) {
		s.locksAt = state.LocksAt
	}
	return s, nil
}

// shorter is the smaller positive one of two limits; zero means none.
func shorter(a, b time.Duration) time.Duration {
	switch {
	case a <= 0:
		return max(b, 0)
	case b <= 0 || a < b:
		return a
	}
	return b
}

// Refused is the ListenOptions.Refused of the server's listener. A process whose own program was replaced
// refuses every peer: while a handover is under way it answers replaced, so the client finds the
// successor; otherwise nothing will take the vault over, and it locks itself.
func (s *Server) Refused(conn net.Conn, _ error) {
	var h hello
	_ = readMessage(conn, &h)
	code := codeRefused
	switch s.programState(TriggerRefusedClient) {
	case replacedHandover:
		code = codeReplaced
	case replacedLocked:
		code = codeLocked
	}
	_ = writeMessage(conn, response{V: ProtocolVersion, App: s.cfg.Version, Error: code})
}

// Serve answers connections on l, a listener of Config.Endpoint opened with the server's Refused, until the
// server locks: on OpLock, when the idle period or the maximum unlock time ends, when the socket is no
// longer its own, when its program was replaced without a handover, after a handover, or through Close. It
// then closes l, waits for the requests in flight, overwrites what it holds and returns nil. It returns an
// error only if l fails otherwise, and ErrHook.
//
// It waits at most 5 s for long operations and for their callers to take the outcome. If an operation still runs
// then, Serve returns nevertheless and the program must end the process. Such an operation no longer reaches the
// vault. A document its section of LongSession.Vault still reads is overwritten only once the section ended, or
// freed with the process.
//
// After a handover it overwrites the vault at once and returns when the long operations ended, at the latest 5 s
// after each of them had the LongGroup.Drain of its group, or 5 s after the successor locked or ended. The Serve of
// a successor returns only once its predecessor ended.
func (s *Server) Serve(l net.Listener) (err error) {
	if s.predecessor != nil {
		go s.followPredecessor(s.predecessor)
	}
	s.mu.Lock()
	s.listener = l
	s.arm()
	s.mu.Unlock()
	if s.stopping() {
		_ = l.Close()
	}
	defer func() {
		if !s.stopping() {
			s.stop(LockListenerFailed)
		}
		ended := s.awaitRequests()
		s.finish(ended)
		if ended {
			s.awaitAnswers()
		}
		if s.predecessor != nil {
			<-s.predecessor.gone
		}
		close(s.served)
		s.mu.Lock()
		failed := s.hookFailed
		s.mu.Unlock()
		if failed && err == nil {
			err = ErrHook
		}
	}()
	go s.watch()
	for {
		if s.beforeAccept != nil {
			s.beforeAccept()
		}
		conn, err := l.Accept()
		if err != nil {
			if s.stopping() {
				return nil
			}
			var peer *localipc.PeerError
			if errors.As(err, &peer) {
				continue // a refused peer; the listener closed its connection
			}
			return err
		}
		s.handlers.Add(1)
		go func() {
			returned := sync.OnceFunc(s.handlers.Done)
			defer returned()
			s.serveConn(conn, returned)
		}()
	}
}

// awaitRequests waits for the requests in flight and reports whether all of them ended. It gives up only on long
// operations that still run when the grace after the end of their contexts is over.
func (s *Server) awaitRequests() bool {
	ended := make(chan struct{})
	go func() {
		s.handlers.Wait()
		close(ended)
	}()
	select {
	case <-ended:
		return true
	case <-s.longCtx.Done():
	}
	select {
	case <-ended:
		return true
	case <-s.graceOver:
	}
	s.mu.Lock()
	running := s.running
	s.mu.Unlock()
	if running > 0 {
		return false
	}
	<-ended
	return true
}

// awaitAnswers waits for the outcomes still being sent, within the grace. finish ended longCtx before.
func (s *Server) awaitAnswers() {
	sent := make(chan struct{})
	go func() {
		s.answers.Wait()
		close(sent)
	}()
	select {
	case <-sent:
	case <-s.graceOver:
	}
}

// finish runs OnLock and overwrites what the server holds. Unless every request ended, the document may be in use
// by a section that never ends: the server then only lets go of it.
func (s *Server) finish(ended bool) {
	defer s.endLong(vault.ErrLocked)
	if ended {
		s.vault.Lock()
	} else if !s.vault.TryLock() {
		doc := s.drop()
		if s.cfg.OnLock != nil {
			s.failHook()
		}
		go func() {
			s.vault.Lock()
			defer s.vault.Unlock()
			doc.release()
		}()
		return
	}
	defer s.vault.Unlock()
	// Deferred, so it runs even if the hook machinery itself fails.
	defer func() { s.drop().release() }()
	if s.cfg.OnLock != nil {
		s.runHook(func(h *Held) error { return s.cfg.OnLock(h, s.lock) })
	}
}

// Close locks the server as OpLock would.
func (s *Server) Close() error {
	s.stop(LockClosed)
	return nil
}

func (s *Server) stopping() bool {
	select {
	case <-s.stopped:
		return true
	default:
		return false
	}
}

// stop ends Serve once: no further connection is accepted, the contexts of the long operations, a prepared
// handover and a predecessor are ended. The first call decides the reason. After LockHandedOver the operations go
// on, and a further call ends them.
func (s *Server) stop(reason LockReason) { s.stopWith(LockEvent{Reason: reason}) }

func (s *Server) stopWith(event LockEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopLocked(event)
}

// stopLocked is stopWith for a caller that holds s.mu.
func (s *Server) stopLocked(event LockEvent) {
	if event.Reason != LockHandedOver {
		s.endLong(vault.ErrLocked)
	}
	if s.stopping() {
		return
	}
	s.lock = event
	close(s.stopped)
	s.arm()
	if s.predecessor != nil {
		_ = s.predecessor.conn.CloseWrite()
	}
	if s.listener != nil {
		_ = s.listener.Close()
	}
	if s.pending != nil {
		_ = s.pending.SetReadDeadline(past)
	}
}

// arm sets the timer for what locks the server next: the end of the idle period, or, while a long operation runs,
// only the end of the maximum unlock time. The caller holds s.mu.
func (s *Server) arm() {
	if s.timer != nil {
		s.timer.Stop()
	}
	s.armed++
	at := s.locksAt
	if s.running > 0 {
		at = s.hardAt
	}
	// The successor of a handover takes the lock time over; drainLong keeps the maximum for the operations.
	if at.IsZero() || s.handingOver || s.stopping() {
		return
	}
	reason := LockIdle
	if !s.hardAt.IsZero() && !at.Before(s.hardAt) {
		reason = LockMaxUnlock
	}
	armed := s.armed
	s.timer = time.AfterFunc(time.Until(at), func() { s.expire(armed, reason) })
}

// expire is the timer set as the armed-th one. One that fired just before it was set anew does nothing.
func (s *Server) expire(armed int, reason LockReason) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if armed == s.armed {
		s.stopLocked(LockEvent{Reason: reason})
	}
}

// callHook runs a hook as a handler runs, unless the server already let go of the vault.
func (s *Server) callHook(hook func(*Held) error) {
	s.vault.Lock()
	defer s.vault.Unlock()
	s.mu.Lock()
	locked := s.locked
	s.mu.Unlock()
	if !locked {
		s.runHook(hook)
	}
}

// runHook runs a hook and records its failure or panic. The caller holds s.vault.
func (s *Server) runHook(hook func(*Held) error) {
	defer func() {
		if recover() != nil {
			s.failHook()
		}
	}()
	if hook(&Held{s: s}) != nil {
		s.failHook()
	}
}

func (s *Server) failHook() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hookFailed = true
}

// reportHandover tells OnHandover the result of a handover.
func (s *Server) reportHandover(result HandoverResult) {
	if s.cfg.OnHandover == nil {
		return
	}
	s.callHook(func(h *Held) error { return s.cfg.OnHandover(h, result) })
}

// wipe overwrites what a server that never served holds.
func (s *Server) wipe() {
	s.vault.Lock()
	defer s.vault.Unlock()
	s.drop().release()
}

// drop lets go of the vault and returns the document, which the caller releases under s.vault. The key's own bytes
// belong to the age library and can only be dropped.
func (s *Server) drop() *lockedBytes {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc := s.doc
	s.doc, s.key, s.locked = nil, nil, true
	return doc
}

// watch locks the server once its socket is gone or another file, or, unless Config.ReplacedProgram defers
// that to the first refused client, its program was replaced while no handover is under way.
func (s *Server) watch() {
	path, err := s.cfg.Endpoint.Path()
	if err != nil {
		s.stop(LockSocketGone)
		return
	}
	var own os.FileInfo
	ownErr := errors.ErrUnsupported
	if socketFile {
		own, ownErr = os.Lstat(path)
		if ownErr != nil {
			s.stop(LockSocketGone)
			return
		}
	}
	ticker := time.NewTicker(s.watchEvery)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopped:
			return
		case <-ticker.C:
		}
		if s.cfg.ReplacedProgram == ReplacedLocksEarly && s.programState(TriggerWatch) == replacedLocked {
			return
		}
		if ownErr == nil {
			if now, err := os.Lstat(path); err != nil || !os.SameFile(own, now) {
				s.mu.Lock()
				handedOver := s.handingOver
				s.mu.Unlock()
				if !handedOver {
					s.stop(LockSocketGone)
				}
				return
			}
		}
	}
}

// The outcomes of programState.
const (
	replacedNot      = iota // the program is in place
	replacedHandover        // replaced while a handover is prepared or committed
	replacedLocked          // replaced with no handover: the server locked itself
)

// programState tells whether this process's program was replaced and locks the server if no handover
// would take the vault over; trigger says what asked. A program that cannot be told counts as replaced.
func (s *Server) programState(trigger LockTrigger) int {
	_, replaced, err := s.program()
	if err == nil && !replaced {
		return replacedNot
	}
	s.mu.Lock()
	handover := s.handingOver || s.pending != nil
	s.mu.Unlock()
	if handover {
		return replacedHandover
	}
	s.stopWith(LockEvent{Reason: LockProgramReplaced, Trigger: trigger})
	return replacedLocked
}

func (s *Server) requestTimeout() time.Duration {
	if s.cfg.RequestTimeout > 0 {
		return s.cfg.RequestTimeout
	}
	return DefaultRequestTimeout
}

func (s *Server) answer(code string, result any) response {
	resp := response{V: ProtocolVersion, App: s.cfg.Version, Error: code}
	if code == "" && result != nil {
		data, err := json.Marshal(result)
		if err != nil {
			resp.Error = codeFailed
		} else {
			resp.Result = data
		}
	}
	return resp
}

// serveConn answers the challenge and then the one request of a connection, within one deadline. The
// listener checked the peer before. A long operation calls returned before it sends its outcome.
func (s *Server) serveConn(conn net.Conn, returned func()) {
	locks := false
	defer func() {
		if !locks {
			_ = conn.Close()
		}
	}()
	if err := conn.SetDeadline(time.Now().Add(s.requestTimeout())); err != nil {
		return
	}
	var h hello
	if err := readMessage(conn, &h); err != nil {
		if errors.Is(err, ErrTooLarge) {
			_ = writeMessage(conn, s.answer(codeTooLarge, nil))
		}
		return
	}
	if h.V != ProtocolVersion || h.App != s.cfg.Version {
		_ = writeMessage(conn, s.answer(codeVersion, nil))
		return
	}
	if resp := s.solve(h.Challenge); writeMessage(conn, resp) != nil || resp.Error != "" {
		return
	}

	var req request
	if err := readMessage(conn, &req); err != nil {
		code := codeBadRequest
		if errors.Is(err, ErrTooLarge) {
			code = codeTooLarge
		}
		_ = writeMessage(conn, s.answer(code, nil))
		return
	}
	if req.V != ProtocolVersion || req.App != s.cfg.Version {
		_ = writeMessage(conn, s.answer(codeVersion, nil))
		return
	}
	if req.Op == OpHandover {
		s.serveHandover(conn, req.Body)
		return
	}
	if req.Long != nil {
		s.serveLong(conn, req, returned)
		return
	}
	if !s.begin() {
		_ = writeMessage(conn, s.answer(codeReplaced, nil))
		return
	}
	defer s.end()
	resp := s.dispatch(req)
	// A lock is answered after the server stopped, so a client told it is locked finds no listener.
	if req.Op == OpLock && resp.Error == "" {
		s.stop(LockCommand)
		locks = true
		go s.showEnd(conn)
	}
	if errors.Is(writeMessage(conn, resp), ErrTooLarge) {
		_ = writeMessage(conn, s.answer(codeTooLarge, nil))
	}
}

// showEnd leaves the connection of a lock open, so only the kernel closes it, with the process, and its end proves
// to the client that the process ended. A client in this process sees the end of Serve instead.
func (s *Server) showEnd(conn net.Conn) {
	defer conn.Close()
	if pid, err := localipc.PeerPID(conn); err == nil && pid == os.Getpid() {
		<-s.served
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	_, _ = io.Copy(io.Discard, conn) // until the client is gone; it sends nothing
}

// solve answers a client's challenge with the proof that this server holds the vault's key.
func (s *Server) solve(challenge []byte) response {
	s.mu.Lock()
	key := s.key
	handingOver, locked := s.handingOver, s.locked || s.stopping()
	s.mu.Unlock()
	switch {
	case handingOver:
		return s.answer(codeReplaced, nil)
	case locked || key == nil:
		return s.answer(codeLocked, nil)
	}
	proof, ok := solveChallenge(s.cfg.ProofLabel, key, challenge)
	if !ok {
		return s.answer(codeChallenge, nil)
	}
	resp := s.answer("", nil)
	resp.Proof = proof
	return resp
}

// begin counts a request as in flight unless a handover was committed: its answer would be lost to the
// successor. end counts it as answered.
func (s *Server) begin() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.handingOver {
		return false
	}
	s.inFlight++
	return true
}

func (s *Server) end() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inFlight--
}

// dispatch carries out one checked request, one of the application under s.vault.
func (s *Server) dispatch(req request) (resp response) {
	if s.stopping() {
		return s.answer(codeLocked, nil)
	}
	switch req.Op {
	case OpStatus:
		return s.status()
	case OpLock:
		return s.answer("", nil)
	}
	handler, ok := s.cfg.Handlers[req.Op]
	if !ok {
		return s.answer(codeUnknownOp, nil)
	}
	s.vault.Lock()
	defer s.vault.Unlock()
	if s.stopping() {
		return s.answer(codeLocked, nil)
	}
	defer func() {
		if recover() != nil {
			resp = s.answer(codeFailed, nil)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), s.requestTimeout())
	defer cancel()
	result, err := handler(ctx, &Held{s: s}, req.Body)
	if err != nil {
		return s.answer(errorCode(err), nil)
	}
	return s.answer("", result)
}

func (s *Server) status() response {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := statusResult{PID: os.Getpid(), LocksAt: s.locksAt, MemoryLocked: s.doc != nil && s.doc.locked}
	if s.running > 0 {
		st.LocksAt = s.nextLocksAt()
	}
	if !s.hardAt.IsZero() {
		at := s.hardAt
		st.UnlockEndsAt = &at
	}
	return s.answer("", st)
}

// errorCode is the code that answers a handler's error.
func errorCode(err error) string {
	var appErr *Error
	if errors.As(err, &appErr) && wordPattern.MatchString(appErr.Code) && !isKitCode(appErr.Code) {
		return appErr.Code
	}
	return codeFailed
}

// touch restarts the idle period, never past the hard deadline. The caller holds s.mu.
func (s *Server) touch() {
	s.locksAt = s.nextLocksAt()
	s.arm()
}

// nextLocksAt is the idle deadline from now, held back to the hard deadline. The caller holds s.mu.
func (s *Server) nextLocksAt() time.Time {
	at := time.Now().Add(s.cfg.IdleTimeout)
	if !s.hardAt.IsZero() && s.hardAt.Before(at) {
		return s.hardAt
	}
	return at
}
