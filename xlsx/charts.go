package xlsx

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"math"
	pathpkg "path"
	"sort"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/engine"
)

const chartAuthoredMarker = "{C4A1D7E2-9B6F-4B3A-8C2D-5E1F0A7B9C11}"

// chartHeatmapMarker tags a carrier chart (Excel has no native heatmap type)
// so the a-sheet round-trip restores the modeled heatmap chart.
const chartHeatmapMarker = "{7E3B1F20-5C2A-4D6B-9A1E-2F8C4B6D9E31}"

type chartItemPlan struct {
	chart engine.Chart
	part  string
	relID string
}

type chartPlan struct {
	sheet        uint16
	chartSheet   bool
	sheetPart    string
	drawingPart  string
	drawingRelID string
	items        []chartItemPlan
}

func partRelsPath(part string) string {
	return pathpkg.Join(pathpkg.Dir(part), "_rels", pathpkg.Base(part)+".rels")
}

func dropExtraParts(extras *engine.PackageExtras, parts map[string]bool) {
	if extras == nil || len(parts) == 0 {
		return
	}
	for p := range parts {
		delete(extras.Parts, p)
	}
	kept := extras.ContentTypeOverrides[:0]
	for _, o := range extras.ContentTypeOverrides {
		if parts[strings.TrimPrefix(o.PartName, "/")] {
			continue
		}
		kept = append(kept, o)
	}
	extras.ContentTypeOverrides = kept
}

func planCharts(snap *engine.Snapshot, extras engine.PackageExtras) ([]chartPlan, map[uint16]*chartPlan) {
	if len(snap.Charts) == 0 {
		return nil, nil
	}
	bySheet := make(map[uint16][]engine.Chart)
	for _, c := range snap.Charts {
		if int(c.Sheet) < len(snap.Sheets) {
			bySheet[c.Sheet] = append(bySheet[c.Sheet], c)
		}
	}
	if len(bySheet) == 0 {
		return nil, nil
	}
	usedParts := make(map[string]bool, len(extras.Parts))
	for name := range extras.Parts {
		usedParts[name] = true
	}
	var plans []chartPlan
	nextDrawing := 1
	nextChart := 1
	nextChartSheet := 1
	for s := 0; s < len(snap.Sheets); s++ {
		sheet := uint16(s)
		charts := bySheet[sheet]
		if len(charts) == 0 {
			continue
		}
		sort.Slice(charts, func(i, j int) bool { return strings.ToLower(charts[i].Name) < strings.ToLower(charts[j].Name) })
		chartSheet := false
		for _, c := range charts {
			if c.ChartSheet {
				chartSheet = true
				break
			}
		}
		drawingPart := ""
		for {
			cand := fmt.Sprintf("xl/drawings/drawing%d.xml", nextDrawing)
			nextDrawing++
			if !usedParts[cand] {
				drawingPart = cand
				usedParts[cand] = true
				break
			}
		}
		sheetPart := ""
		if chartSheet {
			for {
				cand := fmt.Sprintf("xl/chartsheets/sheet%d.xml", nextChartSheet)
				nextChartSheet++
				if usedParts[cand] || usedParts[partRelsPath(cand)] {
					continue
				}
				sheetPart = cand
				usedParts[cand] = true
				usedParts[partRelsPath(cand)] = true
				break
			}
		}
		plan := chartPlan{sheet: sheet, chartSheet: chartSheet, sheetPart: sheetPart, drawingPart: drawingPart}
		for _, c := range charts {
			part := ""
			for {
				cand := fmt.Sprintf("xl/charts/chart%d.xml", nextChart)
				nextChart++
				if !usedParts[cand] {
					part = cand
					usedParts[cand] = true
					break
				}
			}
			plan.items = append(plan.items, chartItemPlan{
				chart: c,
				part:  part,
				relID: fmt.Sprintf("rId%d", len(plan.items)+1),
			})
		}
		plans = append(plans, plan)
	}
	bySheetPlan := make(map[uint16]*chartPlan)
	for i := range plans {
		cp := plans[i]
		bySheetPlan[cp.sheet] = &cp
	}
	return plans, bySheetPlan
}

func chartFormulaRef(sheetName, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.Contains(ref, "!") {
		return ref
	}
	return sheetNameRef(sheetName) + "!" + ref
}

func chartTitleXML(title string) string {
	if strings.TrimSpace(title) == "" {
		return `<c:autoTitleDeleted val="1"/>`
	}
	return `<c:title><c:tx><c:rich><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr lang="en-US"/><a:t>` +
		esc(encodeOOXMLText(title)) + `</a:t></a:r></a:p></c:rich></c:tx><c:overlay val="0"/></c:title>`
}

func chartSeriesNameXML(s engine.ChartSeries, sheetName string) string {
	name := strings.TrimSpace(s.Name)
	if name == "" {
		return ""
	}
	if s.NameLiteral {
		return fmt.Sprintf(`<c:tx><c:v>%s</c:v></c:tx>`, esc(encodeOOXMLText(name)))
	}
	return fmt.Sprintf(`<c:tx><c:strRef><c:f>%s</c:f></c:strRef></c:tx>`, esc(encodeOOXMLText(chartFormulaRef(sheetName, name))))
}

func chartSeriesColorXML(s engine.ChartSeries) string {
	color := strings.TrimSpace(s.Color)
	if color == "" {
		return ""
	}
	hex := strings.ToUpper(strings.TrimPrefix(color, "#"))
	if len(hex) == 8 {
		hex = hex[2:]
	}
	if len(hex) != 6 {
		return ""
	}
	return `<c:spPr><a:solidFill><a:srgbClr val="` + esc(hex) + `"/></a:solidFill></c:spPr>`
}

func chartSeriesXML(c engine.Chart, sheetName string, idx int, s engine.ChartSeries) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<c:ser><c:idx val="%d"/><c:order val="%d"/>`, idx, idx)
	b.WriteString(chartSeriesNameXML(s, sheetName))
	b.WriteString(chartSeriesColorXML(s))
	if catRef := strings.TrimSpace(c.Categories); catRef != "" {
		fmt.Fprintf(&b, `<c:cat><c:strRef><c:f>%s</c:f></c:strRef></c:cat>`, esc(encodeOOXMLText(chartFormulaRef(sheetName, catRef))))
	}
	fmt.Fprintf(&b, `<c:val><c:numRef><c:f>%s</c:f></c:numRef></c:val></c:ser>`,
		esc(encodeOOXMLText(chartFormulaRef(sheetName, s.Values))))
	return b.String()
}

func chartScatterSeriesXML(c engine.Chart, sheetName string, idx int, s engine.ChartSeries) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<c:ser><c:idx val="%d"/><c:order val="%d"/>`, idx, idx)
	b.WriteString(chartSeriesNameXML(s, sheetName))
	b.WriteString(chartSeriesColorXML(s))
	if catRef := strings.TrimSpace(c.Categories); catRef != "" {
		fmt.Fprintf(&b, `<c:xVal><c:numRef><c:f>%s</c:f></c:numRef></c:xVal>`, esc(encodeOOXMLText(chartFormulaRef(sheetName, catRef))))
	}
	fmt.Fprintf(&b, `<c:yVal><c:numRef><c:f>%s</c:f></c:numRef></c:yVal></c:ser>`,
		esc(encodeOOXMLText(chartFormulaRef(sheetName, s.Values))))
	return b.String()
}

func axisTitleXML(text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	return `<c:title><c:tx><c:rich><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr lang="en-US"/><a:t>` +
		esc(encodeOOXMLText(text)) + `</a:t></a:r></a:p></c:rich></c:tx><c:overlay val="0"/></c:title>`
}

func axisScalingXML(minV, maxV *float64) string {
	var b strings.Builder
	b.WriteString(`<c:scaling><c:orientation val="minMax"/>`)
	if maxV != nil {
		fmt.Fprintf(&b, `<c:max val="%s"/>`, strconv.FormatFloat(*maxV, 'g', -1, 64))
	}
	if minV != nil {
		fmt.Fprintf(&b, `<c:min val="%s"/>`, strconv.FormatFloat(*minV, 'g', -1, 64))
	}
	b.WriteString(`</c:scaling>`)
	return b.String()
}

func chartAxesXML(c engine.Chart) string {
	return `<c:catAx><c:axId val="1"/>` + axisScalingXML(c.CategoryAxisMin, c.CategoryAxisMax) +
		`<c:delete val="0"/><c:axPos val="b"/>` +
		axisTitleXML(c.CategoryAxisTitle) +
		`<c:crossAx val="2"/></c:catAx>` +
		`<c:valAx><c:axId val="2"/>` + axisScalingXML(c.ValueAxisMin, c.ValueAxisMax) +
		`<c:delete val="0"/><c:axPos val="l"/>` +
		axisTitleXML(c.ValueAxisTitle) +
		`<c:crossAx val="1"/></c:valAx>`
}

func chartScatterAxesXML(c engine.Chart) string {
	return `<c:valAx><c:axId val="1"/>` + axisScalingXML(c.CategoryAxisMin, c.CategoryAxisMax) +
		`<c:delete val="0"/><c:axPos val="b"/>` +
		axisTitleXML(c.CategoryAxisTitle) +
		`<c:crossAx val="2"/></c:valAx>` +
		`<c:valAx><c:axId val="2"/>` + axisScalingXML(c.ValueAxisMin, c.ValueAxisMax) +
		`<c:delete val="0"/><c:axPos val="l"/>` +
		axisTitleXML(c.ValueAxisTitle) +
		`<c:crossAx val="1"/></c:valAx>`
}

func chartDataLabelsXML() string {
	return `<c:dLbls><c:showLegendKey val="0"/><c:showVal val="1"/><c:showCatName val="0"/><c:showSerName val="0"/><c:showPercent val="0"/><c:showBubbleSize val="0"/></c:dLbls>`
}

func chartDataLabelsIf(c engine.Chart) string {
	if c.DataLabels {
		return chartDataLabelsXML()
	}
	return ""
}

func chartGroupingOr(c engine.Chart, def string) string {
	if strings.TrimSpace(c.Grouping) != "" {
		return c.Grouping
	}
	return def
}

func chartLegendPos(c engine.Chart) string {
	switch strings.ToLower(strings.TrimSpace(c.Legend)) {
	case "left":
		return "l"
	case "top":
		return "t"
	case "bottom":
		return "b"
	default:
		return "r"
	}
}

func chartXML(c engine.Chart, sheetName string) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<c:chartSpace xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="` + nsRelationships + `"><c:chart>`)
	b.WriteString(chartTitleXML(c.Title))
	b.WriteString(`<c:plotArea><c:layout/>`)
	switch c.Type {
	case "pie":
		b.WriteString(`<c:pieChart><c:varyColors val="1"/>`)
		for i, s := range c.Series {
			b.WriteString(chartSeriesXML(c, sheetName, i, s))
		}
		b.WriteString(chartDataLabelsIf(c))
		b.WriteString(`</c:pieChart></c:plotArea>`)
	case "doughnut":
		b.WriteString(`<c:doughnutChart><c:varyColors val="1"/>`)
		for i, s := range c.Series {
			b.WriteString(chartSeriesXML(c, sheetName, i, s))
		}
		b.WriteString(chartDataLabelsIf(c))
		hole := c.HoleSize
		if hole == 0 {
			hole = 50
		}
		fmt.Fprintf(&b, `<c:holeSize val="%d"/>`, hole)
		b.WriteString(`</c:doughnutChart></c:plotArea>`)
	case "line":
		fmt.Fprintf(&b, `<c:lineChart><c:grouping val="%s"/><c:varyColors val="0"/>`,
			esc(chartGroupingOr(c, "standard")))
		for i, s := range c.Series {
			b.WriteString(chartSeriesXML(c, sheetName, i, s))
		}
		b.WriteString(chartDataLabelsIf(c))
		b.WriteString(`<c:axId val="1"/><c:axId val="2"/></c:lineChart>`)
		b.WriteString(chartAxesXML(c))
		b.WriteString(`</c:plotArea>`)
	case "area":
		fmt.Fprintf(&b, `<c:areaChart><c:grouping val="%s"/><c:varyColors val="0"/>`,
			esc(chartGroupingOr(c, "standard")))
		for i, s := range c.Series {
			b.WriteString(chartSeriesXML(c, sheetName, i, s))
		}
		b.WriteString(chartDataLabelsIf(c))
		b.WriteString(`<c:axId val="1"/><c:axId val="2"/></c:areaChart>`)
		b.WriteString(chartAxesXML(c))
		b.WriteString(`</c:plotArea>`)
	case "scatter":
		style := strings.TrimSpace(c.ScatterStyle)
		if style == "" {
			style = "lineMarker"
		}
		fmt.Fprintf(&b, `<c:scatterChart><c:scatterStyle val="%s"/><c:varyColors val="0"/>`, esc(style))
		for i, s := range c.Series {
			b.WriteString(chartScatterSeriesXML(c, sheetName, i, s))
		}
		b.WriteString(chartDataLabelsIf(c))
		b.WriteString(`<c:axId val="1"/><c:axId val="2"/></c:scatterChart>`)
		b.WriteString(chartScatterAxesXML(c))
		b.WriteString(`</c:plotArea>`)
	case "radar":
		b.WriteString(`<c:radarChart><c:radarStyle val="marker"/><c:varyColors val="0"/>`)
		for i, s := range c.Series {
			b.WriteString(chartSeriesXML(c, sheetName, i, s))
		}
		b.WriteString(chartDataLabelsIf(c))
		b.WriteString(`<c:axId val="1"/><c:axId val="2"/></c:radarChart>`)
		b.WriteString(chartAxesXML(c))
		b.WriteString(`</c:plotArea>`)
	case "heatmap":
		// Excel has no native heatmap chart; emit a clustered column carrier
		// chart plus a model-only extension marker so the a-sheet round-trip
		// restores the heatmap type.
		b.WriteString(`<c:barChart><c:barDir val="col"/><c:grouping val="clustered"/><c:varyColors val="0"/>`)
		for i, s := range c.Series {
			b.WriteString(chartSeriesXML(c, sheetName, i, s))
		}
		b.WriteString(chartDataLabelsIf(c))
		b.WriteString(`<c:axId val="1"/><c:axId val="2"/></c:barChart>`)
		b.WriteString(chartAxesXML(c))
		b.WriteString(`</c:plotArea>`)
	default:
		barDir := "col"
		if c.Type == "bar" {
			barDir = "bar"
		}
		fmt.Fprintf(&b, `<c:barChart><c:barDir val="%s"/><c:grouping val="%s"/><c:varyColors val="0"/>`,
			barDir, esc(chartGroupingOr(c, "clustered")))
		for i, s := range c.Series {
			b.WriteString(chartSeriesXML(c, sheetName, i, s))
		}
		b.WriteString(chartDataLabelsIf(c))
		b.WriteString(`<c:axId val="1"/><c:axId val="2"/></c:barChart>`)
		b.WriteString(chartAxesXML(c))
		b.WriteString(`</c:plotArea>`)
	}
	if strings.ToLower(strings.TrimSpace(c.Legend)) != "none" {
		fmt.Fprintf(&b, `<c:legend><c:legendPos val="%s"/><c:overlay val="0"/></c:legend>`, chartLegendPos(c))
	}
	b.WriteString(`<c:plotVisOnly val="1"/></c:chart><c:extLst>`)
	b.WriteString(`<c:ext uri="` + chartAuthoredMarker + `"/>`)
	if c.Type == "heatmap" {
		b.WriteString(`<c:ext uri="` + chartHeatmapMarker + `"/>`)
	}
	b.WriteString(`</c:extLst></c:chartSpace>`)
	return b.String()
}

func drawingXML(p *chartPlan) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<xdr:wsDr xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">`)
	for i, item := range p.items {
		c := item.chart
		if p.chartSheet {
			b.WriteString(`<xdr:absoluteAnchor><xdr:pos x="0" y="0"/><xdr:ext cx="8582025" cy="5838825"/>`)
		} else {
			b.WriteString(`<xdr:twoCellAnchor editAs="oneCell">`)
			fmt.Fprintf(&b, `<xdr:from><xdr:col>%d</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>%d</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:from>`, c.C1, c.R1)
			fmt.Fprintf(&b, `<xdr:to><xdr:col>%d</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>%d</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:to>`, c.C2, c.R2)
		}
		b.WriteString(`<xdr:graphicFrame macro=""><xdr:nvGraphicFramePr>`)
		fmt.Fprintf(&b, `<xdr:cNvPr id="%d" name="%s"/>`, i+2, esc(encodeOOXMLText(c.Name)))
		b.WriteString(`<xdr:cNvGraphicFramePr/></xdr:nvGraphicFramePr>`)
		b.WriteString(`<xdr:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/></xdr:xfrm>`)
		b.WriteString(`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/chart"><c:chart xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" xmlns:r="`)
		b.WriteString(nsRelationships)
		b.WriteString(`" r:id="`)
		b.WriteString(esc(item.relID))
		b.WriteString(`"/></a:graphicData></a:graphic></xdr:graphicFrame><xdr:clientData/>`)
		if p.chartSheet {
			b.WriteString(`</xdr:absoluteAnchor>`)
		} else {
			b.WriteString(`</xdr:twoCellAnchor>`)
		}
	}
	b.WriteString(`</xdr:wsDr>`)
	return b.String()
}

func drawingRelsXML(p *chartPlan) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Relationships xmlns="` + nsPkgRels + `">`)
	for _, item := range p.items {
		fmt.Fprintf(&b, `<Relationship Id="%s" Type="%s/chart" Target="../charts/%s"/>`,
			esc(item.relID), nsRelationships, pathpkg.Base(item.part))
	}
	b.WriteString(`</Relationships>`)
	return b.String()
}

func chartSheetDrawingRelID(p *chartPlan) string {
	if p.drawingRelID != "" {
		return p.drawingRelID
	}
	return "rId1"
}

func chartsheetXML(p *chartPlan) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<chartsheet xmlns="` + nsSpreadsheetML + `" xmlns:r="` + nsRelationships + `">`)
	b.WriteString(`<sheetViews><sheetView workbookViewId="0"/></sheetViews>`)
	b.WriteString(`<pageMargins left="0.7" right="0.7" top="0.75" bottom="0.75" header="0.3" footer="0.3"/>`)
	fmt.Fprintf(&b, `<drawing r:id="%s"/>`, esc(chartSheetDrawingRelID(p)))
	b.WriteString(`</chartsheet>`)
	return b.String()
}

func chartSheetRelsXML(p *chartPlan) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Relationships xmlns="` + nsPkgRels + `">`)
	fmt.Fprintf(&b, `<Relationship Id="%s" Type="%s/drawing" Target="../%s"/>`,
		esc(chartSheetDrawingRelID(p)), nsRelationships, esc(strings.TrimPrefix(p.drawingPart, "xl/")))
	b.WriteString(`</Relationships>`)
	return b.String()
}

// Parsing helpers for authored charts.
type xmlChartDrawing struct {
	Anchors         []xmlChartAnchor         `xml:"twoCellAnchor"`
	AbsoluteAnchors []xmlChartAbsoluteAnchor `xml:"absoluteAnchor"`
}

type xmlChartGraphicFrame struct {
	Nv struct {
		CNvPr struct {
			Name string `xml:"name,attr"`
		} `xml:"cNvPr"`
	} `xml:"nvGraphicFramePr"`
	Graphic struct {
		GraphicData struct {
			Chart struct {
				RID string `xml:"id,attr"`
			} `xml:"chart"`
		} `xml:"graphicData"`
	} `xml:"graphic"`
}

type xmlChartAnchor struct {
	From struct {
		Col string `xml:"col"`
		Row string `xml:"row"`
	} `xml:"from"`
	To struct {
		Col string `xml:"col"`
		Row string `xml:"row"`
	} `xml:"to"`
	GraphicFrame xmlChartGraphicFrame `xml:"graphicFrame"`
}

type xmlChartAbsoluteAnchor struct {
	GraphicFrame xmlChartGraphicFrame `xml:"graphicFrame"`
}

type xmlAuthoredTitle struct {
	Tx struct {
		Rich struct {
			P []struct {
				R []struct {
					T string `xml:"t"`
				} `xml:"r"`
			} `xml:"p"`
		} `xml:"rich"`
	} `xml:"tx"`
}

func (t xmlAuthoredTitle) text() string {
	var b strings.Builder
	for _, p := range t.Tx.Rich.P {
		for _, r := range p.R {
			b.WriteString(r.T)
		}
	}
	return strings.TrimSpace(b.String())
}

type xmlAuthoredDLbls struct{}

type xmlAuthoredAxisBound struct {
	Val string `xml:"val,attr"`
}

type xmlAuthoredScaling struct {
	Min *xmlAuthoredAxisBound `xml:"min"`
	Max *xmlAuthoredAxisBound `xml:"max"`
}

type xmlAuthoredChartSpace struct {
	Chart struct {
		Title    xmlAuthoredTitle `xml:"title"`
		PlotArea struct {
			BarChart *struct {
				BarDir struct {
					Val string `xml:"val,attr"`
				} `xml:"barDir"`
				Grouping struct {
					Val string `xml:"val,attr"`
				} `xml:"grouping"`
				Series []xmlAuthoredChartSeries `xml:"ser"`
				DLbls  *xmlAuthoredDLbls        `xml:"dLbls"`
			} `xml:"barChart"`
			LineChart *struct {
				Grouping struct {
					Val string `xml:"val,attr"`
				} `xml:"grouping"`
				Series []xmlAuthoredChartSeries `xml:"ser"`
				DLbls  *xmlAuthoredDLbls        `xml:"dLbls"`
			} `xml:"lineChart"`
			AreaChart *struct {
				Grouping struct {
					Val string `xml:"val,attr"`
				} `xml:"grouping"`
				Series []xmlAuthoredChartSeries `xml:"ser"`
				DLbls  *xmlAuthoredDLbls        `xml:"dLbls"`
			} `xml:"areaChart"`
			PieChart *struct {
				Series []xmlAuthoredChartSeries `xml:"ser"`
				DLbls  *xmlAuthoredDLbls        `xml:"dLbls"`
			} `xml:"pieChart"`
			DoughnutChart *struct {
				Series   []xmlAuthoredChartSeries `xml:"ser"`
				DLbls    *xmlAuthoredDLbls        `xml:"dLbls"`
				HoleSize struct {
					Val string `xml:"val,attr"`
				} `xml:"holeSize"`
			} `xml:"doughnutChart"`
			ScatterChart *struct {
				ScatterStyle struct {
					Val string `xml:"val,attr"`
				} `xml:"scatterStyle"`
				Series []xmlAuthoredChartSeries `xml:"ser"`
				DLbls  *xmlAuthoredDLbls        `xml:"dLbls"`
			} `xml:"scatterChart"`
			RadarChart *struct {
				Series []xmlAuthoredChartSeries `xml:"ser"`
				DLbls  *xmlAuthoredDLbls        `xml:"dLbls"`
			} `xml:"radarChart"`
			CatAx *struct {
				Title   xmlAuthoredTitle   `xml:"title"`
				Scaling xmlAuthoredScaling `xml:"scaling"`
			} `xml:"catAx"`
			ValAx []struct {
				Title   xmlAuthoredTitle   `xml:"title"`
				Scaling xmlAuthoredScaling `xml:"scaling"`
			} `xml:"valAx"`
		} `xml:"plotArea"`
		Legend *struct {
			LegendPos struct {
				Val string `xml:"val,attr"`
			} `xml:"legendPos"`
		} `xml:"legend"`
	} `xml:"chart"`
}

type xmlAuthoredChartSeries struct {
	Tx *struct {
		V      string `xml:"v"`
		StrRef *struct {
			F string `xml:"f"`
		} `xml:"strRef"`
	} `xml:"tx"`
	SpPr *struct {
		SolidFill *struct {
			SrgbClr *struct {
				Val string `xml:"val,attr"`
			} `xml:"srgbClr"`
		} `xml:"solidFill"`
	} `xml:"spPr"`
	Cat *struct {
		StrRef *struct {
			F string `xml:"f"`
		} `xml:"strRef"`
		NumRef *struct {
			F string `xml:"f"`
		} `xml:"numRef"`
		MultiLvlStrRef *struct {
			F string `xml:"f"`
		} `xml:"multiLvlStrRef"`
	} `xml:"cat"`
	Val struct {
		NumRef struct {
			F string `xml:"f"`
		} `xml:"numRef"`
	} `xml:"val"`
	XVal *struct {
		NumRef *struct {
			F string `xml:"f"`
		} `xml:"numRef"`
	} `xml:"xVal"`
	YVal *struct {
		NumRef *struct {
			F string `xml:"f"`
		} `xml:"numRef"`
	} `xml:"yVal"`
}

func parseAuthoredSeriesColor(s xmlAuthoredChartSeries) string {
	if s.SpPr == nil || s.SpPr.SolidFill == nil || s.SpPr.SolidFill.SrgbClr == nil {
		return ""
	}
	raw := strings.ToUpper(strings.TrimSpace(s.SpPr.SolidFill.SrgbClr.Val))
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) == 8 && strings.HasPrefix(raw, "FF") {
		raw = raw[2:]
	}
	if len(raw) != 6 {
		return ""
	}
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'A' && ch <= 'F')) {
			return ""
		}
	}
	return "#" + raw
}

func parseAuthoredBound(b *xmlAuthoredAxisBound) *float64 {
	if b == nil {
		return nil
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(b.Val), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}

func parseAuthoredBounds(sc xmlAuthoredScaling) (*float64, *float64) {
	lo, hi := parseAuthoredBound(sc.Min), parseAuthoredBound(sc.Max)
	if lo != nil && hi != nil && *lo >= *hi {
		return nil, nil
	}
	return lo, hi
}

func authoredSeriesName(s xmlAuthoredChartSeries) (string, bool) {
	if s.Tx == nil {
		return "", false
	}
	if s.Tx.StrRef != nil && strings.TrimSpace(s.Tx.StrRef.F) != "" {
		return s.Tx.StrRef.F, false
	}
	if strings.TrimSpace(s.Tx.V) != "" {
		return decodeOOXMLText(s.Tx.V), true
	}
	return "", false
}

func parseAuthoredSeries(raw []xmlAuthoredChartSeries) (string, []engine.ChartSeries) {
	var cats string
	series := make([]engine.ChartSeries, 0, len(raw))
	for _, s := range raw {
		ser := engine.ChartSeries{Values: s.Val.NumRef.F}
		if name, literal := authoredSeriesName(s); name != "" {
			ser.Name = name
			ser.NameLiteral = literal
		}
		ser.Color = parseAuthoredSeriesColor(s)
		if cats == "" && s.Cat != nil {
			switch {
			case s.Cat.StrRef != nil:
				cats = s.Cat.StrRef.F
			case s.Cat.NumRef != nil:
				cats = s.Cat.NumRef.F
			case s.Cat.MultiLvlStrRef != nil:
				cats = s.Cat.MultiLvlStrRef.F
			}
		}
		series = append(series, ser)
	}
	return cats, series
}

func parseAuthoredScatterSeries(raw []xmlAuthoredChartSeries) (string, []engine.ChartSeries) {
	var cats string
	series := make([]engine.ChartSeries, 0, len(raw))
	for _, s := range raw {
		var ser engine.ChartSeries
		if s.YVal != nil && s.YVal.NumRef != nil {
			ser.Values = s.YVal.NumRef.F
		} else {
			ser.Values = s.Val.NumRef.F
		}
		if name, literal := authoredSeriesName(s); name != "" {
			ser.Name = name
			ser.NameLiteral = literal
		}
		ser.Color = parseAuthoredSeriesColor(s)
		if cats == "" && s.XVal != nil && s.XVal.NumRef != nil {
			cats = s.XVal.NumRef.F
		}
		series = append(series, ser)
	}
	return cats, series
}

func parseAuthoredGrouping(v string, def string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "clustered":
		return "clustered"
	case "standard":
		return "standard"
	case "stacked":
		return "stacked"
	case "percentstacked":
		return "percentStacked"
	case "":
		return def
	default:
		return def
	}
}

func parseAuthoredChart(data []byte, name string, sheet uint16, r1, c1, r2, c2 uint32) (engine.Chart, bool) {
	var doc xmlAuthoredChartSpace
	if err := xml.Unmarshal(data, &doc); err != nil {
		return engine.Chart{}, false
	}
	chart := engine.Chart{
		Name: name, Sheet: sheet, R1: r1, C1: c1, R2: r2, C2: c2,
		Legend: "none",
	}
	switch {
	case doc.Chart.PlotArea.BarChart != nil:
		if strings.EqualFold(doc.Chart.PlotArea.BarChart.BarDir.Val, "bar") {
			chart.Type = "bar"
		} else {
			chart.Type = "column"
		}
		chart.Grouping = parseAuthoredGrouping(doc.Chart.PlotArea.BarChart.Grouping.Val, "clustered")
		chart.DataLabels = doc.Chart.PlotArea.BarChart.DLbls != nil
		chart.Categories, chart.Series = parseAuthoredSeries(doc.Chart.PlotArea.BarChart.Series)
	case doc.Chart.PlotArea.LineChart != nil:
		chart.Type = "line"
		chart.Grouping = parseAuthoredGrouping(doc.Chart.PlotArea.LineChart.Grouping.Val, "standard")
		chart.DataLabels = doc.Chart.PlotArea.LineChart.DLbls != nil
		chart.Categories, chart.Series = parseAuthoredSeries(doc.Chart.PlotArea.LineChart.Series)
	case doc.Chart.PlotArea.AreaChart != nil:
		chart.Type = "area"
		chart.Grouping = parseAuthoredGrouping(doc.Chart.PlotArea.AreaChart.Grouping.Val, "standard")
		chart.DataLabels = doc.Chart.PlotArea.AreaChart.DLbls != nil
		chart.Categories, chart.Series = parseAuthoredSeries(doc.Chart.PlotArea.AreaChart.Series)
	case doc.Chart.PlotArea.PieChart != nil:
		chart.Type = "pie"
		chart.DataLabels = doc.Chart.PlotArea.PieChart.DLbls != nil
		chart.Categories, chart.Series = parseAuthoredSeries(doc.Chart.PlotArea.PieChart.Series)
	case doc.Chart.PlotArea.DoughnutChart != nil:
		chart.Type = "doughnut"
		chart.DataLabels = doc.Chart.PlotArea.DoughnutChart.DLbls != nil
		if n, err := strconv.Atoi(strings.TrimSpace(doc.Chart.PlotArea.DoughnutChart.HoleSize.Val)); err == nil && n > 0 && n <= 90 {
			chart.HoleSize = uint8(n)
		}
		chart.Categories, chart.Series = parseAuthoredSeries(doc.Chart.PlotArea.DoughnutChart.Series)
	case doc.Chart.PlotArea.ScatterChart != nil:
		chart.Type = "scatter"
		chart.DataLabels = doc.Chart.PlotArea.ScatterChart.DLbls != nil
		switch strings.ToLower(strings.TrimSpace(doc.Chart.PlotArea.ScatterChart.ScatterStyle.Val)) {
		case "marker":
			chart.ScatterStyle = "marker"
		case "line":
			chart.ScatterStyle = "line"
		case "smooth":
			chart.ScatterStyle = "smooth"
		case "smoothmarker":
			chart.ScatterStyle = "smoothMarker"
		default:
			chart.ScatterStyle = "lineMarker"
		}
		chart.Categories, chart.Series = parseAuthoredScatterSeries(doc.Chart.PlotArea.ScatterChart.Series)
	case doc.Chart.PlotArea.RadarChart != nil:
		chart.Type = "radar"
		chart.DataLabels = doc.Chart.PlotArea.RadarChart.DLbls != nil
		chart.Categories, chart.Series = parseAuthoredSeries(doc.Chart.PlotArea.RadarChart.Series)
	default:
		return engine.Chart{}, false
	}
	if strings.Contains(string(data), chartHeatmapMarker) {
		chart.Type = "heatmap"
		chart.Grouping = ""
	}
	chart.Title = doc.Chart.Title.text()
	if doc.Chart.PlotArea.CatAx != nil {
		chart.CategoryAxisTitle = doc.Chart.PlotArea.CatAx.Title.text()
		chart.CategoryAxisMin, chart.CategoryAxisMax = parseAuthoredBounds(doc.Chart.PlotArea.CatAx.Scaling)
	}
	if chart.Type == "scatter" {
		if len(doc.Chart.PlotArea.ValAx) > 0 {
			chart.CategoryAxisTitle = doc.Chart.PlotArea.ValAx[0].Title.text()
			chart.CategoryAxisMin, chart.CategoryAxisMax = parseAuthoredBounds(doc.Chart.PlotArea.ValAx[0].Scaling)
		}
		if len(doc.Chart.PlotArea.ValAx) > 1 {
			chart.ValueAxisTitle = doc.Chart.PlotArea.ValAx[1].Title.text()
			chart.ValueAxisMin, chart.ValueAxisMax = parseAuthoredBounds(doc.Chart.PlotArea.ValAx[1].Scaling)
		}
	} else if len(doc.Chart.PlotArea.ValAx) > 0 {
		chart.ValueAxisTitle = doc.Chart.PlotArea.ValAx[0].Title.text()
		chart.ValueAxisMin, chart.ValueAxisMax = parseAuthoredBounds(doc.Chart.PlotArea.ValAx[0].Scaling)
	}
	switch chart.Type {
	case "pie", "doughnut", "heatmap":
		chart.CategoryAxisMin, chart.CategoryAxisMax = nil, nil
		chart.ValueAxisMin, chart.ValueAxisMax = nil, nil
	case "radar":
		chart.CategoryAxisMin, chart.CategoryAxisMax = nil, nil
	}
	if doc.Chart.Legend != nil {
		switch strings.ToLower(strings.TrimSpace(doc.Chart.Legend.LegendPos.Val)) {
		case "l", "left":
			chart.Legend = "left"
		case "t", "top":
			chart.Legend = "top"
		case "b", "bottom":
			chart.Legend = "bottom"
		default:
			chart.Legend = "right"
		}
	}
	if len(chart.Series) == 0 {
		return engine.Chart{}, false
	}
	for _, s := range chart.Series {
		if strings.TrimSpace(s.Values) == "" {
			return engine.Chart{}, false
		}
	}
	if strings.TrimSpace(chart.Name) == "" {
		chart.Name = fmt.Sprintf("Chart%d", r1+1)
	}
	return chart, true
}

func parseDrawingAnchorUint(s string) (uint32, bool) {
	n, err := strconv.ParseUint(strings.TrimSpace(s), 10, 32)
	if err != nil {
		return 0, false
	}
	return uint32(n), true
}

func uniqueChartName(wb *engine.Workbook, name, sheetName string) string {
	if _, exists := wb.Chart(name); !exists {
		return name
	}
	base := name
	suffix := strings.TrimSpace(sheetName)
	for i := 1; ; i++ {
		candidate := base
		if suffix != "" {
			if i == 1 {
				candidate = fmt.Sprintf("%s (%s)", base, suffix)
			} else {
				candidate = fmt.Sprintf("%s (%s %d)", base, suffix, i)
			}
		} else {
			candidate = fmt.Sprintf("%s %d", base, i)
		}
		if _, exists := wb.Chart(candidate); !exists {
			return candidate
		}
	}
}

// parseChartPart parses one chart part into a model. Sidecar chart
// style/color-style relationships are tolerated and their parts returned so
// the caller can consume them; any other chart relationship keeps the chart
// unmodeled so its package parts stay verbatim.
func parseChartPart(files map[string]*zip.File, part, name string, sheet uint16, chartSheet bool, r1, c1, r2, c2 uint32) (engine.Chart, []string, bool) {
	data, err := readPart(files, part)
	if err != nil {
		return engine.Chart{}, nil, false
	}
	var sidecars []string
	relsPath := partRelsPath(part)
	if findPart(files, relsPath) != nil {
		relsData, err := readPart(files, relsPath)
		if err != nil {
			return engine.Chart{}, nil, false
		}
		var rels xmlRelationships
		if err := xml.Unmarshal(relsData, &rels); err != nil {
			return engine.Chart{}, nil, false
		}
		sidecars = append(sidecars, relsPath)
		for _, rel := range rels.Relationships {
			if !strings.HasSuffix(rel.Type, "/chartStyle") && !strings.HasSuffix(rel.Type, "/chartColorStyle") {
				return engine.Chart{}, nil, false
			}
			sidecars = append(sidecars, resolveRelTarget(pathpkg.Dir(part), rel.Target))
		}
	}
	chart, ok := parseAuthoredChart(data, name, sheet, r1, c1, r2, c2)
	if !ok {
		return engine.Chart{}, nil, false
	}
	chart.ChartSheet = chartSheet
	return chart, sidecars, true
}

// consumeSheetCharts parses worksheet and chart-sheet drawings into Chart
// models and removes their drawing/chart/sidecar parts from PackageExtras so
// the writer regenerates them from modeled charts.
func consumeSheetCharts(wb *engine.Workbook, extras *engine.PackageExtras, files map[string]*zip.File, sheetPaths []string) (map[uint16]bool, error) {
	if extras == nil {
		return nil, nil
	}
	chartSheets := make(map[uint16]bool)
	sheets := make([]int, 0, len(extras.SheetRels))
	for s := range extras.SheetRels {
		sheets = append(sheets, int(s))
	}
	sort.Ints(sheets)
	for _, s := range sheets {
		sheet := uint16(s)
		if _, isChart := extras.ChartSheetRelIDs[sheet]; isChart {
			continue
		}
		rels := extras.SheetRels[sheet]
		var drawingRel *engine.PackageRel
		for i := range rels {
			if strings.HasSuffix(rels[i].Type, "/drawing") {
				rel := rels[i]
				drawingRel = &rel
				break
			}
		}
		if drawingRel == nil {
			continue
		}
		drawingPart := resolveRelTarget("xl/worksheets", drawingRel.Target)
		drawingData, err := readPart(files, drawingPart)
		if err != nil {
			continue
		}
		var drawing xmlChartDrawing
		if err := xml.Unmarshal(drawingData, &drawing); err != nil || len(drawing.Anchors) == 0 {
			continue
		}
		drawingRelsPath := partRelsPath(drawingPart)
		relsData, err := readPart(files, drawingRelsPath)
		if err != nil {
			continue
		}
		var drels xmlRelationships
		if err := xml.Unmarshal(relsData, &drels); err != nil {
			continue
		}
		targets := make(map[string]string, len(drels.Relationships))
		for _, r := range drels.Relationships {
			targets[r.ID] = r.Target
		}
		type parsedChart struct {
			chart    engine.Chart
			part     string
			sidecars []string
		}
		parsed := make([]parsedChart, 0, len(drawing.Anchors))
		ok := true
		for _, anchor := range drawing.Anchors {
			rid := strings.TrimSpace(anchor.GraphicFrame.Graphic.GraphicData.Chart.RID)
			if rid == "" {
				ok = false
				break
			}
			target, exists := targets[rid]
			if !exists {
				ok = false
				break
			}
			part := resolveRelTarget(pathpkg.Dir(drawingPart), target)
			r1, ok1 := parseDrawingAnchorUint(anchor.From.Row)
			c1, ok2 := parseDrawingAnchorUint(anchor.From.Col)
			r2, ok3 := parseDrawingAnchorUint(anchor.To.Row)
			c2, ok4 := parseDrawingAnchorUint(anchor.To.Col)
			if !ok1 || !ok2 || !ok3 || !ok4 {
				ok = false
				break
			}
			chart, sidecars, good := parseChartPart(files, part, anchor.GraphicFrame.Nv.CNvPr.Name, sheet, false, r1, c1, r2, c2)
			if !good {
				ok = false
				break
			}
			parsed = append(parsed, parsedChart{chart: chart, part: part, sidecars: sidecars})
		}
		if !ok || len(parsed) == 0 {
			continue
		}
		for _, pc := range parsed {
			chart := pc.chart
			chart.Name = uniqueChartName(wb, chart.Name, wb.SheetName(sheet))
			if err := wb.SetChart(chart); err != nil {
				return nil, fmt.Errorf("chart %s: %w", chart.Name, err)
			}
		}
		chartSheets[sheet] = true
		var kept []engine.PackageRel
		for _, rel := range rels {
			if strings.HasSuffix(rel.Type, "/drawing") {
				continue
			}
			kept = append(kept, rel)
		}
		if len(kept) == 0 {
			delete(extras.SheetRels, sheet)
		} else {
			extras.SheetRels[sheet] = kept
		}
		consumed := map[string]bool{drawingPart: true, drawingRelsPath: true}
		for _, pc := range parsed {
			consumed[pc.part] = true
			for _, sp := range pc.sidecars {
				consumed[sp] = true
			}
		}
		dropExtraParts(extras, consumed)
	}
	if err := consumeChartSheets(wb, extras, files, sheetPaths); err != nil {
		return nil, err
	}
	return chartSheets, nil
}

// consumeChartSheets parses chart-sheet drawings (absolute or cell anchors)
// into Chart models with ChartSheet set, consuming the chartsheet, drawing,
// chart, sidecar, and relationship parts so the writer regenerates them.
func consumeChartSheets(wb *engine.Workbook, extras *engine.PackageExtras, files map[string]*zip.File, sheetPaths []string) error {
	if extras == nil || len(extras.ChartSheetRelIDs) == 0 {
		return nil
	}
	indexes := make([]int, 0, len(extras.ChartSheetRelIDs))
	for s := range extras.ChartSheetRelIDs {
		indexes = append(indexes, int(s))
	}
	sort.Ints(indexes)
	for _, si := range indexes {
		sheet := uint16(si)
		rid := extras.ChartSheetRelIDs[sheet]
		if int(sheet) >= len(sheetPaths) {
			continue
		}
		sheetPath := sheetPaths[sheet]
		rawSheet, err := readPart(files, sheetPath)
		if err != nil {
			continue
		}
		var sheetDoc struct {
			Drawing *struct {
				RID string `xml:"id,attr"`
			} `xml:"drawing"`
		}
		if err := xml.Unmarshal(rawSheet, &sheetDoc); err != nil || sheetDoc.Drawing == nil || strings.TrimSpace(sheetDoc.Drawing.RID) == "" {
			continue
		}
		rels := extras.SheetRels[sheet]
		var drawingRel *engine.PackageRel
		others := 0
		for i := range rels {
			if strings.HasSuffix(rels[i].Type, "/drawing") {
				if drawingRel == nil {
					rel := rels[i]
					drawingRel = &rel
				}
				continue
			}
			others++
		}
		if drawingRel == nil || others > 0 {
			continue
		}
		drawingPart := resolveRelTarget(pathpkg.Dir(sheetPath), drawingRel.Target)
		drawingData, err := readPart(files, drawingPart)
		if err != nil {
			continue
		}
		var drawing xmlChartDrawing
		if err := xml.Unmarshal(drawingData, &drawing); err != nil {
			continue
		}
		drawingRelsPath := partRelsPath(drawingPart)
		relsData, err := readPart(files, drawingRelsPath)
		if err != nil {
			continue
		}
		var drels xmlRelationships
		if err := xml.Unmarshal(relsData, &drels); err != nil {
			continue
		}
		targets := make(map[string]string, len(drels.Relationships))
		for _, r := range drels.Relationships {
			targets[r.ID] = r.Target
		}
		type parsedChart struct {
			chart    engine.Chart
			part     string
			sidecars []string
		}
		var parsed []parsedChart
		ok := true
		addAnchor := func(frame xmlChartGraphicFrame, r1, c1, r2, c2 uint32) {
			if !ok {
				return
			}
			chartRID := strings.TrimSpace(frame.Graphic.GraphicData.Chart.RID)
			if chartRID == "" {
				ok = false
				return
			}
			target, exists := targets[chartRID]
			if !exists {
				ok = false
				return
			}
			part := resolveRelTarget(pathpkg.Dir(drawingPart), target)
			chart, sidecars, good := parseChartPart(files, part, frame.Nv.CNvPr.Name, sheet, true, r1, c1, r2, c2)
			if !good {
				ok = false
				return
			}
			parsed = append(parsed, parsedChart{chart: chart, part: part, sidecars: sidecars})
		}
		if len(drawing.AbsoluteAnchors) > 0 {
			for _, anchor := range drawing.AbsoluteAnchors {
				addAnchor(anchor.GraphicFrame, 0, 0, 0, 0)
			}
		} else {
			for _, anchor := range drawing.Anchors {
				r1, ok1 := parseDrawingAnchorUint(anchor.From.Row)
				c1, ok2 := parseDrawingAnchorUint(anchor.From.Col)
				r2, ok3 := parseDrawingAnchorUint(anchor.To.Row)
				c2, ok4 := parseDrawingAnchorUint(anchor.To.Col)
				if !ok1 || !ok2 || !ok3 || !ok4 {
					ok = false
					break
				}
				addAnchor(anchor.GraphicFrame, r1, c1, r2, c2)
			}
		}
		if !ok || len(parsed) == 0 {
			continue
		}
		for _, pc := range parsed {
			chart := pc.chart
			chart.Name = uniqueChartName(wb, chart.Name, wb.SheetName(sheet))
			if err := wb.SetChart(chart); err != nil {
				return fmt.Errorf("chart %s: %w", chart.Name, err)
			}
		}
		consumed := map[string]bool{
			sheetPath:               true,
			partRelsPath(sheetPath): true,
			drawingPart:             true,
			drawingRelsPath:         true,
		}
		for _, pc := range parsed {
			consumed[pc.part] = true
			for _, sp := range pc.sidecars {
				consumed[sp] = true
			}
		}
		dropExtraParts(extras, consumed)
		delete(extras.SheetRels, sheet)
		keptWB := extras.WorkbookRels[:0]
		for _, rel := range extras.WorkbookRels {
			if rel.ID == rid {
				continue
			}
			keptWB = append(keptWB, rel)
		}
		extras.WorkbookRels = keptWB
		delete(extras.ChartSheetRelIDs, sheet)
	}
	return nil
}
