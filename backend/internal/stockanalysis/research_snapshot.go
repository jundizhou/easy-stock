package stockanalysis

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"easy-stock/backend/internal/foundation"
)

func NewResearchID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(value[:])
}

func NormalizeResearchRequest(request ResearchRequest) (ResearchRequest, error) {
	if request.InstrumentType != "" && request.InstrumentType != "stock" && request.InstrumentType != "etf" {
		return request, fmt.Errorf("unsupported instrument type")
	}
	symbol, err := foundation.NormalizeSymbol(request.Symbol)
	if err != nil {
		return request, err
	}
	request.Symbol = symbol.Canonical
	level, validLevel := normalizeResearchLevel(request.AnalysisLevel)
	if !validLevel {
		return request, fmt.Errorf("analysis_level must be quantitative, quick, standard or deep")
	}
	request.AnalysisLevel = level
	if request.Purpose == "" {
		request.Purpose = "observe"
	}
	if request.Horizon == "" {
		request.Horizon = "swing"
	}
	switch request.Purpose {
	case "observe", "new_position", "holding":
	default:
		return request, fmt.Errorf("purpose must be observe, new_position or holding")
	}
	switch request.Horizon {
	case "short", "swing", "medium":
	default:
		return request, fmt.Errorf("horizon must be short, swing or medium")
	}
	if request.CostPrice != nil && (!finite(*request.CostPrice) || *request.CostPrice <= 0 || request.Purpose != "holding") {
		return request, fmt.Errorf("cost_price must be positive and is only valid for holding research")
	}
	return request, nil
}

func finite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }

func BuildResearchSnapshot(input Input, analysis Analysis, cutoff time.Time) ResearchSnapshot {
	if cutoff.IsZero() {
		cutoff = time.Now().UTC()
	}
	snapshot := ResearchSnapshot{
		ID: NewResearchID(), Version: 1, Symbol: analysis.Symbol, Name: analysis.Name,
		CapturedAt: time.Now().UTC(), CutoffAt: cutoff, Quote: analysis.Quote,
		Sources: []ResearchSource{}, Anchors: []PriceAnchor{}, Baseline: analysis.Scorecard,
		DailyBars:   compactDailyBars(normalizeKLines(input.KLines), 300),
		Limitations: append([]string{}, input.CollectionGaps...),
	}
	addMetric := func(id, title string, value any, date string) {
		encoded, _ := json.Marshal(value)
		snapshot.Sources = append(snapshot.Sources, ResearchSource{ID: id, Kind: "calculation", Title: title,
			Content: string(encoded), Provider: "local-calculation", CapturedAt: snapshot.CapturedAt, ReportDate: date, TimeStatus: "dated"})
	}
	lastDate := ""
	if len(snapshot.DailyBars) > 0 {
		lastDate = snapshot.DailyBars[len(snapshot.DailyBars)-1].Date
	}
	priceBasis := "数据源未明确标注复权口径，不能认定为统一前复权序列"
	lineMeta := foundation.SourceMeta{}
	if len(input.KLines) > 0 {
		lineMeta = input.KLines[len(input.KLines)-1].Meta
		parsed, err := url.Parse(lineMeta.SourceURL)
		if lineMeta.Source == "tencent:hk-qfq-kline" || (err == nil && parsed.Query().Get("fqt") == "1") {
			priceBasis = "前复权日线；跨除权时点不可直接比较原阈值"
		}
	}
	missing := []string{}
	for _, bar := range snapshot.DailyBars[max(0, len(snapshot.DailyBars)-20):] {
		if bar.Amount <= 0 {
			missing = append(missing, "部分日线未提供成交额，amount=0表示缺失，不能据此判断流动性枯竭")
			break
		}
	}
	hk := foundation.IsHongKongSymbol(input.Symbol)
	priceTitle := "日线量价统计（收益为百分比，价格为元，成交额为元）"
	if hk {
		priceTitle = "港股日线量价统计（收益为百分比，价格按交易币种 " + analysis.Quote.Currency + "，成交额沿用数据源单位）"
		snapshot.Limitations = append(snapshot.Limitations, hongKongResearchScope)
	}
	snapshot.Limitations = append(snapshot.Limitations, missing...)
	addMetric("m-price", priceTitle, map[string]any{
		"summary": summarizeDailyKLines(analysis.dailyBars), "recent_bars": compactDailyBars(normalizeKLines(input.KLines), 20),
		"source": lineMeta, "price_basis": priceBasis, "missing_fields": missing,
		"return_definition": "N日收益=末日收盘/此前第N个交易日收盘-1，需要N+1个收盘；不足完整窗口时不输出该收益。",
		"volume_unit":       "沿用数据源原始单位，仅用于同源相对量比，禁止当作跨源统一股数", "intraday_caution": "当日收盘前的日线可能尚未完成，不能作为已完成收盘确认",
	}, lastDate)
	addMetric("m-quote", "行情快照（不等于收盘价）", analysis.Quote, analysis.Quote.TradeTime.Format(time.RFC3339))
	financials := researchFinancialHistory(input, cutoff)
	financialSupplement := financialEvidenceAt(input.FinancialSupplement, snapshot.Symbol, cutoff)
	if len(financials) == 0 {
		financials = FinancialFallback(financialSupplement, snapshot.Symbol, cutoff)
	}
	signals := BuildFinancialSignals(financials)
	segments := BuildBusinessSegmentsSnapshot(input.BusinessSegments)
	valSnap := BuildValuationSnapshot(input, cutoff, signals, segments)
	snapshot.FinancialSignals = signals
	snapshot.Segments = segments
	snapshot.Valuation = valSnap
	if valSnap != nil && (valSnap.PETTM != nil || valSnap.PETTMNegative || valSnap.PB != nil || valSnap.TotalMarketCap != nil) {
		addMetric("f-valuation", "估值快照与方法适配（市值 / PE / PB / PS / EV/Sales / 同业对照）", valSnap, valSnap.TradeDate)
	}
	if len(financials) > 0 {
		latest := financials[0]
		checks := financialCrossChecks(financials, financialSupplement)
		modelRows := financialModelRows(financials, financialSupplement)
		definitions := map[string]string{"revenue": "营业总收入（并非营业收入）", "net_profit": "归属于母公司股东的净利润", "deducted_net_profit": "扣除非经常性损益后的归母净利润", "period": "各报告期均为年初至报告期末累计值；同年相邻累计营收/利润之差才可计算单季值，单季同比须有上年同季对应的两个累计报告期，比率与每股现金流不能相减", "operating_cash_flow_per_share": "每股经营现金流，不能直接当作现金流总额", "supplement": "东财与新浪分别标记来源；只交叉核对相同报告期、同单位字段，两网站可能转录同一披露，不算独立经营证据；冲突不得择优或平均，保留待核实"}
		title := "财务披露快照（累计口径，金额为元）"
		if hk {
			title = "港股财务披露快照（每期金额按该报告的 currency 列示）"
			definitions = map[string]string{"revenue": "利润表营运收入或经营收入总额", "net_profit": "股东应占溢利", "period": "按各期报告的财政年度和原币比较", "operating_cash_flow_per_share": "仅在主指标币种与利润表原币相同时取值", "available_fields": "缺少的指标不参与判断，港股未提供扣非净利润"}
		}
		encoded, _ := json.Marshal(map[string]any{"data": modelRows[0], "history": modelRows, "supplemental_history": financialSupplement, "cross_checks": checks, "definitions": definitions})
		for _, check := range checks {
			if fields := check["conflicting_fields"].([]string); len(fields) > 0 {
				snapshot.Limitations = append(snapshot.Limitations, fmt.Sprintf("财务来源在%s的%s存在数值冲突，保留两源数值，需核对公司原始披露", check["report_date"], strings.Join(fields, "、")))
			}
		}
		snapshot.Sources = append(snapshot.Sources, ResearchSource{ID: "f-financial", Kind: "disclosure", Title: title,
			Content: string(encoded), Provider: latest.Meta.Source, CapturedAt: snapshot.CapturedAt, PublishedAt: latest.PublishedAt, ReportDate: latest.ReportDate, TimeStatus: financialTimeStatus(latest)})
		if signals != nil && (len(signals.Quarterly) > 0 || len(signals.Signals) > 0 || signals.ResearchRatio != nil || signals.CashAndEquivalents != nil || signals.Inventory != nil) {
			addMetric("f-financial-signals", "单季财务拆解与资产质量排雷信号", signals, signals.LatestReportDate)
		}
		if len(financials) == 1 {
			snapshot.Limitations = append(snapshot.Limitations, "财务仅含单期披露快照，不能断言连续改善")
		}
		for _, item := range financials {
			if item.PublishedAt.IsZero() {
				snapshot.Limitations = append(snapshot.Limitations, "部分财务资料发布时间未知，报告期不等于公告发布时间，不可用于严格历史回测")
				break
			}
		}
	} else {
		snapshot.Limitations = append(snapshot.Limitations, "财务数据不足，不能完成盈利质量或估值判断")
	}
	if segments != nil {
		segDate := segments.ProductReportDate
		if segDate == "" {
			segDate = segments.RegionReportDate
		}
		encodedSegs, _ := json.Marshal(segments)
		snapshot.Sources = append(snapshot.Sources, ResearchSource{
			ID: "f-segments", Kind: "disclosure", Title: "主营业务分部构成与毛利率（F10披露）",
			Content: string(encodedSegs), Provider: "eastmoney:f10-segments",
			CapturedAt: snapshot.CapturedAt, ReportDate: segDate, TimeStatus: "dated",
		})
	}
	if input.Business != "" || input.BusinessDetail != "" {
		snapshot.Sources = append(snapshot.Sources, ResearchSource{ID: "f-business", Kind: "company_profile", Title: "公司业务资料",
			Content: truncateText(input.Business+"\n"+input.BusinessDetail, 1800), Provider: input.BusinessSource, CapturedAt: snapshot.CapturedAt, TimeStatus: "publication_unknown"})
	}
	if len(input.BenchmarkKLines) > 0 && analysis.Relative.Available {
		addMetric("m-relative", "对照基准统计（不是行业龙头认定）", map[string]any{
			"symbol": input.BenchmarkSymbol, "name": input.BenchmarkName, "bars": compactDailyBars(normalizeKLines(input.BenchmarkKLines), 20),
		}, lastDate)
	}
	var stockEvents []foundation.LimitUpEvent
	for _, event := range input.LimitUps {
		if event.Symbol == input.Symbol {
			stockEvents = append(stockEvents, event)
		}
	}
	if len(stockEvents) > 0 {
		addMetric("m-limit", "涨停事件记录", stockEvents[:min(12, len(stockEvents))], lastDate)
	}
	// Membership is kept separate from evidence that a theme caused a price move.
	if !hk {
		addMetric("m-concepts", "概念目录与行业归属（不能证明业务或上涨原因）", map[string]any{"industry": input.Industry, "concepts": input.Concepts}, "")
	}
	if input.Industry != "" || len(input.Concepts) > 0 || len(input.ResearchPeers.Members) > 0 || len(researchRelatedThemes(input)) > 0 {
		addMetric("m-sector", "相关板块与同业量价对照（目录取样，非上涨因果）", researchMarketContext(input, cutoff), lastDate)
	}
	if len(input.Themes) > 0 {
		themes := append([]foundation.ThemeOverview(nil), input.Themes...)
		sort.SliceStable(themes, func(i, j int) bool { return themes[i].TrendScore > themes[j].TrendScore })
		themes = append(researchRelatedThemes(input), themes...)
		compact := make([]map[string]any, 0, 12)
		seen := map[string]bool{}
		for _, theme := range themes {
			if seen[theme.Name] || len(compact) == 12 {
				continue
			}
			seen[theme.Name] = true
			if parsed, err := time.Parse("2006-01-02", theme.TradeDate); err == nil && parsed.After(cutoff) {
				continue
			}
			compact = append(compact, researchThemeMetric(theme, lastDate))
		}
		addMetric("m-themes", "市场题材节点截面（非板块指数、非个股归因）", compact, "")
	}
	for _, item := range input.Announcements[:min(18, len(input.Announcements))] {
		AppendResearchSources(&snapshot, []ResearchSource{ResearchItemSource(item, "announcement", snapshot.CapturedAt)})
	}
	for _, item := range input.Reports[:min(6, len(input.Reports))] {
		AppendResearchSources(&snapshot, []ResearchSource{ResearchItemSource(item, "opinion", snapshot.CapturedAt)})
	}
	terms := []string{analysis.Name, strings.Split(input.Symbol, ".")[0]}
	for _, item := range filterNewsByTerms(input.News, terms)[:min(8, len(filterNewsByTerms(input.News, terms)))] {
		source := NewResearchSource("news", item.Title, item.Content, item.Meta.Source, item.URL, item.PublishedAt, snapshot.CapturedAt)
		if strings.HasPrefix(item.Meta.Source, "eastmoney:stock-news-search:") {
			source.ContentStatus = "excerpt"
		}
		AppendResearchSources(&snapshot, []ResearchSource{source})
	}
	snapshot.StandardDisclosures = append(snapshot.StandardDisclosures,
		"新闻与公告为有限检索结果；未检索到不能推断不存在风险",
		"价格和事件同时出现不证明因果；模型记忆不是本次证据",
		"没有次日竞价、开盘或逐笔资金数据，不得描述为已经发生",
	)
	if len(snapshot.DailyBars) < 20 {
		snapshot.Limitations = append(snapshot.Limitations, "历史样本不足20日，不足以判断成熟趋势；样本不足本身也不能证明是新上市公司")
	}
	if analysis.Quote.Price <= 0 || input.Quote.Price <= 0 {
		snapshot.Limitations = append(snapshot.Limitations, "实时行情缺失，报价来自最近日线收盘，不能当作盘中实时价格")
	}
	if researchPricesStale(snapshot) {
		snapshot.Limitations = append(snapshot.Limitations, researchPriceFreshnessReason(snapshot))
	}
	addAnchor := func(id, label string, price float64) {
		if price > 0 && finite(price) {
			snapshot.Anchors = append(snapshot.Anchors, PriceAnchor{ID: id, Label: label, Price: round2(price), SourceID: "m-price", AsOf: lastDate})
		}
	}
	addAnchor("last_close", "最近日线收盘", analysis.Trend.LatestClose)
	if len(snapshot.DailyBars) >= 20 {
		addAnchor("ma20", "20日均价", analysis.Trend.MA20)
	}
	if len(snapshot.DailyBars) >= 60 {
		addAnchor("ma60", "60日均价", analysis.Trend.MA60)
	}
	var hi20, lo20 float64
	if len(snapshot.DailyBars) > 1 {
		bars := snapshot.DailyBars[max(0, len(snapshot.DailyBars)-20):]
		hi20, lo20 = bars[0].High, bars[0].Low
		for _, bar := range bars {
			hi20 = math.Max(hi20, bar.High)
			lo20 = math.Min(lo20, bar.Low)
		}
		addAnchor("range_high", "样本最近至多20日最高", hi20)
		addAnchor("range_low", "样本最近至多20日最低", lo20)
	}
	if len(snapshot.DailyBars) >= 120 {
		addAnchor("ma120", "120日均价", analysis.Trend.MA120)
	}
	if len(snapshot.DailyBars) >= 60 {
		bars60 := snapshot.DailyBars[len(snapshot.DailyBars)-60:]
		hi60, lo60 := bars60[0].High, bars60[0].Low
		for _, bar := range bars60 {
			hi60 = math.Max(hi60, bar.High)
			lo60 = math.Min(lo60, bar.Low)
		}
		if math.Abs(round2(hi60)-round2(hi20)) >= 0.01 {
			addAnchor("range_high_60", "样本最近60日最高", hi60)
		}
		if math.Abs(round2(lo60)-round2(lo20)) >= 0.01 {
			addAnchor("range_low_60", "样本最近60日最低", lo60)
		}
		if len(snapshot.DailyBars) >= 120 {
			bars120 := snapshot.DailyBars[len(snapshot.DailyBars)-120:]
			hi120, lo120 := bars120[0].High, bars120[0].Low
			for _, bar := range bars120 {
				hi120 = math.Max(hi120, bar.High)
				lo120 = math.Min(lo120, bar.Low)
			}
			if math.Abs(round2(hi120)-round2(hi60)) >= 0.01 && math.Abs(round2(hi120)-round2(hi20)) >= 0.01 {
				addAnchor("range_high_120", "样本最近120日最高", hi120)
			}
			if math.Abs(round2(lo120)-round2(lo60)) >= 0.01 && math.Abs(round2(lo120)-round2(lo20)) >= 0.01 {
				addAnchor("range_low_120", "样本最近120日最低", lo120)
			}
		}
	}
	snapshot.Version = 1
	materialLimitations, extraDisclosures := partitionResearchLimitations(snapshot.Limitations)
	snapshot.Limitations = uniqueStrings(materialLimitations, 24)
	snapshot.StandardDisclosures = uniqueStrings(append(snapshot.StandardDisclosures, extraDisclosures...), 12)
	return snapshot
}

func researchFinancialHistory(input Input, cutoff time.Time) []foundation.StockFundamentals {
	items := append([]foundation.StockFundamentals(nil), input.FinancialHistory...)
	if input.Fundamentals != nil {
		items = append(items, *input.Fundamentals)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].ReportDate > items[j].ReportDate })
	result := []foundation.StockFundamentals{}
	seen := map[string]bool{}
	for _, item := range items {
		if item.ReportDate == "" || seen[item.ReportDate] || (!item.PublishedAt.IsZero() && item.PublishedAt.After(cutoff)) {
			continue
		}
		if day, err := time.Parse("2006-01-02", strings.Split(item.ReportDate, " ")[0]); err != nil || day.After(cutoff) {
			continue
		}
		seen[item.ReportDate] = true
		result = append(result, item)
		if len(result) == 8 {
			break
		}
	}
	return result
}

func financialTimeStatus(item foundation.StockFundamentals) string {
	if item.PublishedAt.IsZero() {
		return "publication_unknown"
	}
	return "dated"
}

func ResearchItemSource(item foundation.MarketResearchItem, kind string, captured time.Time) ResearchSource {
	content := item.Content
	if content == "" {
		content = item.Title
	}
	if kind == "opinion" {
		content += fmt.Sprintf("\n机构：%s；评级：%s；前次评级：%s", item.Organization, item.Rating, item.PreviousRating)
		if strings.TrimSpace(item.Content) == "" {
			content += "\n仅提供研报标题与评级，未取得研报正文，不能据此确认业务细节。"
		}
	}
	source := NewResearchSource(kind, item.Title, content, item.Meta.Source, item.URL, item.PublishedAt, captured)
	source.ExternalID = item.ID
	return source
}

func NewResearchSource(kind, title, content, provider, rawURL string, published, captured time.Time) ResearchSource {
	contentStatus := ""
	if kind == "announcement" {
		contentStatus = "body_excerpt"
		if strings.TrimSpace(content) == strings.TrimSpace(title) || strings.TrimSpace(content) == "" {
			contentStatus = "title_only"
		}
	}
	limit := 1800
	if kind == "announcement" {
		limit = 8000
	}
	content = truncateExactText(content, limit)
	hash := sha256.Sum256([]byte(kind + "|" + rawURL + "|" + title + "|" + published.Format(time.RFC3339) + "|" + content))
	status := "dated"
	if published.IsZero() {
		status = "publication_unknown"
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		rawURL = ""
	}
	return ResearchSource{ID: "s-" + hex.EncodeToString(hash[:8]), Kind: kind, Title: truncateExactText(title, 160), Content: content, ContentStatus: contentStatus, Provider: provider, URL: rawURL, PublishedAt: published, CapturedAt: captured, TimeStatus: status}
}

func normalizeAnnouncementTitleKey(title string) string {
	trimmed := strings.TrimSpace(strings.ToLower(title))
	if trimmed == "" {
		return ""
	}
	return strings.Join(strings.Fields(trimmed), "")
}

func sameAnnouncementSource(a, b ResearchSource) bool {
	if a.Kind != "announcement" || b.Kind != "announcement" {
		return false
	}
	if a.ExternalID != "" && b.ExternalID != "" && a.ExternalID == b.ExternalID {
		return true
	}
	if a.URL != "" && b.URL != "" && a.URL == b.URL {
		return true
	}
	titleA := normalizeAnnouncementTitleKey(a.Title)
	titleB := normalizeAnnouncementTitleKey(b.Title)
	if titleA == "" || titleA != titleB {
		return false
	}
	if a.PublishedAt.IsZero() || b.PublishedAt.IsZero() {
		return true
	}
	diff := a.PublishedAt.Sub(b.PublishedAt)
	if diff < 0 {
		diff = -diff
	}
	return diff <= 36*time.Hour
}

func AppendResearchSources(snapshot *ResearchSnapshot, sources []ResearchSource) int {
	seen := map[string]bool{}
	for _, source := range snapshot.Sources {
		seen[source.ID] = true
	}
	added := 0
	mutated := false
	for _, source := range sources {
		if seen[source.ID] || source.ID == "" || strings.TrimSpace(source.Content) == "" {
			continue
		}
		if !source.PublishedAt.IsZero() && source.PublishedAt.After(snapshot.CutoffAt) {
			next := uniqueStrings(append(snapshot.Limitations, "补充材料含分析时点之后的披露，已排除，重新分析后才可使用"), 24)
			if !slices.Equal(snapshot.Limitations, next) {
				snapshot.Limitations = next
				mutated = true
			}
			continue
		}
		if source.Kind == "announcement" {
			dupIndex := -1
			for i := range snapshot.Sources {
				if sameAnnouncementSource(snapshot.Sources[i], source) {
					dupIndex = i
					break
				}
			}
			if dupIndex >= 0 {
				// Upgrade an existing title_only stub in place when a full body
				// excerpt arrives; drop redundant title_only or duplicate body copies.
				if !ResearchSourceHasBody(snapshot.Sources[dupIndex]) && ResearchSourceHasBody(source) {
					delete(seen, snapshot.Sources[dupIndex].ID)
					snapshot.Sources[dupIndex] = source
					seen[source.ID] = true
					added++
					mutated = true
				}
				continue
			}
		}
		if len(snapshot.Sources) >= 60 {
			continue
		}
		seen[source.ID] = true
		snapshot.Sources = append(snapshot.Sources, source)
		added++
		mutated = true
	}
	if mutated {
		snapshot.Version++
	}
	return added
}
