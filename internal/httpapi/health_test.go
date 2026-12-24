package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/EthanShen10086/earnings-sync/internal/auth"
	"github.com/EthanShen10086/earnings-sync/internal/observe"
)

func TestHealthLiveReadyAndMetrics(t *testing.T) {
	ready := true
	api := API{
		Obs:   observe.New(),
		Auth:  auth.Config{Mode: auth.ModeBearer, BearerToken: "secret"},
		Ready: func() bool { return ready },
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
	ready = false
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz during drain: %d", rec.Code)
	}
	live := httptest.NewRecorder()
	h.ServeHTTP(live, httptest.NewRequest(http.MethodGet, "/livez", nil))
	if live.Code != http.StatusOK {
		t.Fatalf("livez should stay up during drain: %d", live.Code)
	}
}

func TestHTTPPanicRecovery(t *testing.T) {
	api := API{
		Obs:  observe.New(),
		Auth: auth.Config{Mode: auth.ModeBypass, DevMode: true, DevSubject: "t", DevRoles: []string{"admin"}},
	}
	h := api.Handler()
	// /v1/jobs/{id} panics if Pipe is nil.
	req := httptest.NewRequest(http.MethodGet, "/v1/jobs/missing", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected recovered 500, got %d body %s", rec.Code, rec.Body.String())
	}
}
