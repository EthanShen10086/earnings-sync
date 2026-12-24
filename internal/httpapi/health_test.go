package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EthanShen10086/earnings-sync/internal/auth"
	"github.com/EthanShen10086/earnings-sync/internal/observe"
)

func TestHealthLiveReadyAndMetrics(t *testing.T) {
	api := API{
		Obs:  observe.New(),
		Auth: auth.Config{Mode: auth.ModeBearer, BearerToken: "secret"},
	}
	h := api.Handler()
	for _, path := range []string{"/healthz", "/livez", "/readyz", "/metrics"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status %d body %s", path, rec.Code, rec.Body.String())
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	API{Auth: auth.Config{Mode: auth.ModeBearer, BearerToken: "secret"}}.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz without obs: %d", rec.Code)
	}
}

func TestMetaListsProbeEndpoints(t *testing.T) {
	api := API{Obs: observe.New(), Auth: auth.Config{Mode: auth.ModeBypass, AllowInsecureDev: true, DevSubject: "t", DevRoles: []string{"reader"}}}
	req := httptest.NewRequest(http.MethodGet, "/v1/meta", nil)
	rec := httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out["endpoints"])
	body := string(raw)
	for _, p := range []string{"/livez", "/readyz", "/healthz", "/metrics"} {
		if !strings.Contains(body, p) {
			t.Fatalf("missing %s in %s", p, body)
		}
	}
}
