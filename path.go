package matchlist

import (
	"slices"
	"strings"
)

// pathSet is an index of the paths of the rules of a host.
type pathSet struct {
	exact    map[string]struct{}
	patterns *pathNode
}

// pathNode is a node of a tree of path patterns, with a level for each path segment.
// There is only one way to get to a node, so a match visits each at most once.
type pathNode struct {
	// next has the nodes after a literal segment, and nextPrefix those after
	// a segment that ends with '*', by the text before the '*'.
	next       map[string]*pathNode
	nextPrefix prefixMap[*pathNode]

	// last and lastPrefix are the same for the last segment of a pattern.
	last       map[string]struct{}
	lastPrefix prefixMap[struct{}]

	// rest has the texts after "**", by the text between the last '/' and the "**".
	rest prefixMap[*suffixSet]
}

func (s *pathSet) add(path string) {
	if !strings.Contains(path, "*") {
		if s.exact == nil {
			s.exact = map[string]struct{}{}
		}
		s.exact[path] = struct{}{}
		return
	}
	if s.patterns == nil {
		s.patterns = &pathNode{}
	}
	s.patterns.add(path)
}

func (s *pathSet) match(path string) bool {
	if _, ok := s.exact[path]; ok {
		return true
	}
	return s.patterns != nil && s.patterns.match(path, 0)
}

func (n *pathNode) add(pattern string) {
	n, last, suffix, deep := n.find(pattern)
	if deep {
		suffixes := n.rest.m[last]
		if suffixes == nil {
			suffixes = &suffixSet{m: map[string]struct{}{}}
			n.rest.set(last, suffixes)
		}
		suffixes.add(suffix)
	} else if prefix, wild := strings.CutSuffix(last, "*"); wild {
		n.lastPrefix.set(prefix, struct{}{})
	} else {
		if n.last == nil {
			n.last = map[string]struct{}{}
		}
		n.last[last] = struct{}{}
	}
}

// remove removes a pattern that was added. It leaves the lengths, which only
// costs lookups that find nothing.
func (n *pathNode) remove(pattern string) {
	n, last, suffix, deep := n.find(pattern)
	if deep {
		delete(n.rest.m[last].m, suffix)
	} else if prefix, wild := strings.CutSuffix(last, "*"); wild {
		delete(n.lastPrefix.m, prefix)
	} else {
		delete(n.last, last)
	}
}

// find returns the node for the last segment of the pattern, and adds it if it is new.
// If deep, the pattern has a "**", which is between last and suffix.
func (n *pathNode) find(pattern string) (node *pathNode, last, suffix string, deep bool) {
	pattern, suffix, deep = strings.Cut(pattern, "**")
	for {
		segment, after, found := strings.Cut(pattern, "/")
		if !found {
			return n, pattern, suffix, deep
		}
		pattern = after
		prefix, wild := strings.CutSuffix(segment, "*")
		var next *pathNode
		if wild {
			next = n.nextPrefix.m[prefix]
		} else {
			next = n.next[segment]
		}
		if next == nil {
			next = &pathNode{}
			if wild {
				n.nextPrefix.set(prefix, next)
			} else {
				if n.next == nil {
					n.next = map[string]*pathNode{}
				}
				n.next[segment] = next
			}
		}
		n = next
	}
}

// match reports whether a pattern under n matches path from the segment at start.
func (n *pathNode) match(path string, start int) bool {
	rest := path[start:]
	// A '*' or "**" at the end of a pattern needs at least one character.
	for _, l := range n.rest.lens {
		if l >= len(rest) {
			break
		}
		// The suffix can overlap with what is before it: "a/**/b" matches "a/b".
		if suffixes := n.rest.m[rest[:l]]; suffixes != nil {
			if _, ok := suffixes.find(path); ok {
				return true
			}
		}
	}

	end := strings.IndexByte(rest, '/')
	if end == -1 {
		if _, ok := n.last[rest]; ok {
			return true
		}
		for _, l := range n.lastPrefix.lens {
			if l >= len(rest) {
				break
			}
			if _, ok := n.lastPrefix.m[rest[:l]]; ok {
				return true
			}
		}
		return false
	}

	if next := n.next[rest[:end]]; next != nil && next.match(path, start+end+1) {
		return true
	}
	for _, l := range n.nextPrefix.lens {
		if l > end {
			break
		}
		if next := n.nextPrefix.m[rest[:l]]; next != nil && next.match(path, start+end+1) {
			return true
		}
	}
	return false
}

// prefixMap is a map with the distinct lengths of its keys in ascending order,
// to look up the prefixes of a string.
type prefixMap[V any] struct {
	m    map[string]V
	lens []int
}

func (p *prefixMap[V]) set(prefix string, v V) {
	if p.m == nil {
		p.m = map[string]V{}
	}
	p.m[prefix] = v
	p.lens = insertLen(p.lens, len(prefix))
}

// suffixSet is a set with the distinct lengths of its items in ascending order.
type suffixSet struct {
	m    map[string]struct{}
	lens []int
}

func (s *suffixSet) add(suffix string) {
	s.m[suffix] = struct{}{}
	s.lens = insertLen(s.lens, len(suffix))
}

// find returns the shortest item that path ends with.
func (s *suffixSet) find(path string) (suffix string, ok bool) {
	for _, l := range s.lens {
		if l > len(path) {
			break
		}
		suffix = path[len(path)-l:]
		if _, ok := s.m[suffix]; ok {
			return suffix, true
		}
	}
	return "", false
}

func insertLen(lens []int, l int) []int {
	if i, found := slices.BinarySearch(lens, l); !found {
		return slices.Insert(lens, i, l)
	}
	return lens
}
