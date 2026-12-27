package engine

import (
	"sort"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// PackageRel is one OOXML package relationship entry.
type PackageRel struct {
	ID         string
	Type       string
	Target     string
	TargetMode string
}

// ContentTypeEntry is one [Content_Types].xml Default (when Extension is set)
// or Override (when PartName is set) entry.
type ContentTypeEntry struct {
	Extension   string
	PartName    string
	ContentType string
}

// ODSManifestEntry is one ODS package manifest.xml file entry preserved for
// auxiliary parts (embedded chart objects, pictures, thumbnails, ...).
type ODSManifestEntry struct {
	FullPath  string
	Version   string
	MediaType string
}

// ODSProtectionKey preserves raw ODS sheet-protection key metadata.
type ODSProtectionKey struct {
	Key       string
	Digest    string
	DigestAlt string
}

// ODSRaw preserves unmodeled OpenDocument Spreadsheet package content and XML
// constructs across ODS read/write round-trips: non-core ZIP parts (embedded
// charts, pictures, thumbnails), raw XML elements for drawings/data-pilot
// tables and other unmodeled constructs, preserved style definitions, extra
// namespace bindings, and raw protection keys.
type ODSRaw struct {
	Parts               map[string][]byte
	Manifest            []ODSManifestEntry
	SpreadsheetElements []string
	SheetElements       map[uint16][]string
	CellElements        map[cell.Coord][]string
	Styles              []string
	DefaultStyles       []string
	Namespaces          map[string]string // generated prefix -> namespace URI
	ProtectionKeys      map[uint16]ODSProtectionKey
}

func (r ODSRaw) clone() ODSRaw {
	out := ODSRaw{
		Manifest:            append([]ODSManifestEntry(nil), r.Manifest...),
		SpreadsheetElements: append([]string(nil), r.SpreadsheetElements...),
		Styles:              append([]string(nil), r.Styles...),
		DefaultStyles:       append([]string(nil), r.DefaultStyles...),
	}
	if len(r.Parts) > 0 {
		out.Parts = make(map[string][]byte, len(r.Parts))
		for k, v := range r.Parts {
			out.Parts[k] = append([]byte(nil), v...)
		}
	}
	if len(r.SheetElements) > 0 {
		out.SheetElements = make(map[uint16][]string, len(r.SheetElements))
		for k, v := range r.SheetElements {
			out.SheetElements[k] = append([]string(nil), v...)
		}
	}
	if len(r.CellElements) > 0 {
		out.CellElements = make(map[cell.Coord][]string, len(r.CellElements))
		for k, v := range r.CellElements {
			out.CellElements[k] = append([]string(nil), v...)
		}
	}
	if len(r.Namespaces) > 0 {
		out.Namespaces = make(map[string]string, len(r.Namespaces))
		for k, v := range r.Namespaces {
			out.Namespaces[k] = v
		}
	}
	if len(r.ProtectionKeys) > 0 {
		out.ProtectionKeys = make(map[uint16]ODSProtectionKey, len(r.ProtectionKeys))
		for k, v := range r.ProtectionKeys {
			out.ProtectionKeys[k] = v
		}
	}
	return out
}

// IsEmpty reports whether no ODS passthrough data is stored.
func (r ODSRaw) IsEmpty() bool {
	return len(r.Parts) == 0 && len(r.Manifest) == 0 && len(r.SpreadsheetElements) == 0 &&
		len(r.SheetElements) == 0 && len(r.CellElements) == 0 && len(r.Styles) == 0 &&
		len(r.DefaultStyles) == 0 && len(r.Namespaces) == 0 && len(r.ProtectionKeys) == 0
}

// PackageExtras preserves unrecognized .xlsx package parts and metadata
// verbatim across read/write round-trips: auxiliary ZIP parts (charts, VBA,
// comments, themes, ...), their content types, relationships, and raw XML
// child elements that the engine does not model. ODS preserves unmodeled
// OpenDocument Spreadsheet package content through the same carrier.
type PackageExtras struct {
	Parts                map[string][]byte
	TableXML             map[string][]byte // lowercase table name -> original xl/tables/*.xml bytes
	WorkbookContentType  string            // non-default main workbook content type (.xlsm/.xltx/.xltm)
	ContentTypeDefaults  []ContentTypeEntry
	ContentTypeOverrides []ContentTypeEntry
	RootRels             []PackageRel
	WorkbookRels         []PackageRel
	SheetRels            map[uint16][]PackageRel
	SheetElements        map[uint16][]string
	SheetRootAttrs       map[uint16][]string // preserved root xmlns:*/mc:Ignorable attributes per sheet
	ChartSheetRelIDs     map[uint16]string   // sheet index -> preserved workbook relationship id for chart sheets
	WorkbookElements     []string
	WorkbookRootAttrs    []string // preserved root xmlns:*/mc:Ignorable attributes on workbook.xml
	ODS                  ODSRaw
}

type packageExtras = PackageExtras

func (e PackageExtras) clone() PackageExtras {
	out := PackageExtras{
		WorkbookContentType:  e.WorkbookContentType,
		ContentTypeDefaults:  append([]ContentTypeEntry(nil), e.ContentTypeDefaults...),
		ContentTypeOverrides: append([]ContentTypeEntry(nil), e.ContentTypeOverrides...),
		RootRels:             append([]PackageRel(nil), e.RootRels...),
		WorkbookRels:         append([]PackageRel(nil), e.WorkbookRels...),
		WorkbookElements:     append([]string(nil), e.WorkbookElements...),
		WorkbookRootAttrs:    append([]string(nil), e.WorkbookRootAttrs...),
		ODS:                  e.ODS.clone(),
	}
	if len(e.Parts) > 0 {
		out.Parts = make(map[string][]byte, len(e.Parts))
		for k, v := range e.Parts {
			out.Parts[k] = v
		}
	}
	if len(e.TableXML) > 0 {
		out.TableXML = make(map[string][]byte, len(e.TableXML))
		for k, v := range e.TableXML {
			out.TableXML[k] = v
		}
	}
	if len(e.SheetRels) > 0 {
		out.SheetRels = make(map[uint16][]PackageRel, len(e.SheetRels))
		for k, v := range e.SheetRels {
			out.SheetRels[k] = append([]PackageRel(nil), v...)
		}
	}
	if len(e.SheetElements) > 0 {
		out.SheetElements = make(map[uint16][]string, len(e.SheetElements))
		for k, v := range e.SheetElements {
			out.SheetElements[k] = append([]string(nil), v...)
		}
	}
	if len(e.SheetRootAttrs) > 0 {
		out.SheetRootAttrs = make(map[uint16][]string, len(e.SheetRootAttrs))
		for k, v := range e.SheetRootAttrs {
			out.SheetRootAttrs[k] = append([]string(nil), v...)
		}
	}
	if len(e.ChartSheetRelIDs) > 0 {
		out.ChartSheetRelIDs = make(map[uint16]string, len(e.ChartSheetRelIDs))
		for k, v := range e.ChartSheetRelIDs {
			out.ChartSheetRelIDs[k] = v
		}
	}
	return out
}

// SetPackageExtras replaces the preserved package passthrough data.
func (wb *Workbook) SetPackageExtras(e PackageExtras) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	pre := wb.beginFullEditLocked()
	wb.extras = e.clone()
	wb.publishLocked()
	wb.commitFullEditLocked("SetPackageExtras", pre)
}

// PackageExtras returns a copy of the preserved package passthrough data.
func (wb *Workbook) PackageExtras() PackageExtras {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.extras.clone()
}

// HasVBAProject reports whether the workbook carries a VBA project
// (xl/vbaProject.bin), as in macro-enabled .xlsm files. The engine preserves
// macros verbatim across round-trips but never executes them.
func (wb *Workbook) HasVBAProject() bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	for name := range wb.extras.Parts {
		if strings.EqualFold(name, "xl/vbaProject.bin") {
			return true
		}
	}
	return false
}

// SortedPartNames returns the keys of Parts in deterministic order.
func (e PackageExtras) SortedPartNames() []string {
	out := make([]string, 0, len(e.Parts))
	for k := range e.Parts {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
