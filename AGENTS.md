# TorpedoDetect — Agent Guide

闲鱼公开在售雷达：Watch 订阅 → SessionPool 采集 → Listing/热度落库 → 机会分 / AI 商机简报 → 嵌入式控制台。

详细产品语境见 [`CONTEXT.md`](CONTEXT.md)；架构见 [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md)；爬虫见 [`docs/CRAWLER.md`](docs/CRAWLER.md)。

---

## 开工前必读

1. **领域词以 `CONTEXT.md` 为准**（Watch / Listing / Heat / OpportunityScore / OpportunityBrief / ScanRun / PriceBand / Session）。不要另造「任务、爬虫配置、Product、捡漏分」等替换词。
2. **改领域模型或记 ADR** → 走 `skills/domain-modeling`，并回写 `CONTEXT.md`。
3. **不确定该用哪个 skill** → 先读 `skills/find-skills/SKILL.md`。
4. **不要扩大当前边界**：不做应用内用户账号/JWT、不做账号池/代理轮换、不自动过滑块（人机协作验证）。

---

## Skills 调用表

仓库内 skills 在 `skills/`。涉及下列场景时，**先 `Read` 对应 `SKILL.md` 再动手**，不要凭记忆硬写。

| 场景 | Skill | 说明 |
|------|-------|------|
| 领域术语、CONTEXT、ADR | `skills/domain-modeling` | 改模型时主动挑战用词并落盘 |
| 模块接口 / 加深设计 / 找 seam | `skills/codebase-design` | 用 deep module 词汇；见 `DEEPENING.md`、`DESIGN-IT-TWICE.md` |
| 前端视觉 / 品牌级 UI / DESIGN.md | `skills/design-md` | 读 `references/*.md`；可落根目录 `DESIGN.md` |
| UI 或状态机试探（可丢弃） | `skills/prototype` | UI → `UI.md`；逻辑 → `LOGIC.md` |
| 新功能 / 修 bug 要测试先行 | `skills/tdd` | red-green-refactor；配 `tests.md` / `mocking.md` |
| 难查 bug / 性能回退 | `skills/diagnosing-bugs` | 按诊断环，勿跳相 |
| 分支 / PR / WIP 评审 | `skills/code-review` | Standards × Spec 双轴 |
| 刚改完的代码要变清晰 | `skills/code-simplifier` | 保行为，促可读 |
| 查库文档 / API 用法过期 | `skills/context7` | 用 Context7 拉最新 docs |
| 缺能力、想装新 skill | `skills/find-skills` | `npx skills find/add` |

### 前端相关怎么选

- **改控制台页面 / 布局 / 组件观感** → `design-md`（定视觉方向）+ 现有 `web/` 模式；大改前可用 `prototype`（UI 分支）试 2–3 个变体。
- **扫码会话、扫描状态机、队列背压** → `prototype`（LOGIC）或 `codebase-design`，不要先堆 UI。
- **列表筛选、行情卡片信息架构** → 先对齐 `CONTEXT.md` 词，再动 `web/src/pages/*`。

### 后端 / 爬虫相关怎么选

- **扫描编排、WorkPool、SessionPool** → 读 `docs/CRAWLER.md` + `internal/service/crawler/README.md`；接口加深用 `codebase-design`。
- **风控冷却、partial 状态、用户可见中文错误** → 保持 goofish 现有文案与落库约定；大改前 `diagnosing-bugs` 或 LOGIC prototype。
- **handlers / OpenAPI** → 与现有 `internal/handlers` 风格一致；勿重新引入用户模块。

---

## 架构边界（改代码时遵守）

> **当前状态（2026-04）**：旧雷达/爬虫/`internal/models` 已清空，后端处于重设计骨架。`cmd/server` 仅保留 health/live/ready/version + embed SPA。采集内核在独立仓库 `clawer`（goofish），勿再把旧 `internal/radar` 路径当现网实现。

| 路径 | 职责 | 注意 |
|------|------|------|
| `cmd/server` | 启动、生命周期、embed SPA | 入口保持薄 |
| `internal/handlers` | HTTP / OpenAPI；目前仅系统探针；`webui` 托管静态 | 无 JWT 用户体系；业务 API 待重设计补回 |
| `internal/configs` | YAML + env | 可保留旧 radar 配置字段，新实现再接线 |
| `web/` | React 控制台；产物 `web/dist` 被 embed | 控制台 = 本地雷达工具；API 未接线时页面会空 |
| `pkg/` | vendored ling-base（已裁剪未用子包） | 当本仓库代码维护，勿当外部依赖乱改边界 |
| `skills/` | Agent 工作流 | 给 agent 用；勿当运行时依赖 |
| `migrations/` | 旧雷达表 SQL 仍在 | 新模型落地前勿盲目 AutoMigrate 旧表 |

---

## 前端约定（`web/`）

- **栈**：React 19 + Vite + Tailwind 4 + React Router；UI  primitives 在 `components/ui`；布局在 `components/layout`。
- **页面**：总览 / 关注 / 商品 / 商家 / 行情 / 会话池（见 `nav-config.ts`）。新增导航必须同步 nav。
- **API**：走 `src/lib/api.ts`；扫描状态展示用 `src/lib/scan-status.ts`，勿各页私自映射状态文案。
- **观感**：暗色控制台；改视觉前优先 `skills/design-md`，避免无品牌的默认紫渐变 / 万能仪表盘堆砌。
- **动效**：已有 `components/motion`；新增动效要克制，服务层级而非装饰噪音。
- **构建**：`web` 变更后需能 `npm run build`；服务端 embed 依赖 `web/dist`。

---

## 后端约定

- Go 模块：`github.com/LingByte/TorpedoDetect`；配置 YAML + env（`configs/`）。
- 提交信息：Conventional Commits（见 `CONTRIBUTING.md`）。
- 检查：`make fmt` / `make vet` / `make lint` / `make test`。
- 迁移：`migrations/`；模型与 SQL 同步改。
- i18n：用户可见错误/文案走现有翻译与 goofish 中文说明，控制台可中英混排但领域词保持 glossary。

---

## 明确不要做

- 把 Session 写成「Cookie 文件 / 账号池 / Token 破解」
- 自动过闲鱼滑块或绕过风控
- 在未走 domain-modeling 的情况下重命名核心实体
- 把 `skills/` 或参考 DESIGN 模板当生产业务逻辑拷进 `internal/`
- 为「更像服务端」而引入多租户 / 云账号体系（当前产品定位是本机雷达工具）

---

## 常用命令

```bash
make tidy && make run    # 后端
make test && make lint
cd web && npm install && npm run dev   # 控制台
cd web && npm run build                # 供 embed
```
