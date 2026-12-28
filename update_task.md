# Update Task Checklist — CSV/TSV, ODS, XLS, and XLSM Engine Codecs

## Scope

- [x] Follow `update.md` plan: add engine-side format packages next to `xlsx/`.
- [x] Add CSV/TSV open + save with dialect, encoding, quoting, locale decimal, and type-inference handling.
- [x] Add ODS read + write with OpenFormula ↔ Excel formula translation, sheets, merges, layout, styles, and number/date formats.
- [x] Add XLS (BIFF8) read-only import and XLSM macro-preserving round-trip support.
- [x] Keep the module dependency-free (Go standard library + existing internal packages only).
- [x] Leave existing packages unchanged except for Graphify reference cleanup and XLSM content-type preservation.
- [x] Remove all Graphify tooling, files, folders, and references.

---

## CSV/TSV package (`csv/`)

### Files

- [x] `csv/csv.go` — package docs, `Options`, `Dialect`, `Open`, `Read`, `Save`, `Write`, `Marshal`, `Sniff`, sheet-name sanitization, path-based TSV defaults.
- [x] `csv/encoding.go` — UTF-8, UTF-8 BOM, UTF-16LE/BE, Latin-1 detection and encoding.
- [x] `csv/parse.go` — record/field scanner, quoted fields, delimiter detection, decimal-separator detection, number/boolean/error coercion.
- [x] `csv/write.go` — value formatting, quoting, line endings, sparse sheet bounds, style-free export.
- [x] `csv/csv_test.go` — 19 test functions covering reading, writing, sniffing, encodings, quoting, locales, round-trips, and limits.

### Public API

- [x] `Open(path string, opts Options) (*engine.Workbook, error)`
- [x] `Read(r io.Reader, opts Options) (*engine.Workbook, error)`
- [x] `Save(wb *engine.Workbook, path string, opts Options) error`
- [x] `Write(wb *engine.Workbook, w io.Writer, opts Options) error`
- [x] `Marshal(wb *engine.Workbook, opts Options) ([]byte, error)`
- [x] `Sniff(data []byte) Dialect`
- [x] `Options`: `Delimiter`, `DecimalSeparator`, `Encoding`, `TextOnly`, `SheetName`, `Sheet`, `QuoteAll`, `LineEnding`.
- [x] `Dialect`: `Delimiter`, `DecimalSeparator`, `Encoding`.

### Read behavior

- [x] Auto-detect UTF-8, UTF-8 BOM, UTF-16LE/BE (BOM and BOM-less heuristic), and Latin-1.
- [x] Honor explicit `Encoding`; reject unknown encodings and contradictory BOMs.
- [x] Sniff delimiters among `,`, `;`, tab, `|` using column consistency, foreign-delimiter residue, column count, and candidate order.
- [x] Ignore digit-comma-digit residues so semicolon-delimited comma-decimal files sniff correctly.
- [x] Auto-detect comma decimal separators when delimiter is not comma.
- [x] Parse dot-decimal numbers with valid thousands grouping (`1,234.56`).
- [x] Parse comma-decimal numbers with valid dot thousands grouping (`1.234,56`).
- [x] Support quoted fields, doubled quotes (`""`), embedded delimiters/newlines, CRLF/LF/CR, blank lines, trailing delimiters, and ragged rows.
- [x] Infer numbers, booleans (`TRUE`/`FALSE`), and Excel error literals.
- [x] Support `TextOnly` mode to import every non-empty field as text.
- [x] Keep unquoted empty fields as empty cells.
- [x] Preserve quoted empty `""` as an empty string.
- [x] Derive sheet name from `Open` file name, sanitize Excel-forbidden characters, trim apostrophes, cap at 31 runes, fall back to `Sheet1`.
- [x] Use `Sheet1` for `Read` unless `Options.SheetName` is set.
- [x] Reject rows beyond `cell.MaxRows` and records wider than `cell.MaxCols`.
- [x] Force tab delimiting for `.tsv`/`.tab` paths.

### Write behavior

- [x] Write one selected sheet (`Options.Sheet`, default first sheet).
- [x] Write evaluated snapshot values only: numbers stay numeric, booleans/errors use literals, strings preserved, formulas written as computed values, no styles.
- [x] Quote fields containing delimiter, quotes, CR/LF, or leading/trailing whitespace.
- [x] Write empty string cells as `""` to preserve string type on reopen.
- [x] Support `QuoteAll`.
- [x] Support `\n`, `\r\n`/`crlf`, and `\r`/`cr` line endings.
- [x] Support decimal-comma output and reject conflict with comma delimiter.
- [x] Support UTF-8, UTF-8 BOM, UTF-16LE, UTF-16BE, and Latin-1 output.
- [x] Return an error when Latin-1 output encounters characters above `U+00FF`.
- [x] Default to tab delimiter for `.tsv`/`.tab` paths in `Save`.

### CSV tests

- [x] `TestSniff` — all delimiters, decimal comma, BOM/UTF-16/Latin-1, empty input.
- [x] `TestOpenDetectsAndCoerces` — filename sheet name, types, errors, quoted fields, leading zeros, scientific notation.
- [x] `TestOpenSemicolonDecimalComma` — semicolon delimiter, comma decimals, grouped values.
- [x] `TestOpenTabsPipesAndTSVExtension` — tab/pipe detection and `.tsv` forcing tabs.
- [x] `TestOpenQuotedFieldsAndEmbeddedNewline` — embedded newlines and escaped quotes.
- [x] `TestOpenEncodings` — UTF-8 BOM, UTF-16LE/BE, Latin-1, explicit encodings, conflicts.
- [x] `TestOpenTextOnlyAndEmptyFields` — text-only mode and quoted-empty distinction.
- [x] `TestOpenBlankLinesAndRaggedRows` — blank lines and ragged rows.
- [x] `TestOpenExplicitDelimiterAndSheetName` — explicit overrides.
- [x] `TestOpenEmptyFile` — empty input creates a sheet.
- [x] `TestSaveBasicValues` — values, booleans, errors, quoting, formula results, no formula text.
- [x] `TestSaveOptions` — delimiter, decimal separator, CRLF, `QuoteAll`, whitespace quoting.
- [x] `TestSaveMultiSheetSelection` — sheet selection and out-of-range error.
- [x] `TestSaveEncodings` — BOM/UTF-16/Latin-1 output and unrepresentable rune error.
- [x] `TestRoundTrip` — value round-trip and semicolon/comma-decimal numeric round-trip.
- [x] `TestSaveTSVExtension` — `.tsv` save/open defaults.
- [x] `TestSheetNameSanitize` — forbidden characters and 31-rune truncation.
- [x] `TestParseNumberLocale` — dot/comma parsing and grouping validation.
- [x] `TestOptionsAndLimitErrors` — invalid options, nil/no-sheet workbooks, too many fields.

---

## ODS package (`ods/`)

### Files

- [x] `ods/ods.go` — package docs, namespace constants, `Open`, `Read`, `Save`, `Write`, ZIP part lookup.
- [x] `ods/formula.go` — OpenFormula → Excel and Excel → OpenFormula translation.
- [x] `ods/styles.go` — style parsing/inheritance, property layers, colors/lengths/borders, number/date format mapping, Excel → ODS data-style XML.
- [x] `ods/read.go` — streaming `content.xml`/`styles.xml` parser, repeated rows/cells, merges, layout metadata, typed values, formula queue.
- [x] `ods/write.go` — ODF 1.3 package writer, sparse row/column generation, style deduplication, value/formula output, packaging.
- [x] `ods/ods_test.go` — formula/format translation, full round-trip, hand-crafted ODS import, edge cases.

### Public API

- [x] `Open(path string) (*engine.Workbook, error)`
- [x] `Read(r io.ReaderAt, size int64) (*engine.Workbook, error)`
- [x] `Save(wb *engine.Workbook, path string) error`
- [x] `Write(wb *engine.Workbook, w io.Writer) error`
- [x] `Marshal(wb *engine.Workbook) ([]byte, error)`

### ODF package output

- [x] Emit `mimetype` as first ZIP entry, stored uncompressed, with `application/vnd.oasis.opendocument.spreadsheet`.
- [x] Emit `META-INF/manifest.xml` with root and part entries.
- [x] Emit `content.xml` with automatic styles and spreadsheet body.
- [x] Emit `styles.xml` with default table-cell style.
- [x] Emit `meta.xml` with generator metadata.
- [x] Use ODF 1.3 version markers and required namespaces.

### Read behavior

- [x] Parse `styles.xml` first, then stream `content.xml` token-by-token without loading the table DOM.
- [x] Import multiple `table:table` sheets with names.
- [x] Import `table:display="false"` as hidden sheet visibility.
- [x] Import `float`, `percentage`, and `currency` as numbers.
- [x] Import `boolean` values.
- [x] Import `string` values, preferring `office:string-value` over paragraph text.
- [x] Import `calcext:value-type="error"` as Excel error cells.
- [x] Import `date` and datetime values as workbook date-system serials.
- [x] Import ISO 8601 `time` durations (`PT12H30M00S`) as fractions of a day.
- [x] Join multiple `<text:p>` paragraphs with newlines.
- [x] Expand `<text:s text:c="N"/>`, `<text:tab/>`, and `<text:line-break/>`.
- [x] Ignore annotations/comments inside cells.
- [x] Expand `table:number-columns-repeated` and `table:number-rows-repeated` with grid-limit clamping.
- [x] Advance indices quickly for repeated pure-empty rows/cells.
- [x] Translate `table:formula` OpenFormula values to Excel syntax.
- [x] Apply formulas after all sheets exist so cross-sheet references resolve.
- [x] Fall back to cached cell values when formula translation or compilation fails.
- [x] Import cell spans as `engine.MergeRange` and skip `covered-table-cell`.
- [x] Import column widths, row heights, hidden rows/columns, and frozen panes.
- [x] Resolve `style:parent-style-name` style inheritance.
- [x] Map bold/italic/underline/strike, font name/size/color, vertical alignment, super/subscript, fill color, horizontal alignment, wrap, and borders into `engine.CellStyleSpec`.
- [x] Parse ODS number/percentage/currency/date/time/text styles into Excel number formats.

### Write behavior

- [x] Serialize all workbook sheets from a snapshot.
- [x] Write values, formulas, modeled styles, merges, column widths, row heights, hidden rows/cols, and freeze panes.
- [x] Write `table:formula="of:=..."` via Excel → OpenFormula translation.
- [x] Also write cached/evaluated values and display text for formula cells.
- [x] Deduplicate cell styles into `ceN` definitions and data styles into `Nn` definitions.
- [x] Write modeled font/fill/alignment/wrap/border properties and number/date formats.
- [x] Emit sparse rows and columns with repeat runs for empty gaps.
- [x] Emit merged anchors with span attributes and covered positions as `<table:covered-table-cell/>`.
- [x] Preserve leading/trailing/repeated spaces with `<text:s text:c="N"/>` and tabs with `<text:tab/>`.
- [x] Split embedded newlines into multiple `<text:p>` paragraphs.
- [x] Write hidden sheets with `table:display="false"`.
- [x] Write errors as `office:value-type="string" calcext:value-type="error"`.

### Formula translation

- [x] Strip `of:=`, `oooc:=`, `msoxl:=`, `ods:=`, and leading `=` on OpenFormula input.
- [x] Convert `[.A1]` and `[.A1:.B2]` references.
- [x] Convert sheet references `[$Sheet.A1]` and `[$'My Sheet'.$A$1]`.
- [x] Convert whole-column `[.A:.B]` and whole-row `[.1:.3]` references.
- [x] Convert `;` argument separators to `,`.
- [x] Convert `|` array row separators to `;`.
- [x] Convert `{1;2|3;4}` inline arrays to `{1,2;3,4}`.
- [x] Strip `COM.MICROSOFT.` and `ORG.OPENOFFICE.` function prefixes.
- [x] Preserve string literals, doubled quotes, embedded semicolons, and error literals.
- [x] Emit `of:=` prefix on Excel → OpenFormula output.
- [x] Recognize cell, range, whole-column, whole-row, sheet-qualified, and absolute references.
- [x] Preserve `$` absolute markers.
- [x] Convert `,` to `;` and array `;` to `|`.
- [x] Avoid mistaking function names such as `LOG10(` for cell references.
- [x] Quote sheet names when OpenFormula syntax requires it.

### Number format mapping

- [x] Round-trip `0`, `0.00`, `#,##0`, `#,##0.00`.
- [x] Round-trip `0%`, `0.00%`.
- [x] Round-trip `$#,##0.00`.
- [x] Round-trip `yyyy-mm-dd`, `yyyy-mm-dd hh:mm:ss`, `hh:mm`, `dd/mm/yyyy`, `m/d/yyyy`.
- [x] Support text style `@`.
- [x] Translate first section only for multi-section formats; unsupported formats fall back to General.

### ODS tests

- [x] `TestFormulaTranslation` — OpenFormula ↔ Excel tables and invalid-reference error.
- [x] `TestNumberFormatMapping` — all supported format round-trips and percentage fallback.
- [x] `TestODSRoundTrip` — typed values, tricky strings, formulas, cross-sheet refs, merges, layout metadata, styles, date format, package checks, second round-trip stability.
- [x] `TestReadHandcraftedODS` — style inheritance, number styles, frozen headers, repeats, merges/covered cells, date/datetime/time/percentage/currency/string-value/error cells, rich text runs, cross-sheet formula.
- [x] `TestODSEdgeCases` — nil/no-sheet workbooks, empty sheet, hidden visibility, filesystem `Save`/`Open`, invalid ZIP, missing `content.xml`.

---

## XLS package (`xls/`)

### Files

- [x] `xls/xls.go` — package docs, `Open`, `Read`, `Workbook` stream selection (case-insensitive) and BIFF5/7 rejection.
- [x] `xls/cfb.go` — OLE2 compound file reader (FAT/DIFAT chains, mini stream and mini FAT, directory entries, 64-byte/512-byte/4096-byte sectors).
- [x] `xls/biff.go` — BIFF8 globals and worksheet record parser (SST + CONTINUE with rich/ext runs, DateMode, BoundSheet visibility, Font, Format, XF, Palette, SupBook, ExternSheet, values, RK/MULRK, labels, merges, row/column layout, shared formulas, constant literal formula records).
- [x] `xls/formula.go` — BIFF8 Ptg token decoder (refs, relative refs with row/column wrap, areas, 3-D refs, operators, functions, PtgAttr variants including attrSum/attrChoose/attrSpace payloads).
- [x] `xls/style.go` — BIFF8 fonts/colors/XF → `engine.CellStyleSpec` and built-in number formats.
- [x] `xls/fixture_test.go` — synthetic BIFF8 record/stream and CFB writer builders.
- [x] `xls/xls_test.go` — comprehensive import tests.

### Public API

- [x] `Open(path string) (*engine.Workbook, error)`
- [x] `Read(r io.ReaderAt, size int64) (*engine.Workbook, error)`

### Read behavior

- [x] Parse OLE2 CFB containers and locate the `Workbook` stream (regular FAT and mini stream); reject non-CFB input and BIFF5/BIFF7 workbooks with a clear error.
- [x] Import sheet names, order, and visibility (`hidden`, `veryHidden`); reject workbooks with no sheets.
- [x] Import `date1904` workbook date system.
- [x] Import numbers, RK/MULRK, LABEL/LABELSST/RSTRING, booleans/errors, blank styled cells, and cached formula values.
- [x] Import shared strings split across SST + CONTINUE records, including UTF-16 strings and rich-text/ext run skipping.
- [x] Recover formulas from Ptg streams: cell/area refs, relative refs (`PtgRefN`/`PtgAreaN`), 3-D sheet refs, operators, functions, shared formulas (`ShrFmla` + `PtgExp`).
- [x] Handle `PtgAttr` variants (semi, if, choose, goto, sum, space, ifError) with correct payload consumption.
- [x] Import constant bool/error/string/number FORMULA records as direct values rather than formulas.
- [x] Import cell styles: font name/size/color/bold/italic/underline/strike, super/subscript, fill pattern/colors, alignment, wrap, borders, number formats.
- [x] Import merges, row heights, hidden rows, column widths (using DefColWidth), and hidden columns.
- [x] Fall back to cached cell values when formula decoding or compilation fails.
- [x] Validated against a real LibreOffice-generated `.xls` (values, styles, merges, layout, cross-sheet/shared/`SUM` formulas, Unicode).

### XLS tests

- [x] `TestReadMainWorkbookMiniStream` / `TestReadMainWorkbookRegularStream` — full fixture via both CFB stream paths.
- [x] `TestDate1904`
- [x] `TestSSTContinuationAndRichStrings`
- [x] `TestOpenFileAndErrors`
- [x] `TestDecodeFormulaAttrTokens` — attrSum, attrSemi, attrSpace, attrChoose payload handling.
- [x] `TestConstantFormulaRecordsImportAsValues`

---

## XLSM macro preservation (`xlsx/`, `engine/`)

- [x] Preserve non-default main workbook content types (`.xlsm` `application/vnd.ms-excel.sheet.macroEnabled.main+xml`, `.xltx`, `.xltm`) in `engine.PackageExtras.WorkbookContentType` without disturbing preserved content-type override ordering.
- [x] Emit the preserved workbook content type from `[Content_Types].xml`; keep `spreadsheetml.sheet.main+xml` default for plain `.xlsx`.
- [x] Keep `xl/vbaProject.bin`, its `bin` content-type Default, and the workbook `vbaProject` relationship verbatim through read/save/reload.
- [x] Add `Workbook.HasVBAProject()` so the UI can show a "macros preserved but not executed" notice.
- [x] `TestXLSMMacroPreservationRoundTrip` — macro-enabled package round-trips vbaProject bytes, content type, relationship, workbook `codeName`, and stays stable on reload; plain workbooks keep the standard content type.

---

## Verification

- [x] `gofmt -w csv ods xls engine xlsx`
- [x] `go build ./...`
- [x] `go vet ./...`
- [x] `go test ./csv/ ./ods/ ./xls/ ./xlsx/ ./engine/`
- [x] `go test ./...` — all existing and new packages pass.
- [x] `go list -m all` shows only `github.com/The-A-Suite/go-calc-engine` (no third-party modules).

---

## Graphify removal

- [x] Deleted `graphify-out/` directory (graph, cache, reports, HTML).
- [x] Deleted `AGENTS.md` (contained only Graphify usage rules).
- [x] Removed Graphify and `AGENTS.md` entries from `.gitignore`.
- [x] Removed Graphify references from `docs/ARCHITECTURE_AND_STRUCTURE.md`.
- [x] Removed Graphify references from `docs/PROJECT_DOCUMENTATION.md`.
- [x] Removed Graphify refresh note from `docs/IMPLEMENTATION_PLAN.md`.
- [x] Removed `graphify-out` skip from `formula/golden_test.go`.
- [x] Verified no remaining Graphify references outside `update_task.md`.
- [x] Re-ran `go test ./formula/` successfully after the golden-test update.

---

## Remaining / follow-ups

- [x] Wire `csv`, `ods`, and `xls` codecs and XLSM open/save into the A Sheet bridge extension dispatch (`.xlsx`, `.xlsm`, `.xls`, `.csv`, `.tsv`, `.ods`).
- [x] Add CSV/ODS import-options dialog and multi-sheet CSV warning/active-sheet selection in A Sheet.
- [x] Add XLS (Excel 97–2003 / BIFF8) read-only import package.
- [x] Add XLSM open/save with `vbaProject.bin` preservation and workbook macro-enabled content type.
- [x] Show the “macros preserved but not executed” notice (using `Workbook.HasVBAProject()`) in A Sheet.
- [x] Add PDF export from A Sheet print preview.
- [x] Preserve unmodeled ODS features when needed: charts, pivot tables, drawings, comments, conditional formatting, data validation, named ranges, protection metadata, rich text runs. (`ods/features.go`, `ods/features_write.go`, `ods/rawxml.go`, `engine.PackageExtras.ODSRaw`; comments, rich runs, names, database ranges/tables, validations, `calcext` conditional formats, and protection metadata map through engine models; charts/pivots/drawings and other unmodeled parts/XML/styles round-trip verbatim.)
- [x] Extend ODS formula translation for structured references, external workbook references, and exotic sheet spans. (`ods/formula.go`, `ods/structured.go`: 3-D sheet spans, quoted span sheets, external workbook file-URL references, structured refs resolved from `engine.Table` on export.)
- [x] Extend ODS number-format handling for multi-section negative/zero variants and less common formats. (`ods/styles.go`: `style:map` positive/negative/zero/text sections, fractions, scientific, elapsed time, optional decimals, empty sections.)
- [x] Update README/docs public package lists and repository layout for `csv/`, `ods/`, and `xls/`.
- [x] Preserve workbook-structure protection in ODS. (`ods/features.go`, `ods/features_write.go`, `ods/rawxml.go`, `ods/read.go`, `ods/write.go`: foreign-namespace `gce:workbook-protection` extension element round-trips structure/window/revision locks and legacy or modern password hashes; other ODF consumers ignore it. `TestODSWorkbookProtectionRoundTrip` covers flags, legacy and modern hash round-trips; LibreOffice loads the generated ODS while ignoring the extension.)
- [x] Index range-precedent lookups for range-heavy formula graphs. (`engine/calc.go`, `engine/engine.go`, `engine/engine_test.go`: `formulaRangeIndex` maps formula columns to sorted rows and replaces the per-range full-workbook formula scan; 200,000-row `SUM` recalculation drops from about 5 minutes to about 0.6 seconds. `TestRangePrecedentsAcrossFormulaColumns` covers narrow and wide range lookups.)
- [x] Bulk rectangle style authoring. (`engine/cell_style.go`, `engine/cell_style_test.go`: `SetCellStyleSpecRect` + `StyleSpecResolver` assign modeled styles across an inclusive rectangle with one publish and one undo record, per-cell existing-style resolution, merged-cell anchor mapping, shared style-index dedupe, atomic rejection on invalid specs or protected ranges; a 500,000-cell column format takes about 0.4 s. `TestCellStyleSpecRect` covers patch/clear resolution, single undo/redo, dedupe, atomic rejection, merges, and protection.)

---

# Large-Workbook Caps — Engine Checklist (2026-12-28)

Engine-side parts of A Sheet's `update_task.md` (its sections 4, 7, 8). Release
each completed block as its own engine version (VERSION, VERSIONING table, docs,
`update_task.md`, commit + annotated tag + push) and bump A Sheet `go.mod` /
`about.go` `EngineVersion` / README pin.

## Scope

- [x] Column/row default styles (section 4) — O(1) whole-column/row formatting. (`engine/style_defaults.go`, tests, xlsx/ODS/XLS/CalcBin round-trip, released `1.26.0`.)
- [x] Delta undo for rectangle style and clear edits (section 7). (`styleDelta`/`cellDelta` undo in `engine/undo.go`, tests, released `1.26.1`.)
- [x] Formula/tile storage compaction for comfortable 1M-row workbooks (section 8), only if the profile justifies it. (Profile justified tile compaction; 16×16 tiles shipped in `1.27.0` — 1M×6 open 1.60 GB RSS / peak 2.08 GB, down from 2.87 GB / 3.54 GB; compiled formula programs deferred.)
- [x] Keep the module dependency-free (standard library only).
- [x] Keep existing public API compatible (additive changes only; pre-2.0 minor bump).

---

## 4. Column / row default styles (Excel formatting model)

### Design

- [x] Write design note: resolution order cell override → row default → column default (verify against Excel's row-`s` vs `<col style>` precedence and document the chosen order); store defaults as style indices into `styleSpecs` (`map[uint32]uint32` per sheet for columns and rows) so they share dedupe with cell styles. (`engine/style_defaults.go` header comment + `wb.colStyles`/`wb.rowStyles` keyed by sheet index.)
- [x] Decide storage location (`wb.colStyles`/`wb.rowStyles` vs `SheetMeta`); confirm snapshot, undo state, and CalcBin ownership. (Workbook maps cloned into `Snapshot.ColStyles`/`RowStyles`, `wbState`, and CalcBin slices.)
- [x] Define semantics: zero spec clears a default; per-cell override wins; removing a cell override (`SetCellStyleSpec` with zero spec) exposes the default again; merged cells keep anchor semantics; interaction with protection (`permFormatCells`, `ErrRangeProtected`). (`SetColumnStyleSpecs` checks `permFormatCells` and protected-range intersections; `SetCellStyleSpecRect` sees effective style per anchor.)
- [x] Document interaction with `ClearFormats`, `SetCellStyleSpec`, `SetCellStyleSpecRect`, and imported `<col style>` / row `s` attributes. (`ClearFormats` clears column defaults whose column intersects the rectangle and row defaults whose row intersects it; doc comments on each API.)

### API

- [x] `SetColumnStyle(sheet uint16, c1, c2 uint32, spec CellStyleSpec) (int, error)` — one publish + one undo record; shared validation/normalisation with `SetCellStyleSpecRect`; bounds/protection checks. (`engine/style_defaults.go`.)
- [x] `SetRowStyle(sheet uint16, r1, r2 uint32, spec CellStyleSpec) (int, error)` — same. (`engine/style_defaults.go`; also `SetColumnStyleSpecs`/`SetRowStyleSpecs` and `SetColumnStyleIndices`/`SetRowStyleIndices` bulk single-edit setters for importers.)
- [x] Getters: `ColumnStyle(sheet, col)` / `RowStyle(sheet, row)` returning `(uint32, CellStyleSpec, bool)`; bulk getters if the bridge needs them. (`ColumnStyles`/`RowStyles` copies; snapshot `ColumnStyle`/`RowStyle`.)
- [x] `StyleSpecAt`, `StyleSpec`, `CellStyle` (and any effective-style helper) resolve cell → row → column. (`effectiveStyleLocked`/`effectiveStyle`, `EffectiveStyle` added; display, viewport, filter/format metadata, protection use it.)
- [x] `Snapshot` carries the column/row style maps; `Snapshot.StyleSpecAt` resolves the same way; viewport cell styles inherit defaults. (`Snapshot.ColStyles`/`RowStyles`; `TestColumnRowStyleDefaultsResolution` checks `ViewportCells` returns styled blanks.)
- [x] `ClearFormats(sheet, r1, c1, r2, c2)` clears per-cell styles and column/row defaults intersecting the rectangle (also clears a default whole column when selected). (`engine/paste.go`; `TestColumnRowStyleClearFormats`.)

### Persistence

- [x] xlsx read: parse `<cols><col style="N" min max>` and row `s` attributes into defaults without materialising per-cell styles (memory win when opening files with whole-column formatting). (`xlsx/read.go`, `xlsx/stream.go`; `TestColumnDefaultStylesKeepFileSmall`.)
- [x] xlsx write: emit `<col style>` for uniform column defaults and row `s` for row defaults; per-cell styles unchanged; round-trip test (open → save → reopen). (`xlsx/write.go`; `TestColumnRowDefaultStylesXLSXRoundTrip`.)
- [x] ODS read/write: map column/row default styles through `table:table-column` / row styles where the format supports it; document fallback if not exact. (`table:default-cell-style-name` on columns and rows, `ods/read.go`/`ods/write.go`; `TestODSColumnRowDefaultStylesRoundTrip`. Row defaults are emitted for rows present in the table; empty rows outside the written range are not materialised.)
- [x] XLS (BIFF8) read: map column/row XF defaults where applicable. (`xls/biff.go` ROW/COLINFO XF → `SetColumnStyleSpecs`/`SetRowStyleSpecs`; `TestColumnRowDefaultStylesImport`.)
- [x] `MarshalCalcBin` / `UnmarshalCalcBin` round-trips the new maps. (`engine/calcbin.go`; `TestColumnRowStyleCalcBinRoundTrip`.)
- [x] Undo state capture/restore includes the new maps. (`wbState.colStyles`/`rowStyles`; undo/redo tests in `TestColumnRowStyleDefaultsUndoAndValidation` and `TestColumnRowStyleClearFormats`.)

### Tests

- [x] Resolution-order tests: cell override vs row default vs column default, both defaults present, merged cells, protected cells. (`TestColumnRowStyleDefaultsResolution`, `TestColumnRowStyleBulkSettersAndProtectionResolution`; protection checks covered in `TestColumnRowStyleDefaultsUndoAndValidation`.)
- [x] `SetColumnStyle` / `SetRowStyle`: single publish + single undo/redo, equal-spec dedupe, zero-spec clear, invalid spec rejected atomically, out-of-bounds rejected. (`TestColumnRowStyleDefaultsUndoAndValidation`.)
- [x] `ClearFormats` clears intersecting defaults and leaves others intact. (`TestColumnRowStyleClearFormats`.)
- [x] xlsx round-trip: whole-column bold survives save/reopen as a column default (no 1M cell entries; file size stays small). (`TestColumnRowDefaultStylesXLSXRoundTrip`, `TestColumnDefaultStylesKeepFileSmall`; 50K rows stays under 512 KiB zipped with zero per-cell `s` attributes.)
- [x] CalcBin round-trip of column/row defaults. (`TestColumnRowStyleCalcBinRoundTrip`.)
- [x] Bench: whole-column format on a 500K-row sheet (target <= ~5 ms, flat RSS vs per-cell); extend `/tmp/perf500k` if useful. (`BenchmarkSetColumnStyleDefault500K`: ~1.53 ms/op, 929 KB/op, 222 allocs, no per-cell entries; also covered structural/sheet ops in `TestColumnRowStyleSheetAndStructuralOps`.)

### Release

- [x] Engine minor `1.26.0`: VERSION, CHANGELOG.md (local), VERSIONING.md table row, README badge/note, docs/ARCHITECTURE_AND_STRUCTURE.md, docs/PROJECT_DOCUMENTATION.md, HOW_TO_USE.md usage snippet, this checklist.
- [x] `gofmt -w` touched packages, `go vet ./...`, `go test ./...`.
- [x] Commit `Release v1.26.0: column/row default styles`, annotated tag `v1.26.0`, push main + tag; bump A Sheet (`go get ...@v1.26.0`, `about.go` EngineVersion, README pin, CHANGELOG, phase_task).

---

## 7. Delta undo for rectangle style and clear edits

### Problem

- [x] `SetCellStyleSpecRect`, `ClearFormats`, and `ClearContents` capture the full workbook state (`captureStateLocked`) before/after; at 3M styled cells each undo record holds full map copies.

### Implementation

- [x] Add a style-delta record (pre/post changed `cellStyles` entries, added/removed `styleSpecs`, plus column/row style maps from section 4) in `engine/undo.go`. (`styleDelta`/`cellStyleChange`/`sheetStyleChange`/`styleSpecChange`, single closure pair pre/post.)
- [x] Wire `SetCellStyleSpecRect`, `ClearFormats`, and `ClearContents` to use the delta instead of `captureStateLocked`. (`engine/cell_style.go`, `engine/paste.go`; `SetCellStyleSpec` and the column/row default setters also use `styleDelta`; `ClearContents` stores a sparse pre `cellDelta` with spill/array footprints and re-clears anchors on redo.)
- [x] Keep `UndoDepthLimit` / history-window behaviour and undo-group semantics (`BeginUndoGroup` / `EndUndoGroup`). (`TestStyleDeltaHistoryWindowAndGroups`; delta commands go through `pushUndoLocked`, groups still capture full state.)
- [x] Restores must be exact: same style indices, same `styleSpecs` allocation/dedupe behaviour for later edits. (`TestStyleDeltaUndoExactness`, `TestClearFormatsDeltaUndoExactness`.)

### Tests

- [x] Undo/redo of rect styles with mixed existing styles and newly allocated specs; clear formats; clear contents. (`engine/undo_delta_test.go`: `TestStyleDeltaUndoExactness`, `TestClearFormatsDeltaUndoExactness`, `TestClearContentsDeltaUndo` incl. spills, dependent formulas, interner sweep.)
- [x] Interleaved edit/undo/redo sequences; undo-stack trimming beyond the limit. (`TestStyleDeltaInterleavedEdits`, `TestStyleDeltaHistoryWindowAndGroups`.)
- [x] Bench: 3M-cell format + clear peak RSS and held undo-stack bytes before/after (extend `/tmp/perf500k`). (`/tmp/perf500k undo:500000:1` / `undo:500000:6`: 500K-column style heap +44 MB live incl. published map, clear-style delta +9 MB; 3M-cell style heap +191 MB (incl. published 3M style map), clear-style delta +51 MB; style 2.75 s, clear 215 ms, undo/redo ~0.5 s. Earlier full-state per-cell run on 500K×1 spiked RSS +103 MB vs ~44 MB heap now; held undo-stack delta ≈ 16 bytes/changed cell, ~48 MB for 3M cells.)
- [x] Existing engine undo tests green. (`go test -count=1 ./...` all green.)

### Release

- [x] Engine version (`1.26.1` or part of the next minor), same release checklist; bump A Sheet if any API changed. (`1.26.1` released; no API change, A Sheet pin bumped to `v1.26.1`.)

---

## 8. Formula / tile storage compaction (1M-row comfort)

Baseline (engine `v1.26.1`, `/tmp/perf500k`, 16-core/15 GB Linux):

- numbers-500k: open 11.72 s, RSS 871 MB, heapLive 551 MB, snapshot viewport 60×6 avg 214 µs / 60×20 avg 241 µs.
- formulas-500k (500K×6 `SUM(A:E)`): open 14.79 s, RSS 1397 MB, heapLive 854 MB; recalc 1.74 s, RSS 2056 MB, heapLive 1503 MB; snapshot RSS 2049 MB, heapLive 954 MB; viewport 60×6 avg 256 µs / 60×20 avg 271 µs.
- formulas-1m (1M×6 `SUM(A:E)`): open 33.77 s, RSS 2870 MB, heapLive 1707 MB; recalc 3.95 s, RSS 3542 MB, heapLive 3005 MB; snapshot RSS 3543 MB, heapLive 1906 MB; viewport 60×6 avg 288 µs / 60×20 avg 326 µs. (Earlier run peaked at 4098 MB RSS before HWM reset — same ballpark.)
- Profile (`/tmp/perf500k/base-1m.heap`, inuse 1.84 GB after publish):
  - 1.04 GB (56.7%) `applyScalarStagedLocked` — 64×64 tiles: 15,625 row tiles × 64 KB = 1.02 GB for 6M cells (96 MB of cell payload; ~90% of each tile's columns unused).
  - 0.39 GB (21.2%) `formula.CompileWithNames` — ~1M individually compiled shifted shared-formula `Program`s (each `Program` has 11 slice headers + flags ≈ 312 B plus backing arrays).
  - 0.07 GB interner (`intern.TryIntern`), 0.07 GB `setFormulaLocked` map/entry, 0.10 GB `ensureFullGraphLocked` adjacency, 0.07 GB `ensureDepIndexLocked`, 0.04 GB `publishLocked` map copies, 0.03 GB `depIndex.addRangeReader`, 0.03 GB `ShiftFormula` builders.

- [x] **Measure baseline first**: extend `/tmp/perf500k` to generate `formulas-1m.xlsx` (1M×6 `SUM(A:E)`); record open / recalc / peak RSS on the current engine (expect ~4 GB RSS at 1M). (Numbers above.)
- [x] **Profile**: identify top memory consumers at 1M rows (`wb.formulas map[Coord]uint32`, interning `in`, tiles/`shared` map, snapshot copies, `styleSpecs`, aggregates/columnar). (Breakdown above; tiles are the dominant consumer.)
- [x] **Set targets** in docs (e.g. <= ~2.5–3 GB RSS for 1M×6 `SUM` open + recalc). (Target: 1M×6 `SUM` open ≤ ~2 GB RSS, open + recalc peak ≤ ~2.5–3 GB RSS (at least ~1 GB below baseline), viewport 60×6 latency not regressed by more than ~20%.)
- [x] **Implement only what the profile justifies** (candidates: compact formula ID storage/interning, tile occupancy, snapshot map sharing, fewer per-cell allocations); keep the public API stable. (Implemented 16×16 tiles: `storage.TileBits=4`, `TileSize=16`, `CellsPerTile=256`, per-row `PopulatedMask`/`SpillGhostMask` words, `Tile.IsPopulatedLocal`, and all tile coordinate math/loops/writers/tests/docs moved to `TileSize`/`TileBits`; CalcBin payload unchanged. Compiled `Program`s (~0.38 GB at 1M) remain the largest remaining consumer and are deferred — post-tile RSS already beats the target and compacting programs needs a relative-offset/template VM redesign.)
- [x] **Bench before/after**: 500K and 1M `numbers`/`formulas` open+calc, RSS, viewport read latency; record numbers. (After: numbers-500k open 11.0 s, RSS 278 MB / heap 149 MB (was 871/551); formulas-500k open 15.1 s, RSS 831 MB / heap 452 MB (was 1397/854), recalc 1.66 s, RSS 973 MB / heap 699 MB (was 2056/1503), snapshot 973/554 (was 2049/954), viewport 60×6 260–294 µs (was 256), 60×20 295–303 µs (was 271); formulas-1m open 31.5 s, RSS 1597 MB / heap 903 MB (was 2870/1707), recalc 4.06 s, peak RSS 2082 MB / heap 1396 MB (was 3542/3005), snapshot RSS 2073 MB / heap 1106 MB (was 3543/1906), viewport 60×6 259 µs (was 288), 60×20 287 µs (was 326). Heap profile after (`/tmp/perf500k/after-1m.heap`): 1.08 GB inuse (was 1.84 GB), tiles 258 MB (was 1.04 GB), `CompileWithNames` 356 MB.)
- [x] **Tests**: full `go test ./...`; CalcBin round-trip regression for any storage format change. (`go vet ./...`, `go test ./...` green incl. `TestCalcBinRoundTrip` and all CalcBin round-trip tests; `storage/tile_test.go` updated + `TestTileIsPopulatedLocal`; corpus/fuzz tile diff helpers updated.)
- [x] **Release**: engine minor version + docs + A Sheet bump. (Released `1.27.0`: VERSION, CHANGELOG, VERSIONING, README, docs, this checklist; tag `v1.27.0`; A Sheet bump to `v1.27.0`.)

---

## Verification (every block)

- [x] `gofmt -w` on touched packages. (`gofmt -l .` clean across the module, including the previously unformatted `formula/rewrite_test.go`.)
- [x] `go vet ./...` (clean.)
- [x] `go test ./...` (all packages green; `go test -race ./storage/... ./engine/...` also green.)
- [x] `go list -m all` shows only `github.com/The-A-Suite/go-calc-engine` (no third-party modules).
- [x] Update `CHANGELOG.md`, `VERSION`, `VERSIONING.md`, docs, and this checklist; commit, tag, push; bump A Sheet `go.mod` / `about.go` / README / CHANGELOG / phase_task. (Completed per block: `v1.26.0` commit `8206471`, `v1.26.1` commit `30ee114`, `v1.27.0` commit `8917b9d` and tags pushed; A Sheet bumps `f4b23e9`, `3cc2254`, `d09dd98` pushed.)

## Progress notes

- 2026-12-28 — **Section 4 (column/row default styles) shipped in `1.26.0`.**
  Added `engine/style_defaults.go` with per-sheet column/row default style maps
  (`wb.colStyles`/`wb.rowStyles`, mirrored in snapshots/undo/CalcBin),
  Excel-order resolution (cell override → row default → column default) across
  `StyleSpecAt`/`CellStyle`/`EffectiveStyle`/`Display`/`ViewportCells`/filter
  metadata/protection, `SetColumnStyle`/`SetRowStyle` + bulk spec/index setters
  and getters, `ClearFormats` clearing intersecting defaults, structural/sheet
  ops maintenance, xlsx read/write of `<col style>`/row `s`, ODS
  `table:default-cell-style-name`, XLS ROW/COLINFO XF defaults, and CalcBin
  persistence. Tests: `engine/style_defaults_test.go`,
  `xlsx/style_defaults_test.go`, `ods/style_defaults_test.go`,
  `xls/style_defaults_test.go`. Benchmark: whole-column format on a 500K-row
  sheet ≈ 1.53 ms/op with no per-cell entries. `gofmt`, `go vet ./...`, and
  `go test ./...` green; A Sheet bumped to `v1.26.0`.
- 2026-12-28 — **Section 7 (delta undo for style and clear edits) shipped in
  `1.26.1`.** `engine/undo.go` gains `styleDelta` (changed cell overrides,
  column/row defaults, added/removed `styleSpecs`) and `commitStyleDeltaLocked`;
  `SetCellStyleSpec`, `SetCellStyleSpecRect`, `ClearFormats`, and all
  column/row default setters record deltas instead of full-state snapshots.
  `ClearContents` records a sparse pre `cellDelta` (spill/array footprints,
  interner marking) and re-clears anchors on redo via `commitClearDeltaLocked`.
  Tests: `engine/undo_delta_test.go` (exactness, clear formats/contents,
  interleaved edits, history window, undo groups). Bench: `/tmp/perf500k undo`
  (500K-column style heap +44 MB live, clear-style delta +9 MB; 3M-cell style
  heap +191 MB, clear-style delta +51 MB; undo/redo ~0.5 s). `gofmt`,
  `go vet ./...`, `go test ./...` green; A Sheet pin bumped to `v1.26.1`.
- 2026-12-28 — **Section 8 (tile storage compaction) shipped in `1.27.0`.**
  Measured the 1M×6 `SUM(A:E)` baseline (`/tmp/perf500k`: open 2.87 GB RSS,
  peak 3.54 GB) and profiled it (tiles 1.04 GB / 56.7% via
  `applyScalarStagedLocked`, 1M compiled shared-formula `Program`s 0.39 GB,
  interner/graph/dep-index ≈ 0.3 GB). Shrank `storage.Tile` from 64×64 to 16×16
  (`TileBits=4`, 256 `CellValue`s, per-row `PopulatedMask`/`SpillGhostMask`
  words, `IsPopulatedLocal`) and moved all tile coordinate math, scans,
  writers, CalcBin encoding, tests, and docs off hard-coded 64 geometry.
  After: 1M open 1.60 GB RSS / 0.90 GB heap, open + recalc peak 2.08 GB RSS /
  1.40 GB heap, published heap 1.11 GB (tiles 258 MB); 500K×6 open 0.83 GB /
  peak 1.05 GB; viewport reads unchanged (~0.26 ms per 60×6). Remaining top
  consumer is per-formula compiled programs (~0.38 GB), deferred for a
  template/relative-offset VM design. `gofmt`, `go vet`, `go test ./...`, and
  `go test -race ./storage/... ./engine/...` green; A Sheet bumped to
  `v1.27.0`.
- 2026-12-28 — **Follow-up `1.27.1`: shared snapshot formula maps + CELL-gated
  style dirtying** (needed by A Sheet section 4/7 dev checks). `publishLocked`
  now reuses the published formula/aggregate maps until formulas change and
  does one program lookup per formula; a style-only publish on 500K formulas
  drops 209 ms → 3–4 ms. `formula.Program.StyleMeta` marks formulas that call
  `CELL`, and style setters/undo use `markStyleDirtyLocked` so formatting does
  not force a full recalculation of ordinary formulas. Tests:
  `TestStyleEditUpdatesCellMetaAndSkipsUnaffectedFormulas`,
  `TestSnapshotSharesFormulaMapUntilFormulasChange`. `go vet`, `go test ./...`,
  and `-race` on engine/storage green; A Sheet bumped to `v1.27.1`.
- 2026-12-28 — **Follow-up `1.27.2`: sparse undo for `PasteSpecial`** (follow-up
  candidate from A Sheet section 3). `PasteSpecial` now captures a sparse
  `pasteDelta` (destination bounds, populated destination cells/styles,
  merged anchors, spill/CSE records) instead of full workbook-state pre/post
  snapshots; undo clears the destination rectangle and restores the sparse
  state, redo re-runs the paste from the restored source without a duplicate
  calculation, and `ColumnWidths` pastes keep the full-state path. Tests:
  `TestPasteDeltaUndoRedoExactness`, `TestPasteDeltaRestoresSpillAndMerge`,
  `TestPasteDeltaSparseUndoRecord` (asserts no full-state snapshot and zero
  captured pre cells on an empty 50K-row destination),
  `TestPasteColumnWidthsStillUndoable`. `gofmt`, `go vet`, `go test ./...`,
  and `go test -race ./storage/... ./engine/...` green; A Sheet bumped to
  `v1.27.2`.
