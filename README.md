<p align="center">
  <img src="./desktop/assets/easy-stock.png" width="96" height="96" alt="easy-stock" />
</p>

<h1 align="center">easy-stock</h1>

<p align="center">
  <strong>面向 A 股、港股与 ETF 的本地桌面投研工具</strong><br />
  收大 V 复盘、看连板与题材、做个股估值排雷、给持仓体检调仓。数据留在本地，每条结论都能点回原文和财报。
</p>

<p align="center">
  <a href="https://easy-stock.org"><strong>产品官网</strong></a> ·
  <a href="https://easy-stock.org/blog/series/tool-playbook/"><strong>实战教程合集（13 篇）</strong></a> ·
  <a href="https://easy-stock.org/blog/first-time-setup/"><strong>安装与配置指南</strong></a> ·
  <a href="https://easy-stock.org/blog/compare-vs-generic-ai/">对比聊天框</a> ·
  <a href="https://easy-stock.org/faq/">常见问题</a> ·
  <a href="https://github.com/jundizhou/easy-stock/releases/latest"><strong>下载最新版</strong></a> ·
  <a href="https://gitee.com/zhoujundi/easy-stock">Gitee 镜像</a> ·
  <a href="https://qm.qq.com/q/lizlauc32U">QQ 交流群 422158208</a> ·
  <a href="./README_EN.md">English</a>
</p>

<p align="center">
  <a href="https://easy-stock.org"><img alt="Website" src="https://img.shields.io/badge/Website-easy--stock.org-1B5E46" /></a>
  <a href="https://easy-stock.org/blog/"><img alt="Blog Playbook" src="https://img.shields.io/badge/实战博客-13篇合集已完结-1B5E46" /></a>
  <a href="https://github.com/jundizhou/easy-stock/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/jundizhou/easy-stock?label=Release&color=2563EB" /></a>
  <a href="https://github.com/jundizhou/easy-stock/stargazers"><img alt="GitHub stars" src="https://img.shields.io/github/stars/jundizhou/easy-stock?style=flat" /></a>
  <a href="https://gitee.com/zhoujundi/easy-stock"><img alt="Gitee stars" src="https://gitee.com/zhoujundi/easy-stock/badge/star.svg?theme=dark" /></a>
  <img alt="Platform" src="https://img.shields.io/badge/Platform-macOS%20%7C%20Windows-475569" />
  <img alt="License" src="https://img.shields.io/badge/License-Non--Commercial-EA580C" />
</p>

<p align="center">
  <a href="#1-大-v-自动复盘">大 V 复盘</a> ·
  <a href="#2-个股港股与-etf-研究">个股研究</a> ·
  <a href="#3-持仓巡检与调仓对比">持仓体检</a> ·
  <a href="#4-短线连板趋势题材与盯盘监控">看盘与监控</a> ·
  <a href="#5-游资心法与-ai-对话">心法与对话</a> ·
  <a href="#快速上手">快速上手</a>
</p>

<p align="center">
  <a href="./docs/assets/readme-ai-dashboard-2026-12.webp">
    <img src="./docs/assets/readme-ai-dashboard-2026-12.webp" width="960" alt="easy-stock 主界面：AI 总控台" />
  </a><br />
  <sub>
    第一次使用？先看官网 <a href="https://easy-stock.org/blog/daily-workflow-roadmap/"><strong>00 全景导读：一个交易日完整动线 ↗</strong></a> ·
    <a href="https://easy-stock.org/blog/first-time-setup/"><strong>01 安装与 10 分钟首次配置 ↗</strong></a> ·
    <a href="https://easy-stock.org/blog/ai-cockpit-all-day/"><strong>02 全天候 AI 总控台实战 ↗</strong></a>
  </sub>
</p>

---

## 核心功能

平时看盘和做研究，信息散在行情软件、F10 财报、公告以及雪球、淘股吧和公众号里，手工整理费时间，直接贴给大模型又容易漏数、编数字。**easy-stock** 把常用数据源和计算直接做到本机客户端里：程序先整理客观数据和原文，再交给模型做拆解与交叉核验，每条结论都附带来源和采集时间。

> 想先搞清楚它和直接用 ChatGPT / DeepSeek 网页版聊 A 股有什么区别？阅读官网深度对比：[《用通用大模型聊 A 股，和用 easy-stock 有什么区别？》 ↗](https://easy-stock.org/blog/compare-vs-generic-ai/)

### 1. 大 V 自动复盘

- **多平台自动采集与归档**：自动同步关注的雪球、淘股吧、X 作者主页，支持官方 `zsxq-cli` 接入知识星球，支持粘贴微信公众号文章链接导入，清洗正文后统一存在本地。
- **跨作者共识与分歧**：一键生成「今日大 V 观点共识」，梳理多位作者的共同方向、核心分歧、盘面事实和次日验证条件，并可回看原文对照。
- **定时复盘与推送**：按深交所交易日历在交易日前一晚定时运行（默认 22:00，可改时间），支持把完整 Markdown 复盘结果推送到飞书、钉钉群。
- **官网图文实战**：[10 · 5 平台大 V 自动复盘、每日共识与个人日记怎么用 ↗](https://easy-stock.org/blog/daily-review-and-consensus/) · [功能口径专题 ↗](https://easy-stock.org/features/daily-review/)

<table>
  <tr>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-auto-review-2026-12.webp"><img src="./docs/assets/readme-auto-review-2026-12.webp" alt="大 V 自动复盘与文章归档" /></a><br />
      <sub><strong>复盘日记</strong> · 多平台文章自动同步、清洗与 AI 复盘提炼</sub>
    </td>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-daily-consensus-2026-12.webp"><img src="./docs/assets/readme-daily-consensus-2026-12.webp" alt="今日大 V 观点共识与次日剧本" /></a><br />
      <sub><strong>每日共识</strong> · 跨作者市场四层框架、共识分歧与次日剧本</sub>
    </td>
  </tr>
</table>

### 2. 个股、港股与 ETF 研究

按「观察 / 准备新开仓 / 已有持仓」和「超短 / 波段 / 中期」设定目标，支持四档深度（**量化速览**无需调用模型，**快速 / 标准 / 深度**逐级展开）：

- **程序先算客观指标**：自动拉取行情、多期财报、F10 主营产品与地区毛利率、研发费用与资产负债表科目，确定性算出近 4 季单季拐点、`PS-TTM`、`EV/Sales`、账面净现金及同业中位数。
- **按公司类型选估值框架**：高研发成长股看 `PS / EV-Sales` 与分部（SOTP），成熟盈利股看 `PE / PB` 与分红，避免用静态 PE 一刀切。
- **买方排雷与可核验出处**：分开列出支持依据、反证、确认/失效条件，并整理存货、现金流背离、再融资摊薄等排雷项及核验指标；`deep` 深度模式支持最多 2 次受控联网补证（严控发布日期不晚于截止日）。
- **官网图文实战**：[08 · 量化速览 30 秒初筛 + 四档买方估值路由与财报排雷 ↗](https://easy-stock.org/blog/stock-ai-valuation-and-redflags/) · [功能口径专题 ↗](https://easy-stock.org/features/stock-research/)

<p align="center">
  <a href="./docs/assets/readme-stock-analysis-2026-12.webp">
    <img src="./docs/assets/readme-stock-analysis-2026-12.webp" width="880" alt="个股研究界面" />
  </a>
</p>

### 3. 持仓巡检与调仓对比

支持保存多套组合方案（单方案最多 10 只，支持 A 股 / 港股 / ETF 混合配置），可单独配置定时巡检与飞书/钉钉推送：

- **四维固定权重体检**：复用 24 小时内有效个股报告，按「持仓逻辑 35% / 组合结构 25% / 风险管理 25% / 策略匹配 15%」拆解组合问题，检查集中度与历史相关性。
- **原组合 vs 建议组合同次复评**：一键测算减仓、替换和新增标的的资金去向与触发条件，严格锁死总仓位边界，**仅作研究参考，绝不自动下单**。
- **官网图文实战**：[09 · 持仓四维巡检揪出隐性扎堆与同口径调仓对比 ↗](https://easy-stock.org/blog/portfolio-inspection-and-rebalance/) · [功能口径专题 ↗](https://easy-stock.org/features/portfolio-audit/)

<table>
  <tr>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-portfolio-inspection-2026-12.webp"><img src="./docs/assets/readme-portfolio-inspection-2026-12.webp" alt="持仓 AI 巡检" /></a><br />
      <sub><strong>持仓巡检</strong> · 四维评分、风险提示与逐股证据</sub>
    </td>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-portfolio-optimization-2026-12.webp"><img src="./docs/assets/readme-portfolio-optimization-2026-12.webp" alt="AI 持仓优化" /></a><br />
      <sub><strong>调仓对比</strong> · 原持仓与建议持仓同次复评对照</sub>
    </td>
  </tr>
</table>

### 4. 短线连板、趋势题材与盯盘监控

- **短线连板**：涨停池、连板梯队、封板晋级率、昨日反馈与情绪历史曲线同屏查看。
- **趋势题材**：聚合主线热度、上涨宽度、个股梯队与日/周/月题材指数 K 线。
- **行情总览与监控中心**：核心指数、快讯、盘中/日 K 四维共振、国家队宽基 ETF、行业资金、两融期指、龙虎榜与研报集中浏览；自选股支持智能雷达、交易所异动预警与止盈止损规则提醒（**全部免 API Key 可用**）。
- **官网图文实战**：[03 盘中共振对比 ↗](https://easy-stock.org/blog/intraday-resonance-and-pulse/) · [04 监控中心智能雷达 ↗](https://easy-stock.org/blog/monitor-center-smart-radar/) · [05 短线连板与游资心法 ↗](https://easy-stock.org/blog/limit-up-and-trading-mastery/) · [06 趋势题材与 K 线 ↗](https://easy-stock.org/blog/theme-radar-and-index-kline/) · [07 13 项资金与研究信号 ↗](https://easy-stock.org/blog/market-funds-and-research-signals/)

<table>
  <tr>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-short-term-2026-12.webp"><img src="./docs/assets/readme-short-term-2026-12.webp" alt="短线连板分析" /></a><br />
      <sub><strong>短线连板</strong> · 情绪曲线、连板梯队与封板晋级率</sub>
    </td>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-theme-radar-2026-12.webp"><img src="./docs/assets/readme-theme-radar-2026-12.webp" alt="趋势题材雷达" /></a><br />
      <sub><strong>趋势题材</strong> · 主线强度排序、个股梯队与指数 K 线</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-market-overview-2026-12.webp"><img src="./docs/assets/readme-market-overview-2026-12.webp" alt="行情总览" /></a><br />
      <sub><strong>行情总览</strong> · 快讯、核心指数、盘中/日 K 共振与资金流向</sub>
    </td>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-monitor-2026-12.webp"><img src="./docs/assets/readme-monitor-2026-12.webp" alt="监控中心" /></a><br />
      <sub><strong>监控中心</strong> · 自选盯盘、智能雷达与规则预警</sub>
    </td>
  </tr>
</table>

### 5. 游资心法与 AI 对话

- **游资心法库**：内置常见游资人物与交易理念原文资料，支持按主题检索和 AI 辅助研读，沉淀个人笔记。
- **本地 AI 对话**：统一接入 Hermes 与 Codex 双运行时，共享模型配置、思考强度、Skills 与 MCP 工具，会话记录保留在本机。
- **官网图文实战**：[11 · AI 对话双引擎、SOTP 估值看板与 Skills/MCP ↗](https://easy-stock.org/blog/ai-chat-sotp-skills-mcp/) · [12 · Token 统计控本与无人值守自动化闭环 ↗](https://easy-stock.org/blog/token-budget-and-automation-loop/)

<table>
  <tr>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-trading-mastery-2026-12.webp"><img src="./docs/assets/readme-trading-mastery-2026-12.webp" alt="游资心法库" /></a><br />
      <sub><strong>游资心法库</strong> · 按人物研读原文与深度研读报告</sub>
    </td>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-ai-chat-2026-12.webp"><img src="./docs/assets/readme-ai-chat-2026-12.webp" alt="AI 对话工作区" /></a><br />
      <sub><strong>AI 对话</strong> · 支持买方估值看板、Skills 与 MCP 的本地研究助手</sub>
    </td>
  </tr>
</table>

---

## 快速上手

客户端开箱即用，**无需安装 Go、Node.js 或 Python**。所有研究记录、文章归档和模型会话均保存在你的本机。

1. **下载安装**：前往 [产品官网 easy-stock.org](https://easy-stock.org/#download) 或 [GitHub Releases](https://github.com/jundizhou/easy-stock/releases/latest) 下载对应安装包（macOS Apple 芯片 / Intel 芯片 DMG，或 Windows x64 安装程序）。
2. **先免 Key 体验（可选）**：行情总览 16 项资金与共振视图、监控中心、短线连板、趋势题材、21 位游资心法原文和个股「量化速览」安装后即可直接使用。
3. **10 分钟配齐设置**：按官网图文版 [《安装与首次配置指南》 ↗](https://easy-stock.org/blog/first-time-setup/) 依次配好大模型 API（DeepSeek / Kimi / 通义千问 / OpenAI / Anthropic 等）、个人飞书/钉钉投研群推送与雪球/淘股吧/知识星球授权。
4. **按场景上手每个工具**：跟着官网 [《13 篇全工具实战合集》 ↗](https://easy-stock.org/blog/series/tool-playbook/) 从盘前到盘后逐篇实操。

### 官网实战指南（推荐在线阅读，含完整配图与演示视频）

| 官网入口 | 内容说明 |
| --- | --- |
| [产品官网 easy-stock.org ↗](https://easy-stock.org) | 2 分钟中文配音实机演示短片、9 大工作区预览与一键下载入口 |
| [全工具实战合集（13 篇全完结） ↗](https://easy-stock.org/blog/series/tool-playbook/) | 从 00 全景导读、01 首次配置、02 全天候总控台，到免 Key 看盘底座与 AI 研判全场景带图教程 |
| [安装与首次配置指南 ↗](https://easy-stock.org/blog/first-time-setup/) | SHA-256 校验、DeepSeek/Kimi 与 Hermes/Codex 引擎配置、飞书/钉钉个人投研群与 5 平台授权 |
| [对比通用大模型聊 A 股 ↗](https://easy-stock.org/blog/compare-vs-generic-ai/) | 10 项投研维度实测对比直接用 ChatGPT/DeepSeek 网页版与本地投研工作台的差异 |
| [常见问题百科（16 问） ↗](https://easy-stock.org/faq/) | 费用与非商业协议、免 Key 范围、Token 成本、数据源与隐私合规边界集中解答 |
| [版本更新日志 ↗](https://easy-stock.org/changelog/) | 公开稳定版演进记录与安装包校验链接 |

### 仓库本地文档（离线查阅与开发者参考）

| 文档 | 内容说明 |
| --- | --- |
| [下载与安装说明](./docs/downloads.md) | macOS / Windows 安装步骤、芯片区分与 SHA-256 校验（源码镜像见 [Gitee](https://gitee.com/zhoujundi/easy-stock)） |
| [使用帮助与模型配置](./docs/user-guide.md) | DeepSeek / Kimi 等 API Key 配置，以及雪球、淘股吧、知识星球登录与同步步骤 |
| [消息通知配置](./docs/notifications.md) | 飞书与钉钉群机器人接入，定时复盘与持仓巡检自动推送 |
| [Skill 添加与启用](./docs/skill-installation.md) | 添加自定义研究 Skill 与扩展本机能力 |
| [开发者文档](./docs/development.md) | 源码运行、调试、测试与桌面端打包（模块说明见 [架构文档](./backend/docs/architecture.md)） |

<details>
<summary><strong>技术栈与系统架构</strong></summary>

- **桌面端**：Electron（内嵌 Go 后端、Hermes / Codex 运行时与雪球/淘股吧浏览器桥接）
- **后端**：Go + SQLite（多数据源适配与降级、量化/估值计算、证据快照、断点续跑与定时调度）
- **前端**：React + TypeScript

<p align="center">
  <a href="./docs/assets/easy-stock-ai-architecture.svg">
    <img src="./docs/assets/easy-stock-ai-architecture.svg" width="960" alt="easy-stock 系统架构图" />
  </a>
</p>
</details>

---

## 社区与反馈

- **QQ 交流群**：[点击加入 422158208](https://qm.qq.com/q/lizlauc32U)
- **问题与建议**：提交 [GitHub Issues](https://github.com/jundizhou/easy-stock/issues/new/choose) 或参与 [Discussions](https://github.com/jundizhou/easy-stock/discussions)
- **参与贡献**：先阅读 [CONTRIBUTING.md](./CONTRIBUTING.md) 与 [ROADMAP.md](./ROADMAP.md)；安全漏洞请按 [SECURITY.md](./SECURITY.md) 私下反馈

---

## 许可与免责声明

- **许可证**：本项目原创代码与文档采用 [PolyForm Noncommercial License 1.0.0](./LICENSE)（源码可用，非 OSI 商业开源协议）。允许个人学习、研究和非商业用途自由使用与修改；**任何直接或间接的商业用途**（含企业部署、付费服务、SaaS、二次销售等）须先联系作者取得书面授权。
- **风险提示**：本项目仅用于信息整理与辅助研究，不构成任何投资建议或收益承诺。行情、第三方资料与 AI 分析均可能存在延迟或偏差，请结合原始公告与数据独立决策并自担风险。

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=jundizhou/easy-stock&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=jundizhou/easy-stock&type=Date" />
    <img alt="Star History" width="680" src="https://api.star-history.com/svg?repos=jundizhou/easy-stock&type=Date" />
  </picture>
</p>
