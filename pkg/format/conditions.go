package format

import (
	"fmt"
	"strconv"
	"strings"
)

type condOp uint8

const (
	condLt condOp = iota
	condLe
	condGt
	condGe
	condEq
	condNe
)

// condition is an explicit section condition such as [>=1000].
type condition struct {
	op  condOp
	val float64
}

func (c condition) match(x float64) bool {
	switch c.op {
	case condLt:
		return x < c.val
	case condLe:
		return x <= c.val
	case condGt:
		return x > c.val
	case condGe:
		return x >= c.val
	case condEq:
		return x == c.val
	case condNe:
		return x != c.val
	}
	return false
}

// sectionConditions extracts comparison conditions from a section's bracket
// tokens. Colors, currency/locale codes and elapsed-time brackets are ignored.
func sectionConditions(raw string) ([]condition, error) {
	r := []rune(raw)
	inQuote := false
	var out []condition
	for i := 0; i < len(r); i++ {
		c := r[i]
		if inQuote {
			if c == '"' {
				inQuote = false
			}
			continue
		}
		switch c {
		case '"':
			inQuote = true
		case '\\':
			i++
		case '[':
			j := i + 1
			var b strings.Builder
			for j < len(r) && r[j] != ']' {
				b.WriteRune(r[j])
				j++
			}
			if j >= len(r) {
				return nil, fmt.Errorf("format: unterminated bracket token")
			}
			if cond, ok, err := parseCondition(b.String()); err != nil {
				return nil, err
			} else if ok {
				out = append(out, cond)
			}
			i = j
		}
	}
	return out, nil
}

func parseCondition(s string) (condition, bool, error) {
	var op condOp
	var rest string
	switch {
	case strings.HasPrefix(s, "<="):
		op, rest = condLe, s[2:]
	case strings.HasPrefix(s, ">="):
		op, rest = condGe, s[2:]
	case strings.HasPrefix(s, "<>"):
		op, rest = condNe, s[2:]
	case strings.HasPrefix(s, "<"):
		op, rest = condLt, s[1:]
	case strings.HasPrefix(s, ">"):
		op, rest = condGt, s[1:]
	case strings.HasPrefix(s, "="):
		op, rest = condEq, s[1:]
	default:
		return condition{}, false, nil
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(rest), 64)
	if err != nil {
		return condition{}, false, fmt.Errorf("format: invalid condition %q", s)
	}
	return condition{op: op, val: v}, true, nil
}

// selectSection chooses the format section for x. Conditional sections are
// evaluated in order (all conditions must hold); otherwise selection is by
// sign: positive/default, negative, zero. If no condition matches, sign-based
// selection is used as a fallback.
func selectSection(sections []string, x float64) (string, error) {
	idx, err := selectSectionIndex(sections, x)
	if err != nil {
		return "", err
	}
	if len(sections) == 0 {
		return "", nil
	}
	return sections[idx], nil
}

// selectSectionIndex is selectSection returning the selected section index.
func selectSectionIndex(sections []string, x float64) (int, error) {
	if len(sections) == 0 {
		return 0, nil
	}
	conds := make([][]condition, len(sections))
	hasCond := false
	for i, s := range sections {
		c, err := sectionConditions(s)
		if err != nil {
			return 0, err
		}
		conds[i] = c
		if len(c) > 0 {
			hasCond = true
		}
	}
	if hasCond {
		for i := range sections {
			ok := true
			for _, c := range conds[i] {
				if !c.match(x) {
					ok = false
					break
				}
			}
			if ok {
				return i, nil
			}
		}
	}
	switch {
	case x == 0 && len(sections) >= 3:
		return 2, nil
	case x < 0 && len(sections) >= 2:
		return 1, nil
	}
	return 0, nil
}
