# Versioning Policy

This project follows [Semantic Versioning 2.0.0](https://semver.org/spec/v2.0.0.html).

- **Source of truth:** the [`VERSION`](./VERSION) file holds `MAJOR.MINOR.PATCH`.
- **Git tags:** prefix the version with `v`, for example `v0.1.0`.
- **Changelog:** every release moves its entries from `Unreleased` to a dated
  version section in [`CHANGELOG.md`](./CHANGELOG.md).

## What the numbers mean

| Bump | When |
|---|---|
| **MAJOR** | An incompatible change to the public Go API (exported types, functions, or semantics consumers rely on). |
| **MINOR** | New backward-compatible functionality (new functions, options, or packages). |
| **PATCH** | Backward-compatible bug fixes, performance work, or documentation. |

While the project is **pre-1.0** (`0.y.z`), the public API is deliberately
unstable: a MINOR bump may include an incompatible change, and the changelog
must call it out. `1.0.0` is the first stable-API release.

Pre-releases use SemVer pre-release identifiers: `v1.0.0-rc.1`,
`v1.0.0-beta.1`. They sort before the final release and are opt-in for
consumers.

## Go module tags

The module path is `github.com/The-A-Suite/go-calc-engine`.

- `v0.x.y` and `v1.x.y` tags are valid for this module path.
- A **major version 2 or later requires a `/v2` (or higher) suffix in the module
  path**, per the Go modules rule. We therefore treat a `2.0.0` bump as a
  deliberate, coordinated change: update the module path, imports, and tag.
- Tag the repository root (where `go.mod` lives); do not tag subdirectories.
- Annotated tags are preferred: `git tag -a vX.Y.Z -m "vX.Y.Z"`.

## Mapping to the engine roadmap

The internal roadmap uses capability levels named **v1–v5** (compute core,
function parity, dynamic arrays, concurrency, file fidelity). Those names are
**not** module major versions; they map onto backward-compatible MINOR releases:

| Roadmap capability level | First module release |
|---|---|
| Pre-v1 development | `0.x.y` |
| v1 — compute core gate | `1.0.0` |
| v2 — reference breadth & function parity | `1.1.0` |
| v3 — dynamic arrays & modern Excel | `1.2.0` |
| v4 — concurrency & performance | `1.3.0` |
| v5 — file fidelity, structure & what-if | `1.4.0` |
| Production-readiness hardening | `1.5.0` |
| Google Sheets compatibility & sheet models | `1.6.0` |
| Relationships, joins & multi-table reporting | `1.7.0` |
| Table workflow, reporting output & OOXML authoring | `1.8.0` |
| AutoFilter/table extras, comments/hyperlinks, layout & print, chart/pivot authoring, formula parity | `1.9.0` |
| Formula breadth expansion (engineering, statistics, financial, text/web, modern data functions) | `1.10.0` |
| Chart authoring depth (area/doughnut, grouping, legend, data labels, axis titles) | `1.11.0` |
| Pivot export completeness, robustness caps/fuzzing, CLI & JSON server | `1.12.0` |
| 3D sheet references and external workbook references | `1.13.0` |
| CLI/server hardening (batch mode, auth, concurrency, timeouts, metrics) | `1.14.0` |
| OOXML modeling depth (externalLinks, imported charts, threaded comments, imported style editing, workbook-name context) | `1.15.0` |
| Conditional-formatting breadth and calculation-mode fidelity | `1.16.0` |
| Semantic and structural fidelity (per-sheet workbook-name rewrites, hidden-column SUBTOTAL/AGGREGATE, union references) | `1.17.0` |
| Protection and table sort-state fidelity (per-cell locked/hidden styles, permission enforcement, worksheet/table sortState) | `1.18.0` |
| Style and theme fidelity (theme/indexed color resolution, tint math, theme palette persistence) | `1.19.0` |
| CSE array footprint incremental/cold parity fixes (fuzz-found) | `1.19.1` |
| Authoring extras (radar/heatmap charts, series colors, axis bounds, sheet tab colors, visible-only find) | `1.20.0` |
| Imported style cache (per-lookup styles.xml parse fix) | `1.20.1` |
| CSV/TSV, ODS, and XLS codecs + XLSM macro preservation | `1.21.0` |
| ODS feature fidelity, formula spans/external/structured refs, multi-section number formats | `1.22.0` |
| ODS icon-set/time-period conditional formats and cell-protection metadata | `1.23.0` |
| ODS workbook-structure protection via `gce:` extension namespace | `1.24.0` |
| Indexed range-precedent lookups (recalc scaling fix) | `1.24.1` |
| Bulk rectangle style authoring (`SetCellStyleSpecRect`) | `1.25.0` |
| Column/row default styles (`SetColumnStyle`/`SetRowStyle`, xlsx/ODS/XLS/CalcBin round-trip) | `1.26.0` |
| Sparse delta undo for style, clear-format, and clear-content edits | `1.26.1` |
| 16×16 tile storage compaction (large-workbook memory) | `1.27.0` |
| Shared snapshot formula maps + CELL-gated style dirtying (fast style edits on large formula sheets) | `1.27.1` |
| Sparse delta undo for `PasteSpecial` (redo re-applies paste) | `1.27.2` |
| First-class column formulas (`ColumnFormula` model, `xl/asheet-column-formulas.json`) + parser-level `CELL!`/`COL!` syntax | `1.27.3` |
| Date/time text coercion in arithmetic + compact month+year `DATEVALUE` parsing (corpus fixes) | `1.27.4` |
| Blank-cell lookup semantics + blank COUNTIF/SUMIF criteria coercion (corpus fixes) | `1.27.5` |
| Table calculated-column row shifting, table style fallback, numeric external-link caching, ROW/COLUMN arrays, MATCH/LOOKUP error skipping, INDEX omitted args, unary plus, date-part/date text parsing (corpus fixes) | `1.27.6` |
| Geometry-only reference ranges for ROW/COLUMN/ROWS/COLUMNS (no false circular references from `COLUMNS($G6:G6)`) (corpus fixes) | `1.27.7` |
| Blank formula results as 0, MATCH 2-D arrays and approximate mixed types, aggregate reference semantics, partial array broadcasting, implicit number-to-text, TEXT numeric-text coercion, multi-group integer formats, unary plus identity, XLOOKUP omitted if_not_found (corpus fixes) | `1.27.8` |
| Criteria functions over closed-workbook external ranges return #VALUE!, external structured references return #REF!, lenient external-cache row merging (corpus fixes) | `1.27.9` |
| 1,000-workbook corpus fixes: 15-digit numeric comparisons, date-text coercion, OFFSET omitted/array arguments and SUBTOTAL area grids, TEXT `e` year and invalid `n` tokens, HYPERLINK text results, ROW/COLUMN 1-D shapes, whole-column criteria perf, array-member save markers, lazy cycles, imported tables | `1.27.10` |
| LOOKUP over computed array vectors and SUMIF over OFFSET area grids (corpus fixes) | `1.27.11` |
| CSE array formulas whose body is a plain reference (`{=Sheet1!A1:C3}`) and `#NAME?` for unknown functions (corpus fixes) | `1.27.12` |
| External table references and broken external sheet references as `#REF!` values inside formulas; ROW/COLUMN geometry over closed-workbook external ranges (corpus fixes) | `1.27.13` |
| DATE month/day limits; legacy implicit intersection for plain .xlsx formulas; SUBTOTAL skips AutoFilter-hidden rows; empty AutoFilter `extLst` modeled; fixed clock in date-text parsing (corpus fixes) | `1.27.14` |

If a release must break the public API, it becomes `2.0.0` (with the module-path
change described above) rather than being hidden inside a MINOR bump.

## Release checklist

1. `go vet ./...`
2. `go test ./...`
3. `go test -race ./...`
4. Update `VERSION` and move the changelog's `Unreleased` entries into a dated
   version section.
5. Commit the release state.
6. Create the annotated tag: `git tag -a vX.Y.Z -m "vX.Y.Z"`.
7. Push the commit and tag: `git push origin main --tags`.
8. Optionally verify consumption:
   `go get github.com/The-A-Suite/go-calc-engine@vX.Y.Z`.
