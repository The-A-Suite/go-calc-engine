# Project Implementation Plan

This document sequences and tracks delivery of `calc-go-engine`: capability
versions v1–v5, the post-v5 UX track, the production-readiness hardening gate,
blocker ownership, and remaining work.

Related documents:

- [PROJECT_SPECIFICATIONS.md](PROJECT_SPECIFICATIONS.md) — requirements.
- [ARCHITECTURE_AND_STRUCTURE.md](ARCHITECTURE_AND_STRUCTURE.md) — design.
- [TEST_PLAN.md](TEST_PLAN.md) — verification and test cases.
- [PROJECT_DOCUMENTATION.md](PROJECT_DOCUMENTATION.md) — reference.
- [VERSIONING.md](../VERSIONING.md) — SemVer and release checklist.

---

## 1. Guiding principle

Build one formula end-to-end on the **thinnest faithful implementation** of the
architecture, then widen capability version by version. Prove semantics before
optimizing storage, concurrency, or fidelity.

- A **version** is a shippable capability level, not a subsystem milestone.
- **Interfaces are honored from v1** so later optimization is a drop-in.
- **Every version has a gate**; do not start version *N+1* until *N*'s gate
  passes.
- The **Production Readiness Blockers** are the release gate, owned by the
  versions that must turn them green.
- **Golden tests are written in parallel with functions**, using Excel as the
  mandatory oracle.

### Start order

The plan intentionally front-loads a thin, complete, single-threaded compute
core (v1) before risky subsystems:

1. v1 = thin complete compute core: correct coordinates/values, single-tier
   slab, sparse tiles, parser/compiler/VM, scalar/range recalc, small function
   set, minimal `.xlsx`, Excel oracle pipeline.
2. High-risk subsystems postponed: two-tier slab/MTC/`ColumnSegment` → v4;
   dynamic spills/CSE → v3; full OOXML fidelity → v5.
3. Oracle nailed in v1 because every later gate depends on it.

---

## 2. Current status snapshot

| Item | Status |
|---|---|
| Current version | `1.20.0` (2026-12-27), authoring extras release (radar/heatmap charts, series colors, axis bounds, sheet tab colors, visible-only find) |
| Capability levels | v1–v5 delivered; UX-0–UX-5 delivered; Prod-ready gate signed off; Sheets compatibility/models added in `1.6.0`; relationships/joins/reporting added in `1.7.0`; table workflow/reporting output/OOXML authoring added in `1.8.0`; AutoFilter/table extras/content & layout authoring/formula parity added in `1.9.0`; formula breadth expansion added in `1.10.0`; chart authoring depth added in `1.11.0`; pivot export completeness, robustness caps/fuzzing, and CLI/JSON server added in `1.12.0`; 3D and external workbook references added in `1.13.0`; CLI/server hardening added in `1.14.0`; OOXML modeling depth (externalLinks, imported charts, threaded comments, imported style editing, workbook-name calling-sheet context) added in `1.15.0`; conditional-formatting breadth and calculation-mode fidelity added in `1.16.0`; semantic and structural fidelity (per-sheet structural rewrites for workbook names, hidden-column SUBTOTAL/AGGREGATE, union-reference fidelity) added in `1.17.0`; protection and table sort-state fidelity (per-cell locked/hidden styles, permission enforcement, worksheet/table `sortState`) added in `1.18.0`; style and theme fidelity (theme palette parsing, RGB/theme+tint/indexed color resolution, conditional-format colors) added in `1.19.0` |
| Registered functions | 547 |
| Golden corpus | 963 Excel-authored cases across 16 fixtures (`source: desktop-vm`, Excel 16.0 build 20625) via `tools/oracle`, including 203 promoted breadth cases in `breadth_golden.json` and 112 promoted registry cases in `registry_golden.json` |
| Round-trip corpus | 12 synthetic LibreOffice workbooks + 21 Apache POI real-world workbooks (with `SOURCES.json`); two-pass round-trip idempotence |
| Excel reopen gate | `tools/oracle/reopen.sh`: 33/33 exported corpus workbooks reopen cleanly in desktop Excel 16.0 build 20625 |
| Fuzzing | 7 fuzz targets; 1-hour `FuzzFormulaEngine` campaign: 26,760,023 executions, zero failures (after two v1.19.1 parity fixes) |
| Performance (historical 8-core/16 GB dev, `GOMAXPROCS=8`; gate now 6-core/14 GB at `GOMAXPROCS=6`) | Historical: `LinearChain_100k` ~20 ms (<25 ms); `FanOut_100k` ~11–12 ms (<20 ms); `ColumnarSum_1M` ~1.25 ms (<5 ms); 1M cells ~18 MB heap / 0.02 ms GC pause |
| Test suite | 577 test functions across 145 `_test.go` files; `go test ./...` and `-race` green; CI gates configured |
| Post-1.4.1 app/analytics work | JSON-friendly patch/viewport API (`EncodePatch`, `ViewportCells`), benchmark sign-off harness (`tools/benchsignoff`), optional `columnar` analytics package with snapshot/table bridges |
| Documentation | Consolidated 5-document set under `docs/`; Godoc/package comments; README/HOW_TO_USE/VERSIONING retained |
| Remaining gate | None; `1.5.0` Production Readiness sign-off recorded below, `1.6.0` compatibility/models release verified, `1.7.0` relational release verified, `1.8.0` table workflow/reporting output/OOXML authoring release verified, `1.9.0` AutoFilter/table extras/content & layout authoring/formula parity release verified, `1.10.0` formula breadth expansion release verified, `1.11.0` chart authoring depth release verified, `1.12.0` pivot/robustness/CLI release verified, `1.13.0` 3D/external references release verified, `1.14.0` CLI/server hardening release verified, `1.15.0` OOXML modeling depth release verified, `1.16.0` conditional-formatting breadth/calculation-mode fidelity release verified, `1.17.0` semantic and structural fidelity release verified, `1.18.0` protection and table sort-state fidelity release verified, and `1.19.0` style and theme fidelity release verified |
| Next improvement | None currently scheduled; optional future work is tracked separately |

---

## 3. Version map

| Version | Theme | User-visible capability | Built to full spec in this version | Deferred to later versions |
|---|---|---|---|---|
| **v1** | Compute core | Load a small real `.xlsx`, recalc scalar + range formulas, save without corruption — single-threaded | `CellCoord`, `CellValue` + invariants, single-tier `ObjSlab`, `Tile` with `PopulatedMask`, minimal interner, lexer, Pratt parser, bytecode compiler, stack VM (scalar + range), coercion matrix, scalar dependency graph, single-threaded recalc, `General` formatting, minimal `.xlsx` read/write, ~40–60 functions | MTC, spills/CSE, `LET`/`LAMBDA`, structured refs, defined names, R1C1, locale, rich formatting, structural edits, undo/redo, what-if, `.calcbin`, aux ZIP passthrough, `ColumnSegment`, two-tier slab |
| **v2** | Reference breadth & function parity | Compute a realistic model: ~190 functions, cross-sheet/defined names, dates, full coercion, broadcasting | Full lexer + en-US `InputLocale`, R1C1, defined names, structured table refs, `_xlfn.`/`@`, 1900/1904 dates, full coercion/non-transitive equality, array lifting/broadcasting, wildcard matcher, lookup hash cache, Tier 1 + Tier 2 functions, formatting core | Dynamic arrays/spills/CSE, `LET`/`LAMBDA`/combinators, MTC, advanced formatting, structural edits |
| **v3** | Dynamic arrays & modern Excel | `FILTER`/`SORT`/`UNIQUE`, spills/CSE, `LET`/`LAMBDA`, combinators | Spill lifecycle + ghost consistency, `#SPILL!`, `A1#`, CSE atomic commit, array shaping, Tier 3 text/shaping, closures/TCO/currying/`ISOMITTED`, combinators, nested-array rejection, array caps | MTC, `ColumnSegment`, structural edits, undo/redo |
| **v4** | Concurrency & performance | Same results, fast and deterministic under load | BFS dirty marking + `InDegree`, work-stealing workers, coordinator commit + spill wave loop, Tarjan SCC/iterative solver, two-tier slab + copy-promotion + pin sets, `ColumnSegment`, volatile memo/wave clock, deterministic PRNG, cancellation | Full OOXML fidelity, structural edits, undo/redo, what-if, `.calcbin`, advanced formatting |
| **v5** | File fidelity, structure & what-if | Open real workbooks without corruption; edit structure; undo/redo; goal seek | Full streaming `.xlsx`, shared formulas, `_xHHHH_`/`xml:space`, `calcPr`/`workbookPr`, dynamic metadata, aux ZIP/extLst passthrough, structural edits + AST rewrite/reindex, copy/cut/paste, undo/redo with pins/truncation, goal seek/data tables, `RecalcPatch`, `EngineStats`, `.calcbin`, advanced formatting | — |
| **UX-0–UX-5** | Post-v5 Excel UX | Incremental recalc, editing/clipboard, formula parity/diagnostics, formatting/analysis, large-workbook hardening | See §5 | — |
| **Prod-ready** | Hardening | Release | All blockers green, fuzz clean, real-world corpus clean, §12.2 benchmarks met, docs complete | Final sign-off + `1.5.0` release |

### Release mapping

| Capability level | First release |
|---|---|
| Pre-v1 development | `0.x.y` |
| v1 — compute core | `1.0.0` |
| v2 — reference breadth & function parity | `1.1.0` |
| v3 — dynamic arrays & modern Excel | `1.2.0` |
| v4 — concurrency & performance | `1.3.0` |
| v5 — file fidelity, structure & what-if | `1.4.0` |
| Production-readiness hardening | `1.5.0` (released 2026-12-19) |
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
| Protection and table sort-state fidelity (per-cell locked/hidden styles, permission enforcement, worksheet/table `sortState`) | `1.18.0` (released 2026-12-20) |
| Style and theme fidelity (theme palette parsing, RGB/theme+tint/indexed color resolution, conditional-format colors) | `1.19.0` (released 2026-12-20) |

### v1.10.0 formula breadth expansion (delivered)

Goal: close every function-family gap identified in the formula-depth
comparison while preserving the deterministic core, zero-dependency policy,
and Excel-compatible error behavior. The work is phased:

1. **Math, trig, matrix, engineering** — `SUMSQ`, `SUMX2MY2`, `SUMX2PY2`,
   `SUMXMY2`, `SERIESSUM`, `SQRTPI`, `MULTINOMIAL`, `COMBINA`,
   `PERMUTATIONA`, inverse/reciprocal trig (`ASINH`/`ACOSH`/`ATANH`,
   `ACOT`/`ACOTH`, `ASEC`/`ASECH`, `COT`/`COTH`, `SEC`/`SECH`, `CSC`/`CSCH`),
   `ISO.CEILING`/`CEILING.PRECISE`/`FLOOR.PRECISE`, `MDETERM`/`MINVERSE`;
   engineering `BIT*`, base conversions (`BIN2*`/`DEC2*`/`HEX2*`/`OCT2*`),
   complex `COMPLEX`/`IM*`, `BESSELI/J/K/Y`, `ERF/ERFC`, `DELTA`/`GESTEP`,
   `CONVERT`.
2. **Statistics, distributions, tests, regression, legacy aliases** —
   `BETA.*`, `BINOM.*`, `CHISQ.*`, `CONFIDENCE.*`, `EXPON.DIST`, `F.*`,
   `GAMMA`/`GAMMALN`/`GAMMA.DIST`/`GAMMA.INV`, `HYPGEOM.DIST`,
   `LOGNORM.*`, `NEGBINOM.DIST`, `POISSON.DIST`, `T.DIST.RT`/`T.DIST.2T`/
   `T.INV.2T`/`T.TEST`, `WEIBULL.DIST`, `Z.TEST`, `FISHER`/`FISHERINV`,
   `FORECAST.ETS*`; descriptive `GEOMEAN`/`HARMEAN`/`TRIMMEAN`/`SKEW`/
   `SKEW.P`/`KURT`/`STANDARDIZE`/`PERCENTRANK.*`/`FREQUENCY`/`STEYX`;
   regression `LINEST`/`LOGEST`/`TREND`/`GROWTH`; pre-2010 aliases
   (`STDEV`, `VAR`, `MODE`, `RANK`, `PERCENTILE`, `QUARTILE`, `COVAR`,
   `FORECAST`, `NORMDIST`, `TINV`, `CHIINV`, etc.) and A-variants
   (`STDEVA`/`STDEVPA`/`VARA`/`VARPA`).
3. **Financial depth** — `PRICE`, `YIELD`, `PRICEMAT`, `YIELDMAT`,
   `DURATION`, `MDURATION`, `ACCRINT`, `ACCRINTM`, `AMORDEGRC`,
   `AMORLINC`, coupon schedule functions (`COUPDAYS`/`COUPDAYBS`/
   `COUPDAYSNC`/`COUPNCD`/`COUPNUM`/`COUPPCD`), odd-period `ODDF*`/`ODDL*`,
   `TBILLEQ`/`TBILLPRICE`/`TBILLYIELD`, `CUMIPMT`/`CUMPRINC`/`ISPMT`,
   `PDURATION`/`RRI`/`FVSCHEDULE`, and `STOCKHISTORY` through the host
   external resolver.
4. **Text/web and modern data/reference** — `WEBSERVICE`, `FILTERXML`,
   `ENCODEURL`, `BAHTTEXT`, `PHONETIC`, `ASC`/`DBCS`/`JIS`, byte variants
   (`LEFTB`/`RIGHTB`/`MIDB`/`LENB`/`REPLACEB`/`FINDB`/`SEARCHB`),
   `EPOCHTODATE`; `ANCHORARRAY`, `TRIMRANGE`, `FIELDVALUE`, `PY`, `CALL`/
   `REGISTER`/`REGISTER.ID`, `CUBE*`, `EUROCONVERT`.
5. **Verification and docs** — unit tests for each family, `_xlfn.` prefix
   table updates, `gofmt`/`vet`/`test`/`-race`, docs/version/changelog updates,
   and graphify refresh.

**Delivered:** all 227 new built-ins are registered (534 total), with seven test
groups in `formula/builtins_breadth_test.go` covering engineering, math/matrix,
distributions/tests, descriptive/regression/aliases, bond/loan financial,
`AMORDEGRC` Excel-parity cases, and text/web/modern-data functions. Added
`formula/testdata/breadth_golden.json` (224 reference-derived parity cases,
automatically emitted by `tools/oracle` for desktop-VM promotion) and tightened
`AMORDEGRC` to Excel's coefficient, life-period, day-count, final-period, and
rounding rules. Approximations and external-resolver boundaries are documented
in the README, `PROJECT_DOCUMENTATION.md`, and `PROJECT_SPECIFICATIONS.md`.

### Release history

- **Unreleased:** Section 4 performance/robustness start — identical constant
  `SetValue` writes now skip dirty propagation when the stored value is
  unchanged (changed cells keep conservative reverse-index propagation),
  string-heavy `ColumnSegment` promotion retry behavior was verified for value
  edits and formula-graph changes, and worksheet read passes now stream directly
  from each ZIP entry's decompressor across both passes without buffering raw
  sheet bytes (preserving root attrs and unknown child XML via token-offset
  slices); added `TestUnchangedValueWriteSkipsDirtyPropagation`,
  `TestColumnSegmentStringHeavySkippedThenPromoted`, and
  `TestStreamSheetReaderPreservesRootAttrsAndUnknownChildren`; 3 new test
  functions (577 total across 145 files).
- **Unreleased:** Registry golden promotion — added
  `formula/testdata/registry_golden.json` with 112 cases covering previously
  hand-tested deterministic built-ins (with a shared database layout and
  scalar wrappers for array-returning functions), promoted to
  `source: desktop-vm` by `./tools/oracle/run.sh` (Excel 16.0 build 20625,
  0 set-failed, 0 changed at merge); 72 host/network/volatile/Google-Sheets/
  environment-dependent functions remain intentionally hand-tested. `IMTANH`
  (`#NAME?` in Excel build 20625) and `RANK` with an array-constant ref
  (`SETFAIL`) were adjusted/excluded during promotion.
- **Unreleased:** Complete built-in test-call coverage — added direct cases for
  the previously unreferenced base conversions, complex functions,
  `ERFC.PRECISE`, `FORECAST.ETS.CONFINT`, `JIS`, `ANCHORARRAY`, and CUBE*
  resolver routing, plus explicit `TAN`/`ATAN`/`SINH`/`COSH`/`TANH` cases and a
  `TestEveryBuiltinHasTestCoverage` gate requiring every registered built-in to
  appear as a call in a Go test string or golden formula; 1 new test function
  (573 total across 143 files).
- **Unreleased:** Report show-as fraction review — documented and tested that
  `ReportValuePercentOfTotal` emits fractions (`1.0` = 100%, including the
  grand-total row) and yields `#DIV/0!` for row and total-row values when the
  grand total is zero while raw measures remain numeric; clarified Godoc and
  added `TestReportShowAsFractionAndZeroTotal`; 1 new test function (572 total
  across 143 files).
- **Unreleased:** Relationship validation review — documented and tested
  report-only relationship validation (edits are not blocked; missing
  references and cardinality-specific duplicate target/source keys are reported
  in deterministic order) and first-match `Related` lookup in table order on
  workbooks and snapshots; clarified Godoc and added
  `TestRelationshipsValidationNonBlockingAndRelatedFirstMatch`; 1 new test
  function (571 total across 143 files).
- **Unreleased:** Configurable join output-row cap — added `SetMaxJoinRows`/
  `MaxJoinRows` (non-positive restores `DefaultMaxJoinRows` = 1,048,576) and
  `ErrJoinRowLimit` for over-limit saved/ad-hoc/snapshot joins, with snapshot
  exposure and undo/`.calcbin` persistence; added
  `TestJoinRowLimitConfiguredErrorAndPersistence`; 1 new test function (570
  total across 143 files).
- **Unreleased:** `GETPIVOTDATA` record-authority review — documented and tested
  that `GETPIVOTDATA`/`PivotGrid` evaluate cached/refreshed model records
  (including calculated fields and filter totals) rather than rendered cells;
  refreshed records update formulas independently of stale rendered cells and
  rendered-cell edits do not alter model records; added
  `TestGetPivotDataUsesCachedRecordsNotRenderedCells`; 1 new test function (569
  total across 143 files).
- **Unreleased:** Pivot output cells and chart creation — added `RenderPivot`
  to write computed pivot grids into modeled pivot rectangles (with stale-cell
  clearing, model rectangle updates, protection/ghost checks, and undo) and
  `CreatePivotChart` to render output and register an authored chart referencing
  generated categories/series in one undoable edit; extended `.xlsx` pivot
  round-trip coverage with rendered cells and charts; added
  `TestPivotOutputAndChartFromModel`; 1 new test function (568 total across 143
  files).
- **Unreleased:** Headless pivot layout/field editing — added `PivotLayout` and
  `SetPivotLayout` to reassign row/column fields and add/remove/reorder data
  fields while preserving source/cached records, with canonical case-insensitive
  field resolution, validation errors that leave the workbook unchanged,
  `GETPIVOTDATA` recalculation, undo/redo/snapshot support, and `.calcbin`/
  `.xlsx` round-trip; added `TestPivotLayoutEditing` and extended xlsx pivot
  round-trip coverage; 1 new test function (567 total across 143 files).
- **Unreleased:** Precision As Displayed existing-input follow-up — enabling
  Precision As Displayed now immediately rounds previously stored numeric input
  cells to their format precision (skipping formula/ghost/footprint results
  that refresh on calculation), disabling keeps rounded values, and the flag
  participates in undo/redo; added
  `TestPrecisionAsDisplayedEnableRoundsExistingInputs`; 1 new test function
  (566 total across 143 files).
- **Unreleased:** Data-table cached body and `FormulaText` follow-up — verified
  body cells are cached values preserved on manual `.xlsx`/`.calcbin` loads,
  recalculated on `CalcAuto` loads and `Calculate`/`RecalculateTables`
  refreshes, and the `=TABLE(...)` marker is not exposed through `FormulaText`
  (corner formula text remains ordinary); added an xlsx test and expanded
  `.calcbin` assertions; 1 new test function (565 total across 143 files).
- **Unreleased:** Deferred data-table work follow-up — verified
  `CalcAutoExceptTables` defers table bodies across automatic waves, batch
  commits, and reads until `RecalculateTables` or explicit `Calculate`;
  deferred table work now counts in `EngineStats.PendingDirtyCount`, switching
  to `CalcAuto` flushes it, and switching to `CalcManual` retains it until an
  explicit calculation; added
  `TestCalcAutoExceptTablesDeferredTableWork`; 1 new test function (564 total
  across 143 files).
- **Unreleased:** Legacy CSE import/promotion review follow-up — confirmed that
  imported `t="array"` formulas without `cm`/XLDAPR metadata keep fixed
  Excel-compatible footprints (including `#N/A` padding and metadata-free
  round-trip), while re-setting the anchor through `SetFormula` promotes to
  dynamic spill semantics and emits dynamic metadata; documented the promotion
  path and added a test; 1 new test function (563 total across 143 files).
- **Unreleased:** Preserved part/relationship-ID documentation follow-up —
  documented that unknown ZIP parts/content types/relationships/raw XML remain
  verbatim, preserved sheet relationship IDs are retained while generated sheet
  relationship IDs avoid collisions, and preserved raw elements must reference
  relationships that remain preserved; added a test covering preserved sheet
  relationship IDs/parts/XML and collision-free table relationship allocation;
  1 new test function (562 total across 143 files).
- **Unreleased:** Cross-sheet scenario `.xlsx` persistence follow-up — cross-sheet
  scenarios round-trip through a modeled custom `xl/scenarioModels.xml` part
  with sheet-indexed typed inputs and metadata, while single-sheet scenarios
  remain in OOXML `<scenarios>` groups; 1 new test function (561 total across
  143 files).
- **Unreleased:** Threaded-comment VML fallback follow-up — sheets with threaded
  comments now emit legacy comments/VML fallback notes and `legacyDrawing` from
  thread roots, merged with explicit legacy notes and with read-side suppression
  of imported fallback notes (root text or Excel's compatibility disclaimer);
  1 new test function (560 total across 142 files).
- **Unreleased:** Table schema/relationship `.xlsx` metadata follow-up — table
  parts embed a modeled `<extLst>` extension (`urn:calc-go-engine:table:1`)
  carrying `PrimaryKey`, `RequiredColumns`, `ColumnTypes`, and outgoing table
  relationships, with deferred cross-sheet relationship loading, malformed
  metadata fallback, deterministic regeneration when metadata changes, and
  preservation of raw table XML while embedded metadata matches; 2 new test
  functions (559 total across 142 files).
- **Unreleased:** Relational-model `.xlsx` persistence follow-up — relationships,
  joins, and reports now round-trip through a modeled custom
  `xl/relationalModels.xml` part (relationship/content-type override) with
  dependency-order-independent join loading, deterministic regeneration, and
  consumption on read; 1 new test function (558 total across 141 files).
- **Unreleased:** Sheets-model `.xlsx` persistence follow-up — filter views,
  render hints, and full protected-range actor metadata now round-trip through a
  modeled custom `xl/sheetsModels.xml` part (relationship/content-type override)
  with deterministic regeneration and consumption on read; 1 new test function
  (557 total across 141 files).
- **Unreleased:** OOXML shape-modeling follow-up — conditional-formatting
  `iconSet`/`timePeriod` rules, protected-range `SecurityDescriptor`, and
  AutoFilter `top10`/`dynamicFilter`/`colorFilter`/`iconFilter`/button-attribute
  models with evaluation, snapshot/undo/`.calcbin` persistence, and `.xlsx`
  round-trip; started from 549 tests and added 7 test functions (556 total
  across 141 files).
- **`1.19.0` (2026-12-20):** style and theme fidelity — `Theme` palette model
  (`SetTheme`/`Theme`, snapshots, undo/redo, `.calcbin`), `DefaultTheme`,
  `ResolveColor`, `IndexedColor`, and `ApplyColorTint`; `xl/theme/theme1.xml`
  parsing (`srgbClr`/`sysClr`) and RGB/theme+tint/indexed/custom-palette color
  resolution in imported cell styles and conditional-format
  `dxf`/color-scale/data-bar rules; preserved theme/styles.xml round-trip and
  stable dxf matching; 4 new test functions (469 total across 140 files),
  7 fuzz targets.
- **`1.18.0` (2026-12-20):** protection and table sort-state fidelity —
  `CellStyleSpec` `Unlocked`/`Hidden` protection styles with imported/authored
  styles.xml round-trip and `CellLocked`/`FormulaHidden` accessors; headless
  enforcement of locked cells and modeled `SheetProtectionOptions` across
  content, formatting, visibility, structural, sort, filter, hyperlink,
  object/comment, scenario, and pivot edits (legacy coarse protection when
  options are absent); worksheet/table `SortState` models with
  undo/`.calcbin`/snapshot persistence, structural shifts/sheet remap, and
  `.xlsx` round-trip; 4 new test functions (465 total across 138 files),
  7 fuzz targets.
- **`1.17.0` (2026-12-20):** semantic and structural fidelity — per-sheet
  structural rewrites for workbook-scoped names (`NameVariant` snapshots,
  `.calcbin`, undo/redo, `.xlsx` local defined names, sheet-deletion remap),
  hidden-column filtering in 100-series `SUBTOTAL`/`AGGREGATE` with dirty
  marking in `SetColHidden`, and union-reference fidelity (`INDEX` `area_num`,
  `#VALUE!` for single-area-only functions, cross-sheet/3D union rejection);
  4 new test functions (461 total across 136 files), 7 fuzz targets.
- **`1.16.0` (2026-12-20):** conditional-formatting rule breadth (`top10`,
  `aboveAverage`, `duplicateValues`, `uniqueValues`, blanks/errors) with
  cached-stat evaluation, `.xlsx`/`.calcbin`/undo persistence, and
  calculation-mode fidelity (snapshot exposure, undoable `SetCalcMode`,
  `.calcbin` and `.xlsx` `calcPr calcMode` round-trip); 4 new test functions
  (457 total across 133 files), 7 fuzz targets.
- **`1.15.0` (2026-12-20):** OOXML modeling depth — worksheet charts parsed into
  `Chart` models (literal series names via `NameLiteral`), authored
  `xl/externalLinks` parts with preserved-link merging, `ThreadedComment`
  model with `.xlsx` `threadedComments`/`persons` read/write, imported style
  parsing (`StyleSpec`/`StyleSpecAt`) and in-place editing (`SetStyleSpec`),
  and calling-sheet resolution for workbook-scoped names; 9 new test functions
  (453 total across 131 files), 7 fuzz targets.
- **`1.14.0` (2026-12-19):** CLI/server hardening with JSON-stream `batch`
  mode, bearer-token auth, concurrency caps, per-request timeouts through
  `EvaluateContext`/`CalculateContext`, and `GET /metrics`; 4 new test functions
  (444 total across 129 files), 7 fuzz targets.
- **`1.13.0` (2026-12-19):** 3D sheet references (`Sheet1:Sheet3!A1`, quoted
  spans, 3D whole columns/rows) with multi-sheet evaluation, static and
  incremental dependency tracking, precedents/diagnostics, structural rewrites
  and sheet-deletion retargeting; external workbook references
  (`[Book.xlsx]Sheet1!A1`, quoted sheet names/paths, ranges, whole
  columns/rows) resolved through `ExternalRefResolver` /
  `Workbook.SetExternalRefResolver`; 6 new test functions (440 total across 129
  files), 7 fuzz targets.
- **`1.12.0` (2026-12-19):** records-only/join pivot cache export, `FILTERXML`/
  complex/distribution robustness caps and closed-form distribution paths, two
  new fuzz targets, and the `cmd/calc-engine` CLI and JSON HTTP server; 7 new
  test functions (434 total across 126 files), 7 fuzz targets.
- **`1.11.0` (2026-12-19):** chart authoring depth adding area/doughnut chart
  types, grouping, legend placement/omission, data labels, axis titles, and
  doughnut hole size across engine models, `.calcbin`, and `.xlsx` round-trip;
  2 new test functions (427 total across 125 files).
- **`1.10.0` (2026-12-19):** formula breadth expansion adding 227 built-ins
  (534 total): engineering/bitwise/base/complex/Bessel/`CONVERT`, statistical
  distributions/tests/regression/descriptive functions and legacy aliases,
  bond/coupon/accrual/odd-period/T-bill/loan financial functions, matrix
  determinant/inverse, web/text helpers, and modern data/reference functions;
  6 new test functions (425 total across 125 files), registered functions 534.
- **`1.9.0` (2026-12-19):** AutoFilter models/evaluation/materialization and
  `.xlsx` worksheet/table round-trip; table `CalculatedColumns`/`TableStyle`;
  comment/hyperlink/rich-text authoring with comments/VML, relationship reuse,
  and structural remapping; outline/collapsed flags, gridlines/zoom,
  `PageSetup`/`PageMargins`, print options/areas/titles/headers/footers;
  authored charts and worksheet-sourced pivot layout parts; 29 new built-ins
  (database, modern aggregation, conversion, financial); 15 new tests (418 total
  across 124 files), registered functions 307.
- **`1.8.0` (2026-12-19):** table schema constraints (`PrimaryKey`,
  `RequiredColumns`, `ColumnTypes`) and row workflow (`AppendTableRow`,
  `UpdateTableRow`, `DeleteTableRow`, `TableRowValues`) with
  constraint/relationship validation and single-undo auto-expansion; report
  show-as totals/grand totals, report/pivot drill-down, undoable sheet
  materialization, and CSV/JSON exports; authored `CellStyleSpec` styles,
  filter-view hidden-row materialization, and `.xlsx` round-trip authoring for
  modeled conditional formatting, protected ranges, and appended styles; 7 new
  tests (403 total across 115 files), registered functions 278.
- **`1.7.0` (2026-12-19):** table relationships (cardinality, referential
  validation, `Related`/`RELATED`), hash-join table joins with chained joins and
  `TABLEJOIN`, multi-table pivot sources, and grouped report evaluation; `.calcbin`
  persistence, undo/redo, snapshot parity, 3 new tests (396 total across 111
  files), registered functions 278.
- **`1.6.0` (2026-12-19):** Google Sheets compatibility pack (30 built-ins
  including regex, array shaping, conversions, `QUERY` subset, external-data
  wrappers, and render-hint functions; 276 total), named functions, data
  validation, conditional formatting, protected ranges, filter views, pivot
  source refresh/calculated fields/`PivotGrid`, host external-data resolver,
  custom-function registration, and render-hint capture; `.calcbin`/`.xlsx`
  persistence, undo/redo, snapshot parity, 25 new tests (393 total across 110
  files).
- **`1.4.0` (2026-12-18):** v4/v5 full-spec completion, UX-0–UX-5 slices,
  648-case golden corpus, 1-hour fuzz preparation, benchmarks, corpus/reopen
  foundations.
- **`1.4.1` (2026-12-18):** Excel desktop-VM golden oracle (`tools/oracle`),
  all 648 cases regenerated as Excel ground truth, parity fixes
  (`POWER(0,0)`/`0^0` → `#NUM!`; `INDEX` zero-axis reference/sub-array
  semantics), 1-hour fuzz campaign and historical 8-core/16 GB
  `GOMAXPROCS=8` benchmark results.
- **`1.5.0` (2026-12-19):** Production Readiness hardening sign-off plus
  post-1.4.1 gap-closure/follow-up work — app viewport/patch API, benchmark
  sign-off harness, optional `columnar` analytics; 21-file Apache POI
  real-world `.xlsx` corpus with `TestRealWorldCorpusRoundTrip`; desktop-Excel
  reopen pipeline (`tools/oracle/reopen.*`, `export`/`reopen-check`, 33/33
  clean); OOXML round-trip/openability fixes; formula transpose paste, OOXML
  data-table/scenario persistence, protection password hashes, per-permission
  protection options/lock flags, read-only pivot models/`GETPIVOTDATA`, and
  full incremental recalculation for volatile/dynamic/spill/CSE/data-table
  workbooks; documentation consolidation.

---

## 4. Version scope and gates

### v1 — Compute core (delivered)

**Scope:** package skeleton/CI; `CellCoord` bit-packing; `CellValue`/`ValueType`/
`ErrorCode` constructors and invariants; single-tier `ObjSlab`; `Tile` with
`PopulatedMask`; `Workbook` with snapshot shape; minimal string interner;
subset lexer/Pratt parser/compiler/VM; scalar + range dependency graph;
single-threaded recalc; `General` formatting; minimal `.xlsx` values/formulas;
~40–60 functions.

**Gate:** golden harness operational; zero races under `-race`; baseline
benchmarks recorded; spec-corrections log opened.

### v2 — Reference breadth & function parity (delivered)

**Scope:** full lexer/locale input; full Pratt precedence; R1C1; defined names;
structured table refs; `_xlfn.`/`@` matrix; 1900/1904 dates; full coercion and
non-transitive equality; array lifting/broadcasting; wildcard matcher; lookup
hash cache; Tier 1 + Tier 2 functions (~190); formatting core (four-section,
number/date/time, elapsed).

**Gate:** Tier 1/2 golden corpus passes; `BenchmarkVLookupTable_50k` baseline;
no stale slab handles across return boundaries.

### v3 — Dynamic arrays & modern Excel (delivered)

**Scope:** spill lifecycle and ghost consistency; `#SPILL!`; `A1#`; CSE atomic
commit; array shaping (`FILTER`, `SORT`, `SORTBY`, `UNIQUE`, `HSTACK`,
`VSTACK`, `TOCOL`, `TOROW`, `WRAPCOLS`, `WRAPROWS`, `TAKE`, `DROP`, `EXPAND`,
`CHOOSECOLS`, `CHOOSEROWS`, `TRANSPOSE`); Tier 3 text shaping; `LET`/`LAMBDA`,
`ISOMITTED`, TCO, combinators; nested-array rejection; resource caps.

**Gate:** recursive lambda works via defined name and `LET`;
`REDUCE(0, SEQUENCE(100000), ...)` completes; spill blocker tests pass
(upper-left priority, `#SPILL!` ghosts `TypeEmpty`, `@A1#`); nested arrays →
`#CALC!`; `BenchmarkDynamicArraySpill_10k` baseline.

### v4 — Concurrency & performance (delivered)

**Scope:** point-to-point + range + closure dependency graph; volatile/dynamic
deps, volatile memo, wave clock; MTC pipeline (BFS/`InDegree`, work-stealing
queues, worker pool, coordinator commit, spill wave loop, snapshot publish,
cancellation); Tarjan SCC/iterative solver; two-tier `ObjSlab`/
`TransientSlab`/`DurableSlab`/`CopyPromoteHandle`/pin sets; `ColumnSegment`
promotion/demotion + `BlockColumnSegment`; `PrecisionAsDisplayed`; deterministic
PRNG; cooperative cancellation.

**Gate (passed):** `BenchmarkLinearChain_100k < 25 ms`;
`BenchmarkFanOut_100k < 20 ms`; `BenchmarkColumnarSum_1M < 5 ms`; 1M cells
`<45 MB` heap and `<1 ms` GC pause; iterative solver convergence/
non-convergence parity; 1-worker vs 8-worker bit-for-bit determinism;
cancellation rollback consistency; zero races with N=8.

**Status:** implemented in full, including two-tier slabs, pin sets, column
segments, CoW snapshot descriptors, work-stealing stats, and on-demand snapshot
publishing. OTel span export remains deferred to keep zero dependencies
(telemetry exposed through `EngineStats`/`RecalcPatch`).

### v5 — File fidelity, structure & what-if (delivered)

**Scope:** full streaming `.xlsx` (all cell types, shared formulas, `calcPr`/
`workbookPr`, dynamic-array metadata, `_xlfn.`, `_xHHHH_`/`xml:space`,
`calcChain`), unknown ZIP part/extLst passthrough, structural row/col/sheet
edits + AST rewrite/reindex, copy/cut/paste, undo/redo with pin sets and
truncation reclamation, `GoalSeek`, `{=TABLE(...)}`/data tables, `RecalcPatch`,
`EngineStats`, `.calcbin`, advanced formatting (fractions/scientific/accounting/
locale/calendar/CJK). Deferred to future product v2 (preserve verbatim only):
AutoFilter evaluation, conditional formatting/data validation evaluation, pivot
refresh.

**Gate:** real-world round-trip corpus (10+ files) zero corruption; `TEXT()`
golden parity across format classes; `FORMULATEXT` rewritten formula; structural
edit + shared-formula tests; undo of sheet deletion restores handles; redo
preserves pins; truncation reclaims; `GoalSeek` converges/rolls back.

---

## 5. Post-v5 Excel UX track (implemented)

After v5, the engine improved in vertical UX slices before the full Prod-ready
hardening gate. UX-0 and UX-1 came first because they affect file semantics and
the mutation/calculation architecture; later slices are independent.

### UX-0 — Fidelity foundations

- Preserve unsupported formulas as opaque formulas with cached values
  (`SetOpaqueFormula`, `FormulaText`, `FORMULATEXT`, `ISFORMULA`, structural
  rewrite, copy/move, undo/redo, `.calcbin`, `.xlsx`).
- Preserve rich-text string runs per cell (`Snapshot.RichText`) across shared/
  inline strings and round-trip; overwrite clears rich metadata.
- Preserve original table XML (`PackageExtras.TableXML`) and patch id/ref/name/
  header/totals attributes; regenerate only when columns diverge.
- Tests: unsupported formula round-trip/edit; rich-text lifecycle; table XML
  preservation/patching.

### UX-1 — Recalculation architecture

- Incremental dirty-set recalculation via cached reverse precedence graph,
  range/name/structured-ref/spill/CSE/data-table readers; volatile/dynamic
  cells reseed each wave, dynamic dependencies converge through extra passes,
  spill-footprint growth expands the dirty closure, and partial waves retry
  instead of rerunning the whole workbook.
- Calculation modes `CalcManual`/`CalcAuto`/`CalcAutoExceptTables`;
  `BeginBatch`/`CommitBatch`; `EngineStats.PendingDirtyCount`.
- `PrecisionAsDisplayed` parsing/writing (`calcPr`) and commit-phase rounding.
- Tests: dirty closure vs cold recalc; range/spill invalidation; incremental
  volatile/dynamic/spill/data-table closure; manual/auto modes; batch
  coalescing; precision rounding; benchmark updates (dirty input each
  iteration).

### UX-2 — Editing & clipboard UX

- Fill series (`FillSeries` modes copy/linear/days/weekdays/months/years with
  formula translation).
- Paste special (`PasteSpecial` values/formats/formulas/transpose/column
  widths/skip blanks).
- Cross-sheet `MoveRange` with qualified reference rewriting.
- `SortRange`, `FindAll`/`FindReplace`, `ClearContents`/`ClearFormats`.
- Grouped undo names (`BeginUndoGroup`/`EndUndoGroup`) and `SetUndoDepthLimit`.
- Merged-cell write semantics; sheet visibility/hidden rows/cols feeding
  `SUBTOTAL`/`AGGREGATE`; sheet/workbook protection flags with xlsx/calcbin
  round-trip.
- Documented limits: hidden columns round-trip as metadata but did not filter
  `SUBTOTAL`/`AGGREGATE` at the time; hidden-column filtering was added in
  `1.17.0`. (Paste transpose of formulas, protection password hashes, and
  per-permission protection options were added later in the post-1.4.1
  gap-closure work.)

### UX-3 — Formula parity & diagnostics

- Whole-column/row references (`A:A`, `1:1`) across parser, evaluation,
  rewriting, `ShiftFormula`, `INDIRECT`, R1C1; dependency/precedent tracking
  avoids expanding full dimensions.
- Multi-area `AREAS` and union references; `CELL("filename")` via
  `WorkbookInfoResolver`; fuller `CELL("format")` `D1`–`D9`.
- R1C1 shorthand (`C1`, `R1`, ranges, whole row/column).
- `Precedents`/`Dependents`, positioned `*formula.ParseError`, `SpillBlocker`.
- Broader localized function/boolean aliases and localized error literals.

### UX-4 — Formatting & analysis UX

- Structured format metadata (`FormatMeta`/`SectionMeta`/`FormatColor`/
  `DisplayResult`) and unified display APIs (`CompileFormat`,
  `CompileFormatCached`, `DisplayNumber`/`DisplayText`, `Workbook.Display`/
  `DisplayWithOptions`).
- Calendars: Hijri, Thai Buddhist, Japanese era; locale currency grouping;
  bounded compiled-format LRU cache.
- `GoalSeekWithOptions`; 1D/2D data tables with `CalcAutoExceptTables`/`.calcbin`
  and structural shifts; named scenario evaluation/restoration.
- Documented limits: direct formatter APIs parse per call while cache backs
  compiled APIs. OOXML data tables and scenario persistence were added later
  in the post-1.4.1 gap-closure work.

### UX-5 — Large workbook & release hardening

- Streaming worksheet XML reader (`xlsx/stream.go`) with single-read metadata/
  table/extra collection; two-pass cell application.
- Size-gated shared-formula compression on write (`xlsx/shared.go`) over 2D
  rectangular blocks and row/column runs, verified by `formula.ShiftFormula`,
  excluding array/opaque formulas.
- Fuzz targets `FuzzFormulaEngine`, `FuzzStreamWorksheet`,
  `FuzzOOXMLTextRoundTrip`, `FuzzReadArchive`; hardening/fuzz fixes
  (`_xHHHH_` encoder boundary, overlapping CSE undo/redo, array replacement
  footprint, CSE-aware spill blocking/cleanup, out-of-wave scheduling guards,
  cancellation polling in `SEQUENCE`/`RANDARRAY`).
- 12-file LibreOffice corpus with two-pass round-trip and opt-in reopen;
  golden corpus expanded to 648 cases; seven missing blocker benchmarks added
  and passing local targets.
- Excel desktop-VM oracle (`tools/oracle`) regenerated 648 cases as Excel 16.0
  build 20625 ground truth; parity fixes (`POWER(0,0)` → `#NUM!`, `INDEX` zero
  axis/sub-array, `RANK.AVG` fixture layout).
- Real-world Apache POI corpus (21 files), `TestRealWorldCorpusRoundTrip`, and
  `tools/oracle/reopen.sh` verifying 33/33 exported corpus workbooks reopen in
  desktop Excel without repair.
- Supporting documentation: consolidated docs under `docs/`, package/API Godoc,
  README/HOW_TO_USE/VERSIONING.

### Post-1.4.1 app-enablement & analytics additions (implemented)

These additive improvements prepare the engine for a future Wails/JSON app and
BI-style analytics without adding UI code or dependencies:

- **Serialization-friendly viewport/patch API** (`engine/serialize.go`):
  `CellValueData`, `CellUpdate`, `PatchUpdate`, `DisplayCell` with JSON tags;
  `EncodePatch` resolves interned strings/errors; `ViewportCells` returns sparse
  row-major formatted cells with display metadata; `format` display metadata
  structs gained JSON tags. Tests: `TestEncodePatchJSON`, `TestViewportCells`.
- **Repeatable benchmark sign-off harness** (`tools/benchsignoff/`): pins
  `GOMAXPROCS` (default 6), runs multi-trial benchmarks, parses standard/custom
  metrics, checks §12.2 and blocker targets on the worst trial, and records
  Go/CPU/memory/governor/temperature context in text/JSON. Tests cover parser
  and target-failure detection.
- **Optional columnar analytics package** (`columnar/`): immutable nullable
  typed columns, builders, accessors/stats, `Select`/`Filter`/`Take`/`SortBy`,
  `GroupBy` with `AggCount`/`AggSum`/`AggMin`/`AggMax`/`AggMean`, and
  `WithName`. Engine bridges: `Snapshot.ColumnarTable` (range type inference)
  and `Snapshot.ColumnarTableFromTable` (Excel table data rows). Tests cover
  column primitives, table operations, aggregates, grouping, and both bridges.
- **Concrete README gaps closed**:
  - `formula.TransposeFormula` + `PasteSpecial` transpose of formula cells
    (axis-swapped relative references, range/whole-row/column orientation).
  - OOXML `<f t="dataTable">` read/write mapped to `DataTable` metadata,
    including `dt2D`/`dtr` and `r1`/`r2` input cells.
  - Named scenarios persisted in `.calcbin` and `.xlsx` `<scenarios>`
    (`comment`/`user`/`locked`/`hidden` preserved).
  - `PasswordHash` models legacy 16-bit and modern algorithm/salt/spin hashes;
    sheet/workbook protection hashes round-trip through `.xlsx`/`.calcbin`
    with `SetSheetProtectionPassword`, `VerifySheetPassword`,
    `SetWorkbookStructurePassword`, and `VerifyWorkbookStructurePassword`.
- **Pivot, incremental, and permission closure**:
  - `GETPIVOTDATA` with `formula.PivotResolver`, engine `PivotTable`/
    `PivotDataField`/`PivotRecord` models (`SetPivotTable`, `PivotTables`,
    snapshot access), OOXML pivot-cache/table parsing on `.xlsx` read, and
    `.calcbin` pivot persistence.
  - Full incremental recalculation for volatile/dynamic formulas (per-wave
    volatile reseeding and dynamic dependency convergence), dynamic-array/CSE
    spill footprints (growth-aware reader expansion, blocked-spill blocker
    dependency edges), and data tables (margin/reader dependencies and
    deferred-table flush), with no full-workbook fallback for those features.
  - `SheetProtectionOptions` (`DefaultSheetProtectionOptions`,
    `SetSheetProtectionOptions`, `SheetProtectionOptions` on workbook and
    snapshot) and workbook `lockWindows`/`lockRevision`
    (`SetWorkbookProtectionOptions`) round-trip through `.xlsx`/`.calcbin`.
- These features are backward-compatible additions shipped in `1.5.0`;
  Production Readiness gate evidence is recorded in §6 below.

---

## 6. Production-readiness hardening gate

No new capability; the release gate:

1. All Production Readiness Blockers green in CI, on the golden corpus, under
   `-race`.
2. `go test -fuzz=FuzzFormulaEngine -fuzztime=1h` with zero panics and zero
   invariant violations.
3. Real-world `.xlsx` corpus (10+ files) round-trips with zero corruption/
   repair dialogs.
4. All §12.2 benchmarks meet targets on the reference hardware (6-core, 14 GB
   at `GOMAXPROCS=6`).
5. Golden corpus (500+ cases) passes against Excel ground truth: exact for
   integers/booleans/strings/dates/errors, `1e-12` for transcendental/financial,
   `1e-7` for iterative solvers (851 Excel-authored golden cases across 15 fixtures).

Supporting work: README quickstart, Godoc for public APIs, HOW_TO_USE.md with
the adding-a-function checklist, and architecture/implementation/test/
documentation docs (complete).

### Gate evidence status

| Gate item | Status |
|---|---|
| All blockers green under `-race` | Passed for `1.5.0` sign-off: `go test ./...` and `go test -race ./...` green; race, golden, and corpus reruns clean |
| `FuzzFormulaEngine` hardening | Passed for `1.5.0`: prior 1-hour campaign (31,087,949 executions, zero failures) plus post-fix hardening campaign (10 minutes / 5,375,097 executions, zero failures) with saved parity seeds for overlapping footprints/SCCs, blocked-spill blockers, CSE/data-table owners, and filtered static-schedule ordering; a full fresh 1-hour campaign is recommended before future semantic changes |
| Real-world corpus 10+ files round-trip | Passed: 21 real + 12 synthetic; two-pass idempotence |
| Zero Excel repair/reopen | Passed: 33/33 exported workbooks reopen in Excel 16.0 build 20625 (`tools/oracle/reopen.sh`, rerun for `1.5.0` sign-off) |
| §12.2 benchmarks on 6-core/14 GB gate at `GOMAXPROCS=6` | Passed: `go run ./tools/benchsignoff` on AMD Ryzen 7 7730U (16 logical CPUs, 15 GiB, `GOMAXPROCS=6`, powersave governor, 70 °C recorded) — 10/10 target checks, 0 failed; worst trials: `LinearChain_100k` 18.09 ms (<25 ms), `FanOut_100k` 12.89 ms (<20 ms), `ColumnarSum_1M` 1.38 ms (<5 ms), `CancellationLatency` 57.7 µs (<500 µs), `Memory_1M` 18.01 MB heap / 0.042 ms GC pause, `VLookupTable_50k` 400.8 ns, `DynamicArraySpill_10k` 23.4 µs, `InternerGrowth` 80,010 bytes, `UndoRedoStackTruncation` 3,008 bytes |
| 500+ golden cases | Passed: 851 Excel-authored cases across 15 fixtures (desktop-VM ground truth; 21 environment-dependent breadth cases covered by hand tests) |
| Supporting docs + Godoc | Complete |

### Release decision

`1.5.0` was cut on 2026-12-19 after the sign-off checks above. Optional
future work (separate app/policy track): UI, interactive pivot/chart editing,
and OTel span export (only if the dependency policy changes). Engine-side
pivot refresh, data-validation/conditional-format rule editing, appending
authored cell styles, AutoFilter/table extras, content and layout authoring,
formula breadth expansion, chart authoring depth, and pivot/robustness/CLI work
shipped in `1.6.0`–`1.19.0`.

---

## 7. Blocker → version ownership

Each Production Readiness Blocker must be green by the end of the version
shown.

| Blocker | Green by |
|---|---|
| Dynamic deps (`INDEX`/`OFFSET`/`INDIRECT`) dirty dependents | v2 |
| Volatile memo is per-top-level-cell, not per-wave | v2 |
| `NOW()` frozen per wave | v2 |
| `INDEX` array `row_num`/`column_num` → `#VALUE!` on any `0` | v2 |
| `SUMPRODUCT`/`MMULT` mismatch → `#VALUE!` | v2 |
| `VLOOKUP`/`XLOOKUP` bisection parity on unsorted input | v2 |
| Non-transitive equality | v2 |
| `ROUND` half-away-from-zero + epsilon snapping | v2 |
| `MaxInternedBytes` + epoch sweep | v2 |
| `TEXT()` parity, all format classes | v2 core / v5 advanced |
| Negative zero never displays `-0.00` | v2 |
| Spill ghost reads consistent across all access paths | v3 |
| `#SPILL!` would-be ghosts are `TypeEmpty` | v3 |
| Closure-captured cells dirty the host | v3 |
| `PrecisionAsDisplayed` consistent across direct/ghost/spill-ref | v3 |
| `LET`-bound lambda recursion matches defined-name recursion | v3 |
| `REDUCE`/`SCAN` omitted initial value matches Excel | v3 |
| `MaxArrayCells` enforced on every allocation | v3 |
| `MaxTailIterations` bounds runaway TCO | v3 |
| `MaxLambdaRecursion` bounds non-tail recursion on heap-backed VM frames (Excel 5,460/5,459 boundary) | v3 (revisited) |
| `ObjSlab` generation mismatch → invariant panic | v1 (single-tier) / v4 (two-tier) |
| Cancellation leaves consistent pre-wave snapshot | v1 (single) / v4 (MTC) |
| MTC bit-for-bit deterministic given fixed seed | v4 |
| Spill anchor priority deterministic across scheduling | v3 (single) / v4 (MTC) |
| Iterative SCC non-convergence → `#NUM!` for all members | v4 |
| 1M cells `< 45MB` heap, `< 1ms` GC pause | v4 |
| Real-world `.xlsx` round-trip preserves all ZIP parts | v5 |
| Shared formulas survive structural edits | v5 |
| `1904` date system round-trips | v5 |
| `_xlfn.` prefixes restored on save | v5 |
| `_xHHHH_` escaping + `xml:space` survive round-trip | v5 |
| Unknown ZIP parts and `<extLst>` pass through verbatim | v5 |
| Undo of sheet deletion restores handles intact | v5 |
| Redo after undo preserves pin sets | v5 |
| Stack truncation reclaims `PrePins`/`PostPins` | v5 |
| `FORMULATEXT` returns rewritten formula after structural edits | v5 |

---

## 8. Ordering rules

1. Build v1's thin compute core before deep subsystems; do not front-load
   two-tier slab, MTC, spills, or `ColumnSegment`.
2. Golden tests are written in parallel with functions, not after.
3. Single-threaded correctness before MTC; never debug races on semantic bugs.
4. Two-tier `ObjSlab` is isolated in v4 with dedicated property tests.
5. `ColumnSegment` is a v4 optimization; `ForEachBlock` interface fixed in v1.
6. `.xlsx` round-trip is a v1 deliverable and extended to full fidelity in v5.
7. Fix the spec before v2; apply v1-surfaced spec corrections first.
8. The Excel oracle is a v1 dependency and must exist before the function
   avalanche.

### App-value ordering (long run)

When the separate app track starts, re-weight the roadmap for app value:

| Move earlier (app value) | Move later (engine optimization) |
|---|---|
| File fidelity: real-world `.xlsx` round-trip | MTC concurrency |
| Formatting/display parity | Two-tier `ObjSlab` / copy-promotion |
| Structural edits + undo/redo | `ColumnSegment` memory optimization |
| Common-function breadth users actually type | Warm-up/flake reduction, exotic parity |

Consider an "app-readiness" gate after v3 (fidelity + formatting + structural
edits/undo usable), deferring v4 MTC/memory work until interactive performance
demands it.

---

## 9. Versioning and release process

Policy details live in [`VERSIONING.md`](../VERSIONING.md). Summary:

- Semantic Versioning 2.0.0; `VERSION` is the source of truth (`MAJOR.MINOR.PATCH`).
- Git tags use `vX.Y.Z` (annotated preferred).
- Pre-1.0 API is unstable; major version 2+ requires a `/v2` module path suffix.
- Release checklist: `go vet ./...`, `go test ./...`, `go test -race ./...`,
  update `VERSION`, move changelog `Unreleased` entries into a dated section,
  commit, tag, push, optionally verify module consumption.

---

## 10. Changes vs. earlier phased plan

- Reoriented from subsystems to capability versions with a defined shippable
  v1 and a Prod-ready finish line.
- Deferred the riskiest subsystems (two-tier `ObjSlab`, MTC, `ColumnSegment`)
  to v4.
- Promoted the Excel oracle to a v1 dependency with checked-in JSON fixtures
  and Linux-only CI consumption.
- Removed the obsolete pre-phase; the architecture/spec is implemented and
  documented.
- Mapped every Production Readiness Blocker to its owning version.
