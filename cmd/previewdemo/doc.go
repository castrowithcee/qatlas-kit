// Command previewdemo shows a local file in the browser to try the preview building block. It is a
// workbench, not a program to install; start it from a checkout of the module:
//
//	go run ./cmd/previewdemo [-port n] [-safe] [-no-reload] <file>
//
// The folder of the file is what the browser can see. The program prints an address that works once and the
// line for ~/.ssh/config for a browser on another machine, and serves until ctrl+c. Scripts of a page run
// and may reach the Internet unless -safe is given; -port sets the loopback port, 0 picks a free one. An
// open page reloads when its files change unless -no-reload is given. The program uses the public API of the
// kit only, as a tool built on it would.
package main
