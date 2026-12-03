# Crawler Service (v2) 架构

爬虫控制面（已挂 `cmd/server`）。Watch 扫描由 `watch` + `radarstore` 承接（替代原 `internal/radar` WorkerPool / `runWatchJob`）；通用任务用 `workpool` + `scheduler`，采集走 `crawl` pipeline / `goofish` 适配。HTTP 仍为 `/api/v1/radar/*`。

---

## 分层架构

```mermaid
flowchart TB
  classDef control fill:#3B82F6,stroke:#1D4ED8,color:#FFFFFF,stroke-width:2px
  classDef queue fill:#64748B,stroke:#334155,color:#FFFFFF,stroke-width:2px
  classDef crawl fill:#F59E0B,stroke:#B45309,color:#1C1917,stroke-width:2px
  classDef persist fill:#8B5CF6,stroke:#6D28D9,color:#FFFFFF,stroke-width:2px

  subgraph control ["Control"]
    SVC["Service"]
    SCH["scheduler.Engine"]
  end

  subgraph queue ["WorkPool"]
    ADMIT["Admit"]
    GP["Goroutine Pool"]
  end

  subgraph crawlPlane ["Crawl"]
    PL["crawl.Pipeline"]
    GF["goofish.Fetcher/Parser"]
    RK["risk.Handler"]
  end

  subgraph persist ["Persist"]
    MJOB["crawler_jobs"]
    MLOG["crawler_job_logs"]
    MSCH["crawler_schedules"]
    MRUN["crawler_schedule_runs"]
  end

  SCH -->|"Dispatch"| SVC
  SVC --> ADMIT --> GP --> PL
  PL --> GF
  PL --> RK
  GF --> RK
  GP --> MJOB
  SCH --> MSCH
  SCH --> MRUN

  class SVC,SCH control
  class ADMIT,GP queue
  class PL,GF,RK crawlPlane
  class MJOB,MLOG,MSCH,MRUN persist
```

---

## 定时任务 `scheduler`

| Kind | 含义 |
|------|------|
| `cron` | 表达式 / `@hourly` / `@every 10s` |
| `interval` | 固定间隔 `Every` |
| `at` | 指定时间执行一次 |
| `once` | 尽快执行一次 |

| 能力 | 说明 |
|------|------|
| 重启恢复 | Start 从 `crawler_schedules` 加载 |
| MissPolicy | `skip` / `catch_up` |
| `TriggerNow` | 仅 Enabled 且未耗尽时可手动触发 |
| 触发日志 | `crawler_schedule_runs` |

---

## Crawl 任务模型（`job.Meta`）

| Meta | 含义 |
|------|------|
| `task=search` | 关键词列表；`Target`/`keyword`，可选 `pages` |
| `task=detail` | 单条详情；`item_id` 或 `Target` |
| `task=enrich` | 批量补详情；`items_json` 为 `[]collect.Item` |

定时示例：

```go
svc.Schedule().Add(scheduler.Spec{
    Kind: scheduler.KindCron, Expr: "*/5 * * * *",
    Target: "键盘",
    Meta: map[string]string{"task": "search", "pages": "2"},
})
```

接线 Goofish（薄适配 `internal/radar/goofish.Pool`，租约 + 风控）：

```go
import (
    radarGoofish "github.com/LingByte/TorpedoDetect/internal/radar/goofish"
    cgf "github.com/LingByte/TorpedoDetect/internal/service/crawler/goofish"
)

// 无 Chrome 时多源自动下载 Chrome for Testing；全部失败返回 ErrChromeRequired，必须终止服务
pool, err := radarGoofish.NewPool(db, cgf.PoolConfigWithAutoChrome(true, ""))
if err != nil {
    // errors.Is(err, radarGoofish.ErrChromeRequired) → abort startup
    log.Fatal(err)
}
stack := cgf.NewStackFromPoolDB(pool, db) // 冷却 + 写入 crawler_risk_events
// 也可手动：path, err := cgf.EnsureBrowser(ctx, "")

svc := crawler.New(opts, crawler.Deps{
    Sessions: stack.Sessions, // Acquire/Release ↔ Pool.Lease
    Fetcher:  stack.Fetcher,  // 复用已租约 Session，不二次 Acquire
    Parser:   stack.Parser,
    Risk:     stack.CrawlDeps().Risk, // RiskHint → Cool + 持久化
})
```

风控落库：`crawler_risk_events`（`hint` 冷却桶 + **`err_type` 错误类型** + error / cool_until / platform / job_id）。

| err_type | 来源（goofish sentinel） | 是否冷却 |
|----------|--------------------------|----------|
| `captcha` | ErrNeedCaptcha | 是（hint=risk） |
| `risk_control` | ErrRiskControl | 是 |
| `rate_limited` | ErrRateLimited | 是（hint=rate） |
| `not_logged_in` / `session_expired` | ErrNotLoggedIn / ErrSessionExpired | 是（hint=auth） |
| `timeout` / `browser` / `biz_fail` | 对应 sentinel | 否（只记账） |

### Goofish 当前流程

```mermaid
sequenceDiagram
  participant SCH as scheduler
  participant SVC as Service
  participant WP as workpool
  participant PL as crawl.Pipeline
  participant SS as PoolSessions
  participant FT as goofish.Fetcher
  participant COL as radar_Collector
  participant RK as risk.Handler
  participant DB as crawler_risk_events

  SCH->>SVC: Dispatch job Meta.task
  SVC->>WP: Submit
  WP->>PL: run
  PL->>SS: Acquire lease
  PL->>FT: Fetch search/detail/enrich
  FT->>COL: Search / EnrichDetails
  COL-->>FT: items or sentinel err
  FT-->>PL: Body JSON or RiskHint+ErrType
  alt risk/auth/rate
    PL->>RK: Handle
    RK->>SS: Cool → MarkSlotRisk
    RK->>DB: Append err_type+hint
  else timeout/browser typed err
    PL->>RK: Handle
    RK->>DB: Append err_type only
  end
  PL->>PL: Parse → Dedup → Store
  PL->>SS: Release lease
```


---

## 目录

```
crawler/
├── service.go          # 控制面门面
├── crawl/              # pipeline + task kinds + meta + RiskBridge
├── risk/               # 风控策略 / Cooler / Classify / Store（叶子包）
├── goofish/            # Fetcher/Parser + PoolSessions 适配
├── radarstore/         # Listing/Merchant/Snapshot/下架落库
├── watch/              # Watch/ScanRun 编排（复合 task=watch）
├── models/             # Job / JobLog / Schedule / ScheduleRun
├── workpool/           # 工作池
└── scheduler/          # 定时引擎
```

```bash
go test ./internal/service/crawler/...
```

### Headless Chrome（强制）

本项目依赖无头 Chrome，启动时 `NewPool` / `BuildSessionPool` 会 `EnsureChrome`：

1. 显式 `ChromePath` / `GOOFISH_CHROME_PATH` / `CHROME_PATH`
2. 本地缓存 `data/browsers/chrome-for-testing`
3. 自动下载 Chrome for Testing（Stable）：版本 JSON 与 zip **多源轮换**（官方 → GitHub raw / jsDelivr；zip → npmmirror / ghproxy），单源超时或失败换下一个
4. **全部失败 → `ErrChromeRequired`，进程必须退出**（`cmd/server` 已 `os.Exit(1)`），禁止无浏览器降级运行
