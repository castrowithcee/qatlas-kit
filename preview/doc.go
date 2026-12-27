// Package preview shows the files of one folder in the browser of the user, also from another machine
// through an SSH port forward.
//
// Listen binds the server, Serve runs it and URL returns the address of one file. LocalForward returns the
// line for ~/.ssh/config. The server ends with the context of Serve or with Close and then frees its port.
// If the port named in Options is taken, Listen fails with ErrPortInUse and uses no other one.
//
// The application hands in the folder as an fs.FS. Files are read at every request, so a change shows
// after a reload. An open file that is an io.Seeker answers Range requests, which PDF viewers and video use.
// A folder shows its index.html, else 404, never a listing. Relative links, "../" and links from "/" work
// within the root.
//
// An open page reloads shortly after a file changes that it shows or includes. While a page is connected the
// server asks about once a second for size and modification time of the files the open pages got, one query
// after the other; without an open page it asks nothing. A source that implements BatchStatFS is asked for
// all files at once, any other one with fs.Stat per file. An error reloads nothing, a missing file is waited
// for, and a source that hangs stops only the reload. A page stays as it is when the server ends, and a
// hidden tab catches up when it is shown.
//
// The views differ in how they reload. The normal view appends a script of the server to an HTML file, also
// next to the scripts of the page. The safe view sends the file unchanged and keeps its sandbox; HTML, like
// SVG, PDF and pictures in both views, appears in a page of the server that holds it in a frame and reloads
// the frame. When a link in that frame is followed, the address bar stays at the first page. A client that
// does not send Sec-Fetch-Dest: document gets the file itself, without reload.
//
// No reload happens for an HTML file in the normal view that forbids inline scripts or requests to the server
// with a meta element or ends inside an open script or comment, for HTML in UTF-16, for other types opened by
// their own address, such as a video, for a file that was missing when the page loaded, in a browser that does
// not show Server-Timing to a page, and for files beyond the limits below.
//
// The file system must not leave its root through links, which is the contract of the application; for a
// local folder use the FS of an os.Root, not os.DirFS. A link within the root is followed as the file
// system follows it, also one that points to a hidden file.
//
// Not protected: in the normal view a malicious page can read every visible file of the folder and send it
// elsewhere. In the safe view a link the person clicks still leads elsewhere, and a browser may open a
// connection, without a request, to a host a page names, such as in a preconnect hint. Other programs of
// the same user are not kept out; a program that serves another port on localhost receives the cookie from
// the browser, as cookies are not separated by port.
//
// The safe view sandboxes HTML and SVG documents, so a PDF embedded inside an HTML page does not show there,
// while the PDF opened by its own address does.
//
// # Always enforced
//
// The server binds 127.0.0.1 and ::1 to the same port and no other address. It refuses a Host header other
// than localhost, 127.0.0.1 or [::1] with any port, which stops DNS rebinding and allows a port forward.
//
// Every request needs the cookie or an unused one-time key, both with at least 128 random bits and
// compared in constant time. The address URL returns works once: the server sets the cookie, which is
// HttpOnly, SameSite=Strict, Path=/ and carries the port of the Host header in its name, and redirects to
// the path of the file. At most 64 unused keys are kept. Only GET and HEAD are answered, and HEAD does not
// use up a key.
//
// A path with a part that starts with a dot gives 404, except the event stream of the server under
// /.preview/, which needs the cookie like any file and names only files the server serves. At most 32 streams
// are open, each for at most 256 files. The spellings under which Windows reaches a name with a leading dot
// give 404 too: ":", "\", a dot or a space at the end of a part and short names such as ENV~1, so a file
// named like one is not served. So do an encoded slash, an empty part and control characters.
//
// A request with a Service-Worker header is refused. Responses carry Cache-Control: no-store, nosniff, a
// same-origin referrer policy and a same-origin resource policy, and other sites cannot embed them. The
// type is fixed by extension, application/octet-stream for an unknown one; a text file is declared UTF-8
// only if it is valid UTF-8. Headers are bounded in size and time, an idle connection is closed, and each
// write has a deadline, so a large file is bounded by progress and not by its total time.
//
// # Options
//
//   - Options.Files: the folder to show. It is required.
//   - Options.View: Safe allows the styles, pictures and fonts of the folder and no script of a page, no
//     request to another address and no form. Normal allows scripts and the Internet. Default: Safe.
//   - Options.Port: the loopback port. Default: 0, a free port.
//   - Options.NoReload: true keeps open pages as they are when files change. Default: false, they reload.
package preview
