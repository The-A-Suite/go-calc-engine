# Project Specifications

This document is the consolidated specification for `calc-go-engine`: what
the project must do, the quality constraints it must meet, how users interact
with it, its data storage model, and its public API contract.

Related documents:

- [ARCHITECTURE_AND_STRUCTURE.md](ARCHITECTURE_AND_STRUCTURE.md) — system and
  repository design.
- [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md) — roadmap, gates, status.
- [TEST_PLAN.md](TEST_PLAN.md) — verification strategy and test cases.
- [PROJECT_DOCUMENTATION.md](PROJECT_DOCUMENTATION.md) — complete API and
  package reference.

---

## 1.1 Functional Requirements

### Positioning and scope

`calc-go-engine` is a **headless, embeddable, Excel-compatible calculation
engine written in Go**. It parses, compiles, and evaluates spreadsheet
formulas, maintains a workbook model with dependency-driven recalculation,
renders Excel number/date formats, and reads/writes `.xlsx` files with
fidelity.

The project uses a **two-track model**:

| Track | Repository | Responsibility |
|---|---|---|
| Engine | this repo | Formula parsing/evaluation, workbook model, formatting, `.xlsx` I/O, recalculation, editing primitives |
| App | future, separate repo | Grid rendering, dialogs, clipboard UX, charts, desktop/web front end |

The engine must never depend on UI concerns, and consuming apps must use the
public API rather than forking the engine.

### Functional requirement matrix

| ID | Requirement | Status |
|---|---|---|
| FR-01 | Cell coordinates support Excel grid limits (1,048,576 rows × 16,384 columns, 65,536 sheets), bijective base-26 A1 column names, A1 parsing, sheet-qualified and escaped sheet names | Delivered |
| FR-02 | Typed cell values (empty, number, bool, interned string, error, array, reference, lambda, entity, omitted) with Excel coercion, comparison, arithmetic, concatenation, and error propagation | Delivered |
| FR-03 | Excel formula language: en-US lexer, Pratt parser, bytecode compiler, stack VM, operators/precedence, array constants, references/ranges, cross-sheet references, defined names, structured table references, `_xlfn.`/`_xlws.` prefixes, `@` implicit intersection, `#` spill references, whole-column/row and union references, A1↔R1C1 translation | Delivered |
| FR-04 | Built-in function library of **547** functions covering aggregate, database, statistics/distributions/regression, engineering, text/web, logical/information, math/trig/matrix, date/time, lookup/reference (including `GETPIVOTDATA`/`RELATED`/`TABLEJOIN`), financial (including bonds/coupons/accruals/`VDB`), modern aggregation (`PERCENTOF`/`GROUPBY`/`PIVOTBY`/`REGEXTEST`), dynamic-array shaping, higher-order, legacy aliases, modern data helpers, complex hyperbolic/reciprocal functions, `PROB`/`PEARSON`/`RTD`/`HYPOT`, and Google Sheets compatibility families | Delivered |
| FR-05 | `LET`/`LAMBDA` lexical scopes, capture-by-value closures, currying, optional parameters with `ISOMITTED`, named/LET recursion, tail-call optimization, and combinators (`MAP`, `REDUCE`, `SCAN`, `BYROW`, `BYCOL`, `MAKEARRAY`) | Delivered |
| FR-06 | Dynamic array spilling with deterministic upper-left-first conflict resolution, `#SPILL!` blocked anchors, ghost-cell read/write semantics, `A1#` spill range references, legacy CSE array formulas (`SetArrayFormula`, fixed footprints unless promoted by `SetFormula` on the anchor), and array resource caps | Delivered |
| FR-07 | Dependency-driven recalculation: scalar/range/defined-name/structured-ref/closure/dynamic dependencies, incremental dirty-set waves for volatile/dynamic formulas, array/spill footprints, and data tables (volatile reseeding, cached and incrementally tracked `OFFSET`/`INDIRECT` targets, configurable convergence pass budget, spill-growth reader expansion), cycles (zero or iterative solver), wave-frozen `NOW`/`TODAY`, deterministic PRNG | Delivered |
| FR-08 | Calculation modes `CalcManual`, `CalcAuto`, `CalcAutoExceptTables`, batch coalescing (`BeginBatch`/`CommitBatch`), cancellation with pre-wave rollback, and deterministic multi-worker evaluation (`SetWorkers`) | Delivered |
| FR-09 | Excel-compatible number/date/text formatting: General, fixed/percent/currency/accounting, scientific, fractions, dates/times/elapsed, four-section formats, colors/conditions, broad locale names/separators and extended LCID tags/native digits, calendars (Hijri/Thai/Japanese era/Taiwan/Korean/Hebrew + `B1`/`B2`), structured display metadata, bounded format cache | Delivered |
| FR-10 | Workbook diagnostics: precedents/dependents, spill blocker lookup, `FORMULATEXT`/`ISFORMULA`, positioned `formula.ParseError`, `ENGINE` stats, deterministic sorted recalc patches | Delivered |
| FR-11 | Defined names (workbook and sheet-local, constants/ranges/formulas/lambdas, composition, cycle detection), Workbooks sheets (add/delete/visibility/order), tables (structured references, table-part round-trip, structural rewrite/column metadata parity), and named/cell styles | Delivered |
| FR-12 | Editing primitives: set/clear values and formulas, merged-cell writes, row/column insert/delete, sheet delete, copy/move range, paste special, fill series, sort, find/replace, clear contents/formats | Delivered |
| FR-13 | Copy-on-write undo/redo with grouped commands, optional depth limit, and pin sets preserving slab-backed values | Delivered |
| FR-14 | What-if analysis: Brent/bisection `GoalSeek`/`GoalSeekWithOptions` with exported default constants/options and method selection, 1D/2D `{=TABLE(...)}` data tables with `CalcAutoExceptTables` deferral, named scenario evaluation/application, and cross-sheet `.xlsx` scenario persistence via the custom `xl/scenarioModels.xml` part | Delivered |
| FR-15 | `.xlsx` streaming read/write: cell values, formulas with cached values, shared formulas, rich text/hyperlinks, styles/number formats, merged cells, column widths/row heights, freeze panes, defined names, tables, sheet metadata/protection/visibility, 1904 dates, `calcPr` settings, opaque formula preservation | Delivered |
| FR-16 | `.xlsx` fidelity: unknown/auxiliary ZIP parts, content types, relationships, raw worksheet/workbook XML, charts/chart sheets, drawings, comments, validations, pivots, conditional formatting, `extLst`, `_xHHHH_`/`xml:space`, `_xlfn.` restore, OOXML schema child ordering, dynamic-array metadata (`cm`/XLDAPR + `/sheetMetadata`); preserved sheet XML relationship IDs are retained while generated sheet relationships allocate collision-free IDs; authoring of modeled conditional formatting (`dxf` styles, icon sets, time periods), protected ranges (including `securityDescriptor`), extended AutoFilter shapes, and appended cell styles | Delivered |
| FR-17 | Versioned `.calcbin` binary snapshot persistence with function-table hash, layout/version checks, and SHA-256 checksum | Delivered |
| FR-18 | Localized formula I/O (`InputLocale` en-US/de-DE/fr-FR/es-ES/it-IT/pt-BR/nl-NL, aliases, localized error literals, locale-aware numeric text/date-time lexical formats, full/contextual casing) and display locale/calendar support | Delivered |
| FR-19 | Workbook metadata functions (`SHEET`, `SHEETS`, `FORMULATEXT`, `ISFORMULA`, `CELL`, `INFO`), `SetFileName`/`FileName`/`SheetName` | Delivered |
| FR-20 | Excel desktop-VM oracle workflow (`tools/oracle`) to generate ground-truth golden fixtures and verify exported workbook reopen in Excel | Delivered |
| FR-21 | Real-world and synthetic `.xlsx` corpus round-trip and Excel reopen verification | Delivered |
| FR-22 | Serialization-friendly engine payloads: JSON-ready cell values, patch updates (`EncodePatch`), sparse viewport/display-range cells (`ViewportCells`), and JSON tags on display metadata | Delivered |
| FR-23 | Optional zero-dependency columnar analytics package (`columnar`): nullable typed columns, filter/select/take/sort, column aggregates, grouped aggregation, snapshot range/Excel-table bridges, workbook-owned named columnar tables addressable from formulas via structured references/`TABLEJOIN`, and `.calcbin`/`.xlsx` persistence | Delivered |
| FR-24 | Repeatable benchmark sign-off harness (`tools/benchsignoff`): pins `GOMAXPROCS`, runs multiple trials, records hardware/governor/thermal context, checks §12.2 and blocker targets | Delivered |
| FR-25 | Pivot-table models (`PivotTable`/`PivotDataField`/`PivotRecord`, `SetPivotTable`, `PivotLayout`/`SetPivotLayout` headless layout/field editing) with `GETPIVOTDATA` field/item filtering and aggregations evaluated over cached/refreshed records and calculated fields (not rendered cells), source-range refresh/calculated fields/`PivotGrid`, OOXML pivot-cache loading and `.calcbin`/`.xlsx` persistence, sheet/workbook permission options (`SheetProtectionOptions`, workbook lock flags) | Delivered |
| FR-26 | Google Sheets compatibility: regex/array-shaping/conversion built-ins, `QUERY` subset, named functions, data validation, conditional formatting, protected ranges, filter views, external-data resolver hooks, custom-function registration, and render-hint capture; persisted via `.calcbin` and supported `.xlsx` metadata (including the custom `xl/sheetsModels.xml` part) | Delivered |
| FR-27 | Relational tables: table relationships with cardinality metadata and report-only (non-blocking) referential-integrity validation, `RELATED` lookups (first matching target row) and `ValidateRelationship` duplicate-key reporting; hash-join table joins (inner/left/right/full, selected/aliased columns, chained joins) with configurable output-row cap (`DefaultMaxJoinRows` 1,048,576, `SetMaxJoinRows`/`MaxJoinRows`, `ErrJoinRowLimit`) and `TABLEJOIN`; multi-table pivot sources; grouped report evaluation with filters/sort/limit and `percentOfTotal` fraction totals (`#DIV/0!` when the grand total is zero); snapshots, undo/redo, `.calcbin` persistence, and custom `xl/relationalModels.xml` `.xlsx` round-trip | Delivered |
| FR-28 | Table workflow and output authoring: table schema constraints (primary key, required columns, column types) with validation and row append/update/delete over auto-expanding tables; schema constraints and outgoing table relationships also round-trip through a modeled extension in `.xlsx` table parts; report show-as totals/running totals and grand totals; report/pivot drill-down; undoable sheet materialization and CSV/JSON exports; authored cell styles (`CellStyleSpec`), filter-view hidden-row materialization, and `.xlsx` round-trip for conditional formatting, protected ranges, and appended styles | Delivered |
| FR-29 | AutoFilter & table extras, content/layout authoring, and parity pack: AutoFilter list/custom filters with evaluation/materialization and `.xlsx` round-trip; table `CalculatedColumns` and `TableStyle`; comments (`.xlsx` comments/VML), hyperlinks, and structured rich-text runs with undo/`.calcbin`/structural remapping; outline levels/collapsed flags, gridlines/zoom, `PageSetup`/`PageMargins`, print options/areas/titles/headers/footers; authored charts (column/bar/line/pie) and pivot layout parts; 29 additional built-ins (database, modern aggregation, conversion, financial) | Delivered |
| FR-30 | Formula breadth expansion: 227 additional built-ins (534 total) adding engineering (`BIT*`, base conversions, `COMPLEX`/`IM*`, `BESSEL*`, `ERF*`, `DELTA`/`GESTEP`, `CONVERT`), statistical distributions/tests/regression/descriptive functions, pre-2010 aliases and A-variants, bond/coupon/accrual/odd-period/T-bill/loan financial functions, matrix math, web/text helpers (`WEBSERVICE`/`FILTERXML`/`ENCODEURL`/`BAHTTEXT`/byte variants), and modern data/reference helpers (`ANCHORARRAY`/`TRIMRANGE`/`FIELDVALUE`/`EPOCHTODATE`/`EUROCONVERT`/`CUBE*`/`PY`) with host-resolver routing and documented approximation boundaries | Delivered |
| FR-31 | Chart authoring and regeneration depth: `Chart` supports `area`, `doughnut`, and `scatter` types, chart-sheet placement (`Chart.ChartSheet`), grouping (clustered/stacked/percentStacked for column/bar; standard/stacked/percentStacked for line/area), legend placement/omission, data labels, category/value axis titles, scatter style, and doughnut hole size, with `.xlsx` round-trip and `.calcbin`/undo/snapshot persistence; imported worksheet/chart-sheet charts (including sidecar style/color charts) parse into models and regenerate | Delivered |
| FR-32 | Pivot export completeness: pivots with cached `Records` (including join-backed sources) export self-contained pivot table/cache parts using a source-less `<cacheSource type="worksheet"/>` and `refreshOnLoad="0"`; imported pivot definitions/caches parse worksheet sources and cached records into models and regenerate pivot parts, relationships, and `pivotCaches` (unsupported/malformed parts stay verbatim) | Delivered |
| FR-33 | Robustness caps and fuzzing: `FILTERXML` XML/XPath/node/depth caps, complex-string cap, finite-input checks, closed-form binomial/Poisson/negative-binomial distributions with binary-search inverse, shorter-tail `HYPGEOM.DIST` cap, and `FuzzFilterXML`/`FuzzBreadthFormula` targets | Delivered |
| FR-34 | Headless CLI and JSON server: `cmd/calc-engine` with `eval`, `recalc`, `serve`, and `version`, plus `/healthz`, `/v1/evaluate`, and `/v1/recalc` endpoints and request limits | Delivered |
| FR-35 | 3D and external references: 3D sheet spans (`Sheet1:Sheet3!A1`, quoted spans, whole columns/rows) evaluate across sheets with static/incremental dependency tracking, structural rewrites, and sheet-deletion retargeting, including in defined names and `VSTACK`/`HSTACK` (vertical/horizontal sheet stacking), while scalar/operator/lifted use and reference-only consumers return `#VALUE!`; external workbook references (`[Book.xlsx]Sheet!A1:B2`, quoted sheet names/paths, whole columns/rows) resolve through `formula.ExternalRefResolver` / `Workbook.SetExternalRefResolver` (or an `ExternalResolver` implementing it), falling back to cached external sheet data (`ExternalBookCache`/`Workbook.SetExternalBookCache`), with `#REF!` when unresolved and verbatim preservation through rewrites | Delivered |
| FR-36 | CLI/server hardening and batch mode: `cmd/calc-engine batch` processes a stdin stream of JSON `eval`/`recalc` envelope objects into `id`/`ok` responses; HTTP server adds `--auth-token` bearer auth (constant-time compare), `--max-concurrent` cap (429 + `Retry-After`), `--timeout` via `EvaluateContext`/`CalculateContext` (504/408), and `GET /metrics` counters | Delivered |
| FR-37 | OOXML modeling depth: worksheet charts, chart sheets, and sidecar-style charts parse into `Chart` models (including literal series names, scatter style, and `Chart.ChartSheet`), imported pivot definitions/caches regenerate from models, external workbook references author/merge `xl/externalLinks` parts (including cached `sheetDataSet` values from `ExternalBookCache` and imported cache reads) with workbook `externalReferences`/relationships, `ThreadedComment` threads/replies read/write `xl/threadedComments` + `xl/persons/person.xml` with undo/`.calcbin`/structural remapping and emit legacy comments/VML fallback notes from thread roots, imported `styles.xml` records parse into `CellStyleSpec` and edit in place via `SetStyleSpec` (`cellXfs` patching), and workbook-scoped names with unqualified references resolve against the calling sheet | Delivered |
| FR-38 | Conditional-formatting breadth and calculation-mode fidelity: `top10` (`rank`/`percent`/`bottom`), `aboveAverage` (`belowAverage`/`equalAverage`/`stdDev`), `duplicateValues`, `uniqueValues`, `containsBlanks`/`notContainsBlanks`, and `containsErrors`/`notContainsErrors` evaluate with cached range statistics and round-trip through `.xlsx`/`.calcbin`/undo; `CalcMode` is exposed on snapshots, undoable via `SetCalcMode`, and persists in `.calcbin` and `.xlsx` `calcPr calcMode` (`manual`/`auto`/`autoNoTable`) | Delivered |
| FR-39 | Semantic and structural fidelity: workbook-scoped names with unqualified references rewrite per calling sheet across row/column structural edits and moves, with snapshot `NameVariant` overrides, `.calcbin`/undo persistence, `.xlsx` local defined-name export, and sheet-deletion remapping; 100-series `SUBTOTAL` and `AGGREGATE` hidden-ignoring options skip hidden columns via `ColumnVisibilityResolver` with `SetColHidden` dirty marking; `INDEX` accepts `area_num`, single-area-only reference/lookup functions return `#VALUE!` on unions, and cross-sheet/3D unions are rejected | Delivered |
| FR-40 | Table and protection fidelity: `CellStyleSpec` models per-cell `Unlocked`/`Hidden` protection flags (default cells locked) with `CellLocked`/`FormulaHidden` accessors and OOXML `<protection>`/`applyProtection` round-trip; protected sheets with modeled `SheetProtectionOptions` allow unlocked-cell edits and permitted operations while rejecting locked cells and prohibited content/format/visibility/structural/sort/filter/hyperlink/object/scenario/pivot operations (legacy coarse block when options are nil); worksheet/table `SortState`/`SortCondition` metadata persists through snapshots, undo/redo, structural shifting, sheet/table deletion, `.calcbin`, and `.xlsx` `sortState` round-trip, and `ApplySortState` materializes stored conditions through `SortRange` without reordering cells on load | Delivered |
| FR-41 | Style and theme fidelity: `Theme` palette model (12 SpreadsheetML slots) with `SetTheme`/`Theme`, `DefaultTheme`, `ResolveColor`, `IndexedColor`, and `ApplyColorTint`, persisted through snapshots/undo/`.calcbin`; `xl/theme/theme1.xml` parses DrawingML `srgbClr`/`sysClr` colors and is updated or generated when `SetTheme` changes the palette; `CellStyleSpec` models font names, bold/italic/underline/strike, super/subscript, size/color, fill patterns and foreground/background colors, borders including diagonal, alignment/wrap/rotation/indent/shrink-to-fit, number formats, and `Unlocked`/`Hidden` protection; imported RGB/theme+tint/indexed/custom `<indexedColors>` colors and conditional-format `dxf`/color-scale/data-bar colors resolve through the theme palette; named cell styles (`cellStyles`), base styles (`cellStyleXfs`), `apply*` inheritance flags, `BaseStyleSpec`/`SetBaseStyleSpec`, `NamedCellStyles`/`SetNamedCellStyle`/`DeleteNamedCellStyle` are modeled with base-style edits propagating through inherited components; untouched styles.xml/theme parts and truly unsupported stylesheet sections stay verbatim, `ColorRef` theme/indexed references survive `SetStyleSpec` edits, and authored colors emit RGB with stable two-pass round-trip | Delivered |
| FR-42 | Conditional-formatting/protected-range/AutoFilter shape modeling: conditional-formatting `iconSet` rules (`IconSetRule`/`IconThreshold`, reverse/show-value/percent, threshold evaluation, `ConditionalIcon` overlays) and `timePeriod` rules (workbook/snapshot clock and date-system aware); protected-range `SecurityDescriptor` round-trip; AutoFilter `top10` (`Rank`/`Percent`/`Bottom`/`FilterVal`), `dynamicFilter` (above/below average, blanks, date periods), `colorFilter` (fill/font colors matched through cell/conditional styles with generated `dxf` entries), and `iconFilter` shapes plus hidden/show button attributes; snapshots, undo/redo, `.calcbin`, and `.xlsx` round-trips cover the models while unknown rule types, `extLst`, and `dateGroupItem` filter shapes remain preserved verbatim | Delivered |
| FR-43 | Sheets-model `.xlsx` persistence: modeled filter views (conditions/value2/formulas/sort keys/table binding), render hints (kind/args/range coordinates), and full protected-range actor metadata (description/owner/editors/warning-only/unprotected subranges/permission options) round-trip through a custom `xl/sheetsModels.xml` part with workbook relationship and content-type override in addition to `.calcbin`; read consumes/removes the part and merges protection metadata onto standard `<protectedRanges>` entries; desktop Excel ignores the custom part | Delivered |
| FR-44 | Relational-model `.xlsx` persistence: modeled relationships, joins (aliases, ordered multi-column keys/columns, dependency-order-independent loading), and reports (grouping, measures/show-as, filters/value2/case-sensitivity, sorting, limit, total rows/labels) round-trip through a custom `xl/relationalModels.xml` part with workbook relationship and content-type override in addition to `.calcbin`; read consumes/removes the part and write regenerates it only when relational models are present; desktop Excel ignores the custom part | Delivered |
| FR-45 | Scenario `.xlsx` persistence: single-sheet scenarios use standard per-sheet `<scenarios>` groups; cross-sheet scenarios with sheet-indexed typed inputs (number/string/bool/error/empty) and metadata round-trip through a custom `xl/scenarioModels.xml` part with workbook relationship and content-type override; read consumes/removes the part and applies it after sheet loading, write regenerates it only when cross-sheet scenarios exist; desktop Excel ignores the custom part | Delivered |
| FR-46 | Headless pivot layout/field editing: `PivotLayout` and `SetPivotLayout` reassign row/column fields and add/remove/reorder data fields on stored pivots while preserving source/records; case-insensitive canonical field resolution rejects unknown/duplicate row-column placements and empty data fields without mutating the workbook; edits recalculate `GETPIVOTDATA`, participate in snapshots/undo, and persist through `.calcbin` and `.xlsx` | Delivered |
| FR-47 | Pivot output cells and chart authoring from models: `RenderPivot` writes the computed pivot grid into the pivot's modeled rectangle, clears stale cells from the previous modeled rectangle, updates the model rectangle, and respects protection/spill-ghost checks in one undoable edit; `CreatePivotChart` renders output and registers an authored `Chart` with generated sheet-qualified categories/series per value field and column key, default name/anchor support, undo/redo, and `.xlsx` round-trip of rendered cells plus chart | Delivered |

### Engine functional boundary

**In scope for the engine:** `.xlsx` read/write, formula evaluation with Excel
semantics, function library, number/date formatting, dependency-driven
recalculation, structural edits, undo/redo primitives, headless/deterministic
operation.

**Out of scope for the engine (never does):** rendering, layout, fonts,
themes, UI event loops, OS integration, VBA/macro execution, add-ins/COM,
real-time collaboration, interactive drag/drop pivot-layout UI, chart editing,
network/DB access by formulas (external data and external workbooks are
host-resolver driven), Power Query/external connections/OLAP, and a guarantee
of 100% bug-for-bug parity on every Excel feature.

### Testable version-1 boundary

Product-v1 requires the common mainstream formula/formatting/I/O/editing
surface (the original `V1-SCOPE` checklist) plus the engine reaching at least
v2 capability:

- **Common functions:** arithmetic/aggregate, common statistics, logical,
  information, text, date/time, lookup/reference, common financial functions,
  and the dynamic-array/LET family for v3.
- **Formatting:** General 15-digit display, fixed/percent/currency/thousands,
  date/time tokens, negative-zero normalization, `TEXT()` using the same
  renderer.
- **File I/O:** values/formulas/defined names/sheets; styles/layout/merged
  cells; shared formulas/`calcPr`/`workbookPr`/1904/hyperlinks; shared strings,
  `_xlfn.`, `_xHHHH_`, `xml:space`; verbatim preservation of unsupported
  features; open→save→reopen with zero Excel repair dialogs.
- **Editing primitives:** set/clear cells/ranges, recalc patches, defined-name
  management, row/column/sheet edits, copy/paste/cut/paste/fill, sort,
  undo/redo.
- **Acceptance:** every implemented function has golden coverage (Excel-authored desktop-VM ground truth, with environment-dependent cases covered by hand tests);
  formatting matches Excel display strings; corpus round-trips and reopens in
  Excel without repair; unsupported features are preserved or explicitly
  reported rather than silently dropped.

### Explicitly deferred / not implemented

- Editing imported style records is limited to the modeled `CellStyleSpec`
  fields (font names, bold/italic/underline/strike, super/subscript,
  size/color, fill patterns and foreground/background colors, borders including
  diagonal, alignment/wrap/rotation/indent/shrink-to-fit, number formats,
  protection), named `cellStyles`, `cellStyleXfs` base styles, and cell-xf
  `apply*` inheritance flags; RGB/theme+tint/indexed colors resolve through the
  parsed `Theme` palette on read and preserve `ColorRef` references through
  edits, while truly unsupported stylesheet sections/extensions (font
  families/schemes, gradients, `tableStyles`/`dxfs`/`extLst`) are left
  untouched rather than round-tripped through the model. `SetTheme` updates an
  existing `xl/theme/theme1.xml` part or generates one for new workbooks;
  untouched imported theme parts stay verbatim.
- OpenTelemetry span export (deferred to preserve zero dependencies; telemetry
  is exposed through `EngineStats`/`RecalcPatch`).
- Headless pivot layout/field editing (`SetPivotLayout`) is supported; the
  interactive drag/drop pivot UI remains in the separate UI track. Pivot models
  support source refresh, calculated fields, and grid computation, and
  per-permission sheet/workbook
  protection options, per-cell locked/unlocked and hidden-formula styles,
  worksheet/table sort states, and theme palettes round-trip.
- Table schema constraints (`PrimaryKey`, `RequiredColumns`, `ColumnTypes`) and
  outgoing table relationships round-trip through a modeled `<extLst>` extension
  embedded in `.xlsx` table parts (`urn:calc-go-engine:table:1`), in addition to
  engine-native `.calcbin` persistence; full relational models (joins/reports)
  use the custom `xl/relationalModels.xml` part, and desktop Excel ignores both
  extensions.
- Non-tail Lambda recursion beyond `MaxLambdaRecursion` (5,460 levels for a
  one-parameter LAMBDA, one fewer per additional parameter), unsupported
  defined-name bodies, exotic Excel/Sheets functions not in the 547-function
  registry.
- Formula-breadth approximation boundaries: ETS forecasts use deterministic
  Holt/Holt-Winters smoothing with `data_completion`/`aggregation` validation;
  odd-period bond functions use day-count DCF pricing with Excel date-order
  validation; `FILTERXML` supports an expanded XML/XPath subset;
  `PHONETIC` uses an optional host `PhoneticResolver` or returns its input;
  byte variants implement DBCS semantics for ja/zh/ko input locales and match
  non-DBCS behavior otherwise; `CALL`/`REGISTER*`,
  `WEBSERVICE`/`STOCKHISTORY`/`PY`/`CUBE*`/`RTD` route through the host
  `ExternalResolver`.
- External-data network I/O, translation/finance services, and rendering of
  `IMAGE`(1–5)/`SPARKLINE`(1–2) hints are intentional host
  resolver/renderer responsibilities: resolvers and persisted `RenderHint`
  metadata are provided, while direct network/rendering dependencies are
  excluded by design.
- Relationships, joins, and reports serialize to the engine-specific
  `xl/relationalModels.xml` `.xlsx` part (ignored by desktop Excel); `.calcbin`
  persistence and preserved workbook parts remain supported.
- Full OOXML fidelity for charts/pivots/etc. is **modeled subset plus fallback
  preservation**: authored charts and pivot layouts are generated; imported
  worksheet/chart-sheet charts in the supported chart types (including scatter
  charts and charts with sidecar style/color parts) and imported pivot
  definitions/caches parse into models and regenerate, while sidecar chart
  style/color visuals are consumed rather than modeled and unsupported chart
  types or malformed chart/pivot parts stay verbatim.
- AutoFilter covers list filters, comparison conditions
  (`equal`/`notEqual`/range operators), `top10`, `dynamicFilter`, `colorFilter`,
  and `iconFilter` shapes; unknown/malformed filter shapes (`dateGroupItem`,
  `extLst`) are preserved verbatim.
  VML comment rendering/interactive note UI, interactive chart
  rendering/editing, and interactive pivot drag/drop editing remain outside the
  engine (headless pivot output renders via `RenderPivot` and pivot charts are
  authored via `CreatePivotChart`); layout/print metadata covers the
  documented subset (outline levels, gridlines/zoom, page setup/margins,
  headers/footers, print options/areas/titles).

---

## 1.2 Non-Functional Requirements

| ID | Requirement | Acceptance / evidence |
|---|---|---|
| NFR-01 | **Excel parity** (bug-for-bug target): coercion, equality quirks, rounding, dates, errors, dynamic arrays, spills | 963 Excel-authored golden cases across 16 fixtures (desktop-VM via `tools/oracle`), including 112 promoted registry cases in `registry_golden.json`; `TestGoldenFixtures`; `TestEveryBuiltinHasTestCoverage` enforces test-call coverage for all 547 registered built-ins; mismatches are bugs |
| NFR-02 | **Determinism**: identical results for fixed seed across worker counts and scheduling | 1-worker vs 8-worker `RecalcPatch` equality tests; `FuzzFormulaEngine`; wave-frozen clocks; deterministic `ChaCha8` PRNG |
| NFR-03 | **Thread safety / race freedom** | `go test -race ./...` clean; immutable COW snapshots; single-writer coordinator + read-only workers |
| NFR-04 | **Performance targets** (§12.2): streaming and parallel calculation | On the 6-core/14 GB reference hardware at `GOMAXPROCS=6`: `LinearChain_100k` <25 ms, `FanOut_100k` <20 ms, `ColumnarSum_1M` <5 ms, `VLookupTable_50k` <25 ms, `DynamicArraySpill_10k` <15 ms. Historical 8-core/16 GB dev measurements (`GOMAXPROCS=8`): `LinearChain_100k` ~20 ms, `FanOut_100k` ~11–12 ms, `ColumnarSum_1M` ~1.25 ms, `VLookupTable_50k` ~1.7 µs/query, `DynamicArraySpill_10k` ~9.4 ms |
| NFR-05 | **Memory and GC bounds** | 1M dense cells ~18.03 MB live heap (<45 MB), ~0.02 ms GC pause (<1 ms); pointer-free 16-byte `CellValue`; sparse tiles/segments; large-workbook target: 1M-row × 6-column shared `SUM(A:E)` open + recalc ≤ ~2.5–3 GB peak RSS (measured 2.08 GB peak / 1.11 GB published live heap with 16×16 tiles) |
| NFR-06 | **Resource caps** | `MaxRows` 1,048,576; `MaxCols` 16,384; `MaxSheets` 65,536; `MaxFormulaChars` 8,192; `MaxNestingDepth` 64; `MaxLambdaRecursion` 5,460; `MaxTailIterations` 1,048,576; `MaxArrayCells` 4,194,304; `MaxInternedBytes` 512 MB; join output rows default to `DefaultMaxJoinRows` 1,048,576 (`SetMaxJoinRows` configurable; over-limit errors wrap `ErrJoinRowLimit`) |
| NFR-07 | **Robustness**: spreadsheet errors never panic; malformed input fails cleanly | Errors are stack values (`#DIV/0!`, `#VALUE!`, …); internal invariant panics reserved for engine bugs; 7 fuzz targets; bounded `FILTERXML`/complex/distribution inputs; 1-hour `FuzzFormulaEngine` campaign 31,087,949 executions with zero failures |
| NFR-08 | **Portability and zero dependencies** | Go 1.27.5 pinned; standard library only; pure Go; no Excel/LibreOffice/Windows/network requirement for CI or normal library use |
| NFR-09 | **File fidelity** | Real-world corpus round-trips idempotently; 33/33 exported corpus workbooks reopen in desktop Excel 16.0 build 20625 without repair; unknown parts/raw XML preserved |
| NFR-10 | **Cancellation and rollback** | `CalculateContext` cancellation polls VM/loops; failed/aborted wave leaves consistent pre-wave snapshot; latency ~11–43 µs |
| NFR-11 | **Maintainability and quality gates** | `gofmt -l .` clean; `go vet ./...`; `go test ./...`; `go test -race ./...`; 577 Go test functions across 145 test files; CI runs all gates |
| NFR-12 | **Documentation** | Package and exported-identifier Godoc; consolidated documentation set; HOW_TO_USE/VERSIONING maintained |
| NFR-13 | **Observability without dependencies** | `EngineStats`, `SheetCalcStats`, sorted `RecalcPatch`; optional OTel deferred |
| NFR-14 | **Licensing** | PolyForm Internal Use License 1.0.0: free internal/commercial use; third-party distribution forbidden; not OSI open source |
| NFR-15 | **Versioning governance** | Semantic Versioning; `VERSION` source of truth; pre-1.0 API unstable; `2.0.0` requires `/v2` module suffix; release checklist in `VERSIONING.md` |
| NFR-16 | **Security/sandboxing** | Formula evaluation performs no OS/network/DB access; no macro execution; bounded recursion/iterations/arrays/strings |
| NFR-17 | **Reference-hardware sign-off** | Production readiness requires all blockers green under `-race`, 1-hour fuzz clean, real-world corpus clean, §12.2 targets on the 6-core/14 GB reference hardware at `GOMAXPROCS=6`, and 500+ Excel golden cases; `tools/benchsignoff` makes multi-trial sign-off repeatable with hardware/governor/thermal context |
| NFR-18 | **App enablement without UI coupling** | JSON-friendly patch/viewport DTOs expose resolved scalar values, coordinates, and display metadata without leaking interned/slab handles; the engine remains headless and the UI track stays in a separate repository |

Performance note: historical dev measurements were recorded on an 8-core
(16-thread) Ryzen 7 7730U with 15 W TDP class at `GOMAXPROCS=8`; the
Prod-ready release gate is defined for 6-core/14 GB reference hardware at
`GOMAXPROCS=6`. The `1.5.0` sign-off run recorded the hardware/governor/thermal
context and pinned `GOMAXPROCS=6` in
[`IMPLEMENTATION_PLAN.md`](IMPLEMENTATION_PLAN.md#gate-evidence-status).

---

## 1.3 UI/UX Design

### Engine interaction model

`calc-go-engine` is a **library with no graphical UI**. Its "UX" is the
programmatic contract exposed to applications:

- **Workbook lifecycle:** construct a workbook, add sheets, set values/formulas,
  calculate, read values or formatted display output, save/load `.xlsx` or
  `.calcbin`.
- **Predictable errors:** spreadsheet errors flow as `cell.CellValue` error
  values; API misuse and malformed formulas return Go errors such as
  `*formula.ParseError` with source position/context; internal invariant
  violations panic only for engine bugs.
- **Incremental updates:** `Calculate`/`CalculateContext` return a
  deterministically sorted `Patch` (`RecalcPatch`) of changed cells; callers
  can drive UI updates from cell patches, not full-workbook scans.
- **Responsiveness:** `CalcManual`/`CalcAuto`/`CalcAutoExceptTables`,
  `BeginBatch`/`CommitBatch`, `PendingDirtyCount`, cancellation with rollback,
  and multi-worker evaluation support interactive editing.
- **Display contract:** `Workbook.Display`/`DisplayWithOptions` and
  `Snapshot.Display` return formatted strings plus structured metadata
  (`FormatMeta`, `SectionMeta`, colors, accounting padding/fill, conditions),
  so a UI can render numbers, dates, locales, calendars, and alignment data
  without reimplementing formatting.
- **Diagnostics:** `Precedents`/`Dependents`, `SpillBlocker`, `Stats`,
  `FormulaText`, `FileName`/`SheetName`, and parse-error positions make
  errors and dependencies explainable.
- **Serialization-friendly integration:** `EncodePatch` projects recalculation
  patches into JSON-ready `PatchUpdate`/`CellUpdate`/`CellValueData` values
  (resolving interned strings and errors), and `ViewportCells` returns sparse
  row-major `DisplayCell` entries with resolved values and display metadata.
  `format` display metadata types carry JSON tags, so a Wails/JSON frontend can
  render visible viewports and incremental patches without engine internals.
- **Localized interaction:** localized formula input/output can be enabled via
  `InputLocale` and `SetLocalizedFormula` while the stored/canonical formula
  model remains en-US.

### UX acceptance criteria

- Editing a cell updates only its dirty dependents (where incremental mode
  applies) and reports changed cells in deterministic order.
- Blocked dynamic-array anchors report `#SPILL!` and expose the blocking cell.
- Formatted display output matches Excel for all supported format classes and
  never renders negative zero as `-0.00`.
- Opening a real workbook and re-saving it never corrupts it or triggers an
  Excel repair dialog; unsupported features are preserved or surfaced.
- Cancellation returns the pre-wave snapshot and reports the cancellation
  error rather than partial results.

### Future app UX boundary (separate repository)

The long-run app track is not built in this repository. Its UX boundary is:

- **View everything faithfully, edit the common core:** open real `.xlsx`
  files and display values, formats, colors, borders, charts, conditional
  formatting, tables, and pivots without corruption; edit common formulas,
  formatting, and layout.
- **Core workflows:** open a real workbook; enter/edit formulas with immediate
  correct results; edit cell/range/row/column operations, copy/paste,
  number/date formatting; responsive editing on typical files; familiar
  keyboard/selection/clipboard UX.
- **App UI scope (future):** virtualized grid rendering, selection and
  keyboard navigation, formula bar/autocomplete, formatting toolbar, system
  clipboard, sort/filter/freeze/find-replace UI, read-only charts/conditional
  formatting/pivot rendering, data-validation UI, open/save/recent-files/autosave.
- **Out of scope for app v1:** VBA execution, add-ins/COM/Office Scripts,
  real-time collaboration, pivot refresh/edit, chart editing, rule editing,
  Power Query/external connections/OLAP.

---

## 1.4 Database Design

There is no external SQL/database server. The "database" is the in-memory
workbook storage model plus `.xlsx` and `.calcbin` persistence. The design
prioritizes sparse storage, pointer-free values, copy-on-write snapshots, and
lossless file round-trips.

### Logical entities and relationships

```text
Workbook
 ├── Sheets (ID, name, visibility) ──1:N── SheetMeta (freeze, widths/heights,
 │                                         hidden rows/cols, merges, protection)
 ├── Tiles (16x16 sparse cells) ──1:N── Tile (CellValue[256], populated mask)
 ├── ColumnSegments (promoted numeric/empty column runs)
 ├── FormulaPrograms (compiled bytecode, shared by formula cells)
 ├── Side maps: Formulas, OpaqueFormulas, RichText, CellStyles,
 │             Spills, SpillBlockers, ArrayRefs
 ├── DefinedNames (global or sheet-local; constant/range/formula/lambda)
 ├── Tables (name, sheet, rectangle, header/totals, columns, schema constraints)
 ├── Relationships / Joins / Reports (relational metadata & aggregates)
 ├── StyleSpecs (authored cell styles and imported style edits)
 ├── ThreadedComments / externalLinks (modern comment threads and external-link parts)
 ├── DataTables / Scenarios (what-if)
 ├── Undo/Redo history (EditCommand + pin sets)
 ├── PackageExtras (preserved .xlsx parts/content types/rels/raw XML)
 └── Snapshots (immutable COW views for readers and undo/what-if)
```

### Coordinate and value schema

- **Coordinate (`cell.Coord`, 50-bit packed value):** top 14 bits zeroed;
  bits 49..34 = sheet ID (16), bits 33..14 = row (20), bits 13..0 = column (14).
  It is a pure immutable map key; runtime flags live in tile bitsets/maps.
- **Value (`cell.CellValue`, 16 bytes, zero Go pointers):**

| Field | Size | Meaning |
|---|---:|---|
| `Type` | 1 byte | `ValueType`: empty, number, bool, string, error, array, reference, lambda, entity, omitted |
| `Err` | 1 byte | Excel error code (`ErrNone`, `ErrDiv0`, `ErrValue`, `ErrRef`, `ErrName`, `ErrNum`, `ErrNA`, `ErrSpill`, `ErrCalc`, …) |
| `Bool` | 1 byte | Boolean payload |
| padding | 1 byte | Alignment |
| `Handle` | 4 bytes | Interned string ID (`0` = `""`) or slab handle (slot + generation) |
| `Num` | 8 bytes | IEEE-754 float64 (also date/time serials) |

Active-field invariants are enforced by constructors and validation:
`TypeNumber` forbids NaN/Inf; `TypeOmitted` is allowed only in lambda frames
and runtime-only slab types (`TypeArray`, `TypeReference`, `TypeLambda`,
`TypeEntity`) are runtime operands—neither is ever stored in tiles/arrays
(`AssertStoredValid` rejects them); error values propagate as values rather
than panics.

### In-memory storage

- **Tiles:** sparse 16×16 tiles (`storage.Tile`) with populated row masks and
  a mutation version; coordinates pack to `TileKey(Sheet, Row>>4, Col>>4)`.
- **Column segments:** promoted contiguous vertical numeric/empty runs
  (`storage.ColumnSegment`) for fast range scans; split/demote on non-numeric
  writes, spill overlap, or structural edits; invalidated on spill footprints.
- **String interner:** concurrent `intern.Interner` with reserved empty-string
  ID `0`, configurable byte ceiling (default 512 MB), epoch sweeping with
  recycled ID slots, payload plus estimated structural overhead accounting,
  and pinning from cells, formulas, opaque formulas, live snapshots, open undo
  groups, and undo/redo history; snapshot-only strings may be swept when
  unreferenced.
- **Object slabs:** `storage.Slab`/`TransientSlab`/`DurableSlab` with packed
  `(slot:24 | generation:8)` handles for arrays, lambdas, and references;
  generation mismatch detects stale handles; copy-promotion copies transient
  VM results into durable storage; undo/redo pin sets preserve handles.
- **Copy-on-write snapshots:** `engine.Snapshot` holds immutable slices/maps
  and COW tile/segment descriptors; published on demand via
  `PublishSnapshot`; readers are lock-free while writers stage changes.
- **Metadata side maps on the workbook:** formula IDs per cell, opaque formulas
  + cached values, rich-text run XML, style indices, sheet metadata, spills,
  spill blockers, CSE array rectangles, defined names, tables, package extras.
- **Optional columnar analytics tables (`columnar`):** immutable typed columns
  (float64/bool/string) with validity bitmasks, builders, row selection/filter/
  take/sort, per-column aggregates, and grouped aggregation (first-seen group
  order, null-skipping numeric aggregates). Workbook-owned named tables
  (`SetColumnarTable`/`DeleteColumnarTable`) are snapshot-visible, undoable,
  formula-addressable through structured references and `TABLEJOIN`, and
  persisted by `.calcbin` and a modeled `.xlsx` `xl/columnarTables.xml` part;
  `Snapshot.ColumnarTable` and `Snapshot.ColumnarTableFromTable` bridge cell
  ranges/Excel tables into this representation.

### Persistence formats

#### `.xlsx` (OOXML)

The package (`xlsx`) reads and writes:

- Workbook: `xl/workbook.xml`, relationships, content types, defined names,
  `calcPr` (`calcMode`, `refMode`, `iterate*`, `precisionAsDisplayed`),
  `workbookPr` (`date1904`), sheet refs/visibility, `externalReferences` (generated/merged
  for external workbook references), `calcChain` omitted/regenerated; authored
  `xl/externalLinks/externalLinkN.xml` parts with `externalBook`/`sheetNames`,
  cached `sheetDataSet` rows/cells from `ExternalBookCache`, and
  `externalLinkPath` relationships (imported `sheetDataSet` values load into
  workbook caches).
- Worksheets: streaming XML decode (metadata/shared masters/dynamic anchors/
  table parts in pass 1; cells in pass 2); cells, formulas/cached values,
  shared formulas (expanded into canonical per-cell formulas on read, and
  size-gated `t="shared"` 2D rectangular/row/column grouping on write verified
  by relative translation), rich inline/shared strings, styles, merges,
  widths/heights, hidden rows/cols, freeze panes, hyperlinks, protection,
  table parts, raw unknown child elements.
- Threaded comments: `xl/threadedComments/threadedCommentN.xml` plus shared
  `xl/persons/person.xml` (merged into preserved person parts), worksheet
  relationships, and content types; legacy notes use `commentsN.xml` + VML, and
  threaded comments also emit legacy comments/VML fallback notes from thread
  roots (replies stay threaded-only; imported fallback notes are suppressed on
  read).
- Conditional formatting: modeled rules including `top10`, `aboveAverage`,
  `duplicateValues`, `uniqueValues`, blank/error rules, color scales, data
  bars, and cell/text/expression rules write `<conditionalFormatting>`/`dxf`
  XML; unsupported raw rule shapes stay verbatim.
- Preserved parts/metadata: `xl/styles.xml` verbatim unless edited (selected
  `cellXfs` entries patched and supporting records appended); unknown/auxiliary
  ZIP parts; content types; relationships; root namespace/compat attributes;
  unknown workbook/worksheet XML in schema order; table XML patched in place
  where possible. Relationship IDs referenced by preserved raw sheet XML are
  kept unchanged; generated sheet relationship IDs (tables, comments/VML,
  threaded comments, hyperlinks, charts, pivot tables) avoid preserved and
  previously allocated IDs. Preserved raw elements are assumed to reference
  relationships that remain preserved rather than consumed modeled parts.
  Worksheet charts, chart sheets, charts with sidecar style/color parts, and
  imported pivot definitions/caches parse into models and regenerate;
  unsupported chart types or malformed chart/pivot parts remain verbatim.
- Dynamic arrays: `cm` cell metadata, `xl/metadata.xml` with `XLDAPR`
  `fDynamic="1"`, `/sheetMetadata` workbook relationship; blocked spills and
  dynamic `#CALC!` are written as single-cell `t="array"` cells with cached
  `#VALUE!`. Legacy CSE `t="array"` formulas without that metadata import as
  fixed footprints; re-setting the anchor via `SetFormula` promotes them to
  dynamic-array semantics.
- OOXML text: `_xHHHH_`/`_x005F_` escapes and `xml:space="preserve"` preserved;
  `_xlfn.`/`_xlws.` prefixes restored on save.

#### `.calcbin` (binary workbook cache)

Versioned binary snapshot serialized by `engine.MarshalCalcBin`/
`SaveCalcBin` and loaded by `UnmarshalCalcBin`/`LoadCalcBin`:

- Stores cells, formulas, styles, layout metadata, names, tables, spill/CSE
  footprints, data tables, workbook settings, package extras, and opaque/rich
  metadata.
- Header/version fields: format version, `CellValueLayoutVersion`,
  `MaxArrayCells`, `FuncTableHash`, SHA-256 checksum.
- Rejects incompatible format/layout/function-table hashes with
  `ErrCalcBinVersion`/`ErrCalcBinCorrupt` rather than silently misreading;
  compiled-program caches are not persisted across format versions.

### Data integrity and lifecycle

- Workbook mutations are serialized through a single writer; snapshots are
  immutable for concurrent readers.
- Structural edits re-index tiles, segments, spill rectangles, formulas, and
  defined names; structured/table references and qualified names rewrite with
  table/name context; table column metadata stays synchronized and invalid
  table geometry is dropped; opaque formulas and opaque defined names are
  best-effort tokenized for reference rewriting around unsupported syntax and
  preserved for round-tripping.
- Undo/redo uses copy-on-write state snapshots plus slab pin sets; redo-tail
  truncation reclaims pins.
- Round-trip tests require two-pass idempotence for both synthetic and
  real-world corpora; unsupported content is preserved verbatim wherever
  possible.
- No database migrations/backups apply (embedded library); `.calcbin` uses
  explicit version rejection, and `.xlsx` uses Excel-compatible OOXML.

---

## 1.5 API Specification

Public packages:

| Package | Purpose |
|---|---|
| `cell` | Coordinates, cell values, errors, coercions, arithmetic, date serials |
| `columnar` | Optional zero-dependency nullable typed column tables for analytics |
| `engine` | Workbook model, recalculation, edits, names/tables, what-if, undo, calcbin, serialization/viewport helpers |
| `formula` | Lexer, parser, compiler, VM, built-ins, rewriting, R1C1, localization |
| `intern` | Concurrent string interner |
| `pkg/format` | Excel number/date/text formatter, locales, calendars, display metadata |
| `storage` | Tiles, column segments, generational slabs |
| `xlsx` | Streaming `.xlsx` reader/writer |
| `tools/oracle` | CLI for Excel golden generation and reopen verification (tooling, not library API) |
| `tools/benchsignoff` | CLI for repeatable multi-trial benchmark sign-off (tooling, not library API) |

### Core engine API (summary)

```go
// Construction / lifecycle
wb := engine.New()          // one sheet ("Sheet1")
wb := engine.NewBlank()     // empty workbook; AddSheet to build
wb, err := xlsx.Open(path)  // load .xlsx
err := xlsx.Save(wb, path)  // save .xlsx
data, err := xlsx.Marshal(wb)
wb, err := xlsx.Read(readerAt, size)

// Cells / formulas
wb.SetValue(coord, cell.NewNumber(2))
wb.SetFormula(coord, "=A1*3")
wb.SetArrayFormula(coord, "=SEQUENCE(2,2)", 2, 2)
wb.SetOpaqueFormula(coord, rawText, cachedValue)
v := wb.Get(coord)
text, ok := wb.FormulaText(coord)

// Calculation
patch, err := wb.Calculate()
patch, err := wb.CalculateContext(ctx)
wb.SetCalcMode(engine.CalcAuto)
wb.SetWorkers(8)
wb.BeginBatch(); /* edits */; wb.CommitBatch()
snap := wb.PublishSnapshot()

// Structure / edits / undo
wb.InsertRows(sheet, at, count); wb.DeleteCols(sheet, at, count)
wb.CopyRange(...); wb.PasteSpecial(...); wb.FillSeries(...)
wb.SortRange(...); wb.FindReplace(...); wb.ClearContents(...)
wb.Undo(); wb.Redo(); wb.SetUndoDepthLimit(n)

// Formatting / display
res, err := wb.Display(coord)
res, err := wb.DisplayWithOptions(coord, format.DisplayOptions{...})
cells, err := snap.ViewportCells(sheet, r1, c1, r2, c2, format.DisplayOptions{})
updates := snap.EncodePatch(patch) // or wb.EncodePatch(patch)

// Optional columnar analytics bridge
tbl, err := snap.ColumnarTable(sheet, r1, c1, r2, c2, headers)
tbl, err = snap.ColumnarTableFromTable("Table1")

// Names, tables, layout, metadata
wb.SetName(engine.DefinedName{...}); wb.SetTable(engine.Table{...})
wb.SetSheetMeta(sheet, engine.SheetMeta{...}); wb.SetCellStyle(coord, style)

// What-if / persistence / diagnostics
wb.GoalSeek(target, goal, changing)
wb.SetDataTable(engine.DataTable{...}); wb.RecalculateTables()
wb.SetScenario(engine.Scenario{...}); wb.EvaluateScenario(...)
engine.MarshalCalcBin(wb); engine.UnmarshalCalcBin(data)
wb.Precedents(coord); wb.Dependents(coord); wb.SpillBlocker(anchor)
stats := wb.Stats()
```

`Workbook` exposes the complete method set (values, formulas, calculation,
snapshots, settings, names, tables, sheet metadata, styles, structure,
clipboard/fill/sort/find, undo/redo, what-if, display, diagnostics, calccache,
package extras). See [PROJECT_DOCUMENTATION.md §10](PROJECT_DOCUMENTATION.md#10-workbook-engine-engine)
for the detailed workbook and snapshot API.

### Formula package API (summary)

- `formula.Evaluate(src, sheet, src, interner)` — one-shot evaluation.
- `formula.NewLexer`/`Parse`/`Compile`/`VM` for custom evaluation contexts;
  `CellSource`, `MetaResolver`, `NameResolver`, `TableResolver`,
  `SpillResolver`, `WorkbookInfoResolver`, `RangeStatsSource`,
  `RangeVersionSource`, `AggregateFormulaResolver`,
  `RowVisibilityResolver`, `ColumnVisibilityResolver` are the VM integration
  interfaces.
- Lookup hash caching: exact-match indices cache per `(range, RangeVersion)`
  when the source implements `RangeVersionSource` (engine live source and
  `Snapshot`), and within a single `Run` otherwise; `DefaultLookupCacheSize`
  (256) and `VM.SetLookupCacheSize(n)` configure the per-VM LRU.
- Aggregate filtering: `formula.Program.Aggregates` records `SUBTOTAL`/
  `AGGREGATE` calls anywhere (including `LAMBDA` bodies); nested-cell filtering
  uses `AggregateFormulaResolver` (engine live source, data-table evaluator,
  snapshots) with formula-text scanning fallback. Hidden row/column filtering
  uses `RowVisibilityResolver`/`ColumnVisibilityResolver` from the cell source,
  metadata resolver, or explicit `VM.SetRowVisibility`/
  `SetColumnVisibility`.
- Union references: parenthesized `(A1:A2,B1:B2)` and top-level comma lists in
  defined-name bodies parse into `UnionNode`; cross-sheet areas and 3D span
  operands (expanded to one area per sheet) evaluate across sheets, `AREAS`/
  `INDEX` `area_num`/iteration functions traverse every area, and multi-area
  defined names persist through snapshots, `NameVariant`s, structural rewrites,
  `.calcbin`, and `.xlsx`. Single-area-only reference/lookup functions return
  `#VALUE!` for unions.
- Rewriting/copy: `ShiftFormula`, `RewriteInsert`, `RewriteDelete`,
  `RewriteDeleteSheet`, `RewriteMove`, `RewriteMoveTo`,
  `RewriteMovedFormula`, `RestoreFuturePrefixes`, with `RewriteContext`,
  `RewriteOption`, `WithStructContext`, and `WithTolerant` for table/name
  context and opaque-formula tokenization.
- Localization/coordinates: `TranslateLocalized`, `ToLocalized`, `ToR1C1`,
  `FromR1C1`. Engine R1C1 input/display: `Workbook.SetR1C1Formula`,
  `Workbook.R1C1FormulaText`, `Snapshot.R1C1FormulaText`,
  `SetReferenceStyle`/`ReferenceStyle` (`ReferenceStyleA1`/`ReferenceStyleR1C1`,
  persisted in `.calcbin` and `.xlsx` `calcPr refMode`; stored formulas remain
  canonical A1).
- Registry introspection: `LookupBuiltin`, `FuncCount`, `FuncTableHash`.
- Limits: `MaxFormulaChars` (8192), `MaxNestingDepth` (64),
  `MaxLambdaRecursion` (5,460), `MaxTailIterations` (1<<20),
  `MaxArrayCells` (1<<22).

### Serialization, viewport, and columnar API (summary)

- `Snapshot.EncodePatch(Patch) PatchUpdate` / `Workbook.EncodePatch(Patch)`
  return JSON-ready `PatchUpdate` with `CellUpdate` (`sheet`, `row`, `col`,
  `ref`, old/new `CellValueData`) resolving interned strings and error literals.
- `Snapshot.ViewportCells(sheet, r1, c1, r2, c2, opts)` /
  `Workbook.ViewportCells(...)` return sparse row-major `DisplayCell` entries
  (non-empty or styled cells) with `CellValueData`, rendered `Display`, and
  `format.SectionMeta`; JSON tags are present on display metadata types.
- `columnar` package: `NewNumberBuilder`/`NewBoolBuilder`/`NewStringBuilder`
  (`Append*`, `AppendNull`, `Build`), immutable `Column` accessors/stats
  (`Number`/`Bool`/`String`, `IsNull`, `Count`, `NullCount`, `Sum`, `Min`,
  `Max`, `Mean`), `NewTable`, `Select`, `Filter`, `Take`, `SortBy`, `GroupBy`
  with `Aggregate`/`AggregateFunc` (`AggCount`, `AggSum`, `AggMin`, `AggMax`,
  `AggMean`) and `WithName`.
- `Snapshot.ColumnarTable(...)` and `Snapshot.ColumnarTableFromTable(name)`
  bridge ranges/Excel tables with type inference (numbers/bools/strings;
  mixed/error columns become strings; empty cells become nulls).
- `Workbook.SetColumnarTable(tbl)`, `DeleteColumnarTable(name)`,
  `ColumnarTableByName(name)`, `ColumnarTables()`, and snapshot
  `ColumnarTableByName`/`ColumnarTables` expose stored columnar tables to
  formulas through structured references (`Sales[Amount]`,
  `Sales[[#Headers],[Amount]]`, `Sales[[#All]]`) and `TABLEJOIN`, and persist
  them in `.calcbin` and `xl/columnarTables.xml`.

### Formatting API (summary)

- `format.Number(x, pattern)`, `NumberWidth`, `Date`, `DateLocale`,
  `DateLocaleSystem`, `Text`, `General`, `IsDatePattern`, `RoundToFormat`.
- Structured display: `CompileFormat`, `CompileFormatCached`,
  `DisplayNumber`, `DisplayText`, `FormatMeta`, `SectionMeta`,
  `FormatColor`, `DisplayResult`, `DisplayOptions`.
- Locale/calendar types and tables: `InputLocale`, `Locale`, `DateOrder`,
  `DateSystem`, `Calendar` (`CalendarGregorian`/`CalendarHijri`/`CalendarThai`/
  `CalendarJapanese`/`CalendarTaiwan`/`CalendarKorean`/`CalendarHebrew`),
  `InputEN`/`InputDE`/`InputFR`/`InputES`/`InputIT`/`InputPT`/`InputNL`,
  `English`, `German`, `French`, `Spanish`, `Italian`, `Portuguese`, `Dutch`,
  `Russian`, `Ukrainian`, `Polish`, `Turkish`, `Swedish`, `Norwegian`,
  `Danish`, `Finnish`, `Czech`, `Greek`, `Hebrew`, `Arabic`, `Hungarian`,
  `Romanian`, `Indonesian`, `Vietnamese`, `Hindi`, `Japanese`, `Chinese`,
  `ChineseTraditional`, `Korean`, `Thai`, `Hijri`.
- Cache: `SetCompiledFormatCacheSize`, `ClearCompiledFormatCache`,
  `FormatCacheStats` (default 256 entries).

### XLSX API (summary)

`Open(path) (*engine.Workbook, error)`, `Read(io.ReaderAt, int64)`,
`Save(wb, path)`, `Write(wb, io.Writer)`, `Marshal(wb) ([]byte, error)`.
Reading/writing is streaming for worksheets and preserves auxiliary package
parts; see [PROJECT_DOCUMENTATION.md §11](PROJECT_DOCUMENTATION.md#11-xlsx-io-xlsx).

### Cell/storage/intern API (summary)

- `cell`: `MakeCoord`, coordinate accessors/constructors, `ParseA1`,
  `ColumnName`/`ColumnIndex`, value constructors (`NewEmpty`, `NewNumber`,
  `NewBool`, `NewString`, `NewError`), coercion/operation helpers, date
  serial functions, `MaxRows`/`MaxCols`/`MaxSheets`, `ValueType`, `ErrorCode`,
  `ErrFromLiteral`, `AssertValid`/`Validate`.
- `intern`: `New(...)`, `Intern`, `Get`, byte-ceiling/sweep controls
  (`MaxInternedBytes`).
- `storage`: tile geometry/keys/accessors, `ColumnSegment`, slabs and
  copy-promotion (`Slab`, `TransientSlab`, `DurableSlab`, `SlabPromoter`).

### Contract and error-handling rules

- Spreadsheet errors are values (`cell.CellValue{Type: TypeError, Err: ...}`),
  including `#SPILL!`, `#CALC!`, `#N/A`, `#DIV/0!`, etc. Callers must not
  expect Go errors for formula evaluation failures.
- Go errors are returned for invalid API usage, malformed formulas/files,
  protected edits, invalid handles/versions, and cancellation. Parse failures
  expose `*formula.ParseError` with message/source/position/line/column/context.
- Internal invariant violations (slab generation mismatch, corrupt
  `CellValue`) intentionally panic to distinguish engine bugs from spreadsheet
  errors.
- Avoid retaining internal handles outside their valid lifecycle; snapshots
  are immutable and safe for concurrent readers. Public API is versioned per
  [`VERSIONING.md`](../VERSIONING.md); while on 1.x it remains pre-2.0 and may
  change in minor releases.
