package knowledge

import (
	"encoding/json"
	"time"
)

// KnowledgeType 表示知识条目的类型。
type KnowledgeType string

const (
	KnowledgeTypeHero         KnowledgeType = "hero"
	KnowledgeTypeHeroCombo    KnowledgeType = "hero_combo"
	KnowledgeTypeTeamComp     KnowledgeType = "team_comp"
	KnowledgeTypeMatchupScene KnowledgeType = "matchup_scene"
	KnowledgeTypeGameplay     KnowledgeType = "gameplay_guide"
)

// KnowledgeStatus 表示知识条目的生命周期状态。
type KnowledgeStatus string

const (
	KnowledgeStatusDraft         KnowledgeStatus = "draft"
	KnowledgeStatusPendingReview KnowledgeStatus = "pending_review"
	KnowledgeStatusPublished     KnowledgeStatus = "published"
	KnowledgeStatusExpired       KnowledgeStatus = "expired"
	KnowledgeStatusOffline       KnowledgeStatus = "offline"
)

// KnowledgeSource 表示知识内容的来源。
type KnowledgeSource struct {
	Name string `json:"name"`
	URL  string `json:"url,omitempty"`
}

// KnowledgeItem 表示一条知识记录的通用结构。
// Content 用于承载不同知识类型各自的结构化正文。
type KnowledgeItem struct {
	KnowledgeID  string          `json:"knowledge_id"`
	Title        string          `json:"title"`
	Type         KnowledgeType   `json:"type"`
	Summary      string          `json:"summary"`
	Content      json.RawMessage `json:"content"`
	Source       KnowledgeSource `json:"source"`
	GameVersions []string        `json:"game_versions"`
	Revision     int             `json:"revision"`
	Status       KnowledgeStatus `json:"status"`
	UpdatedAt    time.Time       `json:"updated_at"`
}
