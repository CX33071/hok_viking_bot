// Package agent provides the first-stage question and answer demo.
package agent

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
)

type AskInput struct {
	SessionID string
	Question  string
}

func (in AskInput) valid() bool {
	return strings.TrimSpace(in.SessionID) != "" && strings.TrimSpace(in.Question) != ""
}

type Answer struct {
	SessionID   string     `json:"session_id"`
	AnswerID    string     `json:"answer_id"`
	Conclusion  string     `json:"conclusion"`
	Suggestions []string   `json:"suggestions"`
	Risks       []string   `json:"risks"`
	Citations   []Citation `json:"citations"`
}

type Citation struct {
	KnowledgeID string `json:"knowledge_id"`
	Title       string `json:"title"`
}

var (
	ErrInvalidInput    = errors.New("agent: missing session ID or question")
	ErrInvalidCitation = errors.New("agent: invalid evidence reference")
)

// Lookup is temporary until #5 publishes the retrieval contract.
// Only the public source fields are needed for this fixed-answer demo.
type Lookup func(context.Context, AskInput) ([]Citation, error)

type Service struct {
	lookup Lookup
}

func New(lookup Lookup) *Service {
	return &Service{lookup: lookup}
}

// Ask processes one turn after the caller verifies session ownership.
func (s *Service) Ask(ctx context.Context, in AskInput) (Answer, error) {
	in.Question = strings.TrimSpace(in.Question)
	if !in.valid() {
		return Answer{}, ErrInvalidInput
	}
	if err := ctx.Err(); err != nil {
		return Answer{}, err
	}
	if s.lookup == nil {
		return Answer{}, errors.New("agent: missing lookup")
	}
	sources, err := s.lookup(ctx, in)
	if err != nil {
		return Answer{}, fmt.Errorf("agent: lookup: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return Answer{}, err
	}

	selected := selectDemoEvidence(in.Question, sources)
	draft := fixedDraft(in.Question, len(selected) > 0)
	return assemble(in.SessionID, draft, selected)
}

// Only the demo article supports this canned answer. Ignore unrelated hits.
func selectDemoEvidence(question string, sources []Citation) map[string]Citation {
	if question == "英雄甲团战怎么进场？" {
		for _, src := range sources {
			if src.KnowledgeID == "k001" {
				return map[string]Citation{"e1": src}
			}
		}
	}
	return nil
}

type answerDraft struct {
	conclusion  string
	suggestions []string
	risks       []string
	evidenceIDs []string
}

func fixedDraft(question string, hasEvidence bool) answerDraft {
	if !hasEvidence {
		prompt := "现有资料不足以回答这个问题。请补充英雄和具体局势。"
		if question == "如果我方落后呢？" {
			prompt = "现有资料不足以判断落后时的进场时机。你们是在守塔，还是在争夺资源？"
		}
		return answerDraft{conclusion: prompt, suggestions: []string{}, risks: []string{}}
	}
	return answerDraft{
		conclusion:  "等队友能跟上时再进场。",
		suggestions: []string{"先看队友的位置。", "队友还在赶路时，先等他们靠近。"},
		risks:       []string{"独自进场可能与队友脱节。"},
		evidenceIDs: []string{"e1"},
	}
}

func assemble(sessionID string, draft answerDraft, sources map[string]Citation) (Answer, error) {
	citations := make([]Citation, 0, len(draft.evidenceIDs))
	for _, id := range draft.evidenceIDs {
		source, ok := sources[id]
		if !ok || strings.TrimSpace(source.KnowledgeID) == "" || strings.TrimSpace(source.Title) == "" {
			return Answer{}, ErrInvalidCitation
		}
		citations = append(citations, source)
	}
	return Answer{
		SessionID:   sessionID,
		AnswerID:    rand.Text(),
		Conclusion:  draft.conclusion,
		Suggestions: draft.suggestions,
		Risks:       draft.risks,
		Citations:   citations,
	}, nil
}
