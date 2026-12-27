package ods

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

// structuredSpec is a decoded Excel structured table reference:
// Table[[#Headers],[Col]] or [@Col].
type structuredSpec struct {
	table   string
	column  string
	column2 string
	item    string // data, all, headers, totals, thisRow
}

// resolveStructuredReferences rewrites Excel structured table references in a
// formula into concrete A1 ranges using the workbook's table definitions,
// because OpenFormula has no structured-reference syntax (LibreOffice likewise
// exports resolved ranges). It returns an error when a structured reference
// cannot be resolved against the table model.
func resolveStructuredReferences(src string, snap *engine.Snapshot, sheet uint16, coord cell.Coord) (string, error) {
	if snap == nil || len(snap.Tables) == 0 {
		if containsStructuredReference(src) {
			return "", fmt.Errorf("ods: structured reference without table definitions")
		}
		return src, nil
	}
	var b strings.Builder
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '"':
			end, ok := scanQuoted(src, i, '"')
			if !ok {
				return "", fmt.Errorf("ods: unterminated string in formula")
			}
			b.WriteString(src[i:end])
			i = end
		case c == '\'':
			end, ok := scanQuoted(src, i, '\'')
			if !ok {
				b.WriteByte(c)
				i++
				continue
			}
			b.WriteString(src[i:end])
			i = end
		case c == '[':
			closeIdx, ok := matchingBracket(src, i)
			if !ok {
				b.WriteByte(c)
				i++
				continue
			}
			if looksLikeExternalQualifier(src, closeIdx) {
				b.WriteString(src[i : closeIdx+1])
				i = closeIdx + 1
				continue
			}
			spec, ok := parseStructuredContent("", src[i+1:closeIdx])
			if !ok {
				b.WriteByte(c)
				i++
				continue
			}
			rng, err := resolveStructuredRange(spec, snap, sheet, coord)
			if err != nil {
				return "", err
			}
			b.WriteString(rng)
			i = closeIdx + 1
		case isStructuredTableNameStart(c):
			j := i + 1
			for j < len(src) && isStructuredTableNamePart(src[j]) {
				j++
			}
			if j < len(src) && src[j] == '[' {
				closeIdx, ok := matchingBracket(src, j)
				if ok {
					spec, ok2 := parseStructuredContent(src[i:j], src[j+1:closeIdx])
					if ok2 {
						rng, err := resolveStructuredRange(spec, snap, sheet, coord)
						if err != nil {
							return "", err
						}
						b.WriteString(rng)
						i = closeIdx + 1
						continue
					}
					// Unresolved structured reference: keep the text verbatim.
					return "", fmt.Errorf("ods: malformed structured reference %q", src[i:closeIdx+1])
				}
			}
			b.WriteString(src[i:j])
			i = j
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), nil
}

func containsStructuredReference(src string) bool {
	for i := 0; i < len(src); {
		switch src[i] {
		case '"':
			end, ok := scanQuoted(src, i, '"')
			if !ok {
				return false
			}
			i = end
		case '\'':
			end, ok := scanQuoted(src, i, '\'')
			if !ok {
				i++
				continue
			}
			i = end
		case '[':
			if j, ok := matchingBracket(src, i); ok && !looksLikeExternalQualifier(src, j) {
				if _, ok2 := parseStructuredContent("", src[i+1:j]); ok2 {
					return true
				}
			}
			i++
		default:
			if isStructuredTableNameStart(src[i]) {
				j := i + 1
				for j < len(src) && isStructuredTableNamePart(src[j]) {
					j++
				}
				if j < len(src) && src[j] == '[' {
					if k, ok := matchingBracket(src, j); ok {
						if _, ok2 := parseStructuredContent(src[i:j], src[j+1:k]); ok2 {
							return true
						}
					}
				}
				i = j
				continue
			}
			i++
		}
	}
	return false
}

func isStructuredTableNameStart(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_'
}

func isStructuredTableNamePart(c byte) bool {
	return isStructuredTableNameStart(c) || (c >= '0' && c <= '9') || c == '.'
}

// matchingBracket returns the index of the ']' matching src[open] == '[',
// accounting for nested groups and apostrophe escapes.
func matchingBracket(src string, open int) (int, bool) {
	depth := 0
	for i := open; i < len(src); i++ {
		switch src[i] {
		case '\'':
			i++
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i, true
			}
		}
	}
	return 0, false
}

// looksLikeExternalQualifier reports whether the bracket ending at closeIdx is
// part of an Excel external reference ([Book.xlsx]Sheet!A1).
func looksLikeExternalQualifier(src string, closeIdx int) bool {
	j := closeIdx + 1
	start := j
	for j < len(src) {
		c := src[j]
		if c == '!' {
			return j > start
		}
		if !isStructuredTableNamePart(c) {
			return false
		}
		j++
	}
	return false
}

func parseStructuredContent(table, content string) (structuredSpec, bool) {
	if strings.TrimSpace(content) == "" {
		return structuredSpec{}, false
	}
	spec := structuredSpec{table: strings.TrimSpace(table), item: "data"}
	if strings.HasPrefix(content, "@") {
		spec.item = "thisRow"
		rest := content[1:]
		if rest == "" {
			return spec, true
		}
		if strings.HasPrefix(rest, "[") {
			groups, seps, err := parseStructuredGroups(rest)
			if err != nil {
				return structuredSpec{}, false
			}
			if err := assignStructuredGroups(&spec, groups, seps, false); err != nil {
				return structuredSpec{}, false
			}
			return spec, true
		}
		col := unescapeStructuredColumn(rest)
		if col == "" {
			return structuredSpec{}, false
		}
		spec.column = col
		return spec, true
	}
	if strings.ContainsRune(content, '[') {
		groups, seps, err := parseStructuredGroups(content)
		if err != nil {
			return structuredSpec{}, false
		}
		if err := assignStructuredGroups(&spec, groups, seps, true); err != nil {
			return structuredSpec{}, false
		}
		return spec, true
	}
	trimmed := strings.TrimSpace(content)
	if strings.HasPrefix(trimmed, "#") {
		item, ok := parseStructuredItem(trimmed)
		if !ok {
			return structuredSpec{}, false
		}
		spec.item = item
		return spec, true
	}
	col := unescapeStructuredColumn(content)
	if col == "" {
		return structuredSpec{}, false
	}
	spec.column = col
	return spec, true
}

func parseStructuredGroups(s string) ([]string, []byte, error) {
	var groups []string
	var seps []byte
	i := 0
	for {
		for i < len(s) && isStructuredSpace(s[i]) {
			i++
		}
		if i >= len(s) {
			if len(groups) == 0 {
				return nil, nil, fmt.Errorf("missing bracket group")
			}
			return groups, seps, nil
		}
		if s[i] != '[' {
			return nil, nil, fmt.Errorf("expected '['")
		}
		i++
		var b strings.Builder
		closed := false
		for i < len(s) {
			c := s[i]
			if c == '\'' {
				b.WriteByte(c)
				i++
				if i < len(s) {
					b.WriteByte(s[i])
					i++
				}
				continue
			}
			if c == ']' {
				i++
				closed = true
				break
			}
			if c == '[' {
				return nil, nil, fmt.Errorf("unexpected '['")
			}
			b.WriteByte(c)
			i++
		}
		if !closed {
			return nil, nil, fmt.Errorf("unterminated column bracket")
		}
		groups = append(groups, b.String())
		for i < len(s) && isStructuredSpace(s[i]) {
			i++
		}
		if i >= len(s) {
			return groups, seps, nil
		}
		sep := s[i]
		if sep != ',' && sep != ':' {
			return nil, nil, fmt.Errorf("expected ',' or ':'")
		}
		seps = append(seps, sep)
		i++
		for i < len(s) && isStructuredSpace(s[i]) {
			i++
		}
		if i >= len(s) {
			return nil, nil, fmt.Errorf("missing group after %q", sep)
		}
	}
}

func assignStructuredGroups(spec *structuredSpec, groups []string, seps []byte, allowItem bool) error {
	selectorSeen := false
	prevCol := false
	cols := make([]string, 0, 2)
	colSeps := make([]byte, 0, 1)
	for idx, g := range groups {
		var sep byte
		if idx > 0 {
			sep = seps[idx-1]
		}
		trimmed := strings.TrimSpace(g)
		if strings.HasPrefix(trimmed, "#") {
			if !allowItem {
				return fmt.Errorf("item specifier not allowed after '@'")
			}
			item, ok := parseStructuredItem(trimmed)
			if !ok {
				return fmt.Errorf("unknown item %q", trimmed)
			}
			if selectorSeen || len(cols) > 0 {
				return fmt.Errorf("misplaced item specifier")
			}
			spec.item = item
			selectorSeen = true
			prevCol = false
			continue
		}
		col := unescapeStructuredColumn(g)
		if col == "" {
			return fmt.Errorf("empty column name")
		}
		if prevCol {
			colSeps = append(colSeps, sep)
		}
		cols = append(cols, col)
		prevCol = true
	}
	switch len(cols) {
	case 0:
		return nil
	case 1:
		spec.column = cols[0]
		return nil
	case 2:
		if len(colSeps) != 1 || colSeps[0] != ':' {
			return fmt.Errorf("multiple columns require ':' range syntax")
		}
		spec.column = cols[0]
		spec.column2 = cols[1]
		return nil
	default:
		return fmt.Errorf("too many column specifiers")
	}
}

func parseStructuredItem(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "#data":
		return "data", true
	case "#all":
		return "all", true
	case "#headers":
		return "headers", true
	case "#totals":
		return "totals", true
	case "#this row":
		return "thisRow", true
	}
	return "", false
}

func unescapeStructuredColumn(s string) string {
	if !strings.ContainsRune(s, '\'') {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\'' {
			if i+1 < len(s) {
				i++
				b.WriteByte(s[i])
			} else {
				b.WriteByte('\'')
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isStructuredSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

func resolveStructuredRange(spec structuredSpec, snap *engine.Snapshot, sheet uint16, coord cell.Coord) (string, error) {
	var table engine.Table
	found := false
	if spec.table == "" {
		hasCurrent := int(coord.Sheet()) < len(snap.Sheets)
		if !hasCurrent {
			return "", fmt.Errorf("ods: unqualified structured reference without current cell")
		}
		for _, t := range snap.Tables {
			if t.Sheet == coord.Sheet() && coord.Row() >= t.R1 && coord.Row() <= t.R2 &&
				coord.Col() >= t.C1 && coord.Col() <= t.C2 {
				table, found = t, true
				break
			}
		}
	} else {
		for _, t := range snap.Tables {
			if strings.EqualFold(t.Name, spec.table) {
				table, found = t, true
				break
			}
		}
	}
	if !found {
		return "", fmt.Errorf("ods: unknown table %q", spec.table)
	}
	width := int(table.C2-table.C1) + 1
	if width <= 0 || len(table.Columns) != width {
		return "", fmt.Errorf("ods: table %q has inconsistent columns", table.Name)
	}
	colStart, colEnd := 0, width-1
	findCol := func(name string) (int, bool) {
		for i, c := range table.Columns {
			if strings.EqualFold(c, name) {
				return i, true
			}
		}
		return 0, false
	}
	if spec.column != "" {
		idx, ok := findCol(spec.column)
		if !ok {
			return "", fmt.Errorf("ods: unknown column %q in table %q", spec.column, table.Name)
		}
		colStart, colEnd = idx, idx
		if spec.column2 != "" {
			idx2, ok := findCol(spec.column2)
			if !ok {
				return "", fmt.Errorf("ods: unknown column %q in table %q", spec.column2, table.Name)
			}
			colEnd = idx2
			if colStart > colEnd {
				colStart, colEnd = colEnd, colStart
			}
		}
	}
	height := int(table.R2-table.R1) + 1
	h, tot := int(table.HeaderRows), int(table.TotalsRows)
	if h < 0 || tot < 0 || h+tot > height {
		return "", fmt.Errorf("ods: table %q has invalid header/totals rows", table.Name)
	}
	var r1, r2 uint32
	switch spec.item {
	case "data":
		if h+tot >= height {
			return "", fmt.Errorf("ods: table %q has no data rows", table.Name)
		}
		r1 = table.R1 + uint32(h)
		r2 = table.R2 - uint32(tot)
	case "all":
		r1, r2 = table.R1, table.R2
	case "headers":
		if h == 0 {
			return "", fmt.Errorf("ods: table %q has no header row", table.Name)
		}
		r1 = table.R1
		r2 = table.R1 + uint32(h) - 1
	case "totals":
		if tot == 0 {
			return "", fmt.Errorf("ods: table %q has no totals row", table.Name)
		}
		r1 = table.R2 - uint32(tot) + 1
		r2 = table.R2
	case "thisRow":
		if int(coord.Sheet()) >= len(snap.Sheets) || coord.Sheet() != table.Sheet {
			return "", fmt.Errorf("ods: '#This Row' reference outside table %q", table.Name)
		}
		dataStart := table.R1 + uint32(h)
		dataEnd := table.R2 - uint32(tot)
		if h+tot >= height || coord.Row() < dataStart || coord.Row() > dataEnd {
			return "", fmt.Errorf("ods: '#This Row' reference outside table data rows")
		}
		r1, r2 = coord.Row(), coord.Row()
	default:
		return "", fmt.Errorf("ods: unknown structured reference item %q", spec.item)
	}
	c1 := table.C1 + uint32(colStart)
	c2 := table.C1 + uint32(colEnd)
	ref := "$" + cell.ColumnName(c1) + "$" + strconv.FormatUint(uint64(r1)+1, 10)
	if r1 != r2 || c1 != c2 {
		ref += ":$" + cell.ColumnName(c2) + "$" + strconv.FormatUint(uint64(r2)+1, 10)
	}
	if table.Sheet != sheet {
		if int(table.Sheet) >= len(snap.Sheets) {
			return "", fmt.Errorf("ods: table %q sheet missing", table.Name)
		}
		ref = quoteExcelSheet(snap.Sheets[table.Sheet].Name) + "!" + ref
	}
	return ref, nil
}
