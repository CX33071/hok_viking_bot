package agent

import (
	"context"
	"errors"
	"testing"
)

const firstQuestion = "英雄甲团战怎么进场？"

func TestLookupContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := New(func(actual context.Context, in AskInput) ([]Citation, error) {
		if actual != ctx || in.Question != firstQuestion || in.SessionID != "s001" {
			t.Fatalf("unexpected lookup: %+v", in)
		}
		cancel()
		return []Citation{{"k001", "测试来源"}}, nil
	})
	got, err := s.Ask(ctx, AskInput{"s001", "  " + firstQuestion + "  "})
	if !errors.Is(err, context.Canceled) || got.AnswerID != "" {
		t.Fatal(got, err)
	}
}

func TestUnrelatedEvidence(t *testing.T) {
	s := New(func(context.Context, AskInput) ([]Citation, error) { return []Citation{{"other", "无关知识"}}, nil })
	got, err := s.Ask(context.Background(), AskInput{"s001", firstQuestion})
	if err != nil || len(got.Citations) != 0 || len(got.Suggestions) != 0 {
		t.Fatal(got, err)
	}
}

func TestRejectBeforeLookup(t *testing.T) {
	s := New(func(context.Context, AskInput) ([]Citation, error) { t.Fatal("unexpected lookup"); return nil, nil })
	for _, in := range []AskInput{{"s001", " \t\n　"}, {"", "hello"}} {
		if _, err := s.Ask(context.Background(), in); !errors.Is(err, ErrInvalidInput) {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Ask(ctx, AskInput{"s1", "hello"}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestNoEvidence(t *testing.T) {
	s := New(func(context.Context, AskInput) ([]Citation, error) { return nil, nil })
	got, err := s.Ask(context.Background(), AskInput{"s2", firstQuestion})
	if err != nil || got.Conclusion == "" || got.SessionID != "s2" || got.Citations == nil || len(got.Citations) != 0 {
		t.Fatal(got, err)
	}
}

func TestInvalidCitation(t *testing.T) {
	_, err := assemble("s1", answerDraft{evidenceIDs: []string{"e999"}}, map[string]Citation{"e1": {"k001", "标题"}})
	if !errors.Is(err, ErrInvalidCitation) {
		t.Fatal(err)
	}
}
