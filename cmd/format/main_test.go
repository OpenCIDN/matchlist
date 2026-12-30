package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	const (
		messy     = "b.io/x #c\na.io/**\na.io/x\n"
		formatted = "a.io/**\na.io/x\nb.io/x # c\n"
		pruned    = "a.io/**\nb.io/x # c\n"
		invalid   = "a.io/x\nhttps://b.io\n/x\n"
	)
	tests := []struct {
		name, flags, in string
		code            int
		stdout, stderr  string // FILE stands for the path
		file            string // the content afterwards
	}{
		{"print", "", messy, 0, formatted, "", messy},
		{"prune", "-prune", messy, 0, pruned, "FILE: line 3: rule \"a.io/x\" is covered by \"a.io/**\" on line 2\n", messy},
		{"write", "-w", messy, 0, "", "", formatted},
		{"write pruned", "-w -prune", messy, 0, "", "FILE: line 3: rule \"a.io/x\" is covered by \"a.io/**\" on line 2\n", pruned},
		{"list", "-l", messy, 1, "FILE\n", "", messy},
		{"list formatted", "-l", formatted, 0, "", "", formatted},
		{"list and write", "-l -w", messy, 1, "FILE\n", "", formatted},
		{"invalid", "-w", invalid, 1, "", "FILE: line 2: invalid rule \"https://b.io\": must not have a scheme\n" +
			"FILE: line 3: invalid rule \"/x\": has no host\n", invalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "list.txt")
			if err := os.WriteFile(file, []byte(tt.in), 0o600); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr strings.Builder
			code := run(append(strings.Fields(tt.flags), file), nil, &stdout, &stderr)
			if code != tt.code {
				t.Errorf("exit code %d, want %d", code, tt.code)
			}
			if got, want := stdout.String(), strings.ReplaceAll(tt.stdout, "FILE", file); got != want {
				t.Errorf("stdout %q, want %q", got, want)
			}
			if got, want := stderr.String(), strings.ReplaceAll(tt.stderr, "FILE", file); got != want {
				t.Errorf("stderr %q, want %q", got, want)
			}
			if got, err := os.ReadFile(file); err != nil || string(got) != tt.file {
				t.Errorf("file %q, %v, want %q", got, err, tt.file)
			}
		})
	}
}

func TestRunStdin(t *testing.T) {
	var stdout, stderr strings.Builder
	if code := run(nil, strings.NewReader("b.io/x\na.io/x"), &stdout, &stderr); code != 0 || stdout.String() != "a.io/x\nb.io/x\n" {
		t.Errorf("exit code %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
	if code := run([]string{"-w"}, strings.NewReader(""), &stdout, &stderr); code != 2 {
		t.Errorf("-w without a file: exit code %d, want 2", code)
	}
}
