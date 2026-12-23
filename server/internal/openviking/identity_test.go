package openviking

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/shensiying/hok_viking_bot/server/internal/auth"
)

type mapperFunc func(string) (string, error)

func (f mapperFunc) Map(internalUserID string) (string, error) {
	return f(internalUserID)
}

type testContextKey string

func TestCallerFromContextRequiresAuthenticatedUser(t *testing.T) {
	ctxWithoutUser := context.WithValue(context.Background(), testContextKey("user_id"), "forged-user")
	tests := []struct {
		name string
		ctx  context.Context
	}{
		{name: "nil context", ctx: nil},
		{name: "background without user", ctx: context.Background()},
		{name: "forged user_id context value only", ctx: ctxWithoutUser},
		{name: "auth user with empty ID", ctx: auth.WithCurrentUser(context.Background(), auth.User{Role: "player"})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			mapper := mapperFunc(func(string) (string, error) {
				called = true
				return "should-not-be-used", nil
			})
			caller, err := CallerFromContext(tt.ctx, mapper)
			if !errors.Is(err, ErrUnauthenticated) {
				t.Fatalf("CallerFromContext() error = %v, want ErrUnauthenticated", err)
			}
			if caller != (Caller{}) {
				t.Fatalf("CallerFromContext() caller = %#v, want zero Caller", caller)
			}
			if called {
				t.Fatal("mapper was called without an authenticated user")
			}
		})
	}
}

func TestCallerFromContextUsesAuthUserAndMapper(t *testing.T) {
	ctx := auth.WithCurrentUser(context.Background(), auth.User{ID: "internal-user-42", Role: "admin"})
	ctx = context.WithValue(ctx, testContextKey("user_id"), "forged-user")

	var mappedInput string
	callCount := 0
	mapper := mapperFunc(func(internalUserID string) (string, error) {
		callCount++
		mappedInput = internalUserID
		return "mapped_user_42", nil
	})
	caller, err := CallerFromContext(ctx, mapper)
	if err != nil {
		t.Fatalf("CallerFromContext() error = %v", err)
	}
	if callCount != 1 {
		t.Fatalf("mapper call count = %d, want 1", callCount)
	}
	if mappedInput != "internal-user-42" {
		t.Fatalf("mapper received %q, want trusted auth.User.ID internal-user-42", mappedInput)
	}
	want := Caller{InternalUserID: "internal-user-42", OpenVikingUserID: "mapped_user_42"}
	if caller != want {
		t.Fatalf("CallerFromContext() = %#v, want %#v", caller, want)
	}
}

func TestCallerFromContextPropagatesMapperError(t *testing.T) {
	ctx := auth.WithCurrentUser(context.Background(), auth.User{ID: "internal-user-42", Role: "player"})
	errMapping := errors.New("directory lookup failed")
	mapper := mapperFunc(func(string) (string, error) {
		return "partially-mapped", errMapping
	})

	caller, err := CallerFromContext(ctx, mapper)
	if !errors.Is(err, errMapping) {
		t.Fatalf("CallerFromContext() error = %v, want wrapped mapper error", err)
	}
	if errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("CallerFromContext() error = %v, mapper failure must not be reclassified as missing auth", err)
	}
	if caller != (Caller{}) {
		t.Fatalf("CallerFromContext() caller = %#v, want zero Caller", caller)
	}
	if strings.Contains(err.Error(), "internal-user-42") || strings.Contains(err.Error(), "partially-mapped") {
		t.Fatalf("CallerFromContext() error = %q, must not include raw or partial identity", err)
	}
}

func TestCallerFromContextMapperErrorDoesNotLeakOriginalText(t *testing.T) {
	const virtualUserID = "test-only-42"
	ctx := auth.WithCurrentUser(context.Background(), auth.User{ID: "internal-user-42", Role: "player"})
	errClass := errors.New("directory unavailable")
	rawErr := fmt.Errorf("lookup failed for %s: %w", virtualUserID, errClass)
	mapper := mapperFunc(func(string) (string, error) {
		return "partially-mapped", rawErr
	})

	caller, err := CallerFromContext(ctx, mapper)
	if err == nil {
		t.Fatal("CallerFromContext() error = nil, want sanitized mapper error")
	}
	const wantText = "openviking: map user id: mapper failed"
	if err.Error() != wantText {
		t.Fatalf("CallerFromContext() error text = %q, want fixed safe description %q", err.Error(), wantText)
	}
	for _, secret := range []string{virtualUserID, "lookup failed", errClass.Error(), "internal-user-42", "partially-mapped"} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("CallerFromContext() error text %q leaks raw mapper detail %q", err.Error(), secret)
		}
	}
	if !errors.Is(err, errClass) {
		t.Fatalf("CallerFromContext() error = %v lost errors.Is classification for wrapped mapper error", err)
	}
	if caller != (Caller{}) {
		t.Fatalf("CallerFromContext() caller = %#v, want zero Caller", caller)
	}
}

func TestCallerFromContextRejectsEmptyMappedUserID(t *testing.T) {
	ctx := auth.WithCurrentUser(context.Background(), auth.User{ID: "internal-user-42", Role: "player"})
	for _, mapped := range []string{"", "   ", "\t\n"} {
		caller, err := CallerFromContext(ctx, mapperFunc(func(string) (string, error) {
			return mapped, nil
		}))
		if !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("mapped=%q error = %v, want ErrUnauthenticated", mapped, err)
		}
		if caller != (Caller{}) {
			t.Errorf("mapped=%q caller = %#v, want zero Caller", mapped, caller)
		}
	}
}

func TestDefaultUserIDMapper(t *testing.T) {
	mapper := NewDefaultUserIDMapper()
	if mapper == nil {
		t.Fatal("NewDefaultUserIDMapper() = nil")
	}
	valid := []string{
		"a",
		"user-1",
		"User.Name_01@example-com",
		"0_.@-",
		strings.Repeat("a", 128),
	}
	for _, id := range valid {
		got, err := mapper.Map(id)
		if err != nil {
			t.Errorf("Map(%q) error = %v, want nil", id, err)
		}
		if got != id {
			t.Errorf("Map(%q) = %q, want identity mapping", id, got)
		}
	}

	invalid := []string{
		"",
		strings.Repeat("a", 129),
		"a b",
		" leading",
		"trailing ",
		"user/path",
		"user:id",
		"user+id",
		"用户",
		"user\n",
		"user?query",
	}
	for _, id := range invalid {
		got, err := mapper.Map(id)
		if !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("Map(%q) error = %v, want ErrInvalidArgument", id, err)
		}
		if got != "" {
			t.Errorf("Map(%q) = %q on error, want empty string", id, got)
		}
		if err != nil && id != "" && strings.Contains(err.Error(), id) {
			t.Errorf("Map(%q) error = %q, must not echo the user ID", id, err)
		}
	}
}

func TestCallerFromContextNilMapperUsesDefaultValidator(t *testing.T) {
	validID := "User.Name_01@example-com"
	ctx := auth.WithCurrentUser(context.Background(), auth.User{ID: validID, Role: "player"})
	caller, err := CallerFromContext(ctx, nil)
	if err != nil {
		t.Fatalf("CallerFromContext(valid, nil) error = %v", err)
	}
	want := Caller{InternalUserID: validID, OpenVikingUserID: validID}
	if caller != want {
		t.Fatalf("CallerFromContext(valid, nil) = %#v, want %#v", caller, want)
	}

	invalidID := "bad id"
	invalidCtx := auth.WithCurrentUser(context.Background(), auth.User{ID: invalidID, Role: "player"})
	caller, err = CallerFromContext(invalidCtx, nil)
	if !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("CallerFromContext(invalid, nil) error = %v, want ErrInvalidArgument", err)
	}
	if errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("CallerFromContext(invalid, nil) error = %v, must be validation failure rather than missing auth", err)
	}
	if caller != (Caller{}) {
		t.Fatalf("CallerFromContext(invalid, nil) = %#v, want zero Caller", caller)
	}
	if strings.Contains(err.Error(), invalidID) {
		t.Fatalf("CallerFromContext(invalid, nil) error = %q, must not echo raw ID", err)
	}
}

func TestPublicRequestAndResultShapes(t *testing.T) {
	tests := []struct {
		name      string
		value     any
		want      []string
		forbidden []string
	}{
		{
			name:      "SearchRequest",
			value:     SearchRequest{},
			want:      []string{"Query", "GameVersion", "TopK", "Filter"},
			forbidden: []string{"userid", "sessionid"},
		},
		{
			name:      "SearchFilter",
			value:     SearchFilter{},
			want:      []string{"HeroID", "Types", "KnowledgeIDs"},
			forbidden: []string{"userid", "sessionid"},
		},
		{
			name:      "MemoryQuery",
			value:     MemoryQuery{},
			want:      []string{"Query", "Categories", "Limit"},
			forbidden: []string{"userid", "sessionid"},
		},
		{
			name:      "Message",
			value:     Message{},
			want:      []string{"Role", "Content", "CreatedAt"},
			forbidden: []string{"userid", "sessionid"},
		},
		{
			name:      "HistoryPage",
			value:     HistoryPage{},
			want:      []string{"Limit", "BeforeMessageID"},
			forbidden: []string{"userid", "sessionid"},
		},
		{
			name:      "KnowledgeWriteInput",
			value:     KnowledgeWriteInput{},
			want:      []string{"KnowledgeID", "Title", "Type", "Summary", "Content", "Source", "GameVersions", "Revision", "Status", "UpdatedAt"},
			forbidden: []string{"userid", "sessionid"},
		},
		{
			name:      "Evidence",
			value:     Evidence{},
			want:      []string{"KnowledgeID", "Title", "Content", "GameVersion", "Revision", "Type", "Summary", "Source", "Score"},
			forbidden: []string{"uri", "accountid", "taskid", "vector", "sessionid", "userid"},
		},
		{
			name:      "Memory",
			value:     Memory{},
			want:      []string{"MemoryID", "Category", "Summary", "Content", "UpdatedAt", "Confidence"},
			forbidden: []string{"uri", "accountid", "taskid", "vector", "sessionid", "userid"},
		},
		{
			name:      "KnowledgeWriteReceipt",
			value:     KnowledgeWriteReceipt{},
			want:      []string{"KnowledgeID", "TaskID", "Accepted"},
			forbidden: []string{"uri", "accountid", "vector"},
		},
		{
			name:      "Caller",
			value:     Caller{},
			want:      []string{"InternalUserID", "OpenVikingUserID"},
			forbidden: []string{"apikey", "token", "uri"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			typ := reflect.TypeOf(tt.value)
			got := make([]string, 0, typ.NumField())
			for i := 0; i < typ.NumField(); i++ {
				field := typ.Field(i)
				got = append(got, field.Name)
				normalized := strings.ToLower(strings.ReplaceAll(field.Name, "_", ""))
				for _, forbidden := range tt.forbidden {
					if strings.Contains(normalized, forbidden) {
						t.Errorf("%s contains forbidden field %s (normalized contains %q)", tt.name, field.Name, forbidden)
					}
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("%s fields = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

func TestContractConstants(t *testing.T) {
	if DefaultTopK != 5 || MaxTopK != 20 {
		t.Errorf("TopK constants = (%d, %d), want (5, 20)", DefaultTopK, MaxTopK)
	}
	if DefaultHistoryLimit != 20 || MaxHistoryLimit != 100 {
		t.Errorf("history limit constants = (%d, %d), want (20, 100)", DefaultHistoryLimit, MaxHistoryLimit)
	}
	roles := map[MessageRole]string{
		MessageRoleUser:      "user",
		MessageRoleAssistant: "assistant",
		MessageRoleSystem:    "system",
	}
	for got, want := range roles {
		if string(got) != want {
			t.Errorf("MessageRole = %q, want %q", got, want)
		}
	}
	categories := map[MemoryCategory]string{
		MemoryCategoryProfile:     "profile",
		MemoryCategoryPreferences: "preferences",
		MemoryCategoryEntities:    "entities",
		MemoryCategoryEvents:      "events",
		MemoryCategoryExperiences: "experiences",
	}
	for got, want := range categories {
		if string(got) != want {
			t.Errorf("MemoryCategory = %q, want %q", got, want)
		}
	}
	statuses := map[TaskStatus]string{
		TaskPending:   "pending",
		TaskRunning:   "running",
		TaskCompleted: "completed",
		TaskFailed:    "failed",
	}
	for got, want := range statuses {
		if string(got) != want {
			t.Errorf("TaskStatus = %q, want %q", got, want)
		}
	}
}
