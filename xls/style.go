package xls

import (
	"strings"

	"github.com/The-A-Suite/go-calc-engine/engine"
)

// builtinNumberFormats mirrors xlsx/read.go's Excel built-in format table.
var builtinNumberFormats = map[uint16]string{
	0:  "General",
	1:  "0",
	2:  "0.00",
	3:  "#,##0",
	4:  "#,##0.00",
	9:  "0%",
	10: "0.00%",
	11: "0.00E+00",
	12: "# ?/?",
	13: "# ??/??",
	14: "mm-dd-yy",
	15: "d-mmm-yy",
	16: "d-mmm",
	17: "mmm-yy",
	18: "h:mm AM/PM",
	19: "h:mm:ss AM/PM",
	20: "h:mm",
	21: "h:mm:ss",
	22: "m/d/yy h:mm",
	37: "#,##0 ;(#,##0)",
	38: "#,##0 ;[Red](#,##0)",
	39: "#,##0.00;(#,##0.00)",
	40: "#,##0.00;[Red](#,##0.00)",
	45: "mm:ss",
	46: "[h]:mm:ss",
	47: "mmss.0",
	48: "##0.0E+0",
	49: "@",
}

// defaultPalette covers the common BIFF8 palette entries (indices 8..23).
var defaultPalette = map[int]string{
	8:  "#000000",
	9:  "#FFFFFF",
	10: "#FF0000",
	11: "#00FF00",
	12: "#0000FF",
	13: "#FFFF00",
	14: "#FF00FF",
	15: "#00FFFF",
	16: "#800000",
	17: "#008000",
	18: "#000080",
	19: "#808000",
	20: "#800080",
	21: "#008080",
	22: "#C0C0C0",
	23: "#808080",
}

func (g *globals) numberFormat(ifmt uint16) string {
	if s, ok := g.formats[ifmt]; ok {
		return s
	}
	return builtinNumberFormats[ifmt]
}

func (g *globals) color(idx uint16) string {
	if idx == 0 || idx == 0x40 || idx == 0x41 || idx == 0x7FFF {
		return ""
	}
	if c, ok := g.palette[int(idx)]; ok {
		return c
	}
	return ""
}

// fontFor resolves a BIFF8 FontIndex: values 0..3 are zero-based indices,
// 4 does not exist, and values above 4 are one-based indices into the Font
// records in file order.
func (g *globals) fontFor(ifnt uint16) (fontRec, bool) {
	var idx int
	switch {
	case ifnt < 4:
		idx = int(ifnt)
	case ifnt == 4:
		return fontRec{}, false
	default:
		idx = int(ifnt) - 1
	}
	if idx < 0 || idx >= len(g.fonts) {
		return fontRec{}, false
	}
	return g.fonts[idx], true
}

func (g *globals) styleSpec(xfIdx int) (engine.CellStyleSpec, bool) {
	if xfIdx < 0 || xfIdx >= len(g.xfs) {
		return engine.CellStyleSpec{}, false
	}
	xf := g.xfs[xfIdx]
	var spec engine.CellStyleSpec
	if nf := strings.TrimSpace(g.numberFormat(xf.ifmt)); nf != "" && !strings.EqualFold(nf, "General") {
		spec.NumberFormat = nf
	}
	// Font 0 is the workbook default font; mapping it onto every cell would
	// give every cell an explicit style, so only non-default fonts emit font
	// properties.
	if xf.ifnt != 0 {
		if f, ok := g.fontFor(xf.ifnt); ok {
			spec.FontName = f.name
			if f.height > 0 {
				spec.FontSize = float64(f.height) / 20
			}
			spec.Bold = f.bold
			spec.Italic = f.italic
			spec.Underline = f.underline
			spec.Strike = f.strike
			switch f.sss {
			case 1:
				spec.VertAlign = "superscript"
			case 2:
				spec.VertAlign = "subscript"
			}
			spec.FontColor = g.color(f.icv)
		}
	}
	switch xf.alc {
	case 1:
		spec.HAlign = "left"
	case 2:
		spec.HAlign = "center"
	case 3:
		spec.HAlign = "right"
	case 5:
		spec.HAlign = "justify"
	}
	switch xf.alcV {
	case 0:
		spec.VAlign = "top"
	case 1:
		spec.VAlign = "center"
	}
	if xf.wrap {
		spec.WrapText = true
	}
	if xf.fls != 0 {
		if pat := biffFillPattern(xf.fls); pat != "" {
			spec.FillPattern = pat
		}
		if fc := g.color(uint16(xf.icvFore)); fc != "" {
			spec.FillColor = fc
		}
		if bc := g.color(uint16(xf.icvBack)); bc != "" {
			spec.FillBgColor = bc
		}
	}
	spec.Borders.Left = g.borderLine(xf.dgLeft, xf.icvLeft)
	spec.Borders.Right = g.borderLine(xf.dgRight, xf.icvRight)
	spec.Borders.Top = g.borderLine(xf.dgTop, xf.icvTop)
	spec.Borders.Bottom = g.borderLine(xf.dgBottom, xf.icvBottom)
	if spec == (engine.CellStyleSpec{}) {
		return spec, false
	}
	return spec, true
}

func biffFillPattern(fls byte) string {
	switch fls {
	case 1:
		return "solid"
	case 2:
		return "mediumGray"
	case 3:
		return "darkGray"
	case 4:
		return "lightGray"
	case 5:
		return "darkHorizontal"
	case 6:
		return "darkVertical"
	case 7:
		return "darkDown"
	case 8:
		return "darkUp"
	case 9:
		return "darkGrid"
	case 10:
		return "darkTrellis"
	case 11:
		return "lightHorizontal"
	case 12:
		return "lightVertical"
	case 13:
		return "lightDown"
	case 14:
		return "lightUp"
	case 15:
		return "lightGrid"
	case 16:
		return "lightTrellis"
	case 17:
		return "gray125"
	case 18:
		return "gray0625"
	}
	return ""
}

func (g *globals) borderLine(style, colorIdx byte) engine.BorderLine {
	if style == 0 {
		return engine.BorderLine{}
	}
	var s string
	switch style {
	case 1:
		s = "thin"
	case 2:
		s = "medium"
	case 3:
		s = "dashed"
	case 4:
		s = "dotted"
	case 5:
		s = "thick"
	case 6:
		s = "double"
	case 7:
		s = "hair"
	case 8:
		s = "mediumDashed"
	case 9:
		s = "dashDot"
	case 10:
		s = "mediumDashDot"
	case 11:
		s = "dashDotDot"
	case 12:
		s = "mediumDashDotDot"
	case 13:
		s = "slantDashDot"
	default:
		s = "thin"
	}
	return engine.BorderLine{Style: s, Color: g.color(uint16(colorIdx))}
}
