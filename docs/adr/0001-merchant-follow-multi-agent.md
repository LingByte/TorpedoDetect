# 商家订阅为主入口 + 多 Agent 厚观测

稳态发现环不以 LLM 发明黑话词表为主入口（平台黑话会导致空转），而以 **MerchantFollow** 订阅先知商家上新为主信号；标题原文反哺 Lexicon，再用横向 Search 补供给。

**冷启动例外**：操作者输入关键词 → `listing` 池搜索 → 入库 Listing → `merchant` 池拉画像 → 按在售/已售（及近期活跃）阈值自动 MerchantFollow，再用 `listing.seller` 把环转起来。Expand 扩订与 Watch 晋升仍需人确认。

采集一律进 listing / detail / merchant 三协程池（HTTP 只 Submit）；词网/行情/风控/简报为规则层读库；`pkg/relay` 仅作 Analyst 主参谋。
