package openviking

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/shensiying/hok_viking_bot/server/internal/auth"
)

// userIDPattern 是默认映射器允许的 OpenViking user_id 字符集与长度：
// 1–128 个 ASCII 字母、数字或 _ . @ -。该约束是计划采用的候选规则，真实
// OpenViking 的 ID 校验与账号生命周期未实测。字符集校验不是路径穿越防护：真实适配器仍须把映射后的 ID 作为 URI 路径段安全编码，不得直接字符串拼接。
var userIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_.@-]{1,128}$`)

// Caller 是从 context 解析出的调用方身份，仅供适配层内部与测试使用。
// InternalUserID 来自 B 的 auth.User.ID；OpenVikingUserID 是经 UserIDMapper
// 映射后的供应商标识，后者不得由调用方从请求体传入，也不得出现在错误文本中。
type Caller struct {
	InternalUserID   string
	OpenVikingUserID string
}

// UserIDMapper 把内部可信用户 ID 映射为 OpenViking 可接受的 user_id。
// 默认实现原样返回并通过 userIDPattern 校验；若后续需要独立映射表或每用户
// key，由 B/E 在真实适配阶段提供实现。映射规则、持久化标识与隔离能力未实测。
type UserIDMapper interface {
	Map(internalUserID string) (string, error)
}

// mapperError 对外隐藏自定义 mapper 的原始错误文本，避免其中的用户标识、
// 上游地址或其他内部细节进入公共错误消息；Unwrap 保留 errors.Is/errors.As 的分类链。
type mapperError struct {
	err error
}

func (e *mapperError) Error() string {
	return "openviking: map user id: mapper failed"
}

func (e *mapperError) Unwrap() error {
	return e.err
}

type defaultUserIDMapper struct{}

func (defaultUserIDMapper) Map(internalUserID string) (string, error) {
	if !userIDPattern.MatchString(internalUserID) {
		return "", fmt.Errorf("%w: user id must match ^[a-zA-Z0-9_.@-]{1,128}$", ErrInvalidArgument)
	}
	return internalUserID, nil
}

// NewDefaultUserIDMapper 返回默认的恒等映射器：不改变合法 ID，只做字符集与
// 长度校验。保留为函数是为了让装配层显式注入，也便于后续替换为映射表实现。
func NewDefaultUserIDMapper() UserIDMapper {
	return defaultUserIDMapper{}
}

// CallerFromContext 每次从 ctx 的 auth.CurrentUser 读取可信内部用户，再经
// mapper 映射为 OpenViking 用户标识。它是会话、记忆及未来真实适配器获取身份的
// 唯一入口，不是 HTTP 接口。
//
// 规则：
//   - ctx 为 nil 或没有当前用户（含 auth.User.ID 为空）时返回 ErrUnauthenticated；
//     不读取任何请求体、请求头或上下文中的自制“user_id”键。
//   - mapper 为 nil 时使用默认恒等校验映射器；mapper.Map 返回的错误只对外暴露固定
//     安全描述，不拼接原始错误文本，同时保留 errors.Is 分类链；映射结果为空或全空白同样拒绝。
//   - 共享知识 FixedRetriever.Search 不要求调用本函数，匿名也可检索。
func CallerFromContext(ctx context.Context, mapper UserIDMapper) (Caller, error) {
	if ctx == nil {
		return Caller{}, ErrUnauthenticated
	}
	user, ok := auth.CurrentUser(ctx)
	if !ok {
		return Caller{}, ErrUnauthenticated
	}
	if mapper == nil {
		mapper = defaultUserIDMapper{}
	}
	mapped, err := mapper.Map(user.ID)
	if err != nil {
		return Caller{}, &mapperError{err: err}
	}
	if strings.TrimSpace(mapped) == "" {
		return Caller{}, fmt.Errorf("openviking: map user id: %w: mapper returned empty user id", ErrUnauthenticated)
	}
	return Caller{
		InternalUserID:   user.ID,
		OpenVikingUserID: mapped,
	}, nil
}
