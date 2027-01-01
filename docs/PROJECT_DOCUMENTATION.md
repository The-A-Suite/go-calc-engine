# calc-go-engine — Project Documentation

A complete reference for everything currently in the repository: architecture,
packages, public APIs, formula functions, file I/O, formatting, tests, tooling,
governance, and the roadmap.

---

## Table of contents

1. [Project at a glance](#1-project-at-a-glance)
2. [What this project is](#2-what-this-project-is)
3. [Repository layout](#3-repository-layout)
4. [Build, test, and CI](#4-build-test-and-ci)
5. [Quick start](#5-quick-start)
6. [Core data model (`cell`)](#6-core-data-model-cell)
7. [Storage (`storage`, `intern`)](#7-storage-storage-intern)
8. [Formula pipeline (`formula`)](#8-formula-pipeline-formula)
9. [Built-in function catalog](#9-built-in-function-catalog)
10. [Workbook engine (`engine`)](#10-workbook-engine-engine)
11. [XLSX I/O (`xlsx`)](#11-xlsx-io-xlsx)
12. [Number and date formatting (`pkg/format`)](#12-number-and-date-formatting-pkgformat)
13. [Internal helpers](#13-internal-helpers)
14. [Testing and the oracle](#14-testing-and-the-oracle)
15. [Documentation, decisions, and licensing](#15-documentation-decisions-and-licensing)
16. [Versioning and roadmap](#16-versioning-and-roadmap)
17. [Known limitations](#17-known-limitations)
18. [Appendix A — Complete test inventory](#18-appendix-a--complete-test-inventory)
19. [Appendix B — Complete file inventory](#19-appendix-b--complete-file-inventory)

---

## 1. Project at a glance

| Item | Value |
|---|---|
| Module path | `github.com/The-A-Suite/go-calc-engine` |
| Language | Go |
| Go version pinned in `go.mod` | `1.27.5` |
| Third-party dependencies | None (standard library only) |
| Current version | `1.27.14` (`VERSION`) |
| Release stage | v1–v5, UX-0–UX-5, Production Readiness hardening (`1.5.0`), Google Sheets compatibility/sheet models (`1.6.0`), relationships/joins/reporting (`1.7.0`), table workflow/reporting output/OOXML authoring (`1.8.0`), AutoFilter/table extras/content & layout authoring/formula parity (`1.9.0`), formula breadth expansion (`1.10.0`), chart authoring depth (`1.11.0`), pivot export completeness/robustness/CLI (`1.12.0`), 3D/external references (`1.13.0`), CLI/server hardening (`1.14.0`), OOXML modeling depth (`1.15.0`), conditional-formatting breadth/calculation-mode fidelity (`1.16.0`), semantic/structural fidelity (`1.17.0`), table/protection fidelity (`1.18.0`), style/theme fidelity (`1.19.0`), authoring extras (`1.20.0`), imported-style cache (`1.20.1`), CSV/TSV/ODS/XLS codecs + XLSM macro preservation (`1.21.0`), ODS feature fidelity/formula spans/external/structured refs/multi-section number formats (`1.22.0`), ODS icon-set/time-period conditional formats + cell-protection metadata (`1.23.0`), ODS workbook-structure protection via `gce:` extension namespace (`1.24.0`), indexed range-precedent lookups (`1.24.1`), bulk rectangle style authoring (`1.25.0`), column/row default styles (`1.26.0`), sparse delta undo for style and clear edits (`1.26.1`), 16×16 tile storage compaction (`1.27.0`), shared snapshot formula maps with CELL-gated style dirtying (`1.27.1`), sparse `PasteSpecial` undo deltas (`1.27.2`), first-class column formulas with parser-level `CELL!`/`COL!` syntax (`1.27.3`), and date/time arithmetic coercion + compact month-year `DATEVALUE` parsing (`1.27.4`), and blank-cell lookup semantics + blank criteria coercion (`1.27.5`) delivered |
| Production status | Production-ready under the documented scope limits |
| License | PolyForm Internal Use License 1.0.0 (not OSI open source; internal/commercial use allowed, third-party distribution forbidden) |
| Architecture | [`docs/ARCHITECTURE_AND_STRUCTURE.md`](ARCHITECTURE_AND_STRUCTURE.md) |
| Specifications | [`docs/PROJECT_SPECIFICATIONS.md`](PROJECT_SPECIFICATIONS.md) |
| Implementation plan | [`docs/IMPLEMENTATION_PLAN.md`](IMPLEMENTATION_PLAN.md) |
| Test plan | [`docs/TEST_PLAN.md`](TEST_PLAN.md) |
| Public packages | `cell`, `columnar`, `csv`, `engine`, `formula`, `intern`, `ods`, `pkg/format`, `storage`, `xls`, `xlsx` |
| Internal packages | `internal/xdate`, `internal/xnum` |
| Built-in functions | **547** registered functions |
| Go test functions | **577** across **145** `_test.go` files |
| Golden fixture cases | **963** across 16 JSON fixtures, all Excel-authored desktop-VM cases (851 original + 112 promoted `registry_golden.json`); 72 host/environment/Sheets functions covered by hand tests/resolvers |
| CI | GitHub Actions: `gofmt -l`, `go vet`, `go test`, `go test -race` |

---

## 2. What this project is

`calc-go-engine` is a **headless, embeddable, Excel-compatible calculation
engine written in Go**. It parses, compiles, and evaluates spreadsheet formulas,
stores a workbook model with dependency-driven recalculation, renders Excel
number/date formats, and reads/writes a practical subset of `.xlsx`.

The project follows a **two-track model**:

| Track | Repository | Responsibility |
|---|---|---|
| Engine | this repo | Parsing, evaluation, workbook model, formatting, `.xlsx` I/O, recalculation |
| App | future, separate repo | Grid rendering, editing UX, dialogs, clipboard, charts |

Design constraints:

- The engine never depends on UI concerns.
- The public API is serialization-friendly; no internal slab handles or range
  views cross it.
- Excel parity is the target, including documented quirks (1900 phantom leap
  day, `DATEDIF` behavior, non-transitive equality).
- Calculation is deterministic across worker counts and cancellation-safe.

---

## 3. Repository layout

```text
.
├── LICENSE                   # PolyForm Internal Use License 1.0.0
├── README.md                 # Project overview, quickstart, doc links
├── HOW_TO_USE.md             # Tutorial and maintainer workflow
├── VERSION                   # 1.27.3
├── VERSIONING.md             # Semantic-versioning and release policy
├── go.mod                    # Module path and Go version
├── cmd/calc-engine/          # Optional headless CLI and JSON HTTP server
├── cell/                     # Coordinates, values, coercion, date serials
├── columnar/                 # Optional typed nullable column tables/analytics
├── csv/                      # CSV/TSV reader/writer (dialect, encoding, decimals)
├── engine/                   # Workbook, calculation, names, styles, sheet metadata
├── formula/                  # Lexer, parser, AST, compiler, VM, built-ins
├── intern/                   # Concurrent string interner
├── internal/
│   ├── xdate/                # 1900/1904 serial-date conversion
│   └── xnum/                 # Excel 15-significant-digit numeric helpers
├── ods/                      # OpenDocument Spreadsheet reader/writer + OpenFormula/styles/features/passthrough
├── pkg/format/               # Number/date/text formatter
├── storage/                  # Tiles, tile keys, segments, object slabs
├── xls/                      # Legacy BIFF8/OLE2 .xls read-only import
├── xlsx/                     # OOXML reader/writer + synthetic/real-world corpora
├── tools/oracle/             # Excel golden oracle + reopen verification tooling
├── tools/benchsignoff/       # Repeatable multi-trial benchmark sign-off CLI
├── docs/                     # Consolidated specification/architecture/plan/test/docs
└── .github/workflows/ci.yml  # Continuous integration
```

---

## 4. Build, test, and CI

The project is primarily a Go library; `cmd/calc-engine` provides an optional
headless CLI and JSON HTTP server.

```bash
go build ./...
go build ./cmd/calc-engine
go vet ./...
go test ./...
go test -race ./...
gofmt -l .          # should print nothing
```

### 4.1 CLI and JSON server

`cmd/calc-engine` exposes `eval`, `recalc`, `batch`, `serve`, and `version`
commands. `eval` evaluates a formula or cell/formula map in a single-sheet
workbook and returns JSON cell results (kind/number/text/bool/error/display/
formula); `recalc` opens an `.xlsx`, calculates, optionally writes an output
workbook, and prints an `EncodePatch` JSON projection; `batch` reads a stream of
`{"id":...,"eval":{...}}` / `{"recalc":{...}}` JSON objects from stdin and
emits one `{"id":...,"ok":...}` response per request; `serve` exposes
`GET /healthz`, `GET /metrics`, `POST /v1/evaluate`, and `POST /v1/recalc`
(base64 xlsx input/output) with optional `--auth-token` bearer auth, a
`--max-concurrent` cap (default 4, 429 when saturated), and a `--timeout`
(default 60s) enforced through `EvaluateContext`/`CalculateContext`. Limits:
1 MiB / 100,000 cells / 10,000 formulas / 100,000 results for evaluate, 64 MiB
for recalc.

### Continuous integration

[`.github/workflows/ci.yml`](../.github/workflows/ci.yml) runs on every push and
pull request:

1. `gofmt` check
2. `go vet ./...`
3. `go test ./...`
4. `go test -race ./...`

CI uses `go-version-file: go.mod` and does **not** require Excel, LibreOffice,
Windows, or a license.

---

## 5. Quick start

### Workbook calculation

```go
package main

import (
    "fmt"

    "github.com/The-A-Suite/go-calc-engine/cell"
    "github.com/The-A-Suite/go-calc-engine/engine"
)

func main() {
    wb := engine.New() // one sheet: "Sheet1"

    wb.SetValue(cell.MakeCoord(0, 0, 0), cell.NewNumber(2)) // A1
    wb.SetFormula(cell.MakeCoord(0, 1, 0), "=A1*3")        // A2

    patch, err := wb.Calculate()
    if err != nil {
        panic(err)
    }
    fmt.Println(wb.Get(cell.MakeCoord(0, 1, 0)).Num) // 6
    fmt.Println(len(patch.Cells))                    // changed cells
}
```

### Defined names and date system

```go
wb := engine.New()
wb.SetDate1904(true)

wb.SetName(engine.DefinedName{Name: "TaxRate", Sheet: -1, Formula: "0.2"})
wb.SetFormula(cell.MakeCoord(0, 0, 0), "=DATE(2024,1,1)")
wb.SetFormula(cell.MakeCoord(0, 1, 0), "=TaxRate*100")
wb.Calculate()
```

### XLSX open/save

```go
wb, err := xlsx.Open("input.xlsx")
if err != nil {
    panic(err)
}
wb.Calculate()
err = xlsx.Save(wb, "output.xlsx")
```

### One-shot formula evaluation

```go
type emptySource struct{}

func (emptySource) CellAt(cell.Coord) cell.CellValue { return cell.NewEmpty() }

in := intern.New()
v, err := formula.Evaluate("=SUM(1,2,3)", 0, emptySource{}, in)
```

`formula.CellSource` is the minimal interface:

```go
type CellSource interface {
    CellAt(coord cell.Coord) cell.CellValue
}
```

---

## 6. Core data model (`cell`)

### 6.1 Coordinates

`cell.Coord` is a 50-bit pure coordinate packed into a `uint64`:

| Bits | Field |
|---|---|
| 63..50 | reserved (must be zero) |
| 49..34 | sheet id (16 bits) |
| 33..14 | row (20 bits) |
| 13..0 | column (14 bits) |

Constants:

| Constant | Value | Meaning |
|---|---|---|
| `MaxRows` | `1 << 20` = 1,048,576 | Excel row limit |
| `MaxCols` | `1 << 14` = 16,384 | Excel column limit |
| `MaxSheets` | `1 << 16` = 65,536 | Sheet-id space |

Functions and methods:

- `MakeCoord(sheet, row, col) Coord` — panics on out-of-bounds input.
- `ParseA1(s, sheet) (Coord, bool)` — accepts `B7`, `$A$1`; rejects sheet qualifiers.
- `ColumnName(col) string`
- `ColumnIndex(name) (uint32, bool)` — case-insensitive, bijective base-26.
- `Coord.Sheet()`, `Coord.Row()`, `Coord.Col()`, `Coord.IsCanonical()`.

### 6.2 Cell values

`cell.CellValue` is a 16-byte pointer-free struct:

| Field | Purpose |
|---|---|
| `Type ValueType` | Discriminant |
| `Err ErrorCode` | Error code when `Type == TypeError` |
| `Bool bool` | Logical payload |
| `Handle uint32` | Interned string id, or a packed slab handle |
| `Num float64` | Numeric payload, including date serials |

Value types:

| `ValueType` | Meaning | Currently used? |
|---|---|---|
| `TypeEmpty` | Blank cell | Yes |
| `TypeNumber` | IEEE-754 number or date serial | Yes |
| `TypeBool` | Logical | Yes |
| `TypeString` | Interned string | Yes |
| `TypeError` | Spreadsheet error | Yes |
| `TypeArray` | Array value | Yes (dynamic arrays; runtime only, not stored) |
| `TypeReference` | First-class reference | Reserved (runtime only, not stored) |
| `TypeLambda` | Lambda value | Yes (LET/LAMBDA; runtime only, not stored) |
| `TypeEntity` | Rich data entity | Reserved (runtime only, not stored; `TYPE` 128) |
| `TypeOmitted` | Omitted argument in lambda frames | Guarded; forbidden in storage |

Constructors and checks:

- `NewEmpty()`, `NewNumber(f)`, `NewBool(b)`, `NewString(id)`, `NewError(code)`,
  `NewSlabValue(type, handle)`
- `CellValue.IsError()`
- `Validate(v) error`, `AssertValid(v)`, `AssertStoredValid(v)` —
  `AssertStoredValid` rejects runtime-only slab values (`TypeArray`,
  `TypeReference`, `TypeLambda`, `TypeEntity`) and `TypeOmitted` so they cannot
  be stored in tiles or array elements.
- `NewNumber` collapses NaN/Inf to `#NUM!`; `NewError(ErrNone)` panics.
- Invariants enforce one active payload field and canonical empty/zero forms.

### 6.3 Error codes

| Constant | Literal |
|---|---|
| `ErrNone` | `""` (`<none>` as `String()`) |
| `ErrNull` | `#NULL!` |
| `ErrDiv0` | `#DIV/0!` |
| `ErrValue` | `#VALUE!` |
| `ErrRef` | `#REF!` |
| `ErrName` | `#NAME?` |
| `ErrNum` | `#NUM!` |
| `ErrNA` | `#N/A` |
| `ErrGettingData` | `#GETTING_DATA` |
| `ErrSpill` | `#SPILL!` |
| `ErrCalc` | `#CALC!` |
| `ErrBlocked` | `#BLOCKED!` |
| `ErrUnknown` | `#UNKNOWN!` |
| `ErrField` | `#FIELD!` |
| `ErrConnect` | `#CONNECT!` |

Helpers: `ErrorCode.Literal()`, `ErrorCode.String()`, `ErrFromLiteral(s)`.

### 6.4 Coercion and operators

`StringResolver` maps interned string ids back to text:

```go
type StringResolver func(id uint32) string
```

Coercion helpers:

- `ToNumber(v, res) (float64, ErrorCode)`
- `ToString(v, res) (string, ErrorCode)` — numbers use General formatting
- `ToBool(v, res) (bool, ErrorCode)`
- `ConcatStrings(a, b, res) (string, ErrorCode)`

Comparison and arithmetic:

- `Equal(a, b, res)` implements Excel's **non-transitive equality**: Empty equals
  `0`, `""`, and `FALSE`, but those three are mutually unequal.
- `Compare(a, b, res)` orders types as Number < Text < Boolean < Error and
  returns `(cmp, errorValue, hasError)`.
- `Add`, `Sub`, `Mul`, `Div`, `Pow`, `Negate`, `Percent`.
  Division by zero yields `#DIV/0!`; non-finite results become `#NUM!`.

`FormatGeneral(f)` is the General-format helper re-exported from `pkg/format`.

### 6.5 Date serials

`cell.DateSystem` is an alias of `internal/xdate.System`:

| Constant | Epoch | Notes |
|---|---|---|
| `Date1900` | serial 1 = 1900-01-01 | Phantom serial 60 = 1900-02-29; dates from 1900-03-01 shift by +1 |
| `Date1904` | serial 0 = 1904-01-01 | No phantom day; 1904-01-01 is a Friday |

- `Serial1904Offset = 1462` days.
- Max serial: 2,958,465 (1900) / 2,957,003 (1904).
- `DateToSerial`, `DateToSerialSys`, `SerialToDate`, `SerialToDateSys`,
  `MaxSerialFor`.
- Years `0..1899` are interpreted as `1900..3799` by `DATE`.
- Invalid constructors return `#VALUE!`; out-of-range results return `#NUM!`.

---

## 7. Storage (`storage`, `intern`)

### 7.1 Tiles

- Tile geometry: **16 × 16 = 256 cells** (`TileSize = 16`, `TileBits = 4`,
  `CellsPerTile = 256`). Small tiles keep narrow sheets (a handful of
  populated columns) from paying for a wide block per tile; a 1M-row × 6-column
  sheet holds 62,500 tiles ≈ 270 MB instead of 15,625 × 64 KB ≈ 1.02 GB.
- `storage.Tile` fields:
  - `Cells [256]cell.CellValue`
  - `PopulatedMask [16]uint64` (one row-major word per tile-local row; bit =
    local column)
  - `SpillGhostMask [16]uint64`
  - `MutationVersion uint64`
- Methods: `Get(row, col)`, `Set(row, col, v)`, `IsPopulated(row, col)`,
  `IsPopulatedLocal(idx)`, `SetGhost(row, col)`, `ClearGhost(row, col)`,
  `IsGhost(row, col)`.
- `SpillGhostMask` marks active dynamic-array spill ghost cells for write
  protection and footprint cleanup; it is preserved by copy-on-write tile
  clones.
- `TileKey` packs `(sheet, row>>4, col>>4)`; accessors `Sheet()`, `TileRow()`,
  `TileCol()`.
- `LocalIndex(row, col)` maps worksheet coordinates into tile-local slots.
- Large-workbook memory target: opening and recalculating a 1M-row × 6-column
  sheet with a shared `SUM(A:E)` column stays within ~2.5–3 GB peak RSS
  (measured after 16×16 tile compaction: open 1.60 GB RSS / 0.90 GB live heap,
  open + recalc peak 2.08 GB RSS / 1.40 GB live heap, published live heap
  1.11 GB; 60×6 viewport reads ~0.26 ms). Compiled formula programs (~0.38 GB
  at 1M formulas) are the largest remaining consumer.

### 7.2 Generational object slab

`storage.Handle` is a packed reference:

```text
bits 31..8  slot index (24 bits)
bits 7..0   generation (8 bits)
```

- `NullHandle = 0`; slot 0 is reserved.
- `MakeHandle(slot, gen)`, `Handle.Slot()`, `Handle.Gen()`.
- `Slab`: `NewSlab()`, `Alloc(obj)`, `Get(h)`, `Free(h)`, `Live()`.
- `Get`/`Free` panic on invalid or stale generations (engine invariant
  violation).
- Two-tier lifecycle: `TransientSlab` (worker-local bump arena reset per VM
  run with epoch-based stale-handle detection), `DurableSlab`
  (coordinator-owned generational slab supporting `Set`/`TryGet`), and
  `CopyPromoteHandle`/`SlabPromoter` with visited-set placeholder memoization
  for shared and cyclic graphs. `formula.CopyPromoteArrayHandle` deep-copies
  `ArrayMatrix` data slices and lambda closure captures. The VM keeps
  intermediate arrays/lambdas in its transient slab; committed spill arrays
  allocate durable handles pinned by undo/redo `PreSlabPins`/`PostSlabPins`.

### 7.3 String interner

- `intern.New()` reserves id 0 for the empty string and defaults the byte
  ceiling to `intern.MaxInternedBytes` (512 MB).
- `Intern(s) uint32`, `TryIntern(s) (uint32, bool)`, `Get(id) string`,
  `Len() int`, `Bytes() int64`, `EstimatedOverheadBytes() int64`,
  `MemoryBytes() int64`, `MaxBytes() int64`, `SetMaxBytes(limit int64)`,
  `NeedsSweep() bool`.
- `TryIntern` reports `ok = false` when allocating a new string would exceed
  the byte ceiling; existing entries always resolve.
- IDs are stable while the string is live; unknown or swept ids resolve to
  `""`. Swept slots are recycled from a LIFO free list, so later interns reuse
  freed ids rather than growing tombstones.
- Epoch tracking: `SetEpoch(epoch)`, `Epoch()`, `LastSeen(id)`, and
  `SweepEpoch(epoch, live func(id uint32) bool)`. The callback marks entries
  seen in the epoch and keeps them; unmarked entries are removed from the map
  (which is rebuilt compactly), freed into the reuse list, their string payload
  is released, and byte accounting is reduced.
- `Bytes` counts live string payloads; `EstimatedOverheadBytes` estimates
  map/slice/epoch/free-list structural overhead per live slot; `MemoryBytes`
  returns `Bytes() + EstimatedOverheadBytes()`.
- `NeedsSweep` reports when allocated bytes reach 85% of the ceiling.
- Safe for concurrent use.

---

## 8. Formula pipeline (`formula`)

### 8.1 Lexer

- Input is canonical **en-US** formula text; a leading `=` is optional.
- Limit: `MaxFormulaChars = 8,192`.
- Tokens (`TokenKind`):
  `EOF`, `Number`, `String`, `Bool`, `Error`, `Ident`, `Ref`, `LParen`,
  `RParen`, `Comma`, `Colon`, `Plus`, `Minus`, `Star`, `Slash`, `Caret`,
  `Percent`, `Amp`, `Eq`, `Neq`, `Lt`, `Lte`, `Gt`, `Gte`, `At`, `StructRef`,
  `LBrace`, `RBrace`, `Semi`.
- Identifiers are uppercased; `TRUE`/`FALSE` become boolean literals unless
  followed by `(`.
- `@` is lexed as `TokAt` and parsed as the prefix implicit-intersection
  operator.
- In call position, Excel future-function prefixes `_xlfn.`,
  `_xlfn._xlws.`, and `_xlws.` are stripped case-insensitively (e.g.
  `_xlfn.XLOOKUP(...)` resolves to `XLOOKUP`).
- Structured table references are scanned as one `TokStructRef` token
  (`Table1[Amount]`, `Table1[[#Headers],[Amount]]`, `Table1[@Qty]`, and
  unqualified `[@Qty]`). Brackets are balanced, spaces are allowed inside
  column names, and an apostrophe escapes the following character.
- Array constants use `{` ... `}`, comma for columns, and semicolon for rows
  (for example `{1,2;3,4}`); `TokLBrace`, `TokRBrace`, and `TokSemi` are
  lexed as punctuation.
- A1 references are parsed by `cell.ParseA1`; `$` markers are accepted.
- Standard whole-column/whole-row references (`A:C`, `$A:$C`, `1:3`, `$1:$3`)
  are parsed into `RangeNode` with `WholeColumn`/`WholeRow` flags and compile
  to full-dimension rectangles.
- Sheet-qualified references are supported:
  - `Sheet2!A1`
  - `'My Sheet'!A1` (embedded apostrophes are doubled)
  - `Sheet2!A1:B2`
  - `Sheet2!A:B` and `Sheet2!1:3`
- Sheet names resolve through `SheetResolver`; unknown sheets are parse errors.
- Parse failures return `*formula.ParseError` with `Message`, `Source`, `Pos`
  (byte offset in the original source including a leading `=`), `Line`, `Col`
  (rune-based), and `Context` (the offending source line).
- Error literals are matched longest-first (`#GETTING_DATA`, `#DIV/0!`,
  `#NAME?`, `#N/A`, …).
- Constructors: `NewLexer(src, sheet)`, `NewLexerWithSheets(src, sheet, sheets)`;
  iteration via `Lexer.Next()`.

### 8.2 Parser

Pratt parser with the following binding powers (higher binds tighter):

| Binding power | Operators | Level |
|---|---|---|
| 1 | `=`, `<>`, `<`, `<=`, `>`, `>=` | comparison |
| 2 | `&` | concatenation |
| 3 | `+`, `-` | additive |
| 4 | `*`, `/` | multiplicative |
| 5 | `^` | power |
| 6 | postfix `%` | percent |
| 7 | prefix `+`, `-`, `@` | unary |
| 8 | `:` | range |

Rules and limits:

- `MaxNestingDepth = 64` (parse recursion).
- `MaxLambdaRecursion = 5460` bounds non-tail closure call frames (5,460
  recursion levels for a one-parameter LAMBDA, one fewer per additional
  parameter; `#NUM!` beyond); `MaxTailIterations = 1 << 20` bounds trampolined
  tail calls.
- `:` requires two cell references, two matching whole-column labels, or two
  matching whole-row labels; a sheet qualifier on either endpoint applies to
  the whole range, and mismatched axes (such as `A:1`) are parse errors.
- A parenthesized comma list of references, or a top-level comma list in a
  defined-name body (`Sheet1!$A$1:$A$2,Sheet1!$B$1:$B$2`), is a union node;
  trailing commas are parse errors, non-reference operands are errors at
  runtime (`#VALUE!`), and `AREAS` counts the areas.
- Structured references support column names, `[#All]`/`[#Data]`/`[#Headers]`/
  `[#Totals]`/`[#This Row]`, `@` shorthand, and `[Col1]:[Col2]` column ranges.
- Array constants must be rectangular and non-empty; ragged rows and trailing
  semicolons are parse errors.
- A bare identifier becomes a defined-name node (which also resolves to a
  table's data body at runtime); identifier followed by `(` becomes a
  built-in call.
- Sheet-qualified function calls are rejected.
- 3D sheet spans (`Sheet1:Sheet3!A1`, `'Sheet 1:Sheet 3'!A1:B2`,
  `Jan:Dec!A:A`, `Jan:Dec!1:1`) compile to multi-sheet references expanded
  across every sheet in the span; they evaluate inside iteration-based
  functions, defined names, and `VSTACK`/`HSTACK` (vertical/horizontal sheet
  stacking), while scalar/operator/lifted use and reference-only consumers
  reject them with `#VALUE!`. External workbook references
  (`[Book1.xlsx]Sheet1!A1`, quoted paths and sheet names, ranges, and whole
  rows/columns) compile to host-resolved operands.
- Entry points: `Parse(src, sheet)`, `ParseWithSheets(src, sheet, sheets)`.
  Parse and lex errors are `*formula.ParseError` values with labeled source
  positions (see `ParseError` above).

AST nodes:

| Node | Meaning |
|---|---|
| `NumberNode` | Numeric literal |
| `StringNode` | Text literal |
| `BoolNode` | `TRUE`/`FALSE` |
| `ErrorNode` | Error literal |
| `RefNode` | Single cell; tracks whether the sheet was explicit |
| `RangeNode` | Rectangular range; `WholeColumn`/`WholeRow` mark full-axis ranges |
| `UnionNode` | Parenthesized multi-area reference (`(A1:A2,B1:B2)`) |
| `NameNode` | Defined name; `Sheet = -1` means current sheet |
| `StructRefNode` | Structured table reference (table, column(s), item) |
| `ArrayNode` | Rectangular array constant (rows, cols, row-major elements) |
| `UnaryNode` | Prefix `+`/`-` |
| `PercentNode` | Postfix `%` |
| `ImplicitNode` | Prefix `@` implicit intersection |
| `BinaryNode` | Infix operator |
| `CallNode` | Built-in function call, LET/LAMBDA special form, or name in call position |
| `OmittedNode` | Omitted function argument (`F(,x)`) |
| `OptionalParamNode` | Bracketed optional LAMBDA parameter (`[y]`) |
| `SpillNode` | Postfix `#` spill reference operator (`A1#`) |
| `InvokeNode` | Postfix closure invocation (`LAMBDA(...)(x)`) |

### 8.3 Compiler and bytecode

`Compile(node) (*Program, error)` validates built-in arity and lowers the AST.
`CompileWithNames(node, callable)` additionally permits calls to names for
which `callable(name)` reports true (lambda-valued defined names). The engine
compiles formulas with a deferred-name callback that permits any callable name,
lowering calls to `OpLoadName` plus `OpCallClosure` so names resolve at
calculation time (`#NAME?` if still undefined) and can be defined or redefined
later without re-setting formulas.

`Program`:

| Field | Contents |
|---|---|
| `Code []Instruction` | Bytecode |
| `Consts []Const` | Literal pool |
| `Refs []cell.Coord` | Single-cell references |
| `Ranges []RangeRect` | Rectangle pool |
| `Thunks []ArgThunk` | Lazy argument code ranges |
| `Names []NameRef` | Defined-name operands |
| `StructRefs []StructRef` | Structured-reference operands |
| `Locals []string` | LET binding names (`OpBindLocal`) |
| `Lambdas []LambdaDef` | Compiled `LAMBDA` parameter/body definitions |

`Instruction` has `Op`, `A`, `B`, `C` (`uint32` fields).

Opcode set:

`OpPushConst`, `OpLoadCell`, `OpLoadRange`, `OpAdd`, `OpSub`, `OpMul`, `OpDiv`,
`OpPow`, `OpConcat`, `OpEq`, `OpNeq`, `OpLt`, `OpLte`, `OpGt`, `OpGte`,
`OpNegate`, `OpPercent`, `OpJump`, `OpCall`, `OpCallLazy`, `OpCallRef`,
`OpLoadName`, `OpLoadStructRef`, `OpMakeArray`, `OpIntersect`,
`OpPushOmitted`, `OpEnterScope`, `OpLeaveScope`, `OpBindLocal`,
`OpMakeLambda`, `OpCallClosure`, `OpSpillRef`, `OpMakeUnion`, `OpHalt`.

Reference-returning functions (`OFFSET`, `INDIRECT`) use `OpCallRef`; lazy
functions use thunk ranges plus `OpCallLazy`. `LET` enters a lexical scope and
binds values sequentially; `LAMBDA` emits a closure definition; closure calls
use `OpCallClosure` (with a tail-position flag in `B` for trampolining).
`OpSpillRef` implements `A1#` through the optional `SpillResolver` source
interface.

### 8.4 Virtual machine

`Value` is a runtime operand:

```go
type Value struct {
    Val   cell.CellValue
    Ref   *RangeRect   // non-nil for a reference operand (first area for unions)
    Areas []RangeRect  // non-empty for a union reference
}
```

VM interfaces:

- `CellSource`: `CellAt(cell.Coord) cell.CellValue`
- `SheetResolver`: `SheetID(name string) (uint16, bool)`
- `NameResolver`: `ResolveName(sheet uint16, name string) (NameBinding, bool)`
- `NameBinding{Key string, Prog *Program}`
- `TableResolver`: `ResolveTable(name string) (TableBinding, bool)` and
  `TableAt(sheet uint16, row, col uint32) (TableBinding, bool)`
- `TableBinding{Key, Sheet, R1, C1, R2, C2, HeaderRows, TotalsRows, Columns}`
- `StructRef{Table, Column, Column2, Item}` (`StructData`, `StructAll`,
  `StructHeaders`, `StructTotals`, `StructThisRow`)
- Optional `RangeVersionSource`: `RangeVersion(sheet, r1, c1, r2, c2 uint32) uint64`
  — enables cross-run per-`(RangeRect, version)` exact-match lookup hash
  caching; sources without it cache within a single `Run` (cleared at each `Run`
  start). Both the engine live source and `Snapshot` implement it.
- Optional `AggregateFormulaResolver`: `AggregateFormula(coord) AggregateSet` —
  reports `SUBTOTAL` (`AggregateSubtotal`) and `AGGREGATE`
  (`AggregateAggregate`) calls anywhere in a cell's compiled formula (including
  `LAMBDA` bodies), letting nested-cell filtering avoid `MetaResolver` formula
  text. Implemented by the engine live source, data-table evaluator, and
  `Snapshot`; otherwise the VM scans `MetaResolver` formula text.
- Optional `RowVisibilityResolver` (`RowHidden(sheet, row) bool`) and
  `ColumnVisibilityResolver` (`ColHidden(sheet, col) bool`) — expose hidden
  rows/columns for `SUBTOTAL`/`AGGREGATE` filtering. The VM checks explicit
  `SetRowVisibility`/`SetColumnVisibility` resolvers first, then the cell
  source, then the installed `MetaResolver`.
- Optional `MetaResolver`: `SheetCount() int`,
  `FormulaText(coord) (string, bool)`,
  `ColumnWidth(sheet, col) (float64, bool)`, and `CellFormat(coord) string`
  — powers `SHEET`/`SHEETS`/`FORMULATEXT`/`ISFORMULA`/`CELL`. Both the engine
  live source and `Snapshot` implement it.
- Optional `CellInfoResolver`: `CellInfo(coord) CellInfo` (horizontal align,
  locked, negative-color, parentheses) — powers `CELL("prefix")`,
  `"protect"`, `"color"`, and `"parentheses"`; both engine live source and
  `Snapshot` implement it from modeled/imported styles and number formats.
- Optional `WorkbookInfoResolver`: `FileName() string` and
  `SheetName(sheet uint16) string` — powers `CELL("filename")` as
  `path\[workbook]Sheet`; implemented by the engine live source and `Snapshot`.
- Optional `SpillResolver`: `SpillRange(coord) (RangeRect, bool)` — powers the
  `#` spill reference operator; implemented by the engine live source and
  `Snapshot` (covering active spills and CSE array footprints).
- Optional `RangeScanner`: `ScanRange(sheet, r1, c1, r2, c2, visit)` — scans a
  rectangle directly over tile storage in row-major order (including empty
  cells) instead of per-cell map lookups.
- Optional `RangeStatsSource`: `RangeStats(sheet, r1, c1, r2, c2) RangeStats` —
  numeric aggregation fast path (`Sum`, `Count`, `Min`, `Max`, first error) used
  by single-range `SUM`/`COUNT`/`AVERAGE`/`MIN`/`MAX`. Both the engine live
  source and `Snapshot` implement `RangeScanner` and `RangeStatsSource`.
- `ArrayMatrix{Rows, Cols, Data}` — intermediate row-major array whose
  `CellValue` elements are pointer-free; `MaxArrayCells = 1 << 22` bounds a
  matrix allocation. Array and lambda handles are local to one `VM.RunRaw`.
- `LambdaParam{Name, Optional}` / `LambdaDef{Params, Body}` — compiled
  parameter and body templates for `LAMBDA`.

VM methods:

- `NewVM(in, src)`
- `Run(program) (cell.CellValue, error)` — executes and scalarizes the result
- `RunRaw(program) (Value, error)` — preserves top-level reference/array/lambda
  handles for the engine's spill commit
- `Resolve(value) cell.CellValue` — scalarizes references/arrays; rejects bare
  lambdas with `#VALUE!` and nested arrays with `#CALC!`
- `ArrayMatrixOf(cv) *ArrayMatrix`
- `SetContext(context.Context)` — cooperative cancellation: the bytecode loop
  polls every 1,024 instructions, tail-call loops every 64 iterations, and
  array/combinator loops every 64–256 elements; cancellation unwinds with the
  context error.
- `EnableLocalInterning()` / `ResetLocalStrings()` / `LocalStrings()` — worker
  VMs allocate new string handles in a private table (high-bit tagged);
  `CanonicalizeString` lets the coordinator intern results into the shared
  interner in deterministic coordinate order.
- `EvalThunk(thunk) (Value, error)`
- `SetClock(func() time.Time)`
- `SetInputLocale(format.InputLocale)` — localized numeric parsing,
  `NUMBERVALUE` defaults, and locale-aware `UPPER`/`LOWER` casing
- `SetDateSystem(cell.DateSystem)`
- `SetCurrentCell(cell.Coord)`
- `SetNames(NameResolver)`
- `SetTables(TableResolver)`
- `SetMeta(MetaResolver)`
- `SetRowVisibility(RowVisibilityResolver)` /
  `SetColumnVisibility(ColumnVisibilityResolver)` — install hidden row/column
  resolvers for `SUBTOTAL`/`AGGREGATE` filtering (nil falls back to the cell
  source and metadata resolver)
- `SetRandomSeed(seed, epoch uint64)` — configure deterministic RNG streams
- `SetWaveNow(time.Time)` — pin `TODAY`/`NOW` across subsequent `Run` calls
- `SetLookupCacheSize(n int)` — set the exact-match lookup-index LRU capacity
  (non-positive restores `DefaultLookupCacheSize`, 256), evicting
  least-recently-used entries immediately; `LookupCacheHits()` and
  `ResetLookupCacheHits()` expose and clear the hit counter.
- `DynamicDeps() []RangeRect` — references resolved by the most recent `Run`
- `DateSystem() cell.DateSystem`

Evaluation behavior:

- References are first-class operands; scalar contexts dereference the
  top-left cell.
- Errors propagate through operators and calls.
- Lazy built-ins evaluate only the needed branches/thunks.
- Defined names are compiled to `OpLoadName`; at runtime they are resolved
  local-sheet-first, then workbook scope.
- Name cycles return `#NAME?`; exceeding `MaxNestingDepth` returns `#NUM!`.
- Nested name programs preserve the current-cell context.
- `@` implicit intersection (`OpIntersect`) picks the cell from a reference
  that shares the current row (single-row range) or current column (single-
  column range), or the current row/column cell for a 2-D range; a scalar
  passes through unchanged and miss/hit outside the range yields `#VALUE!`.
- Structured references (`OpLoadStructRef`) resolve against `TableResolver`:
  unknown tables yield `#NAME?`, unknown columns or missing header/totals/data
  sections yield `#REF!`, and this-row/implicit refs outside the table's data
  rows yield `#VALUE!` (or `#NAME?` when no table contains the cell). Bare
  identifiers fall back from defined names to a table's data body.
  `ResolveStructRef` and `ResolveTableData` expose the same resolution for
  dependency-graph construction.
- `ShiftFormula(formula, baseSheet, sheets, dRow, dCol)` translates relative
  A1 references by a row/column offset, preserving `$` anchors, sheet
  qualifiers, structured references, and string literals; out-of-bounds
  targets become `#REF!`.
- `ToR1C1(formula, sheets, anchor)` converts A1 cell references into R1C1
  notation relative to the anchor cell: absolute `$` components become
  `R<n>`/`C<n>`, relative components become `R[<offset>]`/`C[<offset>]`, and
  zero offsets collapse to bare `R`/`C` (so the anchor cell is `RC`).
  `FromR1C1(formula, anchor)` resolves R1C1 references back to A1, preserving
  absolute markers; out-of-bounds targets become `#REF!`. Both preserve the
  leading `=`, strings, quoted sheet names, structured references, function
  names, and operators. Whole-column/whole-row A1 ranges translate to and from
  R1C1 shorthand (`A:A` ↔ `C[-1]`, `1:3` ↔ `R1:R3`, and single-axis endpoints
  such as `C1`/`R1`).
- Array lifting and broadcasting: array constants (`OpMakeArray`) and
  multi-cell references materialize to `ArrayMatrix` in array contexts.
  Operators and non-array-aware scalar built-ins broadcast element-wise to the
  union shape; `1xN`/`Mx1` vectors broadcast across their opposing axis and
  out-of-range positions become `#N/A`. Errors stay isolated per element.
  Allocations over `MaxArrayCells` or worksheet bounds yield `#NUM!`.
- `IF`/`IFERROR`/`IFNA` broadcast conditions/fallbacks element-wise, while
  `IFS`/`SWITCH` reject array conditions/tests with `#VALUE!`. `AND`/`OR`/`XOR`
  and aggregate/statistical functions iterate array elements as range-like
  values. `SUMPRODUCT` requires identical dimensions; `MMULT` requires
  `array1.Columns == array2.Rows`; `TRANSPOSE` swaps dimensions and converts
  empty range cells to `0`.
- Standalone `Run`/`Evaluate` scalarizes top-level array results to their
  top-left element; the engine uses `RunRaw` so array results spill through the
  engine's dynamic-array lifecycle. Explicit `@` on an array yields `#VALUE!`.
- `LET` evaluates bindings sequentially in fresh lexical scopes (duplicate
  names shadow earlier ones). `LAMBDA` captures visible bindings by value at
  creation, supports bracketed optional parameters (`[y]` binds `TypeOmitted`),
  partial application/currying, and self-recursive LET bindings.
- Non-tail closure calls execute on heap-backed `execFrame` call frames and are
  bounded by `MaxLambdaRecursion = 5460` (5,460 recursion levels for a
  one-parameter LAMBDA, one fewer per additional parameter; `#NUM!` beyond).
  Closure calls nested inside operators, arrays, or other function arguments
  are not tail calls. Tail-position closure calls (including tail branches of
  `IF`/`IFS`/`SWITCH`/`CHOOSE`/`IFERROR`/`IFNA` and final `LET` expressions)
  are trampolined in place and bounded by `MaxTailIterations = 1 << 20`.
- `MAP`/`BYROW`/`BYCOL` invoke closures per element/row/column; `REDUCE`/`SCAN`
  iterate row-major with omitted-initial-value seeding; `MAKEARRAY` passes
  1-based indices. Multi-cell arrays returned by `BYROW`/`BYCOL` closures yield
  `#CALC!`; nested arrays/lambdas at commit are rejected (`#CALC!`/`#VALUE!`).
- `OpSpillRef` resolves a single-cell anchor through `SpillResolver`; a valid
  spill or CSE footprint yields the covering reference, a multi-cell reference
  is accepted when it exactly names that footprint, an array value passes
  through unchanged (`SEQUENCE(3)#`, `LET(x, SEQUENCE(3), SUM(x#))`), a
  `#SPILL!` anchor propagates `#SPILL!`, and a non-array scalar yields `#REF!`.
- Closure bodies participate in dependency discovery: `Program.Lambdas` bodies
  are scanned recursively for precedents and spill-footprint dependents, so
  `LET`/`LAMBDA` formulas reading external cells order correctly.
- Range scans use `RangeScanner` when available; single-range numeric
  aggregates use `RangeStatsSource` (falling back to `eachCell`/`collectNumbers`
  for custom sources).
- RNG streams are seeded lazily on the first `RAND`/`RANDBETWEEN`/`RANDARRAY`
  call per top-level evaluation (optionally mixing one OS-entropy salt per
  recalculation wave when `SetRandomEntropy(true)` is enabled), and the volatile
  memo is cleared per cell.
- Reference-returning calls (`OFFSET`, `INDIRECT`) append their resolved
  rectangles to `VM.DynamicDeps` for the engine's dependency convergence.
  `SetWaveNow` pins `TODAY`/`NOW` across `Run` calls; without it, each `Run`
  captures one local wave timestamp, so repeated calls within a formula agree.
- Exact-match `MATCH`, `VLOOKUP`, `HLOOKUP`, `XLOOKUP`, and `XMATCH` lazily
  build a value-only hash index cached per `(RangeRect, RangeVersion)` when the
  cell source implements `RangeVersionSource`, and within a single `Run` for
  unversioned sources (the cache is cleared at each `Run` start so host
  mutations are never stale). Wildcard patterns, empty-equality edge cases, and
  MATCH's error-propagation path fall back to linear scans so observable
  semantics stay identical. Each VM keeps a least-recently-used cache of
  `DefaultLookupCacheSize` (256) entries by default; `SetLookupCacheSize`
  configures the capacity and evicts least-recently-used entries instead of
  clearing the whole cache.
- `RAND`/`RANDBETWEEN` use a per-`Run` ChaCha8 stream seeded from
  `(seed, epoch, anchor cell)` (plus a per-wave OS-entropy salt when
  `SetRandomEntropy(true)` is enabled); volatile call results are memoized per
  call site and evaluated-argument hash for the duration of one top-level cell
  evaluation, so repeated passes within a wave are stable. `RANDBETWEEN`
  rounds bottom up and top down and returns `#NUM!` when the interval is empty.
- `Evaluate(formula, sheet, src, in)` is a one-shot parse/compile/run helper.
- Localized formula I/O is an explicit translation layer; the canonical AST
  stays en-US. `TranslateLocalized(src, loc)` converts localized syntax
  (decimal commas, `;` argument separators, localized array separators,
  function/boolean aliases) to canonical en-US text; `ParseLocalized(src,
  sheet, sheets, loc)` parses the translated text; `ToLocalized(src, sheet,
  sheets, loc)` renders canonical formula text back into localized input
  syntax. Strings, quoted sheet names, structured references, and the leading
  `=` are preserved. Built-in input locales cover en-US/de-DE/fr-FR plus
  es-ES/it-IT/pt-BR/nl-NL aliases, separators, and localized error literals
  (`#WERT!`, `#VALEUR!`, `#¡VALOR!`, `#DEEL/0!`, …). `NUMBERVALUE` derives
  omitted decimal/group separators from `InputLocale`, `VALUE` recognizes the
  locale currency symbol in addition to `$€£¥`, and `VALUE`/`DATEVALUE`/
  `TIMEVALUE` parse localized date/time text using `InputLocale`
  (`DateOrder`, `DateSep`, `TimeSep`, `Locale` month/weekday/AM-PM names).
  `UPPER`/`LOWER`/`PROPER` apply Turkish/Azerbaijani dotted/dotless I rules,
  full Unicode uppercase expansions (`ß`→`SS`, ligatures), Greek final sigma
  and locale accent stripping, and full lowercase mapping beyond Go's Unicode
  simple rune mapping.

---

## 9. Built-in function catalog

The registry lives in `formula/builtins.go`.

`Builtin` fields:

| Field | Meaning |
|---|---|
| `Name` | Canonical name |
| `MinArgs`, `MaxArgs` | Arity (`-1` = variadic) |
| `Lazy` | Thunk-based evaluation |
| `RefArg0` | Keep argument 0 as a reference |
| `RefArg1` | Keep argument 1 as a reference (`CELL`) |
| `ArrayAware` | Consume arrays/references natively instead of scalar-lifting |
| `AcceptOmitted` | Preserve `TypeOmitted` args (ISOMITTED/REDUCE/SCAN) |
| `Fn` | Eager implementation |
| `RefFn` | Reference-returning implementation |
| `LazyFn` | Lazy implementation |

Registration helpers: `register`, `registerRef`, `registerRefFn`,
`registerLazy`, `registerAcceptOmitted`; lookup through
`LookupBuiltin(name)`. `LET` and `LAMBDA` are compiler special forms rather
than registry entries.

**Total registered functions: 547.**

### 9.1 Aggregates (20)

`ABS`(1–1), `AVERAGE`(1–*), `COUNT`(1–*), `COUNTA`(1–*), `COUNTBLANK`(1–1),
`COUNTIF`(2–2), `COUNTIFS`(2–*), `SUMIF`(2–3), `SUMIFS`(3–*),
`AVERAGEIF`(2–3), `AVERAGEIFS`(3–*), `MAX`(1–*), `MIN`(1–*), `MINIFS`(3–*),
`MAXIFS`(3–*), `SUM`(1–*), `PRODUCT`(0–*), `SUMPRODUCT`(1–*),
`SUBTOTAL`(2–*), `AGGREGATE`(3–*).

Notes: `SUBTOTAL` supports function numbers 1–11 and 101–111; the 100-series
ignores hidden rows/columns and cells whose formulas contain nested `SUBTOTAL`
calls are skipped. `AGGREGATE` supports reference functions 1–13, array
functions 14–19 with required `k`, and options 0–7 including nested
`SUBTOTAL`/`AGGREGATE` skipping (compiled `Program.Aggregates` flags via
`AggregateFormulaResolver`, with `MetaResolver` formula-text scanning as
fallback), hidden row/column ignoring (options 1/3/5/7 through
`RowVisibilityResolver`/`ColumnVisibilityResolver` or explicit VM setters),
and error ignoring. `SUMPRODUCT` requires equal dimensions and
treats text/blanks as 0 and logicals as 1/0. `COUNTBLANK` counts empty cells
and empty-string cells in ranges and arrays. `MINIFS`/`MAXIFS` require matching
criteria/value shapes and return `0` when nothing matches.
Array criteria arguments array-lift for `COUNTIF`, `SUMIF`, `AVERAGEIF`,
`COUNTIFS`, `SUMIFS`, `AVERAGEIFS`, `MINIFS`, and `MAXIFS`: passing an array or
multi-cell reference in any criteria position returns an array of results
broadcast to the criteria union shape (mismatched axes pad with `#N/A`).

### 9.2 Statistics (32)

`MEDIAN`(1–*), `AVEDEV`(1–*), `DEVSQ`(1–*), `MODE.SNGL`(1–*), `MODE.MULT`(1–*), `STDEV.S`(1–*),
`STDEV.P`(1–*), `VAR.S`(1–*), `VAR.P`(1–*), `LARGE`(2–2), `SMALL`(2–2),
`RANK.EQ`(2–3), `RANK.AVG`(2–3), `PERCENTILE.INC`(2–2),
`QUARTILE.INC`(2–2), `PERCENTILE.EXC`(2–2), `QUARTILE.EXC`(2–2),
`CORREL`(2–2), `COVARIANCE.P`(2–2), `COVARIANCE.S`(2–2), `SLOPE`(2–2),
`INTERCEPT`(2–2), `RSQ`(2–2), `FORECAST.LINEAR`(3–3),
`NORM.DIST`(4–4), `NORM.INV`(3–3), `NORM.S.DIST`(2–2), `NORM.S.INV`(1–1),
`T.DIST`(3–3), `T.INV`(2–2), `CHISQ.DIST`(3–3), `F.DIST`(4–4).

Notes: `MODE.MULT` returns a vertical array of tied modes (`#N/A` when no value
repeats). `RANK.AVG` averages tied ranks. `PERCENTILE.EXC`/`QUARTILE.EXC`
exclude 0 and 1 endpoints and return `#NUM!` outside the valid position range.
Paired regression functions align ranges by position, propagate errors, ignore
pairs with non-numeric entries, require equal lengths (`#N/A` otherwise), and
return `#DIV/0!` when variance is zero or too few data points exist.
`NORM.DIST`/`NORM.S.DIST` use `erfc` for the CDF and an Acklam approximation
refined with Halley steps for `NORM.INV`/`NORM.S.INV`; `T.DIST`/`T.INV`,
`CHISQ.DIST`, and `F.DIST` use regularized incomplete beta/gamma functions
(Lentz continued fractions) with integer-truncated degrees of freedom and
`#NUM!` validation.

### 9.3 Text (25)

`LEN`(1–1), `LEFT`(1–2), `RIGHT`(1–2), `MID`(3–3), `FIND`(2–3),
`SEARCH`(2–3), `SUBSTITUTE`(3–4), `PROPER`(1–1), `REPT`(2–2), `EXACT`(2–2),
`CHAR`(1–1), `CODE`(1–1), `TRIM`(1–1), `UPPER`(1–1), `LOWER`(1–1),
`CONCAT`(1–*), `CONCATENATE`(1–*), `REPLACE`(4–4), `TEXT`(2–2),
`TEXTJOIN`(3–*), `VALUE`(1–1), `NUMBERVALUE`(1–3), `CLEAN`(1–1),
`UNICHAR`(1–1), `UNICODE`(1–1).

Notes: text functions count UTF-16 code units. `SEARCH`/criteria matching
support `*`, `?`, and `~` wildcards. `TEXT` uses `pkg/format`. `NUMBERVALUE`
accepts custom decimal/grouping separators (omitted separators default from
the active `InputLocale`) and trailing `%` signs. `CLEAN`
strips ASCII control characters 0–31; `UNICHAR`/`UNICODE` convert Unicode code
points (rejecting surrogate code points).

### 9.4 Logical and information (28)

`AND`(1–*), `OR`(1–*), `XOR`(1–*), `NOT`(1–1), `TRUE`(0–0), `FALSE`(0–0),
`ISBLANK`(1–1), `ISNUMBER`(1–1), `ISTEXT`(1–1), `ISNONTEXT`(1–1),
`ISFORMULA`(1–1), `ISLOGICAL`(1–1), `ISERROR`(1–1), `ISERR`(1–1),
`ISNA`(1–1), `ISREF`(1–1), `ISEVEN`(1–1), `ISODD`(1–1), `T`(1–1), `N`(1–1),
`NA`(0–0), `TYPE`(1–1), `ERROR.TYPE`(1–1), `FORMULATEXT`(1–1),
`SHEET`(0–1), `SHEETS`(0–1), `CELL`(1–2), `INFO`(1–1).

Notes: `TYPE` returns 1 number, 2 text, 4 logical, 16 error, 64 for arrays and
multi-cell/union/3D references, and 128 for compound data (LAMBDA values and
rich-value entities); single-cell references report the cell value's type.
`ERROR.TYPE` maps `#NULL!`=1 through `#N/A`=7 and
`#GETTING_DATA`=8. `T` returns text unchanged, propagates errors, and yields
`""` for non-text values. `FORMULATEXT` returns the source formula with a
leading `=` (`#N/A` when the cell has no formula); `ISFORMULA` reports whether
a reference contains a formula. `SHEET()` returns the current sheet number,
`SHEET(sheet/ref/text)` resolves a sheet name or reference (`#N/A` if unknown),
and `SHEETS()` returns the workbook sheet count (`SHEETS(ref)` returns 1).
`CELL` supports `address`, `col`, `row`, `contents`, `type`, `prefix`,
`protect`, `color`, `parentheses`, `width`, `format`, and `filename`; `prefix`
returns alignment symbols for text labels (`'`, `"`, `^`, `\` or empty),
`protect` reports locked state, `color`/`parentheses` report negative-color and
positive/all parentheses formats via `CellInfoResolver`, `width` uses custom
column widths (default 8.43 rounded), `format` maps number formats to Excel's
summary code (`G`, `F*`, `C*`, `P*`, `S*`, `,0`/`,2`, dates/times `D1`–`D9`,
with `-`/`()` suffixes), and `filename` returns `path\[workbook]Sheet` through
`WorkbookInfoResolver` (or the sheet name alone when no path is set).
Unsupported info types return `#VALUE!`. `ISREF` reports whether its argument is a reference (including
`OFFSET`/`INDIRECT` results and union references). `INFO` supports
`directory`, `numfile`, `origin`, `osversion`, `recalc`, `release`, `system`,
`memavail`, `memused`, and `totmem`; `numfile` uses the workbook sheet count
when available.

### 9.5 Math (44)

`ROUND`(2–2), `ROUNDUP`(2–2), `ROUNDDOWN`(2–2), `TRUNC`(1–2), `INT`(1–1),
`MOD`(2–2), `POWER`(2–2), `SQRT`(1–1), `SIGN`(1–1), `EXP`(1–1), `LN`(1–1),
`LOG`(1–2), `LOG10`(1–1), `CEILING`(2–2), `CEILING.MATH`(1–3),
`FLOOR`(2–2), `FLOOR.MATH`(1–3), `MROUND`(2–2), `QUOTIENT`(2–2),
`EVEN`(1–1), `ODD`(1–1), `PI`(0–0), `RADIANS`(1–1), `DEGREES`(1–1),
`SIN`(1–1), `COS`(1–1), `TAN`(1–1), `ASIN`(1–1), `ACOS`(1–1),
`ATAN`(1–1), `ATAN2`(2–2), `SINH`(1–1), `COSH`(1–1), `TANH`(1–1),
`GCD`(1–*), `LCM`(1–*), `FACT`(1–1), `FACTDOUBLE`(1–1), `COMBIN`(2–2),
`PERMUT`(2–2), `MMULT`(2–2), `MUNIT`(1–1), `RAND`(0–0),
`RANDBETWEEN`(2–2).

Notes: rounding uses Excel's 15-significant-digit snapping and half-away-from-
zero behavior. `GCD`/`LCM` truncate operands and reject negatives or overflow.
`MMULT` requires matching inner dimensions and numeric matrices (blanks become
0, logicals 1/0, text yields `#VALUE!`). `MUNIT` returns an identity array,
bounded by `MaxArrayCells`. `RAND` returns uniform `[0,1)` and `RANDBETWEEN`
returns inclusive integers after rounding bottom up and top down; both draw
from the VM's deterministic `(seed, epoch, anchor)` stream and are stable
within a recalculation wave.

### 9.6 Date and time (25)

`DATE`(3–3), `YEAR`(1–1), `MONTH`(1–1), `DAY`(1–1), `WEEKDAY`(1–2),
`WEEKNUM`(1–2), `ISOWEEKNUM`(1–1), `EDATE`(2–2), `EOMONTH`(2–2),
`DAYS`(2–2), `DAYS360`(2–3), `NETWORKDAYS`(2–3),
`NETWORKDAYS.INTL`(2–4), `WORKDAY`(2–3), `WORKDAY.INTL`(2–4),
`DATEVALUE`(1–1), `TIMEVALUE`(1–1), `YEARFRAC`(2–3), `TIME`(3–3),
`HOUR`(1–1), `MINUTE`(1–1), `SECOND`(1–1), `TODAY`(0–0), `NOW`(0–0),
`DATEDIF`(3–3).

Notes:

- All honor the workbook date system (1900/1904).
- `TODAY`/`NOW` use an injectable clock (`Workbook.SetClock`, `VM.SetClock`),
  frozen to one timestamp per `Calculate` wave (or per standalone `VM.Run`).
- `WEEKDAY` supports return types 1, 2, 3, and 11–17, including the 1900 quirk.
- `WEEKNUM` supports return types 1, 2, 11–17, and ISO 21; `ISOWEEKNUM` is
  ISO 8601.
- `EDATE`/`EOMONTH` clamp to month end.
- `DATEDIF` supports `Y`, `M`, `D`, `MD`, `YM`, `YD` and preserves Excel's
  historical negative-`MD` behavior.
- `DAYS360` supports US/NASD and European methods; `YEARFRAC` supports bases
  0–4 (basis 1 averages the lengths of every calendar year spanned, start
  year through end year inclusive).
- `NETWORKDAYS.INTL`/`WORKDAY.INTL` accept weekend codes 1–7 and 11–17 or a
  seven-character `0`/`1` weekend string (Monday-first) plus holidays.
- `DATEVALUE`/`TIMEVALUE` parse ISO or en-US date/time text via the same
  parser as `VALUE`.

### 9.7 Lookup (8)

`LOOKUP`(2–3), `MATCH`(2–3), `VLOOKUP`(3–4), `HLOOKUP`(3–4), `XLOOKUP`(3–6), `XMATCH`(2–4),
`INDEX`(2–4), `GETPIVOTDATA`(2–*).

`LOOKUP` supports vector (`lookup_vector`/`result_vector`) and array forms with
approximate ascending matching. `INDEX` accepts an optional 4th `area_num`
argument to select an area from a union reference, and accepts a `0` index on a
single-row or single-column reference (returning the same row/column element)
while 2-D whole-row/column results still yield `#VALUE!` pending spills.

`XLOOKUP`/`XMATCH` support exact match, next-smaller/larger, wildcard matching,
reverse search, and (for `XLOOKUP`) a custom not-found value. Search mode `-1`
scans last-to-first; all other search modes currently scan first-to-last as a
linear search.

`GETPIVOTDATA(data_field, pivot_table_or_anchor, [field, item, ...])` resolves a
pivot data field (matched by value-field name or source field) against a
pivot table model identified either by any anchor cell inside the
pivot table rectangle or by table name text. Optional field/item pairs filter
cached/refreshed records: field names match case-insensitively, `(All)`/`(Multiple Items)`
items are ignored, blank items match empty cells, and numeric items match
numbers numerically. Results are aggregated with the data field's configured
aggregation (default `sum`; also `count`, `countNums`, `average`, `min`, `max`,
`product`, `var`, `varp`, `stddev`, `stddevp`). An odd number of filter
arguments returns `#VALUE!`; unknown tables/fields, unmatched filters, or a VM
without a pivot resolver return `#REF!`. `GETPIVOTDATA` evaluates model records
(including calculated fields and filter totals not present as rendered cells)
rather than reading rendered worksheet cells; rendered cells are derived output
from `RenderPivot`/`CreatePivotChart`.

Notes:

- Exact-match searches (`MATCH` type 0, `VLOOKUP`/`HLOOKUP` `range_lookup=FALSE`,
  and `XLOOKUP`/`XMATCH` exact modes) use a lazily built, value-only hash index
  cached by `(RangeRect, RangeVersion)` when the source implements
  `RangeVersionSource`, or within a single `Run` otherwise (cleared at `Run`
  start). Keys fold Unicode simple-case cycles, so cached text equality matches
  `strings.EqualFold`.
- Index lookups fall back to linear scans for wildcard patterns, lookups that
  interact with empty-cell non-transitive equality, and `MATCH` ranges that
  contain errors (which must propagate if encountered before a match).
- The engine's calculation source and `Snapshot` combine tile
  `MutationVersion`s for the rectangle, invalidating cached indices whenever a
  key cell changes. Each VM's cache is a least-recently-used map retaining
  `DefaultLookupCacheSize` (256) entries by default; `SetLookupCacheSize(n)`
  adjusts the capacity (non-positive restores the default) and evicts
  least-recently-used entries.
- Multi-area union references are rejected with `#VALUE!` by `MATCH`,
  `VLOOKUP`, `HLOOKUP`, `LOOKUP`, `XLOOKUP`, and `XMATCH`.

### 9.8 Reference (11)

`ROWS`(1–1), `COLUMNS`(1–1), `ROW`(0–1), `COLUMN`(0–1), `OFFSET`(3–5),
`INDIRECT`(1–2), `ADDRESS`(2–5), `TRANSPOSE`(1–1), `AREAS`(1–1),
`SINGLE`(1–1), `HYPERLINK`(1–2).

Notes:

- Zero-argument `ROW()`/`COLUMN()` use the VM's current cell.
- `ROW`/`COLUMN` keep a bare reference in argument 0.
- `ROWS`/`COLUMNS` report array dimensions for array constants/values.
- `OFFSET` returns a reference; negative height/width grow up/left.
- `INDIRECT` parses A1 or R1C1 text, optionally sheet-qualified, including
  whole-column/whole-row references (`"A:A"`, `"1:3"`, `"C1:C3"` in R1C1).
- `ADDRESS` supports all four `abs_num` styles and optional sheet text.
- `TRANSPOSE` returns a transposed array; empty range cells become `0`.
- `AREAS` returns the number of areas in a reference (1 for ordinary or
  whole-column/row references, N for a union such as `(A1:A2,B1:B2)` or a
  top-level comma list in a defined-name body), and `#VALUE!` for
  non-references. Iteration-based functions (`SUM`, `COUNT`, etc.) walk each
  union area in order, including overlaps. Cross-sheet union areas evaluate
  across sheets, and 3D span operands expand to one area per sheet.
- Multi-area union references are rejected with `#VALUE!` by single-area
  reference consumers (`ROWS`, `COLUMNS`, `ROW`, `COLUMN`, `OFFSET`, `SINGLE`,
  `CELL`, `MATCH`, `VLOOKUP`, `HLOOKUP`, `LOOKUP`, `XLOOKUP`, `XMATCH`), as do
  direct 3D spans; direct arithmetic/comparison/string/scalar-call use of a 3D
  span returns `#VALUE!` rather than choosing a sheet.
- `VSTACK` stacks each sheet of a 3D reference vertically and `HSTACK` places
  each sheet side by side; both accept a mix of 3D spans and arrays.
- `SINGLE` passes scalars and single-cell references through and applies
  implicit intersection to ranges.
- `HYPERLINK` returns the friendly name when provided, else the link location,
  propagating errors from either argument.

### 9.9 Financial (18)

`PMT`(3–5), `FV`(3–5), `PV`(3–5), `NPER`(3–5), `RATE`(3–6), `NPV`(2–*),
`IRR`(1–2), `IPMT`(4–6), `PPMT`(4–6), `SLN`(3–3), `SYD`(4–4),
`DB`(4–5), `DDB`(4–5),
`EFFECT`(2–2), `NOMINAL`(2–2), `MIRR`(3–3), `XNPV`(3–3), `XIRR`(2–3).

Notes:

- Supports end-of-period and beginning-of-period payments (`type` 0/1).
- `RATE`/`IRR`/`XIRR` use Newton iteration with a bracketed-bisection fallback
  and return `#NUM!` when no root exists.
- `PMT` with `nper = 0` returns `#NUM!`.
- `IPMT(..., type=1)` reports zero interest for period 1.
- `XNPV`/`XIRR` require dates not earlier than the first date; `MIRR` requires
  both positive and negative cash flows.

### 9.10 Lazy (thunk-based) functions (6)

`IF`(2–3), `IFS`(2–*), `IFERROR`(2–2), `IFNA`(2–2), `CHOOSE`(2–*),
`SWITCH`(3–*).

These evaluate only the selected branch/argument. `IF`, `IFERROR`, and `IFNA`
broadcast element-wise over arrays; `IFS` and `SWITCH` reject array
conditions/tests with `#VALUE!`.

### 9.11 Dynamic arrays, shaping & lambdas (29)

Sequence/generator: `SEQUENCE`(1–4), `RANDARRAY`(0–5).

Shaping: `FILTER`(2–3), `SORT`(1–4), `SORTBY`(2–*), `UNIQUE`(1–3),
`HSTACK`(1–*), `VSTACK`(1–*), `TOCOL`(1–3), `TOROW`(1–3),
`WRAPCOLS`(2–3), `WRAPROWS`(2–3), `TAKE`(2–3), `DROP`(2–3),
`EXPAND`(2–4), `CHOOSECOLS`(2–*), `CHOOSEROWS`(2–*).

Text shaping: `TEXTSPLIT`(2–6), `TEXTBEFORE`(2–6), `TEXTAFTER`(2–6),
`VALUETOTEXT`(1–2), `ARRAYTOTEXT`(1–2).

Higher-order helpers: `ISOMITTED`(1–1), `MAP`(2–*), `REDUCE`(3–3),
`SCAN`(3–3), `BYROW`(2–2), `BYCOL`(2–2), `MAKEARRAY`(3–3).

Compiler special forms (not registry entries): `LET`, `LAMBDA` (with currying,
optional bracketed parameters, capture-by-value closures, defined-name/LET
recursion, heap-backed non-tail recursion up to `MaxLambdaRecursion`, and
tail-call trampolining).

Notes:

- `SEQUENCE`/`RANDARRAY`/`MAKEARRAY`/`EXPAND` enforce worksheet bounds and
  `MaxArrayCells`; zero dimensions produce `#CALC!`, negatives `#VALUE!`, and
  oversize requests `#NUM!`. `RANDARRAY` uses the VM's deterministic stream.
- `FILTER` requires a one-dimensional `include` vector matching rows or columns
  and returns `if_empty` (or `#CALC!` with none) when nothing matches.
- `SORT`/`SORTBY` order values Number < Text < Boolean < Error with stable
  ordering and errors grouped last; `UNIQUE` deduplicates all value types
  (case-insensitively for text) and returns `#CALC!` on all-empty input or an
  empty `exactly_once` result.
- `TOCOL`/`TOROW` support ignore codes 0–3; `WRAPCOLS`/`WRAPROWS` pad with the
  supplied pad value (default `#N/A`); `TAKE`/`DROP` accept negative counts from
  the end; `CHOOSECOLS`/`CHOOSEROWS` accept negative indexes; `EXPAND` never
  shrinks.
- `TEXTSPLIT` accepts string or array delimiters, `ignore_empty`, `match_mode`
  0/1, and `pad_with`; `TEXTBEFORE`/`TEXTAFTER` support positive/negative
  instance numbers, case-insensitive matching, `match_end`, and
  `if_not_found` (default `#N/A`); `VALUETOTEXT`/`ARRAYTOTEXT` support concise
  (0) and strict (1) formats.
- `REDUCE`/`SCAN` accept an omitted initial value (`REDUCE(, array, lambda)`),
  seeding from `array[0]`; `MAP` broadcasts its input arrays to the union shape
  with `#N/A` padding; `BYROW`/`BYCOL` pass 1-D slices and reject multi-cell
  results with `#CALC!`.

### 9.12 Google Sheets compatibility (30)

Regex (Go RE2): `REGEXMATCH`(2–2), `REGEXEXTRACT`(2–3), `REGEXREPLACE`(3–3).

Array shaping: `ARRAYFORMULA`(1–1), `ARRAY_CONSTRAIN`(3–3), `FLATTEN`(1–*),
`SPLIT`(2–4), `JOIN`(2–*), `SORTN`(1–4).

Counting/statistics: `COUNTUNIQUE`(1–*), `COUNTUNIQUEIFS`(1–*),
`AVERAGE.WEIGHTED`(2–3).

Conversions/predicates: `TO_TEXT`(1–1), `TO_PURE_NUMBER`(1–1),
`TO_PERCENT`(1–1), `TO_DOLLARS`(1–1), `TO_DATE`(1–1), `ISEMAIL`(1–1),
`ISURL`(1–1).

Query: `QUERY`(2–3) — practical Google Visualization Query Language subset
(`SELECT`, `WHERE`, `GROUP BY`, `PIVOT`, `ORDER BY`, `LIMIT`, `OFFSET`,
`LABEL`, `FORMAT`; column letters/`ColN`/header names; comparisons, logical
operators, `CONTAINS`/`STARTS WITH`/`ENDS WITH`/`MATCHES`/`IS NULL`;
aggregates `SUM`/`COUNT`/`AVG`/`MIN`/`MAX`; scalar text/math/date functions).
The result always includes a header row; empty output is `#N/A`; invalid
queries are `#VALUE!`.

External data: `IMPORTDATA`(1–2), `IMPORTHTML`(2–3), `IMPORTXML`(1–2),
`IMPORTFEED`(1–3), `IMPORTRANGE`(2–3), `GOOGLEFINANCE`(1–4),
`GOOGLETRANSLATE`(2–3), `DETECTLANGUAGE`(1–1). These delegate to a host
`ExternalResolver` (`formula.ExternalResolver`, installed with
`Workbook.SetExternalResolver`); without a resolver, or when the resolver
returns an error, they yield `#CONNECT!`. They are volatile and refresh each
calculation wave; `InvalidateExternalData` marks the workbook dirty explicitly.

External workbook references: `[Book1.xlsx]Sheet1!A1`,
`'[Book1.xlsx]My Sheet'!B2`, `'C:\dir\[Book1.xlsx]Data'!A1`, ranges
(`[Book1.xlsx]Sheet1!A1:B2`), and whole-column/whole-row forms compile to
host-resolved operands through `formula.ExternalRefResolver`
(`ResolveExternalRef(book, sheet, r1, c1, r2, c2) (ExternalResult, error)`,
installed with `formula.VM.SetExternalRefResolver` /
`Workbook.SetExternalRefResolver`). A resolver installed through
`SetExternalResolver` is also used automatically when it implements the
interface. When no resolver is installed, references fall back to cached
external sheet data set with `Workbook.SetExternalBookCache` (see
`ExternalBookCache`/`ExternalSheetCache`/`ExternalCell`), which is also
imported from `.xlsx` `xl/externalLinks` `sheetDataSet` parts. Missing
resolvers/caches, cache lookup misses for books or sheets, and resolver errors
evaluate to `#REF!` (a cached sheet yields empty cells for uncached
coordinates). External references make the program volatile and stay verbatim
through structural rewrites and shifts. `.xlsx` export scans formula-bearing
model text and authors `xl/externalLinks/externalLinkN.xml` parts (with
`externalBook`/`sheetNames` and `externalLinkPath` relationships), extending
`sheetNames` with cache sheets and emitting `<sheetDataSet>`/`<sheetData>`/
`<row>`/`<cell>` cached values for numbers, strings, booleans, and errors when
an `ExternalBookCache` exists, plus workbook `<externalReferences>` entries and
relationships, and content-type overrides; existing external-link parts are
preserved and merged without duplicating a workbook.

Render hints: `IMAGE`(1–5), `SPARKLINE`(1–2). They return ordinary values and
also emit `formula.RenderHint` metadata captured by calculation waves. Network
I/O, translation/finance services, and actual image/sparkline rendering remain
host resolver/renderer responsibilities by design.

### 9.13 Relational helpers (2)

`RELATED`(3–3) — relationship lookup: `RELATED(relationship, key, column)`
resolves `key` against the relationship's target table and returns `column`
(missing/blank key `#N/A`; unknown relationship/column `#REF!`).

`TABLEJOIN`(1–*) — `TABLEJOIN(join_name, [include_header], [column, ...])`
spills a joined table with a header row by default. Unknown joins/columns return
`#REF!`. Both are volatile so source-table edits refresh dependent formulas.

### 9.14 Database, modern aggregation, conversion, and financial parity (29)

Database functions: `DSUM`, `DAVERAGE`, `DCOUNT`, `DCOUNTA`, `DGET`, `DMAX`,
`DMIN`, `DPRODUCT`, `DSTDEV`, `DSTDEVP`, `DVAR`, `DVARP` (criteria range headers
select database columns; criteria rows are OR-combined and columns AND-combined;
`DGET` returns `#VALUE!` for no match and `#NUM!` for multiple matches).

Modern aggregation/helpers: `PERCENTOF(data_subset, data_all)` sums numeric
values and returns the subset share (`#DIV/0!` when total is zero);
`REGEXTEST(text, pattern, [case_sensitivity])`; `GROUPBY(row_fields, values,
function, [field_headers])` and `PIVOTBY(row_fields, col_fields, values,
function, [field_headers])` accept a `LAMBDA` aggregate and spill grouped
matrices (sorted group keys; PIVOTBY joins multi-field labels with `" | "`).

Conversion/text: `ROMAN(number, [form])`, `ARABIC(text)`, `BASE(number, radix,
[min_length])`, `DECIMAL(text, radix)`, `FIXED(number, [decimals],
[no_commas])`, `DOLLAR(number, [decimals])`.

Financial: `DOLLARDE(fractional_dollar, fraction)`, `DOLLARFR(decimal_dollar,
fraction)`, `DISC`, `PRICEDISC`, `YIELDDISC`, `INTRATE`, and `RECEIVED`
(day-count basis 0–4 via `YEARFRAC` semantics).

### 9.15 Formula breadth expansion (227)

Engineering: `BITAND`/`BITOR`/`BITXOR`/`BITLSHIFT`/`BITRSHIFT`; signed base
conversions `BIN2DEC`/`BIN2HEX`/`BIN2OCT`/`DEC2BIN`/`DEC2HEX`/`DEC2OCT`/
`HEX2BIN`/`HEX2DEC`/`HEX2OCT`/`OCT2BIN`/`OCT2DEC`/`OCT2HEX`; `COMPLEX` and
the `IM*` family (`IMABS`, `IMAGINARY`, `IMREAL`, `IMARGUMENT`, `IMCONJUGATE`,
`IMDIV`, `IMPRODUCT`, `IMSUM`, `IMSUB`, `IMEXP`, `IMLN`, `IMLOG10`, `IMLOG2`,
`IMPOWER`, `IMSQRT`, `IMCOS`, `IMSIN`, `IMTAN`); `BESSELI`/`BESSELJ`/`BESSELK`/
`BESSELY`; `ERF`/`ERF.PRECISE`/`ERFC`/`ERFC.PRECISE`; `DELTA`/`GESTEP`;
`CONVERT` (mass, distance, time, pressure, force, energy, power, magnetism,
temperature, volume, area, speed, information, and SI prefixes).

Statistics: `BETA.DIST`/`BETA.INV`; `BINOM.DIST`/`BINOM.DIST.RANGE`/
`BINOM.INV`; `CHISQ.DIST.RT`/`CHISQ.INV`/`CHISQ.INV.RT`/`CHISQ.TEST`;
`CONFIDENCE.NORM`/`CONFIDENCE.T`; `EXPON.DIST`; `F.DIST.RT`/`F.INV`/
`F.INV.RT`/`F.TEST`; `GAMMA`/`GAMMALN`/`GAMMALN.PRECISE`/`GAMMA.DIST`/
`GAMMA.INV`; `HYPGEOM.DIST`; `LOGNORM.DIST`/`LOGNORM.INV`; `NEGBINOM.DIST`;
`POISSON.DIST`; `T.DIST.RT`/`T.DIST.2T`/`T.INV.2T`/`T.TEST`; `WEIBULL.DIST`;
`Z.TEST`; `FISHER`/`FISHERINV`; `FORECAST.ETS`/`.CONFINT`/`.SEASONALITY`/
`.STAT`; descriptive `GEOMEAN`/`HARMEAN`/`TRIMMEAN`/`SKEW`/`SKEW.P`/`KURT`/
`STANDARDIZE`/`PERCENTRANK.INC`/`PERCENTRANK.EXC`/`FREQUENCY`/`STEYX`;
regression `LINEST`/`LOGEST`/`TREND`/`GROWTH` (multi-predictor least squares
plus statistics); pre-2010 aliases (`STDEV`/`STDEVP`/`VAR`/`VARP`/`MODE`/
`RANK`/`PERCENTILE`/`QUARTILE`/`PERCENTRANK`/`COVAR`/`FORECAST`/`NORMDIST`/
`NORMINV`/`NORMSDIST`/`NORMSINV`/`TDIST`/`TINV`/`FDIST`/`FINV`/`CHIDIST`/
`CHIINV`/`BINOMDIST`/`CRITBINOM`/`POISSON`/`EXPONDIST`/`WEIBULL`/
`LOGNORMDIST`/`LOGINV`/`GAMMADIST`/`GAMMAINV`/`HYPGEOMDIST`/`NEGBINOMDIST`/
`BETADIST`/`BETAINV`/`CONFIDENCE`) and A-variants (`STDEVA`/`STDEVPA`/`VARA`/
`VARPA`).

Math/trig/matrix: `SUMSQ`, `SUMX2MY2`, `SUMX2PY2`, `SUMXMY2`, `SERIESSUM`,
`SQRTPI`, `MULTINOMIAL`, `COMBINA`, `PERMUTATIONA`; `ASINH`/`ACOSH`/`ATANH`,
`ACOT`/`ACOTH`, `ASEC`/`ASECH`, `COT`/`COTH`, `SEC`/`SECH`, `CSC`/`CSCH`;
`ISO.CEILING`, `CEILING.PRECISE`, `FLOOR.PRECISE`; `MDETERM`, `MINVERSE`.

Financial: `PRICE`, `YIELD`, `PRICEMAT`, `YIELDMAT`, `DURATION`, `MDURATION`,
`ACCRINT`, `ACCRINTM`, `AMORDEGRC`, `AMORLINC`, coupon schedule functions
`COUPDAYS`/`COUPDAYBS`/`COUPDAYSNC`/`COUPNCD`/`COUPNUM`/`COUPPCD`, odd-period
`ODDFPRICE`/`ODDFYIELD`/`ODDLPRICE`/`ODDLYIELD`, `TBILLEQ`/`TBILLPRICE`/
`TBILLYIELD`, `CUMIPMT`/`CUMPRINC`/`ISPMT`, `PDURATION`/`RRI`/`FVSCHEDULE`,
and `STOCKHISTORY`.

Text/web/modern data: `WEBSERVICE`, `FILTERXML`, `ENCODEURL`, `BAHTTEXT`,
`PHONETIC`, `ASC`/`DBCS`/`JIS`, `LEFTB`/`RIGHTB`/`MIDB`/`LENB`/`REPLACEB`/
`FINDB`/`SEARCHB`, `EPOCHTODATE`, `ANCHORARRAY`, `TRIMRANGE`, `FIELDVALUE`,
`PY`, `RTD`, `CALL`/`REGISTER`/`REGISTER.ID`, `CUBEKPIMEMBER`/`CUBEMEMBER`/
`CUBEMEMBERPROPERTY`/`CUBERANKEDMEMBER`/`CUBESET`/`CUBESETCOUNT`/`CUBEVALUE`,
`EUROCONVERT`, complex `IMCOSH`/`IMSINH`/`IMTANH`/`IMCOT`/`IMSEC`/`IMCSC`/
`IMSECH`/`IMCSCH`, `PROB`/`PEARSON`, `VDB`, and `HYPOT`.

Boundary notes: ETS forecasts use deterministic Holt/Holt-Winters smoothing
rather than Excel's own AAA parameter optimization, validate
`data_completion`/`aggregation` arguments, and filter the seasonal seed cycle;
odd-period bond functions use day-count DCF pricing with Excel date-order
validation and example parity; `FILTERXML` supports an expanded XML/XPath
subset (element/attribute paths, `//`, comparisons, positional/`last()`,
`and`/`or`/`not`, `contains`/`starts-with`/`ends-with`, `text()`/`node()`,
`string`/`normalize-space`); `PHONETIC` uses an optional host
`formula.PhoneticResolver` (`Workbook.SetPhoneticResolver`) or returns its
input; byte variants implement DBCS byte semantics for ja/zh/ko input locales
and match non-DBCS behavior otherwise; `CALL`/`REGISTER*` route through the
installed `ExternalResolver` and return `#VALUE!` without one;
`WEBSERVICE`/`STOCKHISTORY`/`PY`/`CUBE*`/`RTD` route through the host
`ExternalResolver` (or return `#CONNECT!`/`#BLOCKED!`).

### 9.16 Not implemented (deferred)

- `#` on a multi-cell reference yields `#REF!` unless the reference exactly
  matches an existing spill/CSE footprint; array-valued expressions pass
  through (`SEQUENCE(3)#`).
- Array/LAMBDA values are runtime operands only: spills store scalar elements,
  scalar/array/CSE results reject LAMBDA or nested arrays (`#VALUE!`/`#CALC!`),
  and stored-cell validation rejects runtime slab values. `TYPE` reports `64`
  for multi-cell/union/3D references and arrays and `128` for compound
  LAMBDA/entity values.

---

## 10. Workbook engine (`engine`)

### 10.1 Types

| Type | Purpose |
|---|---|
| `Sheet{ID, Name, Visibility}` | Sheet identity and visibility state |
| `DefinedName{Name, Sheet, Formula, Opaque}` | Workbook/sheet-scoped name (`Sheet = -1` global); `Opaque` preserves unsupported bodies |
| `NameVariant{Name, Sheet, Formula}` | Per-sheet body override for a workbook-scoped name shifted by structural edits |
| `Table{Name, Sheet, R1, C1, R2, C2, HeaderRows, TotalsRows, Columns, PrimaryKey, RequiredColumns, ColumnTypes}` | Named table (ListObject) definition plus optional schema constraints (`text`/`number`/`bool`/`date`) |
| `TableRow`, `TableIssue` | Row values for table editing/validation and a validation issue location |
| `CellStyleSpec`, `CellBorders`, `BorderLine`, `ColorRef` | Cell style (number format, font name/bold/italic/underline/strike/vertical-align/size/color, fill patterns and foreground/background colors, borders including diagonal, alignment/wrap/rotation/indent/shrink-to-fit, `Unlocked`/`Hidden` protection, optional preserved theme/indexed references); authored specs append to `.xlsx` styles while `SetStyleSpec` edits existing imported records in place |
| `NamedCellStyle`, `CellStyleLink`, `StyleApplyFlags` | Imported `cellStyles` name/base-xf metadata and cell-xf `apply*` inheritance flags |
| `Theme` | Workbook theme color scheme (`Name`, 12-slot `Colors` in SpreadsheetML order) used to resolve imported theme/tint colors |
| `SortState`, `SortCondition` | Worksheet (`Table: ""`) or table OOXML `sortState` range, case-sensitivity flag, and sort-key conditions |
| `TableStyle` | Table style metadata (`tableStyleInfo`: name and banding flags) |
| `AutoFilter`, `AutoFilterColumn` | Saved auto-filter criteria (value lists or comparison conditions) for a range or table |
| `Comment`, `ThreadedComment`, `Hyperlink`, `RichTextRun` | Legacy cell note, modern threaded-comment root/reply (`ID`, `ParentID`, `Author`, `PersonID`, `Text`, `Created`, `Resolved`), cell hyperlink (external target/internal location, tooltip/display), and structured rich-text run |
| `Chart`, `ChartSeries` | Column/bar/line/area/pie/doughnut chart with categories, title, series ranges (and literal series names via `NameLiteral`), grouping, legend placement, data labels, axis titles, and doughnut hole size |
| `PageSetup`, `PageMargins` | Page orientation, paper/scale/fit, print options, headers/footers, print area/titles, and margins |
| `MergeRange{R1, C1, R2, C2}` | Inclusive merged rectangle |
| `PivotTable` | Pivot table model (name, sheet, rect, fields, data fields, cached records, optional source, calculated fields) |
| `PivotLayout` | Editable pivot row/column/data-field placement for `SetPivotLayout` |
| `PivotSource` | Sheet rectangle used by `RefreshPivot` to rebuild fields/records |
| `PivotCalculatedField` | Derived pivot field formula evaluated per source record |
| `PivotDataField` | Value field exposed by `GETPIVOTDATA` (`Name`, source `Field`, `Aggregation`) |
| `PivotRecord` | One cached pivot source row keyed by field name |
| `SheetProtectionOptions` | Per-permission sheet protection prohibitions (OOXML `sheetProtection` attributes) |
| `PasswordHash` | Legacy 16-bit and modern algorithm/salt/spin protection password hash |
| `SheetMeta` | Merges, column widths, row heights, freeze panes, protection |
| `Patch{Cells}` | Sorted recalculation changes |
| `PatchCell{Coord, Old, New}` | One changed cell |
| `Snapshot` | Immutable copy-on-write workbook view |
| `Workbook` | Mutable workbook state |

`Snapshot` exported fields: `Tiles`, `Formulas`, `OpaqueFormulas`, `RichText`,
`CellStyles`, `SheetMeta`, `Sheets`, `Names`, `NamedFunctions`,
`DataValidations`, `ConditionalFormats`, `ProtectedRanges`, `FilterViews`,
`AutoFilters`, `SortStates`, `Comments`, `ThreadedComments`, `Hyperlinks`, `Charts`, `RenderHints`,
`ExternalResolver`, `Relationships`, `Joins`, `Reports`,
`Tables`, `Pivots`, `Date1904`, `StylesXML`, `StyleFormats`, `StyleSpecs`, `Theme`,
`Spills`, `SpillBlockers`, `ArrayRefs`, `ColumnSegments`, `DataTables`,
`Scenarios`, `Iterative`, `IterateCount`, `IterateDelta`,
`PrecisionAsDisplayed`, `CalcMode`, `ReferenceStyle`, `AggregateFormulas`,
`ColumnarTables`, `StructureProtected`, `StructureHash`, `LockWindows`,
`LockRevision`, `FilePath`, `Extras`, `In`.

`ErrSpillProtected` is returned when a write targets an active spill ghost
cell.

### 10.2 Workbook API

Construction:

- `New()` — workbook with `Sheet1`.
- `NewBlank()` — no sheets (importers add them).

Sheets:

- `AddSheet(name) (uint16, error)` — trimmed, non-empty, case-insensitively
  unique, bounded by `MaxSheets`.
- `Sheets() []Sheet`

Cells:

- `SetValue(coord, value) error` — validates stored invariants; clears any
  formula, rejects active spill ghost cells with `ErrSpillProtected`, and
  clears the spill footprint when targeting a spill anchor.
- `SetFormula(coord, text) error` — stores canonical en-US formula text,
  parses and compiles eagerly (syntax and built-in arity errors surface at edit
  time; calls to not-yet-defined function names are deferred to runtime
  `OpLoadName`/`OpCallClosure` resolution, yielding `#NAME?` until a matching
  defined name or named function exists), clears the value until recalculation,
  rejects ghost writes, and clears the formula's previous spill footprint.
- `SetLocalizedFormula(coord, text) error` — translates `text` from the
  workbook's current `InputLocale` to canonical en-US, then stores the
  formula like `SetFormula`.
- `SetR1C1Formula(coord, text) error` — converts R1C1 formula `text` relative
  to `coord` and stores the canonical A1 result like `SetFormula` (validates
  merges, spill ghosts, and validation rules; validation failures roll back).
  R1C1 is an input surface only; formulas remain stored canonically in A1.
- `SetArrayFormula(coord, text, rows, cols) error` — stores a legacy CSE array
  formula with a fixed footprint anchored at `coord`; it never spills. When
  `text` is an Excel data-table marker `=TABLE(rowInput,colInput)` (or
  `=TABLE(,colInput)` / `=TABLE(rowInput,)`), it instead installs a 1D/2D
  data table over `coord`'s footprint (see below). Re-setting the anchor via
  `SetFormula` later removes the fixed footprint and opts into dynamic-array
  semantics.
- `SetOpaqueFormula(coord, text, cached) error` — stores a formula the engine
  cannot compile together with its cached value. Opaque formulas are ignored by
  recalculation, reported by `FormulaText`/`FORMULATEXT`/`ISFORMULA`, moved and
  best-effort rewritten by structural edits/copy/move, and round-trip through
  `.xlsx` and `.calcbin`.
- `SetCellRichText(coord, raw []byte) error` / `CellRichText(coord) []byte` —
  attach/read raw OOXML rich-text run XML (`<r><rPr>…`) for a string cell.
  Overwriting the cell clears it; it is copied/moved, undone/redone, and
  round-tripped through `.xlsx` and `.calcbin`.
- `Clear(coord) error` — equivalent to storing `NewEmpty`.
- `Get(coord) cell.CellValue`
- `FormulaText(coord) (string, bool)`
- `R1C1FormulaText(coord) (string, bool)` — displays a formula cell's canonical
  A1 formula converted to R1C1 relative to `coord`; value/empty cells return
  `false`.

Calculation and snapshots:

- `Calculate() (Patch, error)` — recalculates with a background context.
- `CalculateContext(ctx context.Context) (Patch, error)` — recalculates with
  cooperative cancellation; cancellation or an internal error rolls the live
  workbook state back to the pre-wave values and leaves the published snapshot
  untouched.
- `PublishSnapshot() *Snapshot`
- `SetIterative(enabled bool, maxIterations int, maxChange float64)` and
  `Iterative() (enabled, maxIterations, maxChange)` — iterative circular
  reference mode (defaults: 100 iterations, 0.001 delta).
- `SetMaxCalcPasses(limit int)` / `MaxCalcPasses() int` — per-wave dynamic
  convergence pass budget; zero restores the automatic
  `max(8, 2*len(formulaCells)+4)` budget. Negative values clamp to zero;
  changes are undoable and persist in `.calcbin`. An exhausted budget leaves
  the evaluated formulas pending for a later wave.
- `SetCalcMode(mode CalcMode)` / `CalcMode() CalcMode` — `CalcManual`
  (default: edits mark dirty, explicit `Calculate` runs the dirty closure),
  `CalcAuto` (edit commits, `Get`/`PublishSnapshot`, and batch close trigger
  waves), and `CalcAutoExceptTables` (auto; data-table bodies are deferred
  until `RecalculateTables` or an explicit `Calculate`, and deferred table work
  counts in `EngineStats.PendingDirtyCount`; switching to `CalcAuto` flushes
  it, while switching to `CalcManual` keeps it pending until an explicit
  calculation). Mode changes are exposed on `Snapshot.CalcMode`, participate in
  undo/redo, and persist in `.calcbin` and `.xlsx` `calcPr`
  (`manual`/`auto`/`autoNoTable`).
- `SetReferenceStyle(style ReferenceStyle)` / `ReferenceStyle() ReferenceStyle`
  — persisted A1 (`ReferenceStyleA1`, default) or R1C1 (`ReferenceStyleR1C1`)
  presentation/input preference. Invalid values normalize to A1; changes are
  undoable, appear on `Snapshot.ReferenceStyle`, and persist in `.calcbin` and
  `.xlsx` `calcPr refMode="R1C1"` (omitted for A1). Stored formulas remain
  canonical A1 regardless of style.
- `BeginBatch()`, `CommitBatch() error`, `BatchDepth() int` — nestable batch
  scope that defers automatic recalculation and coalesces edits into one wave
  when the outermost batch closes.
- `SetPrecisionAsDisplayed(on bool)` / `PrecisionAsDisplayed() bool` — when
  enabled, immediately round previously stored numeric input cells to the cell
  number format's displayed precision and round subsequent numeric inputs,
  formula results, and spill ghosts at commit (percent and trailing-comma scale
  aware); formula/ghost/footprint results refresh on calculation, disabling
  leaves rounded values stored, and the flag plus rounded values are undoable.
  Persisted in snapshots, `.calcbin`, and xlsx
  `<calcPr precisionAsDisplayed="1">`.
- `RecalculateTables() (Patch, error)` — flushes pending dirty work and deferred
  table work.
- `SetWorkers(n int)` and `Workers() int` — MTC worker goroutines (default
  `GOMAXPROCS(0)`, at least 1); layers smaller than 32 cells run sequentially.

Calculation details:

1. Determine the dirty set. Mutations record changed input cells
   (`dirtyCells`) and edited formula cells (`dirtyFormulas`); structural edits,
   name/table/locale/clock/seed/style/iterative/precision/pivot changes,
   undo/redo, and array-formula edits set `dirtyAll`. A lazily built reverse
   precedence index (`engine/dirty.go`) maps cells to formula readers through
   direct refs, ranges bucketed by tile, structured table references,
   bare table names, recursively expanded defined names, and lambda bodies; it
   also records spill/CSE/data-table footprint readers and owners (editing a
   cell inside a CSE footprint or data-table body dirties the overwriting
   anchor/corner formula, inner formula cells are included when an anchor
   rewrites its rectangle, and overlapping CSE anchors are retried together),
   data-table row/column margin reads attached to the corner formula,
   blocked-spill anchors (retried in every dirty closure like volatile cells so
   a new first blocker is discovered), volatile formula readers (`RAND`,
   `RANDBETWEEN`, `RANDARRAY`, `NOW`, `TODAY`, marked at compile time on
   `formula.Program.Volatile` and propagated through referenced names and
   lambda bodies), and dynamic-reference formulas (`OFFSET`, `INDIRECT`,
   marked on `formula.Program.Dynamic`). Each dynamic formula's resolved target
   rectangles are cached on the workbook and registered as ordinary range
   readers in the reverse precedence index, so edits to target cells dirty the
   dynamic formula incrementally. Formula, value, and structural edits
   invalidate affected cached targets. The dirty closure walks readers
   transitively, expands spill/CSE/data-table footprints, and always marks
   volatile formula readers dirty. Only an explicit `dirtyAll` state schedules
   a **full** workbook wave; otherwise only the closure is scheduled, evaluated
   in the full static schedule's task order (filtered to dirty nodes) so
   overlapping footprints match cold recalculation. A closure that covers every
   formula reuses the cached full graph/schedule.
2. Snapshot pre-calculation values of the scheduled formula cells (and current
   spill/CSE rects) for rollback and patch diffing.
3. Increment the workbook epoch, stamp the interner epoch, and sweep
   unreferenced interned strings when allocated bytes reach 85% of the
   configured ceiling. Capture one timestamp for the wave, pin `TODAY`/`NOW`
   to it, and seed the VM's deterministic random stream with
   `(seed, epoch, anchor)`.
4. Build/cache the static precedence graph (direct refs, ranges, structured
   references, bare table names, expanded defined names) and deterministic
   schedule. Full waves cache the adjacency and schedule until formulas, names,
   or tables change; partial waves filter cached adjacency to dirty nodes and
   schedule only that subset. Each pass runs iterative Tarjan SCC on the merged
   static+dynamic adjacency, then builds ordered tasks: independent acyclic
   layers and cyclic SCC tasks. Acyclic components are set to `0`
   (non-iterative mode) or solved by the iterative solver.
5. Evaluate independent layers using one VM for small layers or a chunked
   worker pool for layers of at least 32 cells. Worker VMs read the pre-layer
   tile state, stage scalar/array results with private string interning, and
   the coordinator canonicalizes strings and commits results in sorted
   coordinate order so 1-worker and N-worker patches are bit-for-bit identical.
   Reference-returning calls record dynamic rectangles (`VM.DynamicDeps`),
   mapped to formula-cell precedents.
   - **Dynamic array results spill:** the anchor stores the top-left value and
     its footprint cells become spill ghosts (`SpillGhostMask`), recorded in
     `spills`. Non-empty cells and formula cells block a spill; overlapping
     anchors resolve deterministically (smaller coordinates win), with blocked
     anchors storing `#SPILL!` and creating no ghosts (their would-be ghosts
     stay `TypeEmpty`). Nested arrays/lambdas are rejected with `#CALC!`/
     `#VALUE!`.
   - **CSE array formulas** (from `SetArrayFormula` or xlsx `t="array"`
     `ref=`) distribute into their fixed footprint; unfilled cells get `#N/A`
     and the anchor never produces `#SPILL!`.
   - **What-if data tables** evaluate each body cell after a pass by running the
     corner formula through an overlay evaluator with the row/column margin
     values substituted into `RowInput`/`ColInput`; recursive formula
     dependencies are evaluated against the same overlay. Body changes trigger
     follow-up passes, formula cells reading a body gain dynamic dependency
     edges to the corner formula, and the corner formula's reader record includes
     the table's row/column margin ranges so margin edits dirty the corner and
     body. `CalcAutoExceptTables` automatic waves skip table bodies (leaving
     them stale until `tablesDirty` is flushed), including coalesced batch
     waves and automatic reads; `RecalculateTables` and explicit `Calculate`
     refresh them, deferred table work counts in pending dirty reporting, and
     switching to `CalcAuto` flushes it automatically.
   - Formula cells reading spilled or CSE cells gain dynamic dependency edges
     to the anchor so later passes order them correctly.
   - **Cyclic SCCs in iterative mode** iterate members in sorted coordinate
     order starting from their current cached values until every numeric change
     is within `iterateDelta` or `iterateCount` is exhausted; non-convergence
     sets every SCC member to `#NUM!`.
6. Repeat passes while values, dynamic edges, or spill footprints change.
   Each wave seeds its first pass from the cached dynamic targets and
   adjacency; the pass budget defaults to `max(8, 2*formulaCells+4)` and is
   configurable via `SetMaxCalcPasses`. Static-only workbooks finish in one
   pass; cyclic dynamic edges are zeroed (non-iterative) or iterated and
   preserved across passes. If the budget is exhausted before convergence the
   evaluated formulas remain pending for a later `Calculate`. Spill anchors are
   recomputed each pass,
   clearing stale ghosts when the footprint shrinks or the result becomes
   scalar. A partial wave that creates, grows, or removes an array/spill/CSE
   footprint rolls back and retries the partial closure with newly affected
   readers added to the dirty set (falling back to a full dirty wave only after
   repeated expansion). When footprint metadata changes, the cached reverse
   precedence index is discarded so later closures see the new reader edges.
   `CalcAutoExceptTables` auto-waves set `tablesDirty` when table bodies were
   deferred; the next explicit `Calculate` or `RecalculateTables` flushes it.
   Partial waves reuse the full static schedule filtered to their dirty nodes,
   and dynamic-edge schedule rebuilds order independent nodes by their full
   static-schedule rank, preserving task/cell order relative to cold
   recalculation even when overlapping CSE footprints or cyclic SCCs reorder
   dependencies.
7. Normalize top-level `TypeOmitted` to empty and `-0.0` to `0`, round numeric
   inputs/results/spill ghosts through `format.RoundToFormat` when
   `PrecisionAsDisplayed` is enabled, diff final values (including spill ghosts,
   CSE footprints, and data-table bodies) against the pre-calculation snapshot
   for the sorted patch, sweep the interner again if the ceiling threshold was
   crossed, and publish a fresh snapshot (copying spill, array-footprint, and
   data-table maps). Formula results that would exceed the interner ceiling
   become `#NUM!`.
8. Cancellation (`CalculateContext`) is polled between layers, inside VM
   instructions, and in long array/combinator loops; on cancellation the wave
   state (cell values, spill ghosts/masks, spill and CSE maps, and data-table
   bodies) is rolled back to the pre-wave state, the published snapshot stays
   unchanged, and pending dirty state remains for the next wave.

On success pending dirty state is cleared. Automatic modes run this same wave
from mutation commits, `Get`/`PublishSnapshot`, or closing the outermost
`BeginBatch` with `CommitBatch`; `CalcAutoExceptTables` auto-waves pass
`skipTables` so data-table bodies are deferred until `RecalculateTables` or an
explicit `Calculate`; deferred tables count in the live pending dirty count,
and switching to `CalcAuto` counts pending table work as automatic work to
flush while switching to `CalcManual` leaves it pending. Manual mode runs it
only from `Calculate`, `CalculateContext`, or `RecalculateTables`. A repeat
`Calculate` with no pending dirty work (and no deferred table work) increments
the epoch, records zero dirty/evaluation counts, and publishes without
evaluating formulas. Every wave records `Patch`/`RecalcPatch` metadata
(`SchemaVersion`, `Epoch`, `DurationNs`, `DirtyCount`, `EvalCount`, sorted
`Cells`) and `EngineStats` (`Workbook.Stats()`: dirty nodes, evaluation count,
live pending dirty count including deferred data tables, lookup-cache hits,
max SCC size, pass count, worker count, per-sheet `SheetCalcStats` including
spill anchors and timing).

Structural edits, copy/paste, undo/redo, what-if, persistence:

- `InsertRows(sheet, at, count) error`, `DeleteRows`, `InsertCols`,
  `DeleteCols` — shift cell values/formulas/styles, layout metadata (merges,
  column widths, row heights, freeze panes), tables, CSE footprints, and
  data-table metadata (tables whose geometry no longer fits are dropped);
  rewrite every formula and defined-name body through
  `formula.RewriteInsert`/`formula.RewriteDelete` (relative and absolute
  references move; deleted refs become `#REF!`; ranges shrink/expand; `#`
  spill operators collapse with `#REF!`; structured/table references and bare
  table names invalidated by removed tables/columns become `#REF!`, and
  active-table `[@Column]` refs resolve against the formula cell's table);
  table column inserts add generated column names, column deletes prune
  `Columns`/schema/calculated-column metadata, and table calculated-column
  formulas rewrite with table context; spill anchors are re-spilled and the
  workbook is recalculated transactionally (rolling back on error).
- `DeleteSheet(sheet) error` — removes the sheet, re-indexes later sheet IDs
  across tiles/formulas/styles/metadata/spills/tables/names/extras, rewrites
  references, qualified defined names, and structured/table references to the
  deleted sheet or removed tables to `#REF!`, drops its local names/tables,
  and recalculates. Refuses to delete the only sheet.
- `CopyRange(sheet, r1, c1, r2, c2, dst) error` — copies values, formulas
  (translated by `formula.ShiftFormula`, preserving `$` markers and sheet
  qualifiers), and styles to a destination top-left (same or different sheet);
  pastes into active spill ghosts fail with `ErrSpillProtected`. Active spill
  ghosts in the source are included: ghost cells copied without their anchor
  become static values, while ghosts owned by a copied anchor are skipped so
  the copied formula re-spills at the destination.
- `MoveRange(sheet, r1, c1, r2, c2, dst) error` — same-sheet or cross-sheet
  cut/paste that moves cells and rewrites every formula/defined-name reference
  to the moved rectangle (`formula.RewriteMove`/`RewriteMoveTo`, including
  absolute references and destination-sheet qualifiers; moved formulas use
  `formula.RewriteMovedFormula` to translate internal references, re-qualify
  external references to the source sheet, qualify unqualified structured refs
  with their source table, and qualify unqualified sheet-local names to the
  source sheet). Same-sheet partially overlapping ranges update moved endpoints
  and normalize to the bounding rectangle (including whole-column/row endpoints
  when the move spans the full axis); cross-sheet moves translate fully
  contained ranges and leave partially overlapping ranges on the source sheet.
  Moving a whole spill (anchor plus ghosts) moves the anchor formula and
  re-spills at the destination; moving only ghost cells without their anchor
  fails with `ErrSpillProtected`.
- `PasteSpecial(sheet, r1, c1, r2, c2, dst, PasteOptions) error` — copies
  selected aspects of a rectangle to a destination top-left: `Values`,
  `Formulas` (relative/absolute translation), `Formats`, `ColumnWidths`,
  `Transpose`, and `SkipBlanks`, with presets `PasteAll`, `PasteValues`,
  `PasteFormats`, `PasteFormulas`. Records one `Paste` undo command.
  `Transpose` with `Formulas` rewrites fully relative references across swapped
  row/column axes (`formula.TransposeFormula`), transposing range and whole
  row/column orientation; absolute references and ranges stay fixed, while
  mixed references keep absolute components fixed and shift relative components
  by the normal copy offset (likewise for mixed whole-column/row endpoints).
  Source spill
  ghosts are included: values-only paste copies complete spill results, while
  formula paste skips ghosts owned by a copied anchor so the destination spills.
- `ClearContents(sheet, r1, c1, r2, c2) error` — clears values, formulas, rich
  text, and spill/CSE footprints while preserving styles (`Clear` command).
- `ClearFormats(sheet, r1, c1, r2, c2) error` — removes cell styles while
  preserving contents (`Clear` command).
- `FillSeries(sheet, r1, c1, r2, c2, dst, FillOptions) error` — extends a seed
  range toward `dst` along rows or columns (`Fill` command). Series types:
  `FillAuto` (numeric linear / month-name auto-detect, else copy), `FillCopy`
  (with relative formula translation), `FillLinear`, `FillDays`,
  `FillWeekdays` (skips Saturday/Sunday), `FillMonths` (month names or date
  serials with month-end clamping), and `FillYears` (numeric years or
  date-styled serials); `FillOptions.Step` overrides derived steps.
- `SortRange(sheet, r1, c1, r2, c2, SortOptions) error` — stable multi-key row
  sort (`SortKey{Col, Descending}`, `HasHeader`, `MatchCase`) with blanks last
  and row-delta formula translation; rejects ranges intersecting merges, spill
  footprints, or ghosts. Records one `Sort` command.
- `SetSortState(SortState) error`, `DeleteSortState(sheet, table) bool`,
  `SortState(sheet, table) (SortState, bool)`, `SortStates() []SortState`, and
  `Snapshot.SortState`/`Snapshot.SortStates` — persist worksheet (`table == ""`)
  and table OOXML `sortState` metadata. Ranges are normalized, table sort
  states default to the table bounds and must name a table on the same sheet,
  and each condition must lie inside the sort range. Sort states shift with
  structural row/column edits, are remapped/dropped on sheet or table deletion,
  and follow undo/redo and `.calcbin`. `ApplySortState(sheet, table) error`
  materializes a stored state with `SortRange`, inferring a header row when
  every condition starts below the sort range's first row, applying
  `CaseSensitive` and all ascending/descending column conditions, and rejecting
  missing, condition-less, or non-column states.
- `FindAll(needle, FindOptions) []FindMatch` and
  `FindReplace(needle, replacement, FindOptions) (int, error)` — case/whole-cell
  search over values or formula text (`IncludeFormulas`), formula-text replace
  with recompile/parse rollback, and single-string cell replace; the replace
  path records one `Replace` command and returns the number of occurrences.
- Undo/redo: every API mutation records an `EditCommand` with `Name`,
  `PrePins`, and `PostPins` (spill/CSE anchors). `Undo()`, `Redo()`,
  `CanUndo()`, `CanRedo()`, `UndoDepth()`, `LastCommand()`, `ClearHistory()`,
  `SetUndoEnabled(bool)`, `UndoEnabled()`. Grouped commands are available via
  `BeginUndoGroup(name)`/`EndUndoGroup() bool`/`InUndoGroup()` (nested groups
  fold into the outermost group), and an optional history cap via
  `SetUndoDepthLimit(n)`/`UndoDepthLimit()`. Single-cell edits use sparse
  copy-on-write deltas; structural edits/what-if use full copy-on-write state
  snapshots. A new edit truncates and releases the redo tail. Undo/redo
  restore state and recalculate.
- `GoalSeek(target, goal, changing) (float64, error)` — Brent root finder
  using `DefaultGoalSeekOptions()` (100 iterations, 1e-7 tolerance, 50 bracket
  expansions) with outward bracket expansion around the changing cell's current
  value; commits the converged value and recalculation on success, or restores
  the pre-solve state and returns `ErrGoalSeekNoRoot` (or another error) on
  failure. `DefaultGoalSeekTolerance`, `DefaultGoalSeekMaxIterations`,
  `DefaultGoalSeekMaxBracketExpansions`, and `DefaultGoalSeekOptions()` expose
  the defaults.
- `GoalSeekWithOptions(target, goal, changing, GoalSeekOptions)` —
  configurable `Tolerance`, `MaxIterations`, `Method` (`GoalSeekBrent` zero-value
  default or `GoalSeekBisection`), `InitialStep`, `MaxBracketExpansions`, or an
  explicit derivative-free bracket (`UseBracket`, `Lower`, `Upper`). Invalid
  brackets and unknown methods return an error without changing the workbook;
  solver failures restore the pre-solve state.

What-if data tables and scenarios:

- `DataTable{Formula, R1, C1, R2, C2, RowInput, HasRowInput, ColInput,
  HasColInput}` describes a 1D/2D what-if table: `Formula` is the corner output
  formula, `R1..C2` is the result body rectangle, row-margin values immediately
  above the body are substituted into `RowInput`, and column-margin values
  immediately left of the body are substituted into `ColInput`.
- `SetDataTable(DataTable) error`, `DeleteDataTable(formula) bool`,
  `DataTables() []DataTable` manage table metadata; bodies hold cached values
  recomputed on calculation waves and round-trip through `.calcbin` and OOXML
  `<f t="dataTable">` (top-left body cell carries `ref`, `dt2D`/`dtr`, and
  `r1`/`r2` input cells). The `=TABLE(...)` marker is not stored as a cell
  formula, so `FormulaText` reports no formula for body cells (the corner
  formula remains ordinary formula text). `SetArrayFormula` with
  a `=TABLE(...)` text infers the corner formula and input cells from the
  margin layout. Manual `.xlsx`/`.calcbin` loads preserve cached body values
  until refresh; `CalcAuto` `.xlsx` loads recalculate table bodies on load.
  `CalcAutoExceptTables` auto-waves defer table bodies until
  `RecalculateTables` or an explicit `Calculate` (including through batches and
  automatic reads, with deferred work counted in pending dirty reporting and
  flushed when switching to `CalcAuto`); readers of table bodies gain dynamic
  dependencies and are re-evaluated on the following pass, and reader margin
  ranges dirty the corner formula.
- `ScenarioInput{Coord, Value}`, `Scenario{Name, Inputs, Comment, User,
  Locked, Hidden}`, `ScenarioResult{Name, Outputs}` support named what-if
  scenarios: `SetScenario`, `DeleteScenario`, `Scenario(name)`, `Scenarios()`
  manage stored scenarios; `EvaluateScenario(inputs, outputs)` and
  `ApplyScenario(name, outputs)` evaluate temporarily on a copy-on-write state
  and restore the workbook; `EvaluateScenarios(scenarios, outputs)` evaluates
  several scenarios in order against the same base state. Scenarios persist
  through `.calcbin` and OOXML worksheet `<scenarios>`/`<scenario>`/
  `<inputCells>` blocks (including `comment`, `user`, `locked`, `hidden`);
  cross-sheet scenarios round-trip through the custom `xl/scenarioModels.xml`
  part with sheet-indexed typed inputs.

Display formatting, diagnostics, and file metadata:

- `Display(coord)` / `DisplayWithOptions(coord, format.DisplayOptions)` (and
  snapshot equivalents) render a cell's value with its number format, returning
  `format.DisplayResult{Text, Meta, Format}`: display text plus selected
  section metadata (`Color`, accounting `Padding`/`FillChar`/`FillBefore`,
  `Condition`/`Index`/`Kind`) and whole-pattern `FormatMeta`. Options carry
  `Width`, `Locale`, `DateSystem`, and locale `Decimal`/`Thousands` separators
  for currency/number grouping.
- `Precedents(coord) []cell.Coord` — sorted unique direct cell precedents of
  the formula at `coord`, including range/structured-reference/defined-name/
  lambda-body references. Whole-column/whole-row ranges contribute populated
  and formula cells rather than expanding every worksheet coordinate.
- `Dependents(coord) []cell.Coord` — sorted unique formula cells that directly
  reference `coord` through the reverse precedence index (including range,
  name, structured-ref, and spill/CSE footprint readers).
- `SpillBlocker(anchor) (cell.Coord, bool)` — for a blocked `#SPILL!` anchor,
  returns the cell blocking the spill (formula or non-empty cell, or an
  overlapping higher-priority spill anchor); `false` when not a blocked anchor.
- `SetFileName(path)`, `FileName()`, `SheetName(sheet)` — workbook path and
  sheet display-name metadata used by `CELL("filename")`; changing the path
  marks formulas dirty so the next calculation refreshes `CELL` results.
- `.calcbin`: `MarshalCalcBin(wb)`, `UnmarshalCalcBin(data)`, `SaveCalcBin`,
  `OpenCalcBin` — versioned binary snapshot cache (gob payload) with header
  magic/format version/cell-value layout version/`MaxArrayCells`/
  `formula.FuncTableHash()` and SHA-256 payload checksum; incompatible headers
  return `ErrCalcBinVersion`, corruption returns `ErrCalcBinCorrupt`.
- `PackageExtras` (`SetPackageExtras`/`PackageExtras`, also on snapshots) —
  stored unknown ZIP parts, content types, root/workbook/sheet relationships
  (including `TargetMode`), and raw worksheet/workbook XML elements preserved
  for `.xlsx` passthrough. Preserved sheet relationship IDs are retained;
  generated sheet relationships allocate fresh IDs avoiding preserved and
  previously allocated IDs, and preserved raw elements are assumed to reference
  relationships that remain preserved rather than consumed modeled parts.

Defined names:

- `SetName(DefinedName) error` — validates the name, compiles the body, and
  stores it. Workbook-scoped names with unqualified references resolve against
  the calling sheet through cached per-sheet compiled programs; explicitly
  qualified bodies stay anchored to the referenced sheet. Structural edits and
  moves rewrite each calling sheet's effective body, exposed as snapshot
  `NameVariants` and persisted in `.calcbin`; `.xlsx` exports overrides as
  sheet-local defined names. Body text may be a parenthesized union or a
  top-level comma union list (`Sheet1!$A$1:$A$2,Sheet1!$B$1:$B$2`); such
  multi-area names compile, evaluate across sheets, and round-trip through
  `.calcbin`/`.xlsx` without becoming opaque.
- `SetOpaqueName(DefinedName) error` — stores a name body the engine cannot
  parse or evaluate (`DefinedName.Opaque = true`); references evaluate to
  `#NAME?`, structural rewrites use tolerant tokenization, and `.xlsx`/
  `.calcbin`/undo preserve the body verbatim.
- `DeleteName(name, sheet) bool`
- `Names() []DefinedName`

Name rules:

- Must start with a letter or `_`; later characters may be letters, digits, `_`,
  or `.`.
- Names that look like A1 references are rejected.
- `R`, `C`, `TRUE`, and `FALSE` are reserved.
- Sheet-local names take precedence over workbook names.
- Name cycles return `#NAME?`; nesting overflow returns `#NUM!`.
- Name bodies may reference other names, cells, and sheet-qualified references;
  unqualified cell references in workbook-scoped names follow the calling sheet
  and its dependency edges.
- Names that point at formula cells participate in dependency ordering.

Tables:

- `SetTable(Table) error` — validates the name/range/columns and optional
  schema constraints (`PrimaryKey`, `RequiredColumns`, `ColumnTypes`) and
  stores the table; the range includes header and totals rows and `Columns`
  must match its width.
- `DeleteTable(name) bool`
- `Table(name) (Table, bool)`
- `Tables() []Table`
- `TableColumnType` values: `TableColumnAny`, `TableColumnText`,
  `TableColumnNumber`, `TableColumnBool`, `TableColumnDate`.
- Row workflow: `TableRow` (column→value map), `AppendTableRow(name, row)
  (uint32, error)`, `UpdateTableRow(name, sheetRow, row) error`,
  `DeleteTableRow(name, sheetRow) error`, `TableRowValues(name, sheetRow)
  (TableRow, error)`. Appends auto-expand the table (or insert before a totals
  row), reject constraint/relationship violations, respect protection, and
  produce a single undo record; returning the new sheet row.
- Validation: `ValidateTable(name) ([]TableIssue, error)` checks required
  columns, column types, and primary-key uniqueness;
  `ValidateTableRelationships(name) ([]RelationshipIssue, error)` checks
  foreign-key values against relationship targets. Snapshot equivalents exist.
- Snapshot equivalent: `Snapshot.Table(name)` plus the `Snapshot.Tables` slice.

Table rules:

- Names are trimmed, case-insensitively unique, and may contain letters,
  digits, `_`, `.`, or `\`; A1-like names are rejected.
- `HeaderRows` and `TotalsRows` are each at most 1 and must fit in the range.
- Column names must be non-empty and case-insensitively unique.
- Schema constraint columns must exist in `Columns`; primary-key/required
  columns must be unique when listed, and column types must be one of the
  recognized `TableColumnType` values.
- Tables resolve formula structured references and participate in dependency
  ordering, including implicit/this-row references in table formulas.
- Table metadata round-trips through `.xlsx` table parts; schema constraints
  (`PrimaryKey`, `RequiredColumns`, `ColumnTypes`) and outgoing table
  relationships round-trip in a modeled `<extLst>` extension inside table parts,
  while row edits persist through `.calcbin` and undo/redo.

Pivot models (for `GETPIVOTDATA`, with optional source refresh):

- `PivotTable{Name, Sheet, R1, C1, R2, C2, Fields, RowFields, ColFields,
  DataFields, Records, Source, CalculatedFields}` — `DataFields` select value
  fields with an optional `Aggregation` (default `sum`; empty `Name` falls back
  to the source field name); `Records` hold cached source rows as field→value
  maps; `Source` (`*PivotSource{Sheet, R1, C1, R2, C2, HasHeader}`) identifies a
  sheet rectangle to refresh from; `CalculatedFields` define derived fields via
  formulas over record field names.
- `SetPivotTable(PivotTable) error` — validates the name, sheet, bounds,
  source range, calculated fields, data fields, and record values, then
  replaces/registers the table and recalculates; `DeletePivotTable(name) bool`.
- `PivotLayout{RowFields, ColFields, DataFields}` and
  `SetPivotLayout(name string, layout PivotLayout) (PivotTable, error)` —
  headless layout/field editing that reassigns row/column fields and adds,
  removes, or reorders data fields without replacing the pivot's source or
  cached records. Names resolve case-insensitively to canonical model names;
  unknown fields, duplicate row/column placements, fields in both row and
  column areas, and empty data-field lists are rejected without modifying the
  workbook. Edits recalculate dependent `GETPIVOTDATA` formulas, participate
  in snapshots/undo, and persist through `.calcbin` and `.xlsx`.
- `PivotTable(name) (PivotTable, bool)` (case-insensitive) and
  `PivotTables() []PivotTable` (sorted); `Snapshot.PivotTable(name)` and
  `Snapshot.Pivots`.
- `RefreshPivot(name) (PivotTable, error)` / `RefreshPivots() (int, error)` —
  rebuild `Fields`/`Records` from `Source` and evaluated calculated fields.
- `PivotGrid(name) (PivotGrid, error)` — computed sorted row/column key tuples
  and aggregated values (`Snapshot.PivotGrid` has parity).
- `RenderPivot(name, opts MaterializeOptions) (CellRange, error)` — write the
  computed pivot grid into the pivot's modeled `R1..C2` rectangle, clear stale
  cells from the previous modeled rectangle, update the model rectangle to the
  rendered range, and commit one undoable edit respecting protection/spill
  ghosts (`MaterializePivot` remains available for arbitrary destination cells
  without changing the model rectangle).
- `CreatePivotChart(pivotName, chart Chart) (Chart, error)` — render the pivot
  output and register an authored chart whose sheet-qualified categories/series
  reference the rendered cells (one series per value field and column key;
  missing chart name defaults to `"<pivot> Chart"`, zero anchor defaults below
  the rendered pivot) in the same undoable edit; charts and rendered cells
  round-trip through `.xlsx`.
- `GETPIVOTDATA` resolves through an internal `formula.PivotResolver` wired
  into calculation VMs (`formula.VM.SetPivots`), evaluating cached/refreshed
  model records (including calculated fields) rather than rendered worksheet
  cells. Pivot tables are loaded from `.xlsx` pivot caches/definitions on read
  and persisted in `.calcbin` (including source and calculated fields);
  headless layout/field editing is handled by `SetPivotLayout`, rendered output
  by `RenderPivot`, and pivot charts by `CreatePivotChart`, while interactive
  drag/drop UI and live chart rendering remain outside the engine.

Sheets models and extension hooks:

- **Named functions** — `NamedFunction{Name, Formula, Description, HelpURL,
  Parameters}`, `NamedFunctionParameter{Name, Description}`;
  `SetNamedFunction`, `DeleteNamedFunction`, `NamedFunctions`,
  `NamedFunction` (workbook and snapshot). The formula must be a top-level
  `LAMBDA`; it is installed as a workbook-scoped defined name, participates in
  undo/redo, persists in `.calcbin`, and round-trips through `.xlsx` as a
  `LAMBDA(` defined name with `comment` metadata. Formulas may call the named
  function before it is defined (or after redefinition) through deferred
  runtime resolution; calls to deleted/undefined names evaluate to `#NAME?`.
- **Data validation** — `DataValidation{ID, Sheet, R1, C1, R2, C2, Type,
  Operator, Formula1, Formula2, AllowBlank, HideDropDown, ShowInputMessage,
  PromptTitle, PromptMessage, ShowErrorMessage, ErrorTitle, ErrorMessage,
  ErrorStyle, IMEMode}`, with `DataValidationIMEMode` values mirroring OOXML
  (`noControl`, `off`, `on`, `disabled`, `hiragana`, `katakana`,
  `halfKatakana`, `fullKatakana`, `halfHiragana`, `fullHiragana`; unknown
  imported values are preserved). Types `any`/`list`/`whole`/`decimal`/`date`/
  `time`/`textLength`/`custom`, operators `between`/`notBetween`/`equal`/
  `notEqual`/`greaterThan`/`greaterThanOrEqual`/`lessThan`/`lessThanOrEqual`,
  error styles `stop`/`warning`/`info`. `HideDropDown` maps to OOXML
  `showDropDown` (whose value Excel inverts); the zero value shows the
  dropdown. APIs: `SetDataValidation` (ID 0 inserts and returns the new ID),
  `DeleteDataValidation`, `DataValidation`, `DataValidations`,
  `DataValidationsAt`, `ValidateCell`, `ValidateValue`; snapshot accessors
  exist. Rules persist in `.calcbin` and round-trip through `.xlsx`.
  **Enforcement modes** — `SetDataValidationMode` selects
  `DataValidationModeOff` (default), `DataValidationModeAnnotate` (invalid
  writes succeed and record per-cell `DataValidationIssue` annotations via
  `ValidationAnnotation`, `ValidationAnnotations`, and
  `Snapshot.ValidationAnnotations`), or `DataValidationModeBlock` (invalid
  writes fail with `*DataValidationError`, which wraps `ErrDataValidation` and
  carries `Coord` plus all matching issues, including error style/title/
  message). Enforcement applies to `SetValue`, `SetFormula`/localized/opaque
  formula writes (formula results are preview-evaluated), paste/copy/move,
  fill, and table-row append/update. The mode is undoable and persisted in
  `.calcbin`; annotations participate in undo/redo.
- **Conditional formatting** — `ConditionalFormat{ID, Sheet, R1, C1, R2, C2,
  Type, Operator, Text, Formula1, Formula2, Priority, StopIfTrue, Style,
  ColorScale, DataBar, IconSet, TimePeriod, Rank, Percent, Bottom, BelowAverage,
  EqualAverage, StdDev}`, `ConditionalFormatStyle`, `ColorScaleRule`,
  `DataBarRule`, `IconSetRule` (`IconSet`/`ShowValue`/`Reverse`/`Percent` and
  `IconThreshold` list), `ConditionalStyle`, `ConditionalDataBar`,
  `ConditionalIcon`. Types: `cellValue`, `expression`,
  `containsText`, `notContainsText`, `beginsWith`, `endsWith`, `colorScale`,
  `dataBar`, `iconSet` (threshold-driven icons with reverse/show-value/percent),
  `timePeriod` (today/yesterday/tomorrow/last7Days/this-week/month/year variants
  evaluated against the workbook/snapshot clock and date system), `top10`
  (rank/percent/bottom; default rank 10), `aboveAverage`
  (below/equal average and stdDev offset -3..3), `duplicateValues`,
  `uniqueValues`, `containsBlanks`, `notContainsBlanks`, `containsErrors`, and
  `notContainsErrors`. APIs: `SetConditionalFormat`, `DeleteConditionalFormat`,
  `ConditionalFormat`, `ConditionalFormats`, `ConditionalFormatsAt`,
  `ConditionalStyleAt`, `ConditionalStyles`, plus snapshot equivalents.
  Evaluation applies deterministic overlays honoring `Priority`/`StopIfTrue`
  with cached range statistics (numeric distribution stats and normalized
  value counts). Persisted in `.calcbin`; `.xlsx` round-trips modeled rules
  (including `iconSet`/`timePeriod`) through generated `<conditionalFormatting>`
  and `dxf` styles, preserving unknown rule types and `extLst` raw XML verbatim.
- **Protected ranges** — `ProtectedRange{ID, Sheet, R1, C1, R2, C2, Name,
  Description, Owner, Editors, WarningOnly, Unprotected, PermissionOptions,
  PasswordHash, SecurityDescriptor}`, `CellRange`, `ErrRangeProtected`;
  `SetProtectedRange`, `DeleteProtectedRange`, `ProtectedRange`,
  `ProtectedRanges`, `SetActor`, `Actor`, `CanEdit`, snapshot `CanEditRange`.
  Content/style/structural edit APIs reject edits intersecting a protected range
  for unauthorized actors; unprotected subranges carve holes; `WarningOnly`
  permits edits; `"*"` editor allows everyone. Persisted in `.calcbin`; `.xlsx`
  round-trips modeled protected ranges (name, range, password hash, and
  `securityDescriptor`) plus full actor metadata (description/owner/editors/
  warning-only/unprotected subranges/permission options) through the custom
  `xl/sheetsModels.xml` part, preserving malformed/extLst raw XML verbatim.
- **Filter views** — `FilterView{ID, Name, Sheet, R1, C1, R2, C2, Table,
  HasHeader, Conditions, SortKeys, MatchCase}`, `FilterCondition`,
  `FilterOperator`, `FilterResult`; `SetFilterView`, `DeleteFilterView`,
  `FilterView`, `FilterViews`, `EvaluateFilterView`, `EvaluateFilter`, plus
  snapshot equivalents. Conditions cover equality/text/range/empty checks and
  custom formulas relative to the first data row; views may bind to a defined
  table; results return visible rows in display order and hidden rows in
  original order. `ApplyFilterView(id)`/`ClearFilterView(id)` materialize a
  view's hidden rows into `SheetMeta.HiddenRows` (clearing prior hidden rows in
  the data range). Persisted in `.calcbin` and round-tripped through the custom
  `xl/sheetsModels.xml` `.xlsx` part.
- **External data** — `Workbook.SetExternalResolver`,
  `Workbook.SetExternalRefResolver`, `Workbook.SetPhoneticResolver`,
  `ExternalResolver`, `ExternalRefResolver`, `PhoneticResolver`,
  `InvalidateExternalData`; external cached sheet data via
  `ExternalBookCache{Book, Sheets}`, `ExternalSheetCache{Name, Cells}`, and
  `ExternalCell{Row, Col, Value}` with `Workbook.SetExternalBookCache`,
  `ExternalBookCache`, `ExternalBookCaches`, `DeleteExternalBookCache`, and
  snapshot `Snapshot.ExternalBookCaches` (persisted in `.calcbin` and
  undo/redo); `formula.ExternalResolver`,
  `formula.ExternalRefResolver`, `formula.PhoneticResolver`,
  `formula.ExternalResult{Value, Rows}`, and transport `formula.ValueSpec`
  (`SpecEmpty/SpecNumber/SpecBool/SpecString/SpecError`).
- **Custom functions** — `formula.CustomFunction{Name, MinArgs, MaxArgs, Fn}`
  and `formula.RegisterFunction` add a process-wide function implementation;
  duplicates and built-in collisions are rejected.
- **Render hints** — `RenderHint{Kind, Args, Range}`, `RenderHints`,
  `RenderHintAt`, `SetRenderHint`, `DeleteRenderHint` (workbook and snapshot
  accessors); hints are captured across sequential, worker, and cyclic
  calculation paths, preserved through undo waves/snapshots, persisted in
  `.calcbin`, and round-tripped through the custom `xl/sheetsModels.xml`
  `.xlsx` part.
- **Relationships** — `Relationship{Name, FromTable, FromColumn, ToTable,
  ToColumn, Cardinality}` with `RelationshipCardinality`
  (`manyToOne` default, `oneToOne`, `oneToMany`, `manyToMany`);
  `SetRelationship`, `DeleteRelationship`, `Relationship`, `Relationships`,
  `Related`, `ValidateRelationship`, snapshot equivalents, and
  `formula.RelationshipResolver` wired into `RELATED`. Validation is report-only
  (relationship and table edits are not blocked; missing references and
  cardinality-specific duplicate target/source keys are reported in
  deterministic order), and `Related`/`=RELATED` return the first matching
  target row in table order. Relationships are undoable, persist in `.calcbin`,
  and round-trip through the custom `xl/relationalModels.xml` `.xlsx` part.
- **Joins** — `JoinSpec{Name, Left, Right, LeftAlias, RightAlias, LeftKey,
  RightKey, Type, Columns}`, `JoinType` (`inner`, `left`, `right`, `full`),
  `JoinColumn`, and `JoinResult{Name, Fields, Records}`; `SetJoin`,
  `DeleteJoin`, `Join`, `Joins`, `EvaluateJoin`, `EvaluateJoinSpec`,
  `EvaluateJoinSource`, `SetMaxJoinRows`, `MaxJoinRows`, snapshot equivalents,
  and `formula.JoinResolver` wired into `TABLEJOIN`. Inputs may be tables or
  saved joins for chained multi-table joins; output is hash-joined and
  deterministic, with a configurable output-row cap (`DefaultMaxJoinRows` =
  1,048,576 by default; non-positive values restore the default; over-limit
  errors wrap `ErrJoinRowLimit`); the cap is exposed on snapshots and persisted
  through undo/redo and `.calcbin`; joins (including chained definitions)
  round-trip through the custom `xl/relationalModels.xml` `.xlsx` part.
- **Reports** — `ReportSpec{Name, Source, GroupBy, Measures, Filters, Sort,
  Limit, TotalRow, TotalLabel}`, `ReportMeasure{Name, Field, Aggregation,
  ShowAs}`, `ReportFilter`, `ReportSort`, `ReportValueMode` (`""`,
  `percentOfTotal`, `runningTotal`), and `ReportResult{Name, Fields, Records}`;
  `SetReport`, `DeleteReport`, `Report`, `Reports`, `EvaluateReport`,
  `EvaluateReportSpec`, and snapshot equivalents. Reports group/filter/sort/
  limit joined or base-table sources, support show-as totals and an optional
  grand-total row (`percentOfTotal` values are fractions with `1.0` = 100%,
  including the grand-total row, and become `#DIV/0!` when the grand total is
  zero), are undoable, persist in `.calcbin`, and round-trip through the custom
  `xl/relationalModels.xml` `.xlsx` part.
- **Reporting output and exports** — `MaterializeOptions{NoHeader}`,
  `WriteJoinToSheet`, `WriteReportToSheet`, `MaterializePivot`,
  `RenderPivot`, `CreatePivotChart`, `WriteJoinCSV`, `WriteReportCSV`,
  `WriteJoinJSON`, `WriteReportJSON`, `WriteTableCSV`, `WriteTableJSON`,
  `WriteRangeCSV`; materialized sheet writes are undoable and respect
  protection/spill ghosts. Drill-down: `DrillReport(name, groupValues)` and
  `DrillPivot(name, rowKeys, colKeys)` return the underlying records as a
  `JoinResult` (workbook and snapshot).
- **Multi-table pivots** — `PivotSource.Join` names a saved join or defined
  table; `RefreshPivot`/`RefreshPivots` evaluate that source into fields/records
  before calculated-field and grid processing. Pivot tables with a worksheet
  `Source` or cached `Records`/join source export pivot table, cache definition,
  cache records, and relationship parts plus workbook `pivotCaches` entries on
  `.xlsx` write; source-less caches write `<cacheSource type="worksheet"/>` with
  `refreshOnLoad="0"` so cached records remain authoritative. Imported pivot
  definitions/caches parse their worksheet source into `PivotSource` and
  regenerate these parts from the models instead of staying verbatim.
- **AutoFilter** — `AutoFilter{ID, Sheet, R1, C1, R2, C2, Table, HasHeader,
  Columns}`, `AutoFilterColumn{Column, Values, IncludeBlank, Conditions, And,
  Top10, DynamicFilter, ColorFilter, IconFilter, HiddenButton, HideButton}`,
  `AutoFilterTop10`, `AutoFilterDynamicFilter`, `AutoFilterColorFilter`,
  `AutoFilterIconFilter`; `SetAutoFilter`, `DeleteAutoFilter`, `AutoFilter`,
  `AutoFilters`, `EvaluateAutoFilter`, `EvaluateAutoFilterSpec`,
  `ApplyAutoFilter`, `ClearAutoFilter` (snapshot evaluation/accessors included).
  List filters match any value (plus optional blanks); custom filters combine
  one or two comparison conditions (`equal`/`notEqual`/range operators) with
  AND/OR; `top10` supports rank/percent/bottom, `dynamicFilter` supports
  above/below average, blanks, and date periods, `colorFilter` matches cell
  fill/font colors (including conditional overlays), and `iconFilter` matches
  evaluated conditional icon-set results. `.xlsx` worksheet/table `<autoFilter>`
  shapes round-trip (generating color-filter `dxf` entries when needed), while
  unknown/malformed shapes (`dateGroupItem`, `extLst`) stay verbatim. Undoable
  and persisted in `.calcbin`.
- **Comments, threaded comments, hyperlinks, and rich-text runs** —
  `Comment{Sheet, Row, Col, Author, Text, Visible}` with
  `SetComment`/`DeleteComment`/`Comment`/`Comments`;
  `ThreadedComment{Sheet, Row, Col, ID, ParentID, Author, PersonID, Text,
  Created, Resolved}` with `SetThreadedComment`/`DeleteThreadedComment`/
  `ThreadedComment`/`ThreadedComments` (snapshot accessors included);
  `Hyperlink{Sheet, Row, Col, Target, Location, Tooltip, Display, RelID}` with
  `SetHyperlink`/`DeleteHyperlink`/`Hyperlink`/`Hyperlinks`; `RichTextRun{Text,
  Bold, Italic, Underline, Strike, FontName, FontSize, Color}` with
  `SetCellRichRuns`/`CellRichRuns`. Snapshot accessors exist; all are undoable,
  persisted in `.calcbin`, remapped by row/column/sheet structural edits, and
  round-trip through `.xlsx` (legacy comments + VML, threaded comments +
  persons plus root-based legacy comments/VML fallback notes, `<hyperlinks>`
  with relationship reuse, `<is>` rich runs).
- **Layout and print** — `SheetMeta` gained `RowOutlineLevels`,
  `ColOutlineLevels`, `CollapsedRows`, `CollapsedCols`, `HideGridLines`,
  `ZoomScale`, and `Page`; `PageSetup`/`PageMargins` cover orientation, paper
  size, scale/fit, fit-to-page, print centering/gridlines/headings,
  headers/footers, print area, and print title rows/columns;
  `SetPageSetup`/`PageSetup` read/write the page model. `.xlsx` round-trips
  `<sheetViews>` gridlines/zoom, outline/collapsed attributes, `<sheetPr>
  <pageSetUpPr>`, `<printOptions>`, `<pageMargins>`, `<pageSetup>`,
  `<headerFooter>`, and `_xlnm.Print_Area`/`_xlnm.Print_Titles` defined names.
- **Charts** — `Chart{Name, Sheet, R1, C1, R2, C2, Type, Title, Categories,
  Series, Grouping, Legend, DataLabels, CategoryAxisTitle, ValueAxisTitle,
  HoleSize}` and `ChartSeries{Name, NameLiteral, Values}` with
  `SetChart`/`DeleteChart`/`Chart`/`Charts` (snapshot `Chart`/`Charts`). `.xlsx`
  write emits drawing anchors, chart XML (column/bar/line/area/pie/doughnut with
  titles/series/categories, grouping, `<dLbls>`, legend placement/omission, axis
  titles, and doughnut `<holeSize>`), drawing/chart relationships, and content
  types; both authored and imported worksheet charts in the supported types
  reload into `Chart` models (literals via `NameLiteral`). Undoable and
  persisted in `.calcbin`.

Date, clock, random seed, locale:

- `SetDate1904(bool)`, `Date1904() bool`
- `SetClock(func() time.Time)`
- `SetSeed(seed uint64)`, `Epoch() uint64` — deterministic `RAND`/`RANDBETWEEN`
  streams; every `Calculate` increments the epoch so volatile values refresh
  per wave while remaining reproducible for a fixed seed and cell anchor
- `SetRandomEntropy(bool)`, `RandomEntropy() bool` — opt-in mixing of fresh OS
  entropy into each recalculation wave; off by default, and disabling restores
  deterministic `(seed, epoch, anchor)` streams
- `SetInputLocale(format.InputLocale)` — affects `VALUE`/`NUMBERVALUE`
  parsing, locale-aware `UPPER`/`LOWER`, and `SetLocalizedFormula`.

Styles, layout, visibility, and protection:

- `SetStyles(xml []byte, formats []string)`
- `SetCellStyle(coord, style) error`, `CellStyle(coord) uint32`
- `NumberFormat(style) string` — resolves authored style specs before imported
  style formats.
- `CellStyleSpec{NumberFormat, FontName, Bold, Italic, Underline, Strike,
  VertAlign, FontSize, FontColor, FontColorRef, FillPattern, FillColor,
  FillColorRef, FillBgColor, FillBgColorRef, HAlign, VAlign, WrapText,
  TextRotation, Indent, ShrinkToFit, Borders, Unlocked, Hidden}` with
  `CellBorders{Top, Bottom, Left, Right, Diagonal, DiagonalUp, DiagonalDown}`/
  `BorderLine{Style, Color, ColorRef}` and `ColorRef{Kind, Index, Tint}`
  (`ColorRefNone`/`ColorRefTheme`/`ColorRefIndexed`); `SetCellStyleSpec(coord,
  spec) (uint32, error)` validates and appends/reuses a style index;
  `SetStyleSpec(style, spec) error` edits an existing style record in place;
  `StyleSpec(style)`/`StyleSpecAt(coord)` (workbook and snapshot) return modeled
  overrides or parse imported cellXfs records (resolving RGB, theme+tint,
  indexed, and custom `<indexedColors>` palette colors while preserving
  theme/indexed `ColorRef`s for re-emission). `FontName` defaults to Calibri on
  write when empty; `FillPattern` accepts OOXML pattern names (empty with
  `FillColor` writes a solid fill), and `TextRotation` allows 0–180 or 255
  (vertical) with `Indent` 0–250.
  `Unlocked` emits `<protection locked="0"/>`
  (cells default to locked) and `Hidden` marks hidden formulas; `CellLocked(coord)`
  and `FormulaHidden(coord)` report effective flags on both `Workbook` and
  `Snapshot`. `SetColumnStyle(sheet, c1, c2, spec)`/`SetRowStyle(sheet, r1, r2,
  spec)` assign whole-column/whole-row defaults as per-sheet style indices (one
  publish and one undo record; zero spec clears), with `ColumnStyle`/`RowStyle`
  and `ColumnStyles`/`RowStyles` getters and single-edit bulk setters
  `SetColumnStyleSpecs`/`SetRowStyleSpecs`/`SetColumnStyleIndices`/
  `SetRowStyleIndices` for importers. Effective style resolution is cell
  override → row default → column default across `StyleSpecAt`, `CellStyle`,
  `EffectiveStyle`, `Display`, `ViewportCells`, protection, and formula metadata;
  defaults round-trip through CalcBin, undo state, xlsx `<col style>`/row `s`,
  ODS `table:default-cell-style-name`, and XLS ROW/COLINFO XF records, and
  `ClearFormats` clears defaults intersecting the cleared rectangle. Style edits
  (`SetCellStyleSpec`, `SetCellStyleSpecRect`, `ClearFormats`, and the
  column/row default setters) record a sparse `styleDelta` (changed cell
  overrides, column/row defaults, added/removed `styleSpecs`), and
  `ClearContents` records a sparse `cellDelta` with spill/array footprints plus
  a re-clear redo action, so undo records no longer hold full workbook-state map
  copies. Style edits are undoable, persist in `.calcbin`, and `.xlsx` write
  patches selected `<xf>` entries while appending supporting
  fonts/fills/borders/numFmts and dxf records without rewriting untouched
  styles.
- `NamedCellStyles()`, `NamedCellStyle(name)`, `SetNamedCellStyle(NamedCellStyle)`,
  `DeleteNamedCellStyle(name)`, `BaseStyleSpec(index)`/
  `SetBaseStyleSpec(index, spec)`, and `CellStyleLink(style)` (workbook and
  snapshot accessors where applicable)
  model imported `cellStyles`/`cellStyleXfs` and `apply*` inheritance. Linked
  cell style specs resolve inherited components; base-style edits propagate to
  linked styles; named-style and base-style modifications are undoable,
  persist in `.calcbin`, and patch `cellStyles`/`cellStyleXfs` in `.xlsx`.
- `Theme{Name, Colors}` — 12-slot SpreadsheetML theme palette (lt1, dk1, lt2,
  dk2, accent1..accent6, hlink, folHlink); `SetTheme(Theme) error` and
  `Theme() Theme` (plus snapshot `Theme`), `DefaultTheme()`,
  `Theme.ResolveColor(index, tint)`, `IndexedColor(index)`, and
  `ApplyColorTint(color, tint)` resolve imported style and conditional-format
  colors. Theme changes are undoable, persist in `.calcbin`, and preserved
  `.xlsx` theme parts stay verbatim.
- `SetSheetMeta(sheet, SheetMeta) error`, `SheetMeta(sheet) SheetMeta` —
  `SheetMeta` carries `Merges`, `ColWidths`, `RowHeights`, `HiddenRows`,
  `HiddenCols`, `FreezeRows`, `FreezeCols`, and `Protected`.
- `Merges(sheet) []MergeRange`
- `MergeCells(sheet, r1, c1, r2, c2) error` / `UnmergeCells(...) error` —
  merging validates non-overlap, clears non-anchor contents/styles, redirects
  public writes targeting any merged cell to the top-left anchor, and records
  `Merge`/`Unmerge` undo commands.
- `ColumnWidth(sheet, col) (float64, bool)`
- `RowHeight(sheet, row) (float64, bool)`
- `Freeze(sheet) (rows, cols uint32)`
- `SetRowHidden(sheet, row, hidden) error` / `RowHidden(sheet, row) bool` and
  `SetColHidden` / `ColHidden` — hidden metadata shifts with structural edits,
  marks formulas dirty, recalculates hidden-row/column `SUBTOTAL`/`AGGREGATE`
  options, and round-trips through `.xlsx` and `.calcbin`.
- `SetSheetVisibility(sheet, SheetVisibility) error`,
  `SheetVisibility(sheet) (SheetVisibility, bool)` — `SheetVisible`,
  `SheetHidden`, or `SheetVeryHidden`; at least one sheet must remain visible.
- `SetSheetProtected(sheet, on) error`, `SheetProtected(sheet) bool` — sheet
  protection rejects content/formula/style/structural edits on the sheet with
  `ErrSheetProtected`. With modeled `SheetProtectionOptions`, edits to unlocked
  cells and permitted operations are allowed, while locked cells and prohibited
  operations are rejected; without modeled options the legacy coarse-grained
  block applies.
- `SetWorkbookStructureProtected(on bool)`,
  `WorkbookStructureProtected() bool` — blocks `AddSheet`/`DeleteSheet` with
  `ErrWorkbookProtected`.
- `SheetProtectionOptions{Objects, Scenarios, FormatCells, FormatColumns,
  FormatRows, InsertColumns, InsertRows, InsertHyperlinks, DeleteColumns,
  DeleteRows, SelectLockedCells, SelectUnlockedCells, Sort, AutoFilter,
  PivotTables}` — per-permission protection flags mirroring OOXML
  prohibitions (a true flag prohibits that action).
  `DefaultSheetProtectionOptions()` returns Excel's defaults (all edit
  prohibitions true except `Objects`, `Scenarios`, `SelectLockedCells`, and
  `SelectUnlockedCells`).
  `SetSheetProtectionOptions(sheet, *SheetProtectionOptions) error` stores
  options (nil clears them); `SheetProtectionOptions(sheet)` and
  `Snapshot.SheetProtectionOptions(sheet)` return a copy or nil. Permission
  flags gate matching operations (`FormatCells`/`FormatColumns`/`FormatRows`,
  `InsertColumns`/`InsertRows`/`InsertHyperlinks`, `DeleteColumns`/`DeleteRows`,
  `Sort`, `AutoFilter`, `PivotTables`, `Objects`, `Scenarios`), and range edits
  (paste, clear, fill, move) require every destination cell to be unlocked.
- `SetWorkbookProtectionOptions(lockStructure, lockWindows, lockRevision bool)`
  and `WorkbookProtectionOptions() (structure, windows, revision bool)`;
  `Snapshot.LockWindows`/`LockRevision` expose the non-structure flags.
- Protection password helpers: `PasswordHash{Password, AlgorithmName,
  HashValue, SaltValue, SpinCount}`, `LegacyPasswordHash`,
  `PasswordHash.Verify`, `SetSheetProtectionPassword` /
  `SetSheetProtectionHash` / `VerifySheetPassword` /
  `SheetProtectionHash` (workbook and snapshot), and
  `SetWorkbookStructurePassword` / `SetWorkbookStructureHash` /
  `VerifyWorkbookStructurePassword` / `WorkbookStructureHash`.

Strings:

- `Intern(s) uint32`, `String(id) string`
- `SetMaxInternedBytes(limit int64)` — configure the interner byte ceiling
  (non-positive restores the 512 MB default).
- `InternedBytes() int64` — live interned string payload bytes.
- `InternedMemoryBytes() int64` — payload bytes plus estimated interner
  structural overhead.
- `SweepInterner() int` — reclaim strings not reachable from current cells,
  formulas, opaque formulas, still-live published snapshots, open undo groups,
  or undo/redo history, and prune stale compiled programs; returns the number
  of strings freed. `Calculate` performs the same sweep automatically
  before/after recalculation once bytes reach 85% of the ceiling; formula
  concatenation/literal/result strings exceeding the hard ceiling yield
  `#NUM!`.

### 10.3 Snapshot API

- `CellAt(coord)` — implements `formula.CellSource` (ghost cells read their
  spilled values).
- `FormulaText(coord) (string, bool)` — ghost cells are not formulas.
- `R1C1FormulaText(coord) (string, bool)` — R1C1 display of a formula cell
  converted relative to `coord`; `ReferenceStyle` carries the workbook's
  persisted reference-style preference.
- `FileName() string`, `SheetName(sheet uint16) string` — implement
  `formula.WorkbookInfoResolver` for `CELL("filename")`.
- `SpillRange(coord) (formula.RangeRect, bool)` — implements
  `formula.SpillResolver` for `#` references.
- `SpillBlocker(anchor) (cell.Coord, bool)` — blocking cell for a `#SPILL!`
  anchor from the snapshot's `SpillBlockers` map.
- `Display(coord)` / `DisplayWithOptions(coord, format.DisplayOptions)` —
  formatted display text plus structured format metadata.
- `DataTables` exposes installed what-if data tables by corner formula.
- `PivotTable(name) (PivotTable, bool)` and `Pivots` expose pivot models for
  `GETPIVOTDATA`.
- `CellStyle(coord) uint32`
- `NumberFormat(style) string`
- `CellLocked(coord)` and `FormulaHidden(coord)` report effective protection
  style flags (cells default to locked).
- `Theme` is the parsed workbook theme palette used for imported style and
  conditional-format color resolution.
- `SortStates` exposes modeled worksheet/table sort states; `SortState(sheet,
  table)` returns an individual copy.
- `Merges(sheet)`, `ColumnWidth`, `RowHeight`, `Freeze`
- `RowHidden(sheet, row)`, `ColHidden(sheet, col)`, `SheetProtected(sheet)`
- `SheetProtectionOptions(sheet)` and `SheetProtectionHash(sheet)` return the
  sheet's modeled options/hash.
- `Sheets` carries each sheet's `Visibility`; `StructureProtected`,
  `LockWindows`, `LockRevision`, and `WorkbookStructureHash()` report
  workbook-level protection state.
- `Spills` / `ArrayRefs` maps expose active spill and array-formula footprints.

Snapshots are copy-on-write: writers clone the tile map on mutation, and the
published snapshot remains readable without locking.

### 10.4 Serialization, viewport, and columnar APIs

**JSON-friendly payloads (`engine/serialize.go`):**

- `CellValueData{Kind, Number, Bool, Text, Error}` — resolved scalar cell value;
  string handles and error codes are converted to text.
- `CellUpdate{Sheet, Row, Col, Ref, Old, New}` —
  `Workbook.EncodePatch(Patch)` / `Snapshot.EncodePatch(Patch)` return
  `PatchUpdate{SchemaVersion, Epoch, DurationNs, DirtyCount, EvalCount, Cells}`
  with deterministic cell order and no interned/slab handles.
- `DisplayCell{Sheet, Row, Col, Ref, Value, Display, Meta}` —
  `Workbook.ViewportCells(sheet, r1, c1, r2, c2, opts)` and
  `Snapshot.ViewportCells(...)` return sparse row-major non-empty-or-styled
  cells in the inclusive range, with rendered display text and
  `format.SectionMeta`. Empty unstyled coordinates are omitted; invalid sheet/
  range arguments return errors. `format.FormatColor`, `SectionMeta`,
  `FormatMeta`, and `DisplayResult` carry JSON tags for the same transport.

**Columnar analytics (`columnar` package):**

- `Kind`: `KindNumber` (float64), `KindBool`, `KindString`.
- Builders: `NewNumberBuilder`, `NewBoolBuilder`, `NewStringBuilder` with
  `AppendNumber`/`AppendBool`/`AppendString`, `AppendNull`, `Len`, `Build`.
- `Column`: immutable named column; `Name`, `Kind`, `Len`, `NullCount`,
  `IsNull(row)` (out-of-range is null), `Number`/`Bool`/`String(row) (value, ok)`,
  `Sum`/`Min`/`Max`/`Mean` (numeric, `ok=false` when empty/non-numeric),
  `Count` (non-null count).
- `Table`: `NewTable(name, columns...)` (validated equal lengths/non-empty
  unique names), `Name`, `WithName`, `Len`, `NumColumns`, `Columns`, `Names`,
  `Column(name)`; `Select(names...)`, `Filter(pred)`, `Take(indices)`
  (duplicate indices allowed, out-of-range errors), `SortBy(name, desc)`
  (stable, nulls last), `GroupBy(keys, aggs)`.
- `Aggregate{Func, Column, Name}` and `AggregateFunc`:
  `AggCount` (non-null count, or row count when `Column==""`), `AggSum`,
  `AggMin`, `AggMax`, `AggMean`. Group results preserve first-seen row order
  and key column types/nulls; numeric aggregates skip nulls and yield null for
  all-null groups.
- Engine bridges (`engine/columnar.go`):
  `Snapshot.ColumnarTable(sheet, r1, c1, r2, c2, headers)` infers per-column
  type (numbers only → number, bools only → bool, mixed/error/empty-only →
  string; empty cells become nulls; numbers/bools/errors render as strings in
  string columns) and names the table after the sheet; nil headers use
  `A..` column letters.
  `Snapshot.ColumnarTableFromTable(name)` converts a named Excel table's data
  rows (excluding header/totals rows) using its column names and table name.
- Stored columnar tables (`Workbook.SetColumnarTable`,
  `DeleteColumnarTable`, `ColumnarTableByName`, `ColumnarTables`; snapshot
  `ColumnarTables` and `ColumnarTableByName`): named immutable
  `*columnar.Table` values keyed case-insensitively, reject collisions with
  Excel tables, mark formulas dirty on change, are undoable, and are exposed
  in snapshots. Formulas address them through structured references
  (`Table[Column]`, `Table[[#Headers],[Column]]`, `Table[[#All]]`, column
  ranges, and bare table names) and `TABLEJOIN` via
  `formula.ColumnarTableResolver`; columnar tables have no totals row or
  sheet coordinates, so `[#Totals]` is `#REF!` and `[@Column]` is `#VALUE!`.
  Persisted by `.calcbin` and by a modeled `xl/columnarTables.xml` `.xlsx`
  part (workbook relationship plus content-type override) that preserves
  column kinds, nulls, and strings and is consumed/regenerated on round-trip.

---

## 11. XLSX I/O (`xlsx`)

Entry points:

- `Open(path) (*engine.Workbook, error)`
- `Read(readerAt, size) (*engine.Workbook, error)`
- `Save(wb, path) error`
- `Write(wb, writer) error`
- `Marshal(wb) ([]byte, error)`

### 11.1 Supported on read/write

- Multiple worksheets and sheet order.
- Cell values: numbers, inline strings, shared strings, booleans, errors.
- Formulas, with cached values.
- Array formulas (`t="array"`, `ref="A1:C3"`) are imported as fixed CSE
  footprints via `Workbook.SetArrayFormula`, unless the cell's `cm` metadata
  resolves to an `XLDAPR` `fDynamic="1"` record in `xl/metadata.xml`; dynamic
  array anchors are then restored via `SetFormula` and their cached ghost cells
  are skipped so they re-spill dynamically. On write, dynamic spill anchors
  emit `xl/metadata.xml`, a workbook metadata relationship, content-type
  override, and `cm` indices alongside `t="array"`/`ref` so spilled footprints
  round-trip as dynamic arrays. Re-setting an imported legacy CSE anchor via
  `SetFormula` promotes it to dynamic-array semantics and removes the fixed
  footprint.
- Shared formulas (`t="shared"`, `si` groups): slave formulas are translated
  from the master by relative-reference shifting, including masters that
  appear after their slaves; readers expand groups into canonical per-cell
  formulas. On write, groups are planned over horizontal/vertical runs and 2D
  rectangular blocks of relative-translation-equivalent formulas, emitted only
  when serialized size shrinks. Worksheet parts are decoded with a streaming
  `encoding/xml` token reader (rows/cells/metadata in one pass for shared
  masters, metadata, and dynamic anchors; a second pass applies cells), so the
  reader never materializes the full sheet DOM, and table parts are registered
  from the same pass.
- `<calcPr calcMode="manual|auto|autoNoTable"/>` maps to
  `Workbook.SetCalcMode`/`CalcMode`; `<calcPr iterate="1"
  iterateCount="..." iterateDelta="..."/>` maps to
  `Workbook.SetIterative`/`Iterative`; `<calcPr precisionAsDisplayed="1"/>`
  maps to `Workbook.SetPrecisionAsDisplayed`/`PrecisionAsDisplayed`;
  `<calcPr refMode="R1C1"/>` maps to `Workbook.SetReferenceStyle` (written
  back only for `ReferenceStyleR1C1`); all are written back on save.
- Workbook-scoped defined names (including `LAMBDA(` named functions) are
  loaded before worksheet cell formulas so formulas calling lambda-valued names
  compile as live formulas rather than opaque fallbacks; forward references
  among defined names resolve at calculation time.
- Unsupported formulas are preserved as opaque formulas (raw formula text plus
  cached value) instead of being replaced by values; they survive save/reload
  and report as formulas via `FORMULATEXT`/`ISFORMULA`. Import validates
  formulas strictly against the current built-ins and defined names, so
  formulas with unknown external functions keep their cached values as opaque
  formulas. Unresolvable shared groups still fall back to cached values.
- Rich-text shared strings and inline strings (`<r><rPr>…` runs) preserve their
  raw run XML per cell through read/write; plain overwrites clear run metadata.
- Original table XML (`xl/tables/*.xml`) is retained in
  `PackageExtras.TableXML` and written back with `id`, `ref`, `name`,
  `displayName`, and header/totals attributes patched from the live table, so
  table styles, AutoFilter state, calculated-column formulas, and other
  metadata survive range edits.
- `_xlfn.`/`_xlws.` prefixed function names and `@` implicit intersection in
  imported formulas.
- `<workbookPr date1904="1"/>` (workbook date system).
- `<definedNames>` with workbook and sheet-local scope (`localSheetId`).
- Table definitions (`<tableParts>`, worksheet relationship parts, and
  `xl/tables/*.xml`) with name, range, header/totals rows, and column names.
- OOXML what-if data tables: `<f t="dataTable">` (`ref`, `dt2D`, `dtr`,
  `r1`, `r2`) on the body top-left cell maps to engine `DataTable` metadata
  (corner formula and row/column input cells) and is written back on save.
  Body cells load as cached values (preserved in manual mode, recalculated on
  `CalcAuto` load or refresh) and are not formula cells for `FormulaText`.
- Named scenarios: worksheet `<scenarios>`/`<scenario>`/`<inputCells>` blocks
  (name, locked/hidden, user, comment, typed input values) map to engine
  `Scenario` metadata and are written back in OOXML schema order; cross-sheet
  scenarios also round-trip through the custom `xl/scenarioModels.xml` part.
- Pivot table models: workbook `<pivotCaches>` definitions/records and
  worksheet pivot-table definitions (via workbook/sheet relationships) are
  loaded into engine `PivotTable` models for `GETPIVOTDATA` (with parsed
  `PivotSource` ranges and optional refresh/calculated fields). When every
  imported pivot and cache parses, their source parts and `<pivotCaches>` are
  consumed and regenerated from the models on write (with duplicate names
  disambiguated and cache IDs allocated without collisions); malformed or
  unsupported pivots remain preserved verbatim.
- Data validations (`<dataValidations>`/`<dataValidation>` with `sqref`,
  type/operator/allowBlank/showDropDown/imeMode/error-style attributes,
  prompts/messages, and `<formula1>`/`<formula2>`) map to engine
  `DataValidation` rules and are written back in schema order. OOXML
  `type="none"` maps to engine `any`, whole-column/whole-row `sqref` values
  (`A:A`, `1:1`) and multi-range `sqref` lists import into rectangle rules,
  custom formulas normalize between OOXML formula text and engine `=` syntax,
  and every validation type/operator plus prompt/error UI metadata
  round-trips.
- Workbook-scoped defined names whose formula is a `LAMBDA(` named function
  restore as engine `NamedFunction` metadata; `definedName/@comment` metadata
  round-trips for descriptions.
- Worksheet `threadedComment` relationships parse into `ThreadedComment` models
  with authors resolved from `xl/persons/person.xml`; the shared persons part
  stays preserved and is merged on write. Imported legacy fallback notes at
  threaded cells (matching the thread root text or Excel's
  `[Threaded comment]` compatibility disclaimer) are suppressed rather than
  imported as duplicate legacy notes, while genuine legacy notes are preserved.
- Worksheet and chart-sheet chart drawings parse into `Chart` models for
  supported chart types (column/bar/line/area/pie/doughnut/scatter; literal
  series names set `ChartSeries.NameLiteral`, chart-sheet models set
  `Chart.ChartSheet`, and scatter models preserve `ScatterStyle`); sidecar
  `chartStyle`/`chartColorStyle` parts are consumed rather than modeled, and
  unsupported chart types remain verbatim in `PackageExtras`.
- Imported `xl/styles.xml` records parse into `CellStyleSpec` via
  `StyleSpec`/`StyleSpecAt` (font names, bold/italic/underline/strike,
  super/subscript `vertAlign`, fill patterns with fg/bg colors, diagonal
  borders and `diagonalUp`/`diagonalDown`, alignment `textRotation`/`indent`/
  `shrinkToFit`, and `<protection locked="0" hidden="1"/>` flags), resolving
  RGB, theme+tint, indexed, and custom `<colors><indexedColors>` palette colors
  from the parsed workbook theme while preserving theme/indexed references in
  `ColorRef` fields on fonts, fills (fg and bg), and borders. `cellStyles`
  names, `cellStyleXfs` base definitions, and cell-xf `xfId`/`apply*` flags
  model style inheritance and are exposed through `NamedCellStyles`,
  `BaseStyleSpec`, and `CellStyleLink`; base-style edits propagate through
  inherited component groups.
- `xl/theme/theme1.xml` parses DrawingML `clrScheme` entries (`srgbClr` and
  `sysClr`, including `lastClr`) into the `Theme` palette using SpreadsheetML
  theme-index order; untouched theme parts round-trip verbatim, `SetTheme`
  changes update an existing theme part in place, and new workbooks with an
  authored theme emit a generated theme part plus its relationship/content type.
- Conditional-format `dxf` font/fill colors and color-scale/data-bar colors
  resolve the same RGB/theme+tint/indexed palette forms.
- The custom `xl/sheetsModels.xml` part (workbook relationship + content-type
  override) parses into `FilterView`s, `RenderHint`s, and protected-range actor
  metadata; read consumes/removes the part and write regenerates it
  deterministically when those models are present.
- The custom `xl/relationalModels.xml` part (workbook relationship + content-type
  override) parses into `Relationship`s, `JoinSpec`s, and `ReportSpec`s; read
  resolves chained join dependencies in any XML order before reports, consumes/
  removes the part, and write regenerates it only when relational models exist.
- The custom `xl/scenarioModels.xml` part (workbook relationship + content-type
  override) parses cross-sheet scenarios with sheet-indexed typed inputs and
  metadata; read consumes/removes the part and applies it after sheet loading,
  and write regenerates it only when cross-sheet scenarios exist.
- Worksheet and table `<sortState>` elements parse into `SortState`/`SortCondition`
  models (worksheet-level and table-part sort states); unmodeled raw XML is
  preserved verbatim.
- `xl/styles.xml` (preserved verbatim unless a style edit patches selected
  entries).
- Per-cell style indices (`s` attribute).
- Number-format codes per style index (custom `numFmt` plus built-in ids).
- Cell style application via `Workbook.SetCellStyle`.
- Merged-cell ranges.
- Custom column widths.
- Custom row heights (for rows that contain cells).
- Hidden rows/columns (`hidden="1"` on `<row>`/`<col>`) including hidden rows
  without cell elements.
- Sheet visibility (`<sheet state="hidden"|"veryHidden">`).
- Frozen panes (`<pane state="frozen">`).
- Sheet and workbook protection flags (`<sheetProtection sheet="1"/>`,
  `<workbookProtection lockStructure="1"/>`) plus per-permission sheet
  prohibitions (`objects`, `scenarios`, `formatCells`, `formatColumns`,
  `formatRows`, `insertColumns`, `insertRows`, `insertHyperlinks`,
  `deleteColumns`, `deleteRows`, `selectLockedCells`, `selectUnlockedCells`,
  `sort`, `autoFilter`, `pivotTables` mapped to `SheetProtectionOptions`) and
  workbook `lockWindows`/`lockRevision` flags; legacy 16-bit hashes
  (`password`/`workbookPassword`) and modern algorithm/salt/spin hashes
  (`algorithmName`/`hashValue`/`saltValue`/`spinCount` and workbook-prefixed
  equivalents); `PasswordHash.Verify`, `SetSheetProtectionPassword`/
  `SetSheetProtectionHash`/`VerifySheetPassword`, and
  `SetWorkbookStructurePassword`/`SetWorkbookStructureHash`/
  `VerifyWorkbookStructurePassword` model and verify them.
- OOXML text escaping: `_xHHHH_` escape sequences (including `_x005F_`
  literal-underscore escaping) are decoded on read and encoded on write for
  shared strings, inline strings, `t="str"` results, formulas, and defined
  names; whitespace in `<t>` is preserved and emitted with
  `xml:space="preserve"`.
- Unknown ZIP part pass-through: parts outside the generated core are read
  verbatim into `PackageExtras.Parts` (charts, drawings, comments, VBA, theme,
  core/app properties, pivot tables, external links, etc.), along with their
  content-type defaults/overrides, root/workbook/sheet relationships
  (preserving original IDs and `TargetMode`), and raw unknown worksheet/workbook
  child elements (`<conditionalFormatting>`, `<dataValidations>`,
  `<hyperlinks>`, `<drawing>`, `<sheetPr>`, `<extLst>`, …).
- `calcChain.xml` is ignored on load and omitted on save (`fullCalcOnLoad="1"`
  lets Excel regenerate it).

### 11.2 Writer behavior

- Writes inline strings (not a shared-string table) with `xml:space="preserve"`.
- Writes formulas without the leading `=` and includes cached values when
  present. Translation-equivalent formula runs along rows or columns are
  compressed into `t="shared"` groups (master carries `ref`/`si` and text,
  slaves carry `si` only) whenever the estimated serialized size shrinks;
  array and opaque formulas are never grouped. Dynamic-array and CSE anchors
  are written as `<f t="array" ref="...">` using the active footprint.
- Restores Excel future-function prefixes on write (`_xlfn.` and
  `_xlfn._xlws.` via `formula.RestoreFuturePrefixes`) without double-prefixing
  formulas that already carry them.
- Writes imported `styles.xml` content without rewriting untouched entries;
  appends authored style specs (fonts/fills/borders/numFmts/cellXfs),
  conditional-format `dxf` records, and supporting records for edited imported
  styles, and patches selected existing `<xf>` entries in place; otherwise emits
  a minimal default stylesheet. Existing dxf records are matched using the
  snapshot theme so preserved theme-colored rules do not duplicate; resolved
  theme/indexed colors from edited styles are emitted as RGB records.
- Emits `s` attributes only for non-default styles.
- Writes layout metadata in OOXML schema order: `sheetPr` (preserved),
  `sheetViews`, `cols`, `sheetData`, `mergeCells`, preserved mid-sheet
  elements, `sortState`, `protectedRanges`, `conditionalFormatting`,
  `tableParts`, preserved `<extLst>`. Modeled worksheet/table sort states emit
  `sortState`/`sortCondition` elements and table XML regeneration/patching
  carries table sort states; preserved raw sort-state XML is kept when unmodeled.
- Emits modeled conditional-formatting rules (cell/text/expression, top/bottom
  N and percent, above/below average with stdDev, duplicate/unique, blanks/
  errors, color-scale, data-bar, icon-set, and time-period rules with `dxfId`
  references), protected ranges (including `securityDescriptor`), auto-filters
  (list/custom/top10/dynamic/color/icon shapes with color-filter dxfs and button
  attributes), hyperlinks, comments/VML/legacyDrawing, chart
  drawings/charts (including parsed imported worksheet charts), and print/page
  setup elements when present, replacing preserved raw equivalents; unsupported
  raw elements stay verbatim.
- Writes `xl/threadedComments/threadedCommentN.xml` parts and a shared
  `xl/persons/person.xml` (merged into preserved person parts) with worksheet
  `threadedComment` relationships and content types. Sheets with threaded
  comments also emit legacy `commentsN.xml` + `vmlDrawingN.vml` fallback notes
  and one `legacyDrawing` element from thread roots (earliest entry for
  reply-only cells; explicit legacy notes win on collision), merged with legacy
  comment plans on the same sheet.
- Scans formula-bearing snapshot text for external workbook references and
  writes `xl/externalLinks/externalLinkN.xml` parts, workbook
  `<externalReferences>` entries, workbook/external-link relationships, and
  content types; parts include `<sheetDataSet>` cached rows/cells for matching
  `ExternalBookCache` entries (extending `sheetNames` with cache-only sheets).
  Existing external-link parts stay verbatim and new references are merged into
  a preserved `<externalReferences>` element. On read, cached `sheetDataSet`
  values from external-link parts are imported into the workbook's external
  book caches.
- Writes authored and modeled imported pivot tables with a worksheet source as
  pivot table/cache definition/cache records parts plus workbook `pivotCaches`
  and relationships (imported pivot sources/cache IDs regenerate from models);
  table calculated columns (`calculatedColumnFormula`) and styles
  (`tableStyleInfo`) are patched or regenerated from modeled table metadata.
- Writes table definitions to `xl/tables/tableN.xml` with matching worksheet
  relationship parts and `[Content_Types].xml` overrides, allocating fresh
  relationship IDs that avoid collisions with preserved relationships. Preserved
  source table XML is patched for range/name/id/header/totals changes and only
  regenerated when the column model or modeled table metadata no longer matches.
  Schema constraints and outgoing table relationships are emitted as a
  deterministic `<extLst>` extension (`urn:calc-go-engine:table:1`) inside the
  table part when present, and read restores them (deferring table-embedded
  relationships until all sheets register, with malformed metadata falling back
  to an unconstrained table).
- Writes modeled filter views, render hints, and protected-range actor metadata
  to the custom `xl/sheetsModels.xml` part (workbook relationship and
  content-type override) only when such models are present; read consumes and
  removes the part before extras preservation and merges protection metadata
  onto standard `<protectedRanges>` entries. Desktop Excel ignores the custom
  part.
- Writes modeled relationships, joins, and reports to the custom
  `xl/relationalModels.xml` part (workbook relationship and content-type
  override) only when relational models are present; read consumes and removes
  the part before extras preservation, resolves chained join dependencies in
  any XML order, and normalizes report specs through `SetReport`.
- Writes cross-sheet scenarios to the custom `xl/scenarioModels.xml` part
  (workbook relationship and content-type override) only when such scenarios
  exist, while single-sheet scenarios stay in worksheet `<scenarios>` groups;
  read consumes and removes the part before extras preservation and applies it
  after sheet loading. Desktop Excel ignores the custom part.
- Writes opaque formulas as ordinary `<f>` elements with their cached values and
  preserves rich-text runs verbatim inside `<is>` elements.
- Emits style-only empty cells as `<c r="..." s="..."/>` so styled blank cells
  survive round-trip.
- Re-emits preserved `PackageExtras` parts, content types, and relationships
  verbatim; generated parts win on name collisions.

### 11.3 Not handled

- Generated `.xlsx` files author `xl/externalLinks` parts for newly referenced
  workbooks and merge them with preserved links; cached `sheetDataSet` values
  are written from `ExternalBookCache` entries, while preserved external-link
  parts remain verbatim (their cached data is imported on read). External
  references resolve through a host `ExternalRefResolver` or cached sheet data
  and return `#REF!` when neither is available; Excel may prompt to relink when
  the referenced workbook is absent.
- Pivot output/layout editing: pivot caches/definitions load into engine
  `PivotTable` models and support source refresh, calculated fields, grid
  computation, headless layout/field editing (`SetPivotLayout`), rendered output
  cells in the modeled rectangle (`RenderPivot`), and authored chart creation
  from rendered grids (`CreatePivotChart`); interactive drag/drop pivot UI and
  live chart rendering remain outside the engine.
- Conditional formatting and protected ranges are modeled, evaluated, and
  persist in `.calcbin`; `.xlsx` round-trips modeled rules (including icon sets
  and time periods), protected ranges (name, range, password hash,
  `securityDescriptor`), and full actor metadata through the custom
  `xl/sheetsModels.xml` part, while preserving unknown rule types/extensions and
  malformed XML verbatim.
- External-data functions require a host resolver (no network I/O) and render
  hints require host rendering; hints persist in the custom
  `xl/sheetsModels.xml` part but are not interpreted by Excel.
- Per-sheet scenario groups in `.xlsx` cover single-sheet scenarios, while
  cross-sheet scenarios round-trip through the custom `xl/scenarioModels.xml`
  part (desktop Excel ignores the custom part). Data-table formulas round-trip
  as metadata and are recomputed by the engine, not by Excel-specific array
  semantics.
- Style editing covers the modeled `CellStyleSpec` fields (fonts including
  name/strike/vertical-align, fill patterns and foreground/background colors,
  borders including diagonal, alignment/wrap/rotation/indent/shrink-to-fit,
  number formats, protection), named `cellStyles`, `cellStyleXfs` base styles,
  and cell-xf `apply*` inheritance flags; imported RGB/theme+tint/indexed
  colors resolve through the `Theme` palette on read and preserve
  theme/indexed `ColorRef` references through edits, while truly unsupported
  stylesheet sections/extensions (font families/schemes, gradients,
  `tableStyles`/`dxfs`/`extLst`) stay untouched rather than round-tripping
  through the model. `SetTheme` changes update or generate
  `xl/theme/theme1.xml`; untouched imported theme parts remain verbatim.
- Hidden rows/columns and outline levels are modeled (outline levels/collapsed
  flags round-trip; hidden-row metadata can be materialized from filter views
  and auto-filters). Layout/print modeling covers the documented subset;
  chart-sheet and sidecar-style chart parts are modeled and regenerated, while
  sidecar style/color visuals are consumed rather than modeled.
- Charts supported by `SetChart` (column/bar/line/area/pie/doughnut/scatter with
  titles, categories, series references/literal names, grouping, legend
  placement/omission, data labels, axis titles, scatter style, chart-sheet
  placement, and doughnut hole size) also parse from imported worksheet and
  chart-sheet drawings into `Chart` models and regenerate on save; unsupported
  chart types or malformed chart parts stay verbatim. Pivot layout parts are
  generated for pivots with a worksheet `Source` or cached `Records`/join source,
  and imported pivot definitions/caches parse into models (including worksheet
  source ranges) and regenerate; unsupported or malformed pivot parts stay
  verbatim and interactive layout/rendering UI remains outside the engine.
- Legacy comments generate `.xlsx` comments/VML parts; threaded comments are
  modeled separately (`ThreadedComment`, `xl/threadedComments` +
  `xl/persons/person.xml`) and also generate legacy comments/VML fallback notes
  from thread roots for older readers (replies remain threaded-only). Fallback
  notes are suppressed on read matching root text or Excel's compatibility
  disclaimer. VML rendering and interactive note UI remain outside the engine.
  Hyperlinks support one cell per
  link with external/internal targets, tooltip, and display text. AutoFilter
  covers list, comparison, top10, dynamic, color, and icon filter shapes;
  unknown/malformed filter shapes (`dateGroupItem`, `extLst`) stay verbatim.
- `GROUPBY`/`PIVOTBY` accept a `LAMBDA` aggregate and support optional
  `field_headers` (truthy numeric/boolean); multi-field PIVOTBY row/column
  labels are joined with `" | "`. Empty PIVOTBY intersections remain blank.
- Table styles, filter/sort state, unknown extensions, and other table metadata
  beyond the definition are preserved when the source table XML's columns and
  modeled schema/relationship metadata still match the live table; changing
  columns or schema/relationships via `SetTable` falls back to generated table
  XML (which drops unknown extension elements). Structural edits patch the
  preserved table `ref`.
- Row heights on completely empty rows.
- Number formats are exposed per style index but not applied automatically when
  reading cell values.
- Preserved raw sheet XML relies on the original relationship IDs staying in
  the preserved sheet relationship list. The writer keeps those IDs and
  allocates generated sheet relationship IDs (tables, comments/VML, threaded
  comments, hyperlinks, charts, pivot tables) avoiding preserved and previously
  allocated IDs. Preserved raw elements that reference relationships consumed by
  modeled parts (for example comments/VML, threaded comments, chart drawings, or
  table relationships) are not rewritten and may become dangling; such content
  should be modeled or left as unknown elements whose relationships remain
  preserved.
- Workbook-level unknown XML elements are emitted before `<sheets>` except
  `<extLst>` (emitted after `<calcPr>`), which may reorder uncommon elements
  that the workbook model does not understand.

---

## 12. Number and date formatting (`pkg/format`)

Package purpose: render spreadsheet values with Excel number formats.

### 12.1 Entry points

- `General(x) string`
- `Number(x, pattern) (string, error)`
- `NumberWidth(x, pattern, width) (string, error)`
- `Date(serial, pattern) (string, error)`
- `DateLocale(serial, pattern, loc) (string, error)`
- `DateLocaleSystem(serial, pattern, loc, sys) (string, error)`
- `Text(s, pattern) (string, error)`
- `IsDatePattern(pattern) bool`
- Unified display/format metadata API:
  - `ParseFormatMeta(pattern) (FormatMeta, error)` —
    `FormatMeta{Pattern, General, Sections}` and per-section
    `SectionMeta{Index, Kind, Condition, Color, FillChar, FillBefore,
    Padding}` (`FormatColor{Name, Index}`); captures colors, accounting
    padding/fill, conditional-section conditions, and section kind.
  - `CompileFormat(pattern) (*CompiledFormat, error)` /
    `CompileFormatCached(pattern) (*CompiledFormat, error)` — immutable parsed
    formats; the cached variant uses a bounded LRU (default 256 entries,
    `SetCompiledFormatCacheSize`, `ClearCompiledFormatCache`,
    `CompiledFormatCacheStats`).
  - `DisplayNumber(x, pattern, DisplayOptions) (DisplayResult, error)` /
    `DisplayText(s, pattern) (DisplayResult, error)` (and methods on
    `CompiledFormat`) — return `DisplayResult{Text, Meta, Format}`.
    `DisplayOptions{Width, Locale, DateSystem, Decimal, Thousands}` controls
    width-aware fill, localized date names, and locale decimal/grouping
    separators (including inside currency formats).

### 12.2 General

- At most 15 significant digits.
- Switches to scientific notation when the decimal exponent is below -4 or at
  least 11.
- Scientific output keeps 6 significant digits with trailing zeros stripped.
- Negative zero renders as `"0"`.
- NaN/infinity render as `"#NUM!"`.

### 12.3 Number formats

`Number` supports:

- Up to four sections: positive; negative; zero; text.
- Conditional sections (`[>=1000]`, etc.).
- Literals, escapes, and colors.
- Currency symbols.
- Fixed decimals and required digits.
- Thousands grouping.
- Trailing-comma scaling (divide by 1000 per comma).
- Percent scaling.
- Scientific notation.
- Fractions (`# ?/?`, `# ??/??`, fixed denominators).
- Fill/skip placeholders (`*`, `_`).
- Width-aware `*` fill via `NumberWidth`.
- Automatic delegation to `Date` for date/time patterns.

### 12.4 Date formats

Supported tokens:

- `yyyy`, `yy`
- `m`, `mm`, `mmm`, `mmmm`, `mmmmm`
- `d`, `dd`, `ddd`, `dddd`
- `h`, `hh`
- `m`/`mm` as minutes when adjacent to an hour/second token
- `s`, `ss`
- fractional seconds (`.0`, `.00`, …)
- `AM/PM`, `A/P`
- elapsed `[h]`, `[m]`, `[s]`
- CJK weekday tokens `aaa` (short) and `aaaa` (long) when a CJK locale or
  `[$-411]`/`[$-804]`/`[$-404]`/`[$-412]` LCID tag is active
- Japanese era tokens `g`/`gg`/`ggg` (era name) and `e` (era year) when the
  `[$-1010411]` or `[$-411]` Japanese tag, or `Locale.Calendar =
  CalendarJapanese`, is active (Reiwa, Heisei, Showa, Taisho, Meiji)

Behavior:

- Quoted text, escapes, and colors are handled like numeric formats.
- Negative or out-of-range serials render as `"#####"`.
- 1900 and 1904 epochs are supported.
- Localized month/weekday/AM-PM names via `Locale`, overridden by LCID tags in
  the pattern: `[$-409]` English, `[$-407]` German, `[$-40C]` French,
  `[$-40A]` Spanish, `[$-410]` Italian, `[$-416]` Portuguese, `[$-413]` Dutch,
  `[$-419]` Russian, `[$-422]` Ukrainian, `[$-415]` Polish, `[$-41F]` Turkish,
  `[$-41D]` Swedish, `[$-414]` Norwegian, `[$-406]` Danish, `[$-40B]` Finnish,
  `[$-405]` Czech, `[$-408]` Greek, `[$-40D]` Hebrew, `[$-401]` Arabic,
  `[$-40E]` Hungarian, `[$-418]` Romanian, `[$-421]` Indonesian,
  `[$-42A]` Vietnamese, `[$-439]` Hindi, `[$-411]` Japanese, `[$-804]` Chinese
  Simplified, `[$-404]` Chinese Traditional, `[$-412]` Korean.
- `[$-F800]`/`[$-F400]` expand to the system long-date/time patterns.
- Extended `[$-xxyyzzzz]` LCIDs select native digits (`xx`, e.g. `02`
  Arabic-Indic, `03` Extended Arabic-Indic, `0D` Thai), calendar (`yy`: `03`
  Japanese, `04` Taiwan/ROC, `05` Korean Tangun, `06` Hijri, `07` Thai, `08`
  Hebrew; Gregorian variants `00`/`01`/`02`/`09`/`0A`/`0B`), and locale
  (`zzzz`), with leading-zero groups omitted as Excel writes them.
- `[$-1070000]` renders the arithmetic Islamic (Hijri) calendar with
  transliterated month names (Arabic Hijri month names for Arabic LCIDs);
  `[$-41E]` renders the Thai Buddhist calendar (Gregorian year + 543) with Thai
  month/weekday names; Taiwan/ROC subtracts 1911 from the Gregorian year and
  Korean Tangun adds 2333; Hebrew uses the arithmetic Hebrew calendar with
  leap-month (Adar I/Adar II) names. `Locale.Calendar` selects
  `CalendarGregorian`, `CalendarHijri`, `CalendarThai`, `CalendarJapanese`,
  `CalendarTaiwan`, `CalendarKorean`, or `CalendarHebrew` without a format tag.
- `B1`/`B2` prefixes at the start of a date format select Gregorian/Hijri
  rendering (`B2yyyy-mm-dd`).
- Unsupported non-Gregorian calendar IDs (for example `[$-1080000]`) or
  unsupported lunar codes return an error, which `TEXT()` surfaces as
  `#VALUE!`.

### 12.5 Text section

`Text` uses the fourth section of a format; `@` is replaced by the value.
Formats without a fourth section return the value unchanged.

### 12.6 Structured metadata and compiled-format cache

`ParseFormatMeta`/`CompileFormat` expose colors (`[Red]`, `[ColorN]`),
accounting padding (`_x` count), fill tokens (`*c` character and prefix/suffix
orientation), conditional-section expressions, and section kinds. `DisplayNumber`
and `DisplayText` return both rendered text and metadata, honor
`DisplayOptions.Decimal`/`Thousands` for locale currency/number grouping, and
use `DisplayOptions.Width` for `*` fill. The compiled-format LRU cache stores
parsed `*CompiledFormat` values in insertion-order LRU form with a configurable
capacity (default 256).

### 12.7 Locale and input separators

`Locale` fields: `Months`, `MonthsAbbr`, `Weekdays`, `WeekdaysAbbr`, `AM`,
`PM`, `CJK` (enables `aaa`/`aaaa` weekday tokens), and `Calendar`. Zero-valued
fields fall back to English. Built-in tables: `English` (default), `German`,
`French`, `Spanish`, `Italian`, `Portuguese`, `Dutch`, `Russian`, `Ukrainian`,
`Polish`, `Turkish`, `Swedish`, `Norwegian`, `Danish`, `Finnish`, `Czech`,
`Greek`, `Hebrew`, `Arabic`, `Hungarian`, `Romanian`, `Indonesian`,
`Vietnamese`, `Hindi`, `Japanese`, `Chinese`, `ChineseTraditional`, `Korean`,
`Thai`, and `Hijri`. Display calendars: `CalendarGregorian`, `CalendarHijri`,
`CalendarThai`, `CalendarJapanese`, `CalendarTaiwan`, `CalendarKorean`, and
`CalendarHebrew`.

`InputLocale` fields: `Decimal`, `Thousands`, `ArgSep`, `ArrayColSep`,
`ArrayRowSep`, `CurrencySymbol`, `CaseLocale`, `DateOrder` (`MDY`/`DMY`/`YMD`),
`DateSep`, `TimeSep`, `Locale` (localized month/weekday/AM-PM names for date
parsing), `FuncAliases` (localized function/boolean aliases to canonical
English names), and `ErrorAliases` (localized error literals to canonical
en-US, e.g. `#WERT!`→`#VALUE!`, `#¡VALOR!`→`#VALUE!`). `WithDefaults` fills
zero-valued fields (canonical en-US for point decimals, `DateOrderMDY`, `/`
date separator, `:` time separator, and English `Locale` names; comma-decimal
locales default to `;` argument, `\` array-column, and `;` array-row
separators). Samples:

- `InputEN` — `.` decimal, `,` thousands, `,` arg sep, `,` array col, `;`
  array row, `$` currency, `en-US`, MDY `/` dates, English names
- `InputDE` — `,` decimal, `.` thousands, `;` arg sep, `\` array col, `;` array
  row, `€` currency, `de-DE`, DMY `.` dates, German names, German
  function/boolean aliases (`SUMME`→`SUM`, `WENN`→`IF`, `WAHR`→`TRUE`,
  `KGRÖSSTE`→`LARGE`, …), and localized error literals (`#WERT!`→`#VALUE!`,
  `#BEZUG!`→`#REF!`, `#ZAHL!`→`#NUM!`, `#NV`→`#N/A`, `#ÜBERLAUF!`→`#SPILL!`)
- `InputFR` — `,` decimal, space thousands, `;` arg sep, `\` array col, `;`
  array row, `€` currency, `fr-FR`, DMY `/` dates, French aliases (`SOMME`→`SUM`,
  `SI`→`IF`, `VRAI`→`TRUE`, `PLAFOND`→`CEILING`, …), and localized error
  literals (`#VALEUR!`→`#VALUE!`, `#NOM?`→`#NAME?`, `#NOMBRE!`→`#NUM!`)
- `InputES`/`InputIT`/`InputPT`/`InputNL` — comma-decimal es-ES/it-IT/pt-BR/
  nl-NL tables with DMY dates (NL uses `-`), Spanish/Italian/Portuguese/Dutch
  names and aliases (`SUMA`/`SOMMA`/`SOMA`/`SOM`→`SUM`, `VERDADERO`/`VERO`/
  `VERDADEIRO`/`WAAR`→`TRUE`, …), and localized error literals

`formula.TranslateLocalized`, `formula.ParseLocalized`, and
`formula.ToLocalized` convert formula text between canonical en-US and
localized input syntax, including localized error literals. `NUMBERVALUE`
omitted separators, `VALUE` currency prefixes and date/time text, and
locale-aware `UPPER`/`LOWER`/`PROPER` casing use the active `InputLocale`.
`DATEVALUE`/`TIMEVALUE`/`VALUE` accept localized numeric date order and
separators, localized month/weekday names and abbreviations, locale AM/PM
markers (including prefix markers such as `午前`/`午後`), and localized
fractional-second decimals. Casing performs full Unicode uppercase expansions
(`ß`→`SS`, `ﬀ`/`ﬁ` ligatures, Armenian ligature), Greek final sigma `ς` and
locale accent stripping, full lowercase of `İ` (`i` + combining dot) outside
Turkish/Azerbaijani, and Turkish/Azerbaijani dotted/dotless I rules.

`DateSystem`: `Date1900` or `Date1904`.

---

## 13. Internal helpers

### 13.1 `internal/xdate`

- `System`: `Sys1900`, `Sys1904`.
- Constants: `MaxSerial = 2,958,465`, `Offset1904 = 1,462`,
  `MaxSerial1904 = 2,957,003`.
- Functions: `DateToSerial`, `DateToSerialSys`, `SerialToDate`,
  `SerialToDateSys`, `MaxSerialFor`.
- Implements the 1900 phantom leap day and 1904 epoch, with `ErrValue`/`ErrNum`
  bounds.

### 13.2 `internal/xnum`

- `Snap(x)` — rounds to 15 significant decimal digits.
- `RoundHalfAway(x, decimals)` — Excel rounding with snapping.

---

## 14. Testing and the oracle

### 14.1 Test suite

- **577** Go test functions across **145** `_test.go` files; `TestEveryBuiltinHasTestCoverage` enforces test-call coverage for all 547 registered built-ins.
- Packages covered: `cell`, `cmd/calc-engine`, `columnar`, `engine`, `formula`,
  `intern`, `pkg/format`, `storage`, `xlsx`, plus `tools/benchsignoff`.
- Commands: `go test ./...`, `go test -race ./...`.
- Benchmarks (12): `BenchmarkVLookupTable_50k` (`formula`);
  `BenchmarkDynamicArraySpill_10k`, `BenchmarkLinearChain_100k`,
  `BenchmarkFanOut_100k`, `BenchmarkColumnarSum_1M`,
  `BenchmarkCancellationLatency`, `BenchmarkMemory_1M`,
  `BenchmarkUndoRedoStackTruncation`, `BenchmarkInternerGrowth` (`engine`);
  `BenchmarkCellValueAlloc` (`cell`); `BenchmarkTileGet`,
  `BenchmarkObjSlabAlloc` (`storage`).
- Fuzz targets (7): `FuzzFormulaParseEval`/`FuzzFilterXML`/`FuzzBreadthFormula`
  (`formula`), `FuzzFormulaEngine` (`engine`), and `FuzzStreamWorksheet`/
  `FuzzOOXMLTextRoundTrip`/`FuzzReadArchive` (`xlsx`).
- Appendix A lists every test function by file.

### 14.2 Golden fixtures

Sixteen JSON fixtures under `formula/testdata/` total 963 cases, all
Excel-authored with desktop Microsoft Excel 16.0 build 20625 via `tools/oracle`:

| Fixture | Cases | Focus |
|---|---:|---|
| `stats_golden.json` | 21 | Statistics and criteria functions |
| `datetime_golden.json` | 28 | Dates, times, NETWORKDAYS/WORKDAY, DATEDIF, TEXT |
| `v2_golden.json` | 23 | Math, information, text, SUBTOTAL, SUMPRODUCT |
| `financial_golden.json` | 13 | PMT/FV/PV/NPER/RATE/NPV/IRR/IPMT/PPMT |
| `lookup_golden.json` | 12 | HLOOKUP/VLOOKUP/INDEX/MATCH/OFFSET/INDIRECT/ADDRESS |
| `extended_golden.json` | 69 | Distributions, depreciation, extended v2 date/stats/financial/text, and Tier 1 helpers (`AGGREGATE`, `ISREF`, `AREAS`, `HYPERLINK`, `INFO("recalc")`) |
| `math_golden.json` | 134 | Rounding, log/exp, combinatorics, trig/hyperbolic, math logic |
| `stats_extra_golden.json` | 70 | Descriptive stats, ranking, percentiles, regression, covariance |
| `criteria_golden.json` | 33 | COUNTIF/SUMIF/AVERAGEIF/MAXIFS/MINIFS and wildcards |
| `text_golden.json` | 65 | Text extraction, search, join, TEXT format classes |
| `date_extra_golden.json` | 51 | Date/time arithmetic, DATEDIF, YEARFRAC, workday calendars |
| `lookup_extra_golden.json` | 43 | LOOKUP, MATCH modes, INDEX, ADDRESS, INDIRECT, OFFSET |
| `financial_extra_golden.json` | 34 | PMT/FV/PV/IPMT/PPMT/RATE/IRR/MIRR/XNPV/XIRR/depreciation |
| `info_logical_golden.json` | 52 | IF/IFS/SWITCH, IS* predicates, TYPE, ERROR.TYPE |
| `breadth_golden.json` | 203 | Formula breadth parity cases (engineering, distributions/regression, financial, web/text, modern data) |
| `registry_golden.json` | 112 | Remaining deterministic built-ins promoted from hand tests to desktop-VM ground truth |
| **Total** | **963** | |

Fixture shape:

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
    {"coord": "H1", "kind": "text", "text": "alpha"},
    {"coord": "J1", "kind": "bool", "bool": true}
  ],
  "cases": [
    {
      "id": "pmt",
      "formula": "=PMT(0.08/12,10,10000)",
      "kind": "number",
      "number": -1037.03208935915
    }
  ]
}
```

Supported expectation kinds: `number`, `text`, `bool`, `error`.
Optional per-case `tolerance`; optional fixture `meta.dateSystem` (`1900` or
`1904`).

`TestGoldenFixtures` discovers every `testdata/*_golden.json` automatically, so
a new function family needs a fixture file, not runner changes.
`TestEveryBuiltinHasTestCoverage` scans Go test string literals and golden
formulas and requires every registered built-in to appear as a call.
`registry_golden.json` was promoted to `source: desktop-vm` by
`./tools/oracle/run.sh` on 2026-12-22 (Excel 16.0 build 20625).

### 14.3 Oracle policy

- **Primary oracle:** Microsoft Excel on a Windows VM, producing checked-in JSON
  fixtures. CI never needs Excel.
- **Secondary oracle:** LibreOffice headless, used for differential smoke tests.
  LibreOffice divergences are excluded from fixtures and remain hand tests.
- **Tolerances:** bit-exact for integers/booleans/strings/dates/errors;
  `1e-12` relative for floating-point and transcendental functions; `1e-7` for
  iterative financial solvers (`RATE`, `IRR`).
- Current fixtures are Excel ground truth (`source: desktop-vm`) regenerated
  with `tools/oracle` through WinApps/FreeRDP and PowerShell COM (`Excel 16.0`,
  build `20625`); LibreOffice remains an optional differential-smoke check.

### 14.4 Corpora and Excel reopen

- `xlsx/testdata/corpus/`: 12 synthetic workbooks.
- `xlsx/testdata/corpus_real/`: 21 Apache POI real-world workbooks with
  `SOURCES.json`.
- `TestCorpusRoundTrip` / `TestRealWorldCorpusRoundTrip` run two-pass
  round-trip idempotence; `TestCorpusLibreOfficeReopen` is opt-in via
  `CALC_XLSX_CORPUS_REOPEN=1`.
- `tools/oracle/reopen.sh` exports all 33 corpus workbooks and opens each in
  desktop Excel via `reopen.ps1`; all 33 reopen cleanly on Excel 16.0 build
  20625.

---

## 15. Documentation, decisions, and licensing

### 15.1 Documentation files

| File | Contents |
|---|---|
| `docs/PROJECT_DOCUMENTATION.md` | This complete project reference |
| `docs/PROJECT_SPECIFICATIONS.md` | Functional/non-functional requirements, UI/UX, data design, API specification |
| `docs/ARCHITECTURE_AND_STRUCTURE.md` | System architecture, repository/module structure, ADRs |
| `docs/IMPLEMENTATION_PLAN.md` | v1–v5/UX track roadmap, gates, status, remaining work |
| `docs/TEST_PLAN.md` | Test strategy, oracle, golden/corpus cases, fuzzing, benchmarks, full inventory |
| `README.md` | Project overview, quickstart, package list |
| `HOW_TO_USE.md` | Tutorial, examples and maintainer workflow |
| `VERSIONING.md` | SemVer policy and release checklist |
| `VERSION` | Current version (`1.20.0`) |

### 15.2 Architecture decisions (ADRs)

| ADR | Decision |
|---|---|
| ADR-0001 | Engine↔app transport is an in-process Go library with a serialization-friendly API |
| ADR-0002 | Localized input/output from the start; internal representation stays canonical en-US |
| ADR-0003 | Bug-for-bug Excel parity, including known quirks |
| ADR-0004 | Module path `github.com/The-A-Suite/go-calc-engine` |
| ADR-0005 | PolyForm Internal Use License 1.0.0 |
| ADR-0006 | Latest stable Go, pinned to `1.27.5` |
| ADR-0007 | Excel goldens produced via a Windows VM + PowerShell COM; Graph deferred |

### 15.3 License

PolyForm Internal Use License 1.0.0:

- Free for internal use by individuals and organizations, including commercial
  internal use.
- Third-party distribution is not permitted.
- Not an OSI open-source license.

---

## 16. Versioning and roadmap

### 16.1 Versioning rules

- Semantic Versioning 2.0.0.
- Source of truth: `VERSION` (`MAJOR.MINOR.PATCH`).
- Git tags use `v` prefix (`v0.1.0`).
- Pre-1.0: minor releases may contain incompatible changes.
- Major version 2+ requires a `/v2` module-path suffix.
- Release checklist: `go vet`, `go test`, `go test -race`, update `VERSION`,
  move changelog entries, commit, tag, push.

### 16.2 Roadmap-to-release mapping

| Capability level | First release |
|---|---|
| Pre-v1 development | `0.x.y` |
| v1 — compute core | `1.0.0` |
| v2 — reference breadth & function parity | `1.1.0` |
| v3 — dynamic arrays & modern Excel | `1.2.0` |
| v4 — concurrency & performance | `1.3.0` |
| v5 — file fidelity, structure & what-if | `1.4.0` |
| Production hardening | `1.5.0` (released 2026-12-19) |
| Google Sheets compatibility & sheet models | `1.6.0` (released 2026-12-19) |
| Relationships, joins & multi-table reporting | `1.7.0` (released 2026-12-19) |
| Table workflow, reporting output & OOXML authoring | `1.8.0` (released 2026-12-19) |
| AutoFilter/table extras, content & layout authoring, formula parity | `1.9.0` (released 2026-12-19) |
| Formula breadth expansion (engineering, statistics, financial, text/web, modern data functions) | `1.10.0` (released 2026-12-19) |
| Chart authoring depth (area/doughnut, grouping, legend, data labels, axis titles) | `1.11.0` (released 2026-12-19) |
| Pivot export completeness, robustness caps/fuzzing, CLI & JSON server | `1.12.0` (released 2026-12-19) |
| 3D sheet references and external workbook references | `1.13.0` (released 2026-12-19) |
| CLI/server hardening (batch mode, auth, concurrency, timeouts, metrics) | `1.14.0` (released 2026-12-19) |
| OOXML modeling depth (externalLinks, imported charts, threaded comments, imported style editing, workbook-name context) | `1.15.0` (released 2026-12-20) |
| Conditional-formatting breadth and calculation-mode fidelity | `1.16.0` (released 2026-12-20) |
| Semantic and structural fidelity (per-sheet workbook-name rewrites, hidden-column SUBTOTAL/AGGREGATE, union references) | `1.17.0` (released 2026-12-20) |
| Table and protection fidelity (per-cell locked/hidden protection styles and permission enforcement, worksheet/table sortState) | `1.18.0` (released 2026-12-20) |
| Style and theme fidelity (theme palette parsing, RGB/theme+tint/indexed color resolution, conditional-format colors) | `1.19.0` (released 2026-12-20) |

### 16.3 Roadmap themes

**v1 — Compute core.** Coordinates, values, storage, parser/compiler/VM,
single-threaded recalculation, minimal `.xlsx`, basic functions.

**v2 — Reference breadth & function parity.** Full lexer/locale, R1C1, defined
names, structured references, `_xlfn.` handling, 1904 dates, coercion, array
lifting/broadcasting, wildcard matching, lookup caches, full Tier 1 + Tier 2
functions, formatting core.

**v3 — Dynamic arrays & modern Excel.** Spills/CSE, `FILTER`/`SORT`/`UNIQUE`,
`LET`/`LAMBDA` and combinators, array resource caps.

**v4 — Concurrency & performance.** Multi-threaded calculation, work-stealing,
Tarjan/iterative SCC, two-tier slab, column segments, deterministic PRNG,
cancellation.

**v5 — File fidelity, structure & what-if.** Full OOXML round-trip, shared
formulas, structural edits, copy/paste, undo/redo, goal seek, `.calcbin`,
advanced formats.

**UX track (post-v5).** Excel user-experience slices tracked in
[`docs/IMPLEMENTATION_PLAN.md`](IMPLEMENTATION_PLAN.md#5-post-v5-excel-ux-track-implemented):
UX-0 fidelity foundations (opaque formula preservation, rich-text strings,
table XML preservation), UX-1 incremental dirty-set recalculation + calculation
modes + `PrecisionAsDisplayed`, UX-2 editing/clipboard UX, UX-3 formula parity
& diagnostics, UX-4 formatting/analysis (implemented), UX-5
large-workbook/hardening (implemented).

**Prod-ready.** All production-readiness blockers green, fuzzing, real-world
corpus round-trips, benchmark targets.

### 16.4 Current status

- Released `1.10.0` (2026-12-19): 227 new built-ins (534 total) closing the
  engineering, statistical distribution/test/regression, legacy alias,
  bond/loan financial, matrix, web/text, and modern data/reference family gaps;
  test suite is **425** tests across **125** files.
- Released `1.9.0` (2026-12-19): AutoFilter models/evaluation/materialization and
  `.xlsx` worksheet/table round-trip; table `CalculatedColumns` and
  `TableStyle`; comment/hyperlink/rich-text authoring with `.xlsx` comments/VML,
  relationship reuse, and structural remapping; outline/collapsed flags,
  gridlines/zoom, `PageSetup`/`PageMargins`, print options/areas/titles/
  headers/footers; authored chart XML/drawings and pivot layout parts; and 29
  new built-ins (database, modern aggregation, conversion, financial).
  Registered functions total **307**; test suite is **418** tests across **124**
  files.
- Released `1.8.0` (2026-12-19): table schema constraints (`PrimaryKey`,
  `RequiredColumns`, `ColumnTypes`), row workflow (`AppendTableRow`,
  `UpdateTableRow`, `DeleteTableRow`, `TableRowValues`), constraint/
  relationship validation (`ValidateTable`, `ValidateTableRelationships`), and
  auto-expanding single-undo edits; report show-as totals/`TotalRow`, report
  and pivot drill-down, sheet/CSV/JSON materialization and exports; authored
  cell styles (`CellStyleSpec`), filter-view hidden-row materialization, and
  `.xlsx` round-trip authoring for modeled conditional formatting, protected
  ranges, and appended styles. Registered functions total **278**; test suite
  is **403** tests across **115** files.
- Released `1.7.0` (2026-12-19): table relationships with cardinality metadata,
  referential-integrity validation, and `RELATED`/`Related` lookups; hash-join
  table joins (inner/left/right/full, selected/aliased columns, chained joins)
  with `TABLEJOIN`; multi-table pivot sources via `PivotSource.Join`; grouped
  report evaluation (`ReportSpec`/`EvaluateReport`) with filters, sorting, and
  limits; undo/redo/snapshot/`.calcbin` support. Registered functions total
  **278**; test suite is **396** tests across **111** files.
- Released `1.6.0` (2026-12-19): Google Sheets compatibility pack (30 new
  built-ins including `QUERY`, regex, array shaping, conversions, external-data
  functions, render-hint functions), named functions, data validation,
  conditional formatting, protected ranges, filter views, pivot source
  refresh/calculated fields/grid computation, host external-data resolver,
  custom-function registration, and render-hint capture, with `.calcbin`/`.xlsx`
  persistence and full undo/redo/snapshot support. Registered functions total
  **276**; test suite is **393** tests across **110** files.
- Released `1.5.0` (2026-12-19): Production Readiness hardening sign-off
  (Production Readiness Blockers green under `-race`, golden/corpus
  round-trips, 33/33 desktop Excel reopen on Excel 16.0 build 20625, pinned
  `GOMAXPROCS=6` multi-trial benchmarks, `FuzzFormulaEngine` hardening), plus
  the post-1.4.1 gap-closure/follow-up work below.
- Released `1.4.1` (2026-12-18): Excel desktop-VM golden oracle
  (`tools/oracle`), all 648 golden cases regenerated as Excel 16.0 build 20625
  ground truth, and oracle-surfaced parity fixes (`POWER(0,0)` → `#NUM!`;
  `INDEX` zero row/column references and sub-arrays).
- Released `1.4.0` (2026-12-18): expanded date/time/lookup/reference functions, math/
  information/text gaps, financial functions, defined names, cross-sheet
  references, the 1904 date system, golden fixtures/CI, style/sheet-layout
  fidelity, shared-formula translation, `_xlfn.`/`_xlws.` prefix handling,
  the `@` implicit-intersection operator, structured table references with
  `.xlsx` table-part round-tripping, array constants/lifting/broadcasting with
  `MMULT`, `TRANSPOSE`, and `COUNTBLANK`, dynamic `OFFSET`/`INDIRECT`
  dependency convergence, wave-frozen `TODAY`/`NOW` clocks, versioned
  exact-match lookup hash caching with a 50k-row benchmark baseline, and a
  v2 function-parity batch (`XMATCH`, `MUNIT`, `DAYS360`, `WEEKNUM`,
  `ISOWEEKNUM`, `DATEVALUE`, `TIMEVALUE`, `YEARFRAC`, `NETWORKDAYS.INTL`,
  `WORKDAY.INTL`, `MINIFS`/`MAXIFS`, `MODE.MULT`, `RANK.AVG`,
  `PERCENTILE.EXC`/`QUARTILE.EXC`, `CORREL`, `COVARIANCE.P`/`.S`, `SLOPE`,
  `INTERCEPT`, `RSQ`, `FORECAST.LINEAR`, `SLN`, `SYD`, `EFFECT`, `NOMINAL`,
  `MIRR`, `XNPV`, `XIRR`, `CLEAN`, `UNICHAR`, `UNICODE`, `ISNONTEXT`, `T`),
  plus workbook metadata functions `SHEET`, `SHEETS`, `FORMULATEXT`,
  `ISFORMULA`, and `CELL`, deterministic `RAND`/`RANDBETWEEN` streams with
  per-cell volatile memoization and wave epochs, probability distributions
  (`NORM.DIST`, `NORM.INV`, `NORM.S.DIST`, `NORM.S.INV`, `T.DIST`, `T.INV`,
  `CHISQ.DIST`, `F.DIST`), depreciation functions `DB`/`DDB`, and Tier 1
  helpers `AGGREGATE`, `ISREF`, `INFO`, `AREAS`, `SINGLE`, and `HYPERLINK`,
  plus the interner byte ceiling (`MaxInternedBytes`), epoch sweeping with
  snapshot pinning, `#NUM!` reporting on ceiling overflow, A1↔R1C1 formula
  translation (`ToR1C1`/`FromR1C1`), and localized formula I/O
  (`TranslateLocalized`/`ParseLocalized`/`ToLocalized`, `SetLocalizedFormula`,
  en-US/de-DE/fr-FR separator and function-alias tables, German/French date
  names, locale-aware `NUMBERVALUE`/`VALUE`/`UPPER`/`LOWER`). The golden
  corpus grew to 648 Excel-authored cases across 14 fixtures,
  adding distributions, depreciation, extended v2 functions, Tier 1 helpers,
  math/trig, extra stats/criteria/text/date/lookup/financial/info families;
  `TestGoldenCorpusSize` enforces the 500+ case gate. The expansion added
  `QUOTIENT`, `EVEN`, `ODD`, `FACTDOUBLE`, `COMBIN`, `PERMUT`, `RADIANS`,
  `DEGREES`, trig/hyperbolic functions, `ATAN2`, `AVEDEV`, `DEVSQ`, and
  `LOOKUP` (245 registered functions), plus parity fixes for `YEARFRAC` basis
  1 spanning multiple years, `LEFT`/`RIGHT` omitted `num_chars`, and `INDEX`
  zero-axis indexing on 1-D references. The v3 work adds dynamic-array spill lifecycle (`#SPILL!`, ghost
  masks, write protection, `A1#`), CSE array formulas (`SetArrayFormula`),
  array shaping (`FILTER`, `SORT`, `SORTBY`, `UNIQUE`, `SEQUENCE`, `RANDARRAY`,
  `HSTACK`/`VSTACK`, `TOCOL`/`TOROW`, `WRAPCOLS`/`WRAPROWS`, `TAKE`/`DROP`,
  `EXPAND`, `CHOOSECOLS`/`CHOOSEROWS`), text shaping (`TEXTSPLIT`,
  `TEXTBEFORE`, `TEXTAFTER`, `VALUETOTEXT`, `ARRAYTOTEXT`), `LET`/`LAMBDA`
  closures with currying, `ISOMITTED`, tail-call trampolining, combinator
  functions (`MAP`, `REDUCE`, `SCAN`, `BYROW`, `BYCOL`, `MAKEARRAY`), and
  array-formula `.xlsx` round-tripping. The v4 work adds iterative circular
  reference solving (`SetIterative`, xlsx `calcPr`), cooperative cancellation
  with rollback (`CalculateContext`, VM/loop polling), deterministic worker-pool
  layer evaluation (`SetWorkers`), static graph/schedule caching, closure-body
  precedent tracking, and `RangeScanner`/`RangeStatsSource` fast paths for
  range scans and numeric aggregations. The v5 work adds structural edits
  (`InsertRows`/`DeleteRows`/`InsertCols`/`DeleteCols`/`DeleteSheet`) with
  token-level reference rewriting, `CopyRange`/`MoveRange` with precedent
  rewriting, copy-on-write undo/redo (`EditCommand` with pin sets and redo-tail
  truncation), Brent `GoalSeek` with rollback, `EngineStats`/`RecalcPatch`
  metadata, versioned `.calcbin` snapshots (`FuncTableHash` + SHA-256),
  `.xlsx` unknown-part and raw-element passthrough, `_xHHHH_` escaping,
  future-function prefix restore, and CJK/Japanese-era/locale-tag formatting.
  The UX-0 slice adds opaque formula preservation, per-cell rich-text run
  preservation, and preserved/patched table XML metadata. The UX-1 slice adds
  incremental dirty-set recalculation (reverse precedence index, range/name/
  structured-ref readers, conservative fallback for volatile/dynamic and
  array/spill workbooks), calculation modes with batch coalescing, live
  `PendingDirtyCount`, and `PrecisionAsDisplayed` rounding with `.calcbin` and
  xlsx `calcPr` round-trip. The UX-2 slice adds `PasteSpecial`, `FillSeries`,
  `SortRange`, `FindAll`/`FindReplace`, `ClearContents`/`ClearFormats`,
  cross-sheet `MoveRange` with qualified reference rewriting, grouped undo
  commands and depth cap, merged-cell write redirection, sheet
  visibility/hidden rows/columns with `SUBTOTAL`/`AGGREGATE` hidden-row
  semantics, and protection flags with xlsx/calcbin round-trip. The UX-3 slice
  adds whole-column/whole-row references across parsing, evaluation, shifting,
  and structural/cross-sheet rewriting; parenthesized union references with
  multi-area `AREAS`; `CELL("filename")` and `D1`–`D9` date/time `CELL("format")`
  codes; R1C1 row/column shorthand; positioned `*formula.ParseError`
  diagnostics; `Precedents`/`Dependents` and `SpillBlocker` diagnostics; and
  expanded German/French aliases plus localized error literals. The UX-4 slice
  adds structured display-format metadata (`FormatMeta`, `SectionMeta`,
  `DisplayResult`, engine `Display`/`DisplayWithOptions`) with colors,
  accounting padding/fill, and condition sections; locale decimal/grouping
  separators for currency formats; a bounded compiled-format LRU cache; Hijri,
  Thai, and Japanese-era calendar rendering; `GoalSeekWithOptions`; 1D/2D
  `{=TABLE(...)}` data tables with copy-on-write body evaluation,
  `CalcAutoExceptTables` deferral, `.calcbin` round-trip, and structural-edit
  metadata shifts; and named scenario evaluation/restoration APIs. The UX-5
  slice replaces DOM worksheet parsing with a streaming token reader plus
  single-read table/extra collection, adds size-gated shared-formula compression
  on write (2D rectangular and row/column runs), and adds fuzz targets
  (`FuzzFormulaEngine`, `FuzzStreamWorksheet`,
  `FuzzOOXMLTextRoundTrip`, `FuzzReadArchive`) plus large-sheet and
  malformed-XML hardening tests; fuzzing caught and fixed an `_xHHHH_` encoder
  boundary case. The Prod-ready hardening pass adds engine `FuzzFormulaEngine`
  (random formula/edit/spill/undo/redo sequences, 1-worker vs 8-worker
  determinism, fixed-seed RNG/clock, incremental-vs-cold parity; 1,522,613
  executions clean), a 12-file LibreOffice 24.2 `.xlsx` corpus under
  `xlsx/testdata/corpus/` with two-pass round-trip idempotence and opt-in
  LibreOffice reopen verification (`CALC_XLSX_CORPUS_REOPEN=1`), and the seven
  missing blocker benchmarks (`BenchmarkCellValueAlloc`, `BenchmarkTileGet`,
  `BenchmarkObjSlabAlloc`, `BenchmarkCancellationLatency`,
  `BenchmarkMemory_1M`, `BenchmarkUndoRedoStackTruncation`,
  `BenchmarkInternerGrowth`). Fuzzing surfaced and fixed overlapping CSE array
  undo/redo program restoration, failed array-replacement footprint clearing,
  CSE-aware spill blocking/cleanup, and out-of-wave scheduling guards;
  `SEQUENCE`/`RANDARRAY` now poll cancellation during array generation; the
  corpus test surfaced style-only empty-cell round-tripping. The full v4 spec
  was completed on top of this: two-tier `TransientSlab`/`DurableSlab` copy
  promotion with pin sets and redo-tail reclamation, `ColumnSegment`
  promotion/demotion/spill-blocking/structural re-indexing with CoW snapshot
  descriptors and `RangeView.ForEachBlock`/`BlockColumnSegment`, lock-free
  per-worker work-stealing chunk queues with `WorkerSteals`/
  `AllocBytesPerRecalc` telemetry, and on-demand snapshot publishing with
  cached tile/segment readers, and expanded the LibreOffice differential-smoke
  golden corpus to 648 cases across 14 fixtures (`TestGoldenCorpusSize`
  enforces the 500+ gate) while adding 21 math/stat/lookup functions and
  `YEARFRAC`/`LEFT`/`RIGHT`/`INDEX` parity fixes. At that stage the registered
  function count was 245; the test suite had 341 Go test functions across 88
  `_test.go` files, 5 fuzz targets, and 12 benchmarks. A 21-file Apache POI real-world
  `.xlsx` corpus under `xlsx/testdata/corpus_real/` (`SOURCES.json`) exercises
  charts/chart sheets, pivot tables, tables, comments, validations, shared
  formulas, Unicode sheet names, and dynamic arrays; round-trip parity fixes
  cover OOXML worksheet/workbook schema ordering, preserved root namespace
  attributes, chart-sheet relationships/parts, case-insensitive ZIP part
  lookup, row heights without cells, and dynamic-array metadata
  (`cm`/XLDAPR + `/sheetMetadata` relationship; blocked spills and `#CALC!`
  round-tripped as Excel-compatible `t="array"` cells with cached `#VALUE!`).
  `tools/oracle/reopen.sh` opens all 33 exported corpus workbooks in desktop
  Excel without repair (33/33 clean on Excel 16.0 build 20625).
- Post-1.4.1 work shipped in `1.5.0` closes documented gaps and follow-ups:
  formula transposition on paste, OOXML data-table and scenario persistence,
  legacy and modern protection password hashes, per-permission protection
  options and workbook lock flags, read-only pivot table models with
  `GETPIVOTDATA` and `.xlsx` pivot-cache loading, and incremental
  recalculation for volatile, dynamic, spill, CSE, and data-table workbooks
  without full-wave fallback.
- Post-1.5.0 work shipped in `1.6.0` adds Google Sheets compatibility built-ins
  and `QUERY`, named functions, data validation, conditional formatting,
  protected ranges, filter views, pivot refresh/grid computation, external data
  resolvers, custom functions, and render hints.
- Post-1.6.0 work shipped in `1.7.0` adds table relationships, joins/chained
  joins, multi-table pivot sources, and grouped report evaluation.
- Post-1.7.0 work shipped in `1.8.0` adds table schema constraints and row
  workflow/validation, report show-as totals/grand totals and drill-down,
  sheet/CSV/JSON materialization and exports, authored cell styles, filter-view
  hidden-row materialization, and `.xlsx` authoring of modeled conditional
  formatting, protected ranges, and appended styles.
- Post-1.8.0 work shipped in `1.9.0` adds AutoFilter and table calculated
  columns/styles, comment/hyperlink/rich-text authoring, outline/print/page
  setup fidelity, chart and pivot-layout authoring, and a 29-function parity
  pack.
- Released `1.10.0` (2026-12-19): 227 new built-ins (534 total) adding
  engineering (`BIT*`, base conversion, complex `IM*`, `BESSEL*`, `ERF*`,
  `DELTA`/`GESTEP`, `CONVERT`), statistical distributions/tests/regression and
  legacy aliases, bond/loan financial functions (`PRICE`/`YIELD`/`DURATION`/
  `COUP*`/`ODDF*`/`ODDL*`/`TBILL*`/`CUMIPMT`/`CUMPRINC`/etc.), matrix functions,
  web/text helpers, and modern data/reference functions. Test suite is **425**
  tests across **125** files.
- Released `1.11.0` (2026-12-19): chart authoring depth with area/doughnut
  charts, grouping, legend placement/omission, data labels, axis titles, and
  doughnut hole size across engine models, `.calcbin`, and `.xlsx` round-trip.
  Test suite is **427** tests across **125** files.
- Released `1.12.0` (2026-12-19): records-only/join pivot cache export,
  `FILTERXML`/complex/distribution robustness caps and closed-form distribution
  paths, two new fuzz targets, and the `cmd/calc-engine` CLI and JSON HTTP
  server. Test suite is **434** tests across **126** files.
- Released `1.13.0` (2026-12-19): 3D sheet references (`Sheet1:Sheet3!A1`,
  quoted spans, 3D whole columns/rows, cross-sheet dependency tracking,
  structural rewrites and sheet-deletion retargeting) and external workbook
  references resolved through `ExternalRefResolver` /
  `Workbook.SetExternalRefResolver`. Test suite is **440** tests across **129**
  files.
- Released `1.14.0` (2026-12-19): `cmd/calc-engine` batch JSON-stream mode,
  bearer-token auth, concurrency caps, per-request timeouts with
  `EvaluateContext`/`CalculateContext`, and `GET /metrics`. Test suite is
  **444** tests across **129** files.
- Released `1.15.0` (2026-12-20): OOXML modeling depth — worksheet charts parse
  into `Chart` models (literal names via `NameLiteral`), authored/merged
  `xl/externalLinks` parts, `ThreadedComment` models with `.xlsx`
  `threadedComments`/`persons` round-trip, imported style parsing and in-place
  editing (`SetStyleSpec`), and calling-sheet resolution for workbook-scoped
  names. Test suite is **453** tests across **131** files.
- Released `1.16.0` (2026-12-20): conditional-formatting breadth (`top10`,
  `aboveAverage`, `duplicateValues`, `uniqueValues`, blanks/errors) with cached
  statistics, `.xlsx`/`.calcbin`/undo persistence, and calculation-mode fidelity
  (snapshots, undoable `SetCalcMode`, `.calcbin`/`.xlsx` `calcPr calcMode`).
  Test suite is **457** tests across **133** files.
- Released `1.17.0` (2026-12-20): per-calling-sheet structural rewrites for
  workbook-scoped names (snapshot `NameVariant`s, `.calcbin`, undo/redo, `.xlsx`
  local defined names, sheet-deletion remap), hidden-column filtering in
  100-series `SUBTOTAL`/`AGGREGATE` (`ColumnVisibilityResolver`, `SetColHidden`
  dirty marking), and union-reference fidelity (`INDEX` `area_num`,
  single-area-only functions return `#VALUE!`, cross-sheet/3D unions rejected).
  Test suite is **461** tests across **136** files.
- Released `1.18.0` (2026-12-20): per-cell locked/unlocked and hidden-formula
  protection styles (`CellStyleSpec` `Unlocked`/`Hidden`, `applyProtection` in
  `styles.xml`, `CellLocked`/`FormulaHidden`), permission-flag enforcement
  across content/format/visibility/structural/sort/filter/hyperlink/object/
  scenario/pivot operations with unlocked-cell writes on modeled protected
  sheets, and worksheet/table `SortState` persistence (snapshots, undo/redo,
  structural shifting, sheet/table deletion, `.calcbin`, `.xlsx` round-trip).
  Test suite is **465** tests across **138** files.
- Released `1.19.0` (2026-12-20): theme and indexed color fidelity — `Theme`
  palette model (`SetTheme`/`Theme`, snapshots, undo/redo, `.calcbin`),
  `DefaultTheme`, `ResolveColor`, `IndexedColor`, and `ApplyColorTint`;
  `xl/theme/theme1.xml` parsing (`srgbClr`/`sysClr`) and RGB/theme+tint/indexed/
  custom-palette resolution in imported cell styles and conditional-format
  `dxf`/color-scale/data-bar colors, with preserved theme/styles.xml
  round-trip and theme-aware dxf matching. Test suite is **469** tests across
  **140** files.
- The current release is `1.20.0`; incompatible public API changes move to
  `2.0.0`.

---

## 17. Known limitations

Current documented gaps:

- Dynamic `OFFSET`/`INDIRECT` targets are discovered on evaluation and cached
  per formula cell; formula/structural edits rebuild them on the next full
  wave. Dynamic dependencies converge through extra passes with an automatic
  budget of `max(8, 2*formulaCells+4)` that can be overridden with
  `SetMaxCalcPasses`; pathological oscillating dynamic dependencies stop at the
  budget and leave the evaluated formulas pending.
- Lookup hash caching covers exact-match searches only; wildcard and
  approximate scans remain linear. Unversioned custom `CellSource`
  implementations cache indices only within a single `Run` (cleared at each
  `Run` start); the engine live source and `Snapshot` implement
  `RangeVersionSource` for cross-run `(range, version)` caching. Each VM's LRU
  retains `DefaultLookupCacheSize` (256) entries by default, configurable via
  `VM.SetLookupCacheSize`.
- `SUBTOTAL` skips nested `SUBTOTAL` cells and 100-series `SUBTOTAL`/`AGGREGATE`
  options 1/3/5/7 skip hidden rows and columns; `AGGREGATE` options 0-3 skip
  nested `SUBTOTAL`/`AGGREGATE` cells. Nested detection uses compiled
  `Program.Aggregates` flags through `AggregateFormulaResolver` (implemented by
  the engine live source, data-table evaluator, and snapshots) or `MetaResolver`
  formula-text scanning for custom sources; visibility uses
  `RowVisibilityResolver`/`ColumnVisibilityResolver` from the source, metadata
  resolver, or explicit VM setters. Custom hosts that provide none of these
  resolvers see unfiltered aggregation.
- Union references (`(A1:A2,B1:B2)` and top-level comma lists in defined names)
  are counted by `AREAS`, consumed by iteration-based functions (`SUM`, `COUNT`,
  …), and selectable by `INDEX` `area_num`; multi-area defined names persist
  through snapshots, `NameVariant`s, structural rewrites, `.calcbin`, and
  `.xlsx`. Cross-sheet union areas evaluate across sheets and 3D span operands
  expand to one area per sheet inside unions; single-area-only reference/lookup
  functions return `#VALUE!` for unions by design.
- R1C1 is a conversion/input surface only: `SetR1C1Formula` converts relative
  to the target cell, `R1C1FormulaText` renders formula text in R1C1, and
  `ReferenceStyle` persists the A1/R1C1 preference (snapshots, undo/redo,
  `.calcbin`, `.xlsx` `calcPr refMode`), while formulas are always stored
  canonically in A1. Translation covers cells, ranges, and whole row/column
  shorthand (`C1`/`R1`/`C1:C3`/`R1:R3`).
- Interner byte accounting adds an estimate of map/slice/epoch/free-list
  structural overhead to live payload bytes rather than exact Go allocator
  accounting. Swept slots are recycled and strings reachable from current
  cells, formulas, opaque formulas, live snapshots, open undo groups, and
  undo/redo history are pinned; strings reachable only from snapshots that
  have been garbage-collected may be swept.
- `RAND`/`RANDBETWEEN` are deterministic from `(workbook seed, epoch, anchor)`
  by default; `Workbook.SetSeed` varies streams and `SetRandomEntropy(true)`
  opts into fresh OS entropy per recalculation wave.
  `CELL` covers the common metadata info types above; `CELL("filename")`
  formats the path supplied through `SetFileName`/`xlsx.Open` as
  `path\[workbook]Sheet`, `CELL("prefix")`/`"protect"`/`"color"`/`"parentheses"`
  use `CellInfoResolver` style metadata, and `CELL("format")` maps grouping,
  fraction, suffix, and `D1`–`D9` date/time patterns (exotic custom format
  patterns remain summary approximations).
- v4 full spec is implemented: deterministic Phase-1 BFS + `InDegree`
  layering with small-layer sequential merging, lock-free per-worker
  work-stealing chunk queues with ordered coordinator commit and
  `WorkerSteals`/`AllocBytesPerRecalc` stats, iterative SCC solving,
  cooperative cancellation with rollback, closure dependency edges, two-tier
  `TransientSlab`/`DurableSlab` with visited-set `CopyPromoteHandle` and
  undo/redo pin sets (`PreSlabPins`/`PostSlabPins`) reclaimed on redo-tail
  truncation, and `ColumnSegment` promotion/demotion/splitting, spill
  blocking, structural re-indexing, CoW snapshots, `RangeView.ForEachBlock`
  (`BlockColumnSegment`/`BlockTileSpan`, `SegOffset` invariant), and
  segment-backed range scans/aggregations (`SUM`/`AVERAGE`/`MIN`/`MAX`/
  `COUNT`). `PrecisionAsDisplayed` and `CalcManual`/`CalcAuto`/
  `CalcAutoExceptTables` dirty batching were delivered in UX-1.
  `Calculate` now publishes snapshots on demand via `PublishSnapshot` instead
  of materializing a full snapshot (and marking every tile/segment shared) at
  the end of every wave; previous snapshots stay immutable through CoW.
  OpenTelemetry span export remains deferred because the module keeps zero
  third-party dependencies (telemetry is exposed through `EngineStats`/
  `RecalcPatch`). Historical §12.2 latency measurements on the 8-core/16-thread
  16 GB dev box at `GOMAXPROCS=8` (the Prod-ready gate is now 6-core/14 GB at
  `GOMAXPROCS=6`):
  `BenchmarkLinearChain_100k` ~19–21 ms (<25 ms), `BenchmarkFanOut_100k`
  ~11–12 ms (<20 ms), `BenchmarkColumnarSum_1M` ~1.2 ms (<5 ms), and
  `BenchmarkCancellationLatency` ~11–43 µs; dense 1M-cell live heap is
  18.03 MB (<45 MB) with 0.02 ms GC pause (<1 ms), 1M distinct formula edits
  stay ~80 KB under a 128 KB interner ceiling, and 10k edit/undo/edit cycles
  grow heap by ~264 KB. `BenchmarkVLookupTable_50k` (~1.7 µs) and
  `BenchmarkDynamicArraySpill_10k` (~9.4 ms) meet their targets.
  `ColumnSegment` promotion covers numeric/empty runs and skips string-heavy
  columns; once value edits or formula-graph changes make the column numeric, a
  later wave retries promotion.
- Golden fixtures are Excel-authored ground truth (`Excel 16.0`, build 20625)
  regenerated via `tools/oracle`; cases outside that corpus (for example
  `INFO("system")`, `XLOOKUP`/`XMATCH`, `NETWORKDAYS.INTL`/`WORKDAY.INTL`,
  `DAYS`, and the `TEXTSPLIT`/`TEXTBEFORE`/`TEXTAFTER`/`VALUETOTEXT`/
  `ARRAYTOTEXT` family) remain covered by hand tests. The real-world Apache POI
  corpus under `xlsx/testdata/corpus_real/` (21 files with `SOURCES.json`) runs
  two-pass round-trip idempotence, and all 33 exported corpus workbooks reopen
  cleanly in desktop Excel via `tools/oracle/reopen.sh`.
- Incremental recalculation schedules only the dirty closure, including
  volatile formulas (`RAND`, `RANDBETWEEN`, `RANDARRAY`, `NOW`, `TODAY`;
  always reseeded each wave), `OFFSET`/`INDIRECT` formulas through their
  cached dynamic target readers, blocked spill anchors (retried every dirty
  closure), array/spill/CSE footprint
  readers/owners and inner formula cells, and data-table margins/bodies; only
  explicit dirty-all edits (structural changes, pivot/protection/persistence
  changes, undo/redo, and similar) take a full wave. Dirty propagation is
  conservative through the reverse precedence index (every reader of a changed
  cell is reevaluated, even when its result is unchanged); writing an identical
  constant value does not dirty readers. Partial waves reuse
  the full static schedule's task order filtered to dirty nodes so overlapping
  footprints and cyclic SCCs keep cold parity; waves that create or grow
  spill/array footprints roll back and retry with newly affected readers added.
  `CalcAutoExceptTables` auto-waves defer data-table bodies until
  `RecalculateTables` or an explicit `Calculate`, and `RecalculateTables`
  flushes pending dirty work and deferred tables.
- `PrecisionAsDisplayed` rounds numeric values committed while enabled to the
  fixed decimal precision of numeric formats (accounting for percent and
  trailing-comma scale). General, date/time, fraction, and scientific patterns
  are left unchanged. Enabling it immediately rewrites previously stored
  numeric input values (skipping formula cells, opaque formulas, spill ghosts,
  and CSE/data-table footprint results, which refresh on calculation); the
  flag and rewritten values participate in undo/redo, and disabling leaves
  already-rounded values as stored.
- Dynamic-array spills, CSE array formulas, `LET`/`LAMBDA`, and combinators are
  evaluated in single-threaded passes or parallel layers depending on the
  ready layer; blocked spill anchors retry on each full `Calculate`. `#`
  accepts single-cell anchors, exact spill/CSE footprints, and array-valued
  expressions; other multi-cell references yield `#REF!`.
- Spilled footprints round-trip through `.xlsx` as dynamic arrays using
  `t="array"`/`ref`, `cm` metadata indices, and `xl/metadata.xml` `XLDAPR`
  `fDynamic="1"` records, restoring dynamic spill semantics on reload. Legacy
  CSE array formulas imported without that metadata keep their fixed footprint
  by design (unfilled cells become `#N/A` when results shrink), and re-setting
  the anchor through `SetFormula` promotes the formula to dynamic-array
  semantics.
- Non-tail closure recursion executes on heap-backed VM frames up to
  `MaxLambdaRecursion = 5460` (5,460 levels for a one-parameter LAMBDA, one
  fewer per additional parameter; `#NUM!` beyond); tail calls are trampolined
  up to `MaxTailIterations` (`#NUM!` on exhaustion).
- Lambda-valued defined names resolve at calculation time through
  `OpLoadName`/`OpCallClosure`, so formulas and defined-name bodies may call
  names and named functions defined later or redefined in place without
  re-setting formulas; calls to still-undefined names evaluate to `#NAME?`.
- Localized formula translation covers the built-in en-US/de-DE/fr-FR/es-ES/
  it-IT/pt-BR/nl-NL separator and alias tables plus custom
  `InputLocale.FuncAliases` and `InputLocale.ErrorAliases` (localized error
  literals), localized date/time lexical parsing via
  `InputLocale.DateOrder`/`DateSep`/`TimeSep`/`Locale`, and full/contextual
  casing beyond Go's Unicode simple mapping (uppercase expansions, Greek final
  sigma and accent stripping, Turkish/Azerbaijani I rules). Display formatting
  models broad locale tables and LCID tags (English, German, French, Spanish,
  Italian, Portuguese, Dutch, Russian, Ukrainian, Polish, Turkish, Swedish,
  Norwegian, Danish, Finnish, Czech, Greek, Hebrew, Arabic, Hungarian,
  Romanian, Indonesian, Vietnamese, Hindi, Japanese, Chinese, Traditional
  Chinese, Korean, Thai, and Hijri), extended LCIDs with native digit sets,
  CJK weekday tokens, Japanese era tokens, and Gregorian, Hijri, Thai, Japanese,
  Taiwan/ROC, Korean Tangun, and arithmetic Hebrew calendars; locales without a
  modeled table still fall back to English names and unsupported/lunar calendar
  IDs still return `#VALUE!`.
- Array and lambda values are runtime-only operands and are rejected by
  stored-cell validation (spills store scalar elements); `TYPE` reports `64` for
  multi-cell/union/3D references and arrays and `128` for compound LAMBDA/entity
  values.
- Defined names whose bodies require unsupported syntax import as opaque names
  (`DefinedName.Opaque`), preserving bodies for round-trip while references to
  them evaluate to `#NAME?`.
- Structured references address one table area per reference (no multi-area
  unions). Table definitions, calculated columns/styles, auto-filters,
  schema constraints (`PrimaryKey`, `RequiredColumns`, `ColumnTypes`), outgoing
  table relationships, and worksheet/table sort states are modeled; schema and
  relationship metadata round-trip through embedded table-part `<extLst>`
  extensions and engine-native `.calcbin`, while full relational models
  (joins/reports) use the custom `xl/relationalModels.xml` part.
- Workbook-scoped names with unqualified cell references resolve against the
  calling sheet; explicitly qualified bodies stay anchored. Structural row/
  column edits and moves rewrite each calling sheet's effective body, exposed as
  snapshot `NameVariant`s, persisted in `.calcbin` and undo/redo, exported as
  sheet-local defined names in `.xlsx`, and remapped/promoted on sheet deletion.
- 3D sheet spans evaluate across every sheet in the span for iteration-based
  functions (aggregates, statistics, criteria functions, `TEXTJOIN`,
  `SUBTOTAL`/`AGGREGATE`, and similar), defined names, and `VSTACK`/`HSTACK`
  (vertical/horizontal sheet stacking, with `HSTACK` placing each sheet side by
  side); a bare 3D reference, direct arithmetic/comparison/string/scalar-call
  use, and single-area reference consumers (`ROWS`/`COLUMNS`/`ROW`/`COLUMN`/
  `OFFSET`/`SINGLE`) return `#VALUE!`. External workbook references resolve
  through a host `ExternalRefResolver` or cached external sheet data
  (`ExternalBookCache`, imported from/written to `xl/externalLinks`
  `sheetDataSet`), returning `#REF!` when neither is available; preserved
  imported link parts stay verbatim.
- Imported style records parse into `CellStyleSpec` and can be edited in place
  via `SetStyleSpec`, covering modeled fields (font name/bold/italic/underline/
  strike/size/color/vertical-align, fill patterns and foreground/background
  colors, borders including diagonal, alignment/wrap/rotation/indent/
  shrink-to-fit, number formats, locked/unlocked and hidden-protection flags);
  RGB, theme+tint, indexed, and custom `<indexedColors>` palette colors resolve
  from the parsed workbook theme, while truly unsupported style extensions
  (font families/schemes, gradients, `tableStyles`/`dxfs`/`extLst`) stay
  preserved verbatim. Imported `cellStyles`/`cellStyleXfs` and cell-xf
  `apply*` inheritance are modeled and editable through `NamedCellStyles`,
  `SetNamedCellStyle`/`DeleteNamedCellStyle`, `BaseStyleSpec`/
  `SetBaseStyleSpec`, and `CellStyleLink`; base-style changes propagate to
  linked cell styles. Hidden rows/columns and outline levels are modeled;
  `ApplyFilterView` can materialize hidden-row metadata.
- Theme palettes parse from `xl/theme/theme1.xml` and persist in snapshots,
  undo/redo, and `.calcbin`; untouched theme XML round-trips verbatim, while
  `SetTheme` changes update or generate `xl/theme/theme1.xml` and re-resolve
  modeled theme-reference colors. Imported styles preserve theme/indexed
  `ColorRef` references through `SetStyleSpec` edits. A zero theme falls back to
  the default Office palette for theme-color resolution.
- Row heights round-trip for rows that contain cells or explicit row-height
  metadata (including rows with no cells).
- `PasteSpecial` transpose rewrites fully relative formula references across
  swapped axes; absolute references stay fixed and mixed references apply only
  the normal relative copy offset. Sheet protection models OOXML
  permission prohibitions (`SheetProtectionOptions`, `DefaultSheetProtectionOptions`),
  per-cell locked/unlocked and hidden-formula styles (`CellStyleSpec`
  `Unlocked`/`Hidden`, `CellLocked`/`FormulaHidden`), workbook
  `lockStructure`/`lockWindows`/`lockRevision`, and legacy/modern password
  hashes; they round-trip through `.xlsx` and `.calcbin` and verify headlessly.
  On a protected sheet with modeled options, unlocked cells remain editable
  while locked cells and prohibited operations (format/insert/delete/sort/
  filter/hyperlink/object/scenario/pivot) are rejected; sheets protected
  without modeled options retain the legacy coarse-grained block. Protection
  metadata APIs remain editable while protected edits are rejected.
- Worksheet and table `SortState` metadata is modeled and round-trips through
  `.xlsx` and `.calcbin`; loading or setting a sort state preserves stored cell
  order (matching Excel, where `sortState` is metadata). `ApplySortState`
  explicitly materializes stored worksheet/table conditions through `SortRange`
  with header inference, case sensitivity, multi-key ordering, and undo.
- Pivot tables support `GETPIVOTDATA`, source refresh (`RefreshPivot`/
  `RefreshPivots`, including saved join/table sources), calculated fields,
  `PivotGrid` computation, headless layout/field editing (`SetPivotLayout` for
  row/column/data-field placement), rendered output cells in the modeled
  rectangle (`RenderPivot`), and authored charts from rendered grids
  (`CreatePivotChart`); pivot caches/definitions load from `.xlsx` and persist
  in `.calcbin`, and edited layouts plus rendered cells/charts round-trip
  through `.xlsx`. Interactive drag/drop pivot UI and live chart rendering
  remain in the UI track. `GETPIVOTDATA` intentionally aggregates
  cached/refreshed model records (including calculated fields and filter
  totals) filtered by the requested field/item pairs rather than reading
  rendered pivot cells; `RefreshPivot` updates formula results independently of
  rendered cells, and editing a rendered cell does not change model records.
- Relationships, joins, and reports are engine-native workbook metadata: they
  support undo/redo, snapshots, `.calcbin` persistence, and read-only snapshot
  evaluation, and round-trip through the custom `xl/relationalModels.xml`
  `.xlsx` part (desktop Excel ignores the custom part). Join evaluation is
  bounded to `DefaultMaxJoinRows` (1,048,576) output rows per evaluation by
  default; `SetMaxJoinRows`/`MaxJoinRows` configure the cap (non-positive
  restores the default), over-limit evaluations return errors wrapping
  `ErrJoinRowLimit`, and the cap persists through undo/redo and `.calcbin`.
  Relationship validation reports issues rather than blocking edits, and
  `Related` returns the first matching target row while `ValidateRelationship`
  flags duplicate keys.
- Table row editing validates schema/relationship constraints and protection and
  auto-expands tables or inserts before totals rows; table schema constraints
  and outgoing relationships persist in `.calcbin` and round-trip through a
  modeled `<extLst>` extension in `.xlsx` table parts, with full relational
  models in the custom `xl/relationalModels.xml` part. Report show-as totals
  are fractions (`1.0` = 100%), and `percentOfTotal` yields `#DIV/0!` when the
  total is zero; `DrillReport`/`DrillPivot` return matching records in
  deterministic order.
- Google Sheets models have documented persistence scope: all new models and
  render hints persist in `.calcbin`; `.xlsx` round-trips data validations
  (all operators/types, prompt/error UI metadata, `showDropDown`/`imeMode`, and
  whole-column/row or multi-range `sqref` forms),
  named-function descriptions, modeled conditional formatting (cell/text/
  expression, top/bottom, average, duplicate/unique, blanks/errors, color
  scales, data bars, icon sets, and time periods with `dxf` styles), modeled
  protected ranges (including `securityDescriptor`), AutoFilter
  list/custom/top10/dynamic/color/icon shapes, filter views, render hints, and
  full protected-range actor metadata through the custom `xl/sheetsModels.xml`
  part, appended `CellStyleSpec` styles, and imported style edits, while unknown
  conditional-formatting/protected-range XML and malformed filter shapes are
  preserved verbatim.
  External-data functions require a host resolver (no network I/O);
  conditional-formatting and filter evaluation are headless APIs for host UIs,
  and `ApplyFilterView` materializes hidden rows for host display.
- `.xlsx` read expands shared formulas into ordinary formulas; write emits
  size-gated `t="shared"` master/slave groups for translated 2D rectangular
  blocks and horizontal/vertical runs when they shrink the file, otherwise
  ordinary formulas. Unknown parts,
  content types, relationships, and raw unknown worksheet/workbook elements are
  preserved via `PackageExtras`; `calcChain.xml` is omitted so Excel regenerates
  it. Table XML is preserved and range-patched while columns match; column model
  edits fall back to generated XML. Chart sheets, charts with sidecar
  style/color parts, and imported pivot definitions/caches are modeled and
  regenerated (unparseable/unsupported cases fall back to preserved parts);
  dynamic arrays use `cm`/XLDAPR metadata and the `/sheetMetadata` relationship.
- Shared formulas whose text cannot be translated fall back to cached values.
- Opaque (unsupported) formulas keep their cached values and are not
  recalculated; structural edits use best-effort tolerant tokenization to
  rewrite recognizable references around unsupported syntax (unrecognized and
  unterminated-string text stays verbatim), and unsupported array formulas are
  saved without their `t="array"` footprint. Rich-text preservation covers cell
  string literals; formula string results stay plain. Preserved rich-run XML is
  assumed to be self-contained (namespace declarations normally present only on
  `sst` are not re-emitted).
- The checked-in `.xlsx` corpus has 12 LibreOffice 24.2-generated workbooks
  covering values, formulas, styles/formatting, merges/layout, cross-sheet
  references and defined names, rich text/hyperlinks, dates, errors, larger
  grids, Unicode/whitespace, ListObject tables, and validation metadata, plus
  21 real-world Apache POI workbooks under `xlsx/testdata/corpus_real/`
  (`SOURCES.json`) covering charts/chart sheets, pivots, tables, comments,
  validations, shared formulas, Unicode sheet names, and dynamic arrays.
  Workbooks that desktop Excel cannot open at all (for example the historical
  `123233_charts.xlsx` sample) are excluded. Desktop Excel reopen verification
  is `tools/oracle/reopen.sh` (33/33 clean on Excel 16.0 build 20625); the
  LibreOffice reopen verification test is opt-in via
  `CALC_XLSX_CORPUS_REOPEN=1`. The 500+ Excel-authored golden corpus remains a
  Prod-ready gate item.
- Structural edits rewrite formulas at the token level, including structured
  references, bare table names, qualified defined names, table calculated-column
  formulas, and cross-sheet moved local names/structured refs; table column
  inserts/deletes keep column/schema metadata synchronized. Opaque formulas use
  best-effort tolerant tokenization, leaving unrecognized text verbatim.
  `CopyRange`/`MoveRange` include spill ghost cells: ghosts copied without their
  anchor become static values, whole/partial spill moves carry the anchor
  formula and re-spill at the destination, and `MoveRange` rejects cutting only
  ghost cells with `ErrSpillProtected`; `MoveRange` supports cross-sheet
  cut/paste and rewrites same-sheet partial-overlap range references by
  translating contained endpoints and normalizing the rectangle (including
  whole-column/row endpoints on full-axis moves), while cross-sheet partial
  overlaps stay on the source sheet. `PasteSpecial` values-only paste copies
  complete spill results, while formula paste skips owned ghosts.
  Data-table metadata shifts with edited rows/columns, and tables whose geometry
  becomes invalid are dropped.
- Data tables evaluate stored 1D/2D layouts and `SetArrayFormula` `=TABLE(...)`
  markers; body cells are cached values preserved on manual `.xlsx`/`.calcbin`
  loads, recalculated on `CalcAuto` loads and refreshes, OOXML
  `<f t="dataTable">` read/write round-trips through `.xlsx`, the `=TABLE(...)`
  marker is not exposed through `FormulaText` (corner formula text remains
  ordinary), and editing a body cell is overwritten on the next calculation.
  Named scenarios round-trip
  through `.calcbin` and `.xlsx` `<scenarios>` blocks; per-sheet `.xlsx`
  scenario groups cover single-sheet scenarios, while cross-sheet scenarios
  round-trip through the custom `xl/scenarioModels.xml` part.
- Goal seek defaults to Brent's method with 100 iterations and 1e-7 tolerance
  (exposed via `DefaultGoalSeekOptions` and exported constants);
  `GoalSeekWithOptions` exposes tolerance, iteration, expansion, Brent/bisection
  method selection, and explicit bracket controls.
- `.calcbin` serializes cells, formulas, style specs, layout metadata, names,
  tables (with schema constraints, calculated columns, styles), spills/CSE
  footprints, data tables, scenarios, pivot models, relationships/joins/reports,
  Sheets models (named functions, validations, conditional formats, protected
  ranges, filter views, auto filters, sort states, comments, hyperlinks, charts,
  render hints), theme palettes, protection options/workbook lock flags, password hashes,
  settings, and package extras; it does not persist compiled-program caches across format
  versions and rejects
  incompatible `FuncTableHash`/layout versions instead of falling back
  automatically.
- Undo history is in-memory per workbook; single-cell edits use sparse deltas
  while structural edits/goal seek/groups snapshot full copy-on-write state.
  `SetUndoDepthLimit` caps history depth (default unlimited).
- The compiled-format LRU cache backs `CompileFormatCached` and the unified
  `DisplayNumber`/`DisplayText`/engine `Display` APIs (default 256 entries);
  direct `Number`/`NumberWidth`/`Date`/`Text` calls parse per call.
- Worksheet XML is streamed with `encoding/xml` tokens directly from each ZIP
  entry's decompressor across both read passes rather than buffering one
  sheet's raw ZIP bytes or a full DOM; root attributes and unknown child XML
  are captured verbatim through token-offset slices, while shared-formula
  masters/anchors remain a compact per-sheet map to resolve slave formulas
  that precede their master. The writer's shared-formula grouping covers 2D
  rectangular blocks and row/column runs with verified relative-translation
  equivalence, selected greedily by savings only when serialized size shrinks
  (non-uniform formula shapes can remain in separate groups).
- Formula lexing is canonical en-US; only numeric-text input and date-name
  rendering are locale-aware.
- Columnar tables (`columnar`) are optional typed analytics tables with
  float64/bool/string columns and simple null semantics. Stored tables are
  formula-addressable through structured references/`TABLEJOIN` and persist in
  `.calcbin` and the engine's custom `xl/columnarTables.xml` part; desktop
  Excel ignores that custom part and structured references to columnar tables
  are not native Excel tables, and mixed-type spreadsheet columns are
  converted to strings during range export.

---

## 18. Appendix A — Complete test inventory

> The authoritative, current inventory (including fuzz/benchmark targets and
> recent corpus tests) is maintained in
> [`TEST_PLAN.md §9`](TEST_PLAN.md#9-test-inventory-current). This appendix
> preserves the per-package test grouping for quick reference.

### cell

- `cell/coerce_test.go`: `TestToNumberMatrix`, `TestEqualityQuirks`,
  `TestEqualPropagatesError`, `TestCompareTypeOrder`, `TestArithmetic`,
  `TestNegateAndPercent`, `TestConcat`, `TestFormatGeneral`
- `cell/coord_test.go`: `TestCoordRoundTrip`, `TestCoordBounds`,
  `TestColumnName`, `TestColumnIndex`, `TestParseA1`,
  `TestGeneralFormatNegativeZero`
- `cell/bench_test.go`: `BenchmarkCellValueAlloc`
- `cell/date_test.go`: `TestDateToSerial`, `TestDateTwoDigitYearWindow`,
  `TestSerialToDate`, `TestDateSerialRoundTrip`, `TestDate1904System`
- `cell/value_test.go`: `TestCellValueSize`, `TestConstructorsValidate`,
  `TestNewNumberNormalizesNonFinite`, `TestAssertStoredRejectsRuntimeValues`,
  `TestValidateRejectsDirtyEmpty`

### cmd/calc-engine

- `cmd/calc-engine/main_test.go`: `TestEvaluateFormulaAndCells`,
  `TestEvaluateFormulasMapAndSpill`, `TestEvaluateValidation`, `TestHTTPHandler`,
  `TestRunCLI`, `TestEvaluateContextCancellation`, `TestHTTPServerHardening`,
  `TestHTTPRequestTimeout`, `TestBatchCLI`

### engine

- `engine/arrays_test.go`: `TestArrayFormulasInWorkbook`
- `engine/autofilter_test.go`: `TestAutoFilterEvaluationMaterializeAndCalcBin`,
  `TestAutoFilterExtendedShapesEvaluationAndCalcBin`,
  `TestTableCalculatedColumnsStyleAndAutoFill`
- `engine/cell_style_test.go`: `TestCellStyleSpecAuthoring`,
  `TestCellStyleSpecExtendedFields`, `TestImportedStyleParsingAndEditing`,
  `TestNamedCellStylesAndInheritance`, `TestApplyFilterViewHiddenRows`
- `engine/conditional_v16_test.go`: `TestConditionalFormattingRuleBreadth`,
  `TestConditionalFormattingIconSetAndTimePeriod`,
  `TestCalcModeSnapshotUndoAndCalcBin`
- `engine/semantic_v17_test.go`: `TestWorkbookNameStructuralPerCallingSheet`,
  `TestHiddenColumnsAffectSubtotalAggregate`,
  `TestAggregateNestedProgramFlagsAndVisibilityOverlays`,
  `TestUnionDefinedNamesCrossSheetAndPersistence`
- `engine/v18_test.go`: `TestPerCellProtectionStylesAndPermissions`,
  `TestApplySortStateSortsRangeAndUndo`,
  `TestSortStatePersistenceShiftsAndUndo`
- `engine/v19_test.go`: `TestThemeAndIndexedStyleResolution`,
  `TestThemeStyleReferencePreservation`, `TestThemeColorMathAndResolution`
- `engine/threaded_comments_test.go`: `TestThreadedCommentsModelLifecycle`,
  `TestThreadedCommentsStructuralEdits`
- `engine/charts_test.go`: `TestChartLifecycleAndCalcBin`, `TestChartAuthoringOptions`
- `engine/hyperlink_comment_rich_test.go`: `TestCommentsHyperlinksAndRichRunsLifecycle`
- `engine/layout_test.go`: `TestSheetLayoutOutlinesAndPageSetupLifecycle`
- `engine/dynamic_test.go`: `TestDynamicDependencies`,
  `TestDynamicDependencyCacheIncrementalTracking`,
  `TestDynamicDependencyCacheFormulaEditReset`,
  `TestDynamicDependencyPassBudgetAndPersistence`,
  `TestDynamicDependencyCycleZeroed`, `TestWaveClockFrozen`
- `engine/engine_test.go`: `TestValueRoundTripAcrossTiles`,
  `TestFormulaDependencyChain`, `TestRangeDependency`,
  `TestCycleBecomesZeroAndDownstreamEvaluates`, `TestSelfReferenceCycle`,
  `TestPatchReportsChangesThenStabilizes`, `TestSnapshotIsolation`,
  `TestFormulaTextAndClear`, `TestSetFormulaRejectsBadInput`,
  `TestSetValueRejectsRuntimeSlabValues`,
  `TestFormulaUnknownFunctionAndDeferredLambdaName`, `TestInputLocale`,
  `TestSheetBounds`, `TestSnapshotConcurrentRead`,
  `TestLazyFunctionsInWorkbook`, `TestCriteriaAndLookupInWorkbook`,
  `TestDateFunctionsInWorkbook`, `TestClockInjectionInWorkbook`,
  `TestReferenceFunctionsInWorkbook`, `TestSnapshotLookupCacheReuse`
- `engine/meta_test.go`: `TestMetaFunctionsInWorkbook`,
  `TestCellStyleMetadataFunctions`
- `engine/interner_test.go`: `TestInternerEpochSweep`,
  `TestInternerSweepPinsSnapshots`, `TestInternerSweepPinsUndoAndOpaqueFormulas`,
  `TestInternerCeilingReturnsNumError`
- `engine/locale_test.go`: `TestLocalizedFormulaInput`, `TestLocalizedFormulaAndDateTimeLocales`
- `engine/names_test.go`: `TestDefinedNameConstantAndRange`,
  `TestDefinedNameComposition`, `TestDefinedNameScopes`,
  `TestDefinedNameCycleAndMissing`, `TestDefinedNameDependencyOrder`,
  `TestOpaqueDefinedNamePersistenceAndStructuralRewrite`,
  `TestCrossSheetReferences`, `TestDefinedNameWithSheetReference`,
  `TestSameFormulaTextOnDifferentSheets`, `TestWorkbookNameUsesCallingSheet`,
  `TestNameAPI`
- `engine/pivot_test.go`: `TestPivotLayoutEditing`,
  `TestGetPivotDataUsesCachedRecordsNotRenderedCells`,
  `TestGetPivotDataWorkbook`
- `engine/random_test.go`: `TestRandomDeterminismAndEpoch`,
  `TestRandomEntropyMode`, `TestRandomStableAcrossDynamicPasses`
- `engine/reference_3d_external_test.go`: `TestEngineThreeDReferences`,
  `TestEngineThreeDNameAndStacking`, `TestEngineExternalReferences`,
  `TestEngineExternalBookCacheFallback`
- `engine/relational_test.go`: `TestRelationshipsAndRelated`,
  `TestJoinsAndTableJoinFormula`,
  `TestRelationshipsValidationNonBlockingAndRelatedFirstMatch`,
  `TestJoinRowLimitConfiguredErrorAndPersistence`,
  `TestMultiTablePivotAndReports`
- `engine/reporting_export_test.go`: `TestReportShowAsFractionAndZeroTotal`,
  `TestPivotOutputAndChartFromModel`,
  `TestReportShowAsTotalDrilldownAndMaterialize`,
  `TestDatasetExportsCSVAndJSON`
- `engine/table_rows_test.go`: `TestTableRowsConstraintsAndUndo`,
  `TestAppendTableRowWithTotalsAndProtection`
- `engine/v4_test.go`: `TestIterativeConvergentCycle`,
  `TestIterativeNonConvergenceSetsAllMembersNum`, `TestIterativeSettings`,
  `TestCancellationRollsBackWave`, `TestPreCanceledContextReturnsError`,
  `TestRangeStatsFastPathParity`, `TestClosureCaptureDependencyOrdering`,
  `TestWorkerDeterminism`
- `engine/v4_bench_test.go`: `BenchmarkLinearChain_100k`,
  `BenchmarkFanOut_100k`, `BenchmarkColumnarSum_1M`
- `engine/v4_full_test.go`: `TestColumnSegmentPromotionAndVectorizedStats`,
  `TestColumnSegmentDemotionAndSpillBlocking`,
  `TestColumnSegmentStructuralEditsAndUndo`,
  `TestColumnSegmentColumnAndSheetReindex`,
  `TestColumnSegmentSnapshotCoWAndUndo`,
  `TestRangeViewForEachBlockAndSegOffsetInvariant`,
  `TestDurableSlabSpillPinsAndReclamation`,
  `TestWorkStealingStatsAndDeterminism`, `TestStatsPlumbingForSequentialWave`
- `engine/spills_test.go`: `TestArrayCriteriaSpill`,
  `TestDynamicArraySpillAndSpillRef`, `TestSpillBlockedAnchor`,
  `TestSpillGhostWriteProtection`, `TestSpillDependencyOrdering`,
  `TestSpillBlockedByFormulaCell`, `TestNestedArrayAndLambdaRejectedAtCommit`,
  `TestDefinedNameLambdaRecursion`, `TestSpillPatchIncludesGhosts`,
  `TestCSEArrayFormula`, `TestSpillRefOnFootprintRange`,
  `TestSpillRefOnScalarIsRefError`, `TestImplicitIntersectionOnSpillRef`,
  `BenchmarkDynamicArraySpill_10k`
- `engine/sheetmeta_test.go`: `TestSheetMetaAPI`
- `engine/sheets_models_test.go`: `TestDataValidationRules`,
  `TestDataValidationOperatorsAndTypes`,
  `TestDataValidationMetadataPersistence`, `TestDataValidationEnforcement`,
  `TestDataValidationEnforcementRanges`, `TestDataValidationEnforcementTableRows`,
  `TestConditionalFormattingEvaluation`, `TestProtectedRangesEnforcement`,
  `TestSheetsModelValidationErrors`
- `engine/styles_test.go`: `TestCellStylesAPI`
- `engine/columnar_test.go`: `TestSnapshotColumnarTable`,
  `TestWorkbookColumnarTableFormulaAddressing`,
  `TestWorkbookColumnarTableCalcBinRoundTrip`,
  `TestSnapshotColumnarTableFromTable`
- `engine/tables_test.go`: `TestTableAPI`, `TestTableStructuralEditsRewriteStructuredRefs`, `TestTableColumnInsertAndDeleteTable`, `TestDeleteRowsRemovesTableAndRewritesRefs`, `TestStructuredReferencesWorkbook`
- `engine/v5_structure_test.go`: `TestInsertDeleteRows`,
  `TestDeleteWholeRangeBecomesRef`, `TestDeleteSheetRewritesStructuredAndQualifiedNames`,
  `TestMoveRangeQualifiesMovedTableAndLocalNames`,
  `TestOpaqueFormulaTolerantStructuralRewrite`, `TestInsertDeleteColsAndMeta`,
  `TestSpillReshapesWithStructuralEdit`, `TestDeleteSheetRewritesAndUndo`,
  `TestUndoDeleteSheetRestoresSpill`, `TestDeleteFirstSheetRemapsIDs`,
  `TestCopyRangeTranslationAndGhostGuard`,
  `TestCopyRangeIncludesSpillGhosts`, `TestMoveRangeRewritesPrecedents`,
  `TestMoveRangeSpillRangeAndGhostSubset`,
  `TestMoveRangePartialOverlapAndUndo`,
  `TestMoveRangeNegativeDeltaOverlapAndMovedFormula`,
  `TestUndoRedoHistory`, `TestUndoRedoSpillFootprint`, `TestUndoDisabled`,
  `TestGoalSeekConvergesAndRollsBack`
- `engine/v5_stats_test.go`: `TestEngineStatsAndPatchMetadata`,
  `TestCalcBinRoundTrip`
- `engine/v5_ux0_test.go`: `TestOpaqueFormulaRoundTripAndUndo`,
  `TestRichTextMetadataLifecycle`, `TestCalcBinOpaqueAndRichRoundTrip`
- `engine/v5_ux1_test.go`: `TestIncrementalDirtyClosureMatchesColdRecalc`,
  `TestIncrementalDefinedNameAndFormulaRewire`,
  `TestVolatileAndDynamicFormulasIncremental`,
  `TestDynamicArraySpillInvalidation`, `TestCalcModesManualAutoAndBatch`,
  `TestPrecisionAsDisplayedRounding`,
  `TestPrecisionAsDisplayedEnableRoundsExistingInputs`,
  `TestCalcBinPrecisionRoundTrip`
- `engine/v5_ux2_test.go`: `TestPasteSpecialOptions`,
  `TestPasteSpecialTransposeMixedReferences`, `TestPasteSpecialSpillGhosts`,
  `TestClearContentsAndFormats`, `TestFillSeriesModes`,
  `TestSortRangeValuesFormulasAndUndo`,
  `TestFindReplaceValuesFormulasAndRollback`, `TestCrossSheetMoveRange`,
  `TestUndoGroupsAndDepthLimit`, `TestMergedCellWriteSemantics`,
  `TestHiddenRowsSubtotalAggregateAndVisibility`,
  `TestProtectionSemanticsAndCalcBin`, `TestSortBlankLastAndRejectsMerge`
- `engine/v5_ux3_test.go`: `TestUX3WholeColumnRowRecalcAndDiagnostics`,
  `TestUX3WholeRefStructuralRewrite`, `TestUX3SpillBlockerDiagnostics`,
  `TestUX3CellFilenameAndParseError`,
  `TestUX3LocalizedErrorLiteralsInWorkbook`,
  `TestR1C1WorkbookInputReferenceStyleAndPersistence`
- `engine/v5_ux4_test.go`: `TestUX4DisplayAPI`,
  `TestGoalSeekDefaultOptionsAndMethods`, `TestUX4GoalSeekOptions`,
  `TestUX4DataTableColumnAndRow`,
  `TestUX4DataTableTwoDimensional`, `TestUX4DataTableCalcAutoExceptTables`,
  `TestCalcAutoExceptTablesDeferredTableWork`, `TestUX4Scenarios`
- `engine/v5_prod_test.go`: `TestCancellationDuringArrayGeneration`,
  `TestUndoOverlappingArrayKeepsOtherFormula`,
  `TestRedoFormulaAfterStructuralUndoRestoresProgram`,
  `TestSetArrayFormulaInvalidFormulaPreservesFootprint`,
  `TestSpillBlockerWithCSEArrayIsOrderIndependent`,
  `TestSpillCleanupPreservesCSEArrayFootprint`
- `engine/fuzz_test.go`: `FuzzFormulaEngine`
- `engine/prod_bench_test.go`: `BenchmarkCancellationLatency`,
  `BenchmarkMemory_1M`, `BenchmarkUndoRedoStackTruncation`,
  `BenchmarkInternerGrowth`

### formula

- `arrays_test.go`: `TestArrayConstantsAndLifting`,
  `TestArrayIFAndErrorLifting`, `TestArrayAwareAggregatesAndFunctions`,
  `TestArrayConstantParseErrors`
- `compat_test.go`: `TestFutureFunctionPrefix`, `TestImplicitIntersection`,
  `TestShiftFormula`
- `criteria_test.go`: `TestCountIf`, `TestSumIf`, `TestCountIfs`,
  `TestSumIfs`, `TestAverageIf`, `TestAverageIfs`
- `date1904_test.go`: `TestDateFunctions1904`, `TestTodayNow1904`
- `date_test.go`: `TestDateConstructor`, `TestDateParts`
- `datetime_test.go`: `TestWeekday`, `TestMonthArithmetic`,
  `TestNetworkDaysWorkday`, `TestTimeParts`, `TestClockFunctions`,
  `TestDateSerialOverflow`
- `distributions_test.go`: `TestProbabilityDistributions`,
  `TestDepreciationFunctions`
- `dynamic_test.go`: `TestDynamicDepRecording`
- `eval_test.go`: `TestArithmeticPrecedence`, `TestErrorPropagation`,
  `TestTextAndComparison`, `TestReferencesAndAggregates`,
  `TestEmptyRefArithmetic`, `TestCompileErrors`,
  `TestInternerCeilingErrors`
- `financial_test.go`: `TestFinancialCore`, `TestFinancialAmortization`,
  `TestIrr`
- `functions_test.go`: `TestTextFunctions`, `TestLogicalFunctions`,
  `TestInfoFunctions`, `TestMathFunctions`
- `golden_test.go`: `TestEveryBuiltinHasTestCoverage`, `TestGoldenFixtures`,
  `TestGoldenCorpusSize`
- `builtins_v4_extra_test.go`: `TestMathParityExtensions`,
  `TestStatsTextAndLookupExtensions`
- `builtins_breadth_test.go`: `TestEngineeringFunctions`,
  `TestMathExtrasAndMatrix`, `TestStatisticsDistributionsAndTests`,
  `TestStatisticsDescriptiveRegressionAndAliases`,
  `TestFinancialBondAndLoanFunctions`, `TestAmorDegrcExcelParity`,
  `TestTextWebAndModernDataFunctions`, `TestExoticFunctionExpansion`,
  `TestFilterXMLXPathExtensions`,
  `TestDBCSByteVariants`, `TestResolverHooksForCALLPhoneticAndExternalData`,
  `TestFormulaBreadthResourceCaps`
- `builtins_more_test.go`: `TestDatabaseFunctions`,
  `TestMoreFunctionsTextMathModern`, `TestGroupByAndPivotBy`
- `lazy_test.go`: `TestLazyIF`, `TestIFERRORAndIFNA`,
  `TestIFSChooseSwitch`
- `locale_test.go`: `TestTranslateLocalized`, `TestLocalizedRoundTrip`,
  `TestLocaleNumberValueAndCase`, `TestTranslateLocalizedBuiltInLocales`,
  `TestLocaleDateTimeParsing`, `TestLocaleCasingExtended`
- `lookup_cache_test.go`: `TestLookupHashCache`,
  `TestLookupCacheFallsBackForErrorsAndEmpty`,
  `TestLookupCacheUnversionedSource`, `TestLookupCacheLRUCapacity`,
  `BenchmarkVLookupTable_50k`
- `lookup_extra_test.go`: `TestHLookup`, `TestXLookup`
- `lookup_test.go`: `TestVLookup`, `TestIndex`, `TestMatch`, `TestFind`
- `math_text_more_test.go`: `TestLogExp`, `TestCeilingFloorMRound`,
  `TestRoundSnapping`, `TestCeilingFloorMath`, `TestProperReptExact`,
  `TestCharCode`
- `meta_test.go`: `TestMetaFunctions`, `TestCellFormatCode`
- `r1c1_test.go`: `TestToR1C1`, `TestFromR1C1`, `TestR1C1RoundTrip`
- `random_test.go`: `TestRandAndRandBetween`
- `reference_test.go`: `TestRowsColumns`, `TestRowColumn`, `TestAddress`,
  `TestRowColumnCurrentCell`, `TestOffset`, `TestIndirect`,
  `TestIndirectR1C1`, `TestIndirectSheetQualified`
- `stats_test.go`: `TestMedian`, `TestModeSingle`, `TestStdevVar`,
  `TestLargeSmall`, `TestRankEq`, `TestPercentileQuartile`
- `structured_test.go`: `TestStructuredReferences`,
  `TestStructuredColumnarReferences`, `TestStructuredReferenceParseErrors`,
  `TestStructuredReferenceNode`
- `tier1_extra_test.go`: `TestAggregateFunction`, `TestAggregateSkipsNested`,
  `TestAggregateNestedDetectionResolverAndText`,
  `TestSubtotalAggregateVisibilityResolvers`, `TestReferenceAndInfoHelpers`
- `textfmt_test.go`: `TestTextFunction`
- `text_more_test.go`: `TestRoundDirected`, `TestTextJoin`,
  `TestSubstitute`, `TestSearch`, `TestValueLocale`, `TestValue`
- `v2_functions_test.go`: `TestMoreAggregates`, `TestMoreInformation`,
  `TestReplaceAndNumberValue`, `TestDatedif`
- `v2_more_test.go`: `TestTextAndInfoV2More`, `TestDateTimeV2More`,
  `TestStatsV2More`, `TestFinancialAndLookupV2More`
- `v3_test.go`: `TestLetAndLambda`, `TestLambdaNonTailRecursionDepth`,
  `TestSequenceAndShaping`, `TestArrayShapingFunctions`, `TestTextShapingFunctions`,
  `TestCombinators`, `TestSpillRefOnArrayExpressions`,
  `TestArrayCriteriaLifting`, `TestRandArray`, `TestReduceLargeSequence`
- `rewrite_test.go`: `TestRewriteInsertRows`,
  `TestRewriteDeleteRowsAndCols`, `TestRewriteDeleteSheet`,
  `TestRewriteStructuredAndQualifiedNames`, `TestRewriteMovedFormulaContext`,
  `TestRewriteTolerantOpaque`, `TestRewriteMove`, `TestRewriteMovePartialOverlap`,
  `TestRewriteMoveCrossSheet`, `TestRestoreFuturePrefixes`, `TestFuncTableMetadata`
- `v5_format_test.go`: `TestTextLocaleTagsAndCalendarErrors`
- `v5_ux3_test.go`: `TestUX3WholeColumnRowEvaluation`,
  `TestUX3WholeColumnRowRewritingAndShift`, `TestUX3ParseErrors`,
  `TestUX3LocalizedErrorsAndAliases`, `TestUX3AreasUnionReferences`,
  `TestUX3IndirectWholeReferences`, `TestUX3CellFilename`
- `v5_ux4_test.go`: `TestUX4TextCalendarSystems`
- `v17_union_test.go`: `TestUnionReferenceFidelity`,
  `TestUnionTopLevelDefinitionAndThreeD`
- `reference_3d_external_test.go`: `TestThreeDReferenceEvaluation`,
  `TestThreeDStackingAndLiftedContexts`,
  `TestExternalWorkbookReferenceEvaluation`, `TestThreeDAndExternalRewrite`
- `fuzz_test.go`: `FuzzFormulaParseEval`, `FuzzFilterXML`, `FuzzBreadthFormula`

### intern

- `intern/interner_test.go`: `TestInternStableAndReserved`,
  `TestInternerCeilingEpochAndSweep`, `TestInternerReuseAndMemoryEstimate`

### pkg/format

- `pkg/format/date_test.go`: `TestDate`, `TestDateErrors`,
  `TestDate1904System`, `TestDateLocale`
- `pkg/format/general_test.go`: `TestGeneral`
- `pkg/format/locale_test.go`: `TestLocaleTablesAndDefaults` (input locales, date fields, extended display tables/LCIDs)
- `pkg/format/number_test.go`: `TestNumber`, `TestNumberErrors`,
  `TestNumberWidth`
- `pkg/format/text_test.go`: `TestIsDatePattern`, `TestText`
- `pkg/format/v5_test.go`: `TestCJKTagsAndWeekdayTokens`,
  `TestJapaneseEraFormatting`
- `pkg/format/precision_test.go`: `TestRoundToFormat`
- `pkg/format/v5_ux4_test.go`: `TestUX4HijriThaiAndJapaneseCalendars`, `TestUX4DisplayLocalesAndCalendars`,
  `TestUX4DisplayMetadataAndCompiledCache`

### storage

- `storage/bench_test.go`: `BenchmarkTileGet`, `BenchmarkObjSlabAlloc`
- `storage/slab_test.go`: `TestSlabAllocGetFree`,
  `TestSlabReuseBumpsGeneration`, `TestSlabStaleHandlePanics`,
  `TestSlabDoubleFreePanics`
- `storage/slab_v4_test.go`: `TestTransientSlabAllocResetStale`,
  `TestDurableSlabAllocSetFree`, `TestCopyPromoteHandleSharedGraph`,
  `TestCopyPromoteHandleCyclicGraph`
- `storage/tile_test.go`: `TestTileSetGetMaskVersion`, `TestTileClearOnEmpty`,
  `TestTileKeyDistinct`, `TestLocalIndex`

### xlsx

- `xlsx/sheets_models_test.go`: `TestDataValidationXLSXRoundTrip`,
  `TestDataValidationXLSXOperatorsAndMetadata`,
  `TestDataValidationXLSXImportedAttributesAndSqrefs`,
  `TestOpaqueDefinedNameXLSXRoundTrip`, `TestNamedFunctionXLSXRoundTrip`
- `xlsx/xlsx_test.go`: `TestIterativeSettingsRoundTrip`, `TestRoundTrip`,
  `TestRoundTripDynamicArraySpill`, `TestLegacyCSEArrayImportFixedFootprintAndPromotion`,
  `TestRoundTripBlockedSpillAndCalcError`,
  `TestMarshalContainsRequiredParts`,
  `TestDefinedNamesRoundTrip`, `TestStylesAndNumberFormatsRoundTrip`,
  `TestSheetLayoutRoundTrip`, `TestSaveOpen`, `TestDate1904RoundTrip`,
  `TestReadSharedStringsAndFallback`, `TestSharedFormulas`,
  `TestTablesRoundTrip`, `TestReadTableParts`
- `xlsx/v5_test.go`: `TestPackagePassthroughAndOOXMLText`,
  `TestPreservedSheetRelationshipIDsAndTableAllocation`,
  `TestFuturePrefixRestoreAndControlChars`, `TestSharedFormulaSurvivesStructuralEdit`
- `xlsx/v5_ux0_test.go`: `TestUnsupportedFormulaPreservedRoundTrip`,
  `TestRichTextStringsRoundTrip`, `TestTableXMLPreservedAndPatched`
- `xlsx/v5_ux1_test.go`: `TestPrecisionAsDisplayedCalcPrRoundTrip`
- `xlsx/v5_ux2_test.go`: `TestVisibilityHiddenRowsColsProtectionRoundTrip`
- `xlsx/v5_ux5_test.go`: `TestUX5StreamingLargeWorksheet`,
  `TestUX5SharedFormulaWriteCompression`,
  `TestUX5SharedFormula2DBlockCompression`, `TestUX5ShortFormulasNotShared`,
  `TestUX5OOXMLTextRoundTripEdge`, `TestUX5StreamingMalformedXML`
- `xlsx/styles_models_test.go`:
  `TestNamedCellStylesAndInheritanceXLSXRoundTrip`,
  `TestProtectedRangeSecurityDescriptorXLSXRoundTrip`,
  `TestUnsupportedConditionalAndProtectedRangeShapesPreservedVerbatim`,
  `TestStylesConditionalFormattingAndProtectedRangesXLSXRoundTrip`
- `xlsx/autofilter_test.go`: `TestAutoFilterXLSXRoundTrip`,
  `TestAutoFilterUnsupportedPreservedVerbatim`,
  `TestAutoFilterExtendedShapesXLSXRoundTrip`,
  `TestAutoFilterExtendedShapeAttrsRoundTrip`,
  `TestTableCalculatedColumnsStyleAndAutoFilterXLSXRoundTrip`
- `xlsx/sheetsmodels_test.go`:
  `TestFilterViewsRenderHintsAndProtectedMetadataXLSXRoundTrip`
- `xlsx/relationalmodels_test.go`: `TestRelationshipsJoinsReportsXLSXRoundTrip`
- `xlsx/scenariomodels_test.go`: `TestScenarioCrossSheetInputsXLSXRoundTrip`
- `xlsx/columnar_test.go`: `TestColumnarTablesXLSXRoundTrip`
- `xlsx/datatable_test.go`: `TestDataTableXMLRoundTrip`,
  `TestDataTableCachedBodyRefreshLoadAndFormulaText`,
  `TestDataTableXMLOneDimensionalRoundTrip`
- `xlsx/hyperlink_comment_test.go`: `TestCommentsHyperlinksRichRunsXLSXRoundTrip`
- `xlsx/layout_test.go`: `TestSheetLayoutOutlinesPageSetupXLSXRoundTrip`
- `xlsx/pivotchart_test.go`: `TestChartAuthoringXLSXRoundTrip`,
  `TestChartAuthoringOptionsXLSXRoundTrip`, `TestPivotLayoutAuthoringXLSXRoundTrip`,
  `TestPivotLayoutRecordsOnlyXLSXRoundTrip`
- `xlsx/reference_3d_external_test.go`: `TestThreeDAndExternalReferenceRoundTrip`
- `xlsx/v15_test.go`: `TestImportedStyleEditingXLSXRoundTrip`,
  `TestExtendedImportedStyleEditingXLSXRoundTrip`,
  `TestThreadedCommentsXLSXRoundTrip`,
  `TestThreadedCommentsLegacyVMLFallbackXLSXRoundTrip`,
  `TestExternalLinksAuthoringXLSXRoundTrip`,
  `TestExistingExternalLinksPreservedAndMerged`,
  `TestExternalLinkCacheSheetDataXLSXRoundTrip`,
  `TestImportedExternalLinkCacheResolvesWithoutResolver`,
  `TestImportedChartsParseIntoModels`
- `xlsx/v16_test.go`: `TestConditionalFormattingBreadthXLSXRoundTrip`,
  `TestConditionalFormattingIconSetAndTimePeriodXLSXRoundTrip`,
  `TestCalcModeXLSXRoundTrip`, `TestReferenceStyleCalcPrRoundTrip`
- `xlsx/v17_test.go`: `TestWorkbookNameVariantsXLSXRoundTrip`,
  `TestUnionDefinedNameXLSXRoundTrip`
- `xlsx/v18_test.go`: `TestProtectionStylesXLSXRoundTrip`,
  `TestSortStateXLSXRoundTrip`
- `xlsx/v19_test.go`: `TestThemeAndIndexedColorsXLSXRoundTrip`,
  `TestThemeStyleEditPreservesReferencesXLSX`, `TestThemeAuthoringXLSX`,
  `TestUpdateThemeXMLPreservesOtherSchemes`, `TestThemeStyleEditXLSXRoundTrip`
- `xlsx/fuzz_test.go`: `FuzzStreamWorksheet`, `FuzzOOXMLTextRoundTrip`,
  `FuzzReadArchive`
- `xlsx/corpus_test.go`: `TestCorpusRoundTrip`, `TestRealWorldCorpusRoundTrip`, `TestCorpusLibreOfficeReopen`

---

## 19. Appendix B — Complete file inventory

### Root

`AGENTS.md`, `HOW_TO_USE.md`, `LICENSE`, `README.md`,
`VERSION`, `VERSIONING.md`, `go.mod`, `.gitignore`,
`.github/workflows/ci.yml`.

### `cell/`

`bench_test.go`, `coerce.go`, `coerce_test.go`, `coord.go`, `coord_test.go`,
`date.go`, `date_test.go`, `value.go`, `value_test.go`.

### `cmd/calc-engine/`

`main.go`, `main_test.go`.

### `columnar/`

`column.go`, `table.go`, `aggregate.go`, `columnar_test.go`.

### `engine/`

`engine.go`, `calc.go`, `dirty.go`, `diagnostics.go`, `display.go`,
`serialize.go`, `columnar.go`, `datatable.go`, `scenario.go`, `mtc.go`,
`scan.go`, `spills.go`, `segment.go`, `rangeview.go`,
`interner.go`, `names.go`, `namedfuncs.go`, `sheetmeta.go`, `styles.go`,
`cell_style.go`, `autofilter.go`, `comments.go`, `hyperlinks.go`, `richruns.go`,
`charts.go`, `tables.go`, `table_rows.go`, `structure.go`, `edit.go`,
`paste.go`, `fill.go`, `sort.go`, `sortstate.go`, `theme.go`, `findreplace.go`, `undo.go`, `whatif.go`,
`validation.go`, `conditional.go`, `protectedrange.go`, `filter.go`,
`pivot.go`, `pivotrefresh.go`, `protection.go`, `relational.go`,
`relationships.go`, `joins.go`, `reports.go`, `reports_export.go`,
`external.go`, `stats.go`, `calcbin.go`, `r1c1.go`, `extras.go`, `arrays_test.go`,
`autofilter_test.go`, `cell_style_test.go`, `charts_test.go`, `columnar_test.go`,
`conditional_v16_test.go`, `semantic_v17_test.go`, `v18_test.go`, `v19_test.go`,
`hyperlink_comment_rich_test.go`, `threaded_comments_test.go`,
`layout_test.go`, `serialize_test.go`,
`dynamic_test.go`, `engine_test.go`, `incremental_dynamic_test.go`,
`interner_test.go`, `locale_test.go`, `meta_test.go`, `names_test.go`,
`pivot_test.go`, `protection_test.go`, `random_test.go`,
`reference_3d_external_test.go`, `relational_test.go`,
`reporting_export_test.go`, `scenario_persist_test.go`, `sheetmeta_test.go`,
`sheets_analysis_test.go`, `sheets_compat_test.go`, `sheets_external_test.go`,
`sheets_models_test.go`, `spills_test.go`, `styles_test.go`,
`table_rows_test.go`, `tables_test.go`, `v4_bench_test.go`, `v4_test.go`,
`v4_full_test.go`, `v5_structure_test.go`, `v5_stats_test.go`,
`v5_ux0_test.go`, `v5_ux1_test.go`, `v5_ux2_test.go`, `v5_ux3_test.go`,
`v5_ux4_test.go`, `fuzz_test.go`, `prod_bench_test.go`, `v5_prod_test.go`.

### `formula/`

Source:

`arrays.go`, `slab.go`, `ast.go`, `builtins.go`, `builtins_aggregate.go`,
`builtins_math_extra.go`,
`builtins_array.go`, `builtins_criteria.go`, `builtins_date.go`,
`builtins_datetime.go`, `builtins_datetime_extra.go`,
`builtins_distributions.go`, `builtins_extra.go`, `builtins_financial.go`,
`builtins_financial_extra.go`, `builtins_info_more.go`, `builtins_lazy.go`,
`builtins_lookup.go`, `builtins_lookup_extra.go`, `builtins_math_more.go`,
`builtins_meta.go`, `builtins_misc_extra.go`, `builtins_reference.go`,
`builtins_stats.go`, `builtins_stats_extra.go`, `builtins_text_more.go`,
`builtins_textfmt.go`, `builtins_tier1_extra.go`, `builtins_combinators.go`,
`builtins_v3_arrays.go`, `builtins_v3_text.go`, `builtins_sheets.go`,
`builtins_query.go`, `builtins_pivot.go`, `builtins_engineering.go`,
`builtins_math_extra2.go`, `builtins_stats_dist.go`, `builtins_stats_extra2.go`,
`builtins_stats_ets.go`, `builtins_financial_more.go`, `builtins_text_web.go`,
`builtins_data.go`, `external.go`, `relational.go`,
`lookup_cache.go`, `transpose.go`, `builtins_more.go`, `bytecode.go`, `compiler.go`,
`errors.go`, `lambda.go`, `lexer.go`, `locale.go`, `parser.go`, `r1c1.go`,
`random.go`, `rewrite.go`, `future.go`, `shift.go`, `structured.go`,
`token.go`, `vm.go`.

Tests:

`arrays_test.go`, `compat_test.go`, `criteria_test.go`, `date1904_test.go`,
`date_test.go`, `datetime_test.go`, `distributions_test.go`, `dynamic_test.go`,
`eval_test.go`,
`financial_test.go`, `functions_test.go`, `golden_test.go`, `lazy_test.go`,
`locale_test.go`,
`lookup_cache_test.go`, `lookup_extra_test.go`, `lookup_test.go`,
`math_text_more_test.go`, `meta_test.go`, `r1c1_test.go`, `random_test.go`, `reference_test.go`,
`reference_3d_external_test.go`, `stats_test.go`,
`structured_test.go`, `textfmt_test.go`, `text_more_test.go`,
`tier1_extra_test.go`, `v2_functions_test.go`, `v2_more_test.go`,
`v3_test.go`, `rewrite_test.go`, `v5_format_test.go`, `v5_ux3_test.go`,
`v5_ux4_test.go`, `v17_union_test.go`, `slab_v4_test.go`, `builtins_v4_extra_test.go`,
`builtins_sheets_test.go`, `builtins_query_test.go`, `builtins_more_test.go`,
`builtins_breadth_test.go`,
`custom_test.go`, `transpose_test.go`, `fuzz_test.go`.

Fixtures:

`testdata/stats_golden.json`, `testdata/datetime_golden.json`,
`testdata/financial_golden.json`, `testdata/lookup_golden.json`,
`testdata/v2_golden.json`, `testdata/extended_golden.json`,
`testdata/math_golden.json`, `testdata/stats_extra_golden.json`,
`testdata/criteria_golden.json`, `testdata/text_golden.json`,
`testdata/date_extra_golden.json`, `testdata/lookup_extra_golden.json`,
`testdata/financial_extra_golden.json`,
`testdata/info_logical_golden.json`, `testdata/breadth_golden.json`.

### `intern/`

`interner.go`, `interner_test.go`.

### `internal/`

`xdate/xdate.go`, `xnum/xnum.go`.

### `pkg/format/`

`calendars.go`, `conditions.go`, `date.go`, `date_test.go`, `display.go`,
`fraction.go`, `general.go`, `general_test.go`, `locale.go`, `locale_test.go`,
`number.go`, `number_test.go`, `precision.go`, `precision_test.go`, `text.go`,
`text_test.go`, `v5_test.go`, `v5_ux4_test.go`.

### `storage/`

`bench_test.go`, `slab.go`, `slab_test.go`, `slab_v4_test.go`, `segment.go`,
`tile.go`, `tile_test.go`.

### `xlsx/`

`read.go`, `write.go`, `stream.go`, `shared.go`, `xlsx.go`, `ooxml.go`,
`datavalidation.go`, `conditional.go`, `protectedrange.go`, `sortstate.go`, `theme.go`,
`styles_augment.go`, `autofilter.go`, `comments.go`, `threadedcomments.go`,
`external.go`, `hyperlinks.go`, `columnar.go`, `sheetsmodels.go`, `relationalmodels.go`,
`scenariomodels.go`, `tablemeta.go`,
`layout.go`, `charts.go`, `pivotwrite.go`, `pivot.go`, `xlsx_test.go`,
`datatable_test.go`, `autofilter_test.go`, `columnar_test.go`, `sheetsmodels_test.go`, `relationalmodels_test.go`, `scenariomodels_test.go`, `hyperlink_comment_test.go`,
`layout_test.go`, `pivotchart_test.go`, `pivot_test.go`,
`reference_3d_external_test.go`, `v15_test.go`, `v16_test.go`, `v17_test.go`,
`v18_test.go`, `v19_test.go`, `protection_hash_test.go`, `protection_options_test.go`,
`scenario_test.go`, `sheets_models_test.go`, `styles_models_test.go`,
`v5_test.go`, `v5_ux0_test.go`, `v5_ux1_test.go`,
`v5_ux2_test.go`, `v5_ux5_test.go`, `fuzz_test.go`, `corpus_test.go`,
`testdata/corpus/*.xlsx` (12 synthetic fixtures),
`testdata/corpus_real/*.xlsx` + `SOURCES.json` (21 Apache POI real-world
fixtures).

### `tools/oracle/`

`main.go`, `oracle.ps1`, `run.sh`, `reopen.ps1`, `reopen.sh`.

### `tools/benchsignoff/`

`main.go`, `main_test.go`.

### `docs/`

`PROJECT_SPECIFICATIONS.md`, `ARCHITECTURE_AND_STRUCTURE.md`,
`IMPLEMENTATION_PLAN.md`, `TEST_PLAN.md`, `PROJECT_DOCUMENTATION.md`.
