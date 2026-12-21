# Go 后端服务

## 当前范围

这是阶段 1 的 Go 模块化单体公共骨架，对应 Issue #2。当前服务提供启动入口、配置、日志、模块注册示例、统一 HTTP 响应和健康检查。数据库、真实鉴权、业务接口以及外部服务部署由后续任务负责。

## 环境要求

- Go 1.26 或兼容的更高版本
- 当前阶段不需要 PostgreSQL、Redis、模型服务或 OpenViking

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

业务模块应放在 `internal/` 下的独立包中，实现 `app.Module` 的 `Name` 和 `RegisterRoutes` 方法，由启动入口统一装配。业务模块在自己的 `RegisterRoutes` 中声明路径，但复用 `httpapi.WriteSuccess` 和 `httpapi.WriteError` 输出公共响应。不要在业务包中启动第二个 HTTP 服务。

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
