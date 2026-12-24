package review

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"easy-stock/backend/internal/agent"
	"easy-stock/backend/internal/foundation"
	"easy-stock/backend/internal/runtimelog"
)

const (
	dailySummaryPromptVersion   = "daily-viewpoint-consensus-v11"
	maxDailySummaryAuthors      = 30
	maxDailySummaryPosts        = 1000
	maxAuthorSummaryConcurrency = 3
)

var dailySummaryPromptOptions = agent.PromptOptions{
	Sandbox:      true,
	AutoApprove:  true,
	DisableTools: true,
}

type reviewFreshnessWindow struct {
	TradeDate string
	Start     time.Time
	End       time.Time
	Rule      string
}

type dailySummaryArticle struct {
	Index       int    `json:"index"`
	PostID      string `json:"post_id,omitempty"`
	URL         string `json:"url,omitempty"`
	Source      string `json:"source"`
	Author      string `json:"author"`
	Title       string `json:"title"`
	PublishedAt string `json:"published_at"`
	Content     string `json:"content"`
}

type dailySummaryAuthorGroup struct {
	Key      string
	Author   string
	Source   string
	Posts    []Post
	LatestAt time.Time
}

type authorStockViewModel struct {
	Name         string   `json:"name"`
	Symbol       string   `json:"symbol"`
	Logic        string   `json:"logic"`
	Evidence     []string `json:"evidence"`
	Trigger      string   `json:"trigger"`
	Invalidation string   `json:"invalidation"`
	Risk         string   `json:"risk"`
}

type authorViewpointModel struct {
	CoreView             string                 `json:"core_view"`
	MarketInterpretation string                 `json:"market_interpretation"`
	ViewEvolution        []string               `json:"view_evolution"`
	Themes               []string               `json:"themes"`
	TodaySurprises       []authorStockViewModel `json:"today_surprises"`
	TomorrowFocus        []authorStockViewModel `json:"tomorrow_focus"`
	TomorrowOutlook      string                 `json:"tomorrow_outlook"`
	Catalysts            []string               `json:"catalysts"`
	Risks                []string               `json:"risks"`
	Confidence           string                 `json:"confidence"`
	Evidence             []string               `json:"evidence"`
}

type authorSummaryResult struct {
	Group          dailySummaryAuthorGroup
	View           DailyAuthorView
	Articles       []dailySummaryArticle
	Sources        []DailySummarySource
	FallbackReason string
	Err            error
}

type invalidDailySummaryJSONError struct {
	message string
}

func (e *invalidDailySummaryJSONError) Error() string {
	return e.message
}

type dailySummaryModel struct {
	ExecutiveSummary      string               `json:"executive_summary"`
	MarketRegime          string               `json:"market_regime"`
	MarketAnalysis        string               `json:"market_analysis"`
	MarketFramework       DailyMarketFramework `json:"market_framework"`
	USMarketSummary       string               `json:"us_market_summary"`
	Consensus             []DailyConsensus     `json:"consensus"`
	Disagreements         []DailyDisagreement  `json:"disagreements"`
	Scenarios             []DailyScenario      `json:"scenarios"`
	Directions            []DailyDirectionView `json:"directions"`
	TodaySurprises        []DailyStockView     `json:"today_surprises"`
	TomorrowFocus         []DailyStockView     `json:"tomorrow_focus"`
	TomorrowOutlook       string               `json:"tomorrow_outlook"`
	PrimaryScenario       string               `json:"primary_scenario,omitempty"`
	TomorrowPlaybook      DailyPlaybook        `json:"tomorrow_playbook"`
	Catalysts             []string             `json:"catalysts"`
	Risks                 []string             `json:"risks"`
	VerificationChecklist []string             `json:"verification_checklist"`
	Limitations           []string             `json:"limitations"`
}

type dailyMarketSynthesisModel struct {
	ExecutiveSummary string               `json:"executive_summary"`
	MarketRegime     string               `json:"market_regime"`
	MarketAnalysis   string               `json:"market_analysis"`
	MarketFramework  DailyMarketFramework `json:"market_framework"`
	USMarketSummary  string               `json:"us_market_summary"`
	Consensus        []DailyConsensus     `json:"consensus"`
	Disagreements    []DailyDisagreement  `json:"disagreements"`
	Directions       []DailyDirectionView `json:"directions"`
	Limitations      []string             `json:"limitations"`
}

type dailyTomorrowPlanModel struct {
	Scenarios             []DailyScenario          `json:"scenarios"`
	TodaySurprises        []DailyStockView         `json:"today_surprises"`
	TomorrowFocus         []DailyStockView         `json:"tomorrow_focus"`
	AShareBaseline        string                   `json:"a_share_baseline"`
	USMarketImpact        dailyUSMarketImpactModel `json:"us_market_impact"`
	PrimaryScenario       string                   `json:"primary_scenario,omitempty"`
	TomorrowOutlook       string                   `json:"tomorrow_outlook"`
	TomorrowPlaybook      DailyPlaybook            `json:"tomorrow_playbook"`
	Catalysts             []string                 `json:"catalysts"`
	Risks                 []string                 `json:"risks"`
	VerificationChecklist []string                 `json:"verification_checklist"`
	Limitations           []string                 `json:"limitations"`
}

type dailyUSMarketImpactModel struct {
	Bias                string   `json:"bias"`
	Transmission        string   `json:"transmission"`
	ScenarioAdjustment  string   `json:"scenario_adjustment"`
	OpeningVerification []string `json:"opening_verification"`
}

type dailyFinalPhaseResult[T any] struct {
	Model T
	Err   error
}

type dailySummaryProgress func(stage string, completedAuthors, totalAuthors, articleCount int, message string)

func (a *Automation) DefaultSummaryWindow() DailySummaryWindow {
	window := effectiveReviewWindow(time.Now())
	return DailySummaryWindow{
		TradeDate:     window.TradeDate,
		WindowStart:   window.Start,
		WindowEnd:     window.End,
		FreshnessRule: window.Rule,
	}
}

func (a *Automation) GetTodaySummary(ctx context.Context) (*DailySummary, error) {
	return a.getSummaryForWindow(ctx, effectiveReviewWindow(time.Now()))
}

func (a *Automation) GetSummaryForWindow(ctx context.Context, start, end time.Time) (*DailySummary, error) {
	window, err := selectedReviewWindow(start, end)
	if err != nil {
		return nil, err
	}
	return a.getSummaryForWindow(ctx, window)
}

func (a *Automation) getSummaryForWindow(ctx context.Context, window reviewFreshnessWindow) (*DailySummary, error) {
	if a.store == nil {
		return nil, errors.New("复盘日记存储不可用")
	}
	summary, err := a.store.GetDailySummary(ctx, window.TradeDate)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if err == nil && summary.PromptVersion == dailySummaryPromptVersion && summary.WindowStart.Equal(window.Start) && summary.WindowEnd.Equal(window.End) {
		return &summary, nil
	}
	if attempt, attemptErr := a.store.GetLatestDailySummaryAttemptForWindow(ctx, window.TradeDate, window.Start, window.End); attemptErr == nil {
		if attempt.PromptVersion == dailySummaryPromptVersion && (errors.Is(err, sql.ErrNoRows) || !summary.WindowStart.Equal(window.Start) || !summary.WindowEnd.Equal(window.End)) {
			return &attempt, nil
		}
	}
	return nil, nil
}

func (a *Automation) GetTodaySummaryJob(ctx context.Context) (DailySummaryJob, error) {
	return a.getSummaryJobForWindow(ctx, effectiveReviewWindow(time.Now()))
}

func (a *Automation) GetSummaryJobForWindow(ctx context.Context, start, end time.Time) (DailySummaryJob, error) {
	window, err := selectedReviewWindow(start, end)
	if err != nil {
		return DailySummaryJob{}, err
	}
	return a.getSummaryJobForWindow(ctx, window)
}

func (a *Automation) getSummaryJobForWindow(ctx context.Context, window reviewFreshnessWindow) (DailySummaryJob, error) {
	if a.store == nil {
		return DailySummaryJob{}, errors.New("复盘日记存储不可用")
	}
	job, err := a.store.GetDailySummaryJob(ctx, window.TradeDate)
	if errors.Is(err, sql.ErrNoRows) {
		if summary, summaryErr := a.getSummaryForWindow(ctx, window); summaryErr != nil {
			return DailySummaryJob{}, summaryErr
		} else if summary != nil {
			return cachedDailySummaryJob(*summary), nil
		}
		return idleDailySummaryJob(window), nil
	}
	if err != nil {
		return DailySummaryJob{}, err
	}
	if !job.WindowStart.IsZero() && (!job.WindowStart.Equal(window.Start) || !job.WindowEnd.Equal(window.End)) {
		if job.Status == "running" {
			window = reviewFreshnessWindow{TradeDate: job.TradeDate, Start: job.WindowStart, End: job.WindowEnd, Rule: job.FreshnessRule}
		} else {
			return idleDailySummaryJob(window), nil
		}
	}
	summary, err := a.getSummaryForWindow(ctx, window)
	if err != nil {
		return DailySummaryJob{}, err
	}
	if job.Status == "running" && !a.dailySummaryJobIsRunning() {
		if summary != nil && !summary.GeneratedAt.Before(job.StartedAt) {
			job = cachedDailySummaryJob(*summary)
		} else {
			job.Status = "failed"
			job.Stage = "interrupted"
			job.Error = "应用或后台服务曾重启，本次总结已中断，请重新开始"
			job.Message = job.Error
			job.CompletedAt = time.Now().UTC()
			job.UpdatedAt = job.CompletedAt
		}
		job, err = a.store.SaveDailySummaryJob(ctx, job)
		if err != nil {
			return DailySummaryJob{}, err
		}
	}
	job.SummaryAvailable = summary != nil
	if job.Status == "succeeded" && summary == nil {
		return idleDailySummaryJob(window), nil
	}
	return job, nil
}

func (a *Automation) StartTodaySummary(ctx context.Context, force bool) (DailySummaryJob, error) {
	return a.startTodaySummary(ctx, force, effectiveReviewWindow(time.Now()))
}

func (a *Automation) StartTodaySummaryWithWindow(ctx context.Context, force bool, start, end time.Time) (DailySummaryJob, error) {
	window, err := selectedReviewWindow(start, end)
	if err != nil {
		return DailySummaryJob{}, err
	}
	return a.startTodaySummary(ctx, force, window)
}

func (a *Automation) startTodaySummary(ctx context.Context, force bool, window reviewFreshnessWindow) (DailySummaryJob, error) {
	return a.startSummary(ctx, force, window, nil)
}

func (a *Automation) startSummary(ctx context.Context, force bool, window reviewFreshnessWindow, scheduled *DailySchedule) (DailySummaryJob, error) {
	if a.store == nil {
		return DailySummaryJob{}, errors.New("复盘日记存储不可用")
	}
	if a.prompter == nil {
		return DailySummaryJob{}, errors.New("Hermes AI 分析底座不可用，请先在设置中配置模型")
	}
	a.dailySummaryJobMu.Lock()
	defer a.dailySummaryJobMu.Unlock()

	if a.dailySummaryRunning {
		if scheduled != nil {
			return DailySummaryJob{}, errDailySummaryBusy
		}
		job, err := a.store.GetDailySummaryJob(ctx, window.TradeDate)
		if err == nil {
			return job, nil
		}
		return DailySummaryJob{TradeDate: window.TradeDate, WindowStart: window.Start, WindowEnd: window.End, FreshnessRule: window.Rule, Status: "running", Stage: "preparing", Message: "AI总结正在后台运行，可稍后回来查看"}, nil
	}
	if !force {
		summary, err := a.getSummaryForWindow(ctx, window)
		if err != nil {
			return DailySummaryJob{}, err
		}
		if summary != nil && !summary.Partial && a.summaryMatchesWindowInputs(ctx, window, *summary) {
			job := cachedDailySummaryJob(*summary)
			saved, saveErr := a.store.SaveDailySummaryJob(ctx, job)
			saved.SummaryAvailable = saveErr == nil
			return saved, saveErr
		}
	}

	now := time.Now().UTC()
	job := DailySummaryJob{
		TradeDate:     window.TradeDate,
		WindowStart:   window.Start,
		WindowEnd:     window.End,
		FreshnessRule: window.Rule,
		Status:        "running",
		Stage:         "preparing",
		Message:       "任务已提交，预计需要几分钟；可以先浏览其他页面，稍后回来查看结果",
		StartedAt:     now,
		UpdatedAt:     now,
	}
	var err error
	if scheduled != nil {
		job.ScheduledTargetDate = scheduled.LastTargetDate
		job.NotificationChannels = append([]string{}, scheduled.Channels...)
		job, err = a.store.saveScheduledSummary(ctx, job, *scheduled)
	} else {
		job, err = a.store.SaveDailySummaryJob(ctx, job)
	}
	if err != nil {
		return DailySummaryJob{}, err
	}
	a.dailySummaryRunning = true
	go a.runDailySummaryJob(job, window, force)
	return job, nil
}

func (a *Automation) summaryMatchesWindowInputs(ctx context.Context, window reviewFreshnessWindow, summary DailySummary) bool {
	if a == nil || a.store == nil {
		return true
	}
	posts, err := a.store.ListPostsBetween(ctx, window.Start, window.End, maxDailySummaryPosts)
	if err != nil || len(posts) == 0 {
		return true
	}
	groups := selectDailySummaryAuthorGroups(dailySummaryAuthorGroups(posts))
	if len(groups) != summary.AuthorCount {
		return false
	}
	expectedArticles := 0
	for _, g := range groups {
		articles, _ := authorSummaryInputs(g)
		expectedArticles += len(articles)
	}
	return expectedArticles == summary.ArticleCount
}

func cachedDailySummaryJob(summary DailySummary) DailySummaryJob {
	status := "succeeded"
	stage := "completed"
	message := "今日总结已完成，结果已缓存在本机"
	errorMessage := ""
	if summary.Partial {
		status = "partial"
		stage = "partial"
		message = "今日总结部分完成，已保留成功生成的内容"
		errorMessage = strings.Join(summary.GenerationErrors, "；")
	}
	return DailySummaryJob{
		TradeDate:        summary.TradeDate,
		WindowStart:      summary.WindowStart,
		WindowEnd:        summary.WindowEnd,
		FreshnessRule:    summary.FreshnessRule,
		Status:           status,
		Stage:            stage,
		CompletedAuthors: summary.AuthorCount,
		TotalAuthors:     summary.AuthorCount,
		ArticleCount:     summary.ArticleCount,
		Message:          message,
		Error:            errorMessage,
		StartedAt:        summary.GeneratedAt,
		UpdatedAt:        summary.GeneratedAt,
		CompletedAt:      summary.GeneratedAt,
		SummaryAvailable: true,
	}
}

func idleDailySummaryJob(window reviewFreshnessWindow) DailySummaryJob {
	return DailySummaryJob{TradeDate: window.TradeDate, WindowStart: window.Start, WindowEnd: window.End, FreshnessRule: window.Rule, Status: "idle", Stage: "idle", Message: "尚未生成当前时间窗口的大V观点总结"}
}

func (a *Automation) dailySummaryJobIsRunning() bool {
	a.dailySummaryJobMu.Lock()
	defer a.dailySummaryJobMu.Unlock()
	return a.dailySummaryRunning
}

func (a *Automation) runDailySummaryJob(job DailySummaryJob, window reviewFreshnessWindow, force bool) {
	defer func() {
		a.dailySummaryJobMu.Lock()
		a.dailySummaryRunning = false
		a.dailySummaryJobMu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(withSkipReviewCheckpoints(context.Background(), force), 20*time.Minute)
	defer cancel()

	var progressMu sync.Mutex
	update := func(stage string, completedAuthors, totalAuthors, articleCount int, message string) {
		progressMu.Lock()
		defer progressMu.Unlock()
		job.Status = "running"
		job.Stage = stage
		job.CompletedAuthors = completedAuthors
		job.TotalAuthors = totalAuthors
		job.ArticleCount = articleCount
		job.Message = message
		job.Error = ""
		job.UpdatedAt = time.Now().UTC()
		persistCtx, persistCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer persistCancel()
		_, _ = a.store.SaveDailySummaryJob(persistCtx, job)
	}

	summary, err := a.summarizeWindow(ctx, window, update)
	completedAt := time.Now().UTC()
	job.UpdatedAt = completedAt
	job.CompletedAt = completedAt
	if err != nil {
		job.Status = "failed"
		job.Stage = "failed"
		job.Error = err.Error()
		job.Message = "总结未完成，可稍后重新尝试"
	} else {
		job.Status = "succeeded"
		job.Stage = "completed"
		job.CompletedAuthors = job.TotalAuthors
		job.ArticleCount = summary.ArticleCount
		job.Message = "今日总结已完成，结果已缓存在本机"
		job.Error = ""
		job.SummaryAvailable = true
		if summary.Partial {
			job.Status = "partial"
			job.Stage = "partial"
			job.Message = "今日总结部分完成，已保留成功生成的内容；可查看结果或重新生成"
			job.Error = strings.Join(summary.GenerationErrors, "；")
		}
	}
	persistCtx, persistCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer persistCancel()
	_, saveErr := a.store.SaveDailySummaryJob(persistCtx, job)
	if saveErr == nil && job.ScheduledTargetDate != "" && a.dailySummaryCompleted != nil {
		var result *DailySummary
		if err == nil {
			result = &summary
		}
		a.dailySummaryCompleted(job, result)
	}
}

func (a *Automation) SummarizeToday(ctx context.Context) (DailySummary, error) {
	return a.summarizeToday(ctx, nil)
}

func (a *Automation) summarizeToday(ctx context.Context, progress dailySummaryProgress) (DailySummary, error) {
	return a.summarizeWindow(ctx, effectiveReviewWindow(time.Now()), progress)
}

func (a *Automation) SummarizeWindow(ctx context.Context, start, end time.Time) (DailySummary, error) {
	window, err := selectedReviewWindow(start, end)
	if err != nil {
		return DailySummary{}, err
	}
	return a.summarizeWindow(ctx, window, nil)
}

func (a *Automation) summarizeWindow(ctx context.Context, window reviewFreshnessWindow, progress dailySummaryProgress) (DailySummary, error) {
	ctx, release, bindErr := agent.BindTask(ctx, a.prompter)
	if bindErr != nil {
		return DailySummary{}, bindErr
	}
	defer release()
	ctx = withReviewSummarySession(ctx, a.store)
	if a.store == nil {
		return DailySummary{}, errors.New("复盘日记存储不可用")
	}
	if a.prompter == nil {
		return DailySummary{}, errors.New("Hermes AI 分析底座不可用，请先在设置中配置模型")
	}
	a.dailySummaryMu.Lock()
	defer a.dailySummaryMu.Unlock()

	now := time.Now()
	if progress != nil {
		progress("preparing", 0, 0, 0, "正在抓取美股隔夜快照并筛选有效文章")
	}
	dailyMarket := DailyUSMarket{
		CapturedAt: now.UTC(), Indexes: []DailyUSMarketIndex{}, LeadingSectors: []DailyUSMarketSector{},
		LaggingSectors: []DailyUSMarketSector{}, DataQuality: []string{},
	}
	if a.dailyMarketProvider != nil {
		captured, marketErr := a.dailyMarketProvider.Snapshot(ctx, now.UTC())
		if captured.CapturedAt.IsZero() {
			captured.CapturedAt = now.UTC()
		}
		if marketErr != nil {
			dailyMarket = captured
			dailyMarket.DataQuality = append(dailyMarket.DataQuality, "美股隔夜数据获取失败："+marketErr.Error())
		} else {
			dailyMarket = captured
		}
	} else {
		dailyMarket.DataQuality = append(dailyMarket.DataQuality, "美股隔夜数据服务未配置")
	}
	dailyMarket.DataQuality = cleanStringList(dailyMarket.DataQuality)
	posts, err := a.store.ListPostsBetween(ctx, window.Start, window.End, maxDailySummaryPosts)
	if err != nil {
		return DailySummary{}, err
	}
	if len(posts) == 0 {
		return DailySummary{}, errors.New("有效时段内还没有可总结的大V文章，请先同步或导入近期文章")
	}
	allGroups := dailySummaryAuthorGroups(posts)
	if len(allGroups) == 0 {
		return DailySummary{}, errors.New("有效时段内的文章正文不足，暂时无法生成观点总结")
	}
	selectedGroups := selectDailySummaryAuthorGroups(allGroups)
	if progress != nil {
		progress("authors", 0, len(selectedGroups), len(posts), fmt.Sprintf("正在逐位归纳作者观点，共%d位作者", len(selectedGroups)))
	}
	authorCtx, cancelAuthors := subStageTimeout(ctx, 0.72, 20*time.Millisecond, 3*time.Minute)
	results := a.summarizeDailyAuthors(authorCtx, selectedGroups, func(completed, total int) {
		if progress != nil {
			progress("authors", completed, total, len(posts), fmt.Sprintf("已完成%d/%d位作者，完成后将进行跨作者总归纳", completed, total))
		}
	})
	cancelAuthors()
	if errors.Is(ctx.Err(), context.Canceled) {
		return DailySummary{}, ctx.Err()
	}

	viewpoints := make([]DailyAuthorView, 0, len(results))
	authors := make([]string, 0, len(results))
	sources := []DailySummarySource{}
	articleCount := 0
	failedAuthors := []string{}
	fallbackAuthors := []string{}
	compactedAuthors := 0
	for _, result := range results {
		if result.Err != nil {
			failedAuthors = append(failedAuthors, result.Group.Author)
			continue
		}
		viewpoints = append(viewpoints, result.View)
		authors = append(authors, result.View.Author)
		sources = append(sources, result.Sources...)
		articleCount += len(result.Articles)
		if result.FallbackReason != "" {
			fallbackAuthors = append(fallbackAuthors, result.View.Author)
		}
		if original, _ := buildAuthorSummaryPrompt(result.Group.Author, result.Articles); len(original) > targetReviewPromptBytes {
			compactedAuthors++
		}
	}
	if len(viewpoints) == 0 {
		if len(results) > 0 && results[0].Err != nil {
			return DailySummary{}, fmt.Errorf("Hermes 作者观点归纳全部失败: %w", results[0].Err)
		}
		return DailySummary{}, errors.New("Hermes 作者观点归纳未生成有效内容")
	}
	if progress != nil {
		progress("finalizing", len(selectedGroups), len(selectedGroups), articleCount, "作者观点卡已完成，正在生成跨作者共识与明日预期")
	}

	phaseCtx, cancelPhases := subStageTimeout(ctx, 0.88, 15*time.Millisecond, 15*time.Second)
	marketPrompt, tomorrowPrompt, compactedViews, prepErr := a.prepareDailySummaryPhasePrompts(phaseCtx, window, viewpoints, dailyMarket)
	if errors.Is(ctx.Err(), context.Canceled) {
		cancelPhases()
		return DailySummary{}, ctx.Err()
	}
	var marketPhase dailyFinalPhaseResult[dailyMarketSynthesisModel]
	var tomorrowPhase dailyFinalPhaseResult[dailyTomorrowPlanModel]
	generationErrors := []string{}
	if prepErr != nil {
		cancelPhases()
		generationErrors = append(generationErrors, "跨作者汇总准备："+prepErr.Error())
		marketPhase = dailyFinalPhaseResult[dailyMarketSynthesisModel]{Err: prepErr}
		tomorrowPhase = dailyFinalPhaseResult[dailyTomorrowPlanModel]{Err: prepErr}
	} else {
		marketResult := make(chan dailyFinalPhaseResult[dailyMarketSynthesisModel], 1)
		tomorrowResult := make(chan dailyFinalPhaseResult[dailyTomorrowPlanModel], 1)
		go func() {
			model, promptErr := promptDailySummaryJSON(phaseCtx, a.prompter, marketPrompt, "市场结构归纳", parseDailyMarketSynthesisModel)
			marketResult <- dailyFinalPhaseResult[dailyMarketSynthesisModel]{Model: model, Err: promptErr}
		}()
		go func() {
			parseForCapturedMarket := func(content string) (dailyTomorrowPlanModel, error) {
				model, parseErr := parseDailyTomorrowPlanModel(content)
				if parseErr != nil {
					return dailyTomorrowPlanModel{}, parseErr
				}
				if !dailyUSMarketDataAvailable(dailyMarket) && model.USMarketImpact.Bias != "数据不可用" {
					return dailyTomorrowPlanModel{}, errors.New("美股快照无有效行情，但模型仍调整了A股预期")
				}
				return model, nil
			}
			model, promptErr := promptDailySummaryJSON(phaseCtx, a.prompter, tomorrowPrompt, "明日计划归纳", parseForCapturedMarket)
			tomorrowResult <- dailyFinalPhaseResult[dailyTomorrowPlanModel]{Model: model, Err: promptErr}
		}()
		marketPhase = <-marketResult
		tomorrowPhase = <-tomorrowResult
		cancelPhases()
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return DailySummary{}, ctx.Err()
	}
	model := mergeDailySummaryPhases(marketPhase.Model, tomorrowPhase.Model)
	if marketPhase.Err != nil {
		if prepErr == nil {
			generationErrors = append(generationErrors, "市场结构归纳："+marketPhase.Err.Error())
		}
		marketFallback := fallbackDailyMarketSynthesisModel(viewpoints)
		model = mergeDailySummaryPhases(marketFallback, tomorrowPhase.Model)
	}
	if tomorrowPhase.Err != nil {
		if prepErr == nil {
			generationErrors = append(generationErrors, "明日计划归纳："+tomorrowPhase.Err.Error())
		}
		tomorrowFallback := fallbackDailyTomorrowPlanModel(viewpoints, dailyMarket)
		if marketPhase.Err != nil {
			model = mergeDailySummaryPhases(fallbackDailyMarketSynthesisModel(viewpoints), tomorrowFallback)
		} else {
			model = mergeDailySummaryPhases(marketPhase.Model, tomorrowFallback)
		}
	}
	factualUSMarketSummary := summarizeDailyUSMarket(dailyMarket)
	model.USMarketSummary = factualUSMarketSummary
	normalizeDailySummaryModel(&model, viewpoints)
	if len(allGroups) > len(selectedGroups) {
		model.Limitations = append(model.Limitations, fmt.Sprintf("有效窗口内共有%d位作者，按最近更新时间选取最多%d位参与总结", len(allGroups), maxDailySummaryAuthors))
	}
	if len(failedAuthors) > 0 {
		model.Limitations = append(model.Limitations, fmt.Sprintf("%d位作者的单作者归纳失败并已跳过：%s", len(failedAuthors), strings.Join(failedAuthors, "、")))
		generationErrors = append(generationErrors, fmt.Sprintf("作者观点归纳未完成：%s；已完成作者的检查点可在重试时复用", strings.Join(failedAuthors, "、")))
	}
	if len(fallbackAuthors) > 0 {
		model.Limitations = append(model.Limitations, fmt.Sprintf("%d位作者的JSON归纳在自动纠错后仍无效，已保留原文摘要作为低置信度观点卡：%s", len(fallbackAuthors), strings.Join(fallbackAuthors, "、")))
	}
	if compactedAuthors > 0 {
		model.Limitations = append(model.Limitations, fmt.Sprintf("%d位作者的可用文章资料已按顺序完整分段提炼后归纳，摘要可能遗漏细节，原文及来源已保留", compactedAuthors))
	}
	if compactedViews {
		model.Limitations = append(model.Limitations, reviewViewCompactionNotice)
	}
	model.Limitations = cleanStringList(model.Limitations)

	summary := DailySummary{
		TradeDate:             window.TradeDate,
		GeneratedAt:           now.UTC(),
		PromptVersion:         dailySummaryPromptVersion,
		WindowStart:           window.Start.UTC(),
		WindowEnd:             window.End.UTC(),
		FreshnessRule:         window.Rule,
		ArticleCount:          articleCount,
		AuthorCount:           len(authors),
		Authors:               authors,
		Sources:               sources,
		AuthorViews:           viewpoints,
		ExecutiveSummary:      model.ExecutiveSummary,
		MarketRegime:          model.MarketRegime,
		MarketAnalysis:        model.MarketAnalysis,
		MarketFramework:       model.MarketFramework,
		USMarketSummary:       model.USMarketSummary,
		USMarket:              dailyMarket,
		Consensus:             model.Consensus,
		Disagreements:         model.Disagreements,
		Scenarios:             model.Scenarios,
		Directions:            model.Directions,
		TodaySurprises:        model.TodaySurprises,
		TomorrowFocus:         model.TomorrowFocus,
		TomorrowOutlook:       model.TomorrowOutlook,
		PrimaryScenario:       model.PrimaryScenario,
		TomorrowPlanDegraded:  tomorrowPhase.Err != nil,
		TomorrowPlaybook:      model.TomorrowPlaybook,
		Catalysts:             model.Catalysts,
		Risks:                 model.Risks,
		VerificationChecklist: model.VerificationChecklist,
		Limitations:           model.Limitations,
		Partial:               len(generationErrors) > 0,
		GenerationErrors:      generationErrors,
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return DailySummary{}, ctx.Err()
	}
	saveCtx, cancelSave := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancelSave()
	if deletedErr := a.ensureSummaryAuthorsNotDeleted(saveCtx, results); deletedErr != nil {
		return DailySummary{}, deletedErr
	}
	return a.store.SaveDailySummary(saveCtx, summary)
}

func subStageTimeout(ctx context.Context, ratio float64, minReserve, maxReserve time.Duration) (context.Context, context.CancelFunc) {
	deadline, ok := ctx.Deadline()
	if !ok {
		return ctx, func() {}
	}
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return ctx, func() {}
	}
	budget := time.Duration(float64(remaining) * ratio)
	reserve := remaining - budget
	if reserve < minReserve && remaining > minReserve*2 {
		budget = remaining - minReserve
	} else if maxReserve > 0 && reserve > maxReserve {
		budget = remaining - maxReserve
	}
	if budget <= 0 || budget >= remaining {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, budget)
}

func (a *Automation) ensureSummaryAuthorsNotDeleted(ctx context.Context, results []authorSummaryResult) error {
	if a == nil || a.store == nil {
		return nil
	}
	checked := map[string]bool{}
	for _, res := range results {
		if res.Err != nil {
			continue
		}
		for _, post := range res.Group.Posts {
			source := strings.TrimSpace(post.Source)
			authorID := strings.TrimSpace(post.AuthorID)
			if source == "" || authorID == "" {
				continue
			}
			key := source + "\x00" + authorID
			if checked[key] {
				continue
			}
			checked[key] = true
			if deleted, err := a.store.IsAuthorDeleted(ctx, source, authorID); err == nil && deleted {
				return fmt.Errorf("参与本次总结的作者「%s」已被删除，已中止写入旧总结", res.Group.Author)
			}
		}
	}
	return nil
}

func effectiveReviewWindow(now time.Time) reviewFreshnessWindow {
	location := shanghaiLocation()
	local := now.In(location)
	dayStart := dateOnly(local)
	marketClose := dayStart.Add(15 * time.Hour)

	// A summary is built from one completed overnight window: after the most
	// recent close and until the next trading day's opening bell. During a
	// session (or before its open), keep the latest completed window; after the
	// close, start the new window immediately.
	var sessionDate, nextDate time.Time
	switch {
	case isAStockTradingDay(dayStart) && !local.Before(marketClose):
		sessionDate = dayStart
		nextDate = nextTradingDay(dayStart)
	case isAStockTradingDay(dayStart):
		nextDate = dayStart
		sessionDate = previousTradingDay(dayStart)
	default:
		nextDate = nextTradingDay(dayStart)
		sessionDate = previousTradingDay(dayStart)
	}
	start := sessionDate.Add(15 * time.Hour)
	end := nextDate.Add(9*time.Hour + 30*time.Minute)
	tradeDate := sessionDate.Format("2006-01-02")
	rule := "最近交易日收盘后至下一交易日开盘前；周末和节假日自动延长"
	if isAStockTradingDay(dayStart) && !local.Before(marketClose) {
		rule = "今日收盘后至下一交易日开盘前；周末和节假日自动延长"
	}
	return reviewFreshnessWindow{TradeDate: tradeDate, Start: start, End: end, Rule: rule}
}

func customReviewWindow(start, end time.Time) (reviewFreshnessWindow, error) {
	if start.IsZero() || end.IsZero() {
		return reviewFreshnessWindow{}, errors.New("时间窗口不能为空")
	}
	start = start.In(shanghaiLocation())
	end = end.In(shanghaiLocation())
	if !start.Before(end) {
		return reviewFreshnessWindow{}, errors.New("开始时间必须早于结束时间")
	}
	if end.Sub(start) > 90*24*time.Hour {
		return reviewFreshnessWindow{}, errors.New("自定义时间窗口不能超过90天")
	}
	return reviewFreshnessWindow{
		TradeDate: start.Format("2006-01-02"),
		Start:     start,
		End:       end,
		Rule:      "自定义文章时间窗口",
	}, nil
}

func selectedReviewWindow(start, end time.Time) (reviewFreshnessWindow, error) {
	window, err := customReviewWindow(start, end)
	if err != nil {
		return reviewFreshnessWindow{}, err
	}
	defaultWindow := effectiveReviewWindow(time.Now())
	if window.Start.Equal(defaultWindow.Start) && window.End.Equal(defaultWindow.End) {
		return defaultWindow, nil
	}
	return window, nil
}

func dateOnly(value time.Time) time.Time {
	location := shanghaiLocation()
	local := value.In(location)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, location)
}

func isAStockTradingDay(value time.Time) bool {
	return foundation.IsAStockTradingDay(value)
}

func previousTradingDay(value time.Time) time.Time {
	day := dateOnly(value)
	for day = day.AddDate(0, 0, -1); !isAStockTradingDay(day); day = day.AddDate(0, 0, -1) {
	}
	return day
}

func nextTradingDay(value time.Time) time.Time {
	day := dateOnly(value)
	for day = day.AddDate(0, 0, 1); !isAStockTradingDay(day); day = day.AddDate(0, 0, 1) {
	}
	return day
}

func previousWeekday(dayStart time.Time) time.Time {
	return previousTradingDay(dayStart)
}

func shanghaiLocation() *time.Location {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("Asia/Shanghai", 8*60*60)
	}
	return location
}

func dailySummaryAuthorGroups(posts []Post) []dailySummaryAuthorGroup {
	groupsByKey := map[string]*dailySummaryAuthorGroup{}
	for _, post := range posts {
		if strings.TrimSpace(firstNonEmpty(post.ContentText, post.Digest, post.AISummary)) == "" {
			continue
		}
		author := firstNonEmpty(strings.TrimSpace(post.AuthorName), sourceName(post.Source))
		identity := strings.TrimSpace(post.AuthorID)
		if identity == "" {
			identity = strings.ToLower(author)
		}
		key := strings.ToLower(strings.TrimSpace(post.Source)) + "\x00" + identity
		group := groupsByKey[key]
		if group == nil {
			group = &dailySummaryAuthorGroup{Key: key, Author: author, Source: post.Source}
			groupsByKey[key] = group
		}
		group.Posts = append(group.Posts, post)
		if post.PublishedAt.After(group.LatestAt) {
			group.LatestAt = post.PublishedAt
		}
	}
	groups := make([]dailySummaryAuthorGroup, 0, len(groupsByKey))
	for _, group := range groupsByKey {
		sort.SliceStable(group.Posts, func(i, j int) bool {
			return group.Posts[i].PublishedAt.After(group.Posts[j].PublishedAt)
		})
		groups = append(groups, *group)
	}
	sort.SliceStable(groups, func(i, j int) bool {
		if !groups[i].LatestAt.Equal(groups[j].LatestAt) {
			return groups[i].LatestAt.After(groups[j].LatestAt)
		}
		if len(groups[i].Posts) != len(groups[j].Posts) {
			return len(groups[i].Posts) > len(groups[j].Posts)
		}
		return groups[i].Author < groups[j].Author
	})
	return groups
}

func selectDailySummaryAuthorGroups(groups []dailySummaryAuthorGroup) []dailySummaryAuthorGroup {
	return groups[:min(len(groups), maxDailySummaryAuthors)]
}

func (a *Automation) summarizeDailyAuthors(ctx context.Context, groups []dailySummaryAuthorGroup, onProgress func(completed, total int)) []authorSummaryResult {
	results := make([]authorSummaryResult, len(groups))
	jobs := make(chan int, len(groups))
	for index := range groups {
		jobs <- index
	}
	close(jobs)

	workerCount := min(maxAuthorSummaryConcurrency, len(groups))
	var workers sync.WaitGroup
	var progressMu sync.Mutex
	completed := 0
	workers.Add(workerCount)
	for range workerCount {
		go func() {
			defer workers.Done()
			for index := range jobs {
				group := groups[index]
				view, articles, sources, fallbackReason, err := a.summarizeDailyAuthor(ctx, group)
				results[index] = authorSummaryResult{Group: group, View: view, Articles: articles, Sources: sources, FallbackReason: fallbackReason, Err: err}
				progressMu.Lock()
				completed++
				if onProgress != nil {
					onProgress(completed, len(groups))
				}
				progressMu.Unlock()
			}
		}()
	}
	workers.Wait()
	return results
}

func (a *Automation) summarizeDailyAuthor(ctx context.Context, group dailySummaryAuthorGroup) (DailyAuthorView, []dailySummaryArticle, []DailySummarySource, string, error) {
	ctx = withReviewSummarySession(ctx, a.store)
	articles, sources := authorSummaryInputs(group)
	if len(articles) == 0 {
		return DailyAuthorView{}, nil, nil, "", errors.New("作者文章正文不足")
	}
	prompt, err := a.prepareAuthorSummaryPrompt(ctx, group.Author, articles, sources)
	if err != nil {
		return DailyAuthorView{}, nil, nil, "", err
	}
	model, err := promptDailySummaryJSON(ctx, a.prompter, prompt, "作者观点归纳", parseAuthorViewpointModel)
	if err != nil {
		if ctx.Err() != nil {
			return DailyAuthorView{}, nil, nil, "", ctx.Err()
		}
		var invalidJSON *invalidDailySummaryJSONError
		if errors.As(err, &invalidJSON) {
			return fallbackDailyAuthorView(group, articles, sources), articles, sources, invalidJSON.Error(), nil
		}
		return DailyAuthorView{}, nil, nil, "", fmt.Errorf("归纳作者%s: %w", group.Author, err)
	}
	view := DailyAuthorView{
		Author:                group.Author,
		Source:                sourceName(group.Source),
		ArticleCount:          len(articles),
		AvailableArticleCount: len(group.Posts),
		TimeRange:             authorArticleTimeRange(articles),
		CoreView:              strings.TrimSpace(model.CoreView),
		MarketInterpretation:  strings.TrimSpace(model.MarketInterpretation),
		ViewEvolution:         cleanStringList(model.ViewEvolution),
		Themes:                cleanStringList(model.Themes),
		TodaySurprises:        authorStockViews(group.Author, model.TodaySurprises),
		TomorrowFocus:         authorStockViews(group.Author, model.TomorrowFocus),
		TomorrowOutlook:       strings.TrimSpace(model.TomorrowOutlook),
		Catalysts:             cleanStringList(model.Catalysts),
		Risks:                 cleanStringList(model.Risks),
		Confidence:            strings.TrimSpace(model.Confidence),
		Evidence:              cleanStringList(model.Evidence),
		Sources:               sources,
	}
	return view, articles, sources, "", nil
}

func authorSummaryInputs(group dailySummaryAuthorGroup) ([]dailySummaryArticle, []DailySummarySource) {
	selected := make([]dailySummaryArticle, 0, len(group.Posts))
	sources := make([]DailySummarySource, 0, cap(selected))
	for _, post := range group.Posts {
		content := strings.TrimSpace(firstNonEmpty(post.ContentText, post.Digest, post.AISummary))
		if content == "" {
			continue
		}
		selected = append(selected, dailySummaryArticle{
			PostID:      post.ID,
			URL:         post.OriginalURL,
			Source:      sourceName(post.Source),
			Author:      group.Author,
			Title:       cleanInline(post.Title),
			PublishedAt: post.PublishedAt.In(shanghaiLocation()).Format("2006-01-02 15:04"),
			Content:     content,
		})
		sources = append(sources, DailySummarySource{
			PostID:      post.ID,
			Author:      group.Author,
			Title:       cleanInline(post.Title),
			Source:      post.Source,
			URL:         post.OriginalURL,
			PublishedAt: post.PublishedAt.In(shanghaiLocation()).Format(time.RFC3339),
		})
	}
	// Keep every article and present them chronologically so later corrections
	// can supersede earlier claims without dropping the end of a long article.
	for left, right := 0, len(selected)-1; left < right; left, right = left+1, right-1 {
		selected[left], selected[right] = selected[right], selected[left]
		sources[left], sources[right] = sources[right], sources[left]
	}
	for index := range selected {
		selected[index].Index = index + 1
	}
	return selected, sources
}

func buildAuthorSummaryPrompt(author string, articles []dailySummaryArticle) (string, error) {
	data, err := json.Marshal(articles)
	if err != nil {
		return "", fmt.Errorf("整理作者文章: %w", err)
	}
	return `任务阶段：单作者观点归纳。
你是资深A股短线复盘研究员。下面全部文章来自同一位作者，请把该作者在有效时间窗口内的多篇文章压缩为一张“作者观点卡”，供下一阶段跨作者统计使用。

作者：` + author + `

归纳纪律：
1. 输入按发布时间从早到晚排列。后发表文章对早先判断有修正、否定或更新时，以较晚文章的最终观点为准，同时在 view_evolution 简要保留变化。
2. 合并重复内容。作者一天发多篇文章仍然只有一票，不得因重复提及而提高置信度，不得把文章篇数写成共识人数。
3. 只保留仍具时效性的最终判断、已发生的盘面解释、明日预期和可验证条件；已被作者后文否定或已经兑现失效的旧预期不得继续放入 core_view 或 tomorrow_focus。
4. 严格区分盘面事实、作者解释和未来推演。只能使用输入文章，不得补造指数、成交额、涨停数量、公告、股票代码或盘中事实。
5. 今日超预期个股必须有作者明确描述的超预期、弱转强、主动走强、逆势承接、带动板块、容量突破等证据；证据不足返回空数组。
6. 明日关注个股必须写清逻辑、确认条件、失效条件和风险，不得给买卖指令。股票代码只在原文明确提供时填写。
7. evidence 使用“[时间/标题] 观点摘要”的短句，不得伪造原文引语。confidence 只能为“高”“中”“低”，依据作者观点是否完整、一致且有明确验证条件判断。

只返回严格JSON，不要Markdown，不要解释，字段必须完整：
{
  "core_view":"该作者当前最终核心观点，去重后100至250字",
  "market_interpretation":"作者对今日盘面、情绪周期、主线与核心/后排关系的最终解释；未提供则写未明确",
  "view_evolution":["作者在窗口内发生的观点变化或后文修正；没有则返回空数组"],
  "themes":["作者仍然认可或重点观察的题材/方向"],
  "today_surprises":[{"name":"个股名","symbol":"原文明确才填","logic":"为何超预期","evidence":["证据摘要"],"trigger":"今日确认信号","invalidation":"后续失效条件","risk":"风险"}],
  "tomorrow_focus":[{"name":"个股名","symbol":"原文明确才填","logic":"明日关注逻辑","evidence":["证据摘要"],"trigger":"明日确认条件","invalidation":"明日失效条件","risk":"风险"}],
  "tomorrow_outlook":"该作者对下一交易日的基础/偏强/偏弱预期；未明确则写未明确",
  "catalysts":["作者明确提到的催化"],
  "risks":["作者明确提到或可从其观点直接归纳的风险"],
  "confidence":"高/中/低",
  "evidence":["支撑最终观点的时间/标题与摘要，最多8条"]
}

输入文章JSON：` + string(data), nil
}

func parseAuthorViewpointModel(content string) (authorViewpointModel, error) {
	var result authorViewpointModel
	if err := decodeDailySummaryJSONObject(content, func(candidate []byte) error {
		var parsed authorViewpointModel
		if err := json.Unmarshal(candidate, &parsed); err != nil {
			return err
		}
		if strings.TrimSpace(parsed.CoreView) == "" {
			return errors.New("缺少核心观点")
		}
		result = parsed
		return nil
	}); err != nil {
		return authorViewpointModel{}, fmt.Errorf("Hermes 作者观点归纳未返回有效 JSON: %w", err)
	}
	return result, nil
}

func authorStockViews(author string, items []authorStockViewModel) []DailyStockView {
	result := make([]DailyStockView, 0, len(items))
	for _, item := range items {
		if strings.TrimSpace(item.Name) == "" || strings.TrimSpace(item.Logic) == "" {
			continue
		}
		result = append(result, DailyStockView{
			Name:         strings.TrimSpace(item.Name),
			Symbol:       strings.TrimSpace(item.Symbol),
			Logic:        strings.TrimSpace(item.Logic),
			SupportCount: 1,
			Authors:      []string{author},
			Evidence:     cleanStringList(item.Evidence),
			Trigger:      strings.TrimSpace(item.Trigger),
			Invalidation: strings.TrimSpace(item.Invalidation),
			Risk:         strings.TrimSpace(item.Risk),
		})
	}
	return result
}

func authorArticleTimeRange(articles []dailySummaryArticle) string {
	if len(articles) == 0 {
		return ""
	}
	if len(articles) == 1 {
		return articles[0].PublishedAt
	}
	return articles[0].PublishedAt + " 至 " + articles[len(articles)-1].PublishedAt
}

func buildDailySummaryPrompt(window reviewFreshnessWindow, viewpoints []DailyAuthorView, dailyMarket DailyUSMarket) (string, error) {
	data, err := json.Marshal(viewpoints)
	if err != nil {
		return "", fmt.Errorf("整理作者观点卡: %w", err)
	}
	marketData, err := json.Marshal(dailyMarket)
	if err != nil {
		return "", fmt.Errorf("整理美股隔夜数据: %w", err)
	}
	prompt := `任务阶段：跨作者总归纳。
你是资深A股短线复盘研究员和“多源观点共识分析器”。输入不是原始文章，而是最多30位作者各自独立归纳后的“作者观点卡”。请生成当日跨作者观点总结。

目标：寻找不同作者之间反复出现的共识、分歧和次日可验证预期。每张作者观点卡最多只算一票；article_count 只是该作者观点卡的原始文章覆盖数，绝不能当成支持票数。

分析纪律：
1. 只能使用输入观点卡提供的信息，不得编造指数涨跌、成交额、涨停数量、公司公告、股票代码或盘中事实。观点卡没有提供的数据要明确写“文章未提供”。
2. 每位作者只算一个独立观点来源，support_count 必须按不同作者计数，不能按文章篇数、重复主题次数或同一作者的多只个股计票。
3. consensus 只收录至少2位不同作者共同支持的观点，优先提炼覆盖作者最多、对次日交易最有解释力的共性。单一作者观点不得伪装成市场共识。
4. 区分三层信息：已发生的盘面事实、作者对事实的解释、面向明日的推演。不要把预测写成事实。
5. “今日超预期个股”必须来自观点卡明确保留的超预期证据；若证据不足返回空数组。
6. “明日预期个股”应优先选择多作者反复提及、具有明确逻辑和可验证条件的个股。每只都要给出逻辑、明日触发条件、失效条件和主要风险；不得直接给买卖指令。
7. market_framework 必须分别回答四个问题：周期处于哪里、资金正在奖励/惩罚什么、主要方向如何竞争、次日应采用何种观察与执行方法。证据不足时明确写“样本不足”，不要强行填满。
8. 对同一题材或个股出现相反看法时，放入 disagreements。positions 要按作者逐项保留立场、观点和证据；不要强行求同，也不要把模型自己的判断伪装成作者观点。
9. scenarios 必须恰好覆盖基础、偏强、偏弱三种情景，key 分别只能为 base、strong、weak；每个情景写清触发、确认、失效和关注点，彼此条件应可区分。
10. directions 按次日研究优先级组织题材或风格方向，stance 只能优先使用“优先观察、等待证明、谨慎追高、事件博弈、回避”之一。每个方向写清支持/反对作者、相关个股、确认条件、失效条件和风险；不得把没有作者依据的方向加入列表。
11. 识别可能的叙事拥挤、幸存者偏差、盘后归因、情绪一致性过高、利好兑现、缩量加速、后排掉队等风险。
12. 明日剧本必须覆盖竞价/盘前、开盘前30分钟、盘中确认和收盘验证，写成可观察条件，而不是确定性预测。
13. verification_checklist 给出5至10条次日可以逐项核对的信号，优先关注主线强弱、核心股反馈、容量/高度/补涨关系、分歧修复、负反馈扩散和量价承接。
14. evidence 使用“[作者] 观点摘要”的短句，不能杜撰原文引语。limitations 只列真正影响本次复盘判断的具体样本或数据缺口（如覆盖作者偏少、关键分支未提供），不堆砌通用免责声明；有效作者观点卡已能支撑明确周期判断时直接给出清晰 market_regime，不要动辄退回“样本不足”。
15. 语言应简洁、专业、可复盘。避免空泛表述，避免“建议买入/卖出”，避免把大V共识当作事实真相。
16. executive_summary、market_framework、market_analysis、tomorrow_outlook 是四个独立的跨作者综合结论板块。必须先消化全部有效作者观点，再直接输出统一、客观、简洁的归纳结果；不得按作者逐人解释，不得出现“作者甲认为”“某作者指出”“A和B都认为”等串联作者的表达，不得罗列作者姓名或票数。作者归属和证据只放在 consensus、disagreements、directions、个股观点及 evidence 字段中。
17. 上述四个综合字段仍须区分盘面事实、作者共同解释与次日推演；“客观”指不按作者复述和不带个人口吻，不代表可以把作者共识写成未经验证的市场事实。内容以简明总结为主，避免重复同一结论。
18. 美股隔夜数据是本次复盘发起时抓取的外部证据。必须先概括指数涨跌和板块强弱，再说明它对明日A股预期的可能影响；只允许使用输入快照中的数字。若数据质量有限或缺失，明确写“美股数据不可用/部分不可用”，不得补造行情。

只返回严格JSON，不要Markdown，不要解释，字段必须完整：
{
  "executive_summary":"一句话式的跨作者综合市场结论，直接总结市场状态和核心变量，不出现作者姓名或逐人观点",
  "market_regime":"用一个短语概括情绪/周期阶段，例如修复、分歧、加速、退潮或混沌；证据不足写样本不足",
  "market_analysis":"跨作者综合后的今日盘面结构结论，简洁说明主线、支线、情绪、核心与后排关系，不按作者解释",
  "market_framework":{"cycle":"综合归纳的周期位置与依据","capital_pricing":"综合归纳的资金奖励与惩罚特征","direction_competition":"综合归纳的主线、支线和切换关系","trading_method":"综合归纳的观察与执行方法"},
  "us_market_summary":"基于下方美股隔夜快照的指数、板块强弱和对明日A股预期影响；必须区分事实与推演",
  "consensus":[{"topic":"共识主题","conclusion":"跨作者共同结论","support_count":2,"authors":["作者"],"evidence":["[作者] 观点摘要"]}],
  "disagreements":[{"topic":"分歧主题","views":["观点A","观点B"],"authors":["作者"],"positions":[{"author":"作者","stance":"看强/中性/谨慎等作者真实立场","view":"该作者的具体判断","evidence":"[作者] 证据摘要"}]}],
  "scenarios":[
    {"key":"base","name":"基础情景","summary":"最大概率的路径","trigger":"进入该路径的触发","confirmation":"盘中确认信号","invalidation":"失效条件","focus":["关注方向或变量"]},
    {"key":"strong","name":"偏强情景","summary":"超预期走强的路径","trigger":"进入该路径的触发","confirmation":"盘中确认信号","invalidation":"失效条件","focus":["关注方向或变量"]},
    {"key":"weak","name":"偏弱情景","summary":"负反馈扩散的路径","trigger":"进入该路径的触发","confirmation":"盘中确认信号","invalidation":"失效条件","focus":["关注方向或变量"]}
  ],
  "directions":[{"name":"题材或风格方向","stance":"优先观察/等待证明/谨慎追高/事件博弈/回避","summary":"方向定位与竞争关系","supporting_authors":["作者"],"opposing_authors":["作者"],"stocks":["原观点卡明确提到的个股"],"trigger":"转强或延续确认条件","invalidation":"失效条件","risks":["风险"]}],
  "today_surprises":[{"name":"个股名","symbol":"仅在观点卡明确给出时填写","logic":"为何超预期","support_count":1,"authors":["作者"],"evidence":["[作者] 观点摘要"],"trigger":"今日被确认的信号","invalidation":"后续什么现象会否定该判断","risk":"主要风险"}],
  "tomorrow_focus":[{"name":"个股名","symbol":"仅在观点卡明确给出时填写","logic":"为何进入明日预期","support_count":1,"authors":["作者"],"evidence":["[作者] 观点摘要"],"trigger":"明日需要出现的确认信号","invalidation":"明日失效条件","risk":"主要风险"}],
  "tomorrow_outlook":"跨作者综合后的明日预期，简洁概括基础路径和最关键验证变量，不按作者解释；详细三情景由 scenarios 承载",
  "tomorrow_playbook":{"pre_open":["竞价/盘前观察"],"opening":["开盘前30分钟观察"],"intraday":["盘中确认"],"close":["收盘验证"]},
  "catalysts":["观点卡共同提及或可直接归纳的催化；不确定则说明"],
  "risks":["共识交易与盘面的主要风险"],
  "verification_checklist":["明日可逐项核对的信号"],
  "limitations":["样本和结论局限"]
}

统计日期：` + window.TradeDate + `（Asia/Shanghai）
有效文章窗口：` + window.Start.Format("2006-01-02 15:04") + ` 至 ` + window.End.Format("2006-01-02 15:04") + `
时效规则：` + window.Rule + `
本次发起时抓取的美股隔夜快照JSON：` + string(marketData) + `
输入作者观点卡JSON：` + string(data)
	return prompt, nil
}

func buildDailySummaryPhasePrompts(window reviewFreshnessWindow, viewpoints []DailyAuthorView, dailyMarket DailyUSMarket) (string, string, error) {
	return buildDailySummaryPhasePromptsWithInput(window, viewpoints, dailyMarket)
}

func buildDailySummaryPhasePromptsWithInput(window reviewFreshnessWindow, viewpoints any, dailyMarket DailyUSMarket) (string, string, error) {
	viewpointData, err := json.Marshal(viewpoints)
	if err != nil {
		return "", "", fmt.Errorf("整理作者观点卡: %w", err)
	}
	marketData, err := json.Marshal(dailyMarket)
	if err != nil {
		return "", "", fmt.Errorf("整理美股隔夜数据: %w", err)
	}
	viewpointContext := `
统计日期：` + window.TradeDate + `（Asia/Shanghai）
有效文章窗口：` + window.Start.Format("2006-01-02 15:04") + ` 至 ` + window.End.Format("2006-01-02 15:04") + `
时效规则：` + window.Rule + `
输入作者观点卡JSON：` + string(viewpointData)

	marketPrompt := `任务阶段：跨作者市场结构归纳。
你是资深A股短线复盘研究员。输入是逐位作者独立归纳后的观点卡。只完成“市场结构、共识分歧、方向优先级”归纳，不生成明日三情景、个股计划或检查清单，也不使用收盘后才发生的美股行情解释当日A股盘面。

规则：
1. 每位作者只算一票，support_count 按不同作者计数；共识至少需要2位作者支持。
2. 只能使用输入数据，不得编造指数、成交额、公告、股票代码或盘中事实；预测必须与事实分开。
3. executive_summary、market_analysis、market_framework 是统一归纳，不逐位复述作者；作者姓名只放在证据型字段。
4. disagreements 保留不同作者的真实立场，不强行求同。directions 只保留观点卡有依据的方向和个股。
5. 当输入作者观点卡已明确覆盖主要盘面结构时，直接给出清晰的 market_regime 和 executive_summary，不要因为个别次要数据缺失就机械写“样本不足”；limitations 仅记录真正影响判断的实质缺口（无实质缺口可空数组）。

只返回一个合法JSON对象，不要Markdown、解释或思考过程。字段必须完整：
{
  "executive_summary":"跨作者统一市场结论",
  "market_regime":"修复/分歧/加速/退潮/混沌或样本不足",
  "market_analysis":"主线、支线、情绪、核心与后排关系",
  "market_framework":{"cycle":"周期位置与依据","capital_pricing":"资金奖励和惩罚特征","direction_competition":"方向竞争关系","trading_method":"观察与执行方法"},
  "consensus":[{"topic":"主题","conclusion":"共同结论","support_count":2,"authors":["作者"],"evidence":["[作者] 观点摘要"]}],
  "disagreements":[{"topic":"主题","views":["立场"],"authors":["作者"],"positions":[{"author":"作者","stance":"立场","view":"判断","evidence":"[作者] 证据摘要"}]}],
  "directions":[{"name":"方向","stance":"优先观察/等待证明/谨慎追高/事件博弈/回避","summary":"定位与竞争关系","supporting_authors":["作者"],"opposing_authors":["作者"],"stocks":["观点卡明确提到的个股"],"trigger":"确认条件","invalidation":"失效条件","risks":["风险"]}],
  "limitations":["样本和结论局限"]
}` + viewpointContext

	tomorrowPrompt := `任务阶段：跨作者明日计划归纳。
	你是资深A股短线复盘研究员。输入是逐位作者独立归纳后的观点卡和本次复盘发起时抓取的美股快照。只完成“明日情景、个股关注、行动剧本和验证清单”，不重复生成市场共识、分歧和方向总表。

规则：
	1. 先仅依据作者观点卡形成 a_share_baseline，再分析美股外部变量，最后形成综合明日预期；不得用美股涨跌替代A股内部结构判断。
	2. 美股影响必须写清“传导路径”：哪些输入中已有的A股方向可能强化、削弱或分化，以及为什么。没有可验证映射时写中性，不得为了建立联系而补造题材、个股或因果关系。
	3. us_market_impact.bias 只能是“强化”“削弱”“分化”“中性”或“数据不可用”；scenario_adjustment 必须说明美股信号如何调整基础、偏强、偏弱情景，而不是复述指数涨跌；opening_verification 必须给出A股竞价或开盘可验证信号。
	4. tomorrow_outlook 必须综合 a_share_baseline 和 us_market_impact，明确最终基础路径、相对原A股预期的调整和最关键验证变量；不要罗列美股指数和ETF涨跌幅。
	5. 只能使用输入数据，不得编造行情、公告、股票代码或确定性预测。美股只作为条件式外部变量；美股数据不可用时不得调整A股基线，并如实写明。
	6. scenarios 必须恰好覆盖 base、strong、weak 三种可区分情景，并写清触发、确认和失效条件。
	7. today_surprises 必须有观点卡中的明确超预期证据；tomorrow_focus 只保留有逻辑、触发、失效和风险的个股。
	8. 个股 support_count 按不同作者计数，symbol 仅在观点卡明确提供时填写，不得猜测。
	9. 明日剧本覆盖竞价/盘前、开盘前30分钟、盘中确认和收盘验证；不得给出直接买卖指令。
	10. verification_checklist 给出5至10条可逐项核对的信号。识别拥挤、利好兑现、缩量加速、后排掉队和负反馈扩散风险。

只返回一个合法JSON对象，不要Markdown、解释或思考过程。字段必须完整：
{
  "scenarios":[
    {"key":"base","name":"基础情景","summary":"最大概率路径","trigger":"触发","confirmation":"确认","invalidation":"失效","focus":["关注变量"]},
    {"key":"strong","name":"偏强情景","summary":"超预期路径","trigger":"触发","confirmation":"确认","invalidation":"失效","focus":["关注变量"]},
    {"key":"weak","name":"偏弱情景","summary":"负反馈路径","trigger":"触发","confirmation":"确认","invalidation":"失效","focus":["关注变量"]}
	  ],
	  "today_surprises":[{"name":"个股","symbol":"仅明确提供时填写","logic":"超预期原因","support_count":1,"authors":["作者"],"evidence":["[作者] 观点摘要"],"trigger":"已确认信号","invalidation":"后续失效条件","risk":"风险"}],
	  "tomorrow_focus":[{"name":"个股","symbol":"仅明确提供时填写","logic":"关注逻辑","support_count":1,"authors":["作者"],"evidence":["[作者] 观点摘要"],"trigger":"明日确认信号","invalidation":"明日失效条件","risk":"风险"}],
	  "a_share_baseline":"不考虑美股时，由作者观点卡归纳出的A股内部基础路径",
	  "us_market_impact":{"bias":"强化/削弱/分化/中性/数据不可用","transmission":"美股行业强弱如何传导到输入中已有的A股方向；无可靠映射时明确中性","scenario_adjustment":"对基础、偏强、偏弱情景的具体调整","opening_verification":["A股竞价或开盘确认信号"]},
	  "primary_scenario":"base/strong/weak（明确明日最主要路径枚举；未形成明确主情景时留空）",
	  "tomorrow_outlook":"综合A股内部基线和美股条件式影响后的基础路径、调整与关键验证变量，不复述美股行情数字",
	  "tomorrow_playbook":{"pre_open":["竞价/盘前观察"],"opening":["开盘前30分钟观察"],"intraday":["盘中确认"],"close":["收盘验证"]},
  "catalysts":["输入可支持的催化"],
  "risks":["主要风险"],
  "verification_checklist":["明日可核对信号"],
  "limitations":["样本和结论局限"]
	}` + viewpointContext + `
本次发起时抓取的美股隔夜快照JSON：` + string(marketData)
	return marketPrompt, tomorrowPrompt, nil
}

func parseDailyMarketSynthesisModel(content string) (dailyMarketSynthesisModel, error) {
	var result dailyMarketSynthesisModel
	if err := decodeDailySummaryJSONObject(content, func(candidate []byte) error {
		var parsed dailyMarketSynthesisModel
		if err := json.Unmarshal(candidate, &parsed); err != nil {
			return err
		}
		if strings.TrimSpace(parsed.ExecutiveSummary) == "" || strings.TrimSpace(parsed.MarketAnalysis) == "" {
			return errors.New("缺少市场核心结论")
		}
		result = parsed
		return nil
	}); err != nil {
		return dailyMarketSynthesisModel{}, fmt.Errorf("Hermes 市场结构归纳未返回有效 JSON: %w", err)
	}
	return result, nil
}

func parseDailyTomorrowPlanModel(content string) (dailyTomorrowPlanModel, error) {
	var result dailyTomorrowPlanModel
	if err := decodeDailySummaryJSONObject(content, func(candidate []byte) error {
		var parsed dailyTomorrowPlanModel
		if err := json.Unmarshal(candidate, &parsed); err != nil {
			return err
		}
		if strings.TrimSpace(parsed.TomorrowOutlook) == "" {
			return errors.New("缺少明日预期")
		}
		if strings.TrimSpace(parsed.AShareBaseline) == "" {
			return errors.New("缺少不受美股影响的A股内部基线")
		}
		parsed.USMarketImpact.Bias = strings.TrimSpace(parsed.USMarketImpact.Bias)
		if !validUSMarketImpactBias(parsed.USMarketImpact.Bias) {
			return errors.New("缺少有效的美股影响方向")
		}
		if strings.TrimSpace(parsed.USMarketImpact.Transmission) == "" || strings.TrimSpace(parsed.USMarketImpact.ScenarioAdjustment) == "" || len(cleanStringList(parsed.USMarketImpact.OpeningVerification)) == 0 {
			return errors.New("美股传导、情景调整或开盘验证不完整")
		}
		parsed.USMarketImpact.OpeningVerification = cleanStringList(parsed.USMarketImpact.OpeningVerification)
		parsed.PrimaryScenario = normalizePrimaryScenarioKey(parsed.PrimaryScenario)
		if parsed.PrimaryScenario == "" {
			parsed.PrimaryScenario, _ = inferPrimaryScenarioFromClause(parsed.TomorrowOutlook, parsed.AShareBaseline)
		}
		parsed.TomorrowOutlook = formatIntegratedTomorrowOutlook(parsed)
		result = parsed
		return nil
	}); err != nil {
		return dailyTomorrowPlanModel{}, fmt.Errorf("Hermes 明日计划归纳未返回有效 JSON: %w", err)
	}
	return result, nil
}

func formatIntegratedTomorrowOutlook(model dailyTomorrowPlanModel) string {
	conclusion := trimDailySummaryClause(model.TomorrowOutlook)
	structured := fmt.Sprintf(
		"A股内部基线：%s；美股影响（%s）：%s；情景调整：%s；开盘验证：%s。",
		trimDailySummaryClause(model.AShareBaseline),
		strings.TrimSpace(model.USMarketImpact.Bias),
		trimDailySummaryClause(model.USMarketImpact.Transmission),
		trimDailySummaryClause(model.USMarketImpact.ScenarioAdjustment),
		trimDailySummaryClause(strings.Join(model.USMarketImpact.OpeningVerification, "、")),
	)
	if conclusion == "" || strings.Contains(conclusion, "A股内部基线：") {
		return structured
	}
	conclusion = strings.TrimPrefix(conclusion, "综合判断：")
	return fmt.Sprintf("综合判断：%s；%s", trimDailySummaryClause(conclusion), structured)
}

func normalizePrimaryScenarioKey(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "base", "基础", "基础情景":
		return "base"
	case "strong", "偏强", "偏强情景":
		return "strong"
	case "weak", "偏弱", "偏弱情景":
		return "weak"
	default:
		return ""
	}
}

func trimDailySummaryClause(value string) string {
	return strings.TrimRight(strings.TrimSpace(value), "；;。. \t\r\n")
}

func dailyUSMarketDataAvailable(data DailyUSMarket) bool {
	return len(data.Indexes) > 0 || len(data.LeadingSectors) > 0 || len(data.LaggingSectors) > 0
}

func validUSMarketImpactBias(value string) bool {
	switch strings.TrimSpace(value) {
	case "强化", "削弱", "分化", "中性", "数据不可用":
		return true
	default:
		return false
	}
}

func mergeDailySummaryPhases(market dailyMarketSynthesisModel, tomorrow dailyTomorrowPlanModel) dailySummaryModel {
	return dailySummaryModel{
		ExecutiveSummary:      market.ExecutiveSummary,
		MarketRegime:          market.MarketRegime,
		MarketAnalysis:        market.MarketAnalysis,
		MarketFramework:       market.MarketFramework,
		USMarketSummary:       market.USMarketSummary,
		Consensus:             market.Consensus,
		Disagreements:         market.Disagreements,
		Directions:            market.Directions,
		Scenarios:             tomorrow.Scenarios,
		TodaySurprises:        tomorrow.TodaySurprises,
		TomorrowFocus:         tomorrow.TomorrowFocus,
		TomorrowOutlook:       tomorrow.TomorrowOutlook,
		PrimaryScenario:       tomorrow.PrimaryScenario,
		TomorrowPlaybook:      tomorrow.TomorrowPlaybook,
		Catalysts:             tomorrow.Catalysts,
		Risks:                 tomorrow.Risks,
		VerificationChecklist: tomorrow.VerificationChecklist,
		Limitations:           cleanStringList(append(append([]string{}, market.Limitations...), tomorrow.Limitations...)),
	}
}

func parseDailySummaryModel(content string) (dailySummaryModel, error) {
	var result dailySummaryModel
	if err := decodeDailySummaryJSONObject(content, func(candidate []byte) error {
		var parsed dailySummaryModel
		if err := json.Unmarshal(candidate, &parsed); err != nil {
			return err
		}
		if strings.TrimSpace(parsed.ExecutiveSummary) == "" || strings.TrimSpace(parsed.TomorrowOutlook) == "" {
			return errors.New("缺少核心结论或明日预期")
		}
		result = parsed
		return nil
	}); err != nil {
		return dailySummaryModel{}, fmt.Errorf("Hermes 今日观点总结未返回有效 JSON: %w", err)
	}
	return result, nil
}

func promptDailySummaryJSON[T any](ctx context.Context, prompter agent.Prompter, prompt, label string, parse func(string) (T, error), overrides ...agent.PromptOptions) (T, error) {
	var empty T
	ctx = agent.WithUsageModule(ctx, "review-summary")
	options := dailySummaryPromptOptions
	if len(overrides) > 0 {
		options = overrides[0]
	}
	key := reviewSummaryCheckpointKey(ctx, label, prompt)
	if cached, found, err := loadReviewSummaryCheckpoint(ctx, key); err != nil {
		return empty, err
	} else if found {
		if result, err := parse(cached); err == nil {
			return result, nil
		}
	}
	response, err := promptReviewSummary(ctx, prompter, prompt, options)
	if err != nil {
		return empty, fmt.Errorf("Hermes %s失败: %w", label, err)
	}
	result, firstErr := parse(response.Content)
	if firstErr == nil {
		return result, saveReviewSummaryCheckpoint(ctx, key, result)
	}
	logInvalidDailySummaryOutput(label, "initial", response.Content, firstErr)

	repairPrompt := `上一次输出无法解析为任务要求的JSON，或未通过字段校验。请根据下方校验错误修正并只返回一个合法JSON对象：
- 校验阶段与具体错误（` + label + `）：` + firstErr.Error() + `
- 使用英文半角双引号；
- 不要Markdown代码块、解释、思考过程或前后缀；
- 所有字段严格遵循原始任务给出的结构与允许枚举值（confidence 仅限 高/中/低；scenarios.key 仅限 base/strong/weak；us_market_impact.bias 仅限 强化/削弱/分化/中性/数据不可用）；
- 必填字段和任务要求的非空数组（如 scenarios、opening_verification）必须根据输入完整填写，仅无证据的可选列表才返回[]，不要用自然语言拒答。

[原始任务]
` + prompt + "\n\n[上一次无效输出，仅用于纠错]\n" + truncateRunes(response.Content, 4000)
	if len(repairPrompt) > maxReviewPromptBytes {
		repairPrompt = prompt + "\n上次输出校验失败（" + firstErr.Error() + "），请基于相同输入修正错误字段并重新返回严格JSON，不要Markdown或解释。"
	}
	repaired, retryErr := promptReviewSummary(ctx, prompter, repairPrompt, options)
	if retryErr != nil {
		return empty, fmt.Errorf("Hermes %s首次未返回有效JSON（输出%d字符），且自动纠错请求失败：%v: %w", label, len([]rune(response.Content)), firstErr, retryErr)
	}
	result, retryErr = parse(repaired.Content)
	if retryErr != nil {
		logInvalidDailySummaryOutput(label, "repair", repaired.Content, retryErr)
		return empty, &invalidDailySummaryJSONError{message: fmt.Sprintf("Hermes %s未返回有效JSON：首次输出%d字符，解析失败：%v；纠错输出%d字符，解析仍失败：%v", label, len([]rune(response.Content)), firstErr, len([]rune(repaired.Content)), retryErr)}
	}
	return result, saveReviewSummaryCheckpoint(ctx, key, result)
}

func logInvalidDailySummaryOutput(label, attempt, content string, parseErr error) {
	preview := strings.ReplaceAll(truncateRunes(strings.TrimSpace(content), 800), "\x00", "")
	log.Printf("level=warn event=daily_summary_invalid_json feature=reviews phase=%q attempt=%q output_runes=%d parse_error=%q output_preview=%q", label, attempt, len([]rune(content)), runtimelog.Redact(parseErr.Error()), runtimelog.Redact(preview))
}

func decodeDailySummaryJSONObject(content string, decode func([]byte) error) error {
	content = strings.TrimSpace(content)
	if content == "" {
		return errors.New("回复为空")
	}
	var encoded string
	if strings.HasPrefix(content, `"`) && json.Unmarshal([]byte(content), &encoded) == nil {
		content = strings.TrimSpace(encoded)
	}
	var lastErr error
	for start := strings.IndexByte(content, '{'); start >= 0; {
		if end := balancedDailySummaryJSONObjectEnd(content, start); end > start {
			if err := decode([]byte(content[start:end])); err == nil {
				return nil
			} else {
				lastErr = err
			}
		}
		next := strings.IndexByte(content[start+1:], '{')
		if next < 0 {
			break
		}
		start += next + 1
	}
	if lastErr != nil {
		return lastErr
	}
	return errors.New("未找到JSON对象")
}

func balancedDailySummaryJSONObjectEnd(content string, start int) int {
	depth := 0
	inString := false
	escaped := false
	for index := start; index < len(content); index++ {
		switch current := content[index]; {
		case inString && escaped:
			escaped = false
		case inString && current == '\\':
			escaped = true
		case current == '"':
			inString = !inString
		case !inString && current == '{':
			depth++
		case !inString && current == '}':
			depth--
			if depth == 0 {
				return index + 1
			}
		}
	}
	return -1
}

func jsonObject(content string) string {
	content = strings.TrimSpace(content)
	if start, end := strings.Index(content, "{"), strings.LastIndex(content, "}"); start >= 0 && end > start {
		return content[start : end+1]
	}
	return content
}

func fallbackDailyAuthorView(group dailySummaryAuthorGroup, articles []dailySummaryArticle, sources []DailySummarySource) DailyAuthorView {
	latest := articles[len(articles)-1]
	latestTitle := strings.TrimSpace(latest.Title)
	if latestTitle == "" {
		latestTitle = "未命名文章"
	}
	evidence := make([]string, 0, min(8, len(articles)))
	for index := len(articles) - 1; index >= 0 && len(evidence) < 8; index-- {
		article := articles[index]
		evidence = append(evidence, fmt.Sprintf("[%s/%s] %s", article.PublishedAt, firstNonEmpty(article.Title, "未命名文章"), truncateRunes(article.Content, 180)))
	}
	return DailyAuthorView{
		Author:                group.Author,
		Source:                sourceName(group.Source),
		ArticleCount:          len(articles),
		AvailableArticleCount: len(group.Posts),
		TimeRange:             authorArticleTimeRange(articles),
		CoreView:              fmt.Sprintf("自动归纳未完成，保留最新原文摘要供复核：《%s》%s", latestTitle, truncateRunes(latest.Content, 260)),
		MarketInterpretation:  "自动归纳未完成，请以原文证据为准",
		TomorrowOutlook:       "未明确",
		Risks:                 []string{"该作者观点卡由原文摘要保底生成，未完成结构化语义归纳"},
		Confidence:            "低",
		Evidence:              evidence,
		Sources:               sources,
	}
}

func fallbackDailySummaryModel(viewpoints []DailyAuthorView) dailySummaryModel {
	return dailySummaryModel{
		ExecutiveSummary: fmt.Sprintf("跨作者综合模型输出异常，已保存%d位作者观点卡与原文证据；综合结论待重新生成。", len(viewpoints)),
		MarketRegime:     "待复核",
		MarketAnalysis:   "跨作者共识归纳未完成，请直接查看作者观点卡和原文证据。",
		MarketFramework: DailyMarketFramework{
			Cycle:                "跨作者综合未完成",
			CapitalPricing:       "跨作者综合未完成",
			DirectionCompetition: "跨作者综合未完成",
			TradingMethod:        "先核对作者观点卡与原文证据，再形成判断",
		},
		TomorrowOutlook: "跨作者明日预期未完成，请以作者观点卡中的明日预期和验证条件为准。",
		Risks:           []string{"跨作者共识尚未完成，不能将单一作者观点视为市场事实"},
		Limitations:     []string{"Hermes 跨作者综合在自动纠错后仍未返回有效JSON，当前仅保存本地保底结果"},
	}
}

func fallbackDailyMarketSynthesisModel(viewpoints []DailyAuthorView) dailyMarketSynthesisModel {
	coreViews := make([]string, 0, min(len(viewpoints), 4))
	marketViews := make([]string, 0, min(len(viewpoints), 4))
	for _, viewpoint := range viewpoints {
		if value := strings.TrimSpace(viewpoint.CoreView); value != "" && len(coreViews) < 4 {
			coreViews = append(coreViews, fmt.Sprintf("[%s] %s", viewpoint.Author, value))
		}
		if value := strings.TrimSpace(viewpoint.MarketInterpretation); value != "" && len(marketViews) < 4 {
			marketViews = append(marketViews, fmt.Sprintf("[%s] %s", viewpoint.Author, value))
		}
	}
	executiveSummary := fmt.Sprintf("已保留%d位作者观点卡，市场结构综合需要复核。", len(viewpoints))
	if len(coreViews) > 0 {
		executiveSummary = "作者观点卡摘要：" + strings.Join(coreViews, "；")
	}
	marketAnalysis := "请结合作者观点卡和原文证据复核市场结构。"
	if len(marketViews) > 0 {
		marketAnalysis = "作者对盘面的解释：" + strings.Join(marketViews, "；")
	}
	return dailyMarketSynthesisModel{
		ExecutiveSummary: executiveSummary,
		MarketRegime:     "样本待综合",
		MarketAnalysis:   marketAnalysis,
		MarketFramework: DailyMarketFramework{
			Cycle:                "依据作者观点卡复核",
			CapitalPricing:       "依据作者观点卡复核",
			DirectionCompetition: "依据作者观点卡复核",
			TradingMethod:        "先核对作者观点卡与原文证据，再形成判断",
		},
		Limitations: []string{"市场结构AI归纳未生成有效结构，当前展示作者观点卡的本地聚合结果"},
	}
}

func fallbackDailyTomorrowPlanModel(viewpoints []DailyAuthorView, dailyMarket DailyUSMarket) dailyTomorrowPlanModel {
	outlooks := make([]string, 0, min(len(viewpoints), 5))
	todaySurprises := []DailyStockView{}
	tomorrowFocus := []DailyStockView{}
	catalysts := []string{}
	risks := []string{}
	for _, viewpoint := range viewpoints {
		if value := strings.TrimSpace(viewpoint.TomorrowOutlook); value != "" && len(outlooks) < 5 {
			outlooks = append(outlooks, fmt.Sprintf("[%s] %s", viewpoint.Author, value))
		}
		todaySurprises = append(todaySurprises, viewpoint.TodaySurprises...)
		tomorrowFocus = append(tomorrowFocus, viewpoint.TomorrowFocus...)
		catalysts = append(catalysts, viewpoint.Catalysts...)
		risks = append(risks, viewpoint.Risks...)
	}
	outlook := "作者观点卡未提供可聚合的明日预期，请查看原文证据。"
	if len(outlooks) > 0 {
		outlook = "作者观点卡中的明日预期：" + strings.Join(outlooks, "；")
	}
	if !dailyUSMarketDataAvailable(dailyMarket) {
		outlook += "；美股隔夜数据不可用，本地保底结果未调整A股内部预期。"
	} else {
		outlook += "；美股隔夜快照已获取，但本地保底无法可靠完成行业传导映射，请以A股竞价和开盘共振为确认条件。"
	}
	return dailyTomorrowPlanModel{
		TodaySurprises:  todaySurprises,
		TomorrowFocus:   tomorrowFocus,
		TomorrowOutlook: outlook,
		Catalysts:       cleanStringList(catalysts),
		Risks:           cleanStringList(append(risks, "明日计划AI归纳未生成有效结构，需逐项核对作者观点卡")),
		Limitations:     []string{"明日计划AI归纳未生成有效结构，当前展示作者观点卡的本地聚合结果"},
	}
}

func summarizeDailyUSMarket(data DailyUSMarket) string {
	if len(data.Indexes) == 0 && len(data.LeadingSectors) == 0 && len(data.LaggingSectors) == 0 {
		return "美股隔夜数据不可用，明日预期不纳入美股方向判断。"
	}
	indexes := make([]string, 0, len(data.Indexes))
	for _, item := range data.Indexes {
		indexes = append(indexes, fmt.Sprintf("%s %+.2f%%", item.Name, item.ChangePercent))
	}
	leaders := make([]string, 0, len(data.LeadingSectors))
	for _, item := range data.LeadingSectors {
		leaders = append(leaders, fmt.Sprintf("%s(%s) %+.2f%%", item.Name, item.ProxySymbol, item.ChangePercent))
	}
	laggards := make([]string, 0, len(data.LaggingSectors))
	for _, item := range data.LaggingSectors {
		laggards = append(laggards, fmt.Sprintf("%s(%s) %+.2f%%", item.Name, item.ProxySymbol, item.ChangePercent))
	}
	parts := []string{}
	if len(indexes) > 0 {
		parts = append(parts, "指数："+strings.Join(indexes, "、"))
	}
	if len(leaders) > 0 {
		parts = append(parts, "领涨板块ETF："+strings.Join(leaders, "、"))
	}
	if len(laggards) > 0 {
		parts = append(parts, "领跌板块ETF："+strings.Join(laggards, "、"))
	}
	if data.AsOf != "" {
		parts = append(parts, "数据时间："+data.AsOf)
	}
	return strings.Join(parts, "；")
}

func normalizeDailySummaryModel(model *dailySummaryModel, viewpoints []DailyAuthorView) {
	knownAuthors := buildAuthorAliasMap(viewpoints)
	knownStocks := map[string]bool{}
	knownSymbols := map[string]map[string]bool{}
	for _, viewpoint := range viewpoints {
		for _, item := range append(append([]DailyStockView{}, viewpoint.TodaySurprises...), viewpoint.TomorrowFocus...) {
			name := strings.TrimSpace(item.Name)
			if name == "" {
				continue
			}
			knownStocks[name] = true
			symbol := strings.TrimSpace(item.Symbol)
			if symbol != "" {
				if knownSymbols[name] == nil {
					knownSymbols[name] = map[string]bool{}
				}
				knownSymbols[name][symbol] = true
			}
		}
	}
	model.ExecutiveSummary = strings.TrimSpace(model.ExecutiveSummary)
	model.MarketRegime = strings.TrimSpace(model.MarketRegime)
	model.MarketAnalysis = strings.TrimSpace(model.MarketAnalysis)
	model.USMarketSummary = strings.TrimSpace(model.USMarketSummary)
	model.TomorrowOutlook = strings.TrimSpace(model.TomorrowOutlook)
	model.MarketFramework.Cycle = strings.TrimSpace(model.MarketFramework.Cycle)
	model.MarketFramework.CapitalPricing = strings.TrimSpace(model.MarketFramework.CapitalPricing)
	model.MarketFramework.DirectionCompetition = strings.TrimSpace(model.MarketFramework.DirectionCompetition)
	model.MarketFramework.TradingMethod = strings.TrimSpace(model.MarketFramework.TradingMethod)
	consensus := make([]DailyConsensus, 0, len(model.Consensus))
	for _, item := range model.Consensus {
		item.Topic = strings.TrimSpace(item.Topic)
		item.Conclusion = strings.TrimSpace(item.Conclusion)
		item.Authors = filterKnownAuthors(item.Authors, knownAuthors)
		item.Evidence = cleanStringList(item.Evidence)
		item.SupportCount = len(item.Authors)
		if item.SupportCount >= 2 && strings.TrimSpace(item.Topic) != "" && strings.TrimSpace(item.Conclusion) != "" {
			consensus = append(consensus, item)
		}
	}
	model.Consensus = consensus
	disagreements := make([]DailyDisagreement, 0, len(model.Disagreements))
	for _, item := range model.Disagreements {
		item.Topic = strings.TrimSpace(item.Topic)
		item.Views = cleanStringList(item.Views)
		item.Authors = filterKnownAuthors(item.Authors, knownAuthors)
		positions := make([]DailyDisagreementPosition, 0, len(item.Positions))
		for _, position := range item.Positions {
			canonicalAuthor, ok := resolveKnownAuthor(position.Author, knownAuthors)
			position.Author = canonicalAuthor
			position.Stance = strings.TrimSpace(position.Stance)
			position.View = strings.TrimSpace(position.View)
			position.Evidence = strings.TrimSpace(position.Evidence)
			if !ok || position.View == "" {
				continue
			}
			positions = append(positions, position)
			item.Authors = append(item.Authors, position.Author)
			item.Views = append(item.Views, position.View)
		}
		item.Positions = positions
		item.Authors = filterKnownAuthors(item.Authors, knownAuthors)
		item.Views = cleanStringList(item.Views)
		if item.Topic != "" && len(item.Views) > 1 && len(item.Authors) > 0 {
			disagreements = append(disagreements, item)
		}
	}
	model.Disagreements = disagreements
	model.Scenarios = normalizeScenarios(model.Scenarios)
	model.Directions = normalizeDirections(model.Directions, knownAuthors, knownStocks)
	model.TodaySurprises = normalizeStockViews(model.TodaySurprises, knownAuthors, knownSymbols)
	model.TomorrowFocus = normalizeStockViews(model.TomorrowFocus, knownAuthors, knownSymbols)
	model.TomorrowPlaybook.PreOpen = cleanStringList(model.TomorrowPlaybook.PreOpen)
	model.TomorrowPlaybook.Opening = cleanStringList(model.TomorrowPlaybook.Opening)
	model.TomorrowPlaybook.Intraday = cleanStringList(model.TomorrowPlaybook.Intraday)
	model.TomorrowPlaybook.Close = cleanStringList(model.TomorrowPlaybook.Close)
	model.Catalysts = cleanStringList(model.Catalysts)
	model.Risks = cleanStringList(model.Risks)
	model.VerificationChecklist = cleanStringList(model.VerificationChecklist)
	model.Limitations = cleanStringList(model.Limitations)
}

func normalizeScenarios(items []DailyScenario) []DailyScenario {
	allowed := map[string]string{"base": "基础情景", "strong": "偏强情景", "weak": "偏弱情景"}
	aliases := map[string]string{
		"base": "base", "baseline": "base", "neutral": "base", "基础": "base", "基准": "base", "中性": "base", "基础情景": "base",
		"strong": "strong", "bull": "strong", "bullish": "strong", "optimistic": "strong", "偏强": "strong", "强": "strong", "偏强情景": "strong",
		"weak": "weak", "bear": "weak", "bearish": "weak", "pessimistic": "weak", "偏弱": "weak", "弱": "weak", "偏弱情景": "weak",
	}
	seen := map[string]bool{}
	result := make([]DailyScenario, 0, 3)
	for _, item := range items {
		rawKey := strings.ToLower(strings.TrimSpace(item.Key))
		if mapped, ok := aliases[rawKey]; ok {
			item.Key = mapped
		} else {
			item.Key = rawKey
		}
		defaultName, ok := allowed[item.Key]
		if !ok || seen[item.Key] {
			continue
		}
		item.Name = strings.TrimSpace(item.Name)
		if item.Name == "" {
			item.Name = defaultName
		}
		item.Summary = strings.TrimSpace(item.Summary)
		item.Trigger = strings.TrimSpace(item.Trigger)
		item.Confirmation = strings.TrimSpace(item.Confirmation)
		item.Invalidation = strings.TrimSpace(item.Invalidation)
		item.Focus = cleanStringList(item.Focus)
		if item.Summary == "" {
			continue
		}
		seen[item.Key] = true
		result = append(result, item)
	}
	sort.SliceStable(result, func(i, j int) bool {
		order := map[string]int{"base": 0, "strong": 1, "weak": 2}
		return order[result[i].Key] < order[result[j].Key]
	})
	return result
}

func normalizeDirections(items []DailyDirectionView, knownAuthors map[string]string, knownStocks map[string]bool) []DailyDirectionView {
	result := make([]DailyDirectionView, 0, len(items))
	for _, item := range items {
		item.Name = strings.TrimSpace(item.Name)
		item.Stance = strings.TrimSpace(item.Stance)
		item.Summary = strings.TrimSpace(item.Summary)
		item.SupportingAuthors = filterKnownAuthors(item.SupportingAuthors, knownAuthors)
		item.OpposingAuthors = filterKnownAuthors(item.OpposingAuthors, knownAuthors)
		item.Stocks = filterKnownValues(item.Stocks, knownStocks)
		item.Trigger = strings.TrimSpace(item.Trigger)
		item.Invalidation = strings.TrimSpace(item.Invalidation)
		item.Risks = cleanStringList(item.Risks)
		if item.Name != "" && item.Summary != "" && (len(item.SupportingAuthors) > 0 || len(item.OpposingAuthors) > 0) {
			result = append(result, item)
		}
	}
	return result
}

func normalizeStockViews(items []DailyStockView, knownAuthors map[string]string, knownSymbols map[string]map[string]bool) []DailyStockView {
	result := make([]DailyStockView, 0, len(items))
	for _, item := range items {
		item.Name = strings.TrimSpace(item.Name)
		item.Symbol = strings.TrimSpace(item.Symbol)
		item.Logic = strings.TrimSpace(item.Logic)
		item.Trigger = strings.TrimSpace(item.Trigger)
		item.Invalidation = strings.TrimSpace(item.Invalidation)
		item.Risk = strings.TrimSpace(item.Risk)
		item.Authors = filterKnownAuthors(item.Authors, knownAuthors)
		item.Evidence = cleanStringList(item.Evidence)
		item.SupportCount = len(item.Authors)
		if item.Symbol != "" && !knownSymbols[item.Name][item.Symbol] {
			item.Symbol = ""
		}
		if item.Name != "" && item.Logic != "" && item.SupportCount > 0 {
			result = append(result, item)
		}
	}
	return result
}

func filterKnownValues(values []string, known map[string]bool) []string {
	filtered := []string{}
	for _, value := range cleanStringList(values) {
		if known[value] {
			filtered = append(filtered, value)
		}
	}
	return filtered
}

func normalizeAuthorKey(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.NewReplacer("（", "(", "）", ")").Replace(s)
	s = strings.Join(strings.Fields(s), " ")
	return strings.ToLower(s)
}

func authorSecondaryAliases(canonical string) []string {
	normalized := strings.NewReplacer("（", "(", "）", ")").Replace(strings.TrimSpace(canonical))
	var out []string
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v != "" {
			out = append(out, v)
		}
	}
	if strings.HasPrefix(normalized, "@") && len(normalized) > 1 {
		add(strings.TrimPrefix(normalized, "@"))
	}
	if openIdx := strings.LastIndex(normalized, "("); openIdx > 0 && strings.HasSuffix(normalized, ")") {
		prefix := strings.TrimSpace(normalized[:openIdx])
		inner := strings.TrimSpace(normalized[openIdx+1 : len(normalized)-1])
		add(prefix)
		if inner != "" {
			add(inner)
			if strings.HasPrefix(inner, "@") && len(inner) > 1 {
				add(strings.TrimPrefix(inner, "@"))
			}
		}
	}
	return out
}

func buildAuthorAliasMap(viewpoints []DailyAuthorView) map[string]string {
	exact := make(map[string]string, len(viewpoints))
	secondary := make(map[string]string, len(viewpoints)*2)
	ambiguous := map[string]bool{}
	for _, viewpoint := range viewpoints {
		canonical := strings.TrimSpace(viewpoint.Author)
		if canonical == "" {
			continue
		}
		exact[normalizeAuthorKey(canonical)] = canonical
	}
	for _, viewpoint := range viewpoints {
		canonical := strings.TrimSpace(viewpoint.Author)
		if canonical == "" {
			continue
		}
		for _, alias := range authorSecondaryAliases(canonical) {
			key := normalizeAuthorKey(alias)
			if key == "" {
				continue
			}
			if _, isExact := exact[key]; isExact {
				continue
			}
			if prev, exists := secondary[key]; exists && prev != canonical {
				ambiguous[key] = true
				delete(secondary, key)
				continue
			}
			if !ambiguous[key] {
				secondary[key] = canonical
			}
		}
	}
	merged := make(map[string]string, len(exact)+len(secondary))
	for k, v := range secondary {
		merged[k] = v
	}
	for k, v := range exact {
		merged[k] = v
	}
	return merged
}

func resolveKnownAuthor(value string, aliases map[string]string) (string, bool) {
	key := normalizeAuthorKey(value)
	if key == "" {
		return "", false
	}
	canonical, ok := aliases[key]
	if !ok || canonical == "" {
		return "", false
	}
	return canonical, true
}

func filterKnownAuthors(values []string, known map[string]string) []string {
	filtered := []string{}
	seen := map[string]bool{}
	for _, value := range cleanStringList(values) {
		canonical, ok := resolveKnownAuthor(value, known)
		if !ok || seen[canonical] {
			continue
		}
		seen[canonical] = true
		filtered = append(filtered, canonical)
	}
	return filtered
}

func cleanStringList(values []string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}
