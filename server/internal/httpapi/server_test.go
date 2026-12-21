package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shensiying/hok_viking_bot/server/internal/app"
	"github.com/shensiying/hok_viking_bot/server/internal/auth"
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

func TestModuleRoutesAreRegistered(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewHandler(logger, app.NewRegistry(testModule{}))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/test-module", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}
	if !strings.Contains(response.Body.String(), `"module":"test"`) {
		t.Fatalf("unexpected response: %s", response.Body)
	}
}

func TestUnknownRouteUsesPublicErrorResponse(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewHandler(logger, app.NewRegistry())
	request := httptest.NewRequest(http.MethodGet, "/api/v1/missing", nil)
	request.Header.Set("X-Request-ID", "missing-route")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", response.Code)
	}
	for _, fragment := range []string{`"trace_id":"missing-route"`, `"code":"not_found"`} {
		if !strings.Contains(response.Body.String(), fragment) {
			t.Fatalf("response does not contain %q: %s", fragment, response.Body)
		}
	}
}

func TestRequireUserRejectsAnonymousRequest(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewHandler(logger, app.NewRegistry(protectedTestModule{}))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/protected", nil)
	request.Header.Set("X-Request-ID", "anonymous-request")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", response.Code)
	}
	if !strings.Contains(response.Body.String(), `"code":"unauthorized"`) {
		t.Fatalf("unexpected response: %s", response.Body)
	}
}

func TestRequireUserPassesVerifiedContext(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewHandler(logger, app.NewRegistry(protectedTestModule{}))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/protected", nil)
	request = request.WithContext(auth.WithCurrentUser(request.Context(), auth.User{ID: "user-1", Role: "player"}))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", response.Code)
	}
	if !strings.Contains(response.Body.String(), `"user_id":"user-1"`) {
		t.Fatalf("unexpected response: %s", response.Body)
	}
}

func TestWithDevUserAttachesIdentityOnlyWhenEnabled(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	baseHandler := NewHandler(logger, app.NewRegistry(protectedTestModule{}))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/protected", nil)
	request.Header.Set("X-Dev-User-ID", "dev-user-1")
	response := httptest.NewRecorder()
	WithDevUser(true, baseHandler).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected enabled dev identity to pass, got %d", response.Code)
	}
	if !strings.Contains(response.Body.String(), `"user_id":"dev-user-1"`) {
		t.Fatalf("unexpected response: %s", response.Body)
	}

	request = httptest.NewRequest(http.MethodGet, "/api/v1/protected", nil)
	request.Header.Set("X-Dev-User-ID", "dev-user-1")
	response = httptest.NewRecorder()
	WithDevUser(false, baseHandler).ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expected disabled dev identity to remain anonymous, got %d", response.Code)
	}
}

type testModule struct{}

func (testModule) Name() string { return "test" }

func (testModule) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/test-module", func(w http.ResponseWriter, r *http.Request) {
		WriteSuccess(w, requestTraceID(r), http.StatusOK, map[string]string{"module": "test"})
	})
}

type protectedTestModule struct{}

func (protectedTestModule) Name() string { return "protected-test" }

func (protectedTestModule) RegisterRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/protected", RequireUser(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, _ := auth.CurrentUser(r.Context())
		WriteSuccess(w, requestTraceID(r), http.StatusOK, map[string]string{"user_id": user.ID})
	})))
}
