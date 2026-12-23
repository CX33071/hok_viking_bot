package openviking

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shensiying/hok_viking_bot/server/internal/auth"
)

const expectedK001Content = "这是一条仅供项目第一阶段接口联调使用的测试数据。\n\n### 备注\n- 本条内容为测试占位数据，不应作为实际游戏攻略使用。"

func newTestRetriever(t *testing.T, opts FixedOptions) *FixedRetriever {
	t.Helper()
	r, err := NewFixedRetriever(opts)
	if err != nil {
		t.Fatalf("NewFixedRetriever() error = %v", err)
	}
	return r
}

func mustSearch(t *testing.T, r *FixedRetriever, ctx context.Context, req SearchRequest) []Evidence {
	t.Helper()
	evidences, err := r.Search(ctx, req)
	if err != nil {
		t.Fatalf("Search(%+v) error = %v", req, err)
	}
	if evidences == nil {
		t.Fatalf("Search(%+v) returned a nil slice, want non-nil slice", req)
	}
	return evidences
}

func evidenceIDs(evidences []Evidence) []string {
	ids := make([]string, 0, len(evidences))
	for _, evidence := range evidences {
		ids = append(ids, evidence.KnowledgeID)
	}
	return ids
}

func k001Evidence() Evidence {
	return Evidence{
		KnowledgeID: "k001",
		Title:       "测试用：李白英雄玩法",
		Content:     expectedK001Content,
		GameVersion: "TEST_VERSION",
		Revision:    1,
		Type:        "hero",
		Summary:     "用于验证知识搜索、详情查询和 AI 引用的数据，不代表真实攻略。",
		Source:      &Source{Name: "项目第一阶段测试数据"},
		Score:       2.0,
	}
}

func makeManyRecords(count int) []KnowledgeRecord {
	records := make([]KnowledgeRecord, 0, count)
	for i := 1; i <= count; i++ {
		records = append(records, KnowledgeRecord{
			KnowledgeID:  fmt.Sprintf("k%03d", i),
			Title:        "团战进场",
			Type:         "hero",
			GameVersions: []string{"V1"},
			Revision:     1,
		})
	}
	return records
}

func prefixIDs(ids []string, count int) []string {
	if count > len(ids) {
		count = len(ids)
	}
	return ids[:count]
}

func TestFixedRetrieverHitK001(t *testing.T) {
	r := newTestRetriever(t, FixedOptions{})

	evidences, err := r.Search(context.Background(), SearchRequest{Query: "李白"})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if len(evidences) != 1 {
		t.Fatalf("len(Search()) = %d, want 1: %+v", len(evidences), evidences)
	}
	want := k001Evidence()
	if !reflect.DeepEqual(evidences[0], want) {
		t.Fatalf("Search()[0] = %#v, want %#v", evidences[0], want)
	}
	if evidences[0].Content == "" || !strings.Contains(evidences[0].Content, "测试数据") {
		t.Fatalf("Content = %q, want non-empty text containing 测试数据", evidences[0].Content)
	}
	if strings.Contains(evidences[0].Content, `"skills"`) {
		t.Fatalf("Content = %q, raw JSON keys should not leak into rendered text", evidences[0].Content)
	}
}

func TestFixedRetrieverEmptyResult(t *testing.T) {
	r := newTestRetriever(t, FixedOptions{})

	evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "不存在的知识"})
	if evidences == nil {
		t.Fatal("Search() returned nil slice, want non-nil empty slice")
	}
	if len(evidences) != 0 {
		t.Fatalf("len(Search()) = %d, want 0", len(evidences))
	}
	encoded, err := json.Marshal(evidences)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	if string(encoded) != "[]" {
		t.Fatalf("json.Marshal(empty evidences) = %s, want []", encoded)
	}
}

func TestFixedRetrieverQueryNormalization(t *testing.T) {
	r := newTestRetriever(t, FixedOptions{})
	tests := []struct {
		name      string
		query     string
		wantIDs   []string
		wantScore float64
	}{
		{name: "trim surrounding whitespace", query: "  李白 ", wantIDs: []string{"k001"}, wantScore: 2.0},
		{name: "case-insensitive type match", query: "  HeRo  ", wantIDs: []string{"k001"}, wantScore: 0},
		{name: "type match without title or summary", query: "HERO", wantIDs: []string{"k001"}, wantScore: 0},
		{name: "no implicit pinyin alias", query: "li bai", wantIDs: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: tt.query})
			if got := evidenceIDs(evidences); !reflect.DeepEqual(got, tt.wantIDs) {
				t.Fatalf("IDs = %v, want %v", got, tt.wantIDs)
			}
			if len(evidences) > 0 && evidences[0].Score != tt.wantScore {
				t.Fatalf("Score = %v, want %v", evidences[0].Score, tt.wantScore)
			}
		})
	}
}

func TestFixedRetrieverGameVersionFilter(t *testing.T) {
	r := newTestRetriever(t, FixedOptions{})

	t.Run("matching version", func(t *testing.T) {
		evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "李白", GameVersion: "TEST_VERSION"})
		if got := evidenceIDs(evidences); !reflect.DeepEqual(got, []string{"k001"}) {
			t.Fatalf("IDs = %v, want [k001]", got)
		}
		if evidences[0].GameVersion != "TEST_VERSION" {
			t.Fatalf("GameVersion = %q, want TEST_VERSION", evidences[0].GameVersion)
		}
	})

	t.Run("other version returns empty", func(t *testing.T) {
		evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "李白", GameVersion: "OTHER"})
		if len(evidences) != 0 || evidences == nil {
			t.Fatalf("Search() = %#v, want non-nil empty slice", evidences)
		}
	})

	t.Run("empty version returns default", func(t *testing.T) {
		evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "李白"})
		if len(evidences) != 1 || evidences[0].GameVersion != "TEST_VERSION" {
			t.Fatalf("Search() = %+v, want k001 with default TEST_VERSION", evidences)
		}
	})

	t.Run("version filter is exact", func(t *testing.T) {
		evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "李白", GameVersion: "test_version"})
		if len(evidences) != 0 {
			t.Fatalf("len(Search()) = %d, want 0 for non-exact version", len(evidences))
		}
	})
}

func TestFixedRetrieverDefaultGameVersionSelection(t *testing.T) {
	items := []KnowledgeRecord{
		{KnowledgeID: "k-multi", Title: "版本测试", Type: "hero", GameVersions: []string{"v2", "v1"}, PrimaryGameVersion: "v1"},
		{KnowledgeID: "k-first", Title: "版本测试", Type: "hero", GameVersions: []string{"v3", "v4"}},
		{KnowledgeID: "k-invalid-primary", Title: "版本测试", Type: "hero", GameVersions: []string{"v5"}, PrimaryGameVersion: "missing"},
		{KnowledgeID: "k-no-version", Title: "版本测试", Type: "hero"},
	}
	r := newTestRetriever(t, FixedOptions{Items: items})

	evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "版本测试", TopK: 10})
	want := map[string]string{
		"k-multi":           "v1",
		"k-first":           "v3",
		"k-invalid-primary": "v5",
		"k-no-version":      "",
	}
	if len(evidences) != len(want) {
		t.Fatalf("len(Search()) = %d, want %d", len(evidences), len(want))
	}
	for _, evidence := range evidences {
		if evidence.GameVersion != want[evidence.KnowledgeID] {
			t.Errorf("%s GameVersion = %q, want %q", evidence.KnowledgeID, evidence.GameVersion, want[evidence.KnowledgeID])
		}
	}

	explicit := mustSearch(t, r, context.Background(), SearchRequest{Query: "版本测试", GameVersion: "v2", TopK: 10})
	if got := evidenceIDs(explicit); !reflect.DeepEqual(got, []string{"k-multi"}) {
		t.Fatalf("IDs for v2 = %v, want [k-multi]", got)
	}
	if explicit[0].GameVersion != "v2" {
		t.Fatalf("explicit GameVersion = %q, want v2", explicit[0].GameVersion)
	}
}

func TestFixedRetrieverTopK(t *testing.T) {
	items := makeManyRecords(25)
	allIDs := make([]string, 0, len(items))
	for _, item := range items {
		allIDs = append(allIDs, item.KnowledgeID)
	}
	r := newTestRetriever(t, FixedOptions{Items: items})

	tests := []struct {
		name string
		topK int
		want []string
	}{
		{name: "zero uses default five", topK: 0, want: prefixIDs(allIDs, DefaultTopK)},
		{name: "negative uses default five", topK: -3, want: prefixIDs(allIDs, DefaultTopK)},
		{name: "one truncates", topK: 1, want: prefixIDs(allIDs, 1)},
		{name: "above maximum caps at twenty", topK: 100, want: prefixIDs(allIDs, MaxTopK)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "团战", TopK: tt.topK})
			if got := evidenceIDs(evidences); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("TopK=%d IDs = %v, want %v", tt.topK, got, tt.want)
			}
			for _, evidence := range evidences {
				if evidence.Score != 2.0 {
					t.Fatalf("%s Score = %v, want 2.0", evidence.KnowledgeID, evidence.Score)
				}
			}
		})
	}
}

func TestFixedOptionsTopKOverride(t *testing.T) {
	items := makeManyRecords(25)
	allIDs := make([]string, 0, len(items))
	for _, item := range items {
		allIDs = append(allIDs, item.KnowledgeID)
	}

	tests := []struct {
		name       string
		optionTopK int
		reqTopK    int
		want       []string
	}{
		{name: "default option", optionTopK: 0, reqTopK: 0, want: prefixIDs(allIDs, DefaultTopK)},
		{name: "negative option falls back", optionTopK: -1, reqTopK: 0, want: prefixIDs(allIDs, DefaultTopK)},
		{name: "option overrides default", optionTopK: 3, reqTopK: 0, want: prefixIDs(allIDs, 3)},
		{name: "option caps at max", optionTopK: 100, reqTopK: 0, want: prefixIDs(allIDs, MaxTopK)},
		{name: "explicit request takes precedence over default", optionTopK: 3, reqTopK: 2, want: prefixIDs(allIDs, 2)},
		{name: "explicit request still caps at max", optionTopK: 3, reqTopK: 100, want: prefixIDs(allIDs, MaxTopK)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newTestRetriever(t, FixedOptions{Items: items, TopK: tt.optionTopK})
			evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "团战", TopK: tt.reqTopK})
			if got := evidenceIDs(evidences); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("IDs = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFixedRetrieverFilter(t *testing.T) {
	r := newTestRetriever(t, FixedOptions{})
	tests := []struct {
		name   string
		filter *SearchFilter
		want   []string
	}{
		{name: "nil filter", filter: nil, want: []string{"k001"}},
		{name: "empty filter", filter: &SearchFilter{}, want: []string{"k001"}},
		{name: "matching type", filter: &SearchFilter{Types: []string{"hero"}}, want: []string{"k001"}},
		{name: "type among several", filter: &SearchFilter{Types: []string{"team_comp", "hero"}}, want: []string{"k001"}},
		{name: "non-matching type", filter: &SearchFilter{Types: []string{"team_comp"}}, want: []string{}},
		{name: "type is exact", filter: &SearchFilter{Types: []string{"HERO"}}, want: []string{}},
		{name: "hero id missing on k001", filter: &SearchFilter{HeroID: "h001"}, want: []string{}},
		{name: "matching knowledge id", filter: &SearchFilter{KnowledgeIDs: []string{"k001"}}, want: []string{"k001"}},
		{name: "unknown knowledge id", filter: &SearchFilter{KnowledgeIDs: []string{"k999"}}, want: []string{}},
		{name: "combined conditions are AND", filter: &SearchFilter{HeroID: "h001", Types: []string{"hero"}, KnowledgeIDs: []string{"k001"}}, want: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "李白", Filter: tt.filter})
			if got := evidenceIDs(evidences); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("IDs = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFixedRetrieverHeroIDFilterWithExtensionFields(t *testing.T) {
	items := []KnowledgeRecord{
		{KnowledgeID: "h-multi", Title: "英雄过滤", Type: "hero", HeroIDs: []string{"h001", "h002"}},
		{KnowledgeID: "h-single", Title: "英雄过滤", Type: "hero", HeroID: "h001"},
		{KnowledgeID: "h-other", Title: "英雄过滤", Type: "hero", HeroID: "h003"},
		{KnowledgeID: "h-missing", Title: "英雄过滤", Type: "hero"},
	}
	r := newTestRetriever(t, FixedOptions{Items: items})
	tests := []struct {
		name   string
		heroID string
		want   []string
	}{
		{name: "empty hero id does not filter", heroID: "", want: []string{"h-missing", "h-multi", "h-other", "h-single"}},
		{name: "matches single hero_id and hero_ids", heroID: "h001", want: []string{"h-multi", "h-single"}},
		{name: "matches secondary hero_ids entry", heroID: "h002", want: []string{"h-multi"}},
		{name: "matches another single hero_id", heroID: "h003", want: []string{"h-other"}},
		{name: "missing relation never matches", heroID: "h999", want: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evidences := mustSearch(t, r, context.Background(), SearchRequest{
				Query:  "英雄过滤",
				Filter: &SearchFilter{HeroID: tt.heroID},
			})
			if got := evidenceIDs(evidences); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("IDs = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFixedRetrieverRankingAndScores(t *testing.T) {
	items := []KnowledgeRecord{
		{KnowledgeID: "k-content", Title: "无关标题", Summary: "无关摘要", Type: "hero", Content: json.RawMessage(`{"description":"星辰正文"}`)},
		{KnowledgeID: "k-summary", Title: "无关标题", Summary: "星辰摘要", Type: "hero"},
		{KnowledgeID: "k-title", Title: "星辰标题", Summary: "无关摘要", Type: "hero"},
		{KnowledgeID: "k-a", Title: "星辰副标题", Type: "hero"},
		{KnowledgeID: "k-b", Title: "星辰副标题", Type: "hero"},
		{KnowledgeID: "k-all", Title: "星辰标题", Summary: "星辰摘要", Type: "hero", Content: json.RawMessage(`{"description":"星辰正文"}`)},
	}
	r := newTestRetriever(t, FixedOptions{Items: items})
	req := SearchRequest{Query: "星辰", TopK: 10}

	first := mustSearch(t, r, context.Background(), req)
	wantIDs := []string{"k-all", "k-a", "k-b", "k-title", "k-summary", "k-content"}
	wantScores := []float64{3.5, 2.0, 2.0, 2.0, 1.0, 0.5}
	if got := evidenceIDs(first); !reflect.DeepEqual(got, wantIDs) {
		t.Fatalf("IDs = %v, want %v", got, wantIDs)
	}
	for i, evidence := range first {
		if evidence.Score != wantScores[i] {
			t.Errorf("result[%d] (%s) Score = %v, want %v", i, evidence.KnowledgeID, evidence.Score, wantScores[i])
		}
	}

	second := mustSearch(t, r, context.Background(), req)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("repeated Search() differs:\nfirst  = %#v\nsecond = %#v", first, second)
	}
}

func TestFixedRetrieverKeywordsTagsTypesAndAliases(t *testing.T) {
	items := []KnowledgeRecord{
		{KnowledgeID: "k-key", Title: "条目甲", Type: "hero", Keywords: []string{"星辰关键词"}, GameVersions: []string{"v1"}},
		{KnowledgeID: "k-tag", Title: "条目甲", Type: "hero", Tags: []string{"星辰标签"}, GameVersions: []string{"v1"}},
		{KnowledgeID: "k-type", Title: "条目甲", Type: "shooter", GameVersions: []string{"v1"}},
		{KnowledgeID: "k-plain", Title: "条目甲", Type: "hero", Summary: "普通条目", GameVersions: []string{"v1"}},
	}
	const questionAliasKey = "  英雄甲团战怎么进场？ "
	aliases := map[string][]string{
		questionAliasKey:  {"k-plain", "missing-id"},
		"C-COMBO":         {"k-key"},
		"no-target-alias": {},
		"  ":              {"k-tag"},
	}
	r := newTestRetriever(t, FixedOptions{Items: items, Aliases: aliases})

	t.Run("keywords match without score", func(t *testing.T) {
		evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "星辰关键词"})
		if got := evidenceIDs(evidences); !reflect.DeepEqual(got, []string{"k-key"}) {
			t.Fatalf("IDs = %v, want [k-key]", got)
		}
		if evidences[0].Score != 0 {
			t.Fatalf("Score = %v, want 0", evidences[0].Score)
		}
	})
	t.Run("tags match without score", func(t *testing.T) {
		evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "星辰标签"})
		if got := evidenceIDs(evidences); !reflect.DeepEqual(got, []string{"k-tag"}) {
			t.Fatalf("IDs = %v, want [k-tag]", got)
		}
		if evidences[0].Score != 0 {
			t.Fatalf("Score = %v, want 0", evidences[0].Score)
		}
	})
	t.Run("type only match is case-insensitive", func(t *testing.T) {
		evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "SHOOTER"})
		if got := evidenceIDs(evidences); !reflect.DeepEqual(got, []string{"k-type"}) {
			t.Fatalf("IDs = %v, want [k-type]", got)
		}
		if evidences[0].Score != 0 {
			t.Fatalf("Score = %v, want 0", evidences[0].Score)
		}
	})
	t.Run("alias maps question to target", func(t *testing.T) {
		evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "英雄甲团战怎么进场？"})
		if got := evidenceIDs(evidences); !reflect.DeepEqual(got, []string{"k-plain"}) {
			t.Fatalf("IDs = %v, want [k-plain]", got)
		}
		if evidences[0].Score != 0 {
			t.Fatalf("Score = %v, want 0", evidences[0].Score)
		}
	})
	t.Run("query containing alias hits target", func(t *testing.T) {
		evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "请问英雄甲团战怎么进场？"})
		if got := evidenceIDs(evidences); !reflect.DeepEqual(got, []string{"k-plain"}) {
			t.Fatalf("IDs = %v, want [k-plain]", got)
		}
	})
	t.Run("alias keys and ids are normalized", func(t *testing.T) {
		evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "  c-combo "})
		if got := evidenceIDs(evidences); !reflect.DeepEqual(got, []string{"k-key"}) {
			t.Fatalf("IDs = %v, want [k-key]", got)
		}
	})
	t.Run("alias does not match shorter unrelated phrase", func(t *testing.T) {
		evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "英雄甲"})
		if len(evidences) != 0 {
			t.Fatalf("IDs = %v, want empty", evidenceIDs(evidences))
		}
	})
	t.Run("alias targets still obey filters", func(t *testing.T) {
		evidences := mustSearch(t, r, context.Background(), SearchRequest{
			Query:       "英雄甲团战怎么进场？",
			GameVersion: "v2",
			Filter:      &SearchFilter{Types: []string{"hero"}, KnowledgeIDs: []string{"k-plain"}},
		})
		if len(evidences) != 0 {
			t.Fatalf("IDs = %v, want empty when version filter excludes target", evidenceIDs(evidences))
		}
		evidences = mustSearch(t, r, context.Background(), SearchRequest{
			Query:       "英雄甲团战怎么进场？",
			GameVersion: "v1",
			Filter:      &SearchFilter{Types: []string{"hero"}, KnowledgeIDs: []string{"k-plain"}},
		})
		if got := evidenceIDs(evidences); !reflect.DeepEqual(got, []string{"k-plain"}) {
			t.Fatalf("IDs = %v, want [k-plain] when filters match", got)
		}
	})

	// 构造后修改调用方的别名映射不得影响已构建的检索器。
	aliases[questionAliasKey][0] = "k-tag"
	aliases["新别名"] = []string{"k-type"}
	evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "英雄甲团战怎么进场？"})
	if got := evidenceIDs(evidences); !reflect.DeepEqual(got, []string{"k-plain"}) {
		t.Fatalf("IDs after caller mutated aliases = %v, want [k-plain]", got)
	}
	if got := evidenceIDs(mustSearch(t, r, context.Background(), SearchRequest{Query: "新别名"})); len(got) != 0 {
		t.Fatalf("IDs after caller added alias = %v, want empty", got)
	}
}

func TestFixedRetrieverDoesNotFilterByStatus(t *testing.T) {
	items := []KnowledgeRecord{
		{KnowledgeID: "k-draft", Title: "状态测试", Status: "draft"},
		{KnowledgeID: "k-offline", Title: "状态测试", Status: "offline"},
	}
	r := newTestRetriever(t, FixedOptions{Items: items})
	evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "状态测试"})
	want := []string{"k-draft", "k-offline"}
	if got := evidenceIDs(evidences); !reflect.DeepEqual(got, want) {
		t.Fatalf("IDs = %v, want %v (fixed implementation deliberately ignores status)", got, want)
	}
}

func TestFixedRetrieverResultCopyIsolation(t *testing.T) {
	r := newTestRetriever(t, FixedOptions{})
	first := mustSearch(t, r, context.Background(), SearchRequest{Query: "李白"})
	second := mustSearch(t, r, context.Background(), SearchRequest{Query: "李白"})
	if first[0].Source == second[0].Source {
		t.Fatal("two Search calls share the same Source pointer")
	}
	if first[0].Source == nil {
		t.Fatal("Source is nil, want source for k001")
	}

	first[0].Title = "被调用方修改"
	first[0].Content = "被调用方修改"
	first[0].Score = 99
	first[0].Source.Name = "被调用方修改"
	first[0].Source.URL = "https://example.invalid"
	first[0] = Evidence{}

	third := mustSearch(t, r, context.Background(), SearchRequest{Query: "李白"})
	want := k001Evidence()
	if !reflect.DeepEqual(third, []Evidence{want}) {
		t.Fatalf("Search() after mutating previous result = %#v, want %#v", third, []Evidence{want})
	}
}

func TestFixedRetrieverDoesNotRetainCallerSlices(t *testing.T) {
	items := []KnowledgeRecord{{
		KnowledgeID:  "k-snapshot",
		Title:        "旧标题",
		Summary:      "旧摘要",
		Type:         "hero",
		Keywords:     []string{"旧关键词"},
		Tags:         []string{"旧标签"},
		HeroIDs:      []string{"old-hero"},
		GameVersions: []string{"v1"},
		Source:       Source{Name: "旧来源", URL: "https://old.example.invalid"},
	}}
	r := newTestRetriever(t, FixedOptions{Items: items})

	items[0].Title = "新标题"
	items[0].Keywords[0] = "新关键词"
	items[0].Tags[0] = "新标签"
	items[0].HeroIDs[0] = "new-hero"
	items[0].GameVersions[0] = "v2"
	items[0].Source.Name = "新来源"

	old := mustSearch(t, r, context.Background(), SearchRequest{Query: "旧标题", GameVersion: "v1"})
	if len(old) != 1 {
		t.Fatalf("old snapshot not retained: %+v", old)
	}
	if old[0].Source == nil || old[0].Source.Name != "旧来源" || old[0].GameVersion != "v1" {
		t.Fatalf("snapshot fields changed after caller mutation: %+v", old[0])
	}
	if got := mustSearch(t, r, context.Background(), SearchRequest{Query: "新标题"}); len(got) != 0 {
		t.Fatalf("new title unexpectedly present: %v", evidenceIDs(got))
	}
	if got := mustSearch(t, r, context.Background(), SearchRequest{Query: "旧关键词"}); len(got) != 1 {
		t.Fatalf("old keyword snapshot missing: %v", evidenceIDs(got))
	}
	if got := mustSearch(t, r, context.Background(), SearchRequest{Query: "新关键词"}); len(got) != 0 {
		t.Fatalf("new keyword unexpectedly present: %v", evidenceIDs(got))
	}
	if got := mustSearch(t, r, context.Background(), SearchRequest{Query: "旧标题", Filter: &SearchFilter{HeroID: "old-hero"}}); len(got) != 1 {
		t.Fatalf("old hero relation snapshot missing: %v", evidenceIDs(got))
	}
	if got := mustSearch(t, r, context.Background(), SearchRequest{Query: "旧标题", Filter: &SearchFilter{HeroID: "new-hero"}}); len(got) != 0 {
		t.Fatalf("new hero relation unexpectedly present: %v", evidenceIDs(got))
	}
}

func TestFixedRetrieverEmptySourceBecomesNil(t *testing.T) {
	items := []KnowledgeRecord{{KnowledgeID: "k-nosource", Title: "无来源条目", Source: Source{URL: "https://example.invalid/only-url"}}}
	r := newTestRetriever(t, FixedOptions{Items: items})
	evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "无来源条目"})
	if len(evidences) != 1 {
		t.Fatalf("len(Search()) = %d, want 1", len(evidences))
	}
	if evidences[0].Source != nil {
		t.Fatalf("Source = %#v, want nil when source.name is empty", evidences[0].Source)
	}
}

func TestFixedRetrieverInvalidArgumentsAndNilContext(t *testing.T) {
	r := newTestRetriever(t, FixedOptions{})
	for _, query := range []string{"", "   ", "\t\n"} {
		evidences, err := r.Search(context.Background(), SearchRequest{Query: query})
		if !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("Search(query=%q) error = %v, want ErrInvalidArgument", query, err)
		}
		if evidences != nil {
			t.Errorf("Search(query=%q) evidences = %#v, want nil on error", query, evidences)
		}
	}

	evidences, err := r.Search(nil, SearchRequest{Query: "李白"})
	if !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("Search(nil, valid query) error = %v, want ErrInvalidArgument", err)
	}
	if evidences != nil {
		t.Fatalf("Search(nil, valid query) returned %#v, want nil", evidences)
	}

	var nilRetriever *FixedRetriever
	evidences, err = nilRetriever.Search(context.Background(), SearchRequest{Query: "李白"})
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("nil retriever error = %v, want ErrUnavailable", err)
	}
	if evidences != nil {
		t.Fatalf("nil retriever returned %#v, want nil", evidences)
	}
}

func TestFixedRetrieverContextCanceled(t *testing.T) {
	r := newTestRetriever(t, FixedOptions{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	evidences, err := r.Search(ctx, SearchRequest{Query: "李白"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Search(canceled) error = %v, want context.Canceled", err)
	}
	if err == ErrUpstreamTimeout || errors.Is(err, ErrUpstreamTimeout) {
		t.Fatalf("Search(canceled) error = %v, must not be ErrUpstreamTimeout", err)
	}
	if evidences != nil {
		t.Fatalf("Search(canceled) returned %#v, want nil slice", evidences)
	}
}

func TestFixedRetrieverContextDeadlineExceeded(t *testing.T) {
	r := newTestRetriever(t, FixedOptions{})
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	<-ctx.Done()

	evidences, err := r.Search(ctx, SearchRequest{Query: "李白"})
	if err == nil {
		t.Fatal("Search(deadline exceeded) error = nil, want timeout error")
	}
	if !errors.Is(err, ErrUpstreamTimeout) {
		t.Errorf("Search(deadline exceeded) error = %v, want errors.Is(err, ErrUpstreamTimeout)", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Search(deadline exceeded) error = %v, want errors.Is(err, context.DeadlineExceeded)", err)
	}
	if errors.Is(err, context.Canceled) {
		t.Errorf("Search(deadline exceeded) error = %v, must not classify as canceled", err)
	}
	if evidences != nil {
		t.Fatalf("Search(deadline exceeded) returned %#v, want nil slice", evidences)
	}
}

func TestFixedRetrieverSearchDoesNotRequireOrFilterIdentity(t *testing.T) {
	r := newTestRetriever(t, FixedOptions{})
	anonymous := mustSearch(t, r, context.Background(), SearchRequest{Query: "李白"})
	authenticatedCtx := auth.WithCurrentUser(context.Background(), auth.User{ID: "user-1", Role: "player"})
	authenticated := mustSearch(t, r, authenticatedCtx, SearchRequest{Query: "李白"})
	if !reflect.DeepEqual(anonymous, authenticated) {
		t.Fatalf("Search() differs by identity:\nanonymous    = %#v\nauthenticated = %#v", anonymous, authenticated)
	}
}

func TestFixedRetrieverConcurrentSearch(t *testing.T) {
	t.Parallel()
	r := newTestRetriever(t, FixedOptions{})
	const (
		workers    = 16
		iterations = 100
	)
	var wg sync.WaitGroup
	errCh := make(chan error, workers)
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < iterations; i++ {
				if (worker+i)%2 == 0 {
					evidences, err := r.Search(context.Background(), SearchRequest{Query: "李白", GameVersion: "TEST_VERSION", TopK: 3})
					if err != nil {
						errCh <- fmt.Errorf("worker %d hit search: %w", worker, err)
						return
					}
					if len(evidences) != 1 || evidences[0].KnowledgeID != "k001" || evidences[0].Source == nil {
						errCh <- fmt.Errorf("worker %d unexpected hit: %#v", worker, evidences)
						return
					}
				} else {
					evidences, err := r.Search(context.Background(), SearchRequest{Query: "不存在的知识"})
					if err != nil {
						errCh <- fmt.Errorf("worker %d empty search: %w", worker, err)
						return
					}
					if evidences == nil || len(evidences) != 0 {
						errCh <- fmt.Errorf("worker %d unexpected empty result: %#v", worker, evidences)
						return
					}
				}
			}
		}(worker)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}
}

func TestNewFixedRetrieverOptions(t *testing.T) {
	t.Run("explicit items override data path", func(t *testing.T) {
		r := newTestRetriever(t, FixedOptions{
			DataPath: filepath.Join(t.TempDir(), "missing.json"),
			Items:    []KnowledgeRecord{{KnowledgeID: "x1", Title: "注入条目", Type: "hero"}},
		})
		evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "注入条目"})
		if got := evidenceIDs(evidences); !reflect.DeepEqual(got, []string{"x1"}) {
			t.Fatalf("IDs = %v, want [x1]", got)
		}
	})

	t.Run("explicit empty items are allowed", func(t *testing.T) {
		r := newTestRetriever(t, FixedOptions{Items: []KnowledgeRecord{}})
		evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "李白"})
		if evidences == nil || len(evidences) != 0 {
			t.Fatalf("Search() = %#v, want non-nil empty slice", evidences)
		}
	})

	t.Run("loads an object from custom path", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "object.json")
		data := []byte(`{"knowledge_id":"x2","title":"对象条目","type":"hero","content":{"description":"对象正文"},"game_versions":["V2"],"revision":2}`)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}
		r := newTestRetriever(t, FixedOptions{DataPath: path})
		evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "对象正文"})
		if len(evidences) != 1 || evidences[0].KnowledgeID != "x2" || evidences[0].GameVersion != "V2" || evidences[0].Revision != 2 {
			t.Fatalf("Search() = %+v", evidences)
		}
		if evidences[0].Score != 0.5 {
			t.Fatalf("Score = %v, want 0.5 for content-only hit", evidences[0].Score)
		}
	})

	t.Run("loads an array from custom path", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "array.json")
		data := []byte(`[
			{"knowledge_id":"x3","title":"数组条目一","type":"hero","game_versions":["V3"]},
			{"knowledge_id":"x4","title":"数组条目二","type":"team_comp","game_versions":["V3"]}
		]`)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}
		r := newTestRetriever(t, FixedOptions{DataPath: path})
		evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "数组条目"})
		if got := evidenceIDs(evidences); !reflect.DeepEqual(got, []string{"x3", "x4"}) {
			t.Fatalf("IDs = %v, want [x3 x4]", got)
		}
	})

	t.Run("empty array file is an explicit zero dataset", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "empty-array.json")
		if err := os.WriteFile(path, []byte("[]"), 0o600); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}
		r := newTestRetriever(t, FixedOptions{DataPath: path})
		evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "李白"})
		if evidences == nil || len(evidences) != 0 {
			t.Fatalf("Search() = %#v, want non-nil empty slice for valid empty dataset", evidences)
		}
	})

	t.Run("missing path returns error", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "does-not-exist.json")
		r, err := NewFixedRetriever(FixedOptions{DataPath: path})
		if err == nil {
			t.Fatalf("NewFixedRetriever() = %#v, nil; want error for %s", r, path)
		}
		if !strings.Contains(err.Error(), "does-not-exist.json") {
			t.Errorf("error = %q, want path hint", err)
		}
		for _, sentinel := range []error{ErrInvalidArgument, ErrUnauthenticated, ErrNotFound, ErrUpstreamTimeout, ErrUnavailable, ErrUpstream} {
			if errors.Is(err, sentinel) {
				t.Errorf("constructor error = %v unexpectedly matches runtime sentinel %v", err, sentinel)
			}
		}
	})

	for _, tt := range []struct {
		name string
		data string
		want string
	}{
		{name: "malformed json", data: "{"},
		{name: "empty file", data: " \n\t"},
		{name: "scalar root", data: `"text"`},
		{name: "null root", data: "null"},
		{name: "missing knowledge_id", data: `{"title":"只有标题"}`, want: "missing required field knowledge_id"},
		{name: "missing title", data: `{"knowledge_id":"k-no-title"}`, want: "missing required field title"},
		{name: "blank title", data: `{"knowledge_id":"k-blank-title","title":"  "}`, want: "missing required field title"},
	} {
		t.Run(tt.name+" returns error", func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "bad.json")
			if err := os.WriteFile(path, []byte(tt.data), 0o600); err != nil {
				t.Fatalf("WriteFile() error = %v", err)
			}
			r, err := NewFixedRetriever(FixedOptions{DataPath: path})
			if err == nil {
				t.Fatalf("NewFixedRetriever() = %#v, nil; want decode error", r)
			}
			if tt.want != "" && !strings.Contains(err.Error(), tt.want) {
				t.Errorf("NewFixedRetriever() error = %q, want hint %q", err, tt.want)
			}
		})
	}
}

func TestFixedRetrieverExplicitDataPathFromServerRoot(t *testing.T) {
	t.Chdir(filepath.Join("..", ".."))
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}
	if filepath.Base(wd) != "server" {
		t.Fatalf("test working directory = %s, want server root", wd)
	}

	r, err := NewFixedRetriever(FixedOptions{DataPath: "testdata/knowledge/knowledge.json"})
	if err != nil {
		t.Fatalf("NewFixedRetriever(explicit server-relative DataPath) error = %v", err)
	}
	hits := mustSearch(t, r, context.Background(), SearchRequest{
		Query:       "李白",
		GameVersion: "TEST_VERSION",
		TopK:        3,
	})
	if len(hits) != 1 {
		t.Fatalf("query 李白 returned %d hits, want 1", len(hits))
	}
	hit := hits[0]
	if hit.KnowledgeID != "k001" || hit.GameVersion != "TEST_VERSION" || hit.Revision != 1 {
		t.Fatalf("query 李白 hit = %+v, want k001/TEST_VERSION/revision 1", hit)
	}
	if hit.Content == "" || !strings.Contains(hit.Content, "测试数据") {
		t.Fatalf("query 李白 hit.Content = %q, want rendered D test content", hit.Content)
	}

	empty := mustSearch(t, r, context.Background(), SearchRequest{Query: "不存在的知识"})
	if empty == nil || len(empty) != 0 {
		t.Fatalf("no-match query returned %#v, want non-nil empty slice", empty)
	}
	encoded, err := json.Marshal(empty)
	if err != nil {
		t.Fatalf("json.Marshal(empty) error = %v", err)
	}
	if string(encoded) != "[]" {
		t.Fatalf("json.Marshal(empty) = %s, want []", encoded)
	}
	t.Logf("cwd=%s; DataPath=testdata/knowledge/knowledge.json; query=李白 -> id=%s game_version=%s revision=%d; query=不存在的知识 -> len=%d json=%s",
		filepath.Base(wd), hit.KnowledgeID, hit.GameVersion, hit.Revision, len(empty), encoded)
}

func TestNewFixedRetrieverRejectsMiswrappedKnowledgeExamples(t *testing.T) {
	t.Chdir(filepath.Join("..", ".."))
	for _, tt := range []struct {
		name string
		path string
	}{
		{name: "knowledge detail API wrapper", path: "../docs/api/examples/knowledge-detail.json"},
		{name: "knowledge search API wrapper", path: "../docs/api/examples/knowledge-search.json"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, err := NewFixedRetriever(FixedOptions{DataPath: tt.path})
			if err == nil {
				t.Fatalf("NewFixedRetriever(%q) = %#v, nil; want validation error for wrapped API response", tt.path, r)
			}
			if r != nil {
				t.Fatalf("NewFixedRetriever(%q) returned non-nil retriever on error", tt.path)
			}
			for _, want := range []string{"validate fixed knowledge data", "missing required field knowledge_id"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %q, want hint %q", err, want)
				}
			}
		})
	}
}

func TestKnowledgeJSONFieldAlignmentWithD(t *testing.T) {
	data, err := os.ReadFile(defaultKnowledgeDataPath)
	if err != nil {
		abs, _ := filepath.Abs(defaultKnowledgeDataPath)
		t.Fatalf("读取 D 的统一测试数据失败（期望路径 %s）: %v", abs, err)
	}
	var record KnowledgeRecord
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatalf("解析 D 的统一测试数据失败: %v", err)
	}

	checks := []struct {
		name string
		got  any
		want any
	}{
		{name: "knowledge_id", got: record.KnowledgeID, want: "k001"},
		{name: "title", got: record.Title, want: "测试用：李白英雄玩法"},
		{name: "type", got: record.Type, want: "hero"},
		{name: "summary", got: record.Summary, want: "用于验证知识搜索、详情查询和 AI 引用的数据，不代表真实攻略。"},
		{name: "source.name", got: record.Source.Name, want: "项目第一阶段测试数据"},
		{name: "game_versions", got: record.GameVersions, want: []string{"TEST_VERSION"}},
		{name: "revision", got: record.Revision, want: 1},
		{name: "status", got: record.Status, want: "draft"},
	}
	for _, check := range checks {
		if !reflect.DeepEqual(check.got, check.want) {
			t.Errorf("%s = %#v, want %#v", check.name, check.got, check.want)
		}
	}
	for name, value := range map[string]string{
		"knowledge_id": record.KnowledgeID,
		"title":        record.Title,
		"type":         record.Type,
		"summary":      record.Summary,
		"source.name":  record.Source.Name,
		"status":       record.Status,
	} {
		if value == "" {
			t.Errorf("%s is empty, D model field alignment may have drifted", name)
		}
	}
	if len(record.Content) == 0 {
		t.Error("content is empty, D model field alignment may have drifted")
	}
	if record.UpdatedAt.IsZero() {
		t.Error("updated_at is zero, D model field alignment may have drifted")
	}
}

func TestRenderContent(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "k001 test data", raw: `{
			"description": "这是一条仅供项目第一阶段接口联调使用的测试数据。",
			"skills": [],
			"gameplay": [],
			"notes": ["本条内容为测试占位数据，不应作为实际游戏攻略使用。"]
		}`, want: expectedK001Content},
		{name: "full structured content", raw: `{
			"description": "  对局说明。  ",
			"skills": [
				{"name": "一技能", "description": "位移并造成伤害"},
				{"title": "二技能", "effect": "控制"}
			],
			"gameplay": ["稳健发育", {"name": "团战", "text": "后手进场"}],
			"notes": ["备注一", {"name": "备注二"}]
		}`, want: "对局说明。\n\n### 技能\n- **一技能**：位移并造成伤害\n- **二技能**：控制\n\n### 玩法\n- 稳健发育\n- **团战**：后手进场\n\n### 备注\n- 备注一\n- 备注二"},
		{name: "description only", raw: `{"description":"说明","skills":[],"gameplay":[],"notes":[]}`, want: "说明"},
		{name: "unrecognized object falls back to raw json", raw: "  {\n  \"foo\": \"bar\"\n}\n", want: "{\n  \"foo\": \"bar\"\n}"},
		{name: "empty recognized arrays fall back", raw: `{"skills":[]}`, want: `{"skills":[]}`},
		{name: "json string falls back to raw json", raw: `"纯文本"`, want: `"纯文本"`},
		{name: "array falls back to raw json", raw: `[1,2]`, want: `[1,2]`},
		{name: "null becomes empty", raw: `null`, want: ""},
		{name: "nil becomes empty", raw: ``, want: ""},
		{name: "malformed raw becomes trimmed raw", raw: "  {bad  ", want: "{bad"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := renderContent(json.RawMessage(tt.raw)); got != tt.want {
				t.Fatalf("renderContent() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestJSONEncodingOfEvidence(t *testing.T) {
	r := newTestRetriever(t, FixedOptions{})
	evidences := mustSearch(t, r, context.Background(), SearchRequest{Query: "李白"})
	encoded, err := json.Marshal(evidences)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	if !bytes.Contains(encoded, []byte(`"KnowledgeID":"k001"`)) {
		t.Fatalf("encoded evidence = %s, want KnowledgeID k001", encoded)
	}
	if bytes.Contains(encoded, []byte("URI")) || bytes.Contains(encoded, []byte("viking://")) {
		t.Fatalf("encoded evidence leaks vendor fields: %s", encoded)
	}
}
