package portfolioinspection

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"easy-stock/backend/internal/agent"
	"easy-stock/backend/internal/review"
)

func TestExpectationStoreFindsMatchingCachedJob(t *testing.T) {
	store, err := OpenStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	job := ExpectationJob{
		ID: "expectation-1", Status: "succeeded", PromptVersion: ExpectationPromptVersion,
		PortfolioHash: "portfolio-hash", SummaryHash: "summary-hash",
		Request:   ExpectationRequest{SummaryDate: "2026-08-27", TraderProfile: ProfileBalanced},
		UpdatedAt: time.Now().UTC(), ReportAvailable: true,
	}
	if _, err := store.SaveExpectation(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	cached, err := store.FindExpectation(context.Background(), "2026-08-27", "portfolio-hash", "summary-hash", ExpectationPromptVersion)
	if err != nil {
		t.Fatal(err)
	}
	if cached.ID != job.ID || !cached.ReportAvailable {
		t.Fatalf("unexpected cached job: %+v", cached)
	}
	latest, err := store.LatestExpectation(context.Background(), "2026-08-27")
	if err != nil {
		t.Fatal(err)
	}
	if latest.ID != job.ID {
		t.Fatalf("latest id=%q", latest.ID)
	}
}

func TestExpectationStoreMarksRunningJobsInterrupted(t *testing.T) {
	store, err := OpenStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	job := ExpectationJob{ID: "running-1", Status: "running", Stage: "analyzing_stocks", PromptVersion: ExpectationPromptVersion, Request: ExpectationRequest{SummaryDate: "2026-08-27"}, UpdatedAt: time.Now().UTC()}
	if _, err := store.SaveExpectation(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkExpectationsInterrupted(context.Background()); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.GetExpectation(context.Background(), job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Status != "interrupted" || loaded.Stage != "interrupted" {
		t.Fatalf("job not interrupted: %+v", loaded)
	}
}

func TestBuildExpectationPromptPinsEvidenceRules(t *testing.T) {
	rules, _ := RulesFor(ProfileBalanced)
	prompt, err := buildExpectationPrompt(
		review.DailySummary{TradeDate: "2026-08-27", MarketRegime: "震荡分化", TomorrowOutlook: "观察主线承接"},
		Request{TraderProfile: ProfileBalanced, Holdings: []Holding{{Symbol: "600519.SH", Weight: 50}}},
		[]HoldingResult{{Holding: Holding{Symbol: "600519.SH", Weight: 50}, Status: "failed", Error: "missing"}},
		Metrics{TotalPositionPercent: 50, CashPercent: 50, HealthScore: 70, StyleMatchScore: 90}, rules,
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{ExpectationPromptVersion, "作者观点只能作为情景证据", "strong、base、weak三个情景必须齐全", `"market_regime":"震荡分化"`} {
		if !strings.Contains(prompt, expected) {
			t.Fatalf("prompt missing %q", expected)
		}
	}
}

func TestNormalizeExpectationConclusionRejectsMissingHolding(t *testing.T) {
	report := ExpectationConclusion{Headline: "明日按条件验证持仓", PortfolioBias: "中性", Confidence: .8}
	err := normalizeExpectationConclusion(&report, Request{Holdings: []Holding{{Symbol: "600519.SH", Weight: 50}}})
	if err == nil || !strings.Contains(err.Error(), "未覆盖全部持仓") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLocalExpectationReportKeepsThreeScenariosAndEveryHolding(t *testing.T) {
	request := Request{TraderProfile: ProfileBalanced, Holdings: []Holding{
		{Symbol: "600519.SH", Weight: 40},
		{Symbol: "000001.SZ", Weight: 20},
	}}
	report := localExpectationReport(
		review.DailySummary{TradeDate: "2026-08-27", MarketRegime: "震荡分化"},
		request,
		[]HoldingResult{
			{Holding: request.Holdings[0], Status: "failed"},
			{Holding: request.Holdings[1], Status: "failed"},
		},
		Metrics{TotalPositionPercent: 60, CashPercent: 40},
	)
	if len(report.Scenarios) != 3 {
		t.Fatalf("scenario count=%d", len(report.Scenarios))
	}
	if err := normalizeExpectationConclusion(&report, request); err != nil {
		t.Fatalf("fallback report should satisfy the complete report contract: %v", err)
	}
}

type expectationCaptureGateway struct {
	scoreGateway
	mu        sync.Mutex
	responses []string
	prompts   []string
	options   []agent.PromptOptions
}

func (g *expectationCaptureGateway) Prompt(ctx context.Context, prompt string) (agent.PromptResult, error) {
	return g.PromptWithOptions(ctx, prompt, agent.PromptOptions{})
}

func (g *expectationCaptureGateway) PromptWithOptions(_ context.Context, prompt string, options agent.PromptOptions) (agent.PromptResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	idx := len(g.prompts)
	g.prompts = append(g.prompts, prompt)
	g.options = append(g.options, options)
	if idx < len(g.responses) {
		return agent.PromptResult{Content: g.responses[idx]}, nil
	}
	return agent.PromptResult{Content: "{}"}, nil
}

func TestSynthesizeExpectationDisablesToolsConfiguresWatchdogAndRepairsOnce(t *testing.T) {
	req := Request{TraderProfile: ProfileBalanced, Holdings: []Holding{{Symbol: "600519.SH", Name: "贵州茅台", Weight: 50}}}
	valid := localExpectationReport(review.DailySummary{TradeDate: "2026-08-27"}, req, []HoldingResult{{Holding: req.Holdings[0], Status: "succeeded"}}, Metrics{TotalPositionPercent: 50, CashPercent: 50})
	validJSON, _ := json.Marshal(valid)
	gw := &expectationCaptureGateway{responses: []string{`{"headline":"缺少持仓"}`, string(validJSON)}}
	svc := &ExpectationService{gateway: gw}

	got, err := svc.synthesizeExpectation(context.Background(), "base-prompt", req, []HoldingResult{{Holding: req.Holdings[0], Status: "succeeded"}})
	if err != nil {
		t.Fatalf("expected error-guided repair to succeed, got err=%v", err)
	}
	if got.Source != "hermes-ai" {
		t.Fatalf("expected hermes-ai source, got %q", got.Source)
	}
	if len(gw.options) != 2 {
		t.Fatalf("expected 2 calls (initial + repair), got %d", len(gw.options))
	}
	for i, opt := range gw.options {
		if !opt.DisableTools || !opt.Sandbox || opt.FirstResponseTimeout <= 0 || opt.IdleTimeout <= 0 || opt.MaxAttempts != 1 {
			t.Fatalf("call %d missing hardened options: %+v", i, opt)
		}
	}
	if !strings.Contains(gw.prompts[1], "校验错误：") {
		t.Fatalf("repair prompt did not include validation error: %q", gw.prompts[1])
	}
}
