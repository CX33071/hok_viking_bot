# 项目开发与 Git 协作规范

团队主仓库为 [shensiying/hok_viking_bot](https://github.com/shensiying/hok_viking_bot)。日常开发从主仓库最新的 `develop` 创建任务分支，完成自测后提交 Pull Request（PR），目标选主仓库的 `develop`。阶段验收通过后，由 A 组织将 `develop` 合入 `main`。

模块归属见[项目分工表](./01-项目分工表.md)，首轮任务见[第一阶段开发任务书](./03-第一阶段开发任务书.md)。

## 1. 分支怎么选

| 分支 | 用途 | 示例 |
|---|---|---|
| `main` | 保存经过阶段验收的稳定版本 | 从 `develop` 发起发布 PR |
| `develop` | 集成各模块，供团队联调 | 接收日常任务 PR |
| `feat/*` | 新功能或工程初始化 | `feat/server-init` |
| `fix/*` | 修复缺陷 | `fix/chat-retry` |
| `docs/*` | 文档 | `docs/team-workflow` |
| `refactor/*`、`test/*`、`chore/*` | 重构、测试、工程配置 | `test/session-isolation` |

- 一个独立任务一个分支，名称用英文小写，单词间用短横线。多人修改同一模块时，分支名写清具体任务。
- 不直接推送到团队的 `main` 或 `develop`，不强推公共分支，不删除他人分支。
- 公共框架能启动后尽早独立提 PR，方便依赖方同步。后续功能另开分支。

## 2. 从最新 develop 开始

先运行 `git remote -v` 核对仓库地址，运行 `git status` 确认没有混入其他任务的改动。以下两种方式任选与你的仓库配置对应的一种。

### 直接在团队仓库建分支

适用于大多数成员，`origin` 指向团队仓库。首次克隆可执行以下命令，已有本地仓库可跳过。

```bash
git clone https://github.com/shensiying/hok_viking_bot.git
cd hok_viking_bot
```

以初始化后端为例，在仓库根目录执行以下命令。

```bash
git fetch origin
git switch --no-track -c feat/server-init origin/develop
```

### 在个人 Fork 建分支

`origin` 指向个人 Fork，`upstream` 指向团队仓库。若尚未配置 `upstream`，先执行一次 `git remote add upstream https://github.com/shensiying/hok_viking_bot.git`。

```bash
git fetch upstream
git switch --no-track -c docs/team-workflow upstream/develop
```

两种方式都不需要在本地单独维护 `develop`。下文命令均在自己的任务分支执行。

## 3. 提交、同步与推送

提交格式为 `类型(模块): 变更摘要`。一次提交聚焦一个目的，写清具体行为，例如 `fix(chat): 避免超时重试时重复发送问题`。

```bash
git status
git diff
# 以后端为例，替换为本次修改的文件路径和提交说明
git add -- server/README.md
git diff --cached
git commit -m "docs(server): 补充本地启动步骤"
```

发起 PR 前先提交当前工作，再按自己的仓库配置同步最新的团队代码。

| 工作方式 | 获取更新 | 在当前任务分支合并更新 |
|---|---|---|
| 直接使用团队仓库 | `git fetch origin` | `git merge origin/develop` |
| 个人 Fork | `git fetch upstream` | `git merge upstream/develop` |

遇到冲突时，用 `git status` 找出冲突文件，与相关模块负责人核对预期行为。编辑并移除冲突标记，逐个执行 `git add -- 文件路径`，再运行 `git merge --continue`。如需取消本次未完成的合并，使用 `git merge --abort`。

同步后重新运行相关测试，确认当前分支名，再推送到自己的任务分支。

```bash
git branch --show-current
git push -u origin HEAD
```

后续更新同一 PR 时，在原任务分支提交并执行 `git push` 即可。

## 4. 提交 PR 与合并

GitHub 上的目标仓库统一选 `shensiying/hok_viking_bot`。即使默认选中了 `main`，日常 PR 也要手动改为 `develop`。

| 方式 | 来源（head） | 目标（base） |
|---|---|---|
| 团队仓库分支 | `shensiying:feat/server-init` | `shensiying:develop` |
| 个人 Fork 分支 | `CX33071:docs/team-workflow` | `shensiying:develop` |
| 阶段发布 | `shensiying:develop` | `shensiying:main` |

PR 标题沿用提交格式。描述可直接复制以下模板，删除无关项。

```markdown
## 目的与变更
- 负责人、关联任务及解决的问题
- 涉及的目录、接口、配置、数据库迁移和依赖

## 验证结果
- 复现步骤、预期结果、实际结果
- 正常与异常场景，附命令输出、截图或脱敏日志
- 哪些使用了 Mock，哪些已接入真实服务

## 协作与风险
- 受影响的调用方、兼容方式及需要同步的操作
- 未解决问题、回退方式
```

日常 PR 不设最低审批人数。提交者完成自测、确认目标分支和文件差异、解决未结讨论并满足仓库检查后，有合并权限即可自行合并。涉及跨模块接口、权限或数据删除时，主动与相关负责人核对影响。合并后通知依赖方同步 `develop`，确认改动已合入再清理自己的任务分支。

## 5. 公共代码和接口变更

- B 维护 Go 公共入口、配置、迁移机制和 HTTP 规范，F 维护小程序路由、请求层和公共组件。调整公共文件前先与维护者沟通。
- 接口提供方维护字段定义、成功和失败样例。调用方确认页面或业务需要。改名、删除字段或改变语义前，先约定兼容方案和切换时间，同步更新文档与 Mock。
- 不提交密钥、令牌、真实用户数据、本地环境文件、日志或编译产物。配置样例只写占位值，截图与调试输出先脱敏。
