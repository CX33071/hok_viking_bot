package openviking

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestSentinelErrorsAreDistinct(t *testing.T) {
	sentinels := []struct {
		name string
		err  error
	}{
		{name: "ErrInvalidArgument", err: ErrInvalidArgument},
		{name: "ErrUnauthenticated", err: ErrUnauthenticated},
		{name: "ErrNotFound", err: ErrNotFound},
		{name: "ErrUpstreamTimeout", err: ErrUpstreamTimeout},
		{name: "ErrUnavailable", err: ErrUnavailable},
		{name: "ErrUpstream", err: ErrUpstream},
	}
	for i, current := range sentinels {
		if current.err == nil {
			t.Errorf("%s is nil", current.name)
			continue
		}
		if !errors.Is(current.err, current.err) {
			t.Errorf("errors.Is(%s, %s) = false, want true", current.name, current.name)
		}
		wrapped := fmt.Errorf("openviking: search: %w", current.err)
		if !errors.Is(wrapped, current.err) {
			t.Errorf("wrapped %s lost errors.Is classification", current.name)
		}
		for j, other := range sentinels {
			if i == j {
				continue
			}
			if errors.Is(current.err, other.err) {
				t.Errorf("%s matches %s; sentinel classes must remain distinct", current.name, other.name)
			}
		}
	}
}

func TestUpstreamTimeoutErrorChain(t *testing.T) {
	if !errors.Is(ErrUpstreamTimeout, ErrUpstreamTimeout) {
		t.Fatal("ErrUpstreamTimeout must match itself")
	}
	if !errors.Is(ErrUpstreamTimeout, context.DeadlineExceeded) {
		t.Fatal("ErrUpstreamTimeout must wrap context.DeadlineExceeded")
	}
	if errors.Is(ErrUpstreamTimeout, context.Canceled) {
		t.Fatal("ErrUpstreamTimeout must not match context.Canceled")
	}
	if errors.Is(context.DeadlineExceeded, ErrUpstreamTimeout) {
		t.Fatal("errors.Is must not classify a bare context.DeadlineExceeded as ErrUpstreamTimeout in reverse")
	}

	wrapped := fmt.Errorf("openviking: search: %w", ErrUpstreamTimeout)
	if !errors.Is(wrapped, ErrUpstreamTimeout) {
		t.Fatal("wrapped timeout lost ErrUpstreamTimeout classification")
	}
	if !errors.Is(wrapped, context.DeadlineExceeded) {
		t.Fatal("wrapped timeout lost context.DeadlineExceeded classification")
	}
	message := wrapped.Error()
	if !strings.Contains(message, "upstream timeout") || !strings.Contains(message, context.DeadlineExceeded.Error()) {
		t.Fatalf("timeout message = %q, want upstream timeout and deadline details", message)
	}
}

func TestContextErrorClassification(t *testing.T) {
	t.Run("nil context", func(t *testing.T) {
		err := contextError(nil, "search")
		if !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("contextError(nil) = %v, want ErrInvalidArgument", err)
		}
		if errors.Is(err, ErrUpstreamTimeout) || errors.Is(err, context.Canceled) {
			t.Fatalf("contextError(nil) = %v misclassified as timeout/canceled", err)
		}
	})

	t.Run("active context", func(t *testing.T) {
		if err := contextError(context.Background(), "search"); err != nil {
			t.Fatalf("contextError(background) = %v, want nil", err)
		}
	})

	t.Run("canceled context passes through", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		err := contextError(ctx, "lookup")
		if err != context.Canceled || !errors.Is(err, context.Canceled) {
			t.Fatalf("contextError(canceled) = %v, want bare context.Canceled", err)
		}
		if errors.Is(err, ErrUpstreamTimeout) || errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("contextError(canceled) = %v, must not map to package sentinel", err)
		}
	})

	t.Run("deadline exceeded maps to timeout chain", func(t *testing.T) {
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancel()
		err := contextError(ctx, "lookup")
		if !errors.Is(err, ErrUpstreamTimeout) {
			t.Fatalf("contextError(deadline) = %v, want ErrUpstreamTimeout", err)
		}
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("contextError(deadline) = %v, want context.DeadlineExceeded chain", err)
		}
		if errors.Is(err, context.Canceled) {
			t.Fatalf("contextError(deadline) = %v, must not match context.Canceled", err)
		}
		if !strings.Contains(err.Error(), "lookup") {
			t.Fatalf("contextError(deadline) = %q, want operation context", err)
		}
	})
}

func TestSentinelErrorsDoNotContainVendorOrCredentialDetails(t *testing.T) {
	for _, err := range []error{ErrInvalidArgument, ErrUnauthenticated, ErrNotFound, ErrUpstreamTimeout, ErrUnavailable, ErrUpstream} {
		message := strings.ToLower(err.Error())
		for _, forbidden := range []string{"://", "viking://", "api_key", "apikey", "authorization", "bearer", "baseurl", "password"} {
			if strings.Contains(message, forbidden) {
				t.Errorf("sentinel error %q contains forbidden detail %q", err, forbidden)
			}
		}
	}
}
