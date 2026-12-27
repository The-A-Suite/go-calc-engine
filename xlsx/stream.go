package xlsx

import (
	"bytes"
	"encoding/xml"
	"io"
	"strconv"
	"strings"
)

// sheetEvents receives streamed worksheet events. Any callback may be nil.
type sheetEvents struct {
	rowStart        func(rowNum uint32, row xmlRow)
	cell            func(c xmlCell)
	col             func(col xmlCol)
	sheetView       func(v xmlSheetView)
	pane            func(p xmlPane)
	protection      func(p xmlSheetProtection)
	merge           func(mc xmlMergeCell)
	tablePart       func(tp xmlTablePart)
	scenarios       func(sc xmlScenarios)
	dataValidations func(dvs xmlDataValidations)
}

// sheetPreserve collects verbatim worksheet root attributes and unknown direct
// child elements while streaming a worksheet pass.
type sheetPreserve struct {
	handled   map[string]bool
	rootAttrs []string
	unknown   []rawXMLChild
}

// trackingReader retains bytes between the last discarded offset and the newest
// read so streaming XML token offsets can slice raw unknown-child XML without
// buffering the full worksheet part.
type trackingReader struct {
	r    io.Reader
	buf  []byte
	base int64
}

func (t *trackingReader) Read(p []byte) (int, error) {
	n, err := t.r.Read(p)
	if n > 0 {
		t.buf = append(t.buf, p[:n]...)
	}
	return n, err
}

func (t *trackingReader) slice(start, end int64) []byte {
	if start < t.base || end < start {
		return nil
	}
	lo := int(start - t.base)
	hi := int(end - t.base)
	if lo > len(t.buf) {
		return nil
	}
	if hi > len(t.buf) {
		hi = len(t.buf)
	}
	return t.buf[lo:hi]
}

func (t *trackingReader) discardBefore(off int64) {
	if off <= t.base {
		return
	}
	cut := int(off - t.base)
	if cut >= len(t.buf) {
		t.buf = t.buf[:0]
		t.base = off
		return
	}
	rem := t.buf[cut:]
	if cap(t.buf) > 64*1024 && len(rem) < 16*1024 {
		t.buf = append(make([]byte, 0, len(rem)), rem...)
	} else {
		t.buf = rem
	}
	t.base = off
}

// streamSheet decodes a worksheet part with a streaming XML token reader instead
// of materializing the whole sheet DOM. Only the elements the reader consumes
// are decoded; unknown subtrees are skipped. When skipValues is true, cell
// values and inline strings are skipped, which keeps the shared-formula master
// scan cheap.
func streamSheet(data []byte, skipValues bool, ev sheetEvents) error {
	return streamSheetReader(bytes.NewReader(data), skipValues, ev, nil)
}

func streamSheetReader(r io.Reader, skipValues bool, ev sheetEvents, preserve *sheetPreserve) error {
	tracker := &trackingReader{r: r}
	dec := xml.NewDecoder(tracker)
	var stack []string
	inRow := false
	inCell := false
	rowIndex := 0
	var curCell xmlCell

	for {
		startOffset := dec.InputOffset()
		tracker.discardBefore(startOffset)
		tok, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := t.Name.Local
			if preserve != nil && len(stack) == 0 {
				if raw := tracker.slice(startOffset, dec.InputOffset()); len(raw) > 0 {
					preserve.rootAttrs = rootAttrsFromRawTag(raw)
				}
			}
			if inCell {
				switch name {
				case "f":
					var f xmlFormula
					if err := dec.DecodeElement(&f, &t); err != nil {
						return err
					}
					ff := f
					curCell.F = &ff
					continue
				case "v":
					if skipValues {
						if err := dec.Skip(); err != nil {
							return err
						}
						continue
					}
					var v string
					if err := dec.DecodeElement(&v, &t); err != nil {
						return err
					}
					curCell.V = v
					continue
				case "is":
					if skipValues {
						if err := dec.Skip(); err != nil {
							return err
						}
						continue
					}
					var rt xmlRichText
					if err := dec.DecodeElement(&rt, &t); err != nil {
						return err
					}
					r := rt
					curCell.IS = &r
					continue
				default:
					if err := dec.Skip(); err != nil {
						return err
					}
					continue
				}
			}

			depth := len(stack) + 1
			if preserve != nil && depth == 2 && !preserve.handled[name] {
				if err := dec.Skip(); err != nil {
					return err
				}
				raw := tracker.slice(startOffset, dec.InputOffset())
				preserve.unknown = append(preserve.unknown, rawXMLChild{Name: name, Raw: string(raw)})
				continue
			}
			if inRow && name == "c" {
				curCell = xmlCell{
					R:  attrString(t, "r"),
					T:  attrString(t, "t"),
					S:  attrUint32(t, "s"),
					Cm: attrString(t, "cm"),
				}
				inCell = true
				stack = append(stack, name)
				continue
			}
			switch {
			case depth == 2 && name == "scenarios":
				var sc xmlScenarios
				if err := dec.DecodeElement(&sc, &t); err != nil {
					return err
				}
				if ev.scenarios != nil {
					ev.scenarios(sc)
				}
				continue
			case depth == 2 && name == "dataValidations":
				var dvs xmlDataValidations
				if err := dec.DecodeElement(&dvs, &t); err != nil {
					return err
				}
				if ev.dataValidations != nil {
					ev.dataValidations(dvs)
				}
				continue
			case depth == 2 && name == "sheetProtection":
				var sp xmlSheetProtection
				if err := dec.DecodeElement(&sp, &t); err != nil {
					return err
				}
				if ev.protection != nil {
					ev.protection(sp)
				}
				continue
			case depth == 3 && name == "row" && len(stack) >= 2 && stack[1] == "sheetData":
				row := xmlRow{
					R:            attrUint32(t, "r"),
					HT:           attrFloat64(t, "ht"),
					CustomHeight: attrBool(t, "customHeight"),
					S:            attrUint32(t, "s"),
					CustomFormat: attrBool(t, "customFormat"),
					Hidden:       attrBool(t, "hidden"),
					OutlineLevel: attrString(t, "outlineLevel"),
					Collapsed:    attrBool(t, "collapsed"),
				}
				rowNum := row.R
				if rowNum == 0 {
					rowNum = uint32(rowIndex + 1)
				}
				rowIndex++
				inRow = true
				stack = append(stack, name)
				if ev.rowStart != nil {
					ev.rowStart(rowNum, row)
				}
				continue
			case depth == 3 && name == "col" && len(stack) >= 2 && stack[1] == "cols":
				var col xmlCol
				if err := dec.DecodeElement(&col, &t); err != nil {
					return err
				}
				if ev.col != nil {
					ev.col(col)
				}
				continue
			case depth == 3 && name == "mergeCell" && len(stack) >= 2 && stack[1] == "mergeCells":
				var mc xmlMergeCell
				if err := dec.DecodeElement(&mc, &t); err != nil {
					return err
				}
				if ev.merge != nil {
					ev.merge(mc)
				}
				continue
			case depth == 3 && name == "tablePart" && len(stack) >= 2 && stack[1] == "tableParts":
				var tp xmlTablePart
				if err := dec.DecodeElement(&tp, &t); err != nil {
					return err
				}
				if ev.tablePart != nil {
					ev.tablePart(tp)
				}
				continue
			case depth == 3 && name == "sheetView" && len(stack) >= 2 && stack[1] == "sheetViews":
				if ev.sheetView != nil {
					ev.sheetView(xmlSheetView{
						ShowGridLines: attrString(t, "showGridLines"),
						ZoomScale:     attrString(t, "zoomScale"),
					})
				}
			case depth == 4 && name == "pane" && len(stack) >= 2 && stack[1] == "sheetViews":
				var pane xmlPane
				if err := dec.DecodeElement(&pane, &t); err != nil {
					return err
				}
				if ev.pane != nil {
					ev.pane(pane)
				}
				continue
			}
			stack = append(stack, name)

		case xml.EndElement:
			name := t.Name.Local
			if inCell && name == "c" {
				inCell = false
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
				if ev.cell != nil {
					ev.cell(curCell)
				}
				curCell = xmlCell{}
				continue
			}
			if inRow && name == "row" {
				inRow = false
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
				continue
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
}

func attrString(se xml.StartElement, local string) string {
	for _, a := range se.Attr {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

func attrUint32(se xml.StartElement, local string) uint32 {
	v := attrString(se, local)
	if v == "" {
		return 0
	}
	n, err := strconv.ParseUint(strings.TrimSpace(v), 10, 32)
	if err != nil {
		return 0
	}
	return uint32(n)
}

func attrFloat64(se xml.StartElement, local string) float64 {
	v := attrString(se, local)
	if v == "" {
		return 0
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil {
		return 0
	}
	return f
}

func parseXMLBool(v string) bool {
	v = strings.TrimSpace(v)
	return v == "1" || strings.EqualFold(v, "true")
}

func attrBool(se xml.StartElement, local string) bool {
	v := strings.TrimSpace(attrString(se, local))
	return v == "1" || strings.EqualFold(v, "true")
}
