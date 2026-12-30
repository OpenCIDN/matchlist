package matchlist

import (
	"net"
	"strings"
)

// matcher is an index of rules. Building it takes time so that a match does not
// depend on the number of rules, only on the length of the name and
// on how many different lengths of prefixes there are to look up.
type matcher struct {
	all     bool    // there is a "*" rule
	anyHost pathSet // rules with a "*" host
	domains map[string][]hostRules
	// maxDomain is the length of the longest domain in domains.
	maxDomain int
}

// hostRules has the rules of a host with the same port.
type hostRules struct {
	port string // empty for any port
	// subOnly is whether the rules cover only the subdomains, not the host itself.
	subOnly bool
	paths   *pathSet
}

// newMatcher returns the index of rules, which must be valid.
func newMatcher(rules []string) *matcher {
	m := &matcher{domains: map[string][]hostRules{}}
	for _, rule := range rules {
		host, path, hasPath := strings.Cut(rule, "/")
		if host == "*" && !hasPath {
			m.all = true
			continue
		}
		m.pathsOf(parseHost(host)).add(path, hasPath)
	}
	return m
}

// pathsOf returns the paths of a host, and adds the host if it is new.
func (m *matcher) pathsOf(host hostKey) *pathSet {
	if host.name == "*" {
		return &m.anyHost
	}
	m.maxDomain = max(m.maxDomain, len(host.name))
	var paths *pathSet
	m.domains[host.name], paths = addHost(m.domains[host.name], host.port, host.subOnly)
	return paths
}

// hostKey is the parsed host of a rule.
type hostKey struct {
	name    string // "*" for any host
	port    string // empty for any port
	subOnly bool   // covers only the subdomains, not the host itself
}

func parseHost(host string) hostKey {
	if host == "*" {
		return hostKey{name: host}
	}
	name, port := splitPort(strings.ToLower(host))
	name, subOnly := strings.CutPrefix(strings.TrimPrefix(name, "*"), ".")
	return hostKey{name: name, port: port, subOnly: subOnly}
}

func addHost(hosts []hostRules, port string, subOnly bool) ([]hostRules, *pathSet) {
	for _, h := range hosts {
		if h.port == port && h.subOnly == subOnly {
			return hosts, h.paths
		}
	}
	paths := &pathSet{}
	return append(hosts, hostRules{port: port, subOnly: subOnly, paths: paths}), paths
}

func (m *matcher) match(name string) bool {
	if m.all {
		return true
	}
	host, path, hasPath := strings.Cut(name, "/")
	if m.anyHost.match(path, hasPath) {
		return true
	}

	host, port := splitPort(host)
	host = strings.ToLower(host)
	if matchHosts(m.domains[host], port, false, path, hasPath) {
		return true
	}
	// Skipping what is too long to be in domains keeps a huge host cheap.
	for i := max(0, len(host)-m.maxDomain-1); i < len(host); i++ {
		if host[i] == '.' && matchHosts(m.domains[host[i+1:]], port, true, path, hasPath) {
			return true
		}
	}
	return false
}

// matchHosts reports whether a rule in hosts matches.
// sub is whether the name is of a subdomain of the host.
func matchHosts(hosts []hostRules, port string, sub bool, path string, hasPath bool) bool {
	for _, h := range hosts {
		if (sub || !h.subOnly) && (h.port == "" || h.port == port) && h.paths.match(path, hasPath) {
			return true
		}
	}
	return false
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
