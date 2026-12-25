# Product Hunt & Launch Copy (v2.0.1 Baseline)

## Name

easy-stock

## Tagline

AI stock research with deterministic math and inspectable evidence

## Short description

Local desktop AI research workbench for China A-shares, Hong Kong stocks, and ETFs. Computes F10 segment margins, 4-quarter inflections, archetype-routed valuation/SOTP, and buy-side red flags before AI cross-checking — plus multi-platform post-market reviews and portfolio audits. Windows and macOS. Chinese app UI; English sample and setup guide.

## Maker introduction

Hi everyone! I built easy-stock to make stock research easier to examine, challenge, and revisit.

When researching China A-shares, Hong Kong stocks, and ETFs, pasting scattered quotes and filings into a generic chatbot often yields missing metrics, static-PE shortcuts, or fabricated numbers. I wanted a local workbench that computes the hard financial math deterministically first, then asks the model to stress-test both sides of a thesis.

In **v2.0.1**, easy-stock combines market discovery (themes, limit-up ladders, sentiment), buy-side stock & ETF research (F10 product/region margins, 4-quarter single-quarter inflections, 5 valuation archetypes with SOTP, buy-side red-flag checklists, and cutoff-gated deep web search), portfolio inspection & paired rebalancing comparison, and automated multi-platform post-market reviews (Xueqiu, TaoGuba, Knowledge Planet via bundled `zsxq-cli`, WeChat links, and X) with optional Feishu/DingTalk alerts.

You can explore the fictional English sample report on the product site right away without installing anything or providing an API key. Inside the desktop app, Market Overview, Theme Radar, Limit-Up Ladder, and Stock Quantitative Preview also run with zero model calls.

A few practical details: the current desktop interface is primarily Chinese; it focuses on mainland China A-shares, Hong Kong stocks, and ETFs; AI features run through your own model API connection (Hermes or Codex runtimes, billed directly by your provider); and the app never places orders. The code is source-available under PolyForm Noncommercial 1.0.0, with separate written permission required for commercial use.

I'd love your feedback on how clearly the evidence and red-flag checks read, and what would make your first research workflow even smoother.

## Launch material boundaries

- Use “source-available,” not “open source.”
- Do not claim an English desktop interface, US-stock research support, automated trading, guaranteed returns, or verified predictive performance.
- Identify the video as a screenshot walkthrough. Existing screenshots represent different sessions; the English sample is a separate illustration.
- Link the public GitHub Pages URL only after Pages deployment is enabled and verified live.
- Download links and the quick start were verified against **v2.0.1** on **December 25, 2026**. Check the latest public release again before publication.
