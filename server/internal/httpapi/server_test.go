package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shensiying/hok_viking_bot/server/internal/app"
)

func TestHealth(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewHandler(logger, app.NewRegistry(app.ExampleModule{}))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	request.Header.Set("X-Request-ID", "test-request")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}
	if response.Header().Get("X-Request-ID") != "test-request" {
		t.Fatalf("expected request ID to be echoed")
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	for _, fragment := range []string{`"trace_id":"test-request"`, `"status":"ok"`, `"example"`} {
		if !strings.Contains(string(body), fragment) {
			t.Fatalf("response does not contain %q: %s", fragment, body)
		}
	}
}
