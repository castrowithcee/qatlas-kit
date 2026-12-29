package jobs

import (
	"slices"
	"sync"
	"time"
)

// Count is how far a job is.
type Count struct {
	// Total is what the job has to do, as far as it knows yet. Planned says that it knows all of it.
	Files, TotalFiles int
	Bytes, TotalBytes int64
	Planned           bool
	// Now is the path of the entry in work, or the line of a job that has Steps.
	Now string
	// Steps says that the job counts no files. Percent is then how much of its present step is done.
	Steps   bool
	Percent int
}

// Share is how much is done, from 0 to 1.
func (c Count) Share() float64 {
	if c.Steps {
		return float64(c.Percent) / 100
	}
	done, total := float64(c.Bytes), float64(c.TotalBytes)
	if total == 0 {
		done, total = float64(c.Files), float64(c.TotalFiles)
	}
	if total == 0 || !c.Planned {
		return 0
	}
	return min(max(done/total, 0), 1)
}

// Failure is an entry a job left out.
type Failure struct {
	Path string
	Err  error
}

// maxFailures is how many failures a job lists at most.
const maxFailures = 1000

// Progress takes how far a job is. Its methods are safe for concurrent use.
type Progress struct {
	mu       sync.Mutex
	count    Count
	failures []Failure
	said     []string
	// mark is when the speed was measured last, at markBytes.
	mark      time.Time
	markBytes int64
	speed     int64
}

// Plan adds to what the job has to do.
func (p *Progress) Plan(files int, bytes int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.count.TotalFiles += files
	p.count.TotalBytes += bytes
}

// Planned says that the job now knows everything it has to do.
func (p *Progress) Planned() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.count.Planned = true
}

// Work names the entry in work.
func (p *Progress) Work(path string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.count.Now = path
}

// Step is for a job that counts no files, such as one that follows another program: line says what it does now, and
// percent how much of that is done.
func (p *Progress) Step(line string, percent int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.count.Now, p.count.Steps, p.count.Percent, p.count.Planned = line, true, percent, true
}

// Restart forgets what was counted, before the same work begins again in another way.
func (p *Progress) Restart() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.count, p.markBytes = Count{}, 0
}

// File counts one entry as done.
func (p *Progress) File() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.count.Files++
}

// Add counts bytes as done, or takes them back where n is negative.
func (p *Progress) Add(n int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.count.Bytes += n
	if p.mark.IsZero() {
		p.mark = time.Now()
		p.markBytes = p.count.Bytes - n
	}
	if time.Since(p.mark) >= time.Second {
		p.measure()
		p.mark, p.markBytes = time.Now(), p.count.Bytes
	}
}

func (p *Progress) measure() {
	p.speed = max(int64(float64(p.count.Bytes-p.markBytes)/time.Since(p.mark).Seconds()), 0)
}

// Done is how many bytes are done.
func (p *Progress) Done() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.count.Bytes
}

// Fail notes an entry the job leaves out.
func (p *Progress) Fail(path string, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.failures) < maxFailures {
		p.failures = append(p.failures, Failure{path, err})
	}
}

// maxSaid is how many lines of output a job keeps.
const maxSaid = 200

// Say notes a line of output of the program the job follows.
func (p *Progress) Say(line string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.said = append(p.said, line)
	if len(p.said) > maxSaid {
		p.said = slices.Delete(p.said, 0, 1)
	}
}

// Failed reports whether the job left something out.
func (p *Progress) Failed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.failures) > 0
}

// output are the last lines of Say.
func (p *Progress) output() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.said)
}

func (p *Progress) read(running bool) (Count, int64, []Failure) {
	p.mu.Lock()
	defer p.mu.Unlock()
	speed := int64(0)
	if running && !p.mark.IsZero() {
		// Nothing measures while nothing moves.
		if time.Since(p.mark) > 3*time.Second {
			p.measure()
		}
		speed = p.speed
	}
	return p.count, speed, slices.Clone(p.failures)
}
