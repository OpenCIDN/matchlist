// Package matchlist parses, matches and formats allowlist and blocklist files.
//
// A list only says whether a name such as "docker.io/library/nginx" is on it.
// Whether that allows or blocks the name is up to the caller.
package matchlist

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"unicode/utf8"
)

// List is a parsed list. It never changes after it is created, so it has no locks,
// and any number of goroutines can use it at the same time without any.
//
// Creating a List indexes its rules, so create it once and reuse it.
// The time of a Match then doesn't grow with the number of rules.
type List struct {
	lines   []line
	matcher matcher
}

// line is a line of a list file. A line with neither a rule nor a comment is blank.
type line struct {
	rule string
	// comment starts with '#', or is empty if there is none.
	comment string
}

// SyntaxError describes an invalid rule.
type SyntaxError struct {
	// Line is the 1-based line number, or the 1-based index of the rule for New.
	Line int
	Rule string
	Msg  string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("line %d: invalid rule %q: %s", e.Line, e.Rule, e.Msg)
}

// Parse parses the content of a list file.
//
// If any rules are invalid it returns no list, and an error that joins
// a *SyntaxError for each of them.
func Parse(data []byte) (*List, error) {
	text := strings.TrimPrefix(string(data), "\ufeff")
	var lines []line
	for _, s := range strings.Split(text, "\n") {
		lines = append(lines, splitLine(s))
	}
	return newList(lines)
}

// New returns the list of the given rules, which can't have comments.
func New(rules []string) (*List, error) {
	lines := make([]line, 0, len(rules))
	for _, rule := range rules {
		lines = append(lines, line{rule: strings.TrimSpace(rule)})
	}
	return newList(lines)
}

func newList(lines []line) (*List, error) {
	var errs []error
	for i, l := range lines {
		if l.rule == "" {
			continue
		}
		if msg := checkRule(l.rule); msg != "" {
			errs = append(errs, &SyntaxError{Line: i + 1, Rule: l.rule, Msg: msg})
		}
	}
	if len(errs) != 0 {
		return nil, errors.Join(errs...)
	}

	l := &List{lines: lines}
	l.matcher = newMatcher(l.Rules())
	return l, nil
}

// Match reports whether any rule matches name, which is a host
// optionally followed by a path, without a scheme.
// An empty list matches nothing.
func (l *List) Match(name string) bool {
	return l.matcher.match(name)
}

// Rules returns the rules in file order, without comments.
func (l *List) Rules() []string {
	var rules []string
	for _, line := range l.lines {
		if line.rule != "" {
			rules = append(rules, line.rule)
		}
	}
	return rules
}

// splitLine splits a line into its rule and comment.
// A '#' starts a comment at the start of the line or after white space.
func splitLine(s string) line {
	s = strings.TrimSpace(s)
	for i := range len(s) {
		if s[i] == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t') {
			return line{rule: strings.TrimSpace(s[:i]), comment: s[i:]}
		}
	}
	return line{rule: s}
}

// checkRule returns what is wrong with the rule, or "" if it is valid.
// Such rules would never match, which would leave a hole in a blocklist.
func checkRule(rule string) string {
	switch {
	case strings.ContainsAny(rule, " \t\r\n"):
		return "contains white space"
	case strings.Contains(rule, "#"):
		return "a comment needs a space before '#'"
	case strings.Contains(rule, "://"):
		return "must not have a scheme"
	}

	host, path, _ := strings.Cut(rule, "/")
	if strings.ContainsFunc(host, func(r rune) bool { return r >= utf8.RuneSelf }) {
		// Requests have the Punycode form, so the rule would never match.
		return "a host must be ASCII, use Punycode (xn--...)"
	}
	// The prefix length would be taken for a path.
	bits, _, _ := strings.Cut(path, "/")
	if _, _, err := net.ParseCIDR(host + "/" + bits); err == nil {
		return "CIDR is not supported"
	}
	name, _ := splitPort(host)
	switch {
	case name == "":
		return "has no host"
	case strings.Contains(name, "*"):
		return "'*' in a host is not supported"
	case name[0] == '.':
		return "a host must not start with '.'"
	}

	if path == "" {
		return fmt.Sprintf("has no path, use %q to match all of the host", host+"/**")
	}
	if strings.Contains("/"+path+"/", "//") {
		return "has an empty path segment, remove the extra '/'"
	}

	before, after, found := strings.Cut(path, "**")
	if found && strings.Contains(after, "*") {
		return "'*' is not supported after \"**\""
	}
	if after != "" && after[0] != '/' {
		return "\"**\" in a path must be at the end of a segment"
	}
	for i := range len(before) {
		if before[i] == '*' && i+1 != len(path) && path[i+1] != '/' {
			return "'*' in a path must be at the end of a segment"
		}
	}
	return ""
}
