package openviking

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultTopK 是未指定 TopK（或 TopK<=0）时固定检索返回的最大条数。
	DefaultTopK = 5
	// MaxTopK 是单次检索允许的最大条数；更大的 TopK 会被截断到该值。
	MaxTopK = 20

	// defaultKnowledgeDataPath 相对于包目录，仅在 go test/godoc 等包内工作目录下可用。
	// 从 server/ 启动进程时应显式传入 DataPath: "testdata/knowledge/knowledge.json"；
	// 其他工作目录或生产装配应注入 Items，或使用按进程工作目录解析的配置路径。
	defaultKnowledgeDataPath = "../../testdata/knowledge/knowledge.json"

	titleMatchWeight   = 2.0
	summaryMatchWeight = 1.0
	contentMatchWeight = 0.5
)

// KnowledgeRecord 是固定检索使用的知识记录，字段与 D（internal/knowledge）的
// KnowledgeItem JSON 模型对齐。当前保留本包自己的镜像结构而不导入 D 包，以保持
// 适配层独立边界；D 模型变更由字段对齐测试发现。
//
// 除 D 的通用字段外，它兼容以下可选扩展字段：
//   - hero_id / hero_ids：供 SearchFilter.HeroID 精确匹配；
//   - keywords / tags：只参与候选命中判定，不额外加分；
//   - primary_game_version：请求未指定版本时选择默认 Evidence.GameVersion。
//
// Content 保持 D 的原始 JSON；Search 返回前会把其中常见文本字段渲染为可读文本，
// 无法识别时降级为原始 JSON 文本。D 后续新增字段时请同步更新字段对齐测试。
type KnowledgeRecord struct {
	KnowledgeID        string          `json:"knowledge_id"`
	Title              string          `json:"title"`
	Type               string          `json:"type"`
	Summary            string          `json:"summary"`
	Content            json.RawMessage `json:"content"`
	Source             Source          `json:"source"`
	GameVersions       []string        `json:"game_versions"`
	Revision           int             `json:"revision"`
	Status             string          `json:"status"`
	UpdatedAt          time.Time       `json:"updated_at"`
	HeroID             string          `json:"hero_id,omitempty"`
	HeroIDs            []string        `json:"hero_ids,omitempty"`
	Keywords           []string        `json:"keywords,omitempty"`
	Tags               []string        `json:"tags,omitempty"`
	PrimaryGameVersion string          `json:"primary_game_version,omitempty"`
}

// FixedKnowledge 是一组固定知识记录的内存快照。
//
// NewFixedRetriever 会把记录复制并预处理为只读形式，Search 不修改该快照，
// 调用方在构造后修改传入的切片也不会影响检索器。
type FixedKnowledge struct {
	Items []KnowledgeRecord
}

// FixedOptions 配置 FixedRetriever。
type FixedOptions struct {
	// DataPath 为非空时按进程工作目录解析并读取 D 格式的 JSON（单个对象或对象数组）；
	// 从 server/ 启动进程时可用 "testdata/knowledge/knowledge.json"。
	// DataPath 为空且 Items 为 nil 时使用包相对路径
	// "../../testdata/knowledge/knowledge.json"，仅适用于 go test/godoc 的包内工作目录。
	// 从文件加载的记录须含非空 knowledge_id 与 title，避免把 API 包装文档误当知识数据。
	DataPath string
	// Items 是显式注入的固定数据。只要 Items 非 nil（包括空切片），就优先于
	// DataPath 并直接使用内存数据，不访问文件；nil 表示从 DataPath 加载。
	Items []KnowledgeRecord
	// TopK 可选覆盖检索器的默认 TopK；<=0 使用 DefaultTopK，>MaxTopK 截到 MaxTopK。
	// 它只影响 req.TopK<=0 时的默认值，不改变请求中显式 TopK 的截断规则。
	TopK int
	// Now 为未来时间相关测试预留；当前固定实现不使用时间，也不影响排序。
	Now func() time.Time
	// Aliases 是仅用于联调的显式查询别名表，键为别名短语，值为目标 knowledge_id 列表。
	// 请求的归一化查询包含归一化后的键时，对应 ID 会成为候选（仍受版本/Filter 约束）；
	// 分数字段只按真实文本命中的权重计算，别名本身不加分。默认不配置。
	Aliases map[string][]string
}

type fixedRecord struct {
	knowledgeID        string
	title              string
	summary            string
	typeName           string
	renderedContent    string
	titleLower         string
	summaryLower       string
	typeLower          string
	contentLower       string
	keywordsLower      []string
	tagsLower          []string
	gameVersions       []string
	primaryGameVersion string
	revision           int
	heroID             string
	heroIDs            []string
	sourceName         string
	sourceURL          string
}

type aliasMapping struct {
	alias        string
	knowledgeIDs []string
}

type scoredRecord struct {
	record *fixedRecord
	score  float64
}

// FixedRetriever 是基于固定测试数据的 KnowledgeRetriever 实现。
//
// 它不需要服务地址、凭据或网络，只用于接口联调。构造完成后内部数据只读，
// Search 不写共享状态，因此可被多个 goroutine 并发调用。固定检索的匹配、
// 计分、过滤、排序与 TopK 语义见包文档；它不是真实 OpenViking 检索的替代品。
type FixedRetriever struct {
	records     []fixedRecord
	defaultTopK int
	aliases     []aliasMapping
}

var _ KnowledgeRetriever = (*FixedRetriever)(nil)

// NewFixedRetriever 从显式 Items 或 JSON 文件构建固定检索器，返回的检索器
// 不持有调用方可变的切片/映射引用。文件读取、JSON 解码失败，或文件内记录缺少
// 必要字段 knowledge_id/title 时返回错误；Items 是可信内存注入，不执行文件结构校验。
//
// Items 非 nil 时优先使用 Items；否则读取 DataPath，DataPath 为空时读取包相对
// 默认测试数据。调用方若需要空数据集，应传入非 nil 的空切片。
func NewFixedRetriever(opts FixedOptions) (*FixedRetriever, error) {
	var (
		rawItems []KnowledgeRecord
		err      error
	)
	if opts.Items != nil {
		rawItems = opts.Items
	} else {
		path := opts.DataPath
		if path == "" {
			path = defaultKnowledgeDataPath
		}
		rawItems, err = loadFixedKnowledge(path)
		if err != nil {
			return nil, err
		}
	}

	knowledge := FixedKnowledge{Items: rawItems}
	records := make([]fixedRecord, 0, len(knowledge.Items))
	for _, item := range knowledge.Items {
		records = append(records, prepareFixedRecord(item))
	}

	defaultTopK := DefaultTopK
	if opts.TopK > 0 {
		defaultTopK = opts.TopK
		if defaultTopK > MaxTopK {
			defaultTopK = MaxTopK
		}
	}

	return &FixedRetriever{
		records:     records,
		defaultTopK: defaultTopK,
		aliases:     prepareAliases(opts.Aliases),
	}, nil
}

// Search 在固定数据中执行确定性检索。
//
// 校验顺序为：Query 去空白后为空返回 ErrInvalidArgument；nil context 返回
// ErrInvalidArgument 包装错误；已取消的 context 原样返回 context.Canceled；
// 已到期的 context 返回可同时被 ErrUpstreamTimeout 与 context.DeadlineExceeded
// 识别的错误。所有错误路径都返回 nil 切片。
//
// 命中时按 Score 降序、同分按 knowledge_id 升序返回至多 k 条 Evidence；无命中
// 成功时返回非 nil 的空切片（JSON 编码为 []）。每个 Evidence 及其 Source 都是
// 新分配的值，修改返回值不会影响后续检索。Search 不要求身份，也不按身份过滤。
func (r *FixedRetriever) Search(ctx context.Context, req SearchRequest) ([]Evidence, error) {
	if strings.TrimSpace(req.Query) == "" {
		return nil, ErrInvalidArgument
	}
	if err := contextError(ctx, "search"); err != nil {
		return nil, err
	}
	if r == nil {
		return nil, fmt.Errorf("openviking: search: %w: nil retriever", ErrUnavailable)
	}

	query := strings.ToLower(strings.TrimSpace(req.Query))
	aliasTargets := r.aliasTargets(query)

	hits := make([]scoredRecord, 0)
	for i := range r.records {
		record := &r.records[i]
		score, matched := record.match(query)
		if !matched {
			if _, ok := aliasTargets[record.knowledgeID]; !ok {
				continue
			}
		}
		if !record.matchesFilters(req) {
			continue
		}
		hits = append(hits, scoredRecord{record: record, score: score})
	}

	slices.SortStableFunc(hits, func(a, b scoredRecord) int {
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		default:
			return strings.Compare(a.record.knowledgeID, b.record.knowledgeID)
		}
	})

	k := req.TopK
	if k <= 0 {
		k = r.defaultTopK
	}
	if k > MaxTopK {
		k = MaxTopK
	}
	if len(hits) > k {
		hits = hits[:k]
	}

	out := make([]Evidence, 0, len(hits))
	for _, hit := range hits {
		out = append(out, hit.record.evidence(req.GameVersion, hit.score))
	}
	return out, nil
}

func loadFixedKnowledge(path string) ([]KnowledgeRecord, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("openviking: read fixed knowledge data %q: %w", path, err)
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("openviking: decode fixed knowledge data %q: empty file", path)
	}

	var records []KnowledgeRecord
	switch trimmed[0] {
	case '{':
		var record KnowledgeRecord
		if err := json.Unmarshal(trimmed, &record); err != nil {
			return nil, fmt.Errorf("openviking: decode fixed knowledge data %q: %w", path, err)
		}
		records = []KnowledgeRecord{record}
	case '[':
		if err := json.Unmarshal(trimmed, &records); err != nil {
			return nil, fmt.Errorf("openviking: decode fixed knowledge data %q: %w", path, err)
		}
	default:
		return nil, fmt.Errorf("openviking: decode fixed knowledge data %q: expected a JSON object or array", path)
	}
	if err := validateLoadedKnowledge(records); err != nil {
		return nil, fmt.Errorf("openviking: validate fixed knowledge data %q: %w", path, err)
	}
	return records, nil
}

func validateLoadedKnowledge(records []KnowledgeRecord) error {
	for i := range records {
		record := &records[i]
		if strings.TrimSpace(record.KnowledgeID) == "" {
			return fmt.Errorf("record %d: missing required field knowledge_id", i)
		}
		if strings.TrimSpace(record.Title) == "" {
			return fmt.Errorf("record %d (%s): missing required field title", i, record.KnowledgeID)
		}
	}
	return nil
}

func prepareFixedRecord(item KnowledgeRecord) fixedRecord {
	rendered := renderContent(item.Content)
	record := fixedRecord{
		knowledgeID:        item.KnowledgeID,
		title:              item.Title,
		summary:            item.Summary,
		typeName:           item.Type,
		renderedContent:    rendered,
		titleLower:         strings.ToLower(item.Title),
		summaryLower:       strings.ToLower(item.Summary),
		typeLower:          strings.ToLower(item.Type),
		contentLower:       strings.ToLower(rendered),
		gameVersions:       slices.Clone(item.GameVersions),
		primaryGameVersion: item.PrimaryGameVersion,
		revision:           item.Revision,
		heroID:             item.HeroID,
		heroIDs:            slices.Clone(item.HeroIDs),
		sourceName:         item.Source.Name,
		sourceURL:          item.Source.URL,
	}
	record.keywordsLower = lowerNonEmpty(item.Keywords)
	record.tagsLower = lowerNonEmpty(item.Tags)
	return record
}

func lowerNonEmpty(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		normalized := strings.ToLower(strings.TrimSpace(value))
		if normalized != "" {
			out = append(out, normalized)
		}
	}
	return out
}

func prepareAliases(in map[string][]string) []aliasMapping {
	if len(in) == 0 {
		return nil
	}
	out := make([]aliasMapping, 0, len(in))
	for rawAlias, rawIDs := range in {
		alias := strings.ToLower(strings.TrimSpace(rawAlias))
		if alias == "" {
			continue
		}
		ids := make([]string, 0, len(rawIDs))
		for _, rawID := range rawIDs {
			id := strings.TrimSpace(rawID)
			if id != "" {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			continue
		}
		out = append(out, aliasMapping{alias: alias, knowledgeIDs: ids})
	}
	slices.SortFunc(out, func(a, b aliasMapping) int {
		return strings.Compare(a.alias, b.alias)
	})
	return out
}

func (r *FixedRetriever) aliasTargets(query string) map[string]struct{} {
	if len(r.aliases) == 0 {
		return nil
	}
	var targets map[string]struct{}
	for _, entry := range r.aliases {
		if !strings.Contains(query, entry.alias) {
			continue
		}
		if targets == nil {
			targets = make(map[string]struct{})
		}
		for _, id := range entry.knowledgeIDs {
			targets[id] = struct{}{}
		}
	}
	return targets
}

// match 返回是否命中以及按字段计算的相关性分数。标题、摘要、正文、类型与
// keywords/tags 都参与候选判定，但只有标题/摘要/正文贡献分数。
func (r *fixedRecord) match(query string) (float64, bool) {
	var score float64
	if strings.Contains(r.titleLower, query) {
		score += titleMatchWeight
	}
	if strings.Contains(r.summaryLower, query) {
		score += summaryMatchWeight
	}
	if strings.Contains(r.contentLower, query) {
		score += contentMatchWeight
	}

	matched := score > 0 || strings.Contains(r.typeLower, query)
	if !matched {
		matched = containsAny(r.keywordsLower, query) || containsAny(r.tagsLower, query)
	}
	return score, matched
}

func containsAny(values []string, query string) bool {
	for _, value := range values {
		if strings.Contains(value, query) {
			return true
		}
	}
	return false
}

func (r *fixedRecord) matchesFilters(req SearchRequest) bool {
	if req.GameVersion != "" && !slices.Contains(r.gameVersions, req.GameVersion) {
		return false
	}
	filter := req.Filter
	if filter == nil {
		return true
	}
	if len(filter.Types) > 0 && !slices.Contains(filter.Types, r.typeName) {
		return false
	}
	if filter.HeroID != "" {
		// D 的当前测试数据没有英雄关联字段，缺失时一律视为不匹配。
		if r.heroID == "" && len(r.heroIDs) == 0 {
			return false
		}
		if r.heroID != filter.HeroID && !slices.Contains(r.heroIDs, filter.HeroID) {
			return false
		}
	}
	if len(filter.KnowledgeIDs) > 0 && !slices.Contains(filter.KnowledgeIDs, r.knowledgeID) {
		return false
	}
	return true
}

func (r *fixedRecord) defaultGameVersion() string {
	if len(r.gameVersions) == 0 {
		return ""
	}
	if r.primaryGameVersion != "" && slices.Contains(r.gameVersions, r.primaryGameVersion) {
		return r.primaryGameVersion
	}
	return r.gameVersions[0]
}

func (r *fixedRecord) evidence(requestedVersion string, score float64) Evidence {
	version := requestedVersion
	if version == "" {
		version = r.defaultGameVersion()
	}
	var source *Source
	if r.sourceName != "" {
		source = &Source{Name: r.sourceName, URL: r.sourceURL}
	}
	return Evidence{
		KnowledgeID: r.knowledgeID,
		Title:       r.title,
		Content:     r.renderedContent,
		GameVersion: version,
		Revision:    r.revision,
		Type:        r.typeName,
		Summary:     r.summary,
		Source:      source,
		Score:       score,
	}
}

// renderContent 把 D 的结构化正文渲染为可读 Markdown 文本。
//
// 识别对象形式的 description（字符串）、skills、gameplay、notes（字符串或条目
// 数组）；空数组自动跳过。条目对象优先取 name/title 与
// description/content/summary/effect/text，无法提取文本时回退为紧凑 JSON。
// 根值不是可识别对象、或没有任何可提取文本时，降级为去除首尾空白的原始 JSON。
// 对于 D 的 k001，结果是一段说明加“### 备注”与一条无序列表。
func renderContent(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &fields); err != nil || fields == nil {
		return string(trimmed)
	}

	parts := make([]string, 0, 4)
	if rawDescription, ok := fields["description"]; ok {
		var description string
		if err := json.Unmarshal(rawDescription, &description); err == nil {
			if description = strings.TrimSpace(description); description != "" {
				parts = append(parts, description)
			}
		}
	}
	sections := []struct {
		key     string
		heading string
	}{
		{key: "skills", heading: "技能"},
		{key: "gameplay", heading: "玩法"},
		{key: "notes", heading: "备注"},
	}
	for _, section := range sections {
		rawItems, ok := fields[section.key]
		if !ok {
			continue
		}
		items := renderContentItems(rawItems)
		if len(items) == 0 {
			continue
		}
		var b strings.Builder
		b.WriteString("### ")
		b.WriteString(section.heading)
		for _, item := range items {
			b.WriteString("\n- ")
			b.WriteString(item)
		}
		parts = append(parts, b.String())
	}
	if len(parts) == 0 {
		return string(trimmed)
	}
	return strings.Join(parts, "\n\n")
}

func renderContentItems(raw json.RawMessage) []string {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil
	}
	switch v := value.(type) {
	case string:
		if text := strings.TrimSpace(v); text != "" {
			return []string{text}
		}
	case []any:
		out := make([]string, 0, len(v))
		for _, elem := range v {
			if text := renderContentItem(elem); text != "" {
				out = append(out, text)
			}
		}
		return out
	case map[string]any:
		if text := renderContentItem(v); text != "" {
			return []string{text}
		}
	}
	return nil
}

func renderContentItem(value any) string {
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v)
	case json.Number:
		return v.String()
	case bool:
		return strconv.FormatBool(v)
	case float64:
		return strconv.FormatFloat(v, 'g', -1, 64)
	case []any:
		parts := make([]string, 0, len(v))
		for _, elem := range v {
			if text := renderContentItem(elem); text != "" {
				parts = append(parts, text)
			}
		}
		return strings.Join(parts, "；")
	case map[string]any:
		name := firstNonEmptyText(v, "name", "title")
		detail := firstNonEmptyText(v, "description", "content", "summary", "effect", "text")
		switch {
		case name != "" && detail != "":
			return "**" + name + "**：" + detail
		case name != "":
			return name
		case detail != "":
			return detail
		default:
			encoded, err := json.Marshal(v)
			if err != nil {
				return ""
			}
			return string(encoded)
		}
	default:
		return ""
	}
}

func firstNonEmptyText(values map[string]any, keys ...string) string {
	for _, key := range keys {
		if text, ok := values[key].(string); ok {
			if text = strings.TrimSpace(text); text != "" {
				return text
			}
		}
	}
	return ""
}
