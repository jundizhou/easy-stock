# easy-stock Android 架构与构建指南

本文档描述开源版 `easy-stock` Android 客户端的落地实现与构建流程。

## 总体架构

- **内嵌 Go 核心 (`backend/mobile/`)**：编译为 `arm64-v8a` `easystock.aar`（通过 `gomobile bind` + NDK r27 16KB 页对齐），进程内直接托管全部行情多源回退、8+ SQLite WAL 数据库、量化基线、持仓计算与通知回调。
- **纯 Go Agent 运行时 (`backend/internal/agent/eino*.go`)**：基于 **CloudWeGo Eino ADK (`v0.9.24`)** + 官方 **`adk/middlewares/skill`**（`SKILL.md` 渐进加载）+ 官方 **`modelcontextprotocol/go-sdk` (`v1.9.1`)**（远程 Streamable HTTP / SSE MCP），原生直连 Responses API / Chat Completions / Anthropic Messages，保留全部 9 家模型思考档位规则，彻底消除移动端对 Python/Hermes 与 Codex 二进制的依赖。
- **Kotlin 混合架构 (`android/`)**：
  - `:core-backend`：管理内嵌 Go 引擎生命周期、双模式切换（本地独立模式 / 桌面伴侣模式）、Keystore 加密配置与类型化 HTTP 客户端。
  - `:core-bridges`：单端口 Ktor CIO 本地桥接服务，用 **Chromium Cronet** 转发东财 `push2` 报价与资金流、离屏 `WebView` 获取 `nid18` 会话 Cookie、桌面 UA `WebView` 采集雪球/淘股吧/X，并通过 `AStockJsBridge` 注入与桌面端同构的 `window.aStock`。
  - `:core-scheduler`：`MarketMonitorForegroundService` 负责交易时段盯盘保活与高优先级本地预警通知，`ScheduledResearchWorker`（`WorkManager`）负责盘后定时同步与省电调度。
  - `:app`：Jetpack Compose Material 3 **5-Tab 导航壳**（今日总控台 / 看盘盯盘 / 研究个股持仓 / 复盘大V / AI助手），高频看盘与 K 线用原生 Compose，复杂长文研报、持仓调仓、大V共识、AI 对话 `research-viz` 看板和游资心法通过 AndroidX `WebViewAssetLoader`（`https://appassets.androidplatform.net/assets/web/mobile.html`）无缝复用前端组件；同时提供系统分享面板 `ACTION_SEND` 一键导入公众号/帖子。

## 本地构建步骤

### 前置依赖

1. **JDK 17+**（AGP 8.7 要求）
2. **Go 1.24+** 与 `gomobile`：
   ```bash
   go install golang.org/x/mobile/cmd/gomobile@latest
   go install golang.org/x/mobile/cmd/gobind@latest
   ```
3. **Android SDK (API 35) + NDK r27+**，设置 `ANDROID_HOME` 与 `ANDROID_NDK_HOME`，然后执行 `gomobile init`。
4. **Node.js 20+**（用于构建 `frontend/dist/mobile.html`）。

### 一键构建 Go AAR + 移动端 Web 资源

```bash
bash scripts/build-android-backend.sh
```

构建完成后会生成：
- `android/app/libs/easystock.aar`
- `android/app/src/main/assets/web/mobile.html` 及其静态资源

### 构建与安装 APK

用 Android Studio 打开 `android/` 目录直接运行到真机，或在命令行执行：

```bash
cd android
gradle assembleDebug
```

CI 自动化构建配置见 `.github/workflows/android-build.yml`。

## 平台能力边界

- **本地免 Key 直接可用**：行情总览、盘中共振、监控中心与手机原生预警、短线连板、趋势题材、个股量化速览、游资心法原文库。
- **本地配 API Key 可用（Eino 纯 Go 运行时）**：个股四档买方研究、持仓四维体检与调仓对比、AI 总控台、大V复盘与每日共识、AI 对话 + `research-viz` 看板、`SKILL.md` 知识/工作流技能、远程 Streamable HTTP / SSE MCP。
- **仅桌面端 / 伴侣模式可用**：依赖本机子进程的 `stdio` MCP、脚本型 Skill（`scripts/*.py`）、Hermes/Codex 原生沙箱与知识星球 `zsxq-cli`（移动端可通过「设置 -> 桌面伴侣模式」远程连接电脑端使用）。
