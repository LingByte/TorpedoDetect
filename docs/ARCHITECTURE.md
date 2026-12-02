# TorpedoDetect 系统架构

闲鱼（Goofish）公开在售雷达：采集列表 → 异步补详情 → 规则行情 / AI 商机简报 → 嵌入式控制台。

## 总览

```mermaid
flowchart TB
  subgraph UI["Web Console (Vite + React, go:embed)"]
    SPA[关注 / 在售 / 高热与商机 / 会话]
  end

  subgraph HTTP["Gin HTTP :7070"]
    API["/api/v1/radar/*"]
    Health["/health /live /ready"]
    SPAMount["handlers/webui Mount"]
  end

  subgraph Core["internal/radar"]
    Svc[Service]
    Pool[WorkerPool 有界协程池]
    Collect[goofish Collector]
    Heat[Heat / PriceBand / Opportunity]
    AI[OpportunityBrief AI client]
  end

  subgraph Browser["Chromedp + Profile"]
    Session[Session 登录态]
    Search["mtop search 列表"]
    Detail["mtop idle.pc.detail 详情"]
  end

  subgraph Data["SQLite / MySQL"]
    W[radar_watches]
    L[radar_listings]
    R[radar_scan_runs]
    Snap[radar_snapshots]
  end

  SPA --> API
  SPA --> SPAMount
  API --> Svc
  Svc --> Pool
  Pool --> Collect
  Collect --> Session
  Session --> Search
  Session --> Detail
  Svc --> W
  Svc --> L
  Svc --> R
  Svc --> Snap
  API --> Heat
  API --> AI
  Heat --> L
  AI --> L
```

## 扫描任务（有界协程池 + 两阶段）

单浏览器 Profile 下 chromedp Session 串行持锁，因此默认 `scanWorkers=1`；请求不再 `go func()`，而是入队，队列满则拒绝（背压）。

```mermaid
sequenceDiagram
  participant UI as Console
  participant API as POST /watches/:id/scan
  participant Q as WorkerPool queue
  participant W as Worker
  participant Search as mtop search
  participant DB as Listings DB
  participant Detail as mtop detail

  UI->>API: 提交扫描
  API->>Q: Submit(job)
  API-->>UI: ScanRun pending（立即返回）
  Q->>W: 取出 job
  W->>Search: Phase1 拉列表
  Search-->>W: cards
  W->>DB: Upsert 列表字段
  W-->>UI: status=enriching（轮询 GET /scans/:id）
  W->>Detail: Phase2 慢间隔补详情
  Detail-->>W: want/desc/images
  W->>DB: Upsert 详情 + Heat
  W-->>UI: status=success
```

## 模块边界

| 路径 | 职责 |
|------|------|
| `cmd/server` | 启动、组件生命周期、嵌入 SPA |
| `internal/handlers` | HTTP / OpenAPI；`handlers/webui` 托管静态页 |
| `internal/radar` | 扫描编排（WorkerPool）、行情、AI 简报 |
| `internal/radar/goofish` | 浏览器会话、搜索与详情 mtop |
| `internal/models` | Watch / Listing / ScanRun / Snapshot |
| `web/` | React 控制台源码；构建产物 `web/dist` 被 embed |

## 明确不做（当前）

- 应用内用户账号 / JWT 登录（控制台本地雷达工具，无用户模块）
- 分布式锁（`pkg/common/lock` 已移除）
- 账号池、代理轮换、买家捡漏推送
