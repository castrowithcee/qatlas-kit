// Package vaultproc keeps an unlocked vault in a hardened background process of its own, so later
// invocations of the application use it without asking for the passphrase again.
//
// # Start
//
// After the vault was unlocked, by a person or with its machine key, Start runs the application's hidden
// subcommand as a detached background process and hands it the vault's key and document (vault.Snapshot)
// through an inherited descriptor of package background. The key is a vault.Key of either kind: hybrid for a
// vault this version of the kit created, X25519 for one an earlier version created. That subcommand calls Run.
// Run hardens the process with localipc.Harden and only then asks for the state, which Start does not send
// before. It reads the state, overwrites what it read, and listens on the application's localipc.Endpoint; a
// second process for the same channel reports running and ends. SocketBase derives the socket name from the
// vault's path. The document is held outside the Go heap and locked into memory where the system allows it
// (Status.MemoryLocked tells), and it is overwritten when the process locks. The key's own bytes belong to the
// age library and are only dropped.
//
// # Channel
//
// Every connection carries two exchanges, each one line of JSON: the challenge and its proof, then one request
// and its answer; a long operation goes on in frames after its answer. A Client challenges the process that
// listens: it sends a fresh nonce encrypted to the vault's recipient, and the process answers with a hash of
// what it decrypted, never the plaintext. The application supplies the proof label that prefixes the hash
// (Config.ProofLabel and Client.ProofLabel); it separates the proof from any other use of the nonce's hash.
//
// The kit answers OpStatus and OpLock itself, whatever else runs. Every other operation is the application's:
// Config.Handlers maps its names to HandlerFunc, which holds up every other one, reads the held document through
// Held and may replace it. Only a handler that calls Held.Touch and a long operation restart the idle period, so
// the application decides which requests count as use.
//
// ErrTooLarge tells that a message exceeds MaxMessage. If it is the request, the operation did not run. If it is
// the result, the operation did run, and only its result is lost. Data of any size takes a long operation.
//
// Client.Lock succeeds only once the process ended. The process never closes the connection of a lock itself, so
// the kernel closes it with the process, and no process id is trusted for it. The program must therefore end the
// process when Run returned. A client in the process that serves gets the end of Serve instead, when the vault is
// overwritten. While a predecessor still runs long operations after a handover, the process ends only after it, so
// Lock covers both. If the end is not seen within 10 s or before the context ends, Lock fails with ErrNotEnded. On
// Windows the named pipe exists until the process ended, so a call made meanwhile waits for that or its timeout.
//
// # Long operations
//
// Config.LongOperations maps names to operations that take their time, such as a call to another service. They
// run next to each other and to every other request, each on a connection of its own, and reach the held vault
// only in the short sections of LongSession.Vault. A section holds up handlers and other sections as a handler
// does. Every operation belongs to a group of Config.LongGroups, which bounds how many run at once and how long.
//
// Client.CallLong announces only the name, the size of the request and the time its context has left. The
// process accepts once a slot is free, and only then the client sends the request. The handler runs only after
// the whole request and the client's word to run it arrived. While it runs, both sides send data in frames of
// at most MaxFrame, so files of any size pass in pieces: LongCall and LongSession are an io.Reader and an
// io.Writer. A side sends only a few frames ahead of the other side's reads and then waits, so a side that
// has much to send must not leave the data of the other one unread.
//
// The client tells what a failure means. An error that matches ErrNotBegun means that the operation did not
// run and will not, so the caller may run it again. Once the client asked the process to run the operation,
// only the process itself rules that out; everything else matches ErrOutcomeUnknown: a connection that broke,
// the end of the time or the context, a lock, a panic and a handler's error without a code of its own. The kit
// never runs such an operation again. Only the end of the data (io.EOF) and an *Error are outcomes the handler
// itself reported.
//
// The operation's time is the shorter one of LongGroup.MaxDuration and the time the caller has left, and it
// starts with the acceptance. Its context ends with that time, when the caller cancels or its connection ends,
// and when the process locks. Read and Write of its session return with it, and nothing the handler writes afterwards
// is sent. A frame that was begun then and the outcome still have 2 s to reach a caller that reads. A slot is free
// again only when the handler returned and the outcome was sent, so a handler must return soon after its context
// ended. A handover does not wait for operations; see below what becomes of them.
//
// The idle period starts anew when the handler of a long operation starts, does not run while one runs, and starts
// anew when the last one ended. Status.LocksAt then tells when the process would lock if the operation ended now.
// The maximum unlock time goes on and locks the process while operations run.
//
// A lock ends every wait for a slot and every transfer as not begun, and no operation begins a section after it. It
// waits at most 5 s for the running operations; then Serve returns without those that ignore the end of their
// context. If such an operation is outside of a section, OnLock runs and the vault is overwritten as ever. If it is
// within one, or a handler still runs, the vault is in use: OnLock does not run, Serve returns ErrHook if there is
// one, and Held gives out nothing more. The document is then overwritten only when that section ended; if the
// process ends first, the system frees the memory without that. A lock waits for short requests as long as they
// take unless a long operation made it give up. A caller that is slow to read the outcome of its operation does not hold
// up OnLock or the end of the vault, only the return of Serve, within the same 5 s.
//
// # Handover
//
// On Linux and macOS an update can hand the vault over to the program it installs. NewReplacement returns the
// hooks for selfupdate.Client.BeforeReplace and AfterReplace. Before the program is replaced, the process
// reads the release files itself, verifies them (HandoverConfig), asks HandoverConfig.Older whether the release
// is older than the running program and then the user's setting whether to hand over; once the program is
// replaced, it checks that the program at its own path is the one of the release, starts it with
// HandoverConfig.SuccessorArgs, hands it its state as Start does and then moves the channel
// to it with localipc.HandOver. Where the application changed its endpoint, a successor takes the vault over
// from a process that serves the earlier one and runs its own handover; it serves nothing before that process
// handed over. A successor started by an earlier version of the application receives that version's state
// format. The state carries the key as its age text (vault.Key.Text), and the successor tells its kind by the
// prefix, so ProtocolVersion stays 1 and a process holding an X25519 key hands it over like a hybrid one. A key
// with a previous key (vault.Key.Previous) carries it on a second line, which a successor of an earlier
// version refuses rather than drop it.
// After an install without a handover, the application can find and end a process that still serves the
// earlier endpoint with localipc's Endpoint.Holder and EndHolder. A handover reports its result as a
// HandoverResult, with a HandoverReason when none happened. A client reads each refusal as a *HandoverError,
// and ReplacementResult.Reason names the reason of every OutcomeLocked.
//
// # Long operations across a handover
//
// A commit first answers the short requests that were read. Then it takes the state between two sections of
// LongSession.Vault, so the successor gets what a section changed as a whole; a section that does not end within
// the time of one request makes the handover fail. From there on LongSession.Vault returns ErrHandedOver. An
// operation that has not begun is refused with ErrReplaced as not begun, and CallLong asks the successor.
//
// Once the successor has the channel, the predecessor serves nobody. It overwrites the vault at once and only lets
// its operations go on, each for the LongGroup.Drain of its group, within its own time and the maximum unlock time.
// An operation whose Drain is zero or over ends with ErrHandedOver, which its caller finds under
// ErrOutcomeUnknown. The predecessor ends with its last operation, and at the latest 5 s after the contexts of all of
// them ended. OnLock runs just before that, since the operations may use the state it overwrites; the vault is out of
// its reach then. If no operation runs at the handover, OnLock runs at once and still reaches it. If the handover
// fails, the operations end with the lock, not before.
//
// Both processes stay connected until the predecessor ended. The end of the successor also ends the predecessor's
// operations: a lock, the idle period, the maximum unlock time, a crash. The idle period is the successor's and does
// not wait for the predecessor's operations. The end of the predecessor, a crash included, changes nothing for the
// successor. The program must end the process when Run returned, because the end of the connection is what tells the
// successor.
//
// There are never more than two processes. A successor that prepares a handover of its own first ends the operations
// its predecessor still runs, with ErrHandedOver and before their Drain is over, and waits for its end. If that takes
// longer than 10 s, the handover fails and both lock.
//
// Over the connection an operation of the predecessor hands data to the successor (LongSession.TellSuccessor), such
// as a secret it renewed and can no longer store, even in the 5 s after its context ended with ErrHandedOver.
// Config.OnPredecessorData takes it there. An operation of the successor asks whether the predecessor is still busy
// with something the application names (LongSession.PredecessorBusy, answered by Config.Busy). No error and false
// means that it is not, and also that its last data was taken: it said so, it ended, or there never was one. Without
// an answer the result is true and an error.
//
// A predecessor of a release without long operations has no such connection and needs none: it answered every request
// before it handed over. The other way round, a newer program built with such a release of the kit does not start as
// a successor, and the process locks.
//
// # Always enforced
//
// Secrets reach the process only through the inherited descriptor and only after it hardened itself, never
// through arguments, the environment or a file. A message is one line within MaxMessage, a handover state
// within MaxState, and one connection within one deadline, DefaultRequestTimeout unless Config.RequestTimeout
// or Client.Timeout set another. Only a long operation outlives that deadline, within the limits of its group,
// and it passes the same checks of both sides before it is announced. Both lines of the first exchange carry
// ProtocolVersion and the application's Config.Version, and either side refuses another version. The listener
// checks every client's user and program before anything is read. A Client checks the process that listens
// with localipc.CheckHardened and then challenges it, and sends nothing else before both checks passed. A
// process that fails them, or stays silent, is refused with a *localipc.PeerError that names its process id.
// The proof label must be non-empty and equal on both sides, and the kit has no default, so two applications
// never share one; a client without one sends nothing. Answers carry fixed codes only, never anything a
// request sent. OpStatus, OpLock and OpHandover cannot be registered as handler names, and an *Error whose
// code is a code of the kit answers with the code of ErrFailed.
//
// The process checks the length of every frame, the announced size of a request and what arrives of it before
// it reserves memory for it. A request that stalls between two frames for longer than that deadline loses its
// slot, a caller waits for a slot no longer than the shorter one of LongGroup.MaxDuration and its own time, and
// the number of waiting callers is limited. The kit catches a panic of a handler, long or not, answers with the
// code of ErrFailed and quotes nothing of it; a panic in a goroutine a handler started ends the process. The
// process overwrites the request of a long operation and the data its client sent once the operation ended,
// however it ended.
//
// The process locks itself, overwrites what it holds and ends: after Config.IdleTimeout without a touch or a
// long operation, at the end of the maximum unlock time counted from the unlock, on OpLock, on a stop signal,
// when its socket is gone or replaced, and when its program was replaced without a handover under way.
// Config.IdleTimeout must be positive, and the kit sets no default. A process whose program was replaced
// refuses every client, and the first refused client locks it. The first cause is the reason of a lock. The
// process overwrites what it holds even if a hook fails or panics; Serve then returns ErrHook, which carries
// nothing of the hook's error. The one exception is a long operation that ignores a lock within a section, as
// described there. No application can extend the 5 s a lock waits for long operations.
//
// The connection of a handover is an unnamed socket pair that only the predecessor and the successor hold, the
// program the predecessor verified and started itself. No client and no other process can connect to it. Both sides
// accept only the few kinds of frames it carries, check every length before they reserve memory, carry out one
// request at a time and overwrite the data afterwards. Anything else ends the predecessor. Data is at most
// MaxSuccessorData, a name at most MaxBusyName bytes long. Without that connection every operation ends with the
// handover.
//
// A handover verifies the release signature, the archive's checksum and the program in it, and checks at the
// commit that the program at its own path is the one of the release. The successor keeps the unlock time and
// the lock time of its predecessor and the shorter maximum, so a handover never extends an unlock. The kit
// reads at most 256 MiB of the release archive and hashes at most that much of the installed program, and a
// file over the limit locks with HandoverTooLarge. It hands over only forward: an older release
// (HandoverOlder) locks, and so does one whose version HandoverConfig.Older cannot tell (HandoverNotVerified);
// an equal version is allowed. Every failure locks, and so do a rollback, a user's
// setting that asks for it, a process without HandoverConfig, and Windows, which has no handover. A request
// refused because another handover is under way (HandoverBusy) or the process is locking reports nothing.
// A predecessor that still runs operations keeps the maximum unlock time itself.
// Each phase of a handover is bounded by HandoverTimeout. A state translated by RunOptions.DecodeEarlier
// is rejected without a key, without a lock time or with a negative maximum, and Run validates the Config in
// full.
//
// The process protects the vault against accidental reading by other processes of the same user and
// against secrets in files, history and the process list. It does not protect against a deliberate
// attacker with the user's rights or with administrator rights; see localipc and vault for the limits of
// the channel and the hardening. On Linux another program of the same user cannot read the state through /proc
// while the process starts, provided ptrace_scope is at least 1; background names the limits of the handover on
// the other systems. A predecessor of an earlier version still sends its state at once through a pipe, which
// such a program can open until the successor hardened itself.
//
// # Options
//
//   - Config.MaxUnlock: the longest the process stays unlocked from State.UnlockedAt, whatever touches it.
//     Default: no limit.
//   - Config.RequestTimeout: bounds each connection, and of a long operation each step before its handler runs
//     except the wait for a slot. Default: DefaultRequestTimeout.
//   - Client.Timeout: bounds one call on the client side, and of Client.CallLong only the connection and the
//     checks, of Client.Lock only the request. Default: DefaultRequestTimeout.
//   - Config.LongOperations: the long operations by name. Default: none.
//   - LongOperation.MaxRequest: the largest request of the operation in bytes. Default: DefaultLongRequest.
//   - Config.LongGroups: the groups the long operations name. Default: none, and an operation that names no
//     group of it is invalid.
//   - LongGroup.Slots: how many operations of the group run at once. Default: DefaultLongSlots.
//   - LongGroup.MaxDuration: the longest time of one operation of the group, and of the wait for a slot.
//     Default: DefaultLongDuration.
//   - LongGroup.MaxWaiting: how many callers may wait for a slot of the group before further ones are refused
//     with ErrBusy. Default: DefaultLongWaiting.
//   - LongGroup.Drain: how long an operation of the group may go on in this process after a handover. Default: it
//     ends with the handover.
//   - Config.Handover: lets the process hand the vault over to a successor started from the program an update
//     installed. Default: every handover request locks the process.
//   - HandoverConfig.Older: tells whether a verified release is older than the running program. Required with
//     Config.Handover; without it the Config is invalid.
//   - HandoverConfig.MaxFileSize: lowers the limit of the release archive and of the installed program the
//     process reads and hashes, never raises it. Default: 256 MiB.
//   - Config.OnHandover: is told the result of every handover this process prepared, after a successor took
//     the vault over and before the client is answered, and after a failed handover locked the process and
//     before the client is told. It reaches the vault through Held, runs alone, and must be short. Default:
//     nothing is called.
//   - Config.Busy: tells the successor whether an operation this process still runs is busy with a name. Default:
//     the successor learns that it is unknown.
//   - Config.OnPredecessorData: takes the data the predecessor sends. It reaches the vault through Held, runs alone,
//     and must be short. Default: the predecessor gets ErrUnknownOperation.
//   - Config.OnLock: overwrites state the application derived from the vault. It runs once for every lock of a
//     process that served, after the requests in flight ended and before the process overwrites what it holds,
//     except where a long operation ignored the lock and the vault is still in use, or where long operations ran on
//     after a handover and the vault is overwritten already. It says why in a LockEvent:
//     LockIdle, LockMaxUnlock, LockCommand, LockClosed (Close, a stop signal, the end of Run's context),
//     LockSocketGone, LockProgramReplaced (LockEvent.Trigger tells whether the watch or a refused client found
//     it), LockHandedOver, LockHandoverFailed with the reason of the handover, LockHandoverDeclined or
//     LockListenerFailed. Default: nothing is called, and a process that never served calls nothing either way.
//   - Config.ReplacedProgram: ReplacedLocksOnClient makes only the first refused client lock a process whose
//     program was replaced without a handover and leaves the watch of the socket on. Default:
//     ReplacedLocksEarly, the process also finds the replacement itself within seconds and locks without a
//     client.
//   - RunOptions.Successor: starts the process as the successor of a running vault process, as
//     HandoverConfig.SuccessorArgs ask. Default: a first start.
//   - RunOptions.Earlier: with Successor, the channel of a vault process of an earlier version that served the
//     vault under another endpoint, taken over with the checks and limits of
//     localipc.ListenOptions.Earlier. Default: no earlier channel.
//   - RunOptions.DecodeEarlier: with Successor, translates a state in an earlier format of the application,
//     only when the kit's own format does not parse. Default: only the kit's own format is read.
//   - RunOptions.Configure: forms the Config and the Earlier endpoint from the key once the state is read, for
//     settings the application keeps encrypted under that key. Both hooks run after the process is hardened
//     and report a failure without its text; Run overwrites the bytes it read and listens only if both
//     succeed. Default: the embedded Config and Earlier are used as given.
package vaultproc
