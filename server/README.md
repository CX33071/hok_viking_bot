# Go 后端服务

## 当前范围

这是阶段 1 的 Go 模块化单体公共骨架，对应 Issue #2。当前服务提供启动入口、配置、日志、模块注册示例、统一 HTTP 响应、当前用户上下文边界、迁移执行器和健康检查。数据库连接、真实鉴权、业务接口以及外部服务部署由后续任务负责。

## 环境要求

- Go 1.26 或兼容的更高版本
- 当前阶段不需要 PostgreSQL 实例、Redis、模型服务或 OpenViking

## 启动

在 `server/` 目录执行：

```bash
go run ./cmd/server
```

默认监听 `:8080`。可以通过环境变量修改：

```bash
SERVER_HTTP_ADDR=127.0.0.1:8081 go run ./cmd/server
```

本地联调需要临时构造登录态时，可以显式启用开发身份：

```bash
SERVER_DEV_AUTH_ENABLED=true go run ./cmd/server
```

启用后，请求使用 `X-Dev-User-ID` 头传递开发用户 ID。该开关默认关闭，只用于本地或测试环境，真实登录接入后由认证适配器替换。

健康检查：

```bash
curl -i http://127.0.0.1:8080/api/v1/health
```

## 目录

```text
server/
├── cmd/server/          # 进程入口和依赖装配
├── internal/app/        # 模块注册约定
├── internal/config/     # 环境配置
├── internal/httpapi/    # HTTP 路由、中间件和公共响应
└── internal/traceid/    # 请求编号生成
```

业务模块应放在 `internal/` 下的独立包中，实现 `app.Module` 的 `Name` 和 `RegisterRoutes` 方法，由启动入口统一装配。业务模块在自己的 `RegisterRoutes` 中声明路径，通过 `httpapi.TraceID(r)` 读取请求编号，再复用 `httpapi.WriteSuccess` 和 `httpapi.WriteError` 输出公共响应。不要在业务包中启动第二个 HTTP 服务。

### 模块目录和维护人

| 目录 | 主责 | 用途 | 公共文件边界 |
| --- | --- | --- | --- |
| `cmd/server/` | B | 进程入口和依赖装配 | `main.go` 由 B 维护，其他模块通过注册接口接入 |
| `internal/app/` | B | 模块注册约定 | `Module` 接口和注册器由 B 维护 |
| `internal/httpapi/` | B | 路由、中间件和公共响应 | 公共响应、请求编号和路由保护由 B 维护 |
| `internal/auth/` | B | 已验证用户上下文 | 认证适配器写入，业务模块只读取 |
| `internal/db/` | B | 数据库基础设施和迁移执行器 | B 维护连接与迁移基础，业务表由对应主责提交 |
| `internal/agent/` | C | Agent 问答业务 | C 自行创建和维护 |
| `internal/knowledge/` | D | 游戏知识业务 | D 自行创建和维护 |
| `internal/openviking/` | E | OpenViking 适配 | E 自行创建和维护 |

C、D、E 的业务包可以从预留目录开始建立，不需要修改 B 的公共实现。新增模块只需实现 `app.Module` 并在启动入口完成装配，涉及公共文件的变更必须先说明接口影响并由 B 整合。

### 技术选择

- HTTP：Go 标准库 `net/http`，避免阶段 1 引入无必要的框架依赖。
- 配置：环境变量，样例放在 `.env.example`，真实凭据由服务端环境或密钥系统提供。
- 日志：标准库 `log/slog` JSON 输出，使用 `trace_id` 关联请求。
- 数据库迁移：标准库 `database/sql` 抽象和 `server/migrations/<version>_<name>.sql` 文件，PostgreSQL 目标版本暂定 16，驱动和连接池在数据库环境确定后接入。

## 开发命令

```bash
gofmt -w .
go test ./...
go vet ./...
```

## 接口约定

公共 HTTP 规则和响应示例见 [`docs/api/README.md`](../docs/api/README.md)。所有接口使用 `/api/v1` 前缀。成功响应固定包含 `trace_id` 和 `data`，失败响应固定包含 `trace_id` 和 `error`。

模块新增或修改公共字段前，需要同步更新接口文档并让调用方评审。

## 配置样例

变量样例见 [`.env.example`](.env.example)。仓库不提交真实密钥。
