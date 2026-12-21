# 当前用户上下文

这份约定用于 B 与 C、D、E 的服务端模块对接。它定义的是认证完成后的内部边界，不代表当前已经接入微信登录或其他真实登录方式。

## 可信来源

认证适配器验证登录凭证后，把服务端确认的用户身份写入 Go `context.Context`。业务模块必须从当前请求上下文读取用户 ID，不能信任客户端传入的目标用户 ID。

```go
ctx = auth.WithCurrentUser(ctx, auth.User{
    ID:   verifiedUserID,
    Role: verifiedRole,
})
```

业务处理读取身份：

```go
user, ok := auth.CurrentUser(ctx)
if !ok {
    // HTTP 层使用 httpapi.RequireUser，内部服务按自己的错误协议返回未登录。
}
```

## HTTP 路由保护

需要登录的 HTTP 路由使用 `httpapi.RequireUser` 包裹。没有当前用户时，平台返回 HTTP 401 和统一错误结构：

```json
{
  "trace_id": "request-id",
  "error": {
    "code": "unauthorized",
    "message": "需要登录"
  }
}
```

## 资源归属

用户资产查询、修改和删除都必须使用上下文中的 `user.ID` 作为过滤条件。客户端传入的 `user_id` 只能作为普通输入被拒绝或忽略，不能用于选择访问对象。

- B 的会话索引、记忆授权、收藏、历史和阵容接口必须检查当前用户归属。
- C 调用 E 时传递 B 已确认的当前用户身份，不自行从客户端字段推断用户。
- E 的会话和记忆适配层不得接受未经 B 认证边界确认的任意用户 ID。
- D 的运营接口还需要检查当前用户角色是否具备管理权限。

真实登录接入后，认证适配器是唯一产生 `auth.User` 的边界。阶段 1 的测试可以直接使用 `auth.WithCurrentUser` 构造受信任上下文，不把测试身份实现成公开生产接口。

## 本地开发身份

服务端提供显式关闭的开发身份中间件，用于在真实登录接入前联调受保护路由：

- 设置 `SERVER_DEV_AUTH_ENABLED=true` 才会启用。
- 请求通过 `X-Dev-User-ID` 传入开发用户 ID，可选通过 `X-Dev-User-Role` 传入角色。
- 未设置用户 ID 时保持匿名，受保护路由仍返回 401。
- 该能力不验证微信凭证，不应在生产环境启用。
