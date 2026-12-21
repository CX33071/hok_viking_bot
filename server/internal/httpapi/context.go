package httpapi

import (
	"context"
	"net/http"
)

type traceIDKey struct{}

func withRequestTraceID(ctx context.Context, value string) context.Context {
	return context.WithValue(ctx, traceIDKey{}, value)
}

// TraceID returns the request identifier assigned by the HTTP middleware.
// Business modules should use it when writing a shared API response.
func TraceID(r *http.Request) string {
	value, _ := r.Context().Value(traceIDKey{}).(string)
	return value
}
