# TorpedoDetect — Agent Guide

本机闲鱼雷达**工具工作台**：本机进程 + 嵌入式控制台，管 Watch / SessionPool / 采集与行情，不是 SaaS。

详细产品语境见 [`CONTEXT.md`](CONTEXT.md)；架构见 [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md)。

---

## 产品定位（写代码前先对齐）

| 是 | 不是 |
|----|------|
| 装在本机的雷达工具 / 工作台 | 多租户云服务 |
| 操作者 = 坐在这台机器前的人 | 应用内 User / 会员 / 组织 |
| Session = 本机扫码的闲鱼登录态（Profile） | 账号池、JWT 用户体系、OAuth 登录墙 |
| 控制台 = 工具面板（关注、商品、会话、行情） | 面向 C 端的门户 / 营销站 |

**禁止**：租户（tenant）、组织（org）、应用内用户表、注册登录、角色权限矩阵、「当前登录用户」一类模型。  
需要鉴权时，最多用本机配置里的可选 API Token（运维开关），不要做成用户系统。

---

## 开工前必读

1. **领域词以 `CONTEXT.md` 为准**（Watch / Listing / Heat / OpportunityScore / OpportunityBrief / ScanRun / PriceBand / Session / SessionPool）。不要另造「任务、爬虫配置、Product、捡漏分、账号」等替换词。
2. **改领域模型或记 ADR** → 走 `skills/domain-modeling`，并回写 `CONTEXT.md`。
3. **不确定该用哪个 skill** → 先读 `skills/find-skills/SKILL.md`。
4. **边界**：不做多租户 / 应用用户 / JWT 账号；不做代理轮换账号池；不自动过闲鱼滑块（人机协作 `-verify`）。

---

## Skills 调用表

仓库内 skills 在 `skills/`。涉及下列场景时，**先 `Read` 对应 `SKILL.md` 再动手**。

| 场景 | Skill | 说明 |
|------|-------|------|
| 领域术语、CONTEXT、ADR | `skills/domain-modeling` | 改模型时主动挑战用词并落盘 |
| 模块接口 / 加深设计 / 找 seam | `skills/codebase-design` | 用 deep module 词汇 |
| 前端视觉 / 品牌级 UI / DESIGN.md | `skills/design-md` | 读 `references/*.md` |
| UI 或状态机试探（可丢弃） | `skills/prototype` | UI → `UI.md`；逻辑 → `LOGIC.md` |
| 新功能 / 修 bug 要测试先行 | `skills/tdd` | red-green-refactor |
| 难查 bug / 性能回退 | `skills/diagnosing-bugs` | 按诊断环，勿跳相 |
| 分支 / PR / WIP 评审 | `skills/code-review` | Standards × Spec 双轴 |
| 刚改完的代码要变清晰 | `skills/code-simplifier` | 保行为，促可读 |
| 查库文档 / API 用法过期 | `skills/context7` | Context7 拉最新 docs |
| 缺能力、想装新 skill | `skills/find-skills` | `npx skills find/add` |

### 工作台前端怎么选

- **改工作台页面 / 布局 / shadcn 组件** → 现有 `web/`（shadcn-admin 基底）+ 必要时 `design-md`；大改前可用 `prototype`。
- **会话扫码、扫描状态机、队列背压** → `prototype`（LOGIC）或 `codebase-design`，不要先堆仪表盘装饰。
- **列表 / 行情信息架构** → 先对齐 `CONTEXT.md` 词，再改路由与页面。

### 后端 / 采集怎么选

- **扫描编排、WorkPool** → `pkg/workpool`；接口加深用 `codebase-design`。
- **闲鱼采集 / Session / 风控** → `pkg/goofish`（见 `pkg/goofish/README.md`）。
- **handlers / OpenAPI** → 与 `internal/handlers` 一致；**不要**引入用户/租户模块。

---

## 架构边界（改代码时遵守）

> **当前状态**：前后端分离——`cmd/server` 只提供 API；`web/` 用 Vite 单独开发（代理 `/api` → `:7070`）。领域 API 按工作台能力逐步补回。采集内核在 `pkg/goofish`，试用 CLI 为 `cmd/goofish-search`。勿再把旧 `internal/radar` 当现网实现。

| 路径 | 职责 | 注意 |
|------|------|------|
| `cmd/server` | 本机 API 服务 | 不 embed 前端；入口保持薄 |
| `cmd/goofish-search` | 闲鱼采集 CLI（登录/搜索/详情/卖家） | Profile 默认 `data/goofish-profile` |
| `cmd/workpool-demo` | 协程池试用 | 非生产入口 |
| `cmd/relay-demo` | LLM relay 试用（Chat / Stream） | 非生产入口 |
| `pkg/goofish` | Collector：session / parse / browser / chrome | 人机验证，不自动过滑块 |
| `pkg/workpool` | 可持久化协程池 | 扫描编排可复用 |
| `pkg/stores` | 对象存储（local/s3/oss/cos/minio/kodo/tos/obs/ks3） | 同一模块，无嵌套 go.mod |
| `pkg/relay` | 统一 LLM 中继（40+ channel） | 同一模块；依赖 `pkg/common/*` |
| `internal/engine` | 商机多 Agent（Scout/Enrich/Rival/Watcher…） | Session 租约 + goofish |
| `internal/market` | Heat/机会分/词网/Risk/Brief | Analyst 走 pkg/relay |
| `pkg/common/netutil` | HTTP/DNS/探活工具 | 无嵌套 go.mod |
| `pkg/common/retry` | 重试 + 熔断接口 | 无嵌套 go.mod |
| `pkg/cache` | 进程缓存（memory） | `RegisterDriver` 扩展 |
| `internal/models` | 领域实体；已有 `Session`（会话池登记） | Cookie 不入库；认证在 ProfileDir |
| `internal/handlers` | HTTP / OpenAPI；工作台 API | 无 User/Tenant；可选本机 API Token |
| `internal/configs` | YAML + env | 本机配置，不是租户配置 |
| `web/` | 工具工作台（React + Vite + shadcn） | 独立 `bun run dev`，不进 Go 二进制 |
| `skills/` | Agent 工作流 | 勿当运行时依赖 |
| `migrations/` | SQL 迁移 | 与 `internal/models` 同步 |

---

## 前端约定（`web/` = 工作台）

- **定位**：本机工具面板，不是多用户后台。导航与文案用「工作台 / 会话 / 关注」，避免「租户、成员、权限、登录用户」。
- **栈**：React + Vite + Tailwind + **shadcn/ui**（当前基底：[satnaing/shadcn-admin](https://github.com/satnaing/shadcn-admin)，TanStack Router）。
- **页面方向**：总览、关注、商品、商家、行情、**会话池**；增删导航要改路由与侧栏配置。
- **API**：本机后端（Vite 代理 `/api` → `:7070`）；扫描状态等文案集中映射，勿各页私造状态词。
- **观感**：控制台/工具感；改视觉前优先 `skills/design-md`，避免万能紫渐变仪表盘堆砌。
- **开发**：后端 `make run` / `go run ./cmd/server`；前端 `cd web && bun run dev`。

---

## 后端约定

- Go 模块：`github.com/LingByte/TorpedoDetect`；配置 YAML + env（`configs/`）。
- 提交：Conventional Commits（见 `CONTRIBUTING.md`）。
- 检查：`make fmt` / `make vet` / `make lint` / `make test`。
- 迁移：`migrations/` 与模型同步。
- 文案：goofish 风控等用户可见中文说明可保留；领域词跟 glossary。

---

## 明确不要做

- 多租户 / Org / Workspace /「当前用户」CRUD
- 应用内注册登录、JWT 用户表、RBAC 成员体系
- 把 Session 写成「Cookie 文件 / 账号池 / Token 破解」
- 自动过闲鱼滑块或绕过风控
- 未走 domain-modeling 就重命名核心实体
- 把 `skills/` 或 DESIGN 模板当生产业务逻辑拷进 `internal/`
- 为「更像云服务」而拆多租户部署模型（本产品就是本机工作台）

---

## 常用命令

```bash
make tidy && make run                 # 仅后端 API（:7070）
cd web && bun install && bun run dev  # 前端 Vite（代理 /api）
make test && make lint
go run ./cmd/goofish-search -q 键盘 -login
go run ./cmd/relay-demo -key=sk-xxx -model=gpt-4o-mini
go test ./pkg/goofish/... ./pkg/workpool/... ./pkg/relay/... ./internal/models/...
```
