package csv

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
	"github.com/The-A-Suite/go-calc-engine/storage"
)

func marshal(wb *engine.Workbook, opts Options, extDelim rune) ([]byte, error) {
	if wb == nil {
		return nil, fmt.Errorf("csv: nil workbook")
	}
	delim := opts.Delimiter
	if delim == 0 {
		if extDelim != 0 {
			delim = extDelim
		} else {
			delim = ','
		}
	}
	if err := validDelimiter(delim); err != nil {
		return nil, err
	}
	dec := opts.DecimalSeparator
	if dec == 0 {
		dec = '.'
	}
	if dec != '.' && dec != ',' {
		return nil, fmt.Errorf("csv: invalid decimal separator %q", dec)
	}
	if dec == delim {
		return nil, fmt.Errorf("csv: decimal separator %q matches delimiter", dec)
	}
	lineEnding, err := normalizeLineEnding(opts.LineEnding)
	if err != nil {
		return nil, err
	}
	encoding, err := normalizeEncoding(opts.Encoding, true)
	if err != nil {
		return nil, err
	}

	snap := wb.PublishSnapshot()
	if len(snap.Sheets) == 0 {
		return nil, fmt.Errorf("csv: cannot write a workbook with no sheets")
	}
	if int(opts.Sheet) >= len(snap.Sheets) {
		return nil, fmt.Errorf("csv: sheet index %d out of range (workbook has %d sheets)", opts.Sheet, len(snap.Sheets))
	}
	sheet := opts.Sheet
	maxRow, maxCol, has := sheetBounds(snap, sheet)
	if !has {
		return encodeString("", encoding)
	}

	var b strings.Builder
	for r := uint32(0); r <= maxRow; r++ {
		for c := uint32(0); c <= maxCol; c++ {
			if c > 0 {
				b.WriteRune(delim)
			}
			text, forceQuote := formatValue(snap, snap.CellAt(cell.MakeCoord(sheet, r, c)), dec)
			appendQuotedField(&b, text, forceQuote, delim, opts.QuoteAll)
		}
		b.WriteString(lineEnding)
	}
	return encodeString(b.String(), encoding)
}

// sheetBounds returns the largest row and column holding a value or formula on
// the sheet.
func sheetBounds(snap *engine.Snapshot, sheet uint16) (maxRow, maxCol uint32, has bool) {
	for key, tile := range snap.Tiles {
		if key.Sheet() != sheet {
			continue
		}
		baseRow := key.TileRow() * storage.TileSize
		baseCol := key.TileCol() * storage.TileSize
		for idx := 0; idx < storage.CellsPerTile; idx++ {
			if tile.PopulatedMask[idx>>6]&(uint64(1)<<(uint(idx)&63)) == 0 {
				continue
			}
			if tile.Cells[idx].Type == cell.TypeEmpty {
				continue
			}
			r := baseRow + uint32(idx/storage.TileSize)
			c := baseCol + uint32(idx%storage.TileSize)
			if !has || r > maxRow {
				maxRow = r
			}
			if !has || c > maxCol {
				maxCol = c
			}
			has = true
		}
	}
	for c := range snap.Formulas {
		if c.Sheet() != sheet {
			continue
		}
		if !has || c.Row() > maxRow {
			maxRow = c.Row()
		}
		if !has || c.Col() > maxCol {
			maxCol = c.Col()
		}
		has = true
	}
	for c := range snap.OpaqueFormulas {
		if c.Sheet() != sheet {
			continue
		}
		if !has || c.Row() > maxRow {
			maxRow = c.Row()
		}
		if !has || c.Col() > maxCol {
			maxCol = c.Col()
		}
		has = true
	}
	return maxRow, maxCol, has
}

// formatValue renders a cell's evaluated value and reports whether the field
// must be quoted even when empty.
func formatValue(snap *engine.Snapshot, v cell.CellValue, decimal rune) (string, bool) {
	switch v.Type {
	case cell.TypeNumber:
		s := strconv.FormatFloat(v.Num, 'g', -1, 64)
		if decimal == ',' {
			s = strings.ReplaceAll(s, ".", ",")
		}
		return s, false
	case cell.TypeBool:
		if v.Bool {
			return "TRUE", false
		}
		return "FALSE", false
	case cell.TypeError:
		return v.Err.Literal(), false
	case cell.TypeString:
		if snap.In == nil {
			return "", true
		}
		s := snap.In.Get(v.Handle)
		// Force "" so a quoted empty string survives as a string rather than
		// being read back as an empty cell.
		return s, s == ""
	default:
		return "", false
	}
}

func appendQuotedField(b *strings.Builder, text string, forceQuote bool, delim rune, quoteAll bool) {
	if !quoteAll && !forceQuote && !needsQuote(text, delim) {
		b.WriteString(text)
		return
	}
	b.WriteByte('"')
	for i := 0; i < len(text); i++ {
		if text[i] == '"' {
			b.WriteByte('"')
		}
		b.WriteByte(text[i])
	}
	b.WriteByte('"')
}

func needsQuote(text string, delim rune) bool {
	if text == "" {
		return false
	}
	if strings.ContainsRune(text, delim) || strings.ContainsAny(text, "\"\r\n") {
		return true
	}
	// Preserve leading/trailing whitespace across a round trip.
	return text[0] == ' ' || text[0] == '\t' || text[len(text)-1] == ' ' || text[len(text)-1] == '\t'
}

func normalizeLineEnding(s string) (string, error) {
	switch s {
	case "", "\n":
		return "\n", nil
	case "\r\n":
		return "\r\n", nil
	case "\r":
		return "\r", nil
	}
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "lf", "unix":
		return "\n", nil
	case "crlf", "windows":
		return "\r\n", nil
	case "cr":
		return "\r", nil
	default:
		return "", fmt.Errorf("csv: invalid line ending %q", s)
	}
}
