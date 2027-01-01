# Project Architecture & Structure

This document describes how `calc-go-engine` is designed and how the
repository is organized: package layering, data structures, calculation
architecture, I/O, concurrency, and module/file boundaries.

Related documents:

- [PROJECT_SPECIFICATIONS.md](PROJECT_SPECIFICATIONS.md) — requirements,
  data model summary, API contract.
- [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md) — roadmap and status.
- [TEST_PLAN.md](TEST_PLAN.md) — verification architecture.
- [PROJECT_DOCUMENTATION.md](PROJECT_DOCUMENTATION.md) — complete API and file
  reference.

---

## 1. Architecture overview

`calc-go-engine` is a headless Go library composed of five layers:

1. **Value & coordinate primitives** (`cell`) — compact, pointer-free values,
   coordinates, error codes, coercion, and date serials.
2. **Storage & runtime support** (`storage`, `intern`, `pkg/format`,
   `internal/xdate`, `internal/xnum`) — sparse tiles, columnar segments,
   generational object slabs, string interning, formatting, numerical/date
   helpers.
3. **Formula engine** (`formula`) — lexer, Pratt parser, AST, bytecode
   compiler, stack VM, built-ins, closures/combinators, rewriting, localization.
4. **Workbook engine** (`engine`) — workbook model, dependency graph,
   recalculation (single-threaded and multi-threaded), dynamic arrays/spills,
   editing/structure/undo, what-if, diagnostics, formatting display, `.calcbin`.
5. **File I/O and tooling** (`xlsx`, `tools/oracle`) — streaming OOXML
   read/write with package fidelity; Excel golden/reopen tooling.

Design goals:

- **Excel compatibility** (semantics, formatting, dynamic arrays, files).
- **Deterministic** results across worker scheduling and cancellation states.
- **Low memory / GC pressure** via pointer-free values, sparse tiles, and
  columnar runs.
- **Zero third-party dependencies**; pure Go; no Windows/Excel requirement in
  the library or CI.
- **Fidelity first on files:** unknown content is preserved, not silently
  dropped.

---

## 2. Package architecture

```text
cell            coordinates, typed values, errors, coercion, date serials
  ^
  |-- pkg/format    Excel number/date/text formatting, locale & calendars
  |-- intern        concurrent string interner with byte ceiling
  |-- storage       sparse 16x16 tiles, columnar segments, generational slab
  |-- columnar      optional nullable typed column tables for analytics
  |-- formula       lexer, parser, bytecode, VM, LET/LAMBDA, built-ins
  |-- engine        workbook model, dependency graph, calculation, editing, undo
  \-- xlsx          streaming .xlsx reader/writer + package fidelity
      \-- tools/oracle      Excel desktop-VM golden oracle & reopen checker
      \-- tools/benchsignoff multi-trial benchmark sign-off harness

internal/xdate, internal/xnum   shared date/numeric helpers
```

Dependency rules:

- `cell` depends only on `pkg/format` and `internal/xdate`.
- `storage` depends only on `cell`.
- `columnar` is a leaf package with standard-library-only dependencies.
- `formula` depends on `cell`, `storage`, `intern`, `pkg/format`, and
  `internal/xnum`. It never depends on `engine`; the VM talks to workbooks via
  interfaces (`CellSource`, `MetaResolver`, `CellInfoResolver`, `NameResolver`,
  `TableResolver`, `SpillResolver`, `WorkbookInfoResolver`, `RangeStatsSource`,
  etc.).
- `engine` composes `cell`, `storage`, `formula`, `intern`, `pkg/format`, and
  `columnar` (for the optional range/Excel-table bridge).
- `xlsx` composes `engine`, `formula`, `cell`, `storage`.
- `tools/oracle` and `tools/benchsignoff` are developer/CI tools, not part of
  the library API.

The architecture keeps the formula VM decoupled from workbook mutation. The
engine supplies read-only snapshots through the VM's source interfaces, and the
formula package owns all parsing/evaluation semantics.

---

## 3. Repository structure

```text
.
├── README.md                 # Project overview, status, quickstart, doc links
├── HOW_TO_USE.md             # Tutorial and maintainer workflow
├── VERSION                   # Current version (1.27.13)
├── VERSIONING.md             # Semantic versioning & release checklist
├── LICENSE                   # PolyForm Internal Use License 1.0.0
├── go.mod                    # Module path + Go 1.27.5
├── docs/
│   ├── PROJECT_SPECIFICATIONS.md
│   ├── ARCHITECTURE_AND_STRUCTURE.md
│   ├── IMPLEMENTATION_PLAN.md
│   ├── TEST_PLAN.md
│   └── PROJECT_DOCUMENTATION.md
├── cmd/calc-engine/          # headless CLI and JSON HTTP server
├── cell/                     # coord.go, value.go, coerce.go, date.go, tests
├── columnar/                 # optional typed nullable column tables/analytics
├── csv/                      # CSV/TSV reader-writer: encoding, sniffing, parse, write
├── ods/                      # OpenDocument Spreadsheet reader-writer + OpenFormula/styles/features/passthrough
├── engine/                   # workbook, calc/dirty, spills, structure, undo,
│                             # display, serialize/viewport, columnar bridge,
│                             # what-if, calcbin, tests, benchmarks
├── formula/                  # lexer, parser, ast, compiler, vm, builtins_*.go,
│                             # rewrite/shift/r1c1/locale, tests, fixture JSON
├── intern/                   # concurrent string interner + tests
├── internal/
│   ├── xdate/                # 1900/1904 serial-date conversion
│   └── xnum/                 # Excel 15-significant-digit numeric helpers
├── pkg/format/               # number/date/text formatting, locales, calendars
├── storage/                  # tiles, column segments, slabs
├── xls/                      # BIFF8/OLE2 read-only import (cfb, biff, formula, style)
├── xlsx/                     # read/write/stream/shared/ooxml + corpus tests
│   └── testdata/
│       ├── corpus/           # 12 synthetic workbooks
│       └── corpus_real/      # 21 Apache POI workbooks + SOURCES.json
├── tools/oracle/             # Oracle CLI, PowerShell/RDP scripts
├── tools/benchsignoff/       # Repeatable multi-trial benchmark sign-off CLI
└── .github/workflows/ci.yml  # gofmt, vet, test, race
```

### Package/file responsibilities (source)

| Package | Key files | Responsibility |
|---|---|---|
| `cmd/calc-engine` | `main.go` | Headless CLI (`eval`, `recalc`, `batch`, `serve`, `version`), JSON evaluation and xlsx-recalc handlers with request limits, JSON-stream batch mode, bearer auth, concurrency cap, request timeouts via `EvaluateContext`/`CalculateContext`, and `/metrics` counters |
| `cell` | `coord.go`, `value.go`, `coerce.go`, `date.go` | 50-bit coordinates, 16-byte values, errors, coercion/compare/arithmetic, date serials |
| `columnar` | `column.go`, `table.go`, `aggregate.go` | Immutable typed nullable columns, builders, filter/select/take/sort, column aggregates, grouped aggregation |
| `csv` | `csv.go`, `encoding.go`, `parse.go`, `write.go` | CSV/TSV codec: `Open`/`Read`/`Save`/`Write`/`Marshal`/`Sniff`, delimiter/decimal/encoding detection (comma/semicolon/tab/pipe; UTF-8/BOM/UTF-16/Latin-1), quoted fields, locale number coercion, `TextOnly`, `QuoteAll`, line endings |
| `ods` | `ods.go`, `read.go`, `write.go`, `formula.go`, `styles.go`, `features.go`, `features_write.go`, `structured.go`, `rawxml.go` | ODF 1.3 reader/writer: streaming `content.xml`, OpenFormula ↔ Excel translation (3-D spans, external refs, structured table resolution), single/multi-section number/date styles, merges, layout metadata, hidden sheets, comments, rich text, names, tables, validations, conditional formatting, protection metadata, and raw chart/pivot/drawing passthrough |
| `xls` | `xls.go`, `cfb.go`, `biff.go`, `formula.go`, `style.go` | Read-only legacy Excel 97–2003 import: OLE2 CFB streams, BIFF8 globals/worksheets, SST/CONTINUE strings, shared/3-D formulas, styles, merges, layout |
| `storage` | `tile.go`, `segment.go`, `slab.go` | 16×16 tiles + row masks, promoted column segments, generational slabs and copy-promotion |
| `intern` | `interner.go` | Concurrent string interning, reserved empty string, byte ceiling/epoch sweep |
| `formula` | `lexer.go`, `parser.go`, `ast.go`, `compiler.go`, `bytecode.go`, `vm.go`, `lambda.go`, `arrays.go`, `slab.go`, `builtins*.go` (incl. `builtins_sheets.go`, `builtins_query.go`, `builtins_more.go`), `external.go`, `relational.go`, `rewrite.go`, `shift.go`, `r1c1.go`, `locale.go`, `future.go`, `structured.go`, `errors.go`, `random.go` | Formula pipeline, function registry/built-ins, closures/combinators, database/modern-aggregation/parity functions, Sheets compatibility/`QUERY`/external/relational hooks, rewriting, localization |
| `engine` | `engine.go`, `calc.go`, `dirty.go`, `mtc.go`, `spills.go`, `segment.go`, `rangeview.go`, `scan.go`, `names.go`, `namedfuncs.go`, `tables.go`, `table_rows.go`, `sheetmeta.go`, `styles.go`, `cell_style.go`, `autofilter.go`, `comments.go`, `hyperlinks.go`, `richruns.go`, `charts.go`, `structure.go`, `edit.go`, `paste.go`, `fill.go`, `sort.go`, `findreplace.go`, `undo.go`, `whatif.go`, `validation.go`, `conditional.go`, `protectedrange.go`, `filter.go`, `pivot.go`, `pivotrefresh.go`, `relational.go`, `relationships.go`, `joins.go`, `reports.go`, `reports_export.go`, `external.go`, `display.go`, `serialize.go`, `columnar.go`, `stats.go`, `diagnostics.go`, `calcbin.go`, `extras.go` | Workbook state, dependency graph/recalc, dynamic arrays, editing/structure, undo, what-if, Sheets models, table schema/row workflow/calculated columns/styles, AutoFilter, comments/hyperlinks/rich runs/charts, layout & print metadata, relational catalog/relationships/joins/reports/pivot refresh/extension hooks, reporting materialization/exports, authored styles, display, JSON/viewport projections, columnar bridge, persistence, telemetry |
| `pkg/format` | `general.go`, `number.go`, `date.go`, `fraction.go`, `text.go`, `conditions.go`, `display.go`, `locale.go`, `calendars.go`, `precision.go` | Format parsing/rendering, locale/calendar tables, structured display metadata (JSON-tagged), LRU cache, rounding |
| `xlsx` | `xlsx.go`, `read.go`, `write.go`, `stream.go`, `shared.go`, `ooxml.go`, `datavalidation.go`, `conditional.go`, `protectedrange.go`, `styles_augment.go`, `autofilter.go`, `comments.go`, `hyperlinks.go`, `columnar.go`, `sheetsmodels.go`, `relationalmodels.go`, `layout.go`, `charts.go`, `pivotwrite.go` | Streaming OOXML read/write, shared-formula compression, data-validation/conditional-format/protected-range/auto-filter mapping, styles-doc augmentation for authored styles/dxfs, comments/VML, links, columnar-table part round-trip, custom sheets-model part round-trip (filter views/render hints/protected-range actor metadata), custom relational-model part round-trip (relationships/joins/reports), page setup/outlines, authored charts and pivot layout export, package fidelity, XLSM macro preservation (`vbaProject.bin`/content type), OOXML escaping/ordering |
| `tools/oracle` | `main.go`, `oracle.ps1`, `run.sh`, `reopen.ps1`, `reopen.sh` | Golden manifest emit/merge, Excel COM evaluation, workbook export/reopen check |
| `tools/benchsignoff` | `main.go` | Pinned-GOMAXPROCS, multi-trial benchmark sign-off with hardware context and target checks |

Test files and the complete file inventory are listed in
[PROJECT_DOCUMENTATION.md Appendix B](PROJECT_DOCUMENTATION.md#19-appendix-b--complete-file-inventory),
and test cases in [TEST_PLAN.md](TEST_PLAN.md).

---

## 4. Core data model and storage architecture

### 4.1 Coordinates and references

- `cell.Coord` packs sheet (16 bits), row (20 bits), column (14 bits) into
  50 bits; top bits are zero for canonical map keys.
- Columns use bijective base-26 (`A`=0 … `XFD`=16383); sheet names are
  case-insensitive for lookup while preserving display casing/escaping.
- References in formulas become `RefNode`/`RangeNode`/`StructRefNode` AST
  nodes. At evaluation time they may become `TypeReference` values backed by
  range views; `formula` resolves them against `CellSource`/`SpillResolver`
  interfaces. Whole-column/row refs (`A:A`, `1:1`) are supported; union refs
  (`(A1:A2,B1:B2)` and top-level comma lists in defined-name bodies) are
  supported for `AREAS`, `INDEX` `area_num`, and iteration-based functions
  across same-sheet, cross-sheet, and expanded 3D-span areas; 3D sheet spans
  (`Sheet1:Sheet3!A1`, whole columns/rows) expand to multi-sheet reference
  areas, and external workbook references (`[Book.xlsx]Sheet1!A1`, ranges,
  whole columns/rows) compile to host-resolved operands evaluated through
  `ExternalRefResolver`.

### 4.2 Cell values

`cell.CellValue` is a 16-byte pointer-free struct:

```go
type CellValue struct {
    Type   ValueType   // empty, number, bool, string, error, array, reference, lambda, entity, omitted
    Err    ErrorCode   // Excel error code
    Bool   bool
    _      byte
    Handle uint32      // interned string ID or packed slab handle
    Num    float64     // number or date/time serial
}
```

- Active-field invariants prevent dirty fields; constructors and
  `AssertValid`/`Validate` enforce them.
- Strings are interned (`Handle`); `0` is reserved for `""`.
- Arrays, lambdas, and references live in generational slabs referenced by
  packed `(slot, generation)` handles; stale generations panic as internal
  invariant violations.
- `TypeOmitted` exists only inside lambda call frames and cannot be stored in
  tiles or arrays; runtime-only slab values (`TypeArray`, `TypeReference`,
  `TypeLambda`, `TypeEntity`) are also rejected by `AssertStoredValid` (spills
  store scalar elements).
- IEEE `NaN`/`±Inf` are never stored as numbers; operations producing them
  return `#NUM!` (division by zero returns `#DIV/0!`).

### 4.3 Sparse tiles, column segments, and slabs

- **Tiles:** `storage.Tile` stores 256 `CellValue`s (`16×16`) plus populated
  row masks and mutation version. A tile key packs `(SheetID << 32) | (Row>>4
  << 16) | (Col>>4)`. Range iteration scans masks with `bits.TrailingZeros64`.
- **Column segments:** contiguous vertical runs of ≥64 numeric/empty cells are
  promoted to `storage.ColumnSegment` (values + valid mask). Promotion is
  blocked across spill anchors/ghosts; non-numeric writes split/demote;
  structural row/column/sheet edits re-index; snapshots keep COW descriptors.
  Segment-backed range scans power fast `SUM`/`AVERAGE`/`MIN`/`MAX`/`COUNT`.
- **Object slabs:** `storage.Slab` is the base generational allocator;
  `TransientSlab` is a per-evaluation bump arena for intermediate arrays/lambdas/
  references; `DurableSlab` is coordinator-owned durable storage for committed
  spill `ArrayMatrix` objects; `SlabPromoter`/`CopyPromoteHandle` deep-copies
  reachable object graphs from transient to durable slots with visited-set
  memoization. Undo `EditCommand`s carry `PreSlabPins`/`PostSlabPins` so handles
  survive undo/redo and are reclaimed on redo-tail truncation.
- **String interner:** concurrent `intern.Interner` with reserved empty ID,
  configurable `MaxInternedBytes` (default 512 MB), epoch sweep with recycled
  ID slots, payload plus estimated structural overhead accounting, and pinning
  from cells/formulas/opaque formulas, live snapshots, open undo groups, and
  undo/redo history. Exceeding the ceiling returns `#NUM!` inside formulas.
- **Copy-on-write snapshots:** `engine.Snapshot` is an immutable view of tiles,
  formulas, metadata, styles, names, tables, spills/arrays, column segments,
  data tables, settings, and `PackageExtras`. Snapshots are published on demand
  (`PublishSnapshot`) and shared by readers without locking; writers stage
  changes and publish a new view.

---

### 4.4 Serialization-friendly viewport/patch layer

To keep the engine headless while enabling a JSON/Wails frontend:

- `engine/serialize.go` defines `CellValueData`, `CellUpdate`, `PatchUpdate`,
  and `DisplayCell` DTOs with JSON tags. `EncodePatch` resolves interned string
  handles and error literals so no `Handle`/slab internals leave the engine.
- `ViewportCells` (on both `Snapshot` lock-free and `Workbook` under the write
  lock with pending auto-calc applied) scans an inclusive rectangle row-major
  and returns sparse cells that are non-empty or styled, along with the
  rendered `Display` string and structured `format.SectionMeta`.
- `pkg/format` display metadata structs (`FormatColor`, `SectionMeta`,
  `FormatMeta`, `DisplayResult`) carry JSON tags for the same transport path.
- Existing incremental mechanisms (`Patch`, `BeginBatch`/`CommitBatch`,
  `CalculateContext`, `DisplayWithOptions`) remain unchanged; these additions
  are additive projections over snapshots/patches.

### 4.5 Columnar analytics layer (`columnar`)

The optional `columnar` package provides structured analytics alongside the
sparse cell grid:

- **Columns:** immutable named columns with `KindNumber` (float64),
  `KindBool`, or `KindString`, a bitmask validity vector for nulls, typed
  builders (`NewNumberBuilder`/`NewBoolBuilder`/`NewStringBuilder` with
  `Append*`/`AppendNull`/`Build`), and accessors (`Number`/`Bool`/`String`,
  `IsNull`, `Count`, `NullCount`). Column aggregates (`Sum`, `Min`, `Max`,
  `Mean`) skip nulls.
- **Tables:** `NewTable` validates equal lengths, non-empty/unique names;
  `Select` shares immutable columns; `Filter`/`Take` gather rows; `SortBy` is
  stable with nulls last; `GroupBy` encodes multi-column keys, preserves
  first-seen group order, keeps key column types/nulls, and computes
  `AggCount`/`AggSum`/`AggMin`/`AggMax`/`AggMean` numeric outputs.
- **Engine bridge:** `engine/columnar.go` adds `Snapshot.ColumnarTable`
  (inclusive range → table with per-column type inference; empty → null,
  mixed/error → string), `Snapshot.ColumnarTableFromTable` (named Excel table
  data rows, excluding header/totals rows, preserving column names and table
  name), and workbook-owned named tables (`SetColumnarTable`,
  `DeleteColumnarTable`, `ColumnarTableByName`, `ColumnarTables`) exposed in
  snapshots and undo state.
- **Formula addressing and persistence:** `formula.ColumnarTableResolver` lets
  structured references (`Table[Column]`, headers/all sections, column ranges,
  bare table names) materialize columnar data as arrays, and `TABLEJOIN`
  resolves stored columnar tables as a fallback after joins/Excel tables.
  Excel tables keep precedence and Excel/columnar name collisions are rejected.
  Stored tables persist in `.calcbin` and in a modeled `.xlsx`
  `xl/columnarTables.xml` part (workbook relationship and content-type
  override), consumed on read and regenerated on write; the grid remains the
  authoritative workbook model for cell data.

## 5. Formula pipeline architecture

### 5.1 Lexer

`formula/lexer.go` tokenizes en-US canonical formulas (and localized input via
`InputLocale` translation): numbers, strings, booleans vs `TRUE()`/`FALSE()`,
error literals, identifiers, A1/R1C1/whole-row/column/structured references,
operators, array braces/separators, whitespace intersection, and `@`/`#`
operators. `MaxFormulaChars` (8,192) bounds input; syntax errors become
`*formula.ParseError` with source position/context.

### 5.2 Parser and AST

`formula/parser.go` is a Pratt parser with Excel precedence:

| Precedence | Operators | Associativity |
|---|---|---|
| 8 | `:` range, space intersection, `,` union | left |
| 7 | unary `+`/`-` | right/chained |
| 6 | `%` | left postfix |
| 5 | `^` | left (Excel quirk: `2^3^2 = 64`) |
| 4 | `*`, `/` | left |
| 3 | `+`, `-` | left |
| 2 | `&` | left |
| 1 | `=`, `<>`, `<`, `<=`, `>`, `>=` | left |

AST node types cover literals, unary/binary, range/union/implicit/spill,
calls, lambdas, `LET` bindings, names, structured references, arrays, and
omitted parameters. Static arity checks run for built-ins; closure arity is
checked at runtime.

### 5.3 Compiler and bytecode

`formula/compiler.go` compiles ASTs into `formula.Program` bytecode:
constant/ref/range pools, instructions (`OpPushConst`, `OpLoadCell`,
`OpLoadRange`, arithmetic/compare/concat, `OpCall`, `OpCallLazy`,
`OpCallRef`, scopes/locals, lambda/closures, array/spill/union ops),
shared formulas, `Volatile` marking, and program caches keyed by formula ID
and sheet. `LET` bindings use local slots; lambda closures capture by value
with `SelfName` for defined-name and LET recursion. Closure tail-call flags
apply only to true tail positions (not operands of operators, arrays, or other
arguments); engine compilation permits deferred callable names that resolve at
runtime.

### 5.4 Virtual machine

`formula/vm.go` is a stack VM with:

- Excel coercion/error propagation; spreadsheet errors are values, never Go
  panics.
- Eager, lazy-thunk, reference-returning (`RefFn`), and array-aware built-in
  dispatch; function registry with 547 built-ins (including `GETPIVOTDATA`
  through an optional `formula.PivotResolver`, external-data functions through
  an optional `formula.ExternalResolver`, `RELATED`/`TABLEJOIN` through
  optional relationship/join resolvers, and process-wide custom functions
  registered with `formula.RegisterFunction`).
- Array lifting/broadcasting; element-wise errors; `IF`/`IFERROR`/`IFNA`
  per-element semantics; array-aware reducers.
- Dynamic dependency recording (`INDIRECT`/`OFFSET`/`INDEX`) through dynamic
  refs.
- Spill resolution (`A1#`) and implicit intersection (`@`).
- Volatile memoization per top-level cell evaluation (keyed by program/function/
  call-site/argument hash); deterministic PRNG seeded from workbook seed/epoch/
  anchor.
- Resource caps and cancellation checks (`vm.checkCancel()` every 1,024 VM
  instructions, array sizes against `MaxArrayCells`, heap-backed non-tail
  closure call frames against `MaxLambdaRecursion`, tail iterations against
  `MaxTailIterations`). Closure calls execute on explicit `execFrame` frames
  in the VM loop, so deep non-tail recursion does not grow the Go stack.
- Lazy `IF` family never evaluates untaken branches; `AND`/`OR`/`XOR` evaluate
  all arguments as in Excel.

### 5.5 Functions, LET/LAMBDA, and dynamic arrays

- **Built-ins:** registered in `formula/builtins.go` and family files
  (`builtins_aggregate.go`, `builtins_math_*.go`, `builtins_stats*.go`,
  `builtins_text*.go`, `builtins_date*.go`, `builtins_lookup*.go`,
  `builtins_financial*.go`, `builtins_array*.go`, `builtins_combinators.go`,
  `builtins_v3_*.go`, etc.) using `register`, `registerRef`, `registerRefFn`,
  `registerLazy`, `registerAcceptOmitted`, and `markArrayAware`.
- **LET/LAMBDA:** lexical scopes, capture-by-value, currying, optional
  parameters/`ISOMITTED`, heap-backed non-tail recursion up to
  `MaxLambdaRecursion`, tail-call trampolining, named/LET recursion, deferred
  runtime resolution of lambda-valued defined names (no formula re-setting when
  names are defined later), and combinators (`MAP`, `REDUCE`, `SCAN`, `BYROW`,
  `BYCOL`, `MAKEARRAY`).
- **Arrays/spills:** `ArrayMatrix` holds row-major values. Top-level array
  results spill into ghost cells with deterministic upper-left-first conflict
  resolution; blocked anchors store `#SPILL!` and report blockers; CSE arrays
  commit atomically into fixed rectangles; nested arrays/lambdas are rejected
  at commit; `#` refers to exact spill/CSE footprints. Re-setting a CSE anchor
  through `SetFormula` clears the fixed footprint and promotes it to dynamic
  spill semantics. Imported `t="array"` formulas without `cm`/XLDAPR metadata
  remain fixed CSE footprints; metadata-backed dynamic anchors re-spill.

### 5.6 Google Sheets compatibility and extension hooks

- `formula/builtins_sheets.go` implements regex, array-shaping, conversion,
  and counting built-ins with scalar lifting through the existing `liftCall`
  path.
- `formula/builtins_query.go` contains a self-contained tokenizer, parser, and
  evaluator for the `QUERY` subset, producing an `ArrayMatrix` that spills like
  any other dynamic array.
- `formula/external.go` defines transport `ValueSpec`, `ExternalResult`,
  `ExternalResolver`, `ExternalRefResolver`, the external-data wrappers
  (volatile at compile time), `CustomFunction`/`RegisterFunction`, and
  `RenderHint` capture via per-VM slices drained through `TakeRenderHints`.
  External workbook references compile to `OpLoadExternalRef` and resolve
  through `VM.SetExternalRefResolver` / `Workbook.SetExternalRefResolver`
  (falling back to an `ExternalResolver` that implements the interface, then
  to cached external sheet data via `engine/external_cache.go`).
- Engine-side models live in dedicated files: `namedfuncs.go`,
  `validation.go`, `conditional.go`, `protectedrange.go`, `filter.go`,
  `pivot.go` (`PivotTable`, `PivotLayout`/`SetPivotLayout` headless layout
  editing, record-backed `GETPIVOTDATA` resolution), `pivotrefresh.go`,
  `cell_style.go`, `external.go`, and `external_cache.go`.
  `engine/external_cache.go` models cached external workbook sheets
  (`ExternalBookCache`/`ExternalSheetCache`/`ExternalCell`), exposes
  `SetExternalBookCache`/`ExternalBookCache`/`ExternalBookCaches`/
  `DeleteExternalBookCache`, carries caches in snapshots/undo/`.calcbin`, and
  provides an `ExternalRefResolver` fallback when no host resolver is installed.
  Snapshot publication
  exposes immutable copies and evaluation/validation helpers run against either
  the live workbook or a snapshot with deterministic results.
- Render hints and external resolvers are wired into sequential, worker-pool,
  and cyclic calculation paths; worker tasks carry hinted results back to the
  coordinator commit.

### 5.7 Relational catalog, relationships, joins, and reports

- `engine/relational.go` defines a `relationalCatalog` abstraction over live
  workbooks and snapshots: it reads defined tables (skipping header/totals
  rows), resolves qualified/unqualified field names, canonicalizes join keys
  (typed number/bool and case-insensitive text), performs hash joins bounded by
  the catalog join row limit (`DefaultMaxJoinRows` 1,048,576 by default,
  configured per workbook via `SetMaxJoinRows`; over-limit errors wrap
  `ErrJoinRowLimit`), and evaluates sources recursively with cycle detection.
  Saved joins may reference tables or other saved joins, so multi-table joins
  are chains of two-input joins.
- `engine/relationships.go` stores table relationships with cardinality,
  implements first-match `Related` lookup and report-only (non-blocking)
  `ValidateRelationship` referential-integrity checks, and adapts the workbook
  to `formula.RelationshipResolver`.
- `engine/joins.go` stores/validates/evaluates `JoinSpec` definitions, holds the
  undoable/`.calcbin`-persisted join row cap (`SetMaxJoinRows`/`MaxJoinRows`),
  and adapts both live and snapshot catalogs to `formula.JoinResolver` for
  `TABLEJOIN`.
- `engine/reports.go` normalizes and evaluates grouped `ReportSpec` definitions
  over joined/table datasets with record filters, deterministic grouping,
  aggregation through the shared pivot aggregator, sorting, limits, and
  fraction-based `percentOfTotal` values (`#DIV/0!` when the total is zero).
- `formula/relational.go` registers `RELATED` and `TABLEJOIN` as array-aware,
  volatile built-ins backed by optional VM resolver interfaces.

### 5.8 Table workflow, reporting output, and OOXML authoring

- `engine/table_rows.go` adds schema constraints (`PrimaryKey`,
  `RequiredColumns`, `ColumnTypes`) validation and row operations over
  auto-expanding tables. `AppendTableRow` inserts before totals rows or expands
  the table range, enforces constraints/relationships/protection, and nests
  structural reshapes with undo disabled so the whole operation is a single
  undo record.
- `engine/reports_export.go` materializes evaluated joins, reports, pivots, and
  ranges into sparse sheet rectangles or CSV/JSON text; `RenderPivot` writes a
  pivot grid into its modeled rectangle (clearing stale cells and updating the
  rectangle) and `CreatePivotChart` renders the pivot and registers an authored
  chart whose categories/series reference the rendered cells. Sheet writes
  capture state, write through the normal cell path (preserving protection/spill
  checks), and commit one full edit. `DrillReport`/`DrillPivot` filter source
  records by group/row-column key tuples.
- `engine/cell_style.go` stores `CellStyleSpec` definitions keyed by style
  index: authored specs append new definitions, while `SetStyleSpec` stores
  in-place edits for existing imported records and `StyleSpec`/`StyleSpecAt`
  parse imported `cellXfs` (fonts including name/strike/vertical-align, fill
  patterns with fg/bg colors, borders including diagonal,
  alignment/wrap/rotation/indent/shrink-to-fit, number formats, protection)
  when no modeled override exists. Number formatting consults modeled specs
  before imported formats, and `ApplyFilterView` writes hidden-row metadata.
  `engine/style_defaults.go` adds per-sheet column/row default style maps
  (`wb.colStyles`/`wb.rowStyles`, mirrored in snapshots, undo state, CalcBin,
  xlsx `<col style>`/row `s`, ODS `table:default-cell-style-name`, and XLS
  ROW/COLINFO XF defaults). Effective style resolution is cell override → row
  default → column default; `SetColumnStyle`/`SetRowStyle` (and bulk/index
  variants) apply a default in one publish and undo record, and `ClearFormats`
  clears defaults intersecting the cleared rectangle. Style edits and
  `ClearContents` record sparse undo deltas (`styleDelta`/`cellDelta` in
  `engine/undo.go`) instead of full workbook-state snapshots, restoring exact
  style indices, `styleSpecs` entries, and spill/array footprints.
- `xlsx/conditional.go`, `xlsx/protectedrange.go`, and
  `xlsx/styles_augment.go` convert modeled conditional formatting/protected
  ranges to OOXML and back (including `iconSet`/`timePeriod` rules,
  `securityDescriptor`, and auto-filter color-filter `dxf` entries), appending
  font/fill/border/number-format/dxf records to `styles.xml` and patching
  selected existing `<xf>` entries for imported style edits (including extended
  font/fill/border/alignment fields); untouched entries remain verbatim.
  Unknown rule types/extensions and malformed shapes stay in
  `PackageExtras.SheetElements` verbatim.

### 5.9 AutoFilter, content/layout authoring, charts, and parity functions

- `engine/autofilter.go` stores list/custom/top10/dynamic/color/icon column
  criteria over worksheet ranges or tables, evaluates using the shared filter
  context (reusing `filterConditionMatches`/`filterCompare`, plus
  column/row-level styling and icon-set overlays), and materializes hidden rows
  using the same undoable full-edit pattern as filter views.
  `xlsx/autofilter.go` maps list `<filters>`, `<customFilters>`, `<top10>`,
  `<dynamicFilter>`, `<colorFilter>`, and `<iconFilter>` criteria plus
  column hidden/show button attributes to/from `<autoFilter>` on worksheets and
  table parts; unknown/malformed filter shapes (`dateGroupItem`, `extLst`) are
  preserved.
- `xlsx/sheetsmodels.go` persists filter views, render hints, and protected-range
  actor metadata in a custom `xl/sheetsModels.xml` part with workbook
  relationship/content-type override; read consumes the part and merges actor
  metadata onto standard protected ranges, while write regenerates it
  deterministically only when those models are present.
- `xlsx/relationalmodels.go` persists relationships, joins, and reports in a
  custom `xl/relationalModels.xml` part with workbook relationship/content-type
  override; read consumes the part and resolves chained join dependencies in any
  XML order before reports, while write regenerates it only when relational
  models are present.
- `xlsx/scenariomodels.go` persists cross-sheet scenarios in a custom
  `xl/scenarioModels.xml` part with workbook relationship/content-type override
  and sheet-indexed typed inputs; single-sheet scenarios stay in worksheet
  `<scenarios>` groups, read consumes the part and applies it after sheet
  loading, and write regenerates it only when cross-sheet scenarios exist.
- `xlsx/tablemeta.go` embeds table schema constraints (`PrimaryKey`,
  `RequiredColumns`, `ColumnTypes`) and outgoing table relationships in a
  modeled `<extLst>` extension (`urn:calc-go-engine:table:1`) inside table
  parts; read defers table-embedded relationships until all tables register and
  falls back to an unconstrained table on malformed metadata, while write emits
  deterministic metadata only when present and regenerates table XML when
  modeled metadata changes.
- `engine/comments.go`, `engine/hyperlinks.go`, and `engine/richruns.go` store
  note, link, and authoring-run models keyed by cell coordinate. Structural row/
  column/sheet edits remap them alongside rich-text metadata; `xlsx/comments.go`
  generates/parses `commentsN.xml` + `vmlDrawingN.vml` (merging threaded-comment
  root fallback notes with explicit legacy notes and suppressing imported
  fallback notes on read), `xlsx/hyperlinks.go` generates `<hyperlinks>` while
  reusing preserved external relationship IDs where possible, and
  `engine/richruns.go` turns runs into `<r><rPr>…<t>` XML.
- `engine/sheetmeta.go` adds outline/collapsed maps, gridlines/zoom, and
  `PageSetup`/`PageMargins`; `xlsx/layout.go` parses/writes worksheet view,
  print-options, margin, page-setup, and header/footer elements plus
  `_xlnm.Print_Area`/`_xlnm.Print_Titles` workbook defined names.
- `engine/charts.go` models column/bar/line/area/pie/doughnut/scatter charts
  with grouping, legend placement/omission, data labels, axis titles, scatter
  style, doughnut hole size, literal series names (`ChartSeries.NameLiteral`),
  and chart-sheet placement (`Chart.ChartSheet`); `xlsx/charts.go` plans
  drawing/chart part names, writes drawing anchors or chartsheet parts + chart
  XML + relationships, and parses authored and imported worksheet/chart-sheet
  charts into models (sidecar `chartStyle`/`chartColorStyle` parts are consumed
  rather than modeled; duplicate names are disambiguated). `xlsx/pivot.go`
  loads imported pivot definitions/caches (including worksheet sources) and
  consumes source parts when every pivot parses; `xlsx/pivotwrite.go` exports
  pivot table/cache-definition/cache-record parts, workbook `pivotCaches`, and
  sheet/workbook relationships for pivots with a worksheet `Source` or cached
  `Records`/join source; source-less caches omit `worksheetSource` and set
  `refreshOnLoad="0"`, cache IDs avoid collisions with preserved entries, and
  unparsed/malformed pivots remain preserved in `PackageExtras`.
- `formula/builtins_more.go` implements the database family, `PERCENTOF`,
  `REGEXTEST`, `GROUPBY`/`PIVOTBY` (using the existing lambda invocation
  helpers), conversion helpers, and date-basis financial functions.

### 5.10 Formula breadth families

- `formula/builtins_engineering.go` implements bitwise functions, signed
  base-2/8/16 conversions, complex parsing/formatting over `math/cmplx`,
  Bessel/special functions (`BESSEL*`, `ERF*`, `DELTA`/`GESTEP`), and the
  `CONVERT` unit table.
- `formula/builtins_math_extra2.go` adds sum-of-powers/series helpers,
  precision rounding, inverse/reciprocal trig, and matrix
  determinant/inverse (`MDETERM`/`MINVERSE`).
- `formula/builtins_stats_dist.go`, `builtins_stats_extra2.go`, and
  `builtins_stats_ets.go` add distributions/tests, descriptive statistics,
  least-squares regression (`LINEST`/`LOGEST`/`TREND`/`GROWTH`) with
  normal-equation inversion, pre-2010 aliases/A-variants, and deterministic
  Holt/Holt-Winters ETS forecasts.
- `formula/builtins_financial_more.go` adds coupon schedules, bond/duration/
  accrual pricing and yield solvers, French depreciation, T-bill, cumulative
  loan payment, and cash-flow functions.
- `formula/builtins_text_web.go` and `formula/builtins_data.go` add percent
  encoding, Thai baht text, a capped compact XML/XPath subset for `FILTERXML`,
  byte variants, epoch conversion, `TRIMRANGE`, `FIELDVALUE`, `EUROCONVERT`, and
  external-resolver routing for `WEBSERVICE`/`STOCKHISTORY`/`PY`/`CUBE*`;
  distribution CDF/range/inverse paths use regularized beta/gamma plus a
  shorter-tail cap for `HYPGEOM.DIST`.

### 5.11 3D sheet references and external workbooks

- The lexer recognizes 3D sheet spans (`Sheet1:Sheet3!`, `'Sheet 1:Sheet 3'!`,
  `'Sheet 1':'Sheet 3'!`) and external workbook qualifiers
  (`[Book.xlsx]Sheet1!`, `'[Book.xlsx]My Sheet'!`, quoted paths with `[Book]`),
  attaching resolved sheet IDs or workbook/sheet names to the following token.
- The parser builds 3D `RangeNode`/`RefNode`/whole-row/column spans and
  `ExtBook`/`ExtSheet` metadata; the compiler lowers 3D spans to
  `Program.Ranges3D` (`OpLoadRange3D`) and external refs to
  `Program.ExternalRefs` (`OpLoadExternalRef`).
- The VM expands 3D spans into one `RangeRect` per sheet in a multi-area
  reference (`Value.Span3D`); `eachCell` and `rectCells` iterate every area
  (criteria functions and `VSTACK` stack areas vertically), `HSTACK` places
  span areas side by side, and bare scalarization, implicit intersection,
  array lifting, direct operators, and single-cell scalar calls yield `#VALUE!`.
  External refs call the host `ExternalRefResolver` (or an `ExternalResolver`
  that implements it), then fall back to cached external sheet data; unresolved
  refs yield `#REF!`.
- Engine dependency consumers (`collectPrecedents`, the reverse dep index,
  diagnostics/precedents, spill readers) expand `Ranges3D` through
  `Range3D.Rects()`. Rewrites shift 3D coordinates when row/column edits touch
  the span, retarget/collapse span endpoints on sheet deletion, and preserve
  external refs verbatim.

### 5.12 CLI and HTTP service architecture

- `cmd/calc-engine` keeps all evaluation state per request: `EvaluateContext`
  builds a fresh single-sheet workbook, applies cells/formulas, runs
  `CalculateContext`, and projects snapshot values/display/formula metadata.
  `recalcBase64` decodes base64 `.xlsx`, runs `xlsx.Read` + `CalculateContext`,
  and optionally marshals the result.
- The `server` wraps `/v1/evaluate`, `/v1/recalc`, `/healthz`, and `/metrics`:
  it checks optional constant-time bearer auth on `/v1/*`, acquires a buffered
  channel slot for concurrency limits (429 + `Retry-After` when full), derives a
  per-request timeout context, and increments atomic request/error/rejection
  counters exposed by `/metrics`. Timeout/cancellation errors map to 504/408.
- The `batch` command streams `BatchRequest` objects through a
  `json.Decoder`, executing each via the same `EvaluateContext`/`recalcBase64`
  paths and emitting one `BatchResponse` per input object.

### 5.13 OOXML modeling depth

- `xlsx/external.go` scans snapshot formula-bearing text with the formula lexer
  for external workbook tokens, plans `xl/externalLinks/externalLinkN.xml`
  parts in first-seen book order, merges newly authored entries into preserved
  `workbook.xml` `<externalReferences>` raw XML, preserves existing external
  link parts/relationships, and writes `externalBook`/`sheetNames` plus
  cached `sheetDataSet` rows/cells from `Snapshot.ExternalBookCaches`,
  `externalLinkPath` relationships, and content types. On read it imports
  `sheetDataSet` values from preserved external-link parts into workbook
  caches so references resolve without a host resolver.
- `xlsx/threadedcomments.go` consumes worksheet `threadedComment` relationships
  into the `engine.ThreadedComment` model and writes per-sheet
  `xl/threadedComments/threadedCommentN.xml` parts plus a shared
  `xl/persons/person.xml` (merged into preserved person parts). IDs/person IDs
  are GUIDs, replies use `parentId`, resolved threads carry `done="1"`, and
  existing person parts keep their original bytes for existing authors. Thread
  roots also project into legacy comments/VML fallback notes through the comment
  plan; read consumes threaded parts first and suppresses matching fallback
  legacy notes while retaining genuine legacy notes.
- `engine/names.go` resolves workbook-scoped names with unqualified references
  against the calling sheet via cached per-sheet compiled programs
  (`Workbook.nameProgs sync.Map`), while sheet-local names and explicitly
  qualified bodies stay anchored; dependency collection, volatility checks, and
  incremental recalculation use the same calling-sheet context.

### 5.14 Semantic and structural fidelity

- Workbook-scoped name entries carry immutable per-sheet `variants` for
  unqualified bodies shifted by structural row/column edits or moves;
  `rewriteWorkbookNameEntry` rewrites every calling sheet's effective body,
  `DeleteSheet` remaps/promotes variants, snapshots expose `NameVariants`,
  `.calcbin` persists them, and `.xlsx` export emits them as sheet-local
  defined names (skipping sheets that already define a local name).
- Name entries marked `opaque` (via `SetOpaqueName` or `.xlsx` import fallback)
  keep uncompiled bodies for verbatim round-tripping; name resolution returns
  an unbound program so evaluation yields `#NAME?`, and structural rewrites use
  tolerant tokenization while preserving the opaque marker.
- `formula.AggregateFormulaResolver` reports compiled `SUBTOTAL`/`AGGREGATE`
  calls anywhere in a formula (implemented by the engine live source,
  data-table evaluator, and snapshots), with formula-text scanning fallback;
  `RowVisibilityResolver`/`ColumnVisibilityResolver` (source, metadata
  resolver, or `SetRowVisibility`/`SetColumnVisibility`) expose hidden
  rows/columns. 100-series `SUBTOTAL` and `AGGREGATE` hidden-ignoring options
  skip hidden rows and columns, overlay-based live/snapshot evaluation keeps
  visibility filtering, and `SetColHidden` marks formulas dirty for
  recalculation/undo.
- `OpMakeUnion` flattens nested unions, cross-sheet areas, and 3D span
  operands (one area per sheet); `INDEX` selects a union area via `area_num`
  and `AREAS`/iteration functions traverse all areas, while single-area
  reference/lookup consumers return `#VALUE!` for multi-area references.
  Top-level comma union lists in `DefinedName` bodies parse, evaluate, and
  persist through `NameVariant`s, structural rewrites, snapshots, `.calcbin`,
  and `.xlsx`.

---

## 6. Calculation engine architecture

### 6.1 Dependency graph

The engine tracks:

- Direct precedents/dependents per cell from compiled `Program.Refs`,
  `Ranges`, and expanded `Ranges3D` spans, including defined names and
  structured references. Workbook-scoped names with unqualified references
  compile per calling sheet so their precedents follow the calling sheet.
  External workbook references (`Program.ExternalRefs`) make formulas volatile
  but have no local cell precedents.
- Range subscriptions and spill/CSE footprint readers.
- Dynamic dependencies recorded during evaluation for `INDIRECT`/`OFFSET`/
  `INDEX`; the engine caches each formula's resolved target rectangles as range
  readers so target edits dirty dynamic formulas incrementally, and dynamic
  passes converge with a configurable pass budget (`SetMaxCalcPasses`).
- Exact-match lookup hash indices cached per VM in a least-recently-used map
  keyed by `(RangeRect, RangeVersion)` (`DefaultLookupCacheSize` 256 entries,
  `VM.SetLookupCacheSize`); the engine live source and `Snapshot` implement
  `RangeVersionSource` over tile mutation versions, while unversioned custom
  sources cache within one `Run`.
- Closure-captured cell dependencies so host formulas dirty when captured
  cells change.

Incremental recalculation builds a reverse precedence index (including
spill/CSE/data-table footprint readers/owners, inner formulas, blocked-spill
anchors, and data-table margin dependencies) and computes the dirty closure
from changed cells/metadata; volatile cells reseed each wave, cached dynamic
`OFFSET`/`INDIRECT` targets are seeded as dynamic edges and converge through
dynamic passes within the configured or automatic pass budget, while
spill-footprint growth expands and
retries the partial closure. Partial waves evaluate dirty nodes in the full
static schedule's task order (and dynamic-edge rebuilds tie-break by full
static-schedule rank) so overlapping footprints and cyclic SCCs keep
cold-recalculation parity. `Precedents`/`Dependents` diagnostics expose graph
relationships.

### 6.2 Calculation modes and waves

- **`CalcManual`** (default): mutations mark dirty; `Calculate` runs the
  dirty closure.
- **`CalcAuto`**: mutations trigger recalculation (with batch coalescing via
  `BeginBatch`/`CommitBatch`).
- **`CalcAutoExceptTables`**: data-table bodies are tracked dirty
  (`tablesDirty`) but deferred until `RecalculateTables` or explicit
  `Calculate`, including across batch-coalesced waves and automatic reads;
  deferred table work is reported in `EngineStats.PendingDirtyCount` and
  flushed when switching to `CalcAuto` (switching to `CalcManual` keeps it
  pending until an explicit calculation).

`CalcMode` is exposed on snapshots, changes participate in undo/redo, and the
mode persists in `.calcbin` and `.xlsx` `calcPr` (`calcMode="manual"`,
`"auto"`, or `"autoNoTable"`). `ReferenceStyle` (`ReferenceStyleA1`/
`ReferenceStyleR1C1`) similarly persists through snapshots, undo/redo,
`.calcbin`, and `.xlsx` `calcPr refMode`; it is presentation/input metadata,
while formulas remain stored canonically in A1 (`SetR1C1Formula` and
`R1C1FormulaText` provide the engine conversion surface).

A calculation wave captures a frozen `WaveNow` clock (so `NOW`/`TODAY` are
consistent), marks dirty nodes, builds ready layers from `InDegree`, evaluates
layers sequentially or with workers, commits results, and returns a
deterministic `Patch` sorted by `(SheetID, Row, Col)`.

### 6.3 Multi-threaded calculation (MTC)

- `SetWorkers(n)` configures a deterministic worker pool (default
  `GOMAXPROCS`).
- Ready layers are chunked into per-worker lock-free work-stealing queues;
  workers evaluate against immutable snapshots with private evaluation state
  and commit in deterministic order.
- Small layers may be evaluated sequentially for lower overhead.
- Determinism contract: 1 worker vs N workers produce identical values and
  sorted patches for the same seed/clock.
- Telemetry: `WorkerSteals`, `AllocBytesPerRecalc`, `DirtyNodesMarked`,
  `CellsEvaluated`, per-sheet stats.

### 6.4 Cycles and iterative solving

Cyclic cells are detected with strongly connected components:
non-iterative mode sets cycle members to zero and evaluates downstream;
iterative mode seeds, iterates to the configured iterations/delta/change,
and sets `#NUM!` for all members on non-convergence. `SetIterative` and xlsx
`calcPr` (`iterate`, `iterateCount`, `iterateDelta`) mirror each other.

### 6.5 Sheets models and evaluation context

Data validation, conditional formatting, and filter views evaluate through
small auxiliary contexts that can shift relative formulas to each target cell,
resolve names/tables/pivots through the same snapshot interfaces as the main
VM, and optionally evaluate against a snapshot through an isolated
`formula.NewVM`. Conditional-formatting range statistics cache numeric
min/max/avg/std-dev distributions and normalized value counts to evaluate
top/bottom N and percent, average-threshold, duplicate/unique, blank/error,
color-scale, data-bar, icon-set, and time-period rules consistently on live and
snapshot APIs.
Protected-range checks run at edit boundaries for content,
style, paste, sort, find/replace, and goal-seek operations and return
`ErrRangeProtected` for unauthorized actors. Opt-in data-validation enforcement
uses the same rule checks at write boundaries (cell/formula edits,
paste/copy/move, fill, and table rows), either blocking with
`*DataValidationError` or recording per-cell annotation issues. Validation
rules model every OOXML type/operator, prompt/error UI metadata, `HideDropDown`
(inverted `showDropDown`), and `IMEMode`; `.xlsx` imports `type="none"`,
whole-column/row and multi-range `sqref` forms, and normalizes custom formula
syntax for round-trips.
Relationships, joins, and reports
use the relational catalog for both live and snapshot reads; pivot, report, and
`TABLEJOIN`/`RELATED` evaluation share the same deterministic table/join
primitives. Authored style specs override imported number formats through the
shared formatting path, and table row workflow/validation checks run against
the same catalog and protection predicates as edits.

### 6.6 Cancellation and snapshots

`CalculateContext(ctx)` checks cancellation in VM instructions, array loops,
lookups, and solvers. On cancellation or failure, staged changes are discarded
(rollback) and the pre-wave state/snapshot remains consistent. Published
snapshots remain immutable throughout writes via copy-on-write.

---

## 7. Formatting architecture

`pkg/format` separates parsing, rendering, locale tables, and display metadata:

- **Parsers:** four-section format (`positive;negative;zero;text`), conditions,
  colors, accounting `_`/`*` rules, fractions, scientific, date/time tokens
  (`m`/`mm` disambiguation, elapsed `[h]`), CJK day tokens, Japanese era,
  Hijri/Thai calendars, and locale decimal/grouping rules.
- **Renderers:** `General` with 15-significant-digit behavior, numbers,
  date/time, fractions, scientific, accounting, and text sections; negative
  zero normalizes to `0`.
- **Structured metadata:** `FormatMeta`/`SectionMeta`/`FormatColor`/
  `DisplayResult` expose colors, conditions, accounting padding/fill for UI
  rendering; `DisplayOptions` carries width fill, locale separators, date
  system.
- **Caching:** `CompileFormatCached` uses a bounded LRU (default 256 entries,
  configurable) with stats; direct per-call APIs parse on demand.
- **Precision integration:** `RoundToFormat` supports `PrecisionAsDisplayed`,
  rounding committed and previously stored numeric input values to displayed
  precision for numeric format patterns (formula/footprint results refresh on
  calculation; the flag and rewritten inputs are undoable).
- **Theme colors:** `engine/theme.go` models the 12-slot SpreadsheetML theme
  palette (`Theme`, `SetTheme`, `DefaultTheme`, `ResolveColor`,
  `IndexedColor`, `ApplyColorTint`), persisted in snapshots, undo/redo, and
  `.calcbin`; `xlsx/theme.go` parses DrawingML `clrScheme` (`srgbClr`/`sysClr`)
  and resolves RGB/theme+tint/indexed/custom `<indexedColors>` colors for
  imported style specs and conditional-format `dxf`/color-scale/data-bar rules.

---

## 8. Editing, structure, undo, and what-if architecture

- **Formula rewriting:** structural edits tokenize/parse formulas and rewrite
  references at the token/AST level (`RewriteInsert`, `RewriteDelete`,
  `RewriteDeleteSheet`, `RewriteMove`/`RewriteMoveTo`, `RewriteMovedFormula`)
  with `RewriteContext`/`RewriteOption` table and name context; structured/table
  references (removed tables/columns, bare table names, active-table
  unqualified refs), qualified defined names, and cross-sheet moved local
  names/structured refs rewrite alongside A1/whole-row/column refs; opaque
  formulas with unsupported syntax use tolerant tokenization to rewrite
  recognizable references around unrecognized text.
- **Structural edits:** `InsertRows`/`DeleteRows`/`InsertCols`/`DeleteCols`/
  `DeleteSheet` re-index tiles, segments, spills, sheets, and metadata;
  formulas and defined names rewrite to `#REF!` where targets disappear; table
  column inserts add generated column names, column deletes prune column/schema
  and calculated-column metadata, and table calculated-column formulas rewrite
  with the active table context.
- **Clipboard/fill/sort:** `CopyRange`/`MoveRange` translate/rewrite formulas
  and include active spill ghosts (ghost-only copies become static values,
  whole-spill moves carry the anchor formula and re-spill, and partial-spill
  cuts are rejected with `ErrSpillProtected`); same-sheet `MoveRange` rewrites
  partially overlapping range references by moving contained endpoints and
  normalizing the rectangle (including whole-column/row endpoints on full-axis
  moves), while cross-sheet `MoveRange` translates fully contained ranges and
  qualifies moved references; `PasteSpecial` supports values/formats/formulas/
  column widths/transpose/skip-blanks (transposing fully relative references,
  fixing absolute references, and applying normal copy offsets to mixed
  references) and copies complete spill results on values-only paste;
  `FillSeries` supports copy/linear/day/weekday/month/year; `SortRange`
  translates formulas with blank-last/merge rules; `FindAll`/`FindReplace` cover
  values/formulas with rollback.
- **Layout/protection:** merged-cell writes redirect to anchor; sheet
  visibility/hidden rows/cols; sheet/workbook protection flags and modeled
  `SheetProtectionOptions` enforced on edits and round-tripped. Per-cell
  `CellStyleSpec.Unlocked`/`Hidden` flags drive locked/unlocked write checks
  (default cells locked) and hidden-formula reporting; permission helpers in
  `protection.go` gate formatting, insert/delete, sort/filter, hyperlink,
  object, scenario, and pivot operations, with range edits requiring every
  destination cell to be unlocked. `SortState`/`SortCondition` metadata
  (`sortstate.go`) is stored per sheet/table, shifted by structural edits,
  carried through undo and `.calcbin`, read/written as OOXML `sortState`, and
  materialized on demand through `ApplySortState`/`SortRange` (load/set keeps
  stored cell order to match Excel).
- **Undo/redo:** copy-on-write `EditCommand` snapshots/deltas with grouped
  commands, depth cap, and slab pin sets; redo-tail truncation reclaims pins.
- **What-if:** Brent/bisection `GoalSeek`/`GoalSeekWithOptions` over COW
  snapshots with rollback, exported default constants/options, and method
  selection; 1D/2D `{=TABLE(...)}` data tables evaluated via overlays with
  `CalcAutoExceptTables` deferral, cached body values refreshed on load/
  calculation, and no `FormulaText` entry for body cells; named scenario
  evaluation/apply/restore,
  with single-sheet scenarios in OOXML `<scenarios>` and cross-sheet scenarios
  in the custom `xl/scenarioModels.xml` part.
- **`.calcbin`:** versioned binary persistence of cells/formulas/styles/layout/
  names/tables/spills/data-tables/settings/package extras.

---

## 9. File I/O architecture (`.xlsx`)

### 9.1 Read path

1. Open ZIP; locate parts case-insensitively (`findPart`).
2. Parse `[Content_Types].xml`, root rels, workbook rels, and workbook.xml
   (sheets, defined names, protection, `calcPr` including `calcMode`,
   `workbookPr` date system).
3. Read `sharedStrings.xml` (plain and rich text), `styles.xml` (verbatim XML
   plus number-format and locked/hidden protection flags per style),
   `metadata.xml` (XLDAPR dynamic-array map), and `calcChain` (ignored for
   ordering); parse `xl/theme/theme1.xml` into the `Theme` palette and build a
   color resolver for RGB/theme+tint/indexed/custom-palette expressions,
   preserving theme/indexed `ColorRef` references on parsed `CellStyleSpec`
   font/fill/border colors. `cellStyles` names, `cellStyleXfs` base records,
   and cell-xf `xfId`/`apply*` flags model style inheritance for effective
   style-spec resolution and base-style propagation.
4. For each worksheet:
   - Stream pass 1: collect column widths/hidden cols, panes/freeze, merges,
     protection, sort state, table parts, shared-formula masters, and
     dynamic-array anchors (cells with `cm` referencing XLDAPR metadata and
     `t="array"`).
   - Stream pass 2: apply row heights/hidden rows, style indices, cell values/
     formulas/rich text/opaque formulas; translate shared-formula slaves;
     dynamic anchors become regular formulas (re-spilled on calc), legacy CSE
     arrays keep fixed footprints unless re-set through `SetFormula`.
5. Collect `PackageExtras`: unknown/auxiliary ZIP parts, content types,
   relationships, raw worksheet/workbook child elements, root attributes,
   chart-sheet relationship IDs, table XML, sheet root attrs.
6. Consume modeled auxiliary parts: legacy comments/VML, threaded comments
   (resolving authors from `xl/persons/person.xml`), worksheet chart drawings
   (`Chart` models), and custom model parts (`xl/sheetsModels.xml`,
   `xl/relationalModels.xml`, `xl/scenarioModels.xml`); consumed
   parts/relationships/overrides are removed from `PackageExtras` so the writer
   regenerates them.

### 9.2 Write path

1. Publish snapshot; build per-sheet cell maps from tiles, formulas, opaque
   formulas, styled empty cells, and spill metadata.
2. Build dynamic-array anchor set (spill anchors + blocked spills/dynamic
   `#CALC!`) with `cm` indices and `xl/metadata.xml` XLDAPR records; blocked
   spills/`#CALC!` emit single-cell `t="array"` with cached `#VALUE!`.
3. Emit package parts: `[Content_Types].xml`, root rels, `workbook.xml` with
   schema-ordered children and preserved raw elements/root attrs,
   `workbook.xml.rels` (including `/sheetMetadata`, `/externalLink`, and
   `/person` when needed), `styles.xml` (patched for imported style edits),
   external-link parts, threaded-comment/person parts, tables, worksheets.
4. Worksheet XML merges generated elements with preserved raw children sorted
   by OOXML CT_Worksheet schema order; preserves root namespace/compat attrs;
   emits rows for cells/hidden rows/row heights; optional shared-formula
   compression (2D rectangular and row/column runs, size-gated, verified by
   `ShiftFormula`); writes modeled
   conditional-formatting rules (including top/bottom, average, duplicate/
   unique, blank/error, icon-set, and time-period rules) with dxf styles, and
   modeled AutoFilter top10/dynamic/color/icon columns, the custom
   `xl/sheetsModels.xml` part (filter views/render hints/protected-range actor
   metadata), the custom `xl/relationalModels.xml` part (relationships/joins/
   reports), the custom `xl/scenarioModels.xml` part (cross-sheet scenarios),
   embedded table-part `tableMetadata` extensions (schema constraints
   and outgoing relationships), worksheet/table `sortState`
   elements, and `<protection>`/`applyProtection` style flags; untouched theme
   parts round-trip verbatim, while `SetTheme` changes update an existing
   `xl/theme/theme1.xml` in place or generate a new theme part with its
   relationship/content type; dxf reuse matches against the snapshot theme.
   Imported style edits emit preserved `ColorRef` theme/indexed attributes
   (`theme`/`indexed` + `tint`) instead of resolved RGB; modeled base-style and
   named-style changes patch `cellStyleXfs`/`cellStyles` sections.
5. Chart sheets are skipped in worksheet generation; modeled chart-sheet plans
   emit `xl/chartsheets/sheetN.xml` plus their drawing/chart parts and workbook
   relationship, while unmodeled chart-sheet parts/relationships remain
   verbatim. Modeled imported worksheet and chart-sheet charts regenerate
   through the normal drawing/chart plan. Imported pivots regenerate pivot
   table/cache/relationship parts and `pivotCaches` entries from models. Unknown
   parts are appended verbatim after generated parts.

### 9.3 OOXML fidelity rules

- Preserve schema child order for workbook/worksheet, including
  `<externalReferences>` before `<definedNames>` and merged new references into
  a preserved raw element.
- Preserve unknown ZIP parts, content types, root/workbook/sheet relationships,
  and raw worksheet/workbook child elements verbatim. Preserved sheet
  relationship IDs stay unchanged; generated sheet relationship IDs (tables,
  comments/VML, threaded comments, hyperlinks, charts, pivot tables) are
  allocated from unused IDs avoiding preserved and previously allocated IDs.
  Preserved raw elements are assumed to reference relationships that remain
  preserved rather than relationships consumed by modeled parts.
- Preserve existing external-link and person parts/relationships verbatim;
  append only missing persons and new external links with fresh relationship
  IDs/part names. Imported external-link `sheetDataSet` cached values load into
  workbook caches, and newly authored links emit cached values from those
  caches.
- Threaded-comment parts have no sidecar relationships; persons parts are
  workbook-scoped shared parts.
- Preserve root `xmlns:*`/`mc:Ignorable` attributes needed by preserved raw
  elements.
- Preserve `workbookPr` raw attributes and synchronize `date1904`.
- Handle chart sheets via relationship type `/chartsheet`; model chart-sheet
  drawings/charts (`Chart.ChartSheet`) and regenerate them, falling back to
  preserved parts for unsupported anchors/charts.
- Resolve all relative workbook targets under `xl/`; case-insensitive ZIP
  lookup.
- Preserve `_xHHHH_` escapes and `xml:space="preserve"`; restore `_xlfn.`
  prefixes; preserve rich text runs.
- Preserve opaque formulas with cached values; unsupported arrays saved without
  `t="array"` footprint.

---

## 10. Concurrency and determinism architecture

- **SWMR/MVCC model:** single writer (workbook mutation/coordinator) +
  immutable snapshots for lock-free readers/workers.
- **Worker-local evaluation state:** VM/slabs/PRNG volatile memo are per worker/
  per top-level cell; results commit in deterministic order.
- **Deterministic PRNG:** `math/rand/v2` ChaCha8 seeded from `(workbook seed,
  epoch, cell coordinate)`; re-running the same seed/epoch yields identical
  results regardless of scheduling.
- **Snapshot pinning:** interner entries and slab handles reachable from live
  snapshots, open undo groups, and undo/redo commands (including opaque formula
  text and undo state/delta snapshots) are pinned; unreferenced entries can be
  reclaimed and their interner slots recycled.
- **Cancellation:** context checks with rollback preserve pre-wave consistency.
- **Thread safety:** `-race` test gate with N=8 workers and concurrent snapshot
  readers.

---

## 11. Tooling and deployment architecture

- **Library deployment:** import as Go module
  `github.com/The-A-Suite/go-calc-engine`; compile into any Go binary; no
  external services or Cgo.
- **CI:** `.github/workflows/ci.yml` runs `gofmt`, `go vet ./...`,
  `go test ./...`, `go test -race ./...` on Linux with Go from `go.mod`.
- **Oracle tooling (`tools/oracle`):** developer-only CLI/manifest + PowerShell
  COM scripts driven through WinApps/FreeRDP RemoteApp on a Windows VM with
  desktop Excel:
  - `oracle emit` builds a manifest of golden cases.
  - `oracle merge` writes Excel results/metadata back to fixtures.
  - `oracle export` writes round-tripped corpus workbooks.
  - `oracle reopen-check` validates desktop Excel reopen results.
  - `run.sh`/`reopen.sh` orchestrate Linux↔VM execution.
- **Benchmark sign-off (`tools/benchsignoff`):** runs `go test -bench` across
  `cell`/`engine`/`formula`/`storage` with a pinned `GOMAXPROCS` (default 6),
  configurable trial count/benchtime/regex, parses standard and custom metrics,
  computes min/median/mean/max per metric, checks §12.2/blocker targets on the
  worst trial, and records Go/CPU/memory/governor/temperature context; supports
  text and JSON output plus optional report file.
- **Future app track:** separate repository consuming the engine public API;
  no app/UI code lives here.
- **Telemetry:** `EngineStats`/`RecalcPatch` built in; OTel spans intentionally
  deferred for zero-dependency guarantee.

---

## 12. Architecture decisions (ADRs summary)

| ADR | Decision |
|---|---|
| ADR-0001 | Engine↔app transport: in-process Go library with serialization-friendly API |
| ADR-0002 | Localized I/O from the start; internal formula model stays canonical en-US |
| ADR-0003 | Excel parity is bug-for-bug identical, including documented quirks |
| ADR-0004 | Module path `github.com/The-A-Suite/go-calc-engine` |
| ADR-0005 | PolyForm Internal Use License 1.0.0 (not OSI open source) |
| ADR-0006 | Pin latest stable Go in `go.mod`; currently 1.27.5 |
| ADR-0007 | Excel oracle production path: Windows VM + PowerShell COM (Graph deferred) |

---

## 13. Production-readiness architecture checklist

The engine is production-ready once all Production Readiness Blockers are
green in CI on the golden corpus under `-race`:

- Correctness (silent wrong answers): dynamic deps, volatile memo scope,
  wave-frozen clock, `INDEX` zero index, `SUMPRODUCT`/`MMULT` dimension errors,
  lookup bisection parity, non-transitive equality, round/epsilon snapping,
  interner ceiling/sweep, `TEXT()` parity, negative zero.
- Dynamic arrays/spills: consistent ghost reads, `#SPILL!` would-be ghosts,
  closure capture dirtying, `PrecisionAsDisplayed` consistency, recursive
  lambda parity, `REDUCE`/`SCAN` omitted initial values, array/tail/nesting caps.
- Concurrency: generation-safe slabs, cancellation snapshot consistency, MTC
  bit-for-bit determinism, unambiguous spill anchor priority, iterative SCC
  non-convergence `#NUM!`.
- File I/O: real-world round-trip preserves all ZIP parts, shared formulas
  survive structural edits, 1904 dates, `_xlfn.` restore, `_xHHHH_`/`xml:space`,
  unknown parts/`extLst` passthrough.
- Undo/redo: sheet-deletion handles restored, redo pin sets, truncation
  reclamation, `FORMULATEXT` rewritten formulas.
- Resource limits: `MaxArrayCells`, `MaxTailIterations`, `MaxLambdaRecursion`,
  `MaxNestingDepth`, 1M-cell heap/GC targets.

Current status and gate evidence are tracked in
[IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md); test evidence is in
[TEST_PLAN.md](TEST_PLAN.md).
