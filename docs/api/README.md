# HTTP 公共接口约定

当前文档对应阶段 1 的 Go 服务端公共骨架。业务模块在此约定上增加自己的路径和数据结构，不能各自定义响应外壳。

## 业务模块接口文档

- [Agent 问答与追问接口](agent.md)（含会话创建协议和 JSON 样例）

## 基本规则

- API 使用 JSON，路径以 `/api/v1` 开头。
- 服务端通过 `X-Request-ID` 返回本次请求编号。调用方可以提供该请求头，未提供时由服务端生成。
- 响应体中的 `trace_id` 与 `X-Request-ID` 保持一致，便于前端报错反馈和后端日志定位。
- 业务模块通过 `httpapi.TraceID(r)` 获取请求编号，再传入 `httpapi.WriteSuccess` 或 `httpapi.WriteError`。
- 客户端不传递模型密钥、OpenViking 凭证或数据库凭证。
- 服务端凭据只从服务端环境变量或密钥系统读取，不能提交到仓库，也不能下发到小程序。
- 真实登录凭据的 HTTP 传输预留为 `Authorization: Bearer <access_token>`。阶段 1 只定义验证后的内部用户上下文，不实现 token 验证或微信登录交换。
- 当前阶段的健康检查不需要登录。业务接口的鉴权要求由接口文档单独声明。

## 成功响应

```json
{
  "trace_id": "0f3a4f7c4e3b4c2dbbca4a88a0f0a111",
  "data": {
    "status": "ok"
  }
}
```

`data` 的字段由具体接口定义，公共响应只固定 `trace_id` 和 `data`。

## 失败响应

```json
{
  "trace_id": "0f3a4f7c4e3b4c2dbbca4a88a0f0a111",
  "error": {
    "code": "invalid_argument",
    "message": "请求参数无效"
  }
}
```

HTTP 状态码表达整体结果，`error.code` 用于客户端分支处理，`message` 用于用户或日志展示。需要结构化字段时可增加 `details`，但不能把错误字段放入成功响应的 `data` 中。

阶段 1 预留的公共错误码如下：

| 错误码 | HTTP 状态 | 用途 |
| --- | ---: | --- |
| `invalid_argument` | 400 | 请求格式或字段不合法 |
| `unauthorized` | 401 | 缺少或无法验证登录态 |
| `forbidden` | 403 | 已登录但无权访问资源 |
| `not_found` | 404 | 资源不存在 |
| `upstream_timeout` | 504 | 外部依赖超时 |
| `internal_error` | 500 | 未分类服务端错误 |

## 当前可用接口

### `GET /api/v1/health`

不需要数据库或外部服务即可调用，用于确认服务进程已启动。

响应示例：

```json
{
  "trace_id": "test-request",
  "data": {
    "status": "ok",
    "modules": ["example"]
  }
}
```

## ID 字段约定

业务接口统一使用以下字段名。具体类型在业务接口冻结时继续沿用，不在客户端使用厂商 SDK 的内部字段名。

| 业务对象 | 字段名 |
| --- | --- |
| 用户 | `user_id` |
| 英雄 | `hero_id` |
| 知识 | `knowledge_id` |
| 会话 | `session_id` |
| 回答 | `answer_id` |

所有对外 JSON ID 使用字符串，Go 类型使用 `string`。数据库主键和外键默认使用 PostgreSQL `TEXT` 保存外部 ID，具体业务表如采用 UUID 原生类型，必须保持 API 仍返回字符串并在模块文档中说明转换规则。

## 模块接入

模块由 `server/cmd/server/main.go` 统一装配。业务模块实现 `app.Module`，在 `RegisterRoutes` 中声明自己的 `/api/v1` 路径，不能自行启动第二个 HTTP 进程，也不能改动公共响应外壳。新增公共字段或改变错误语义前，需要在调用方评审后更新本文档。

未注册的路径统一返回 HTTP 404 和 `not_found` 错误响应。模块不应自行处理全局未匹配路径。
