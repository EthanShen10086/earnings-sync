package safego

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"trpc.group/trpc-go/trpc-go/errs"
)

func TestServerFilterReturnsSystemErr(t *testing.T) {
	_, err := ServerFilter(context.Background(), nil, func(ctx context.Context, req interface{}) (interface{}, error) {
		panic("boom token=supersecret")
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if errs.Code(err) != errs.RetServerSystemErr {
		t.Fatalf("code %d err %v", errs.Code(err), err)
	}
}

func TestServerFilterPassesThrough(t *testing.T) {
	rsp, err := ServerFilter(context.Background(), "req", func(ctx context.Context, req interface{}) (interface{}, error) {
		return "ok", nil
	})
	if err != nil || rsp != "ok" {
		t.Fatalf("rsp=%v err=%v", rsp, err)
	}
}

func TestHTTPRecover(t *testing.T) {
	h := HTTP(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("http boom")
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}
