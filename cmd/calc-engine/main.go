// Command calc-engine is a small zero-dependency CLI and JSON HTTP server for
// evaluating formulas and recalculating .xlsx workbooks with calc-go-engine.
package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
	"github.com/The-A-Suite/go-calc-engine/xlsx"
)

const version = "1.27.13"

const (
	maxEvalBodyBytes   = 1 << 20
	maxRecalcBodyBytes = 64 << 20
	maxEvalCells       = 100_000
	maxEvalFormulas    = 10_000
	maxEvalResults     = 100_000
)

// EvalRequest is the JSON request accepted by the server /v1/evaluate endpoint
// and used by the CLI eval command. Cells values may be JSON numbers, strings,
// booleans, or null; formulas are canonical en-US formulas without the leading
// "=" optional. Formula addresses cells using single-sheet A1 references.
type EvalRequest struct {
	Formula    string                     `json:"formula,omitempty"`
	ResultCell string                     `json:"result_cell,omitempty"`
	Cells      map[string]json.RawMessage `json:"cells,omitempty"`
	Formulas   map[string]string          `json:"formulas,omitempty"`
	Results    []string                   `json:"results,omitempty"`
	Date1904   bool                       `json:"date1904,omitempty"`
}

// CellResult is the JSON projection of one evaluated cell.
type CellResult struct {
	Kind    string  `json:"kind"`
	Number  float64 `json:"number,omitempty"`
	Bool    bool    `json:"bool,omitempty"`
	Text    string  `json:"text,omitempty"`
	Error   string  `json:"error,omitempty"`
	Display string  `json:"display,omitempty"`
	Formula string  `json:"formula,omitempty"`
}

// EvalResponse is returned by the evaluate endpoint and CLI eval command.
type EvalResponse struct {
	Results    map[string]CellResult `json:"results"`
	ResultCell string                `json:"result_cell,omitempty"`
}

// RecalcRequest is the JSON request for /v1/recalc.
type RecalcRequest struct {
	XLSXBase64  string `json:"xlsx_base64"`
	WriteResult bool   `json:"write_result,omitempty"`
}

// RecalcResponse is returned by /v1/recalc and the CLI recalc command.
type RecalcResponse struct {
	Patch      engine.PatchUpdate `json:"patch"`
	Output     string             `json:"output,omitempty"`
	XLSXBase64 string             `json:"xlsx_base64,omitempty"`
}

// BatchRequest is one JSON object accepted by the CLI batch command. Exactly
// one of Eval or Recalc must be set; ID is echoed in the response.
type BatchRequest struct {
	ID     string         `json:"id,omitempty"`
	Eval   *EvalRequest   `json:"eval,omitempty"`
	Recalc *RecalcRequest `json:"recalc,omitempty"`
}

// BatchResponse is one JSON object emitted by the CLI batch command.
type BatchResponse struct {
	ID     string          `json:"id,omitempty"`
	OK     bool            `json:"ok"`
	Eval   *EvalResponse   `json:"eval,omitempty"`
	Recalc *RecalcResponse `json:"recalc,omitempty"`
	Error  string          `json:"error,omitempty"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	switch args[0] {
	case "eval":
		return runEval(args[1:], stdout, stderr)
	case "recalc":
		return runRecalc(args[1:], stdout, stderr)
	case "batch":
		return runBatch(stdin, stdout, stderr)
	case "serve":
		return runServe(args[1:], stderr)
	case "version":
		fmt.Fprintf(stdout, "calc-engine %s\n", version)
		return 0
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "calc-engine: unknown command %q\n", args[0])
		usage(stderr)
		return 2
	}
}

func usage(w io.Writer) {
	fmt.Fprint(w, `calc-engine - headless formula evaluation and xlsx recalculation

Usage:
  calc-engine eval [flags] [formula]
  calc-engine recalc [flags] <input.xlsx>
  calc-engine batch
  calc-engine serve [flags]
  calc-engine version

eval flags:
  --cells JSON         JSON object of input cells, e.g. {"A1":2,"B1":"x"}
  --formulas JSON      JSON object of coord -> formula
  --result-cell REF    result cell for a single --formula/positional formula
  --results LIST       comma-separated cell refs to return
  --date1904           use the 1904 date system

recalc flags:
  -o FILE              write recalculated workbook to FILE (optional)

batch:
  Reads a stream of JSON objects from stdin (one per line or pretty-printed):
    {"id":"1","eval":{"formula":"=1+2"}}
    {"id":"2","recalc":{"xlsx_base64":"...","write_result":true}}
  and writes one {"id":...,"ok":true|false,...} JSON object per request.

serve flags:
  --addr HOST:PORT       listen address (default 127.0.0.1:8787)
  --auth-token TOKEN     require Authorization: Bearer TOKEN on /v1 endpoints
  --max-concurrent N     max concurrent eval/recalc requests (0 = unlimited, default 4)
  --timeout DURATION     per-request timeout (0 disables, default 60s)
`)
}

func runEval(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("eval", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cellsJSON := fs.String("cells", "", "JSON object of input cells")
	formulasJSON := fs.String("formulas", "", "JSON object of coord to formula")
	resultCell := fs.String("result-cell", "", "result cell for a formula")
	resultsCSV := fs.String("results", "", "comma-separated cell refs to return")
	date1904 := fs.Bool("date1904", false, "use the 1904 date system")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	req := EvalRequest{ResultCell: *resultCell, Date1904: *date1904}
	if p := fs.Args(); len(p) > 1 {
		fmt.Fprintln(stderr, "calc-engine eval: at most one positional formula is allowed")
		return 2
	} else if len(p) == 1 {
		req.Formula = p[0]
	}
	if *cellsJSON != "" {
		if err := json.Unmarshal([]byte(*cellsJSON), &req.Cells); err != nil {
			fmt.Fprintf(stderr, "calc-engine eval: invalid --cells JSON: %v\n", err)
			return 2
		}
	}
	if *formulasJSON != "" {
		if err := json.Unmarshal([]byte(*formulasJSON), &req.Formulas); err != nil {
			fmt.Fprintf(stderr, "calc-engine eval: invalid --formulas JSON: %v\n", err)
			return 2
		}
	}
	if *resultsCSV != "" {
		for part := range strings.SplitSeq(*resultsCSV, ",") {
			if ref := strings.TrimSpace(part); ref != "" {
				req.Results = append(req.Results, ref)
			}
		}
	}
	resp, err := Evaluate(req)
	if err != nil {
		fmt.Fprintf(stderr, "calc-engine eval: %v\n", err)
		return 1
	}
	if err := writeIndentedJSON(stdout, resp); err != nil {
		fmt.Fprintf(stderr, "calc-engine eval: %v\n", err)
		return 1
	}
	return 0
}

func runRecalc(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("recalc", flag.ContinueOnError)
	fs.SetOutput(stderr)
	output := fs.String("o", "", "output .xlsx path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: calc-engine recalc [-o output.xlsx] <input.xlsx>")
		return 2
	}
	wb, err := xlsx.Open(fs.Arg(0))
	if err != nil {
		fmt.Fprintf(stderr, "calc-engine recalc: %v\n", err)
		return 1
	}
	patch, err := wb.Calculate()
	if err != nil {
		fmt.Fprintf(stderr, "calc-engine recalc: %v\n", err)
		return 1
	}
	resp := RecalcResponse{Patch: wb.EncodePatch(patch), Output: *output}
	if *output != "" {
		data, err := xlsx.Marshal(wb)
		if err != nil {
			fmt.Fprintf(stderr, "calc-engine recalc: %v\n", err)
			return 1
		}
		if err := os.WriteFile(*output, data, 0o644); err != nil {
			fmt.Fprintf(stderr, "calc-engine recalc: %v\n", err)
			return 1
		}
	}
	if err := writeIndentedJSON(stdout, resp); err != nil {
		fmt.Fprintf(stderr, "calc-engine recalc: %v\n", err)
		return 1
	}
	return 0
}

func runBatch(stdin io.Reader, stdout, stderr io.Writer) int {
	dec := json.NewDecoder(stdin)
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	ctx := context.Background()
	for {
		var req BatchRequest
		if err := dec.Decode(&req); err != nil {
			if errors.Is(err, io.EOF) {
				return 0
			}
			_ = enc.Encode(BatchResponse{Error: "invalid JSON: " + err.Error()})
			fmt.Fprintf(stderr, "calc-engine batch: %v\n", err)
			return 1
		}
		resp := executeBatch(ctx, req)
		if err := enc.Encode(resp); err != nil {
			fmt.Fprintf(stderr, "calc-engine batch: %v\n", err)
			return 1
		}
	}
}

func executeBatch(ctx context.Context, req BatchRequest) BatchResponse {
	out := BatchResponse{ID: req.ID}
	if (req.Eval == nil) == (req.Recalc == nil) {
		out.Error = "exactly one of eval or recalc is required"
		return out
	}
	if req.Eval != nil {
		resp, err := EvaluateContext(ctx, *req.Eval)
		if err != nil {
			out.Error = err.Error()
			return out
		}
		out.OK = true
		out.Eval = &resp
		return out
	}
	resp, err := recalcBase64(ctx, *req.Recalc)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	out.OK = true
	out.Recalc = &resp
	return out
}

func runServe(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	addr := fs.String("addr", "127.0.0.1:8787", "listen address")
	authToken := fs.String("auth-token", "", "require Authorization: Bearer TOKEN on /v1 endpoints")
	maxConcurrent := fs.Int("max-concurrent", 4, "maximum concurrent eval/recalc requests (0 = unlimited)")
	timeout := fs.Duration("timeout", 60*time.Second, "per-request timeout (0 disables)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	opts := defaultServerOptions()
	opts.AuthToken = *authToken
	opts.MaxConcurrent = *maxConcurrent
	opts.Timeout = *timeout
	srv := &http.Server{
		Addr:              *addr,
		Handler:           newHandlerWithOptions(opts),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      120 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()
	fmt.Fprintf(stderr, "calc-engine %s listening on %s\n", version, *addr)
	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintf(stderr, "calc-engine serve: %v\n", err)
			return 1
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}
	return 0
}

// Evaluate runs a formula evaluation request in a fresh single-sheet workbook.
func Evaluate(req EvalRequest) (EvalResponse, error) {
	return EvaluateContext(context.Background(), req)
}

// EvaluateContext is Evaluate with cooperative cancellation: a canceled or
// expired ctx aborts calculation and returns the context error.
func EvaluateContext(ctx context.Context, req EvalRequest) (EvalResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return EvalResponse{}, err
	}
	if len(req.Cells) > maxEvalCells {
		return EvalResponse{}, fmt.Errorf("too many input cells: %d > %d", len(req.Cells), maxEvalCells)
	}
	if len(req.Formulas) > maxEvalFormulas {
		return EvalResponse{}, fmt.Errorf("too many input formulas: %d > %d", len(req.Formulas), maxEvalFormulas)
	}
	if len(req.Results) > maxEvalResults {
		return EvalResponse{}, fmt.Errorf("too many result cells: %d > %d", len(req.Results), maxEvalResults)
	}
	wb := engine.New()
	if req.Date1904 {
		wb.SetDate1904(true)
	}
	used := make(map[cell.Coord]bool)

	cellRefs := make([]string, 0, len(req.Cells))
	for ref := range req.Cells {
		cellRefs = append(cellRefs, ref)
	}
	sort.Strings(cellRefs)
	for _, ref := range cellRefs {
		coord, _, err := parseRef(ref)
		if err != nil {
			return EvalResponse{}, err
		}
		if used[coord] {
			return EvalResponse{}, fmt.Errorf("duplicate cell reference %q", ref)
		}
		v, err := decodeCellValue(wb, req.Cells[ref])
		if err != nil {
			return EvalResponse{}, fmt.Errorf("cell %s: %w", ref, err)
		}
		if err := wb.SetValue(coord, v); err != nil {
			return EvalResponse{}, fmt.Errorf("cell %s: %w", ref, err)
		}
		used[coord] = true
	}

	formulaRefs := make([]string, 0, len(req.Formulas))
	for ref := range req.Formulas {
		formulaRefs = append(formulaRefs, ref)
	}
	sort.Strings(formulaRefs)
	formulaCoords := make([]cell.Coord, 0, len(formulaRefs))
	for _, ref := range formulaRefs {
		coord, _, err := parseRef(ref)
		if err != nil {
			return EvalResponse{}, err
		}
		if used[coord] {
			return EvalResponse{}, fmt.Errorf("duplicate cell reference %q", ref)
		}
		if err := wb.SetFormula(coord, req.Formulas[ref]); err != nil {
			return EvalResponse{}, fmt.Errorf("formula %s: %w", ref, err)
		}
		used[coord] = true
		formulaCoords = append(formulaCoords, coord)
	}

	var resultCoord cell.Coord
	hasSingleFormula := strings.TrimSpace(req.Formula) != ""
	if hasSingleFormula {
		if req.ResultCell != "" {
			coord, _, err := parseRef(req.ResultCell)
			if err != nil {
				return EvalResponse{}, err
			}
			if used[coord] {
				return EvalResponse{}, fmt.Errorf("result_cell %s is already defined", req.ResultCell)
			}
			resultCoord = coord
		} else {
			var err error
			resultCoord, err = freeCell(used)
			if err != nil {
				return EvalResponse{}, err
			}
		}
		if err := wb.SetFormula(resultCoord, req.Formula); err != nil {
			return EvalResponse{}, fmt.Errorf("formula: %w", err)
		}
		used[resultCoord] = true
	}

	if _, err := wb.CalculateContext(ctx); err != nil {
		return EvalResponse{}, err
	}
	snap := wb.PublishSnapshot()

	var coords []cell.Coord
	switch {
	case len(req.Results) > 0:
		seen := make(map[cell.Coord]bool)
		for _, ref := range req.Results {
			coord, _, err := parseRef(ref)
			if err != nil {
				return EvalResponse{}, err
			}
			if !seen[coord] {
				seen[coord] = true
				coords = append(coords, coord)
			}
		}
	case hasSingleFormula:
		coords = append(coords, resultCoord)
		if rect, ok := snap.Spills[resultCoord]; ok {
			for r := rect.R1; r <= rect.R2; r++ {
				for c := rect.C1; c <= rect.C2; c++ {
					coord := cell.MakeCoord(rect.Sheet, r, c)
					if coord != resultCoord {
						coords = append(coords, coord)
					}
					if len(coords) > maxEvalResults {
						return EvalResponse{}, fmt.Errorf("too many result cells: spill exceeds %d", maxEvalResults)
					}
				}
			}
		}
	case len(formulaCoords) > 0:
		coords = append(coords, formulaCoords...)
	default:
		for _, ref := range cellRefs {
			coord, _, _ := parseRef(ref)
			coords = append(coords, coord)
		}
	}

	resp := EvalResponse{Results: make(map[string]CellResult, len(coords))}
	if hasSingleFormula {
		resp.ResultCell = coordRef(resultCoord)
	}
	for _, coord := range coords {
		resp.Results[coordRef(coord)] = cellResultFor(snap, coord)
	}
	return resp, nil
}

func cellResultFor(snap *engine.Snapshot, coord cell.Coord) CellResult {
	v := snap.CellAt(coord)
	out := CellResult{Kind: v.Type.String()}
	switch v.Type {
	case cell.TypeNumber:
		out.Number = v.Num
	case cell.TypeBool:
		out.Bool = v.Bool
	case cell.TypeString:
		if snap.In != nil {
			out.Text = snap.In.Get(v.Handle)
		}
	case cell.TypeError:
		out.Error = v.Err.Literal()
	}
	if formula, ok := snap.FormulaText(coord); ok {
		out.Formula = formula
	}
	if display, err := snap.Display(coord); err == nil {
		out.Display = display.Text
	}
	return out
}

func decodeCellValue(wb *engine.Workbook, raw json.RawMessage) (cell.CellValue, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var input any
	if err := dec.Decode(&input); err != nil {
		return cell.CellValue{}, err
	}
	switch v := input.(type) {
	case nil:
		return cell.NewEmpty(), nil
	case bool:
		return cell.NewBool(v), nil
	case string:
		return cell.NewString(wb.Intern(v)), nil
	case json.Number:
		n, err := v.Float64()
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return cell.CellValue{}, fmt.Errorf("invalid number %q", v)
		}
		return cell.NewNumber(n), nil
	default:
		return cell.CellValue{}, fmt.Errorf("unsupported cell value type %T", input)
	}
}

func parseRef(ref string) (cell.Coord, string, error) {
	ref = strings.ToUpper(strings.TrimSpace(ref))
	if ref == "" || strings.Contains(ref, "!") {
		return 0, "", fmt.Errorf("invalid cell reference %q", ref)
	}
	coord, ok := cell.ParseA1(ref, 0)
	if !ok {
		return 0, "", fmt.Errorf("invalid cell reference %q", ref)
	}
	return coord, coordRef(coord), nil
}

func coordRef(coord cell.Coord) string {
	return cell.ColumnName(coord.Col()) + strconv.FormatUint(uint64(coord.Row())+1, 10)
}

func freeCell(used map[cell.Coord]bool) (cell.Coord, error) {
	for row := range uint32(cell.MaxRows) {
		for col := range uint32(cell.MaxCols) {
			c := cell.MakeCoord(0, row, col)
			if !used[c] {
				return c, nil
			}
		}
	}
	return 0, errors.New("workbook has no free cell for formula result")
}

// serverOptions configures the JSON HTTP server.
type serverOptions struct {
	AuthToken     string
	MaxConcurrent int
	Timeout       time.Duration
}

func defaultServerOptions() serverOptions {
	return serverOptions{MaxConcurrent: 4, Timeout: 60 * time.Second}
}

func newHandler() http.Handler {
	return newHandlerWithOptions(defaultServerOptions())
}

func newHandlerWithOptions(opts serverOptions) http.Handler {
	return newServer(opts)
}

type serverMetrics struct {
	requestsTotal         atomic.Int64
	inFlight              atomic.Int64
	evalRequests          atomic.Int64
	recalcRequests        atomic.Int64
	errorsTotal           atomic.Int64
	concurrencyRejections atomic.Int64
}

type server struct {
	opts    serverOptions
	sem     chan struct{}
	metrics serverMetrics
	start   time.Time
}

func newServer(opts serverOptions) *server {
	if opts.MaxConcurrent < 0 {
		opts.MaxConcurrent = 0
	}
	s := &server{opts: opts, start: time.Now()}
	if opts.MaxConcurrent > 0 {
		s.sem = make(chan struct{}, opts.MaxConcurrent)
	}
	return s
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.metrics.requestsTotal.Add(1)
	switch r.URL.Path {
	case "/healthz":
		s.handleHealth(w, r)
	case "/metrics":
		s.handleMetrics(w, r)
	case "/v1/evaluate", "/v1/recalc":
		if !s.authorized(r) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="calc-engine"`)
			s.writeError(w, http.StatusUnauthorized, errors.New("unauthorized"))
			return
		}
		s.metrics.inFlight.Add(1)
		defer s.metrics.inFlight.Add(-1)
		if !s.acquire() {
			s.metrics.concurrencyRejections.Add(1)
			w.Header().Set("Retry-After", "1")
			s.writeError(w, http.StatusTooManyRequests, errors.New("too many concurrent requests"))
			return
		}
		defer s.release()
		if r.URL.Path == "/v1/evaluate" {
			s.handleEvaluate(w, r)
		} else {
			s.handleRecalc(w, r)
		}
	default:
		http.NotFound(w, r)
	}
}

func (s *server) authorized(r *http.Request) bool {
	if s.opts.AuthToken == "" {
		return true
	}
	auth := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(auth) <= len(prefix) || !strings.EqualFold(auth[:len(prefix)], prefix) {
		return false
	}
	token := auth[len(prefix):]
	return subtle.ConstantTimeCompare([]byte(token), []byte(s.opts.AuthToken)) == 1
}

func (s *server) acquire() bool {
	if s.sem == nil {
		return true
	}
	select {
	case s.sem <- struct{}{}:
		return true
	default:
		return false
	}
}

func (s *server) release() {
	if s.sem != nil {
		<-s.sem
	}
}

func (s *server) requestContext(r *http.Request) (context.Context, context.CancelFunc) {
	if s.opts.Timeout > 0 {
		return context.WithTimeout(r.Context(), s.opts.Timeout)
	}
	return context.WithCancel(r.Context())
}

func contextHTTPStatus(err error) int {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout
	case errors.Is(err, context.Canceled):
		return http.StatusRequestTimeout
	default:
		return http.StatusInternalServerError
	}
}

func (s *server) writeError(w http.ResponseWriter, status int, err error) {
	s.metrics.errorsTotal.Add(1)
	writeError(w, status, err)
}

func (s *server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		s.writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": version})
}

type metricsResponse struct {
	Version               string `json:"version"`
	UptimeSeconds         int64  `json:"uptime_seconds"`
	RequestsTotal         int64  `json:"requests_total"`
	InFlight              int64  `json:"in_flight"`
	EvalRequests          int64  `json:"eval_requests"`
	RecalcRequests        int64  `json:"recalc_requests"`
	ErrorsTotal           int64  `json:"errors_total"`
	ConcurrencyRejections int64  `json:"concurrency_rejections"`
}

func (s *server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		s.writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	writeJSON(w, http.StatusOK, metricsResponse{
		Version:               version,
		UptimeSeconds:         int64(time.Since(s.start).Seconds()),
		RequestsTotal:         s.metrics.requestsTotal.Load(),
		InFlight:              s.metrics.inFlight.Load(),
		EvalRequests:          s.metrics.evalRequests.Load(),
		RecalcRequests:        s.metrics.recalcRequests.Load(),
		ErrorsTotal:           s.metrics.errorsTotal.Load(),
		ConcurrencyRejections: s.metrics.concurrencyRejections.Load(),
	})
}

func (s *server) handleEvaluate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		s.writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	s.metrics.evalRequests.Add(1)
	r.Body = http.MaxBytesReader(w, r.Body, maxEvalBodyBytes)
	var req EvalRequest
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		status := http.StatusBadRequest
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			status = http.StatusRequestEntityTooLarge
		}
		s.writeError(w, status, err)
		return
	}
	ctx, cancel := s.requestContext(r)
	defer cancel()
	resp, err := EvaluateContext(ctx, req)
	if err != nil {
		status := http.StatusBadRequest
		if ctx.Err() != nil {
			status = contextHTTPStatus(ctx.Err())
		}
		s.writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *server) handleRecalc(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		s.writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	s.metrics.recalcRequests.Add(1)
	r.Body = http.MaxBytesReader(w, r.Body, maxRecalcBodyBytes)
	var req RecalcRequest
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		status := http.StatusBadRequest
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			status = http.StatusRequestEntityTooLarge
		}
		s.writeError(w, status, err)
		return
	}
	ctx, cancel := s.requestContext(r)
	defer cancel()
	resp, err := recalcBase64(ctx, req)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, errBadRequest) {
			status = http.StatusBadRequest
		}
		if ctx.Err() != nil {
			status = contextHTTPStatus(ctx.Err())
		}
		s.writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

var errBadRequest = errors.New("bad request")

func recalcBase64(ctx context.Context, req RecalcRequest) (RecalcResponse, error) {
	if strings.TrimSpace(req.XLSXBase64) == "" {
		return RecalcResponse{}, fmt.Errorf("%w: xlsx_base64 is required", errBadRequest)
	}
	data, err := base64.StdEncoding.DecodeString(req.XLSXBase64)
	if err != nil {
		return RecalcResponse{}, fmt.Errorf("%w: invalid xlsx_base64: %w", errBadRequest, err)
	}
	wb, err := xlsx.Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return RecalcResponse{}, fmt.Errorf("%w: %w", errBadRequest, err)
	}
	patch, err := wb.CalculateContext(ctx)
	if err != nil {
		return RecalcResponse{}, err
	}
	resp := RecalcResponse{Patch: wb.EncodePatch(patch)}
	if req.WriteResult {
		out, err := xlsx.Marshal(wb)
		if err != nil {
			return RecalcResponse{}, err
		}
		resp.XLSXBase64 = base64.StdEncoding.EncodeToString(out)
	}
	return resp, nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func writeIndentedJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
