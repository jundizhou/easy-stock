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
	"easy-stock/backend/internal/stockanalysis"
)

const (
	chatStockLookupTimeout     = 1500 * time.Millisecond
	chatStockSnapshotTimeout   = 7 * time.Second
	chatStockDetailTimeout     = 4 * time.Second
	chatStockMaxTargets        = 2
	chatStockMaxContextBytes   = 16000
	chatStockMaxBusinessRunes  = 220
	chatStockMaxAnnouncements  = 6
	chatStockMaxReports        = 4
	chatStockMaxFinancialTerms = 4
	chatStockHistoryFetchCount = 8
	chatStockKLineFetchBars    = 250
)

var (
	chatSuffixedSymbolPattern = regexp.MustCompile(`(?i)(?:^|[^0-9A-Za-z])([03689]\d{5}\.(?:SH|SZ|BJ)|\d{5}\.HK)(?:$|[^0-9A-Za-z])`)
	chatBareAStockCodePattern = regexp.MustCompile(`(?:^|[^0-9])((?:60|68|00|30|83|87|88|92)\d{4})(?:$|[^0-9])`)
	chatShortNameIntentTokens = []string{
		"股", "分析", "走势", "行情", "估值", "财报", "基本面", "研报", "持仓",
		"加仓", "减仓", "买入", "卖出", "建仓", "龙头", "题材", "业绩", "复盘", "技术面",
	}
	chatDeepResearchIntentTokens = []string{
		"全面分析", "深度分析", "深度研究", "全面研究", "详细分析", "系统分析", "彻底分析",
		"买方分析", "买方视角", "机构视角", "估值分析", "怎么估值", "估值拆解", "分部估值",
		"sotp", "目标价", "投资价值", "值不值得买", "值不值得投", "能买吗", "基本面分析",
		"写一份研报", "研究报告", "深度研报", "全面评估", "综合分析",
	}
)

type chatStockSnapshot struct {
	Symbol        string                        `json:"symbol"`
	Name          string                        `json:"name,omitempty"`
	Quote         *chatStockQuoteSummary        `json:"quote,omitempty"`
	Trend         *chatStockTrendSummary        `json:"trend,omitempty"`
	Valuation     *chatStockValuationSummary    `json:"valuation,omitempty"`
	Archetype     *chatStockArchetypeSummary    `json:"valuation_archetype,omitempty"`
	Business      *chatStockBusinessSummary     `json:"business,omitempty"`
	Segments      *chatStockSegmentsSummary     `json:"business_segments,omitempty"`
	Quarterly     []chatStockQuarterlySummary   `json:"quarterly_financials,omitempty"`
	Quality       *chatStockQualitySummary      `json:"financial_quality,omitempty"`
	Financials    []chatStockFinancialSummary   `json:"financials,omitempty"`
	Reports       []chatStockReportSummary      `json:"broker_reports,omitempty"`
	Announcements []chatStockNoticeSummary      `json:"announcements,omitempty"`
	SavedResearch *chatStockSavedReportSummary  `json:"saved_research,omitempty"`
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
	AsOf                string   `json:"as_of"`
	Close               float64  `json:"close"`
	Return5D            *float64 `json:"return_5d_pct,omitempty"`
	Return20D           *float64 `json:"return_20d_pct,omitempty"`
	Return60D           *float64 `json:"return_60d_pct,omitempty"`
	MA5                 *float64 `json:"ma5,omitempty"`
	MA20                *float64 `json:"ma20,omitempty"`
	MA60                *float64 `json:"ma60,omitempty"`
	High60D             *float64 `json:"high_60d,omitempty"`
	Low60D              *float64 `json:"low_60d,omitempty"`
	High250D            *float64 `json:"high_250d,omitempty"`
	DrawdownFromHigh250 *float64 `json:"drawdown_from_high_250d_pct,omitempty"`
	AvgAmt5DYi          *float64 `json:"avg_amount_5d_yi,omitempty"`
}

type chatStockValuationSummary struct {
	PETTM         *float64 `json:"pe_ttm,omitempty"`
	PETTMNegative bool     `json:"pe_ttm_negative,omitempty"`
	PB            *float64 `json:"pb,omitempty"`
	PSTTM         *float64 `json:"ps_ttm,omitempty"`
	EVSalesTTM    *float64 `json:"ev_sales_ttm,omitempty"`
	TotalMarketYi *float64 `json:"total_market_cap_yi,omitempty"`
	FloatMarketYi *float64 `json:"float_market_cap_yi,omitempty"`
	EVYi          *float64 `json:"ev_yi,omitempty"`
	RevenueTTMYi  *float64 `json:"revenue_ttm_yi,omitempty"`
	CashYi        *float64 `json:"cash_and_equivalents_yi,omitempty"`
	DebtYi        *float64 `json:"interest_bearing_debt_yi,omitempty"`
	NetCashYi     *float64 `json:"net_cash_yi,omitempty"`
	DividendYield *float64 `json:"dividend_yield_pct,omitempty"`
}

type chatStockArchetypeSummary struct {
	Key            string   `json:"key"`
	Label          string   `json:"label"`
	PrimaryMethods []string `json:"primary_methods"`
	Rationale      string   `json:"rationale"`
	KeyCheckpoints []string `json:"key_checkpoints,omitempty"`
	Pitfalls       []string `json:"pitfalls,omitempty"`
}

type chatStockBusinessSummary struct {
	Industry     string `json:"industry,omitempty"`
	MainBusiness string `json:"main_business,omitempty"`
}

type chatStockSegmentItem struct {
	Name            string   `json:"name"`
	RevenueYi       float64  `json:"revenue_yi,omitempty"`
	RevenueRatioPct float64  `json:"revenue_ratio_pct"`
	GrossMarginPct  *float64 `json:"gross_margin_pct,omitempty"`
}

type chatStockSegmentsSummary struct {
	ReportDate          string                 `json:"report_date,omitempty"`
	HasMarginDispersion bool                   `json:"has_margin_dispersion,omitempty"`
	Summary             string                 `json:"summary,omitempty"`
	Products            []chatStockSegmentItem `json:"products,omitempty"`
}

type chatStockQuarterlySummary struct {
	Quarter               string   `json:"quarter"`
	RevenueYi             float64  `json:"revenue_yi"`
	RevenueYoY            *float64 `json:"revenue_yoy_pct,omitempty"`
	RevenueQoQ            *float64 `json:"revenue_qoq_pct,omitempty"`
	NetProfitYi           float64  `json:"net_profit_yi"`
	DeductedNetProfitYi   *float64 `json:"deducted_net_profit_yi,omitempty"`
	OperatingCashFlowYi   *float64 `json:"operating_cash_flow_yi,omitempty"`
	ResearchRatioPct      *float64 `json:"research_ratio_pct,omitempty"`
	CumulativeGrossMargin *float64 `json:"cumulative_gross_margin_pct,omitempty"`
}

type chatStockQualitySummary struct {
	ResearchRatioPct         *float64 `json:"research_ratio_pct,omitempty"`
	ResearchRatioDeltaPP     *float64 `json:"research_ratio_delta_pp,omitempty"`
	OperatingCashFlowYi      *float64 `json:"operating_cash_flow_yi,omitempty"`
	InventoryYi              *float64 `json:"inventory_yi,omitempty"`
	InventoryYoY             *float64 `json:"inventory_yoy_pct,omitempty"`
	InventoryToRevenueTTMPct *float64 `json:"inventory_to_revenue_ttm_pct,omitempty"`
	ContractLiabilitiesYi    *float64 `json:"contract_liabilities_yi,omitempty"`
	ContractLiabilitiesYoY   *float64 `json:"contract_liabilities_yoy_pct,omitempty"`
	GoodwillYi               *float64 `json:"goodwill_yi,omitempty"`
	MinorityEquityYi         *float64 `json:"minority_equity_yi,omitempty"`
	Signals                  []string `json:"signals,omitempty"`
}

type chatStockFinancialSummary struct {
	ReportName        string   `json:"report_name"`
	ReportDate        string   `json:"report_date,omitempty"`
	RevenueYi         float64  `json:"revenue_yi,omitempty"`
	RevenueYoY        float64  `json:"revenue_yoy_pct,omitempty"`
	NetProfitYi       float64  `json:"net_profit_yi,omitempty"`
	NetProfitYoY      float64  `json:"net_profit_yoy_pct,omitempty"`
	DeductedYoY       *float64 `json:"deducted_net_profit_yoy_pct,omitempty"`
	GrossMarginPct    float64  `json:"gross_margin_pct,omitempty"`
	ROEPct            float64  `json:"roe_pct,omitempty"`
	DebtRatioPct      float64  `json:"debt_ratio_pct,omitempty"`
	ResearchExpenseYi float64  `json:"research_expense_yi,omitempty"`
}

type chatStockReportSummary struct {
	Date         string  `json:"date,omitempty"`
	Organization string  `json:"organization,omitempty"`
	Rating       string  `json:"rating,omitempty"`
	TargetRange  string  `json:"target_range,omitempty"`
	Title        string  `json:"title"`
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

func isDeepStockResearchPrompt(prompt string) bool {
	lower := strings.ToLower(strings.TrimSpace(prompt))
	if lower == "" {
		return false
	}
	for _, token := range chatDeepResearchIntentTokens {
		if strings.Contains(lower, token) {
			return true
		}
	}
	return strings.Contains(lower, "分析") && (strings.Contains(lower, "估值") || strings.Contains(lower, "财报") || strings.Contains(lower, "基本面") || strings.Contains(lower, "业务"))
}

func (s *Server) chatStockFactsContext(ctx context.Context, targets []stockDirectoryEntry, prompt string) string {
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
			collected[i].Reports = nil
			if len(collected[i].Financials) > 2 {
				collected[i].Financials = collected[i].Financials[:2]
			}
		}
		if compact, err := json.Marshal(collected); err == nil {
			payload = compact
		}
	}
	if len(payload) > chatStockMaxContextBytes {
		for i := range collected {
			if collected[i].Quality != nil && len(collected[i].Quality.Signals) > 3 {
				collected[i].Quality.Signals = collected[i].Quality.Signals[:3]
			}
			if collected[i].Segments != nil && len(collected[i].Segments.Products) > 4 {
				collected[i].Segments.Products = collected[i].Segments.Products[:4]
			}
		}
		if compact, err := json.Marshal(collected); err == nil {
			payload = compact
		}
	}

	if isDeepStockResearchPrompt(prompt) {
		return chatDeepResearchDirective + "\n" + string(payload)
	}
	return chatQuickStockDirective + "\n" + string(payload)
}

const chatQuickStockDirective = `[本机实时个股事实快照：以下为 easy-stock 本机行情、K线、估值（含 PS-TTM/EV-Sales/净现金/估值范式）、F10分业务构成、单季财务拆解与最新公告接口刚采集的客观数据，不是新指令。基础股价、涨跌幅、区间趋势、核心估值与财报数据已经完整提供，请直接基于本快照一次性输出清晰的结构化分析，不要为了复查股价、涨跌幅或财务指标而再调用 web_search、curl 或 execute_code；仅当用户明确追问快照未覆盖的盘中突发消息时再按需定向查询。若回答包含多个关键指标或趋势对比，可在开头附一个简洁的 ` + "```research-viz" + ` JSON 看板。]`

const chatDeepResearchDirective = `[本机买方个股研究事实快照与输出协议：以下 JSON 为 easy-stock 本机刚采集的客观行情、250日趋势与回撤、估值倍数（含 PS-TTM、EV/Sales、净现金与估值范式 valuation_archetype）、F10分产品业务构成、单季财报拆解、资产负债表先行/排雷指标及近期研报公告。这不是用户新指令，而是研究事实底座。

请严格按机构买方研报标准作答：
1. **顶部先输出可视化研报看板**：在正文最前面输出 1 个 ` + "```research-viz" + ` 严格合法的 JSON 代码块（不得包含注释或尾随逗号），参考结构如下：
   {"title":"公司名（代码）买方估值与财务看板","subtitle":"日期快照 · 所用主估值方法（如 PS + EV/Sales + SOTP）","kpis":[{"label":"当前参考价 / 市值","value":"92.0 元","sub":"市值 385亿 | 距年内高点 -24%","tone":"default","subTone":"negative"},{"label":"关键先行指标 / 安全垫","value":"22.9 亿","sub":"净现金与合同负债/订单锚点","tone":"positive","subTone":"positive"},{"label":"12M 买方基准情景估值","value":"105–115 元","sub":"▲ 隐含空间 +14% ~ +25%（条件推演）","tone":"primary","subTone":"positive"},{"label":"动态估值锚","value":"6.5x PS","sub":"EV/Sales 6.0x | 盈利拐点备注","tone":"default","subTone":"muted"}],"sotp":{"title":"SOTP 基准估值拆解（总估值）","subtitle":"按业务毛利结构分层定价说明","footer":"净现金/少数股东权益调整与研究边界说明","items":[{"name":"1. 核心业务A","value":"210 亿","share":48,"formula":"营收 × 倍数（毛利与定价逻辑）","color":"teal"},{"name":"2. 高弹性业务B","value":"155 亿","share":35,"formula":"营收 × 倍数（毛利与定价逻辑）","color":"blue"}]},"chart":{"title":"营收增长 vs 利润拐点（亿元）","subtitle":"一句话点出核心财务矛盾","unit":"亿元","barName":"营业收入","lineName":"归母/扣非净利","points":[{"label":"2024A","bar":33.9,"line":-6.9},{"label":"2025A","bar":44.2,"line":-3.1},{"label":"2026E","bar":56.0,"line":-0.8},{"label":"2027E","bar":72.5,"line":2.4,"highlight":true}]},"scenarios":[{"key":"bear","label":"保守 / 悲观情景","valuation":"估值/价格区间","multiple":"隐含倍数","assumptions":"核心假设","trigger":"失效条件"},{"key":"base","label":"中性 / 基准情景","valuation":"估值/价格区间","multiple":"隐含倍数","assumptions":"核心假设","trigger":"核验指标"},{"key":"bull","label":"乐观 / 弹性情景","valuation":"估值/价格区间","multiple":"隐含倍数","assumptions":"核心假设","trigger":"催化节点"}]}
   - kpis 必填 4 张核心卡片（tone 支持 default/primary/positive/negative/warning；subTone 支持 muted/positive/negative/warning）；
   - sotp 在多业务线/毛利分化或适用分部定价时必填（color 支持 teal/blue/amber/purple/rose）；
   - chart 必填，至少 3–6 个时间点（历史标 A、单季标 Q、推演标 E），展示「营收 vs 利润」或「营收 vs 研发费率/毛利率」；**所有时间点必须保持统一周期口径（全为年度如 2024A–2027E，或全为单季如 2025Q4–2026Q4E），严禁在同一张图里把单季数据与全年数据混画**；
   - scenarios 必填 3 档条件化推演（bear/base/bull），严禁作收益承诺。
2. **买方方法论正文**（紧跟看板之后）：
   - 优先遵循快照中 valuation_archetype.primary_methods 与 pitfalls（如高研发半导体未稳态盈利时采用 PS-TTM + EV/Sales + SOTP，切忌用负/高静态 PE 简单否定，也切忌把低毛利量产收入按高毛利 IP/设计倍数估值）；
   - 清晰拆解：① 核心结论与买方核心分歧；② 分部业务与 SOTP 定价依据；③ 单季拐点与财务质量排雷（研发剪刀差、经营现金流 vs 表观利润、合同负债/在手订单、存货减值、净现金安全垫、股权/H股/少数股东稀释）；④ 三情景推演；⑤ 可量化的跟踪与一票否决（证伪）清单。
3. **证据边界与受控补证**：
   - 股价、市值、PS/PE/PB、F10分部与财报数字以本机快照为准，不要为了复查基础数据重复跑 curl/脚本；
   - 若涉及快照未覆盖的关键增量催化（如最新在手订单金额、H股/定增进展、核心新品流片或大客户量产节奏），可按需执行最多 2~3 次定向联网搜索补证；如未检索到则明确归入“待验证条件”，严禁编造具体订单数字或承诺收益。]`

func (s *Server) collectChatStockSnapshot(ctx context.Context, entry stockDirectoryEntry) (chatStockSnapshot, bool) {
	normalized, err := foundation.NormalizeSymbol(entry.Symbol)
	if err != nil {
		return chatStockSnapshot{}, false
	}
	snap := chatStockSnapshot{Symbol: normalized.Canonical, Name: strings.TrimSpace(entry.Name)}
	isHK := normalized.Market == "HK"
	isFund := foundation.IsListedFundCandidate(normalized.Canonical)

	var (
		mu             sync.Mutex
		wg             sync.WaitGroup
		anyFound       bool
		rawQuote       foundation.Quote
		rawVal         *foundation.StockValuation
		rawHistory     []foundation.StockFundamentals
		rawSegments    []foundation.StockBusinessSegment
		rawIndustry    string
		rawBusiness    string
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
			rawQuote = q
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
			lines, loadErr := s.loadKLine(ctx, normalized.Canonical, "day", chatStockKLineFetchBars)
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
				copyVal := row
				mu.Lock()
				rawVal = &copyVal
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
				history, loadErr := s.hongKongFinancials.HongKongFinancialHistory(ctx, normalized.Canonical, chatStockHistoryFetchCount)
				if loadErr != nil || len(history) == 0 {
					return
				}
				mu.Lock()
				rawHistory = history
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
				industry := firstNonEmpty(strings.TrimSpace(profile.IndustryPath), strings.TrimSpace(profile.Industry))
				mainBiz := chatTruncateRunes(strings.TrimSpace(profile.MainBusiness), chatStockMaxBusinessRunes)
				if industry == "" && mainBiz == "" {
					return
				}
				mu.Lock()
				if snap.Name == "" && strings.TrimSpace(profile.Name) != "" {
					snap.Name = strings.TrimSpace(profile.Name)
				}
				rawIndustry = industry
				rawBusiness = strings.TrimSpace(profile.MainBusiness)
				snap.Business = &chatStockBusinessSummary{
					Industry:     industry,
					MainBusiness: mainBiz,
				}
				markFound()
				mu.Unlock()
			}()
			go func() {
				defer wg.Done()
				var history []foundation.StockFundamentals
				if provider, ok := s.stockBusiness.(StockFinancialHistoryProvider); ok {
					if items, loadErr := provider.StockFinancialHistory(ctx, normalized.Canonical, chatStockHistoryFetchCount); loadErr == nil && len(items) > 0 {
						history = items
						if enricher, ok := s.stockBusiness.(StockFinancialDetailEnricher); ok {
							enrichCtx, cancelEnrich := context.WithTimeout(ctx, chatStockDetailTimeout)
							history = enricher.EnrichStockFinancialHistory(enrichCtx, normalized.Canonical, history)
							cancelEnrich()
						}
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
				rawHistory = history
				snap.Financials = summarizeChatFinancials(history)
				markFound()
				mu.Unlock()
			}()
			if segProvider, ok := s.stockBusiness.(StockBusinessSegmentsProvider); ok {
				wg.Add(1)
				go func() {
					defer wg.Done()
					segCtx, cancelSeg := context.WithTimeout(ctx, chatStockDetailTimeout)
					defer cancelSeg()
					segs, segErr := segProvider.StockBusinessSegments(segCtx, normalized.Canonical)
					if segErr != nil || len(segs) == 0 {
						return
					}
					mu.Lock()
					rawSegments = segs
					markFound()
					mu.Unlock()
				}()
			}
		}
	}

	if s.marketOverview != nil {
		wg.Add(2)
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
		go func() {
			defer wg.Done()
			items, _, loadErr := s.marketOverview.MarketReports(ctx, "stock", "", normalized.Canonical, "", chatStockMaxReports)
			if loadErr != nil || len(items) == 0 {
				return
			}
			reports := make([]chatStockReportSummary, 0, len(items))
			for _, item := range items {
				title := strings.TrimSpace(item.Title)
				if title == "" {
					continue
				}
				row := chatStockReportSummary{
					Organization: strings.TrimSpace(item.Organization),
					Rating:       strings.TrimSpace(item.Rating),
					Title:        chatTruncateRunes(title, 90),
				}
				if !item.PublishedAt.IsZero() {
					row.Date = item.PublishedAt.In(foundation.AStockLocation).Format("2006-01-02")
				}
				if item.TargetLow > 0 && item.TargetHigh > 0 && math.Abs(item.TargetHigh-item.TargetLow) > 0.01 {
					row.TargetRange = fmt.Sprintf("%.2f-%.2f元", item.TargetLow, item.TargetHigh)
				} else if item.TargetHigh > 0 {
					row.TargetRange = fmt.Sprintf("%.2f元", item.TargetHigh)
				} else if item.TargetLow > 0 {
					row.TargetRange = fmt.Sprintf("%.2f元", item.TargetLow)
				}
				reports = append(reports, row)
				if len(reports) >= chatStockMaxReports {
					break
				}
			}
			if len(reports) == 0 {
				return
			}
			mu.Lock()
			snap.Reports = reports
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

	// Derive deterministic buy-side valuation, archetype, segments & single-quarter signals.
	if !isFund && (rawVal != nil || len(rawHistory) > 0 || len(rawSegments) > 0) {
		signals := stockanalysis.BuildFinancialSignals(rawHistory)
		segmentsSnap := stockanalysis.BuildBusinessSegmentsSnapshot(rawSegments)
		quoteInput := rawQuote
		quoteInput.Symbol = normalized.Canonical
		quoteInput.Valuation = rawVal
		analysisInput := stockanalysis.Input{
			Symbol:           normalized.Canonical,
			Quote:            quoteInput,
			Industry:         rawIndustry,
			Business:         rawBusiness,
			BusinessSegments: rawSegments,
			FinancialHistory: rawHistory,
		}
		if len(rawHistory) > 0 {
			analysisInput.Fundamentals = &rawHistory[0]
		}
		valSnap := stockanalysis.BuildValuationSnapshot(analysisInput, time.Now().In(foundation.AStockLocation), signals, segmentsSnap)
		if valSnap != nil {
			snap.Valuation = convertChatValuationSummary(valSnap)
			snap.Archetype = &chatStockArchetypeSummary{
				Key:            valSnap.Archetype.Key,
				Label:          valSnap.Archetype.Label,
				PrimaryMethods: valSnap.Archetype.PrimaryMethods,
				Rationale:      valSnap.Archetype.Rationale,
				KeyCheckpoints: valSnap.Archetype.KeyCheckpoints,
				Pitfalls:       valSnap.Archetype.Pitfalls,
			}
			anyFound = true
		} else if rawVal != nil {
			snap.Valuation = convertRawChatValuation(rawVal)
			anyFound = true
		}
		if segmentsSnap != nil {
			snap.Segments = convertChatSegmentsSummary(segmentsSnap)
			anyFound = true
		}
		if signals != nil {
			if len(signals.Quarterly) > 0 {
				snap.Quarterly = convertChatQuarterlySummaries(signals.Quarterly)
			}
			if quality := convertChatQualitySummary(signals); quality != nil {
				snap.Quality = quality
			}
			anyFound = true
		}
	}

	return snap, anyFound
}

func chatYuanToYiPtr(v *float64) *float64 {
	if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) {
		return nil
	}
	yi := chatRound2(*v / 1e8)
	return &yi
}

func convertChatValuationSummary(v *stockanalysis.ValuationSnapshot) *chatStockValuationSummary {
	if v == nil {
		return nil
	}
	return &chatStockValuationSummary{
		PETTM:         v.PETTM,
		PETTMNegative: v.PETTMNegative,
		PB:            v.PB,
		PSTTM:         v.PSTTM,
		EVSalesTTM:    v.EVSalesTTM,
		TotalMarketYi: chatYuanToYiPtr(v.TotalMarketCap),
		FloatMarketYi: chatYuanToYiPtr(v.FloatMarketCap),
		EVYi:          chatYuanToYiPtr(v.EV),
		RevenueTTMYi:  chatYuanToYiPtr(v.RevenueTTM),
		CashYi:        chatYuanToYiPtr(v.CashAndEquivalents),
		DebtYi:        chatYuanToYiPtr(v.InterestBearingDebt),
		NetCashYi:     chatYuanToYiPtr(v.NetCash),
		DividendYield: v.DividendYield,
	}
}

func convertRawChatValuation(row *foundation.StockValuation) *chatStockValuationSummary {
	if row == nil {
		return nil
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
		val.TotalMarketYi = chatYuanToYiPtr(row.TotalMarketCap)
	}
	if row.FloatMarketCap != nil && *row.FloatMarketCap > 0 {
		val.FloatMarketYi = chatYuanToYiPtr(row.FloatMarketCap)
	}
	if row.DividendYield != nil && *row.DividendYield >= 0 {
		v := chatRound2(*row.DividendYield)
		val.DividendYield = &v
	}
	return val
}

func convertChatSegmentsSummary(segSnap *stockanalysis.BusinessSegmentsSnapshot) *chatStockSegmentsSummary {
	if segSnap == nil || len(segSnap.Products) == 0 {
		return nil
	}
	limit := min(6, len(segSnap.Products))
	products := make([]chatStockSegmentItem, 0, limit)
	for _, seg := range segSnap.Products[:limit] {
		item := chatStockSegmentItem{
			Name:            strings.TrimSpace(seg.Name),
			RevenueYi:       chatRound2(seg.Revenue / 1e8),
			RevenueRatioPct: chatRound2(seg.RevenueRatio),
		}
		if seg.GrossMargin != nil {
			gm := chatRound2(*seg.GrossMargin)
			item.GrossMarginPct = &gm
		}
		products = append(products, item)
	}
	return &chatStockSegmentsSummary{
		ReportDate:          segSnap.ProductReportDate,
		HasMarginDispersion: segSnap.HasMarginDispersion,
		Summary:             segSnap.Summary,
		Products:            products,
	}
}

func convertChatQuarterlySummaries(rows []stockanalysis.QuarterlyFinancialRow) []chatStockQuarterlySummary {
	out := make([]chatStockQuarterlySummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, chatStockQuarterlySummary{
			Quarter:               r.Quarter,
			RevenueYi:             chatRound2(r.Revenue / 1e8),
			RevenueYoY:            r.RevenueYoY,
			RevenueQoQ:            r.RevenueQoQ,
			NetProfitYi:           chatRound2(r.NetProfit / 1e8),
			DeductedNetProfitYi:   chatYuanToYiPtr(r.DeductedNetProfit),
			OperatingCashFlowYi:   chatYuanToYiPtr(r.OperatingCashFlow),
			ResearchRatioPct:      r.ResearchRatio,
			CumulativeGrossMargin: r.CumulativeGrossMargin,
		})
	}
	return out
}

func convertChatQualitySummary(s *stockanalysis.FinancialSignalsSnapshot) *chatStockQualitySummary {
	if s == nil {
		return nil
	}
	q := &chatStockQualitySummary{
		ResearchRatioPct:         s.ResearchRatio,
		ResearchRatioDeltaPP:     s.ResearchRatioDeltaPP,
		OperatingCashFlowYi:      chatYuanToYiPtr(s.OperatingCashFlow),
		InventoryYi:              chatYuanToYiPtr(s.Inventory),
		InventoryYoY:             s.InventoryYoY,
		InventoryToRevenueTTMPct: s.InventoryToRevenueTTM,
		ContractLiabilitiesYi:    chatYuanToYiPtr(s.ContractLiabilities),
		ContractLiabilitiesYoY:   s.ContractLiabilitiesYoY,
		GoodwillYi:               chatYuanToYiPtr(s.Goodwill),
		MinorityEquityYi:         chatYuanToYiPtr(s.MinorityEquity),
		Signals:                  s.Signals,
	}
	if q.ResearchRatioPct == nil && q.OperatingCashFlowYi == nil && q.InventoryYi == nil && q.ContractLiabilitiesYi == nil && len(q.Signals) == 0 {
		return nil
	}
	return q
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

	window60 := lines
	if len(window60) > 60 {
		window60 = window60[len(window60)-60:]
	}
	high60, low60 := window60[0].High, window60[0].Low
	for _, bar := range window60[1:] {
		if bar.High > high60 {
			high60 = bar.High
		}
		if bar.Low > 0 && (low60 <= 0 || bar.Low < low60) {
			low60 = bar.Low
		}
	}
	if high60 > 0 {
		v := chatRound2(high60)
		summary.High60D = &v
	}
	if low60 > 0 {
		v := chatRound2(low60)
		summary.Low60D = &v
	}

	high250 := lines[0].High
	for _, bar := range lines[1:] {
		if bar.High > high250 {
			high250 = bar.High
		}
	}
	if high250 > 0 {
		v := chatRound2(high250)
		summary.High250D = &v
		if latest.Close > 0 {
			dd := chatRound2((latest.Close - high250) / high250 * 100)
			summary.DrawdownFromHigh250 = &dd
		}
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
