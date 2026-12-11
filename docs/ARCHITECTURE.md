# TorpedoDetect 系统架构

本机闲鱼雷达**工具工作台**：本机进程 + 嵌入式控制台，管 **Track（赛道）** / Watch / SessionPool / 采集与行情。不是多租户 SaaS。

产品语境见 [`CONTEXT.md`](../CONTEXT.md)；采集细节见 [`CRAWLER.md`](./CRAWLER.md)；决策见 [`adr/`](./adr/)（含 [0002 赛道作用域](./adr/0002-track-scoped-discovery.md)）。

---

## 1. 定位与边界

| 是 | 不是 |
|----|------|
| 装在本机的雷达 / 工作台 | 云端多租户服务 |
| 操作者 = 坐在这台机器前的人 | 应用内 User / 会员 / Org |
| Session = 本机扫码的闲鱼登录态（Profile） | 账号池、JWT、OAuth 登录墙 |
| 控制台 = 工具面板 | C 端门户 / 营销站 |

**明确不做**：租户、应用用户表、RBAC、代理轮换账号池、自动过闲鱼滑块。

---

## 2. 运行时拓扑

```mermaid
flowchart LR
  Web["web Vite :5173"] -->|proxy /api| API["cmd/server :7070"]
  API --> Eng["internal/engine"]
  API --> Mkt["internal/market"]
  API --> Models["internal/models"]
  Eng --> WP["pkg/workpool ×3"]
  Eng --> GF["pkg/goofish"]
  Eng --> Sess["Session 租约"]
  Eng --> Mirror["internal/media Mirror"]
  Mkt --> Relay["pkg/relay LLM"]
  Mirror --> Store["pkg/stores kodo/local"]
  Models --> DB[(SQLite/MySQL)]
  GF --> Xy[闲鱼]
```

| 进程 | 命令 | 职责 |
|------|------|------|
| 后端 API | `make run` / `go run ./cmd/server` | Gin + OpenAPI；不 embed 前端 |
| 前端工作台 | `cd web && bun run dev` | React + Vite + shadcn；代理 `/api` → `:7070` |
| 采集 CLI | `go run ./cmd/goofish-search` | 登录 / 搜索 / 详情试用 |

---

## 3. 工作台前端拆分

| 路由 | 页面 | 职责 |
|------|------|------|
| `/` | 总览 | 数据大盘（池状态、样本、订阅数） |
| `/market` | 赛道 / 商机 | 建赛道、启动种子搜索、赛道简报、扩订/盯盘确认、详情入队、图片回填 |
| `/listings` | 商品 | Listing CRUD + 详情 Sheet |
| `/merchants` | 商家 | Merchant + MerchantFollow + Scout |
| `/watches` | 盯盘 | Watch 与扫描 |
| `/lexicon` | 词网 | LexiconTerm |
| `/sessions` | 会话池 | 扫码登录态 |
| `/jobs` | 任务台 | workpool 作业观测 |

`/market` 不再堆订阅列表 / 词网 / 商品榜；这些已有独立数据页。

---

## 4. 三协程池（Goofish 只进池）

HTTP handler **不**同步打闲鱼；一律 `Submit*` → workpool。

| 池名 | Job kind | 职责 | 默认 workers |
|------|-----------|------|--------------|
| `listing` | `listing.search` / `listing.seller` | 关键词搜索、卖家在售列表 | 1 |
| `detail` | `listing.enrich` | 商品详情（想要/浏览/正文/图集） | 1 |
| `merchant` | `merchant.fetch` | 商家画像；冷启动达标则自动 Follow | 1 |

### 赛道飞轮（主路径）

```mermaid
flowchart TB
  op[操作者建赛道] --> start["POST /tracks/:id/start"]
  start --> seeds[种子词 listing.search]
  seeds --> listing[Listing 入库+转存]
  listing --> follow[达标自动 MerchantFollow]
  sched[调度器每60s检查] --> dueTrack[到期 Track 轮转1个种子]
  sched --> dueFollow[到期 Scout]
  sched --> dueWatch[到期 Watch]
  sched --> enrich[待详情 enrich]
  dueTrack --> seeds
  dueTrack --> probe[赛道内1个词网探针]
  follow --> dueFollow
  brief["POST /tracks/:id/brief"] --> suggest[建议盯盘/扩订]
  suggest -->|人确认| watch[Watch]
  suggest -->|人确认| expand[Expand]
```

- **创建赛道** `POST /api/v1/tracks`：名称 + 种子词（间隔默认 ≥30min）
- **启动** `POST /api/v1/tracks/:id/start`：首波多种子 AutoChain 搜索（写入 `trackId`）
- **简报** `POST /api/v1/tracks/:id/brief`：scope=`track:{id}`

### 冷启动（仍可用，可带 trackId）

```
POST /api/v1/market/cold-start {keyword, trackId?}
  → listing.search（AutoChain）→ enrich / merchant.fetch → 自动 Follow
```

### 稳态调度

`radar.schedulerEnabled`（默认 true）下，每 `schedulerInterval`（默认 60s）：

1. **到期 Track**：轮转 1 个种子词搜索 + 至多 1 个赛道词网探针  
2. **MerchantFollow Scout**（默认间隔 1h）  
3. **Watch**（默认间隔 30min）  
4. **Enrich** 待详情  

前提：会话池有 **ready** Session。Expand / Watch 晋升仍需人确认。LLM 不做发现主入口。

---

## 5. 模块边界

| 路径 | 职责 |
|------|------|
| `cmd/server` | API 入口；`-init` 迁移；薄启动 |
| `internal/engine` | AgentPools：search / enrich / merchant / scout / expand；Session 租约；图片转存调用 |
| `internal/market` | Heat、机会分、词网、Risk、OpportunityBrief（Analyst → relay） |
| `internal/models` | Track / Session / Merchant / Follow / Listing / Watch / ScanRun / Lexicon / Brief |
| `internal/handlers` | HTTP / OpenAPI；无 User/Tenant；可选本机 API Token |
| `internal/media` | Mirror：拉闲鱼图 → `td/` 对象键；ResolveURL |
| `internal/configs` | YAML + env（本机配置） |
| `pkg/goofish` | Collector：session / parse / browser；人机协作 `-verify` |
| `pkg/workpool` | 可持久化协程池 |
| `pkg/stores` | local / kodo（七牛）等对象存储 |
| `pkg/relay` | 统一 LLM 中继 |
| `web/` | 工具工作台（独立 Vite） |

---

## 6. 媒体转存

入库路径（search / seller / enrich）在 Upsert 后调用：

1. `mirrorListingCover` → `td/listings/{itemId}/cover.ext`
2. `mirrorListingGallery` → `td/listings/{itemId}/g/{i}.ext`（详情图集）
3. `mirrorMerchantAvatar` → `td/merchants/{sellerId}/avatar.ext`

库内存 **对象键**（`td/...`），API 出站时 `ResolveURL` 签成可访问 URL。  
未开存储或转存失败时仍可能残留 `alicdn` / `fleamarket` 外链（浏览器侧常 502）。

| 配置 | 作用 |
|------|------|
| `storage.driver` | `kodo` / `local` / `none` |
| `storage.mirrorImages` | 是否在采集路径自动转存 |
| `POST /api/v1/market/mirror-backfill?limit=N` | 回填已入库仍指向 `http` 的封面/图集/头像 |

拉图带浏览器 UA + `Referer: https://www.goofish.com/`，降低 CDN 拒下。

---

## 7. Session 租约

- Profile 在磁盘（如 `data/goofish-profile`），**Cookie 不入库**
- 作业取 Session：等待就绪 + CAS；busy 可回收
- `ErrSessionExpired` → 标记需重新扫码；不自动过滑块

---

## 8. 主要 API（工作台）

| 前缀 | 用途 |
|------|------|
| `/api/v1/sessions` | 会话池 |
| `/api/v1/jobs` | 任务观测 |
| `/api/v1/merchants` · `/follows` | 商家与订阅；`POST .../scout` |
| `/api/v1/market/listings` | 商品 CRUD |
| `/api/v1/market/lexicon` | 词网 |
| `/api/v1/tracks` · `/:id/start` · `/:id/brief` | 赛道 CRUD / 启动 / 赛道简报 |
| `/api/v1/market/report` · `/brief` | 行情与简报（scope=`track:{id}`） |
| `/api/v1/market/cold-start` · `/enrich` · `/mirror-backfill` | 编排与媒体 |
| `/api/v1/market/expand/*` | 扩订排队/确认/拒绝 |
| `/api/v1/watches` | 盯盘 |

---

## 9. 数据流（简）

```mermaid
sequenceDiagram
  participant UI as 工作台
  participant API as Gin
  participant P as workpool
  participant G as goofish
  participant DB as DB
  participant OS as 对象存储

  UI->>API: POST cold-start
  API->>P: listing.search
  P->>G: Search
  G-->>P: items
  P->>DB: Upsert Listing
  P->>OS: PutRemote cover
  P->>P: enqueue enrich + merchant.fetch
  P->>G: Detail
  P->>DB: Upsert + gallery
  P->>OS: PutRemote gallery
  UI->>API: GET listings
  API->>DB: list
  API-->>UI: imageUrl = ResolveURL(td/…)
```

---

## 10. 常用命令

```bash
make tidy && make run          # 后端 :7070
cd web && bun run dev          # 前端 :5173
make test && make lint
go run ./cmd/goofish-search -q 键盘 -login
```
