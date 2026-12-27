# How to Use calc-go-engine

A practical, example-driven tutorial for embedding
**`github.com/The-A-Suite/go-calc-engine`** in a Go application.

This guide targets **v1.20.0**, Go **1.27.5**, and the zero-third-party-dependency
standard library build. The public API is pre-2.0 and may change in minor
releases; see [`VERSIONING.md`](VERSIONING.md).

---

## Table of contents

1. [Install and quick start](#1-install-and-quick-start)
2. [Coordinates and cell values](#2-coordinates-and-cell-values)
3. [Writing formulas and recalculating](#3-writing-formulas-and-recalculating)
4. [Snapshots and read-only views](#4-snapshots-and-read-only-views)
5. [Sheets, defined names, and tables](#5-sheets-defined-names-and-tables)
6. [Dynamic arrays, spills, CSE arrays, and lambdas](#6-dynamic-arrays-spills-cse-arrays-and-lambdas)
7. [Editing, clipboard, and undo](#7-editing-clipboard-and-undo)
8. [What-if analysis](#8-what-if-analysis)
9. [Pivot tables and `GETPIVOTDATA`](#9-pivot-tables-and-getpivotdata)
10. [Formatting, layout, and display](#10-formatting-layout-and-display)
11. [Protection and passwords](#11-protection-and-passwords)
12. [Localization, clocks, and deterministic randomness](#12-localization-clocks-and-deterministic-randomness)
13. [Reading and writing files](#13-reading-and-writing-files)
14. [JSON patches, viewports, and columnar analytics](#14-json-patches-viewports-and-columnar-analytics)
15. [Google Sheets compatibility, sheet models, relational tables, and extensions](#15-google-sheets-compatibility-sheet-models-relational-tables-and-extensions)
16. [Error handling and troubleshooting](#16-error-handling-and-troubleshooting)
17. [Scope limits and further reading](#17-scope-limits-and-further-reading)
18. [CLI and JSON server](#18-cli-and-json-server)
19. [Maintainer workflow: build, test, and release](#19-maintainer-workflow-build-test-and-release)

---

## 1. Install and quick start

Add the module to your Go project:

```bash
go get github.com/The-A-Suite/go-calc-engine@v1.20.0
```

If you are working from a local checkout, add a `replace` directive instead:

```go
// go.mod
require github.com/The-A-Suite/go-calc-engine v0.0.0

replace github.com/The-A-Suite/go-calc-engine => /path/to/go-calc-engine
```

### Minimal workbook

```go
package main

import (
	"fmt"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func main() {
	wb := engine.New() // creates one sheet named "Sheet1"

	a1 := cell.MakeCoord(0, 0, 0) // sheet 0, row 0, col 0
	a2 := cell.MakeCoord(0, 1, 0) // sheet 0, row 1, col 0

	if err := wb.SetValue(a1, cell.NewNumber(2)); err != nil {
		panic(err)
	}
	if err := wb.SetFormula(a2, "=A1*3"); err != nil {
		panic(err)
	}

	patch, err := wb.Calculate()
	if err != nil {
		panic(err)
	}

	fmt.Println("A2 =", wb.Get(a2).Num)       // 6
	fmt.Println("evaluated:", patch.EvalCount) // 1
}
```

Key ideas:

- `engine.New()` creates a workbook with `Sheet1`. Use `engine.NewBlank()`
  when an importer wants to add every sheet itself.
- `SetValue` stores a constant; `SetFormula` stores a formula. Both clear any
  previous content in the cell.
- `Calculate` runs the dirty closure and returns a deterministic `Patch`.
- Strings are interned. A string `CellValue` stores a `Handle`; resolve it with
  `wb.String(v.Handle)` or `snap.In.Get(v.Handle)`.

### Convenience helpers used in this tutorial

Most examples use these helpers to stay readable:

```go
func at(row, col uint32) cell.Coord {
	return cell.MakeCoord(0, row, col)
}

func setText(wb *engine.Workbook, c cell.Coord, s string) error {
	return wb.SetValue(c, cell.NewString(wb.Intern(s)))
}
```

---

## 2. Coordinates and cell values

### 2.1 Coordinates

`cell.Coord` packs `(sheet, row, col)` into a `uint64`. All coordinates are
zero-based.

```go
c := cell.MakeCoord(0, 6, 1) // Sheet1!B7
fmt.Println(c.Sheet(), c.Row(), c.Col()) // 0 6 1

// Parse A1 notation:
b7, ok := cell.ParseA1("B7", 0) // sheet 0
fmt.Println(b7 == c, ok)        // true true

// Column helpers:
fmt.Println(cell.ColumnName(0))  // A
fmt.Println(cell.ColumnName(25)) // Z
fmt.Println(cell.ColumnName(26)) // AA

idx, ok := cell.ColumnIndex("AA") // 26, true
fmt.Println(idx, ok)

lim := cell.MakeCoord(0, cell.MaxRows-1, cell.MaxCols-1)
fmt.Println(lim.IsCanonical()) // true
```

Notes:

- `MakeCoord` panics on out-of-bounds input.
- `ParseA1` accepts `B7` and `$B$7`, but rejects sheet qualifiers such as
  `Sheet2!B7`. Use `MakeCoord(sheet, ...)` when you already know the sheet id.
- Limits are Excel's: `1,048,576` rows × `16,384` columns and 65,536 sheet ids.

### 2.2 Creating values

```go
empty := cell.NewEmpty()
num := cell.NewNumber(42.5)
flag := cell.NewBool(true)
errVal := cell.NewError(cell.ErrDiv0)
```

Strings need the workbook's interner:

```go
wb := engine.New()
c := at(0, 0)
label := cell.NewString(wb.Intern("Revenue"))
if err := wb.SetValue(c, label); err != nil {
	panic(err)
}
```

Why interning? `cell.CellValue` is a fixed 16-byte, pointer-free struct with no
GC scan cost; strings live in the workbook's concurrent interner and are
referenced by `Handle`. Interned ids are stable while the string is live and
can be reclaimed when the workbook sweeps unreferenced strings; swept slots are
recycled, and `wb.InternedMemoryBytes()` reports live payload plus estimated
structural overhead (`wb.InternedBytes()` returns payload bytes only).

`NewNumber` collapses `NaN` and infinities into `#NUM!`. Errors are values, not
Go errors: division by zero in a formula stores a `CellValue` with
`Type == cell.TypeError` and `Err == cell.ErrDiv0`.

### 2.3 Reading values

```go
v := wb.Get(c)
if v.IsError() {
	fmt.Println("error:", v.Err.Literal()) // e.g. #DIV/0!
} else {
	switch v.Type {
	case cell.TypeEmpty:
		fmt.Println("empty")
	case cell.TypeNumber:
		fmt.Println("number:", v.Num)
	case cell.TypeBool:
		fmt.Println("bool:", v.Bool)
	case cell.TypeString:
		fmt.Println("text:", wb.String(v.Handle))
	default:
		fmt.Println("type:", v.Type)
	}
}
```

Error constants include `ErrDiv0`, `ErrValue`, `ErrRef`, `ErrName`, `ErrNum`,
`ErrNA`, `ErrSpill`, `ErrCalc`, and others. Use `Err.Literal()` for the Excel
text (`#N/A`, `#SPILL!`, …).

### 2.4 Dates

Dates are stored as serial numbers, just like Excel. The default date system is
1900 with the phantom 1900-02-29; `SetDate1904(true)` selects the 1904 epoch.

```go
serial, code := cell.DateToSerial(2024, 1, 1)
if code != cell.ErrNone {
	panic(code)
}
fmt.Println(serial) // 45292

y, m, d, code := cell.SerialToDate(45292)
fmt.Println(y, m, d, code) // 2024 1 1 <nil>
```

`cell.DateToSerial` returns an `int`, not `float64`; store it with
`cell.NewNumber(float64(serial))` and apply a date number format for display.

---

## 3. Writing formulas and recalculating

### 3.1 Manual calculation (the default)

`CalcManual` is the default mode. Edits mark cells dirty, and nothing evaluates
until you call `Calculate`, `CalculateContext`, or `RecalculateTables`.

```go
wb := engine.New()
a1, b1, c1 := at(0, 0), at(0, 1), at(0, 2)

_ = wb.SetValue(a1, cell.NewNumber(2))
_ = wb.SetFormula(b1, "=A1*3")
_ = wb.SetFormula(c1, "=B1+1")

// Before calculation, B1 is empty (formula has no cached result yet).
fmt.Println(wb.Get(b1).Type) // 0 (TypeEmpty)

patch, err := wb.Calculate()
if err != nil {
	panic(err)
}
fmt.Println(wb.Get(b1).Num, wb.Get(c1).Num) // 6 7
fmt.Println(patch.EvalCount, patch.DirtyCount) // 2 2
```

`Patch.Cells` is coordinate-sorted and contains old and new values for every
changed cell:

```go
for _, pc := range patch.Cells {
	fmt.Printf("%d:%d:%d old=%v new=%v\n", pc.Coord.Sheet(), pc.Coord.Row(), pc.Coord.Col(), pc.Old, pc.New)
}
```

### 3.2 Incremental recalculation

The engine caches a reverse precedence index. After the first calculation, an
edit recalculates only the dirty closure (edited cells, their transitive
readers, volatile formulas, and affected spill/CSE/data-table footprints).
`OFFSET`/`INDIRECT` resolve targets dynamically; the engine caches each
formula's resolved target ranges and registers them as incremental readers, so
subsequent edits recalculate only waves that touch those targets. The dynamic
convergence pass budget defaults to `max(8, 2*formulaCells+4)` and can be
overridden with `wb.SetMaxCalcPasses(n)` (zero restores the automatic budget).
Exact-match lookup functions (`MATCH`, `VLOOKUP`, `HLOOKUP`, `XLOOKUP`,
`XMATCH`) cache hash indices per VM keyed by range and source version; custom
`formula.VM` sources without `RangeVersionSource` cache within a single `Run`,
and `vm.SetLookupCacheSize(n)` adjusts the per-VM LRU capacity (default
`formula.DefaultLookupCacheSize` = 256).

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(2))
_ = wb.SetValue(at(1, 0), cell.NewNumber(10))
_ = wb.SetFormula(at(0, 1), "=A1*3") // independent of A2
_ = wb.SetFormula(at(1, 1), "=A2*2") // independent of A1
_, _ = wb.Calculate()

_ = wb.SetValue(at(0, 0), cell.NewNumber(5))

// PendingDirtyCount reports the marked closure before the wave runs.
fmt.Println("pending:", wb.Stats().PendingDirtyCount) // 1 (B1 only)

patch, _ := wb.Calculate()
fmt.Println("dirty:", patch.DirtyCount, "evaluated:", patch.EvalCount) // 1 1
fmt.Println(wb.Get(at(0, 1)).Num, wb.Get(at(1, 1)).Num)                // 15 20
```

What participates in the dirty closure:

- direct and range references, whole-row/whole-column references;
- defined names and structured table references;
- spill anchors/ghosts, CSE array footprints, and data-table bodies;
- volatile formulas such as `NOW`, `TODAY`, and `RAND`, blocked `#SPILL!`
  anchors, and `OFFSET`/`INDIRECT` formulas through their cached dynamic
  target ranges.

### 3.3 Automatic modes and batching

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(2))
_ = wb.SetFormula(at(0, 1), "=A1*3")

wb.SetCalcMode(engine.CalcAuto)
_ = wb.SetValue(at(0, 0), cell.NewNumber(4))
fmt.Println(wb.Get(at(0, 1)).Num) // 12 (recalculated automatically)

wb.BeginBatch()
_ = wb.SetValue(at(0, 0), cell.NewNumber(5))
_ = wb.SetFormula(at(0, 2), "=A1+1")
// Nothing recalculates inside the batch.
if err := wb.CommitBatch(); err != nil {
	panic(err)
}
fmt.Println(wb.Get(at(0, 1)).Num, wb.Get(at(0, 2)).Num) // 15 6
```

- `CalcAuto` recalculates on edit commit and before reads.
- `CalcAutoExceptTables` behaves like `CalcAuto`, but defers data-table bodies
  until `RecalculateTables` or an explicit `Calculate`. Deferred table work is
  reported in `Stats().PendingDirtyCount`.
- `BeginBatch`/`CommitBatch` are nestable and coalesce edits into one wave when
  the outermost batch closes; deferred data-table bodies stay deferred in
  `CalcAutoExceptTables`.
- Switching from manual to auto flushes pending dirty work on the next read;
  switching from `CalcAutoExceptTables` to `CalcAuto` also flushes deferred
  table bodies, while switching to manual keeps them pending until an explicit
  calculation.
- `CalcMode` is exposed on `Snapshot.CalcMode`, changes are undoable, and the
  active mode round-trips through `.calcbin` and `.xlsx` `calcPr`
  (`calcMode="manual"|"auto"|"autoNoTable"`).

### 3.4 Diagnostics

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(1))
_ = wb.SetValue(at(1, 0), cell.NewNumber(2))
_ = wb.SetFormula(at(0, 2), "=SUM(A1:A2)")
_, _ = wb.Calculate()

precedents := wb.Precedents(at(0, 2))
dependents := wb.Dependents(at(0, 0))
fmt.Println(len(precedents), len(dependents)) // 2 1

st := wb.Stats()
fmt.Printf("passes=%d workers=%d evaluated=%d duration=%dns\n",
	st.Passes, st.Workers, st.CellsEvaluated, st.DurationNs)
```

Other useful metadata: `wb.Epoch()`, `patch.DurationNs`, `patch.DirtyCount`,
`patch.EvalCount`, `wb.Stats().PendingDirtyCount`, and per-sheet
`SheetCalcStats`.

### 3.5 Errors and formula parse errors

`SetFormula` parses and compiles eagerly, so syntax errors and built-in arity
errors surface at edit time as a positioned `*formula.ParseError`. Calls to
functions/names that are not defined yet are stored as deferred calls: they
evaluate to `#NAME?` until a matching defined name or named function is
installed, then resolve on recalculation without re-setting the formula.

```go
import (
	"errors"
	"fmt"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
	"github.com/The-A-Suite/go-calc-engine/formula"
)

func setFormulaChecked(wb *engine.Workbook, c cell.Coord, text string) error {
	if err := wb.SetFormula(c, text); err != nil {
		var pe *formula.ParseError
		if errors.As(err, &pe) {
			fmt.Printf("parse error at line %d col %d (pos %d): %s\n",
				pe.Line, pe.Col, pe.Pos, pe.Message)
		}
		return err
	}
	return nil
}
```

Runtime failures become cell error values, not Go errors. Always check both the
Go error returned by an API call and the cell's `Type`/`Err` after calculation.

### 3.6 Workers, cancellation, and iterative calculation

```go
wb := engine.New()
wb.SetWorkers(4) // deterministic across worker counts

// Long calculations can be cancelled cooperatively:
ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
defer cancel()
if _, err := wb.CalculateContext(ctx); err != nil {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		fmt.Println("calculation cancelled; workbook was rolled back")
	}
}
```

Cancellation rolls back the in-progress wave and leaves the published snapshot
unchanged.

Circular references are zeroed by default. Enable iterative solving for
convergent cycles:

```go
wb := engine.New()
wb.SetIterative(true, 100, 0.001)
_ = wb.SetFormula(at(0, 0), "=A1/2+1")
_, _ = wb.Calculate()
fmt.Println(wb.Get(at(0, 0)).Num) // approaches 2
```

Non-convergent cycles in iterative mode produce `#NUM!`. Iterative settings
round-trip through `.xlsx` and `.calcbin`.

### 3.7 Precision as displayed

```go
wb := engine.New()
wb.SetStyles(nil, []string{"General", "0.00", "0"})
_ = wb.SetCellStyle(at(0, 0), 1) // 0.00
_ = wb.SetCellStyle(at(0, 1), 2) // 0
_ = wb.SetValue(at(0, 0), cell.NewNumber(1.236))
_ = wb.SetFormula(at(0, 1), "=A1*100")

wb.SetPrecisionAsDisplayed(true)
_, _ = wb.Calculate()

fmt.Println(wb.Get(at(0, 0)).Num) // 1.24 (rounded to the format precision)
fmt.Println(wb.Get(at(0, 1)).Num) // 124
```

Precision as displayed rounds numeric inputs, formula results, and spill ghosts
to the cell number format's displayed precision. Enabling it immediately rounds
previously stored numeric input cells (formula cells and footprint results
refresh on calculation, and the change is undoable); disabling it leaves
already-rounded values as stored. It round-trips through snapshots, `.calcbin`,
and OOXML `<calcPr precisionAsDisplayed="1">`.

---

## 4. Snapshots and read-only views

`PublishSnapshot` returns an immutable copy-on-write view that readers can use
without locking while writes continue against the live workbook.

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(2))
_ = wb.SetFormula(at(0, 1), "=A1*3")
_, _ = wb.Calculate()

snap := wb.PublishSnapshot()

v := snap.CellAt(at(0, 1))
fmt.Println(v.Num) // 6

if txt, ok := snap.FormulaText(at(0, 1)); ok {
	fmt.Println(txt) // =A1*3
}

res, err := snap.Display(at(0, 1))
if err == nil {
	fmt.Println(res.Text) // 6
}

cells, err := snap.ViewportCells(0, 0, 0, 2, 4, format.DisplayOptions{})
if err == nil {
	for _, c := range cells {
		fmt.Printf("%s=%q (%s)\n", c.Ref, c.Display, c.Value.Kind)
	}
}
```

Snapshot capabilities:

- `CellAt`, `FormulaText`, `CellStyle`, `CellFormat`, `NumberFormat`.
- `Display`, `DisplayWithOptions`, `ViewportCells`.
- `EncodePatch` for JSON-friendly updates.
- `SpillRange`, `SpillBlocker`, `SheetProtected`,
  `SheetProtectionOptions`, `WorkbookStructureHash`.
- `ColumnarTable`, `ColumnarTableFromTable`.
- Exported maps/fields such as `Spills`, `Formulas`, `Tables`, `Pivots`,
  `Scenarios`, `DataTables`, `ArrayRefs`, `CellStyles`, `Sheets`, `Names`.

For strings from a snapshot, use the snapshot's interner:

```go
v := snap.CellAt(at(0, 0))
if v.Type == cell.TypeString {
	fmt.Println(snap.In.Get(v.Handle))
}
```

Snapshots pin interned strings until the snapshot is no longer referenced, so
in-flight renderers/readers never observe swept ids.

---

## 5. Sheets, defined names, and tables

### 5.1 Multiple sheets

```go
wb := engine.New() // sheet 0: Sheet1
dataID, err := wb.AddSheet("Data")
if err != nil {
	panic(err)
}

_ = wb.SetValue(cell.MakeCoord(0, 0, 0), cell.NewNumber(10))
_ = wb.SetValue(cell.MakeCoord(dataID, 0, 0), cell.NewNumber(5))
_ = wb.SetFormula(at(0, 1), "=Sheet1!A1*Data!A1")

_, _ = wb.Calculate()
fmt.Println(wb.Get(at(0, 1)).Num) // 50

for _, s := range wb.Sheets() {
	fmt.Println(s.ID, s.Name, s.Visibility)
}
```

Sheet names are trimmed, non-empty, and unique case-insensitively. Formulas
support `Sheet1!A1`, `'My Sheet'!A1:B2`, cross-sheet whole-row/column
references such as `Data!A:C`, and 3D sheet spans such as
`Sheet1:Sheet3!A1`, `'Sheet 1:Sheet 3'!A1:B2`, `Jan:Dec!A:A`, and
`Jan:Dec!1:1`. 3D references evaluate across every sheet in the span when
passed to iteration-based functions (`SUM`, `AVERAGE`, `COUNT`, `MIN`, `MAX`,
`TEXTJOIN`, `SUBTOTAL`, criteria functions, and similar), in defined names
(`Span = Jan:Mar!A1:A2`), and in `VSTACK`/`HSTACK` (which stack sheets
vertically/horizontally). A bare 3D reference, a 3D reference in direct
arithmetic/comparison, or a 3D reference passed to a single-cell scalar context
evaluates to `#VALUE!`; reference-only functions such as `ROWS`, `COLUMNS`,
`ROW`, `COLUMN`, `OFFSET`, and `SINGLE` also reject 3D spans with `#VALUE!`.
External workbook references such as
`[Book1.xlsx]Sheet1!A1`, `'[Book1.xlsx]My Sheet'!B2`, or
`'C:\dir\[Book1.xlsx]Data'!A1` resolve through a host
`formula.ExternalRefResolver` installed with
`wb.SetExternalRefResolver(...)` (or an `ExternalResolver` that also
implements it). Without a resolver, references fall back to cached external
sheet data set with `wb.SetExternalBookCache(engine.ExternalBookCache{...})`
or imported from `.xlsx` `xl/externalLinks` `sheetDataSet` values; on resolver
or cache lookup error, or with neither available, they return `#REF!`. Cached
workbooks are exposed through `wb.ExternalBookCache(book)`,
`wb.ExternalBookCaches()`, and `wb.DeleteExternalBookCache(book)` (also on
snapshots as `Snapshot.ExternalBookCaches`), are undoable, and persist in
`.calcbin`. Structural edits rewrite 3D spans (including sheet deletion
endpoints) while leaving external references verbatim. `.xlsx` export scans
modeled formula text and authors `xl/externalLinks` parts showing cached
`sheetDataSet` rows/cells (numbers, strings, booleans, errors) plus workbook
`externalReferences` entries/relationships for newly referenced workbooks;
imported external-link parts are preserved and merged without duplicating a
workbook, and their cached sheet data is imported into the workbook cache.

Parenthesized unions such as `(A1:A2,B1:B2)` and top-level comma union lists
used by multi-area defined names (`Sheet1!$A$1:$A$2,Sheet1!$B$1:$B$2`) are
consumed by iteration-based functions (`SUM`, `COUNT`, `SUBTOTAL`, and
similar), counted by `AREAS`, and selectable with
`INDEX((A1:A2,B1:B2), row, col, area_num)`. Cross-sheet union areas evaluate
across sheets, and 3D span operands expand to one area per sheet inside
unions. Multi-area defined names persist through snapshots, structural-edit
name variants, `.calcbin`, and `.xlsx`. Functions that require a single area
(`ROWS`, `COLUMNS`, `ROW`, `COLUMN`, `OFFSET`, `SINGLE`, `CELL`, `MATCH`,
`VLOOKUP`, `HLOOKUP`, `LOOKUP`, `XLOOKUP`, `XMATCH`) return `#VALUE!` for
multi-area references.

### 5.2 Defined names

`Sheet: -1` means workbook scope; otherwise the value is the zero-based sheet
index.

```go
wb := engine.New()
_ = wb.SetName(engine.DefinedName{Name: "Rate", Sheet: -1, Formula: "=0.5"})
_ = wb.SetName(engine.DefinedName{Name: "Double", Sheet: -1, Formula: "=LAMBDA(x, x*2)"})

_ = wb.SetValue(at(0, 0), cell.NewNumber(100))
_ = wb.SetFormula(at(0, 1), "=A1*Rate")
_ = wb.SetFormula(at(0, 2), "=Double(A1)")

_, _ = wb.Calculate()
fmt.Println(wb.Get(at(0, 1)).Num) // 50
fmt.Println(wb.Get(at(0, 2)).Num) // 200

for _, n := range wb.Names() {
	fmt.Println(n.Name, n.Sheet, n.Formula)
}
```

Defined-name values are re-evaluated on recalculation and participate in the
dependency graph, including lambda bodies and name-based recursion. Formulas
and defined-name bodies may call lambda-valued defined names that are defined
later (or redefined): calls resolve at calculation time, evaluate to `#NAME?`
until the name exists, and require no formula re-setting. `.xlsx` import loads
defined names before cell formulas for the same reason while unsupported
functions remain opaque with their cached values.
Workbook-scoped names with unqualified references (`A1`, `A1:B4`) resolve
against the sheet where the name is evaluated (with per-sheet compiled program
caches and calling-sheet dependency tracking); structural row/column edits and
moves rewrite each calling sheet's effective body (exposed as snapshot
`NameVariant`s, persisted in `.calcbin`, and exported as sheet-local defined
names in `.xlsx`). Write explicitly sheet-qualified bodies such as `Sheet1!A1`
for fixed global references.

Name bodies that require unsupported syntax are preserved as opaque names via
`SetOpaqueName(engine.DefinedName{Opaque: true})` (also used automatically on
`.xlsx` import): references evaluate to `#NAME?`, structural rewrites use
tolerant tokenization, and `.xlsx`/`.calcbin`/undo keep the body verbatim.

### 5.3 Structured tables (ListObjects)

Tables are named rectangles with header rows and optional totals rows.
Structured references such as `Sales[Amount]` and `[@Qty]` resolve against them.

```go
wb := engine.New()

// Header row
_ = setText(wb, at(0, 0), "Item")
_ = setText(wb, at(0, 1), "Qty")
_ = setText(wb, at(0, 2), "Price")
_ = setText(wb, at(0, 3), "Total")

// Data rows
rows := [][2]float64{{2, 3}, {4, 5}, {6, 7}}
for i, row := range rows {
	r := uint32(i + 1)
	_ = setText(wb, at(r, 0), "item")
	_ = wb.SetValue(at(r, 1), cell.NewNumber(row[0]))
	_ = wb.SetValue(at(r, 2), cell.NewNumber(row[1]))
}

if err := wb.SetTable(engine.Table{
	Name:       "Sales",
	Sheet:      0,
	R1:         0,
	C1:         0,
	R2:         3,
	C2:         3,
	HeaderRows: 1,
	Columns:    []string{"Item", "Qty", "Price", "Total"},
}); err != nil {
	panic(err)
}

// This-row structured reference in each data row:
for r := uint32(1); r <= 3; r++ {
	_ = wb.SetFormula(at(r, 3), "=[@Qty]*[@Price]")
}

// Column and body references:
_ = wb.SetFormula(at(0, 5), "=SUM(Sales[Total])")
_ = wb.SetFormula(at(1, 5), `=Sales[[#Headers],[Price]]`)
_ = wb.SetFormula(at(2, 5), "=SUM(Sales)")
_ = wb.SetFormula(at(3, 5), "=SUM(Sales[[#Data],[Qty]:[Price]])")

_, _ = wb.Calculate()

fmt.Println(wb.Get(at(1, 3)).Num) // 6
fmt.Println(wb.Get(at(2, 3)).Num) // 20
fmt.Println(wb.Get(at(3, 3)).Num) // 42
fmt.Println(wb.Get(at(0, 5)).Num) // 68
fmt.Println(wb.String(wb.Get(at(1, 5)).Handle)) // Price
fmt.Println(wb.Get(at(2, 5)).Num) // 95
fmt.Println(wb.Get(at(3, 5)).Num) // 27
```

Supported structured-reference items include `[#All]`, `[#Data]`,
`[#Headers]`, `[#Totals]`, `[#This Row]`, `@` shorthand, and column ranges
`[Qty]:[Price]`. A bare table name (for example `Sales`) refers to the table's
data body. Table names are validated (no cell-like names such as `A1`, no
whitespace, unique case-insensitively).

Delete with `wb.DeleteTable("sales")` (lookup is case-insensitive). Tables and
structured references round-trip through `.xlsx` and `.calcbin`. Structural
edits update table geometry, columns, schema/calculated-column metadata, and
formulas: deleted tables/columns rewrite structured references and bare table
names to `#REF!`, cell-column inserts add generated column names (for example
`Column1`), and table calculated-column formulas are rewritten with the active
table context.

---

## 6. Dynamic arrays, spills, CSE arrays, and lambdas

### 6.1 Dynamic array spills

```go
wb := engine.New()
_ = wb.SetFormula(at(0, 0), "=SEQUENCE(3,2)") // spills A1:B3
_ = wb.SetFormula(at(0, 3), "=SUM(A1#)")       // D1 reads the spill

_, _ = wb.Calculate()

fmt.Println(wb.Get(at(0, 0)).Num, wb.Get(at(0, 1)).Num) // 1 2
fmt.Println(wb.Get(at(1, 0)).Num, wb.Get(at(2, 1)).Num) // 3 6
fmt.Println(wb.Get(at(0, 3)).Num)                       // 21

snap := wb.PublishSnapshot()
rect, ok := snap.SpillRange(at(0, 0))
fmt.Println(ok, rect.R1, rect.R2, rect.C1, rect.C2) // true 0 2 0 1
```

Spill behavior:

- The anchor stores the top-left value; the rest of the rectangle becomes
  spill ghost cells.
- `A1#` refers to the whole spill footprint.
- A non-empty cell or formula in the target rectangle blocks the spill; the
  anchor becomes `#SPILL!` and `SpillBlocker` reports the first blocker.
- Writing to a ghost cell is rejected with `engine.ErrSpillProtected`.
- Overwriting the anchor or shrinking the result clears stale ghost cells.
- Clipboard operations include ghosts: copying ghost cells without their anchor
  copies cached values, copying/moving an anchor with its ghosts re-spills at
  the destination, values-only paste copies complete spill results, and
  `MoveRange` rejects cutting only part of a spill with `ErrSpillProtected`.

```go
import "errors"

// Blocked spill:
wb2 := engine.New()
_ = wb.SetValue(at(1, 0), cell.NewNumber(5)) // A2 blocks A1:A3
_ = wb.SetFormula(at(0, 0), "=SEQUENCE(3)")
_, _ = wb.Calculate()

fmt.Println(wb2.Get(at(0, 0)).Err.Literal()) // #SPILL!
if blocker, ok := wb2.PublishSnapshot().SpillBlocker(at(0, 0)); ok {
	fmt.Println(blocker.Row(), blocker.Col()) // 1 0
}

// Writing into a spill ghost:
err := wb.SetValue(at(1, 0), cell.NewNumber(9))
fmt.Println(errors.Is(err, engine.ErrSpillProtected)) // true
```

### 6.2 Shaping and higher-order functions

The engine implements Excel's dynamic-array vocabulary, including `FILTER`,
`SORT`, `SORTBY`, `UNIQUE`, `HSTACK`, `VSTACK`, `TOCOL`, `TOROW`, `WRAPCOLS`,
`WRAPROWS`, `TAKE`, `DROP`, `EXPAND`, `CHOOSECOLS`, `CHOOSEROWS`, `TEXTSPLIT`,
`TEXTBEFORE`, `TEXTAFTER`, `MAP`, `REDUCE`, `SCAN`, `BYROW`, `BYCOL`, and
`MAKEARRAY`.

```go
wb := engine.New()
_ = wb.SetFormula(at(0, 0), "=FILTER(SEQUENCE(6,1),SEQUENCE(6,1)>2)") // 3,4,5,6
_ = wb.SetFormula(at(0, 2), "=SORT(SEQUENCE(4,1),1,-1)")             // 4,3,2,1
_ = wb.SetFormula(at(0, 4), "=UNIQUE({1;2;2;3})")                     // 1,2,3
_ = wb.SetFormula(at(0, 6), "=MAP(SEQUENCE(3,1),LAMBDA(x,x*2))")      // 2,4,6
_ = wb.SetFormula(at(0, 8), "=REDUCE(0,SEQUENCE(10),LAMBDA(a,b,a+b))") // 55

_, _ = wb.Calculate()
fmt.Println(wb.Get(at(0, 8)).Num) // 55
```

### 6.3 `LET` and `LAMBDA`

`LET` and `LAMBDA` are compiler special forms with lexical scoping, capture by
value, optional parameters, recursion, and tail-call trampolining. Non-tail
recursive closures execute on heap-backed VM call frames up to Excel's boundary
(`formula.MaxLambdaRecursion`: 5,460 levels for a one-parameter LAMBDA, one
fewer per additional parameter; deeper calls return `#NUM!`), while
tail-position calls are trampolined up to `formula.MaxTailIterations`.
`TYPE` reports `64` for arrays and multi-cell/union/3D references and `128` for
compound LAMBDA/entity values; array and lambda values are runtime-only
operands and are rejected as stored cell values.

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(4))
_ = wb.SetFormula(at(0, 1), "=LET(x,A1+1,x*x)")
_ = wb.SetFormula(at(0, 2), "=LET(f,LAMBDA(x,x*x),f(A1))")
_ = wb.SetFormula(at(0, 3), "=LET(fact,LAMBDA(n,IF(n<=1,1,n*fact(n-1))),fact(5))")

// Named recursive lambda:
_ = wb.SetName(engine.DefinedName{
	Name: "Fact", Sheet: -1, Formula: "=LAMBDA(n, IF(n<=1, 1, n*Fact(n-1)))",
})
_ = wb.SetFormula(at(0, 4), "=Fact(6)")

_, _ = wb.Calculate()
fmt.Println(wb.Get(at(0, 1)).Num) // 25
fmt.Println(wb.Get(at(0, 2)).Num) // 16
fmt.Println(wb.Get(at(0, 3)).Num) // 120
fmt.Println(wb.Get(at(0, 4)).Num) // 720
```

### 6.4 Fixed CSE array formulas

`SetArrayFormula` installs a legacy CSE array formula with a fixed footprint
anchored at the given cell. It never spills; unfilled cells get `#N/A`, and it
round-trips as an OOXML array formula. Re-setting the anchor formula through
`SetFormula` (for example with the text returned by `FormulaText`) removes the
fixed footprint and opts into dynamic-array spill semantics.

```go
wb := engine.New()
_ = wb.SetArrayFormula(at(0, 0), "=SEQUENCE(2,2)", 2, 2)
_, _ = wb.Calculate()

fmt.Println(wb.Get(at(0, 0)).Num) // 1
fmt.Println(wb.Get(at(1, 1)).Num) // 4

snap := wb.PublishSnapshot()
if r, ok := snap.ArrayRefs[at(0, 0)]; ok {
	fmt.Println(ok, r.R1, r.R2, r.C1, r.C2)
}
```

Interval metadata such as `Spills`, `ArrayRefs`, and spill ghosts is preserved
across `.xlsx` round-trips when writing.

---

## 7. Editing, clipboard, and undo

### 7.1 Structural edits

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(1))
_ = wb.SetValue(at(1, 0), cell.NewNumber(2))
_ = wb.SetFormula(at(0, 2), "=SUM(A1:A2)")
_, _ = wb.Calculate()
fmt.Println(wb.Get(at(0, 2)).Num) // 3

if err := wb.InsertRows(0, 0, 1); err != nil {
	panic(err)
}
_, _ = wb.Calculate()

// The values moved down and the formula was rewritten.
fmt.Println(wb.Get(at(1, 0)).Num) // 1
fmt.Println(wb.Get(at(2, 0)).Num) // 2
if txt, ok := wb.FormulaText(at(1, 2)); ok {
	fmt.Println(txt) // =SUM(A2:A3)
}

_ = wb.DeleteRows(0, 0, 1)
_ = wb.InsertCols(0, 0, 1)
_ = wb.DeleteCols(0, 0, 1)
```

Structural edits shift cell contents, styles, metadata (merges, column widths,
row heights, freeze panes), tables, CSE footprints, and data-table metadata,
and rewrite all formulas and defined names. Deleted references become `#REF!`;
ranges shrink or expand as needed. Structured/table references (including bare
table names and active-table `[@Column]` refs), qualified defined names, and
table calculated-column formulas are rewritten alongside A1 refs; deleted table
columns prune table schema/calculated-column metadata. `DeleteSheet` re-indexes
later sheet ids and rewrites references, structured refs, and qualified names
to `#REF!`; it refuses to delete the only sheet. Cross-sheet `MoveRange`
qualifies moved unqualified structured refs with their source table and moves
unqualified sheet-local names to the source sheet. Same-sheet `MoveRange`
handles partially overlapping range references by moving endpoints inside the
cut rectangle and normalizing the resulting rectangle (whole-column/row
endpoints follow when the move spans the full axis); cross-sheet moves rewrite
fully contained ranges and leave partial overlaps on the source sheet. Opaque
formulas with unsupported syntax use tolerant tokenization so recognizable
references are still rewritten around unrecognized text.

### 7.2 Copy, move, and Paste Special

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(2))
_ = wb.SetFormula(at(0, 1), "=A1*3")
_, _ = wb.Calculate()

// Copy/paste:
if err := wb.CopyRange(0, 0, 0, 0, 1, at(2, 0)); err != nil {
	panic(err)
}
// Move/cut:
if err := wb.MoveRange(0, 0, 0, 0, 1, at(6, 0)); err != nil {
	panic(err)
}

// PasteSpecial presets and options:
_ = wb.SetValue(at(4, 0), cell.NewNumber(7))
_ = wb.SetFormula(at(4, 1), "=A5*2")
_, _ = wb.Calculate()

_ = wb.PasteSpecial(0, 4, 0, 4, 1, at(4, 3), engine.PasteValues)
_ = wb.PasteSpecial(0, 4, 0, 4, 1, at(4, 5), engine.PasteFormulas)
_ = wb.PasteSpecial(0, 4, 0, 4, 1, at(4, 7), engine.PasteAll)
_ = wb.PasteSpecial(0, 4, 0, 4, 1, at(4, 9), engine.PasteFormats)

// Transposed paste with values only:
_ = wb.PasteSpecial(0, 4, 0, 4, 1, at(6, 3), engine.PasteOptions{
	Values:    true,
	Transpose: true,
})
```

`PasteOptions` fields are `Values`, `Formulas`, `Formats`, `ColumnWidths`,
`Transpose`, and `SkipBlanks`. Transposing formulas rewrites fully relative
references across swapped axes; absolute references stay fixed, and mixed
references keep their absolute component fixed while shifting the relative
component by the normal copy offset. Source spill ghost cells are included:
`PasteValues` copies complete spill results, while formula paste skips ghosts
owned by a copied anchor so the destination re-spills.

### 7.3 FillSeries, sort, find, and clear

```go
// Fill a linear series:
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(1))
_ = wb.SetValue(at(1, 0), cell.NewNumber(3))
_ = wb.FillSeries(0, 0, 0, 1, 0, at(4, 0), engine.FillOptions{})
// A1:A5 = 1, 3, 5, 7, 9

// Fill weekdays across a date serial:
fri, _ := cell.DateToSerial(2024, 1, 5)
_ = wb.SetValue(at(0, 2), cell.NewNumber(float64(fri)))
_ = wb.FillSeries(0, 0, 2, 0, 2, at(3, 2), engine.FillOptions{Type: engine.FillWeekdays})
```

Series types: `FillAuto` (linear numbers or month names, else copy),
`FillCopy` (with formula translation), `FillLinear`, `FillDays`,
`FillWeekdays`, `FillMonths`, and `FillYears`. `FillOptions.Step` overrides the
derived step.

```go
// Sort a range with a header row:
wb := engine.New()
_ = setText(wb, at(0, 0), "Name")
_ = setText(wb, at(0, 1), "Score")
_ = setText(wb, at(1, 0), "b")
_ = wb.SetValue(at(1, 1), cell.NewNumber(20))
_ = setText(wb, at(2, 0), "a")
_ = wb.SetValue(at(2, 1), cell.NewNumber(10))
_ = setText(wb, at(3, 0), "c")
_ = wb.SetValue(at(3, 1), cell.NewNumber(30))

_ = wb.SortRange(0, 0, 0, 3, 1, engine.SortOptions{
	HasHeader: true,
	Keys:      []engine.SortKey{{Col: 1}},
})

// Search and replace:
matches := wb.FindAll("a", engine.FindOptions{})
fmt.Println(len(matches))
if n, err := wb.FindReplace("a", "A", engine.FindOptions{}); err != nil {
	panic(err)
} else {
	fmt.Println("replaced:", n)
}

// Clear contents (keeps styles) and formats (keeps contents):
_ = wb.ClearContents(0, 1, 0, 1, 1)
_ = wb.ClearFormats(0, 2, 0, 2, 1)
```

`SortRange` rearranges cells but does not record a sort state. To persist the
OOXML sort state for a worksheet (`Table: ""`) or table, use
`SetSortState`/`SortState`/`DeleteSortState`:

```go
if err := wb.SetSortState(engine.SortState{
	Sheet: 0,
	R1:    0, C1: 0, R2: 3, C2: 1,
	Conditions: []engine.SortCondition{{R1: 1, C1: 1, R2: 3, C2: 1, Descending: true}},
}); err != nil {
	panic(err)
}
ss, ok := wb.SortState(0, "")
fmt.Println(ok, len(ss.Conditions)) // true 1

// Materialize the stored conditions as a headless sort:
if err := wb.ApplySortState(0, ""); err != nil {
	panic(err)
}
```

Sort states shift with structural row/column edits, follow undo/redo, persist
in `.calcbin`, and round-trip through `.xlsx` worksheet/table `sortState`.
Setting or loading sort state keeps stored cell order (matching Excel);
`ApplySortState` applies the stored conditions via `SortRange`, inferring a
header row when conditions start below the sort range's first row.

### 7.4 Merges and hidden rows/columns

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(1))
_ = wb.SetValue(at(0, 1), cell.NewNumber(2))

if err := wb.MergeCells(0, 0, 0, 0, 2); err != nil { // A1:C1
	panic(err)
}
// Writing to a non-anchor merged cell redirects to the anchor.
_ = wb.SetValue(at(0, 1), cell.NewNumber(9))
fmt.Println(wb.Get(at(0, 0)).Num) // 9

_ = wb.SetRowHidden(0, 2, true)
_ = wb.SetColHidden(0, 1, true)
fmt.Println(wb.RowHidden(0, 2), wb.ColHidden(0, 1)) // true true
```

Hidden rows and hidden columns are skipped by 100-series `SUBTOTAL` and
`AGGREGATE` hidden-ignoring options (1/3/5/7); `SetRowHidden` and `SetColHidden`
mark formulas dirty so aggregation results recalculate and undo restores them.
Hidden-state resolvers are also honored by snapshot and conditional/value
preview evaluations; custom `formula.VM` evaluations can provide them through
`RowVisibilityResolver`/`ColumnVisibilityResolver` on the cell source or
metadata resolver, or via `SetRowVisibility`/`SetColumnVisibility`. Nested
`SUBTOTAL`/`AGGREGATE` cell filtering uses compiled formula flags
(`AggregateFormulaResolver`, implemented by the engine and snapshots) and falls
back to scanning formula text for hosts that only provide a `MetaResolver`.

### 7.5 Undo and redo

Every API mutation records an undo command. Structural edits, what-if, and
multi-cell operations use copy-on-write snapshots; single-cell edits use sparse
deltas.

```go
wb := engine.New()
wb.BeginUndoGroup("Set up model")
_ = wb.SetValue(at(0, 0), cell.NewNumber(1))
_ = wb.SetFormula(at(0, 1), "=A1+1")
_ = wb.SetValue(at(0, 2), cell.NewNumber(3))
wb.EndUndoGroup() // one command named "Set up model"

_, _ = wb.Calculate()
fmt.Println(wb.Get(at(0, 1)).Num) // 2

if wb.Undo() {
	fmt.Println(wb.Get(at(0, 0)).Type) // 0 (empty)
}
if wb.Redo() {
	fmt.Println(wb.Get(at(0, 1)).Num) // 2
}

wb.SetUndoDepthLimit(100)
undo, redo := wb.UndoDepth()
fmt.Println(undo, redo)
wb.ClearHistory()
```

Nested undo groups fold into the outermost group. `LastCommand()` reports the
most recent command name. `SetUndoEnabled(false)` disables history recording.

---

## 8. What-if analysis

### 8.1 Goal Seek

`GoalSeek` finds the changing-cell value that makes the target formula reach a
goal, commits the converged value, and recalculates. On failure it restores the
pre-solve state and returns `engine.ErrGoalSeekNoRoot`.

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(2)) // changing input A1
_ = wb.SetFormula(at(0, 1), "=A1*A1")        // target B1
_, _ = wb.Calculate()

root, err := wb.GoalSeek(at(0, 1), 100, at(0, 0))
if err != nil {
	panic(err)
}
fmt.Println(root)                        // ~10
fmt.Println(wb.Get(at(0, 0)).Num)        // ~10
fmt.Println(wb.Get(at(0, 1)).Num)        // ~100
```

Use `GoalSeekWithOptions` for tolerances, iteration limits, solver method
selection (`GoalSeekBrent`, the default, or `GoalSeekBisection`), or an explicit
bracket. The defaults are available through `engine.DefaultGoalSeekOptions()`
and the exported `DefaultGoalSeekTolerance` / `DefaultGoalSeekMaxIterations` /
`DefaultGoalSeekMaxBracketExpansions` constants:

```go
root, err := wb.GoalSeekWithOptions(at(0, 1), 100, at(0, 0), engine.GoalSeekOptions{
	Tolerance:     1e-9,
	MaxIterations: 200,
	Method:        engine.GoalSeekBisection,
	UseBracket:    true,
	Lower:         0,
	Upper:         100,
})
if err != nil {
	if errors.Is(err, engine.ErrGoalSeekNoRoot) {
		fmt.Println("no root in the bracket")
	} else {
		panic(err)
	}
}
_ = root
```

### 8.2 Data tables

Excel data tables substitute margin values into one or two input cells and
evaluate a corner formula for every body cell. Place the corner formula at the
top-left of the table, margin values directly above/left of the body, and call
`SetArrayFormula` with `=TABLE(...)` over the body.

**Column-oriented 1D table** (one input, values in the left margin):

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(2)) // A1: input
_ = wb.SetFormula(at(0, 4), "=A1*2")         // E1: helper output
_ = wb.SetFormula(at(0, 3), "=E1")           // D1: corner formula

// Left margin C2:C4:
_ = wb.SetValue(at(1, 2), cell.NewNumber(1))
_ = wb.SetValue(at(2, 2), cell.NewNumber(2))
_ = wb.SetValue(at(3, 2), cell.NewNumber(3))

// Body D2:D4; second argument is the column input cell A1.
if err := wb.SetArrayFormula(at(1, 3), "=TABLE(,A1)", 3, 1); err != nil {
	panic(err)
}
_, _ = wb.Calculate()

fmt.Println(wb.Get(at(1, 3)).Num) // 2
fmt.Println(wb.Get(at(2, 3)).Num) // 4
fmt.Println(wb.Get(at(3, 3)).Num) // 6
```

**Row-oriented 1D table** (values in the top margin, first argument is the row
input):

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(2))
_ = wb.SetFormula(at(6, 2), "=A1*10") // C7: corner formula
for i, v := range []float64{1, 2, 3} {
	_ = wb.SetValue(at(5, uint32(3+i)), cell.NewNumber(v)) // D6:F6
}
_ = wb.SetArrayFormula(at(6, 3), "=TABLE(A1,)", 1, 3)
_, _ = wb.Calculate()
// D7:F7 = 10, 20, 30
```

**2D table** (`=TABLE(rowInput, colInput)`):

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(2)) // A1 row input
_ = wb.SetValue(at(0, 1), cell.NewNumber(3)) // B1 col input
_ = wb.SetFormula(at(2, 2), "=A1*10+B1")     // C3 corner

// Row margin D3:E3 and column margin C4:C5:
_ = wb.SetValue(at(2, 3), cell.NewNumber(10))
_ = wb.SetValue(at(2, 4), cell.NewNumber(20))
_ = wb.SetValue(at(3, 2), cell.NewNumber(1))
_ = wb.SetValue(at(4, 2), cell.NewNumber(2))

_ = wb.SetArrayFormula(at(3, 3), "=TABLE(A1,B1)", 2, 2)
_, _ = wb.Calculate()

fmt.Println(wb.Get(at(3, 3)).Num) // 101
fmt.Println(wb.Get(at(4, 4)).Num) // 202

// Inspect or construct the model directly:
for _, dt := range wb.DataTables() {
	fmt.Println(dt.Formula, dt.R1, dt.C1, dt.R2, dt.C2)
}
```

In `CalcAutoExceptTables` mode, data-table bodies are deferred:

```go
wb := engine.New()
wb.SetCalcMode(engine.CalcAutoExceptTables)
// ... set up the table ...
// Table body stays stale until:
_, err := wb.RecalculateTables()
// or an explicit wb.Calculate(), which also flushes deferred table work.
```

Data-table body cells are cached values, not formula cells. The `=TABLE(...)`
marker is represented by `DataTable` metadata rather than cell formula text, so
`FormulaText` returns no formula for body cells (the corner formula remains
ordinary formula text). Loading an `.xlsx` file in manual mode preserves cached
body values until a refresh; `CalcAuto` loads recalculate the body from the
margin values, and `Calculate`/`RecalculateTables` refresh it on demand.
`.calcbin` round-trips the cached body values and table metadata.

### 8.3 Scenarios

Scenarios are named input assignments evaluated without permanently mutating the
workbook.

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(10)) // A1
_ = wb.SetFormula(at(0, 1), "=A1*2")          // B1
_ = wb.SetFormula(at(0, 2), "=B1+1")          // C1
_, _ = wb.Calculate()                         // B1=20, C1=21

_ = wb.SetScenario(engine.Scenario{
	Name:    "Low",
	Comment: "conservative case",
	User:    "analyst",
	Inputs:  []engine.ScenarioInput{{Coord: at(0, 0), Value: cell.NewNumber(2)}},
})
_ = wb.SetScenario(engine.Scenario{
	Name:   "High",
	Inputs: []engine.ScenarioInput{{Coord: at(0, 0), Value: cell.NewNumber(5)}},
})

outputs := []cell.Coord{at(0, 1), at(0, 2)}

// Evaluate a stored scenario and restore the workbook afterwards:
vals, err := wb.ApplyScenario("high", outputs)
if err != nil {
	panic(err)
}
fmt.Println(vals[0].Num, vals[1].Num) // 10 11
fmt.Println(wb.Get(at(0, 0)).Num)     // 10 (restored)

// Evaluate ad-hoc inputs:
vals, _ = wb.EvaluateScenario(
	[]engine.ScenarioInput{{Coord: at(0, 0), Value: cell.NewNumber(7)}},
	outputs,
)
fmt.Println(vals[0].Num, vals[1].Num) // 14 15

// Evaluate several scenarios in one call:
results, err := wb.EvaluateScenarios([]engine.Scenario{
	{Name: "one", Inputs: []engine.ScenarioInput{{Coord: at(0, 0), Value: cell.NewNumber(1)}}},
	{Name: "three", Inputs: []engine.ScenarioInput{{Coord: at(0, 0), Value: cell.NewNumber(3)}}},
}, outputs)
if err != nil {
	panic(err)
}
for _, r := range results {
	fmt.Println(r.Name, r.Outputs[0].Num, r.Outputs[1].Num)
}
```

Scenario names are case-insensitively addressed (`Scenario("low")`,
`DeleteScenario("LOW")`). Duplicate input coordinates in one scenario are
rejected. Scenario metadata (`Comment`, `User`, `Locked`, `Hidden`) and inputs
round-trip through `.calcbin` and `.xlsx`: single-sheet scenarios use standard
per-sheet OOXML `<scenarios>` groups, while cross-sheet scenarios use the
custom `xl/scenarioModels.xml` part.

---

## 9. Pivot tables and `GETPIVOTDATA`

Pivot models back `GETPIVOTDATA` and can be populated from an OOXML pivot cache
via `.xlsx` reading, installed directly with `SetPivotTable`, or refreshed from
a source range with `RefreshPivot`/`RefreshPivots` (see section 15.4).

```go
wb := engine.New()
str := func(s string) cell.CellValue { return cell.NewString(wb.Intern(s)) }

records := []engine.PivotRecord{
	{"Region": str("East"), "Product": str("Widget"), "Sales": cell.NewNumber(100), "Units": cell.NewNumber(2)},
	{"Region": str("East"), "Product": str("Gadget"), "Sales": cell.NewNumber(50), "Units": cell.NewNumber(1)},
	{"Region": str("West"), "Product": str("Widget"), "Sales": cell.NewNumber(200), "Units": cell.NewNumber(4)},
}

if err := wb.SetPivotTable(engine.PivotTable{
	Name:       "Pivot1",
	Sheet:      0,
	R1:         2, C1: 0, R2: 6, C2: 2, // pivot occupies A3:C7
	Fields:     []string{"Region", "Product", "Sales", "Units"},
	RowFields:  []string{"Region"},
	ColFields:  []string{"Product"},
	DataFields: []engine.PivotDataField{
		{Name: "Sum of Sales", Field: "Sales", Aggregation: "sum"},
		{Name: "Avg Units", Field: "Units", Aggregation: "average"},
		{Name: "Count", Field: "Region", Aggregation: "count"},
		{Name: "Count Units", Field: "Units", Aggregation: "countNums"},
	},
	Records: records,
}); err != nil {
	panic(err)
}

_ = wb.SetFormula(at(9, 0), `=GETPIVOTDATA("Sum of Sales",$A$3)`)
_ = wb.SetFormula(at(9, 1), `=GETPIVOTDATA("Sum of Sales",$A$3,"Region","East")`)
_ = wb.SetFormula(at(9, 2), `=GETPIVOTDATA("Sum of Sales",$A$3,"Region","East","Product","Widget")`)
_ = wb.SetFormula(at(9, 3), `=GETPIVOTDATA("Sum of Sales","Pivot1","Region","West")`)
_ = wb.SetFormula(at(9, 4), `=GETPIVOTDATA("Avg Units",$A$3,"Region","West")`)

_, _ = wb.Calculate()

fmt.Println(wb.Get(at(9, 0)).Num) // 350 (all regions)
fmt.Println(wb.Get(at(9, 1)).Num) // 150 (East)
fmt.Println(wb.Get(at(9, 2)).Num) // 100 (East + Widget)
fmt.Println(wb.Get(at(9, 3)).Num) // 200 (West via pivot name)
fmt.Println(wb.Get(at(9, 4)).Num) // 4 (average units for West)
```

Supported `Aggregation` values include `sum`, `average`, `count`, and
`countNums`. The second argument can be a cell reference to the pivot's
top-left corner or a pivot name string. `"(All)"` as an item selects the grand
total. Unknown data fields or unknown item values return `#REF!`. Lookups are
case-insensitive for pivot names.

`GETPIVOTDATA` queries the pivot model's cached/refreshed records (including
calculated fields) and supports filter totals that are not present as rendered
grid cells; it does not read rendered pivot cells. Editing a rendered pivot
cell therefore does not alter `GETPIVOTDATA`, and `RefreshPivot` updates formula
results independently of rendered cells until the next `RenderPivot`.

Pivot models round-trip through `.calcbin` and `.xlsx`. Pivot sources,
calculated fields, refresh, and grid computation are covered in section 15.4.

Layout/field placement can be edited headlessly without replacing the pivot's
source or cached records:

```go
updated, err := wb.SetPivotLayout("Pivot1", engine.PivotLayout{
	RowFields: []string{"Product"},
	ColFields: []string{"Region"},
	DataFields: []engine.PivotDataField{
		{Name: "Avg Sales", Field: "Sales", Aggregation: "average"},
		{Field: "Sales", Aggregation: "sum"},
	},
})
if err != nil {
	panic(err)
}
_, _ = wb.Calculate() // dependent GETPIVOTDATA formulas refresh
_ = updated
```

Field names are matched case-insensitively and normalized to canonical names;
unknown fields, duplicate row/column placements, a field placed in both row
and column areas, and empty data-field lists are rejected without modifying the
workbook. Layout edits are undoable, visible on snapshots, and persist through
`.calcbin` and `.xlsx`. Interactive drag/drop pivot UI remains outside the
headless engine.

Write the computed pivot output into the pivot's modeled rectangle (and clear
stale cells from the previous modeled rectangle), or render it and register an
authored chart referencing the rendered cells:

```go
rng, err := wb.RenderPivot("Pivot1", engine.MaterializeOptions{})
if err != nil {
	panic(err)
}
_ = rng // updated model rectangle; R1..C2 now match the rendered output

chart, err := wb.CreatePivotChart("Pivot1", engine.Chart{
	Name:  "SalesChart",
	Sheet: 0,
	R1:    15, C1: 0, R2: 29, C2: 8,
	Type:  "column",
	Title: "Sales by Product",
})
if err != nil {
	panic(err)
}
_ = chart // Categories/Series reference the rendered pivot cells
```

`RenderPivot` and `CreatePivotChart` are each one undoable edit respecting
sheet/range protection and spill-ghost checks. `CreatePivotChart` generates one
series per value field and column key, defaults a missing chart name to
`"<pivot> Chart"`, and places a zero anchor below the rendered pivot. Existing
`MaterializePivot(name, dst, opts)` remains available for writing pivot output
at an arbitrary destination without changing the pivot model rectangle.

---

## 10. Formatting, layout, and display

### 10.1 Number formats and styles

Styles are index-addressed. Index 0 is typically `"General"`. Install the format
list with `SetStyles`, then assign styles to cells.

```go
wb := engine.New()
wb.SetStyles(nil, []string{
	"General",
	"0.00;[Red]-0.00",
	"_($* #,##0.00_)",
	"0.0%",
	"yyyy-mm-dd",
})

_ = wb.SetValue(at(0, 0), cell.NewNumber(1234.5))
_ = wb.SetCellStyle(at(0, 0), 1) // 0.00;[Red]-0.00
_ = wb.SetValue(at(1, 0), cell.NewNumber(1234.5))
_ = wb.SetCellStyle(at(1, 0), 2) // accounting
_ = wb.SetValue(at(2, 0), cell.NewNumber(0.125))
_ = wb.SetCellStyle(at(2, 0), 3) // 0.0%

_, _ = wb.Calculate()

for _, c := range []cell.Coord{at(0, 0), at(1, 0), at(2, 0)} {
	res, err := wb.Display(c)
	if err != nil {
		panic(err)
	}
	fmt.Printf("%v -> %q (section=%d color=%q)\n",
		c, res.Text, res.Meta.Index, res.Meta.Color.Name)
}
```

`Display` returns `format.DisplayResult` with rendered `Text`, selected-section
metadata `Meta` (kind, index, color, accounting padding/fill), and parsed format
metadata `Format`.

### 10.2 Display with locale and width options

```go
res, err := wb.DisplayWithOptions(at(1, 0), format.DisplayOptions{
	Width:     16,
	Decimal:   ',',
	Thousands: '.',
	Locale:    format.German,
})
if err == nil {
	fmt.Println(res.Text) // localized accounting text
}
```

`format.DisplayOptions` supports `Width`, `Locale`, `DateSystem`, `Decimal`, and
`Thousands`. Width-aware rendering pads/fills accounting and date fields.

### 10.3 Standalone format package

`pkg/format` is usable without a workbook:

```go
s, err := format.Number(1234.5, "#,##0.00")
fmt.Println(s, err) // 1,234.50 <nil>

d, err := format.Date(45292, "yyyy-mm-dd")
fmt.Println(d, err) // 2024-01-01 <nil>

g := format.General(1234.5)
fmt.Println(g) // 1234.5

res, err := format.DisplayNumber(1234.5, "$#,##0.00", format.DisplayOptions{Width: 14})
fmt.Println(res.Text, err)
```

Other helpers: `NumberWidth`, `Text`, `DateLocale`, `DateLocaleSystem`,
`IsDatePattern`, `RoundToFormat`, `CompileFormat`, `CompileFormatCached`,
`ClearCompiledFormatCache`, and the bounded compiled-format cache APIs. Locale
tables include `English`, `German`, `French`, `Japanese`, `Korean`, `Chinese`,
`ChineseTraditional`, `Thai`, and `Hijri`, plus input locales `InputEN`,
`InputDE`, and `InputFR`.

### 10.4 Layout metadata

```go
wb := engine.New()

if err := wb.SetSheetMeta(0, engine.SheetMeta{
	ColWidths:  map[uint32]float64{0: 24, 1: 12},
	RowHeights: map[uint32]float64{0: 28},
	FreezeRows: 1,
	FreezeCols: 1,
}); err != nil {
	panic(err)
}

if err := wb.MergeCells(0, 2, 0, 2, 2); err != nil { // A3:C3
	panic(err)
}
_ = wb.SetRowHidden(0, 4, true)
_ = wb.SetColHidden(0, 3, true)

// Sheet visibility:
_, _ = wb.AddSheet("Scratch")
_ = wb.SetSheetVisibility(1, engine.SheetHidden)

w, ok := wb.ColumnWidth(0, 0)
fmt.Println(w, ok) // 24 true
rows, cols := wb.Freeze(0)
fmt.Println(rows, cols) // 1 1
```

`SetSheetMeta` replaces the sheet's layout metadata; `SetRowHidden`,
`SetColHidden`, `MergeCells`, `UnmergeCells`, `SetSheetVisibility`, and
`SetSheetProtected` update individual aspects. At least one sheet must remain
visible.

### 10.5 Reading cell formatting from a snapshot

```go
snap := wb.PublishSnapshot()
fmt.Println(snap.CellFormat(at(0, 0))) // e.g. 0.00;[Red]-0.00
fmt.Println(snap.NumberFormat(snap.CellStyle(at(0, 0))))
fmt.Println(string(snap.StylesXML), snap.StyleFormats)
```

Imported `xl/styles.xml` is preserved verbatim unless edited; fonts, fills,
borders, and number formats survive `.xlsx` round-trips. `StyleSpec`/
`StyleSpecAt` parse imported cell records, and `SetStyleSpec(style, spec)`
edits an existing imported record in place (patching the selected `<xf>` and
appending supporting font/fill/border/number-format records on save).

---

## 11. Protection and passwords

### 11.1 Sheet protection

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(1))

if err := wb.SetSheetProtectionPassword(0, "secret"); err != nil {
	panic(err)
}
if err := wb.SetSheetProtected(0, true); err != nil {
	panic(err)
}

// Edits are rejected while protected:
err := wb.SetValue(at(0, 0), cell.NewNumber(2))
fmt.Println(errors.Is(err, engine.ErrSheetProtected)) // true

// Verify an entered password:
fmt.Println(wb.VerifySheetPassword(0, "secret")) // true
fmt.Println(wb.VerifySheetPassword(0, "nope"))   // false

// Unprotect when appropriate for your UI flow:
_ = wb.SetSheetProtected(0, false)
_ = wb.SetValue(at(0, 0), cell.NewNumber(2)) // succeeds
```

Legacy and modern password hashes are supported:

```go
legacy := engine.LegacyPasswordHash("secret")
fmt.Println(legacy.Verify("secret")) // true

modern := engine.PasswordHash{
	AlgorithmName: "SHA-512",
	HashValue:     "…base64 digest…",
	SaltValue:     "…base64 salt…",
	SpinCount:     100000,
}
_ = modern.Verify("pwd")
```

`SetSheetProtectionHash` installs a precomputed hash directly. Passing an empty
password clears the hash.

### 11.2 Per-permission protection options

`SheetProtectionOptions` mirrors OOXML `<sheetProtection>` flags. Each bool uses
OOXML's raw protected/prohibited semantics: **`true` blocks the operation;
`false` permits it**.

```go
wb := engine.New()
opts := engine.DefaultSheetProtectionOptions()
opts.FormatCells = false   // allow formatting cells
opts.FormatColumns = false // allow formatting columns
opts.InsertRows = false    // allow inserting rows
opts.Objects = true        // block object edits

_ = wb.SetSheetProtectionOptions(0, &opts)
_ = wb.SetSheetProtected(0, true)

got := wb.SheetProtectionOptions(0)
fmt.Println(got.FormatCells, got.InsertRows, got.Objects) // false false true

snap := wb.PublishSnapshot()
fmt.Println(snap.SheetProtectionOptions(0) != nil) // true
```

A nil options pointer clears the modeled options and keeps the coarse-grained
protection flag behavior.

### 11.3 Workbook structure protection

```go
wb := engine.New()
wb.SetWorkbookStructurePassword("admin")
wb.SetWorkbookStructureProtected(true)
wb.SetWorkbookProtectionOptions(true, true, false) // lockStructure, lockWindows, lockRevision

if _, err := wb.AddSheet("Blocked"); !errors.Is(err, engine.ErrWorkbookProtected) {
	fmt.Println("unexpected:", err)
}
fmt.Println(wb.VerifyWorkbookStructurePassword("admin")) // true

structure, windows, revision := wb.WorkbookProtectionOptions()
fmt.Println(structure, windows, revision) // true true false
```

Protection flags, hashes, per-permission options, and workbook lock flags
round-trip through `.xlsx` and `.calcbin`.

### 11.4 Protected ranges

`SetProtectedRange` protects a sheet rectangle while allowing specific actors
and unprotected subranges. Edits that intersect a protected range return
`ErrRangeProtected` unless the current actor (`SetActor`) is the owner, a
listed editor, or `"*"`.

```go
wb := engine.New()
_, _ = wb.SetProtectedRange(engine.ProtectedRange{
	Sheet:       0,
	R1:          0, C1: 0, R2: 9, C2: 1,
	Name:        "Inputs",
	Owner:       "owner",
	Editors:     []string{"editor"},
	Unprotected: []engine.CellRange{{R1: 9, C1: 1, R2: 9, C2: 1}},
})

err := wb.SetValue(at(0, 0), cell.NewNumber(1))
fmt.Println(errors.Is(err, engine.ErrRangeProtected)) // true (anonymous actor)

wb.SetActor("editor")
_ = wb.SetValue(at(0, 0), cell.NewNumber(2)) // allowed

snap := wb.PublishSnapshot()
fmt.Println(snap.CanEditRange(at(0, 0), "owner")) // true
fmt.Println(snap.CanEditRange(at(9, 1), "other")) // true (unprotected subrange)
```

`WarningOnly` ranges permit edits. Protected ranges round-trip through
`.calcbin` and `.xlsx` (`<protectedRanges>` with name/range/password-hash/
`securityDescriptor`, plus full actor metadata in the custom
`xl/sheetsModels.xml` part).

### 11.5 Per-cell locked and hidden styles

On a protected sheet with modeled `SheetProtectionOptions`, cells whose style
sets `Unlocked` remain editable while default-locked and locked cells reject
edits with `ErrSheetProtected`. `Hidden` marks a formula as hidden; inspect both
through `CellLocked`/`FormulaHidden`:

```go
wb := engine.New()
_, _ = wb.SetCellStyleSpec(at(0, 0), engine.CellStyleSpec{Unlocked: true, NumberFormat: "0.00"})
_, _ = wb.SetCellStyleSpec(at(0, 1), engine.CellStyleSpec{Hidden: true, Bold: true})
_ = wb.SetFormula(at(0, 1), "=A1*2")

opts := engine.DefaultSheetProtectionOptions()
_ = wb.SetSheetProtectionOptions(0, &opts)
_ = wb.SetSheetProtected(0, true)

fmt.Println(wb.CellLocked(at(0, 0)))    // false
fmt.Println(wb.CellLocked(at(0, 2)))    // true (default locked)
fmt.Println(wb.FormulaHidden(at(0, 1))) // true

_ = wb.SetValue(at(0, 0), cell.NewNumber(5)) // allowed: unlocked
err := wb.SetValue(at(0, 2), cell.NewNumber(5))
fmt.Println(errors.Is(err, engine.ErrSheetProtected)) // true

snap := wb.PublishSnapshot()
fmt.Println(snap.CellLocked(at(0, 0)), snap.FormulaHidden(at(0, 1))) // false true
```

Permission flags gate matching operations: formatting cells/columns/rows,
inserting/deleting rows/columns/hyperlinks, sorting, AutoFilter/filter views,
pivot edits, object edits (comments), and scenarios. Range edits (paste, clear,
fill, move) require every destination cell to be unlocked. Protection style
flags round-trip through `.xlsx` `<protection locked="0" hidden="1"/>` with
`applyProtection="1"` and through `.calcbin`.

---

## 12. Localization, clocks, and deterministic randomness

### 12.1 Localized formula input

Internal formula storage and `.xlsx` output stay canonical en-US. Use
`SetInputLocale` plus `SetLocalizedFormula` to accept localized user input.

```go
wb := engine.New()
wb.SetInputLocale(format.InputDE)

if err := wb.SetLocalizedFormula(at(0, 0), "=SUMME(1,5;2)"); err != nil {
	panic(err)
}
if err := wb.SetLocalizedFormula(at(1, 0), "=WENN(WAHR;1,5;0)"); err != nil {
	panic(err)
}

_, _ = wb.Calculate()
fmt.Println(wb.Get(at(0, 0)).Num) // 3.5

// The stored formula is canonical en-US:
if txt, ok := wb.FormulaText(at(0, 0)); ok {
	fmt.Println(txt, ok) // =SUM(1.5,2) true
}
```

`format.InputLocale` controls decimal/thousands/argument separators, array
separators, currency symbol, case locale, date order/separator, time
separator, localized display names, function aliases, and error aliases.
Built-in tables: `InputEN`, `InputDE`, `InputFR`, `InputES`, `InputIT`,
`InputPT`, and `InputNL`. `SetInputLocale` also drives localized
`DATEVALUE`/`TIMEVALUE`/`VALUE` parsing and locale-aware
`UPPER`/`LOWER`/`PROPER` casing.

For R1C1 formula input, use `SetR1C1Formula`; it converts references relative
to the target cell and stores the canonical A1 formula. `R1C1FormulaText`
converts stored formulas back for display, and `ReferenceStyle` records the
workbook preference (persisted as `.xlsx` `calcPr refMode`) without changing
canonical A1 storage:

```go
_ = wb.SetValue(at(0, 0), cell.NewNumber(10))
_ = wb.SetValue(at(0, 1), cell.NewNumber(20))
_ = wb.SetR1C1Formula(at(0, 2), "=RC[-2]+RC[-1]") // stores "=A1+B1"
r1c1, ok := wb.R1C1FormulaText(at(0, 2))          // "=RC[-2]+RC[-1]", true
wb.SetReferenceStyle(engine.ReferenceStyleR1C1)    // A1 -> R1C1 preference
_, _ = wb.Calculate()                              // C1 = 30
_ = r1c1
_ = ok
```

### 12.2 Clock for `TODAY`/`NOW`

```go
wb := engine.New()
fixed := time.Date(2024, 7, 9, 6, 0, 0, 0, time.UTC)
wb.SetClock(func() time.Time { return fixed })

_ = wb.SetFormula(at(0, 0), "=TODAY()")
_ = wb.SetFormula(at(1, 0), "=NOW()")

_, _ = wb.Calculate()
// One timestamp is frozen per Calculate wave; all volatile cells see the same instant.
fmt.Println(wb.Get(at(0, 0)).Num, wb.Get(at(1, 0)).Num)
```

`SetClock` is useful for deterministic tests and audit/replay tooling.

### 12.3 Deterministic random numbers

```go
build := func(seed uint64) *engine.Workbook {
	wb := engine.New()
	wb.SetSeed(seed)
	_ = wb.SetFormula(at(0, 0), "=RAND()")
	_ = wb.SetFormula(at(1, 0), "=RAND()")
	_ = wb.SetFormula(at(0, 1), "=RANDBETWEEN(1,1000)")
	return wb
}

wb1, wb2 := build(123), build(123)
_, _ = wb1.Calculate()
_, _ = wb2.Calculate()
fmt.Println(wb1.Get(at(0, 0)) == wb2.Get(at(0, 0))) // true
```

Randomness is seeded by `(seed, epoch, anchor)`, so:
- same seed + same formula anchors produce identical results;
- different anchors or epochs produce different values;
- each new calculation wave advances the epoch and refreshes volatile random
  functions;
- results are stable across convergence passes within one wave.

`RANDARRAY` uses the same deterministic stream. With `SetWorkers(n)`, results
remain bit-for-bit identical across worker counts.

For Excel-like unpredictable refreshes, opt into per-wave OS entropy:

```go
wb.SetRandomEntropy(true)
// RAND/RANDBETWEEN/RANDARRAY now draw a fresh entropy salt each Calculate
// wave while cells in the same wave stay stable and anchored per cell.
fmt.Println(wb.RandomEntropy()) // true
wb.SetRandomEntropy(false)      // restore deterministic (seed, epoch, anchor) streams
```

---

## 13. Reading and writing files

### 13.1 `.xlsx`

```go
package main

import (
	"fmt"

	"github.com/The-A-Suite/go-calc-engine/engine"
	"github.com/The-A-Suite/go-calc-engine/xlsx"
)

func loadRecalcSave(inPath, outPath string) error {
	wb, err := xlsx.Open(inPath)
	if err != nil {
		return err
	}
	if _, err := wb.Calculate(); err != nil {
		return err
	}
	fmt.Println("sheets:", len(wb.Sheets()), "file:", wb.FileName())
	return xlsx.Save(wb, outPath)
}
```

In-memory read/write:

```go
import (
	"bytes"
	"fmt"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
	"github.com/The-A-Suite/go-calc-engine/xlsx"
)

wb := engine.New()
_ = wb.SetFormula(cell.MakeCoord(0, 0, 0), "=SUM(1,2,3)")
_, _ = wb.Calculate()

var buf bytes.Buffer
if err := xlsx.Write(wb, &buf); err != nil { // Write takes an io.Writer
	panic(err)
}

restored, err := xlsx.Read(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
if err != nil {
	panic(err)
}
if _, err := restored.Calculate(); err != nil {
	panic(err)
}
fmt.Println(restored.Get(cell.MakeCoord(0, 0, 0)).Num) // 6

// Marshal returns the whole package as bytes:
data, err := xlsx.Marshal(wb)
if err != nil {
	panic(err)
}
_ = data
```

What round-trips through `.xlsx`:

- multiple sheets, values, formulas with cached values (shared formulas
  translated on read and compressed on write across 2D rectangular or
  row/column runs);
- 1904 date flag, defined names, table definitions, styles/number formats
  (preserved verbatim), merges, column widths, row heights, frozen panes;
- dynamic-array metadata (`cm`/`XLDAPR`), CSE array formulas, data-table
  `<f t="dataTable">`, scenarios, protection flags/options/hashes, workbook
  lock flags;
- `_xHHHH_` escapes, `xml:space="preserve"`, `_xlfn.` prefixes, opaque formulas
  with cached values, rich-text runs;
- unknown ZIP parts, content types, relationships, and unknown worksheet/
  workbook elements via `engine.PackageExtras`. Relationship IDs referenced by
  preserved raw sheet XML are kept unchanged, and generated sheet relationships
  (tables, comments/VML, threaded comments, hyperlinks, charts, pivot tables)
  allocate fresh IDs avoiding preserved ones; preserved raw elements must
  reference relationships that remain preserved rather than consumed modeled
  parts.

Formulas the engine cannot compile are preserved as opaque formulas with their
cached values (`SetOpaqueFormula` when authoring them directly):

```go
wb := engine.New()
if err := wb.SetOpaqueFormula(cell.MakeCoord(0, 0, 0), "=WEBSERVICE(A1)", cell.NewNumber(42)); err != nil {
	panic(err)
}
```

(`SetOpaqueFormula` is mainly for importers; the cell is excluded from
recalculation but still reports as a formula.)

### 13.2 `.calcbin` (engine-native persistence)

`.calcbin` is a compact binary snapshot of the full engine state, including
spills, CSE/data-table metadata, scenarios, pivot models, protection hashes,
package extras, and opaque formulas.

```go
wb := engine.New()
_ = wb.SetValue(cell.MakeCoord(0, 0, 0), cell.NewNumber(10))
_ = wb.SetFormula(cell.MakeCoord(0, 0, 1), "=A1*2")
_, _ = wb.Calculate()

// Bytes:
data, err := engine.MarshalCalcBin(wb)
if err != nil {
	panic(err)
}
restored, err := engine.UnmarshalCalcBin(data)
if err != nil {
	panic(err)
}

// File:
if err := engine.SaveCalcBin(wb, "book.calcbin"); err != nil {
	panic(err)
}
opened, err := engine.OpenCalcBin("book.calcbin")
if err != nil {
	panic(err)
}

fmt.Println(restored.Get(cell.MakeCoord(0, 0, 1)).Num) // 20
fmt.Println(opened.Get(cell.MakeCoord(0, 0, 1)).Num)   // 20
```

Typical uses: fast local autosave, session/undo-independent caching, and
lossless transfer between engine instances without OOXML ambiguity.

---

## 14. JSON patches, viewports, and columnar analytics

### 14.1 JSON-friendly recalc patches

`Patch` contains internal `CellValue`s with handles. `EncodePatch` projects it
into JSON-safe `PatchUpdate`/`CellUpdate` values with interned strings and error
literals resolved.

```go
import (
	"encoding/json"
	"fmt"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

wb := engine.New()
a1 := cell.MakeCoord(0, 0, 0)
b1 := cell.MakeCoord(0, 0, 1)
_ = wb.SetValue(a1, cell.NewNumber(2))
_ = wb.SetFormula(b1, `="hi"`)
_, _ = wb.Calculate()

_ = wb.SetValue(a1, cell.NewNumber(5))
patch, _ := wb.Calculate()

update := wb.EncodePatch(patch)
raw, _ := json.MarshalIndent(update, "", "  ")
fmt.Println(string(raw))

for _, cu := range update.Cells {
	fmt.Printf("%s: %s -> %s\n", cu.Ref, cu.Old.Kind, cu.New.Kind)
}
```

`PatchUpdate` carries schema version, epoch, duration, dirty/eval counts, and
sorted `Cells`; `CellValueData` fields are `Kind`, `Number`, `Bool`, `Text`, and
`Error` — no interned/slab handles leak into transport payloads.

`Snapshot.EncodePatch` produces the same projection from a snapshot and a patch.

### 14.2 UI viewports

`ViewportCells` renders a rectangle in row-major order, omitting empty unstyled
cells. Each `DisplayCell` carries coordinates, A1 `Ref`, raw `Value`, rendered
`Display` text, and presentation `Meta`.

```go
cells, err := wb.ViewportCells(0, 0, 0, 9, 5, format.DisplayOptions{})
if err != nil {
	panic(err)
}
for _, c := range cells {
	fmt.Printf("%s display=%q kind=%s\n", c.Ref, c.Display, c.Value.Kind)
}
```

This is designed for a grid/UI layer that wants ready-to-render rows without
touching internals.

### 14.3 Columnar analytics

The `columnar` package provides a zero-dependency, immutable, nullable typed
column store for analytics alongside the grid. Tables built directly can be
stored on the workbook, addressed from formulas, and persisted by `.calcbin`
and `.xlsx`.

**From a snapshot range:**

```go
wb := engine.New()
_ = wb.SetValue(at(0, 0), cell.NewNumber(10))
_ = wb.SetValue(at(1, 0), cell.NewNumber(20))
_ = setText(wb, at(0, 1), "East")
_ = setText(wb, at(1, 1), "West")
_ = setText(wb, at(2, 1), "East")
_ = wb.SetValue(at(0, 2), cell.NewBool(true))
_ = wb.SetValue(at(1, 2), cell.NewBool(false))
_ = wb.SetValue(at(2, 2), cell.NewBool(true))
_, _ = wb.Calculate()

snap := wb.PublishSnapshot()
tbl, err := snap.ColumnarTable(0, 0, 0, 2, 2, []string{"Amount", "Region", "Active"})
if err != nil {
	panic(err)
}
amount, _ := tbl.Column("Amount")
v, ok := amount.Number(0)
fmt.Println(v, ok) // 10 true
```

**From a defined table** (uses the table name, skips headers/totals rows):

```go
// Given engine.Table{Name: "Sales", ...} set via wb.SetTable:
tbl, err := wb.PublishSnapshot().ColumnarTableFromTable("sales")
if err != nil {
	panic(err)
}
fmt.Println(tbl.Name(), tbl.Len(), tbl.NumColumns())
```

**Building a table directly and grouping:**

```go
import "github.com/The-A-Suite/go-calc-engine/columnar"

region := columnar.NewStringBuilder("Region")
for _, s := range []string{"East", "West", "East", "West", "East"} {
	region.AppendString(s)
}
amount := columnar.NewNumberBuilder("Amount")
amount.AppendNumber(10)
amount.AppendNumber(20)
amount.AppendNumber(5)
amount.AppendNull()
amount.AppendNumber(15)

tbl, err := columnar.NewTable("sales", region.Build(), amount.Build())
if err != nil {
	panic(err)
}

grouped, err := tbl.GroupBy([]string{"Region"}, []columnar.Aggregate{
	{Func: columnar.AggCount},                        // row count -> "count"
	{Func: columnar.AggCount, Column: "Amount"},      // non-null -> "count_Amount"
	{Column: "Amount", Func: columnar.AggSum, Name: "Total"},
	{Column: "Amount", Func: columnar.AggMean},
	{Column: "Amount", Func: columnar.AggMin},
	{Column: "Amount", Func: columnar.AggMax},
})
if err != nil {
	panic(err)
}

total, _ := grouped.Column("Total")
eastTotal, _ := total.Number(0)
westTotal, _ := total.Number(1)
fmt.Println(grouped.Names())            // [Region count count_Amount Total mean_Amount ...]
fmt.Println(eastTotal, westTotal)       // 30 20
```

`Table` operations: `Select`, `Filter`, `Take`, `SortBy`, `GroupBy`, `Len`,
`Names`, `NumColumns`, `Column`, `Columns`, `WithName`. `Column` exposes
`Kind`, `Len`, `NullCount`, `IsNull`, `Number`, `Bool`, `String`, `Sum`, `Mean`,
`Min`, `Max`, `Count`. `GroupBy` preserves first-seen group order.

**Stored tables, formulas, and persistence:**

```go
if err := wb.SetColumnarTable(tbl); err != nil { // stores tbl under tbl.Name()
	panic(err)
}
_ = wb.SetFormula(at(0, 10), "=SUM(Sales[Amount])")
_ = wb.SetFormula(at(1, 10), "=COUNTA(Sales[Region])")
_ = wb.SetFormula(at(2, 10), `=TABLEJOIN("Sales",TRUE,"Region","Amount")`)
_, _ = wb.Calculate()
```

Columnar tables are addressed in formulas through structured references
(`Table[Column]`, `Table[[#Headers],[Column]]`, `Table[[#All]]`, column
ranges, and bare table names) and through `TABLEJOIN`; Excel tables keep
precedence and table/columnar name collisions are rejected. `SetColumnarTable`
replaces an existing table and marks formulas dirty; edits are undoable and
appear in snapshots. `ColumnarTableByName`, `ColumnarTables`,
`DeleteColumnarTable`, and the matching snapshot lookups manage them. Tables
round-trip through `.calcbin` and through a custom `xl/columnarTables.xml`
part written and consumed by the `xlsx` package (desktop Excel ignores that
part; structured references to columnar tables are not native Excel tables).

---

## 15. Google Sheets compatibility, sheet models, relational tables, and extensions

v1.6.0 added a Google Sheets compatibility pack, sheet models, pivot refresh,
`QUERY`, and host extension hooks. v1.7.0 added table relationships, joins, and
grouped reporting. v1.8.0 added table row/schema workflow, reporting output and
exports, authored cell styles, and modeled OOXML conditional-formatting/
protected-range round-trip. v1.9.0 adds AutoFilter and table extras
(calculated columns, table styles), comment/hyperlink/rich-text authoring,
outline/print/page-setup fidelity, chart and pivot-layout authoring, and a
29-function formula parity pack. v1.10.0 adds 227 more built-ins (534 total)
covering engineering, statistical distributions/tests/regression, legacy
aliases, bond/loan financial functions, matrix math, web/text helpers, and
modern data/reference functions. Everything is optional; Excel-style workbooks
are unaffected.

### 15.1 Sheets formula pack

The following v1.6 built-ins are registered (547 total including the v1.7
relational helpers, v1.9 parity pack, v1.10 breadth expansion, and later exotic
function additions), array-aware, and spill like other dynamic-array functions:

- Regex (Go RE2): `REGEXMATCH`, `REGEXEXTRACT`, `REGEXREPLACE`.
  `REGEXEXTRACT` with multiple capture groups spills horizontally; no match is
  `#N/A`, invalid pattern is `#VALUE!`.
- Array shaping: `ARRAYFORMULA`, `ARRAY_CONSTRAIN`, `FLATTEN`, `SPLIT`, `JOIN`,
  `SORTN`.
- Counting/statistics: `COUNTUNIQUE`, `COUNTUNIQUEIFS`, `AVERAGE.WEIGHTED`.
- Conversions/predicates: `TO_TEXT`, `TO_PURE_NUMBER`, `TO_PERCENT`,
  `TO_DOLLARS`, `TO_DATE`, `ISEMAIL`, `ISURL`.

```go
wb := engine.New()
// Assume A1 = "abc123def" and B1:B2 = 10, 20; C1:C2 = 1, 3.

_ = wb.SetFormula(at(5, 0), `=SPLIT("a,b,,c",",")`)                    // A6:C6 = a | b | c
_ = wb.SetFormula(at(6, 0), `=REGEXEXTRACT("abc123","([a-z]+)(\d+)")`) // A7:B7 = abc | 123
_ = wb.SetFormula(at(7, 0), `=REGEXREPLACE("abc123def","\d","X")`)     // A8 = "abcXXXdef"
_ = wb.SetFormula(at(8, 0), `=COUNTUNIQUE({1;2;2;3})`)                 // A9 = 3
_ = wb.SetFormula(at(9, 0), `=JOIN("-",B1:B2)`)                        // A10 = "10-20"
_ = wb.SetFormula(at(10, 0), `=AVERAGE.WEIGHTED(B1:B2,C1:C2)`)         // A11 = 17.5
_ = wb.SetFormula(at(11, 0), `=ARRAYFORMULA(B1:B2*2)`)                 // A12:A13 = 20, 40
_, _ = wb.Calculate()
```

Scalar lifting applies to these functions, so `ARRAYFORMULA(B1:B2*2)` and
`REGEXMATCH(A1:A2,"\d")` spill element-wise.

### 15.2 `QUERY`

`QUERY(data, query, [headers])` evaluates a practical Google Visualization
Query Language subset over a range: columns by letter (`A`), `Col1`, or header
name; clauses `SELECT`, `WHERE`, `GROUP BY`, `PIVOT`, `ORDER BY` (ASC/DESC),
`LIMIT`, `OFFSET`, `LABEL`, `FORMAT`; predicates `=`, `!=`, `<>`, `<`, `<=`,
`>`, `>=`, `AND`, `OR`, `NOT`, `CONTAINS`, `STARTS WITH`, `ENDS WITH`,
`MATCHES`, `IS NULL`, `IS NOT NULL`; aggregates `SUM`, `COUNT`, `AVG`, `MIN`,
`MAX`; and scalar functions such as `UPPER`, `LOWER`, `CONCAT`, `LENGTH`,
`ROUND`, `YEAR`, `MONTH`, `TO_TEXT`, `TO_DATE`.

```go
// A1:C5 holds headers Region/Product/Sales and four data rows.
_ = wb.SetFormula(at(6, 0), `=QUERY(A1:C5,"select A, C where C > 60 order by C desc",1)`)
_ = wb.SetFormula(at(10, 0),
	`=QUERY(A1:C5,"select A, sum(C) group by A order by sum(C) desc label sum(C) 'Total'",1)`)
_, _ = wb.Calculate()
```

The result always includes a header row. An empty result is `#N/A`; an invalid
query is `#VALUE!`. When `headers` is omitted, the first row is treated as a
header when it contains only strings/empties and at least one non-empty string.

### 15.3 Named functions

`SetNamedFunction` installs a workbook-scoped `LAMBDA` with optional description,
help URL, and parameter metadata. The name is normalized to uppercase, is
case-insensitive for lookup, and is also installed as a defined name so
formulas can call it directly.

```go
wb := engine.New()
if err := wb.SetNamedFunction(engine.NamedFunction{
	Name:        "DOUBLE",
	Formula:     "=LAMBDA(x, x*2)",
	Description: "Doubles a value",
	Parameters:  []engine.NamedFunctionParameter{{Name: "x", Description: "Value to double"}},
}); err != nil {
	panic(err)
}

_ = wb.SetValue(at(0, 0), cell.NewNumber(21))
_, _ = wb.SetFormula(at(0, 1), "=DOUBLE(A1)") // also =Double(A1)
_, _ = wb.Calculate()
fmt.Println(wb.Get(at(0, 1)).Num) // 42

fn, _ := wb.NamedFunction("double")
fmt.Println(fn.Description, fn.Parameters[0].Name) // Doubles a value X
```

Parameter metadata may be omitted; it is derived from the `LAMBDA` parameter
list. `DeleteNamedFunction` removes both the function and its defined name, and
`NamedFunctions()` returns a sorted copy. Formulas may call a named function
before it is defined (or after redefinition) because calls resolve at
calculation time; undefined calls evaluate to `#NAME?`. Named functions
round-trip through `.calcbin` and `.xlsx` (description stored as
`definedName/@comment`).

### 15.4 Filter views and pivot refresh

`SetFilterView` stores a named filter/sort configuration. `EvaluateFilterView`
returns visible rows in display order plus hidden rows in original order.
Conditions support equality/text matching, numeric ranges, emptiness, and
custom formulas relative to the first data row.

```go
id, err := wb.SetFilterView(engine.FilterView{
	Name: "EastOnly", Sheet: 0,
	R1: 0, C1: 0, R2: 4, C2: 2, HasHeader: true,
	Conditions: []engine.FilterCondition{{Column: 2, Operator: engine.FilterEqual, Value: "East"}},
})
if err != nil {
	panic(err)
}
res, err := wb.EvaluateFilterView(id)
if err != nil {
	panic(err)
}
fmt.Println(res.Rows, res.HiddenRows) // visible rows, hidden rows
```

Set `Table: "Sales"` to bind a view to a defined table; the table's header and
totals rows are resolved automatically. Snapshot parity is available via
`snap.EvaluateFilterView(id)`. Filter views persist in `.calcbin` and round-trip
through the custom `xl/sheetsModels.xml` `.xlsx` part.

Pivot objects with a `PivotSource` can be refreshed from the sheet and can
define calculated fields:

```go
_ = wb.SetPivotTable(engine.PivotTable{
	Name:  "Pivot1",
	Sheet: 0,
	R1:    6, C1: 0, R2: 9, C2: 3,
	RowFields: []string{"Region"},
	ColFields: []string{"Product"},
	DataFields: []engine.PivotDataField{
		{Name: "Sum of Sales", Field: "Sales", Aggregation: "sum"},
		{Name: "Sum of Tax", Field: "Tax", Aggregation: "sum"},
	},
	Source:           &engine.PivotSource{Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 2, HasHeader: true},
	CalculatedFields: []engine.PivotCalculatedField{{Name: "Tax", Formula: "=Sales*0.1"}},
})

if _, err := wb.RefreshPivot("Pivot1"); err != nil { // RefreshPivots() refreshes all sourced pivots
	panic(err)
}
grid, err := wb.PivotGrid("Pivot1")
if err != nil {
	panic(err)
}
fmt.Println(grid.RowKeys, grid.ColKeys, grid.Values)
```

`PivotGrid` returns sorted row/column key tuples and aggregated values with
snapshot parity (`snap.PivotGrid`). Pivot sources, calculated fields, and
refreshed records round-trip through `.calcbin`.

### 15.5 Data validation and conditional formatting

Data-validation rules are stored per rectangle and evaluated on demand:

```go
_, _ = wb.SetDataValidation(engine.DataValidation{
	Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 0,
	Type:         engine.DataValidationList,
	Formula1:     `"Red,Green,Blue"`, // or a range such as "D1:D2"
	AllowBlank:   true,
	ErrorMessage: "Pick a color",
})

issues := wb.ValidateValue(at(1, 0), cell.NewString(wb.Intern("Purple")))
fmt.Println(len(issues), issues[0].Message) // 1 Pick a color
fmt.Println(wb.ValidateCell(at(0, 0)))      // validate the cell's current value
```

Types are `list`, `whole`, `decimal`, `date`, `time`, `textLength`, `custom`,
and `any`; operators are the usual `between`, `notBetween`, `equal`,
`notEqual`, `greaterThan`, etc. Error styles are `stop`, `warning`, `info`.
Prompt/error UI metadata (`ShowInputMessage`, `PromptTitle`, `PromptMessage`,
`ShowErrorMessage`, `ErrorTitle`, `ErrorMessage`) plus `HideDropDown` (OOXML
`showDropDown`, whose value Excel inverts) and `IMEMode` round-trip through
`.xlsx`; OOXML `type="none"` maps to engine `any`, custom formulas normalize
between OOXML and engine `=` syntax, and whole-column/whole-row or multi-range
`sqref` values import into rectangle rules.
`SetDataValidation` returns the assigned rule ID; `DeleteDataValidation`
removes it. Rules round-trip through `.calcbin` and `.xlsx`.

Write-time enforcement is opt-in on the workbook:

```go
// Block invalid writes with typed issue metadata.
wb.SetDataValidationMode(engine.DataValidationModeBlock)
err := wb.SetValue(at(1, 0), cell.NewString(wb.Intern("Purple")))
var dvErr *engine.DataValidationError
if errors.As(err, &dvErr) { // errors.Is(err, engine.ErrDataValidation) is also true
	fmt.Println(dvErr.Coord, dvErr.Issues[0].Title, dvErr.Issues[0].Message, dvErr.Issues[0].ErrorStyle)
}

// Or accept invalid writes and surface annotations to the host UI.
wb.SetDataValidationMode(engine.DataValidationModeAnnotate)
_ = wb.SetValue(at(1, 0), cell.NewString(wb.Intern("Purple")))
fmt.Println(wb.ValidationAnnotation(at(1, 0))) // recorded issues for prompting
```

Enforcement covers `SetValue`, `SetFormula` (the formula result is previewed),
localized/opaque formulas, `PasteSpecial`, `CopyRange`/`MoveRange`,
`FillSeries`, and table-row append/update. The mode is undoable and persists
in `.calcbin`; annotate-mode issues also participate in undo/redo. The default
`DataValidationModeOff` keeps the explicit `ValidateCell`/`ValidateValue`
behavior.

Conditional formatting evaluates deterministic style overlays:

```go
_, _ = wb.SetConditionalFormat(engine.ConditionalFormat{
	Sheet: 0, R1: 0, C1: 0, R2: 2, C2: 0,
	Type:     engine.ConditionalCellValue,
	Operator: engine.ConditionalGreaterThan,
	Formula1: "15",
	Style:    engine.ConditionalFormatStyle{FillColor: "#FF0000", Bold: true},
})

st := wb.ConditionalStyleAt(at(1, 0)) // if A2 > 15
fmt.Println(st.FillColor, st.Bold, st.MatchedRuleIDs)
```

Rule types include `cellValue`, `expression`, text
contains/not-contains/begins/ends, `colorScale` (two or three colors), `dataBar`,
`iconSet` (`IconSetRule` with `IconSet`/`ShowValue`/`Reverse`/`Percent` and
`Thresholds`), `timePeriod` (`TimePeriod` evaluated against the workbook clock),
`top10` (`Rank`/`Percent`/`Bottom`), `aboveAverage`
(`BelowAverage`/`EqualAverage`/`StdDev`), `duplicateValues`, `uniqueValues`,
`containsBlanks`, `notContainsBlanks`, `containsErrors`, and
`notContainsErrors`:

```go
_, _ = wb.SetConditionalFormat(engine.ConditionalFormat{
	Sheet: 0, R1: 0, C1: 0, R2: 4, C2: 0,
	Type: engine.ConditionalTop10, Rank: 2, Bottom: true,
	Style: engine.ConditionalFormatStyle{FillColor: "#FFC7CE"},
})
_, _ = wb.SetConditionalFormat(engine.ConditionalFormat{
	Sheet: 0, R1: 0, C1: 1, R2: 4, C2: 1,
	Type: engine.ConditionalAboveAverage,
	Style: engine.ConditionalFormatStyle{Bold: true},
})
```

Lower `Priority` wins; `StopIfTrue` stops later rules. Use
`ConditionalStyles(sheet, r1, c1, r2, c2)` for a range, or the snapshot
variants. Rules are persisted by `.calcbin`, undoable, and round-trip through
`.xlsx` `<conditionalFormatting>`/`dxf` XML; unknown rule types and `extLst`
payloads are preserved verbatim.

### 15.6 External data, custom functions, and render hints

External-data functions (`IMPORTDATA`, `IMPORTHTML`, `IMPORTXML`,
`IMPORTFEED`, `IMPORTRANGE`, `GOOGLEFINANCE`, `GOOGLETRANSLATE`,
`DETECTLANGUAGE`) delegate to a host resolver:

```go
type resolver struct{}

func (resolver) ResolveExternal(fn string, args []string) (formula.ExternalResult, error) {
	switch fn {
	case "IMPORTDATA":
		return formula.ExternalResult{Rows: [][]formula.ValueSpec{
			{formula.SpecString("a"), formula.SpecNumber(1)},
		}}, nil
	case "GOOGLEFINANCE":
		return formula.ExternalResult{Value: formula.SpecNumber(123.45)}, nil
	}
	return formula.ExternalResult{Value: formula.SpecString("")}, nil
}

wb := engine.New()
wb.SetExternalResolver(resolver{})
_ = wb.SetFormula(at(0, 0), `=IMPORTDATA("https://example.com/data.csv")`)
_ = wb.SetFormula(at(0, 2), `=GOOGLEFINANCE("GOOG","price")`)
_, _ = wb.Calculate()

// External formulas are volatile; force a refresh after host data changes:
wb.InvalidateExternalData()
```

Without a resolver, external functions return `#CONNECT!`; a resolver error
also becomes `#CONNECT!`. `ExternalResult.Rows` spills as a rectangular array.
`CALL`/`REGISTER*` also route through this resolver (`CALL`, `REGISTER.ID`,
`REGISTER`) and fall back to `#VALUE!` when no resolver is installed.

`PHONETIC` uses `formula.PhoneticResolver` (optional on `ExternalResolver` or
installed with `wb.SetPhoneticResolver`) to supply host readings; without one
it returns its input.

Custom functions are registered globally in the `formula` package before
formulas are compiled:

```go
err := formula.RegisterFunction(formula.CustomFunction{
	Name:    "DOUBLEUP",
	MinArgs: 1,
	MaxArgs: 1,
	Fn: func(args []formula.ValueSpec) (formula.ValueSpec, error) {
		if args[0].Type == cell.TypeNumber {
			return formula.SpecNumber(args[0].Num * 2), nil
		}
		return formula.SpecError(cell.ErrValue), nil
	},
})
```

Duplicate names and names colliding with built-ins are rejected.

`IMAGE` and `SPARKLINE` return ordinary cell values and also emit render hints
for a host renderer to consume:

```go
_ = wb.SetFormula(at(0, 1), `=IMAGE("https://example.com/pic.png",4,120,80)`)
_ = wb.SetFormula(at(0, 2), `=SPARKLINE(A1:A3)`)
_, _ = wb.Calculate()

hint, ok := wb.RenderHintAt(at(0, 1)) // Kind "image", Args preserved
spark, _ := wb.RenderHintAt(at(0, 2)) // Kind "sparkline", Range = A1:A3
_, _ = hint, spark
```

Hints are captured on sequential, worker-pool, and cyclic evaluation paths,
survive snapshots (`snap.RenderHints`), persist in `.calcbin`, and round-trip
through the custom `xl/sheetsModels.xml` `.xlsx` part; they can be set/removed
manually with `SetRenderHint`/`DeleteRenderHint` (undoable).

### 15.7 Relationships, joins, and multi-table reporting

Relationships link defined tables by key and support referential-integrity
checks and formula lookups.

```go
// Tables "Orders" (OrderID, CustomerID, Total) and
// "Customers" (ID, Name, Region) are defined with SetTable.
if err := wb.SetRelationship(engine.Relationship{
	FromTable: "Orders", FromColumn: "CustomerID",
	ToTable:   "Customers", ToColumn: "ID",
	Cardinality: engine.RelationshipManyToOne, // default
}); err != nil {
	panic(err)
}

issues, err := wb.ValidateRelationship("Orders_Customers")
if err != nil {
	panic(err)
}
fmt.Println(issues) // missing-reference/duplicate-key issues

name, err := wb.Related("Orders_Customers", cell.NewString(wb.Intern("C1")), "Name")
if err != nil {
	panic(err)
}
fmt.Println(wb.String(name.Handle)) // "Alice"

_ = wb.SetFormula(at(0, 0), `=RELATED("Orders_Customers","C1","Name")`)
```

`Related` returns `#N/A` for missing or blank keys and a Go error for unknown
relationships/columns, and returns the first matching target row in table order.
Relationship validation is report-only: defining relationships or editing tables
is not blocked by existing data issues; `ValidateRelationship` reports missing
references and duplicate target/source keys implied by the cardinality.
Relationships support one-to-one, many-to-one, one-to-many, and many-to-many
cardinality metadata.

Joins are named `JoinSpec` definitions. Inputs can be defined tables or other
saved joins, so joins can be chained into multi-table joins.

```go
if err := wb.SetJoin(engine.JoinSpec{
	Name:     "OrderCustomers",
	Left:     "Orders",
	Right:    "Customers",
	LeftKey:  []string{"CustomerID"},
	RightKey: []string{"ID"},
	Type:     engine.JoinLeft, // inner (default), left, right, full
	Columns: []engine.JoinColumn{
		{Column: "Orders.OrderID", As: "OrderID"},
		{Column: "Customers.Name", As: "Customer"},
		{Column: "Customers.Region", As: "Region"},
		{Column: "Orders.Total", As: "Total"},
	},
}); err != nil {
	panic(err)
}

rows, err := wb.EvaluateJoin("OrderCustomers")
if err != nil {
	panic(err)
}
fmt.Println(rows.Fields, len(rows.Records))

// Chain another join over the saved join.
_ = wb.SetJoin(engine.JoinSpec{
	Name:     "OrderDetails",
	Left:     "OrderCustomers",
	Right:    "Regions",
	LeftKey:  []string{"Region"},
	RightKey: []string{"Region"},
	Type:     engine.JoinLeft,
	Columns: []engine.JoinColumn{
		{Column: "OrderID"},
		{Column: "Customer"},
		{Column: "Regions.Manager", As: "Manager"},
	},
})

// Formula wrapper spills a table with a header row by default:
_ = wb.SetFormula(at(0, 0), `=TABLEJOIN("OrderDetails",TRUE,"OrderID","Customer","Manager")`)
```

Join fields are table-qualified by default (`Orders.Total`); use `JoinColumn.As`
for shorter names. Duplicate or ambiguous field names are rejected. Join
evaluation uses a hash join, preserves deterministic row order, and caps output
at `DefaultMaxJoinRows` (1,048,576 rows) by default. `SetMaxJoinRows`/`MaxJoinRows`
configure the cap (non-positive restores the default); joins that exceed it
fail with an error wrapping `ErrJoinRowLimit`. The setting is undoable and
persists in `.calcbin`. `EvaluateJoinSpec` evaluates an ad-hoc join without
saving; snapshot equivalents are available.

A pivot table can refresh from a saved join or base table by setting
`PivotSource.Join`:

```go
_ = wb.SetPivotTable(engine.PivotTable{
	Name:  "SalesByRegion",
	Sheet: 0,
	R1: 2, C1: 0, R2: 8, C2: 3,
	RowFields:  []string{"Region"},
	DataFields: []engine.PivotDataField{{Name: "Revenue", Field: "Total", Aggregation: "sum"}},
	Source:     &engine.PivotSource{Join: "OrderCustomers"},
})
_, _ = wb.RefreshPivot("SalesByRegion")
grid, _ := wb.PivotGrid("SalesByRegion")
fmt.Println(grid.RowKeys, grid.Values)
```

Saved reports provide flat grouped reporting with filters, sorting, and limits
over joined or base-table sources:

```go
if err := wb.SetReport(engine.ReportSpec{
	Name:    "RegionSales",
	Source:  "OrderCustomers",
	GroupBy: []string{"Region"},
	Measures: []engine.ReportMeasure{
		{Name: "Revenue", Field: "Total", Aggregation: "sum"},
		{Name: "OrderCount", Field: "OrderID", Aggregation: "count"},
	},
	Filters: []engine.ReportFilter{{Field: "Total", Operator: engine.FilterGreaterThan, Value: "50"}},
	Sort:    []engine.ReportSort{{Field: "Revenue", Descending: true}},
	Limit:   10,
}); err != nil {
	panic(err)
}
report, err := wb.EvaluateReport("RegionSales")
if err != nil {
	panic(err)
}
fmt.Println(report.Fields, report.Records)
```

Relationships, joins, and reports support snapshots (`snap.Relationships`,
`snap.Joins`, `snap.Reports`, `snap.EvaluateJoin`, `snap.EvaluateReport`),
undo/redo, `.calcbin` persistence, and round-trip through the custom
`xl/relationalModels.xml` `.xlsx` part. `TABLEJOIN`/`RELATED` are volatile so
source-cell edits refresh them on the next calculation wave.

### 15.8 Table row editing, schema constraints, and validation

Tables can declare optional `PrimaryKey`, `RequiredColumns`, and per-column
`ColumnTypes` (`text`, `number`, `bool`, `date`). Row APIs enforce those
constraints and foreign-key relationships and participate in undo/redo.

```go
if err := wb.SetTable(engine.Table{
	Name: "Items", Sheet: 0,
	R1: 0, C1: 0, R2: 10, C2: 3, HeaderRows: 1,
	Columns: []string{"ID", "Name", "Qty", "Category"},
	PrimaryKey: "ID",
	RequiredColumns: []string{"Name"},
	ColumnTypes: map[string]engine.TableColumnType{
		"ID": engine.TableColumnText, "Qty": engine.TableColumnNumber,
	},
}); err != nil {
	panic(err)
}

// Define a relationship; row edits then validate Category against Categories.ID.
_ = wb.SetRelationship(engine.Relationship{
	FromTable: "Items", FromColumn: "Category",
	ToTable: "Categories", ToColumn: "ID",
})

row, err := wb.AppendTableRow("Items", engine.TableRow{
	"ID":       cell.NewString(wb.Intern("I4")),
	"Name":     cell.NewString(wb.Intern("Sprocket")),
	"Qty":      cell.NewNumber(3),
	"Category": cell.NewString(wb.Intern("C2")),
})
if err != nil {
	panic(err)
}

if err := wb.UpdateTableRow("Items", row, engine.TableRow{
	"Qty": cell.NewNumber(4),
}); err != nil {
	panic(err)
}

current, _ := wb.TableRowValues("Items", row)
issues, _ := wb.ValidateTable("Items")                    // schema/type/duplicate PK issues
relIssues, _ := wb.ValidateTableRelationships("Items")    // missing/duplicate FK references
if err := wb.DeleteTableRow("Items", row); err != nil {
	panic(err)
}
```

`AppendTableRow` returns the written sheet row, expands a totals-less table by
one row (the next row must be empty within the table columns), or inserts a
new row before a totals row. `ValidateTable` and `ValidateTableRelationships`
also have snapshot equivalents.

### 15.9 Reporting output, drill-down, totals, and exports

Reports support `ReportMeasure.ShowAs` (`percentOfTotal` returns a fraction with
`1.0` = 100% and a grand-total row share of `1.0`; a zero grand total yields
`#DIV/0!`; `runningTotal` accumulates in sorted order) and a grand total row:

```go
_ = wb.SetReport(engine.ReportSpec{
	Name: "RegionSales", Source: "OrderCustomers",
	GroupBy:  []string{"Region"},
	Measures: []engine.ReportMeasure{
		{Name: "Revenue", Field: "Total", Aggregation: "sum"},
		{Name: "Share", Field: "Total", Aggregation: "sum", ShowAs: engine.ReportValuePercentOfTotal},
		{Name: "Running", Field: "Total", Aggregation: "sum", ShowAs: engine.ReportValueRunningTotal},
	},
	Sort:       []engine.ReportSort{{Field: "Revenue", Descending: true}},
	TotalRow:   true,
	TotalLabel: "All",
})

report, _ := wb.EvaluateReport("RegionSales")
drill, _ := wb.DrillReport("RegionSales", report.Records[0]) // source records for row 0

// Write to sheets:
rng, _ := wb.WriteReportToSheet("RegionSales", at(20, 0), engine.MaterializeOptions{})
_, _ = wb.WriteJoinToSheet("OrderCustomers", at(30, 0), engine.MaterializeOptions{NoHeader: true})
_, _ = wb.MaterializePivot("SalesByRegion", at(40, 0), engine.MaterializeOptions{})

// Pivot drill-down:
pdrill, _ := wb.DrillPivot("SalesByRegion", []string{"East"}, nil)

// CSV / JSON exports:
var buf bytes.Buffer
_ = wb.WriteJoinCSV("OrderCustomers", &buf, engine.MaterializeOptions{})
_ = wb.WriteReportCSV("RegionSales", &buf, engine.MaterializeOptions{NoHeader: true})
_ = wb.WriteReportJSON("RegionSales", &buf)
_ = wb.WriteTableCSV("Orders", &buf, engine.MaterializeOptions{})
_ = wb.WriteRangeCSV(0, 0, 0, 2, 2, &buf)
```

`WriteReportToSheet` includes any configured total row; `MaterializePivot` writes
a header row (unless `NoHeader`) and stacks multiple data fields as titled
blocks. `RenderPivot` writes the same grid into the pivot's modeled rectangle
and updates its geometry, and `CreatePivotChart` renders the pivot and creates a
chart from the rendered output. Materialization respects sheet/range protection
and is a single undo command.

### 15.10 Authored cell styles, filter visibility, and OOXML round-trip

`SetCellStyleSpec` authors fonts (`FontName`, bold/italic/underline/strike,
`VertAlign` super/subscript, size/color), fill patterns (`FillPattern`,
`FillColor`, `FillBgColor`), borders (four edges plus diagonal and
`DiagonalUp`/`DiagonalDown`), alignment/wrap (`TextRotation`, `Indent`,
`ShrinkToFit`), number formats, and `Unlocked`/`Hidden` protection flags
without touching imported style definitions:

```go
style, err := wb.SetCellStyleSpec(at(0, 0), engine.CellStyleSpec{
	NumberFormat: "0.00",
	Bold:         true,
	FontColor:    "#FF0000",
	FillColor:    "#FFF2CC",
	HAlign:       "center",
	WrapText:     true,
	Borders: engine.CellBorders{
		Bottom: engine.BorderLine{Style: "thin", Color: "#0000FF"},
	},
})
if err != nil {
	panic(err)
}
spec, _ := wb.StyleSpecAt(at(0, 0))
disp, _ := wb.Display(at(0, 0))
_, _ = style, spec, disp

// Edit an existing imported style record in place (after opening an .xlsx):
// imported, _ := wb.StyleSpec(1)
// imported.Bold = false
// imported.FillColor = "#DDEEFF"
// _ = wb.SetStyleSpec(1, imported)
```

For range formatting use `SetCellStyleSpecRect`: the resolver sees each cell's
current modeled style, and the whole rectangle is published and recorded as one
undo step:

```go
// Patch every cell in A1:C10 in place (existing bold/fills are preserved).
_, err := wb.SetCellStyleSpecRect(0, 0, 0, 9, 2, func(_ cell.Coord, existing engine.CellStyleSpec) engine.CellStyleSpec {
	existing.WrapText = true
	return existing
})
if err != nil {
	panic(err)
}
```

For whole-column or whole-row formatting use `SetColumnStyle` / `SetRowStyle`:
defaults are stored per sheet as shared style indices and resolve as cell
override → row default → column default, so formatting a 500K-row column
materialises no per-cell entries:

```go
// Bold column B and set row 2's number format.
_, _ = wb.SetColumnStyle(0, 1, 1, engine.CellStyleSpec{Bold: true})
_, _ = wb.SetRowStyle(0, 1, 1, engine.CellStyleSpec{NumberFormat: "0.00"})
idx, spec, ok := wb.ColumnStyle(0, 1) // read the default back

// A zero spec clears the column default; per-cell overrides still win.
_, _ = wb.SetColumnStyle(0, 1, 1, engine.CellStyleSpec{})
_, _, _, _ = idx, spec, ok, err
```

Imported `cellStyles` and `cellStyleXfs` definitions are modeled alongside
cell-xf `apply*` flags. `StyleSpec`/`StyleSpecAt` resolve inherited base-style
components, `CellStyleLink(style)` inspects the base link and apply flags, and
editing a base style propagates to linked cell styles:

```go
// Inspect a named style and a cell style's inheritance link.
named, _ := wb.NamedCellStyle("Heading 1") // Name, XfID, BuiltinID
link, _ := wb.CellStyleLink(1)             // BaseXfID, Apply flags

// Modify a base style (cellStyleXfs) and propagate through inherited components.
base, _ := wb.BaseStyleSpec(named.XfID)
base.FillColor = "#DDEEFF"
_ = wb.SetBaseStyleSpec(named.XfID, base)

// Add or update a named style definition.
_ = wb.SetNamedCellStyle(engine.NamedCellStyle{
	Name: "Title", XfID: named.XfID, BuiltinID: 15, HasBuiltinID: true,
})
```

Imported cell styles and conditional-format `dxf`/color-scale/data-bar colors
resolve RGB, theme+tint, indexed, and custom `<indexedColors>` palette entries
against the workbook theme. `SetTheme` installs a palette (a zero theme falls
back to `DefaultTheme()`) and persists through snapshots, undo, and `.calcbin`:

```go
theme := engine.DefaultTheme()
theme.Colors[4] = "#FF0000" // accent1
if err := wb.SetTheme(theme); err != nil {
	panic(err)
}
fmt.Println(wb.Theme().Colors[4])                    // #FF0000
fmt.Println(theme.ResolveColor(4, 0.5))              // #FF8080
fmt.Println(engine.IndexedColor(2))                  // #FF0000
fmt.Println(engine.ApplyColorTint("#FFFFFF", -0.15)) // #D9D9D9
```

Untouched imported `xl/theme/theme1.xml` and `styles.xml` parts are written
back verbatim. When `SetTheme` changes the palette, `.xlsx` writes update the
existing theme part in place (or generate `xl/theme/theme1.xml` plus its
workbook relationship and content type for new workbooks). Imported styles
retain their theme/indexed color references through `SetStyleSpec` edits
(fonts, fills, borders) rather than being flattened to resolved RGB; newly
authored colors without a `ColorRef` are written as RGB.

Modeled conditional formatting and protected ranges round-trip through
`.xlsx` (`<conditionalFormatting>` with dxf styles in `styles.xml`, including
icon-set/time-period rules, and `<protectedRanges>` including
`securityDescriptor`); unknown rule shapes and extensions remain preserved
verbatim.
`ApplyFilterView`/`ClearFilterView` write filter visibility into the sheet's
hidden-row metadata:

```go
if err := wb.ApplyFilterView(filterID); err != nil { // hides filtered-out rows
	panic(err)
}
if err := wb.ClearFilterView(filterID); err != nil { // restores hidden rows
	panic(err)
}
```

### 15.11 AutoFilter, table extras, comments/hyperlinks, layout, charts, and parity pack

AutoFilter columns model list filters (`Values`/`IncludeBlank`), one or two
custom comparison conditions, `top10` (`Rank`/`Percent`/`Bottom`),
`dynamicFilter` (above/below average, blanks, date periods), `colorFilter`
(fill/font colors), or `iconFilter` (conditional icon sets), evaluate
visible/hidden rows, materialize hidden rows, and round-trip worksheet/table
`<autoFilter>` XML:

```go
afID, err := wb.SetAutoFilter(engine.AutoFilter{
	Sheet: 0, R1: 0, C1: 0, R2: 100, C2: 4, HasHeader: true,
	Columns: []engine.AutoFilterColumn{{Column: 1, Values: []string{"East", "West"}}},
})
// EvaluateAutoFilter / ApplyAutoFilter / ClearAutoFilter / snapshot evaluation.
_, _ = afID, err
```

Tables support `CalculatedColumns` (blank cells fill on `SetTable`,
`AppendTableRow` auto-fills the formula, explicit writes are rejected) and
`TableStyle` (`tableStyleInfo`):

```go
_ = wb.SetTable(engine.Table{
	Name: "Sales", Sheet: 0, R1: 0, C1: 0, R2: 10, C2: 3,
	HeaderRows: 1, Columns: []string{"Item", "Qty", "Price", "Total"},
	CalculatedColumns: map[string]string{"Total": "[@Qty]*[@Price]"},
	Style:             engine.TableStyle{Name: "TableStyleMedium2", ShowRowStripes: true},
})
```

Comments, threaded comments, hyperlinks, and structured rich text are
first-class models with undo/redo, `.calcbin`, and structural-edit remapping:

```go
_ = wb.SetComment(engine.Comment{Sheet: 0, Row: 1, Col: 0, Author: "Alice", Text: "Check this"})
rootID := "{11111111-1111-4111-8111-111111111111}"
_ = wb.SetThreadedComment(engine.ThreadedComment{
	Sheet: 0, Row: 1, Col: 0, ID: rootID, Author: "Alice", Text: "Thread root",
	Created: "2026-12-20T10:00:00.000",
})
_ = wb.SetThreadedComment(engine.ThreadedComment{
	Sheet: 0, Row: 1, Col: 0, ParentID: rootID, Author: "Bob", Text: "Reply",
	Resolved: true,
})
_ = wb.SetHyperlink(engine.Hyperlink{Sheet: 0, Row: 1, Col: 1, Target: "https://example.com", Tooltip: "Open"})
_ = wb.SetCellRichRuns(at(0, 0, 2), []engine.RichTextRun{{Text: "Bold", Bold: true, Color: "#FF0000"}, {Text: " plain"}})
```

Threaded comments round-trip through `.xlsx` as
`xl/threadedComments/threadedCommentN.xml` plus the shared
`xl/persons/person.xml` part; sheets with threaded comments also emit legacy
`commentsN.xml` + `vmlDrawingN.vml` fallback notes from thread roots (replies
remain threaded-only), merged with explicit legacy `Comment` notes.

Layout and print metadata covers row/column outline levels/collapsed flags,
gridline visibility, zoom, page setup/margins, headers/footers, print options,
print areas, and print title rows/columns:

```go
_ = wb.SetSheetMeta(0, engine.SheetMeta{
	HideGridLines: true, ZoomScale: 125,
	RowOutlineLevels: map[uint32]uint8{1: 1}, CollapsedRows: map[uint32]bool{2: true},
})
_ = wb.SetPageSetup(0, &engine.PageSetup{
	Orientation: "landscape", PaperSize: 9, FitToPage: true, FitToWidth: 1, FitToHeight: 1,
	PrintArea: "A1:D20", PrintTitlesRows: "1:1",
	Header: "&APage &P", Footer: "&CConfidential",
	Margins: &engine.PageMargins{Left: 0.7, Right: 0.7, Top: 0.75, Bottom: 0.75, Header: 0.3, Footer: 0.3},
})
```

`Chart` models (column/bar/line/area/pie/doughnut/scatter) write drawing anchors
or chart-sheet parts, chart XML (including grouping, legend placement/omission,
data labels, axis titles, scatter style, and doughnut hole size),
relationships, and pivot cache parts; worksheet and chart-sheet charts imported
from `.xlsx` are parsed back into `Chart` models (literal series names use
`ChartSeries.NameLiteral`, chart-sheet charts set `Chart.ChartSheet`, scatter
charts preserve `ScatterStyle`, and sidecar style/color parts are consumed
rather than modeled). Imported pivot definitions/caches parse worksheet sources
into `PivotSource` and regenerate pivot parts plus workbook `pivotCaches`.
Pivot tables with a worksheet `Source`, a join source, or cached `Records`
write pivot table/cache definition/records parts and workbook `pivotCaches`
entries:

```go
_ = wb.SetChart(engine.Chart{
	Name: "SalesChart", Sheet: 0, R1: 6, C1: 3, R2: 20, C2: 10,
	Type: "column", Title: "Sales", Categories: "A2:A4",
	Series:            []engine.ChartSeries{{Name: "B1", Values: "B2:B4"}},
	Grouping:          "stacked",
	Legend:            "bottom",
	DataLabels:        true,
	CategoryAxisTitle: "Quarter",
	ValueAxisTitle:    "Units",
})
_ = wb.SetChart(engine.Chart{
	Name: "ShareChart", Sheet: 0, R1: 22, C1: 3, R2: 34, C2: 10,
	Type: "doughnut", Title: "Share", Categories: "A2:A4",
	Series: []engine.ChartSeries{{Values: "B2:B4"}},
	HoleSize: 60, Legend: "none", DataLabels: true,
})
```

The v1.9 parity pack adds 29 built-ins: database functions (`DSUM`,
`DAVERAGE`, `DCOUNT`, `DCOUNTA`, `DGET`, `DMAX`, `DMIN`, `DPRODUCT`, `DSTDEV`,
`DSTDEVP`, `DVAR`, `DVARP`); `PERCENTOF`, `REGEXTEST`, `GROUPBY`, `PIVOTBY`;
`ROMAN`, `ARABIC`, `BASE`, `DECIMAL`, `FIXED`, `DOLLAR`; and financial
`DOLLARDE`, `DOLLARFR`, `DISC`, `PRICEDISC`, `YIELDDISC`, `INTRATE`,
`RECEIVED`.

### 15.12 Formula breadth expansion (547 built-ins)

v1.10.0 closes the remaining formula-family gaps across 227 new built-ins:

- Engineering: `BITAND`/`BITOR`/`BITXOR`/`BITLSHIFT`/`BITRSHIFT`, signed base
  conversions (`BIN2*`, `DEC2*`, `HEX2*`, `OCT2*`), `COMPLEX`/`IM*`, `BESSEL*`,
  `ERF*`, `DELTA`/`GESTEP`, and `CONVERT`.
- Statistics: distributions/tests (`BETA.*`, `BINOM.*`, `CHISQ.*`, `F.*`,
  `T.*`, `GAMMA.*`, `LOGNORM.*`, `POISSON.DIST`, `WEIBULL.DIST`, `Z.TEST`,
  `FISHER*`, `FORECAST.ETS*`), descriptive (`GEOMEAN`, `HARMEAN`, `TRIMMEAN`,
  `SKEW`, `KURT`, `STANDARDIZE`, `PERCENTRANK.*`, `FREQUENCY`, `STEYX`),
  regression (`LINEST`, `LOGEST`, `TREND`, `GROWTH`), and legacy aliases
  (`STDEV`, `VAR`, `MODE`, `RANK`, `PERCENTILE`, `NORMDIST`, `TINV`, ... plus
  `STDEVA`/`VARA`).
- Financial: `PRICE`, `YIELD`, `PRICEMAT`, `YIELDMAT`, `DURATION`, `MDURATION`,
  `ACCRINT`, `ACCRINTM`, `AMORDEGRC`, `AMORLINC`, `COUP*`, `ODDF*`/`ODDL*`,
  `TBILL*`, `CUMIPMT`, `CUMPRINC`, `ISPMT`, `PDURATION`, `RRI`, `FVSCHEDULE`,
  and `STOCKHISTORY`.
- Math/matrix: `SUMSQ`, `SUMX2MY2`/`SUMX2PY2`/`SUMXMY2`, `SERIESSUM`, `SQRTPI`,
  `MULTINOMIAL`, `COMBINA`, `PERMUTATIONA`, inverse/reciprocal trig,
  `ISO.CEILING`/`CEILING.PRECISE`/`FLOOR.PRECISE`, `MDETERM`, `MINVERSE`.
- Text/web and modern data: `WEBSERVICE`, `FILTERXML`, `ENCODEURL`, `BAHTTEXT`,
  `PHONETIC`, `ASC`/`DBCS`/`JIS`, byte variants, `EPOCHTODATE`, `ANCHORARRAY`,
  `TRIMRANGE`, `FIELDVALUE`, `PY`, `RTD`, `CALL`/`REGISTER*`, `CUBE*`,
  `EUROCONVERT`.
- Later exotic additions: complex hyperbolic/reciprocal `IMCOSH`/`IMSINH`/
  `IMTANH`/`IMCOT`/`IMSEC`/`IMCSC`/`IMSECH`/`IMCSCH`, `PROB`/`PEARSON`,
  `VDB`, and `HYPOT`.

```go
_ = wb.SetFormula(at(0, 0), `=BITAND(13,25)`)                            // 9
_ = wb.SetFormula(at(1, 0), `=IMABS(COMPLEX(3,4))`)                      // 5
_ = wb.SetFormula(at(2, 0), `=CONVERT(100,"C","F")`)                     // 212
_ = wb.SetFormula(at(3, 0), `=BINOM.DIST(6,10,0.5,FALSE)`)               // 0.205078125
_ = wb.SetFormula(at(4, 0), `=INDEX(LINEST({2,4,6,8},{1,2,3,4}),1,1)`)   // 2
_ = wb.SetFormula(at(5, 0), `=PRICE(DATE(2020,1,1),DATE(2022,1,1),0.05,0.06,100,2,0)`)
_ = wb.SetFormula(at(6, 0), `=COUPNUM(DATE(2020,3,1),DATE(2022,1,1),2,0)`) // 4
_ = wb.SetFormula(at(7, 0), `=BAHTTEXT(21)`)                             // ยี่สิบเอ็ดบาทถ้วน
_ = wb.SetFormula(at(8, 0), `=EUROCONVERT(1,"EUR","DEM")`)               // 1.96
```

Approximation/boundary notes: ETS forecasts use deterministic Holt/Holt-Winters
smoothing with `data_completion`/`aggregation` validation; odd-period bond
functions use day-count DCF pricing with Excel date-order validation;
`FILTERXML` supports an expanded XML/XPath subset (comparisons, boolean
predicates, positional/`last()`, `contains`/`starts-with`/`ends-with`,
`text()`/`node()`); `PHONETIC` uses a host `PhoneticResolver` or returns its
input; byte variants implement DBCS byte semantics for ja/zh/ko input locales
and match non-DBCS behavior otherwise; `CALL`/`REGISTER*` route through the
host `ExternalResolver` (or return `#VALUE!`); `WEBSERVICE`, `STOCKHISTORY`,
`PY`, and `CUBE*` route through the host `ExternalResolver` (or return
`#CONNECT!`/`#BLOCKED!`).

---

## 16. Error handling and troubleshooting

### 16.1 Go errors vs. cell errors

| Situation | What happens |
|---|---|
| Invalid formula syntax | `SetFormula` returns `*formula.ParseError`; cell is unchanged |
| Division by zero in formula | Cell value is `TypeError` with `ErrDiv0` (`#DIV/0!`) |
| Unknown sheet in formula | Parse error |
| Unknown function/name | `#NAME?` (deferred call; resolves if a matching defined name or named function is defined later) |
| Blocked dynamic array | Anchor is `#SPILL!`; `SpillBlocker` reports the blocker |
| Write to spill ghost | Go error `engine.ErrSpillProtected` |
| Edit on protected sheet | Go error `engine.ErrSheetProtected` |
| Structural edit with workbook protection | Go error `engine.ErrWorkbookProtected` |
| Goal Seek cannot bracket/converge | Go error `engine.ErrGoalSeekNoRoot`; workbook rolled back |
| Cancelled `CalculateContext` | `context.Canceled` / `context.DeadlineExceeded`; wave rolled back |
| Corrupt/wrong-version `.calcbin` | `engine.ErrCalcBinCorrupt` / `engine.ErrCalcBinVersion` |

### 16.2 Common mistakes and fixes

**"My formula result is empty after setting it."**
Default calculation is `CalcManual`. Call `wb.Calculate()` or switch to
`CalcAuto`.

**"My string cell shows empty."**
A string `CellValue` stores an interned handle. Create it with
`cell.NewString(wb.Intern(s))` and read it with `wb.String(v.Handle)` (or
`snap.In.Get(v.Handle)`). `ViewportCells` resolves strings for you in
`DisplayCell.Value.Text`.

**"I edited a cell inside a spill and got `#SPILL!` / `ErrSpillProtected`."**
Ghost cells are owned by the spill anchor. Edit the anchor formula, clear the
blocker, or write to a different cell.

**"Data table body did not update."**
In `CalcAutoExceptTables`, table bodies are deferred and
`wb.Stats().PendingDirtyCount` reports the pending table work. Call
`wb.RecalculateTables()` or `wb.Calculate()`, or switch to `CalcAuto` to flush
on the next automatic wave. In manual mode, remember that explicit `Calculate`
refreshes data tables.

**"Goal Seek changed my workbook even though it failed."**
It should not: on `ErrGoalSeekNoRoot` the workbook is restored to its pre-solve
state. Check your own subsequent edits if state changed.

**"My localized formula fails."**
Call `wb.SetInputLocale(...)` first and use `SetLocalizedFormula`, not
`SetFormula` (which always expects canonical en-US).

**"I need deterministic tests with `TODAY`/`NOW`/`RAND`."**
Use `wb.SetClock(...)` and `wb.SetSeed(...)`. Results are deterministic per
epoch and stable across worker counts.

**"The `.xlsx` output is missing charts/pivot layout."**
Authored and modeled imported charts (`SetChart`), charts created from pivots
(`CreatePivotChart`), and pivot tables with a worksheet `Source`, join source,
or cached `Records` write/regenerate drawing/chart-sheet/chart and pivot
table/cache parts (imported pivots and chart sheets regenerate from their
models); unknown parts are preserved. `RenderPivot` writes pivot output cells
into the modeled rectangle. Interactive rendering and drag/drop pivot-editing
UI remain outside the engine; headless pivot layout/field editing uses
`SetPivotLayout`. See the scope limits.

---

## 17. Scope limits and further reading

The engine is headless and deliberately does not implement UI/grid rendering,
interactive pivot drag/drop UI, or automatic app-level dialogs. Chart
authoring covers column/bar/line/area/pie/doughnut/scatter/radar/heatmap
charts with grouping (column/bar/line/area), legend placement/omission, data
labels, axis titles, per-series colors, optional category/value axis min/max
bounds, scatter style, and doughnut hole size; imported worksheet and
chart-sheet charts in those types (including charts with sidecar style/color
parts) parse into `Chart` models and regenerate, while sidecar visuals are
consumed rather than modeled and unsupported chart types stay verbatim.
Heatmap charts have no native Excel chart type, so their OOXML output is a
clustered-column carrier chart tagged with an extension marker that restores
as a heatmap in the engine. Other documented limits:

- Legacy CSE array formulas imported without dynamic-array metadata keep a
  fixed footprint; dynamic arrays with `cm`/`XLDAPR` metadata round-trip
  dynamically. Re-setting the legacy anchor through `SetFormula` promotes it to
  dynamic-array semantics.
- `CalcAutoExceptTables` defers data-table bodies until `RecalculateTables` or
  an explicit `Calculate`; deferred table work is reported in
  `EngineStats.PendingDirtyCount` and flushed by switching to `CalcAuto`.
- OpenTelemetry span export is not present (zero-dependency guarantee);
  telemetry is exposed via `EngineStats` and `RecalcPatch`.
- `columnar` tables can be stored on the workbook, addressed from formulas
  through structured references/`TABLEJOIN`, and persisted by `.calcbin` and
  the engine's `xl/columnarTables.xml` part; desktop Excel ignores the custom
  part, and mixed-type spreadsheet columns still convert to strings during
  range export.
- Protection enforcement covers per-permission options, per-cell locked/
  unlocked and hidden-formula styles, protected ranges, and password hashes.
  Sheets protected without modeled `SheetProtectionOptions` keep the legacy
  coarse-grained block. Worksheet/table `sortState` metadata is modeled; the
  engine does not reorder cells when loading a sort state.
- Imported style and conditional-format colors resolve RGB, theme+tint, and
  indexed/custom-palette entries; theme color schemes are modeled (`SetTheme`/
  `Theme`), untouched imported theme parts stay verbatim, and changed palettes
  author/update `xl/theme/theme1.xml`; imported style color references are
  preserved through `SetStyleSpec` edits. Unsupported stylesheet extensions
  remain preserved without being modeled.
- External-data functions require a host `ExternalResolver`; no network I/O is
  performed by the engine. `IMAGE`/`SPARKLINE` are captured as render hints and
  rendered by the host.
- Conditional formatting, filter views, protected-range metadata, authored
  cell style specs, and render hints persist in `.calcbin`; `.xlsx` round-trips
  data validations, named-function descriptions, modeled conditional formatting
  (cell/text/expression/color-scale/data-bar/icon-set/time-period rules with dxf
  styles), protected ranges (`name`/`sqref`/password-hash/`securityDescriptor`),
  AutoFilter list/custom/top10/dynamic/color/icon shapes, and filter views,
  render hints, and full protected-range actor metadata through the custom
  `xl/sheetsModels.xml` part, while unknown rule/filter shapes are preserved
  verbatim. Authored cell styles are appended to
  `styles.xml`; imported style records are readable via `StyleSpec`/`StyleSpecAt`
  and editable in place via `SetStyleSpec`.
- Pivot tables support source refresh (including saved joins/tables),
  calculated fields, headless layout/field editing via `SetPivotLayout`,
  rendered output cells via `RenderPivot`, authored charts from rendered pivot
  grids via `CreatePivotChart`, generated layout parts for worksheet-sourced
  pivots and records-backed/join-backed pivots with cached records, and grid
  computation; imported pivot definitions/caches parse into models (including
  worksheet source ranges and cached records) and regenerate on save, while
  malformed or unsupported pivot parts fall back to verbatim preservation.
  Interactive drag/drop pivot UI and chart rendering/editing are outside the
  engine.
- Relationships, joins, and reports persist in `.calcbin` and support undo and
  snapshots; `.xlsx` round-trips them through the custom
  `xl/relationalModels.xml` part (desktop Excel ignores the custom part). Table
  schema constraints also persist in `.calcbin` and round-trip inside `.xlsx`
  table parts through an embedded modeled `<extLst>` extension; outgoing table
  relationships are stored there as well and malformed embedded metadata falls
  back to loading the table without constraints.
- OOXML `<scenarios>` groups cover single-sheet scenarios; cross-sheet scenarios
  round-trip through the custom `xl/scenarioModels.xml` part (desktop Excel
  ignores the custom part).
- `.xlsx` unknown parts and XML elements are preserved verbatim. Preserved raw
  sheet XML relies on its original relationship IDs staying in the preserved
  sheet relationship list; generated sheet relationship IDs avoid those IDs.
  Preserved raw elements that reference relationships consumed by modeled parts
  (comments/VML, threaded comments, chart drawings, table relationships) are
  not rewritten and may become dangling. Modeled imported worksheet charts and
  chart sheets (including scatter charts and charts with sidecar style/color
  parts) regenerate on save (sidecar visuals are dropped), unsupported chart
  types remain verbatim, and charts are not rendered.
- Formula resource caps: `FILTERXML` accepts at most 1 MiB of XML, 16 KiB of
  XPath, 100,000 nodes, and 256 levels; complex strings are capped at 1024
  characters; `HYPGEOM.DIST` cumulative falls back to a direct sum capped at
  1,000,000 terms. Exceeding a cap returns `#VALUE!`/`#NUM!`.
- The CLI/JSON server is single-sheet per evaluation request: input cells/forms
  use plain A1 refs, evaluation bodies are capped at 1 MiB (100,000 cells,
  10,000 formulas, 100,000 results), and `/v1/recalc` bodies at 64 MiB. The
  server supports optional bearer auth, a concurrency cap (default 4), and a
  per-request timeout (default 60s); body decoding/reads are bounded by the
  configured HTTP read limits rather than the calculation timeout.
- AutoFilter covers list filters, comparison conditions
  (`equal`/`notEqual`/range operators), `top10`, `dynamicFilter`, `colorFilter`,
  and `iconFilter` shapes; unknown/malformed filter shapes (`dateGroupItem`,
  `extLst`) are preserved verbatim. External workbook references resolve through a host
  `ExternalRefResolver` or cached external sheet data (`ExternalBookCache`,
  authored into `xl/externalLinks` `sheetDataSet` when present); new workbook
  formulas without either still return `#REF!`, and preserved imported link
  parts stay verbatim. Threaded comments generate legacy comments/VML fallback
  notes from thread roots (imported fallback notes are not duplicated as legacy
  comments, and replies stay threaded-only); VML rendering/interactive note UI
  remains outside the engine.

Reference documents:

- [README](README.md) — capabilities, build/test commands, quick start.
- [Project Documentation](docs/PROJECT_DOCUMENTATION.md) — complete package,
  API, formula-function, opcode, and test reference.
- [Project Specifications](docs/PROJECT_SPECIFICATIONS.md) — functional and
  non-functional requirements, API contract.
- [Architecture and Structure](docs/ARCHITECTURE_AND_STRUCTURE.md) — internal
  design of tiles, interner, scheduler, VM, dirty index, persistence.
- [Implementation Plan](docs/IMPLEMENTATION_PLAN.md) — roadmap, gates, release
  evidence.
- [Test Plan](docs/TEST_PLAN.md) — oracle, golden/corpus fixtures, fuzzing,
  benchmarks.
- [Maintainer workflow](#19-maintainer-workflow-build-test-and-release) — build/test workflow, adding built-ins, oracle/corpus and release checks.

---

## 18. CLI and JSON server

`cmd/calc-engine` is an optional zero-dependency binary for shell scripts and
non-Go services. The Go library remains the primary API.

```bash
go build ./cmd/calc-engine
```

### 18.1 `eval`

```bash
./calc-engine eval '=SUM(1,2,3)'
./calc-engine eval --cells '{"A1":2,"A2":3,"B1":"hello"}' '=SUM(A1:A2)'
./calc-engine eval --formulas '{"B1":"=A1*2","B2":"=B1+1"}' --cells '{"A1":4}'
```

The response is JSON keyed by cell ref; a single formula automatically picks a
free result cell and returns its `result_cell` plus any spill cells:

```json
{
  "results": {
    "A1": {
      "kind": "number",
      "number": 6,
      "display": "6",
      "formula": "=SUM(1,2,3)"
    }
  },
  "result_cell": "A1"
}
```

`--results A1,B1` selects specific cells to return; `--result-cell Z1` pins the
single-formula target; `--date1904` selects the 1904 date system.

### 18.2 `recalc`

```bash
./calc-engine recalc input.xlsx -o output.xlsx
```

Opens the workbook, recalculates all formulas, writes the output when `-o` is
given, and prints the JSON `RecalcPatch` projection (`EncodePatch`) to stdout.

### 18.3 `batch`

```bash
./calc-engine batch < requests.jsonl
```

Reads a stream of JSON objects from stdin (newline-delimited or pretty-printed)
and writes one response per request. Each input object carries an `id` and
exactly one of `eval` (same shape as the HTTP `/v1/evaluate` request) or
`recalc` (base64 `.xlsx` request):

```json
{"id":"a","eval":{"formula":"=SUM(A1:A2)","cells":{"A1":2,"A2":3}}}
{"id":"b","recalc":{"xlsx_base64":"...","write_result":true}}
```

Responses echo `id` and report `ok` plus the `eval`/`recalc` payload or an
`error` string. Malformed JSON terminates the stream with exit code 1 after
writing an error object; invalid individual requests return `ok:false` and
processing continues.

### 18.4 `serve`

```bash
./calc-engine serve --addr 127.0.0.1:8787
```

Optional hardening flags:

| Flag | Default | Purpose |
|---|---|---|
| `--auth-token TOKEN` | empty | Require `Authorization: Bearer TOKEN` on `/v1/*` (constant-time compare; `/healthz` and `/metrics` stay open) |
| `--max-concurrent N` | `4` | Maximum concurrent `/v1/evaluate` + `/v1/recalc` requests; excess requests receive `429` with `Retry-After: 1` (`0` disables the cap) |
| `--timeout DURATION` | `60s` | Per-request calculation timeout via `CalculateContext`; timeouts return `504` and canceled contexts return `408` (`0` disables) |

Endpoints:

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/healthz` | `{"status":"ok","version":"1.20.0"}` (unauthenticated) |
| `GET` | `/metrics` | JSON counters: `requests_total`, `in_flight`, `eval_requests`, `recalc_requests`, `errors_total`, `concurrency_rejections`, `uptime_seconds` (unauthenticated) |
| `POST` | `/v1/evaluate` | Same request/response shape as `eval` |
| `POST` | `/v1/recalc` | `{"xlsx_base64":"...","write_result":true}` → recalc patch and optional base64 `.xlsx` |

Example:

```bash
curl -s http://127.0.0.1:8787/v1/evaluate \
  -H 'content-type: application/json' \
  -d '{"formula":"=SUM(A1:A2)","cells":{"A1":2,"A2":3}}'
```

Request limits: evaluate bodies are capped at 1 MiB with at most 100,000 input
cells, 10,000 formulas, and 100,000 result cells; recalc bodies are capped at
64 MiB. Cell inputs accept JSON numbers, strings, booleans, or `null`; use the
`formulas` map for formula cells. Errors return `{"error":"..."}` with an
appropriate 4xx/5xx status.

---

## 19. Maintainer workflow: build, test, and release

This section is for personal/org maintenance of the engine: local verification,
adding built-ins, refreshing Excel ground truth, corpus checks, and release
discipline.

### 19.1 Requirements

- Go **1.27.5** (pinned in [`go.mod`](go.mod))
- No third-party modules (keep `go.mod`/`go.sum` dependency-free)
- Optional for the Excel oracle: WinApps/FreeRDP with desktop Microsoft Excel
  and `tools/oracle`

### 19.2 Build and test

```bash
gofmt -l .
go vet ./...
go test ./...
go test -race ./...
```

Fuzz targets:

```bash
go test ./formula -fuzz=FuzzFormulaParseEval -fuzztime=30s
go test ./engine -fuzz=FuzzFormulaEngine -fuzztime=5m
go test ./xlsx -fuzz=FuzzStreamWorksheet -fuzztime=30s
go test ./xlsx -fuzz=FuzzOOXMLTextRoundTrip -fuzztime=30s
go test ./xlsx -fuzz=FuzzReadArchive -fuzztime=30s
```

The release gate runs `FuzzFormulaEngine` for one hour; see
[`VERSIONING.md`](VERSIONING.md).

### 19.3 Adding a built-in function

Every new built-in function should satisfy this checklist:

1. **Registry signature & flags:** Register the canonical upper-case English
   name, `MinArgs`, `MaxArgs`, and exact behavior flags (`Lazy`, `RefArg0`,
   `RefArg1`, `ArrayAware`, `AcceptOmitted`, plus `Fn`/`RefFn`/`LazyFn`) in the
   appropriate `formula/builtins*.go` file. Use `register` for scalar
   functions, `registerRef` when argument 0 must stay a reference,
   `registerRefFn` when the function returns a reference (so dynamic
   dependencies are recorded), `registerLazy` for thunked arguments, and
   `registerAcceptOmitted` for `ISOMITTED`/`REDUCE`/`SCAN`. Mark native array
   consumers with `markArrayAware`. If the function inspects mutable workbook
   metadata, time, or randomness, add it to `volatileBuiltins` in
   `formula/compiler.go` and use `volatileEval` when per-cell memoization is
   required.
2. **Coercion & error precedence:** Verify behavior for `TypeEmpty`,
   `TypeBool`, numeric/non-numeric `TypeString`, `TypeError` propagation,
   `TypeArray` (scalar lifting vs. native array handling), `MultiAreaRef`, and
   3D references against Excel's rules.
3. **Resource & cancellation guardrails:** Enforce `MaxArrayCells` on any
   allocated `ArrayMatrix` (`formula/arrays.go`) and poll `vm.checkCancel()`
   inside long loops (every 4,096 elements or iterative solver step).
4. **Spec & golden test coverage:** Document edge cases with **3–5 concrete
   input/output examples** and add corresponding Excel-verified golden/unit
   test cases.

Also update the function list in [`README.md`](README.md),
[`docs/PROJECT_SPECIFICATIONS.md`](docs/PROJECT_SPECIFICATIONS.md), and
[`docs/PROJECT_DOCUMENTATION.md`](docs/PROJECT_DOCUMENTATION.md) when the
registered count changes.

### 19.4 Golden fixtures and the Excel oracle

Golden fixtures live in `formula/testdata/*_golden.json` and are **Excel
ground truth**, not hand-tuned expectations. Each fixture has:

```json
{
  "meta": {
    "source": "desktop-vm",
    "role": "ground truth (Microsoft Excel desktop via Windows VM, ADR-0007)",
    "excelVersion": "16.0 (build 20625)",
    "generated": "2026-12-18",
    "locale": "en-US",
    "dateSystem": "1900"
  },
  "layout": [
    {"coord": "F1", "kind": "number", "number": 1},
    {"coord": "H1", "kind": "text", "text": "alpha"}
  ],
  "cases": [
    { "id": "add-basic", "formula": "=1+2", "kind": "number", "number": 3 }
  ]
}
```

`TestGoldenCorpusSize` enforces at least 500 cases and
`TestEveryBuiltinHasTestCoverage` requires every registered built-in to appear
as a call in a Go test string or golden fixture formula; `TestGoldenFixtures`
evaluates them without Excel. To add a case, prefer writing the formula and
then running the oracle so Excel supplies the expectation:

```bash
./tools/oracle/run.sh
```

`run.sh` calls `go run ./tools/oracle emit`, launches
`tools/oracle/oracle.ps1` in desktop Excel through WinApps/FreeRDP RemoteApp
(using `FREERDP_ASKPASS`), evaluates every fixture case with
`Formula2`/`CalculateFullRebuild`, and runs `go run ./tools/oracle merge` to
write the results back. It requires `RDP_IP`, `RDP_PORT`, `RDP_USER` defaults
(`127.0.0.1`, `3389`, `adib`) and the repo to live under `$HOME` so the
FreeRDP home-drive maps to `\\tsclient\home`.

Do not hand-edit generated metadata fields (`source`, `excelVersion`,
`generated`, `locale`, `dateSystem`); let `merge` stamp them.

### 19.5 `.xlsx` corpora and Excel reopen checks

- `xlsx/testdata/corpus/`: 12 synthetic workbooks covering values, formulas,
  styles, merges, multi-sheet names, rich text/hyperlinks, dates, errors,
  large grids, Unicode, tables, and validation metadata.
- `xlsx/testdata/corpus_real/`: 21 real-world workbooks from Apache POI
  `test-data/spreadsheet` (Apache-2.0) listed in `SOURCES.json`. When adding a
  file, record its source URL and license there. Only add workbooks that Excel
  itself can open (invalid historical samples are excluded).
- `TestCorpusRoundTrip` and `TestRealWorldCorpusRoundTrip` require at least 10
  files per directory and verify two-pass round-trip idempotence (values,
  formulas, styles, sheet metadata, spills/arrays, preserved parts/content
  types/relationships/raw elements). `TestCorpusLibreOfficeReopen` is opt-in
  with `CALC_XLSX_CORPUS_REOPEN=1`.

To verify desktop Excel opens every exported corpus workbook without repair:

```bash
./tools/oracle/reopen.sh
```

This runs `oracle export` to write round-tripped files to
`.oracle-tmp/exported`, opens each in Excel via `tools/oracle/reopen.ps1`, and
runs `oracle reopen-check`. Every exported workbook must report `ok` with the
expected worksheet/chart counts.

### 19.6 Code conventions

- Run `gofmt` on all Go changes; keep `go vet ./...` clean.
- Add Godoc comments to every exported identifier and keep package docs current.
- Prefer edits to existing files and avoid new dependencies or abstractions
  that are not required by the change.
- New behavior should ship with focused unit tests (and, for formula parity,
  Excel-verified golden cases) and preserve `-race` cleanliness.
- Preserve `.xlsx` fidelity: unknown ZIP parts, content types, relationships,
  and raw XML should round-trip verbatim; OOXML child element ordering must
  follow the schema.
- Releases follow [`VERSIONING.md`](VERSIONING.md).

### 19.7 Change and release checklist

- [ ] `gofmt -l .` reports no files
- [ ] `go vet ./...`
- [ ] `go test ./...`
- [ ] `go test -race ./...`
- [ ] New/changed functions satisfy the built-in checklist above
- [ ] Golden fixtures regenerated via the Excel oracle when formula semantics change
- [ ] `.xlsx` changes verified with `TestCorpusRoundTrip`/`TestRealWorldCorpusRoundTrip`
      and, when available, `./tools/oracle/reopen.sh`
- [ ] Public API Godoc, `README.md`, and `docs/PROJECT_DOCUMENTATION.md` updated
      where needed
