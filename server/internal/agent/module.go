package agent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/shensiying/hok_viking_bot/server/internal/app"
	"github.com/shensiying/hok_viking_bot/server/internal/httpapi"
)

// Module exposes only the message endpoint. The platform supplies the
// ownership check using the authenticated identity in the request context.
type Module struct {
	Service     *Service
	OwnsSession func(context.Context, string) (bool, error)
}

var _ app.Module = Module{}

func (Module) Name() string { return "agent" }

func (m Module) RegisterRoutes(mux *http.ServeMux) {
	mux.Handle("POST /api/v1/ai/sessions/{session_id}/messages", httpapi.RequireUser(http.HandlerFunc(m.ask)))
}

func (m Module) ask(w http.ResponseWriter, r *http.Request) {
	trace := httpapi.TraceID(r)
	var body struct {
		Question string `json:"question"`
	}
	// Only one small JSON object is expected. The platform owns question length policy.
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if dec.Decode(&body) != nil || dec.Decode(&struct{}{}) != io.EOF {
		writeError(w, trace, ErrInvalidInput)
		return
	}
	in := AskInput{SessionID: r.PathValue("session_id"), Question: body.Question}
	if !in.valid() {
		writeError(w, trace, ErrInvalidInput)
		return
	}
	if m.Service == nil || m.OwnsSession == nil {
		httpapi.WriteError(w, trace, http.StatusInternalServerError, "internal_error", "问答服务未配置")
		return
	}
	ctx := r.Context()
	ok, err := m.OwnsSession(ctx, in.SessionID)
	if err != nil {
		writeError(w, trace, err)
		return
	}
	if !ok {
		httpapi.WriteError(w, trace, http.StatusNotFound, "not_found", "会话不存在")
		return
	}
	answer, err := m.Service.Ask(ctx, in)
	if err != nil {
		writeError(w, trace, err)
		return
	}
	httpapi.WriteSuccess(w, trace, http.StatusOK, answer)
}

func writeError(w http.ResponseWriter, trace string, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		httpapi.WriteError(w, trace, http.StatusBadRequest, "invalid_argument", "请求格式错误。")
	case errors.Is(err, context.DeadlineExceeded):
		httpapi.WriteError(w, trace, http.StatusGatewayTimeout, "upstream_timeout", "请求超时")
	default:
		httpapi.WriteError(w, trace, http.StatusInternalServerError, "internal_error", "问答服务暂时不可用")
	}
}
