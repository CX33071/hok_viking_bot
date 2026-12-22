package knowledge

import (
	"encoding/json"
	"os"
	"testing"
)

func TestLoadKnowledgeSample(t *testing.T) {
	data, err := os.ReadFile("../../testdata/knowledge/knowledge.json")
	if err != nil {
		t.Fatalf("读取测试知识数据失败: %v", err)
	}

	var item KnowledgeItem
	if err := json.Unmarshal(data, &item); err != nil {
		t.Fatalf("解析测试知识数据失败: %v", err)
	}

	if item.KnowledgeID != "K001" {
		t.Errorf("knowledge_id 不正确: got %q", item.KnowledgeID)
	}

	if item.Type != KnowledgeTypeHero {
		t.Errorf("type 不正确: got %q", item.Type)
	}

	if item.Revision != 1 {
		t.Errorf("revision 不正确: got %d", item.Revision)
	}

	if len(item.GameVersions) != 1 ||
		item.GameVersions[0] != "TEST_VERSION" {
		t.Errorf("game_versions 不正确: got %v", item.GameVersions)
	}

	if item.Status != KnowledgeStatusDraft {
		t.Errorf("status 不正确: got %q", item.Status)
	}

	if len(item.Content) == 0 {
		t.Error("content 不应为空")
	}

	if item.Source.Name == "" {
		t.Error("source.name 不应为空")
	}
}
