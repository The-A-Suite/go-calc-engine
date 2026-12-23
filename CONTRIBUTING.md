# Contributing

Thanks for helping improve `calc-go-engine`. This project aims for Excel
calculation parity, zero third-party dependencies, and lossless `.xlsx`
round-tripping. Please keep changes focused, tested, and documented.

## Requirements

- Go **1.27.5** (pinned in [`go.mod`](go.mod))
- No third-party modules (keep `go.mod`/`go.sum` dependency-free)
- Optional for the Excel oracle: WinApps/FreeRDP with desktop Microsoft Excel
  and `tools/oracle`

## Build and test

```bash
gofmt -l .
go vet ./...
go test ./...
go test -race ./...
```

Fuzz targets:

```bash
go test ./formula -fuzz=FuzzFormulaParseEval -fuzztime=30s
go test ./engine -fuzz=FuzzFormulaEngine -fuzztime=5m
go test ./xlsx -fuzz=FuzzStreamWorksheet -fuzztime=30s
go test ./xlsx -fuzz=FuzzOOXMLTextRoundTrip -fuzztime=30s
go test ./xlsx -fuzz=FuzzReadArchive -fuzztime=30s
```

The release gate runs `FuzzFormulaEngine` for one hour; see
[`VERSIONING.md`](VERSIONING.md).

## Adding a built-in function

Every new built-in function must satisfy the contributor checklist:

1. **Registry signature & flags:** Register the canonical upper-case English
   name, `MinArgs`, `MaxArgs`, and exact behavior flags (`Lazy`, `RefArg0`,
   `RefArg1`, `ArrayAware`, `AcceptOmitted`, plus `Fn`/`RefFn`/`LazyFn`) in the
   appropriate `formula/builtins*.go` file. Use `register` for scalar
   functions, `registerRef` when argument 0 must stay a reference,
   `registerRefFn` when the function returns a reference (so dynamic
   dependencies are recorded), `registerLazy` for thunked arguments, and
   `registerAcceptOmitted` for `ISOMITTED`/`REDUCE`/`SCAN`. Mark native array
   consumers with `markArrayAware`. If the function inspects mutable workbook
   metadata, time, or randomness, add it to `volatileBuiltins` in
   `formula/compiler.go` and use `volatileEval` when per-cell memoization is
   required.
2. **Coercion & error precedence:** Verify behavior for `TypeEmpty`,
   `TypeBool`, numeric/non-numeric `TypeString`, `TypeError` propagation,
   `TypeArray` (scalar lifting vs. native array handling), `MultiAreaRef`, and
   3D references against Excel's rules.
3. **Resource & cancellation guardrails:** Enforce `MaxArrayCells` on any
   allocated `ArrayMatrix` (`formula/arrays.go`) and poll `vm.checkCancel()`
   inside long loops (every 4,096 elements or iterative solver step).
4. **Spec & golden test coverage:** Document edge cases with **3–5 concrete
   input/output examples** and add corresponding Excel-verified golden/unit
   test cases.

Also update the function list in [`README.md`](README.md),
[`docs/PROJECT_SPECIFICATIONS.md`](docs/PROJECT_SPECIFICATIONS.md), and
[`docs/PROJECT_DOCUMENTATION.md`](docs/PROJECT_DOCUMENTATION.md) when the
registered count changes.

## Golden fixtures and the Excel oracle

Golden fixtures live in `formula/testdata/*_golden.json` and are **Excel
ground truth**, not hand-tuned expectations. Each fixture has:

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
    { "id": "add-basic", "formula": "=1+2", "kind": "number", "number": 3 }
  ]
}
```

`TestGoldenCorpusSize` enforces at least 500 cases and
`TestEveryBuiltinHasTestCoverage` requires every registered built-in to appear
as a call in a Go test string or golden fixture formula; `TestGoldenFixtures`
evaluates them without Excel. To add a case, prefer writing the formula and
then running the oracle so Excel supplies the expectation:

```bash
./tools/oracle/run.sh
```

`run.sh` calls `go run ./tools/oracle emit`, launches
`tools/oracle/oracle.ps1` in desktop Excel through WinApps/FreeRDP RemoteApp
(using `FREERDP_ASKPASS`), evaluates every fixture case with
`Formula2`/`CalculateFullRebuild`, and runs `go run ./tools/oracle merge` to
write the results back. It requires `RDP_IP`, `RDP_PORT`, `RDP_USER` defaults
(`127.0.0.1`, `3389`, `adib`) and the repo to live under `$HOME` so the
FreeRDP home-drive maps to `\\tsclient\home`.

Do not hand-edit generated metadata fields (`source`, `excelVersion`,
`generated`, `locale`, `dateSystem`); let `merge` stamp them.

## `.xlsx` corpora and Excel reopen checks

- `xlsx/testdata/corpus/`: 12 synthetic workbooks covering values, formulas,
  styles, merges, multi-sheet names, rich text/hyperlinks, dates, errors,
  large grids, Unicode, tables, and validation metadata.
- `xlsx/testdata/corpus_real/`: 21 real-world workbooks from Apache POI
  `test-data/spreadsheet` (Apache-2.0) listed in `SOURCES.json`. When adding a
  file, record its source URL and license there. Only add workbooks that Excel
  itself can open (invalid historical samples are excluded).
- `TestCorpusRoundTrip` and `TestRealWorldCorpusRoundTrip` require at least 10
  files per directory and verify two-pass round-trip idempotence (values,
  formulas, styles, sheet metadata, spills/arrays, preserved parts/content
  types/relationships/raw elements). `TestCorpusLibreOfficeReopen` is opt-in
  with `CALC_XLSX_CORPUS_REOPEN=1`.

To verify desktop Excel opens every exported corpus workbook without repair:

```bash
./tools/oracle/reopen.sh
```

This runs `oracle export` to write round-tripped files to
`.oracle-tmp/exported`, opens each in Excel via `tools/oracle/reopen.ps1`, and
runs `oracle reopen-check`. Every exported workbook must report `ok` with the
expected worksheet/chart counts.

## Code conventions

- Run `gofmt` on all Go changes; keep `go vet ./...` clean.
- Add Godoc comments to every exported identifier and keep package docs current.
- Prefer edits to existing files and avoid new dependencies or abstractions
  that are not required by the change.
- New behavior should ship with focused unit tests (and, for formula parity,
  Excel-verified golden cases) and preserve `-race` cleanliness.
- Preserve `.xlsx` fidelity: unknown ZIP parts, content types, relationships,
  and raw XML should round-trip verbatim; OOXML child element ordering must
  follow the schema.
- Record user-visible changes in [`CHANGELOG.md`](CHANGELOG.md) under
  `Unreleased`; releases follow [`VERSIONING.md`](VERSIONING.md).

## Pull request checklist

- [ ] `gofmt -l .` reports no files
- [ ] `go vet ./...`
- [ ] `go test ./...`
- [ ] `go test -race ./...`
- [ ] New/changed functions have the checklist items above
- [ ] Golden fixtures regenerated via the Excel oracle when formula semantics change
- [ ] `.xlsx` changes verified with `TestCorpusRoundTrip`/`TestRealWorldCorpusRoundTrip`
      and, when available, `./tools/oracle/reopen.sh`
- [ ] Public API Godoc, `README.md`, `docs/PROJECT_DOCUMENTATION.md`, and
      `CHANGELOG.md` updated where needed
