# Your first research task in easy-stock

This guide covers installing easy-stock, connecting a model, and running your first stock research task. It was checked against the public **v2.0.3** release on **December 28, 2026**. You can also read the web edition at [easy-stock.org/en/guide/](https://easy-stock.org/en/guide/) or watch the walkthrough on [easy-stock.org/en/](https://easy-stock.org/en/).

> **Language:** the desktop app currently uses a primarily Chinese interface. This English guide includes the Chinese labels you will see. The English sample report is a separate reading illustration; it is not a released English app interface.

## 1. Choose your installer

Download from [GitHub Releases](https://github.com/jundizhou/easy-stock/releases/latest). The installers bundle all required runtimes; you do not need to install Node.js, Go, Python, Hermes, Codex, or `zsxq-cli` separately.

| Your computer | Choose the file ending in |
| --- | --- |
| Mac with an Apple M-series chip | `macos-arm64.dmg` |
| Mac with an Intel processor | `macos-x64.dmg` |
| Windows 10/11, x64 | `windows-x64-setup.exe` |

The v2.0.3 installers are approximately 585–600 MB. Linux desktop and Windows ARM installers are not provided. ZIP, `blockmap`, and `latest*.yml` files are update support files, not the manual installers described here.

On macOS, open the DMG and drag easy-stock to Applications. On Windows, run the EXE installer. For upgrades, quit easy-stock first and retain the existing application data directory. macOS uses manual replacement installation; Windows also supports updates through the app's update check.

Compare your installer's SHA-256 hash with `SHA256SUMS.txt` from the **same release**. See the [download and checksum instructions](https://github.com/jundizhou/easy-stock/blob/main/docs/downloads.md).

## 2. Explore first or prepare a model API connection

You can explore Market Overview, Theme Radar, Limit-Up Ladder, and Stock **量化速览** (Quantitative preview) right after installation **without an API key**.

To run AI stock research, portfolio inspection/optimization, or automated review summaries, you need an API key and API credit from a supported provider. A subscription to a provider's chat website or app does **not** automatically provide API credit — providers bill API calls separately, including connection tests.

Supported providers include OpenAI, DeepSeek, Kimi (Moonshot), Qwen, MiniMax, Anthropic, and custom OpenAI-compatible endpoints. Availability depends on your account, region, selected model, and protocol. Start with a provider you can already access.

Create the key in your provider's official API dashboard and keep it private. Never paste it into a GitHub issue, screenshot, or public report.

## 3. Connect and test the model

On first launch, if no model is configured, easy-stock opens a configuration guide. You can return to it anytime through **系统设置** (System settings).

1. Open **系统设置 → 大模型和运行时配置** (System settings → Model and runtime configuration).
2. Keep **Hermes** selected for this first task. Choose **服务商** (Provider). Use the preset API address and protocol unless your provider's official documentation instructs otherwise. **Codex** is also bundled and available, and requires a Responses-compatible connection.
3. Paste your key into **模型 API Key** (Model API key). If needed, click **新增配置** (Add configuration) to create a separate model profile.
4. Click **获取模型** (Fetch models), then choose a model available to your account. If model discovery is unsupported, enter the exact model ID from your provider's API documentation.
5. Finish the guide with **保存并开始使用** (Save and start), or click **保存设置** (Save settings).
6. In settings, click **保存并测试连接** (Save and test connection). Look for **Agent 模型连接可用** (Agent model connection available).

Do not assume a successful model-list request means the research connection works; the connection test sends a real request through the selected runtime.

| Chinese label | English meaning |
| --- | --- |
| 系统设置 | System settings |
| 大模型和运行时配置 | Model and runtime configuration |
| 服务商 / 接口协议 | Provider / API protocol |
| 模型 API Key / 获取模型 | Model API key / Fetch models |
| 保存设置 / 保存并测试连接 | Save settings / Save and test connection |
| 个股分析 | Stock analysis |
| 观察 / 准备新开仓 / 已有持仓 | Observe / Consider a new position / Existing holding |
| 超短 / 波段 / 中期 | Very short term / Swing / Medium term |
| 量化速览 / AI 快速 / AI 标准 / AI 深度 | Quantitative preview / Quick / Standard / Deep AI research |
| 证据 | Evidence |

## 4. Research one stock or ETF

1. Open **个股分析** (Stock analysis) in the sidebar.
2. Search by a mainland China A-share 6-digit ticker (for example `600519`), a Hong Kong 5-digit ticker (for example `00700`), a supported ETF ticker, or a company name, and select the matching security. These tickers are search examples only, not recommendations.
3. Choose **观察** (Observe) for the research purpose and **波段** (Swing) for the horizon. You can explore other purposes and horizons later.
4. Choose **AI 标准** (Standard AI research) and start the task — or start with **量化速览** (Quantitative preview) to inspect deterministic financial and technical data without a model call. **AI 深度** (Deep AI research) adds up to two sandboxed web-search supplements strictly gated to the snapshot cutoff date.
5. Wait for the task to finish. AI research can take several minutes and multiple model calls depending on depth, model latency, and data availability.

You do **not** need to configure Xueqiu, TaoGuba, Knowledge Planet, or X syncing for your first stock-research task. Individual market-data sources may occasionally be unavailable or partial; always check their status and timestamps.

## 5. Read the conclusion and verify its basis

Start with the core judgment and main disagreement, then inspect the structured v2.0.0 sections:

- **Valuation archetype & SOTP view:** how the company is classified (such as high-R&D growth vs. mature profitable) and which deterministic multiples (`PS-TTM`, `EV/Sales`, `PE/PB`, net cash, peer medians) apply.
- **4-quarter single-quarter inflections:** deterministic quarterly revenue, profit, margin, and R&D-ratio decomposition.
- **Buy-side red-flag checklist:** inventory, cash-flow divergence, refinancing/dilution, and other risk checks paired with concrete verification metrics.
- **Supporting and opposing evidence:** what supports the thesis, what weakens it, and source references with publication and capture timestamps.
- **Confirmation and invalidation conditions:** what must happen next to confirm the thesis, and what would invalidate it.
- **Limitations:** what evidence is missing, delayed, or uncertain.

Open the report's **证据** (Evidence) view or source links to verify consequential claims directly against original filings and announcements. A completed task does not guarantee every inference is right.

For a no-install reading example, open the [fictional English sample report](product-hunt/sample-report.md).

## Optional: sync author articles & notifications

- **Xueqiu, TaoGuba, and X**: Open **系统设置 → 大V复盘自动化** (System settings → Author review automation), add a platform configuration, and choose **打开登录窗口** (Open login window). Complete login and verification yourself, then click **我已完成登录** (I have finished logging in). Add author profile URLs (or `@handles` for X) under **大V复盘日记 → 原文资料 → 自动订阅与每日同步** and click **立即同步** (Sync now). No manual cookie copying is required.
- **Knowledge Planet (`zsxq-cli`)**: Bundled natively in the desktop app. Scan the QR code under Knowledge Planet settings; access to a specific community requires the community owner to enable Skill permission.
- **WeChat & X single links**: Paste a public WeChat article URL or X `/status/` link directly in the Review Diary import bar.
- **Feishu & DingTalk bots**: Configure webhooks under **系统设置 → 钉钉与飞书机器人** to receive scheduled review digests, portfolio inspections, and monitoring alerts.

See the [Chinese user guide](https://github.com/jundizhou/easy-stock/blob/main/docs/user-guide.md) and [notifications guide](https://github.com/jundizhou/easy-stock/blob/main/docs/notifications.md) for full details.

## Troubleshooting

| What you see | What to check |
| --- | --- |
| 401 or 403 | Check the API key, API credit balance, account permissions, and provider region access. |
| Model not found | Fetch the model list again, or confirm the exact model ID in your provider's API documentation. |
| Connection test fails | Confirm that Base URL, protocol, model, and runtime are compatible. Codex requires Responses support. |
| Research is slow | Check task progress, provider latency, and data-source status. Standard and Deep research can take several minutes. |
| Some data is missing | Read the source-status and freshness notes. Missing data should not be treated as a confirmed fact. |
| An installer is blocked | Confirm it came from the official GitHub release and verify its `SHA256SUMS.txt` checksum. Follow your OS security guidance and report unresolved issues. |
| You need help | Open **系统设置 → 运行日志 → 打开日志目录** (System settings → Runtime logs → Open log directory), then file a [GitHub issue](https://github.com/jundizhou/easy-stock/issues/new/choose) with your OS, app version, steps, and a redacted error excerpt. |

Check logs and screenshots for secrets and personal information before sharing them.

## License and research limits

easy-stock is source-available under [PolyForm Noncommercial 1.0.0](https://github.com/jundizhou/easy-stock/blob/main/LICENSE). It is not OSI open source; commercial use requires separate written permission from the copyright holder.

The app supports research and information organization and never places trades. It does not guarantee returns or replace your judgment. AI output and third-party data can be delayed, incomplete, or incorrect.
