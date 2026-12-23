package xlsx

import (
	"encoding/xml"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

const (
	scenarioModelsPart        = "xl/scenarioModels.xml"
	scenarioModelsNS          = "urn:calc-go-engine:scenarios:1"
	scenarioModelsRelType     = "http://calc-go-engine.dev/relationships/scenarioModels"
	scenarioModelsContentType = "application/vnd.calc-go-engine.scenario-models+xml"
)

type scenarioModelsWritePlan struct {
	Part            string
	Content         string
	Write           bool
	GenRel          *engine.PackageRel
	ContentTypePart string
}

type xmlScenarioModels struct {
	Scenarios *xmlScenarioModelList `xml:"scenarios"`
}

type xmlScenarioModelList struct {
	Items []xmlScenarioModel `xml:"scenario"`
}

type xmlScenarioModel struct {
	Name    string                  `xml:"name,attr"`
	Comment string                  `xml:"comment,attr"`
	User    string                  `xml:"user,attr"`
	Locked  string                  `xml:"locked,attr"`
	Hidden  string                  `xml:"hidden,attr"`
	Inputs  []xmlScenarioModelInput `xml:"input"`
}

type xmlScenarioModelInput struct {
	Sheet string `xml:"sheet,attr"`
	Ref   string `xml:"r,attr"`
	Type  string `xml:"type,attr"`
	Value string `xml:"value,attr"`
}

// scenarioIsCrossSheet reports whether inputs span more than one worksheet.
// OOXML per-sheet <scenarios> groups can only encode local cell references, so
// cross-sheet scenarios travel in the modeled xl/scenarioModels.xml part.
func scenarioIsCrossSheet(sc engine.Scenario) bool {
	if len(sc.Inputs) == 0 {
		return false
	}
	sheet := sc.Inputs[0].Coord.Sheet()
	for _, in := range sc.Inputs[1:] {
		if in.Coord.Sheet() != sheet {
			return true
		}
	}
	return false
}

func planScenarioModels(snap *engine.Snapshot, extras engine.PackageExtras, usedWB map[string]bool) scenarioModelsWritePlan {
	hasCross := false
	for _, sc := range snap.Scenarios {
		if scenarioIsCrossSheet(sc) {
			hasCross = true
			break
		}
	}
	if !hasCross {
		return scenarioModelsWritePlan{}
	}
	plan := scenarioModelsWritePlan{
		Part:    scenarioModelsPart,
		Content: scenarioModelsXML(snap),
		Write:   true,
	}
	hasRel := false
	for _, r := range extras.WorkbookRels {
		if strings.HasSuffix(r.Type, "/scenarioModels") {
			hasRel = true
			break
		}
	}
	if !hasRel {
		plan.GenRel = &engine.PackageRel{
			ID:     allocRelID(usedWB),
			Type:   scenarioModelsRelType,
			Target: strings.TrimPrefix(scenarioModelsPart, "xl/"),
		}
	}
	target := "/" + scenarioModelsPart
	hasContentType := false
	for _, o := range extras.ContentTypeOverrides {
		if strings.EqualFold(strings.TrimSpace(o.PartName), target) &&
			strings.EqualFold(strings.TrimSpace(o.ContentType), scenarioModelsContentType) {
			hasContentType = true
			break
		}
	}
	if !hasContentType {
		plan.ContentTypePart = scenarioModelsPart
	}
	return plan
}

func scenarioModelsXML(snap *engine.Snapshot) string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<scenarioModels xmlns="` + scenarioModelsNS + `">`)
	b.WriteString(`<scenarios>`)
	for _, sc := range snap.Scenarios {
		if !scenarioIsCrossSheet(sc) {
			continue
		}
		fmt.Fprintf(&b, `<scenario name="%s"`, esc(encodeOOXMLText(sc.Name)))
		if sc.Locked {
			b.WriteString(` locked="1"`)
		}
		if sc.Hidden {
			b.WriteString(` hidden="1"`)
		}
		if sc.User != "" {
			fmt.Fprintf(&b, ` user="%s"`, esc(encodeOOXMLText(sc.User)))
		}
		if sc.Comment != "" {
			fmt.Fprintf(&b, ` comment="%s"`, esc(encodeOOXMLText(sc.Comment)))
		}
		b.WriteByte('>')
		for _, in := range sc.Inputs {
			typ, val := scenarioModelValueAttrs(snap, in.Value)
			fmt.Fprintf(&b, `<input sheet="%d" r="%s" type="%s" value="%s"/>`,
				in.Coord.Sheet(), cellRef(in.Coord), typ, esc(encodeOOXMLText(val)))
		}
		b.WriteString(`</scenario>`)
	}
	b.WriteString(`</scenarios></scenarioModels>`)
	return b.String()
}

func scenarioModelValueAttrs(snap *engine.Snapshot, v cell.CellValue) (typ, value string) {
	switch v.Type {
	case cell.TypeNumber:
		return "number", strconv.FormatFloat(v.Num, 'g', -1, 64)
	case cell.TypeBool:
		if v.Bool {
			return "bool", "1"
		}
		return "bool", "0"
	case cell.TypeString:
		return "string", snap.In.Get(v.Handle)
	case cell.TypeError:
		return "error", v.Err.Literal()
	default:
		return "empty", ""
	}
}

func parseScenarioModelsXML(data []byte) (xmlScenarioModels, error) {
	var doc xmlScenarioModels
	if err := xml.Unmarshal(data, &doc); err != nil {
		return xmlScenarioModels{}, fmt.Errorf("xlsx: parse scenario models: %w", err)
	}
	return doc, nil
}

func parseScenarioModelSheet(raw string) (uint16, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	n, err := strconv.ParseUint(s, 10, 32)
	if err != nil || n > 0xFFFF {
		return 0, fmt.Errorf("xlsx: scenario models sheet %q is invalid", raw)
	}
	return uint16(n), nil
}

func parseScenarioModelValue(wb *engine.Workbook, rawType, rawValue string) (cell.CellValue, error) {
	switch strings.ToLower(strings.TrimSpace(rawType)) {
	case "", "empty":
		return cell.NewEmpty(), nil
	case "number":
		f, err := strconv.ParseFloat(strings.TrimSpace(rawValue), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return cell.CellValue{}, fmt.Errorf("xlsx: scenario models number %q is invalid", rawValue)
		}
		return cell.NewNumber(f), nil
	case "string":
		return cell.NewString(wb.Intern(rawValue)), nil
	case "bool":
		switch strings.ToLower(strings.TrimSpace(rawValue)) {
		case "1", "true":
			return cell.NewBool(true), nil
		case "0", "false":
			return cell.NewBool(false), nil
		default:
			return cell.CellValue{}, fmt.Errorf("xlsx: scenario models bool %q is invalid", rawValue)
		}
	case "error":
		code, ok := cell.ErrFromLiteral(strings.TrimSpace(rawValue))
		if !ok {
			return cell.CellValue{}, fmt.Errorf("xlsx: scenario models error %q is invalid", rawValue)
		}
		return cell.NewError(code), nil
	default:
		return cell.CellValue{}, fmt.Errorf("xlsx: scenario models value type %q is invalid", rawType)
	}
}

func parseXMLScenarioModel(wb *engine.Workbook, xm xmlScenarioModel) (engine.Scenario, error) {
	sc := engine.Scenario{
		Name:    decodeOOXMLText(xm.Name),
		Comment: decodeOOXMLText(xm.Comment),
		User:    decodeOOXMLText(xm.User),
		Locked:  parseXMLBool(xm.Locked),
		Hidden:  parseXMLBool(xm.Hidden),
	}
	for _, xi := range xm.Inputs {
		sheet, err := parseScenarioModelSheet(xi.Sheet)
		if err != nil {
			return engine.Scenario{}, err
		}
		coord, ok := cell.ParseA1(strings.TrimSpace(decodeOOXMLText(xi.Ref)), sheet)
		if !ok {
			return engine.Scenario{}, fmt.Errorf("xlsx: scenario models input ref %q is invalid", xi.Ref)
		}
		value, err := parseScenarioModelValue(wb, xi.Type, decodeOOXMLText(xi.Value))
		if err != nil {
			return engine.Scenario{}, err
		}
		sc.Inputs = append(sc.Inputs, engine.ScenarioInput{Coord: coord, Value: value})
	}
	return sc, nil
}

func applyScenarioModels(wb *engine.Workbook, doc xmlScenarioModels) error {
	if doc.Scenarios == nil {
		return nil
	}
	for _, xm := range doc.Scenarios.Items {
		sc, err := parseXMLScenarioModel(wb, xm)
		if err != nil {
			return err
		}
		if err := wb.SetScenario(sc); err != nil {
			return fmt.Errorf("xlsx: scenario %q: %w", sc.Name, err)
		}
	}
	return nil
}

// consumeScenarioModels loads the modeled xl/scenarioModels.xml part into wb
// and removes the part, relationship, and content-type override from extras so
// the writer regenerates them from the workbook model.
func consumeScenarioModels(wb *engine.Workbook, extras *engine.PackageExtras) error {
	path := ""
	relIdx := -1
	for i, r := range extras.WorkbookRels {
		if strings.HasSuffix(r.Type, "/scenarioModels") {
			path = partPath(r.Target)
			relIdx = i
			break
		}
	}
	if path == "" {
		for name := range extras.Parts {
			if strings.EqualFold(name, scenarioModelsPart) {
				path = name
				break
			}
		}
	}
	if path == "" {
		return nil
	}
	partName := ""
	var data []byte
	for name, raw := range extras.Parts {
		if strings.EqualFold(name, path) {
			partName = name
			data = raw
			break
		}
	}
	if partName == "" {
		return nil
	}
	doc, err := parseScenarioModelsXML(data)
	if err != nil {
		return err
	}
	if err := applyScenarioModels(wb, doc); err != nil {
		return err
	}
	delete(extras.Parts, partName)
	if relIdx >= 0 {
		extras.WorkbookRels = append(extras.WorkbookRels[:relIdx], extras.WorkbookRels[relIdx+1:]...)
	}
	if len(extras.ContentTypeOverrides) > 0 {
		target := "/" + strings.TrimPrefix(partName, "/")
		kept := extras.ContentTypeOverrides[:0]
		for _, o := range extras.ContentTypeOverrides {
			if strings.EqualFold(strings.TrimSpace(o.PartName), target) {
				continue
			}
			kept = append(kept, o)
		}
		extras.ContentTypeOverrides = kept
	}
	return nil
}
