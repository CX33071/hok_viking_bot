package httpapi_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shensiying/hok_viking_bot/server/internal/app"
	"github.com/shensiying/hok_viking_bot/server/internal/httpapi"
)

func TestBusinessModuleCanReadTraceIDAndWriteSharedResponse(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := httpapi.NewHandler(logger, app.NewRegistry(externalTestModule{}))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/external-module", nil)
	request.Header.Set("X-Request-ID", "cross-package-request")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}
	if !strings.Contains(response.Body.String(), `"trace_id":"cross-package-request"`) {
		t.Fatalf("response does not contain shared trace ID: %s", response.Body)
	}
}

type externalTestModule struct{}

func (externalTestModule) Name() string { return "external-test" }

func (externalTestModule) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/external-module", func(w http.ResponseWriter, r *http.Request) {
		httpapi.WriteSuccess(w, httpapi.TraceID(r), http.StatusOK, map[string]string{"module": "external"})
	})
}
