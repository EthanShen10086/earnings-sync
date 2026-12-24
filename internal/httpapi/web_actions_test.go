package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/EthanShen10086/earnings-sync/internal/auth"
	"github.com/EthanShen10086/earnings-sync/internal/config"
	"github.com/EthanShen10086/earnings-sync/internal/job"
	"github.com/EthanShen10086/earnings-sync/internal/observe"
	"github.com/EthanShen10086/earnings-sync/internal/pipeline"
	"github.com/EthanShen10086/earnings-sync/internal/sheet"
)

func webTestAPI(t *testing.T) (API, *sheet.Memory) {
	t.Helper()
	root := filepath.Join("..", "..")
	reg, err := config.Load(filepath.Join(root, "configs", "companies.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := job.Open(filepath.Join(t.TempDir(), "jobs.json"))
	if err != nil {
		t.Fatal(err)
	}
	mem := &sheet.Memory{}
	pipe := &pipeline.Pipeline{Companies: reg, Jobs: store, Sheets: mem, Obs: observe.New()}
	return API{
		Pipe:  pipe,
		Obs:   observe.New(),
		Facts: mem,
		Auth:  auth.Config{Mode: auth.ModeBypass, DevMode: true, DevSubject: "web", DevRoles: []string{"admin"}},
	}, mem
}

func TestBrowserPreflightForWriteEndpoints(t *testing.T) {
	api, _ := webTestAPI(t)
	h := api.Handler()
	for _, path := range []string{"/v1/ingest", "/v1/watch", "/v1/jobs/abc"} {
		req := httptest.NewRequest(http.MethodOptions, path, nil)
		req.Header.Set("Origin", "http://127.0.0.1:5173")
		req.Header.Set("Access-Control-Request-Method", "POST")
		req.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Errorf("OPTIONS %s: status %d, want 204", path, rec.Code)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
			t.Errorf("OPTIONS %s: allow-origin %q", path, got)
		}
		if got := rec.Header().Get("Access-Control-Allow-Headers"); got == "" {
			t.Errorf("OPTIONS %s: missing allow-headers", path)
		}
	}
}

func multipartUpload(t *testing.T, fields map[string]string, filename string, body []byte) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if filename != "" {
		fw, err := mw.CreateFormFile("file", filename)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, mw.FormDataContentType()
}

func TestBrowserUploadThenFactsRefresh(t *testing.T) {
	api, _ := webTestAPI(t)
	h := api.Handler()
	csvBody, err := os.ReadFile(filepath.Join("..", "..", "testdata", "aapl_2026q4.csv"))
	if err != nil {
		t.Fatal(err)
	}
	body, ct := multipartUpload(t, map[string]string{"ticker": "aapl"}, "aapl_2026q4.csv", csvBody)
	req := httptest.NewRequest(http.MethodPost, "/v1/ingest", body)
	req.Header.Set("Content-Type", ct)
	req.Header.Set("Origin", "http://127.0.0.1:5173")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status %d body %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal("upload response missing CORS header")
	}
	var out struct {
		Job struct {
			Ticker string `json:"ticker"`
			Status string `json:"status"`
		} `json:"job"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.Job.Status != "succeeded" || out.Job.Ticker != "AAPL" {
		t.Fatalf("job %+v", out.Job)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/facts?ticker=AAPL", nil))
	var facts struct {
		Facts []sheet.FactRow `json:"facts"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&facts); err != nil {
		t.Fatal(err)
	}
	if len(facts.Facts) == 0 {
		t.Fatal("expected facts to be readable after browser upload")
	}
}

func TestBrowserUploadDryRunDoesNotWrite(t *testing.T) {
	api, mem := webTestAPI(t)
	csvBody, _ := os.ReadFile(filepath.Join("..", "..", "testdata", "aapl_2026q4.csv"))
	body, ct := multipartUpload(t, map[string]string{"ticker": "AAPL", "dry_run": "true"}, "aapl_2026q4.csv", csvBody)
	req := httptest.NewRequest(http.MethodPost, "/v1/ingest", body)
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	rows, err := mem.ListFacts(context.Background(), "AAPL")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("dry run wrote %d facts", len(rows))
	}
}

func TestBrowserUploadRejectsEmptyAndUnknownTicker(t *testing.T) {
	api, _ := webTestAPI(t)
	h := api.Handler()

	body, ct := multipartUpload(t, map[string]string{"ticker": "AAPL"}, "empty.csv", nil)
	req := httptest.NewRequest(http.MethodPost, "/v1/ingest", body)
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code < 400 {
		t.Fatalf("empty file: status %d body %s", rec.Code, rec.Body.String())
	}

	csvBody, _ := os.ReadFile(filepath.Join("..", "..", "testdata", "aapl_2026q4.csv"))
	body, ct = multipartUpload(t, map[string]string{"ticker": "NOTATICKER"}, "aapl_2026q4.csv", csvBody)
	req = httptest.NewRequest(http.MethodPost, "/v1/ingest", body)
	req.Header.Set("Content-Type", ct)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown ticker: status %d body %s", rec.Code, rec.Body.String())
	}
	var e map[string]string
	_ = json.NewDecoder(rec.Body).Decode(&e)
	if e["error"] == "" {
		t.Fatal("expected error message for unknown ticker")
	}
}

func TestBrowserManualSyncDryRun(t *testing.T) {
	api, _ := webTestAPI(t)
	req := httptest.NewRequest(http.MethodPost, "/v1/watch", bytes.NewBufferString(`{"ticker":"NOPE","dry_run":true}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Jobs []json.RawMessage `json:"jobs"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if len(out.Jobs) != 0 {
		t.Fatalf("unknown ticker should sync nothing, got %d jobs", len(out.Jobs))
	}
}
