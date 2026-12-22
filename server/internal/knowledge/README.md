# 知识模块（D）

## 1. 模块职责

知识模块负责王者荣耀游戏知识的数据模型、知识元数据约定、搜索与详情接口契约。

第一阶段主要完成：

1. 定义统一的知识数据结构。
2. 提供一条供 C、E、F 共同使用的测试知识数据。
3. 约定知识搜索和详情接口。
4. 明确知识 ID、游戏版本和内容修订号之间的关系。
5. 与 B 对齐数据库命名、类型和模块责任边界。

第一阶段暂不实现真实知识检索、真实知识业务表、审核发布流程和真实攻略内容。

知识模块实现 `app.Module` 接口，由 `cmd/server/main.go` 统一装配，不自行启动 HTTP 服务。

## 2. 目录结构

```text
internal/knowledge/
├── model.go
└── README.md

testdata/knowledge/
└── knowledge.json
```

统一测试数据文件：

`server/testdata/knowledge/knowledge.json`

C、E、F 应使用这份统一测试数据进行接口联调，不要分别创建不同的测试知识 ID。

## 3. 知识数据模型

### 3.1 通用字段

知识数据模型定义在 `model.go` 中。

| Go 字段 | JSON 字段 | 类型 | 说明 |
|---|---|---|---|
| KnowledgeID | knowledge_id | string | 知识稳定 ID |
| Title | title | string | 知识标题 |
| Type | type | KnowledgeType | 知识类型 |
| Summary | summary | string | 知识摘要 |
| Content | content | json.RawMessage | 类型专有的结构化正文 |
| Source | source | KnowledgeSource | 内容来源 |
| GameVersions | game_versions | []string | 适用游戏版本 |
| Revision | revision | int | 内容修订号 |
| Status | status | KnowledgeStatus | 知识生命周期状态 |
| UpdatedAt | updated_at | time.Time | 更新时间 |

所有对外 JSON 字段使用小写 snake_case。

### 3.2 知识类型

当前定义以下知识类型：

| 类型值 | 含义 |
|---|---|
| hero | 英雄知识 |
| hero_combo | 英雄连招 |
| team_comp | 阵容知识 |
| matchup_scene | 对局场景 |
| gameplay_guide | 玩法攻略 |

不同知识类型可以拥有不同的正文结构，但必须保留统一的通用字段。

例如，英雄知识可以在 `content` 中包含技能、玩法等内容；阵容知识可以包含英雄组合、位置分配和阵容说明。

以后新增装备知识等类型时，应优先扩展类型专有正文结构，不随意修改通用字段。

这样可以保证搜索列表、知识详情和 AI 引用继续使用统一字段。

### 3.3 知识生命周期状态

当前约定以下状态：

| 状态值 | 含义 |
|---|---|
| draft | 草稿 |
| pending_review | 待审核 |
| published | 已发布 |
| expired | 已过期 |
| offline | 已下线 |

第一阶段统一测试数据使用 `draft` 状态，仅用于接口联调，不代表真实审核或发布状态。

### 3.4 游戏版本与内容修订号

知识 ID、游戏版本和内容修订号是三个不同概念：

- `knowledge_id`：标识一条稳定的知识记录。
- `game_versions`：表示知识适用的游戏版本，可以包含一个或多个版本。
- `revision`：表示知识内容的修订号。

例如：

```json
{
  "knowledge_id": "k001",
  "game_version": "TEST_VERSION",
  "revision": 1
}
```

含义：

- `k001` 表示同一条知识。
- `TEST_VERSION` 表示适用的游戏版本。
- `revision: 1` 表示该知识内容的第一次修订。

游戏版本变化不等于内容修订，内容修改也不应通过修改 `knowledge_id` 表示。

AI 引用建议至少记录 `knowledge_id`、游戏版本和 `revision`，以便准确定位被引用的知识内容。

## 4. 搜索与详情接口约定

以下为第一阶段接口契约草案，需要与 F、C、E 联调确认。

所有接口遵循项目公共 HTTP 规范：

- API 前缀为 `/api/v1`。
- 请求和响应使用 JSON。
- 成功响应使用统一的 `trace_id` 和 `data`。
- 失败响应使用统一的 `trace_id` 和 `error`。
- 不允许知识模块自行定义公共响应外壳。

具体规范见：

`docs/api/README.md`

### 4.1 知识搜索接口

**请求方式：**

`GET /api/v1/knowledge/search`

查询参数：

| 参数 | 必填 | 类型 | 说明 |
|---|---|---|---|
| q | 是 | string | 搜索关键词 |
| type | 否 | string | 知识类型筛选 |
| game_version | 否 | string | 适用游戏版本筛选 |
| page | 否 | int | 页码，默认 1 |
| page_size | 否 | int | 每页数量，默认 10 |

搜索列表建议返回以下字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| knowledge_id | string | 知识 ID |
| title | string | 知识标题 |
| type | string | 知识类型 |
| summary | string | 知识摘要 |
| game_versions | array | 适用游戏版本 |
| revision | int | 内容修订号 |
**测试数据说明：**

当前搜索响应中的 `k001` 为第一阶段联调测试数据。
联调阶段允许搜索接口返回该测试数据，以便验证搜索与详情接口的关联关系。

正式环境中，搜索接口原则上只返回 `published` 状态的知识，
不应将 `draft`、`pending_review` 或 `offline` 状态的知识展示给普通用户。
**成功响应示例：**

```json
{
  "trace_id": "test-request",
  "data": {
    "items": [
      {
        "knowledge_id": "k001",
        "title": "测试用：李白英雄玩法",
        "type": "hero",
        "summary": "用于验证知识搜索、详情查询和 AI 引用的数据，不代表真实攻略。",
        "game_versions": [
          "TEST_VERSION"
        ],
        "revision": 1
      }
    ],
    "total": 1,
    "page": 1,
    "page_size": 10
  }
}
```

**无搜索结果时：**

搜索无结果属于正常业务情况，不应返回 HTTP 404。

建议返回 HTTP 200：

```json
{
  "trace_id": "test-request",
  "data": {
    "items": [],
    "total": 0,
    "page": 1,
    "page_size": 10
  }
}
```

### 4.2 知识详情接口

**请求方式：**

`GET /api/v1/knowledge/{knowledge_id}`

路径参数：

| 参数 | 类型 | 说明 |
|---|---|---|
| knowledge_id | string | 知识稳定 ID |

例如：

`GET /api/v1/knowledge/k001`

详情成功时返回完整知识数据，包括：

- knowledge_id
- title
- type
- summary
- content
- source
- game_versions
- revision
- status
- updated_at

**知识不存在时：**

返回 HTTP 404，使用项目公共错误码：

`not_found`

错误响应示例：

```json
{
  "trace_id": "test-request",
  "error": {
    "code": "not_found",
    "message": "知识不存在"
  }
}
```
### 4.2.1 AI 知识引用约定

AI 回答引用知识时，使用以下字段定位知识内容：

| 字段 | 类型 | 说明 |
|---|---|---|
| knowledge_id | string | 知识稳定 ID |
| game_version | string | 本次引用对应的具体游戏版本 |
| revision | int | 本次引用对应的内容修订号 |

其中：

- `knowledge_id` 用于定位知识条目。
- `game_version` 用于区分适用的游戏版本。
- `revision` 用于区分同一知识在同一版本下的内容修订。
- 游戏版本更新不等于内容修订号自动增加。
- 内容修改时，应通过 revision 区分不同修订版本。

第一阶段统一测试引用：

- knowledge_id：k001
- game_version：TEST_VERSION
- revision：1

### 4.3 鉴权约定

第一阶段建议采用以下鉴权方式：

| 接口类型 | 鉴权要求 |
|---|---|
| 知识搜索 | 暂不要求登录 |
| 知识详情 | 暂不要求登录 |
| 知识运营管理 | 后续要求登录并检查管理角色 |
| 知识审核与发布 | 后续要求登录并检查管理角色 |

以上为第一阶段联调方案，最终以 B、C、D、E、F 评审确认为准。

鉴权规范见：

`docs/api/auth-context.md`

## 5. 数据库约定

本节遵循项目公共数据库规范，具体业务表设计需要与 B 共同确认。

### 5.1 环境和改表方式

- 数据库暂定 PostgreSQL 16。
- 使用标准 SQL 和 Go `database/sql`。
- 数据库迁移统一由 `internal/db/migrate` 管理。
- 迁移文件放在 `server/migrations/`。
- 迁移文件命名格式为 `<version>_<name>.sql`。
- 迁移版本按升序管理。
- 不允许业务模块自行创建数据库连接池。
- 第一阶段知识模块暂不创建真实业务表。
-  每个迁移文件在独立事务中执行。
- 迁移成功后，将版本记录写入 `schema_migrations`。

### 5.2 命名与字段类型

统一约定：

- 数据库表名使用小写 snake_case。
- 数据库字段名使用小写 snake_case。
- 对外 JSON 字段使用小写 snake_case。
- 对外 ID 使用字符串。
- Go 中 ID 字段使用 `string`。
- 数据库外部 ID 默认使用 PostgreSQL `TEXT`。
- 时间字段使用 `TIMESTAMPTZ`。
- 时间统一按 UTC 保存。
- API 时间使用 RFC 3339 格式。

知识相关字段：

| 字段 | Go 类型 | 数据库类型建议 | 说明 |
|---|---|---|---|
| knowledge_id | string | TEXT | 知识稳定 ID |
| title | string | TEXT | 知识标题 |
| type | string | TEXT | 知识类型 |
| summary | string | TEXT | 知识摘要 |
| revision | int | INTEGER | 内容修订号 |
| status | string | TEXT | 生命周期状态 |
| updated_at | time.Time | TIMESTAMPTZ | 更新时间 |

具体主键生成方式、索引设计和业务表结构需要后续评审确认。

### 5.3 模块关系与责任人

| 责任方 | 负责内容 |
|---|---|
| B | 用户、会话索引及公共数据库基础设施 |
| D | 英雄目录、知识元数据、知识版本及审核发布元数据 |
| E | OpenViking 知识正文、会话和个人记忆正文 |
| C | AI 对话、知识引用和回答组织 |
| F | 前端搜索、详情展示和接口调用 |

模块关系约定：

1. 英雄通过 `hero_id` 与知识建立关联。
2. 知识通过 `knowledge_id` 标识。
3. AI 引用通过 `knowledge_id`、游戏版本和 `revision` 定位具体内容。
4. OpenViking URI 与 `knowledge_id` 是不同概念，不可混用。
5. 知识正文由 E 负责 OpenViking 存储，D 负责知识元数据。
6. 跨模块数据库外键需要双方评审，优先通过模块接口协作，不直接读取其他模块的业务表。

### 5.4 知识数据与 OpenViking 的边界

根据项目总体设计：

- OpenViking 负责知识正文和个人记忆内容的存储。
- PostgreSQL 负责知识元数据、版本、审核发布状态及引用映射等结构化信息。
- D 负责知识元数据及相关版本管理。
- E 负责 OpenViking 正文存储和检索适配。

OpenViking URI 用于定位 OpenViking 中的资源，不应直接替代对外使用的 `knowledge_id`。

具体 URI 规则需要与 E 确认。

## 6. 统一测试数据

测试数据文件：

`server/testdata/knowledge/knowledge.json`

当前统一测试数据：

| 字段 | 值 |
|---|---|
| knowledge_id | k001 |
| title | 测试用：李白英雄玩法 |
| type | hero |
| game_versions | TEST_VERSION |
| revision | 1 |
| status | draft |

该数据仅用于第一阶段接口联调，不代表真实游戏攻略，也不应作为实际游戏建议展示给最终用户。

### 6.1 跨模块使用要求

**F：**

- 使用 `k001` 验证搜索接口。
- 从搜索结果中取得 `knowledge_id`。
- 使用同一个 ID 请求详情接口。
- 验证搜索列表与详情数据一致。

**C：**

- 使用 `k001` 作为 AI 引用测试知识。
- 引用时携带游戏版本 `TEST_VERSION` 和修订号 `1`。
- 不应只保存知识标题作为引用标识。

**E：**

- 使用统一测试数据模拟知识检索结果。
- 检索结果中的知识 ID 必须为 `k001`。
- 确保检索结果能够对应到同一条知识详情。

**B：**

- 后续数据库接入时沿用统一知识 ID 和字段约定。
- 数据库迁移由公共迁移机制统一管理。

不得由各模块分别生成不同的测试知识 ID。

## 7. 第一阶段范围与验收

### 7.1 第一阶段交付内容

- [x] 知识通用数据模型初稿
- [x] 统一测试知识 JSON
- [x] 搜索和详情接口契约初稿
- [x] 数据库约定初稿
- [ ] 与 B 确认 PostgreSQL 数据库规范
- [ ] 与 C 确认 AI 引用字段
- [ ] 与 E 确认知识正文和 OpenViking URI 对应关系
- [ ] 与 F 确认搜索和详情接口字段
- [ ] 完成最终联调与 PR

### 7.2 验收标准

1. F 能够根据搜索结果中的 `knowledge_id` 查询对应详情。
2. C 的 AI 引用和 E 的检索结果能够指向同一条知识。
3. 各模块使用相同的 `knowledge_id`、游戏版本和修订号。
4. 搜索无结果时返回空列表，不返回 404。
5. 知识详情不存在时返回统一 `not_found` 错误。
6. 知识模块不破坏项目公共 HTTP 响应和数据库管理规范。

第一阶段只需要一条统一测试数据，不要求提供真实攻略内容或实现完整审核发布流程。
