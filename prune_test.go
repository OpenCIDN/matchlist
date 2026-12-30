package matchlist

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func TestPrune(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"path", "a.io/x/*\na.io/**\na.io/x/y\na.io", "a.io/**\na.io\n"},
		{"star is one level", "a.io/x/*\na.io/x/y\na.io/x/y/z\na.io/x", "a.io/x/*\na.io/x/y/z\na.io/x\n"},
		{"star in the middle", "a.io/*/y\na.io/x/y\na.io/x*/y\na.io/x/z", "a.io/*/y\na.io/x/z\n"},
		{"star needs a character", "a.io/ab*\na.io/ab\na.io/abc", "a.io/ab*\na.io/ab\n"},
		{"suffix", "a.io/**/e\na.io/x/y/e\na.io/x/**/e\na.io/*/e\na.io/x/*", "a.io/**/e\na.io/x/*\n"},
		{"any host", "*/**/e\na.io/x/e\nb.io/x/**/y/e\nb.io/x/f", "*/**/e\nb.io/x/f\n"},
		{"subdomain", "a.io/**\nb.a.io/x\n*.a.io/x/*\nxa.io/x", "a.io/**\nxa.io/x\n"},
		{"only subdomains", "*.a.io/**\na.io/x\nb.a.io/x", "*.a.io/**\na.io/x\n"},
		{"port", "a.io/**\na.io:80/x\nb.io:80/**\nb.io/x\nb.io:81/x\nb.io:80/y", "a.io/**\nb.io:80/**\nb.io/x\n"},
		{"everything", "a.io/x\n* # all\nb.io\n*/**", "* # all\n"},
		{"repeat keeps a comment", "a.io/x\na.io/x # c\na.io/x # d\nA.io/x", "a.io/x # c\n"},
		{"comments", "# one\na.io/** # c\n\n# two\na.io/x # gone\nb.io/x # d", "# one\na.io/** # c\n\n# two\nb.io/x # d\n"},
		{"cover each other", "a.io/**\na.io/**\na.io/x**", "a.io/**\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, err := Parse([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			var b strings.Builder
			for _, line := range l.Prune().lines {
				b.WriteString(strings.TrimSpace(line.rule+" "+line.comment) + "\n")
			}
			if got := b.String(); got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

// randomRule returns a rule from few parts, so that rules often cover each other.
func randomRule(r *rand.Rand) string {
	pick := func(s ...string) string { return s[r.IntN(len(s))] }
	rule := pick("*", "a.io", "b.a.io", "*.a.io", "*.b.a.io", "io", "a.io:80", "*.a.io:80", "b.a.io:80")
	for range r.IntN(4) {
		rule += "/" + pick("a", "b", "ab", "", "*", "a*", "ab*", "**", "a**", "**/a", "**/a/b")
	}
	return rule
}

func TestPruneMatchesTheSame(t *testing.T) {
	// All names of up to 4 segments.
	var names []string
	for _, host := range []string{"io", "a.io", "b.a.io", "c.b.a.io", "a.io:80", "b.a.io:80", "x.y", "a.io:81"} {
		level := []string{host}
		for range 4 {
			names = append(names, level...)
			var next []string
			for _, name := range level {
				for _, segment := range []string{"", "a", "b", "ab", "abb"} {
					next = append(next, name+"/"+segment)
				}
			}
			level = next
		}
	}

	r := rand.New(rand.NewPCG(1, 2))
	pruned := 0
	for range 1500 {
		var rules []string
		for range 2 + r.IntN(5) {
			if rule := randomRule(r); checkRule(rule) == "" {
				rules = append(rules, rule)
			}
		}
		l, err := New(rules)
		if err != nil {
			t.Fatal(err)
		}
		p := l.Prune()
		pruned += len(rules) - len(p.Rules())
		for _, name := range names {
			if want, got := l.Match(name), p.Match(name); got != want {
				t.Fatalf("%q pruned to %q: Match(%q) = %v, want %v", rules, p.Rules(), name, got, want)
			}
		}
		if again := p.Prune(); !slices.Equal(again.Rules(), p.Rules()) {
			t.Fatalf("%q pruned to %q, then to %q", rules, p.Rules(), again.Rules())
		}
	}
	if pruned < 500 {
		t.Errorf("only %d rules were pruned, too few to check", pruned)
	}
}

func FuzzPrune(f *testing.F) {
	f.Add("a.io/**\na.io/x/*\n*.a.io/x", "a.io/x/y")
	f.Fuzz(func(t *testing.T, list, name string) {
		l, err := Parse([]byte(list))
		if err != nil {
			return
		}
		p := l.Prune()
		for _, name := range append(l.Rules(), name) {
			if want, got := l.Match(name), p.Match(name); got != want {
				t.Fatalf("%q pruned to %q: Match(%q) = %v, want %v", list, p.Rules(), name, got, want)
			}
		}
	})
}

func BenchmarkPrune(b *testing.B) {
	l, err := New(benchRules(50000))
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		l.Prune()
	}
}
