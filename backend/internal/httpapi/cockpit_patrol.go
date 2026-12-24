package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"easy-stock/backend/internal/agent"
	"easy-stock/backend/internal/appsettings"
	"easy-stock/backend/internal/cockpit"
	"easy-stock/backend/internal/foundation"
	"easy-stock/backend/internal/marketemotion"
)

const cockpitPatrolInterval = 30 * time.Second

// cockpitFactsTTL 是实时事实的短缓存：驾驶舱固定模块自己轮询，多个页面同时打开时
// 只打一次上游，避免把指数、资金、快讯这些接口按客户端数量放大。
const cockpitFactsTTL = 25 * time.Second

const cockpitTemperatureCacheTTL = 3 * time.Minute

// 只保留已通过温度计算校验的快照，供实时卡片与 AI 巡查共同使用。
// 独立加锁，避免实时事实采集持有 cockpitLiveFacts.mu 时递归锁定。
type cockpitTemperatureCache struct {
	mu     sync.Mutex
	latest *cockpit.Temperature
}

func (c *cockpitTemperatureCache) resolve(rows []foundation.MarketSnapshotRow, meta foundation.SourceMeta, snapshotErr error, now time.Time) (*cockpit.Temperature, error) {
	temperature, err := cockpit.CalculateTemperature(rows, meta, now)
	if err == nil && snapshotErr == nil {
		if !temperature.Stale {
			c.mu.Lock()
			if c.latest == nil || temperature.FetchedAt >= c.latest.FetchedAt {
				cached := *temperature
				c.latest = &cached
			}
			c.mu.Unlock()
		}
		return temperature, nil
	}
	err = errors.Join(snapshotErr, err)
	c.mu.Lock()
	defer c.mu.Unlock()
	// SharedMarketSnapshot 也可能返回最近一次完整行情及刷新错误。
	// 它的原始抓取时间仍须满足同一天、同模型、三分钟内的限制。
	cached := c.latest
	if usableCockpitTemperatureCache(temperature, now) && (cached == nil || temperature.FetchedAt > cached.FetchedAt) {
		cached = temperature
		complete := *temperature
		c.latest = &complete
	}
	if !usableCockpitTemperatureCache(cached, now) {
		return nil, err
	}
	result := *cached
	result.Stale = true
	result.Warning = "行情刷新失败，使用 " + result.FetchedAt + " 抓取的缓存快照（最多保留 3 分钟）：" + err.Error()
	return &result, err
}

func usableCockpitTemperatureCache(value *cockpit.Temperature, now time.Time) bool {
	if value == nil || value.Model != cockpit.TemperatureModel || value.TradeDate != now.In(foundation.AStockLocation).Format("2006-01-02") {
		return false
	}
	fetchedAt, err := time.Parse(time.RFC3339, value.FetchedAt)
	return err == nil && !fetchedAt.After(now) && now.Sub(fetchedAt) <= cockpitTemperatureCacheTTL
}

// cockpitLiveFacts 缓存最近一次实时采集结果。收紧到 25 秒仍能保证图上数据是「此刻」，
// 阶段变化（盘前→盘中）会立即作废缓存，避免沿用上一阶段少了盘中字段。
type cockpitLiveFacts struct {
	mu          sync.Mutex
	at          time.Time
	phase       cockpit.Phase
	facts       cockpit.Facts
	temperature cockpitTemperatureCache
	// carry 是最近一次非空的资金榜与快讯：上游在盘前/休市时段返回空列表时兜底展示，
	// 避免题材涨跌、资金流向卡在盘面上消失。carry 跨阶段保留，重启后从巡查记录回种。
	carry  cockpit.Facts
	seeded bool
}

// cockpitNarrator 把 AI 叙述接到统一 Agent 运行时。驾驶舱巡查不需要工具，
// 只读取已采集的事实，因此禁用工具并使用沙箱。
type cockpitNarrator struct {
	gateway  agent.Gateway
	usage    agent.Gateway
	settings *appsettings.Store
}

func (n cockpitNarrator) UnavailableReason() string {
	if n.gateway == nil {
		return "AI 运行时不可用"
	}
	status := n.gateway.Status()
	if !status.Available {
		return firstNonEmpty(status.Message, "AI 运行时不可用")
	}
	if !status.Configured {
		return firstNonEmpty(status.Message, "AI 模型未配置")
	}
	return ""
}

func (n cockpitNarrator) Narrate(ctx context.Context, prompt string) (string, error) {
	gateway := n.gateway
	if n.usage != nil {
		gateway = n.usage
	}
	responseTimeout := 180 * time.Second
	if n.settings != nil {
		if sec := n.settings.Snapshot().LLM.ResponseTimeoutSeconds; sec >= 30 {
			responseTimeout = time.Duration(sec) * time.Second
		}
	}
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining > 0 && remaining < responseTimeout {
			responseTimeout = remaining
		}
	}
	options := agent.PromptOptions{
		Sandbox:              true,
		AutoApprove:          true,
		DisableTools:         true,
		FirstResponseTimeout: responseTimeout,
		IdleTimeout:          responseTimeout,
		MaxAttempts:          1,
	}
	result, err := agent.PromptUsingOptions(agent.WithUsageModule(ctx, "cockpit-patrol"), gateway, prompt, options)
	if err == nil {
		return result.Content, nil
	}
	// 网关清理进程或记账时巡查也可能到期。模型首包/空闲超时本身也会解包为 DeadlineExceeded。
	var modelTimeout *agent.PromptTimeoutError
	if ctx.Err() != context.DeadlineExceeded || !errors.Is(err, context.DeadlineExceeded) || errors.As(err, &modelTimeout) {
		return "", err
	}
	progress := result.Progress
	if progress == (agent.PromptProgress{}) {
		return "", err
	}
	return "", &cockpit.NarrativeDeadlineError{
		ReasoningBytes: progress.ReasoningBytes,
		TextBytes:      progress.TextBytes,
		RetryCount:     progress.RetryCount,
		Err:            err,
	}
}

func (s *Server) newCockpitPatrolService(settingsPath string, logger *log.Logger) *cockpit.Service {
	path := ""
	if settingsPath != "" {
		path = filepath.Join(filepath.Dir(settingsPath), "cockpit-briefs.json")
	}
	store, err := cockpit.OpenStore(path)
	if err != nil {
		// 巡查记录损坏不应阻止整个应用启动：驾驶舱降级为不可用，其余模块照常工作。
		if logger != nil {
			logger.Printf("level=error event=cockpit_store_unavailable error=%q", err.Error())
		}
		return nil
	}
	return cockpit.NewService(store, s.cockpitFeed(), cockpitNarrator{gateway: s.agentGateway, usage: s.usageGateway, settings: s.settingsStore}, logger, s.settingsStore)
}

func (s *Server) cockpitFeed() cockpit.Feed {
	var feed cockpit.Feed
	if s.monitor != nil {
		feed.Temperature = func(ctx context.Context) (*cockpit.Temperature, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			rows, meta, snapshotErr := s.monitor.SharedMarketSnapshot(ctx)
			return s.cockpitLive.temperature.resolve(rows, meta, snapshotErr, time.Now())
		}
	}
	if s.marketOverview != nil {
		feed.Billboard = func(ctx context.Context) (*cockpit.BillboardView, error) {
			// Match the market overview's default date and 100-row cache key.
			items, meta, err := loadMarketOverview(ctx, s.marketSnapshots, "billboard::100", func(ctx context.Context) ([]foundation.MarketBillboardItem, foundation.SourceMeta, error) {
				return s.marketOverview.MarketBillboard(ctx, "", 100)
			})
			if err != nil {
				return nil, err
			}
			view := &cockpit.BillboardView{Items: items, Meta: meta}
			if len(items) == 0 {
				return view, errors.New("龙虎榜暂无已发布记录，不能视为当日无上榜股票")
			}
			if meta.Stale || meta.CarryForward {
				return view, errors.New("龙虎榜使用缓存或延续数据，请按来源交易日期解读")
			}
			return view, nil
		}
		feed.Overseas = func(ctx context.Context) ([]cockpit.IndexQuote, error) {
			items, _, err := s.marketOverview.MarketIndexes(ctx, "global")
			if err != nil {
				return nil, err
			}
			return cockpitIndexQuotes(items, false), nil
		}
		feed.CNIndexes = func(ctx context.Context) ([]cockpit.IndexQuote, error) {
			items, _, err := s.marketOverview.MarketIndexes(ctx, "core")
			if err != nil {
				return nil, err
			}
			return cockpitIndexQuotes(items, true), nil
		}
		feed.Industry = func(ctx context.Context) ([]cockpit.FlowItem, error) {
			// 与概念侧同理：limit 截太小会把净流出的行业挡在样本外，取接口上限。
			rows, _, err := s.marketOverview.MarketFundFlows(ctx, "industry", "net", 200)
			if err != nil {
				return nil, err
			}
			items := make([]cockpit.FlowItem, 0, len(rows))
			for _, row := range rows {
				items = append(items, cockpit.FlowItem{Name: row.Name, NetInflow: row.NetInflow, ChangePercent: row.ChangePercent})
			}
			return items, nil
		}
		if provider, ok := s.marketOverview.(SectorFlowProvider); ok {
			feed.Industry = func(ctx context.Context) ([]cockpit.FlowItem, error) {
				// 与概念侧统一主力资金口径，取完整行业榜，保留净流出尾部。
				rows, _, err := provider.SectorFlowRanking(ctx, "industry", 600)
				if err != nil {
					return nil, err
				}
				items := make([]cockpit.FlowItem, 0, len(rows))
				for _, row := range rows {
					items = append(items, cockpit.FlowItem{Name: row.Name, NetInflow: row.MainNetInflow, ChangePercent: row.ChangePercent})
				}
				return items, nil
			}
			feed.Concepts = func(ctx context.Context) ([]cockpit.FlowItem, error) {
				// 概念板块约 516 个，正流入的常超过 200 个；limit 截小了榜单尾部
				// 的净流出板块根本进不来，龙卷风图永远只有半边。上游 bkzj 榜单
				// 本身就是全量抓取后本地截断，放大 limit 不增加上游请求量，
				// 直接取榜单上限 600，保证流入头部与流出尾部都在样本里。
				rows, _, err := provider.SectorFlowRanking(ctx, "concept", 600)
				if err != nil {
					return nil, err
				}
				items := make([]cockpit.FlowItem, 0, len(rows))
				for _, row := range rows {
					items = append(items, cockpit.FlowItem{Name: row.Name, NetInflow: row.MainNetInflow, ChangePercent: row.ChangePercent})
				}
				return items, nil
			}
		}
	}
	if s.newsProvider != nil {
		feed.News = func(ctx context.Context) ([]cockpit.NewsLine, error) {
			// 上游仍为同一个快讯入口，仅保留它实际返回的更多样本供盘前筛选。
			items, err := s.newsProvider.LatestNews(ctx, 50)
			if err != nil {
				return nil, err
			}
			lines := make([]cockpit.NewsLine, 0, len(items))
			for _, item := range items {
				line := cockpit.NewsLine{Title: item.Title, Content: item.Content, Source: item.Meta.Source, URL: item.URL, Tags: append([]string(nil), item.Tags...)}
				if !item.PublishedAt.IsZero() {
					line.PublishedAt = item.PublishedAt.In(foundation.AStockLocation).Format("15:04")
					line.PublishedDate = item.PublishedAt.In(foundation.AStockLocation).Format("2006-01-02")
				}
				lines = append(lines, line)
			}
			return lines, nil
		}
	}
	if s.marketEmotion != nil {
		feed.Emotion = func(ctx context.Context) (*cockpit.Emotion, error) {
			history, err := s.marketEmotion.load(ctx)
			if err != nil {
				return nil, err
			}
			if history.Latest == nil {
				return nil, errors.New("暂无情绪历史")
			}
			return cockpitEmotion(history.Latest), nil
		}
	}
	if s.marketEmotion != nil && s.limitUpSnapshots != nil && s.limitUpProvider != nil {
		feed.LimitUp = func(ctx context.Context) (*cockpit.LimitUpView, error) {
			ladder, err := s.limitUpSnapshots.load(ctx, s.limitUpProvider, s.stockConcepts, s.realtimeProvider)
			if err != nil {
				return nil, err
			}
			return cockpitLimitUp(ladder), nil
		}
		feed.Intraday = func(ctx context.Context) (*cockpit.IntradayView, error) {
			ladder, err := s.limitUpSnapshots.load(ctx, s.limitUpProvider, s.stockConcepts, s.realtimeProvider)
			if err != nil {
				return nil, err
			}
			history, err := s.marketEmotion.load(ctx)
			if err != nil {
				return nil, err
			}
			snapshot := buildMarketEmotionIntraday(ladder, history.Latest)
			// 炸板/跌停池只对「今天」有意义；收盘正式分已生成后不再重复取池。
			// 取不到时快照照常返回，评分自动跳过相关因子，不把缺失当成 0。
			dailyReady := history.Latest != nil && history.Latest.TradeDate == ladder.Current.TradeDate
			if ladder.Current.TradeDate != "" && ladder.SessionStatus != "最近交易日" && !dailyReady {
				pools, poolErr := s.marketEmotion.loadIntradayPools(ctx, ladder.Current.TradeDate)
				if poolErr != nil {
					log.Printf("cockpit intraday pools %s: %v", ladder.Current.TradeDate, poolErr)
				}
				snapshot = applyIntradayPools(snapshot, pools, poolErr == nil)
			} else {
				snapshot = applyIntradayPools(snapshot, marketEmotionSidePools{}, false)
			}
			return cockpitIntraday(snapshot), nil
		}
	}
	return feed
}

// omittedOverseasCodes / Names 是产品上不进入巡查的欧洲指数（英国富时100、德国DAX30、法国CAC40）。
// 三者收盘时间与 A 股交易时段错开，盘中看到的是隔夜旧值，留在海外板块只会稀释真正有效的指数，
// 因此采集端就不返回，AI 叙述也不会引用。不同上游给的代码不一致（FTSE/UKX），用名称兜底。
var omittedOverseasCodes = map[string]bool{"FTSE": true, "UKX": true, "GDAXI": true, "DAX": true, "FCHI": true, "CAC": true}

var omittedOverseasNames = map[string]bool{"英国富时100": true, "富时100": true, "德国DAX30": true, "德国DAX": true, "法国CAC40": true, "法国CAC": true}

// cockpitIndexQuotes 按市场拆分：A 股指数只保留 CN，海外指数排除 CN。
// 上游的 global/core 范围会同时返回两类指数，不拆分就会把 A 股混进海外板块。
func cockpitIndexQuotes(items []foundation.MarketIndexSnapshot, mainland bool) []cockpit.IndexQuote {
	quotes := make([]cockpit.IndexQuote, 0, len(items))
	for _, item := range items {
		if (item.Market == "CN") != mainland {
			continue
		}
		if !mainland && (omittedOverseasCodes[strings.ToUpper(strings.TrimSpace(item.Code))] || omittedOverseasNames[strings.TrimSpace(item.Name)]) {
			continue
		}
		quote := cockpit.IndexQuote{Name: item.Name, Code: item.Code, Price: item.Price, ChangePercent: item.ChangePercent, Market: item.Market, Status: item.Status}
		if !item.TradeTime.IsZero() {
			quote.TradeTime = item.TradeTime.In(foundation.AStockLocation).Format("2006-01-02 15:04")
		}
		quotes = append(quotes, quote)
	}
	return quotes
}

func cockpitEmotion(point *marketemotion.Snapshot) *cockpit.Emotion {
	return &cockpit.Emotion{
		TradeDate:      point.TradeDate,
		Score:          point.EmotionScore,
		Phase:          point.Phase,
		LimitUp:        point.Raw.LimitUpCount,
		LimitDown:      point.Raw.LimitDownCount,
		Broken:         point.Raw.BrokenCount,
		FinalBreakRate: point.Raw.FinalBreakRate,
		MaxStreak:      point.Raw.MaxStreak,
		FirstBoard:     point.Raw.FirstBoardCount,
		Scores: cockpit.Scores{
			Heat:      point.Scores.Heat,
			Profit:    point.Scores.Profit,
			Structure: point.Scores.Structure,
			Total:     point.Scores.Total,
		},
	}
}

func cockpitIntraday(snapshot marketemotion.IntradaySnapshot) *cockpit.IntradayView {
	return &cockpit.IntradayView{
		TradeDate:             snapshot.TradeDate,
		SessionStatus:         snapshot.SessionStatus,
		Status:                snapshot.Status,
		Breadth:               snapshot.Breadth,
		Summary:               snapshot.Summary,
		RiskScore:             snapshot.RiskScore,
		LimitUp:               snapshot.Metrics.LimitUpCount,
		MaxStreak:             snapshot.Metrics.CurrentMaxStreak,
		PreviousMaxStreak:     snapshot.Metrics.PreviousMaxStreak,
		HighDownRate:          snapshot.Metrics.HighDownRate,
		HighWeakRate:          snapshot.Metrics.HighWeakRate,
		Broken:                snapshot.Metrics.BrokenCount,
		LimitDown:             snapshot.Metrics.LimitDownCount,
		SealRate:              snapshot.SealRate,
		PreviousLimitUpReturn: snapshot.Metrics.PreviousLimitUpReturn,
		PoolAvailable:         snapshot.Metrics.PoolAvailable,
		ScoreAvailable:        snapshot.ScoreAvailable,
		Scores: cockpit.Scores{
			Heat:      snapshot.Scores.Heat,
			Profit:    snapshot.Scores.Profit,
			Structure: snapshot.Scores.Structure,
			Total:     snapshot.Scores.Total,
		},
	}
}

func cockpitLimitUp(ladder limitUpLadderData) *cockpit.LimitUpView {
	return &cockpit.LimitUpView{
		TradeDate:     ladder.Current.TradeDate,
		SessionStatus: ladder.SessionStatus,
		LimitUp:       ladder.Current.LimitUpCount,
		BoardCount:    ladder.Current.BoardCount,
		FirstBoard:    ladder.Current.FirstBoardCount,
		MaxStreak:     ladder.Current.MaxStreak,
		ReopenedCount: ladder.Current.ReopenedCount,
	}
}

func (s *Server) cockpitStatus(w http.ResponseWriter, r *http.Request) {
	if s.cockpit == nil {
		writeError(w, http.StatusServiceUnavailable, "驾驶舱巡查服务不可用")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": s.cockpit.Status()})
}

func (s *Server) cockpitAutoPatrolUpdate(w http.ResponseWriter, r *http.Request) {
	if s.cockpit == nil {
		writeError(w, http.StatusServiceUnavailable, "驾驶舱巡查服务不可用")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<10)
	var request struct {
		Enabled         *bool `json:"enabled"`
		IntervalMinutes *int  `json:"interval_minutes"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "无效的自动巡查设置")
		return
	}
	if err := ensureJSONEOF(decoder); err != nil || (request.Enabled == nil && request.IntervalMinutes == nil) {
		writeError(w, http.StatusBadRequest, "请提供自动巡查开关或时间间隔")
		return
	}
	if err := s.cockpit.UpdateAutoPatrol(request.Enabled, request.IntervalMinutes); err != nil {
		if errors.Is(err, cockpit.ErrInvalidPatrolInterval) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "保存自动巡查设置失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": s.cockpit.Status()})
}

func (s *Server) cockpitBriefs(w http.ResponseWriter, r *http.Request) {
	if s.cockpit == nil {
		writeError(w, http.StatusServiceUnavailable, "驾驶舱巡查服务不可用")
		return
	}
	phase := cockpit.Phase(strings.TrimSpace(r.URL.Query().Get("phase")))
	if phase != "" && phase != cockpit.PhasePreOpen && phase != cockpit.PhaseIntraday && phase != cockpit.PhasePostClose {
		writeError(w, http.StatusBadRequest, "phase 必须是 pre_open、intraday 或 post_close")
		return
	}
	limit := 30
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 100 {
			writeError(w, http.StatusBadRequest, "limit 必须在 1 到 100 之间")
			return
		}
		limit = parsed
	}
	briefs := s.cockpit.Store().List(phase, limit)
	history := s.cockpit.Store().List("", 0)
	for i := range briefs {
		briefs[i] = revalidateCockpitBrief(briefs[i], history)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": briefs})
}

// cockpitFacts 返回此刻采集到的事实，供驾驶舱固定模块实时刷新。
// 与巡查共用同一套 Feed：单个数据源失败只写进 sources，其余模块照常返回可查数据。
func (s *Server) cockpitFacts(w http.ResponseWriter, r *http.Request) {
	if s.cockpit == nil {
		writeError(w, http.StatusServiceUnavailable, "驾驶舱巡查服务不可用")
		return
	}
	now := time.Now()
	state := cockpit.PhaseAt(now)
	live := &s.cockpitLive
	live.mu.Lock()
	defer live.mu.Unlock()
	temperatureExpired := false
	for _, source := range live.facts.Sources {
		if source.Name == "市场温度" && !source.OK && live.facts.Temperature != nil && !usableCockpitTemperatureCache(live.facts.Temperature, now) {
			temperatureExpired = true
			break
		}
	}
	if !live.at.IsZero() && live.phase == state.Phase && now.Sub(live.at) < cockpitFactsTTL && !temperatureExpired {
		writeJSON(w, http.StatusOK, cockpitFactsPayload(state, live.at, live.facts))
		return
	}
	// 用后台上下文采集：客户端中途断开不应把半份结果写进缓存。
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	if !live.seeded {
		// 首次采集前先从持久化的巡查记录回种兜底数据，覆盖服务重启后的空窗。
		live.carry = cockpit.SeedCarryFromBriefs(s.cockpit.Store().List("", 40))
		live.seeded = true
	}
	facts := cockpit.CarryOverBoards(live.carry, cockpit.CollectFacts(ctx, state.Phase, s.cockpitFeed()))
	live.carry = facts
	live.at, live.phase, live.facts = time.Now(), state.Phase, facts
	writeJSON(w, http.StatusOK, cockpitFactsPayload(state, live.at, facts))
}

func cockpitFactsPayload(state cockpit.State, collectedAt time.Time, facts cockpit.Facts) map[string]any {
	return map[string]any{"data": map[string]any{
		"phase":        state.Phase,
		"session_date": state.SessionDate,
		"trading_day":  state.TradingDay,
		"collected_at": collectedAt.In(foundation.AStockLocation).Format(time.RFC3339),
		"facts":        facts,
	}}
}

func (s *Server) cockpitBrief(w http.ResponseWriter, r *http.Request) {
	if s.cockpit == nil {
		writeError(w, http.StatusServiceUnavailable, "驾驶舱巡查服务不可用")
		return
	}
	brief, ok := s.cockpit.Store().Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "巡查记录不存在")
		return
	}
	brief = revalidateCockpitBrief(brief, s.cockpit.Store().List("", 0))
	writeJSON(w, http.StatusOK, map[string]any{"data": brief})
}

// Validate a returned copy of historical facts without rewriting the saved record.
func revalidateCockpitBrief(brief cockpit.Brief, history []cockpit.Brief) cockpit.Brief {
	if brief.NarrativeStatus != "ready" || strings.TrimSpace(brief.Narrative) == "" {
		return brief
	}
	facts := []cockpit.Facts{brief.Facts}
	if brief.Phase == cockpit.PhaseIntraday && !brief.StartedAt.IsZero() {
		var previous *cockpit.Brief
		for i := range history {
			candidate := &history[i]
			if candidate.ID == brief.ID || candidate.Phase != brief.Phase || candidate.SessionDate != brief.SessionDate || candidate.Status != "ready" || candidate.StartedAt.IsZero() || !candidate.StartedAt.Before(brief.StartedAt) {
				continue
			}
			if previous == nil || candidate.StartedAt.After(previous.StartedAt) {
				previous = candidate
			}
		}
		if previous != nil {
			facts = append(facts, previous.Facts)
		}
	}
	// 仅移除已确认的中性基准误报；保留其他旧标记，不修改 Store 内切片。
	numbers := make([]string, 0, len(brief.UnverifiedNumbers))
	for _, number := range brief.UnverifiedNumbers {
		if !cockpit.NarrativeNumberIsTemperatureReference(brief.Narrative, number) {
			numbers = append(numbers, number)
		}
	}
	seen := make(map[string]bool, len(numbers))
	for _, number := range numbers {
		seen[number] = true
	}
	for _, number := range cockpit.VerifyNarrativeAgainst(brief.Narrative, facts...) {
		if !seen[number] {
			numbers = append(numbers, number)
			seen[number] = true
		}
	}
	brief.UnverifiedNumbers = numbers
	return brief
}

func (s *Server) cockpitRun(w http.ResponseWriter, r *http.Request) {
	if s.cockpit == nil {
		writeError(w, http.StatusServiceUnavailable, "驾驶舱巡查服务不可用")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<10)
	var request struct {
		Phase string `json:"phase"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "无效的巡查请求")
		return
	}
	if err := ensureJSONEOF(decoder); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	phase := cockpit.Phase(strings.TrimSpace(request.Phase))
	if phase != cockpit.PhasePreOpen && phase != cockpit.PhaseIntraday && phase != cockpit.PhasePostClose {
		writeError(w, http.StatusBadRequest, "phase 必须是 pre_open、intraday 或 post_close")
		return
	}
	brief, err := s.cockpit.RunManual(phase)
	if errors.Is(err, cockpit.ErrBusy) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "启动巡查失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"data": brief})
}

// RunCockpitPatrol 按 30 秒周期检查计划时点；巡查本身在后台执行，调度循环不会被阻塞。
func (s *Server) RunCockpitPatrol(ctx context.Context) {
	if s.cockpit == nil {
		return
	}
	s.logSchedulerLifecycle(ctx, "cockpit", "patrol", func() {
		ticker := time.NewTicker(cockpitPatrolInterval)
		defer ticker.Stop()
		s.cockpit.Tick()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.cockpit.Tick()
			}
		}
	})
}
