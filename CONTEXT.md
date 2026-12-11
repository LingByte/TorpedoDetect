# TorpedoDetect — 闲鱼雷达

监控闲鱼公开在售商品，沉淀热度与行情信号，结合 AI 生成卖家侧商机简报，帮助发现供给缺口与高热卖点。操作者选定赛道后，冷启动用种子词挖商家并自动订阅；稳态在赛道内以 MerchantFollow 跟商为主、有界词网探针与 Watch 盯盘为辅。Goofish 采集一律进 listing/detail/merchant 三协程池，避免 HTTP 阻塞与风控。

## Language

**Track（赛道）**：
操作者选定的供给方向（卖什么），是采集、词网、行情与商机简报的主作用域；含种子词与轮询约定。
_Avoid_: 租户、项目、任务包、爬虫配置、账号分组

**Merchant（商家）**：
闲鱼上的卖家主体，以平台 `seller_id` 唯一标识，可携带画像快照（粉丝、在售、信用等）。
_Avoid_: 店铺账号、User、卖家账号池

**MerchantFollow（商家订阅）**：
本机对某 Merchant 的持续跟进约定，是发现环的主输入（频率、启用态）。
_Avoid_: 关注列表、收藏夹、账号监控任务

**Watch（关注）**：
一组以关键词（可含已观察黑话）为核心的持续监测订阅，定义扫什么、扫多勤、价格边界；可由赛道简报建议后经人确认晋升，不是冷启动入口。
_Avoid_: 任务、爬虫配置、关键词任务、赛道种子词本身

**Listing（在售商品）**：
闲鱼上一条可公开访问的在售商品快照主体，以平台 `item_id` 唯一标识；标题保持原文以观察黑话。
_Avoid_: Product、商品 SKU、Goods

**LexiconTerm（词网词条）**：
从 Listing 标题等语料中观察得到的黑话或品类片段（优先 AI 抽取，供横向探针与盯盘使用）。
_Avoid_: 关键词库、人工黑话总表、同义词字典（若指人工维护）、规则滑窗切词结果当唯一真相

**Heat（热度）**：
由想要数、浏览量、收藏量合成的人气信号，用于排序与行情判断。
_Avoid_: 热搜、销量、成交量

**OpportunityScore（机会分）**：
某价格带上「需求强度 / (供给量 + 1)」的比值，用来找供给少但需求强的区间。
_Avoid_: 推荐分、AI 分、捡漏分

**OpportunityBrief（商机简报）**：
基于 TopHeat、BestBand、跨商簇、商家脉搏与风险标签的 AI 结构化结论（卖什么、定哪档价、风险与动作）。
_Avoid_: OpportunityScore、捡漏分、推荐流

**ScanRun（扫描轮次）**：
一次采集执行记录（跟商 / 横向探针 / 盯盘等），包含抓取条数、新增/更新与状态。
_Avoid_: Job、爬取任务、批次（除非特指多关键词对比批次）

**PriceBand（价格带）**：
按固定步长切分的价格区间，机会分与供给结构都按价格带聚合。
_Avoid_: 价位、档位

**Session（会话）**：
本人扫码后落在本机浏览器 Profile 中的闲鱼登录态，供页面驱动采集复用；池内以 Profile 目录为边界登记元数据与探活态。
_Avoid_: Cookie 文件、账号、Token 破解

**SessionPool（会话池）**：
本机维护的一组 Session，按可用态供扫描编排租借与归还。
_Avoid_: 账号池、Cookie 池、代理池

## 参考项目

详见 [docs/REFERENCES.md](docs/REFERENCES.md)。核心对标：

- 行情雷达 / 机会分：`duceman495/xianyu-radar`
- AI 判断与监控：`Usagi-org/ai-goofish-monitor`、`LinBlink/super-ai-goofish-monitor`
- 规则先行 + AI 复核：`HRuiCcc/RuiC-GoofishHunter`
- 自然语言条件 UX：`tristanwqy/GooFish-AIMonitor`
- Agent 行情工具：`SkySabre/goofish-price-mcp`

本阶段优先 **卖家侧高热商机**；买家捡漏推送为下一阶段。
