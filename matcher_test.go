package matchlist

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestMatchMany checks rules that share parts of the index.
func TestMatchMany(t *testing.T) {
	l, err := New([]string{
		"a.io/x/y",
		"a.io/x/*/z",
		"a.io/x*/w",
		"a.io/x/ab*",
		"a.io/x/a**/t",
		"a.io:80/port/**",
		"a.io:81/port/one",
		"*.a.io/sub/**",
		"b.a.io/b",
		"*/any",
		"c.io",
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{
		"a.io/x/y":           true,
		"a.io/x/y/z":         true,
		"a.io/x/q/z":         true,
		"a.io/x/q/q":         false,
		"a.io/x/w":           true,
		"a.io/x2/w":          true,
		"a.io/y/w":           false,
		"a.io/x/abc":         true,
		"a.io/x/ab":          false,
		"a.io/x/a/b/c/t":     true,
		"a.io/x/b/c/t":       false,
		"a.io:80/port/one":   true,
		"a.io:80/port/two":   true,
		"a.io:81/port/one":   true,
		"a.io:81/port/two":   false,
		"a.io/port/one":      false,
		"a.io/sub/x":         false,
		"c.b.a.io/sub/x":     true,
		"c.b.a.io/b":         true,
		"c.a.io/b":           false,
		"c.b.a.io:80/port/x": true,
		"other.io/any":       true,
		"other.io:80/any":    true,
		"other.io/any/x":     false,
		"c.io":               true,
		"c.io/x":             false,
		"other.io":           false,
		"":                   false,
	} {
		if got := l.Match(name); got != want {
			t.Errorf("Match(%q) = %v, want %v", name, got, want)
		}
	}
}

// TestConcurrentUse lets the race detector check that using a list never writes to it.
func TestConcurrentUse(t *testing.T) {
	l, err := New(benchRules(100))
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				if !l.Match("docker.io/org1/image1") || l.Match("docker.io/org1/other") {
					t.Error("wrong match")
				}
			}
			l.Rules()
			l.Format()
			l.Prune()
		}()
	}
	wg.Wait()
}

func TestHugeName(t *testing.T) {
	l, err := New(benchRules(10))
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	for _, name := range []string{
		strings.Repeat(".", 1<<20) + "/a",
		"docker.io/" + strings.Repeat("a/", 1<<20),
	} {
		if l.Match(name) {
			t.Error("matched")
		}
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("took %v", d)
	}
}

func benchRules(n int) []string {
	rules := []string{"registry.k8s.io/**", "*/**/blocked", "docker.io/*/nginx"}
	for i := range n {
		rules = append(rules, fmt.Sprintf("docker.io/org%d/image%d", i%100, i), fmt.Sprintf("host%d.io/org/*", i))
	}
	return rules
}

func BenchmarkMatch(b *testing.B) {
	names := []struct{ name, value string }{
		{"exact", "docker.io/org1/image1"},
		{"pattern", "registry.k8s.io/kube/proxy"},
		{"miss", "docker.io/org1/other"},
	}
	for _, n := range []int{10, 1000, 100000} {
		rules := benchRules(n / 2)
		l, err := New(rules)
		if err != nil {
			b.Fatal(err)
		}
		for _, name := range names {
			b.Run(fmt.Sprintf("%d/%s", n, name.name), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					l.Match(name.value)
				}
			})
		}
	}
}

func BenchmarkNew(b *testing.B) {
	rules := benchRules(50000)
	for b.Loop() {
		if _, err := New(rules); err != nil {
			b.Fatal(err)
		}
	}
}
