# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/spec/v2.0.0.html). The current version
lives in [`VERSION`](./VERSION); see [`VERSIONING.md`](./VERSIONING.md) for the
release policy.

## [Unreleased]

### Added

- **Registry golden promotion** — added
  `formula/testdata/registry_golden.json` with 112 cases for previously
  hand-tested deterministic built-ins and promoted them to desktop Excel
  ground truth (`source: desktop-vm`, Excel 16.0 build 20625, 0 set-failed,
  0 changed at merge); 72 host/network/volatile/Google-Sheets/environment-
  dependent functions remain intentionally hand-tested. `IMTANH` (`#NAME?` in
  Excel build 20625) was excluded and `RANK` was switched to a range reference
  after the array-constant form failed in Excel.
- **Complete built-in test-call coverage** — added direct tests for the
  previously uncovered base conversions (`BIN2OCT`, `HEX2OCT`, `OCT2BIN`),
  complex functions (`IMLN`, `IMLOG10`, `IMLOG2`, `IMCOS`, `IMSIN`, `IMTAN`),
  `ERFC.PRECISE`, `FORECAST.ETS.CONFINT`, `JIS`, `ANCHORARRAY` (including
  spill-range workbook integration), and all CUBE* resolver routes, plus
  explicit cases for `TAN`/`ATAN`/`SINH`/`COSH`/`TANH`. Added
  `TestEveryBuiltinHasTestCoverage`, which parses Go test string literals and
  golden fixture formulas and fails if any of the 547 registered built-ins lacks
  a test call.
- **Configurable join output-row cap** — join evaluation remains capped at
  `DefaultMaxJoinRows` (1,048,576 output rows) by default, and
  `SetMaxJoinRows`/`MaxJoinRows` now configure the cap per workbook (non-positive
  restores the default). Saved, ad-hoc, and snapshot joins that exceed the cap
  fail with an error wrapping the exported `ErrJoinRowLimit`; the cap is
  exposed on snapshots and persists through undo/redo and `.calcbin`. Added
  `TestJoinRowLimitConfiguredErrorAndPersistence`.
- **Report show-as and relationship validation review** — documented and tested
  that `ReportValuePercentOfTotal` emits fractions (`1.0` = 100%, including a
  grand-total row share of `1.0`) and yields `#DIV/0!` for row and total-row
  values when the grand total is zero, while relationship validation is
  report-only (`SetRelationship` and edits are not blocked; `ValidateRelationship`
  reports missing references and cardinality-specific duplicate target/source
  keys) and `Related`/`=RELATED` return the first matching target row in table
  order. Added `TestReportShowAsFractionAndZeroTotal` and
  `TestRelationshipsValidationNonBlockingAndRelatedFirstMatch`.
- **`GETPIVOTDATA` record-authority review** — documented and tested that
  `GETPIVOTDATA` and `PivotGrid` evaluate cached/refreshed pivot model records
  (including calculated fields and arbitrary filter totals) rather than reading
  rendered worksheet cells. Rendered pivot cells are derived output via
  `RenderPivot`; source edits update formula results only after `RefreshPivot`
  while rendered cells remain stale until `RenderPivot`, and editing a rendered
  pivot cell does not change model records. Added
  `TestGetPivotDataUsesCachedRecordsNotRenderedCells`.
- **Pivot output cells and chart creation from pivot models** — added
  `RenderPivot(name, opts)` to write a pivot's computed grid into its modeled
  `R1..C2` rectangle, clear stale cells from the previous modeled rectangle,
  update the model rectangle to the rendered range, and respect
  protection/spill-ghost checks in one undoable edit. Added
  `CreatePivotChart(pivotName, chart)` to render the pivot output and register
  an authored `Chart` whose categories/series reference the rendered cells (all
  value fields and column keys become series; default chart name and anchor
  supported) in the same undoable edit. Charts and rendered pivot cells
  round-trip through `.xlsx`; interactive chart rendering/editing remains in
  the separate UI track. Added `TestPivotOutputAndChartFromModel` and extended
  `TestPivotLayoutAuthoringXLSXRoundTrip`.
- **Headless pivot layout/field editing** — added `PivotLayout` and
  `SetPivotLayout(name, layout)` to reassign row/column fields and add, remove,
  or reorder value/data fields on a stored pivot without replacing its source
  or cached records. Field names resolve case-insensitively to canonical names;
  unknown fields, duplicate row/column placements, a field appearing in both
  row and column areas, and empty data fields are rejected without modifying
  the workbook. Layout edits recalculate dependent `GETPIVOTDATA` formulas,
  participate in undo/redo and snapshots, and round-trip through `.calcbin` and
  `.xlsx` (interactive drag/drop UI remains in the separate UI track). Added
  `TestPivotLayoutEditing` and extended the xlsx records-only pivot round-trip
  test with edited layout verification.
- **Precision As Displayed existing-input rounding** — enabling
  `SetPrecisionAsDisplayed(true)` now immediately rounds previously stored
  numeric input cells to their cell number formats (matching Excel's
  permanent-rounding behavior), while formula cells, opaque formulas, spill
  ghosts, and CSE/data-table footprint result cells remain cached until
  calculation/table refresh. Disabling leaves rounded values stored, and the
  flag plus rounded values participate in undo/redo. Added
  `TestPrecisionAsDisplayedEnableRoundsExistingInputs` covering immediate
  rounding, formula-cell deferral, undo/redo, calculation refresh, and
  disabling behavior.
- **Data-table cached body and `FormulaText` review** — verified data-table
  body cells are stored as cached values, preserved on manual `.xlsx`/
  `.calcbin` load, refreshed by `Calculate`/`RecalculateTables`, and
  recalculated on `.xlsx` load when `calcPr` selects `CalcAuto`; the
  `=TABLE(...)` marker is not stored as a cell formula, so `FormulaText`
  (including snapshots/R1C1) reports no formula for body cells while the corner
  formula remains ordinary formula text. Added
  `TestDataTableCachedBodyRefreshLoadAndFormulaText` and expanded `.calcbin`
  body refresh/FormulaText assertions.
- **Deferred data-table work review** — verified `CalcAutoExceptTables`
  automatic waves defer data-table bodies (including inside batches and
  `Get`/snapshot reads) until `RecalculateTables` or an explicit `Calculate`.
  Deferred table work now counts in `EngineStats.PendingDirtyCount`, and
  switching from `CalcAutoExceptTables` to `CalcAuto` flushes pending table
  bodies on the next automatic wave; switching to `CalcManual` retains them
  until an explicit calculation. Added
  `TestCalcAutoExceptTablesDeferredTableWork` covering deferral, batch
  coalescing, flushes, mode switches, and pending dirty reporting.
- **Legacy CSE import promotion review** — confirmed that imported legacy CSE
  array formulas without `cm`/XLDAPR metadata keep fixed Excel-compatible
  footprints (with `#N/A` padding and footprint preservation across
  save/reload), while re-setting the anchor formula through `SetFormula`
  promotes it to dynamic-array spill semantics and emits dynamic metadata on
  save. Added tests covering import, fixed-footprint round-trip, and promotion.
- **Preserved relationship-ID assumptions** — documented the `.xlsx`
  fidelity contract: unknown ZIP parts, content types, relationships, and raw
  worksheet/workbook XML stay verbatim; preserved sheet XML relationship IDs
  are kept unchanged; generated sheet relationship IDs (tables, comments/VML,
  threaded comments, hyperlinks, charts, pivot tables) are allocated fresh
  avoiding preserved IDs; and preserved raw elements are assumed to reference
  relationships that remain preserved rather than consumed modeled parts. Added
  a test covering preserved sheet relationship IDs/parts/XML and collision-free
  generated table relationship allocation.
- **Cross-sheet scenario `.xlsx` persistence** — cross-sheet scenarios now
  round-trip through a modeled custom `xl/scenarioModels.xml` part (workbook
  relationship + content-type override) with sheet-indexed inputs and typed
  values (number/string/bool/error/empty) plus scenario metadata. Single-sheet
  scenarios continue to use standard worksheet `<scenarios>` groups; read
  consumes/removes the custom part and applies it after sheet loading, the
  writer regenerates it deterministically only when cross-sheet scenarios exist,
  and desktop Excel ignores the custom part.
- **Threaded-comment legacy VML fallback** — sheets with threaded comments now
  also emit legacy `commentsN.xml` + `vmlDrawingN.vml` fallback notes and a
  `legacyDrawing` element from each thread's root entry (earliest entry used
  for reply-only cells; replies remain threaded-only), merged with explicit
  legacy notes on the same sheet with explicit legacy notes winning on
  collision. Read consumes threaded parts first and suppresses fallback notes
  matching the root text or Excel's `[Threaded comment]` compatibility
  disclaimer, while preserving genuine legacy notes and regenerating
  deterministic fallback parts on save.
- **Table schema and relationship `.xlsx` metadata** — table parts now embed a
  modeled `<extLst>` extension (`urn:calc-go-engine:table:1`) carrying
  `PrimaryKey`, `RequiredColumns`, `ColumnTypes`, and outgoing table
  relationships. Read restores schema constraints and defers table-embedded
  relationships until all sheets/tables are registered (supporting cross-sheet
  targets), falling back to the unconstrained table if embedded metadata is
  malformed. Write embeds metadata deterministically only when present, keeps
  raw table XML while embedded metadata still matches, and regenerates the
  table part when constraints or relationships change; desktop Excel ignores
  the unknown extension.
- **Relational-model `.xlsx` persistence** — relationships, joins, and reports
  now round-trip through a modeled custom `xl/relationalModels.xml` part
  (workbook relationship + content-type override) in addition to `.calcbin`.
  Join dependencies load in any XML order, report specs preserve grouping,
  measures/`ShowAs`, filters/`Value2`, sorting, limits, and total rows, read
  consumes/removes the part before extras preservation, the writer regenerates
  it deterministically only when relational models are present, and desktop
  Excel ignores the custom part.
- **Sheets-model `.xlsx` persistence** — filter views, render hints, and full
  protected-range actor metadata now round-trip through a modeled custom
  `xl/sheetsModels.xml` part (workbook relationship + content-type override)
  in addition to `.calcbin`. Read consumes and removes the part before extras
  preservation, the writer regenerates it deterministically only when such
  models are present, protection metadata merges onto standard
  `<protectedRanges>` entries, and desktop Excel ignores the custom part.
- **Modeled conditional-formatting, protected-range, and AutoFilter shapes** —
  added conditional-formatting `iconSet` (`IconSetRule`/`IconThreshold`,
  reverse/show-value/percent attributes, threshold evaluation, and
  `ConditionalIcon` overlays) and `timePeriod` rules (workbook/snapshot clock
  and date-system aware); added `SecurityDescriptor` to `ProtectedRange` with
  `.xlsx` round-trip; and added AutoFilter `top10`
  (`Rank`/`Percent`/`Bottom`/`FilterVal`), `dynamicFilter` (above/below average,
  blanks, and date periods), `colorFilter` (fill/font colors matched through
  cell/conditional styles with generated color-filter `dxf` entries),
  `iconFilter`, and filter-column hidden/show button attributes. Evaluation,
  snapshots, undo/redo, and `.calcbin` persistence cover the new models, while
  unknown rule types, `extLst`, and `dateGroupItem` filter shapes remain
  preserved verbatim.
- **2-D shared-formula grouping** — `.xlsx` write compression now detects
  translated-equivalent 2D rectangular formula blocks in addition to
  horizontal/vertical runs, emitting a single `t="shared"` master with a
  rectangular `ref` and slave cells when the group shrinks the serialized
  worksheet; relative-translation equivalence is still verified through
  `formula.ShiftFormula`, array/opaque formulas stay ungrouped, and readers keep
  expanding shared groups into canonical per-cell formulas.
- **Extended imported style editing** — `CellStyleSpec` now models font names,
  strikethrough, superscript/subscript (`VertAlign`), fill patterns with
  foreground/background colors and preserved theme/indexed references
  (`FillPattern`, `FillBgColor`, `FillBgColorRef`), diagonal borders and
  `DiagonalUp`/`DiagonalDown`, and alignment `TextRotation`/`Indent`/
  `ShrinkToFit`. Imported `styles.xml` parsing, `apply*` inheritance,
  `ColorRef` resolution/theme refresh, undo/`.calcbin` persistence, and
  in-place `<xf>`/font/fill/border/numFmt patching all carry the new fields;
  truly unsupported stylesheet sections/attributes remain untouched.
- **3D spans in stacking and scalar contexts** — `HSTACK` now places each
  sheet of a 3D reference side by side (matching `VSTACK`'s existing vertical
  sheet stacking), 3D spans work inside defined names and continue to iterate
  across `TEXTJOIN`/aggregates/criteria functions, and direct arithmetic,
  comparison, string, and lifted scalar use of a 3D reference consistently
  returns `#VALUE!` instead of reading the first sheet (array lifting rejects
  `Span3D` operands). Reference-only consumers (`ROWS`, `COLUMNS`, `ROW`,
  `COLUMN`, `OFFSET`, `SINGLE`) reject 3D spans with `#VALUE!`.
- **External workbook cached sheet data** — `ExternalBookCache`,
  `ExternalSheetCache`, and `ExternalCell` (plain `formula.ValueSpec` values)
  with `Workbook.SetExternalBookCache`, `ExternalBookCache`,
  `ExternalBookCaches`, `DeleteExternalBookCache`, snapshot exposure, undo/redo,
  and `.calcbin` persistence. External references now resolve through an
  explicit `ExternalRefResolver` (or a combined `ExternalResolver`), then
  cached sheet data, then `#REF!`. Generated `xl/externalLinks` parts emit
  `<sheetDataSet>`/`<sheetData>`/`<row>`/`<cell>` cached values for numbers,
  strings, booleans, and errors (extending `sheetNames` with cache-only
  sheets), while imported external-link parts are preserved verbatim and their
  cached sheet data is read into the workbook cache for resolver-free
  calculation.
- **Host-boundary verification and `IMAGE` arity** — `IMAGE` now accepts the
  full Excel 1–5 argument form (URL, alt text, sizing, height, width) while
  preserving all arguments in `RenderHint`; host-boundary tests cover
  resolver-backed translation/finance/external-data functions, 5-argument image
  hints, worker hint capture, snapshots, undo, and `.calcbin` persistence.
- **Exotic function registry expansion (547 total)** — added complex
  hyperbolic/reciprocal functions (`IMCOSH`, `IMSINH`, `IMTANH`, `IMCOT`,
  `IMSEC`, `IMCSC`, `IMSECH`, `IMCSCH`), statistics `PROB` and `PEARSON`,
  variable-declining-balance `VDB`, real-time-data `RTD` (host
  `ExternalResolver`), and Google Sheets-compatible `HYPOT`.
- **Formula boundary closures: ETS, odd bonds, FILTERXML, DBCS bytes, and
  resolver hooks** — `FORECAST.ETS*` validates `data_completion`/`aggregation`
  arguments (auto-seasonality detection for `FORECAST.ETS.SEASONALITY`) and
  filters the initial seasonal seed cycle; odd-period bond schedules enforce
  Excel date ordering (`maturity > first_coupon > settlement > issue` and
  settlement/maturity bounds) and match Excel documentation examples;
  `FILTERXML` adds comparison/ordering predicates, `position()`/`last()`,
  `and`/`or`/`not`, `contains`/`starts-with`/`ends-with`, `text()`/`node()`
  steps, and `string`/`normalize-space`; `LEFTB`/`RIGHTB`/`MIDB`/`LENB`/
  `REPLACEB`/`FINDB`/`SEARCHB` implement DBCS byte semantics for ja/zh/ko
  input locales; `PHONETIC` supports a host `formula.PhoneticResolver` /
  `Workbook.SetPhoneticResolver` with identity fallback; `CALL`/`REGISTER*`
  route through the installed `ExternalResolver` (retaining `#VALUE!` without
  one), and external resolver routing is covered for
  `WEBSERVICE`/`STOCKHISTORY`/`PY`/`CUBE*`.
- **Display locale breadth, calendar systems, extended LCIDs, and native
  digits** — added display `Locale` tables for Russian, Ukrainian, Polish,
  Turkish, Swedish, Norwegian, Danish, Finnish, Czech, Greek, Hebrew, Arabic,
  Hungarian, Romanian, Indonesian, Vietnamese, and Hindi with primary/regional
  LCID tags; modeled Taiwan/ROC (`CalendarTaiwan`) and Korean Tangun
  (`CalendarKorean`) year offsets, arithmetic Hebrew calendar conversion with
  leap-month names (`CalendarHebrew`), Arabic Hijri month names, extended
  `[$-xxyyzzzz]` LCID parsing for calendar/locale/native-digit selection (for
  example `[$-0D0741E]` Thai digits/Buddhist calendar and `[$-02060401]`
  Arabic-Indic Hijri), and `B1`/`B2` Gregorian/Hijri format prefixes;
  unsupported/lunar calendar IDs continue to error and surface as `#VALUE!`.
- **Localized input locale breadth, date/time lexing, and extended casing** —
  added `format.InputES`, `InputIT`, `InputPT`, and `InputNL` input locales
  (aliases, separators, localized error literals including `#¡VALOR!`/
  `#¿NOMBRE?`), Spanish/Italian/Portuguese/Dutch display `Locale` tables and
  LCID tags (`40a`/`410`/`416`/`413`), and `InputLocale` date fields
  (`DateOrder`, `DateSep`, `TimeSep`, `Locale`). `VALUE`/`DATEVALUE`/
  `TIMEVALUE` now parse localized numeric date order and separators,
  localized month/weekday names and abbreviations, locale AM/PM markers
  (including prefix markers), and localized fractional-second decimals.
  `UPPER`/`LOWER`/`PROPER` now apply full Unicode uppercase expansions
  (`ß`→`SS`, ligatures), Greek final sigma and locale accent stripping, full
  lowercase of `İ`, and Azerbaijani dotted/dotless I rules; `ToLocalized` also
  leaves bare non-call identifiers unchanged so round-trips stay stable.
- **`TYPE` compound-data codes and enforced runtime-only cell values** —
  `TYPE` now reports Excel's `128` code for compound data (`LAMBDA` values and
  rich-value entities) and `64` for arrays as well as multi-cell, union, and 3D
  references, including when scalarizing a single-cell runtime value.
  `cell.AssertStoredValid` rejects runtime-only slab values (`TypeArray`,
  `TypeReference`, `TypeLambda`, `TypeEntity`) in addition to `TypeOmitted`,
  and engine scalar/array/CSE/MTC commit paths normalize stray non-scalar
  runtime results to `#VALUE!`/`#CALC!` so array and lambda values are never
  stored as cell values.
- **Heap-backed Lambda recursion and deferred callable names** — non-tail
  `LAMBDA` calls now run on an explicit heap-backed VM frame stack instead of
  the Go stack, reaching Excel's 5,460-level recursion boundary for
  one-parameter lambdas (5,459 with two parameters; `MaxLambdaRecursion`,
  returning `#NUM!` beyond) while tail calls remain trampolined up to
  `MaxTailIterations`. Compiler tail-position tracking no longer marks closure
  calls nested inside operators, arrays, or arguments as tail calls. Engine
  formulas and defined-name bodies compile unknown function/name calls as
  deferred `OpLoadName`/`OpCallClosure` operands resolved at calculation time
  (`#NAME?` until defined), so lambda-valued defined names and named functions
  can be referenced before definition, redefined in place, and evaluated
  without re-setting formulas; `.xlsx` import loads defined names before cell
  formulas while strict validation keeps unsupported formulas opaque with their
  cached values.
- **R1C1 workbook input, display conversion, and reference-style model** —
  `Workbook.SetR1C1Formula` converts R1C1 input relative to the target cell
  into canonical A1 notation and stores it transactionally with merge/ghost
  handling and validation previews; `Workbook.R1C1FormulaText` and
  `Snapshot.R1C1FormulaText` convert stored formulas back to R1C1 for display.
  `ReferenceStyle` (`ReferenceStyleA1`/`ReferenceStyleR1C1`),
  `SetReferenceStyle`, and `ReferenceStyle()` expose a workbook reference-style
  preference (exposed on snapshots) that persists through undo/redo,
  `.calcbin`, and `.xlsx` `calcPr refMode`; formulas remain stored canonically
  in A1.
- **Union defined names and cross-sheet/3D unions** — the parser accepts
  top-level comma union lists used by Excel multi-area defined names
  (`Sheet1!$A$1:$A$2,Sheet1!$B$1:$B$2`) in addition to parenthesized unions;
  union `DefinedName` bodies parse, evaluate, and persist through per-sheet
  `NameVariant`s, structural rewrites, snapshots, undo/redo, `.calcbin`, and
  `.xlsx` round-trips instead of falling back to opaque names. Cross-sheet
  union areas evaluate across sheets and 3D span operands expand to one area
  per sheet inside unions; `AREAS`, `INDEX` `area_num`, and iteration-based
  functions traverse every area, while single-area-only reference/lookup
  functions continue to return `#VALUE!` for multi-area references.
- **Compiled nested-aggregate flags and decoupled visibility resolvers** —
  `formula.Program.Aggregates` records `SUBTOTAL`/`AGGREGATE` calls anywhere in
  a formula (including `LAMBDA` bodies), and `formula.AggregateFormulaResolver`
  lets `SUBTOTAL`/`AGGREGATE` nested-cell filtering use compiled program flags;
  the engine live source, data-table evaluator, and `Snapshot` implement it so
  nested detection no longer depends on `MetaResolver` formula-text inspection.
  The `MetaResolver` fallback now scans formulas for nested calls anywhere
  outside string literals, quoted sheet names, and bracket references instead
  of only checking the leading call. `VM.SetRowVisibility` and
  `SetColumnVisibility` add explicit visibility resolvers, and hidden
  row/column lookups fall back to the cell source or installed
  `MetaResolver`; engine VM construction wires visibility fallbacks through
  wrapped/overlay cell sources (and snapshot aux evaluation installs snapshot
  visibility) so hidden-row/column filtering survives conditional/value-preview
  overlays.
- **Lookup index caching without versioning and configurable LRU capacity** —
  exact-match `MATCH`/`VLOOKUP`/`HLOOKUP`/`XLOOKUP`/`XMATCH` queries now cache
  their hash indices within a single `Run` even when the `CellSource` does not
  implement `formula.RangeVersionSource` (the cache is cleared at each `Run`
  start so host mutations are never observed stale), and `Snapshot` implements
  `RangeVersionSource` over its immutable tile mutation versions. The per-VM
  cache is now a least-recently-used map retaining
  `formula.DefaultLookupCacheSize` (256) entries by default instead of clearing
  at 64; `VM.SetLookupCacheSize` adjusts the capacity (non-positive restores the
  default) and evicts least-recently-used entries.
- **Tracked `OFFSET`/`INDIRECT` dependencies and configurable pass budget** —
  `formula.Program` now distinguishes dynamic-reference formulas (`OFFSET`,
  `INDIRECT`) from volatile functions; the engine caches each formula's
  resolved dynamic target ranges, registers them as incremental range readers
  in the reverse precedence index so target edits dirty dynamic formulas
  without reevaluating unrelated waves, and seeds subsequent waves with the
  cached dynamic adjacency. Formula, value, and structural edits invalidate
  affected caches. `Workbook.SetMaxCalcPasses`/`MaxCalcPasses` configure the
  convergence pass budget (zero keeps the automatic `max(8, 2*formulaCells+4)`
  budget), persist in `.calcbin`, and participate in undo/redo; an exhausted
  budget leaves the wave's formulas pending for a later `Calculate`.
- **Workbook columnar tables with formula addressing and persistence** —
  `Workbook.SetColumnarTable`, `DeleteColumnarTable`, `ColumnarTableByName`,
  and `ColumnarTables` store named immutable `columnar.Table` values with
  snapshot exposure, transactionally undoable edits, and `.calcbin`
  persistence. Formulas address columns through structured references
  (`Sales[Amount]`, `[#Headers]`, `[#All]`, column ranges, and bare table
  names) and `TABLEJOIN` via `formula.ColumnarTableResolver`; Excel tables
  keep precedence and Excel/columnar name collisions are rejected. `.xlsx`
  round-trips columnar tables in a modeled `xl/columnarTables.xml` part with a
  workbook relationship and content-type override, preserving kinds, nulls,
  and strings, consuming the part on read, and regenerating it on write.
- **Interner accounting, slot reuse, and pinning** — `intern.Interner`
  now recycles swept IDs through a LIFO free list instead of leaving
  tombstones, rebuilds its ID map during `SweepEpoch`, and reports estimated
  structural overhead alongside payload bytes via `EstimatedOverheadBytes()`
  and `MemoryBytes()`; `Workbook.InternedMemoryBytes()` exposes payload plus
  overhead, and engine sweeps pin strings reachable from opaque formulas, open
  undo groups, and undo/redo `EditCommand` state/delta snapshots in addition
  to cells, formulas, and live snapshots.
- **Opt-in random entropy** — `Workbook.SetRandomEntropy(bool)` /
  `RandomEntropy()` mix fresh OS entropy into each recalculation wave for
  `RAND`/`RANDBETWEEN`/`RANDARRAY` while keeping per-anchor variance and
  within-wave stability; deterministic `(seed, epoch, anchor)` streams remain
  the default and are restored when entropy is disabled. The setting persists
  through undo state and `.calcbin`.
- **Goal-seek defaults and method selection** — exported
  `DefaultGoalSeekTolerance`, `DefaultGoalSeekMaxIterations`,
  `DefaultGoalSeekMaxBracketExpansions`, and `DefaultGoalSeekOptions()`;
  `GoalSeekOptions.Method` selects `GoalSeekBrent` (zero-value default) or
  `GoalSeekBisection`, and unknown methods are rejected before mutating the
  workbook.
- **Transpose absolute/mixed reference parity** — `formula.TransposeFormula`
  and `PasteSpecial` with `Transpose` now keep fully absolute references and
  ranges fixed, apply normal copy offsets to mixed references without swapping
  axes, keep absolute whole-column/row references fixed while shifting relative
  endpoints of mixed whole references, and continue transposing fully relative
  references, ranges, and whole references with `#REF!` bounds handling.
- **Sort-state application** — `Workbook.ApplySortState(sheet, table)`
  materializes a stored worksheet or table `SortState` through `SortRange`,
  inferring header rows from condition start rows, honoring `CaseSensitive`
  and multiple ascending/descending conditions, rejecting missing, empty, or
  non-column conditions, and recording a single undoable `Sort` command.
  Loading and setting sort metadata continues to preserve stored cell order to
  match Excel.
- **Clipboard spill-ghost parity** — `CopyRange`, `MoveRange`, and
  `PasteSpecial` now include active spill ghost cells: copying ghost cells
  without their anchor copies cached values as constants, copying or moving a
  whole/partial spill moves the anchor formula and re-spills at the destination
  (including overlapping destinations over the spill's former ghosts) without
  writing blocking cached values, values-only paste copies complete spill
  results, and `MoveRange` rejects cutting only part of a spill with
  `ErrSpillProtected`.
- **`CELL` style metadata** — `formula.CellInfoResolver`/`CellInfo` expose
  modeled horizontal alignment, protection lock state, negative-value format
  colors, and positive/all parentheses to `CELL("prefix")`, `"protect"`,
  `"color"`, and `"parentheses"` for both live and snapshot evaluation;
  `CELL("format")` now reports grouping and fraction summaries and appends
  `-`/`()` suffixes per Excel's format codes.
- **Opaque defined-name preservation** — defined names whose bodies the engine
  cannot parse now import as `DefinedName{Opaque: true}` via `SetOpaqueName`
  instead of being skipped, evaluate references to `#NAME?`, use tolerant
  rewriting during structural edits, and round-trip through `.xlsx`,
  `.calcbin`, snapshots, and undo/redo.
- **Data-validation/XLSX round-trip parity** — `DataValidation` now models
  `HideDropDown` (mapped to OOXML `showDropDown`, which Excel inverts) and
  `IMEMode` (`DataValidationIMEMode` OOXML values); `.xlsx` reads/writes every
  validation type/operator plus prompt/error UI metadata, maps OOXML
  `type="none"` to engine `any`, preserves non-default operators on
  list/custom/any rules, normalizes custom formulas between OOXML and engine
  `=` syntax, and imports whole-column/whole-row and multi-range `sqref`
  values. Tests cover all operators/types, metadata escaping and `.calcbin`
  persistence, and imported attributes/sqrefs.
- **`MoveRange` partial-overlap parity** — same-sheet cut/paste now rewrites
  partially overlapping range references by translating endpoints inside the
  moved rectangle and normalizing the resulting bounding rectangle (for example
  `=SUM(A1:A3)` becomes `=SUM(A1:C3)` after moving `A1:A2` to `C1:C2`),
  including reversed endpoints, `$` flags, out-of-bounds `#REF!`, and
  whole-column/row partial overlaps when the move spans the full axis.
  Cross-sheet moves translate fully contained ranges and leave partially
  overlapping ranges on the source sheet. `MoveRange` now checks destination
  bounds/ghosts before protection checks, and tests cover overlapping
  source/destination moves, negative offsets, moved formulas, and undo.
- **Structural formula rewrite parity** — structural edits now rewrite
  structured/table references (deleted tables, deleted columns, bare table
  names, and active-table unqualified refs), qualified defined names, and
  cross-sheet moved local names/structured references; column inserts add
  generated column names and column deletes prune table schema/calculated-column
  metadata; table calculated-column formulas are rewritten; and opaque formulas
  with unsupported syntax are best-effort tokenized so recognizable references
  are rewritten around unrecognized text.
- **Chart/pivot OOXML depth** — chart sheets are modeled via
  `Chart.ChartSheet` and regenerate `xl/chartsheets/*`, absolute-anchor
  drawings, and chart parts; scatter charts parse/write with
  `Chart.Type == "scatter"` and `ScatterStyle`; charts with sidecar
  `chartStyle`/`chartColorStyle` parts are parsed and their parts consumed
  instead of remaining verbatim; and imported pivot definitions/caches parse
  worksheet sources into `PivotSource` and regenerate pivot table/cache
  definition/cache records/relationship parts plus workbook `pivotCaches` with
  collision-free cache IDs and duplicate-name disambiguation. Unsupported or
  malformed chart/pivot parts still fall back to verbatim preservation.
- **Named cell styles and style inheritance** — imported `styles.xml`
  `cellStyles`, `cellStyleXfs`, and cell-xf `apply*` flags are modeled via
  `NamedCellStyle`, `BaseStyleSpec`/`SetBaseStyleSpec`, `CellStyleLink`, and
  `NamedCellStyles`/`SetNamedCellStyle`/`DeleteNamedCellStyle`; cell style
  specs resolve inherited base-style components, base-style edits propagate
  through the inheritance chain, and `.xlsx` writes patch `cellStyleXfs` and
  `cellStyles` sections. Named-style and base-style models are undoable and
  persisted in `.calcbin`.
- **Theme authoring** — imported cell styles now preserve optional
  `ColorRef` theme/indexed references on fonts, fills, and borders through
  `SetStyleSpec` edits instead of rewriting them as resolved RGB; `SetTheme`
  re-resolves modeled theme-reference colors and the `.xlsx` writer updates an
  existing `xl/theme/theme1.xml` in place (or generates a complete theme part,
  relationship, and content type for new workbooks) while preserving untouched
  theme parts verbatim.
- **Data-validation enforcement modes** — `SetDataValidationMode` selects
  `DataValidationModeOff` (default), `DataValidationModeAnnotate` (accepts
  invalid writes and records host-visible `DataValidationIssue` annotations via
  `ValidationAnnotation`/`ValidationAnnotations` and snapshots), or
  `DataValidationModeBlock` (rejects invalid writes with a
  `*DataValidationError` wrapping `ErrDataValidation` and carrying rule
  title/message/style metadata). Enforcement covers `SetValue`, `SetFormula`
  (resulting value previewed), localized/opaque formulas, paste/copy/move,
  fill, and table-row append/update; the mode is undoable and persisted in
  `.calcbin`, and annotations participate in undo/redo.

### Fixed

- **Excel-valid regenerated pivot tables/caches** — exported pivot tables now
  include `dataCaption`, pivot-table `.rels` parts, the values axis (`x="-2"`)
  for multi-value-field pivots, and preserved `dataOnRows`; generated cache
  definitions emit populated `sharedItems` (including numeric entries), valid
  `cacheSource` (preserving named/table sources such as `worksheetSource
  name="Tabelle1"`), and plain-decimal cache records. Desktop Excel now
  reopens all 33/33 corpus workbooks cleanly (`reopen.sh`), including
  `ExcelPivotTableSample.xlsx` and `WithChartSheet.xlsx`.

### Changed

- **Robustness and evidence review** — documented and verified rich-text
  preservation as literal-only (formula string results stay plain), opaque /
  unsupported formulas retaining cached values (unsupported array formulas save
  without a `t="array"` footprint), desktop Excel reopen as the developer gate
  with opt-in LibreOffice reopen (`TestCorpusLibreOfficeReopen` passed with
  `CALC_XLSX_CORPUS_REOPEN=1`), the 1-hour fuzz campaign gate, and the 72
  hand-test/resolver-covered functions alongside 112 desktop-VM registry golden
  cases (963 Excel-authored cases across 16 fixtures).
- **Breadth golden corpus promoted** — 203 of the 224 reference-derived
  `formula/testdata/breadth_golden.json` cases were regenerated from desktop
  Microsoft Excel 16.0 build 20625 and now carry `source: desktop-vm` ground
  truth; 21 environment-dependent/ambiguous cases were removed from the golden
  corpus and remain covered by `formula/builtins_breadth_test.go`.

### Performance

- **Streaming worksheet reads** — worksheet read passes now stream directly
  from each ZIP entry's decompressor instead of buffering one sheet's raw ZIP
  bytes; root attributes and unknown child XML are preserved verbatim via
  token-offset slices, while shared-formula masters stay in a compact per-sheet
  map for slave-before-master resolution. Added
  `TestStreamSheetReaderPreservesRootAttrsAndUnknownChildren`.
- **No-op constant writes skip dirty propagation** — `SetValue` with an
  identical stored constant now leaves readers clean and schedules no
  recalculation wave; genuinely changed cells keep conservative reverse-index
  propagation even when a downstream result stays unchanged. Added
  `TestUnchangedValueWriteSkipsDirtyPropagation`.
- **Linear-chain recalculation fast paths** — CSE/spill/data-table membership
  is now built lazily only when footprints exist, and the compiler detects
  simple numeric `cell op number` programs for a direct VM evaluation path
  (non-numeric operands still use normal coercion/errors). `BenchmarkLinearChain_100k`
  worst trial improved from 27.76 ms to 18.09 ms and `tools/benchsignoff`
  passes 10/10 target checks.

## [1.19.1] - 2026-12-20

### Fixed

- **CSE array footprint recalculation parity** — a formula cell inside a CSE
  footprint is now ordered after the footprint anchor unless it reads the
  footprint, and overlapping CSE footprints are ordered by coordinate so
  incremental recalculation matches full recalculation. Both issues were found
  by the 1-hour `FuzzFormulaEngine` campaign; reduced regression inputs were
  added under `engine/testdata/fuzz/FuzzFormulaEngine/`.

## [1.19.0] - 2026-12-20

### Added

- **Theme and indexed color fidelity** — `Theme` palette model with
  `SetTheme`/`Theme`, snapshot/undo/`.calcbin` persistence, `DefaultTheme`,
  `ResolveColor`, `IndexedColor`, and `ApplyColorTint`; the reader parses
  `xl/theme/theme1.xml` (`srgbClr`/`sysClr`, DrawingML names mapped to
  SpreadsheetML theme indices) and resolves RGB, theme+tint, indexed, and
  custom `styles.xml` `<colors><indexedColors>` expressions in imported
  `CellStyleSpec` records (font/fill/border) and conditional-format
  `dxf`/color-scale/data-bar definitions.
- **Preserved style/theme round-trip** — untouched imported `styles.xml` and
  theme parts stay verbatim; `SetStyleSpec` edits emit resolved RGB records;
  dxf matching uses the workbook theme so second-pass `.xlsx` output is stable.
- **Tests/docs** — 4 new test functions (469 total across 140 test files)
  covering theme/indexed resolution, tint/color math, conditional-format colors,
  style editing, and `.xlsx`/`.calcbin` round-trip; docs and version metadata
  updated.

## [1.18.0] - 2026-12-20

### Added

- **Per-cell protection styles** — `CellStyleSpec` gained `Unlocked` and
  `Hidden` fields; imported `styles.xml` `<protection locked="0" hidden="1"/>`
  records parse into modeled flags, authored styles emit
  `<protection>`/`applyProtection="1"`, and `CellLocked`/`FormulaHidden`
  accessors report the modeled state on workbooks and snapshots.
- **Headless protection enforcement** — protected sheets with modeled
  `SheetProtectionOptions` now allow content edits to unlocked cells while
  blocking locked cells and default-locked unstyled cells; permission flags are
  enforced across formatting (`FormatCells`), row/column visibility
  (`FormatRows`/`FormatColumns`), structural inserts/deletes, sorting,
  AutoFilter/filter views, hyperlinks, objects/comments, scenarios, and pivot
  tables. Legacy coarse protection remains when no options are modeled.
- **Worksheet/table sort-state fidelity** — added `SortState`/`SortCondition`
  models with `SetSortState`/`DeleteSortState`/`SortState`/`SortStates` (plus
  snapshot lookup), undo/`.calcbin` persistence, structural range shifting and
  sheet-deletion remapping, and `.xlsx` worksheet/table `sortState` read/write
  with table-part preservation/regeneration and second-pass stability.
- **Tests/docs** — 4 new test functions (465 total across 138 test files)
  covering per-cell protection styles, permission enforcement, and sort-state
  persistence/round-trip; docs and version metadata updated.

## [1.17.0] - 2026-12-20

### Added

- **Per-calling-sheet structural rewrites for workbook names** — structural
  row/column edits and moves now rewrite unqualified references in
  workbook-scoped names per calling sheet, preserving the calling-sheet
  resolution model; per-sheet overrides are exposed as snapshot `NameVariant`s,
  persist through `.calcbin` and undo/redo, export as `.xlsx` sheet-local
  defined names, and remap/promote on sheet deletion. Qualified name bodies
  remain anchored.
- **Hidden columns in SUBTOTAL/AGGREGATE** — 100-series `SUBTOTAL` and
  `AGGREGATE` options 1/3/5/7 now skip hidden columns through the optional
  `ColumnVisibilityResolver`; `SetColHidden` marks formulas dirty so values
  recalculate and undo restores them.
- **Union reference fidelity** — `INDEX` accepts the optional 4th `area_num`
  argument to select an area from a union reference; reference/lookup
  functions that require a single area (`ROWS`, `COLUMNS`, `ROW`, `COLUMN`,
  `OFFSET`, `SINGLE`, `CELL`, `MATCH`, `VLOOKUP`, `HLOOKUP`, `LOOKUP`,
  `XLOOKUP`, `XMATCH`) return `#VALUE!` for multi-area references, and unions
  spanning sheets or 3D spans are rejected with `#VALUE!`.
- **Tests/docs** — 4 new test functions (461 total across 136 test files)
  covering per-sheet name rewrites (including undo/redo, `.calcbin`, sheet
  deletion, and `.xlsx` variants), hidden-column aggregation, and union
  fidelity; docs and version metadata updated.

## [1.16.0] - 2026-12-20

### Added

- **Conditional-formatting rule breadth** — added `top10`
  (`Rank`/`Percent`/`Bottom`), `aboveAverage`
  (`BelowAverage`/`EqualAverage`/`StdDev`), `duplicateValues`, `uniqueValues`,
  `containsBlanks`/`notContainsBlanks`, and
  `containsErrors`/`notContainsErrors` rule types. Evaluation shares cached
  range statistics (numeric min/max/avg/stddev, normalized value counts) for
  top/bottom N and percent, standard-deviation average thresholds,
  case-insensitive duplicate/unique detection, blank/empty-string detection,
  and error checks across live and snapshot APIs. New rule types parse/write
  through `.xlsx` `<conditionalFormatting>`/`dxf` XML and persist in `.calcbin`
  and undo/redo.
- **Calculation-mode fidelity** — `CalcMode` is exposed on snapshots,
  `SetCalcMode` participates in undo/redo and publishes a fresh snapshot, and
  the active mode persists through `.calcbin` and `.xlsx` `calcPr`
  (`calcMode="manual"|"auto"|"autoNoTable"`) on both read and write.
- **Tests/docs** — 4 new test functions (457 total across 133 test files)
  covering conditional-formatting breadth, snapshot/undo/calcbin/XLSX calc-mode
  round-trip, and new OOXML rule parsing/writing; docs and version metadata
  updated.

## [1.15.0] - 2026-12-20

### Added

- **Imported chart models** — worksheet charts are parsed from drawing anchors
  into `engine.Chart` models (column/bar/line/area/pie/doughnut, including
  literal series names via `ChartSeries.NameLiteral`) instead of only being
  preserved verbatim. Charts with sidecar chart parts (styles/colors) stay
  verbatim, chartsheets remain preserved, duplicate chart names from different
  sheets receive deterministic suffixes, and modeled imported charts regenerate
  on save and reload.
- **Authored `xl/externalLinks` parts** — `.xlsx` export scans formula-bearing
  model text (cells, defined/named functions, charts, validations, conditional
  formats, calculated table columns) for external workbook references and
  authors `xl/externalLinks/externalLinkN.xml` parts with `externalBook`
  sheet names, `externalLinkPath` relationships, workbook `externalReferences`
  entries/relationships, and content types. Existing imported external-link
  parts are preserved verbatim and merged with newly authored references without
  duplicating a workbook.
- **Threaded comments** — new `ThreadedComment` model
  (`SetThreadedComment`/`DeleteThreadedComment`/`ThreadedComment`/
  `ThreadedComments`, snapshot accessor) with GUID IDs, deterministic person
  IDs, replies via `ParentID`, timestamps, and resolved state. Entries support
  undo/redo, `.calcbin`, row/column/sheet structural remapping, and `.xlsx`
  read/write of `xl/threadedComments/threadedCommentN.xml` plus the shared
  `xl/persons/person.xml` part (merged into preserved persons parts).
- **Imported style editing** — `StyleSpec`/`StyleSpecAt` now parse imported
  `cellXfs` records (fonts, solid fills, borders, alignment, wrap, number
  formats); new `SetStyleSpec(style, spec)` edits existing imported style
  records in place. `.xlsx` export replaces selected `<xf>` entries and appends
  only the supporting font/fill/border/number-format records, keeping untouched
  styles and all other stylesheet content intact.
- **Workbook-name calling-sheet context** — workbook-scoped defined names with
  unqualified references now compile and evaluate against the calling sheet
  (cached per sheet), with dependency tracking and incremental recalculation
  following the calling sheet; explicitly qualified bodies remain anchored.
- **Tests/docs** — 9 new test functions (453 total across 131 test files)
  covering threaded comments, imported style parsing/editing, external-link
  authoring/merging, imported chart parsing, and workbook-name contexts; docs
  and version metadata updated.

## [1.14.0] - 2026-12-19

### Added

- **CLI/server hardening and batch mode** — `cmd/calc-engine` gained a `batch`
  command that reads a stream of JSON `{"id":...,"eval":{...}}` /
  `{"recalc":{...}}` objects from stdin and emits one `{"id":...,"ok":...}`
  response per request. The HTTP server now supports per-request timeouts
  (`--timeout`, default 60s), a concurrency cap (`--max-concurrent`, default 4,
  429 + `Retry-After` when saturated), bearer-token authentication
  (`--auth-token`, constant-time compare, 401 on `/v1/*` except `/healthz`),
  and a `GET /metrics` endpoint with request/in-flight/error/rejection counters.
  `EvaluateContext` adds cooperative cancellation to evaluation (used by the
  server and available to Go callers); `/v1/recalc` and `EvaluateContext` use
  `CalculateContext` so timeouts abort calculation and roll back cleanly.
- **Tests/docs** — 4 new test functions (444 total across 129 test files)
  covering context cancellation, HTTP auth/concurrency/metrics/timeout, and
  JSON batch requests; docs and version metadata updated.

## [1.13.0] - 2026-12-19

### Added

- **3D sheet references** — formulas can span sheets with `Sheet1:Sheet3!A1`,
  `'Sheet 1:Sheet 3'!A1:B2`, and 3D whole-column/whole-row references
  (`Jan:Dec!A:A`, `Jan:Dec!1:1`) in both value and reference-argument
  positions. The compiler expands spans into multi-sheet references evaluated
  by `SUM`/`AVERAGE`/`COUNT`/`MIN`/`MAX`/`SUBTOTAL`/criteria and other
  iteration-based functions; bare 3D references scalarize to `#VALUE!`.
  Static and incremental dependency tracking, precedents/diagnostics, spill
  readers, structural row/column shifts, and sheet deletion (interior shrink,
  endpoint retargeting, collapse to a single sheet) are supported, and formulas
  round-trip through `.xlsx`.
- **External workbook references** — formulas such as `[Book1.xlsx]Sheet1!A1`,
  `'[Book1.xlsx]My Sheet'!B2`, quoted paths
  (`'C:\dir\[Book1.xlsx]Data'!A1`), ranges, and whole-column/whole-row forms
  compile to host-resolved references. `formula.ExternalRefResolver` and
  `Workbook.SetExternalRefResolver` (with automatic reuse when the installed
  `ExternalResolver` also implements the interface) resolve values or arrays;
  missing resolvers and resolver errors evaluate to `#REF!`. External refs stay
  verbatim through structural rewrites and formula shifting.
- **Tests/docs** — 6 new test functions (440 total across 129 test files)
  covering 3D evaluation/rewrites/engine lifecycle, external resolution,
  incremental recalculation, and `.xlsx` round-trip; docs and version metadata
  updated.

## [1.12.0] - 2026-12-19

### Added

- **Pivot export completeness** — pivots backed by cached `Records` (including
  join-backed sources) now export self-contained pivot table/cache parts with
  a source-less `<cacheSource type="worksheet"/>` and `refreshOnLoad="0"`
  instead of being skipped; pivots whose parts are already preserved verbatim
  keep their original XML.
- **Headless CLI and JSON server** — new zero-dependency `cmd/calc-engine`
  with `eval`, `recalc`, `serve`, and `version` commands plus `/healthz`,
  `/v1/evaluate`, and `/v1/recalc` HTTP endpoints, request-size/count limits,
  JSON cell results with display/formula metadata, and single-formula spill
  expansion.
- **Robustness caps and closed-form distributions** — `FILTERXML` caps XML at
  1 MiB, XPath at 16 KiB, nodes at 100,000, and depth at 256; complex parsing
  caps input at 1024 characters; binomial/Poisson/negative-binomial CDF/range/
  inverse paths use regularized beta/gamma and binary search; `HYPGEOM.DIST`
  cumulative uses the shorter tail with a 1,000,000-term cap; non-finite inputs
  return `#NUM!`.
- **Fuzzing** — added `FuzzFilterXML` and `FuzzBreadthFormula` targets (7
  total).

### Tests/docs

- Added 7 test functions (434 total across 126 test files), including
  `TestPivotLayoutRecordsOnlyXLSXRoundTrip`, `TestFormulaBreadthResourceCaps`,
  and CLI/HTTP handler tests; docs and version metadata updated.

## [1.11.0] - 2026-12-19

### Added

- **Chart authoring depth** — `Chart` gained `Grouping` (`clustered`/`stacked`/
  `percentStacked` for column/bar; `standard`/`stacked`/`percentStacked` for
  line/area), `Legend` (`right`/`left`/`top`/`bottom`/`none`), `DataLabels`,
  `CategoryAxisTitle`, `ValueAxisTitle`, and doughnut `HoleSize`, plus `area`
  and `doughnut` chart types. `.xlsx` writing/parsing generates and reloads
  `<areaChart>`/`<doughnutChart>`, grouping, `<dLbls>`, legend placement or
  omission, axis titles, and `<holeSize>` through the authored-chart marker;
  new fields propagate through undo/redo, snapshots, and `.calcbin`.
- **Tests/docs** — added 2 test functions (427 total across 125 test files) and
  updated authoring documentation.

## [1.10.0] - 2026-12-19

### Added

- **Formula breadth expansion — 227 new built-ins (534 total)** — closes the
  formula-depth gaps across the remaining Excel/Sheets function families:
  - **Engineering** — `BITAND`/`BITOR`/`BITXOR`/`BITLSHIFT`/`BITRSHIFT`;
    `BIN2DEC`/`BIN2HEX`/`BIN2OCT`/`DEC2BIN`/`DEC2HEX`/`DEC2OCT`/`HEX2BIN`/
    `HEX2DEC`/`HEX2OCT`/`OCT2BIN`/`OCT2DEC`/`OCT2HEX`; `COMPLEX` and the full
    `IM*` complex family; `BESSELI`/`BESSELJ`/`BESSELK`/`BESSELY`;
    `ERF`/`ERF.PRECISE`/`ERFC`/`ERFC.PRECISE`; `DELTA`/`GESTEP`; `CONVERT`.
  - **Statistics** — `BETA.DIST`/`BETA.INV`; `BINOM.DIST`/`BINOM.INV`/
    `BINOM.DIST.RANGE`; `CHISQ.DIST.RT`/`CHISQ.INV`/`CHISQ.INV.RT`/`CHISQ.TEST`;
    `CONFIDENCE.NORM`/`CONFIDENCE.T`; `EXPON.DIST`; `F.DIST.RT`/`F.INV`/
    `F.INV.RT`/`F.TEST`; `GAMMA`/`GAMMALN`/`GAMMALN.PRECISE`/`GAMMA.DIST`/
    `GAMMA.INV`; `HYPGEOM.DIST`; `LOGNORM.DIST`/`LOGNORM.INV`;
    `NEGBINOM.DIST`; `POISSON.DIST`; `T.DIST.RT`/`T.DIST.2T`/`T.INV.2T`/
    `T.TEST`; `WEIBULL.DIST`; `Z.TEST`; `FISHER`/`FISHERINV`; `FORECAST.ETS*`;
    `GEOMEAN`/`HARMEAN`/`TRIMMEAN`/`SKEW`/`SKEW.P`/`KURT`/`STANDARDIZE`/
    `PERCENTRANK.INC`/`PERCENTRANK.EXC`/`FREQUENCY`/`STEYX`; regression
    `LINEST`/`LOGEST`/`TREND`/`GROWTH`; pre-2010 aliases (`STDEV`, `STDEVP`,
    `VAR`, `VARP`, `MODE`, `RANK`, `PERCENTILE`, `QUARTILE`, `PERCENTRANK`,
    `COVAR`, `FORECAST`, `NORMDIST`, `NORMINV`, `NORMSDIST`, `NORMSINV`,
    `TDIST`, `TINV`, `FDIST`, `FINV`, `CHIDIST`, `CHIINV`, `BINOMDIST`,
    `CRITBINOM`, `POISSON`, `EXPONDIST`, `WEIBULL`, `LOGNORMDIST`, `LOGINV`,
    `GAMMADIST`, `GAMMAINV`, `HYPGEOMDIST`, `NEGBINOMDIST`, `BETADIST`,
    `BETAINV`, `CONFIDENCE`) and A-variants (`STDEVA`/`STDEVPA`/`VARA`/`VARPA`).
  - **Math, trig, and matrix** — `SUMSQ`, `SUMX2MY2`, `SUMX2PY2`, `SUMXMY2`,
    `SERIESSUM`, `SQRTPI`, `MULTINOMIAL`, `COMBINA`, `PERMUTATIONA`;
    `ASINH`/`ACOSH`/`ATANH`, `ACOT`/`ACOTH`, `ASEC`/`ASECH`, `COT`/`COTH`,
    `SEC`/`SECH`, `CSC`/`CSCH`; `ISO.CEILING`, `CEILING.PRECISE`,
    `FLOOR.PRECISE`; `MDETERM`, `MINVERSE`.
  - **Financial** — `PRICE`, `YIELD`, `PRICEMAT`, `YIELDMAT`, `DURATION`,
    `MDURATION`, `ACCRINT`, `ACCRINTM`, `AMORDEGRC`, `AMORLINC`, coupon
    schedule functions (`COUPDAYS`/`COUPDAYBS`/`COUPDAYSNC`/`COUPNCD`/
    `COUPNUM`/`COUPPCD`), odd-period `ODDFPRICE`/`ODDFYIELD`/`ODDLPRICE`/
    `ODDLYIELD`, `TBILLEQ`/`TBILLPRICE`/`TBILLYIELD`, `CUMIPMT`/`CUMPRINC`/
    `ISPMT`, `PDURATION`/`RRI`/`FVSCHEDULE`, and `STOCKHISTORY`.
  - **Text/web and modern data** — `WEBSERVICE`, `FILTERXML`, `ENCODEURL`,
    `BAHTTEXT`, `PHONETIC`, `ASC`/`DBCS`/`JIS`, byte variants
    (`LEFTB`/`RIGHTB`/`MIDB`/`LENB`/`REPLACEB`/`FINDB`/`SEARCHB`),
    `EPOCHTODATE`; `ANCHORARRAY`, `TRIMRANGE`, `FIELDVALUE`, `PY`, `CALL`,
    `REGISTER`/`REGISTER.ID`, `CUBE*`, and `EUROCONVERT`.
- **Host resolver routing** — `STOCKHISTORY`, `WEBSERVICE`, `PY`, and the
  `CUBE*` family route through `formula.ExternalResolver` when installed and
  return `#CONNECT!`/`#BLOCKED!` otherwise.
- **Parity hardening** — `AMORDEGRC` now matches Excel's coefficient/life
  period selection, prorated first-period day counts (including leap-February
  and 30/360 rules), final two-period split, and 15-significant-digit
  rounding; validated against Excel-derived period series. Added
  `formula/testdata/breadth_golden.json` (224 reference-derived parity cases)
  covering the new families; the file is automatically included by
  `tools/oracle emit` for promotion to desktop-VM ground truth.
- **Tests/docs** — added 7 test functions (425 total across 125 test files),
  `_xlfn.` prefix metadata, and documentation for the new families, golden
  fixture, and documented approximation boundaries.

## [1.9.0] - 2026-12-19

### Added

- **AutoFilter & table extras** — `AutoFilter`/`AutoFilterColumn` models with
  `SetAutoFilter`/`DeleteAutoFilter`/`AutoFilter`/`AutoFilters`,
  `EvaluateAutoFilter`/`EvaluateAutoFilterSpec` (workbook and snapshot),
  `ApplyAutoFilter`/`ClearAutoFilter` hidden-row materialization, and `.xlsx`
  worksheet/table `<autoFilter>` round-trip (list and custom filters; unsupported
  filters preserved verbatim). Tables gained `CalculatedColumns` (fill blank
  cells, auto-fill on `AppendTableRow`, reject explicit edits, write
  `<calculatedColumnFormula>`) and `TableStyle` (`tableStyleInfo`).
- **Comments, hyperlinks & rich text authoring** — `Comment` APIs
  (`SetComment`/`DeleteComment`/`Comment`/`Comments`) with `.xlsx` comments and
  VML drawing generation/parsing; `Hyperlink` APIs with external/internal
  targets, tooltip/display, and `.xlsx` relationship reuse; `SetCellRichRuns`/
  `CellRichRuns` structured rich-text authoring (bold/italic/underline/strike,
  font/size/color). All participate in undo/redo, `.calcbin`, snapshots, and
  row/column/sheet structural remapping.
- **Layout & print fidelity** — `SheetMeta` outline levels/collapsed flags for
  rows/columns, hidden gridlines, and zoom; `PageSetup`/`PageMargins` with
  orientation, paper size, scale, fit-to-page, print centering/gridlines/
  headings, headers/footers, print areas, print title rows/columns, and margins;
  `.xlsx` round-trip for `<sheetViews>`, row/column outline attributes,
  `<printOptions>`, `<pageMargins>`, `<pageSetup>`, `<headerFooter>`,
  `<sheetPr><pageSetUpPr>`, and `_xlnm.Print_Area`/`_xlnm.Print_Titles`
  defined names.
- **Chart authoring & pivot layout export** — `Chart`/`ChartSeries` models with
  `SetChart`/`DeleteChart`/`Chart`/`Charts` writing drawing anchors, chart XML
  (column/bar/line/pie, titles, categories, series references), drawing/chart
  relationships, and content types; authored charts round-trip via a chart
  marker. Pivot tables with a worksheet `Source` now write pivot table, cache
  definition, cache records, and relationship parts plus workbook `pivotCaches`
  entries.
- **Formula parity pack** — added 29 built-ins (registered functions now total
  **307**): database functions (`DSUM`, `DAVERAGE`, `DCOUNT`, `DCOUNTA`,
  `DGET`, `DMAX`, `DMIN`, `DPRODUCT`, `DSTDEV`, `DSTDEVP`, `DVAR`, `DVARP`);
  modern aggregation/helpers (`PERCENTOF`, `REGEXTEST`, `GROUPBY`, `PIVOTBY`);
  text/number conversion (`ROMAN`, `ARABIC`, `BASE`, `DECIMAL`, `FIXED`,
  `DOLLAR`); and financial functions (`DOLLARDE`, `DOLLARFR`, `DISC`,
  `PRICEDISC`, `YIELDDISC`, `INTRATE`, `RECEIVED`).
- **Tests/docs** — added 15 test functions (418 total across 124 test files);
  updated documentation.

## [1.8.0] - 2026-12-19

### Added

- **Table workflow & schema** — `Table` gained optional `PrimaryKey`,
  `RequiredColumns`, and `ColumnTypes` (`text`/`number`/`bool`/`date`);
  `ValidateTable` reports row-major constraint issues (also on snapshots).
  Added `AppendTableRow`, `UpdateTableRow`, `DeleteTableRow`, and
  `TableRowValues`, with automatic table expansion, totals-row insertion,
  relationship-backed foreign-key validation, protected-range enforcement,
  and undo/redo. `ValidateTableRelationships` checks all relationships
  referencing a table.
- **Reporting output** — `WriteJoinToSheet`, `WriteReportToSheet`, and
  `MaterializePivot` write datasets/pivots into sheets; `DrillReport` and
  `DrillPivot` return underlying records for a report/pivot group; reports
  gained `ReportMeasure.ShowAs` (`percentOfTotal`, `runningTotal`) and
  `ReportSpec.TotalRow`/`TotalLabel`. Added CSV/JSON export:
  `WriteJoinCSV`/`WriteReportCSV`/`WriteTableCSV`/`WriteRangeCSV` and
  `WriteJoinJSON`/`WriteReportJSON`/`WriteTableJSON`.
- **OOXML authoring fidelity** — engine-modeled conditional formatting and
  protected ranges now read/write `<conditionalFormatting>` (including
  differential-format `dxfs` in `styles.xml`) and `<protectedRanges>` while
  preserving unsupported rules verbatim. Added `CellStyleSpec` and
  `SetCellStyleSpec`/`StyleSpec`/`StyleSpecAt` for authoring fonts, solid
  fills, borders, alignment, wrap text, and number formats; `.xlsx` writes
  modeled styles and dxfs by augmenting the stylesheet without rewriting
  imported content. `ApplyFilterView`/`ClearFilterView` materialize filter
  visibility into hidden rows.
- **Tests/docs** — added 7 test functions (403 total across 115 test files);
  updated documentation.

## [1.7.0] - 2026-12-19

### Added

- **Relationships** — `Relationship` model linking defined tables by key
  (`FromTable`/`FromColumn` → `ToTable`/`ToColumn`) with cardinality metadata;
  `SetRelationship`/`DeleteRelationship`/`Relationship`/`Relationships`,
  `Related` lookup (workbook and snapshot), `ValidateRelationship` referential
  integrity checks, and formula support via `=RELATED(relationship, key,
  column)`. Relationships are undoable and persist in `.calcbin`.
- **Table joins** — `JoinSpec`/`JoinType`/`JoinColumn`/`JoinResult` with
  inner/left/right/full joins, hash execution, selected/aliased columns, and
  chained joins over saved joins for multi-table joins. APIs:
  `SetJoin`/`DeleteJoin`/`Join`/`Joins`, `EvaluateJoin`/`EvaluateJoinSpec`,
  `EvaluateJoinSource`, and snapshot equivalents. Formula support via
  `=TABLEJOIN(join_name, [include_header], [column, ...])`. Joins are undoable
  and persist in `.calcbin`.
- **Multi-table pivot sources** — `PivotSource.Join` allows `RefreshPivot`/
  `RefreshPivots` and `PivotGrid`/`GETPIVOTDATA` to use a saved join or table
  dataset (including calculated fields) instead of only a sheet rectangle.
- **Reports** — `ReportSpec`/`ReportMeasure`/`ReportFilter`/`ReportSort`/
  `ReportResult` with grouped aggregation, filtering, sorting, and limits over
  joined or base-table sources. APIs: `SetReport`/`DeleteReport`/`Report`/
  `Reports`, `EvaluateReport`/`EvaluateReportSpec`, and snapshot equivalents;
  saved reports persist in `.calcbin` and are undoable.
- **Built-ins** — added `RELATED` and `TABLEJOIN` (registered functions now
  total **278**).
- **Tests/docs** — added 3 test functions (396 total across 111 test files);
  updated tutorial and documentation.

## [1.6.0] - 2026-12-19

### Added

- **Google Sheets compatibility pack** — added 30 built-ins: `REGEXMATCH`,
  `REGEXEXTRACT`, `REGEXREPLACE`; `ARRAYFORMULA`, `ARRAY_CONSTRAIN`;
  `FLATTEN`, `SPLIT`, `JOIN`, `SORTN`, `COUNTUNIQUE`, `COUNTUNIQUEIFS`,
  `AVERAGE.WEIGHTED`; `TO_TEXT`, `TO_PURE_NUMBER`, `TO_PERCENT`,
  `TO_DOLLARS`, `TO_DATE`, `ISEMAIL`, `ISURL`; `QUERY` (SELECT/WHERE/GROUP BY/
  PIVOT/ORDER BY/LIMIT/OFFSET/LABEL/FORMAT subset); external-data functions
  `IMPORTDATA`, `IMPORTHTML`, `IMPORTXML`, `IMPORTFEED`, `IMPORTRANGE`,
  `GOOGLEFINANCE`, `GOOGLETRANSLATE`, `DETECTLANGUAGE`; and render-hint
  functions `IMAGE`/`SPARKLINE`. Registered functions now total **276**.
- **Named functions** — `NamedFunction` metadata (description, help URL,
  parameters), `SetNamedFunction`/`NamedFunctions`/`NamedFunction`/
  `DeleteNamedFunction`, workbook-scoped LAMBDA installation, `.calcbin`
  persistence, and OOXML `comment` round-trip.
- **Sheet models and evaluation** — data validation
  (`DataValidation`, `SetDataValidation`, `ValidateCell`/`ValidateValue`),
  conditional formatting (`ConditionalFormat`, `ConditionalStyleAt`,
  `ConditionalStyles`, color scales and data bars), protected ranges
  (`ProtectedRange`, `SetProtectedRange`, actor-based enforcement with
  `ErrRangeProtected`), filter/filter views (`FilterView`, `EvaluateFilterView`,
  table-scoped filters), and pivot source refresh with calculated fields and
  `PivotGrid` computation.
- **External data and extension hooks** — `formula.ExternalResolver` /
  `Workbook.SetExternalResolver` with `ValueSpec` transport values,
  `InvalidateExternalData`, public `formula.RegisterFunction` custom-function
  hook, and automatic render-hint capture in sequential/worker/cyclic
  evaluation.
- **Persistence** — `.calcbin` now persists named functions, data validations,
  conditional formats, protected ranges, filter views, pivot sources/calculated
  fields, and render hints. `.xlsx` reads/writes data validations and named
  function descriptions while preserving conditional formatting/protection
  parts verbatim.
- **Tests/docs** — added 25 test functions (393 total across 110 test files),
  updated the tutorial and project documentation.

## [1.5.0] - 2026-12-19

### Added

- **Serialization-friendly patch/viewport API** — added `CellValueData`,
  `CellUpdate`, `PatchUpdate`, and `DisplayCell` JSON-ready DTOs;
  `Workbook.EncodePatch`/`Snapshot.EncodePatch` resolve interned strings and
  error literals; `Workbook.ViewportCells`/`Snapshot.ViewportCells` return
  sparse row-major formatted cells for visible ranges; `pkg/format` display
  metadata structs (`FormatColor`, `SectionMeta`, `FormatMeta`,
  `DisplayResult`) now carry JSON tags.
- **Benchmark sign-off harness** — added `tools/benchsignoff`, which pins
  `GOMAXPROCS` (default 6), runs configurable multi-trial benchmark suites,
  parses standard/custom metrics into min/median/mean/max, checks §12.2 and
  Production Readiness targets on the worst trial, records hardware/governor/
  thermal context, and supports text/JSON/report-file output.
- **Optional columnar analytics package** — added zero-dependency `columnar`
  with immutable nullable typed columns (float64/bool/string), builders,
  validity bitmasks, accessors/statistics, `Select`/`Filter`/`Take`/`SortBy`,
  and `GroupBy` (`AggCount`/`AggSum`/`AggMin`/`AggMax`/`AggMean`); added
  `Snapshot.ColumnarTable` (range type inference) and
  `Snapshot.ColumnarTableFromTable` (Excel table data rows) bridges.
- **Real-world `.xlsx` corpus** — added 21 Apache POI workbooks (Apache-2.0,
  listed in `xlsx/testdata/corpus_real/SOURCES.json`) covering charts/chart
  sheets, pivot tables, tables, comments, validations, shared formulas,
  Unicode sheet names, and dynamic arrays, plus `TestRealWorldCorpusRoundTrip`
  (two-pass round-trip idempotence; requires 10+ files).
- **Desktop Excel reopen verification** — added `tools/oracle/reopen.ps1`,
  `tools/oracle/reopen.sh`, and `tools/oracle export`/`reopen-check` commands to
  round-trip the 12 synthetic + 21 real-world corpus workbooks and open each in
  desktop Excel via the WinApps/FreeRDP RemoteApp; all 33 reopen cleanly on
  Excel 16.0 build 20625.
- **Supporting docs** — added `CONTRIBUTING.md` (including the built-in
  function checklist, golden-oracle and corpus workflows) and consolidated the
  documentation set under `docs/` (`PROJECT_SPECIFICATIONS.md`,
  `ARCHITECTURE_AND_STRUCTURE.md`, `IMPLEMENTATION_PLAN.md`, `TEST_PLAN.md`,
  `PROJECT_DOCUMENTATION.md`); removed legacy root/docs design files and now
  track `docs/`; added package comments for `cell`, `formula`, and `storage`,
  and Godoc for exported `String` methods.

### Fixed

- **OOXML round-trip/openability fixes** — emit row elements for row heights
  even when a row has no cells; preserve worksheet/workbook root namespace
  attributes (`xmlns:*`, `mc:Ignorable`); order workbook and worksheet children
  into OOXML schema order while preserving raw elements (`workbookPr`
  attributes kept with `date1904` synchronized); handle chart sheets via
  preserved relationship IDs/parts; resolve all relative workbook relationship
  targets under `xl/` and match ZIP part names case-insensitively.
- **Dynamic-array serialization** — blocked spills and dynamic `#CALC!` results
  are now written as dynamic-array formulas (`cm`/XLDAPR metadata, single-cell
  `t="array"` ref, cached `#VALUE!` matching Excel's own encoding) with the
  correct `/sheetMetadata` relationship type instead of `/metadata`; added
  `TestRoundTripBlockedSpillAndCalcError`.

### Added (post-1.4.1 gap closure and follow-ups)

- **Formula transposition on paste** — `formula.TransposeFormula` rewrites
  relative references across swapped row/column axes (transposing ranges and
  whole row/column references, keeping absolute references fixed), and
  `PasteSpecial` now supports `Transpose` together with `Formulas`.
- **OOXML data-table round-trip** — worksheets now read and write
  `<f t="dataTable">` (`ref`, `dt2D`, `dtr`, `r1`/`r2`) and map it to engine
  `DataTable` metadata.
- **Scenario persistence** — `Scenario` gained `Comment`, `User`, `Locked`, and
  `Hidden`; named scenarios persist in `.calcbin` and `.xlsx`
  `<scenarios>`/`<scenario>`/`<inputCells>` blocks.
- **Protection password hashes** — added `PasswordHash` (legacy 16-bit and
  modern algorithm/salt/spin verification), sheet/workbook protection hash
  round-trip in `.xlsx` and `.calcbin`, and APIs
  `SetSheetProtectionPassword`/`SetSheetProtectionHash`/`VerifySheetPassword`,
  `SetWorkbookStructurePassword`/`SetWorkbookStructureHash`/
  `VerifyWorkbookStructurePassword`.
- **`GETPIVOTDATA` and read-only pivot models** — added the 246th built-in
  `GETPIVOTDATA` with `formula.PivotResolver`/`VM.SetPivots`, engine
  `PivotTable`/`PivotDataField`/`PivotRecord` models
  (`SetPivotTable`/`PivotTable`/`PivotTables`/`Snapshot.PivotTable`) supporting
  name or anchor lookup, field/item filters, and
  sum/count/countNums/average/min/max/product/var/varp/stddev/stddevp
  aggregations; `.xlsx` reads pivot caches/definitions into models (pivot parts
  still pass through verbatim) and `.calcbin` persists models.
- **Full incremental recalculation for dynamic/volatile workbooks** — volatile
  and dynamic formulas (`RAND`/`RANDBETWEEN`/`RANDARRAY`/`NOW`/`TODAY`/
  `OFFSET`/`INDIRECT`) are tracked in the reverse precedence index and always
  marked dirty in the closure instead of forcing a full workbook wave;
  spill/CSE/data-table footprint readers/owners, inner formula cells,
  overlapping CSE anchors, blocked spill anchors (retried each dirty closure),
  and data-table row/column margin reads (attached to the corner formula)
  participate in closures; partial
  waves evaluate the full static schedule filtered to dirty nodes (and
  dynamic-edge rebuilds tie-break by full static rank) and roll back/retry
  with newly affected readers when spill footprints change;
  footprint metadata changes invalidate the dep index; deferred data-table work
  flushes on explicit `Calculate`.
- **Per-permission protection options and workbook lock flags** — added
  `SheetProtectionOptions`/`DefaultSheetProtectionOptions` (OOXML prohibition
  semantics for objects, scenarios, formatting, insert/delete, selection, sort,
  autoFilter, pivot tables), `SetSheetProtectionOptions`/`SheetProtectionOptions`
  (workbook and snapshot), and `SetWorkbookProtectionOptions`/
  `WorkbookProtectionOptions` for `lockStructure`/`lockWindows`/`lockRevision`;
  all round-trip through `.xlsx` and `.calcbin`.

### Changed

- **Prod-ready release gate lowered to 6-core/14 GB** — the reference
  hardware envelope for §12.2 benchmark sign-off is now 6 cores / 14 GB at
  `GOMAXPROCS=6` (previously 8 cores / 16 GB at `GOMAXPROCS=8`);
  `tools/benchsignoff` now defaults to `-gomaxprocs 6`, and historical
  8-core/16 GB measurements are labeled as historical in the docs.

## [1.4.1] - 2026-12-18

### Added

- **Excel desktop-VM golden oracle** — added `tools/oracle` (`main.go`,
  `oracle.ps1`, `run.sh`) to evaluate the golden corpus in desktop Microsoft
  Excel through WinApps/FreeRDP RemoteApp and PowerShell COM (`Formula2`,
  `CalculateFullRebuild`) and merge `.Value2`/error/text results back into
  `formula/testdata/*_golden.json`. Regenerated all **648 cases across 14
  fixtures** from Excel 16.0 build 20625 (`source: desktop-vm`,
  `excelVersion`, `locale: en-US`); doubles now carry Excel's exact IEEE
  values, the stale LibreOffice `argumentSeparator`/`excluded` notes are
  removed, and the `RANK.AVG` fixture uses the `H1:H4` duplicate layout range
  because Excel rejects array constants for the `ref` argument. Also ran a
  clean 1-hour `FuzzFormulaEngine` campaign (31,087,949 executions) and
  `GOMAXPROCS=8` benchmarks (`LinearChain_100k` 20.2 ms, `FanOut_100k`
  11.8 ms, `ColumnarSum_1M` 1.25 ms).

### Fixed

- **Excel-oracle parity fixes** — `POWER(0,0)` (and `0^0`) now returns
  `#NUM!` instead of `1`; `INDEX(reference,0,col)` / `INDEX(reference,row,0)`
  return a whole-column/whole-row reference (recorded as a dynamic dependency)
  and `INDEX(array,0,col)` returns the column/row sub-array instead of
  `#VALUE!`, matching Excel's dynamic-array semantics.

## [1.4.0] - 2026-12-18

### Added

- **v4 full spec** — two-tier `storage.TransientSlab`/`DurableSlab` with
  visited-set `CopyPromoteHandle`/`SlabPromoter` (VM arrays and lambda
  closures live in the per-run transient slab; committed spill `ArrayMatrix`
  handles allocate durable slots), undo/redo pin sets
  (`PreSlabPins`/`PostSlabPins`) with redo-tail reclamation, and
  `formula.CopyPromoteArrayHandle`; `storage.ColumnSegment` promotion of
  numeric/empty vertical runs, non-numeric split/demotion, spill-blocking,
  structural row/column/sheet re-indexing, copy-on-write snapshot
  descriptors, segment-backed `RangeStats`/`ScanRange` loops, and
  `engine.RangeView`/`RangeBlock`/`ForEachBlock` with `BlockColumnSegment`/
  `BlockTileSpan` and `SegOffset` invariants; lock-free per-worker
  work-stealing chunk queues and small-layer sequential merging; and
  `WorkerSteals`/`AllocBytesPerRecalc` populated in `EngineStats`. §12.2
  targets now met locally: `BenchmarkLinearChain_100k` ~19–21 ms (<25 ms),
  `BenchmarkFanOut_100k` ~11–12 ms (<20 ms), `BenchmarkColumnarSum_1M`
  ~1.2 ms (<5 ms). Added tests for slab copy-promotion, segments,
  `RangeView.ForEachBlock`, durable spill pinning/reclamation, work stealing,
  and stats plumbing. `Calculate` now publishes snapshots on demand via
  `PublishSnapshot` while previously published snapshots remain immutable
  through tile/segment copy-on-write (previously each wave copied full tile
  and formula maps and marked every tile shared).
- **Golden corpus expansion & function parity** — expanded the LibreOffice
  differential-smoke golden fixtures from 166 to **648 cases across 14 JSON
  fixtures** (math, stats, criteria, text, date/time, lookup, financial, and
  info/logical families) with `TestGoldenCorpusSize` enforcing the 500+ case
  gate. Added `QUOTIENT`, `EVEN`, `ODD`, `FACTDOUBLE`, `COMBIN`, `PERMUT`,
  `RADIANS`, `DEGREES`, `SIN`/`COS`/`TAN`/`ASIN`/`ACOS`/`ATAN`/`ATAN2`/
  `SINH`/`COSH`/`TANH`, `AVEDEV`, `DEVSQ`, and `LOOKUP` (vector and array
  forms), bringing the registry to 245 functions. Fixed `YEARFRAC` basis 1 to
  average every calendar year spanned inclusive, allowed `LEFT`/`RIGHT` to
  omit `num_chars` (default 1), and made `INDEX` accept a `0` row/column index
  on single-row/single-column references. Added a `SheetResolver` to the
  golden runner's `mapSource` so sheet-qualified `INDIRECT` fixtures resolve.
- **Prod-ready hardening** — added engine `FuzzFormulaEngine` driving random
  formula/edit/spill/undo/redo sequences on a 1-worker and an 8-worker workbook
  with outcome/state equality, fixed-seed RNG/clock reproducibility, and
  incremental-vs-cold recalculation parity (the parse/eval target was renamed
  `FuzzFormulaParseEval`); a 1,522,613-execution fuzz campaign completed with
  zero panics or invariant violations. Added a 12-file LibreOffice 24.2
  generated `.xlsx` corpus under `xlsx/testdata/corpus/` with
  `TestCorpusRoundTrip` (two-pass idempotence) and opt-in
  `TestCorpusLibreOfficeReopen` (`CALC_XLSX_CORPUS_REOPEN=1`). Added the
  remaining Production Readiness blocker benchmarks: `BenchmarkCellValueAlloc`,
  `BenchmarkTileGet`, `BenchmarkObjSlabAlloc`,
  `BenchmarkCancellationLatency`, `BenchmarkMemory_1M`,
  `BenchmarkUndoRedoStackTruncation`, and `BenchmarkInternerGrowth`; measured
  ~18.03 MB live heap and 0.02 ms GC pause for a dense 1M-cell workbook,
  ~11–43 µs average cancellation latency, ~80 KB interned bytes under a 128 KB
  ceiling across 1M formula edits, and ~264 KB heap growth over 10k
  edit/undo/edit cycles.
- **UX-5 large workbook & hardening** — worksheet XML is now decoded with a
  streaming `encoding/xml` token reader (`xlsx/stream.go`) instead of a full
  worksheet DOM: pass one collects sheet metadata, shared-formula masters,
  dynamic-array anchors, and table parts while skipping values, and pass two
  applies rows/cells; unknown sheet child elements are collected from the same
  ZIP read and table parts are registered without re-reading or re-unmarshaling
  the worksheet. The writer now compresses translation-equivalent formula runs
  along rows or columns into size-gated `t="shared"` master/slave groups
  (`xlsx/shared.go`), excluding array/opaque formulas and verifying round-trip
  translation before emitting. Added fuzz targets `FuzzFormulaEngine`,
  `FuzzStreamWorksheet`, `FuzzOOXMLTextRoundTrip`, and `FuzzReadArchive`, plus a
  3,000-row streaming test, shared-formula compression tests, short-formula
  non-compression check, and malformed-XML rejection test.
- **UX-4 formatting & analysis** — structured display-format metadata
  (`format.FormatMeta`, `SectionMeta`, `FormatColor`, `DisplayResult`,
  `CompileFormat`/`CompileFormatCached`, `DisplayNumber`/`DisplayText`) covering
  colors, conditional-section conditions, accounting `_` padding, and `*` fill;
  engine `Workbook.Display`/`Snapshot.Display` (and `DisplayWithOptions`) return
  rendered text plus selected-section metadata and support locale
  `Decimal`/`Thousands` separators for currency/number grouping. Added a
  bounded compiled-format LRU cache (default 256 entries, configurable,
  stats/clear APIs) and calendar systems: arithmetic Hijri (`[$-1070000]`),
  Thai Buddhist (`[$-41E]`), and Japanese era parity for `[$-411]`/explicit
  `CalendarJapanese`, with `Locale.Calendar`, `Thai`, and `Hijri` locale tables.
  What-if analysis gained `GoalSeekWithOptions` (tolerance, iterations, initial
  step, expansion bound, explicit derivative-free brackets), 1D/2D data tables
  (`DataTable`, `SetDataTable`/`DeleteDataTable`/`DataTables`, `=TABLE(...)`
  detection in `SetArrayFormula`, body evaluation through an overlay evaluator,
  `CalcAutoExceptTables` deferral until `RecalculateTables`/explicit
  `Calculate`, structural-edit shifts, `.calcbin` round-trip), and named
  scenarios (`Scenario`, `SetScenario`/`DeleteScenario`/`Scenarios`,
  `EvaluateScenario`/`ApplyScenario`/`EvaluateScenarios`) evaluated on
  copy-on-write state with restoration.
- **UX-3 formula parity & diagnostics** — whole-column/whole-row references
  (`A:A`, `1:1`, `$A:$C`, `Sheet2!1:3`) across parsing, compilation,
  evaluation, `ShiftFormula`, structural/cross-sheet rewriting, `INDIRECT`,
  and A1↔R1C1 translation (`ToR1C1`/`FromR1C1` row/column shorthand
  `C1`/`R1`/`C1:C3`/`R1:R3`). Parenthesized union references
  (`(A1:A2,B1:B2)`) make `AREAS` multi-area aware and feed iteration-based
  functions; `CELL("filename")` reports `path\[workbook]Sheet` through
  `Workbook.SetFileName`/`FileName`/`SheetName` (and `xlsx.Open`), and
  `CELL("format")` now classifies date/time formats as `D1`–`D9`. Formula parse
  errors are `*formula.ParseError` values carrying `Message`, `Source`, `Pos`,
  `Line`, `Col`, and `Context`. New diagnostics APIs: `Workbook.Precedents`,
  `Workbook.Dependents`, and `Workbook.SpillBlocker`/
  `Snapshot.SpillBlocker` (reporting the cell blocking a `#SPILL!` anchor).
  Locale tables gained `InputLocale.ErrorAliases` for localized error literals
  (`#WERT!`, `#BEZUG!`, `#NV`, `#VALEUR!`, `#NOM?`, `#NOMBRE!`, …),
  expanded German/French function aliases, and localized error round-tripping
  in `TranslateLocalized`/`ToLocalized`.
- **UX-2 editing & clipboard primitives** — `PasteSpecial` (`PasteOptions`:
  values, formulas, formats, column widths, transpose, skip blanks; presets
  `PasteAll`/`PasteValues`/`PasteFormats`/`PasteFormulas`), `ClearContents`,
  `ClearFormats`, `FillSeries` (`FillAuto`/`FillCopy`/`FillLinear`/`FillDays`/
  `FillWeekdays`/`FillMonths`/`FillYears`, formula pattern translation, month
  names, year/month/day series), `SortRange` (stable multi-key sort with blanks
  last and formula translation), and `FindAll`/`FindReplace` (case/whole-cell
  matching, value and formula-text modes with parse rollback). Cross-sheet
  `MoveRange` now rewrites references with qualified destination sheets and
  re-qualifies moved formulas' external references
  (`formula.RewriteMoveTo`/`RewriteMovedFormula`). Grouped undo commands
  (`BeginUndoGroup`/`EndUndoGroup`/`InUndoGroup`) and an optional undo depth
  cap (`SetUndoDepthLimit`/`UndoDepthLimit`) were added; paste/fill/clear/sort/
  replace commands use user-facing names (`Paste`, `Fill`, `Clear`, `Sort`,
  `Replace`). Editing semantics now cover merged cells (`MergeCells`/
  `UnmergeCells`, writes to any merged cell redirect to the anchor),
  sheet visibility (`SetSheetVisibility`: visible/hidden/veryHidden with at
  least one visible sheet), hidden rows/columns (`SetRowHidden`/`SetColHidden`,
  shifted by structural edits, feeding new `SUBTOTAL` nested-subtotal and
  `AGGREGATE` hidden-row option semantics), and protection flags
  (`SetSheetProtected`/`SetWorkbookStructureProtected`, returning
  `ErrSheetProtected`/`ErrWorkbookProtected`). New metadata round-trips through
  `.xlsx` (`state`, `hidden`, `sheetProtection`, `workbookProtection`) and
  `.calcbin`.
- **UX-1 recalculation architecture** — incremental dirty-set recalculation
  with a lazily built reverse precedence index (`cellReaders`, tile-bucketed
  range readers, defined-name/structured-ref/lambda expansion), conservative
  dirty-closure propagation, and full-wave fallback for volatile/dynamic
  (`RAND`/`RANDBETWEEN`/`RANDARRAY`/`NOW`/`TODAY`/`OFFSET`/`INDIRECT`) formulas
  and array/spill/CSE workbooks (`Program.Volatile` compile-time marking).
  New `CalcMode` (`CalcManual` default, `CalcAuto`, `CalcAutoExceptTables`) with
  `SetCalcMode`/`CalcMode`, `BeginBatch`/`CommitBatch`/`BatchDepth` coalescing,
  `RecalculateTables`, and live `EngineStats.PendingDirtyCount`. New
  `SetPrecisionAsDisplayed`/`PrecisionAsDisplayed` rounds numeric inputs and
  formula/spill results to the cell's displayed precision via
  `format.RoundToFormat` (percent/scale aware), persists in `.calcbin`, and
  reads/writes xlsx `<calcPr precisionAsDisplayed="1">`. Repeat `Calculate` calls
  with no pending dirty work are no-op waves that still advance the epoch.
- **UX-0 fidelity foundations** — unsupported `.xlsx` formulas are preserved as
  opaque formulas (`Workbook.SetOpaqueFormula(coord, text, cached)`,
  `Snapshot.OpaqueFormulas`) with cached values instead of being replaced by
  values; `FormulaText`/`FORMULATEXT`/`ISFORMULA` recognize them, and
  structural edits/copy/move/undo/redo/`.calcbin` carry them (best-effort
  reference rewriting when the lexer can parse the text). Rich-text string runs
  (`<r><rPr>…`) from shared strings and inline strings are preserved per cell
  (`SetCellRichText`/`CellRichText`, `Snapshot.RichText`) and written back
  verbatim, with overwrites clearing metadata. Original table XML is retained
  in `PackageExtras.TableXML` and written back with `id`/`ref`/`name`/
  `displayName`/header/totals attributes patched from the live table (preserving
  table styles, AutoFilter state, and calculated-column formulas), falling back
  to generated XML only when the column model changes.
- **Structural edits** — transactional `Workbook.InsertRows`, `DeleteRows`,
  `InsertCols`, `DeleteCols`, and `DeleteSheet`. Cells, formulas, styles,
  merges, column widths, row heights, freeze panes, tables, CSE footprints, and
  defined names are shifted; formulas and name bodies are rewritten through new
  `formula.RewriteInsert`/`RewriteDelete`/`RewriteDeleteSheet` token-level
  rewriters (relative and absolute references move, deleted references become
  `#REF!`, ranges shrink/expand, and `#` spill operators collapse with
  `#REF!`); spill footprints re-spill through automatic recalculation.
- **Copy/paste & cut/paste** — `CopyRange` translates relative references with
  `formula.ShiftFormula` (preserving `$` markers/sheet qualifiers) and copies
  styles; `MoveRange` moves cells and rewrites all workbook precedents via
  `formula.RewriteMove`. Both reject writes into active spill ghosts with
  `ErrSpillProtected` and recalculate transactionally.
- **Undo/redo** — copy-on-write `EditCommand` history (`Undo`, `Redo`,
  `CanUndo`, `CanRedo`, `UndoDepth`, `LastCommand`, `ClearHistory`,
  `SetUndoEnabled`/`UndoEnabled`) with `PrePins`/`PostPins` spill/CSE anchors.
  Single-cell edits store sparse deltas; structural edits/goal seek snapshot
  full mutable state with shared tiles cloned on write. New edits truncate and
  release the redo tail. Undo/redo restore state and recalculate.
- **Goal seek** — `Workbook.GoalSeek(target, goal, changing)` runs Brent's
  method with outward bracket expansion around the current input (100
  iterations, 1e-7 tolerance), commits the solved input and recalculation, and
  restores the pre-solve state on `ErrGoalSeekNoRoot` or other errors.
- **Telemetry & patch metadata** — `Patch`/`RecalcPatch` now carry
  `SchemaVersion`, `Epoch`, `DurationNs`, `DirtyCount`, and `EvalCount`; new
  `EngineStats`/`SheetCalcStats` (`Workbook.Stats()`) report dirty nodes,
  evaluation count, lookup-cache hits, max SCC size, passes, workers, spill
  anchors, timing, and cancellation state. `VM.LookupCacheHits` exposes
  per-wave lookup hash hits.
- **`.calcbin` snapshot cache** — `MarshalCalcBin`/`UnmarshalCalcBin` plus
  `SaveCalcBin`/`OpenCalcBin` serialize sheets, cells, formulas, styles,
  layout metadata, names, tables, spills/CSE footprints, settings, and package
  extras behind a header carrying magic, format version, cell-value layout
  version, `MaxArrayCells`, `formula.FuncTableHash()`, and a SHA-256 payload
  checksum (`ErrCalcBinVersion`, `ErrCalcBinCorrupt`).
- **`.xlsx` fidelity upgrades** — `_xHHHH_` decode/encode (including literal
  `_x005F_` escapes) across shared/inline/`t="str"` strings, formulas, and
  defined names; `xml:space="preserve"` whitespace preservation; future-function
  prefix restoration on write via `formula.RestoreFuturePrefixes` (no double
  prefixes); `calcChain.xml` omission; and `engine.PackageExtras` passthrough
  of unknown ZIP parts, content-type defaults/overrides, root/workbook/sheet
  relationships (keeping IDs and `TargetMode`), and raw unknown
  worksheet/workbook XML elements (`conditionalFormatting`, `dataValidations`,
  `hyperlinks`, `drawing`, `sheetPr`, `extLst`, …) with collision-free
  relationship ID allocation for generated tables.
- **Advanced date formatting** — LCID tag overrides (`[$-409]` English,
  `[$-407]` German, `[$-40C]` French, `[$-411]` Japanese, `[$-804]` Chinese
  Simplified, `[$-404]` Chinese Traditional, `[$-412]` Korean), CJK `aaa`/`aaaa`
  weekday tokens, Japanese Emperor Era formatting (`[$-1010411]ggge"年"m"月"d"日"`,
  Reiwa/Heisei/Showa/Taisho/Meiji) via `g`/`gg`/`ggg` and `e` tokens, new
  exported locales (`Japanese`, `Chinese`, `ChineseTraditional`, `Korean`), and
  `#VALUE!` from `TEXT()` for unsupported non-Gregorian calendars. `Locale`
  gains a `CJK` flag.
- **v5 tests** — `formula/rewrite_test.go` (insert/delete/move/sheet-delete
  rewrite, future prefixes, function-table hash),
  `formula/v5_format_test.go`, `engine/v5_structure_test.go` (structural
  edits, spills, sheet delete/undo, copy/move, undo/redo/truncation, goal
  seek), `engine/v5_stats_test.go` (stats/patch metadata, `.calcbin` round-trip
  and corruption/version checks), `pkg/format/v5_test.go` (CJK/locale/era), and
  `xlsx/v5_test.go` (ZIP passthrough, `_xHHHH_`, future prefixes, shared
  formulas with structural edits).
- **Iterative circular-reference solver** — `Workbook.SetIterative(enabled,
  maxIterations, maxChange)` / `Iterative()` (defaults 100 iterations, 0.001
  delta), xlsx `<calcPr iterate iterateCount iterateDelta>` round-tripping, and
  SCC convergence in sorted coordinate order from current cached values.
  Non-convergence sets every SCC member to `#NUM!`; non-iterative cyclic cells
  still become `0`.
- **Cooperative cancellation & rollback** — `Workbook.CalculateContext(ctx)`
  polls cancellation in the VM bytecode loop (every 1,024 instructions),
  tail-call loops, array lifting, and combinator loops; cancellation or mid-wave
  failure restores cell values, spill ghost masks/spill maps, and CSE maps to
  the pre-wave state while leaving the published snapshot untouched.
- **Deterministic MTC layer evaluation** — `Workbook.SetWorkers(n)` /
  `Workers()` (default `GOMAXPROCS(0)`), chunked worker pool for ready layers
  of 32+ independent cells, worker-private string interning with deterministic
  sorted coordinator canonicalization/commit, static graph and schedule caching,
  and closure-body (`Program.Lambdas`) precedent/footprint dependency
  discovery. 1-worker and 8-worker runs produce bit-for-bit identical patches
  including strings, `RAND`, and `NOW`.
- **Range scan & numeric fast paths** — `formula.RangeScanner` and
  `formula.RangeStatsSource` optional source interfaces implemented by the
  engine live source and snapshots; `eachCell` scans tiles directly and
  single-range `SUM`/`COUNT`/`AVERAGE`/`MIN`/`MAX` use tile-level numeric
  aggregation. Lazy RNG seeding avoids per-cell ChaCha8 setup.
- **v4 tests & benchmarks** — `engine/v4_test.go` (iterative convergence and
  non-convergence, cancellation rollback, pre-canceled context, range-stats
  parity, closure dependency ordering, worker determinism),
  `xlsx.TestIterativeSettingsRoundTrip`, and
  `BenchmarkLinearChain_100k` / `BenchmarkFanOut_100k` /
  `BenchmarkColumnarSum_1M`.
- **Dynamic arrays & spill lifecycle** — `VM.RunRaw` exposes top-level array
  results so the engine can spill them from their anchor into ghost cells
  tracked by tile `SpillGhostMask` bits. Spilled anchors store the top-left
  value and populate ghost cells; blocked anchors (non-empty cells, formula
  cells, out-of-bounds, or higher-priority spills) store `#SPILL!` and create
  no ghosts so would-be ghost cells stay `TypeEmpty`. Footprints clear on
  anchor overwrite, scalar results, or shrinking spills; ghost writes return
  `ErrSpillProtected`; snapshots expose `Spills`/`ArrayRefs`; spill-aware
  recalculation passes add dependency edges for formulas reading spilled cells.
- **Spill reference operator (`#`)** — `A1#` resolves a spill or CSE footprint
  through the new optional `formula.SpillResolver` interface, propagates
  `#SPILL!` from blocked anchors, and yields `#REF!` on non-array scalars.
- **CSE array formulas** — `Workbook.SetArrayFormula(coord, text, rows, cols)`
  stores legacy CSE footprints that distribute results atomically, fill
  unfilled cells with `#N/A`, and never spill; imported `.xlsx` `t="array"`
  formulas and saved dynamic-array anchors use this footprint envelope
  (`<f t="array" ref="...">`) so spilled ranges round-trip.
- **`LET` / `LAMBDA`** — compiler special forms with fresh lexical scopes
  (sequential evaluation, shadowing), capture-by-value closures, currying
  (`LAMBDA(x,y,x+y)(2)(3)`), bracketed optional parameters binding
  `TypeOmitted`, `ISOMITTED`, LET-bound and defined-name recursion, and
  postfix call chaining. Duplicate LAMBDA parameters fail at compile time.
- **Tail-call trampolining & recursion guards** — tail-position closure calls
  through `IF`/`IFS`/`SWITCH`/`CHOOSE`/`IFERROR`/`IFNA` and final `LET`
  expressions reuse the active frame without growing the Go stack; non-tail
  recursion is bounded by `MaxNestingDepth` and runaway tail loops by
  `MaxTailIterations` (`#NUM!`), with `REDUCE(0, SEQUENCE(100000), ...)`
  completing iteratively.
- **Array shaping functions** — `SEQUENCE`, `RANDARRAY`, `FILTER`, `SORT`,
  `SORTBY`, `UNIQUE`, `HSTACK`, `VSTACK`, `TOCOL`, `TOROW`, `WRAPCOLS`,
  `WRAPROWS`, `TAKE`, `DROP`, `EXPAND`, `CHOOSECOLS`, and `CHOOSEROWS` with
  `MaxArrayCells`/worksheet bounds checks, zero-dimension `#CALC!`, stable
  type-ordered sorting with errors last, and full-domain deduplication.
- **Text shaping functions** — `TEXTSPLIT`, `TEXTBEFORE`, `TEXTAFTER`,
  `VALUETOTEXT`, and `ARRAYTOTEXT` with string or array delimiters,
  ignore-empty/match-mode/instance options, `match_end`/`if_not_found`
  handling, and concise/strict format modes.
- **Higher-order combinators** — `MAP` (union-shape broadcasting), `REDUCE` and
  `SCAN` (omitted-initial seeding from the first element), `BYROW`/`BYCOL`
  (row/column slices with `#CALC!` on multi-cell results), and `MAKEARRAY`
  (1-based indices); nested array/lambda results are rejected at commit with
  `#CALC!`/`#VALUE!`.
- **Array criteria lifting** — `COUNTIF`, `SUMIF`, `AVERAGEIF`, `COUNTIFS`,
  `SUMIFS`, `AVERAGEIFS`, `MINIFS`, and `MAXIFS` accept array or multi-cell
  reference criteria: results lift per criterion element, broadcast multiple
  criteria arguments to their union shape (mismatched axes pad with `#N/A`),
  and spill from formula anchors. Criteria range arguments now also accept
  array constants without collapsing to their top-left element.
- **Dynamic-array metadata round-trip** — `.xlsx` read/write supports
  `xl/metadata.xml` `XLDAPR` `fDynamic="1"` records and per-cell `cm`
  indices. Dynamic spill anchors are saved with `t="array"`/`ref` plus
  metadata, reload as dynamic formulas with cached ghost cells skipped, and
  can shrink or grow again after reload; legacy CSE array formulas without
  metadata keep their fixed footprint.
- **Spill reference operator extensions** — `#` now passes array-valued
  expressions through (`SEQUENCE(3)#`, `FILTER(...)#`, `LET(x, SEQUENCE(3),
  SUM(x#))`) and accepts a multi-cell reference that exactly names an existing
  spill/CSE footprint, while non-footprint multi-cell references still yield
  `#REF!`.
- **v3 tests & benchmark** — formula tests for LET/LAMBDA/TCO and all shaping/
  combinator functions, engine spill/CSE/write-protection/dependency tests, an
  `.xlsx` spill round-trip test, and the `BenchmarkDynamicArraySpill_10k`
  baseline.
- **Date/time functions** — `WEEKDAY`, `EDATE`, `EOMONTH`, `DAYS`,
  `NETWORKDAYS`, `WORKDAY`, `TIME`, `HOUR`, `MINUTE`, `SECOND`, `TODAY`, `NOW`,
  built on the workbook serial-date core. `TODAY`/`NOW` use an injectable clock
  (`VM.SetClock`, `Workbook.SetClock`) so recalculation is deterministic in
  tests and reproducible models.
- **Lookup functions** — `HLOOKUP` (exact + approximate) and `XLOOKUP` (exact,
  next-smaller/larger, wildcard match, reverse search).
- **Reference functions** — `ROWS`, `COLUMNS`, `ADDRESS`, `ROW([reference])`,
  `COLUMN([reference])`, `OFFSET` (negative height/width grow up/left), and
  `INDIRECT` (A1 and R1C1 text, sheet-qualified names). Zero-argument
  `ROW()`/`COLUMN()` use the VM's current-cell context, which the engine now
  supplies.
- **Math & aggregate functions** — `PRODUCT`, `SUMPRODUCT` (same-shape arrays,
  text/blanks as zero, logicals as 1/0), `SUBTOTAL` (function numbers 1–11 and
  101–111), `PI`, `GCD`, `LCM`, and `FACT`.
- **Information functions** — `ISEVEN`, `ISODD`, `N`, `NA`, `TYPE`,
  `ERROR.TYPE`, and `XOR`.
- **Text functions** — `REPLACE` and `NUMBERVALUE` (custom separators, ignored
  spaces, trailing `%` scaling).
- **Date functions** — `DATEDIF` for `Y`, `M`, `D`, `MD`, `YM`, and `YD`,
  preserving Excel's historical negative-`MD` behavior.
- **Financial functions** — `PMT`, `FV`, `PV`, `NPER`, `RATE`, `NPV`, `IRR`,
  `IPMT`, and `PPMT`, including beginning-of-period payments. `RATE`/`IRR` use
  Newton iteration with a bracketed-bisection fallback and report `#NUM!` when
  no root exists.
- **Defined names** — workbook-scoped and sheet-local names via
  `Workbook.SetName`/`DeleteName`/`Names`, with sheet-local-before-workbook
  precedence, name-to-name composition, cycle detection (`#NAME?`), nesting
  limits, and dependency-graph expansion so names that point at formula cells
  order correctly. `.xlsx` `<definedNames>` round-trip, including
  `localSheetId`.
- **Cross-sheet references** — `Sheet2!A1`, quoted `'My Sheet'!A1`, and
  sheet-qualified ranges, available to formulas and defined-name bodies.
- **1904 date system** — `Workbook.SetDate1904`/`Date1904` and the
  `<workbookPr date1904>` flag. `DATE`, `YEAR`, `MONTH`, `DAY`, `WEEKDAY`,
  `EDATE`, `EOMONTH`, `DATEDIF`, `TODAY`, `NOW`, `VALUE`, and `TEXT` all honor
  the active system, including bounds and the Friday anchor for serial 0.
- **Golden fixtures & CI** — JSON fixtures for the date/time, math/information/
  text, financial, and lookup/reference families, generated by the LibreOffice
  headless smoke oracle. The runner loads every `formula/testdata/*_golden.json`,
  understands number/text/bool/error expectations, and honors per-fixture date
  systems and per-case tolerances. GitHub Actions runs gofmt, `go vet`,
  `go test`, and `go test -race`.
- **Style & number-format fidelity** — `.xlsx` import now reads `xl/styles.xml`
  and per-cell `s` indices, preserves the style document verbatim on save (so
  fonts, fills, borders, and number formats survive), and exposes
  `Workbook.CellStyle`/`NumberFormat` plus snapshot equivalents.
  `Workbook.SetCellStyle` applies an imported style; `SetStyles` installs the
  imported table for custom importers.
- **Sheet layout fidelity** — merged cells, custom column widths, custom row
  heights, and frozen panes round-trip through `.xlsx` and are exposed via
  `Workbook.SetSheetMeta`/`Merges`/`ColumnWidth`/`RowHeight`/`Freeze` plus the
  matching snapshot accessors.
- **Project documentation** — `DOCUMENTATION.md` inventories every package,
  exported API, built-in function, formula opcode/token, file-format feature,
  test fixture, CI step, and roadmap stage. `README.md` now states the
  under-development status, current capabilities, gaps, quick start, and
  package map.
- **Shared formulas & modern xlsx compatibility** — `.xlsx` shared formulas
  (`t="shared"`, `si`) are now translated per slave cell with a new
  `formula.ShiftFormula` helper (relative/absolute references, ranges, quoted
  and unquoted sheet qualifiers, strings preserved; off-sheet results become
  `#REF!`; unresolved groups fall back to cached values). The lexer strips
  Excel's `_xlfn.`, `_xlfn._xlws.`, and `_xlws.` call prefixes, and the `@`
  implicit-intersection operator is supported with single-row, single-column,
  and two-dimensional range semantics.
- **Structured table references** — `Workbook.SetTable`/`DeleteTable`/`Table`/
  `Tables` model named tables (range, header/totals rows, column names).
  Formulas support `Table1[Column]`, column ranges (`[Qty]:[Price]`),
  `[#All]`/`[#Data]`/`[#Headers]`/`[#Totals]`/`[#This Row]`, `@` shorthand,
  implicitly scoped `[@Column]`, bare `Table1` data-body references, apostrophe
  escapes in column names, and case-insensitive table/column lookup. Table
  references participate in dependency ordering and `.xlsx` reads/writes
  `tableParts`, worksheet relationships, and `xl/tables/*.xml` round-trip.
- **Array constants, lifting & broadcasting** — array constants (`{1,2;3,4}`)
  and multi-cell references lift to intermediate `ArrayMatrix` values.
  Operators and scalar built-ins broadcast element-wise (padding mismatched
  shapes with `#N/A`), while `IF`/`IFERROR`/`IFNA` apply per element and
  `IFS`/`SWITCH` reject arrays. Array-aware `AND`/`OR`/`XOR`, aggregates,
  statistical functions, `SUMPRODUCT`, `MMULT`, `TRANSPOSE`, and `COUNTBLANK`
  consume arrays and ranges directly. `MaxArrayCells` bounds matrix
  allocations, and `TRANSPOSE` converts empty range cells to `0`. Top-level
  array results scalarize to their top-left element until the v3 spill
  lifecycle lands.
- **Dynamic dependencies & wave-frozen clock** — `OFFSET`/`INDIRECT` record
  resolved references (`VM.DynamicDeps`), and `Calculate` merges them into
  precedence edges through convergent extra passes (dynamic cycles are zeroed
  and patches stay deduplicated). `TODAY`/`NOW` are pinned to one timestamp per
  `Calculate` wave via `VM.SetWaveNow`; standalone `VM.Run` calls capture one
  local wave timestamp so repeated calls within a formula agree.
- **Lookup hash cache & benchmark** — exact-match `MATCH`, `VLOOKUP`,
  `HLOOKUP`, and `XLOOKUP` lazily build a value-only hash index cached per
  `(RangeRect, RangeVersion)` when the cell source implements the new
  `formula.RangeVersionSource`; the engine's live source combines tile
  `MutationVersion`s so cache entries invalidate when key cells change.
  Wildcard patterns, empty-equality edge cases, and MATCH error propagation
  fall back to linear scans; the cache is bounded at 64 entries. Added the
  `BenchmarkVLookupTable_50k` baseline.
- **Extended v2 functions** — added `XMATCH` (exact/approximate/wildcard/reverse
  with the versioned lookup cache), `MUNIT`, and missing Tier 1/2 coverage:
  date/time `DAYS360`, `WEEKNUM`, `ISOWEEKNUM`, `DATEVALUE`, `TIMEVALUE`,
  `YEARFRAC`, `NETWORKDAYS.INTL`, `WORKDAY.INTL`; statistics `MINIFS`,
  `MAXIFS`, `MODE.MULT`, `RANK.AVG`, `PERCENTILE.EXC`, `QUARTILE.EXC`,
  `CORREL`, `COVARIANCE.P`, `COVARIANCE.S`, `SLOPE`, `INTERCEPT`, `RSQ`,
  `FORECAST.LINEAR`; financial `SLN`, `SYD`, `EFFECT`, `NOMINAL`, `MIRR`,
  `XNPV`, `XIRR`; and text/info `CLEAN`, `UNICHAR`, `UNICODE`, `ISNONTEXT`,
  `T`.
- **Workbook metadata functions** — added `SHEET`, `SHEETS`, `FORMULATEXT`,
  `ISFORMULA`, and `CELL` via an optional `formula.MetaResolver` (implemented
  by the engine live source and snapshots) covering address, coordinates,
  contents, type, custom column width, and number-format summary codes.
  `CELL` returns defaults for unmodeled alignment/protection fields and
  `#VALUE!` for unsupported info types such as `filename`.
- **Extended golden fixture corpus** — added
  `formula/testdata/extended_golden.json` with 69 LibreOffice-headless
  differential-smoke cases covering probability distributions, `DB`/`DDB`,
  extended v2 statistics/date/financial/text functions, and Tier 1 helpers
  (`AGGREGATE`, `ISREF`, `AREAS`, `HYPERLINK`, `INFO("recalc")`), bringing the
  checked-in corpus to 166 cases across 6 fixtures. Environment-dependent or
  LibreOffice-unsupported cases remain hand tests until the Excel VM
  regenerates authoritative fixtures.
- **Localized formula I/O** — expanded `format.InputLocale` with
  `ArgSep`/`ArrayColSep`/`ArrayRowSep`/`CurrencySymbol`/`CaseLocale`/
  `FuncAliases` plus `WithDefaults`, en-US/de-DE/fr-FR tables with German and
  French function/boolean aliases, and `format.German`/`format.French` date
  name tables. Added `formula.TranslateLocalized`, `formula.ParseLocalized`,
  and `formula.ToLocalized` for canonical en-US ↔ localized formula
  translation, `Workbook.SetLocalizedFormula`, locale-derived `NUMBERVALUE`
  defaults, locale currency-prefix handling in `VALUE`, and Turkish
  dotted/dotless I casing for `UPPER`/`LOWER` via `CaseLocale`.
- **A1↔R1C1 formula translation** — added `formula.ToR1C1(src, sheets, anchor)`
  and `formula.FromR1C1(src, anchor)` for converting cell/range references
  between A1 and R1C1 notation relative to an anchor cell, preserving absolute
  markers, sheet qualifiers, strings, structured references, function names,
  and operators; out-of-bounds relative targets become `#REF!`.
- **Interner byte ceiling & epoch sweep** — added `intern.MaxInternedBytes`
  (512 MB default), `TryIntern` ceiling checks, byte accounting (`Bytes`,
  `SetMaxBytes`, `NeedsSweep` at 85%), epoch tracking (`SetEpoch`, `LastSeen`,
  `SweepEpoch`), and engine APIs `SetMaxInternedBytes`, `InternedBytes`, and
  `SweepInterner`. `Calculate` sweeps automatically at the threshold, pins
  strings reachable from current cells/formulas and weakly tracked live
  snapshots, prunes stale compiled programs, and returns `#NUM!` for formula
  strings that exceed the hard ceiling.
- **Tier 1 helpers** — added `AGGREGATE` (reference functions 1–13, array
  functions 14–19 with `k`, options 0–7 with nested `SUBTOTAL`/`AGGREGATE`
  skipping via formula metadata and error ignoring), `ISREF`, `INFO`,
  `AREAS`, `SINGLE`, and `HYPERLINK`.
- **Probability distributions & depreciation** — added `NORM.DIST`,
  `NORM.INV`, `NORM.S.DIST`, `NORM.S.INV`, `T.DIST`, `T.INV`, `CHISQ.DIST`,
  and `F.DIST` (erf-based normal CDF, Acklam+Halley normal quantile,
  regularized incomplete beta/gamma via Lentz continued fractions), plus
  fixed-declining `DB` and double-declining `DDB` with Excel's validation and
  salvage-floor behavior.
- **Deterministic volatile `RAND`/`RANDBETWEEN`** — added `RAND` and
  `RANDBETWEEN` backed by a ChaCha8 stream seeded from
  `(seed, epoch, anchor cell)`. `VM.SetRandomSeed(seed, epoch)` and
  `Workbook.SetSeed`/`Epoch` control reproducibility; `Calculate` bumps the
  epoch each wave so values refresh while staying reproducible, and volatile
  calls are memoized per top-level evaluation so dynamic-dependency convergence
  passes and repeated references agree on one value.

### Fixed

- **Fuzzing and corpus hardening fixes** — undoing an overlapping CSE array
  footprint no longer clears formulas/cells owned by another active spill or
  CSE array record; full-state undo/redo recompiles a missing formula program
  when redo restores a formula cell; SCC scheduling ignores edges to cells
  outside the current wave and missing-program conditions return errors instead
  of panicking; failed `SetArrayFormula` replacements no longer clear the
  existing footprint before validation; spill blocking treats CSE array
  footprints as occupied independent of commit order and spill cleanup
  preserves cells owned by another spill/CSE footprint; `SEQUENCE` and
  `RANDARRAY` poll cancellation before and during array generation (bringing
  cancellation latency under 500 µs); and the `.xlsx` writer emits style-only
  empty cells (`<c r="..." s="..."/>`) so styled blank cells round-trip.
- `encodeOOXMLText` now escapes literal `_xHHHH` prefixes even without a
  trailing underscore, so a following escaped control character cannot complete
  an unintended `_xHHHH_` sequence on decode (found by
  `FuzzOOXMLTextRoundTrip`).
- Compiled formula programs are cached per (formula text, sheet), so the same
  formula text on different sheets no longer shares relative references.
- `PMT` with `nper = 0` now returns `#NUM!` (oracle-verified) instead of
  `#DIV/0!`.

### Known limitations

- Defined-name bodies that use syntax the parser does not accept are skipped
  on `.xlsx` import rather than failing the file.
- Workbook-level names compile unqualified cell references against Sheet1;
  write sheet-qualified bodies (`Sheet1!A1`) for portable global names.
- Three-dimensional ranges across sheets (`Sheet1:Sheet3!A1`) are rejected;
  cross-sheet rectangles on a single sheet are supported.
- Styles are preserved for imported workbooks, but authoring brand-new styles
  is not supported until a style builder lands; outline levels are not modeled
  yet.
- Row heights round-trip only for rows that contain cells; a custom height on a
  completely empty row is dropped.
- Table definitions round-trip name, range, header/totals rows, and column
  names; table styles, filters/sort state, and calculated-column metadata are
  not modeled. A structured reference addresses one table area per reference
  (no multi-area unions).
- `INDIRECT`/`OFFSET` dynamic dependencies converge through extra passes capped
  at twice the formula-cell count plus 4; pathological oscillating dynamic dependencies stop
  at the pass cap. Dynamic edges are recomputed on each `Calculate`.
- Lookup hash caching requires a `RangeVersionSource`; custom `CellSource`
  implementations without one fall back to linear scans. The cache holds at
  most 64 range/version entries per VM and clears when full.
- `SUBTOTAL` cannot exclude nested `SUBTOTAL` results from a range yet, because
  ranges expose only evaluated values.
- `RAND`/`RANDBETWEEN`/`RANDARRAY` are deterministic from `(workbook seed,
  epoch, anchor)` by design rather than OS entropy; use `Workbook.SetSeed` to
  vary streams. `CELL` covers common metadata info types including
  `CELL("filename")` and `D1`–`D9` date/time classification in
  `CELL("format")`; alignment and protection metadata are not modeled.
- OpenTelemetry span export is deferred to preserve the zero-dependency rule;
  telemetry is exposed through `EngineStats`/`RecalcPatch`.
- Dynamic-array spills, CSE array formulas, `LET`/`LAMBDA`, and combinators are
  evaluated in sequential passes or parallel ready layers; blocked spill
  anchors retry on each full `Calculate`. `#` accepts single-cell anchors,
  exact spill/CSE footprints, and array-valued expressions; other multi-cell
  references yield `#REF!`. `TYPE` still reports `64` for a multi-cell
  reference or array.
- Spilled footprints round-trip through `.xlsx` as dynamic arrays using
  `<f t="array" ref="...">`, `cm` indices, and `xl/metadata.xml` `XLDAPR`
  `fDynamic="1"` records, restoring dynamic spill semantics on reload. Legacy
  CSE array formulas imported without that metadata keep their fixed footprint
  by design.
- Non-tail closure recursion is bounded by `MaxNestingDepth` and tail calls by
  `MaxTailIterations`, both returning `#NUM!` on exhaustion. Lambda-valued
  defined names are callable only when the name exists at formula compile time
  (re-set the formula after adding a new name).
- `NUMBERVALUE` follows the VM input-locale separators (defaulting to en-US
  `.`/`,`) and accepts explicit separator overrides.

## [0.1.0] - 2026-12-13

Initial development snapshot: the compute core works end to end but the public
API is still pre-1.0 and may change in minor releases.

### Added

- **Compute core** — bit-packed `CellCoord`, invariant-checked `CellValue`,
  single-tier object slab, tile storage with copy-on-write snapshots, and a
  string interner.
- **Formula pipeline** — lexer, Pratt parser with precedence and nesting caps,
  bytecode compiler with lazy thunks, and a stack VM with range references and
  error propagation.
- **Engine** — workbook API (`SetValue`/`SetFormula`/`Calculate`/`Get`),
  dependency graph, SCC-based recalculation with cycle zeroing, change patches,
  and immutable published snapshots.
- **`.xlsx` I/O** — minimal reader/writer covering values and formulas with
  round-trip tests.
- **`pkg/format`** — `General`, four-section numeric formats, conditional
  sections, grouping and trailing-comma scaling, fractions, scientific
  notation, date/time tokens, text sections, locale seams for names and input
  separators, and width-aware `*` fill (`NumberWidth`).
- **Built-in functions (~87)** — aggregates and criteria (`SUMIF(S)`,
  `COUNTIF(S)`, `AVERAGEIF(S)`), lookup (`VLOOKUP`, `INDEX`, `MATCH`), date
  serials, text (`TEXT`, `TEXTJOIN`, `VALUE`, `SEARCH`, `SUBSTITUTE`, …), math,
  and statistics (`MEDIAN`, `MODE.SNGL`, `STDEV.*`, `VAR.*`, `LARGE`, `SMALL`,
  `RANK.EQ`, `PERCENTILE.INC`, `QUARTILE.INC`).
- **Tests** — unit and integration suites, `-race` coverage, and a golden
  fixture harness. The first fixture (`stats_golden.json`) is generated by
  LibreOffice headless as a differential-smoke oracle; the Excel VM remains the
  final parity gate.

### Notes

- Pre-1.0: incompatible changes may land in minor releases.
- Reaching the roadmap's v1 compute-core gate publishes `1.0.0`.
