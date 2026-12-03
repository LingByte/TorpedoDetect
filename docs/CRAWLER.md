# Goofish 爬虫 / 雷达采集

浏览器驱动的闲鱼公开页采集链路（产品形态叫「雷达」）：**会话池**登录 → 搜列表 → 补详情 → 落库 / 商家动向 / 转存 → 行情与简报。

总览见 [ARCHITECTURE.md](./ARCHITECTURE.md)。

---

## 1. 模块架构（大模块）

```mermaid
flowchart LR
  classDef ui fill:#3B82F6,stroke:#1D4ED8,color:#FFFFFF,stroke-width:2px
  classDef api fill:#8B5CF6,stroke:#6D28D9,color:#FFFFFF,stroke-width:2px
  classDef orch fill:#F59E0B,stroke:#B45309,color:#1C1917,stroke-width:2px
  classDef crawl fill:#10B981,stroke:#047857,color:#FFFFFF,stroke-width:2px
  classDef store fill:#64748B,stroke:#334155,color:#FFFFFF,stroke-width:2px
  classDef up fill:#EF4444,stroke:#B91C1C,color:#FFFFFF,stroke-width:2px

  UI["控制台<br/>关注 / 商家 / 会话池"]
  API["HTTP API<br/>Gin · Token 可选"]
  ORCH["扫描编排<br/>crawler/watch · workpool · 行情"]
  CRAWL["采集内核<br/>SessionPool · Search · Detail"]
  STORE["存储<br/>radarstore · DB · 商家 · 七牛"]
  UP["闲鱼上游"]

  UI --> API
  API --> ORCH
  ORCH --> CRAWL
  CRAWL --> UP
  ORCH --> STORE
  API --> STORE

  class UI ui
  class API api
  class ORCH orch
  class CRAWL crawl
  class STORE store
  class UP up
```

| 模块 | 路径 | 做什么 |
|------|------|--------|
| 控制台 | `web/` | 会话池列表、商家、扫描反馈 |
| HTTP | `internal/handlers` | REST；写接口可开 Bearer |
| 编排 | `internal/radar` | 入队硬上限、租约会话、partial 状态 |
| 采集 | `internal/radar/goofish` | 多 Profile 池、搜索重试、详情截获、风控落库 |
| 存储 | `models` | watches / listings / sessions / merchants / events |
| 上游 | 站外 | 限流与滑块仍由闲鱼决定 |

---

## 2. 问题与缓解（2026-12）

| 级别 | 问题 | 状态 |
|------|------|------|
| 高 | 搜索 TIMEOUT 整次空跑 | **已缓解**：最多 3 次指数退避；失败冷却 5m |
| 高 | 详情 RGV587 / 无正文 | **已缓解**：截获 punish URL、`need_verify` + 15m 冷却；UI 引导验证 |
| 高 | 不能自动过滑块 | **按设计**：人机协作（打开验证链接 →「已完成验证」） |
| 中 | 冷却只在内存 | **已缓解**：`radar_sessions` 落库 |
| 中 | 调度预检偏弱 | **已缓解**：无可用会话则跳过 due |
| 中 | 队列无硬上限 | **已缓解**：`scanQueueSize` 硬拒绝 |
| 中 | 单浏览器串行 | **已缓解**：会话池 + workers 受可用会话数约束 |
| 中 | 最多 15 条详情 | **已缓解**：`radar.maxEnrich`（默认 30） |
| 中 | 成功但详情空 | **已缓解**：`partial` 状态 |
| 低 | 卡片 JSON 漂移 | **已缓解**：跳过计数 + Warn |
| 低 | Profile 锁偶发 | **已缓解**：启动清锁 + 一次重试 |
| 低 | 公网无鉴权 | **已缓解**：`server.apiToken` |
| 低 | debug/detail 加压 | **已缓解**：需可用会话 + 冷却检查；可用 Token；`debugDetail` 开关 |
| 中 | 商家 nick / id 双行 | **已缓解**：详情后 merge + 启动 reconcile |
| 中 | 仅上新事件 | **已缓解**：`price_drop` / `delisted` |
| 中 | 事件无推送 | **已缓解**：可选 webhook（失败重试） |
| 中 | 关服丢 pending | **已缓解**：弃队任务标 failed；启动清理孤儿 run |
| 中 | 队列满非 429 | **已缓解**：HTTP 429 + RATE_LIMITED |
| 中 | available 写死 | **已缓解**：按登录/冷却/忙碌计算 |
| 中 | 列表→详情误降价 | **已缓解**：仅详情阶段发 price_drop |
| 中 | 下架按 keyword | **已缓解**：按本 watch 上次扫描 item 集合 + last_seen |
| 低 | workers 仅启动封顶 | **已缓解**：增删会话 SyncWorkers |
| 低 | status 无池健康 | **已缓解**：/status /health /ready 暴露队列与会话 |

仍受限于上游反爬：无账号池代理时，挤爆后仍需人工验证或等待。下架依赖上次扫描集合，分页不全时可能滞后。

---

## 3. 会话池与商家

- **会话池**：`radar_sessions` + `goofish.Pool.Acquire`；控制台「会话池」增删启停 / 登录 / 恢复验证。
- **商家身份**：优先 `seller_id`；搜索只有 nick 时用 `nick:` 前缀。详情补全真实 id 后 `MergeNickAlias` 合并双行，并回写 listing。
- **事件**：`new_listing`（新建/重新上架）、`price_drop`（降幅 ≥1 元或 ≥1%）、`delisted`（同 keyword 连续 `delistMisses` 次未出现）。
- **推送**：`notify.webhookURL`（或 `NOTIFY_WEBHOOK_URL`）订阅 `radar.merchant.activity`，POST JSON。

## 4. 配置

```yaml
server:
  apiToken: ""
radar:
  maxEnrich: 30
  scanWorkers: 2
  scanQueueSize: 32   # hard cap
  debugDetail: true
  detailInterval: 8s
  delistMisses: 2
notify:
  enabled: false
  webhookURL: ""
  timeout: 5s
  events: []          # empty = all
```
