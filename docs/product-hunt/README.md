# Product Website & Launch Materials

定位：**AI stock research with deterministic math and inspectable evidence**。围绕市场结构、买方级估值与排雷、持仓体检及可核验依据展开。

## 已提供

| 文件 | 用途 |
| --- | --- |
| `index.html`、`site.css`、`site.js` | 英文产品官网首页，包含工作流、视频、样例、v2.0.3 下载与 FAQ |
| `sample-report.json` | 英文报告的唯一内容源；公司、数字与来源均为虚构 |
| `sample-report.html`、`sample-report.md` | 可展开来源的英文阅读样例及 Markdown 下载 |
| `../quick-start.en.md`、`quick-start.html` | 英文快速入门（已对齐 `v2.0.3`），保留实际中文界面标签 |
| `assets/easy-stock-demo.mp4` | 75 秒、1600×900、24 fps 截图导览视频，带烧录英文字幕，无音轨 |
| `assets/demo.en.vtt`、`assets/demo.en.srt`、`transcript.html` | 可选字幕与文字稿 |
| `assets/demo-poster.jpg` | 视频封面 |
| `assets/product-hunt-thumbnail.png`、`assets/product-hunt-{research,evidence,portfolio}.png` | 240×240 图标与三张 1270×760 展示图 |
| `launch-copy.md` | 对外英文发布标语、简介、Maker 首评草稿与宣传边界 |
| `release-baseline.json` | 公开版本核验记录及截图范围说明 |
| `../../.github/workflows/pages.yml` | GitHub Pages 自动构建与发布工作流 |

视频使用仓库已有产品截图与独立的虚构英文阅读样例；不是同一次真实研究的连续录屏。英文阅读页面不是已发布英文客户端。原始中文界面配图保留各自的真实／虚构来源说明，不将历史行情写成实时数据。

## 发布与上线状态

- **v2.0.3 基线升级（2026-12-28）**：同步核验至 **`v2.0.3`**（盘中分时四维共振与自动同业扫描、ETF 原始 K 线通达信主源与连接池隔离、启动默认展开与选 Tab 自动收缩的侧边栏交互与视觉重构）。
- **v2.0.2 基线升级（2026-12-28）**：同步核验至 **`v2.0.2`**（全站 11 页 UI/UX 与暗黑模式重构、AI 对话买方可视化仪表盘与本地事实锚定、对话卡死修复与单会话权限模式）。
- **v2.0.1 基线升级（2026-12-25）**：同步核验至 **`v2.0.1`**（修复桌面端 `file://` WebSocket 403、适配短线侠新版涨停池接口并优化驾驶舱长标题换行）。
- **v2.0.0 基线升级（2026-12-24）**：已将 `release-baseline.json`、`index.html`、`docs/quick-start.en.md`、`launch-copy.md` 同步核验至公开版本 **`v2.0.0`**（覆盖 A 股、港股与 ETF、买方估值/SOTP/单季拐点/排雷清单与 `SHA256SUMS.txt` 校验链接），并新增 [`.github/workflows/pages.yml`](../../.github/workflows/pages.yml) 以支持 GitHub Pages 一键发布。
- **独立产品官网已迁移上线**：主官网现由独立仓库 [`jundizhou/easy-stock-website`](https://github.com/jundizhou/easy-stock-website) 托管于 Cloudflare Pages，公网地址为 **[`https://easy-stock.org`](https://easy-stock.org)**（GitHub 仓库 `Homepage` 已指向该域名）。本目录保留 Product Hunt 英文发布素材与历史静态归档；如需同步更新 GitHub Pages 归档，可运行 `.github/workflows/pages.yml`。
- **历史记录（Product Hunt 首次提交）**：2026-11-18 已通过 Product Hunt 账号 `@jundizhou` 提交（当时基线为 `v1.7.5`，排期 2026-11-19 16:01 北京时间，主链接指向 GitHub 项目页，未附 YouTube/Loom 链接）。提交记录保存在被 Git 忽略的 `.runtime/product-hunt-launch/`。

## 预览与构建

安装仓库依赖后，在仓库根目录执行：

```sh
node scripts/build-product-hunt-site.mjs
python3 -m http.server 20121 --bind 127.0.0.1 --directory .runtime/product-hunt-site
```

打开 `http://127.0.0.1:20121`。构建输出 `.runtime/product-hunt-site` 是可独立部署的静态目录（内置 `.nojekyll`），不依赖后端、模型密钥、个人数据或字体 CDN，可直接托管于 GitHub Pages 或任意静态托管服务。

也可以从仓库根目录启动静态服务器，访问 `/docs/product-hunt/`；此时产品截图通过 `../assets/` 引用，不能只拷贝 HTML 文件部署。

快速入门的内容源为 `docs/quick-start.en.md`；报告源为 `sample-report.json`；字幕与文字稿源为 `demo-scenes.json`。修改后运行网站构建，重新生成对应 HTML、Markdown 报告和字幕。网站构建不编码视频。

## 重新生成视频

视频生成工具只放在被 Git 忽略的 `.runtime` 中，不修改项目依赖。需要本机已安装 Google Chrome。

```sh
npm install --prefix .runtime/product-hunt-tools --no-audit --no-fund playwright
python3 -m venv .runtime/product-hunt-tools/venv
.runtime/product-hunt-tools/venv/bin/pip install imageio-ffmpeg
node scripts/build-product-hunt-site.mjs
node scripts/build-product-hunt-demo.mjs
```

也可通过 `EASY_STOCK_FFMPEG` 指定已有 ffmpeg 可执行文件。生成脚本使用独立无头 Chrome，不读取用户浏览器配置、应用登录态或真实持仓。

## 版本一致性

当前核验基线为 GitHub 公开稳定版 **`v2.0.3`**（核验日期 `2026-12-28`）。网站下载入口固定指向 `v2.0.3` 三个桌面安装包及 `SHA256SUMS.txt`，并另外提供“最新发行版”链接。

后续大版本升级时，同步修改 `release-baseline.json`、`index.html`、`docs/quick-start.en.md` 与 `launch-copy.md` 中的版本与安装包体积说明，再运行 `node scripts/build-product-hunt-site.mjs` 重新生成静态产物。主文案不依赖易过期的 Star 数量或下载量。
