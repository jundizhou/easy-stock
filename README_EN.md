<p align="center">
  <img src="./desktop/assets/easy-stock.png" width="96" height="96" alt="easy-stock" />
</p>

<h1 align="center">easy-stock</h1>

<p align="center">
  <strong>Local desktop AI research workbench for China A-shares, Hong Kong stocks, and ETFs</strong><br />
  Collect post-market reviews, track themes and limit-up ladders, run buy-side valuation and red-flag checks, and audit your portfolio — with data kept locally and every conclusion traceable to primary sources and filings.
</p>

<p align="center"><sub>English | <a href="./README.md">简体中文</a></sub></p>

<p align="center">
  <a href="https://easy-stock.org/en/"><strong>Official Website</strong></a> ·
  <a href="https://easy-stock.org/en/guide/"><strong>Online Quick Start</strong></a> ·
  <a href="https://easy-stock.org/en/compare/">Compare vs. Chatbots</a> ·
  <a href="https://easy-stock.org/en/faq/">FAQ</a> ·
  <a href="https://github.com/jundizhou/easy-stock/releases/latest"><strong>Download Latest</strong></a> ·
  <a href="https://gitee.com/zhoujundi/easy-stock">Gitee Mirror</a> ·
  <a href="https://qm.qq.com/q/lizlauc32U">QQ Group 422158208</a>
</p>

<p align="center">
  <a href="https://easy-stock.org/en/"><img alt="Website" src="https://img.shields.io/badge/Website-easy--stock.org-1B5E46" /></a>
  <a href="https://github.com/jundizhou/easy-stock/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/jundizhou/easy-stock?label=Release&color=2563EB" /></a>
  <a href="https://github.com/jundizhou/easy-stock/stargazers"><img alt="GitHub stars" src="https://img.shields.io/github/stars/jundizhou/easy-stock?style=flat" /></a>
  <a href="https://gitee.com/zhoujundi/easy-stock"><img alt="Gitee stars" src="https://gitee.com/zhoujundi/easy-stock/badge/star.svg?theme=dark" /></a>
  <img alt="Platform" src="https://img.shields.io/badge/Platform-macOS%20%7C%20Windows-475569" />
  <img alt="License" src="https://img.shields.io/badge/License-Non--Commercial-EA580C" />
</p>

<p align="center">
  <a href="#1-automated-post-market-review">Post-Market Review</a> ·
  <a href="#2-a-share-hong-kong-stock--etf-research">Stock &amp; ETF Research</a> ·
  <a href="#3-portfolio-inspection--rebalancing-comparison">Portfolio Checks</a> ·
  <a href="#4-limit-up-ladder-theme-radar--monitoring">Market &amp; Monitor</a> ·
  <a href="#5-trading-wisdom--local-ai-chat">Wisdom &amp; AI Chat</a> ·
  <a href="#getting-started">Getting Started</a>
</p>

<p align="center">
  <a href="./docs/assets/readme-ai-dashboard-2026-12.webp">
    <img src="./docs/assets/readme-ai-dashboard-2026-12.webp" width="960" alt="easy-stock main workspace: AI dashboard" />
  </a>
</p>

> **Language & Baseline:** The desktop UI is primarily Chinese because it targets China's market microstructure and localized data sources; the codebase, architecture, quick start, and sample report are English-friendly. Documented against public release **[v2.0.3](https://github.com/jundizhou/easy-stock/releases/tag/v2.0.3)** (verified December 28, 2026).

---

## Core Features

Market quotes, F10 financials, filings, and commentator reviews are scattered across quote terminals, Xueqiu, TaoGuba, Knowledge Planet, WeChat, and X. Copying everything by hand is slow, while pasting raw snippets into a generic chatbot invites missing numbers and fabricated figures. **easy-stock** runs deterministic data gathering and financial math in a local desktop app first, then hands structured evidence to your chosen AI model for cross-checked reasoning — attaching sources and capture timestamps to every claim.

### 1. Automated Post-Market Review

- **Multi-platform collection & local archiving**: Automatically syncs followed Xueqiu, TaoGuba, and X profiles, integrates Knowledge Planet via the bundled official `zsxq-cli` (QR-code auth; requires the community owner's Skill permission), and imports WeChat articles by URL — cleaning and storing full text locally.
- **Cross-author consensus & disagreement**: Generates a daily consensus report distilling shared themes, core disagreements, market facts, and next-session verification conditions with direct links back to source posts.
- **Calendar-aware scheduling & push notifications**: Runs on the Shenzhen Stock Exchange calendar on the evening before each trading day (default 22:00 Beijing time, configurable) and pushes complete Markdown summaries to Feishu or DingTalk group bots.

<table>
  <tr>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-auto-review-2026-12.webp"><img src="./docs/assets/readme-auto-review-2026-12.webp" alt="Automated post-market review and article archive" /></a><br />
      <sub><strong>Review Diary</strong> · Multi-platform syncing, cleaning, and AI review distillation</sub>
    </td>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-daily-consensus-2026-12.webp"><img src="./docs/assets/readme-daily-consensus-2026-12.webp" alt="Daily commentator consensus and next-session scenarios" /></a><br />
      <sub><strong>Daily Consensus</strong> · Four-layer market frame, disagreements, and next-day playbook</sub>
    </td>
  </tr>
</table>

### 2. A-Share, Hong Kong Stock & ETF Research

Choose your research purpose (**Observe / New Position / Existing Holding**), horizon (**Very Short / Swing / Medium**), and depth (**Quantitative Preview** requires no AI model call; **Quick / Standard / Deep** expand progressively). Supports 6-digit A-share tickers, 5-digit Hong Kong tickers (relative strength benchmarked against Hang Seng Index), and ETFs:

- **Deterministic financial math first**: Automatically fetches quotes, market cap, dividend yield, multi-period financials, F10 product/region gross margins, R&D spend, and key balance-sheet items — deterministically computing rolling revenue, 4-quarter single-quarter inflections, R&D-ratio trends, `PS-TTM`, `EV/Sales`, net cash, and peer `PE/PB` medians.
- **Archetype-routed valuation & SOTP**: Routes across five company archetypes instead of applying static PE blindly — using `PS / EV-Sales` and SOTP views for high-R&D growth names, and `PE / PB` plus dividend metrics for mature profitable companies.
- **Buy-side red-flag checklist & auditable evidence**: Separates supporting facts, opposing evidence, confirmation/invalidation conditions, and buy-side red flags (inventory, cash-flow divergence, dilution/refinancing) with concrete verification metrics. `deep` research allows up to 2 sandboxed web-search supplements strictly gated to `date <= cutoff_at` to prevent future-information leakage.

<p align="center">
  <a href="./docs/assets/readme-stock-analysis-2026-12.webp">
    <img src="./docs/assets/readme-stock-analysis-2026-12.webp" width="880" alt="Stock research workbench" />
  </a>
</p>

### 3. Portfolio Inspection & Rebalancing Comparison

Maintain multiple saved portfolio plans (up to 10 mixed A-share, Hong Kong stock, and ETF holdings per plan, with HK positions converted via reference FX) with per-plan scheduled inspections and Feishu/DingTalk alerts:

- **Fixed-weight four-dimensional audit**: Reuses valid AI stock reports from the past 24 hours, scores the portfolio on **Holding Thesis (35%) / Portfolio Structure (25%) / Risk Management (25%) / Strategy Fit (15%)**, and flags theme concentration and historical correlation risks.
- **Paired review of original vs. proposed holdings**: Evaluates reductions, replacements, and additions side by side using the same evidence snapshot while locking total equity/cash exposure (capped at 70% cumulative replacement and up to 2 new names). **For research reference only — never places orders.**

<table>
  <tr>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-portfolio-inspection-2026-12.webp"><img src="./docs/assets/readme-portfolio-inspection-2026-12.webp" alt="Portfolio AI inspection" /></a><br />
      <sub><strong>Portfolio Inspection</strong> · Four-dimensional scores, risks, and per-holding evidence</sub>
    </td>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-portfolio-optimization-2026-12.webp"><img src="./docs/assets/readme-portfolio-optimization-2026-12.webp" alt="AI portfolio optimization comparison" /></a><br />
      <sub><strong>Rebalancing Comparison</strong> · Paired review of current vs. proposed holdings</sub>
    </td>
  </tr>
</table>

### 4. Limit-Up Ladder, Theme Radar & Monitoring

- **Limit-Up Ladder & Sentiment**: Tracks the limit-up pool, consecutive tiers, promotion rates, prior-session follow-through, and a historical sentiment curve in one view.
- **Trend Theme Radar**: Ranks mainline theme heat, breadth, stock ladders, and daily/weekly/monthly theme-index candlesticks with volume.
- **Market Overview & Monitoring Center**: Unifies core indices, news flashes, sector capital flows, Dragon-Tiger list, ETF net-subscription tracking, and filings; supports session-aware A-share and Hong Kong watchlist alerts, anomaly radar, and take-profit/stop-loss rules with optional group-bot notifications.

<table>
  <tr>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-short-term-2026-12.webp"><img src="./docs/assets/readme-short-term-2026-12.webp" alt="Short-term limit-up ladder analysis" /></a><br />
      <sub><strong>Limit-Up Ladder</strong> · Sentiment history, tiers, and promotion rates</sub>
    </td>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-theme-radar-2026-12.webp"><img src="./docs/assets/readme-theme-radar-2026-12.webp" alt="Trend theme radar" /></a><br />
      <sub><strong>Theme Radar</strong> · Mainline momentum, stock ladders, and index candles</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-market-overview-2026-12.webp"><img src="./docs/assets/readme-market-overview-2026-12.webp" alt="Market overview" /></a><br />
      <sub><strong>Market Overview</strong> · News flashes, indices, intraday/daily resonance, and capital flows</sub>
    </td>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-monitor-2026-12.webp"><img src="./docs/assets/readme-monitor-2026-12.webp" alt="Monitoring center" /></a><br />
      <sub><strong>Monitoring Center</strong> · Watchlist rules, smart radar, and alerts</sub>
    </td>
  </tr>
</table>

### 5. Trading Wisdom & Local AI Chat

- **Trading Wisdom Library**: Primary texts and frameworks from well-known domestic short-term traders, searchable by topic with AI-assisted study and personal notes.
- **Local AI Chat (Hermes + Codex)**: Bundles both **Hermes** (`1.0.8`) and **Codex** (`0.179.0`) runtimes sharing model profiles, reasoning levels, Skills, and MCP tools — keeping all conversations and research artifacts on your device.

<table>
  <tr>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-trading-mastery-2026-12.webp"><img src="./docs/assets/readme-trading-mastery-2026-12.webp" alt="Trading wisdom library" /></a><br />
      <sub><strong>Trading Wisdom Library</strong> · Primary trader texts and deep study reports</sub>
    </td>
    <td width="50%" align="center">
      <a href="./docs/assets/readme-ai-chat-2026-12.webp"><img src="./docs/assets/readme-ai-chat-2026-12.webp" alt="Local AI chat workspace" /></a><br />
      <sub><strong>Local AI Chat</strong> · Buy-side visual valuation canvas powered by Skills and MCP</sub>
    </td>
  </tr>
</table>

---

## Getting Started

The desktop installers bundle all required runtimes — **no Go, Node.js, or Python installation required**. All research records, article archives, and model sessions stay on your machine.

1. **Download & install**: Get the latest installer from [GitHub Releases](https://github.com/jundizhou/easy-stock/releases/latest) (macOS Apple Silicon / Intel DMG, or Windows x64 installer). Want to explore first with no installation or API key? Read the [fictional English sample report](./docs/product-hunt/sample-report.md).
2. **Explore before adding a key (optional)**: Market Overview, Theme Radar, Limit-Up Ladder, and Stock **Quantitative Preview** work immediately without a model API key.
3. **Connect your model API**: Open **系统设置** (System Settings) and enter your own API key (OpenAI, DeepSeek, Qwen, Moonshot/Kimi, MiniMax, Anthropic, or custom OpenAI-compatible endpoints; billed directly by your provider). Follow the [English Quick Start](./docs/quick-start.en.md) for step-by-step UI translations.
4. **Run your first workflow**: Search an A-share, HK stock, or ETF to run AI research, add holdings for a portfolio audit, or connect Xueqiu / TaoGuba / Knowledge Planet / X for automated daily reviews.

| Guide | Description |
| --- | --- |
| [Official Website (easy-stock.org)](https://easy-stock.org/en/) | Narrated product walkthrough with English captions, all 12 desktop views, [online quick start](https://easy-stock.org/en/guide/), [chatbot comparison](https://easy-stock.org/en/compare/), and [FAQ](https://easy-stock.org/en/faq/) |
| [Illustrated Tool Playbook (Chinese, 13 Parts)](https://easy-stock.org/blog/series/tool-playbook/) | Scenario-based walkthroughs for every workspace — setup, AI Cockpit, resonance scan, monitor center, valuation red-flags, portfolio audit, and Token ledger |
| [English Quick Start](./docs/quick-start.en.md) | Step-by-step installation, model API connection, and first stock research task with Chinese UI translations |
| [Fictional English Sample Report](./docs/product-hunt/sample-report.md) | No-install reading example showing thesis, counterevidence, source timestamps, and conditions |
| [Download & Checksum Guide (Chinese)](./docs/downloads.md) | macOS / Windows installer selection, upgrades, and `SHA256SUMS.txt` verification ([Gitee mirror](https://gitee.com/zhoujundi/easy-stock)) |
| [User Guide & Integrations (Chinese)](./docs/user-guide.md) | Model setup plus Xueqiu, TaoGuba, Knowledge Planet (`zsxq-cli`), and X sync instructions |
| [Notifications Guide (Chinese)](./docs/notifications.md) | Feishu and DingTalk group bot setup for scheduled reviews, inspections, and monitor alerts |
| [Skill Installation (Chinese)](./docs/skill-installation.md) | Adding and enabling custom local research Skills |
| [Developer Guide (Chinese)](./docs/development.md) | Running from source, testing, and desktop packaging (see [Architecture](./backend/docs/architecture.md)) |

<details>
<summary><strong>Tech Stack &amp; System Architecture</strong></summary>

- **Desktop host**: Electron (bundles the Go backend, Hermes / Codex runtimes, `zsxq-cli`, and browser bridges for Xueqiu, TaoGuba, and X, with single-instance lock, IPC hardening, and credential isolation)
- **Backend**: Go + SQLite (multi-source market adapters with fallback, deterministic financial/valuation engines, versioned evidence snapshots, checkpoint resume, and scheduled jobs)
- **Frontend**: React + TypeScript

<p align="center">
  <a href="./docs/assets/easy-stock-ai-architecture.svg">
    <img src="./docs/assets/easy-stock-ai-architecture.svg" width="960" alt="easy-stock system architecture" />
  </a>
</p>

</details>

---

## Community & Contributing

- **QQ Group (Chinese)**: [Join 422158208](https://qm.qq.com/q/lizlauc32U)
- **Issues & Discussions**: File a bug or request via [GitHub Issues](https://github.com/jundizhou/easy-stock/issues/new/choose) or join [GitHub Discussions](https://github.com/jundizhou/easy-stock/discussions)
- **Contributing**: Read [CONTRIBUTING.md](./CONTRIBUTING.md) and [ROADMAP.md](./ROADMAP.md); report security vulnerabilities privately following [SECURITY.md](./SECURITY.md)

---

## License & Disclaimer

- **License**: Original code and documentation of easy-stock are licensed under the [PolyForm Noncommercial License 1.0.0](./LICENSE) (**source-available software, not OSI open source**). Personal learning, research, and other non-commercial uses are permitted with attribution; **any direct or indirect commercial use** (including enterprise deployment, paid services, SaaS, or resale) requires separate written permission from the author.
- **Disclaimer**: This project is for learning, research, and information organization only. It does not place orders and is not investment advice or a promise of returns. Market data, third-party articles, and AI outputs may be delayed, incomplete, or inaccurate — verify against original filings and make independent decisions at your own risk.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=jundizhou/easy-stock&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=jundizhou/easy-stock&type=Date" />
    <img alt="Star History" width="680" src="https://api.star-history.com/svg?repos=jundizhou/easy-stock&type=Date" />
  </picture>
</p>
