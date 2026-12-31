package matchlist

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestMatch(t *testing.T) {
	tests := []struct {
		rule, name string
		want       bool
	}{
		{"docker.io/library/nginx", "docker.io/library/nginx", true},
		{"docker.io/library/nginx", "docker.io/library/nginx2", false},
		{"docker.io/library/nginx", "docker.io/library", false},
		{"docker.io/library/*", "docker.io/library/nginx", true},
		{"docker.io/library/*", "docker.io/library/a/b", false},
		{"docker.io/library/ng*", "docker.io/library/nginx", true},
		{"docker.io/*/nginx", "docker.io/library/nginx", true},
		{"docker.io/**", "docker.io/a/b/c", true},
		{"docker.io/**", "docker.io", false},
		{"docker.io/**", "quay.io/a", false},
		{"docker.io/**", "Docker.IO/a", true},
		{"docker.io/**/nginx", "docker.io/a/b/nginx", true},
		{"docker.io/**", "sub.docker.io/a", false},
		{"docker.io/**", "notdocker.io/a", false},
		{"localhost:5000/**", "localhost:5000/a", true},
		{"localhost:5000/**", "localhost:5001/a", false},
		{"127.0.0.1/**", "127.0.0.1/a", true},
		{"docker.io/**", "docker.io/", false},
		{"docker.io/a/**/b", "docker.io/a/b", true},
		{"docker.io/a/*/b", "docker.io/a/b", false},
		{"docker.io/library/ng*", "docker.io/library/ng", false},
		{"docker.io/**", "docker.io:443/a", true},
		{"docker.io:443/**", "docker.io/a", false},
		{"xn--bcher-kva.io/**", "XN--bcher-kva.io/a", true},
	}
	for _, tt := range tests {
		l, err := Parse([]byte(tt.rule + " # comment"))
		if err != nil {
			t.Errorf("Parse(%q): %v", tt.rule, err)
			continue
		}
		if got := l.Match(tt.name); got != tt.want {
			t.Errorf("%q matches %q = %v, want %v", tt.rule, tt.name, got, tt.want)
		}
	}
}

func TestParse(t *testing.T) {
	l, err := Parse([]byte("\ufeff# docker.io/commented\r\n\r\nb.io/** # MIT | https://b.io/#x\r\n  a.io/x\t#y"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := l.Rules(), []string{"b.io/**", "a.io/x"}; !slices.Equal(got, want) {
		t.Errorf("Rules() = %q, want %q", got, want)
	}
	if l.Match("docker.io/commented") {
		t.Error("matched a commented rule")
	}
}

func TestEmptyMatchesNothing(t *testing.T) {
	for _, s := range []string{"", "\n", "# only a comment"} {
		l, err := Parse([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		if l.Match("docker.io/a") {
			t.Errorf("list %q matched", s)
		}
	}
}

func TestInvalidRules(t *testing.T) {
	for _, rule := range []string{
		"a.io/x b.io/y",
		"a.io/x#comment",
		"https://a.io/x",
		"10.0.0.0/8",
		"10.0.0.0/8/**",
		"2001:db8::/32",
		"/x",
		":80/x",
		"a.io",
		"a.io:80",
		"a.io/",
		"a.io//",
		"a.io//x",
		"a.io/x/",
		"a.io/x//y",
		"a.io/**/",
		"a.io/**//x",
		"*/x",
		"*/library/**",
		"*.a.io/x",
		".a.io/x",
		"*",
		"*./x",
		"./x",
		"*:80/x",
		"*a.io/x",
		"a.*.io/x",
		"*.*.io/x",
		"a.io/x*y",
		"a.io/x*y/**",
		"a.io/**/x/*",
		"a.io/***",
		"bücher.io/x",
		"a.io/*-x",
		"a.io/x-*-x",
		"a.io/**-x",
		"a.io/x-**-x",
		"a.io/**.exe",
		"a.io/**-x/y",
	} {
		_, err := Parse([]byte("# header\n" + rule))
		var se *SyntaxError
		if !errors.As(err, &se) {
			t.Errorf("Parse(%q) error = %v, want a SyntaxError", rule, err)
			continue
		}
		if se.Line != 2 || se.Rule != rule {
			t.Errorf("Parse(%q) reported line %d, rule %q", rule, se.Line, se.Rule)
		}
	}

	_, err := New([]string{"a.io:80"})
	if err == nil || !strings.Contains(err.Error(), `use "a.io:80/**"`) {
		t.Errorf("error = %v, want one with the right rule", err)
	}

	_, err = Parse([]byte("/x\na.io/x\n/y"))
	if err == nil || !strings.Contains(err.Error(), "line 1:") || !strings.Contains(err.Error(), "line 3:") {
		t.Errorf("error = %v, want both lines", err)
	}
}

func TestNew(t *testing.T) {
	l, err := New([]string{" a.io/** ", ""})
	if err != nil {
		t.Fatal(err)
	}
	if !l.Match("a.io/x") {
		t.Error("no match")
	}
	if _, err := New([]string{"a.io/x # comment"}); err == nil {
		t.Error("New accepted a comment")
	}
}

func TestFormat(t *testing.T) {
	if _, err := Format([]byte("b.io/x\na.io/x#c\n")); err == nil {
		t.Error("Format accepted an invalid rule")
	}

	tests := []struct{ name, in, want string }{
		{"empty", "", ""},
		{"blank", "\n \n", ""},
		{"spaces", "  a.io/x\t #c  \r\nb.io/x", "a.io/x # c\nb.io/x\n"},
		{"comments", "#Header\n#   indented\n####\n#", "# Header\n#   indented\n####\n#\n"},
		{"blank lines", "\n\n# one\n\n\na.io/x\n\n\n# two\n\n\n# three\nb.io/x\n\n", "# one\n\na.io/x\n\n# two\n\n# three\nb.io/x\n"},
		{"blank lines between rules", "c.io/x\n\na.io/x # c\n \n\nb.io/x\n\na.io/x\n\n# two\n0.io/x", "a.io/x # c\nb.io/x\nc.io/x\n\n# two\n0.io/x\n"},
		{"sort", "c.io/x # c\na.io/x-y\na.io/x # a\n", "a.io/x # a\na.io/x-y\nc.io/x # c\n"},
		{"sort within groups", "# one\nd.io/x\nc.io/x\n# two\nb.io/x\na.io/x",
			"# one\nc.io/x\nd.io/x\n# two\na.io/x\nb.io/x\n"},
		{"repeats", "a.io/x # c\na.io/x\na.io/x #c\nb.io/x\nb.io/x", "a.io/x # c\nb.io/x\n"},
		{"host case", "Docker.IO:80/A # c\ndocker.io:80/A\ndocker.io:80/a", "docker.io:80/A # c\ndocker.io:80/a\n"},
		{"repeats in other groups", "a.io/x\n# two\na.io/x", "a.io/x\n# two\na.io/x\n"},
		{"repeats with other comments", "a.io/x # 2\na.io/x # 1", "a.io/x # 1\na.io/x # 2\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Format([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

func FuzzFormat(f *testing.F) {
	f.Add([]byte("#h\n\nB.io/** # x\na.io/x\na.io/x #y\r\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		before, err := Parse(data)
		if err != nil {
			return
		}
		once := before.Format()
		after, err := Parse(once)
		if err != nil {
			t.Fatalf("formatted %q is invalid: %v", once, err)
		}
		if twice := after.Format(); string(twice) != string(once) {
			t.Fatalf("not idempotent: %q then %q", once, twice)
		}
		set := func(l *List) []string {
			r := l.Rules()
			for i := range r {
				r[i] = formatRule(r[i])
			}
			slices.Sort(r)
			return slices.Compact(r)
		}
		if !slices.Equal(set(before), set(after)) {
			t.Fatalf("rules changed: %q to %q", set(before), set(after))
		}
	})
}
