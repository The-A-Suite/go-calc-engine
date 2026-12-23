package xlsx

import (
	"encoding/xml"
	"fmt"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/engine"
)

type xmlProtectedRanges struct {
	Ranges []xmlProtectedRange `xml:"protectedRange"`
	ExtLst *struct{}           `xml:"extLst"`
}

type xmlProtectedRange struct {
	Sqref              string    `xml:"sqref,attr"`
	Name               string    `xml:"name,attr"`
	SecurityDescriptor string    `xml:"securityDescriptor,attr"`
	Password           string    `xml:"password,attr"`
	AlgorithmName      string    `xml:"algorithmName,attr"`
	HashValue          string    `xml:"hashValue,attr"`
	SaltValue          string    `xml:"saltValue,attr"`
	SpinCount          string    `xml:"spinCount,attr"`
	ExtLst             *struct{} `xml:"extLst"`
}

func applySheetProtectedRanges(wb *engine.Workbook, sheet uint16, raw string) (bool, error) {
	var doc xmlProtectedRanges
	if err := xml.Unmarshal([]byte(raw), &doc); err != nil || len(doc.Ranges) == 0 || doc.ExtLst != nil {
		return false, nil
	}
	var specs []engine.ProtectedRange
	for _, xr := range doc.Ranges {
		if xr.ExtLst != nil {
			return false, nil
		}
		ranges := parseSqref(sheet, xr.Sqref)
		if len(ranges) == 0 {
			return false, nil
		}
		hash := passwordHashFromXML(xr.Password, xr.AlgorithmName, xr.HashValue, xr.SaltValue, xr.SpinCount)
		for _, rg := range ranges {
			specs = append(specs, engine.ProtectedRange{
				Sheet: sheet,
				R1:    rg.R1, C1: rg.C1, R2: rg.R2, C2: rg.C2,
				Name:               decodeOOXMLText(xr.Name),
				PasswordHash:       hash,
				SecurityDescriptor: xr.SecurityDescriptor,
			})
		}
	}
	var ids []uint32
	for _, spec := range specs {
		id, err := wb.SetProtectedRange(spec)
		if err != nil {
			for _, added := range ids {
				wb.DeleteProtectedRange(added)
			}
			return false, err
		}
		ids = append(ids, id)
	}
	return true, nil
}

func protectedRangesXML(snap *engine.Snapshot, sheetID uint16) string {
	var rules []engine.ProtectedRange
	for _, pr := range snap.ProtectedRanges {
		if pr.Sheet == sheetID {
			rules = append(rules, pr)
		}
	}
	if len(rules) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<protectedRanges count="%d">`, len(rules))
	for _, pr := range rules {
		b.WriteString(`<protectedRange`)
		if pr.Name != "" {
			fmt.Fprintf(&b, ` name="%s"`, esc(encodeOOXMLText(pr.Name)))
		}
		if pr.SecurityDescriptor != "" {
			fmt.Fprintf(&b, ` securityDescriptor="%s"`, esc(pr.SecurityDescriptor))
		}
		appendPasswordHashAttrs(&b, pr.PasswordHash,
			"password", "algorithmName", "hashValue", "saltValue", "spinCount")
		fmt.Fprintf(&b, ` sqref="%s"/>`, rangeRef(pr.R1, pr.C1, pr.R2, pr.C2))
	}
	b.WriteString(`</protectedRanges>`)
	return b.String()
}
