# Knowledge API

> 本文档定义知识模块第一阶段的 API 契约草案，供 C、D、E、F 角色联调使用。接口实现及字段约定仍需各角色评审确认。

## 1. 基本约定

- API 前缀：`/api/v1`
- 数据格式：JSON
- 字符编码：UTF-8
- 知识 ID：使用字符串（`string`），当前统一测试 ID 为 `k001`
- 成功和失败响应遵循项目公共 HTTP 响应规范，详见 [API 公共约定](./README.md)。

## 2. 知识类型

| 类型值 | 含义 |
|---|---|
| `hero` | 英雄知识 |
| `hero_combo` | 英雄连招知识 |
| `team_comp` | 阵容知识 |
| `matchup_scene` | 对局场景知识 |
| `gameplay_guide` | 玩法攻略 |

## 3. 知识搜索

### 3.1 请求

- **方法：** `GET`
- **路径：** `/api/v1/knowledge/search`

| 参数 | 类型 | 必填 | 默认值 | 说明 |
|---|---|---|---|---|
| `q` | string | 是 | - | 搜索关键词 |
| `type` | string | 否 | - | 知识类型 |
| `game_version` | string | 否 | - | 筛选适用游戏版本 |
| `page` | integer | 否 | 1 | 页码 |
| `page_size` | integer | 否 | 10 | 每页数量 |

### 3.2 成功响应

HTTP 状态码：`200 OK`

```json
{
  "trace_id": "example-trace-id",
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
### 3.3 无搜索结果
无匹配知识时仍返回 HTTP 200 OK，不返回 404。
```json
{
  "trace_id": "example-trace-id",
  "data": {
    "items": [],
    "total": 0,
    "page": 1,
    "page_size": 10
  }
}
```

### 3.4 搜索结果状态约定
第一阶段联调允许搜索接口返回统一测试数据 k001，该数据的状态为 draft。

正式环境面向普通用户的搜索结果原则上只返回 published 状态的知识，不展示 draft、pending_review 和 offline 状态的知识。
## 4. 知识详情
### 4.1 请求
- 方法： GET
- 路径： /api/v1/knowledge/{knowledge_id}
路径参数：
参数	类型	必填	说明
knowledge_id	string	是	知识唯一标识
示例：

GET /api/v1/knowledge/k001
### 4.2 成功响应
HTTP 状态码：200 OK
```json
{
  "trace_id": "example-trace-id",
  "data": {
    "knowledge_id": "k001",
    "title": "测试用：李白英雄玩法",
    "type": "hero",
    "summary": "用于验证知识搜索、详情查询和 AI 引用的数据，不代表真实攻略。",
    "content": {
      "description": "这是一条仅供项目第一阶段接口联调使用的测试数据。",
      "skills": [],
      "gameplay": [],
      "notes": [
        "本条内容为测试占位数据，不应作为实际游戏攻略使用。"
      ]
    },
    "source": {
      "name": "项目第一阶段测试数据"
    },
    "game_versions": [
      "TEST_VERSION"
    ],
    "revision": 1,
    "status": "draft",
    "updated_at": "2026-12-22T00:00:00Z"
  }
}

```
### 4.3 不存在的知识
当 knowledge_id 不存在时，返回 HTTP 404 Not Found，错误码为 not_found。
```json
{
  "trace_id": "example-trace-id",
  "error": {
    "code": "not_found",
    "message": "knowledge not found"
  }
}
```

## 5. AI 知识引用约定
AI 模块引用知识时，使用以下字段标识知识及其适用版本、内容修订号。
字段	类型	说明
knowledge_id	string	知识唯一标识
game_version	string	本次引用对应的具体游戏版本
revision	integer	本次引用的知识内容修订号
示例：
```json
{
  "knowledge_id": "k001",
  "game_version": "TEST_VERSION",
  "revision": 1
}
```

注意：
- 知识实体中的 game_versions 表示该知识适用的游戏版本列表。
- 引用中的 game_version 表示本次引用对应的具体游戏版本。
- revision 表示知识内容的修订号，游戏版本变化不自动增加知识修订号。
- 第一阶段只约定引用标识，不要求实现历史版本正文还原。
- 如需获取知识完整内容，可通过详情接口查询。
## 6. 鉴权约定
第一阶段暂定：
- 知识搜索接口：匿名访问。
- 知识详情接口：匿名访问。
- 后续运营管理、审核和发布接口：要求登录，并检查相应管理角色。
最终鉴权方案以 B、C、D、E、F 角色评审确认为准。
## 7. 公共错误码
知识模块遵循项目统一错误码：
错误码	HTTP 状态码	说明
invalid_argument	400	请求参数不合法
unauthorized	401	未认证
forbidden	403	无权限
not_found	404	知识不存在
upstream_timeout	504	上游服务超时
internal_error	500	服务内部错误
## 8. 第一阶段范围
第一阶段只约定知识数据结构、搜索和详情接口契约，以及统一测试数据。

暂不要求：
- 实现真实知识检索逻辑。
- 实现完整数据库业务。
- 实现审核和发布流程。
- 实现历史版本正文还原。
- 提供真实游戏攻略内容。
具体实现由各角色根据评审后的接口契约推进。
## 9. JSON 响应样例

完整 JSON 样例：

- [知识搜索响应](./examples/knowledge-search.json)
- [知识详情响应](./examples/knowledge-detail.json)
