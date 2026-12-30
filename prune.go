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

// pruneRule is a rule that is not a repeat.
type pruneRule struct {
	line    int
	host    hostKey
	path    string
	hasPath bool
	pattern pathPattern // only if isPattern
}

func (r *pruneRule) isPattern() bool {
	return strings.Contains(r.path, "*")
}

// pruneGroup has the rules with the same host.
type pruneGroup struct {
	paths    pathSet
	patterns []*pruneRule
}

// findCovered returns the indexes of the lines with a rule that another covers.
func findCovered(lines []line) map[int]bool {
	removed := map[int]bool{}

	type ruleKey struct {
		host    hostKey
		path    string
		hasPath bool
	}
	first := map[ruleKey]*pruneRule{}
	var rules []*pruneRule
	for i, line := range lines {
		if line.rule == "" {
			continue
		}
		host, path, hasPath := strings.Cut(line.rule, "/")
		key := ruleKey{host: parseHost(host), path: path, hasPath: hasPath}
		if r := first[key]; r != nil {
			if lines[r.line].comment == "" && line.comment != "" {
				removed[r.line] = true
				r.line = i
			} else {
				removed[i] = true
			}
			continue
		}
		r := &pruneRule{line: i, host: key.host, path: path, hasPath: hasPath}
		if r.isPattern() {
			r.pattern = parsePattern(path)
		}
		first[key] = r
		rules = append(rules, r)
	}

	if all := first[ruleKey{host: hostKey{name: "*"}}]; all != nil {
		for _, r := range rules {
			removed[r.line] = r != all
		}
		return removed
	}

	groups := map[hostKey]*pruneGroup{}
	for _, r := range rules {
		g := groups[r.host]
		if g == nil {
			g = &pruneGroup{}
			groups[r.host] = g
		}
		g.paths.add(r.path, r.hasPath)
		if r.isPattern() {
			g.patterns = append(g.patterns, r)
		}
	}

	// Going backwards keeps the first of rules that cover each other.
	for i := len(rules) - 1; i >= 0; i-- {
		r := rules[i]
		for _, host := range r.host.coveredBy() {
			if g := groups[host]; g != nil && g.covers(host, r, removed) {
				removed[r.line] = true
				break
			}
		}
	}
	return removed
}

// covers reports whether a rule of g other than r covers r, given that host,
// the host of g, covers the host of r.
func (g *pruneGroup) covers(host hostKey, r *pruneRule, removed map[int]bool) bool {
	if r.isPattern() {
		for _, p := range g.patterns {
			// Skipping removed rules makes sure that one of those that cover each other is left.
			if p != r && !removed[p.line] && p.pattern.covers(r.pattern) {
				return true
			}
		}
		return false
	}
	if host != r.host {
		return g.paths.match(r.path, r.hasPath)
	}
	// Repeats are gone, so only a pattern can cover a path on the same host.
	return r.hasPath && g.paths.patterns != nil && g.paths.patterns.match(r.path, 0)
}

// coveredBy returns the hosts that cover all names that h does, including h.
func (h hostKey) coveredBy() []hostKey {
	hosts := []hostKey{{name: "*"}}
	if h.name == "*" {
		return hosts
	}
	add := func(name string, subOnly bool) {
		hosts = append(hosts, hostKey{name: name, subOnly: subOnly})
		if h.port != "" {
			hosts = append(hosts, hostKey{name: name, port: h.port, subOnly: subOnly})
		}
	}
	add(h.name, false)
	if h.subOnly {
		add(h.name, true)
	}
	for i := range len(h.name) {
		if h.name[i] == '.' {
			add(h.name[i+1:], false)
			add(h.name[i+1:], true)
		}
	}
	return hosts
}

// pathPattern is a parsed path pattern.
type pathPattern struct {
	// dirs has the segments that a '/' follows, before any "**".
	dirs []string
	// last is the last segment, or what is between the last '/' and the "**".
	last string
	// deep is whether there is a "**", and suffix is what follows it.
	deep   bool
	suffix string
}

func parsePattern(path string) pathPattern {
	before, suffix, deep := strings.Cut(path, "**")
	segments := strings.Split(before, "/")
	n := len(segments) - 1
	return pathPattern{dirs: segments[:n], last: segments[n], deep: deep, suffix: suffix}
}

// covers reports whether p matches every path that q does.
// It can miss some if q has a "**" where p still has segments.
func (p pathPattern) covers(q pathPattern) bool {
	if len(p.dirs) > len(q.dirs) {
		return false
	}
	for i, dir := range p.dirs {
		if !segmentCovers(dir, q.dirs[i]) {
			return false
		}
	}

	if !p.deep {
		if q.deep || len(p.dirs) != len(q.dirs) {
			return false
		}
		// A '*' at the end needs at least one character, unlike one before a '/'.
		return segmentCovers(p.last, q.last) && p.last != q.last+"*"
	}

	// What q always ends with has to end with the suffix of p.
	end := q.suffix
	if !q.deep {
		end = strings.Join(append(q.dirs[:len(q.dirs):len(q.dirs)], q.last), "/")
		end = end[strings.LastIndexByte(end, '*')+1:]
	}
	if !strings.HasSuffix(end, p.suffix) {
		return false
	}

	// The "**" of p needs at least one character after p.last.
	if len(p.dirs) < len(q.dirs) {
		return strings.HasPrefix(strings.TrimSuffix(q.dirs[len(p.dirs)], "*"), p.last)
	}
	prefix, wild := strings.CutSuffix(q.last, "*")
	return strings.HasPrefix(prefix, p.last) && (wild || q.deep || prefix != p.last)
}

// segmentCovers reports whether segment p, which can end with a '*', matches all that q does.
func segmentCovers(p, q string) bool {
	if prefix, wild := strings.CutSuffix(p, "*"); wild {
		return strings.HasPrefix(q, prefix)
	}
	return p == q
}
