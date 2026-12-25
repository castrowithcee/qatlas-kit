package archive

import (
	"slices"
	"sync"
)

// Cache keeps what is expensive to read again from an archive: up to 64 MiB of files of at most 16 MiB each, and the
// place in a packed tar archive for who reads one entry after the other. Its zero value is empty and ready for use. It is
// safe for concurrent use.
type Cache struct {
	mu sync.Mutex
	// contents are the latest entries that had to be unpacked, the last used one last.
	contents []kept
	// parked is a tar stream between two entries.
	parked *tarStream
}

type kept struct {
	node *node
	data []byte
}

const (
	// keepOne is how large an entry may be to be kept, keepAll how much is kept.
	keepOne = 16 << 20
	keepAll = 64 << 20
)

func (c *Cache) content(n *node) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, k := range c.contents {
		if k.node == n {
			c.contents = append(slices.Delete(c.contents, i, i+1), k)
			return k.data
		}
	}
	return nil
}

func (c *Cache) keep(n *node, data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.contents = append(slices.DeleteFunc(c.contents, func(k kept) bool { return k.node == n }), kept{n, data})
	total := 0
	for i, k := range slices.Backward(c.contents) {
		if total += cap(k.data); total > keepAll {
			c.contents = slices.Delete(c.contents, 0, i+1)
			break
		}
	}
}

// park keeps t for a later entry, without the open file.
func (c *Cache) park(t *tarStream) {
	t.src.file, t.src.ctx = nil, nil
	c.mu.Lock()
	defer c.mu.Unlock()
	c.parked = t
}

// resume returns a stream of cat that has not passed n, or nil.
func (c *Cache) resume(cat *catalog, n *node, src *source) *tarStream {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := c.parked
	if t == nil || t.cat != cat || t.next > n.index {
		return nil
	}
	c.parked = nil
	t.src.file, t.src.ctx = src.file, src.ctx
	return t
}
