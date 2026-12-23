package agent

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/shensiying/hok_viking_bot/server/internal/app"
	"github.com/shensiying/hok_viking_bot/server/internal/auth"
	"github.com/shensiying/hok_viking_bot/server/internal/httpapi"
)

func TestMessageRoute(t *testing.T) {
	const question = `{"question":"这篇李白玩法资料能用来学出装吗？"}`
	for _, tc := range []struct {
		name, user, body string
		status           int
		code             string
	}{
		{"first", "u1", question, 200, ""},
		{"follow", "u1", `{"question":"那他的技能怎么连招？"}`, 200, ""},
		{"anonymous", "", question, 401, "unauthorized"},
		{"other user", "u2", question, 404, "not_found"},
		{"blank", "u1", `{"question":"  "}`, 400, "invalid_argument"},
		{"2000 code points after trim", "u1", `{"question":"　` + strings.Repeat("问", 1999) + `😀 "}`, 200, ""},
		{"2001 code points", "u1", `{"question":"` + strings.Repeat("问", 1999) + ` 😀"}`, 400, "invalid_argument"},
		{"body over 1 MiB", "u1", question + strings.Repeat(" ", 1<<20), 400, "invalid_argument"},
		{"invalid type", "u1", `{"question":42}`, 400, "invalid_argument"},
		{"extra body", "u1", question + `{}`, 400, "invalid_argument"},
		{"spoof user", "u1", `{"question":"问","user_id":"u2"}`, 400, "invalid_argument"},
		{"timeout", "u1", question, 504, "upstream_timeout"},
		{"invalid citation", "u1", question, 500, "internal_error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			m := Module{
				OwnsSession: func(ctx context.Context, id string) (bool, error) {
					user, _ := auth.CurrentUser(ctx)
					return user.ID == "u1" && id == "s001", nil
				},
				Service: New(func(ctx context.Context, in AskInput) ([]Citation, error) {
					calls++
					if user, _ := auth.CurrentUser(ctx); user.ID != "u1" || in.SessionID != "s001" {
						t.Fatal("lost identity or session")
					}
					switch tc.name {
					case "timeout":
						return nil, context.DeadlineExceeded
					case "invalid citation":
						src := demoCitation()
						src.Title = ""
						return []Citation{src}, nil
					}
					return []Citation{demoCitation()}, nil
				}),
			}
			h := httpapi.NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), app.NewRegistry(m))
			r := httptest.NewRequest("POST", "/api/v1/ai/sessions/s001/messages", strings.NewReader(tc.body))
			if tc.user != "" {
				r = r.WithContext(auth.WithCurrentUser(r.Context(), auth.User{ID: tc.user}))
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			var result struct {
				TraceID string `json:"trace_id"`
				Data    *Answer
				Error   *httpapi.ErrorBody
			}
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status || result.TraceID == "" || result.TraceID != w.Header().Get("X-Request-ID") {
				t.Fatal(w.Code, w.Body.String())
			}
			if tc.status >= 400 && tc.status < 500 && calls != 0 {
				t.Fatal("unexpected lookup")
			}
			if tc.code != "" {
				if result.Data != nil || result.Error == nil || result.Error.Code != tc.code {
					t.Fatal(w.Body.String())
				}
				return
			}
			a := result.Data
			if result.Error != nil || a == nil || a.AnswerID == "" || a.SessionID != "s001" || calls != 1 {
				t.Fatal(w.Body.String())
			}
			if tc.name == "first" && (len(a.Citations) != 1 || a.Citations[0] != demoCitation()) {
				t.Fatal(w.Body.String())
			}
			if tc.name == "follow" && (a.Citations == nil || len(a.Citations) != 0) {
				t.Fatal(w.Body.String())
			}
		})
	}
}

// Compare the entire public response with the shared examples, including
// trace propagation, field names, array encoding and the error envelope.
func TestTwoTurns(t *testing.T) {
	m := Module{
		OwnsSession: func(ctx context.Context, id string) (bool, error) {
			user, _ := auth.CurrentUser(ctx)
			return user.ID == "u1" && id == "s001", nil
		},
		Service: New(func(ctx context.Context, in AskInput) ([]Citation, error) {
			return []Citation{{KnowledgeID: "other", Title: "无关知识"}, demoCitation()}, nil
		}),
	}
	handler := httpapi.NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), app.NewRegistry(m))
	handler = httpapi.WithDevUser(true, handler)
	var previousID, previousExampleID string
	for _, tc := range []struct {
		file, body string
		status     int
	}{
		{"agent-first-question.json", `{"question":"这篇李白玩法资料能用来学出装吗？"}`, 200},
		{"agent-follow-up.json", `{"question":"那他的技能怎么连招？"}`, 200},
		{"agent-invalid-request.json", `{"question":42}`, 400},
	} {
		raw, err := os.ReadFile("../../../docs/api/examples/" + tc.file)
		if err != nil {
			t.Fatal(err)
		}
		var want, got map[string]any
		if err := json.Unmarshal(raw, &want); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", "/api/v1/ai/sessions/s001/messages", strings.NewReader(tc.body))
		r.Header.Set("X-Dev-User-ID", "u1")
		traceID, _ := want["trace_id"].(string)
		if traceID == "" {
			t.Fatalf("%s: missing trace_id", tc.file)
		}
		r.Header.Set("X-Request-ID", traceID)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status || w.Header().Get("X-Request-ID") != want["trace_id"] {
			t.Fatal(w.Code, w.Body.String())
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if tc.status == 200 {
			data, ok := got["data"].(map[string]any)
			if !ok {
				t.Fatal(w.Body.String())
			}
			id, _ := data["answer_id"].(string)
			if id == "" || id == previousID {
				t.Fatalf("bad answer ID %q", id)
			}
			previousID = id
			example, _ := want["data"].(map[string]any)
			exampleID, _ := example["answer_id"].(string)
			if exampleID == "" || exampleID == previousExampleID {
				t.Fatalf("%s: missing or repeated answer_id", tc.file)
			}
			previousExampleID = exampleID
			example["answer_id"] = id
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: got %v, want %v", tc.file, got, want)
		}
	}
}

func TestMissingOwnershipCheck(t *testing.T) {
	m := Module{Service: New(func(context.Context, AskInput) ([]Citation, error) {
		t.Fatal("lookup before session ownership check")
		return nil, nil
	})}
	h := httpapi.NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), app.NewRegistry(m))
	r := httptest.NewRequest("POST", "/api/v1/ai/sessions/s001/messages", strings.NewReader(`{"question":"你好"}`))
	r = r.WithContext(auth.WithCurrentUser(r.Context(), auth.User{ID: "u1"}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 500 {
		t.Fatalf("missing ownership check: got %d", w.Code)
	}
}
