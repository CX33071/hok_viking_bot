package openviking

import (
	"context"
	"errors"
	"fmt"
)

// 本包运行期契约对外使用以下哨兵错误，调用方以 errors.Is 判断；NewFixedRetriever 的文件读取/
// 解码错误原样包装标准库错误且可能含本地路径，不属于这些哨兵，应作为启动/夹具失败处理。运行期错误文本只说明操作类别，不拼接 BaseURL、API Key、资源 URI 或供应商原始错误码。
var (
	// ErrInvalidArgument 表示请求格式或必填项不合法，例如空 Query、空白知识 ID、
	// 非法角色或无法通过校验的用户 ID。校验发生在调用任何后端之前。
	ErrInvalidArgument = errors.New("openviking: invalid argument")

	// ErrUnauthenticated 表示 context 中没有可信的当前用户（当前仅会话/记忆等
	// 需要身份的接口使用）。共享知识检索不强制要求身份。
	ErrUnauthenticated = errors.New("openviking: unauthenticated")

	// ErrNotFound 表示知识、会话或记忆不存在，或不在当前用户可见范围内。
	// 该哨兵供后续真实适配器映射后端 404 使用，本期没有后端实现。
	ErrNotFound = errors.New("openviking: not found")

	// ErrUpstreamTimeout 表示后端超时。它同时包装 context.DeadlineExceeded，
	// 因此调用方用 errors.Is 判断本哨兵或 context.DeadlineExceeded 都能识别。
	ErrUpstreamTimeout = fmt.Errorf("openviking: upstream timeout: %w", context.DeadlineExceeded)

	// ErrUnavailable 表示后端连接失败、返回 5xx、限流耗尽，或所需实现尚未配置。
	// 具体到上游错误的映射属于后续真实适配器，未实测。
	ErrUnavailable = errors.New("openviking: unavailable")

	// ErrUpstream 表示未分类的供应商业务错误。供应商的 Code 只允许保留在后续
	// 适配器的内部日志或 detail 字段中，不进入公共错误文本。
	ErrUpstream = errors.New("openviking: upstream error")
)

// contextError 把 Go context 的错误转换为本包约定的错误。
//
// context.Canceled 原样透传，不映射为超时；context.DeadlineExceeded 包装为
// ErrUpstreamTimeout，同时保留到 context.DeadlineExceeded 的 errors.Is 链。
// ctx 为 nil 时返回 ErrInvalidArgument 包装错误，避免调用方空指针崩溃。
func contextError(ctx context.Context, operation string) error {
	if ctx == nil {
		return fmt.Errorf("%w: nil context", ErrInvalidArgument)
	}
	switch err := ctx.Err(); err {
	case nil:
		return nil
	case context.DeadlineExceeded:
		return fmt.Errorf("openviking: %s: %w", operation, ErrUpstreamTimeout)
	default:
		// 包括 context.Canceled：调用方取消是正常控制流，不是上游故障。
		return err
	}
}
