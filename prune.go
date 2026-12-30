package matchlist

import "strings"

// Prune returns the list without the rules that another rule covers, such as
// "docker.io/library/*" if there is "docker.io/**". The result matches the same names.
//
// The comment on the line of a removed rule is removed with it. Other comments are kept.
// Of repeated rules, the first with a comment is kept, or the first if none has one.
//
// Rules that only several others cover together are kept, as may be a few unusual
// patterns, such as "a.io/**/x" if there is "a.io/*/**".
func (l *List) Prune() *List {
	removed := findCovered(l.lines)
	var lines []line
	for i, line := range l.lines {
		if !removed[i] {
			lines = append(lines, line)
		}
	}
	p := &List{lines: lines}
	p.matcher = newMatcher(p.Rules())
	return p
}

// findCovered returns the indexes of the lines with a rule that another covers.
func findCovered(lines []line) map[int]bool {
	removed := map[int]bool{}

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
			removed[first] = true
			kept[r] = i
		} else {
			removed[i] = true
		}
	}

	// Going backwards keeps the first of rules that cover each other.
	index := newMatcher(texts)
	for i := len(rules) - 1; i >= 0; i-- {
		r := rules[i]
		// A host without a port covers the same host with one.
		anyPort := index[hostKey{name: r.host.name}]
		covered := r.host.port != "" && anyPort != nil && anyPort.covers(r.path)

		if patterns := index[r.host].patterns; !covered && patterns != nil {
			if strings.Contains(r.path, "*") {
				// A rule must not cover itself. A removed one stays out,
				// so that one of the rules that cover each other is left.
				patterns.remove(r.path)
				covered = patterns.covers(parsePattern(r.path), 0)
				if !covered {
					patterns.add(r.path)
				}
			} else {
				covered = patterns.match(r.path, 0)
			}
		}
		if covered {
			removed[kept[r]] = true
		}
	}
	return removed
}

// covers reports whether a path in s matches every path that path, which can be a pattern, does.
func (s *pathSet) covers(path string) bool {
	if !strings.Contains(path, "*") {
		return s.match(path)
	}
	return s.patterns != nil && s.patterns.covers(parsePattern(path), 0)
}

// pathPattern is a parsed path pattern.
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

// covers reports whether a pattern under n matches every path that q does,
// from the segment of q at depth. It follows match, with a segment of q that
// can end with a '*' in place of one of a path.
//
// It can miss some if q has a "**" where a pattern under n still has segments.
func (n *pathNode) covers(q pathPattern, depth int) bool {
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
		if suffixes := n.rest.m[prefix[:l]]; suffixes != nil && suffixes.match(q.end) {
			return true
		}
	}

	if isDir {
		if next := n.next[segment]; next != nil && next.covers(q, depth+1) {
			return true
		}
		for _, l := range n.nextPrefix.lens {
			if l > len(prefix) {
				break
			}
			if next := n.nextPrefix.m[prefix[:l]]; next != nil && next.covers(q, depth+1) {
				return true
			}
		}
		return false
	}

	if q.deep {
		return false
	}
	if _, ok := n.last[segment]; ok {
		return true
	}
	for _, l := range n.lastPrefix.lens {
		if l > longest {
			break
		}
		if _, ok := n.lastPrefix.m[prefix[:l]]; ok {
			return true
		}
	}
	return false
}
