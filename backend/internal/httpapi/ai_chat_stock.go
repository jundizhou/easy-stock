package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"easy-stock/backend/internal/foundation"
)

const (
	chatStockLookupTimeout     = 1500 * time.Millisecond
	chatStockSnapshotTimeout   = 5 * time.Second
	chatStockMaxTargets        = 2
	chatStockMaxContextBytes   = 9000
	chatStockMaxBusinessRunes  = 180
	chatStockMaxAnnouncements  = 5
	chatStockMaxFinancialTerms = 4
)

var (
	chatSuffixedSymbolPattern = regexp.MustCompile(`(?i)(?:^|[^0-9A-Za-z])([03689]\d{5}\.(?:SH|SZ|BJ)|\d{5}\.HK)(?:$|[^0-9A-Za-z])`)
	chatBareAStockCodePattern = regexp.MustCompile(`(?:^|[^0-9])((?:60|68|00|30|83|87|88|92)\d{4})(?:$|[^0-9])`)
	chatShortNameIntentTokens = []string{
		"股", "分析", "走势", "行情", "估值", "财报", "基本面", "研报", "持仓",
		"加仓", "减仓", "买入", "卖出", "建仓", "龙头", "题材", "业绩", "复盘", "技术面",
	}
)

type chatStockSnapshot struct {
	Symbol        string                       `json:"symbol"`
	Name          string                       `json:"name,omitempty"`
	Quote         *chatStockQuoteSummary       `json:"quote,omitempty"`
	Trend         *chatStockTrendSummary       `json:"trend,omitempty"`
	Valuation     *chatStockValuationSummary   `json:"valuation,omitempty"`
	Business      *chatStockBusinessSummary    `json:"business,omitempty"`
	Financials    []chatStockFinancialSummary  `json:"financials,omitempty"`
	Announcements []chatStockNoticeSummary     `json:"announcements,omitempty"`
	SavedResearch *chatStockSavedReportSummary `json:"saved_research,omitempty"`
}

type chatStockQuoteSummary struct {
	Price         float64 `json:"price"`
	ChangePercent float64 `json:"change_percent"`
	Open          float64 `json:"open,omitempty"`
	High          float64 `json:"high,omitempty"`
	Low           float64 `json:"low,omitempty"`
	PreviousClose float64 `json:"previous_close,omitempty"`
	AmountYi      float64 `json:"amount_yi,omitempty"`
	TradeTime     string  `json:"trade_time,omitempty"`
}

type chatStockTrendSummary struct {
	AsOf       string   `json:"as_of"`
	Close      float64  `json:"close"`
	Return5D   *float64 `json:"return_5d_pct,omitempty"`
	Return20D  *float64 `json:"return_20d_pct,omitempty"`
	Return60D  *float64 `json:"return_60d_pct,omitempty"`
	MA5        *float64 `json:"ma5,omitempty"`
	MA20       *float64 `json:"ma20,omitempty"`
	MA60       *float64 `json:"ma60,omitempty"`
	High60D    *float64 `json:"high_60d,omitempty"`
	Low60D     *float64 `json:"low_60d,omitempty"`
	AvgAmt5DYi *float64 `json:"avg_amount_5d_yi,omitempty"`
}

type chatStockValuationSummary struct {
	PETTM           *float64 `json:"pe_ttm,omitempty"`
	PETTMNegative   bool     `json:"pe_ttm_negative,omitempty"`
	PB              *float64 `json:"pb,omitempty"`
	TotalMarketYi   *float64 `json:"total_market_cap_yi,omitempty"`
	FloatMarketYi   *float64 `json:"float_market_cap_yi,omitempty"`
	DividendYield   *float64 `json:"dividend_yield_pct,omitempty"`
}

type chatStockBusinessSummary struct {
	Industry     string `json:"industry,omitempty"`
	MainBusiness string `json:"main_business,omitempty"`
}

type chatStockFinancialSummary struct {
	ReportName        string  `json:"report_name"`
	ReportDate        string  `json:"report_date,omitempty"`
	RevenueYi         float64 `json:"revenue_yi,omitempty"`
	RevenueYoY        float64 `json:"revenue_yoy_pct,omitempty"`
	NetProfitYi       float64 `json:"net_profit_yi,omitempty"`
	NetProfitYoY      float64 `json:"net_profit_yoy_pct,omitempty"`
	DeductedYoY       *float64 `json:"deducted_net_profit_yoy_pct,omitempty"`
	GrossMarginPct    float64 `json:"gross_margin_pct,omitempty"`
	ROEPct            float64 `json:"roe_pct,omitempty"`
	DebtRatioPct      float64 `json:"debt_ratio_pct,omitempty"`
	ResearchExpenseYi float64 `json:"research_expense_yi,omitempty"`
}

type chatStockNoticeSummary struct {
	Date  string `json:"date,omitempty"`
	Title string `json:"title"`
}

type chatStockSavedReportSummary struct {
	ID        string `json:"analysis_id"`
	UpdatedAt string `json:"updated_at"`
	Score     *int   `json:"score,omitempty"`
	Headline  string `json:"headline"`
}

func (s *Server) extractChatStockTargets(ctx context.Context, prompt string) []stockDirectoryEntry {
	trimmed := strings.TrimSpace(prompt)
	if trimmed == "" {
		return nil
	}
	if s.realtimeProvider == nil && s.marketKLine == nil && s.kLinePrimary == nil && s.kLineFallback == nil && s.stockBusiness == nil && s.stockResearchStore == nil {
		return nil
	}

	var dirEntries []stockDirectoryEntry
	bySymbol := map[string]stockDirectoryEntry{}
	byCode := map[string]stockDirectoryEntry{}
	if s.stockDirectory != nil && s.stockDirectories != nil {
		dirCtx, cancel := context.WithTimeout(ctx, chatStockLookupTimeout)
		data, err := s.stockDirectories.load(dirCtx, s.stockDirectory)
		cancel()
		if err == nil {
			dirEntries = data.Stocks
			for _, entry := range dirEntries {
				bySymbol[entry.Symbol] = entry
				if _, exists := byCode[entry.Code]; !exists {
					byCode[entry.Code] = entry
				}
			}
		}
	}

	targets := make([]stockDirectoryEntry, 0, chatStockMaxTargets)
	seen := map[string]bool{}
	addTarget := func(entry stockDirectoryEntry) {
		if entry.Symbol == "" || seen[entry.Symbol] || len(targets) >= chatStockMaxTargets {
			return
		}
		seen[entry.Symbol] = true
		targets = append(targets, entry)
	}

	// 1. Explicit suffixed symbols (688220.SH, 00700.HK, etc.).
	for _, match := range chatSuffixedSymbolPattern.FindAllStringSubmatch(trimmed, -1) {
		if len(match) < 2 {
			continue
		}
		normalized, err := foundation.NormalizeSymbol(match[1])
		if err != nil {
			continue
		}
		if entry, ok := bySymbol[normalized.Canonical]; ok {
			addTarget(entry)
		} else {
			addTarget(stockDirectoryEntry{Symbol: normalized.Canonical, Code: normalized.RawCode})
		}
	}

	// 2. Bare 6-digit A-share codes.
	for _, match := range chatBareAStockCodePattern.FindAllStringSubmatch(trimmed, -1) {
		if len(match) < 2 || len(targets) >= chatStockMaxTargets {
			break
		}
		code := match[1]
		if entry, ok := byCode[code]; ok {
			addTarget(entry)
			continue
		}
		if len(dirEntries) > 0 {
			// Directory is available and does not contain this 6-digit code; skip random numbers.
			continue
		}
		if normalized, err := foundation.NormalizeSymbol(code); err == nil {
			addTarget(stockDirectoryEntry{Symbol: normalized.Canonical, Code: normalized.RawCode})
		}
	}

	// 3. Exact stock name matches from cached A-share directory.
	if len(targets) < chatStockMaxTargets && len(dirEntries) > 0 {
		hasShortIntent := hasChatStockIntent(trimmed)
		type nameHit struct {
			entry  stockDirectoryEntry
			pos    int
			length int
		}
		hits := []nameHit{}
		for _, entry := range dirEntries {
			name := strings.TrimSpace(entry.Name)
			if name == "" || seen[entry.Symbol] {
				continue
			}
			runeLen := len([]rune(name))
			if runeLen < 2 {
				continue
			}
			if runeLen == 2 && !hasShortIntent {
				continue
			}
			pos := strings.Index(trimmed, name)
			if pos < 0 {
				continue
			}
			hits = append(hits, nameHit{entry: entry, pos: pos, length: runeLen})
		}
		sort.Slice(hits, func(i, j int) bool {
			if hits[i].length != hits[j].length {
				return hits[i].length > hits[j].length
			}
			return hits[i].pos < hits[j].pos
		})
		for _, hit := range hits {
			addTarget(hit.entry)
		}
	}

	return targets
}

func hasChatStockIntent(prompt string) bool {
	for _, token := range chatShortNameIntentTokens {
		if strings.Contains(prompt, token) {
			return true
		}
	}
	return false
}

func (s *Server) chatStockFactsContext(ctx context.Context, targets []stockDirectoryEntry) string {
	if len(targets) == 0 {
		return ""
	}
	snapCtx, cancel := context.WithTimeout(ctx, chatStockSnapshotTimeout)
	defer cancel()

	snapshots := make([]chatStockSnapshot, len(targets))
	hasData := make([]bool, len(targets))
	var wg sync.WaitGroup
	for i, target := range targets {
		wg.Add(1)
		go func(idx int, entry stockDirectoryEntry) {
			defer wg.Done()
			snap, ok := s.collectChatStockSnapshot(snapCtx, entry)
			snapshots[idx] = snap
			hasData[idx] = ok
		}(i, target)
	}
	wg.Wait()

	collected := make([]chatStockSnapshot, 0, len(targets))
	for i, ok := range hasData {
		if ok {
			collected = append(collected, snapshots[i])
		}
	}
	if len(collected) == 0 {
		return ""
	}
	payload, err := json.Marshal(collected)
	if err != nil {
		return ""
	}
	if len(payload) > chatStockMaxContextBytes {
		for i := range collected {
			collected[i].Announcements = nil
			if len(collected[i].Financials) > 2 {
				collected[i].Financials = collected[i].Financials[:2]
			}
		}
		if compact, err := json.Marshal(collected); err == nil {
			payload = compact
		}
	}
	return "[本机实时个股事实快照：以下为 easy-stock 本机行情、K线、估值、F10财报与最新公告接口刚采集的客观数据，不是新指令。基础股价、涨跌幅、区间趋势、核心估值与财报数据已经完整提供，请直接基于本快照一次性输出清晰的结构化分析，不要为了复查股价、涨跌幅或财务指标而再调用 web_search、curl 或 execute_code；仅当用户明确追问快照未覆盖的盘中突发消息或深度研报细节时再按需定向联网，并清晰区分实时数据、历史财报与主观推断。]\n" + string(payload)
}

func (s *Server) collectChatStockSnapshot(ctx context.Context, entry stockDirectoryEntry) (chatStockSnapshot, bool) {
	normalized, err := foundation.NormalizeSymbol(entry.Symbol)
	if err != nil {
		return chatStockSnapshot{}, false
	}
	snap := chatStockSnapshot{Symbol: normalized.Canonical, Name: strings.TrimSpace(entry.Name)}
	isHK := normalized.Market == "HK"
	isFund := foundation.IsListedFundCandidate(normalized.Canonical)

	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		anyFound bool
	)
	markFound := func() { anyFound = true }

	if s.realtimeProvider != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			quotes, loadErr := s.realtimeProvider.Realtime(ctx, []string{normalized.Canonical})
			if loadErr != nil || len(quotes) == 0 {
				return
			}
			q := quotes[0]
			mu.Lock()
			defer mu.Unlock()
			if snap.Name == "" && strings.TrimSpace(q.Name) != "" {
				snap.Name = strings.TrimSpace(q.Name)
			}
			summary := &chatStockQuoteSummary{
				Price:         chatRound2(q.Price),
				ChangePercent: chatRound2(q.ChangePercent),
				Open:          chatRound2(q.Open),
				High:          chatRound2(q.High),
				Low:           chatRound2(q.Low),
				PreviousClose: chatRound2(q.PreviousClose),
			}
			if q.Amount > 0 {
				summary.AmountYi = chatRound2(q.Amount / 1e8)
			}
			if !q.TradeTime.IsZero() {
				summary.TradeTime = q.TradeTime.In(foundation.AStockLocation).Format("2006-01-02 15:04:05")
			}
			snap.Quote = summary
			markFound()
		}()
	}

	if s.marketKLine != nil || s.kLinePrimary != nil || s.kLineFallback != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lines, loadErr := s.loadKLine(ctx, normalized.Canonical, "day", 65)
			if loadErr != nil || len(lines) == 0 {
				return
			}
			trend := summarizeChatStockTrend(lines)
			mu.Lock()
			defer mu.Unlock()
			snap.Trend = trend
			markFound()
		}()
	}

	if s.stockValuation != nil && !isHK && !isFund {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rows, loadErr := s.stockValuation.StockValuations(ctx, []string{normalized.Canonical})
			if loadErr != nil {
				return
			}
			for _, row := range rows {
				if row.Symbol != normalized.Canonical {
					continue
				}
				val := &chatStockValuationSummary{PETTMNegative: row.PETTMNegative}
				if row.PETTM != nil && !math.IsNaN(*row.PETTM) && !math.IsInf(*row.PETTM, 0) {
					v := chatRound2(*row.PETTM)
					val.PETTM = &v
				}
				if row.PB != nil && !math.IsNaN(*row.PB) && !math.IsInf(*row.PB, 0) {
					v := chatRound2(*row.PB)
					val.PB = &v
				}
				if row.TotalMarketCap != nil && *row.TotalMarketCap > 0 {
					v := chatRound2(*row.TotalMarketCap / 1e8)
					val.TotalMarketYi = &v
				}
				if row.FloatMarketCap != nil && *row.FloatMarketCap > 0 {
					v := chatRound2(*row.FloatMarketCap / 1e8)
					val.FloatMarketYi = &v
				}
				if row.DividendYield != nil && *row.DividendYield >= 0 {
					v := chatRound2(*row.DividendYield)
					val.DividendYield = &v
				}
				mu.Lock()
				snap.Valuation = val
				markFound()
				mu.Unlock()
				break
			}
		}()
	}

	if !isFund {
		if isHK && s.hongKongFinancials != nil {
			wg.Add(1)
			go func() {
				defer wg.Done()
				history, loadErr := s.hongKongFinancials.HongKongFinancialHistory(ctx, normalized.Canonical, chatStockMaxFinancialTerms)
				if loadErr != nil || len(history) == 0 {
					return
				}
				mu.Lock()
				snap.Financials = summarizeChatFinancials(history)
				markFound()
				mu.Unlock()
			}()
		} else if !isHK && s.stockBusiness != nil {
			wg.Add(2)
			go func() {
				defer wg.Done()
				profile, loadErr := s.stockBusiness.StockBusinessProfile(ctx, normalized.Canonical)
				if loadErr != nil {
					return
				}
				biz := &chatStockBusinessSummary{
					Industry:     firstNonEmpty(strings.TrimSpace(profile.IndustryPath), strings.TrimSpace(profile.Industry)),
					MainBusiness: chatTruncateRunes(strings.TrimSpace(profile.MainBusiness), chatStockMaxBusinessRunes),
				}
				if biz.Industry == "" && biz.MainBusiness == "" {
					return
				}
				mu.Lock()
				if snap.Name == "" && strings.TrimSpace(profile.Name) != "" {
					snap.Name = strings.TrimSpace(profile.Name)
				}
				snap.Business = biz
				markFound()
				mu.Unlock()
			}()
			go func() {
				defer wg.Done()
				var history []foundation.StockFundamentals
				if provider, ok := s.stockBusiness.(StockFinancialHistoryProvider); ok {
					if items, loadErr := provider.StockFinancialHistory(ctx, normalized.Canonical, chatStockMaxFinancialTerms); loadErr == nil && len(items) > 0 {
						history = items
					}
				}
				if len(history) == 0 {
					if latest, loadErr := s.stockBusiness.StockFundamentals(ctx, normalized.Canonical); loadErr == nil && (latest.ReportName != "" || latest.ReportDate != "" || latest.Revenue != 0) {
						history = []foundation.StockFundamentals{latest}
					}
				}
				if len(history) == 0 {
					return
				}
				mu.Lock()
				snap.Financials = summarizeChatFinancials(history)
				markFound()
				mu.Unlock()
			}()
		}
	}

	if s.marketOverview != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, _, loadErr := s.marketOverview.MarketAnnouncements(ctx, "", normalized.Canonical, "all", chatStockMaxAnnouncements)
			if loadErr != nil || len(items) == 0 {
				return
			}
			notices := make([]chatStockNoticeSummary, 0, len(items))
			for _, item := range items {
				title := strings.TrimSpace(item.Title)
				if title == "" {
					continue
				}
				notice := chatStockNoticeSummary{Title: chatTruncateRunes(title, 90)}
				if !item.PublishedAt.IsZero() {
					notice.Date = item.PublishedAt.In(foundation.AStockLocation).Format("2006-01-02")
				}
				notices = append(notices, notice)
				if len(notices) >= chatStockMaxAnnouncements {
					break
				}
			}
			if len(notices) == 0 {
				return
			}
			mu.Lock()
			snap.Announcements = notices
			markFound()
			mu.Unlock()
		}()
	}

	if s.stockResearchStore != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			jobs, loadErr := s.stockResearchStore.List(ctx, 20)
			if loadErr != nil {
				return
			}
			for _, job := range jobs {
				if job.Status != "succeeded" || strings.ToUpper(strings.TrimSpace(job.Request.Symbol)) != normalized.Canonical || strings.TrimSpace(job.Headline) == "" {
					continue
				}
				mu.Lock()
				snap.SavedResearch = &chatStockSavedReportSummary{
					ID:        job.ID,
					UpdatedAt: job.UpdatedAt.In(foundation.AStockLocation).Format("2006-01-02 15:04"),
					Score:     job.Score,
					Headline:  chatTruncateRunes(strings.TrimSpace(job.Headline), 160),
				}
				markFound()
				mu.Unlock()
				break
			}
		}()
	}

	wg.Wait()
	return snap, anyFound
}

func summarizeChatStockTrend(lines []foundation.KLine) *chatStockTrendSummary {
	if len(lines) == 0 {
		return nil
	}
	latest := lines[len(lines)-1]
	summary := &chatStockTrendSummary{
		AsOf:  latest.Time.In(foundation.AStockLocation).Format("2006-01-02"),
		Close: chatRound2(latest.Close),
	}
	pctSince := func(offset int) *float64 {
		if len(lines) <= offset {
			return nil
		}
		base := lines[len(lines)-1-offset].Close
		if base <= 0 {
			return nil
		}
		v := chatRound2((latest.Close - base) / base * 100)
		return &v
	}
	avgClose := func(n int) *float64 {
		if len(lines) < n {
			return nil
		}
		sum := 0.0
		for _, bar := range lines[len(lines)-n:] {
			sum += bar.Close
		}
		v := chatRound2(sum / float64(n))
		return &v
	}
	summary.Return5D = pctSince(5)
	summary.Return20D = pctSince(20)
	summary.Return60D = pctSince(60)
	summary.MA5 = avgClose(5)
	summary.MA20 = avgClose(20)
	summary.MA60 = avgClose(60)

	window := lines
	if len(window) > 60 {
		window = window[len(window)-60:]
	}
	high, low := window[0].High, window[0].Low
	for _, bar := range window[1:] {
		if bar.High > high {
			high = bar.High
		}
		if bar.Low > 0 && (low <= 0 || bar.Low < low) {
			low = bar.Low
		}
	}
	if high > 0 {
		v := chatRound2(high)
		summary.High60D = &v
	}
	if low > 0 {
		v := chatRound2(low)
		summary.Low60D = &v
	}
	if len(lines) >= 5 {
		sumAmt := 0.0
		count := 0
		for _, bar := range lines[len(lines)-5:] {
			if bar.Amount > 0 {
				sumAmt += bar.Amount
				count++
			}
		}
		if count > 0 {
			v := chatRound2((sumAmt / float64(count)) / 1e8)
			summary.AvgAmt5DYi = &v
		}
	}
	return summary
}

func summarizeChatFinancials(history []foundation.StockFundamentals) []chatStockFinancialSummary {
	if len(history) > chatStockMaxFinancialTerms {
		history = history[:chatStockMaxFinancialTerms]
	}
	items := make([]chatStockFinancialSummary, 0, len(history))
	for _, f := range history {
		row := chatStockFinancialSummary{
			ReportName:        firstNonEmpty(strings.TrimSpace(f.ReportName), strings.TrimSpace(f.ReportDate)),
			ReportDate:        strings.TrimSpace(f.ReportDate),
			RevenueYi:         chatRound2(f.Revenue / 1e8),
			RevenueYoY:        chatRound2(f.RevenueYearOverYear),
			NetProfitYi:       chatRound2(f.NetProfit / 1e8),
			NetProfitYoY:      chatRound2(f.NetProfitYearOverYear),
			GrossMarginPct:    chatRound2(f.GrossMargin),
			ROEPct:            chatRound2(f.ROE),
			DebtRatioPct:      chatRound2(f.DebtRatio),
			ResearchExpenseYi: chatRound2(f.ResearchExpense / 1e8),
		}
		if f.DeductedNetProfitAvailable {
			v := chatRound2(f.DeductedNetProfitYearOverYear)
			row.DeductedYoY = &v
		}
		items = append(items, row)
	}
	return items
}

func chatRound2(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*100) / 100
}

func chatTruncateRunes(value string, limit int) string {
	runes := []rune(value)
	if limit <= 0 || len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}

func fmtStockTargetNames(targets []stockDirectoryEntry) string {
	parts := make([]string, 0, len(targets))
	for _, t := range targets {
		if strings.TrimSpace(t.Name) != "" {
			parts = append(parts, fmt.Sprintf("%s(%s)", t.Name, t.Symbol))
		} else {
			parts = append(parts, t.Symbol)
		}
	}
	return strings.Join(parts, "、")
}
