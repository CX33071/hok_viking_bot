package auth

import (
	"context"
	"testing"
)

func TestCurrentUserContext(t *testing.T) {
	ctx := WithCurrentUser(context.Background(), User{ID: "user-1", Role: "player"})

	user, ok := CurrentUser(ctx)
	if !ok {
		t.Fatal("expected current user")
	}
	if user.ID != "user-1" || user.Role != "player" {
		t.Fatalf("unexpected user: %+v", user)
	}
}

func TestCurrentUserRejectsEmptyID(t *testing.T) {
	ctx := WithCurrentUser(context.Background(), User{Role: "player"})

	if _, ok := CurrentUser(ctx); ok {
		t.Fatal("expected empty user ID to be rejected")
	}
}
