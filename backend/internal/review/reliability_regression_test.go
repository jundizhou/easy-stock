package review

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"easy-stock/backend/internal/agent"
)

type stalledTomorrowPrompter struct{}

func (stalledTomorrowPrompter) Prompt(ctx context.Context, prompt string) (agent.PromptResult, error) {
	if strings.Contains(prompt, "任务阶段：跨作者明日计划归纳") {
		<-ctx.Done()
		return agent.PromptResult{}, ctx.Err()
	}
	return (&reviewCompactionPrompter{}).Prompt(ctx, prompt)
}

func TestSummarizeWindowTimeoutPersistsPartialSummaryAndRespectsCancel(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "timeout.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	w := effectiveReviewWindow(time.Now())
	if _, err = store.UpsertPost(context.Background(), newPost("taoguba", "https://example.invalid/1", "作者甲", "复盘", "当日市场处于分歧。", "", w.Start.Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	automation := NewAutomation(store, nil, nil, nil, stalledTomorrowPrompter{})

	// Single-side synthesis timeout must persist completed author & market synthesis as partial result.
	ctx, cancel := context.WithTimeout(checkpointContext(store, "test-model"), 300*time.Millisecond)
	defer cancel()
	summary, err := automation.summarizeWindow(ctx, w, nil)
	if err != nil {
		t.Fatalf("expected partial summary on synthesis deadline, got err=%v", err)
	}
	if !summary.Partial || !summary.TomorrowPlanDegraded || len(summary.AuthorViews) != 1 || len(summary.GenerationErrors) == 0 {
		t.Fatalf("unexpected partial summary: %+v", summary)
	}
	saved, readErr := store.GetDailySummary(context.Background(), w.TradeDate)
	if readErr != nil || !saved.Partial || saved.AuthorCount != 1 {
		t.Fatalf("expected partial summary persisted in store: saved=%+v err=%v", saved, readErr)
	}

	// Explicit cancellation must NOT overwrite or persist partial results.
	store2, err := OpenStore(filepath.Join(t.TempDir(), "canceled.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store2.Close()
	if _, err = store2.UpsertPost(context.Background(), newPost("taoguba", "https://example.invalid/2", "作者甲", "复盘", "当日市场处于分歧。", "", w.Start.Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	cancelCtx, explicitCancel := context.WithCancel(checkpointContext(store2, "test-model"))
	go func() {
		time.Sleep(50 * time.Millisecond)
		explicitCancel()
	}()
	automation2 := NewAutomation(store2, nil, nil, nil, stalledTomorrowPrompter{})
	if _, err = automation2.summarizeWindow(cancelCtx, w, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if _, err = store2.GetDailySummary(context.Background(), w.TradeDate); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("cancelled run should not persist summary: err=%v", err)
	}
}

func TestDisableToolsSynthesisDoesNotConsumeCompactionBudget(t *testing.T) {
	ctx := checkpointContext(nil, "")
	ctx.Value(reviewSummarySessionKey{}).(*reviewSummarySession).calls.Store(reviewMaxCompactCalls)
	p := &reviewCompactionPrompter{}
	if !dailySummaryPromptOptions.DisableTools || len(dailySummaryPromptOptions.Toolsets) != 0 {
		t.Fatalf("expected tool-less dailySummaryPromptOptions, got %+v", dailySummaryPromptOptions)
	}
	_, err := promptReviewSummary(ctx, p, "任务阶段：跨作者市场结构归纳", dailySummaryPromptOptions)
	if err != nil || len(p.prompts) != 1 {
		t.Fatalf("synthesis call rejected by compaction counter: err=%v calls=%d", err, len(p.prompts))
	}
}

func TestPartialRunDoesNotOverwriteSameDayCompleteSummary(t *testing.T) {
	store, err := OpenStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	w := effectiveReviewWindow(time.Now())

	scheduled := DailySummary{
		TradeDate:        w.TradeDate,
		PromptVersion:    dailySummaryPromptVersion,
		WindowStart:      w.Start,
		WindowEnd:        w.Start.Add(7 * time.Hour),
		GeneratedAt:      time.Now(),
		ExecutiveSummary: "scheduled complete",
	}
	if _, err = store.SaveDailySummary(ctx, scheduled); err != nil {
		t.Fatal(err)
	}
	automation := NewAutomation(store, nil, nil, nil)
	if current, err := automation.getSummaryForWindow(ctx, w); err != nil || current != nil {
		t.Fatalf("different cutoff window must not hit generation cache: current=%+v err=%v", current, err)
	}

	manualPartial := scheduled
	manualPartial.WindowEnd = w.End
	manualPartial.Partial = true
	manualPartial.GeneratedAt = scheduled.GeneratedAt.Add(time.Minute)
	manualPartial.ExecutiveSummary = "manual partial"
	returned, err := store.SaveDailySummary(ctx, manualPartial)
	if err != nil || !returned.Partial {
		t.Fatalf("SaveDailySummary partial attempt: returned=%+v err=%v", returned, err)
	}

	canonical, err := store.GetDailySummary(ctx, w.TradeDate)
	if err != nil || canonical.Partial || canonical.ExecutiveSummary != "scheduled complete" {
		t.Fatalf("complete summary was overwritten by partial run: %+v err=%v", canonical, err)
	}
	attempt, err := automation.getSummaryForWindow(ctx, w)
	if err != nil || attempt == nil || !attempt.Partial || attempt.ExecutiveSummary != "manual partial" {
		t.Fatalf("expected separate attempt retrievable for manual window: attempt=%+v err=%v", attempt, err)
	}
}

func TestRegeneratedSummaryInvalidatesStaleValidation(t *testing.T) {
	ctx := context.Background()
	const date = "2026-10-23"
	automation, store := newValidationTestAutomation(t, date)
	snap := DailyValidationSnapshot{TradeDate: "2026-10-26", CapturedAt: time.Date(2026, 10, 26, 16, 0, 0, 0, shanghaiLocation())}
	initialSummary, err := store.SaveDailySummary(ctx, DailySummary{TradeDate: date, MarketRegime: "修复", GeneratedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	previous := BuildDailyValidation(initialSummary, snap)
	previous.AIMessage = "old analysis"
	if _, err := store.SaveDailyValidation(ctx, previous); err != nil {
		t.Fatal(err)
	}
	if got, err := automation.GetDailyValidation(ctx, date); err != nil || got.AIMessage != "old analysis" {
		t.Fatalf("expected valid validation before summary change: got=%+v err=%v", got, err)
	}
	if _, err := store.SaveDailySummary(ctx, DailySummary{TradeDate: date, MarketRegime: "退潮", GeneratedAt: time.Now().Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if _, err := automation.GetDailyValidation(ctx, date); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected stale validation invalidated after summary update, got err=%v", err)
	}
}

func TestTomorrowOutlookPreservesConclusionAndPrimaryScenario(t *testing.T) {
	const conclusion = "主情景偏强，核心股放量后再看扩散"
	model, err := parseDailyTomorrowPlanModel(validTomorrowPlanJSONWithUS(conclusion))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(model.TomorrowOutlook, conclusion) || model.PrimaryScenario != "strong" {
		t.Fatalf("conclusion or primary scenario lost: outlook=%q primary=%q", model.TomorrowOutlook, model.PrimaryScenario)
	}
	actual, _ := expectedScenario(DailySummary{TomorrowOutlook: model.TomorrowOutlook})
	if actual != "strong" {
		t.Fatalf("expected strong scenario from preserved outlook, got %q (%q)", actual, model.TomorrowOutlook)
	}
	unexpressed, _ := expectedScenario(DailySummary{TomorrowOutlook: "等待竞价信号确认，不做方向预判"})
	if unexpressed != "" {
		t.Fatalf("expected unexpressed primary scenario to be unverified, got %q", unexpressed)
	}
}

func TestDeleteAuthorPreservesUnrelatedDateSummaries(t *testing.T) {
	ctx := context.Background()
	_, store := newValidationTestAutomation(t, "2026-10-22")
	article, err := store.UpsertPost(ctx, newPost("taoguba", "https://example.invalid/other", "次日新作者", "复盘", "当日观点", "", time.Date(2026, 10, 23, 18, 0, 0, 0, shanghaiLocation())))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.DeleteAuthor(ctx, article.Source, article.AuthorID); err != nil {
		t.Fatal(err)
	}
	if _, err = store.GetDailySummary(ctx, "2026-10-22"); err != nil {
		t.Fatalf("deleting Oct 23 author removed unrelated Oct 22 summary: %v", err)
	}
}

type blockingValidationPrompter struct{}

func (blockingValidationPrompter) Prompt(ctx context.Context, _ string) (agent.PromptResult, error) {
	<-ctx.Done()
	return agent.PromptResult{}, ctx.Err()
}

func TestValidationAITimeoutPersistsRuleResultAndCompletesJob(t *testing.T) {
	const date = "2026-10-23"
	automation, store := newValidationTestAutomation(t, date)
	summary, err := store.SaveDailySummary(context.Background(), DailySummary{TradeDate: date, MarketRegime: "修复", GeneratedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	automation.prompter = blockingValidationPrompter{}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	run := &dailyValidationRun{ctx: ctx, cancel: cancel}
	automation.dailyValidationRunning[date] = run
	job := DailyValidationJob{SummaryDate: date, Status: "running", StartedAt: time.Now(), UpdatedAt: time.Now()}
	automation.runDailyValidation(summary, func(context.Context, DailySummary) (DailyValidationSnapshot, error) {
		return DailyValidationSnapshot{TradeDate: "2026-10-26", CapturedAt: time.Date(2026, 10, 26, 16, 0, 0, 0, shanghaiLocation())}, nil
	}, run, job)

	savedValidation, err := automation.GetDailyValidation(context.Background(), date)
	if err != nil || savedValidation.AIStatus != "rules" {
		t.Fatalf("expected rule validation saved on AI deadline: validation=%+v err=%v", savedValidation, err)
	}
	savedJob, err := store.GetDailyValidationJob(context.Background(), date)
	if err != nil || savedJob.Status != "succeeded" {
		t.Fatalf("expected validation job completed: job=%+v err=%v", savedJob, err)
	}
}
