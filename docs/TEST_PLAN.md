# Test Plan + Test Cases

This document defines how `calc-go-engine` is verified and inventories the
test cases, fixtures, fuzzing, benchmarks, and release-gate evidence.

Related documents:

- [PROJECT_SPECIFICATIONS.md](PROJECT_SPECIFICATIONS.md) — requirements.
- [ARCHITECTURE_AND_STRUCTURE.md](ARCHITECTURE_AND_STRUCTURE.md) — design.
- [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md) — roadmap and gates.
- [PROJECT_DOCUMENTATION.md](PROJECT_DOCUMENTATION.md) — API reference.

---

## 1. Test strategy and scope

The project is a Go library with a strict Excel-parity and file-fidelity
contract. Verification is layered:

| Layer | Tool / command | Purpose |
|---|---|---|
| Static checks | `gofmt -l .`, `go vet ./...` | Formatting, compile/lint correctness |
| Unit tests | `go test ./...` | Package-level semantics and APIs |
| Race tests | `go test -race ./...` | Concurrency/snapshot safety, deterministic workers |
| Golden parity | `TestGoldenFixtures`, `TestGoldenCorpusSize` | Formula semantics: 963 Excel-authored cases across 16 fixtures |
| Corpus round-trip | `TestCorpusRoundTrip`, `TestRealWorldCorpusRoundTrip` | Two-pass `.xlsx` round-trip idempotence (12 + 21 files) |
| Excel reopen | `tools/oracle/reopen.sh` | Desktop Excel opens exported workbooks without repair (33/33) |
| Optional LibreOffice reopen | `CALC_XLSX_CORPUS_REOPEN=1 go test ./xlsx` | Headless LibreOffice conversion smoke check |
| Fuzzing | `go test -fuzz=...` | Parser/VM/VM-engine/stream/OOXML/archive robustness |
| Benchmarks | `go test -bench=... -run '^$'` | §12.2 latency/throughput, memory/GC, blocker baselines |
| Benchmark sign-off | `go run ./tools/benchsignoff` | Pinned `GOMAXPROCS`, multi-trial stats, hardware/governor/thermal context, target checks |
| CI | GitHub Actions | Runs gofmt/vet/test/race on Linux with Go from `go.mod` |

Coverage scope includes all public packages: `cell`, `engine`, `formula`,
`intern`, `pkg/format`, `storage`, `xlsx`, plus internal helpers and tooling.

---

## 2. Oracle and golden-fixture strategy

### 2.1 Primary oracle: desktop Microsoft Excel

Only Excel can validate bug-for-bug quirks (1900 phantom leap day, midpoint
bisection on unsorted lookups, `DATEDIF`, non-transitive equality, floating
point rounding). Excel is the authority.

- **Environment:** Windows VM with licensed desktop Excel, driven through
  WinApps/FreeRDP RemoteApp from Linux and PowerShell COM
  (`Excel.Application`, `Formula2`, `CalculateFullRebuild`, `.Value2`/`.Text`).
- **Implementation:** `tools/oracle/` (`main.go`, `oracle.ps1`, `run.sh`).
  `oracle emit` builds a manifest; `oracle merge` writes Excel values and
  provenance metadata back to `formula/testdata/*_golden.json`.
- **Current fixture provenance:** `source: desktop-vm`, Excel `16.0 (build
  20625)`, locale `en-US`, date system `1900`.
- **CI independence:** checked-in JSON fixtures are consumed by Go tests on
  Linux; CI never needs Excel, Windows, or a license.

### 2.2 Secondary oracle: LibreOffice Calc

Headless LibreOffice (`soffice --convert-to`) is used only for gross
differential smoke checks and file reopen checks. It is never the authority;
Excel wins on disagreements, and known LibreOffice divergences are excluded
from fixtures.

### 2.3 Tertiary corpora (breadth + fidelity)

Checked-in `.xlsx` corpora under `xlsx/testdata/`:

- `corpus/`: 12 synthetic workbooks (values, formulas, styles/formatting,
  merges/layout, cross-sheet refs/defined names, rich text/hyperlinks, dates,
  errors, large grid, Unicode/whitespace, tables, data validation).
- `corpus_real/`: 21 Apache POI workbooks (Apache-2.0, provenance in
  `SOURCES.json`) covering charts/chart sheets, drawings, pivots, tables,
  comments, data validations, conditional formatting, shared formulas,
  hyperlinks, Unicode sheet names, newline formulas, dates, dynamic arrays,
  and formula-evaluation matrices. Files that desktop Excel cannot open at all
  (for example historical `123233_charts.xlsx`) are excluded.

Both corpora run two-pass round-trip idempotence tests; the combined 33
workbooks are exported and opened in desktop Excel by `tools/oracle/reopen.sh`.

### 2.4 Hand-authored tests

High-risk cases (production readiness blockers, spill ordering, structural
rewrites, locale/calendar formatting, slab generations, concurrency) are
covered by named Go tests in addition to golden fixtures.

### 2.5 Tolerance policy

- **Bit-exact:** integers, booleans, strings, dates, error codes, spill
  boundaries, structural/document equality.
- **`1e-12` relative:** floating-point and transcendental functions
  (`NORM.DIST`, `STDEV.S`, `PERCENTILE`, etc.).
- **`1e-7`:** iterative financial solvers (`IRR`, `XIRR`, `RATE`,
  `GoalSeek`) plus exact discrete index parity for bisection fallthrough.

Fixture JSON records expectation kind (`number`/`text`/`bool`/`error`) and
optional per-case tolerance; fixtures record `meta.source`, `excelVersion`,
`generated`, `locale`, and `dateSystem`.

---

## 3. Golden corpus

Sixteen fixtures under `formula/testdata/` total **963 cases**, all
Excel-authored via `tools/oracle` against desktop Microsoft Excel 16.0 build
20625; a fixture file may define a `layout` of input cells used by formulas.

| Fixture | Cases | Focus |
|---|---:|---|
| `stats_golden.json` | 21 | Statistics and criteria functions |
| `datetime_golden.json` | 28 | Dates, times, workday/networkdays, DATEDIF, TEXT |
| `v2_golden.json` | 23 | Math, information, text, SUBTOTAL, SUMPRODUCT |
| `financial_golden.json` | 13 | PMT/FV/PV/NPER/RATE/NPV/IRR/IPMT/PPMT |
| `lookup_golden.json` | 12 | HLOOKUP/VLOOKUP/INDEX/MATCH/OFFSET/INDIRECT/ADDRESS |
| `extended_golden.json` | 69 | Distributions, depreciation, extended v2, Tier 1 helpers |
| `math_golden.json` | 134 | Rounding, log/exp, combinatorics, trig/hyperbolic |
| `stats_extra_golden.json` | 70 | Descriptive stats, ranking, percentiles, regression |
| `criteria_golden.json` | 33 | COUNTIF/SUMIF/AVERAGEIF/MAXIFS/MINIFS/wildcards |
| `text_golden.json` | 65 | Text extraction, search, join, TEXT format classes |
| `date_extra_golden.json` | 51 | Date/time arithmetic, DATEDIF, YEARFRAC, workdays |
| `lookup_extra_golden.json` | 43 | LOOKUP, MATCH modes, INDEX, ADDRESS, INDIRECT, OFFSET |
| `financial_extra_golden.json` | 34 | Financial functions, MIRR/XNPV/XIRR, depreciation |
| `info_logical_golden.json` | 52 | IF/IFS/SWITCH, IS* predicates, TYPE, ERROR.TYPE |
| `breadth_golden.json` | 203 | Formula breadth parity: engineering, distributions/tests/regression, financial, web/text, modern data |
| `registry_golden.json` | 112 | Remaining deterministic built-ins promoted from hand tests to desktop-VM ground truth |
| **Total** | **963** | Gated at ≥500 by `TestGoldenCorpusSize` |

`registry_golden.json` was promoted to `source: desktop-vm` by
`./tools/oracle/run.sh` on 2026-12-22 (Excel 16.0 build 20625).
Functions intentionally excluded from desktop-VM golden coverage (72) remain
covered by Go hand tests/resolvers: `ANCHORARRAY`, `ARRAYFORMULA`,
`ARRAY_CONSTRAIN`, `ASC`, `ASEC`, `ASECH`, `AVERAGE.WEIGHTED`, `CALL`, `CELL`,
`COUNTUNIQUE`, `COUNTUNIQUEIFS`, `CUBEKPIMEMBER`, `CUBEMEMBER`,
`CUBEMEMBERPROPERTY`, `CUBERANKEDMEMBER`, `CUBESET`, `CUBESETCOUNT`,
`CUBEVALUE`, `DBCS`, `DETECTLANGUAGE`, `EPOCHTODATE`, `EUROCONVERT`, `FLATTEN`,
`FORECAST.ETS`, `FORECAST.ETS.CONFINT`, `FORECAST.ETS.SEASONALITY`,
`FORECAST.ETS.STAT`, `FORMULATEXT`, `GETPIVOTDATA`, `GOOGLEFINANCE`,
`GOOGLETRANSLATE`, `HYPOT`, `IMAGE`, `IMPORTDATA`, `IMPORTFEED`, `IMPORTHTML`,
`IMPORTRANGE`, `IMPORTXML`, `ISEMAIL`, `ISFORMULA`, `ISURL`, `IMTANH`, `JIS`,
`JOIN`, `NOW`, `ODDLYIELD`, `PHONETIC`, `PY`, `QUERY`, `RAND`, `RANDARRAY`,
`RANDBETWEEN`, `REGEXMATCH`, `REGISTER`, `REGISTER.ID`, `RELATED`, `RTD`,
`SHEET`, `SHEETS`, `SINGLE`, `SORTN`, `SPARKLINE`, `SPLIT`, `STOCKHISTORY`,
`TABLEJOIN`, `TODAY`, `TO_DATE`, `TO_DOLLARS`, `TO_PERCENT`, `TO_PURE_NUMBER`,
`TO_TEXT`, `WEBSERVICE`.

Example fixture shape:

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
    {"id": "pmt", "formula": "=PMT(0.08/12,10,10000)", "kind": "number", "number": -1037.03208935915}
  ]
}
```

`TestGoldenFixtures` discovers every `testdata/*_golden.json` automatically.
`breadth_golden.json` was promoted from reference-derived values to desktop-VM
ground truth (203 cases). 21 breadth cases were excluded because the Excel VM
run depended on build/add-in availability, locale, network, permissions, or
linked-data-type state, or differed from the engine in documented behavior
(`ASEC`/`ASECH`, `RANK` array alias, `PHONETIC`, `ASC`/`DBCS`, `EPOCHTODATE`,
`FIELDVALUE`, `EUROCONVERT`, `WEBSERVICE`, `STOCKHISTORY`, `PY`,
`ODDLYIELD` odd-last schedule, `FILTERXML` attribute coercion, and
`TRIMRANGE` empty-range error). They remain covered by hand tests in
`formula/builtins_breadth_test.go` along with other cases outside the golden
corpus (for example `INFO("system")`, `XLOOKUP`/`XMATCH`,
`NETWORKDAYS.INTL`/`WORKDAY.INTL`, `DAYS`, text-shaping family).

---

## 4. Test-category matrix and key cases

### 4.1 Core value/coercion/date cases

| Area | Key test cases / assertions |
|---|---|
| Coordinate packing/bounds | `TestCoordRoundTrip`, `TestCoordBounds`, `TestSheetBounds` |
| A1/column math | `TestColumnName`, `TestColumnIndex`, `TestParseA1` |
| Value layout/invariants | `TestCellValueSize` (16 bytes), `TestConstructorsValidate`, `TestNewNumberNormalizesNonFinite`, `TestAssertStoredRejectsRuntimeValues`, `TestValidateRejectsDirtyEmpty` |
| Coercion/equality | `TestToNumberMatrix`, `TestEqualityQuirks` (non-transitive `Empty==0`/`Empty==""`/`Empty==FALSE` vs `0==""` false), `TestEqualPropagatesError`, `TestCompareTypeOrder`, `TestArithmetic`, `TestNegateAndPercent`, `TestConcat` |
| Date serials | `TestDateToSerial`, `TestSerialToDate`, `TestDateSerialRoundTrip`, `TestDate1904System`, `TestDateTwoDigitYearWindow` |
| General/negative zero | `TestFormatGeneral`, `TestGeneralFormatNegativeZero` |

### 4.2 Formula language / parser / VM cases

| Area | Key test cases |
|---|---|
| Precedence/operators | `TestArithmeticPrecedence` (`-2^2`, `2^3^2`, unary chains), `TestCompileErrors` |
| Errors/empty refs | `TestErrorPropagation`, `TestEmptyRefArithmetic` |
| Array constants/lifting | `TestArrayConstantsAndLifting`, `TestArrayIFAndErrorLifting`, `TestArrayConstantParseErrors`, `TestArrayAwareAggregatesAndFunctions` |
| Lazy functions | `TestLazyIF`, `TestIFERRORAndIFNA`, `TestIFSChooseSwitch` |
| LET/LAMBDA/combinators | `TestLetAndLambda`, `TestLambdaNonTailRecursionDepth`, `TestCombinators`, `TestReduceLargeSequence`, `TestDefinedNameLambdaRecursion`, `TestNestedArrayAndLambdaRejectedAtCommit`, `TestFormulaUnknownFunctionAndDeferredLambdaName` |
| Spill refs/dynamic arrays | `TestDynamicArraySpillAndSpillRef`, `TestSpillRefOnArrayExpressions`, `TestSpillRefOnFootprintRange`, `TestSpillRefOnScalarIsRefError`, `TestImplicitIntersectionOnSpillRef` |
| Tables/structured refs | `TestStructuredReferences`, `TestStructuredReferenceParseErrors`, `TestStructuredReferenceNode` |
| Names/cross-sheet | `TestDefinedNameConstantAndRange`, `TestDefinedNameComposition`, `TestDefinedNameScopes`, `TestDefinedNameCycleAndMissing`, `TestCrossSheetReferences`, `TestSameFormulaTextOnDifferentSheets` |
| Rewriting/compat | `TestRewriteInsertRows`, `TestRewriteDeleteRowsAndCols`, `TestRewriteDeleteSheet`, `TestRewriteStructuredAndQualifiedNames`, `TestRewriteMovedFormulaContext`, `TestRewriteTolerantOpaque`, `TestRewriteMove`, `TestRewriteMovePartialOverlap`, `TestRewriteMoveCrossSheet`, `TestRestoreFuturePrefixes`, `TestShiftFormula`, `TestImplicitIntersection` |
| Localization/R1C1 | `TestTranslateLocalized`, `TestLocalizedRoundTrip`, `TestTranslateLocalizedBuiltInLocales`, `TestLocaleDateTimeParsing`, `TestLocaleCasingExtended`, `TestToR1C1`, `TestFromR1C1`, `TestR1C1RoundTrip`, `TestR1C1WorkbookInputReferenceStyleAndPersistence`, `TestReferenceStyleCalcPrRoundTrip`: conversion and localized locale tables/date parsing/casing, workbook R1C1 input/display and validation, reference-style snapshot/undo/`.calcbin`/`.xlsx` `refMode` persistence with canonical A1 storage |
| Function families | `TestTextFunctions`, `TestLogicalFunctions`, `TestInfoFunctions`, `TestMathFunctions`, `TestFinancialCore`, `TestProbabilityDistributions`, `TestDepreciationFunctions`, `TestVLookup`, `TestXLookup`, `TestIndex`, `TestMatch` |
| Whole refs/unions/CELL | `TestUX3WholeColumnRowEvaluation`, `TestUX3AreasUnionReferences`, `TestUX3IndirectWholeReferences`, `TestUX3CellFilename`, `TestUX3ParseErrors`, `TestUX3LocalizedErrorsAndAliases` |

### 4.3 Dependency graph, recalculation, concurrency

| Area | Key test cases |
|---|---|
| Chains/ranges/cycles | `TestFormulaDependencyChain`, `TestRangeDependency`, `TestCycleBecomesZeroAndDownstreamEvaluates`, `TestSelfReferenceCycle` |
| Patches/snapshots | `TestPatchReportsChangesThenStabilizes`, `TestSnapshotIsolation`, `TestSnapshotConcurrentRead`, `TestEngineStatsAndPatchMetadata` |
| Dynamic deps/clock | `TestDynamicDependencies`, `TestDynamicDependencyCacheIncrementalTracking`, `TestDynamicDependencyCacheFormulaEditReset`, `TestDynamicDependencyPassBudgetAndPersistence`, `TestDynamicDependencyCycleZeroed`, `TestWaveClockFrozen`, `TestDynamicDepRecording` |
| Deterministic PRNG | `TestRandomDeterminismAndEpoch`, `TestRandomEntropyMode`, `TestRandomStableAcrossDynamicPasses`, `TestRandAndRandBetween` |
| Incremental recalc | `TestIncrementalDirtyClosureMatchesColdRecalc`, `TestIncrementalDefinedNameAndFormulaRewire`, `TestVolatileAndDynamicFormulasIncremental`, `TestDynamicArraySpillInvalidation`, `TestCalcModesManualAutoAndBatch`, `TestIncrementalVolatileAndDynamicDeps`, `TestIncrementalSpillGrowthExpandsReaders`, `TestIncrementalDataTableMarginAndReader`, `TestIncrementalCSEFootprintAndDataTableBodyEdits`, `TestIncrementalBlockedSpillNewBlocker` |
| Iterative cycles | `TestIterativeConvergentCycle`, `TestIterativeNonConvergenceSetsAllMembersNum`, `TestIterativeSettings` |
| Cancellation | `TestCancellationRollsBackWave`, `TestPreCanceledContextReturnsError`, `TestCancellationDuringArrayGeneration` |
| MTC determinism/stats | `TestWorkerDeterminism`, `TestWorkStealingStatsAndDeterminism`, `TestStatsPlumbingForSequentialWave` |
| Closure deps | `TestClosureCaptureDependencyOrdering` |

### 4.4 Dynamic arrays, slabs, segments

| Area | Key test cases |
|---|---|
| Spill lifecycle/ghosts | `TestDynamicArraySpillAndSpillRef`, `TestSpillBlockedAnchor`, `TestSpillBlockedByFormulaCell`, `TestSpillGhostWriteProtection`, `TestSpillDependencyOrdering`, `TestSpillPatchIncludesGhosts`, `TestArrayCriteriaSpill`, `TestCSEArrayFormula` |
| Spill + CSE fixes | `TestUndoOverlappingArrayKeepsOtherFormula`, `TestRedoFormulaAfterStructuralUndoRestoresProgram`, `TestSetArrayFormulaInvalidFormulaPreservesFootprint`, `TestSpillBlockerWithCSEArrayIsOrderIndependent`, `TestSpillCleanupPreservesCSEArrayFootprint` |
| Slabs | `TestSlabAllocGetFree`, `TestSlabReuseBumpsGeneration`, `TestSlabStaleHandlePanics`, `TestSlabDoubleFreePanics`, `TestTransientSlabAllocResetStale`, `TestDurableSlabAllocSetFree`, `TestCopyPromoteHandleSharedGraph`, `TestCopyPromoteHandleCyclicGraph`, `TestCopyPromoteCyclicLambdaClosure`, `TestVMTransientSlabResetPerRun`, `TestDurableSlabSpillPinsAndReclamation` |
| Column segments | `TestColumnSegmentPromotionAndVectorizedStats`, `TestColumnSegmentDemotionAndSpillBlocking`, `TestColumnSegmentStructuralEditsAndUndo`, `TestColumnSegmentColumnAndSheetReindex`, `TestColumnSegmentSnapshotCoWAndUndo`, `TestRangeViewForEachBlockAndSegOffsetInvariant` |

### 4.5 Editing, structure, undo, what-if

| Area | Key test cases |
|---|---|
| Structural edits | `TestInsertDeleteRows`, `TestInsertDeleteColsAndMeta`, `TestDeleteWholeRangeBecomesRef`, `TestTableStructuralEditsRewriteStructuredRefs`, `TestTableColumnInsertAndDeleteTable`, `TestDeleteRowsRemovesTableAndRewritesRefs`, `TestDeleteSheetRewritesStructuredAndQualifiedNames`, `TestMoveRangeQualifiesMovedTableAndLocalNames`, `TestOpaqueFormulaTolerantStructuralRewrite`, `TestSpillReshapesWithStructuralEdit`, `TestDeleteSheetRewritesAndUndo`, `TestUndoDeleteSheetRestoresSpill`, `TestDeleteFirstSheetRemapsIDs` |
| Copy/move/paste/fill | `TestCopyRangeTranslationAndGhostGuard`, `TestCopyRangeIncludesSpillGhosts`, `TestMoveRangeRewritesPrecedents`, `TestMoveRangeSpillRangeAndGhostSubset`, `TestMoveRangePartialOverlapAndUndo`, `TestMoveRangeNegativeDeltaOverlapAndMovedFormula`, `TestCrossSheetMoveRange`, `TestPasteSpecialOptions`, `TestPasteSpecialSpillGhosts`, `TestFillSeriesModes` |
| Validation enforcement | `TestDataValidationEnforcement`, `TestDataValidationEnforcementRanges`, `TestDataValidationEnforcementTableRows` |
| Sort/find/clear | `TestSortRangeValuesFormulasAndUndo`, `TestSortBlankLastAndRejectsMerge`, `TestFindReplaceValuesFormulasAndRollback`, `TestClearContentsAndFormats` |
| Undo/redo | `TestUndoRedoHistory`, `TestUndoRedoSpillFootprint`, `TestUndoDisabled`, `TestUndoGroupsAndDepthLimit` |
| Merges/visibility/protection | `TestMergedCellWriteSemantics`, `TestHiddenRowsSubtotalAggregateAndVisibility`, `TestProtectionSemanticsAndCalcBin`, `TestProtectionPasswordHashes`, `TestProtectionPasswordHashXMLRoundTrip`, `TestModernProtectionHashXMLRoundTrip`, `TestProtectionOptionsAndWorkbookLocksRoundTrip`, `TestVisibilityHiddenRowsColsProtectionRoundTrip` |
| What-if/display | `TestGoalSeekConvergesAndRollsBack`, `TestUX4GoalSeekOptions`, `TestGoalSeekDefaultOptionsAndMethods`, `TestUX4DataTableColumnAndRow`, `TestUX4DataTableTwoDimensional`, `TestUX4DataTableCalcAutoExceptTables`, `TestCalcAutoExceptTablesDeferredTableWork`, `TestDataTableXMLRoundTrip`, `TestDataTableCachedBodyRefreshLoadAndFormulaText`, `TestDataTableXMLOneDimensionalRoundTrip`, `TestUX4Scenarios`, `TestScenariosCalcBinRoundTrip`, `TestScenarioXMLRoundTrip`, `TestScenarioCrossSheetInputsXLSXRoundTrip`, `TestUX4DisplayAPI` |

### 4.6 Formatting

| Area | Key test cases |
|---|---|
| General/number/date/text | `TestGeneral`, `TestNumber`, `TestNumberErrors`, `TestNumberWidth`, `TestDate`, `TestDateErrors`, `TestDate1904System`, `TestDateLocale`, `TestText`, `TestIsDatePattern` |
| Locale/calendars | `TestLocaleTablesAndDefaults` (input locales/date fields/extended display tables and LCIDs), `TestCJKTagsAndWeekdayTokens`, `TestJapaneseEraFormatting`, `TestUX4HijriThaiAndJapaneseCalendars`, `TestUX4DisplayLocalesAndCalendars` (expanded locale tables, extended LCIDs/native digits, Taiwan/Korean/Hebrew calendars, `B1`/`B2`), `TestUX4TextCalendarSystems`, `TestTextLocaleTagsAndCalendarErrors` |
| Metadata/cache/precision | `TestUX4DisplayMetadataAndCompiledCache`, `TestRoundToFormat` |

### 4.7 File I/O, fidelity, corpora

| Area | Key test cases |
|---|---|
| Basic round-trip | `TestRoundTrip`, `TestSaveOpen`, `TestMarshalContainsRequiredParts`, `TestDefinedNamesRoundTrip`, `TestStylesAndNumberFormatsRoundTrip`, `TestSheetLayoutRoundTrip`, `TestDate1904RoundTrip`, `TestReadSharedStringsAndFallback`, `TestSharedFormulas`, `TestTablesRoundTrip`, `TestReadTableParts` |
| Dynamic arrays | `TestRoundTripDynamicArraySpill`, `TestLegacyCSEArrayImportFixedFootprintAndPromotion`, `TestRoundTripBlockedSpillAndCalcError` |
| UX fidelity | `TestPackagePassthroughAndOOXMLText`, `TestPreservedSheetRelationshipIDsAndTableAllocation`, `TestFuturePrefixRestoreAndControlChars`, `TestSharedFormulaSurvivesStructuralEdit`, `TestUnsupportedFormulaPreservedRoundTrip`, `TestRichTextStringsRoundTrip`, `TestTableXMLPreservedAndPatched`, `TestPrecisionAsDisplayedCalcPrRoundTrip` |
| Streaming/compression | `TestUX5StreamingLargeWorksheet`, `TestUX5SharedFormulaWriteCompression`, `TestUX5SharedFormula2DBlockCompression`, `TestUX5ShortFormulasNotShared`, `TestUX5OOXMLTextRoundTripEdge`, `TestUX5StreamingMalformedXML` |
| Corpus round-trip | `TestCorpusRoundTrip` (12), `TestRealWorldCorpusRoundTrip` (21, requires ≥10) |
| Desktop Excel reopen | `tools/oracle/reopen.sh`: writes round-tripped 33 workbooks to `.oracle-tmp/exported`, opens each in Excel via `reopen.ps1`, and validates results; **33/33 clean** on Excel 16.0 build 20625 |
| LibreOffice reopen | `TestCorpusLibreOfficeReopen` (opt-in `CALC_XLSX_CORPUS_REOPEN=1`) |

### 4.8 CalcBin/persistence

`TestCalcBinRoundTrip`, `TestCalcBinOpaqueAndRichRoundTrip`,
`TestCalcBinPrecisionRoundTrip`, `TestIterativeSettingsRoundTrip`.

### 4.9 Serialization-friendly viewport/patch cases

| Area | Key test cases / assertions |
|---|---|
| Patch projection | `TestEncodePatchJSON`: `EncodePatch` resolves number/bool/string/error values, old→new patch values, refs/coords, metadata parity, JSON has no `Handle` field, workbook/snapshot projections match |
| Viewport projection | `TestViewportCells`: sparse row-major cells (non-empty or styled), General and `0.00` format display, bool/error/string/number rendering, workbook/snapshot parity, invalid sheet/inverted/out-of-bounds range errors, JSON contains display/ref and no handles |

### 4.10 Columnar analytics cases

| Area | Key test cases / assertions |
|---|---|
| Columns/builders | `TestBuildersAndColumnAccess`: builders, nulls, empty/all-null columns, typed accessors, out-of-range behavior |
| Tables/ops | `TestTableValidationSelectFilterTakeSort`: validation, Select, Filter, Take (duplicates/error), stable SortBy asc/desc with nulls last, string sorting |
| Aggregates | `TestColumnAggregates`: Sum/Min/Max/Mean/Count with nulls, empty/non-numeric behavior |
| Grouping | `TestGroupBy`: multi-aggregate grouping, first-seen order, default output names, global aggregation, empty table, null group key preservation, error cases |
| Engine bridge | `TestSnapshotColumnarTable`, `TestSnapshotColumnarTableFromTable`: range type inference (number/bool/string/mixed/error/null), default headers, validation errors, Excel table data rows (header/totals excluded, case-insensitive name, table name preserved) |
| Stored tables / formulas / persistence | `TestStructuredColumnarReferences`, `TestWorkbookColumnarTableFormulaAddressing`, `TestWorkbookColumnarTableCalcBinRoundTrip`, `TestColumnarTablesXLSXRoundTrip`: structured-reference columns/headers/all/column ranges/bare names, `TABLEJOIN`, error forms, Excel-table precedence, name-collision rejection, update/delete/undo/redo recalc, snapshot lookup, `.calcbin` round-trip, `.xlsx` part/relationship/content-type round-trip and regeneration |

### 4.11 OOXML modeling depth cases (v1.15)

| Area | Key test cases / assertions |
|---|---|
| Threaded comments | `TestThreadedCommentsModelLifecycle`, `TestThreadedCommentsXLSXRoundTrip`: root/reply models, GUID/person IDs, resolved state, undo/delete, `.calcbin`, structural row/sheet remapping, `threadedComments`/`persons` round-trip and idempotence; `TestThreadedCommentsLegacyVMLFallbackXLSXRoundTrip`: legacy comments/VML fallback from thread roots merged with explicit legacy notes, reply-only threading, suppression of imported fallback notes, and deterministic re-save |
| Imported styles | `TestImportedStyleParsingAndEditing`, `TestExtendedImportedStyleEditingXLSXRoundTrip`, `TestNamedCellStylesAndInheritance`, `TestNamedCellStylesAndInheritanceXLSXRoundTrip`: parse imported cellXfs/fonts/fills/borders/alignment/number formats (including font name/strike/vertical-align, fill patterns and fg/bg theme refs, diagonal borders, text rotation/indent/shrink-to-fit), in-place `SetStyleSpec`, named `cellStyles`/`cellStyleXfs`/`apply*` inheritance, base-style propagation, `<xf>`/`cellStyleXfs`/`cellStyles` patching, undo, `.calcbin`, idempotent `styles.xml` |
| External links | `TestExternalLinksAuthoringXLSXRoundTrip`, `TestExistingExternalLinksPreservedAndMerged`, `TestExternalLinkCacheSheetDataXLSXRoundTrip`, `TestImportedExternalLinkCacheResolvesWithoutResolver`: scan formula/name/chart text, `externalLinks` parts/rels/content types, workbook `externalReferences` ordering/merging, preserved existing link parts, cached `sheetDataSet` write/read for numbers/strings/booleans/errors, cache-only sheet names, resolver-free cached calculation |
| Imported charts | `TestImportedChartsParseIntoModels`: `WithTwoCharts.xlsx` parses line/area charts with literal series names, consumed extras parts, regenerated chart XML, stable re-import |
| Workbook names | `TestWorkbookNameUsesCallingSheet`: unqualified workbook-name refs resolve and track precedents per calling sheet, incremental recalc isolation, explicitly qualified names stay anchored |

### 4.12 Conditional-formatting breadth and calculation-mode cases (v1.16)

| Area | Key test cases / assertions |
|---|---|
| Conditional-formatting breadth | `TestConditionalFormattingRuleBreadth`, `TestConditionalFormattingBreadthXLSXRoundTrip`: top/bottom N and percent, above/below/equal average with stdDev offsets, duplicate/unique case-insensitive matching, blank/error checks, validation/defaults, `.calcbin` persistence, XLSX `<cfRule>`/`dxf` round-trip and idempotence |
| Calculation modes | `TestCalcModeSnapshotUndoAndCalcBin`, `TestCalcModeXLSXRoundTrip`: snapshot exposure, undo/redo of `SetCalcMode`, `.calcbin` round-trip, `.xlsx` `calcPr calcMode` read/write for manual/auto/autoNoTable |

### 4.13 Semantic and structural fidelity cases (v1.17)

| Area | Key test cases / assertions |
|---|---|
| Per-sheet workbook names | `TestWorkbookNameStructuralPerCallingSheet`, `TestWorkbookNameVariantsXLSXRoundTrip`: unqualified workbook-name bodies shift only for callers on the edited sheet, qualified bodies stay anchored, snapshot `NameVariant`s, undo/redo variants, `.calcbin` round-trip, sheet-deletion promotion/remapping, `.xlsx` local defined-name export and stable second pass |
| Hidden-column aggregation | `TestHiddenColumnsAffectSubtotalAggregate`: 100-series `SUBTOTAL` and `AGGREGATE` options 1/3/5/7 skip hidden columns, non-hidden options remain unchanged, `SetColHidden` dirty marking recalculates and unhiding restores values |
| Nested aggregate/visibility resolvers | `TestAggregateNestedDetectionResolverAndText`, `TestSubtotalAggregateVisibilityResolvers`, `TestAggregateNestedProgramFlagsAndVisibilityOverlays`: compiled `Program.Aggregates` flags, `AggregateFormulaResolver` and text-scan fallback for non-leading calls, VM visibility setters/meta fallback, snapshot resolution without `MetaResolver`, and hidden row/column filtering through live/snapshot overlay conditional previews |
| Union references | `TestUnionReferenceFidelity`, `TestUnionTopLevelDefinitionAndThreeD`, `TestUnionDefinedNamesCrossSheetAndPersistence`, `TestUnionDefinedNameXLSXRoundTrip`: `INDEX` 4th `area_num` for 1-based selection, default area 1, `0`/out-of-range `#REF!`, `#VALUE!` for single-area-only functions (`ROWS`/`COLUMNS`/`ROW`/`COLUMN`/`OFFSET`/`SINGLE`/`CELL`/`MATCH`/`VLOOKUP`/`HLOOKUP`/`LOOKUP`/`XLOOKUP`/`XMATCH`), cross-sheet and 3D-expanded union evaluation, top-level comma union defined names, structural name variants, `.calcbin` and `.xlsx` round-trips, existing iteration-based unions preserved |

### 4.14 Table and protection fidelity cases (v1.18)

| Area | Key test cases / assertions |
|---|---|
| Per-cell protection styles | `TestPerCellProtectionStylesAndPermissions`, `TestProtectionStylesXLSXRoundTrip`: `CellStyleSpec` `Unlocked`/`Hidden` authoring and imported `<protection locked="0" hidden="1"/>` parsing, `CellLocked`/`FormulaHidden` accessors on workbook and snapshot, `applyProtection="1"`/`<protection>` emission in `styles.xml`, reload flags, second-pass stability |
| Protection enforcement | `TestPerCellProtectionStylesAndPermissions`: protected sheet with modeled `SheetProtectionOptions` allows writes to unlocked cells and rejects default-locked cells with `ErrSheetProtected`, permission flags gate format/insert/delete/sort/filter/hyperlink/object/scenario/pivot operations, range edits (paste/clear/move/fill) require fully unlocked destinations, legacy coarse block when options are nil, undo restores access |
| Worksheet/table sort state | `TestSortStatePersistenceShiftsAndUndo`, `TestApplySortStateSortsRangeAndUndo`, `TestSortStateXLSXRoundTrip`: table and worksheet `SortState` set/query/delete, validation (missing sheet/table, table on wrong sheet, condition outside range), structural row/column shifting, undo/redo, `.calcbin` round-trip, sheet/table deletion and undo, worksheet and table-part `sortState` XML round-trip and second-pass idempotence; `ApplySortState` header inference, headerless sorting, case sensitivity, missing/condition-less/non-column state errors, undo, and applying a `.xlsx`-loaded table state |

### 4.15 Style and theme fidelity cases (v1.19)

| Area | Key test cases / assertions |
|---|---|
| Theme palette and resolution | `TestThemeAndIndexedStyleResolution`, `TestThemeStyleReferencePreservation`, `TestThemeColorMathAndResolution`: theme/indexed color parsing from styles XML, custom `<indexedColors>` palette, theme+tint font/fill/border resolution, `ColorRef` preservation through `SetStyleSpec`/`SetTheme`/`.calcbin`, snapshot/undo persistence, invalid theme/ref rejection, `DefaultTheme`, `IndexedColor`, and `ApplyColorTint` math |
| Theme `.xlsx` fidelity | `TestThemeAndIndexedColorsXLSXRoundTrip`, `TestThemeStyleEditPreservesReferencesXLSX`, `TestThemeAuthoringXLSX`, `TestUpdateThemeXMLPreservesOtherSchemes`, `TestThemeStyleEditXLSXRoundTrip`: DrawingML `theme1.xml` `srgbClr`/`sysClr` parsing into the 12-slot palette, imported style and conditional-format `dxf`/color-scale color resolution, preserved theme and untouched `styles.xml` verbatim, `SetStyleSpec` edits preserving theme/indexed refs or emitting RGB for authored colors, `SetTheme` updating/generating `theme1.xml` with relationship/content type, reload and second-pass idempotence |

### 4.16 Gap-closure and follow-up cases (transpose, dataTable, scenarios, protection, pivots, incremental)

| Area | Key test cases / assertions |
|---|---|
| Formula transpose | `TestTransposeFormula`: relative offsets swapped across axes, range orientation, asymmetric absolute references/ranges and absolute whole-column/row refs fixed, mixed cell/whole references copying relative components without axis swap, relative endpoint shifts in mixed ranges, out-of-bounds `#REF!`, whole-column ↔ whole-row conversion for relative refs, and sheet qualifiers preserved including sheet-qualified absolute refs; `TestPasteSpecialOptions` and `TestPasteSpecialTransposeMixedReferences`: transposed formula rewrite, mixed/absolute reference parity, and recalculation |
| OOXML data tables | `TestDataTableXMLRoundTrip`, `TestDataTableCachedBodyRefreshLoadAndFormulaText`, `TestDataTableXMLOneDimensionalRoundTrip`: `<f t="dataTable">` with `ref`/`dt2D`/`dtr`/`r1`/`r2` on the body top-left cell, corner formula, cached body values across manual load/refresh and `CalcAuto` load recalculation, `FormulaText`/snapshot/R1C1 absence for body cells, and reload metadata |
| Scenario persistence | `TestScenariosCalcBinRoundTrip`, `TestScenarioXMLRoundTrip`: `.calcbin` and `<scenarios>`/`<scenario>`/`<inputCells>` round-trip including number/string/bool values, `comment`/`user`/`locked`/`hidden`, schema ordering; `TestScenarioCrossSheetInputsXLSXRoundTrip`: cross-sheet scenarios round-trip through the custom `xl/scenarioModels.xml` part with typed inputs/error/empty, metadata, evaluation, relationship/content-type override, extras consumption, idempotence, and omission for single-sheet-only workbooks |
| Protection hashes/options | `TestProtectionPasswordHashes`, `TestProtectionPasswordHashXMLRoundTrip`, `TestModernProtectionHashXMLRoundTrip`: legacy 16-bit and SHA-512 salted/spun hash verification, sheet/workbook hash APIs, `.xlsx` and `.calcbin` round-trip; `TestProtectionOptionsAndWorkbookLocksRoundTrip`: per-permission `SheetProtectionOptions` defaults/round-trip and `lockStructure`/`lockWindows`/`lockRevision` |
| Pivots / `GETPIVOTDATA` | `TestGetPivotDataWorkbook`: pivot name and anchor lookup, field/item filters, aggregations, error cases, `.calcbin` round-trip; `TestGetPivotDataUsesCachedRecordsNotRenderedCells`: filter totals and calculated fields from records, refresh updating formulas independently of stale rendered cells, rendered-cell edits not affecting model records, and `RenderPivot` restoring output; `TestPivotLayoutEditing`: headless row/column/data-field layout editing, case normalization, validation, `GETPIVOTDATA` recalculation, snapshots, and undo/redo; `TestPivotOutputAndChartFromModel`: rendered output cells in the modeled rectangle, stale-cell clearing, rectangle updates, undo/redo, `CreatePivotChart` categories/series/defaults, and errors; `TestPivotTableSampleLoadsModels`: OOXML pivot cache/definition loading from `ExcelPivotTableSample.xlsx` |
| Incremental dynamic/volatile | `TestIncrementalVolatileAndDynamicDeps`: volatile and dynamic formulas recompute only their dirty closure; `TestIncrementalSpillGrowthExpandsReaders`: spill growth retries with expanded readers; `TestIncrementalDataTableMarginAndReader`: margin edits dirty corner/body/readers; `TestIncrementalCSEFootprintAndDataTableBodyEdits`: edits inside CSE footprints and data-table bodies dirty their owners and are overwritten on the next wave; `TestIncrementalBlockedSpillNewBlocker`: a new earlier blocker updates a `#SPILL!` anchor's blocker incrementally; fuzz parity seeds cover overlapping footprints/SCCs |
| 3D stacking and lifted contexts | `TestThreeDStackingAndLiftedContexts`, `TestEngineThreeDNameAndStacking`: `VSTACK` vertical and `HSTACK` horizontal sheet stacking (including mixed arrays), `TEXTJOIN` span iteration, named 3D spans, and `#VALUE!` for bare 3D references, direct operators, lifted scalar calls, and reference-only consumers |

### 4.17 Chart/pivot OOXML depth cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Chart sheets & sidecar charts | `TestChartSheetAndSidecarRegenerationXLSX`: `SimpleScatterChart.xlsx` parses worksheet and chart-sheet scatter models with categories/values, consumes chart/drawing/chartsheet/sidecar parts, regenerates chartsheet XML, absolute and two-cell anchors, scatter chart XML, chartsheet relationship/content type, drops sidecar style/color parts and overrides, edits the chart-sheet title, and re-imports; `TestChartSheetAndPivotsRegenerateXLSX`: `WithChartSheet.xlsx` parses/regenerates a stacked column chartsheet chart and 5 disambiguated pivots |
| Scatter authoring | `TestScatterChartAuthoringXLSXRoundTrip`: `Chart.Type == "scatter"`/`ScatterStyle`, `xVal`/`yVal` series references, two value axes, axis titles, and reload fidelity |
| Imported pivot regeneration | `TestImportedPivotRegeneratesFromModel`: `ExcelPivotTableSample.xlsx` parses worksheet `PivotSource`, consumes pivot parts, regenerates from edited models, emits a single `<pivotCaches>` with preserved worksheet source, and round-trips stably |

### 4.18 Structural rewrite parity cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Structured/table reference rewrites | `TestTableStructuralEditsRewriteStructuredRefs`: column delete invalidates structured refs to deleted columns, rewrites table calculated-column and cell formulas, preserves surviving/whole-table refs, handles bare table names, and prunes `PrimaryKey`/`RequiredColumns`/`ColumnTypes`/`CalculatedColumns`; `TestTableColumnInsertAndDeleteTable`: generated column names on insert and `#REF!` on full table deletion; `TestDeleteRowsRemovesTableAndRewritesRefs`: full-table row deletion; `TestRewriteStructuredAndQualifiedNames`, `TestRewriteMovedFormulaContext`, `TestRewriteTolerantOpaque`: formula-level context, moved qualification, tolerant tokenization |
| Sheet/move/name parity | `TestDeleteSheetRewritesStructuredAndQualifiedNames`: deleted-sheet table refs, bare table names, qualified sheet-local names, and workbook-scoped name bodies rewrite to `#REF!`; `TestMoveRangeQualifiesMovedTableAndLocalNames`: cross-sheet moved formula qualifies unqualified `[@Column]` with its source table and unqualified sheet-local names with the source sheet |
| Opaque formula tolerance | `TestOpaqueFormulaTolerantStructuralRewrite`: structural edits rewrite recognizable references around unsupported syntax while leaving unrecognized text verbatim |

### 4.19 `MoveRange` parity cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Partial-overlap formula rewrites | `TestRewriteMovePartialOverlap`: contained range endpoints translate and the resulting rectangle normalizes (expansion and reversal), `$` flags survive endpoint moves, interior-only moves leave ranges unchanged, out-of-bounds endpoints become `#REF!`, sheet qualifiers are preserved, and whole-column/row partial overlaps update only when the move spans the full axis; `TestRewriteMoveCrossSheet`: fully contained ranges translate and partially overlapping ranges stay on the source sheet |
| Cut/paste edge cases | `TestMoveRangePartialOverlapAndUndo`: a precedent range partially overlapping the cut rectangle expands to the bounding rectangle (including surviving cells) and undo restores cells and formula text; `TestMoveRangeNegativeDeltaOverlapAndMovedFormula`: up/left moves, overlapping source/destination overwrite semantics, moved formulas with moved precedents, and out-of-bounds destination rejection without state changes |

### 4.20 Data-validation/XLSX parity cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Operators, types, metadata persistence | `TestDataValidationOperatorsAndTypes`: all eight operators and all eight validation types validate (in)valid values; `TestDataValidationMetadataPersistence`: prompt/error titles/messages, `HideDropDown`, and `IMEMode` round-trip through lookup/list/snapshot/`.calcbin`, and issues carry error title/message/style |
| XLSX authored round-trip | `TestDataValidationXLSXOperatorsAndMetadata`: all eight operators, all eight types, prompt/error UI attributes with XML/`_xHHHH_` escaping, `showDropDown`/`imeMode`/`errorStyle` output, custom formula `=` normalization, OOXML `type="none"`, and reload parity/evaluation |
| Imported attributes and `sqref` forms | `TestDataValidationXLSXImportedAttributesAndSqrefs`: imports `type="none"`, `showDropDown`, `imeMode`, `errorStyle="information"`, prompt/error metadata, whole-column/whole-row/multi-range `sqref`, custom formula canonicalization, and non-default list operator; re-exports normalized cell ranges and reloads stably |

### 4.21 Opaque defined-name cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Engine persistence/rewrite | `TestOpaqueDefinedNamePersistenceAndStructuralRewrite`: `SetOpaqueName` stores `Opaque`/formula, references evaluate `#NAME?`, snapshot and `.calcbin` preserve the flag/body, `InsertRows` tolerantly rewrites the body and undo restores it, and `SetName` replaces it as a normal name |
| `.xlsx` import/export | `TestOpaqueDefinedNameXLSXRoundTrip`: workbook/sheet-local opaque bodies import without being skipped, valid names still evaluate, formulas referencing opaque names become `#NAME?`, `.xlsx` exports bodies verbatim, reload snapshots match, and authored opaque names regenerate |

### 4.22 `CELL` style metadata cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Style metadata | `TestCellStyleMetadataFunctions`: left/right/center/general text prefixes, number prefix blank, unlocked/locked `protect`, negative-color and positive/all parentheses metadata, `CELL("format")` grouping/suffix codes, and snapshot `CellInfo` parity; `TestCellFormatCode` covers grouping, fractions, and `-`/`()` suffix formats |

### 4.23 Spill ghost clipboard cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Ghost copy/move/paste | `TestCopyRangeIncludesSpillGhosts`: copying ghost cells without the anchor copies cached values, copying whole or partial ranges that include the anchor re-spills the copied formula, and copying into ghosts still fails with `ErrSpillProtected`; `TestMoveRangeSpillRangeAndGhostSubset`: moving only ghost cells is rejected with `ErrSpillProtected`, moving a whole spill (including onto its former ghost cells) moves the anchor formula and rewrites precedents (same-sheet and cross-sheet) with undo; `TestPasteSpecialSpillGhosts`: values-only paste copies complete spill results and paste-all copies the anchor formula and re-spills |

### 4.24 Conditional-formatting/protected-range/AutoFilter shape cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Conditional-formatting shapes | `TestConditionalFormattingIconSetAndTimePeriod`: icon-set thresholds/reverse and `ConditionalIcon` overlays, all OOXML time periods against an injected clock, snapshot parity, validation, and `.calcbin` persistence; `TestConditionalFormattingIconSetAndTimePeriodXLSXRoundTrip`: `iconSet`/`timePeriod` XML attributes, dxf generation, reload evaluation, and idempotent second save |
| Protected-range shapes | `TestProtectedRangeSecurityDescriptorXLSXRoundTrip`: `SecurityDescriptor` authoring/import, password-hash and name/range round-trip, removal from preserved extras, and second-pass stability; `TestUnsupportedConditionalAndProtectedRangeShapesPreservedVerbatim`: unknown `cfRule` types and protected-range `extLst` remain verbatim |
| AutoFilter shapes | `TestAutoFilterExtendedShapesEvaluationAndCalcBin`: top/bottom/percent `top10`, dynamic above-average/null/date filters, fill/font color filters, icon filters, snapshot parity, validation, and `.calcbin` persistence; `TestAutoFilterExtendedShapesXLSXRoundTrip`: authored XML/`dxf` generation and reload evaluation; `TestAutoFilterExtendedShapeAttrsRoundTrip`: imported `top`/`percent`/`filterVal` and button attributes; `TestAutoFilterUnsupportedPreservedVerbatim`: `dateGroupItem` shapes stay verbatim |

### 4.25 Sheets-model `.xlsx` persistence cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Custom `xl/sheetsModels.xml` part | `TestFilterViewsRenderHintsAndProtectedMetadataXLSXRoundTrip`: filter views (equality/between/contains/custom-formula conditions, sort keys, match-case, table binding), render hints (kind/args/range, XML escaping), and protected-range actor metadata (description/owner/editors/warning-only/unprotected subranges/permission options) round-trip through the custom part with relationship/content-type override; read consumes the part from preserved extras, merges metadata onto standard `<protectedRanges>`, preserves enforcement, is idempotent on a second save, and omits the part for metadata-free workbooks |

### 4.26 Relational-model `.xlsx` persistence cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Custom `xl/relationalModels.xml` part | `TestRelationshipsJoinsReportsXLSXRoundTrip`: relationships with cardinality, aliased multi-table joins and chained joins whose dependency sorts later in XML, and reports with grouping, show-as measures, between/case-sensitive filters, sorting, limit, and total rows/labels round-trip through the custom part with relationship/content-type override; read consumes the part from preserved extras, evaluates joins/reports and snapshots, is idempotent on a second save, and omits the part when no relational models exist |

### 4.27 Table schema/relationship `.xlsx` metadata cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Table-part embedded metadata | `TestTableSchemaConstraintsAndRelationshipsXLSXRoundTrip`: `PrimaryKey`, `RequiredColumns`, `ColumnTypes`, and outgoing relationships round-trip through a table-part `<extLst>` extension (`urn:calc-go-engine:table:1`), with cross-sheet relationship targets, schema/relationship validation and row enforcement after reload, idempotent table XML, regeneration when constraints/relationships change, omission of `extLst` without metadata, and no `extLst` on plain tables; `TestTableMetadataMalformedFallback`: invalid embedded metadata (unknown primary-key column) falls back to loading the table unconstrained while preserving columns and relationships |

### 4.28 Threaded-comment legacy VML fallback cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Fallback notes and read suppression | `TestThreadedCommentsLegacyVMLFallbackXLSXRoundTrip`: thread roots emit legacy `commentsN.xml`/`vmlDrawingN.vml` notes merged with explicit legacy notes (one note per threaded cell, replies threaded-only), a single `legacyDrawing` and comments/VML/threaded relationships/content types, idempotent fallback comments on re-save, and imported Excel `[Threaded comment]` disclaimer fallback is suppressed as a legacy note and regenerated from root text |

### 4.29 Cross-sheet scenario `.xlsx` persistence cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Custom `xl/scenarioModels.xml` part | `TestScenarioCrossSheetInputsXLSXRoundTrip`: cross-sheet scenarios with sheet-indexed number/string/bool/error/empty inputs and `comment`/`user`/`locked`/`hidden` metadata round-trip through the custom part with relationship/content-type override; single-sheet scenarios stay in worksheet `<scenarios>` groups; read consumes the part from preserved extras and evaluates stored cross-sheet/local scenarios, second save is idempotent with one relationship/content-type override, and single-sheet-only workbooks omit the custom part |

### 4.30 Preserved part/relationship-ID cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Preserved sheet relationship IDs | `TestPreservedSheetRelationshipIDsAndTableAllocation`: unknown sheet relationship IDs/targets, unknown custom parts, and raw unknown sheet XML referencing those IDs stay verbatim across save/reload, while a generated table relationship allocates a fresh non-colliding ID; `TestPackagePassthroughAndOOXMLText` covers unknown ZIP parts/content types/relationships/raw elements and OOXML text escapes |

### 4.31 Legacy CSE import/promotion cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Fixed footprint and promotion | `TestLegacyCSEArrayImportFixedFootprintAndPromotion`: `t="array"` formula without `cm`/XLDAPR imports as a fixed CSE footprint, truncates over-sized results, pads shrunk footprints with `#N/A`, round-trips without dynamic metadata, and re-setting the anchor through `SetFormula` promotes it to dynamic spill semantics (grow/shrink plus `xl/metadata.xml`/`cm` output) |

### 4.32 Deferred data-table work cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Deferral, flushes, and mode switches | `TestCalcAutoExceptTablesDeferredTableWork`: `CalcAutoExceptTables` defers initial and batch/auto-read table bodies while normal formulas update and pending table work counts in `EngineStats.PendingDirtyCount`; `RecalculateTables` and explicit `Calculate` flush bodies and clear pending count; switching to `CalcAuto` flushes deferred tables while switching to `CalcManual` retains them until explicit calculation; `TestUX4DataTableCalcAutoExceptTables` covers margin staleness and both flushes |

### 4.33 Data-table cached body and `FormulaText` cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Cached body values, load/refresh, and formula-text visibility | `TestDataTableCachedBodyRefreshLoadAndFormulaText`: all body cells preserve stale cached values on manual `.xlsx` load and refresh through `Calculate` to margin-derived values, `CalcAuto` load recalculates the body, and `FormulaText`/snapshot/R1C1 expose no table-marker text for body cells while the corner formula remains ordinary formula text; `TestUX4DataTableTwoDimensional` also checks `.calcbin` cached body values, absent body `FormulaText`, and refresh after load |

### 4.34 Precision As Displayed existing-input cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Immediate input rounding and undo/redo | `TestPrecisionAsDisplayedEnableRoundsExistingInputs`: enabling rounds previously stored numeric inputs for formatted cells (`0.00`/`0%`) while leaving General cells unchanged; formula cells keep their cached result until `Calculate` then round using the rewritten inputs; undo/redo restores the flag and pre/post values; disabling preserves rounded values while new inputs stay unrounded |

### 4.35 Headless pivot layout/field editing cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Layout mutation and validation | `TestPivotLayoutEditing`: `SetPivotLayout` reassigns row/column fields and adds/reorders data fields while preserving records, normalizes mixed-case field names, updates `PivotGrid` and snapshot views, recalculates `GETPIVOTDATA`, restores through undo/redo, and rejects unknown/duplicate row/column/data placements and empty data-field lists without mutation; `TestPivotLayoutRecordsOnlyXLSXRoundTrip` verifies edited layouts round-trip through `.xlsx` pivot parts and cache records |

### 4.36 Pivot output cells and chart creation cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Rendered output and authored chart | `TestPivotOutputAndChartFromModel`: `RenderPivot` writes headers/row labels/values into the modeled rectangle, clears stale cells in the old rectangle, updates the pivot rectangle in the live model and snapshot, and restores through undo/redo; `CreatePivotChart` registers an authored chart with sheet-qualified categories/values and literal series names, supports default chart name and below-pivot anchor, and rejects missing pivots/invalid sheets; `TestPivotLayoutAuthoringXLSXRoundTrip` verifies rendered cells, pivot-table location, and chart parts round-trip through `.xlsx` |

### 4.37 `GETPIVOTDATA` record-authority cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Records vs rendered cells | `TestGetPivotDataUsesCachedRecordsNotRenderedCells`: filter totals absent from the rendered grid and calculated fields resolve from refreshed model records; source edits only change `GETPIVOTDATA` after `RefreshPivot` and leave rendered cells stale until `RenderPivot`; directly editing a rendered pivot cell does not change `GETPIVOTDATA` and `RenderPivot` restores it from records |

### 4.38 Join output-row cap cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Configurable cap, errors, persistence | `TestJoinRowLimitConfiguredErrorAndPersistence`: default `DefaultMaxJoinRows` (1,048,576) is reported by workbook and snapshot; a custom cap allows exactly that many joined rows, saved/ad-hoc/snapshot joins exceeding it fail with errors wrapping `ErrJoinRowLimit` (including after `.calcbin` reload), the cap is undoable/redoable, and non-positive values restore the default |

### 4.39 Relationship validation and `Related` first-match cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Non-blocking validation, first match, cardinality | `TestRelationshipsValidationNonBlockingAndRelatedFirstMatch`: `SetRelationship` accepts dirty tables; `ValidateRelationship` reports missing references and duplicate target keys for many-to-one (and duplicate source keys for one-to-one) in deterministic order; `Related`/snapshot `Related` return the first matching target row in table order; strict cardinality definitions remain non-blocking |

### 4.40 Report show-as fraction and zero-total cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Fraction shares and zero totals | `TestReportShowAsFractionAndZeroTotal`: `percentOfTotal` values are fractions (`200/350`, `150/350`) with a grand-total row share of `1.0`; when the grand total is zero, row and total-row percent values become `#DIV/0!` while raw sum measures remain numeric |

### 4.41 Built-in registry test-call coverage cases (follow-up)

| Area | Key test cases / assertions |
|---|---|
| Complete built-in call coverage gate | `TestEveryBuiltinHasTestCoverage`: parses every test string literal across the repository plus all golden fixture formulas and requires each of the 547 registered built-ins to appear as a function call, so a registry addition cannot land without a test reference; direct cases were added for previously uncovered base conversions (`BIN2OCT`, `HEX2OCT`, `OCT2BIN`), complex functions (`IMLN`, `IMLOG10`, `IMLOG2`, `IMCOS`, `IMSIN`, `IMTAN`), `ERFC.PRECISE`, `FORECAST.ETS.CONFINT`, `JIS`, `ANCHORARRAY` (with spill workbook integration), CUBE* resolver routing, and `TAN`/`ATAN`/`SINH`/`COSH`/`TANH` |

---

## 5. Production-readiness blocker test coverage

| Blocker | Covering tests / evidence |
|---|---|
| Dynamic deps (`INDEX`/`OFFSET`/`INDIRECT`) dirty dependents | `TestDynamicDependencies`, `TestDynamicDependencyCacheIncrementalTracking`, `TestDynamicDependencyCacheFormulaEditReset`, `TestDynamicDependencyPassBudgetAndPersistence`, `TestDynamicDepRecording`, `TestUX3IndirectWholeReferences`, `TestIncrementalVolatileAndDynamicDeps` |
| Volatile memo per top-level cell; `NOW()` per wave | `TestWaveClockFrozen`, `TestRandomStableAcrossDynamicPasses`, `TestClockFunctions` |
| `INDEX` zero index/sub-array semantics | `TestIndex`, golden `lookup*` fixtures, Excel-oracle parity (`POWER(0,0)`/`INDEX`) |
| `SUMPRODUCT`/`MMULT` dimension errors | `TestArrayAwareAggregatesAndFunctions`, `TestMoreAggregates` |
| Lookup bisection parity | `TestVLookup`, `TestXLookup`, `TestLookupHashCache`, `TestLookupCacheFallsBackForErrorsAndEmpty`, `TestLookupCacheUnversionedSource`, `TestLookupCacheLRUCapacity`, `TestSnapshotLookupCacheReuse` |
| Non-transitive equality | `TestEqualityQuirks`, `TestEqualPropagatesError` |
| Round half-away + snapping; negative zero | `TestRoundSnapping`, `TestRoundDirected`, `TestGeneralFormatNegativeZero` |
| Interner ceiling/epoch sweep | `TestInternerCeilingErrors`, `TestInternerCeilingEpochAndSweep`, `TestInternerReuseAndMemoryEstimate`, `TestInternerCeilingReturnsNumError`, `TestInternerEpochSweep`, `TestInternerSweepPinsSnapshots`, `TestInternerSweepPinsUndoAndOpaqueFormulas` |
| `TEXT()` parity | `TestTextFunction`, `TestText`, golden `text*`/`datetime*` cases |
| Spill ghost consistency / `#SPILL!` ghosts | `TestDynamicArraySpillAndSpillRef`, `TestSpillBlockedAnchor`, `TestSpillBlockedByFormulaCell`, `TestSpillGhostWriteProtection`, `TestSpillBlockerWithCSEArrayIsOrderIndependent` |
| Closure capture dirtying | `TestClosureCaptureDependencyOrdering` |
| `PrecisionAsDisplayed` consistency | `TestPrecisionAsDisplayedRounding`, `TestPrecisionAsDisplayedEnableRoundsExistingInputs`, `TestPrecisionAsDisplayedCalcPrRoundTrip`, `TestCalcBinPrecisionRoundTrip` |
| Lambda recursion/LET parity | `TestLetAndLambda`, `TestLambdaNonTailRecursionDepth`, `TestDefinedNameLambdaRecursion`, `TestFormulaUnknownFunctionAndDeferredLambdaName` |
| `REDUCE`/`SCAN` omitted initial values; combinators | `TestCombinators`, `TestReduceLargeSequence` |
| Array/tail/nesting caps | `TestSequenceAndShaping`, `TestArrayShapingFunctions`, `TestNestedArrayAndLambdaRejectedAtCommit`, `TestReduceLargeSequence` |
| Slab generation safety | `TestSlabStaleHandlePanics`, `TestSlabDoubleFreePanics`, `TestSlabReuseBumpsGeneration`, `TestCopyPromoteHandleCyclicGraph` |
| Cancellation snapshot consistency | `TestCancellationRollsBackWave`, `TestPreCanceledContextReturnsError`, `TestCancellationDuringArrayGeneration` |
| MTC deterministic patches | `TestWorkerDeterminism`, `TestWorkStealingStatsAndDeterminism`, `FuzzFormulaEngine` |
| Iterative SCC `#NUM!` all members | `TestIterativeNonConvergenceSetsAllMembersNum`, `TestIterativeConvergentCycle` |
| 1M cells heap/GC | `BenchmarkMemory_1M`, `BenchmarkColumnarSum_1M` |
| Real-world `.xlsx` ZIP parts/fidelity | `TestRealWorldCorpusRoundTrip`, `TestPackagePassthroughAndOOXMLText`, `TestRoundTripBlockedSpillAndCalcError`, desktop Excel reopen (33/33) |
| Shared formulas survive structural edits | `TestSharedFormulaSurvivesStructuralEdit`, `TestSharedFormulas`, `TestUX5SharedFormulaWriteCompression`, `TestUX5SharedFormula2DBlockCompression` |
| 1904 dates / `_xlfn.` / `_xHHHH_` / `xml:space` | `TestDate1904RoundTrip`, `TestFuturePrefixRestoreAndControlChars`, `TestPackagePassthroughAndOOXMLText`, `TestUX5OOXMLTextRoundTripEdge` |
| Unknown ZIP parts/`extLst` passthrough | `TestPackagePassthroughAndOOXMLText`, `TestPreservedSheetRelationshipIDsAndTableAllocation`, `TestUnsupportedFormulaPreservedRoundTrip` |
| Undo sheet delete/redo pins/truncation | `TestUndoDeleteSheetRestoresSpill`, `TestDeleteSheetRewritesAndUndo`, `TestDurableSlabSpillPinsAndReclamation`, `TestUndoOverlappingArrayKeepsOtherFormula` |
| `FORMULATEXT` rewritten formulas | `TestUX3WholeRefStructuralRewrite`, `TestFormulaTextAndClear`, `TestRewrite*` |
| Resource limits/OOM/hang | `TestNestedArrayAndLambdaRejectedAtCommit`, `TestReduceLargeSequence`, `TestPreCanceledContextReturnsError`, fuzz campaigns |

---

## 6. Fuzzing

| Target | Package | Primary risks exercised |
|---|---|---|
| `FuzzFormulaEngine` | `engine` | Random formula/edit/spill/undo/redo sequences on 1-worker and 8-worker workbooks; outcome/state equality; fixed-seed RNG/clock reproducibility; incremental-vs-cold parity |
| `FuzzFormulaParseEval` | `formula` | Parser/compiler/VM robustness, malformed formulas, recursion/limits |
| `FuzzFilterXML` | `formula` | Capped XML tree/XPath parser and `FILTERXML` evaluation |
| `FuzzBreadthFormula` | `formula` | Parser/compiler/VM robustness across the 227-function breadth pack |
| `FuzzStreamWorksheet` | `xlsx` | Streaming worksheet XML decoder |
| `FuzzOOXMLTextRoundTrip` | `xlsx` | `_xHHHH_`/`xml:space` encode/decode round-trip |
| `FuzzReadArchive` | `xlsx` | Malformed ZIP/XML archives |

Campaign gate: `go test -fuzz=FuzzFormulaEngine -fuzztime=1h` with zero panics
and zero invariant violations. Latest recorded campaign: **31,087,949
executions**, zero failures.

---

## 7. Benchmarks and performance tests

| Benchmark | Package | Target / baseline |
|---|---|---|
| `BenchmarkLinearChain_100k` | `engine` | < 25 ms on the 6-core/14 GB gate (`GOMAXPROCS=6`); historical 8-core/16 GB measurement ~20.2 ms |
| `BenchmarkFanOut_100k` | `engine` | < 20 ms; measured ~11.8 ms |
| `BenchmarkColumnarSum_1M` | `engine` | < 5 ms; measured ~1.25 ms |
| `BenchmarkVLookupTable_50k` | `formula` | < 25 ms; measured ~1.7 µs/query baseline |
| `BenchmarkDynamicArraySpill_10k` | `engine` | < 15 ms; measured ~9.4 ms |
| `BenchmarkMemory_1M` | `engine` | < 45 MB heap, < 1 ms GC pause; measured ~18.03 MB / 0.02 ms |
| `BenchmarkCancellationLatency` | `engine` | < 500 µs; measured ~11–43 µs |
| `BenchmarkUndoRedoStackTruncation` | `engine` | Reclaim pins on redo truncation (~264 KB growth over 10k cycles) |
| `BenchmarkInternerGrowth` | `engine` | ~80 KB under 128 KB ceiling across 1M edits |
| `BenchmarkCellValueAlloc` | `cell` | Allocation baseline; pointer-free value |
| `BenchmarkTileGet` | `storage` | Tile access baseline |
| `BenchmarkObjSlabAlloc` | `storage` | Slab allocation baseline |

Reference note: historical local results were measured on an 8-core/16-thread
Ryzen 7 7730U (15 W class) at `GOMAXPROCS=8`; the Prod-ready release gate is
defined for 6-core/14 GB reference hardware at `GOMAXPROCS=6`. Formal
production sign-off should record that reference hardware, pin
`GOMAXPROCS=6`, and capture power/thermal conditions.
The harness has already shown environment sensitivity: in `powersave` governor
at ~68–70 °C, `BenchmarkLinearChain_100k` measured ~36–39 ms (failing the
25 ms worst-trial check) while other targets still passed. Run formal sign-off
in a performance power profile or on the reference desktop hardware;
`tools/benchsignoff` deliberately runs packages with `-p 1` to avoid
cross-package benchmark contention.

Repeatable sign-off harness:

```bash
go run ./tools/benchsignoff                         # all benchmarks, 5 trials, GOMAXPROCS=6
go run ./tools/benchsignoff -count 3 -benchtime 1s  # explicit trial count/time
go run ./tools/benchsignoff -json -out report.json  # machine-readable output
go run ./tools/benchsignoff -bench BenchmarkLinearChain_100k
```

The harness parses `ns/op`, allocation metrics, and custom metrics
(`live-MB/1M`, `gc-pause-ms`, `cancel-ns/op`, `heap-growth-bytes`,
`interned-bytes`), computes min/median/mean/max across trials, fails when any
trial exceeds its target (worst-trial check), and records Go version, OS/arch,
CPU model, memory, cpufreq governor, and thermal-zone temperature when
available. Self-tests cover output parsing, statistics, target failures, and
missing benchmarks.

---

## 8. Running tests

```bash
# Static and unit gates
gofmt -l .
go vet ./...
go test ./...
go test -race ./...

# Focused
go test ./xlsx -run 'TestCorpus|TestRealWorld|TestRoundTrip'
go test ./formula -run 'TestGolden'

# Optional LibreOffice reopen
CALC_XLSX_CORPUS_REOPEN=1 go test ./xlsx -run TestCorpusLibreOfficeReopen

# Excel oracle / reopen (requires WinApps + desktop Excel)
./tools/oracle/run.sh
./tools/oracle/reopen.sh

# Fuzzing
go test ./formula -fuzz=FuzzFormulaParseEval -fuzztime=30s
go test ./formula -fuzz=FuzzFilterXML -fuzztime=30s
go test ./formula -fuzz=FuzzBreadthFormula -fuzztime=30s
go test ./engine -fuzz=FuzzFormulaEngine -fuzztime=5m
go test ./xlsx -fuzz=FuzzStreamWorksheet -fuzztime=30s
go test ./xlsx -fuzz=FuzzOOXMLTextRoundTrip -fuzztime=30s
go test ./xlsx -fuzz=FuzzReadArchive -fuzztime=30s

# Benchmarks
go test ./engine ./formula ./cell ./storage -run '^$' -bench . -benchmem
```

CI runs on every push/PR with `go-version-file: go.mod`:
gofmt check, `go vet ./...`, `go test ./...`, `go test -race ./...`. CI does
not require Excel, LibreOffice, Windows, or a license.

---

## 9. Test inventory (current)

577 `Test*` functions, 7 `Fuzz*` targets, and 12 `Benchmark*` functions across
145 `_test.go` files:

- `cmd/calc-engine/main_test.go`: `TestEvaluateFormulaAndCells`, `TestEvaluateFormulasMapAndSpill`, `TestEvaluateValidation`, `TestHTTPHandler`, `TestRunCLI`, `TestEvaluateContextCancellation`, `TestHTTPServerHardening`, `TestHTTPRequestTimeout`, `TestBatchCLI`
- `cell/bench_test.go`: `BenchmarkCellValueAlloc`
- `cell/coerce_test.go`: `TestToNumberMatrix`, `TestEqualityQuirks`, `TestEqualPropagatesError`, `TestCompareTypeOrder`, `TestArithmetic`, `TestNegateAndPercent`, `TestConcat`, `TestFormatGeneral`
- `cell/coord_test.go`: `TestCoordRoundTrip`, `TestCoordBounds`, `TestColumnName`, `TestColumnIndex`, `TestParseA1`, `TestGeneralFormatNegativeZero`
- `cell/date_test.go`: `TestDateToSerial`, `TestDateTwoDigitYearWindow`, `TestSerialToDate`, `TestDateSerialRoundTrip`, `TestDate1904System`
- `cell/value_test.go`: `TestCellValueSize`, `TestConstructorsValidate`, `TestNewNumberNormalizesNonFinite`, `TestAssertStoredRejectsRuntimeValues`, `TestValidateRejectsDirtyEmpty`
- `columnar/columnar_test.go`: `TestBuildersAndColumnAccess`, `TestTableValidationSelectFilterTakeSort`, `TestColumnAggregates`, `TestGroupBy`
- `engine/arrays_test.go`: `TestArrayFormulasInWorkbook`
- `engine/autofilter_test.go`: `TestAutoFilterEvaluationMaterializeAndCalcBin`, `TestAutoFilterExtendedShapesEvaluationAndCalcBin`, `TestTableCalculatedColumnsStyleAndAutoFill`
- `engine/cell_style_test.go`: `TestCellStyleSpecAuthoring`, `TestCellStyleSpecExtendedFields`, `TestImportedStyleParsingAndEditing`, `TestNamedCellStylesAndInheritance`, `TestApplyFilterViewHiddenRows`
- `engine/conditional_v16_test.go`: `TestConditionalFormattingRuleBreadth`, `TestConditionalFormattingIconSetAndTimePeriod`, `TestCalcModeSnapshotUndoAndCalcBin`
- `engine/semantic_v17_test.go`: `TestWorkbookNameStructuralPerCallingSheet`, `TestHiddenColumnsAffectSubtotalAggregate`, `TestAggregateNestedProgramFlagsAndVisibilityOverlays`, `TestUnionDefinedNamesCrossSheetAndPersistence`
- `engine/v18_test.go`: `TestPerCellProtectionStylesAndPermissions`, `TestApplySortStateSortsRangeAndUndo`, `TestSortStatePersistenceShiftsAndUndo`
- `engine/v19_test.go`: `TestThemeAndIndexedStyleResolution`, `TestThemeStyleReferencePreservation`, `TestThemeColorMathAndResolution`
- `engine/threaded_comments_test.go`: `TestThreadedCommentsModelLifecycle`, `TestThreadedCommentsStructuralEdits`
- `engine/charts_test.go`: `TestChartLifecycleAndCalcBin`, `TestChartAuthoringOptions`
- `engine/columnar_test.go`: `TestSnapshotColumnarTable`, `TestWorkbookColumnarTableFormulaAddressing`, `TestWorkbookColumnarTableCalcBinRoundTrip`, `TestSnapshotColumnarTableFromTable`
- `engine/hyperlink_comment_rich_test.go`: `TestCommentsHyperlinksAndRichRunsLifecycle`
- `engine/layout_test.go`: `TestSheetLayoutOutlinesAndPageSetupLifecycle`
- `engine/dynamic_test.go`: `TestDynamicDependencies`, `TestDynamicDependencyCacheIncrementalTracking`, `TestDynamicDependencyCacheFormulaEditReset`, `TestDynamicDependencyPassBudgetAndPersistence`, `TestDynamicDependencyCycleZeroed`, `TestWaveClockFrozen`
- `engine/engine_test.go`: `TestValueRoundTripAcrossTiles`, `TestFormulaDependencyChain`, `TestRangeDependency`, `TestCycleBecomesZeroAndDownstreamEvaluates`, `TestSelfReferenceCycle`, `TestPatchReportsChangesThenStabilizes`, `TestSnapshotIsolation`, `TestFormulaTextAndClear`, `TestSetFormulaRejectsBadInput`, `TestSetValueRejectsRuntimeSlabValues`, `TestFormulaUnknownFunctionAndDeferredLambdaName`, `TestInputLocale`, `TestSheetBounds`, `TestSnapshotConcurrentRead`, `TestLazyFunctionsInWorkbook`, `TestCriteriaAndLookupInWorkbook`, `TestDateFunctionsInWorkbook`, `TestClockInjectionInWorkbook`, `TestReferenceFunctionsInWorkbook`, `TestSnapshotLookupCacheReuse`
- `engine/fuzz_test.go`: `FuzzFormulaEngine`
- `engine/incremental_dynamic_test.go`: `TestIncrementalVolatileAndDynamicDeps`, `TestIncrementalSpillGrowthExpandsReaders`, `TestIncrementalDataTableMarginAndReader`, `TestIncrementalCSEFootprintAndDataTableBodyEdits`, `TestIncrementalBlockedSpillNewBlocker`
- `engine/interner_test.go`: `TestInternerEpochSweep`, `TestInternerSweepPinsSnapshots`, `TestInternerSweepPinsUndoAndOpaqueFormulas`, `TestInternerCeilingReturnsNumError`
- `engine/locale_test.go`: `TestLocalizedFormulaInput`, `TestLocalizedFormulaAndDateTimeLocales`
- `engine/meta_test.go`: `TestMetaFunctionsInWorkbook`, `TestCellStyleMetadataFunctions`
- `engine/names_test.go`: `TestDefinedNameConstantAndRange`, `TestDefinedNameComposition`, `TestDefinedNameScopes`, `TestDefinedNameCycleAndMissing`, `TestDefinedNameDependencyOrder`, `TestOpaqueDefinedNamePersistenceAndStructuralRewrite`, `TestCrossSheetReferences`, `TestDefinedNameWithSheetReference`, `TestSameFormulaTextOnDifferentSheets`, `TestWorkbookNameUsesCallingSheet`, `TestNameAPI`
- `engine/pivot_test.go`: `TestPivotLayoutEditing`, `TestGetPivotDataUsesCachedRecordsNotRenderedCells`, `TestGetPivotDataWorkbook`
- `engine/protection_test.go`: `TestProtectionPasswordHashes`
- `engine/prod_bench_test.go`: `BenchmarkCancellationLatency`, `BenchmarkMemory_1M`, `BenchmarkUndoRedoStackTruncation`, `BenchmarkInternerGrowth`
- `engine/random_test.go`: `TestRandomDeterminismAndEpoch`, `TestRandomEntropyMode`, `TestRandomStableAcrossDynamicPasses`
- `engine/reference_3d_external_test.go`: `TestEngineThreeDReferences`, `TestEngineThreeDNameAndStacking`, `TestEngineExternalReferences`, `TestEngineExternalBookCacheFallback`
- `engine/relational_test.go`: `TestRelationshipsAndRelated`, `TestJoinsAndTableJoinFormula`, `TestRelationshipsValidationNonBlockingAndRelatedFirstMatch`, `TestJoinRowLimitConfiguredErrorAndPersistence`, `TestMultiTablePivotAndReports`
- `engine/reporting_export_test.go`: `TestReportShowAsFractionAndZeroTotal`, `TestPivotOutputAndChartFromModel`, `TestReportShowAsTotalDrilldownAndMaterialize`, `TestDatasetExportsCSVAndJSON`
- `engine/scenario_persist_test.go`: `TestScenariosCalcBinRoundTrip`
- `engine/serialize_test.go`: `TestEncodePatchJSON`, `TestViewportCells`
- `engine/sheetmeta_test.go`: `TestSheetMetaAPI`
- `engine/sheets_analysis_test.go`: `TestFilterViews`, `TestPivotRefreshAndGrid`
- `engine/sheets_compat_test.go`: `TestSheetsBuiltinsInWorkbook`, `TestNamedFunctionWorkbook`, `TestNamedFunctionUndo`
- `engine/sheets_external_test.go`: `TestExternalDataResolver`, `TestPhoneticAndCallResolverWorkbook`, `TestRenderHintsCapture`, `TestRenderHintsWorkerPath`
- `engine/sheets_models_test.go`: `TestDataValidationRules`, `TestDataValidationOperatorsAndTypes`, `TestDataValidationMetadataPersistence`, `TestDataValidationEnforcement`, `TestDataValidationEnforcementRanges`, `TestDataValidationEnforcementTableRows`, `TestConditionalFormattingEvaluation`, `TestProtectedRangesEnforcement`, `TestSheetsModelValidationErrors`
- `engine/spills_test.go`: `TestDynamicArraySpillAndSpillRef`, `TestSpillBlockedAnchor`, `TestSpillGhostWriteProtection`, `TestSpillDependencyOrdering`, `TestSpillBlockedByFormulaCell`, `TestNestedArrayAndLambdaRejectedAtCommit`, `TestDefinedNameLambdaRecursion`, `TestSpillPatchIncludesGhosts`, `TestArrayCriteriaSpill`, `TestCSEArrayFormula`, `TestSpillRefOnFootprintRange`, `TestSpillRefOnScalarIsRefError`, `TestImplicitIntersectionOnSpillRef`, `BenchmarkDynamicArraySpill_10k`
- `engine/styles_test.go`: `TestCellStylesAPI`
- `engine/table_rows_test.go`: `TestTableRowsConstraintsAndUndo`, `TestAppendTableRowWithTotalsAndProtection`
- `engine/tables_test.go`: `TestTableAPI`, `TestTableStructuralEditsRewriteStructuredRefs`, `TestTableColumnInsertAndDeleteTable`, `TestDeleteRowsRemovesTableAndRewritesRefs`, `TestStructuredReferencesWorkbook`
- `engine/v4_bench_test.go`: `BenchmarkLinearChain_100k`, `BenchmarkFanOut_100k`, `BenchmarkColumnarSum_1M`
- `engine/v4_full_test.go`: `TestColumnSegmentPromotionAndVectorizedStats`, `TestColumnSegmentStringHeavySkippedThenPromoted`, `TestColumnSegmentDemotionAndSpillBlocking`, `TestColumnSegmentStructuralEditsAndUndo`, `TestColumnSegmentColumnAndSheetReindex`, `TestColumnSegmentSnapshotCoWAndUndo`, `TestRangeViewForEachBlockAndSegOffsetInvariant`, `TestDurableSlabSpillPinsAndReclamation`, `TestWorkStealingStatsAndDeterminism`, `TestStatsPlumbingForSequentialWave`
- `engine/v4_test.go`: `TestIterativeConvergentCycle`, `TestIterativeNonConvergenceSetsAllMembersNum`, `TestIterativeSettings`, `TestCancellationRollsBackWave`, `TestPreCanceledContextReturnsError`, `TestRangeStatsFastPathParity`, `TestClosureCaptureDependencyOrdering`, `TestWorkerDeterminism`
- `engine/v5_prod_test.go`: `TestCancellationDuringArrayGeneration`, `TestUndoOverlappingArrayKeepsOtherFormula`, `TestRedoFormulaAfterStructuralUndoRestoresProgram`, `TestSetArrayFormulaInvalidFormulaPreservesFootprint`, `TestSpillBlockerWithCSEArrayIsOrderIndependent`, `TestSpillCleanupPreservesCSEArrayFootprint`
- `engine/v5_stats_test.go`: `TestEngineStatsAndPatchMetadata`, `TestCalcBinRoundTrip`
- `engine/v5_structure_test.go`: `TestInsertDeleteRows`, `TestDeleteWholeRangeBecomesRef`, `TestDeleteSheetRewritesStructuredAndQualifiedNames`, `TestMoveRangeQualifiesMovedTableAndLocalNames`, `TestOpaqueFormulaTolerantStructuralRewrite`, `TestInsertDeleteColsAndMeta`, `TestSpillReshapesWithStructuralEdit`, `TestDeleteSheetRewritesAndUndo`, `TestUndoDeleteSheetRestoresSpill`, `TestDeleteFirstSheetRemapsIDs`, `TestCopyRangeTranslationAndGhostGuard`, `TestCopyRangeIncludesSpillGhosts`, `TestMoveRangeSpillRangeAndGhostSubset`, `TestMoveRangeRewritesPrecedents`, `TestMoveRangePartialOverlapAndUndo`, `TestMoveRangeNegativeDeltaOverlapAndMovedFormula`, `TestUndoRedoHistory`, `TestUndoRedoSpillFootprint`, `TestUndoDisabled`, `TestGoalSeekConvergesAndRollsBack`
- `engine/v5_ux0_test.go`: `TestOpaqueFormulaRoundTripAndUndo`, `TestRichTextMetadataLifecycle`, `TestCalcBinOpaqueAndRichRoundTrip`
- `engine/v5_ux1_test.go`: `TestIncrementalDirtyClosureMatchesColdRecalc`, `TestUnchangedValueWriteSkipsDirtyPropagation`, `TestIncrementalDefinedNameAndFormulaRewire`, `TestVolatileAndDynamicFormulasIncremental`, `TestDynamicArraySpillInvalidation`, `TestCalcModesManualAutoAndBatch`, `TestPrecisionAsDisplayedRounding`, `TestPrecisionAsDisplayedEnableRoundsExistingInputs`, `TestCalcBinPrecisionRoundTrip`
- `engine/v5_ux2_test.go`: `TestPasteSpecialOptions`, `TestPasteSpecialTransposeMixedReferences`, `TestPasteSpecialSpillGhosts`, `TestClearContentsAndFormats`, `TestFillSeriesModes`, `TestSortRangeValuesFormulasAndUndo`, `TestFindReplaceValuesFormulasAndRollback`, `TestCrossSheetMoveRange`, `TestUndoGroupsAndDepthLimit`, `TestMergedCellWriteSemantics`, `TestHiddenRowsSubtotalAggregateAndVisibility`, `TestProtectionSemanticsAndCalcBin`, `TestSortBlankLastAndRejectsMerge`
- `engine/v5_ux3_test.go`: `TestUX3WholeColumnRowRecalcAndDiagnostics`, `TestUX3WholeRefStructuralRewrite`, `TestUX3SpillBlockerDiagnostics`, `TestUX3CellFilenameAndParseError`, `TestUX3LocalizedErrorLiteralsInWorkbook`, `TestR1C1WorkbookInputReferenceStyleAndPersistence`
- `engine/v5_ux4_test.go`: `TestUX4DisplayAPI`, `TestGoalSeekDefaultOptionsAndMethods`, `TestUX4GoalSeekOptions`, `TestUX4DataTableColumnAndRow`, `TestUX4DataTableTwoDimensional`, `TestUX4DataTableCalcAutoExceptTables`, `TestCalcAutoExceptTablesDeferredTableWork`, `TestUX4Scenarios`
- `formula/arrays_test.go`: `TestArrayConstantsAndLifting`, `TestArrayIFAndErrorLifting`, `TestArrayAwareAggregatesAndFunctions`, `TestArrayConstantParseErrors`
- `formula/builtins_query_test.go`: `TestQuerySelectWhereOrderLimit`, `TestQueryAggregatesGroupByLabel`, `TestQueryPivot`, `TestQueryTextFunctionsAndErrors`
- `formula/builtins_breadth_test.go`: `TestEngineeringFunctions`, `TestMathExtrasAndMatrix`, `TestStatisticsDistributionsAndTests`, `TestStatisticsDescriptiveRegressionAndAliases`, `TestFinancialBondAndLoanFunctions`, `TestAmorDegrcExcelParity`, `TestTextWebAndModernDataFunctions`, `TestExoticFunctionExpansion`, `TestFilterXMLXPathExtensions`, `TestDBCSByteVariants`, `TestResolverHooksForCALLPhoneticAndExternalData`, `TestFormulaBreadthResourceCaps`
- `formula/builtins_more_test.go`: `TestDatabaseFunctions`, `TestMoreFunctionsTextMathModern`, `TestGroupByAndPivotBy`
- `formula/builtins_sheets_test.go`: `TestSheetsRegexFunctions`, `TestSheetsArrayCompatibilityFunctions`, `TestSheetsSplitJoinAndSortN`, `TestSheetsCountUniqueAndWeightedAverage`, `TestSheetsConversionAndValidationFunctions`
- `formula/builtins_v4_extra_test.go`: `TestMathParityExtensions`, `TestStatsTextAndLookupExtensions`
- `formula/compat_test.go`: `TestFutureFunctionPrefix`, `TestImplicitIntersection`, `TestShiftFormula`
- `formula/criteria_test.go`: `TestCountIf`, `TestSumIf`, `TestCountIfs`, `TestSumIfs`, `TestAverageIf`, `TestAverageIfs`
- `formula/custom_test.go`: `TestRegisterCustomFunction`, `TestExternalFunctionsWithoutResolver`
- `formula/date1904_test.go`: `TestDateFunctions1904`, `TestTodayNow1904`
- `formula/date_test.go`: `TestDateConstructor`, `TestDateParts`
- `formula/datetime_test.go`: `TestWeekday`, `TestMonthArithmetic`, `TestNetworkDaysWorkday`, `TestTimeParts`, `TestClockFunctions`, `TestDateSerialOverflow`
- `formula/distributions_test.go`: `TestProbabilityDistributions`, `TestDepreciationFunctions`
- `formula/dynamic_test.go`: `TestDynamicDepRecording`
- `formula/eval_test.go`: `TestArithmeticPrecedence`, `TestErrorPropagation`, `TestTextAndComparison`, `TestReferencesAndAggregates`, `TestEmptyRefArithmetic`, `TestCompileErrors`, `TestInternerCeilingErrors`
- `formula/financial_test.go`: `TestFinancialCore`, `TestFinancialAmortization`, `TestIrr`
- `formula/functions_test.go`: `TestTextFunctions`, `TestLogicalFunctions`, `TestInfoFunctions`, `TestMathFunctions`
- `formula/fuzz_test.go`: `FuzzFormulaParseEval`, `FuzzFilterXML`, `FuzzBreadthFormula`
- `formula/golden_test.go`: `TestGoldenCorpusSize`, `TestEveryBuiltinHasTestCoverage`, `TestGoldenFixtures`
- `formula/lazy_test.go`: `TestLazyIF`, `TestIFERRORAndIFNA`, `TestIFSChooseSwitch`
- `formula/locale_test.go`: `TestTranslateLocalized`, `TestLocalizedRoundTrip`, `TestLocaleNumberValueAndCase`, `TestTranslateLocalizedBuiltInLocales`, `TestLocaleDateTimeParsing`, `TestLocaleCasingExtended`
- `formula/lookup_cache_test.go`: `TestLookupHashCache`, `TestLookupCacheFallsBackForErrorsAndEmpty`, `TestLookupCacheUnversionedSource`, `TestLookupCacheLRUCapacity`, `BenchmarkVLookupTable_50k`
- `formula/lookup_extra_test.go`: `TestHLookup`, `TestXLookup`
- `formula/lookup_test.go`: `TestVLookup`, `TestIndex`, `TestMatch`, `TestFind`
- `formula/math_text_more_test.go`: `TestLogExp`, `TestCeilingFloorMRound`, `TestRoundSnapping`, `TestCeilingFloorMath`, `TestProperReptExact`, `TestCharCode`
- `formula/meta_test.go`: `TestMetaFunctions`, `TestCellFormatCode`
- `formula/r1c1_test.go`: `TestToR1C1`, `TestFromR1C1`, `TestR1C1RoundTrip`
- `formula/random_test.go`: `TestRandAndRandBetween`
- `formula/reference_test.go`: `TestRowsColumns`, `TestRowColumn`, `TestAddress`, `TestRowColumnCurrentCell`, `TestOffset`, `TestIndirect`, `TestIndirectR1C1`, `TestIndirectSheetQualified`
- `formula/reference_3d_external_test.go`: `TestThreeDReferenceEvaluation`, `TestThreeDStackingAndLiftedContexts`, `TestExternalWorkbookReferenceEvaluation`, `TestThreeDAndExternalRewrite`
- `formula/rewrite_test.go`: `TestRewriteInsertRows`, `TestRewriteDeleteRowsAndCols`, `TestRewriteDeleteSheet`, `TestRewriteStructuredAndQualifiedNames`, `TestRewriteMovedFormulaContext`, `TestRewriteTolerantOpaque`, `TestRewriteMove`, `TestRewriteMovePartialOverlap`, `TestRewriteMoveCrossSheet`, `TestRestoreFuturePrefixes`, `TestFuncTableMetadata`
- `formula/slab_v4_test.go`: `TestCopyPromoteArrayHandleSharedGraph`, `TestCopyPromoteCyclicLambdaClosure`, `TestVMTransientSlabResetPerRun`
- `formula/stats_test.go`: `TestMedian`, `TestModeSingle`, `TestStdevVar`, `TestLargeSmall`, `TestRankEq`, `TestPercentileQuartile`
- `formula/structured_test.go`: `TestStructuredReferences`, `TestStructuredColumnarReferences`, `TestStructuredReferenceParseErrors`, `TestStructuredReferenceNode`
- `formula/text_more_test.go`: `TestRoundDirected`, `TestTextJoin`, `TestSubstitute`, `TestSearch`, `TestValueLocale`, `TestValue`
- `formula/textfmt_test.go`: `TestTextFunction`
- `formula/tier1_extra_test.go`: `TestAggregateFunction`, `TestAggregateSkipsNested`, `TestAggregateNestedDetectionResolverAndText`, `TestSubtotalAggregateVisibilityResolvers`, `TestReferenceAndInfoHelpers`
- `formula/transpose_test.go`: `TestTransposeFormula`
- `formula/v2_functions_test.go`: `TestMoreAggregates`, `TestMoreInformation`, `TestReplaceAndNumberValue`, `TestDatedif`
- `formula/v2_more_test.go`: `TestTextAndInfoV2More`, `TestDateTimeV2More`, `TestStatsV2More`, `TestFinancialAndLookupV2More`
- `formula/v3_test.go`: `TestLetAndLambda`, `TestLambdaNonTailRecursionDepth`, `TestSequenceAndShaping`, `TestArrayShapingFunctions`, `TestTextShapingFunctions`, `TestCombinators`, `TestSpillRefOnArrayExpressions`, `TestArrayCriteriaLifting`, `TestRandArray`, `TestReduceLargeSequence`
- `formula/v5_format_test.go`: `TestTextLocaleTagsAndCalendarErrors`
- `formula/v5_ux3_test.go`: `TestUX3WholeColumnRowEvaluation`, `TestUX3WholeColumnRowRewritingAndShift`, `TestUX3ParseErrors`, `TestUX3LocalizedErrorsAndAliases`, `TestUX3AreasUnionReferences`, `TestUX3IndirectWholeReferences`, `TestUX3CellFilename`
- `formula/v5_ux4_test.go`: `TestUX4TextCalendarSystems`
- `formula/v17_union_test.go`: `TestUnionReferenceFidelity`, `TestUnionTopLevelDefinitionAndThreeD`
- `intern/interner_test.go`: `TestInternStableAndReserved`, `TestInternerCeilingEpochAndSweep`, `TestInternerReuseAndMemoryEstimate`
- `pkg/format/date_test.go`: `TestDate`, `TestDateErrors`, `TestDate1904System`, `TestDateLocale`
- `pkg/format/general_test.go`: `TestGeneral`
- `pkg/format/locale_test.go`: `TestLocaleTablesAndDefaults` (input locales, date fields, extended display tables/LCIDs)
- `pkg/format/number_test.go`: `TestNumber`, `TestNumberErrors`, `TestNumberWidth`
- `pkg/format/precision_test.go`: `TestRoundToFormat`
- `pkg/format/text_test.go`: `TestIsDatePattern`, `TestText`
- `pkg/format/v5_test.go`: `TestCJKTagsAndWeekdayTokens`, `TestJapaneseEraFormatting`
- `pkg/format/v5_ux4_test.go`: `TestUX4HijriThaiAndJapaneseCalendars`, `TestUX4DisplayLocalesAndCalendars`, `TestUX4DisplayMetadataAndCompiledCache`
- `storage/bench_test.go`: `BenchmarkTileGet`, `BenchmarkObjSlabAlloc`
- `storage/slab_test.go`: `TestSlabAllocGetFree`, `TestSlabReuseBumpsGeneration`, `TestSlabStaleHandlePanics`, `TestSlabDoubleFreePanics`
- `storage/slab_v4_test.go`: `TestTransientSlabAllocResetStale`, `TestDurableSlabAllocSetFree`, `TestCopyPromoteHandleSharedGraph`, `TestCopyPromoteHandleCyclicGraph`
- `storage/tile_test.go`: `TestTileSetGetMaskVersion`, `TestTileClearOnEmpty`, `TestTileKeyDistinct`, `TestLocalIndex`
- `xlsx/autofilter_test.go`: `TestAutoFilterXLSXRoundTrip`, `TestAutoFilterUnsupportedPreservedVerbatim`, `TestAutoFilterExtendedShapesXLSXRoundTrip`, `TestAutoFilterExtendedShapeAttrsRoundTrip`, `TestTableCalculatedColumnsStyleAndAutoFilterXLSXRoundTrip`
- `xlsx/columnar_test.go`: `TestColumnarTablesXLSXRoundTrip`
- `xlsx/corpus_test.go`: `TestCorpusRoundTrip`, `TestRealWorldCorpusRoundTrip`, `TestCorpusLibreOfficeReopen`
- `xlsx/datatable_test.go`: `TestDataTableXMLRoundTrip`, `TestDataTableCachedBodyRefreshLoadAndFormulaText`, `TestDataTableXMLOneDimensionalRoundTrip`
- `xlsx/fuzz_test.go`: `FuzzStreamWorksheet`, `FuzzOOXMLTextRoundTrip`, `FuzzReadArchive`
- `xlsx/hyperlink_comment_test.go`: `TestCommentsHyperlinksRichRunsXLSXRoundTrip`
- `xlsx/layout_test.go`: `TestSheetLayoutOutlinesPageSetupXLSXRoundTrip`
- `xlsx/pivot_test.go`: `TestPivotTableSampleLoadsModels`, `TestImportedPivotRegeneratesFromModel`
- `xlsx/pivotchart_test.go`: `TestChartAuthoringXLSXRoundTrip`, `TestChartAuthoringOptionsXLSXRoundTrip`, `TestPivotLayoutAuthoringXLSXRoundTrip`, `TestPivotLayoutRecordsOnlyXLSXRoundTrip`, `TestChartSheetAndSidecarRegenerationXLSX`, `TestChartSheetAndPivotsRegenerateXLSX`, `TestScatterChartAuthoringXLSXRoundTrip`
- `xlsx/reference_3d_external_test.go`: `TestThreeDAndExternalReferenceRoundTrip`
- `xlsx/v15_test.go`: `TestImportedStyleEditingXLSXRoundTrip`, `TestExtendedImportedStyleEditingXLSXRoundTrip`, `TestThreadedCommentsXLSXRoundTrip`, `TestThreadedCommentsLegacyVMLFallbackXLSXRoundTrip`, `TestExternalLinksAuthoringXLSXRoundTrip`, `TestExistingExternalLinksPreservedAndMerged`, `TestExternalLinkCacheSheetDataXLSXRoundTrip`, `TestImportedExternalLinkCacheResolvesWithoutResolver`, `TestImportedChartsParseIntoModels`
- `xlsx/v16_test.go`: `TestConditionalFormattingBreadthXLSXRoundTrip`, `TestConditionalFormattingIconSetAndTimePeriodXLSXRoundTrip`, `TestCalcModeXLSXRoundTrip`, `TestReferenceStyleCalcPrRoundTrip`
- `xlsx/v17_test.go`: `TestWorkbookNameVariantsXLSXRoundTrip`, `TestUnionDefinedNameXLSXRoundTrip`
- `xlsx/v18_test.go`: `TestProtectionStylesXLSXRoundTrip`, `TestSortStateXLSXRoundTrip`
- `xlsx/v19_test.go`: `TestThemeAndIndexedColorsXLSXRoundTrip`, `TestThemeStyleEditPreservesReferencesXLSX`, `TestThemeAuthoringXLSX`, `TestUpdateThemeXMLPreservesOtherSchemes`, `TestThemeStyleEditXLSXRoundTrip`
- `xlsx/protection_hash_test.go`: `TestProtectionPasswordHashXMLRoundTrip`, `TestModernProtectionHashXMLRoundTrip`
- `xlsx/protection_options_test.go`: `TestProtectionOptionsAndWorkbookLocksRoundTrip`
- `xlsx/scenario_test.go`: `TestScenarioXMLRoundTrip`
- `xlsx/scenariomodels_test.go`: `TestScenarioCrossSheetInputsXLSXRoundTrip`
- `xlsx/sheets_models_test.go`: `TestDataValidationXLSXRoundTrip`, `TestDataValidationXLSXOperatorsAndMetadata`, `TestDataValidationXLSXImportedAttributesAndSqrefs`, `TestOpaqueDefinedNameXLSXRoundTrip`, `TestNamedFunctionXLSXRoundTrip`
- `xlsx/styles_models_test.go`: `TestNamedCellStylesAndInheritanceXLSXRoundTrip`, `TestProtectedRangeSecurityDescriptorXLSXRoundTrip`, `TestUnsupportedConditionalAndProtectedRangeShapesPreservedVerbatim`, `TestStylesConditionalFormattingAndProtectedRangesXLSXRoundTrip`
- `xlsx/sheetsmodels_test.go`: `TestFilterViewsRenderHintsAndProtectedMetadataXLSXRoundTrip`
- `xlsx/relationalmodels_test.go`: `TestRelationshipsJoinsReportsXLSXRoundTrip`
- `xlsx/tablemeta_test.go`: `TestTableSchemaConstraintsAndRelationshipsXLSXRoundTrip`, `TestTableMetadataMalformedFallback`
- `xlsx/v5_test.go`: `TestPackagePassthroughAndOOXMLText`, `TestPreservedSheetRelationshipIDsAndTableAllocation`, `TestFuturePrefixRestoreAndControlChars`, `TestSharedFormulaSurvivesStructuralEdit`
- `xlsx/v5_ux0_test.go`: `TestUnsupportedFormulaPreservedRoundTrip`, `TestRichTextStringsRoundTrip`, `TestTableXMLPreservedAndPatched`
- `xlsx/v5_ux1_test.go`: `TestPrecisionAsDisplayedCalcPrRoundTrip`
- `xlsx/v5_ux2_test.go`: `TestVisibilityHiddenRowsColsProtectionRoundTrip`
- `xlsx/v5_ux5_test.go`: `TestUX5StreamingLargeWorksheet`, `TestStreamSheetReaderPreservesRootAttrsAndUnknownChildren`, `TestUX5SharedFormulaWriteCompression`, `TestUX5SharedFormula2DBlockCompression`, `TestUX5ShortFormulasNotShared`, `TestUX5OOXMLTextRoundTripEdge`, `TestUX5StreamingMalformedXML`
- `xlsx/xlsx_test.go`: `TestIterativeSettingsRoundTrip`, `TestRoundTripDynamicArraySpill`, `TestLegacyCSEArrayImportFixedFootprintAndPromotion`, `TestRoundTripBlockedSpillAndCalcError`, `TestRoundTrip`, `TestMarshalContainsRequiredParts`, `TestDefinedNamesRoundTrip`, `TestStylesAndNumberFormatsRoundTrip`, `TestSheetLayoutRoundTrip`, `TestSharedFormulas`, `TestTablesRoundTrip`, `TestReadTableParts`, `TestSaveOpen`, `TestDate1904RoundTrip`, `TestReadSharedStringsAndFallback`
- `tools/benchsignoff/main_test.go`: `TestParseAndSummarizeBenchmarkOutput`, `TestBuildResultsDetectsTargetFailures`, `TestSummarizeValuesMedian`

---

## 10. Known test gaps and limitations

- Golden fixtures cover 851 Excel-authored cases; less common functions
  (`INFO("system")`, `XLOOKUP`/`XMATCH` edge modes, `NETWORKDAYS.INTL`/
  `WORKDAY.INTL`, `DAYS`, text-shaping family) use hand tests or limited cases.
- Excel reopen verification requires WinApps/FreeRDP + desktop Excel and is a
  manual/developer gate (`tools/oracle/reopen.sh`), not a CI job.
- LibreOffice reopen verification is opt-in (`CALC_XLSX_CORPUS_REOPEN=1`).
- Fuzz campaigns are time-boxed; the release gate requires a 1-hour
  `FuzzFormulaEngine` run.
- Performance numbers vary with thermals/power limits on 15 W mobile CPUs;
  release sign-off must pin the 6-core/14 GB reference hardware
  (`GOMAXPROCS=6`) and power/thermal conditions.
- Known functional limitations (see
  [PROJECT_DOCUMENTATION.md §17](PROJECT_DOCUMENTATION.md#17-known-limitations))
  remain documented rather than tested as supported behavior.
