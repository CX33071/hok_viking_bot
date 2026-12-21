package httpapi

import (
	"net/http"
	"strings"

	"github.com/shensiying/hok_viking_bot/server/internal/auth"
)

// WithDevUser attaches a local development identity when explicitly enabled.
// It must remain disabled for production deployments until a real login
// adapter replaces it.
func WithDevUser(enabled bool, next http.Handler) http.Handler {
	if !enabled {
		return next
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID := strings.TrimSpace(r.Header.Get("X-Dev-User-ID"))
		if userID == "" || len(userID) > 128 {
			next.ServeHTTP(w, r)
			return
		}

		role := strings.TrimSpace(r.Header.Get("X-Dev-User-Role"))
		if role == "" {
			role = "player"
		}

		ctx := auth.WithCurrentUser(r.Context(), auth.User{ID: userID, Role: role})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
