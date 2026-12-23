package openviking

import "time"

// SearchFilter 是共享知识检索的可选收窄条件。每个非空维度之间为 AND 关系，
// 零值表示不按该维度过滤。
type SearchFilter struct {
	// HeroID 对应 D 的关联英雄。D 当前模型没有 hero_id 字段，固定数据读取
	// KnowledgeRecord 的可选 hero_id/hero_ids 扩展字段；两处都缺失时不命中。
	HeroID string
	// Types 对应 knowledge.type，如 "hero"、"team_comp"，按值精确匹配。
	Types []string
	// KnowledgeIDs 精准召回一组知识 ID，按值精确匹配。
	KnowledgeIDs []string
}

// SearchRequest 是共享知识检索请求，与 Agent 提案的 Query/GameVersion/TopK
// 兼容，仅追加可选 Filter。
//
// 请求中刻意不包含 UserID 或 SessionID：共享知识检索不需要会话，用户身份若在
// 未来用于访问控制，只能由适配层从 context 读取，不能由请求体指定。
type SearchRequest struct {
	// Query 必填；去掉首尾空白后为空时返回 ErrInvalidArgument。
	Query string
	// GameVersion 可选；非空时只返回适用该具体版本的证据，不参与 revision 匹配。
	GameVersion string
	// TopK 可选；<=0 使用检索器默认值（默认 DefaultTopK=5），
	// >MaxTopK 时截断为 MaxTopK=20，不返回参数错误。
	TopK int
	// Filter 可选；nil 表示不按英雄、类型或知识 ID 过滤。
	Filter *SearchFilter
}

// Evidence 是检索命中的共享知识证据，供 Agent 组装模型上下文与 AI 引用。
// 它只含本包定义的供应商中立类型，不含 OpenViking 的资源 URI、账号、任务或向量字段。
type Evidence struct {
	// KnowledgeID 对齐 D 的 knowledge_id，是稳定的知识记录 ID，如 "k001"。
	KnowledgeID string
	// Title 是知识标题。
	Title string
	// Content 是供模型上下文使用的正文文本，由适配层从 D 的 JSON Content 渲染或降级。
	Content string
	// GameVersion 是本次命中/请求对应的具体版本，取自 D 的 game_versions 列表之一；
	// 它不同于“适用版本列表”，也不同于内容修订号 Revision。
	GameVersion string
	// Revision 对齐 D 的内容修订号，不参与版本或检索过滤。
	Revision int
	// Type 是知识类型，如 hero、team_comp；为 Evidence 的兼容扩展字段。
	Type string
	// Summary 是知识摘要；为 Evidence 的兼容扩展字段。
	Summary string
	// Source 是内容来源；nil 表示无来源或来源名称为空。固定实现每次返回独立副本。
	Source *Source
	// Score 是相关性分数。固定实现按确定性关键词规则计算；真实实现可能为零值，
	// 调用方不得依赖 Score 的具体数值或排序语义。
	Score float64
}

// Source 描述知识内容的来源。空 URL 合法。
type Source struct {
	Name string
	URL  string
}

// KnowledgeWriteInput 是共享知识写入/更新的输入，字段与 D 的 KnowledgeItem 对齐，
// 使装配层可以直接转换而无需让本包导入 internal/knowledge。
//
// 适配层不解释 D 的类型专有结构：Content 必须由 D 或同步 worker 预先渲染为
// 文本/Markdown。缺少渲染结果时可回退传入 Summary；本包不实现 KnowledgeWriter。
type KnowledgeWriteInput struct {
	KnowledgeID  string
	Title        string
	Type         string
	Summary      string
	Content      string
	Source       Source
	GameVersions []string
	Revision     int
	// Status 由 D 的发布流程决定；适配层只应把 "published" 写入可检索区，
	// draft/offline 等状态不写入。真实写入约束未实测，本包不实现写入。
	Status    string
	UpdatedAt time.Time
}

// KnowledgeWriteReceipt 是共享知识写入/删除请求的受理回执。
type KnowledgeWriteReceipt struct {
	KnowledgeID string
	// TaskID 是供应商中立的异步任务标识；真实 OpenViking 的 task_id 只留在适配层内部，
	// 不得把资源 URI 或供应商字段暴露给调用方。本期不实现 KnowledgeWriter，
	// 因此没有固定写入回执；若后续提供测试替身，应使用确定性占位 TaskID。
	TaskID string
	// Accepted 表示后端是否已受理异步写入/删除任务，不代表已完成索引。
	Accepted bool
}

// MessageRole 是会话消息角色。当前白名单为 user、assistant、system；
// 未来适配器负责把这些值转换为 OpenViking 接受的 role。
type MessageRole string

const (
	MessageRoleUser      MessageRole = "user"
	MessageRoleAssistant MessageRole = "assistant"
	MessageRoleSystem    MessageRole = "system"
)

// Message 是一条待追加的会话消息，不携带用户 ID；归属由 context 与 sessionID 决定。
type Message struct {
	Role      MessageRole
	Content   string
	CreatedAt time.Time
}

// MessageReceipt 是消息被会话存储受理后的回执。
type MessageReceipt struct {
	SessionID  string
	MessageID  string
	AcceptedAt time.Time
}

// 会话历史分页的默认值与上限。历史是追加型日志，因此使用 BeforeMessageID
// 游标而不是 offset，避免插入/删除导致分页漂移。
const (
	DefaultHistoryLimit = 20
	MaxHistoryLimit     = 100
)

// HistoryPage 是会话历史的游标式分页请求。Limit<=0 使用 DefaultHistoryLimit，
// 超过 MaxHistoryLimit 时上限为 MaxHistoryLimit；具体边界处理由后续实现遵循。
// BeforeMessageID 为空表示从最新一页开始，否则只读取该消息之前的历史。
type HistoryPage struct {
	Limit           int
	BeforeMessageID string
}

// MessagePage 是会话历史的一页结果。NextCursor 是下一页的游标，HasMore 表示
// 在该页之后是否还有更早的消息；空结果也应返回可序列化的空消息列表。
type MessagePage struct {
	Messages   []Message
	NextCursor string
	HasMore    bool
}

// MemoryCategory 是个人记忆的分类，与总体设计中的五类记忆一致。
type MemoryCategory string

const (
	MemoryCategoryProfile     MemoryCategory = "profile"
	MemoryCategoryPreferences MemoryCategory = "preferences"
	MemoryCategoryEntities    MemoryCategory = "entities"
	MemoryCategoryEvents      MemoryCategory = "events"
	MemoryCategoryExperiences MemoryCategory = "experiences"
)

// MemoryQuery 是个人记忆查询条件。它不包含 UserID：记忆作用域只能来自当前
// auth.User.ID，经 UserIDMapper 映射后由未来的真实实现限定，不能由调用方指定。
type MemoryQuery struct {
	// Query 是可选的语义/关键词查询文本。
	Query string
	// Categories 可选；非空时只查询列出的记忆类别。
	Categories []MemoryCategory
	// Limit 是可选的返回数量上限；具体默认值与截断规则由后续实现约定。
	Limit int
}

// Memory 是供应商中立的个人记忆视图。它不携带资源 URI，MemoryID 是供应商中立
// 标识，真实实现如何生成 MemoryID 待下一阶段确定；调用方不得依赖内部存储地址。
type Memory struct {
	MemoryID  string
	Category  MemoryCategory
	Summary   string
	Content   string
	UpdatedAt time.Time
	// Confidence 保留供应商返回的置信度文本；其枚举与是否可空尚未约定。
	Confidence string
}
