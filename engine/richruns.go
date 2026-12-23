package engine

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// RichTextRun is one formatted run of cell text. FontSize is in points.
type RichTextRun struct {
	Text      string
	Bold      bool
	Italic    bool
	Underline bool
	Strike    bool
	FontName  string
	FontSize  float64
	Color     string
}

func (r RichTextRun) hasFormatting() bool {
	return r.Bold || r.Italic || r.Underline || r.Strike ||
		strings.TrimSpace(r.FontName) != "" || r.FontSize != 0 || strings.TrimSpace(r.Color) != ""
}

func richRunsXML(runs []RichTextRun) (string, string, error) {
	var b strings.Builder
	var plain strings.Builder
	for i, run := range runs {
		if run.FontSize < 0 || run.FontSize > 409 {
			return "", "", fmt.Errorf("engine: rich text run %d font size %s out of range", i+1, strconv.FormatFloat(run.FontSize, 'g', -1, 64))
		}
		color, err := normalizeStyleColor(run.Color)
		if err != nil {
			return "", "", fmt.Errorf("engine: rich text run %d: %w", i+1, err)
		}
		b.WriteString(`<r>`)
		if run.hasFormatting() {
			b.WriteString(`<rPr>`)
			if run.Bold {
				b.WriteString(`<b/>`)
			}
			if run.Italic {
				b.WriteString(`<i/>`)
			}
			if run.Underline {
				b.WriteString(`<u/>`)
			}
			if run.Strike {
				b.WriteString(`<strike/>`)
			}
			if name := strings.TrimSpace(run.FontName); name != "" {
				b.WriteString(`<rFont val="`)
				b.WriteString(xmlEscapeAttr(name))
				b.WriteString(`"/>`)
			}
			if run.FontSize > 0 {
				b.WriteString(`<sz val="`)
				b.WriteString(strconv.FormatFloat(run.FontSize, 'g', -1, 64))
				b.WriteString(`"/>`)
			}
			if color != "" {
				argb := strings.TrimPrefix(color, "#")
				if len(argb) == 6 {
					argb = "FF" + argb
				}
				b.WriteString(`<color rgb="`)
				b.WriteString(argb)
				b.WriteString(`"/>`)
			}
			b.WriteString(`</rPr>`)
		}
		b.WriteString(`<t xml:space="preserve">`)
		b.WriteString(xmlEscapeText(run.Text))
		b.WriteString(`</t></r>`)
		plain.WriteString(run.Text)
	}
	return b.String(), plain.String(), nil
}

func xmlEscapeText(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

func xmlEscapeAttr(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

type xmlRichRunDoc struct {
	Runs []struct {
		RPr *struct {
			B      *struct{} `xml:"b"`
			I      *struct{} `xml:"i"`
			U      *struct{} `xml:"u"`
			Strike *struct{} `xml:"strike"`
			Font   *struct {
				Val string `xml:"val,attr"`
			} `xml:"rFont"`
			Size *struct {
				Val string `xml:"val,attr"`
			} `xml:"sz"`
			Color *struct {
				RGB string `xml:"rgb,attr"`
			} `xml:"color"`
		} `xml:"rPr"`
		Text string `xml:"t"`
	} `xml:"r"`
}

func parseRichRuns(raw []byte) []RichTextRun {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	var doc xmlRichRunDoc
	if err := xml.Unmarshal([]byte("<root>"+string(raw)+"</root>"), &doc); err != nil {
		return nil
	}
	out := make([]RichTextRun, 0, len(doc.Runs))
	for _, r := range doc.Runs {
		run := RichTextRun{Text: r.Text}
		if r.RPr != nil {
			run.Bold = r.RPr.B != nil
			run.Italic = r.RPr.I != nil
			run.Underline = r.RPr.U != nil
			run.Strike = r.RPr.Strike != nil
			if r.RPr.Font != nil {
				run.FontName = r.RPr.Font.Val
			}
			if r.RPr.Size != nil {
				if f, err := strconv.ParseFloat(strings.TrimSpace(r.RPr.Size.Val), 64); err == nil {
					run.FontSize = f
				}
			}
			if r.RPr.Color != nil {
				col := strings.TrimSpace(r.RPr.Color.RGB)
				if len(col) == 8 && strings.HasPrefix(strings.ToUpper(col), "FF") {
					col = col[2:]
				}
				if col != "" {
					run.Color = "#" + strings.ToUpper(col)
				}
			}
		}
		out = append(out, run)
	}
	return out
}

// SetCellRichRuns authors formatted text runs, storing the cell's displayed
// text together with generated OOXML rich-text run XML. Empty runs clear the
// rich-text metadata and leave the cell value unchanged when no text is given.
func (wb *Workbook) SetCellRichRuns(c cell.Coord, runs []RichTextRun) error {
	if len(runs) == 0 {
		return wb.SetCellRichText(c, nil)
	}
	xmlRuns, plain, err := richRunsXML(runs)
	if err != nil {
		return err
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if err := wb.checkCellEditableLocked(c); err != nil {
		return err
	}
	c = wb.mergeAnchorLocked(c)
	if wb.isGhostLocked(c) {
		return ErrSpillProtected
	}
	id, ok := wb.in.TryIntern(plain)
	if !ok {
		return fmt.Errorf("engine: string interner ceiling exceeded")
	}
	pre := wb.beginCellEditLocked(c)
	wb.setValueLocked(c, cell.NewString(id))
	wb.richText[c] = []byte(xmlRuns)
	wb.commitCellEditLocked("SetCellRichRuns", []cell.Coord{c}, pre)
	return nil
}

// CellRichRuns decodes a cell's rich-text run metadata into structured runs.
func (wb *Workbook) CellRichRuns(c cell.Coord) []RichTextRun {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return parseRichRuns(wb.richText[c])
}

// CellRichRuns decodes a snapshot cell's rich-text run metadata.
func (s *Snapshot) CellRichRuns(c cell.Coord) []RichTextRun {
	return parseRichRuns(s.RichText[c])
}
