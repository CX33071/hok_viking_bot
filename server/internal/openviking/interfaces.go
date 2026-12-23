package openviking

import "context"

// KnowledgeRetriever 检索共享知识。实现必须并发安全、可被多个请求复用。
//
// C（internal/agent）只依赖此接口；当前唯一实现是 FixedRetriever，未来真实
// Client 适配器保持同一签名，只需改装配处。Search 不接收 user_id/session_id，
// 共享知识检索不得会话化；固定实现不要求身份，也不读取或过滤当前用户。
type KnowledgeRetriever interface {
	Search(ctx context.Context, req SearchRequest) ([]Evidence, error)
}

// KnowledgeWriter 写入或更新共享知识资源，仅供 D 的发布流程或同步 worker 调用，
// 不直接暴露为 HTTP 接口。本期只有接口定义，没有实现。
type KnowledgeWriter interface {
	UpsertKnowledge(ctx context.Context, in KnowledgeWriteInput) (KnowledgeWriteReceipt, error)
	DeleteKnowledge(ctx context.Context, knowledgeID string) (KnowledgeWriteReceipt, error)
}

// WriteTaskPoller 查询异步导入/写入任务状态，供 outbox worker 与补偿任务使用。
// 本期只有接口定义，没有实现；真实 OpenViking 的异步语义未实测。
type WriteTaskPoller interface {
	TaskStatus(ctx context.Context, taskID string) (TaskStatus, error)
}

// TaskStatus 是供应商中立的异步写入任务状态。
type TaskStatus string

const (
	TaskPending   TaskStatus = "pending"
	TaskRunning   TaskStatus = "running"
	TaskCompleted TaskStatus = "completed"
	TaskFailed    TaskStatus = "failed"
)

// SessionStore 以“当前认证用户 + 已核验归属的会话”为作用域。
//
// 本期只有接口定义，不提供实现或占位结构体。未来实现必须先通过
// CallerFromContext(ctx, mapper) 从 auth.CurrentUser(ctx) 解析并映射当前用户，
// 缺失身份返回 ErrUnauthenticated；sessionID 由 B 的会话索引创建并核验归属后
// 由 C 传入，本接口不生成会话 ID，空 ID 返回 ErrInvalidArgument，适配器负责在
// 内部将其作为路径段安全编码。会话归属检查在 B/C 的已核验边界完成，本包不做事先
// 越权判断，但真实实现不得接受来自请求体的 user_id 或未核验的会话。
type SessionStore interface {
	AppendMessage(ctx context.Context, sessionID string, msg Message) (MessageReceipt, error)
	ListMessages(ctx context.Context, sessionID string, page HistoryPage) (MessagePage, error)
}

// MemoryStore 查询当前认证用户的个人记忆。
//
// 本期只有接口定义，不提供实现或占位结构体。记忆作用域只能来自
// auth.CurrentUser(ctx) → UserIDMapper 映射后的用户；MemoryQuery 不含 UserID。
// 当前用户缺失返回 ErrUnauthenticated。真实 OpenViking 的按用户隔离能力未实测。
type MemoryStore interface {
	ListMemories(ctx context.Context, query MemoryQuery) ([]Memory, error)
}
