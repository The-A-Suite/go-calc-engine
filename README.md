# calc-go-engine

**Status: version `1.19.1` — Production Readiness hardening complete plus Google Sheets compatibility, sheet models, `QUERY`, pivot refresh, relationships, multi-table joins, reporting, table workflow/OOXML authoring, AutoFilter/table extras, comments/hyperlinks/rich text, layout & print, chart/pivot authoring (including area/doughnut and chart options), formula breadth expansion (547 built-ins), pivot export completeness, robustness caps/fuzzing, a hardened headless CLI/JSON server with batch mode, 3D sheet references, external workbook references, OOXML modeling depth (imported charts, authored external links, threaded comments, imported style editing, calling-sheet workbook names), conditional-formatting breadth, calculation-mode fidelity, semantic and structural fidelity (per-sheet structural rewrites for workbook names, hidden-column SUBTOTAL/AGGREGATE, union-reference fidelity), table and protection fidelity (per-cell locked/hidden protection styles with permission enforcement, worksheet/table sort-state persistence), style and theme fidelity (theme palette parsing, RGB/theme+tint/indexed color resolution, conditional-format colors), chart/pivot OOXML depth (chart sheets, scatter and sidecar-style charts, imported pivot regeneration), structural formula rewrite parity (structured/table refs, qualified names, tolerant opaque formulas), and extension hooks. API remains pre-2.0 and may change in minor releases.**

A headless, embeddable, Excel-compatible calculation engine written in Go:
formula parsing and evaluation, a workbook model with dependency-driven
recalculation, Excel number/date formatting, and a practical `.xlsx` subset.

> Capabilities are delivered version by version (see
> [`docs/IMPLEMENTATION_PLAN.md`](docs/IMPLEMENTATION_PLAN.md)). Incompatible
> public API changes follow [`VERSIONING.md`](VERSIONING.md); see
> [Scope limits and future work](#scope-limits-and-future-work) for documented
> limits before adopting in production.

***

## What works today

- **Core model** — bit-packed `cell.Coord`, invariant-checked `cell.CellValue`,
  64×64 tiles with populated masks, copy-on-write snapshots, generational slab,
  concurrent string interner with a 512 MB configurable byte ceiling, epoch
  sweeping, and snapshot pinning.
- **Formula pipeline** — en-US lexer, Pratt parser, bytecode compiler, stack VM,
  scalar and range references, lazy arguments, error propagation.
- **Workbook engine** — set values/formulas, dependency-ordered recalculation,
  cycles zeroed, sorted change patches, immutable snapshots. Incremental
  dirty-set recalculation tracks changed inputs through a cached reverse
  precedence index (direct refs, ranges, defined names, structured refs,
  spill/CSE/data-table footprints) and handles volatile/dynamic formulas,
  dynamic-array spills, and data tables without falling back to full-workbook
  waves: volatile cells reseed each wave, `OFFSET`/`INDIRECT` targets are
  cached and tracked as incremental precedents, and spill-footprint growth
  expands the dirty closure.
  Calculation modes (`CalcManual` default, `CalcAuto`,
  `CalcAutoExceptTables`), `BeginBatch`/`CommitBatch` coalescing,
  `EngineStats.PendingDirtyCount`, and `PrecisionAsDisplayed` rounding are
  exposed on the workbook. Dynamic `OFFSET`/`INDIRECT` references cache and
  track their resolved target ranges across waves with a configurable
  convergence pass budget (`SetMaxCalcPasses`), and `TODAY`/`NOW` freeze to
  one timestamp per `Calculate` wave. Diagnostics APIs expose `Precedents`/`Dependents`,
  `SpillBlocker` (the cell blocking a `#SPILL!` anchor),
  `SetFileName`/`FileName`/`SheetName`, and positioned `formula.ParseError`
  values from formula parses. `Display`/`DisplayWithOptions` return formatted
  text plus structured format metadata (colors, conditional sections,
  accounting padding/fill); data tables (`SetDataTable`, `=TABLE(...)`), named
  scenarios (`SetScenario`/`EvaluateScenario`), pivot-table models with
  `GETPIVOTDATA` resolution, and `GoalSeekWithOptions` cover what-if analysis.
- **Dynamic arrays & spills** — array results spill from their anchor into ghost
  cells with deterministic upper-left-first conflict resolution, `#SPILL!` for
  blocked anchors, ghost read/write protection (`ErrSpillProtected`), the `A1#`
  spill reference operator, and `SetArrayFormula` for fixed CSE footprints.
- **Concurrency & iterative solving** — deterministic worker-pool evaluation of
  independent dependency layers (`SetWorkers`, chunked work queue, private
  string interning with sorted coordinator commit), iterative circular-reference
  solving (`SetIterative`, xlsx `calcPr` round-trip), cooperative cancellation
  with pre-wave rollback (`CalculateContext`), static graph/schedule caching,
  closure-body dependency edges, fast tile-based range scans/numeric
  aggregations, and `EngineStats`/`RecalcPatch` telemetry.
- **Structure, editing & what-if** — transactional `InsertRows`/`DeleteRows`/
  `InsertCols`/`DeleteCols`/`DeleteSheet` with formula and defined-name
  reference rewriting, `CopyRange`/`MoveRange` (including cross-sheet cut/paste
  with qualified reference rewriting, same-sheet partial-overlap range
  expansion, and spill-ghost-aware copy/move), `PasteSpecial` (values/formulas/
  formats/column widths/transpose/skip blanks, including transposed formula
  reference rewriting with fixed absolute/mixed components and cached spill
  values), `FillSeries` (copy, linear,
  day, weekday, month-name/date, year), `SortRange` with formula translation,
  `FindAll`/`FindReplace`, `ClearContents`/`ClearFormats`, merged-cell write
  redirection (`MergeCells`/`UnmergeCells`), sheet visibility
  (visible/hidden/veryHidden), hidden rows/columns feeding
  `SUBTOTAL`/`AGGREGATE`, sheet/workbook-structure protection flags with
  legacy and modern OOXML password-hash modeling (`PasswordHash`,
  `SetSheetProtectionPassword`, `VerifySheetPassword`,
  `SetWorkbookStructurePassword`, `VerifyWorkbookStructurePassword`),
  copy-on-write undo/redo (`Undo`/`Redo`, grouped commands, undo depth cap,
  `EditCommand` pin sets, redo-tail truncation), Brent/bisection `GoalSeek` and
  `GoalSeekWithOptions` (exported default constants/options, method choice,
  `#REF!`/rollback safety, explicit brackets), 1D/2D
  `{=TABLE(...)}` data tables (`CalcAutoExceptTables` deferral, `.calcbin` and
  OOXML `<f t="dataTable">` round-trip), and named scenario
  evaluation/state restoration with `.calcbin`/`.xlsx` persistence.
- **App/analytics enablement** — JSON-friendly patch and viewport projections
  (`EncodePatch` → `PatchUpdate`/`CellUpdate`/`CellValueData`;
  `ViewportCells` → sparse `DisplayCell` with resolved values, display text,
  and JSON-tagged format metadata), plus an optional zero-dependency `columnar`
  package for nullable typed columns, filter/select/take/sort, aggregates,
  grouped aggregation, and snapshot range/Excel-table bridges.
- **Google Sheets compatibility & sheet models** — Sheets regex/array/text/
  validation helpers and the `QUERY` language subset (SELECT/WHERE/GROUP BY/
  PIVOT/ORDER BY/LIMIT/OFFSET/LABEL/FORMAT); named functions backed by
  `NamedFunction` metadata (`.xlsx` comment round-trip); data validation with
  all OOXML types/operators, prompt/error UI metadata, `HideDropDown`/`IMEMode`
  attributes, and whole-column/row or multi-range `sqref` round-tripping,
  `ValidateCell`/`ValidateValue` plus optional write-time enforcement modes
  (`DataValidationModeOff`/`Annotate`/`Block`, typed `DataValidationError`
  metadata, and per-cell annotations); conditional formatting evaluation (cell/text/
  formula, top/bottom N, above/below average, duplicate/unique, blanks/errors,
  color scales, data bars, icon sets, and time periods); protected ranges with actor-based
  enforcement (`ErrRangeProtected`) and unprotected subranges; filter/filter-
  view evaluation with table-scoped views; pivot refresh/calculation with
  calculated fields and deterministic `PivotGrid` output; host external-data
  resolvers (`IMPORTDATA`, `IMPORTHTML`, `IMPORTXML`, `IMPORTFEED`,
  `IMPORTRANGE`, `GOOGLEFINANCE`, `GOOGLETRANSLATE`, `DETECTLANGUAGE`); custom
  Go function registration (`formula.RegisterFunction`); and `IMAGE`/`SPARKLINE`
  render-hint capture.
- **Relationships, joins & reporting** — `Relationship` models linking defined
  tables with cardinality metadata and report-only `ValidateRelationship`
  referential-integrity checks (non-blocking, with `Related`/`=RELATED(...)`
  returning the first matching target row in table order); `JoinSpec` joins with
  inner/left/right/full execution, selected/aliased columns, and chaining over
  saved joins for multi-table joins (configurable output-row cap via
  `SetMaxJoinRows`/`MaxJoinRows`, default 1,048,576, over-limit errors wrap
  `ErrJoinRowLimit`), exposed through `EvaluateJoin`, `EvaluateJoinSpec`,
  `EvaluateJoinSource`, and `=TABLEJOIN(...)`; multi-table pivot sources
  (`PivotSource.Join`) with refresh/grid/`GETPIVOTDATA`; and grouped reports
  (`ReportSpec`/`EvaluateReport`) with filters, sorting, and limits over joined
  or base-table sources.
- **Table workflow & reporting output** — table schema constraints
  (`PrimaryKey`, `RequiredColumns`, `ColumnTypes`), `ValidateTable` /
  `ValidateTableRelationships`, and row APIs (`AppendTableRow`,
  `UpdateTableRow`, `DeleteTableRow`, `TableRowValues`) with auto-expansion,
  totals-row insertion, relationship foreign-key checks, protected-range
  enforcement, and undo/redo; schema constraints and outgoing table
  relationships also round-trip through a modeled extension in `.xlsx` table
  parts. `WriteJoinToSheet`, `WriteReportToSheet`, and `MaterializePivot`
  materialize data; `RenderPivot` writes pivot output into the modeled
  rectangle and `CreatePivotChart` builds an authored chart from the rendered
  pivot grid; `DrillReport`/`DrillPivot` drill into grouped rows; reports
  support `percentOfTotal` (fractions with `1.0` = 100%; zero grand totals
  yield `#DIV/0!`)/`runningTotal` and total rows; CSV/JSON exporters cover
  joins, reports, tables, and ranges.
- **OOXML authoring & styles** — `CellStyleSpec`/`SetCellStyleSpec` author
  fonts (name, bold/italic/underline/strike, super/subscript, size/color),
  fill patterns and foreground/background colors, borders (including
  diagonal), alignment/wrap/rotation/indent/shrink-to-fit, number formats, and
  protection flags; imported `cellStyles`/`cellStyleXfs` and cell-xf `apply*`
  inheritance are modeled with `NamedCellStyle`/`BaseStyleSpec`/
  `SetBaseStyleSpec`/`CellStyleLink`; `.xlsx` writes modeled styles by
  augmenting/patching `styles.xml`. Modeled conditional
  formatting (`<conditionalFormatting>` + dxfs, including icon-set/time-period
  rules) and protected ranges (`<protectedRanges>`, including
  `securityDescriptor`) round-trip while unknown rules/extensions remain
  verbatim; filter views, render hints, and full protected-range actor metadata
  round-trip through the custom `xl/sheetsModels.xml` part;
  `ApplyFilterView`/`ClearFilterView` materialize hidden-row filter state.
- **AutoFilter & table extras** — `AutoFilter` list/custom/top10/dynamic/
  color/icon filters with evaluation (`EvaluateAutoFilter`), apply/clear hidden
  rows, and `.xlsx` worksheet/table `<autoFilter>` round-trip; table `CalculatedColumns`
  (fill blank cells, auto-fill on `AppendTableRow`) and `TableStyle`
  (`tableStyleInfo`).
- **Comments, hyperlinks & rich text** — `Comment` cell notes with `.xlsx`
  comments/VML generation; `ThreadedComment` threads/replies with `.xlsx`
  `threadedComments` + `persons` parts and legacy comments/VML fallback notes
  from thread roots; `Hyperlink` external/internal links
  with tooltip and display text; structured `RichTextRun` authoring
  (`SetCellRichRuns`) with undo/redo, `.calcbin`, and structural remapping.
- **OOXML modeling depth** — imported worksheet charts, chart sheets, and
  charts with sidecar style/color parts parse into `Chart` models (including
  `scatter` charts and `Chart.ChartSheet`); imported pivot definitions/caches
  parse into `PivotTable` models and regenerate on save; external workbook
  references author `xl/externalLinks` parts (including cached `sheetDataSet`
  values from `ExternalBookCache`) and merge with preserved links;
  imported `styles.xml` records can be parsed and edited in place via
  `SetStyleSpec`; workbook-scoped names with unqualified references resolve
  against the calling sheet.
- **Layout & print** — outline levels/collapsed flags, hidden gridlines, zoom;
  `PageSetup`/`PageMargins` with orientation, scale/fit, centering, print
  options, headers/footers, print areas, and print title rows/columns
  (`_xlnm.Print_Area`/`_xlnm.Print_Titles`).
- **Chart & pivot authoring** — `Chart` models (column/bar/line/area/pie/doughnut/scatter with grouping, legend placement, data labels, axis titles, scatter style, chart-sheet placement, and doughnut hole size) writing
  drawing anchors or chartsheets, chart XML, and relationships with authored-chart round-trip;
  pivot tables with a worksheet source, join source, or cached records export
  pivot table/cache definition/cache records parts and workbook `pivotCaches`,
  and imported pivots/chart sheets regenerate from their models.
- **Persistence** — versioned `.calcbin` binary snapshots
  (`MarshalCalcBin`/`UnmarshalCalcBin`, `FuncTableHash`, SHA-256 checksum;
  scenarios, data tables, protection hashes, named functions, data
  validations, conditional formats, protected ranges, filter views, auto
  filters, comments, hyperlinks, charts, table styles/calculated columns, pivot
  sources/calculated fields, relationships, joins, reports, and render hints
  included), `.xlsx` data-table
  (`<f t="dataTable">`), scenario (`<scenarios>`), data-validation
  (`<dataValidations>`), named-function comment, and protection password-hash
  round-trip, custom `xl/sheetsModels.xml` persistence for filter views, render
  hints, and protected-range actor metadata, custom `xl/relationalModels.xml`
  persistence for relationships, joins, and reports, plus `.xlsx` unknown-part
  passthrough.
- **Formula breadth expansion** — engineering (`BIT*`, base conversions, `COMPLEX`/`IM*`, `BESSEL*`, `ERF*`, `CONVERT`), statistical distributions/tests/regressions (`BETA.*`, `BINOM.*`, `CHISQ.*`, `F.*`, `T.*`, `LINEST`/`LOGEST`/`TREND`/`GROWTH`, `FORECAST.ETS*`), legacy aliases and A-variants, bond/loan/accrual financial functions (`PRICE`/`YIELD`/`DURATION`/`COUP*`/`ODDF*`/`ODDL*`/`TBILL*`/`CUMIPMT`/`CUMPRINC`/etc.), matrix (`MDETERM`/`MINVERSE`), text/web (`WEBSERVICE`/`FILTERXML`/`ENCODEURL`/`BAHTTEXT`), and modern data/reference functions (`ANCHORARRAY`/`TRIMRANGE`/`FIELDVALUE`/`EPOCHTODATE`/`EUROCONVERT`).
- **`LET`/`LAMBDA` & combinators** — lexical scopes, capture-by-value closures,
  currying, optional bracketed parameters with `ISOMITTED`, defined-name and
  LET recursion, heap-backed non-tail recursion up to Excel's 5,460-level
  boundary (`MaxLambdaRecursion`), tail-call trampolining, plus `MAP`, `REDUCE`,
  `SCAN`, `BYROW`, `BYCOL`, and `MAKEARRAY`; `TYPE` reports `64` for arrays/
  multi-cell references and `128` for compound LAMBDA/entity values, while
  runtime-only array/lambda values are rejected as stored cell values.
- **547 built-in functions** — aggregates and criteria, database functions
  (`DSUM`, `DAVERAGE`, `DCOUNT`, `DCOUNTA`, `DGET`, `DMAX`, `DMIN`,
  `DPRODUCT`, `DSTDEV`, `DSTDEVP`, `DVAR`, `DVARP`), modern aggregation
  (`PERCENTOF`, `GROUPBY`, `PIVOTBY`, `REGEXTEST`), statistics/regression
  (including `AVEDEV`/`DEVSQ`), text, math (including rounding, combinatorics,
  and trig/hyperbolic), information, date/time, lookup/reference (including
  `LOOKUP` and `GETPIVOTDATA`), financial, lazy
  `IF`-family, deterministic/entropy-opt-in `RAND`/`RANDBETWEEN`/`RANDARRAY`, and dynamic-array
  shaping (`SEQUENCE`, `FILTER`, `SORT`, `SORTBY`, `UNIQUE`, `HSTACK`,
  `VSTACK`, `TOCOL`, `TOROW`, `WRAPCOLS`, `WRAPROWS`, `TAKE`, `DROP`, `EXPAND`,
  `CHOOSECOLS`, `CHOOSEROWS`), text shaping (`TEXTSPLIT`, `TEXTBEFORE`,
  `TEXTAFTER`, `VALUETOTEXT`, `ARRAYTOTEXT`), array-aware `MMULT`,
  `TRANSPOSE`, and `COUNTBLANK`, plus the 1.10 formula-breadth families
  (engineering, distributions/tests/regression, legacy aliases, bond/loan
  financial, matrix, web/text, and modern data/reference functions).
- **Defined names** — workbook and sheet-local scope, name-to-name composition,
  cycle detection, deferred runtime resolution for lambda-valued names defined
  after formulas (no re-setting needed), and opaque preservation for
  unsupported `.xlsx` name bodies via `SetOpaqueName`/`DefinedName.Opaque`.
- **Cross-sheet references** — `Sheet2!A1`, quoted `'My Sheet'!A1`, and
  sheet-qualified ranges.
- **Structured table references** — `Table1[Amount]`,
  `[[#Headers],[Amount]]`, `[#Data]`/`[#Totals]`/`[#All]`, `[@Column]`,
  column ranges, implicit `[@Column]` refs, bare table names, and `.xlsx`
  table-part round-tripping; structural row/column edits and moves rewrite
  invalidated structured/table references and keep table columns and
  calculated-column metadata synchronized.
- **Modern formula compatibility** — `_xlfn.`/`_xlfn._xlws.` function prefixes,
  the `@` implicit-intersection operator, whole-column/whole-row references
  (`A:A`, `1:1`) and union references (`(A1:A2,B1:B2)` and top-level comma
  lists in multi-area defined names), cross-sheet/3D union evaluation, and
  A1↔R1C1 reference translation including row/column shorthand
   (`formula.ToR1C1`/`formula.FromR1C1`), workbook R1C1 input/display helpers
   (`SetR1C1Formula`, `R1C1FormulaText`), and a persisted `ReferenceStyle`
   (`A1`/`R1C1`, `.xlsx` `calcPr refMode`) while stored formulas remain
   canonical A1. Union defined names persist through snapshots, `NameVariant`s,
   structural rewrites, `.calcbin`, and `.xlsx`; single-area-only
   reference/lookup functions return `#VALUE!` for unions.
- **Localized formula I/O** — en-US/de-DE/fr-FR/es-ES/it-IT/pt-BR/nl-NL
  `format.InputLocale` tables (decimal/thousands/argument/array separators,
  currency symbol, date order/separator/time separator, function and boolean
  aliases, localized error literals such as `#WERT!`/`#VALEUR!`/`#¡VALOR!`),
  `formula.TranslateLocalized`/`ParseLocalized`/`ToLocalized`,
  `Workbook.SetLocalizedFormula`, locale-aware `NUMBERVALUE`/`VALUE`/
  `DATEVALUE`/`TIMEVALUE` (localized date order, month/weekday names, AM/PM
  markers) and `UPPER`/`LOWER`/`PROPER` (Turkish/Azerbaijani I, full uppercase
  expansions such as `ß`→`SS`, Greek final sigma and accent stripping), and
  English/German/French/Spanish/Italian/Portuguese/Dutch date-name tables.
- **Array constants & lifting** — `{1,2;3,4}` constants, element-wise
  broadcasting for operators and scalar functions, array `IF`/`IFERROR`/`IFNA`,
  and array-aware reducers (`AND`/`OR`/`XOR`, `SUMPRODUCT`, `MMULT`,
  `TRANSPOSE`, `COUNTBLANK`). Top-level arrays scalarize to top-left until v3
  spills.
- **Date systems** — 1900 and 1904 epochs, including the phantom 1900 leap day.
- **Formatting** — General, four-section number formats, dates/times, fractions,
  scientific notation, text sections, locale names for English/German/French/
  Spanish/Italian/Portuguese/Dutch/Russian/Ukrainian/Polish/Turkish/Swedish/
  Norwegian/Danish/Finnish/Czech/Greek/Hebrew/Arabic/Hungarian/Romanian/
  Indonesian/Vietnamese/Hindi/CJK, width-aware fill, LCID-tag overrides
  (`[$-409]`, `[$-407]`, `[$-411]`, extended `[$-xxyyzzzz]` with native digit
  sets), CJK `aaa`/`aaaa` weekday tokens, Japanese era tokens
  (`[$-1010411]`/`[$-411]`), arithmetic Hijri (`[$-1070000]`/extended `06` and
  `B2` prefix), Thai Buddhist (`[$-41E]`), Taiwan/ROC (`04`), Korean Tangun
  (`05`), and arithmetic Hebrew (`08`) calendars, locale decimal/grouping
  separators, structured display metadata
  (`FormatMeta`/`SectionMeta`/`DisplayResult`), and a bounded compiled-format
  LRU cache (`CompileFormatCached`, default 256 entries).
- **Lookup caching** — exact-match `MATCH`/`VLOOKUP`/`HLOOKUP`/`XLOOKUP`/`XMATCH`
  reuse a hash index keyed by `(range, RangeVersion)` when the source implements
  `RangeVersionSource` (including the engine live source and `Snapshot`), or
  within a single `Run` for unversioned sources; wildcard/empty/error edge cases
  fall back to linear semantics, the per-VM cache is a configurable LRU (default
  256 entries, `VM.SetLookupCacheSize`), with a `BenchmarkVLookupTable_50k`
  baseline.
- **SUBTOTAL/AGGREGATE nested and visibility filtering** —
  `formula.Program.Aggregates` records `SUBTOTAL`/`AGGREGATE` calls anywhere in
  compiled formulas (including `LAMBDA` bodies), and
  `formula.AggregateFormulaResolver` (engine live source, data-table evaluator,
  snapshots) skips nested aggregate cells without relying on `MetaResolver`
  formula text; text scanning remains as a fallback for other `MetaResolver`
  implementations. Hidden row/column filtering uses
  `RowVisibilityResolver`/`ColumnVisibilityResolver` on the source or metadata
  resolver, or explicit `VM.SetRowVisibility`/`SetColumnVisibility`, and is
  preserved through live/snapshot overlay evaluation.
- **Extended v2 functions** — `DAYS360`, `WEEKNUM`, `ISOWEEKNUM`, `DATEVALUE`,
  `TIMEVALUE`, `YEARFRAC`, `NETWORKDAYS.INTL`, `WORKDAY.INTL`, `MINIFS`,
  `MAXIFS`, `MODE.MULT`, `RANK.AVG`, `PERCENTILE.EXC`, `QUARTILE.EXC`,
  `CORREL`, `COVARIANCE.P`/`.S`, `SLOPE`, `INTERCEPT`, `RSQ`,
  `FORECAST.LINEAR`, `SLN`, `SYD`, `DB`, `DDB`, `EFFECT`, `NOMINAL`, `MIRR`,
  `XNPV`, `XIRR`, `CLEAN`, `UNICHAR`, `UNICODE`, `ISNONTEXT`, `T`, `MUNIT`,
  `NORM.DIST`, `NORM.INV`, `NORM.S.DIST`, `NORM.S.INV`, `T.DIST`, `T.INV`,
  `CHISQ.DIST`, `F.DIST`, `AGGREGATE`, `ISREF`, `INFO`, `AREAS`, `SINGLE`,
  and `HYPERLINK`.
- **Workbook metadata functions** — `SHEET`, `SHEETS`, `FORMULATEXT`,
  `ISFORMULA`, and `CELL` (address, coordinates, contents, type, width,
  number-format summaries including grouping, `-`/`()` suffixes, and `D1`–`D9`
  date/time codes, `filename`, alignment prefixes, locked/unlocked protection,
  negative-color and parentheses metadata) backed by optional
  `MetaResolver`/`WorkbookInfoResolver`/`CellInfoResolver` interfaces
  implemented by the engine live source and snapshots.
- **`.xlsx` fidelity** — multiple sheets, values, formulas with cached values
  (shared formulas translated on read and size-gated `t="shared"` compression
  on write over 2D rectangular and row/column runs), streaming worksheet XML
  decoding directly from each ZIP entry across two passes without buffering the
  raw sheet, inline/shared strings, defined names, table
  definitions, styles and number formats (preserved), merged cells, column
  widths, row heights, frozen panes, `_xHHHH_` escaping,
  `xml:space="preserve"`, `_xlfn.` prefix restore on save, dynamic-array
  metadata, verbatim pass-through of unknown ZIP parts, content types,
  relationships, and unknown worksheet/workbook XML elements, opaque
  preservation of unsupported formulas with their cached values, per-cell
  rich-text run preservation, and source table XML preservation with range
  patching.
- **Headless CLI & JSON server** — `cmd/calc-engine` provides `eval`, `recalc`,
  `batch` (JSON stream from stdin), `serve`, and `version` commands plus
  `/healthz`, `/v1/evaluate`, `/v1/recalc`, and `/metrics` JSON endpoints with
  body/cell/formula limits, bearer-token auth (`--auth-token`), concurrency
  limiting (`--max-concurrent`), and per-request timeouts (`--timeout`); pivots
  backed by cached records or join sources export self-contained `.xlsx` caches.
- **3D and external references** — 3D sheet spans (`Sheet1:Sheet3!A1`,
  `'S 1:S 3'!A1:B2`, `Jan:Dec!A:A`, `Jan:Dec!1:1`) evaluate across sheets with
  static/incremental dependency tracking and structural-edit rewriting,
  including in defined names and `VSTACK`/`HSTACK` (vertical/horizontal sheet
  stacking); direct scalar/operator use returns `#VALUE!`. External workbook
  references (`[Book1.xlsx]Sheet1!A1`, quoted paths, ranges, whole columns/rows)
  resolve through `ExternalRefResolver` / `Workbook.SetExternalRefResolver`,
  fall back to cached external sheet data (`ExternalBookCache`/
  `SetExternalBookCache`), and return `#REF!` when unresolved.
- **Verification** — 577 Go test functions across 145 `_test.go` files,
  `-race` coverage, 963 Excel-authored golden fixture cases across 16 JSON
  fixtures via `tools/oracle` against desktop Microsoft Excel 16.0 build 20625
  (including 203 promoted breadth cases in
  `formula/testdata/breadth_golden.json` and 112 promoted registry cases in
  `formula/testdata/registry_golden.json`; 72 host/environment/Sheets functions
  remain hand-tested/resolver-covered); `TestGoldenCorpusSize` enforces the
  500+ gate and `TestEveryBuiltinHasTestCoverage` enforces test-call coverage
  for all 547 registered built-ins, a 12-file
  LibreOffice-generated `.xlsx` corpus plus a 21-file Apache POI real-world
  corpus (`SOURCES.json`, charts/chart sheets, pivots, tables, comments,
  validations, shared formulas, Unicode sheet names, dynamic arrays) with
  two-pass round-trip idempotence; all 33 exported corpus workbooks reopen
  cleanly in desktop Excel (`tools/oracle/reopen.sh`, Excel 16.0 build 20625),
  7 fuzz targets (including engine `FuzzFormulaEngine`, 31.1M-execution
  1-hour campaign clean plus a 10-minute/5.4M-execution post-fix hardening
  campaign clean with saved parity seeds), 12 benchmarks
  (`BenchmarkVLookupTable_50k`, `BenchmarkDynamicArraySpill_10k`, the §12.2
  targets met on the `GOMAXPROCS=6` gate: worst `BenchmarkLinearChain_100k`
  18.09 ms, `BenchmarkFanOut_100k` 12.89 ms, `BenchmarkColumnarSum_1M`
  1.38 ms, and the Production Readiness blocker benchmarks; 10/10 sign-off
  checks pass), a repeatable multi-trial sign-off harness
  (`go run ./tools/benchsignoff`), and CI.

## Scope limits and future work

### Deliberate scope limits

- Legacy CSE array formulas imported without dynamic-array metadata keep a
  fixed footprint (Excel-compatible); dynamic arrays carrying `cm`/XLDAPR
  metadata round-trip dynamically. Re-setting the legacy anchor formula through
  `SetFormula` replaces the fixed footprint and opts into dynamic-array
  semantics.
- `CalcAutoExceptTables` defers data-table bodies until `RecalculateTables` or
  an explicit `Calculate`; deferred table work counts toward
  `EngineStats.PendingDirtyCount`, explicit calculation flushes it, and
  switching to `CalcAuto` flushes it on the next automatic wave.
- OpenTelemetry span export is deferred to preserve the zero-dependency
  guarantee; telemetry is exposed through `EngineStats` and `RecalcPatch`.
- `columnar` tables are optional workbook-owned analytics tables (float64/
  bool/string columns, null masks) addressable from formulas through
  structured references (`Table[Column]`) and `TABLEJOIN`, persisted in
  `.calcbin` and in a custom `xl/columnarTables.xml` part (regenerated by this
  engine; desktop Excel ignores the custom part). Mixed-type spreadsheet
  columns are still converted to strings during range export. The
  serialization/viewport APIs are read-only projections, and the Wails/UI app
  track remains a separate repository.
- External workbook references resolve through a host
  `formula.ExternalRefResolver` or cached external sheet data
  (`ExternalBookCache`/`SetExternalBookCache`, imported from
  `xl/externalLinks` `sheetDataSet`) with no file or network I/O in the engine,
  returning `#REF!` when neither is available. Generated `.xlsx` files
  author/merge `xl/externalLinks` parts for referenced workbooks and emit cached
  `sheetDataSet` values when caches are present; preserved external-link parts
  stay verbatim, and Excel may prompt to relink when the referenced workbook is
  absent. Imported
  style editing covers the modeled fields (font name/bold/italic/underline/
  strike/size/color/vertical-align, fill patterns and foreground/background
  colors, borders including diagonal, alignment/wrap/rotation/indent/
  shrink-to-fit, number formats, protection), and imported/conditional styles
  resolve RGB, theme+tint, indexed, and custom `<indexedColors>` palette colors
  against the parsed workbook theme; truly unsupported stylesheet extensions
  (font families/schemes, gradients, tableStyles, dxfs, extLst) remain
  preserved verbatim. Threaded comments also emit legacy comments/VML fallback
  notes from thread roots for older readers; replies remain threaded-only and
  VML rendering/interactive note UI stays outside the engine.
- Workbook theme palettes (`Theme`) parse from `xl/theme/theme1.xml`, persist in
  snapshots, undo/redo, and `.calcbin`, and drive color resolution; untouched
  imported theme parts are written back verbatim, while `SetTheme` changes
  update an existing theme part or generate `xl/theme/theme1.xml` (with
  relationship/content type) for new workbooks. Imported style font/fill/border
  colors retain `ColorRef` theme/indexed references through `SetStyleSpec`
  edits instead of being flattened to RGB.
- Protection flags, legacy/modern password hashes, per-permission
  `SheetProtectionOptions` (format/insert/delete/sort/auto-filter/pivot flags),
  per-cell locked/unlocked and hidden-formula protection styles (`CellStyleSpec`
  `Unlocked`/`Hidden`, `CellLocked`/`FormulaHidden`), workbook lock flags, and
  range-level protected ranges (`ProtectedRange`, including `SecurityDescriptor`)
  round-trip through `.calcbin` and `.xlsx`;
  protection flags/options/hashes/styles also round-trip through `.xlsx`.
  Protected sheets with modeled permission options allow edits to unlocked cells
  and permitted operations while rejecting locked cells and prohibited
  operations; sheets protected without modeled options keep the legacy
  coarse-grained block. Hidden-column metadata is preserved, and 100-series
  `SUBTOTAL`/`AGGREGATE` hidden filtering applies to hidden rows and hidden
  columns.
- Worksheet and table `sortState` models (`SortState`/`SortCondition`) persist
  through snapshots, undo/redo, structural row/column shifting, sheet/table
  deletion, `.calcbin`, and `.xlsx`; imported sort-state XML is preserved when
  unmodeled, and `ApplySortState` materializes stored sort conditions through
  `SortRange` without reordering cells on load.
- Workbook-scoped names with unqualified references resolve against the calling
  sheet; structural row/column edits and moves rewrite each calling sheet's
  effective body (snapshot `NameVariant`s, `.calcbin`, undo/redo, `.xlsx` local
  defined names), while qualified bodies stay anchored. Union references are
  consumed by iteration-based functions, `INDEX` accepts `area_num`, and
  single-area-only reference/lookup functions return `#VALUE!` for unions.
- Pivot-table models support cached records, `GETPIVOTDATA`, source refresh
  (sheet ranges or saved joins/tables), calculated fields, deterministic
  `PivotGrid` output, and headless layout/field editing via `SetPivotLayout`
  (row/column/data-field placement with validation, undo, and `.calcbin`/
  `.xlsx` persistence); `.xlsx` export writes parts for pivots with a worksheet
  `Source` or cached `Records`/join source, and imported pivot
  definitions/caches parse into models (including worksheet sources) and
  regenerate on save. Interactive drag/drop pivot editing and chart
  rendering/editing remain in the separate UI track.
- Relationships, joins, and reports persist in `.calcbin` and participate in
  undo/redo and snapshots; `.xlsx` round-trips them through the custom
  `xl/relationalModels.xml` part (desktop Excel ignores the custom part). Join
  execution is bounded to `DefaultMaxJoinRows` (1,048,576) output rows per
  evaluation by default; `SetMaxJoinRows`/`MaxJoinRows` configure the cap
  (non-positive restores the default), over-limit joins fail with
  `ErrJoinRowLimit`, and the cap persists through undo/redo and `.calcbin`.
  Relationship validation reports issues without blocking edits, `Related`
  returns the first matching target row, and `percentOfTotal` report values are
  fractions (`1.0` = 100%) with `#DIV/0!` for zero totals.
- Data validations round-trip through `.xlsx` and `.calcbin`; write-time
  enforcement is opt-in (`DataValidationModeOff`/`Annotate`/`Block`) across
  cell, formula, paste/copy/move, fill, and table-row edits, with annotations
  and typed error metadata exposed to hosts. Modeled
  conditional formatting (cell/text/expression, top/bottom N and percent,
  above/below average with stdDev, duplicate/unique, blanks/errors, color-scale,
  data-bar, icon-set, and time-period rules with dxf styles), protected ranges
  (`name`/`range`/password-hash/`securityDescriptor`), and AutoFilter
  (list/custom/top10/dynamic/color/icon shapes) round-trip through `.xlsx`,
  while unknown rule/filter shapes and `extLst` payloads remain verbatim.
  `CalcMode` (`manual`/`auto`/
  `autoNoTable`) round-trips through `.xlsx` `calcPr` and `.calcbin`.
  The custom `xl/sheetsModels.xml` part round-trips filter views, render hints,
  and full protected-range actor metadata (desktop Excel ignores the custom
  part). Authored `CellStyleSpec` styles append to `styles.xml`;
  imported cell style records can be read through `StyleSpec`/`StyleSpecAt` and
  edited in place with `SetStyleSpec`; cell style specs persist in `.calcbin`.
  External data and render hints depend on host-provided resolvers/renderers.
- OOXML `<f t="dataTable">` and `<scenarios>` blocks round-trip through `.xlsx`;
  single-sheet scenarios use per-sheet `<scenarios>` groups, while cross-sheet
  scenarios round-trip through the custom `xl/scenarioModels.xml` part (desktop
  Excel ignores the custom part). Data-table body cells are cached values and
  are recalculated on load/refresh.
- `.xlsx` unknown ZIP parts, content types, root/workbook/sheet relationships,
  and unknown worksheet/workbook child XML are preserved verbatim. Relationship
  IDs referenced by preserved raw sheet XML are kept unchanged; generated sheet
  relationship IDs (tables, comments/VML, threaded comments, hyperlinks, charts,
  pivot tables) allocate fresh IDs avoiding all preserved and previously
  allocated sheet relationship IDs. Preserved raw sheet elements are assumed to
  reference relationships that remain preserved (not consumed/regenerated
  modeled parts).

### Release status and future work

- `1.19.1` (2026-12-20) fixes two incremental-vs-cold parity bugs in CSE array
  footprint scheduling found by the 1-hour `FuzzFormulaEngine` campaign.
- `1.19.0` (2026-12-20) adds theme and indexed color fidelity: `Theme` palette
  parsing/persistence, RGB/theme+tint/indexed/custom-palette resolution in
  imported cell styles and conditional-format `dxf`/color-scale/data-bar rules,
  and preserved theme/styles.xml round-trip.
- `1.18.0` (2026-12-20) adds per-cell locked/unlocked and hidden-formula
  protection styles (`CellStyleSpec` `Unlocked`/`Hidden`, `CellLocked`/
  `FormulaHidden`) with permission-flag enforcement across edit operations,
  plus worksheet/table `sortState` persistence and `.xlsx` round-trip.
- `1.17.0` (2026-12-20) adds per-calling-sheet structural rewrites for
  workbook-scoped names, hidden-column filtering in 100-series
  `SUBTOTAL`/`AGGREGATE`, `INDEX` `area_num` union area selection, and
  `#VALUE!` rejection for single-area-only functions and cross-sheet/3D unions.
- `1.16.0` (2026-12-20) broadens conditional formatting with top/bottom N and
  percent, above/below average with std-dev offsets, duplicate/unique,
  blanks/errors rules across evaluation, `.xlsx` round-trip, `.calcbin`, and
  undo, and persists calculation modes through snapshots, `.calcbin`, and
  `.xlsx` `calcPr`.
- `1.15.0` (2026-12-20) deepens OOXML modeling: worksheet charts parse into
  `Chart` models, external workbook references author/merge `xl/externalLinks`
  parts, `ThreadedComment` models read/write `threadedComments` + `persons`
  parts, imported style records are parsed/edited in place via `SetStyleSpec`,
  and workbook-scoped names resolve unqualified references against the calling
  sheet.
- `1.14.0` (2026-12-19) hardens `cmd/calc-engine` with JSON-stream `batch` mode,
  bearer-token authentication, concurrency caps, per-request timeouts with
  `CalculateContext` cancellation, and a `/metrics` endpoint.
- `1.13.0` (2026-12-19) adds 3D sheet references (`Sheet1:Sheet3!A1`, 3D
  whole-column/row forms, cross-sheet dependency tracking, structural rewrite
  and sheet-deletion retargeting) and external workbook references resolved
  through host `ExternalRefResolver`s.
- `1.12.0` (2026-12-19) adds records-only/join pivot cache export, formula
  robustness caps/closed-form distributions, two new fuzz targets, and the
  zero-dependency `cmd/calc-engine` CLI and JSON HTTP server.
- `1.11.0` (2026-12-19) deepens chart authoring with area/doughnut types,
  grouping, legend placement/omission, data labels, axis titles, and doughnut
  hole size across engine models, `.calcbin`, and `.xlsx` round-trip.
- `1.10.0` (2026-12-19) adds 227 built-ins (534 total), closing the remaining
  formula-depth gaps in engineering, statistical distributions/tests /
  regression, legacy aliases, bond/loan financial functions, matrix math,
  web/text helpers, and modern data/reference functions.
- `1.9.0` (2026-12-19) adds AutoFilter evaluation/materialization and table
  extras (calculated columns, table styles), comment/hyperlink/rich-text
  authoring, outline/print/page-setup fidelity, chart and pivot-layout
  authoring, and a 29-function formula parity pack.
- Formula breadth functions with documented approximation boundaries: ETS
  forecasts use deterministic Holt/Holt-Winters smoothing with
  `data_completion`/`aggregation` validation; odd-period bond functions use
  day-count DCF pricing with Excel date-order validation; French depreciation
  functions follow the standard progressive/linear schedules; `FILTERXML`
  supports an expanded XML/XPath subset (paths, comparisons, boolean
  predicates, positional/`last()`, `contains`/`starts-with`/`ends-with`,
  `text()`/`node()`); `PHONETIC` uses a host `PhoneticResolver` or returns its
  input; byte variants implement DBCS byte semantics for ja/zh/ko input locales
  and match character variants otherwise; `CONVERT` covers the common unit
  table and metric prefixes. `WEBSERVICE`, `STOCKHISTORY`, `PY`, `CUBE*`, and
  `CALL`/`REGISTER*` route through a host `ExternalResolver` (or return
  `#CONNECT!`/`#BLOCKED!`/`#VALUE!`).
- `1.8.0` (2026-12-19) adds table row/schema workflow, report/pivot
  materialization/drill-down/show-as/totals, CSV/JSON exports, authored cell
  styles, and modeled conditional-formatting/protected-range xlsx round-trip.
- `1.7.0` (2026-12-19) adds table relationships, hash-join table joins
  (including chained joins and `TABLEJOIN`/`RELATED` formulas), multi-table
  pivot sources, and grouped report evaluation.
- `1.6.0` (2026-12-19) adds the Google Sheets compatibility pack, sheet
  validation/formatting/protection/filter models, `QUERY`, pivot refresh/grids,
  external data resolvers, custom function hooks, and render hints.
- `1.5.0` (2026-12-19) completed the Production Readiness hardening gate:
  `-race` suite, golden/corpus round-trips, desktop Excel reopen, pinned
  `GOMAXPROCS=6` multi-trial benchmarks, and `FuzzFormulaEngine` hardening are
  recorded in
  [`docs/IMPLEMENTATION_PLAN.md`](docs/IMPLEMENTATION_PLAN.md#gate-evidence-status).
- Optional future work (policy or separate app track): OTel span export if the
  dependency policy changes, and UI/pivot-layout/chart editing.

See [Known limitations](docs/PROJECT_DOCUMENTATION.md#17-known-limitations) for details.

***

## Requirements

- Go **1.27.5** (pinned in [`go.mod`](go.mod))
- No third-party dependencies

## Build and test

```bash
go build ./...
go vet ./...
go test ./...
go test -race ./...
go run ./tools/benchsignoff   # repeatable multi-trial benchmark sign-off
go build ./cmd/calc-engine     # optional CLI / JSON server binary
```

CLI/JSON server quick examples:

```bash
go run ./cmd/calc-engine eval --cells '{"A1":2,"A2":3}' '=SUM(A1:A2)'
go run ./cmd/calc-engine recalc input.xlsx -o output.xlsx
go run ./cmd/calc-engine serve --addr 127.0.0.1:8787
```

## Quick start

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
    wb.Calculate()
    _ = xlsx.Save(wb, "output.xlsx")
}
```

## Packages

| Package      | Purpose                                                      |
| ------------ | ------------------------------------------------------------ |
| `cell`       | Coordinates, values, coercion, error codes, date serials     |
| `columnar`   | Optional nullable typed column tables for analytics          |
| `engine`     | Workbook, calculation, names, styles, sheet metadata        |
| `formula`    | Lexer, parser, compiler, VM, built-ins                       |
| `intern`     | Concurrent string interner                                   |
| `pkg/format` | Excel number/date/text formatter                             |
| `storage`    | Tiles, tile keys, generational object slab                   |
| `xlsx`       | OOXML `.xlsx` reader/writer                                  |
| `cmd/calc-engine` | Headless CLI and JSON HTTP server                       |

## Documentation

- [How to Use (Tutorial)](HOW_TO_USE.md) — step-by-step tutorial with runnable
  examples for workbooks, formulas, editing, what-if, pivots, formatting,
  protection, persistence, and analytics.
- [Project Specifications](docs/PROJECT_SPECIFICATIONS.md) — functional and
  non-functional requirements, UI/UX design, data storage design, API spec.
- [Architecture and Structure](docs/ARCHITECTURE_AND_STRUCTURE.md) — system
  design, package/module structure, subsystem architecture.
- [Implementation Plan](docs/IMPLEMENTATION_PLAN.md) — v1–v5 roadmap, gates,
  current status, remaining work.
- [Test Plan + Test Cases](docs/TEST_PLAN.md) — oracle strategy, golden/corpus
  fixtures, fuzzing, benchmarks, full test inventory.
- [Project Documentation](docs/PROJECT_DOCUMENTATION.md) — complete reference:
  all packages, APIs, functions, opcodes, tests, and limitations.
- [Contributing](CONTRIBUTING.md) — build/test workflow, adding a built-in
  function, golden oracle, and corpus conventions.
- [Changelog](CHANGELOG.md)
- [Versioning Policy](VERSIONING.md)

## Versioning

The project follows Semantic Versioning, but while it is pre-1.0 the public API
is deliberately unstable. See [`VERSIONING.md`](VERSIONING.md) and
[`CHANGELOG.md`](CHANGELOG.md).

## License

[PolyForm Internal Use License 1.0.0](LICENSE). Free for internal use,
including commercial internal use; third-party distribution is not permitted.
This is not an OSI open-source license.
