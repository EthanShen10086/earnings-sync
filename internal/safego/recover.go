// Package safego provides tRPC and HTTP panic recovery.
package safego

import (
	"context"
	"fmt"
	"net/http"
	"runtime/debug"

	"trpc.group/trpc-go/trpc-go/errs"
	"trpc.group/trpc-go/trpc-go/filter"
	"trpc.group/trpc-go/trpc-go/log"

	"github.com/EthanShen10086/earnings-sync/internal/redact"
)

const FilterName = "recovery"

func init() {
	filter.Register(FilterName, ServerFilter, nil)
}

// ServerFilter recovers panics in tRPC handlers and returns RetServerSystemErr.
func ServerFilter(ctx context.Context, req interface{}, next filter.ServerHandleFunc) (rsp interface{}, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			log.ErrorContextf(ctx, "panic recovered: %s\n%s", redact.String(fmt.Sprint(rec)), redact.String(string(debug.Stack())))
			err = errs.New(errs.RetServerSystemErr, "internal server error")
			rsp = nil
		}
	}()
	return next(ctx, req)
}

// HTTP recovers panics in net/http handlers.
func HTTP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.ErrorContextf(r.Context(), "http panic recovered: %s\n%s", redact.String(fmt.Sprint(rec)), redact.String(string(debug.Stack())))
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"error":"internal server error"}`))
			}
		}()
		next.ServeHTTP(w, r)
	})
}
