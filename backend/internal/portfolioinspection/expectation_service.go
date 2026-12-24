package portfolioinspection

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"easy-stock/backend/internal/agent"
	"easy-stock/backend/internal/review"
	"easy-stock/backend/internal/runtimelog"
	"easy-stock/backend/internal/stockanalysis"
)

var ErrExpectationRunning = errors.New("已有持仓明日预期正在运行，请等待完成后再开始")

type DailySummaryStore interface {
	GetDailySummary(context.Context, string) (review.DailySummary, error)
}

type ExpectationService struct {
	store          *Store
	reviews        DailySummaryStore
	gateway        agent.Gateway
	analyze        StockAnalyzer
	analyzeHolding HoldingAnalyzer
	logger         *log.Logger
	concurrency    int
	mu             sync.Mutex
	runningID      string
	runningCancel  context.CancelFunc
	wg             sync.WaitGroup
}

func NewExpectationService(store *Store, reviews DailySummaryStore, gateway agent.Gateway, analyze StockAnalyzer, logger *log.Logger, holdingAnalyzers ...HoldingAnalyzer) *ExpectationService {
	service := &ExpectationService{store: store, reviews: reviews, gateway: gateway, analyze: analyze, logger: logger, concurrency: DefaultConcurrency}
	if len(holdingAnalyzers) > 0 {
		service.analyzeHolding = holdingAnalyzers[0]
	}
	if store != nil {
		_ = store.MarkExpectationsInterrupted(context.Background())
	}
	return service
}

func (s *ExpectationService) Start(ctx context.Context, request ExpectationRequest) (ExpectationJob, error) {
	request.SummaryDate = strings.TrimSpace(request.SummaryDate)
	if request.SummaryDate == "" {
		return ExpectationJob{}, errors.New("缺少复盘交易日期")
	}
	normalized, err := normalizeRequest(Request{TraderProfile: request.TraderProfile, Holdings: request.Holdings})
	if err != nil {
		return ExpectationJob{}, err
	}
	request.TraderProfile, request.Holdings = normalized.TraderProfile, normalized.Holdings
	if s == nil || s.store == nil || s.reviews == nil || s.analyze == nil {
		return ExpectationJob{}, errors.New("持仓明日预期服务不可用")
	}
	summary, err := s.reviews.GetDailySummary(ctx, request.SummaryDate)
	if errors.Is(err, sql.ErrNoRows) {
		return ExpectationJob{}, errors.New("未找到对应日期的大V综合复盘，请先完成每日复盘")
	}
	if err != nil {
		return ExpectationJob{}, fmt.Errorf("读取每日复盘失败: %w", err)
	}
	if s.gateway == nil {
		return ExpectationJob{}, errors.New("AI分析底座不可用，请先在系统设置中配置模型")
	}
	status := s.gateway.Status()
	if !status.Available || !status.Configured {
		return ExpectationJob{}, errors.New(firstNonEmpty(status.Message, "请先在系统设置中配置AI模型"))
	}
	portfolioHash, err := stableHash(normalized)
	if err != nil {
		return ExpectationJob{}, err
	}
	summaryHash, err := stableHash(summary)
	if err != nil {
		return ExpectationJob{}, err
	}
	if !request.Force {
		cached, cacheErr := s.store.FindExpectation(ctx, request.SummaryDate, portfolioHash, summaryHash, ExpectationPromptVersion)
		if cacheErr == nil && (cached.Status == "running" || cached.ReportAvailable) {
			cached.Cached = cached.ReportAvailable
			return cached, nil
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runningID != "" {
		return ExpectationJob{}, ErrExpectationRunning
	}
	now := time.Now().UTC()
	job := ExpectationJob{
		ID: newID(), Status: "running", Stage: "queued", PromptVersion: ExpectationPromptVersion,
		PortfolioHash: portfolioHash, SummaryHash: summaryHash, Request: request,
		Results: make([]HoldingResult, len(normalized.Holdings)), TotalStocks: len(normalized.Holdings),
		Message: "任务已提交，将刷新持仓个股分析并结合今日复盘生成明日预期", StartedAt: now, UpdatedAt: now,
	}
	for index, holding := range normalized.Holdings {
		job.Results[index] = HoldingResult{Holding: holding, Status: "queued"}
	}
	if _, err := s.store.SaveExpectation(ctx, job); err != nil {
		return ExpectationJob{}, err
	}
	s.runningID = job.ID
	if s.logger != nil {
		s.logger.Printf("level=info event=portfolio_expectation_start feature=portfolio-expectation job_id=%q trade_date=%s stocks=%d", job.ID, request.SummaryDate, len(request.Holdings))
	}
	initial := job
	initial.Results = append([]HoldingResult(nil), job.Results...)
	initial.Request.Holdings = append([]Holding(nil), job.Request.Holdings...)
	runCtx, runCancel := context.WithTimeout(context.Background(), 90*time.Minute)
	s.runningCancel = runCancel
	s.wg.Add(1)
	go s.run(runCtx, runCancel, job, summary)
	return initial, nil
}

func (s *ExpectationService) Cancel(id string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	cancel := context.CancelFunc(nil)
	if id == "" || s.runningID == id {
		cancel = s.runningCancel
	}
	s.mu.Unlock()
	if cancel != nil {
		cancel()
		return true
	}
	return false
}

func (s *ExpectationService) Close() {
	if s == nil {
		return
	}
	s.Cancel("")
	s.wg.Wait()
}

func (s *ExpectationService) Get(ctx context.Context, id string) (ExpectationJob, error) {
	if s == nil || s.store == nil {
		return ExpectationJob{}, errors.New("持仓明日预期服务不可用")
	}
	return s.store.GetExpectation(ctx, id)
}

func (s *ExpectationService) Latest(ctx context.Context, tradeDate string) (ExpectationJob, error) {
	if s == nil || s.store == nil {
		return ExpectationJob{}, errors.New("持仓明日预期服务不可用")
	}
	return s.store.LatestExpectation(ctx, tradeDate)
}

func (s *ExpectationService) run(ctx context.Context, cancel context.CancelFunc, job ExpectationJob, summary review.DailySummary) {
	started := time.Now()
	defer s.wg.Done()
	defer cancel()
	defer func() {
		s.mu.Lock()
		if s.runningID == job.ID {
			s.runningID = ""
			s.runningCancel = nil
		}
		s.mu.Unlock()
	}()
	ctx, release, bindErr := agent.BindTask(ctx, s.gateway)
	if bindErr != nil {
		job.Status, job.Error, job.CompletedAt = "failed", bindErr.Error(), time.Now().UTC()
		s.persistExpectation(job)
		return
	}
	defer release()
	work := make(chan int)
	type analysisEvent struct {
		index          int
		started        bool
		analysisResult HoldingResult
	}
	events := make(chan analysisEvent)
	workers := min(s.concurrency, len(job.Results))
	for worker := 0; worker < workers; worker++ {
		go func() {
			for index := range work {
				events <- analysisEvent{index: index, started: true}
				var analysis stockanalysis.Analysis
				var err error
				if s.analyzeHolding != nil {
					analysis, err = s.analyzeHolding(ctx, job.Results[index].Holding)
				} else {
					analysis, err = s.analyze(ctx, job.Results[index].Holding.Symbol)
				}
				result := HoldingResult{Holding: job.Results[index].Holding, CompletedAt: time.Now().UTC()}
				if err != nil {
					result.Status, result.Error = "failed", err.Error()
				} else {
					result.Status, result.Analysis = "succeeded", &analysis
					result.Holding.Name = analysis.Name
				}
				events <- analysisEvent{index: index, analysisResult: result}
			}
		}()
	}
	go func() {
		for index := range job.Results {
			work <- index
		}
		close(work)
	}()
	active := map[int]struct{}{}
	completed := 0
	for completed < len(job.Results) {
		item := <-events
		if item.started {
			active[item.index] = struct{}{}
			job.Results[item.index].Status = "running"
			job.Stage = "analyzing_stocks"
			job.Message = fmt.Sprintf("正在刷新持仓个股分析，已完成 %d/%d", completed, len(job.Results))
			job.CurrentSymbols = expectationActiveSymbols(job.Results, active)
			s.persistExpectation(job)
			continue
		}
		delete(active, item.index)
		completed++
		job.Results[item.index] = item.analysisResult
		job.Request.Holdings[item.index].Name = item.analysisResult.Holding.Name
		job.CompletedStocks = completed
		job.CoveragePercent = coverage(job.Results, Request{TraderProfile: job.Request.TraderProfile, Holdings: job.Request.Holdings})
		job.CurrentSymbols = expectationActiveSymbols(job.Results, active)
		job.Message = fmt.Sprintf("正在刷新持仓个股分析，已完成 %d/%d", completed, len(job.Results))
		s.persistExpectation(job)
	}

	request := Request{TraderProfile: job.Request.TraderProfile, Holdings: job.Request.Holdings}
	rules, _ := RulesFor(request.TraderProfile)
	metrics := CalculateMetrics(request, job.Results, rules)
	job.Stage = "synthesizing"
	job.CurrentSymbols = nil
	job.CoveragePercent = metrics.CoveragePercent
	job.Message = "个股分析已完成，正在把今日复盘映射到真实持仓"
	s.persistExpectation(job)

	conclusion := localExpectationReport(summary, request, job.Results, metrics)
	aiErr := error(nil)
	researchCoverage := researchCoverageForAggregation(job.Results, metrics)
	if researchCoverage >= MinimumAICoverage {
		prompt, promptErr := buildExpectationPrompt(summary, request, job.Results, metrics, rules)
		if promptErr != nil {
			aiErr = promptErr
		} else if len(prompt) > maxScoringPromptBytes {
			aiErr = fmt.Errorf("持仓明日预期输入资料%d字节超过预算上限", len(prompt))
		} else {
			conclusion, aiErr = s.synthesizeExpectation(ctx, prompt, request, job.Results)
		}
	} else {
		aiErr = fmt.Errorf("有效个股AI研究仅覆盖 %.1f%% 持仓，低于完整预期所需的 %d%%；量化快照不算作AI研究成功", researchCoverage, MinimumAICoverage)
	}
	if aiErr != nil {
		conclusion = localExpectationReport(summary, request, job.Results, metrics)
		conclusion.DataLimitations = limitStrings(append(conclusion.DataLimitations, aiErr.Error()), 10)
	}
	completedAt := time.Now().UTC()
	job.Report = &ExpectationReport{ID: job.ID, TradeDate: summary.TradeDate, PromptVersion: ExpectationPromptVersion, Profile: rules, Holdings: job.Results, Metrics: metrics, Conclusion: conclusion, GeneratedAt: completedAt}
	job.ReportAvailable = true
	job.Stage = "completed"
	job.UpdatedAt, job.CompletedAt = completedAt, completedAt
	if ctx.Err() != nil {
		job.Status, job.Message, job.Error = "interrupted", "持仓明日预期已取消或超时，已保留降级结果", errorText(aiErr)
		if job.Error == "" {
			job.Error = ctx.Err().Error()
		}
	} else if aiErr == nil && succeededCount(job.Results) == len(job.Results) {
		job.Status, job.Message, job.Error = "succeeded", "持仓明日预期已完成并保存到本机", ""
	} else {
		job.Status, job.Message, job.Error = "partial", "持仓明日预期已生成，部分内容使用降级结果", errorText(aiErr)
	}
	s.persistExpectation(job)
	if s.logger != nil {
		s.logger.Printf("level=info event=portfolio_expectation_complete feature=portfolio-expectation job_id=%q status=%s coverage=%.1f duration_ms=%d", job.ID, job.Status, metrics.CoveragePercent, time.Since(started).Milliseconds())
	}
}

func (s *ExpectationService) synthesizeExpectation(ctx context.Context, basePrompt string, request Request, results []HoldingResult) (ExpectationConclusion, error) {
	budget := aggregationBudgetFromContext(ctx)
	options := agent.PromptOptions{
		Sandbox:              true,
		AutoApprove:          true,
		DisableTools:         true,
		FirstResponseTimeout: budget.ResponseTimeout,
		IdleTimeout:          budget.ResponseTimeout,
		MaxAttempts:          1,
	}
	prompt := basePrompt
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return ExpectationConclusion{}, fmt.Errorf("持仓明日预期AI分析已中断: %w", err)
		}
		if len(prompt) > maxScoringPromptBytes {
			return ExpectationConclusion{}, lastErr
		}
		callCtx, cancelCall := context.WithTimeout(agent.WithUsageModule(ctx, "portfolio-expectation"), budget.StageTimeout)
		node := "expectation"
		if attempt > 0 {
			node = "expectation-repair"
		}
		callCtx = agent.WithCallTrace(callCtx, agent.CallTrace{NodeID: node, AttemptID: fmt.Sprint(attempt + 1), ProtocolVersion: ExpectationPromptVersion})
		response, err := agent.PromptUsingOptions(callCtx, s.gateway, prompt, options)
		cancelCall()
		if err != nil {
			return ExpectationConclusion{}, fmt.Errorf("持仓明日预期AI分析失败: %w", err)
		}
		var parsed ExpectationConclusion
		if err := decodeJSONObject(response.Content, &parsed); err != nil {
			lastErr = fmt.Errorf("持仓明日预期AI未返回有效JSON: %w", err)
		} else if err := normalizeExpectationConclusion(&parsed, request, results); err != nil {
			lastErr = err
		} else {
			parsed.Source = "hermes-ai"
			return parsed, nil
		}
		if attempt == 0 && ctx.Err() == nil {
			prompt = basePrompt + "\n上次输出未通过校验，请严格修复并重新输出单个合法JSON对象，不得调用工具。\n校验错误：" + clip(lastErr.Error(), 400) + "\n[上次输出，仅用于修复]\n" + clip(response.Content, 8000)
			if len(prompt) > maxScoringPromptBytes {
				prompt = basePrompt + "\n上次输出未通过校验，请根据以上资料重新输出完整且简洁的单个JSON对象。\n校验错误：" + clip(lastErr.Error(), 400)
			}
		}
	}
	return ExpectationConclusion{}, lastErr
}

func (s *ExpectationService) persistExpectation(job ExpectationJob) {
	job.UpdatedAt = time.Now().UTC()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := s.store.SaveExpectation(ctx, job); err != nil && s.logger != nil {
		s.logger.Printf("level=warn event=portfolio_expectation_persist_error feature=portfolio-expectation job_id=%q error=%q", job.ID, runtimelog.Redact(err.Error()))
	}
}

func expectationActiveSymbols(results []HoldingResult, active map[int]struct{}) []string {
	symbols := make([]string, 0, len(active))
	for index := range active {
		symbols = append(symbols, results[index].Holding.Symbol)
	}
	sort.Strings(symbols)
	return symbols
}

func stableHash(value any) (string, error) {
	content, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:]), nil
}
