package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/shensiying/hok_viking_bot/server/internal/app"
	"github.com/shensiying/hok_viking_bot/server/internal/auth"
	"github.com/shensiying/hok_viking_bot/server/internal/traceid"
)

func NewHandler(logger *slog.Logger, registry *app.Registry) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", healthHandler(registry))
	registry.RegisterRoutes(mux)
	mux.Handle("/", http.HandlerFunc(notFoundHandler))

	return withLogging(logger, withTraceID(mux))
}

func notFoundHandler(w http.ResponseWriter, r *http.Request) {
	WriteError(w, requestTraceID(r), http.StatusNotFound, "not_found", "请求的资源不存在")
}

// RequireUser protects a route after the authentication adapter has attached
// a verified user to the request context.
func RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := auth.CurrentUser(r.Context()); !ok {
			WriteError(w, requestTraceID(r), http.StatusUnauthorized, "unauthorized", "需要登录")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func healthHandler(registry *app.Registry) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		modules := make([]string, 0, len(registry.Modules()))
		for _, module := range registry.Modules() {
			modules = append(modules, module.Name())
		}

		WriteSuccess(w, requestTraceID(r), http.StatusOK, map[string]any{
			"status":  "ok",
			"modules": modules,
		})
	}
}

func withTraceID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			id = traceid.New()
		}

		w.Header().Set("X-Request-ID", id)
		*r = *r.WithContext(withRequestTraceID(r.Context(), id))
		next.ServeHTTP(w, r)
	})
}

func withLogging(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		recorder := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(recorder, r)
		logger.Info("http request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", recorder.status,
			"duration_ms", time.Since(started).Milliseconds(),
			"trace_id", requestTraceID(r),
		)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(data []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(data)
}
