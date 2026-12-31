package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"easy-stock/backend/internal/agent"
	"easy-stock/backend/internal/foundation"
	"easy-stock/backend/internal/marketemotion"
	"easy-stock/backend/internal/tradermodel"
)

const xuezongSnapshotTTL = 60 * time.Second

type xuezongRawSnapshot struct {
	fetchedAt  time.Time
	nativeBars map[string][]foundation.KLine
	breadth    tradermodel.BreadthOverlay
	warnings   []string
}

type xuezongCache struct {
	mu        sync.RWMutex
	snapshots map[string]xuezongRawSnapshot
	playbooks map[string]*tradermodel.XueZongAIPlaybook
}

func newXueZongCache() *xuezongCache {
	return &xuezongCache{
		snapshots: map[string]xuezongRawSnapshot{},
		playbooks: map[string]*tradermodel.XueZongAIPlaybook{},
	}
}

func (c *xuezongCache) getSnapshot(symbol string, now time.Time) (xuezongRawSnapshot, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	snap, ok := c.snapshots[symbol]
	if !ok || now.Sub(snap.fetchedAt) > xuezongSnapshotTTL {
		return xuezongRawSnapshot{}, false
	}
	return snap, true
}

func (c *xuezongCache) setSnapshot(symbol string, snap xuezongRawSnapshot) {
	c.mu.Lock()
	c.snapshots[symbol] = snap
	c.mu.Unlock()
}

func (c *xuezongCache) getPlaybook(symbol string) *tradermodel.XueZongAIPlaybook {
	c.mu.RLock()
	defer c.mu.RUnlock()
	pb := c.playbooks[symbol]
	if pb == nil {
		return nil
	}
	copied := *pb
	return &copied
}

func (c *xuezongCache) setPlaybook(symbol string, pb *tradermodel.XueZongAIPlaybook) {
	if pb == nil {
		return
	}
	c.mu.Lock()
	copied := *pb
	c.playbooks[symbol] = &copied
	c.mu.Unlock()
}

var xuezongNativeRequests = []struct {
	period string
	limit  int
	label  string
}{
	{period: "1", limit: 1200, label: "1F/3F分钟线"},
	{period: "5", limit: 400, label: "5F分钟线"},
	{period: "15", limit: 320, label: "15F分钟线"},
	{period: "30", limit: 320, label: "30F分钟线"},
	{period: "60", limit: 400, label: "60F/120F分钟线"},
	{period: "day", limit: 500, label: "日/双日K线"},
	{period: "week", limit: 300, label: "周/双周K线"},
	{period: "month", limit: 240, label: "月/双月/季K线"},
}

// loadRawKLine loads K-line bars directly from marketKLine without applying normalizeKLinePeriod's
// single-day truncation on 1-minute bars (required so 3F/1F have multi-day warmup for MA55/MACD).
func (s *Server) loadRawKLine(ctx context.Context, symbol, period string, limit int) ([]foundation.KLine, error) {
	provider := s.marketKLine
	if provider == nil {
		provider = newMarketKLineChain(nil, newKLineChain(s.kLinePrimary, s.kLineFallback))
	}
	return provider.KLine(ctx, symbol, period, limit)
}

func (s *Server) loadXueZongSnapshot(ctx context.Context, symbol string, forceRefresh bool) (xuezongRawSnapshot, error) {
	now := time.Now()
	if !forceRefresh && s.xuezongCache != nil {
		if cached, ok := s.xuezongCache.getSnapshot(symbol, now); ok {
			return cached, nil
		}
	}

	nativeBars := make(map[string][]foundation.KLine, len(xuezongNativeRequests))
	var warnings []string
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)

	for _, req := range xuezongNativeRequests {
		req := req
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			barCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
			defer cancel()
			lines, err := s.loadRawKLine(barCtx, symbol, req.period, req.limit)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("%s加载失败：%s", req.label, err.Error()))
				return
			}
			if len(lines) == 0 {
				warnings = append(warnings, fmt.Sprintf("%s返回为空", req.label))
				return
			}
			nativeBars[req.period] = lines
		}()
	}

	// Best-effort breadth & emotion overlay in parallel.
	var breadth tradermodel.BreadthOverlay
	wg.Add(1)
	go func() {
		defer wg.Done()
		breadthCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		breadth = s.collectXueZongBreadth(breadthCtx)
	}()

	wg.Wait()

	if len(nativeBars) == 0 {
		if len(warnings) > 0 {
			return xuezongRawSnapshot{}, errors.New(strings.Join(warnings, "；"))
		}
		return xuezongRawSnapshot{}, errors.New("无法获取多周期行情数据，请检查本地数据源连接")
	}

	snap := xuezongRawSnapshot{
		fetchedAt:  time.Now(),
		nativeBars: nativeBars,
		breadth:    breadth,
		warnings:   warnings,
	}
	if s.xuezongCache != nil {
		s.xuezongCache.setSnapshot(symbol, snap)
	}
	return snap, nil
}

func (s *Server) collectXueZongBreadth(ctx context.Context) tradermodel.BreadthOverlay {
	var out tradermodel.BreadthOverlay
	var mu sync.Mutex
	var wg sync.WaitGroup

	// 1. Full market breadth, temperature & total A-share turnover from monitor shared snapshot.
	if s.monitor != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rows, meta, snapshotErr := s.monitor.SharedMarketSnapshot(ctx)
			var totalAmt float64
			seen := make(map[string]bool, len(rows))
			for _, row := range rows {
				norm, err := foundation.NormalizeSymbol(row.Symbol)
				if err != nil || seen[norm.Canonical] || row.Amount <= 0 || math.IsNaN(row.Amount) || math.IsInf(row.Amount, 0) {
					continue
				}
				seen[norm.Canonical] = true
				totalAmt += row.Amount
			}
			temp, err := s.cockpitLive.temperature.resolve(rows, meta, snapshotErr, time.Now())
			mu.Lock()
			defer mu.Unlock()
			if totalAmt > 0 {
				out.TotalAmountBillion = math.Round((totalAmt/1e8)*10) / 10
				out.Available = true
			}
			if temp == nil && err != nil {
				return
			}
			if temp != nil {
				out.Available = true
				out.TradeDate = temp.TradeDate
				out.SessionStatus = temp.SessionStatus
				out.Source = temp.Source
				out.Stale = temp.Stale
				if temp.Warning != "" {
					out.Warning = temp.Warning
				}
				out.Temperature = math.Round(temp.Value*10) / 10
				out.SampleCount = temp.SampleCount
				out.UpCount = temp.Up
				out.DownCount = temp.Down
				out.FlatCount = temp.Flat
				out.UpPercent = math.Round(temp.UpPercent*10) / 10
				out.MedianChangePct = math.Round(temp.MedianChangePercent*100) / 100
			}
		}()
	}

	// 2. Short-term emotion score, limit-up/down counts & max board height.
	// Read fast local store / progress cache first so XueZong page load never stalls on a cold 20-day scrape.
	if s.marketEmotionStore != nil || s.marketEmotion != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var latest *marketemotion.Snapshot
			if s.emotionProgress != nil {
				s.emotionProgress.mu.Lock()
				if s.emotionProgress.value.Data != nil && s.emotionProgress.value.Data.Latest != nil {
					copied := *s.emotionProgress.value.Data.Latest
					latest = &copied
				}
				s.emotionProgress.mu.Unlock()
			}
			if latest == nil && s.marketEmotionStore != nil {
				if rows, err := s.marketEmotionStore.List(ctx, 1); err == nil && len(rows) > 0 {
					copied := rows[len(rows)-1]
					latest = &copied
				}
			}
			if latest == nil && s.marketEmotion != nil {
				loadCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
				defer cancel()
				if history, err := s.marketEmotion.load(loadCtx); err == nil && history.Latest != nil {
					copied := *history.Latest
					latest = &copied
				}
			}
			if latest == nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			out.Available = true
			if out.TradeDate == "" {
				out.TradeDate = latest.TradeDate
			}
			out.EmotionScore = math.Round(latest.EmotionScore*10) / 10
			out.EmotionPhase = latest.Phase
			out.LimitUpCount = latest.Raw.LimitUpCount
			out.LimitDownCount = latest.Raw.LimitDownCount
			out.MaxBoardHeight = latest.Raw.MaxStreak
		}()
	}

	wg.Wait()

	// Fallback: if shared snapshot turnover is unavailable, compute SH+SZ turnover from latest daily index bars.
	if out.TotalAmountBillion <= 0 {
		shLines, shErr := s.loadRawKLine(ctx, "000001.SH", "day", 2)
		szLines, szErr := s.loadRawKLine(ctx, "399001.SZ", "day", 2)
		var shAmt, szAmt float64
		if shErr == nil && len(shLines) > 0 {
			shAmt = shLines[len(shLines)-1].Amount
		}
		if szErr == nil && len(szLines) > 0 {
			szAmt = szLines[len(szLines)-1].Amount
		}
		if total := shAmt + szAmt; total > 0 {
			out.TotalAmountBillion = math.Round((total/1e8)*10) / 10
			out.Available = true
		}
	}
	return out
}

func (s *Server) traderModelXueZongHandler(w http.ResponseWriter, r *http.Request) {
	rawSymbol := strings.TrimSpace(r.URL.Query().Get("symbol"))
	if rawSymbol == "" {
		rawSymbol = tradermodel.DefaultSymbol
	}
	norm, err := foundation.NormalizeSymbol(rawSymbol)
	if err != nil || (norm.Market != "SH" && norm.Market != "SZ") {
		writeError(w, http.StatusBadRequest, "仅支持沪深 A 股指数或标的代码（如 000001.SH、399006.SZ）")
		return
	}
	chartPeriod := strings.TrimSpace(r.URL.Query().Get("chart_period"))
	forceRefresh := r.URL.Query().Get("refresh") == "1" || strings.EqualFold(r.URL.Query().Get("refresh"), "true")

	ctx, cancel := context.WithTimeout(r.Context(), 28*time.Second)
	defer cancel()

	snap, err := s.loadXueZongSnapshot(ctx, norm.Canonical, forceRefresh)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}

	analysis := tradermodel.AnalyzeXueZong(tradermodel.AnalyzeInput{
		Symbol:      norm.Canonical,
		ChartPeriod: chartPeriod,
		Now:         time.Now(),
		NativeBars:  snap.nativeBars,
		Breadth:     snap.breadth,
		Warnings:    snap.warnings,
	})
	if s.xuezongCache != nil {
		analysis.AIPlaybook = s.xuezongCache.getPlaybook(norm.Canonical)
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": analysis})
}

func (s *Server) traderModelXueZongAIHandler(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Symbol      string `json:"symbol"`
		ChartPeriod string `json:"chart_period"`
		Refresh     bool   `json:"refresh"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	rawSymbol := strings.TrimSpace(body.Symbol)
	if rawSymbol == "" {
		rawSymbol = tradermodel.DefaultSymbol
	}
	norm, err := foundation.NormalizeSymbol(rawSymbol)
	if err != nil || (norm.Market != "SH" && norm.Market != "SZ") {
		writeError(w, http.StatusBadRequest, "仅支持沪深 A 股指数或标的代码（如 000001.SH）")
		return
	}

	gateway := s.usageGateway
	if gateway == nil {
		gateway = s.agentGateway
	}
	if gateway == nil {
		writeError(w, http.StatusServiceUnavailable, "AI 运行时不可用，请先在系统设置中配置模型")
		return
	}
	status := gateway.Status()
	if !status.Available || !status.Configured {
		writeError(w, http.StatusServiceUnavailable, firstNonEmpty(status.Message, "AI 模型尚未配置，请先在系统设置中完成配置"))
		return
	}

	responseTimeout := 180 * time.Second
	if s.settingsStore != nil {
		if sec := s.settingsStore.Snapshot().LLM.ResponseTimeoutSeconds; sec >= 30 {
			responseTimeout = time.Duration(sec) * time.Second
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), responseTimeout+25*time.Second)
	defer cancel()

	snap, err := s.loadXueZongSnapshot(ctx, norm.Canonical, body.Refresh)
	if err != nil {
		writeError(w, http.StatusBadGateway, "行情快照加载失败："+err.Error())
		return
	}
	analysis := tradermodel.AnalyzeXueZong(tradermodel.AnalyzeInput{
		Symbol:      norm.Canonical,
		ChartPeriod: strings.TrimSpace(body.ChartPeriod),
		Now:         time.Now(),
		NativeBars:  snap.nativeBars,
		Breadth:     snap.breadth,
		Warnings:    snap.warnings,
	})

	prompt, err := tradermodel.BuildXueZongPlaybookPrompt(analysis)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	options := agent.PromptOptions{
		Sandbox:              true,
		AutoApprove:          true,
		DisableTools:         true,
		FirstResponseTimeout: responseTimeout,
		IdleTimeout:          responseTimeout,
		MaxAttempts:          1,
	}
	result, err := agent.PromptUsingOptions(agent.WithUsageModule(ctx, "trader-model-xuezong"), gateway, prompt, options)
	if err != nil {
		writeError(w, http.StatusBadGateway, "AI 九步推演生成失败："+err.Error())
		return
	}

	modelName := strings.TrimSpace(result.ModelIdentity)
	if s.settingsStore != nil && modelName == "" {
		modelName = strings.TrimSpace(s.settingsStore.Snapshot().LLM.Model)
	}
	playbook, err := tradermodel.ParseXueZongPlaybook(result.Content, analysis.Symbol, analysis.Name, modelName, time.Now().In(foundation.AStockLocation))
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if s.xuezongCache != nil {
		s.xuezongCache.setPlaybook(analysis.Symbol, playbook)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": playbook})
}
