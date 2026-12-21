package httpapi

import (
	"context"
	"net/http"
)

type traceIDKey struct{}

func withRequestTraceID(ctx context.Context, value string) context.Context {
	return context.WithValue(ctx, traceIDKey{}, value)
}

func requestTraceID(r *http.Request) string {
	value, _ := r.Context().Value(traceIDKey{}).(string)
	return value
}
