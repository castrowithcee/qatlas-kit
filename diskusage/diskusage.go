package diskusage

import (
	"cmp"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// maxNodes is how many entries a count holds on its own. Beyond that the smallest ones are added up.
var maxNodes = 200_000

// Usage holds what the entries below a folder take, also while it is still counted. Its methods are safe for concurrent
// use.
type Usage struct {
	mu   sync.Mutex
	root *node
	// nodes counts those of the tree. Entries below limit are added up, see prune.
	nodes  int
	limit  int64
	status Status
}

// Status says how far a count is and what it rests on.
type Status struct {
	// Entries is how many were counted, and Unreadable how many folders or files could not be, so that every sum with
	// one of them is only the least.
	Entries, Unreadable int
	// Sizes says that for some entries only the size of the file was known and not the room it takes.
	Sizes bool
	// Space is the room on the file system, all zero where the host does not tell.
	Space fsys.Space
}

// Entry is what one entry of a folder takes with all it holds.
type Entry struct {
	// Name is empty for the sum of the smaller ones, which are Count.
	Name  string
	Count int
	Used  int64
	Dir   bool
	// Unreadable says that the entry itself could not be read, and Partly that something in it or itself could not.
	Unreadable, Partly bool
}

// Folder is one folder of a count with its entries, the largest first.
type Folder struct {
	Used    int64
	Partly  bool
	Entries []Entry
}

// node is an entry. used and unread are sums with everything below it.
type node struct {
	name   string
	parent *node
	// kids is nil for what holds nothing.
	kids       map[string]*node
	dir        bool
	used       int64
	unreadable bool
	unread     int
	// waiting counts what is still open: the node itself and the folders in it. Until then it stays in the tree.
	waiting int
	// small adds up entries that have no node.
	small struct {
		count, unread int
		used          int64
	}
}

// New returns an empty count. Read fills it.
func New() *Usage { return &Usage{root: &node{dir: true, waiting: 1}, nodes: 1} }

// Status returns how far the count is.
func (u *Usage) Status() Status {
	u.mu.Lock()
	defer u.mu.Unlock()
	s := u.status
	s.Unreadable = u.root.unread
	return s
}

// Folder returns the folder at name, relative to the root and "" for the root itself. It reports false for what has no
// node.
func (u *Usage) Folder(name string) (Folder, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	n := u.find(name)
	if n == nil || !n.dir {
		return Folder{}, false
	}
	out := Folder{Used: n.used, Partly: n.unread > 0}
	for _, k := range n.kids {
		out.Entries = append(out.Entries, Entry{Name: k.name, Count: 1, Used: k.used, Dir: k.dir, Unreadable: k.unreadable, Partly: k.unread > 0})
	}
	slices.SortFunc(out.Entries, func(a, b Entry) int { return cmp.Or(cmp.Compare(b.Used, a.Used), cmp.Compare(a.Name, b.Name)) })
	if n.small.count > 0 {
		out.Entries = append(out.Entries, Entry{Count: n.small.count, Used: n.small.used, Partly: n.small.unread > 0})
	}
	return out, true
}

// Remove takes the entry at name out, such as after it was deleted.
func (u *Usage) Remove(name string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	n := u.find(name)
	if n == nil || n.parent == nil {
		return
	}
	delete(n.parent.kids, n.name)
	u.nodes -= n.count()
	n.parent.add(-n.used, -n.unread)
}

// find is the node at name, or nil. The caller holds the lock, as for everything below.
func (u *Usage) find(name string) *node {
	n := u.root
	if name == "" {
		return n
	}
	for part := range strings.SplitSeq(name, "/") {
		if n = n.kids[part]; n == nil {
			return nil
		}
	}
	return n
}

// path is the place of n below the root.
func (n *node) path() string {
	if n.parent == nil {
		return ""
	}
	return path.Join(n.parent.path(), n.name)
}

func (n *node) count() int {
	sum := 1
	for _, k := range n.kids {
		sum += k.count()
	}
	return sum
}

// add takes more into n and everything above it.
func (n *node) add(used int64, unread int) {
	for ; n != nil; n = n.parent {
		n.used += used
		n.unread += unread
	}
}

// put adds an entry of n. One that takes less than the limit and waits for nothing gets no node, and then put returns
// nil.
func (u *Usage) put(n *node, name string, used int64, dir bool) *node {
	n.add(used, 0)
	if !dir && used < u.limit {
		n.small.count++
		n.small.used += used
		return nil
	}
	k := &node{name: name, parent: n, dir: dir, used: used}
	if n.kids == nil {
		n.kids, n.dir = map[string]*node{}, true
	}
	n.kids[name] = k
	if dir {
		k.waiting = 1
		n.waiting++
	}
	u.nodes++
	return k
}

// miss marks what could not be read.
func (n *node) miss() {
	if !n.unreadable {
		n.unreadable = true
		n.add(0, 1)
	}
}

// done ends the waiting of n for itself or for one of its folders.
func (n *node) done() {
	for ; n != nil; n = n.parent {
		if n.waiting--; n.waiting > 0 {
			return
		}
	}
}

// prune makes room where there are too many nodes: it adds the smallest entries up in their folder, until half of the
// nodes are left.
func (u *Usage) prune() {
	if u.nodes <= maxNodes {
		return
	}
	for u.nodes > maxNodes/2 && u.limit <= u.root.used {
		u.limit = max(2*u.limit, 4096)
		u.trim(u.root)
	}
}

func (u *Usage) trim(n *node) {
	for name, k := range n.kids {
		if k.waiting > 0 || k.used >= u.limit {
			u.trim(k)
			continue
		}
		n.small.count++
		n.small.used += k.used
		if k.unread > 0 {
			n.small.unread++
		}
		u.nodes -= k.count()
		delete(n.kids, name)
	}
}
