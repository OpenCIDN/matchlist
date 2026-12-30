package matchlist

import (
	"fmt"
	"strings"
)

// Prune returns the list without the rules that another rule covers, such as
// "docker.io/library/*" if there is "docker.io/**". The result matches the same names.
//
// The comment on the line of a removed rule is removed with it. Other comments are kept.
// Of repeated rules, the first with a comment is kept, or the first if none has one.
//
// Rules that only several others cover together are kept, as may be a few unusual
// patterns, such as "a.io/**/x" if there is "a.io/*/**".
func (l *List) Prune() *List {
	covered := findCovered(l.lines)
	var lines []line
	for i, line := range l.lines {
		if _, ok := covered[i]; !ok {
			lines = append(lines, line)
		}
	}
	p := &List{lines: lines}
	p.matcher = newMatcher(p.Rules())
	return p
}

// Redundant is a rule that another rule covers.
type Redundant struct {
	Line int // 1-based, as in SyntaxError
	Rule string
	// ByLine and By are the rule that covers it, which is not redundant itself.
	ByLine int
	By     string
}

func (r Redundant) String() string {
	return fmt.Sprintf("line %d: rule %q is covered by %q on line %d", r.Line, r.Rule, r.By, r.ByLine)
}

// Redundant returns the rules that Prune removes, in file order.
func (l *List) Redundant() []Redundant {
	covered := findCovered(l.lines)
	var redundant []Redundant
	for i, line := range l.lines {
		by, ok := covered[i]
		if !ok {
			continue
		}
		// The rule may have been covered by one that turned out to be covered too.
		for next, ok := covered[by]; ok; next, ok = covered[by] {
			by = next
		}
		redundant = append(redundant, Redundant{Line: i + 1, Rule: line.rule, ByLine: by + 1, By: l.lines[by].rule})
	}
	return redundant
}

// findCovered returns the indexes of the lines with a rule that another covers,
// with the index of the line of the other, which can be covered too.
func findCovered(lines []line) map[int]int {
	covered := map[int]int{}

	type pruneRule struct {
		host hostKey
		path string
	}
	kept := map[pruneRule]int{} // the line of each rule without its repeats
	var rules []pruneRule
	var texts []string
	for i, line := range lines {
		if line.rule == "" {
			continue
		}
		host, path, _ := strings.Cut(line.rule, "/")
		r := pruneRule{host: parseHost(host), path: path}
		if first, ok := kept[r]; !ok {
			kept[r] = i
			rules = append(rules, r)
			texts = append(texts, line.rule)
		} else if lines[first].comment == "" && line.comment != "" {
			covered[first] = i
			kept[r] = i
		} else {
			covered[i] = first
		}
	}

	// Going backwards keeps the first of rules that cover each other.
	index := newMatcher(texts)
	for i := len(rules) - 1; i >= 0; i-- {
		r := rules[i]
		pattern := parsePattern(r.path)

		// A host without a port covers the same host with one.
		if anyPort := (hostKey{name: r.host.name}); r.host.port != "" && index[anyPort] != nil {
			by, ok := r.path, false
			if _, ok = index[anyPort].exact[r.path]; !ok && index[anyPort].patterns != nil {
				by, ok = index[anyPort].patterns.covers(pattern, 0)
			}
			if ok {
				covered[kept[r]] = kept[pruneRule{host: anyPort, path: by}]
				continue
			}
		}

		patterns := index[r.host].patterns
		if patterns == nil {
			continue
		}
		isPattern := strings.Contains(r.path, "*")
		if isPattern {
			// A rule must not cover itself. A removed one stays out,
			// so that one of the rules that cover each other is left.
			patterns.remove(r.path)
		}
		if by, ok := patterns.covers(pattern, 0); ok {
			covered[kept[r]] = kept[pruneRule{host: r.host, path: by}]
		} else if isPattern {
			patterns.add(r.path)
		}
	}
	return covered
}

// pathPattern is a parsed path pattern, or a path without a '*'.
type pathPattern struct {
	// dirs has the segments that a '/' follows, before any "**".
	dirs []string
	// last is the last segment, or what is between the last '/' and the "**".
	last string
	deep bool // whether there is a "**"
	// end is what all paths that match end with.
	end string
}

func parsePattern(path string) pathPattern {
	before, _, deep := strings.Cut(path, "**")
	segments := strings.Split(before, "/")
	n := len(segments) - 1
	return pathPattern{
		dirs: segments[:n],
		last: segments[n],
		deep: deep,
		end:  path[strings.LastIndexByte(path, '*')+1:],
	}
}

// covers returns a pattern under n that matches every path that q does, from the
// segment of q at depth. It follows match, with a segment of q that can end
// with a '*' in place of one of a path.
//
// It can miss some if q has a "**" where a pattern under n still has segments.
func (n *pathNode) covers(q pathPattern, depth int) (pattern string, ok bool) {
	segment, isDir := q.last, false
	if depth < len(q.dirs) {
		segment, isDir = q.dirs[depth], true
	}
	prefix, wild := strings.CutSuffix(segment, "*")

	// A '*' or "**" at the end of a pattern needs at least one character after the prefix.
	longest := len(prefix)
	if !wild && !isDir && !q.deep {
		longest--
	}
	for _, l := range n.rest.lens {
		if l > longest {
			break
		}
		if suffixes := n.rest.m[prefix[:l]]; suffixes != nil {
			if suffix, ok := suffixes.find(q.end); ok {
				return prefix[:l] + "**" + suffix, true
			}
		}
	}

	if isDir {
		if next := n.next[segment]; next != nil {
			if pattern, ok := next.covers(q, depth+1); ok {
				return segment + "/" + pattern, true
			}
		}
		for _, l := range n.nextPrefix.lens {
			if l > len(prefix) {
				break
			}
			if next := n.nextPrefix.m[prefix[:l]]; next != nil {
				if pattern, ok := next.covers(q, depth+1); ok {
					return prefix[:l] + "*/" + pattern, true
				}
			}
		}
		return "", false
	}

	if q.deep {
		return "", false
	}
	if _, ok := n.last[segment]; ok {
		return segment, true
	}
	for _, l := range n.lastPrefix.lens {
		if l > longest {
			break
		}
		if _, ok := n.lastPrefix.m[prefix[:l]]; ok {
			return prefix[:l] + "*", true
		}
	}
	return "", false
}
