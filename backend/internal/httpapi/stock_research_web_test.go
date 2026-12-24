package httpapi

import (
	"context"
	"strings"
	"testing"
	"time"

	"easy-stock/backend/internal/agent"
	"easy-stock/backend/internal/foundation"
	"easy-stock/backend/internal/stockanalysis"
)

type fakeWebSupplementPrompter struct {
	agent.Gateway
	content string
	err     error
	opts    agent.PromptOptions
	prompt  string
}

func (f *fakeWebSupplementPrompter) Prompt(ctx context.Context, prompt string) (agent.PromptResult, error) {
	return f.PromptWithOptions(ctx, prompt, agent.PromptOptions{})
}

func (f *fakeWebSupplementPrompter) PromptWithOptions(_ context.Context, prompt string, options agent.PromptOptions) (agent.PromptResult, error) {
	f.prompt = prompt
	f.opts = options
	return agent.PromptResult{Content: f.content}, f.err
}

func TestParseStockWebSupplementRejectsFutureAndUnsafeLinks(t *testing.T) {
	cutoff := time.Date(2026, 12, 24, 15, 0, 0, 0, foundation.AStockLocation)
	raw := "```json\n" + `[
		{"title":"翱捷科技11月机构调研纪要","url":"https://finance.example.com/asr-1","date":"2026-11-18","publisher":"证券时报","excerpt":"管理层表示2027年4G智能SoC有望冲击千万颗出货量，AI ASIC订单交付推进。"},
		{"title":"未来日期泄密报道","url":"https://finance.example.com/future","date":"2026-12-25","publisher":"测试网","excerpt":"未来消息不得混入历史快照。"},
		{"title":"非法脚本链接","url":"javascript:alert(1)","date":"2026-12-01","publisher":"测试网","excerpt":"非法协议应过滤。"}
	]` + "\n```"

	sources, err := parseStockWebSupplementSources(raw, cutoff, cutoff)
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 1 {
		t.Fatalf("expected exactly 1 safe in-window source, got %d: %+v", len(sources), sources)
	}
	src := sources[0]
	if src.Kind != "news" || src.ContentStatus != "excerpt" || src.Provider != "web_search:证券时报" {
		t.Fatalf("unexpected web source metadata: %+v", src)
	}
	if !strings.Contains(src.Content, "联网检索摘要") || !strings.Contains(src.Content, "千万颗") {
		t.Fatalf("unexpected web source content: %q", src.Content)
	}
}

func TestSupplementStockResearchWebUsesSandboxedWebToolset(t *testing.T) {
	cutoff := time.Date(2026, 12, 24, 15, 0, 0, 0, foundation.AStockLocation)
	prompter := &fakeWebSupplementPrompter{
		content: `[{"title":"翱捷创芯获长鑫增资","url":"https://news.example.com/asr-asic","date":"2026-12-05","publisher":"财联社","excerpt":"子公司翱捷创芯引入战略投资者增资，强化AI ASIC研发与交付能力。"}]`,
	}
	server := &Server{usageGateway: prompter}
	snapshot := stockanalysis.ResearchSnapshot{Symbol: "688220.SH", Name: "翱捷科技-U", CutoffAt: cutoff}
	question := stockanalysis.ResearchQuestion{Question: "核实翱捷创芯增资进展", Tool: "web", Query: "翱捷创芯 增资 长鑫"}

	sources, err := server.supplementStockResearch(context.Background(), snapshot, question)
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 1 {
		t.Fatalf("expected 1 web source, got %d", len(sources))
	}
	if !prompter.opts.Sandbox || !prompter.opts.AutoApprove || prompter.opts.DisableTools || len(prompter.opts.Toolsets) != 1 || prompter.opts.Toolsets[0] != "web" {
		t.Fatalf("unsafe prompt options for web supplement: %+v", prompter.opts)
	}
	if prompter.opts.FirstResponseTimeout <= 0 || prompter.opts.IdleTimeout <= 0 {
		t.Fatalf("expected bounded watchdogs on web supplement: %+v", prompter.opts)
	}
	if !strings.Contains(prompter.prompt, "2026-12-24") {
		t.Fatalf("expected cutoff date in web supplement prompt: %s", prompter.prompt)
	}
}
