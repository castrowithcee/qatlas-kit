// Command changedtests prints the test functions that a diff against a base revision adds or changes, so a
// caller can run them repeatedly to catch unstable new tests. Run it in the root of a Go module:
//
//	changedtests <base>
//
// It prints one line per package, sorted by package path: "<package path>\t<Name>|<Name>|...". A pure
// deletion counts the lines on both sides of the cut as changed. At most 40 functions are printed. When the
// diff holds more, the rest is reported on standard error. The command only reads and needs git in PATH.
package main
