package matchlist

import (
	"cmp"
	"slices"
	"strings"
)

// Format returns the content of a list file in canonical form.
// It returns the same error as Parse if data is invalid.
func Format(data []byte) ([]byte, error) {
	l, err := Parse(data)
	if err != nil {
		return nil, err
	}
	return l.Format(), nil
}

// Format returns the list in canonical form:
//
//   - Comment lines separate groups of rules, and stay in place. The rules of
//     a group are sorted, without blank lines between them, and repeated ones
//     are merged unless their comments differ.
//   - Hosts are in lower case, as they match in any case.
//   - Comments are kept, with a space on both sides of the '#'.
//   - Other repeated blank lines are merged, and those at the start and end removed.
//   - Lines end with "\n".
func (l *List) Format() []byte {
	var out []line
	for i := 0; i < len(l.lines); {
		if l.lines[i].rule != "" {
			// Blank lines after the last rule of the group are not a part of it.
			var rules []line
			for end := i; end < len(l.lines); end++ {
				if l.lines[end].rule != "" {
					rules = append(rules, l.lines[end])
					i = end + 1
				} else if l.lines[end].comment != "" {
					break
				}
			}
			out = append(out, formatRules(rules)...)
			continue
		}
		cur := line{comment: formatComment(l.lines[i].comment)}
		if cur != (line{}) || len(out) != 0 && out[len(out)-1] != (line{}) {
			out = append(out, cur)
		}
		i++
	}
	if len(out) != 0 && out[len(out)-1] == (line{}) {
		out = out[:len(out)-1]
	}

	var b strings.Builder
	for _, l := range out {
		b.WriteString(l.rule)
		if l.rule != "" && l.comment != "" {
			b.WriteByte(' ')
		}
		b.WriteString(l.comment)
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

// formatRules returns the lines, which all have a rule, sorted and without repeats.
func formatRules(lines []line) []line {
	sorted := make([]line, 0, len(lines))
	for _, l := range lines {
		sorted = append(sorted, line{rule: formatRule(l.rule), comment: formatComment(l.comment)})
	}
	slices.SortFunc(sorted, func(a, b line) int {
		return cmp.Or(cmp.Compare(a.rule, b.rule), cmp.Compare(a.comment, b.comment))
	})

	out := sorted[:0]
	for i, l := range sorted {
		// A missing comment sorts first, so the line that is kept has the comment.
		if i+1 < len(sorted) && sorted[i+1].rule == l.rule &&
			(l.comment == "" || sorted[i+1].comment == l.comment) {
			continue
		}
		out = append(out, l)
	}
	return out
}

// formatRule converts the host to lower case, but not the path.
func formatRule(s string) string {
	host, path, _ := strings.Cut(s, "/")
	return strings.ToLower(host) + "/" + path
}

// formatComment adds a space after the '#', except in "#" and rulers such as "####".
func formatComment(s string) string {
	if len(s) > 1 && !strings.ContainsRune(" \t#", rune(s[1])) {
		return "# " + s[1:]
	}
	return s
}
