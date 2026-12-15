// Package tcppeer tells which user of this host is at the other end of a TCP connection over loopback.
//
// A loopback port belongs to the whole host: every local user can connect to it, and TCP does not name the
// peer as a Unix socket or a named pipe does. UserID looks the connection up in the system's own tables and
// returns the user the system records for the peer's socket. What that user may do is the application's
// decision.
//
// The result is the user identifier in the form of os/user.User.Uid: the decimal user ID on Linux and macOS,
// the SID on Windows. Compare it with such a value, never with a name.
//
// Call UserID right after Accept and before reading or sending anything. A peer that has closed the
// connection by then cannot be identified. Windows does not distinguish a closed peer from one that only
// ended its sending side (a TCP half-close), so it identifies neither; Linux and macOS identify the latter.
//
// # Platforms
//
// Linux reads the socket's user from /proc/net/tcp and /proc/net/tcp6, and macOS from the sysctl
// net.inet.tcp.pcblist_n. Both name the user that created the socket, also for other users' sockets and
// without administrator rights. A macOS version that hides these tables or lays them out differently yields an
// error wrapping errors.ErrUnsupported.
//
// Windows names only the process that created the socket, so UserID reads the user from that process's token.
// The caller needs the right to query that process: a process always may for its own user, and LocalSystem
// may for ordinary processes of any user; another account, such as a service's virtual account or an
// administrator without the debug privilege, usually may not for other users and then gets an error.
//
// Other platforms return an error wrapping errors.ErrUnsupported.
//
// # Always enforced
//
// Every doubt is an error and never a user; the returned identifier is then empty. Errors other than those
// wrapping errors.ErrUnsupported wrap ErrNotLoopback or ErrUnidentified.
//
// Both addresses of the connection must be loopback addresses (ErrNotLoopback). An IPv4 address mapped into
// IPv6 counts as the IPv4 address.
//
// The peer's socket must be found under exactly the mirrored addresses and ports, be connected and still be
// open in a process. A socket that Linux lists without an owner, as after a close, shows the user ID 0 there
// and is refused instead of being taken for root. A user ID that the user namespace of this process cannot
// express is refused as well. After the lookup, the connection itself must still be established, so a later
// connection that reuses its addresses and ports is not mistaken for it. On Linux the table must also contain
// this end of the connection, so the table of another network namespace is not trusted.
//
// On Windows the process must have been created before the peer's socket, and the connection must still belong
// to the process ID after the process was opened, so a reused process ID does not name another user.
//
// The identifier belongs to the creator of the socket. A process can hand an open socket to another process
// or relay data for it, so the check does not protect against a user who cooperates with the peer, nor
// against root or an administrator.
//
// # Options
//
// The package has no options.
package tcppeer
