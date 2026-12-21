package auth

import "context"

// User is the trusted identity produced by the authentication boundary.
// The client must not be treated as the source of this value.
type User struct {
	ID   string
	Role string
}

type userContextKey struct{}

// WithCurrentUser attaches a verified user to a request context. The login
// adapter will call this after it validates the external login credential.
func WithCurrentUser(ctx context.Context, user User) context.Context {
	return context.WithValue(ctx, userContextKey{}, user)
}

// CurrentUser returns the verified user attached to the context.
func CurrentUser(ctx context.Context) (User, bool) {
	user, ok := ctx.Value(userContextKey{}).(User)
	if !ok || user.ID == "" {
		return User{}, false
	}
	return user, true
}
