# OpenViking 适配层与内部接口（Issue #5）

> **状态：阶段 1 接口设计与固定数据适配，尚未部署、未接入真实服务。**
>
> 本文除“固定检索、错误链、身份解析”的单元测试结果外，所有涉及 OpenViking
> 实际部署、官方 Go SDK/REST 调用、账号与用户隔离、真实检索/写入/会话/记忆
> 行为的内容都只是候选方案或假设，**全部未实测**。调用方现阶段只能依赖
> `server/internal/openviking` 的 Go 契约与 `FixedRetriever`。

## 1. 范围与状态

- **已实现**：`server/internal/openviking` 中的公共类型、五组接口、哨兵错误及
  超时错误链、用户身份解析、`FixedRetriever` 固定检索与相应测试。
- **固定数据**：直接复用仓库内由 `develop` 跟踪的统一测试数据
  [knowledge.json](../../server/testdata/knowledge/knowledge.json)（PR #16 已合入）；
  D 的模型定义见 [internal/knowledge/model.go](../../server/internal/knowledge/model.go)。
  `internal/openviking` 是独立边界：不导入 `internal/knowledge`，而采用镜像 JSON
  结构 `KnowledgeRecord`，由字段对齐测试防止漂移；后续可另开小 PR 评估类型别名。
- **只定义、未实现**：`KnowledgeWriter`、`WriteTaskPoller`、`SessionStore`、
  `MemoryStore`。没有真实 OpenViking 客户端、没有持久化、没有 HTTP 路由，也没有
  修改 `server/go.mod`、`cmd/server/main.go`、`internal/app`、`internal/httpapi`、
  `internal/auth`、`internal/agent` 或 `internal/knowledge`。
- **协作基线**：当前分支已包含 `develop` 的 PR #16 与后续提交；Agent 提案 PR #14 的
  接口主干已被本契约吸收，本期只在 `internal/openviking` 定义 `KnowledgeRetriever`
  等契约，后续由 C 在独立 PR 中适配 `agent.Lookup` 的装配。

### 未实测清单（置顶）

| 能力 | 状态 | 说明 |
| --- | --- | --- |
| OpenViking 本地/Docker 自托管、账号与 API Key 配置 | **未实测** | 见 §8.1，仓库不含部署文件或真实配置 |
| 火山引擎托管 OpenViking | **未实测** | 见 §8.2，仅为候选 |
| Kubernetes / Helm 部署 | **未实测** | 见 §8.3，团队规模下暂不推荐 |
| 官方 Go SDK 的方法签名、版本兼容、编译与调用 | **未实测** | 见 §8.4，本期未拉取依赖，方法映射依据官方资料整理 |
| OpenViking REST 接口字段、版本兼容 | **未实测** | 见 §8.5，仅为候选 |
| `find`/`search`、tags/filter、`read_content`、limit、score、rerank 行为 | **未实测** | 固定检索的关键词规则不代表真实语义 |
| `AddResource`/`Write`/`GetTask` 的异步、重试、幂等、更新/下线行为 | **未实测** | 见 §9 |
| OpenViking 账号/用户隔离、per-user key、`trusted` 头转发 | **未实测** | 见 §8.4、§9；预期跨用户 0 泄漏，须用至少两个测试账号验证 |
| 会话与记忆的真实持久化、分页、删除与隔离 | **未实测** | 本期只有 Go 接口与身份约定 |
| embedding / VLM 模型、向量库、资源开销与备份 | **未实测** | 见 §8.6、§9，属于后续部署验证 |

**已通过本地自动验证的范围**：固定数据命中与空结果、确定性匹配/过滤/计分/排序、
TopK、取消与超时错误链、返回值副本隔离、并发安全、身份只来自 `auth.CurrentUser`、
默认映射校验、自定义 mapper 错误脱敏、`server/` 启动目录显式路径，以及公共结构体
字段回归。复现命令见 §2；完整复测结果见 PR #17。

## 2. 包位置与快速开始

包路径：`github.com/shensiying/hok_viking_bot/server/internal/openviking`
（[doc.go](../../server/internal/openviking/doc.go)）。

在 `server/` 下运行测试：

```powershell
go test ./internal/openviking/ -count=1 -v
```

### 2.1 包内测试与 godoc 示例（默认包相对路径）

`go test` 会把工作目录设为包目录 `server/internal/openviking`，因此默认
`FixedOptions{}` 可用于包内测试和 godoc 示例。最小调用示例（与
[example_test.go](../../server/internal/openviking/example_test.go) 中的 godoc 示例一致）：

```go
r, err := openviking.NewFixedRetriever(openviking.FixedOptions{})
if err != nil {
    // 默认测试数据缺失、JSON 无效或记录缺少必要字段
    return err
}

evidences, err := r.Search(ctx, openviking.SearchRequest{
    Query:       "李白",
    GameVersion: "TEST_VERSION",
    TopK:        3,
})
// evidences[0].KnowledgeID == "k001"
// evidences[0].GameVersion == "TEST_VERSION"
// evidences[0].Revision == 1

empty, err := r.Search(ctx, openviking.SearchRequest{Query: "不存在的知识"})
// empty 是非 nil 空切片；json.Marshal(empty) == []；err == nil
```

`FixedOptions{}` 的默认 `DataPath` 是相对包的
`../../testdata/knowledge/knowledge.json`，**只适用于包内测试和 godoc 示例的工作
目录**。如果进程从 `server/` 启动，调用 `NewFixedRetriever(FixedOptions{})` 会报
`no such file or directory`；这不是数据为空，而是默认路径按包目录设计。

### 2.2 从 `server/` 启动服务或独立验证（显式 `DataPath`）

`DataPath` 按进程工作目录解析。进程从 `server/` 启动时，显式传入仓库内统一测试数据：

```go
r, err := openviking.NewFixedRetriever(openviking.FixedOptions{
    DataPath: "testdata/knowledge/knowledge.json",
})
if err != nil {
    // 文件缺失、JSON 无效，或记录缺少必要字段：作为启动初始化失败处理
    return err
}

hits, err := r.Search(ctx, openviking.SearchRequest{
    Query:       "李白",
    GameVersion: "TEST_VERSION",
    TopK:        3,
})
// hits[0].KnowledgeID == "k001"
// hits[0].GameVersion == "TEST_VERSION"
// hits[0].Revision == 1

empty, err := r.Search(ctx, openviking.SearchRequest{Query: "不存在的知识"})
// empty 是非 nil 空切片；len(empty) == 0；json.Marshal(empty) == []；err == nil
```

如果进程工作目录不是 `server/`，应改为服务端配置解析出的绝对/可定位路径，或通过
`FixedOptions.Items` 显式注入记录；不要依赖当前工作目录。`Items` 非 nil（包括空切片）
时优先于 `DataPath`，且构造后不持有调用方切片/映射的引用。本期不修改 B 的
`cmd/server/main.go` 启动入口。

可复现验证（测试临时切到 `server/` 根目录并使用上述显式路径）：

```powershell
cd server
go test ./internal/openviking -run '^TestFixedRetrieverExplicitDataPathFromServerRoot$' -count=1 -v
```

对应测试见 [fixed_test.go:807](../../server/internal/openviking/fixed_test.go#L807)。
预期日志确认 `cwd=server`、查询“李白”返回 `id=k001 game_version=TEST_VERSION revision=1`，
查询“不存在的知识”返回 `len=0 json=[]`，例如：

```text
=== RUN   TestFixedRetrieverExplicitDataPathFromServerRoot
    fixed_test.go:...: cwd=server; DataPath=testdata/knowledge/knowledge.json; query=李白 -> id=k001 game_version=TEST_VERSION revision=1; query=不存在的知识 -> len=0 json=[]
--- PASS: TestFixedRetrieverExplicitDataPathFromServerRoot
```

### 2.3 初始化错误与文件数据校验

`NewFixedRetriever` 的构造阶段错误包括文件读取/JSON 解码失败，以及从文件加载的
记录缺少必要字段 `knowledge_id` 或 `title`。这些错误可能包含本地 `DataPath`，
**不匹配任何哨兵错误**，应作为启动/测试夹具初始化失败处理，不要映射为 HTTP 业务
错误；哨兵错误只用于运行期检索、身份等契约。

必要字段校验只针对从文件加载的 JSON（`DataPath` 或默认文件），`Items` 是装配/测试
的可信内存注入，不执行文件结构校验。合法的空数组 `[]` 仍表示零数据集并初始化成功；
误传带 `trace_id`/`data` 包装的 API 示例（如 `docs/api/examples/knowledge-detail.json`）
会在初始化时报 `validate fixed knowledge data ... missing required field knowledge_id`，
不会再静默变成“检索为空”。对应回归见
[fixed_test.go:852](../../server/internal/openviking/fixed_test.go#L852)。

## 3. 接口速查表

所有接口定义在 [interfaces.go](../../server/internal/openviking/interfaces.go)，
身份解析在 [identity.go](../../server/internal/openviking/identity.go)，公共类型在
[model.go](../../server/internal/openviking/model.go)，错误在
[errors.go](../../server/internal/openviking/errors.go)。

| 接口 / 入口 | 方法签名 | 提供方 | 使用方 | 当前状态与代码 |
| --- | --- | --- | --- | --- |
| `KnowledgeRetriever` | `Search(ctx context.Context, req SearchRequest) ([]Evidence, error)` | 当前 `FixedRetriever`；未来真实 Client 适配器 | C（`internal/agent`）经装配使用；只依赖接口 | **已实现固定检索**：[interfaces.go:10-12](../../server/internal/openviking/interfaces.go#L10-L12)、[fixed.go:189](../../server/internal/openviking/fixed.go#L189) |
| `KnowledgeWriter` | `UpsertKnowledge(ctx, KnowledgeWriteInput) (KnowledgeWriteReceipt, error)`；`DeleteKnowledge(ctx, knowledgeID string) (KnowledgeWriteReceipt, error)` | 未来真实 OpenViking 适配器，经 D 的发布流程/同步 worker 调用 | D、同步/运营 worker | **仅定义，未实现**：[interfaces.go:16-19](../../server/internal/openviking/interfaces.go#L16-L19) |
| `WriteTaskPoller` | `TaskStatus(ctx context.Context, taskID string) (TaskStatus, error)` | 未来真实适配器 | outbox worker / 补偿任务 | **仅定义，未实现**：[interfaces.go:23-25](../../server/internal/openviking/interfaces.go#L23-L25) |
| `TaskStatus` | `TaskPending`、`TaskRunning`、`TaskCompleted`、`TaskFailed` → `pending`/`running`/`completed`/`failed` | 本包类型 | 写入任务调用方 | **已定义**：[interfaces.go:28-35](../../server/internal/openviking/interfaces.go#L28-L35) |
| `SessionStore` | `AppendMessage(ctx, sessionID string, msg Message) (MessageReceipt, error)`；`ListMessages(ctx, sessionID string, page HistoryPage) (MessagePage, error)` | 未来 B 的 HTTP/会话边界与 E 的适配实现共同提供 | B、C | **仅定义，未实现**（无 stub）：[interfaces.go:45-48](../../server/internal/openviking/interfaces.go#L45-L48) |
| `MemoryStore` | `ListMemories(ctx context.Context, query MemoryQuery) ([]Memory, error)` | 未来 B 的授权边界与 E 的记忆适配实现共同提供 | B、C | **仅定义，未实现**（无 stub）：[interfaces.go:55-57](../../server/internal/openviking/interfaces.go#L55-L57) |
| `UserIDMapper` | `Map(internalUserID string) (string, error)` | 默认校验实现 `NewDefaultUserIDMapper()`；后续可替换为映射表 | 会话/记忆及未来真实适配器 | **已定义**：[identity.go:28-60](../../server/internal/openviking/identity.go#L28-L60) |
| `CallerFromContext` | `CallerFromContext(ctx context.Context, mapper UserIDMapper) (Caller, error)` | 本包 | 会话/记忆及其他需要可信身份的未来实现 | **已实现身份解析与错误脱敏**：[identity.go:71-93](../../server/internal/openviking/identity.go#L71-L93) |
| `NewFixedRetriever` / `FixedRetriever.Search` | `NewFixedRetriever(opts FixedOptions) (*FixedRetriever, error)`；`Search(ctx, req) ([]Evidence, error)` | 本包固定数据实现 | 当前仅用于 C 的接口联调；未来在装配处替换为真实适配器 | **已实现**：[fixed.go:140](../../server/internal/openviking/fixed.go#L140) |

设计约束：`KnowledgeRetriever` 只有这一种检索签名，`FixedRetriever` 已用编译期断言
实现它；真实适配器必须保持同一签名，调用方不需要导入 OpenViking SDK。

## 4. 字段映射表

### 4.1 `Evidence` 与 D 模型、AI 引用、候选 OpenViking 元数据

D 的 `KnowledgeItem` 定义在
[server/internal/knowledge/model.go](../../server/internal/knowledge/model.go)，统一
测试数据见 [server/testdata/knowledge/knowledge.json](../../server/testdata/knowledge/knowledge.json)
（由 PR #16 合入 `develop`）。固定检索镜像为
[KnowledgeRecord](../../server/internal/openviking/fixed.go#L42-L58)，公开证据为
[Evidence](../../server/internal/openviking/model.go#L36-L57)。

| `Evidence` 字段 | D `KnowledgeItem` / 固定记录来源 | AI 引用 | OpenViking 元数据/tag 候选（**未实测**） |
| --- | --- | --- | --- |
| `KnowledgeID string` | `knowledge_id`（`k001`） | **必填 `knowledge_id`** | 稳定元数据/tag `knowledge_id`；不得用内部 URI 代替 |
| `Title string` | `title` | 可展示标题，不用于唯一定位 | 资源标题候选，映射方式**未实测** |
| `Content string` | `content`（`json.RawMessage`）经固定渲染/降级得到的模型上下文正文 | 组装回答时引用上下文；引用定位仍靠 ID/版本/修订 | 资源正文；`read_content` 返回结构**未实测** |
| `GameVersion string` | 请求指定并命中的版本，或 `game_versions` 中的默认一项 | **必填 `game_version`**，是本次引用对应的一个具体版本 | 版本元数据/tag `game_version`，语法与过滤能力**未实测** |
| `Revision int` | `revision`（测试数据为 `1`） | **必填 `revision`** | 修订元数据/tag `revision`，更新/旧修订排除**未实测** |
| `Type string` | `type`（如 `hero`、`team_comp`） | 非引用必需字段，可用于展示/过滤 | 类型元数据/tag `type`，过滤**未实测** |
| `Summary string` | `summary` | 可展示摘要 | 摘要元数据，映射**未实测** |
| `Source *Source` | `source.name` / `source.url`；**`source.name` 为空时返回 `nil`**（即使 `source.url` 非空） | 可展示来源 | 来源元数据，映射**未实测** |
| `Score float64` | 固定实现按 §5 确定性计算 | 不得作为引用定位字段 | 真实检索相关性/分数语义与是否可为 0 **未实测**；调用方不得依赖 |

`Evidence` 不含 `URI`、`AccountID`、`TaskID`、`Vector`、`SessionID` 或 `UserID`；
字段集合由 [identity_test.go](../../server/internal/openviking/identity_test.go#L226-L313)
的反射测试保护。D 的 `game_versions`（候选版本列表）、`status`、`updated_at`
未进入 `Evidence`：前者用于选择本条的 `GameVersion`，后两者分别属于后续发布态
约束与元数据，不在固定检索证据中暴露。

`KnowledgeRecord` 的 5 个可选 JSON 扩展键是 `hero_id`、`hero_ids`、`keywords`、
`tags`、`primary_game_version`，属于 E 侧固定/镜像结构为过滤、匹配与主版本选择
预留的字段，**不属于** D 当前 `KnowledgeItem` 的 10 个通用字段；D 未提供时保持
缺失语义。

### 4.2 知识写入输入映射（仅类型，无实现）

[KnowledgeWriteInput](../../server/internal/openviking/model.go#L70-L83) 与 D 的
`KnowledgeItem` 对齐，便于装配层直接转换：

| `KnowledgeWriteInput` | D `KnowledgeItem` | 转换责任与约定 |
| --- | --- | --- |
| `KnowledgeID`、`Title`、`Type`、`Summary` | 同名字段 | 直接转换 |
| `Content string` | `Content json.RawMessage` | **D/同步 worker 预先渲染为文本/Markdown**；适配层不解释类型专有结构，缺渲染结果时可回退传 `Summary` |
| `Source Source` | `Source KnowledgeSource` | 字段值转换，`URL` 可空 |
| `GameVersions []string` | `game_versions` | 复制列表，不修改 D 数据 |
| `Revision int`、`Status string`、`UpdatedAt time.Time` | `revision`、`status`、`updated_at` | `Status` 由 D 发布流程给出；适配层只应把 `published` 写入可检索区，`draft`/`offline` 等不写入（真实写入约束**未实测**） |

`KnowledgeWriteReceipt.KnowledgeID` 回显知识 ID，`TaskID` 是供应商中立的异步任务
标识，`Accepted` 仅表示后端受理、不代表索引完成。真实 OpenViking 的底层 task_id
只能由适配器映射为中立标识，资源 URI 不外泄；`AddResource` 异步语义与删除/下线
行为**未实测**。本期没有 `KnowledgeWriter` 实现或固定写入占位结构体。

### 4.3 `knowledge_id`、`game_versions` 与 `revision`

- `knowledge_id`：稳定的知识记录 ID，例如 `k001`；对应 `Evidence.KnowledgeID` 与
  AI 引用的 `knowledge_id`，不随版本或修订改变。
- `game_versions`：D 记录适用版本的**候选列表**。`Evidence.GameVersion` 是本次
  命中/请求对应的**单个具体版本**；请求未指定时，固定实现优先取
  `primary_game_version`（Go 字段 `PrimaryGameVersion`，若记录该可选字段且包含在列表中），否则取列表第一项；
  `k001` 返回 `TEST_VERSION`。多版本知识的主版本字段仍待 D 后续确认。
- `revision`：同一知识的内容修订号，对应 `Evidence.Revision` 与 AI 引用的
  `revision`。**版本变化不等于修订变化**，固定实现的 `GameVersion` 过滤不参与
  `revision` 匹配，也不按修订号选旧/新内容。

三者在引用中共同定位被使用的知识：`{knowledge_id: "k001", game_version:
"TEST_VERSION", revision: 1}`。真实 OpenViking 资源如何编码这三者（路径或
flat+tags）只是候选（**未实测**），不得从内部 URI 推导公共引用。

### 4.4 固定实现的正文渲染与 `k001` 示例

[renderContent](../../server/internal/openviking/fixed.go#L472-L600) 只用于固定
检索的 `Evidence.Content`：识别 `content` 对象的 `description`（字符串）、
`skills`、`gameplay`、`notes`（字符串或条目数组），空数组跳过；条目对象优先取
`name`/`title` 与 `description`/`content`/`summary`/`effect`/`text`，提取不到时
降级为紧凑 JSON。根值不是可识别对象、没有可提取文本或原始 JSON 无效时，降级为
去除首尾空白的原始 JSON；`null` 或空值得到空字符串。

D 的 `k001`（`content` 的 `skills`、`gameplay` 为空数组）渲染为：

```markdown
这是一条仅供项目第一阶段接口联调使用的测试数据。

### 备注
- 本条内容为测试占位数据，不应作为实际游戏攻略使用。
```

`k001` 的 `Evidence` 关键字段：`KnowledgeID="k001"`、`Title="测试用：李白英雄玩法"`、
`GameVersion="TEST_VERSION"`、`Revision=1`、`Type="hero"`、`Source.Name="项目第一阶段测试数据"`；
查询“李白”时 `Score=2.0`（仅标题命中）。

## 5. `SearchRequest`、过滤与固定检索语义

### 5.1 请求字段与默认值

定义见 [SearchRequest / SearchFilter / model.go](../../server/internal/openviking/model.go#L7-L32)。

| 字段 | 类型 | 必填 / 默认 | 语义 |
| --- | --- | --- | --- |
| `Query` | `string` | 必填 | 去首尾空白后为空返回 `ErrInvalidArgument`；固定实现把查询与字段都转小写后做确定性子串匹配 |
| `GameVersion` | `string` | 可选，空表示不按版本过滤 | 非空时精确匹配 `game_versions` 中的一项，返回证据的 `GameVersion` 即该值；不做大小写/别名归一化 |
| `TopK` | `int` | 可选；`<=0` 用检索器默认值 | `DefaultTopK=5`；`FixedOptions.TopK>0` 可覆盖默认值；任何情况下 `>MaxTopK=20` 都截断为 20，不报错（Q2 默认） |
| `Filter` | `*SearchFilter` | 可选；`nil` 不过滤 | 各非空维度 AND；`Types`、`KnowledgeIDs` 非空列表内 OR（精确匹配） |

`SearchFilter` 维度：

- `Types []string`：精确匹配 `knowledge.type`（区分大小写，如 `"hero"`）。
- `KnowledgeIDs []string`：精确召回指定知识 ID 集合，可用于 C 只召回已选知识。
- `HeroID string`：在固定记录的可选 `hero_id` / `hero_ids` 扩展字段中精确匹配。
  D 当前模型与测试数据 `k001` **没有**英雄关联字段，因此 `HeroID:"h001"` 返回空；
  待 D 补充后装配层可填充。固定数据缺失该字段时该记录一律不匹配。

**不包含 `UserID` 或 `SessionID`**：[SearchRequest](../../server/internal/openviking/model.go#L22-L32)
没有这两个字段，反射回归见 [identity_test.go](../../server/internal/openviking/identity_test.go#L226-L313)。
共享知识检索保持无会话、确定性：候选真实实现映射到无会话的 `find`，而不是带
`session_id` 的 `search`；该映射及效果**未实测**。`Search` 不要求登录，匿名可用；
固定实现不读取或按身份过滤，context 带认证用户时结果与匿名相同。

### 5.2 固定检索的匹配、过滤、计分与返回

固定实现只用于联调，**不是**真实向量/语义检索，规则均可在
[fixed.go](../../server/internal/openviking/fixed.go) 核对：

1. **匹配候选**：文本集合为 `Title`、`Summary`、渲染后的 `Content`、`Type`，以及
   `KnowledgeRecord` 可选 `keywords`/`tags`；任一字段包含归一化查询即候选。
   `go test` 验证“李白”“  李白 ”、`HERO`/`HeRo` 命中；中文数据没有内置拼音映射，
   `"li bai"` 默认不命中。
2. **计分**：`Score = 2.0*标题命中 + 1.0*摘要命中 + 0.5*正文命中`，每字段按“是否
   包含”只计一次（0/1）。`Type`、`keywords`、`tags` 只参与候选判定，不加分，
   所以仅它们命中时 `Score=0` 但仍返回。真实实现的分数可能为 0，不得依赖。
3. **过滤**：先按 `GameVersion` 精确过滤，再应用 `Filter`；状态**不过滤**。D 的
   `k001` 是 `draft`，仍会返回以满足联调；测试也验证 `offline` 记录仍被固定实现
   返回。`status` 发布态约束属于后续真实实现（**未实测**）。
4. **排序与 TopK**：按 `Score` 降序；同分按 `knowledge_id` 升序稳定排序；同 ID
   重复记录保持输入顺序。最后截取至多 `k` 条。
5. **空结果与错误**：无命中且无错误时始终返回**非 nil 空切片**，JSON 编码为 `[]`；
   任何错误路径返回 `nil` 切片。`Query` 空白或 `ctx == nil`（`Search(nil, …)`，
   返回包装的 `ErrInvalidArgument`，不是 `ErrUnauthenticated`）→ `ErrInvalidArgument`；已取消
   context → `context.Canceled`；超时 → 同时满足 `errors.Is(err,
   ErrUpstreamTimeout)` 与 `errors.Is(err, context.DeadlineExceeded)`。
6. **副本隔离与并发**：每次调用重新分配结果切片与 `*Source`；修改上次返回值或
   构造后修改调用方的 `Items`/`Aliases` 均不影响检索器。构造后只读，支持并发。

### 5.3 `FixedOptions` 与可选别名

见 [FixedOptions / fixed.go](../../server/internal/openviking/fixed.go#L68-L88) 与
[DefaultTopK / MaxTopK](../../server/internal/openviking/fixed.go#L15-L28)：

| 字段 | 说明 |
| --- | --- |
| `DataPath string` | 按进程工作目录解析并从 JSON 文件加载，支持单个对象（D 的 `knowledge.json`）或对象数组；从 `server/` 启动用 `testdata/knowledge/knowledge.json`；为空且 `Items==nil` 时使用包相对默认路径（仅包内测试/示例）。文件内每条记录须有非空 `knowledge_id` 与 `title`，`[]` 是合法零数据集；误传 API 包装 JSON 会初始化失败 |
| `Items []KnowledgeRecord` | 显式注入固定数据；非 nil 优先于 `DataPath`，空切片表示合法空数据集；`nil` 才读文件 |
| `TopK int` | 覆盖检索器默认值；`<=0` 用 `DefaultTopK`，`>MaxTopK` 截到 20；只影响 `req.TopK<=0` |
| `Now func() time.Time` | 为未来测试预留，当前固定检索不使用时间、不参与排序 |
| `Aliases map[string][]string` | 仅联调/测试用的显式别名表：键为别名短语，值为目标 `knowledge_id`。查询归一化后**包含**归一化键时，对应 ID 成为候选（仍受版本/过滤约束）；别名本身不加分。默认不配置；构造时复制，不受调用方后续修改影响 |

`Aliases` 示例（仅用于把 C 的首问映射到固定数据）：
`Aliases: map[string][]string{"英雄甲团战怎么进场？": {"k001"}}`。不配置时不存在
该问答映射，也没有默认拼音、同义词或向量召回。

`FixedKnowledge{Items []KnowledgeRecord}` 是保留的固定知识内存快照类型，
当前没有公开 API 接受或返回它；`NewFixedRetriever` 从显式 `Items` 或 JSON 文件
取得记录后，会复制并预处理为上述只读检索形式，不把内部快照暴露给调用方修改。

## 6. 错误模型与映射

### 6.1 哨兵错误与调用方判断

定义见 [errors.go](../../server/internal/openviking/errors.go#L11-L35)。运行期
契约对外使用这些哨兵，调用方用 `errors.Is`；运行期错误文本不拼接 BaseURL、API Key、
资源 URI、原始 mapper 错误或供应商原始错误码。`NewFixedRetriever` 的构造阶段
读取/解码/必要字段校验错误是例外：它们可能带本地路径，不匹配哨兵，应作为启动/
夹具失败处理。

| 哨兵错误 | 含义 / 触发条件 | HTTP 公共错误码候选（B 后续决定） |
| --- | --- | --- |
| [`ErrInvalidArgument`](../../server/internal/openviking/errors.go#L14) | 请求格式/必填项不合法：空或空白 `Query`、`Search(nil, …)`、知识 ID 空白、非法消息角色、默认映射拒绝的用户 ID；校验在后端调用前 | 400 `invalid_argument` |
| [`ErrUnauthenticated`](../../server/internal/openviking/errors.go#L18) | `ctx` 无当前认证用户（仅会话/记忆等需要身份的入口）；`CallerFromContext` 返回 | 401 `unauthorized`（通常已由 B 的 `RequireUser` 拦截） |
| [`ErrNotFound`](../../server/internal/openviking/errors.go#L22) | 后端 404：知识/会话/记忆不存在或不在当前用户可见范围；本期仅定义，固定检索不返回 | 404 `not_found` |
| [`ErrUpstreamTimeout`](../../server/internal/openviking/errors.go#L26) | 后端超时或 `context.DeadlineExceeded`；定义包装 `context.DeadlineExceeded`，两种 `errors.Is` 同时成立 | 504 `upstream_timeout` |
| [`ErrUnavailable`](../../server/internal/openviking/errors.go#L30) | 连接失败、5xx、限流耗尽或未配置实现；本期仅定义（nil `FixedRetriever` 也会返回该哨兵包装） | 建议新增 503 `service_unavailable`，见下 |
| [`ErrUpstream`](../../server/internal/openviking/errors.go#L34) | 未分类供应商业务错误；真实映射不在本期代码中 | 500 `internal_error` |
| 无新哨兵：`context.Canceled` | 调用方主动取消，**原样透传**，不映射成超时/504 | 由调用链按取消处理 |

**自定义 mapper 错误脱敏**：`CallerFromContext` 不把 `mapper.Map` 返回的原始
`err.Error()` 拼接进对外错误。自定义 mapper 失败时公共错误文本固定为
`openviking: map user id: mapper failed`；原始错误只保存在内部 `Unwrap` 链中，
`errors.Is`/`errors.As` 分类能力保留。即使原始错误含虚拟用户 ID、上游地址或其他
内部细节，也不会进入调用方看到的错误文本；回归测试
[identity_test.go:103-131](../../server/internal/openviking/identity_test.go#L103-L131)
使用含 `test-only-42` 的原始错误验证该边界。默认映射器校验失败仍可通过
`errors.Is(err, ErrInvalidArgument)` 识别，自定义 mapper 包装的分类哨兵也仍可通过
`errors.Is` 判断。

`contextError` 的映射见 [errors.go:42-55](../../server/internal/openviking/errors.go#L42-L55)：

```go
evidences, err := retriever.Search(ctx, openviking.SearchRequest{Query: "李白"})
switch {
case errors.Is(err, openviking.ErrInvalidArgument):
    // 本地参数错误
case errors.Is(err, context.Canceled):
    // 调用方取消，不要当成上游超时
case errors.Is(err, openviking.ErrUpstreamTimeout): // 同时也满足 errors.Is(err, context.DeadlineExceeded)
    // 上游超时
case errors.Is(err, openviking.ErrUnavailable):
    // 依赖不可用
}
```

包装约定为 `fmt.Errorf("openviking: search: %w", err)` 等，保留 `errors.Is` 链。
`ErrUpstreamTimeout` 已由 `fmt.Errorf("openviking: upstream timeout: %w",
context.DeadlineExceeded)` 定义，因此任一上层 `%w` 包装后仍可同时被两个条件识别；
`context.Canceled` 不会误判为 `ErrUpstreamTimeout`。固定检索同步校验，超时/取消
发生在计算前，所有错误路径返回 nil 切片。

**对 B 的 HTTP 公共码提案（Q8）**：`docs/api/README.md` 当前预留了
`invalid_argument`、`unauthorized`、`forbidden`、`not_found`、`upstream_timeout`、
`internal_error`，没有“依赖暂时不可用”的公共码。建议新增
`service_unavailable`（HTTP 503）承载 `ErrUnavailable`：可重试的依赖故障与
不可归类的内部错误 `internal_error` 语义不同，也不同于超时 504，便于客户端退避。
**本期不修改 B 的 `docs/api/README.md` 或 `internal/httpapi`**，由 B 决定是否
采纳及命名。

### 6.2 后续真实适配器的错误映射约定（未实测）

以下仅写入文档，**本期代码没有实现真实映射**。官方 SDK `Error{Code, Message,
Details, StatusCode}` 等字段与上游返回码均基于官方资料整理，**未实测**：

| 候选上游情况（**未实测**） | 本包对外哨兵 |
| --- | --- |
| `Error{Code: "NOT_FOUND", StatusCode: 404}` 或等价不存在响应 | `ErrNotFound`（不得区分“不存在”与“无权看见”以免泄漏） |
| `Code == "INVALID_ARGUMENT"` 或其他 400 类 4xx | `ErrInvalidArgument` |
| HTTP 429 限流耗尽、5xx、连接/网络失败 | `ErrUnavailable` |
| `context.DeadlineExceeded` 或后端超时类错误 | 包装 `ErrUpstreamTimeout`（保留 deadline 链） |
| 其他供应商业务错误 | `ErrUpstream` |
| 调用方 `context.Canceled` | 原样透传，不映射为超时 |

供应商 `Code`、`Message`、`Details`、HTTP 响应原文和账号/API Key 只能保留在
适配器内部结构化日志或内部 `detail` 字段，不进入公共错误文本。真实重试策略、
默认超时、429/5xx 细节**未实测**（见 §9）。

## 7. 会话与记忆接口草案（只定义，未实现）

> 本节全部是后续对接约定。`server/internal/openviking` 只定义类型与接口，不提供
> `SessionStore`/`MemoryStore` 的 stub 或实现，不保存消息/记忆，不注册 HTTP 路由，
> 不导入不存在的 `internal/session`。涉及 OpenViking 真实会话、记忆、隔离能力的
> 内容**均未实测**。

### 7.1 接口、类型与语义

相关类型见 [model.go:95-174](../../server/internal/openviking/model.go#L95-L174)，
接口见 [interfaces.go:37-57](../../server/internal/openviking/interfaces.go#L37-L57)。
可由后续实现或测试替身直接实现以下签名（测试替身不放入本包）：

```go
type SessionStore interface {
    AppendMessage(ctx context.Context, sessionID string, msg Message) (MessageReceipt, error)
    ListMessages(ctx context.Context, sessionID string, page HistoryPage) (MessagePage, error)
}

type MemoryStore interface {
    ListMemories(ctx context.Context, query MemoryQuery) ([]Memory, error)
}
```

| 类型 | 字段 / 值 | 约定 |
| --- | --- | --- |
| `MessageRole` | `MessageRoleUser="user"`、`MessageRoleAssistant="assistant"`、`MessageRoleSystem="system"` | 白名单；适配器转换为 OpenViking 接受的 role，非法角色应返回 `ErrInvalidArgument`（真实转换**未实测**） |
| `Message` | `Role`、`Content`、`CreatedAt` | 待追加的一条消息，无用户字段；归属由 context 与显式 `sessionID` 决定 |
| `MessageReceipt` | `SessionID`、`MessageID`、`AcceptedAt` | 受理回执；`MessageID` 为供应商中立标识，真实生成/映射**未实测** |
| `HistoryPage` | `Limit`、`BeforeMessageID` | 游标式分页，避免追加日志上 offset 漂移。`Limit<=0` 默认 `DefaultHistoryLimit=20`，上限 `MaxHistoryLimit=100`；为空的历史列表也应返回可序列化空切片。相关常量见 [model.go:119-124](../../server/internal/openviking/model.go#L119-L124) |
| `MessagePage` | `Messages`、`NextCursor`、`HasMore` | 本页消息、下一页游标与是否还有更早消息；`NextCursor` 由实现生成，调用方不自行猜测（Q6） |
| `MemoryCategory` | `profile`、`preferences`、`entities`、`events`、`experiences` | 与总体设计记忆分类一致；常量名为 `MemoryCategory*` |
| `MemoryQuery` | `Query`、`Categories`、`Limit` | `Categories` 非空时按类别筛选；`Limit` 默认/上限由后续实现约定（本期未冻结，不发明语义）；**不含 UserID** |
| `Memory` | `MemoryID`、`Category`、`Summary`、`Content`、`UpdatedAt`、`Confidence` | 供应商中立视图；**不含 URI**，`MemoryID` 供应商中立，真实生成规则待定（Q9） |

### 7.2 身份、会话 ID 与记忆作用域来源

| 输入 | 唯一可信来源 | 规则 |
| --- | --- | --- |
| 当前认证用户 | `auth.CurrentUser(ctx)`：B 的认证边界用 `auth.WithCurrentUser` 写入、`httpapi.RequireUser` 保护 HTTP | 适配层每次调用都从 `ctx` 读取，不信任请求体、查询参数、请求头或任意自定义 context 值 |
| OpenViking `user_id` | `CallerFromContext(ctx, mapper)` 读取 `auth.User.ID` 后经 `UserIDMapper.Map` 映射得到 `Caller.OpenVikingUserID` | 无用户/空 ID → `ErrUnauthenticated`；mapper 为 nil 时使用默认恒等校验 `^[a-zA-Z0-9_.@-]{1,128}$`；非法 ID → `ErrInvalidArgument`；自定义 mapper 错误对外固定为 `openviking: map user id: mapper failed`，不暴露原始文本但保留 `errors.Is` 链；自定义 mapper 返回空/全空白 → 包装 `ErrUnauthenticated`。真实 OpenViking ID 校验、映射表与生命周期**未实测** |
| 会话 ID | B 的会话索引创建并核验归属（`OwnsSession` 属 B/C 侧边界），由 C 显式传入 `AppendMessage`/`ListMessages` 的 `sessionID` | 适配层**不生成** `sessionID`；空 ID → `ErrInvalidArgument`；不做越权归属判断（B/C 已核验），但真实适配器内部须将 ID 作为路径段安全编码。会话隔离**未实测** |
| 记忆作用域 | 同上的 `CallerFromContext` 映射结果；未来 `MemoryStore` 必须用它限定查询/读写 | `MemoryQuery` 不含 `UserID`，调用方不能指定目标用户；真实按用户隔离/删除能力**未实测** |
| 认证凭据 / 服务地址 | 仅服务端配置/密钥系统，由后续真实 Client 的 `Config`/环境注入 | 不进入任何接口参数、请求类型、返回值或错误文本；候选环境变量见 §8.6（**未实测**） |

`SearchRequest`、`SearchFilter`、`MemoryQuery`、`Message`、`HistoryPage` 均不含
`UserID`/`SessionID` 字段；`SearchRequest` 是共享知识检索请求，**永远不携带
session_id**。`SessionStore` 的 `sessionID` 是独立显式参数，不是伪造用户身份的
入口。`identity_test.go` 通过反射锁定这些结构体字段，并用仅含伪造 `user_id`
context 值的用例证明它不能替代 `auth.CurrentUser`。

安全边界：默认映射器采用的正则只校验字符集/长度，`"."`、`".."` 等值也满足正则，
**字符集校验不是路径穿越防护**。真实适配器不得把 `OpenVikingUserID` 或
`sessionID` 直接拼接进 URI，必须作为路径段安全编码（或在后续映射器/适配层额外
拒绝危险值）；该加固与真实 OpenViking 路径行为**未实测**。

### 7.3 B / C / E 后续分工与调用时机

| 参与方 | 后续需要提供或执行 |
| --- | --- |
| B | 继续作为唯一认证边界写入 `auth.User`；在会话索引维护会话创建与归属核验，为 C/适配层提供 **`OwnsSession`** 的已核验结果；在 HTTP/授权边界提供当前用户作用域的 **`Memories`** 能力（查询/管理接口与元数据），不得让客户端直接指定 `user_id`。本期不改 B 模块，不新增 HTTP 路由 |
| C | 当前只在装配处使用 `KnowledgeRetriever`；后续接入时在回答成功后按顺序追加 `user` 与 `assistant` 两条消息（`AppendMessage`），传入 B 已核验归属的 `sessionID`；历史通过 `ListMessages` 的游标读取，记忆查询通过 `MemoryStore.ListMemories`，不自行构造 `user_id`。本期不改 `internal/agent` |
| 未来会话/记忆适配器（E 与 B 协作） | 在 `internal/openviking` 接口后实现真实或测试替身：入口先 `CallerFromContext`，校验空 `sessionID`/角色，再调用真实后端；仅使用映射后的用户 ID 限定访问。OpenViking 的 `CreateSession`/`AddMessage`/`GetSessionContext`/`SearchContext` 等映射**未实测** |

当前没有真实的会话/记忆存取、持久化或隔离实现；以上职责与调用时机是下一阶段
实现依据，不是已交付功能。

## 8. 部署与 Go 接入候选方案（全部未实测）

> **整节均为依据官方资料整理的候选方案/工程判断，未部署、未拉取 SDK、未编译调用、
> 未做隔离测试，全部「未实测」。** 本节不构成当前代码能力或选型承诺；实际版本、
> 接口、默认端口、鉴权头与费用等均以真实部署验证为准。本期未修改 `go.mod`（仍为
> 纯标准库，Go 1.26），未新增任何配置或部署文件。

### 8.1 部署候选 A：本地 / Docker 自托管（未实测）

- 候选形态：运行 `openviking-server`，官方资料中的默认监听地址为
  `127.0.0.1:1933`（**未实测**）；本地进程或 Docker 镜像自托管。
- 候选鉴权：`api_key` 模式 + `account`/`user` 层级；服务端保存 root key 或每用户
  key，不把密钥下发客户端（**未实测**）。
- 环境依赖：需要配置 embedding 模型与 VLM 模型凭据/服务、向量库及持久化存储；
  资源开销、模型选型、启动步骤与版本兼容均需下一阶段验证（**未实测**）。

### 8.2 部署候选 B：火山引擎托管 OpenViking（未实测）

- 候选形态：使用火山引擎托管 OpenViking 服务，需要相应账号与 API key，面向
  国内地域（**未实测**）。
- 未确认项：可用区、网络连通、配额、计费、数据驻留、账号/用户隔离能力与托管
  API 兼容性均**未实测**，需部署/商务验证后再决定是否采用。

### 8.3 部署候选 C：Kubernetes / Helm（未实测）

- 候选形态：以 Kubernetes/Helm 编排 OpenViking 及依赖组件（**未实测**）。
- 判断：当前团队规模与阶段 1 范围下暂不推荐；运维复杂度、高可用与备份策略
  尚未评估，**未实测**。

### 8.4 Go 接入候选 1：官方 Go SDK（未实测）

依据官方资料整理的候选 SDK 为 HTTP 客户端 `github.com/volcengine/OpenViking/sdk/go`
（官方资料标注 `go 1.22`，**未实测**）。**本期不引入该依赖**；当前
`internal/openviking` 的生产依赖仅为标准库与 `internal/auth`。以下为候选方法
映射，签名、选项字段、返回值与行为全部**未实测**，实际编码前须重新核对官方版本：

| 本包契约 | 候选 SDK 映射（官方资料整理，**未实测**） |
| --- | --- |
| `KnowledgeRetriever.Search` | `client.Find(ctx, query, &FindOptions{TargetURI: 内部知识资源前缀, Limit: k, Tags/Filter: 版本与类型条件, ReadContent: true, Level: L2})`。共享知识用直接检索 `Find`，不传 `session_id`；目标 URI 前缀、tags/filter 表达力、`ReadContent`/`Level`/`Limit` 语义均**未实测** |
| `KnowledgeWriter.UpsertKnowledge` | `AddResource(ctx, path, &AddResourceOptions{To: 目标资源位置})` 或 `Write`，随后用返回的任务标识轮询；`AddResource` 返回 `task_id`、内容提取/写入为异步（**未实测**）。资源路径候选如 `viking://resources/wzry/<type>/<knowledge_id>/<game_version>/<revision>` 或 flat+tags，仅为内部方案、**未实测**且不对外暴露 |
| `KnowledgeWriter.DeleteKnowledge` | 候选为资源删除/下线类 API 并轮询任务；具体方法、软删除与缓存失效语义待核验，**未实测** |
| `WriteTaskPoller.TaskStatus` | 以内部任务标识调用 `GetTask` 并映射为 `pending`/`running`/`completed`/`failed`；状态取值、重试与终态**未实测** |
| `SessionStore.AppendMessage` | `CreateSession`（会话创建由 B 边界决定）后 `AddMessage`；若需持久提交还涉及 `CommitSession`，调用时机与异步行为**未实测** |
| `SessionStore.ListMessages` | `GetSessionContext` 或会话消息查询；如何映射 `BeforeMessageID`/`NextCursor` 与分页上限**未实测** |
| `MemoryStore.ListMemories` | 候选为 `SearchContext`/`Find` 限定 memory 类型，或 Memory/Content API；知识检索与记忆检索分两个方法调用，不混用 `SearchContext` 多桶结果；具体 API、quota 与分类映射**未实测** |
| 身份与可观测性 | 候选为 `WithOptions(ClientOptions{RequestID: traceID, User: mappedUserID})`、per-user key 或受信网关头转发；`account`/`user` 隔离、每用户 key 是否必须、root key 是否可由网关独占注入均**未实测**。本包 `Caller.OpenVikingUserID` 只应交给此类内部适配层 |
| 错误映射 | SDK `Error{Code, Message, Details, StatusCode}` 按 §6.2 候选映射，厂商 Code 只留在内部日志/detail；真实行为**未实测** |

选型倾向：在依赖体量、许可证、版本更新策略与真实隔离测试完成前，暂倾向评估候选 1，
但不做成依赖决定；无论选 SDK 还是 REST，都保持本包公共签名不变。

### 8.5 Go 接入候选 2：标准库 `net/http` + `encoding/json` 直连 REST（未实测）

- 候选方式：仅用标准库调用 OpenViking REST，例如 `/api/v1/search/find`、
  `/api/v1/resources/...`、`/api/v1/sessions/...`、`/api/v1/search/search`
  （路径依据官方资料整理，**未实测**）。
- 优点：不增加第三方依赖、请求/错误映射可控；代价：需自维护字段、认证头、分页与
  上游版本兼容，测试成本较高。选型仍待评测，**未实测**。

### 8.6 环境依赖与候选配置名（真实服务相关均未实测）

| 依赖 | 本期仓库 / 固定检索 | 真实服务候选（**未实测**） |
| --- | --- | --- |
| Go | 工程 `go 1.26`，纯标准库；本地验证用 Go 1.27.5；`go.mod` 无新增依赖 | 若选官方 SDK，其资料标注 Go 1.22（**未实测**） |
| OpenViking 运行时 | 不需要 | Python 3.13/uv 或官方 Docker 镜像（**未实测**） |
| 模型 | 不需要 | embedding 模型与 VLM 的配置/服务/凭据（**未实测**） |
| 存储 | 仅进程内固定切片，无持久化 | 向量库后端、持久化卷、备份与恢复（**未实测**） |
| 鉴权与网络 | 不需要地址/凭据/网络 | API Key/账号、网络连通、可能的受信网关头（**未实测**） |

**候选环境变量名（工程约定草案，不是上游已确认变量名，且均未实测）**：后续真实
`Config` PR 可评审 `OPENVIKING_BASE_URL`（服务地址）、`OPENVIKING_API_KEY`（服务端
密钥，不进仓库/日志/错误）、`OPENVIKING_ACCOUNT_ID`（若 API 需要账号）、
`OPENVIKING_TIMEOUT`（调用超时）。当前代码不定义 `Config`、不读取任何
`OPENVIKING_*` 环境变量；真实变量名以官方文档和部署验证为准（**未实测**）。用户
标识来自请求的 `auth.User` 映射而非全局配置。

## 9. 待验证事项与下一阶段计划

### 9.1 待验证清单（全部未实测）

| 事项 | 疑问 / 当前假设 | 验证方法 | 建议负责方 |
| --- | --- | --- | --- |
| 用户隔离（**未实测**） | `api_key` 模式下是否必须 per-user key？root key + `trusted` 头转发能否只由 B 的认证边界注入？假设客户端永远不接触 key/上游 user 参数 | 部署真实服务，至少 2 个测试账号；整理用户 A/B 的会话、记忆、资源读写删矩阵，逐一尝试跨用户读取/写入/删除/列举，预期 0 泄漏；检查代理是否剥离/覆盖客户端伪造头与 `user_id`；记录日志脱敏 | E 主责，B 配合认证/网关 |
| `user_id` 映射与路径安全（**未实测**） | 内部 `auth.User.ID` 能否直接作为 OpenViking `user_id`？真实字符集/长度限制为何？用户删除、改名后记忆归属如何处理？默认正则会接受 `"."`/`".."`，真实适配器如何避免路径穿越或规范化越界？ | 用边界字符、超长/Unicode ID 及 `"."`/`".."`、点号开头 ID 对真实服务/适配器验证；核对官方 ID 校验并做路径段编码/拒绝加固；模拟改名/删除并检查旧记忆可见性；若需稳定映射表，由 B 持久化索引并测试迁移 | B + E |
| 共享知识与个人记忆混淆（**未实测**） | 同时检索共享资源与个人记忆是否会混淆引用或污染权限？`SearchContext` quotas 如何分域？当前假设是知识、记忆分别调用、不混用多桶结果 | 构造共享知识与个人记忆相似主题的数据，分别调用并核对结果来源、引用字段和权限；真实配置下验证 quotas/资源类型过滤 | E + C |
| 版本/修订过滤（**未实测**） | 上游 tags/filter 语法能否精确表达 `game_version`、`revision`、`knowledge_id`、`type`？路径用分层 `viking://resources/wzry/<type>/<knowledge_id>/<game_version>/<revision>` 还是 flat+tags？多版本主版本取哪个？ | 写入多版本/多修订/多类型样本，逐项查询并核对命中；测试更新/下线旧版本是否仍被召回；记录上游实际支持的过滤字段与限制 | D + E |
| 写入异步性（**未实测**） | `AddResource` 返回 task_id 后何时可查询/可重试/幂等？失败重试是否重复写入？更新与下线如何排除旧版本？ | 对真实服务注入重复 Upsert、超时/重试、进程崩溃后轮询，核对任务状态、资源版本与重复条目；定义 outbox 补偿与幂等键 | E + D |
| 正文渲染与对齐（**未实测**） | D 的结构化 `content` 由谁渲染成检索文本？各知识类型 schema 是否需要专用渲染？是否由 D 提供 `rendered_text` 或 `hero_id`？ | 收集各类型样本，比较固定渲染、D 渲染与真实模型检索质量；评审 D 新增 `hero_id`/`rendered_text`；另开小 PR 评估将镜像替换为类型别名或引入 D 渲染函数 | D + E |
| `find` vs `search`（**未实测**） | 共享知识假设用无会话 `find`，真实结果质量、`read_content` 返回字段、`limit` 上限、分页/`node_limit`、score 语义如何？是否需要 rerank/embedding 模型？ | 对同一查询对照 `find` 与带/不带 session 的 `search`，评估准确性、延迟、确定性与引用完整性；核对官方分页/节点上限并做容量测试 | E + C |
| 超时/重试/限流（**未实测**） | 默认超时值多少？是否自动重试（尤其 Write 幂等）？5xx/429/网络错误如何分类与退避？ | 用故障注入/代理模拟延迟、断连、429、5xx、半开连接；记录重试次数、延迟分位、幂等与错误映射；评审超时配置与上下文取消传播 | E + B |
| 自托管资源开销（**未实测**） | embedding/VLM 模型成本、延迟、显存/内存与存储备份如何？持久化数据如何恢复？ | 在目标硬件压测不同知识与会话规模，记录吞吐/延迟/成本；演练持久卷快照、恢复与滚动升级；与托管方案比较 | E + 运维/部署负责人 |

### 9.2 下一阶段计划（当前未实施、未实测）

1. **部署验证**：选择候选 A 或 B 做真实环境验证，按 §9.1 前两项完成至少两账号的
   隔离测试并记录结果；再决定 `Config`、环境变量和密钥注入方式（均未实测）。
2. **真实适配器**：在同一 `KnowledgeRetriever`/`KnowledgeWriter`/`WriteTaskPoller`
   签名后实现真实 Client（候选 SDK 或 REST），固化错误映射、超时/重试、任务补偿；
   保留 `FixedRetriever` 作为无外部依赖的契约测试替身。
3. **会话与记忆**：与 B/C 确认 `OwnsSession`、`Memories`、游标分页和追加时机，
   再实现真实适配器并与 B 的授权边界联调；必须用跨用户测试证明隔离（未实测）。
4. **D 模型对齐复核**：PR #16 已合入 `develop`，当前由字段对齐测试约束镜像结构；
   后续另开小 PR 决定保留镜像还是改为 `internal/knowledge` 类型别名，并补充
   `hero_id`/正文渲染约定。任何真实部署、SDK 调用或隔离结论在验证前都保持「未实测」。

## 10. 协作确认记录与变更记录

### 10.1 Q1–Q10 采用结果

本 PR 的契约均按既定默认决策实施，**不等待确认，不构成阻塞**。下表记录默认决策与
后续确认方；涉及真实 OpenViking 的能力仍均未实测。

| # | 问题摘要 | 本期采用默认 / 实现结果 | 需确认方 | 状态 |
| --- | --- | --- | --- | --- |
| Q1 | `SearchRequest` 是否 `{Query, GameVersion, TopK}` + `Filter` | 采用；`Filter==nil` 与 C 提案兼容，见 [model.go](../../server/internal/openviking/model.go#L22-L32) | C（#3） | 已按默认实现，待评审 |
| Q2 | `TopK` 超上限截断还是报错 | `<=0` 用默认 5，`>20` 截到 20，不报错；`FixedOptions.TopK` 可覆盖默认 | C | 已按默认实现，待评审 |
| Q3 | `Evidence` 是否提供 `Type/Summary/Source/Score` | 提供；不含 URI；固定 `Score` 有值、真实实现可能为 0，调用方不得依赖 | C、D | 已按默认实现，待评审 |
| Q4 | 是否提供 `KnowledgeIDs`/类型/英雄过滤 | 提供可选 `Filter`；`k001` 无英雄字段，`HeroID` 过滤默认空，待 D 补充 | C、D | 已按默认实现，待评审 |
| Q5 | 写入正文由谁渲染，D 是否补 `hero_id`/`rendered_text` | 适配层收 `string`；固定读取对常见 JSON 字段降级渲染，不解释写入的 D 类型专有结构 | D（#4） | 已按默认实现，待评审 |
| Q6 | 会话历史是否用游标 | 采用 `BeforeMessageID` + `NextCursor`/`HasMore`；默认 20、上限 100；无实现 | B、C | 已按默认定义，待评审 |
| Q7 | 内部用户 ID 是否直接作 OpenViking `user_id` | 保留 `UserIDMapper`；默认恒等+字符集/长度校验，nil 用默认，映射规则与持久化待验证（未实测） | B（#2） | 已按默认实现，待评审 |
| Q8 | 是否新增 503 `service_unavailable` 公共码 | 定义 `ErrUnavailable`；本文仅建议 B 后续新增 503，未改 `docs/api/README.md`/HTTP 层 | B | 已按默认定义，B 待决定 |
| Q9 | `Memory` 是否带 URI、MemoryID 谁生成 | 不带 URI；`MemoryID` 供应商中立，真实生成规则后续再定 | B、后续 | 已按默认定义，待评审 |
| Q10 | 是否纳入 OpenViking HTTP 路由/记忆接口 | 不纳入；本期仅 Go 内部接口，不新增 HTTP 路由 | B、C | 已按默认实现，待评审 |

### 10.2 协作说明与仓库现状记录

- **基线与范围**：`feat/openviking-init` 基于已合入 PR #16 的 `develop`；未修改
  `server/go.mod` 或任何受保护目录/入口，未引入第三方依赖，也未提交本地交接/评审
  记录文件。
- **PR #16（D）已合入**：`internal/knowledge` 与
  [统一测试数据](../../server/testdata/knowledge/knowledge.json) 已由 `develop` 跟踪；
  本 PR 直接引用仓库内测试数据，不再另行复制或维护测试数据副本。适配层仍保留内部
  镜像 `KnowledgeRecord` 而不导入 D 包，由字段对齐测试对照
  [D 的模型](../../server/internal/knowledge/model.go) 防止漂移；后续另开小 PR 评估
  类型别名。未发现需要变更设计的仓库冲突。
- **PR #14（C）提案**：其 `SearchRequest`/`Evidence` 主干已被本契约吸收并向后兼容
  扩展 `Type/Summary/Source/Score/Filter`；本期不改 `internal/agent`，后续由 C 在
  独立 PR 的装配处适配 `Lookup`。
- **PR #17（本 PR）复审修订**：按复审意见补充 `server/` 启动目录的初始化示例与
  可复现测试、自定义 mapper 原始错误脱敏与回归测试、文件加载必要字段校验，并刷新
  PR #16 合入状态、数据来源及本文代码锚点；Mock 仍保持简单确定性规则，不引入真实
  OpenViking 或扩展评分模型。
- **B 的公共错误码**：`docs/api/README.md` 尚无 `service_unavailable`，因此只在
  §6.1 作为提案记录，未擅自修改 B 的公共文档或实现；其余错误按现有公共码映射。
- **权限边界**：会话归属、会话 ID 生成、记忆授权由 B/C 后续边界负责；本期只冻结
  Go 接口、可信身份入口、空 ID 拒绝与不接收 `user_id` 的请求形状，真实隔离未实测。

### 10.3 变更记录

| 日期 | 版本 | 变更 |
| --- | --- | --- |
| 2026-12-22 | 初始阶段 1 | 新增 `internal/openviking` 公共类型、五组接口、错误与超时链、身份解析、`FixedRetriever` 及测试；复用 D 的统一测试数据 `knowledge.json`（PR #16 已合入，现由仓库 `develop` 跟踪）；新增本文记录契约、字段映射、候选接入方案与未实测待验证事项 |
| 2026-12-23 | PR #17 复审修订 | 补充从 `server/` 启动时显式 `DataPath` 的示例、可复现测试与文件结构校验；自定义 mapper 错误改为固定安全描述并保留 `errors.Is` 分类，新增含虚拟用户 ID 原始错误的回归测试；更新 PR #16 已合入、数据来源、协作记录与代码行号锚点 |
