// Package jobs runs long work in the background, such as copying a tree, and tells how far it is.
//
// An application adds a Spec to a Queue and reads the Status of its jobs; Changed tells when to read again.
// Spec.Run reports through a Progress, ends when its context does and cleans up before it returns. Failed or
// stopped jobs can be retried.
//
// Jobs run as goroutines of the application with all its rights, and a panic in one ends the program. Paths,
// errors and the lines of Status.Said are passed on as given, so treat them as untrusted when showing them. Jobs
// live only as long as the process.
//
// # Always enforced
//
// At most two jobs work on the same host at once, and one that waits keeps its place before later ones. A job
// keeps at most 1000 failures and the last 200 lines of Say. After Close no job starts.
//
// # Options
//
// The package has no options: the zero Queue is ready, and a Spec describes the work of one job.
package jobs
