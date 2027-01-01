package lowpriority

import (
	"runtime"
	"sync"
	"testing"
)

func level(t *testing.T) int {
	t.Helper()
	l, err := Level()
	if err != nil {
		t.Error(err)
	}
	return l
}

// TestOnlyTheGoroutineItself looks at other goroutines while some are low and after those have ended.
func TestOnlyTheGoroutineItself(t *testing.T) {
	usual := level(t)
	others := func(when string) {
		var all sync.WaitGroup
		for range 64 {
			all.Go(func() {
				for range 20 {
					if got := level(t); got != usual {
						t.Errorf("%s another goroutine has level %d instead of %d", when, got, usual)
					}
					runtime.Gosched()
				}
			})
		}
		all.Wait()
	}
	var ready, low sync.WaitGroup
	end := make(chan struct{})
	for range 8 {
		ready.Add(1)
		low.Go(func() {
			Thread()
			first := level(t)
			ready.Done()
			<-end
			if again := level(t); first <= usual || again != first {
				t.Errorf("the level is %d and then %d, usual is %d", first, again, usual)
			}
			// A goroutine that a low one starts is not low.
			low.Go(func() {
				if got := level(t); got != usual {
					t.Errorf("the next goroutine has level %d instead of %d", got, usual)
				}
			})
		})
	}
	ready.Wait()
	others("meanwhile")
	close(end)
	low.Wait()
	others("afterwards")
}
