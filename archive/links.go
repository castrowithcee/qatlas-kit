package archive

import (
	"io/fs"
	"path"
	"strings"
)

// stays reports whether the link name with the target link leads to a place in the unpacked folder, however a system
// follows it. It is false also where that cannot be told.
func (cat *catalog) stays(name, link string, windows bool) bool {
	if !mayStay(link, windows) {
		return false
	}
	// Windows may take ".." off the names, others off the folder a link before it leads to.
	if at := path.Join(path.Dir(name), link); at == ".." || strings.HasPrefix(at, "../") {
		return false
	}
	trail := []*node{cat.root}
	todo := append(strings.Split(path.Dir(name), "/"), strings.Split(link, "/")...)
	lost := false
	for links := 0; len(todo) > 0; {
		elem := todo[0]
		todo = todo[1:]
		switch {
		case elem == "" || elem == ".":
			continue
		case elem == "..":
			// A file system can know the way behind an unknown name, such as one in other letters.
			if lost || len(trail) == 1 {
				return false
			}
			trail = trail[:len(trail)-1]
			continue
		case lost:
			continue
		}
		next := trail[len(trail)-1].children[elem]
		switch {
		case next != nil && next.info.Mode.IsDir():
			trail = append(trail, next)
		case next != nil && next.info.Mode.Type() == fs.ModeSymlink:
			if links++; links > maxLinks || !mayStay(next.info.Link, windows) {
				return false
			}
			todo = append(strings.Split(next.info.Link, "/"), todo...)
		default:
			lost = true
		}
	}
	return true
}

func mayStay(link string, windows bool) bool {
	return link != "" && link[0] != '/' && !(windows && strings.ContainsAny(link, `\:`))
}
