# TorpedoDetect 系统架构

闲鱼（Goofish）公开在售雷达：采集列表 → 异步补详情 → 规则行情 / AI 商机简报 → 嵌入式控制台。

爬虫细图与**问题清单**见 [CRAWLER.md](./CRAWLER.md)。

## 总览（大模块）

```mermaid
flowchart LR
  classDef ui fill:#3B82F6,stroke:#1D4ED8,color:#FFFFFF,stroke-width:2px
  classDef api fill:#8B5CF6,stroke:#6D28D9,color:#FFFFFF,stroke-width:2px
  classDef orch fill:#F59E0B,stroke:#B45309,color:#1C1917,stroke-width:2px
  classDef crawl fill:#10B981,stroke:#047857,color:#FFFFFF,stroke-width:2px
  classDef store fill:#64748B,stroke:#334155,color:#FFFFFF,stroke-width:2px
  classDef up fill:#EF4444,stroke:#B91C1C,color:#FFFFFF,stroke-width:2px

  UI["控制台<br/>关注 / 商家 / 会话池"]
  API["HTTP<br/>Gin :7070"]
  ORCH["雷达编排<br/>扫描池 · 行情 · AI"]
  CRAWL["Goofish 采集<br/>SessionPool · 搜索 · 详情"]
  STORE["存储<br/>DB · 商家 · 七牛"]
  UP["闲鱼"]

  UI --> API
  API --> ORCH
  ORCH --> CRAWL
  CRAWL --> UP
  ORCH --> STORE

  class UI ui
  class API api
  class ORCH orch
  class CRAWL crawl
  class STORE store
  class UP up
```

## 扫描任务（有界协程池 + 两阶段）

浏览器会话由 `SessionPool` 租约；同一 Profile 内 chromedp 串行。`scanWorkers` 受可用会话数约束；`scanQueueSize` 为**硬上限**（满则拒绝入队）。

```mermaid
sequenceDiagram
  participant UI as 控制台
  participant API as HTTP
  participant Q as WorkerPool
  participant P as SessionPool
  participant C as 采集内核
  participant DB as 存储

  UI->>API: 立即扫描
  API->>API: 登录 / 冷却预检
  API->>Q: 入队（满则 HTTP 429 / RATE_LIMITED；立即返回 pending）
  Q->>P: Acquire 租约
  P->>C: 绑定 Session
  Q->>C: Phase1 搜索
  C-->>Q: 列表卡片
  Q->>DB: Upsert 列表 + 商家
  Note over UI,DB: status=enriching，可轮询
  Q->>C: Phase2 详情（慢间隔 · maxEnrich）
  C-->>Q: 正文 / 想要 / 图
  Q->>DB: Upsert + 可选镜像
  Q-->>UI: success / partial / 中文失败说明
```

## 模块边界

| 路径 | 职责 |
|------|------|
| `cmd/server` | 启动、组件生命周期、嵌入 SPA |
| `internal/handlers` | HTTP / OpenAPI；`handlers/webui` 托管静态页 |
| `internal/radar` | 行情报告、AI 简报（扫描编排已迁出） |
| `internal/radar/goofish` | SessionPool、搜索与详情 mtop、风控冷却、用户可见错误文案 |
| `internal/models` | Watch / Listing / ScanRun / Session / Merchant / Event |
| `internal/service/crawler` | 爬虫控制面（workpool + watch/radarstore）；已挂 `cmd/server` |
| `web/` | React 控制台源码；构建产物 `web/dist` 被 embed |

## 明确不做（当前）

- 应用内用户账号 / JWT 登录（控制台本地雷达工具，无用户模块）
- 分布式锁（`pkg/common/lock` 已移除）
- 账号池、代理轮换（反爬仍靠冷却 + 人工验证）
- 买家端 App；商家动向推送仅可选 Webhook（`notify.webhookURL`）
