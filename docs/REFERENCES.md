# 参考项目

卖家侧「高热商品 + 机会分 → AI 商机简报」MVP 的对标清单。  
每项只写清 **借用点 / 本阶段不借用**。

| 项目 | 借用 | 不借用（本阶段） |
|------|------|------------------|
| [duceman495/xianyu-radar](https://github.com/duceman495/xianyu-radar) | 机会分、价格带、热度口径、合规边界（公开在售、本人扫码） | Python CLI / Agent Skill 形态 |
| [Usagi-org/ai-goofish-monitor](https://github.com/usagi-org/ai-goofish-monitor) | 自然语言需求 → 结构化判断思路；通知形态可后置 | Playwright 全量监控架构、账号池 |
| [LinBlink/super-ai-goofish-monitor](https://github.com/LinBlink/super-ai-goofish-monitor) | AI 调用稳健化（超时/失败提示）；价格趋势洞察可后置 | 完整 Vue 控制台 fork |
| [HRuiCcc/RuiC-GoofishHunter](https://github.com/HRuiCcc/RuiC-GoofishHunter) | 「规则分先行、AI 只复核头部」；下一阶段买家捡漏 | 本阶段不做 0–100 捡漏分 |
| [tristanwqy/GooFish-AIMonitor](https://github.com/tristanwqy/GooFish-AIMonitor) | 自然语言筛选条件 UX | 收藏降价主路径 |
| [SkySabre/goofish-price-mcp](https://github.com/SkySabre/goofish-price-mcp) | 把本地行情暴露给 Agent 的思路 | 本阶段不做 MCP |

## 本仓库落地映射

- **规则层**：`Heat`、`OpportunityScore`、`PriceBand`、`TopHeat`（见 `internal/radar/heat.go`）
- **AI 层**：OpenAI 兼容 Chat Completions → `OpportunityBrief`（见 `internal/radar/ai`）
- **入口**：`POST /api/v1/radar/opportunity/brief`
