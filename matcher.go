package matchlist

import (
	"net"
	"strings"
)

// matcher is an index of rules. Building it takes time so that a match does not
// depend on the number of rules, only on the length of the name and
// on how many different lengths of prefixes there are to look up.
type matcher map[hostKey]*pathSet

// hostKey is the parsed host of a rule.
type hostKey struct {
	name string
	port string // empty for any port
}

func parseHost(host string) hostKey {
	name, port := splitPort(strings.ToLower(host))
	return hostKey{name: name, port: port}
}

// newMatcher returns the index of rules, which must be valid.
func newMatcher(rules []string) matcher {
	m := matcher{}
	for _, rule := range rules {
		host, path, hasPath := strings.Cut(rule, "/")
		key := parseHost(host)
		paths := m[key]
		if paths == nil {
			paths = &pathSet{}
			m[key] = paths
		}
		paths.add(path, hasPath)
	}
	return m
}

func (m matcher) match(name string) bool {
	host, path, hasPath := strings.Cut(name, "/")
	key := parseHost(host)
	if paths := m[key]; paths != nil && paths.match(path, hasPath) {
		return true
	}
	if key.port == "" {
		return false
	}
	paths := m[hostKey{name: key.name}]
	return paths != nil && paths.match(path, hasPath)
}

// splitPort splits a host into its name and its port, which is empty if there is none.
func splitPort(host string) (name, port string) {
	// SplitHostPort allocates an error if there is no port.
	if strings.IndexByte(host, ':') == -1 {
		return host, ""
	}
	name, port, err := net.SplitHostPort(host)
	if err != nil {
		return host, ""
	}
	return name, port
}
