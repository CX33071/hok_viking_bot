// Package openviking 定义王者荣耀 AI 策略助手与 OpenViking 之间的内部适配边界。
//
// 本包只包含公共类型、接口、错误契约、身份解析，以及基于 D（知识模块）统一
// 测试数据的固定检索实现。本期不部署 OpenViking、不调用真实服务、不持久化数据，
// 不注册 HTTP 路由，也不装配进服务进程；会话与记忆只有接口定义，没有实现。
//
// 边界约束：
//   - 调用方只依赖本包的 Go 类型与接口，不接触 OpenViking HTTP 路径、资源 URI、
//     证书、SDK 类型或供应商错误码。需要交给调用方的标识只有 TaskID、MemoryID、
//     SessionID 等供应商中立的字符串；Evidence 不含 URI、AccountID、TaskID 或向量。
//   - 检索共享知识不接收 user_id 或 session_id。当前用户只能从 auth.CurrentUser(ctx)
//     读取，再经 UserIDMapper 映射；会话与记忆的未来实现同样以
//     CallerFromContext(ctx, mapper) 为唯一身份入口，缺失身份返回 ErrUnauthenticated。
//   - 真实 OpenViking 的 Go SDK 接入、部署方式、账号隔离、资源过滤及异步写入行为
//     均未实测；它们只作为候选记录在 docs/api/openviking.md，不属于本包实现。
//
// 固定检索（FixedRetriever）只用于接口联调，不是真实的向量或语义检索。它把查询
// 与文本字段统一转为小写后做确定性的子串匹配：标题命中计 2.0，
// 摘要命中计 1.0，渲染后的正文命中计 0.5；每个字段只计一次。类型、可选 keywords/tags
// 只参与候选命中判定，不额外加分。结果按 Score 降序、同分按 knowledge_id 升序稳定
// 排列，再按 TopK 截断。固定实现不按 status 过滤，因此 D 的 draft 测试数据 k001
// 可被命中；发布态约束与真实过滤属于后续真实实现，未实测。
package openviking
