package jobs

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/internal/testwait"
)

func until(t *testing.T, q *Queue, id ID, want State) Status {
	t.Helper()
	var s Status
	testwait.Until(t, 5*time.Second, "the state of a job", func() bool {
		for _, one := range q.List() {
			if one.ID == id {
				s = one
			}
		}
		return s.State == want
	})
	return s
}

func wait(ctx context.Context, _ *Progress) error { <-ctx.Done(); return ctx.Err() }

func TestJobsShareAHost(t *testing.T) {
	var q Queue
	defer q.Close(time.Second)
	a, b := q.Add(Spec{Hosts: []string{"web", ""}, Run: wait}), q.Add(Spec{Hosts: []string{"web"}, Run: wait})
	third, other := q.Add(Spec{Hosts: []string{"db", "web"}, Run: wait}), q.Add(Spec{Hosts: []string{"db"}, Run: wait})
	until(t, &q, a, Running)
	until(t, &q, b, Running)
	until(t, &q, other, Running)
	until(t, &q, third, Waiting)
	q.Stop(a)
	until(t, &q, a, Stopped)
	until(t, &q, third, Running)
}

func TestEndsAndRetry(t *testing.T) {
	var q Queue
	boom := errors.New("boom")
	tries := 0
	ended := make(chan Status, 4)
	id := q.Add(Spec{Ended: func(s Status) { ended <- s }, Run: func(_ context.Context, p *Progress) error {
		tries++
		p.Plan(2, 10)
		p.Planned()
		p.Add(5)
		p.File()
		switch tries {
		case 1:
			return boom
		case 2:
			p.Fail("/x", boom)
		case 3:
			return ErrStopped
		}
		return nil
	}})
	for _, want := range []State{Failed, Failed, Stopped, Done} {
		s := <-ended
		if s.State != want || s.Share() != 0.5 || s.CanRetry() != (want != Done) || (s.Err != nil) != (tries == 1) {
			t.Fatalf("got %+v, want state %d", s, want)
		}
		q.Retry(id)
	}
	q.Clear()
	if n := len(q.List()); n != 0 {
		t.Errorf("%d jobs stay", n)
	}
}

func TestCloseWaitsForCleanup(t *testing.T) {
	var q Queue
	cleaned := false
	id := q.Add(Spec{Run: func(ctx context.Context, _ *Progress) error {
		<-ctx.Done()
		time.Sleep(20 * time.Millisecond)
		cleaned = true
		return ctx.Err()
	}})
	changed := q.Changed()
	until(t, &q, id, Running)
	q.Close(testwait.Scaled(5 * time.Second))
	if !cleaned {
		t.Error("Close did not wait")
	}
	<-changed
	if q.Add(Spec{Run: wait}); q.List()[1].State != Stopped {
		t.Error("a closed queue starts jobs")
	}
}

func TestSpeed(t *testing.T) {
	p := &Progress{}
	p.Add(1000)
	p.mark = p.mark.Add(-2 * time.Second)
	p.Add(1000)
	if _, speed, _ := p.read(true); speed < 900 || speed > 1000 {
		t.Errorf("got %d", speed)
	}
	p.mark = p.mark.Add(-10 * time.Second)
	if _, speed, _ := p.read(true); speed != 0 {
		t.Errorf("got %d while nothing moves", speed)
	}
}
