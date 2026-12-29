package jobs

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"
)

// perHost is how many jobs may work on the same host at once. More only take turns on the same connection or disk.
const perHost = 2

// ErrStopped is what Spec.Run returns when the person stopped the job from within, such as in a question.
var ErrStopped = errors.New("stopped")

// State says how a job stands.
type State uint8

// The states of a job.
const (
	// Waiting jobs start as soon as the jobs before them leave their hosts free.
	Waiting State = iota
	Running
	Done
	// Failed jobs ended early or left something out, see Status.Err and Status.Failures.
	Failed
	Stopped
)

// Spec is the work of a job.
type Spec struct {
	// Title says what the job does, in the language in force at the time of the call.
	Title func() string
	// Hosts are the hosts it works on, "" for this device.
	Hosts []string
	// Run does the work until ctx ends and cleans up before it returns. A retry calls it again, and it then does only
	// what is left.
	Run func(ctx context.Context, p *Progress) error
	// Ended, where not nil, runs after every end of Run.
	Ended func(Status)
}

// ID names a job of a Queue.
type ID int

// Status is a job at one moment.
type Status struct {
	ID    ID
	Title func() string
	State State
	Count
	// Speed is in bytes per second.
	Speed int64
	// Err ended the job early.
	Err error
	// Failures are what the job left out.
	Failures []Failure
	// Said are the last lines of a program the job follows.
	Said           []string
	Started, Ended time.Time
}

// Active reports whether the job still has to end.
func (s Status) Active() bool { return s.State == Waiting || s.State == Running }

// CanRetry reports whether Retry does something.
func (s Status) CanRetry() bool { return s.State == Failed || s.State == Stopped }

type job struct {
	id             ID
	spec           Spec
	state          State
	err            error
	progress       *Progress
	stop           context.CancelFunc
	started, ended time.Time
}

func (j *job) active() bool { return j.state == Waiting || j.state == Running }

func (j *job) status() Status {
	s := Status{ID: j.id, Title: j.spec.Title, State: j.state, Err: j.err, Started: j.started, Ended: j.ended}
	s.Count, s.Speed, s.Failures = j.progress.read(j.state == Running)
	s.Said = j.progress.output()
	return s
}

// Queue runs jobs in the order they come, those for different hosts side by side. The zero value is ready, and its
// methods are safe for concurrent use.
type Queue struct {
	mu     sync.Mutex
	jobs   []*job
	last   ID
	closed bool
	// changed closes with the next change of a state.
	changed chan struct{}
	running sync.WaitGroup
}

// Add puts a job at the end.
func (q *Queue) Add(s Spec) ID {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.last++
	j := &job{id: q.last, spec: s, progress: &Progress{}}
	if q.closed {
		j.state = Stopped
	}
	q.jobs = append(q.jobs, j)
	q.next()
	return j.id
}

// next starts every waiting job whose hosts have room. The caller holds the lock.
func (q *Queue) next() {
	busy := map[string]int{}
	for _, j := range q.jobs {
		if j.state == Running {
			for _, h := range j.spec.Hosts {
				busy[h]++
			}
		}
	}
	for _, j := range q.jobs {
		if j.state != Waiting {
			continue
		}
		free := !slices.ContainsFunc(j.spec.Hosts, func(h string) bool { return busy[h] >= perHost })
		// A job that waits keeps its place before later ones.
		for _, h := range j.spec.Hosts {
			busy[h]++
		}
		if free {
			q.start(j)
		}
	}
	if q.changed != nil {
		close(q.changed)
		q.changed = nil
	}
}

func (q *Queue) start(j *job) {
	ctx, stop := context.WithCancel(context.Background())
	j.state, j.stop, j.started = Running, stop, time.Now()
	q.running.Go(func() {
		err := j.spec.Run(ctx, j.progress)
		q.mu.Lock()
		switch {
		case err != nil && (ctx.Err() != nil || errors.Is(err, ErrStopped)):
			j.state = Stopped
		case err != nil:
			j.state, j.err = Failed, err
		case j.progress.Failed():
			j.state = Failed
		default:
			j.state = Done
		}
		stop()
		j.ended = time.Now()
		status := j.status()
		q.next()
		q.mu.Unlock()
		if j.spec.Ended != nil {
			j.spec.Ended(status)
		}
	})
}

// Stop ends a job. One that runs cleans up first, so it stays active for a moment.
func (q *Queue) Stop(id ID) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if j := q.find(id); j != nil {
		halt(j)
		q.next()
	}
}

func halt(j *job) {
	switch j.state {
	case Waiting:
		j.state, j.ended = Stopped, time.Now()
	case Running:
		j.stop()
	}
}

// Retry lets a job that failed or was stopped do what is left.
func (q *Queue) Retry(id ID) {
	q.mu.Lock()
	defer q.mu.Unlock()
	j := q.find(id)
	if j == nil || q.closed || !j.status().CanRetry() {
		return
	}
	j.state, j.err, j.progress = Waiting, nil, &Progress{}
	q.next()
}

// Clear forgets the jobs that have ended.
func (q *Queue) Clear() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.jobs = slices.DeleteFunc(q.jobs, func(j *job) bool { return !j.active() })
	q.next()
}

func (q *Queue) find(id ID) *job {
	for _, j := range q.jobs {
		if j.id == id {
			return j
		}
	}
	return nil
}

// List is every job, the oldest first.
func (q *Queue) List() []Status {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]Status, len(q.jobs))
	for i, j := range q.jobs {
		out[i] = j.status()
	}
	return out
}

// Changed returns a channel that closes when a job comes, starts, ends or goes.
func (q *Queue) Changed() <-chan struct{} {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.changed == nil {
		q.changed = make(chan struct{})
	}
	return q.changed
}

// Close stops every job and waits at most wait for them to clean up.
func (q *Queue) Close(wait time.Duration) {
	q.mu.Lock()
	q.closed = true
	for _, j := range q.jobs {
		halt(j)
	}
	q.mu.Unlock()
	done := make(chan struct{})
	go func() {
		q.running.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(wait):
	}
}
