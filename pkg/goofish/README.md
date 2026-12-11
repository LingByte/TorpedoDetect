# goofish

迁入 TorpedoDetect：`pkg/goofish` + `cmd/goofish-search`。

**Goofish** = 闲鱼（[goofish.com](https://www.goofish.com)）。

依赖：Go **1.26+**（本机可用 `GOTOOLCHAIN=auto` 自动拉工具链）、chromedp **v0.15.1**（对齐较新 Chrome 的 CDP cookie 协议）。

## 包结构（职责分离）

```
pkg/goofish/           # 契约：Item / Query / Collector / errors
  chrome/              # 找浏览器 + 可选下载 Chrome for Testing
  session/             # Profile 会话：启停 / 冷却 / 登录 / Health / WithLock API
  parse/               # mtop JSON → Item（search + detail）
  browser/             # Collector：Search + EnrichDetails + Seller
cmd/goofish-search/    # 试用入口
```

依赖方向：`browser` → `session` + `parse` → `goofish`；`session` → `chrome` → `goofish`。无环。

## ProfileDir

Chrome 用户数据目录（Cookie / Local Storage 等），默认 `data/goofish-profile`。与浏览器安装缓存 `data/browsers/chrome-for-testing/` 分离。

登录后还会额外写一份 `goofish-auth-cookies.json`（sidecar）。Windows 上 Chrome 被强杀时 profile 里的 cookie 经常来不及落盘，下次启动会从这份文件恢复 `unb` 等登录态。

若出现 `chrome failed to start`：多为上次异常退出留下的 profile 锁 / 孤儿 Chrome。`session` 启动前会清 Singleton* 并杀掉占用该 profile 的 chrome.exe。

若出现 `not logged in`：先 `go run ./cmd/goofish-search -health`；仍未登录则再跑一次 `-login`（旧会话若没写出 sidecar，需要重新扫码）。

## 命令行

```bash
cd E:\my_project\TorpedoDetect

# 首次：生成二维码 → 闲鱼 App 扫码确认 → 自动搜
go run ./cmd/goofish-search -q 键盘 -login -pages 1

# 同一 -profile 已登录后，可直接搜
go run ./cmd/goofish-search -q 键盘 -pages 1

# 登录态 / 浏览器 health
go run ./cmd/goofish-search -health

# 个人卖家 + 地区过滤 + 补详情
go run ./cmd/goofish-search -q 键盘 -region 上海 -enrich -max-enrich 5

# 按商品 ID 查详情（想要/浏览/成色/正文/图）
go run ./cmd/goofish-search -item 1107126093131
go run ./cmd/goofish-search -item 1107126093131,1105032899153

# 卖家资料 + 在售列表（userId 来自详情 SellerID）
go run ./cmd/goofish-search -seller 2218307652680
go run ./cmd/goofish-search -seller 2218307652680 -seller-pages 2

# 包含店铺、成色过滤（成色建议配合 -enrich）
go run ./cmd/goofish-search -q 键盘 -business -condition 几乎全新 -enrich

go test ./...
```

二维码会写到 `data/goofish-profile/login-qr.png` 并尝试自动打开。

### 过滤说明

| 参数 | 作用 |
|------|------|
| （默认） | `quickFilter:filterPersonal`，只要个人 |
| `-business` | 包含店铺 |
| `-region` | 客户端：`Location` 子串 |
| `-condition` | 客户端：`Condition` 子串；列表常无成色，`-enrich` 后更准 |
| `-min-price` / `-max-price` | 搜索 payload 价格区间 |

### EnrichDetails

对已有 Item 补想要数、浏览、正文、图。优先截获详情页 `mtop.taobao.idle.pc.detail`，失败再页面内 mtop POST；带 `DetailInterval` 节流。

### 风控

命中滑块 / RGV587 / 限流时会：

1. 写入内存门闩 + `data/goofish-profile/goofish-risk.json`（进程重启仍生效）
2. CLI 打印中文说明；**验证链接经常没有**（很多风控包只有 `ret`，没有 punish URL）
3. 无链接时：`go run ./cmd/goofish-search -verify` 用同一 profile 开可见窗口做人机验证
4. 完成后：`go run ./cmd/goofish-search -clear-risk` 再重试
5. `-health` 在仍需验证或冷却中时 exit 4

解析容错与抓包形态 fixture 见 `goofish/parse/testdata/`。
