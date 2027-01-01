# 🧮 go-calc-engine

**A headless, embeddable, Excel-compatible spreadsheet engine in Go.**

Zero third-party dependencies · deterministic recalculation · real `.xlsx`, `.ods`, `.csv`/`.tsv`, and `.xls` (import) files · built for embedding in desktop, web, or server apps.

![Go 1.27.14](https://img.shields.io/badge/Go-1.27.14-00ADD8?logo=go&logoColor=white)
![Dependencies 0](https://img.shields.io/badge/dependencies-0-brightgreen)
![Tests 577](https://img.shields.io/badge/tests-577%20passing-success)
![Excel 33/33](https://img.shields.io/badge/Excel%20reopen-33%2F33%20clean-success)
![Version 1.27.14](https://img.shields.io/badge/version-1.27.14-blue)
![License PolyForm](https://img.shields.io/badge/license-PolyForm%20Internal%20Use-orange)

> [!NOTE]
> Current version: **1.27.14**. The public API is pre-2.0 and may change in minor releases. See [`VERSIONING.md`](VERSIONING.md).

---

## 🚀 Quick start

```go
package main

import (
    "fmt"

    "github.com/The-A-Suite/go-calc-engine/cell"
    "github.com/The-A-Suite/go-calc-engine/engine"
)

func main() {
    wb := engine.New() // one sheet: "Sheet1"

    _ = wb.SetValue(cell.MakeCoord(0, 0, 0), cell.NewNumber(2)) // A1
    _ = wb.SetFormula(cell.MakeCoord(0, 1, 0), "=A1*3")        // A2

    if _, err := wb.Calculate(); err != nil {
        panic(err)
    }
    fmt.Println(wb.Get(cell.MakeCoord(0, 1, 0)).Num) // 6
}
```

```go
wb, err := xlsx.Open("input.xlsx")
if err == nil {
    _, _ = wb.Calculate()
    _ = xlsx.Save(wb, "output.xlsx")
}
```

Useful links: [How to Use](HOW_TO_USE.md) · [Features](#-feature-tour) · [Architecture](#-architecture) · [CLI](#-cli--json-server) · [Docs](#-documentation)

---

## ✨ Why go-calc-engine?

- 🎯 **Excel-compatible** — formulas, number formats, dates, 1900/1904 systems, `.xlsx` round-trips.
- 🪶 **Zero dependencies** — pure Go standard library only.
- ⚡ **Fast & incremental** — dirty-set recalculation, parallel dependency layers, tile/segment storage.
- 🧩 **Embeddable** — workbook model, snapshots, undo/redo, patches, and viewport projections.
- 🧪 **Heavily verified** — desktop Excel golden oracle, corpus round-trips, fuzzing, benchmarks.
- 📦 **Batteries included** — pivots, charts, tables, joins, reports, validation, protection, CLI/server.

---

## 🧭 Architecture

```mermaid
flowchart LR
    App["Your app / future UI"] --> ENG[engine]
    App --> XLSX[xlsx]
    App --> CSV[csv]
    App --> ODS[ods]
    App --> XLS[xls]
    CLI[cmd/calc-engine] --> ENG
    CLI --> XLSX
    XLSX --> ENG
    CSV --> ENG
    ODS --> ENG
    XLS --> ENG
    ENG --> FORM[formula]
    ENG --> CELL[cell]
    ENG --> FMT[pkg/format]
    ENG --> STOR[storage]
    ENG --> INT[intern]
    ENG --> COL[columnar]
```

Design in one line: **`formula` evaluates expressions, `engine` owns workbook state and recalculation, `xlsx`/`ods`/`csv`/`xls` map the model to/from file formats, and `storage`/`cell`/`format` provide the fast data layer.**

---

## 🧰 Feature tour

| | Area | Highlights |
|---|---|---|
| 🧮 | **Formula engine** | **547 built-in functions**, `LET`/`LAMBDA`, closures & recursion, dynamic arrays/spills, CSE arrays, lazy evaluation, 3D & external references, localized formula I/O, `_xlfn.`/`_xlws.` compatibility, structured table refs, R1C1 conversion |
| ⚡ | **Calculation engine** | Incremental dirty propagation, volatile/dynamic (`OFFSET`/`INDIRECT`) tracking, iterative cycle solving, deterministic workers, cancellation & rollback, calculation modes, batch coalescing, snapshots, `EngineStats`/`RecalcPatch` |
| ✏️ | **Editing & what-if** | Row/column/sheet edits with formula rewriting, copy/move/paste, fill/sort/find-replace, undo/redo, goal seek, data tables, scenarios, merged cells, sheet visibility |
| 📊 | **Tables, pivots & analytics** | Structured tables, relationships, hash joins, grouped reports, pivot tables + `GETPIVOTDATA` + pivots from joins, `RenderPivot`/`CreatePivotChart`, AutoFilter, filter views, columnar analytics |
| 📄 | **XLSX & OOXML** | Streaming worksheet read/write, shared formulas, styles/themes, conditional formatting, data validation, comments/threaded comments, hyperlinks, rich text, charts/chart sheets, pivot regeneration, external links, unknown-part passthrough, XLSM macro preservation (`vbaProject.bin` kept verbatim, never executed) |
| 🔄 | **CSV, TSV, ODS & XLS** | CSV/TSV read/write with delimiter, encoding (UTF-8/BOM/UTF-16/Latin-1), decimal-separator and quoting detection; ODS read/write (ODF 1.3, OpenFormula ↔ Excel translation incl. 3-D spans, external refs and structured tables, styles, multi-section/fraction/scientific/elapsed number formats, merges, layout, comments, rich text, names, tables, validations, conditional formatting, protection, raw chart/pivot/drawing passthrough); legacy `.xls` (BIFF8/OLE2) read-only import |
| 🔒 | **Protection & validation** | Worksheet/workbook protection flags, legacy/modern password hashes, per-cell locked/hidden styles, protected ranges with actor metadata, opt-in validation enforce/annotate/block modes |
| 🛠️ | **Automation & integration** | Headless `cmd/calc-engine` CLI/JSON server, JSON patch/viewport projections, custom Go functions, external-data resolvers, render hints (`IMAGE`/`SPARKLINE`), CSV/JSON export |

> Deeper API details live in [Project Documentation](docs/PROJECT_DOCUMENTATION.md).

---

## 📊 Quality dashboard

| Check | Result |
|---|---|
| 🧮 Built-in functions | **547** registered |
| ✅ Go tests | **577** test functions across **145** files |
| 📚 Excel golden cases | **963** cases across **16** fixtures, authored by desktop Excel 16.0 build 20625 |
| 📄 Desktop Excel reopen | **33 / 33** corpus workbooks reopen cleanly |
| 🐛 Fuzzing | **7** fuzz targets; 1-hour `FuzzFormulaEngine` campaign clean |
| ⚡ Benchmarks | **12** benchmarks; 10/10 sign-off checks pass |
| 📦 Third-party dependencies | **0** |

Reproduce locally:

```bash
go build ./...
go vet ./...
go test ./...
go test -race ./...
go run ./tools/benchsignoff            # repeatable benchmark sign-off
CALC_XLSX_CORPUS_REOPEN=1 go test ./xlsx -run TestCorpusLibreOfficeReopen
go build ./cmd/calc-engine             # optional CLI / JSON server
```

---

## ⚡ CLI & JSON server

```bash
# Evaluate formulas
go run ./cmd/calc-engine eval --cells '{"A1":2,"A2":3}' '=SUM(A1:A2)'

# Recalculate a workbook
go run ./cmd/calc-engine recalc input.xlsx -o output.xlsx

# Run the JSON HTTP server
go run ./cmd/calc-engine serve --addr 127.0.0.1:8787
```

Available commands: `eval`, `recalc`, `batch` (JSON stream via stdin), `serve`, `version`.

HTTP endpoints: `/healthz`, `/v1/evaluate`, `/v1/recalc`, `/metrics` — with body/cell/formula limits, bearer-token auth, concurrency limiting, and request timeouts.

---

## 🧱 Packages

| Package | What it does |
|---|---|
| `cell` | Coordinates, values, coercion, error codes, date serials |
| `columnar` | Optional nullable typed column tables for analytics |
| `engine` | Workbook state, calculation, names, styles, sheet metadata, analytics |
| `formula` | Lexer, parser, compiler, VM, built-ins |
| `intern` | Concurrent string interner |
| `pkg/format` | Excel number/date/text formatter |
| `storage` | Tiles, tile keys, segment storage, generational slab |
| `csv` | CSV/TSV reader/writer (dialect/encoding/decimal handling) |
| `ods` | OpenDocument Spreadsheet `.ods` reader/writer |
| `xls` | Legacy Excel 97–2003 `.xls` (BIFF8) read-only import |
| `xlsx` | OOXML `.xlsx`/`.xlsm` reader/writer (macro-preserving) |
| `cmd/calc-engine` | Headless CLI and JSON HTTP server |

---

## 📚 Documentation

| Doc | Use it for |
|---|---|
| 🚀 [How to Use](HOW_TO_USE.md) | Step-by-step tutorial with runnable examples |
| 🧭 [Architecture and Structure](docs/ARCHITECTURE_AND_STRUCTURE.md) | System design, package structure, subsystem internals |
| 📋 [Project Specifications](docs/PROJECT_SPECIFICATIONS.md) | Functional/non-functional requirements, API and storage design |
| 🗺️ [Implementation Plan](docs/IMPLEMENTATION_PLAN.md) | Delivery roadmap, gates, evidence and status |
| 🧪 [Test Plan](docs/TEST_PLAN.md) | Oracle strategy, golden/corpus fixtures, fuzzing, benchmarks, test inventory |
| 📖 [Project Documentation](docs/PROJECT_DOCUMENTATION.md) | Complete reference: packages, APIs, functions, opcodes and limitations |
| 🏷️ [Versioning](VERSIONING.md) | API stability and release policy |

---

## ⚠️ Good to know

- **Legacy CSE arrays** imported without dynamic-array metadata keep a fixed footprint; re-setting the anchor with `SetFormula` opts into dynamic arrays.
- **Data-table bodies** are cached values; `CalcAutoExceptTables` defers them until `RecalculateTables` or `Calculate`.
- **Host boundaries** — web/external-data functions (`WEBSERVICE`, `STOCKHISTORY`, `PY`, `CUBE*`, `IMPORT*`, etc.) use host resolvers; the engine makes no network or file-side-effect calls.
- **Custom `.xlsx` parts** (`sheetsModels`, `relationalModels`, `scenarioModels`, `columnarTables`, table metadata extension) round-trip through this engine; desktop Excel ignores them.
- **Format limits** — `.xls` is read-only (no writer); CSV/TSV are single-sheet values-only (formulas become their computed values, no styles); ODS round-trips modeled cells, formulas (structured references export as resolved A1 ranges), styles/multi-section number formats, merges, layout, comments, rich-text runs, named ranges, tables, validations, `calcext` conditional formatting (including icon sets and time periods), and sheet/cell protection metadata, and preserves unmodeled package parts/XML (embedded charts, pivot tables, drawings) verbatim through `PackageExtras.ODSRaw`; workbook-structure protection has no ODF equivalent, so it round-trips through a foreign-namespace `gce:workbook-protection` extension element that other ODF consumers ignore (it is preserved for this engine, not enforced by LibreOffice/Google Sheets).
- **Macros** — `.xlsm` VBA projects are preserved verbatim on round-trip and never executed.
- **Approximation boundaries** — some ETS, odd-period bond, `FILTERXML`, `PHONETIC`, DBCS and `CONVERT` cases are documented approximations.
- **OpenTelemetry** export is intentionally deferred to preserve the zero-dependency policy; telemetry is exposed via `EngineStats` and `RecalcPatch`.
- **UI is separate** — interactive grid/chart/pivot UI and desktop shell live in a separate app project.

Full details: [Known limitations](docs/PROJECT_DOCUMENTATION.md#17-known-limitations).

---

## 📜 License

[PolyForm Internal Use License 1.0.0](LICENSE). Free for internal use, including commercial internal use; third-party distribution is not permitted. This is not an OSI open-source license.
