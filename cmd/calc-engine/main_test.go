package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
	"github.com/The-A-Suite/go-calc-engine/xlsx"
)

func rawJSON(s string) json.RawMessage { return json.RawMessage(s) }

func TestEvaluateFormulaAndCells(t *testing.T) {
	resp, err := Evaluate(EvalRequest{
		Formula: `=SUM(A1:A2)`,
		Cells: map[string]json.RawMessage{
			"A1": rawJSON(`2`),
			"A2": rawJSON(`3`),
			"B1": rawJSON(`"hello"`),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.ResultCell != "C1" {
		t.Fatalf("result cell = %q, want C1", resp.ResultCell)
	}
	got := resp.Results["C1"]
	if got.Kind != "number" || got.Number != 5 || got.Display != "5" {
		t.Fatalf("result = %+v", got)
	}

	strResp, err := Evaluate(EvalRequest{Formula: `=B1&"!"`, Cells: map[string]json.RawMessage{"B1": rawJSON(`"hello"`)}})
	if err != nil {
		t.Fatal(err)
	}
	if r := strResp.Results[strResp.ResultCell]; r.Kind != "string" || r.Text != "hello!" {
		t.Fatalf("string result = %+v", r)
	}

	boolResp, err := Evaluate(EvalRequest{Formula: `=A1>A2`, Cells: map[string]json.RawMessage{"A1": rawJSON(`2`), "A2": rawJSON(`1`)}})
	if err != nil {
		t.Fatal(err)
	}
	if r := boolResp.Results[boolResp.ResultCell]; r.Kind != "bool" || !r.Bool {
		t.Fatalf("bool result = %+v", r)
	}

	errResp, err := Evaluate(EvalRequest{Formula: `=1/0`})
	if err != nil {
		t.Fatal(err)
	}
	if r := errResp.Results[errResp.ResultCell]; r.Kind != "error" || r.Error != "#DIV/0!" {
		t.Fatalf("error result = %+v", r)
	}

	nullResp, err := Evaluate(EvalRequest{
		Formula:    `=ISBLANK(A1)`,
		ResultCell: "Z1",
		Cells:      map[string]json.RawMessage{"A1": rawJSON(`null`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if nullResp.ResultCell != "Z1" || !nullResp.Results["Z1"].Bool {
		t.Fatalf("null/result-cell response = %+v", nullResp)
	}
}

func TestEvaluateFormulasMapAndSpill(t *testing.T) {
	spill, err := Evaluate(EvalRequest{Formula: `=SEQUENCE(2)`})
	if err != nil {
		t.Fatal(err)
	}
	if spill.ResultCell != "A1" {
		t.Fatalf("spill result cell = %q", spill.ResultCell)
	}
	if len(spill.Results) != 2 || spill.Results["A1"].Number != 1 || spill.Results["A2"].Number != 2 {
		t.Fatalf("spill results = %+v", spill.Results)
	}

	mapped, err := Evaluate(EvalRequest{
		Cells: map[string]json.RawMessage{"C1": rawJSON(`3`), "C2": rawJSON(`4`)},
		Formulas: map[string]string{
			"B1": `=SUM(C1:C2)`,
			"B2": `=B1*2`,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if mapped.Results["B1"].Number != 7 || mapped.Results["B2"].Number != 14 {
		t.Fatalf("mapped results = %+v", mapped.Results)
	}

	filtered, err := Evaluate(EvalRequest{
		Cells:    map[string]json.RawMessage{"A1": rawJSON(`10`)},
		Formulas: map[string]string{"B1": `=A1*2`},
		Results:  []string{"A1", "B1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if filtered.Results["A1"].Number != 10 || filtered.Results["B1"].Number != 20 || len(filtered.Results) != 2 {
		t.Fatalf("filtered results = %+v", filtered.Results)
	}
}

func TestEvaluateValidation(t *testing.T) {
	cases := []EvalRequest{
		{Formula: `=1+1`, Cells: map[string]json.RawMessage{"A1": rawJSON(`1`)}, ResultCell: "A1"},
		{Formula: `=1+1`, Results: []string{"not-a-ref"}},
		{Formula: `=BAD(`},
		{Cells: map[string]json.RawMessage{"A1": rawJSON(`{"x":1}`)}},
		{Cells: map[string]json.RawMessage{"A1": rawJSON(`1`), "a1": rawJSON(`2`)}},
		{Formulas: map[string]string{"A1": `=1`, "a1": `=2`}},
	}
	for i, req := range cases {
		if _, err := Evaluate(req); err == nil {
			t.Errorf("case %d accepted invalid request %+v", i, req)
		}
	}
}

func TestHTTPHandler(t *testing.T) {
	srv := httptest.NewServer(newHandler())
	defer srv.Close()

	res, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	var health map[string]string
	if err := json.NewDecoder(res.Body).Decode(&health); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK || health["status"] != "ok" || health["version"] != version {
		t.Fatalf("health = %d %+v", res.StatusCode, health)
	}

	res, err = http.Post(srv.URL+"/v1/evaluate", "application/json", strings.NewReader(`{"formula":"=SUM(A1:A2)","cells":{"A1":2,"A2":3}}`))
	if err != nil {
		t.Fatal(err)
	}
	var ev EvalResponse
	if err := json.NewDecoder(res.Body).Decode(&ev); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK || ev.Results[ev.ResultCell].Number != 5 {
		t.Fatalf("evaluate = %d %+v", res.StatusCode, ev)
	}

	res, err = http.Get(srv.URL + "/v1/evaluate")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET evaluate status = %d", res.StatusCode)
	}

	res, err = http.Post(srv.URL+"/v1/evaluate", "application/json", strings.NewReader(`{`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid JSON status = %d", res.StatusCode)
	}

	wb := engine.New()
	wb.SetValue(cell.MakeCoord(0, 0, 0), cell.NewNumber(2))
	if err := wb.SetFormula(cell.MakeCoord(0, 0, 1), `=A1*3`); err != nil {
		t.Fatal(err)
	}
	in, err := xlsx.Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(RecalcRequest{XLSXBase64: base64.StdEncoding.EncodeToString(in), WriteResult: true})
	res, err = http.Post(srv.URL+"/v1/recalc", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var rr RecalcResponse
	if err := json.NewDecoder(res.Body).Decode(&rr); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK || rr.XLSXBase64 == "" {
		t.Fatalf("recalc = %d %+v", res.StatusCode, rr)
	}
	found := false
	for _, u := range rr.Patch.Cells {
		if u.Ref == "B1" && u.New.Kind == "number" && u.New.Number == 6 {
			found = true
		}
	}
	if !found {
		t.Fatalf("recalc patch missing B1=6: %+v", rr.Patch)
	}
	outData, err := base64.StdEncoding.DecodeString(rr.XLSXBase64)
	if err != nil {
		t.Fatal(err)
	}
	outWB, err := xlsx.Read(bytes.NewReader(outData), int64(len(outData)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := outWB.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := outWB.Get(cell.MakeCoord(0, 0, 1)); v.Type != cell.TypeNumber || v.Num != 6 {
		t.Fatalf("recalculated output B1 = %+v", v)
	}

	res, err = http.Post(srv.URL+"/v1/recalc", "application/json", strings.NewReader(`{"xlsx_base64":"!!!"}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad recalc status = %d", res.StatusCode)
	}
}

func TestRunCLI(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{"eval", `=SUM(1,2,3)`}, strings.NewReader(""), &out, &errOut)
	if code != 0 {
		t.Fatalf("eval code=%d stderr=%s", code, errOut.String())
	}
	var resp EvalResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Results[resp.ResultCell].Number != 6 {
		t.Fatalf("eval output = %s", out.String())
	}

	out.Reset()
	errOut.Reset()
	code = run([]string{"eval", "--cells", `{"A1":4}`, "--formulas", `{"B1":"=A1*2"}`}, strings.NewReader(""), &out, &errOut)
	if code != 0 {
		t.Fatalf("eval formulas code=%d stderr=%s", code, errOut.String())
	}
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Results["B1"].Number != 8 {
		t.Fatalf("eval formulas output = %s", out.String())
	}

	out.Reset()
	errOut.Reset()
	code = run([]string{"version"}, strings.NewReader(""), &out, &errOut)
	if code != 0 || !strings.Contains(out.String(), version) {
		t.Fatalf("version code=%d output=%q", code, out.String())
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.xlsx")
	outPath := filepath.Join(dir, "out.xlsx")
	wb := engine.New()
	wb.SetValue(cell.MakeCoord(0, 0, 0), cell.NewNumber(5))
	if err := wb.SetFormula(cell.MakeCoord(0, 0, 1), `=A1*2`); err != nil {
		t.Fatal(err)
	}
	data, err := xlsx.Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	code = run([]string{"recalc", "-o", outPath, inPath}, strings.NewReader(""), &out, &errOut)
	if code != 0 {
		t.Fatalf("recalc code=%d stderr=%s", code, errOut.String())
	}
	var recalc RecalcResponse
	if err := json.Unmarshal(out.Bytes(), &recalc); err != nil {
		t.Fatal(err)
	}
	if recalc.Output != outPath {
		t.Fatalf("recalc output = %+v", recalc)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output file missing: %v", err)
	}
	reloaded, err := xlsx.Open(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reloaded.Calculate(); err != nil {
		t.Fatal(err)
	}
	if v := reloaded.Get(cell.MakeCoord(0, 0, 1)); v.Type != cell.TypeNumber || v.Num != 10 {
		t.Fatalf("reloaded B1 = %+v", v)
	}
}

func TestEvaluateContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := EvaluateContext(ctx, EvalRequest{Formula: "=1+1"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("EvaluateContext canceled err = %v, want context.Canceled", err)
	}
	expired, cancelExpired := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelExpired()
	if _, err := EvaluateContext(expired, EvalRequest{Formula: "=1+1"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("EvaluateContext expired err = %v, want context.DeadlineExceeded", err)
	}
}

func postWithAuth(t *testing.T, url, token, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestHTTPServerHardening(t *testing.T) {
	srv := newServer(serverOptions{AuthToken: "secret", MaxConcurrent: 1, Timeout: 5 * time.Second})
	ts := httptest.NewServer(srv)
	defer ts.Close()

	res, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("healthz status = %d", res.StatusCode)
	}

	res = postWithAuth(t, ts.URL+"/v1/evaluate", "", `{"formula":"=1+1"}`)
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized || res.Header.Get("WWW-Authenticate") == "" {
		t.Fatalf("unauthorized status = %d, header = %q", res.StatusCode, res.Header.Get("WWW-Authenticate"))
	}
	res = postWithAuth(t, ts.URL+"/v1/evaluate", "wrong", `{"formula":"=1+1"}`)
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong-token status = %d", res.StatusCode)
	}
	res = postWithAuth(t, ts.URL+"/v1/evaluate", "secret", `{"formula":"=1+1"}`)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("authorized status = %d", res.StatusCode)
	}
	res = postWithAuth(t, ts.URL+"/v1/recalc", "", `{}`)
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("recalc unauthorized status = %d", res.StatusCode)
	}

	// Fill the single concurrency slot; the next request must be rejected.
	srv.sem <- struct{}{}
	res = postWithAuth(t, ts.URL+"/v1/evaluate", "secret", `{"formula":"=1+1"}`)
	res.Body.Close()
	if res.StatusCode != http.StatusTooManyRequests || res.Header.Get("Retry-After") == "" {
		t.Fatalf("overloaded status = %d, Retry-After = %q", res.StatusCode, res.Header.Get("Retry-After"))
	}
	<-srv.sem
	res = postWithAuth(t, ts.URL+"/v1/evaluate", "secret", `{"formula":"=1+1"}`)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("post-release status = %d", res.StatusCode)
	}

	res, err = http.Get(ts.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	var m metricsResponse
	if err := json.NewDecoder(res.Body).Decode(&m); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK || m.Version != version || m.EvalRequests < 2 ||
		m.ConcurrencyRejections < 1 || m.RequestsTotal < 4 {
		t.Fatalf("metrics = %d %+v", res.StatusCode, m)
	}
	res, err = http.Post(ts.URL+"/metrics", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST metrics status = %d", res.StatusCode)
	}
}

func TestHTTPRequestTimeout(t *testing.T) {
	srv := newServer(serverOptions{MaxConcurrent: 0, Timeout: time.Nanosecond})
	ts := httptest.NewServer(srv)
	defer ts.Close()
	res := postWithAuth(t, ts.URL+"/v1/evaluate", "", `{"formula":"=1+1"}`)
	res.Body.Close()
	if res.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("timeout status = %d, want %d", res.StatusCode, http.StatusGatewayTimeout)
	}
}

func TestBatchCLI(t *testing.T) {
	wb := engine.New()
	wb.SetValue(cell.MakeCoord(0, 0, 0), cell.NewNumber(5))
	if err := wb.SetFormula(cell.MakeCoord(0, 0, 1), `=A1*2`); err != nil {
		t.Fatal(err)
	}
	data, err := xlsx.Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.StdEncoding.EncodeToString(data)
	input := `{"id":"a","eval":{"formula":"=SUM(A1:A2)","cells":{"A1":2,"A2":3}}}` + "\n" +
		`{"id":"b","recalc":{"xlsx_base64":"` + b64 + `","write_result":true}}` + "\n" +
		`{"id":"c"}` + "\n"
	var out, errOut bytes.Buffer
	code := run([]string{"batch"}, strings.NewReader(input), &out, &errOut)
	if code != 0 {
		t.Fatalf("batch code = %d, stderr = %s", code, errOut.String())
	}
	dec := json.NewDecoder(&out)
	var responses []BatchResponse
	for dec.More() {
		var resp BatchResponse
		if err := dec.Decode(&resp); err != nil {
			t.Fatal(err)
		}
		responses = append(responses, resp)
	}
	if len(responses) != 3 {
		t.Fatalf("batch responses = %+v", responses)
	}
	if responses[0].ID != "a" || !responses[0].OK || responses[0].Eval == nil ||
		responses[0].Eval.Results[responses[0].Eval.ResultCell].Number != 5 {
		t.Fatalf("eval batch response = %+v", responses[0])
	}
	if responses[1].ID != "b" || !responses[1].OK || responses[1].Recalc == nil ||
		responses[1].Recalc.XLSXBase64 == "" {
		t.Fatalf("recalc batch response = %+v", responses[1])
	}
	found := false
	for _, u := range responses[1].Recalc.Patch.Cells {
		if u.Ref == "B1" && u.New.Kind == "number" && u.New.Number == 10 {
			found = true
		}
	}
	if !found {
		t.Fatalf("recalc batch patch missing B1=10: %+v", responses[1].Recalc.Patch)
	}
	if responses[2].ID != "c" || responses[2].OK || !strings.Contains(responses[2].Error, "exactly one") {
		t.Fatalf("invalid batch response = %+v", responses[2])
	}

	out.Reset()
	errOut.Reset()
	code = run([]string{"batch"}, strings.NewReader("{bad"), &out, &errOut)
	if code != 1 {
		t.Fatalf("malformed batch code = %d", code)
	}
	var bad BatchResponse
	if err := json.Unmarshal(out.Bytes(), &bad); err != nil {
		t.Fatal(err)
	}
	if bad.OK || !strings.Contains(bad.Error, "invalid JSON") {
		t.Fatalf("malformed batch response = %+v", bad)
	}
}
