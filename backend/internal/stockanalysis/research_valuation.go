package stockanalysis

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"easy-stock/backend/internal/foundation"
)

// QuarterlyFinancialRow represents one deterministically decomposed single-quarter
// income/cash-flow slice derived strictly from same-year adjacent cumulative reports.
type QuarterlyFinancialRow struct {
	Quarter               string   `json:"quarter"`
	ReportDate            string   `json:"report_date"`
	Revenue               float64  `json:"revenue"`
	RevenueYoY            *float64 `json:"revenue_yoy,omitempty"`
	RevenueQoQ            *float64 `json:"revenue_qoq,omitempty"`
	NetProfit             float64  `json:"net_profit"`
	NetProfitYoY          *float64 `json:"net_profit_yoy,omitempty"`
	DeductedNetProfit     *float64 `json:"deducted_net_profit,omitempty"`
	DeductedNetProfitYoY  *float64 `json:"deducted_net_profit_yoy,omitempty"`
	OperatingCashFlow     *float64 `json:"operating_cash_flow,omitempty"`
	ResearchExpense       *float64 `json:"research_expense,omitempty"`
	ResearchRatio         *float64 `json:"research_ratio,omitempty"`
	CumulativeGrossMargin *float64 `json:"cumulative_gross_margin,omitempty"`
}

// FinancialSignalsSnapshot captures deterministic single-quarter inflections,
// R&D ratio dynamics, cash/debt cushion, and balance-sheet red-flag metrics.
type FinancialSignalsSnapshot struct {
	LatestReportDate       string                  `json:"latest_report_date"`
	LatestReportName       string                  `json:"latest_report_name,omitempty"`
	RevenueTTM             *float64                `json:"revenue_ttm,omitempty"`
	Quarterly              []QuarterlyFinancialRow `json:"quarterly,omitempty"`
	ResearchRatio          *float64                `json:"research_ratio,omitempty"`
	ResearchRatioPriorYear *float64                `json:"research_ratio_prior_year,omitempty"`
	ResearchRatioDeltaPP   *float64                `json:"research_ratio_delta_pp,omitempty"`
	OperatingCashFlow      *float64                `json:"operating_cash_flow,omitempty"`
	CashAndEquivalents     *float64                `json:"cash_and_equivalents,omitempty"`
	InterestBearingDebt    *float64                `json:"interest_bearing_debt,omitempty"`
	NetCash                *float64                `json:"net_cash,omitempty"`
	Inventory              *float64                `json:"inventory,omitempty"`
	InventoryYoY           *float64                `json:"inventory_yoy,omitempty"`
	InventoryToRevenueTTM  *float64                `json:"inventory_to_revenue_ttm,omitempty"`
	ContractLiabilities    *float64                `json:"contract_liabilities,omitempty"`
	ContractLiabilitiesYoY *float64                `json:"contract_liabilities_yoy,omitempty"`
	AccountsReceivable     *float64                `json:"accounts_receivable,omitempty"`
	Goodwill               *float64                `json:"goodwill,omitempty"`
	ParentEquity           *float64                `json:"parent_equity,omitempty"`
	MinorityEquity         *float64                `json:"minority_equity,omitempty"`
	Signals                []string                `json:"signals,omitempty"`
	Definition             string                  `json:"definition"`
}

// ValuationArchetypeProfile routes each stock to an appropriate valuation lens
// and buy-side checkpoint list instead of applying static PE/ROE uniformly.
type ValuationArchetypeProfile struct {
	Key              string   `json:"key"`
	Label            string   `json:"label"`
	PrimaryMethods   []string `json:"primary_methods"`
	SecondaryMethods []string `json:"secondary_methods,omitempty"`
	Rationale        string   `json:"rationale"`
	KeyCheckpoints   []string `json:"key_checkpoints"`
	Pitfalls         []string `json:"pitfalls"`
}

type PeerValuationSummary struct {
	PeerGroup       string   `json:"peer_group"`
	SampleCount     int      `json:"sample_count"`
	PEMedian        *float64 `json:"pe_ttm_median,omitempty"`
	PESampleCount   int      `json:"pe_sample_count,omitempty"`
	PBMedian        *float64 `json:"pb_median,omitempty"`
	PBSampleCount   int      `json:"pb_sample_count,omitempty"`
	MarketCapMedian *float64 `json:"market_cap_median,omitempty"`
	RelativePE      *float64 `json:"relative_pe_ratio,omitempty"`
	RelativePB      *float64 `json:"relative_pb_ratio,omitempty"`
}

type ValuationSnapshot struct {
	TradeDate           string                    `json:"trade_date,omitempty"`
	Source              string                    `json:"source,omitempty"`
	CurrentPrice        *float64                  `json:"current_price,omitempty"`
	TotalMarketCap      *float64                  `json:"total_market_cap,omitempty"`
	FloatMarketCap      *float64                  `json:"float_market_cap,omitempty"`
	ImpliedShares       *float64                  `json:"implied_shares,omitempty"`
	PricePer100YiCap    *float64                  `json:"price_per_100yi_cap,omitempty"`
	RevenueTTM          *float64                  `json:"revenue_ttm,omitempty"`
	PETTM               *float64                  `json:"pe_ttm,omitempty"`
	PETTMNegative       bool                      `json:"pe_ttm_negative,omitempty"`
	PB                  *float64                  `json:"pb,omitempty"`
	PSTTM               *float64                  `json:"ps_ttm,omitempty"`
	EV                  *float64                  `json:"ev,omitempty"`
	EVSalesTTM          *float64                  `json:"ev_sales_ttm,omitempty"`
	DividendYield       *float64                  `json:"dividend_yield,omitempty"`
	CashAndEquivalents  *float64                  `json:"cash_and_equivalents,omitempty"`
	InterestBearingDebt *float64                  `json:"interest_bearing_debt,omitempty"`
	NetCash             *float64                  `json:"net_cash,omitempty"`
	Peers               *PeerValuationSummary     `json:"peers,omitempty"`
	Archetype           ValuationArchetypeProfile `json:"archetype"`
	Definition          string                    `json:"definition"`
}

type BusinessSegmentsSnapshot struct {
	ProductReportDate   string                            `json:"product_report_date,omitempty"`
	Products            []foundation.StockBusinessSegment `json:"products,omitempty"`
	RegionReportDate    string                            `json:"region_report_date,omitempty"`
	Regions             []foundation.StockBusinessSegment `json:"regions,omitempty"`
	HasMarginDispersion bool                              `json:"has_margin_dispersion,omitempty"`
	Summary             string                            `json:"summary,omitempty"`
}

func hasFinancialField(item foundation.StockFundamentals, key string) bool {
	if item.Meta.AvailableFields == nil {
		return false
	}
	return slices.Contains(item.Meta.AvailableFields, key)
}

func normalizeReportDate(raw string) string {
	return strings.Split(strings.TrimSpace(raw), " ")[0]
}

func reportDateQuarter(date string) (year int, quarter int, ok bool) {
	parts := strings.Split(date, "-")
	if len(parts) != 3 {
		return 0, 0, false
	}
	y, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, false
	}
	switch parts[1] + "-" + parts[2] {
	case "03-31":
		return y, 1, true
	case "06-30":
		return y, 2, true
	case "09-30":
		return y, 3, true
	case "12-31":
		return y, 4, true
	default:
		return 0, 0, false
	}
}

func quarterReportDate(year, quarter int) string {
	switch quarter {
	case 1:
		return fmt.Sprintf("%04d-03-31", year)
	case 2:
		return fmt.Sprintf("%04d-06-30", year)
	case 3:
		return fmt.Sprintf("%04d-09-30", year)
	case 4:
		return fmt.Sprintf("%04d-12-31", year)
	default:
		return ""
	}
}

func ptrFloat(v float64) *float64 {
	if !finite(v) {
		return nil
	}
	r := round2(v)
	return &r
}

func pctChangePtr(curr, prev float64) *float64 {
	if !finite(curr) || !finite(prev) || math.Abs(prev) < 1e-6 {
		return nil
	}
	v := round2((curr - prev) / math.Abs(prev) * 100)
	return &v
}

// ComputeRevenueTTM derives trailing-12-month revenue strictly from official
// cumulative periods (FY directly, or latest YTD + prior FY - prior-year same YTD).
func ComputeRevenueTTM(history []foundation.StockFundamentals) *float64 {
	if len(history) == 0 {
		return nil
	}
	byDate := map[string]foundation.StockFundamentals{}
	for _, item := range history {
		if key := normalizeReportDate(item.ReportDate); key != "" {
			if _, exists := byDate[key]; !exists {
				byDate[key] = item
			}
		}
	}
	latest := history[0]
	latestDate := normalizeReportDate(latest.ReportDate)
	year, q, ok := reportDateQuarter(latestDate)
	if !ok || latest.Revenue <= 0 {
		return nil
	}
	if q == 4 {
		v := round2(latest.Revenue)
		return &v
	}
	priorFY, hasFY := byDate[quarterReportDate(year-1, 4)]
	priorSame, hasSame := byDate[quarterReportDate(year-1, q)]
	if !hasFY || !hasSame || priorFY.Revenue <= 0 || priorSame.Revenue < 0 {
		return nil
	}
	ttm := latest.Revenue + priorFY.Revenue - priorSame.Revenue
	if ttm <= 0 || !finite(ttm) {
		return nil
	}
	v := round2(ttm)
	return &v
}

// ComputeQuarterlyFinancials decomposes adjacent same-year cumulative financial
// disclosures into single-quarter slices (up to 4 latest quarters, newest first).
func ComputeQuarterlyFinancials(history []foundation.StockFundamentals) []QuarterlyFinancialRow {
	if len(history) == 0 {
		return nil
	}
	byDate := map[string]foundation.StockFundamentals{}
	dates := make([]string, 0, len(history))
	for _, item := range history {
		key := normalizeReportDate(item.ReportDate)
		if key == "" {
			continue
		}
		if _, exists := byDate[key]; !exists {
			byDate[key] = item
			dates = append(dates, key)
		}
	}
	sort.Slice(dates, func(i, j int) bool { return dates[i] > dates[j] })

	type singleQ struct {
		year, quarter int
		row           QuarterlyFinancialRow
	}
	computed := map[string]singleQ{}
	for _, date := range dates {
		year, q, ok := reportDateQuarter(date)
		if !ok {
			continue
		}
		cur := byDate[date]
		if q == 1 {
			row := QuarterlyFinancialRow{
				Quarter:    fmt.Sprintf("%dQ1", year),
				ReportDate: date,
				Revenue:    round2(cur.Revenue),
				NetProfit:  round2(cur.NetProfit),
			}
			if cur.DeductedNetProfitAvailable || hasFinancialField(cur, "deducted_net_profit") {
				row.DeductedNetProfit = ptrFloat(cur.DeductedNetProfit)
			}
			if hasFinancialField(cur, "operating_cash_flow") {
				row.OperatingCashFlow = ptrFloat(cur.OperatingCashFlow)
			}
			if hasFinancialField(cur, "research_expense") {
				row.ResearchExpense = ptrFloat(cur.ResearchExpense)
				if cur.Revenue > 0 {
					row.ResearchRatio = ptrFloat(cur.ResearchExpense / cur.Revenue * 100)
				}
			}
			if hasFinancialField(cur, "gross_margin") || cur.GrossMargin != 0 {
				row.CumulativeGrossMargin = ptrFloat(cur.GrossMargin)
			}
			computed[date] = singleQ{year: year, quarter: q, row: row}
			continue
		}
		prevDate := quarterReportDate(year, q-1)
		prev, ok := byDate[prevDate]
		if !ok {
			continue
		}
		qRev := cur.Revenue - prev.Revenue
		qNP := cur.NetProfit - prev.NetProfit
		row := QuarterlyFinancialRow{
			Quarter:    fmt.Sprintf("%dQ%d", year, q),
			ReportDate: date,
			Revenue:    round2(qRev),
			NetProfit:  round2(qNP),
		}
		if (cur.DeductedNetProfitAvailable || hasFinancialField(cur, "deducted_net_profit")) &&
			(prev.DeductedNetProfitAvailable || hasFinancialField(prev, "deducted_net_profit")) {
			row.DeductedNetProfit = ptrFloat(cur.DeductedNetProfit - prev.DeductedNetProfit)
		}
		if hasFinancialField(cur, "operating_cash_flow") && hasFinancialField(prev, "operating_cash_flow") {
			row.OperatingCashFlow = ptrFloat(cur.OperatingCashFlow - prev.OperatingCashFlow)
		}
		if hasFinancialField(cur, "research_expense") && hasFinancialField(prev, "research_expense") {
			qRD := cur.ResearchExpense - prev.ResearchExpense
			row.ResearchExpense = ptrFloat(qRD)
			if qRev > 0 {
				row.ResearchRatio = ptrFloat(qRD / qRev * 100)
			}
		}
		if hasFinancialField(cur, "gross_margin") || cur.GrossMargin != 0 {
			row.CumulativeGrossMargin = ptrFloat(cur.GrossMargin)
		}
		computed[date] = singleQ{year: year, quarter: q, row: row}
	}

	out := make([]QuarterlyFinancialRow, 0, 4)
	for _, date := range dates {
		item, ok := computed[date]
		if !ok {
			continue
		}
		row := item.row
		// Same quarter prior year -> YoY
		if priorY, ok := computed[quarterReportDate(item.year-1, item.quarter)]; ok {
			row.RevenueYoY = pctChangePtr(row.Revenue, priorY.row.Revenue)
			row.NetProfitYoY = pctChangePtr(row.NetProfit, priorY.row.NetProfit)
			if row.DeductedNetProfit != nil && priorY.row.DeductedNetProfit != nil {
				row.DeductedNetProfitYoY = pctChangePtr(*row.DeductedNetProfit, *priorY.row.DeductedNetProfit)
			}
		}
		// Immediately preceding single quarter -> QoQ
		prevYear, prevQ := item.year, item.quarter-1
		if prevQ == 0 {
			prevYear--
			prevQ = 4
		}
		if prevItem, ok := computed[quarterReportDate(prevYear, prevQ)]; ok {
			row.RevenueQoQ = pctChangePtr(row.Revenue, prevItem.row.Revenue)
		}
		out = append(out, row)
		if len(out) == 4 {
			break
		}
	}
	return out
}

func formatYi(yuan float64) string {
	return fmt.Sprintf("%.2f亿元", yuan/1e8)
}

// BuildFinancialSignals creates the deterministic `f-financial-signals` payload
// combining single-quarter decomposition, R&D scissor gap, cash cushion, and
// balance-sheet red-flag indicators.
func BuildFinancialSignals(history []foundation.StockFundamentals) *FinancialSignalsSnapshot {
	if len(history) == 0 {
		return nil
	}
	latest := history[0]
	latestDate := normalizeReportDate(latest.ReportDate)
	ttm := ComputeRevenueTTM(history)
	quarterly := ComputeQuarterlyFinancials(history)
	snap := &FinancialSignalsSnapshot{
		LatestReportDate: latestDate,
		LatestReportName: latest.ReportName,
		RevenueTTM:       ttm,
		Quarterly:        quarterly,
		Definition:       "单季数据由同年相邻累计披露差值确定性计算，金额单位为元，比例为%；仅作事实特征标签，不含未来预测",
	}

	byDate := map[string]foundation.StockFundamentals{}
	for _, item := range history {
		if key := normalizeReportDate(item.ReportDate); key != "" {
			if _, exists := byDate[key]; !exists {
				byDate[key] = item
			}
		}
	}

	// Single-quarter turnaround / momentum signals
	if len(quarterly) > 0 {
		q0 := quarterly[0]
		if q0.DeductedNetProfit != nil && *q0.DeductedNetProfit > 0 {
			priorNeg := false
			if len(quarterly) > 1 && quarterly[1].DeductedNetProfit != nil && *quarterly[1].DeductedNetProfit <= 0 {
				priorNeg = true
			}
			if year, q, ok := reportDateQuarter(q0.ReportDate); ok {
				if py, ok := byDate[quarterReportDate(year-1, q)]; ok && py.DeductedNetProfit <= 0 {
					priorNeg = true
				}
			}
			if priorNeg {
				snap.Signals = append(snap.Signals, fmt.Sprintf("%s单季扣非归母净利转正至%s（盈利拐点信号）", q0.Quarter, formatYi(*q0.DeductedNetProfit)))
			}
		}
		if q0.RevenueYoY != nil && *q0.RevenueYoY >= 25 {
			snap.Signals = append(snap.Signals, fmt.Sprintf("%s单季营收同比%+.1f%%，保持高增速", q0.Quarter, *q0.RevenueYoY))
		}
	}

	// R&D ratio and YoY scissor gap
	if hasFinancialField(latest, "research_expense") && latest.Revenue > 0 {
		ratio := round2(latest.ResearchExpense / latest.Revenue * 100)
		snap.ResearchRatio = &ratio
		if year, q, ok := reportDateQuarter(latestDate); ok {
			if py, ok := byDate[quarterReportDate(year-1, q)]; ok && hasFinancialField(py, "research_expense") && py.Revenue > 0 {
				pyRatio := round2(py.ResearchExpense / py.Revenue * 100)
				snap.ResearchRatioPriorYear = &pyRatio
				delta := round2(ratio - pyRatio)
				snap.ResearchRatioDeltaPP = &delta
				if ratio >= 10 && delta <= -2.0 {
					snap.Signals = append(snap.Signals, fmt.Sprintf("高研发费率下行剪刀差：研发费率%.1f%%（较上年同期%.1f%%下降%.1f个百分点），经营杠杆释放", ratio, pyRatio, -delta))
				} else if ratio >= 15 {
					snap.Signals = append(snap.Signals, fmt.Sprintf("高研发投入：报告期研发费用%s（研发费率%.1f%%），对当期表观净利润形成较大压制", formatYi(latest.ResearchExpense), ratio))
				}
			} else if ratio >= 15 {
				snap.Signals = append(snap.Signals, fmt.Sprintf("高研发投入：报告期研发费用%s（研发费率%.1f%%）", formatYi(latest.ResearchExpense), ratio))
			}
		}
	}

	// Cumulative gross margin expansion YoY
	if year, q, ok := reportDateQuarter(latestDate); ok {
		if py, ok := byDate[quarterReportDate(year-1, q)]; ok && latest.GrossMargin > 0 && py.GrossMargin > 0 {
			delta := round2(latest.GrossMargin - py.GrossMargin)
			if delta >= 3.0 {
				snap.Signals = append(snap.Signals, fmt.Sprintf("毛利率显著扩张：累计毛利率%.2f%%（同比提升+%.2f个百分点）", latest.GrossMargin, delta))
			} else if delta <= -3.0 {
				snap.Signals = append(snap.Signals, fmt.Sprintf("毛利率明显承压：累计毛利率%.2f%%（同比下滑%.2f个百分点），需核查产品结构或竞争降价", latest.GrossMargin, delta))
			}
		}
	}

	// Operating cash flow vs book profit divergence
	if hasFinancialField(latest, "operating_cash_flow") {
		snap.OperatingCashFlow = ptrFloat(latest.OperatingCashFlow)
		if latest.NetProfit < 0 && latest.OperatingCashFlow > 0 && latest.OperatingCashFlow >= math.Abs(latest.NetProfit)*0.5 {
			snap.Signals = append(snap.Signals, fmt.Sprintf("现金流显著强于表观利润：归母净利%s但经营现金流净流入%s，需结合合同负债/预收款核验订单回款质量", formatYi(latest.NetProfit), formatYi(latest.OperatingCashFlow)))
		} else if latest.NetProfit > 0 && latest.OperatingCashFlow < 0 && math.Abs(latest.OperatingCashFlow) >= latest.NetProfit*0.5 {
			snap.Signals = append(snap.Signals, fmt.Sprintf("盈利与现金流背离：归母净利%s但经营现金流为%s，需核查存货备货与应收账款占用", formatYi(latest.NetProfit), formatYi(latest.OperatingCashFlow)))
		}
	}

	// Cash cushion, interest-bearing debt & net cash
	if hasFinancialField(latest, "monetary_funds") || hasFinancialField(latest, "trading_financial_assets") {
		cash := latest.MonetaryFunds + latest.TradingFinancialAssets
		snap.CashAndEquivalents = ptrFloat(cash)
		if hasFinancialField(latest, "interest_bearing_debt") {
			snap.InterestBearingDebt = ptrFloat(latest.InterestBearingDebt)
			netCash := cash - latest.InterestBearingDebt
			snap.NetCash = ptrFloat(netCash)
			if netCash > 0 {
				snap.Signals = append(snap.Signals, fmt.Sprintf("现金安全垫：货币资金及理财合计%s，有息负债%s，净现金%s", formatYi(cash), formatYi(latest.InterestBearingDebt), formatYi(netCash)))
			}
		} else if cash > 0 {
			snap.Signals = append(snap.Signals, fmt.Sprintf("账面货币资金及理财合计%s", formatYi(cash)))
		}
	}

	// Inventory & contract liabilities
	if hasFinancialField(latest, "inventory") && latest.Inventory > 0 {
		snap.Inventory = ptrFloat(latest.Inventory)
		if hasFinancialField(latest, "inventory_yoy") {
			snap.InventoryYoY = ptrFloat(latest.InventoryYearOverYear)
		}
		if ttm != nil && *ttm > 0 {
			ratio := round2(latest.Inventory / *ttm * 100)
			snap.InventoryToRevenueTTM = &ratio
			if ratio >= 35 || (snap.InventoryYoY != nil && *snap.InventoryYoY >= 40) {
				yoyText := ""
				if snap.InventoryYoY != nil {
					yoyText = fmt.Sprintf("（同比%+.1f%%）", *snap.InventoryYoY)
				}
				snap.Signals = append(snap.Signals, fmt.Sprintf("存货排雷重点：期末存货%s%s，占滚动营收%.1f%%，需核查是订单备货还是跌价减值隐患", formatYi(latest.Inventory), yoyText, ratio))
			}
		}
	}
	if hasFinancialField(latest, "contract_liabilities") && latest.ContractLiabilities > 0 {
		snap.ContractLiabilities = ptrFloat(latest.ContractLiabilities)
		if hasFinancialField(latest, "contract_liabilities_yoy") {
			snap.ContractLiabilitiesYoY = ptrFloat(latest.ContractLiabilitiesYearOverYear)
			if latest.ContractLiabilitiesYearOverYear >= 50 {
				snap.Signals = append(snap.Signals, fmt.Sprintf("合同负债（预收款）达%s（同比%+.1f%%），反映在手订单预收或产能绑定增强", formatYi(latest.ContractLiabilities), latest.ContractLiabilitiesYearOverYear))
			}
		}
	}
	if hasFinancialField(latest, "accounts_receivable") && latest.AccountsReceivable > 0 {
		snap.AccountsReceivable = ptrFloat(latest.AccountsReceivable)
	}
	if hasFinancialField(latest, "goodwill") && latest.Goodwill > 0 {
		snap.Goodwill = ptrFloat(latest.Goodwill)
		if hasFinancialField(latest, "parent_equity") && latest.ParentEquity > 0 && latest.Goodwill/latest.ParentEquity >= 0.25 {
			snap.Signals = append(snap.Signals, fmt.Sprintf("商誉占归母净资产%.1f%%（%s），需关注并购标的减值风险", latest.Goodwill/latest.ParentEquity*100, formatYi(latest.Goodwill)))
		}
	}
	if hasFinancialField(latest, "parent_equity") && latest.ParentEquity > 0 {
		snap.ParentEquity = ptrFloat(latest.ParentEquity)
	}
	if hasFinancialField(latest, "minority_equity") && latest.MinorityEquity > 0 {
		snap.MinorityEquity = ptrFloat(latest.MinorityEquity)
		if hasFinancialField(latest, "parent_equity") && latest.ParentEquity > 0 && latest.MinorityEquity/latest.ParentEquity >= 0.15 {
			snap.Signals = append(snap.Signals, fmt.Sprintf("少数股东权益%s（占归母净资产%.1f%%），估值与业绩测算需扣除少数股东损益稀释", formatYi(latest.MinorityEquity), latest.MinorityEquity/latest.ParentEquity*100))
		}
	}
	return snap
}

// BuildBusinessSegmentsSnapshot groups disclosed segments into product and region
// tables and flags meaningful gross-margin dispersion for SOTP valuation.
func BuildBusinessSegmentsSnapshot(segments []foundation.StockBusinessSegment) *BusinessSegmentsSnapshot {
	if len(segments) == 0 {
		return nil
	}
	out := &BusinessSegmentsSnapshot{}
	for _, seg := range segments {
		switch seg.Classification {
		case "product":
			if out.ProductReportDate == "" {
				out.ProductReportDate = seg.ReportDate
			}
			if len(out.Products) < 8 {
				out.Products = append(out.Products, seg)
			}
		case "region":
			if out.RegionReportDate == "" {
				out.RegionReportDate = seg.ReportDate
			}
			if len(out.Regions) < 4 {
				out.Regions = append(out.Regions, seg)
			}
		}
	}
	if len(out.Products) == 0 && len(out.Regions) == 0 {
		return nil
	}
	minGM, maxGM := 1000.0, -1000.0
	marginCount := 0
	for _, seg := range out.Products {
		if seg.GrossMargin != nil && seg.RevenueRatio >= 5 {
			marginCount++
			minGM = math.Min(minGM, *seg.GrossMargin)
			maxGM = math.Max(maxGM, *seg.GrossMargin)
		}
	}
	if marginCount >= 2 && maxGM-minGM >= 15 {
		out.HasMarginDispersion = true
	}
	parts := make([]string, 0, min(4, len(out.Products)))
	for _, seg := range out.Products[:min(4, len(out.Products))] {
		if seg.GrossMargin != nil {
			parts = append(parts, fmt.Sprintf("%s占比%.1f%%（毛利率%.1f%%）", seg.Name, seg.RevenueRatio, *seg.GrossMargin))
		} else {
			parts = append(parts, fmt.Sprintf("%s占比%.1f%%", seg.Name, seg.RevenueRatio))
		}
	}
	if len(parts) > 0 {
		out.Summary = fmt.Sprintf("%s主营产品构成：%s", out.ProductReportDate, strings.Join(parts, "；"))
		if out.HasMarginDispersion {
			out.Summary += "。各业务线毛利率分化显著，适合拆解分部盈利质量或分部估值（SOTP）"
		}
	}
	return out
}

func medianFloat(values []float64) *float64 {
	if len(values) == 0 {
		return nil
	}
	cp := append([]float64(nil), values...)
	sort.Float64s(cp)
	mid := len(cp) / 2
	var res float64
	if len(cp)%2 == 1 {
		res = cp[mid]
	} else {
		res = (cp[mid-1] + cp[mid]) / 2
	}
	v := round2(res)
	return &v
}

// ClassifyValuationArchetype deterministically routes a stock to the valuation
// methodology that matches its industry and financial lifecycle stage.
func ClassifyValuationArchetype(input Input, val *foundation.StockValuation, signals *FinancialSignalsSnapshot, segments *BusinessSegmentsSnapshot) ValuationArchetypeProfile {
	text := strings.ToLower(strings.Join([]string{input.Industry, input.Business, strings.Join(input.Concepts, " ")}, " "))
	var latest *foundation.StockFundamentals
	if len(input.FinancialHistory) > 0 {
		latest = &input.FinancialHistory[0]
	} else if input.Fundamentals != nil && input.Fundamentals.ReportDate != "" {
		latest = input.Fundamentals
	}
	rdRatio := 0.0
	if signals != nil && signals.ResearchRatio != nil {
		rdRatio = *signals.ResearchRatio
	}
	hasMultiProduct := segments != nil && len(segments.Products) >= 2
	isHighTech := containsAnyFold(text, "半导体", "芯片", "集成电路", "算力", "人工智能", "软件", "通信设备", "生物医药", "创新药", "机器人", "光模块", "soc", "asic", "gpu", "cpu", "eda", "科创")
	isFinancialOrUtility := containsAnyFold(text, "银行", "保险", "证券", "多元金融", "电力", "水电", "核电", "燃气", "水务", "高速公路", "铁路公路", "港口", "运营商")
	isCyclical := containsAnyFold(text, "有色", "煤炭", "钢铁", "化工", "石油", "航运", "养殖", "生猪", "锂", "光伏", "硅料", "建材", "水泥", "造纸", "稀土", "黄金", "铜", "铝")

	peHighOrNegative := val != nil && (val.PETTMNegative || (val.PETTM != nil && *val.PETTM >= 60))
	profitNegativeOrThin := latest != nil && (latest.NetProfit <= 0 || (latest.DeductedNetProfitAvailable && latest.DeductedNetProfit <= 0) || (latest.Revenue > 0 && latest.NetProfit/latest.Revenue < 0.05))
	highDividend := val != nil && val.DividendYield != nil && *val.DividendYield >= 3.5 && (val.PB == nil || *val.PB <= 2.5)

	// 1. High-R&D hard tech / growth inflection (e.g., semiconductor SoC/ASIC/IP, AI, biotech)
	if (isHighTech && (rdRatio >= 10 || peHighOrNegative || profitNegativeOrThin)) || (rdRatio >= 15 && (peHighOrNegative || profitNegativeOrThin)) {
		primary := []string{"PS-TTM / EV/Sales"}
		if hasMultiProduct || (segments != nil && segments.HasMarginDispersion) {
			primary = append(primary, "分部估值（SOTP）")
		} else {
			primary = append(primary, "研发费用调整后经营趋势")
		}
		return ValuationArchetypeProfile{
			Key:              "high_rd_growth",
			Label:            "高研发硬科技 / 成长拐点型",
			PrimaryMethods:   primary,
			SecondaryMethods: []string{"单季毛利率与研发费率剪刀差", "远期稳态盈利倍数参考"},
			Rationale:        "高研发投入或扭亏初期会导致静态 PE-TTM 失真或为负，采用 PS-TTM、剔除现金后的 EV/Sales 及按业务线毛利属性拆解的分部视角更合理",
			KeyCheckpoints:   []string{"单季扣非与毛利率拐点", "研发费用率是否随营收放量进入下行剪刀差", "分业务毛利率差异与高毛利业务占比变化", "存货减值风险与合同负债/经营现金流对订单的交叉验真", "账面净现金安全垫及少数股东权益/再融资稀释"},
			Pitfalls:         []string{"不要用高静态 PE 或负 PE 机械否定拐点期高研发企业", "不要把低毛利量产代工收入按高毛利 IP/芯片设计倍数估值"},
		}
	}

	// 2. High dividend / financial / utility
	if isFinancialOrUtility || highDividend {
		return ValuationArchetypeProfile{
			Key:              "dividend_financial",
			Label:            "高股息 / 金融公用事业型",
			PrimaryMethods:   []string{"PB-ROE 匹配", "股息率与分红可持续性"},
			SecondaryMethods: []string{"PE-TTM 历史/同业分位", "经营现金流分红覆盖"},
			Rationale:        "金融、公用事业及高派息资产的核心定价锚在于净资产盈利效率（PB-ROE）与稳定股息回报，不宜套用高弹性成长估值逻辑",
			KeyCheckpoints:   []string{"ROE 稳定性与分红率", "经营现金流对资本开支与派息的覆盖度", "资产质量/负债率与利率敏感度"},
			Pitfalls:         []string{"注意高股息是否为一次性特殊分红或利润下行前的高基数陷阱"},
		}
	}

	// 3. Cyclical resources / manufacturing
	if isCyclical {
		return ValuationArchetypeProfile{
			Key:              "cyclical",
			Label:            "强周期资源 / 制造型",
			PrimaryMethods:   []string{"PB 相对位置", "景气周期与单季毛利率拐点"},
			SecondaryMethods: []string{"EV/Sales 与单位产能估值", "成本曲线位置"},
			Rationale:        "周期行业盈利随产品价格剧烈波动，底部往往呈现高 PE/亏损、顶部反而呈现低 PE，应以 PB、毛利率拐点与资产负债表抗周期能力为主锚",
			KeyCheckpoints:   []string{"单季毛利率是否见底回升", "行业产能出清与供需格局", "资产负债率、现金储备与存货周期"},
			Pitfalls:         []string{"切忌在周期顶部用极低静态 PE 误判便宜，或在周期底部因高 PE 错杀"},
		}
	}

	// 4. Turnaround / distressed recovery
	if profitNegativeOrThin || (val != nil && val.PETTMNegative) {
		return ValuationArchetypeProfile{
			Key:              "turnaround",
			Label:            "困境反转 / 扭亏拐点型",
			PrimaryMethods:   []string{"EV/Sales / PB 安全边际", "现金安全垫与单季扭亏拐点"},
			SecondaryMethods: []string{"分部资产重估（若有差异化业务）"},
			Rationale:        "盈利尚在底部或刚过盈亏平衡点时，静态 PE 缺乏参考价值，需重点核查资产负债表安全垫、减值出清进度与单季经营现金流/扣非拐点",
			KeyCheckpoints:   []string{"单季扣非与毛利率是否实质改善", "账面净现金能否支撑过渡期", "存货、应收与商誉是否存在二次减值风险"},
			Pitfalls:         []string{"警惕靠政府补助或资产处置（非经常性损益）制造的假扭亏"},
		}
	}

	// 5. Mature profitable quality / compounder
	primary := []string{"PE-TTM 与同业对照", "盈利增速与 PEG 匹配"}
	if segments != nil && segments.HasMarginDispersion {
		primary = append(primary, "分部结构拆解")
	}
	return ValuationArchetypeProfile{
		Key:              "mature_quality",
		Label:            "成熟盈利 / 品质成长型",
		PrimaryMethods:   primary,
		SecondaryMethods: []string{"经营现金流 / 净利润含金量", "ROE 与毛利率稳定性"},
		Rationale:        "盈利与扣非利润稳定为正，适合围绕 PE-TTM、同业估值分位、扣非增长持续性与自由现金流质量进行综合定价评估",
		KeyCheckpoints:   []string{"扣非净利润增速与营收匹配度", "经营现金流与净利润的含金量比例", "毛利率、ROE 与竞争格局护城河"},
		Pitfalls:         []string{"警惕增速换挡期的高估值消化风险及应收/存货异常抬升"},
	}
}

// BuildValuationSnapshot builds the enhanced deterministic `f-valuation` card
// combining market cap, PE/PB/PS-TTM/EV-Sales, cash/debt adjustments, peer medians,
// and the routed valuation archetype.
func BuildValuationSnapshot(input Input, cutoff time.Time, signals *FinancialSignalsSnapshot, segments *BusinessSegmentsSnapshot) *ValuationSnapshot {
	val := input.Quote.Valuation
	usableVal := false
	if val != nil && !input.Quote.Meta.Stale && (foundation.PositiveMultiple(val.PETTM) || val.PETTMNegative || foundation.PositiveMultiple(val.PB) || foundation.PositiveMultiple(val.TotalMarketCap)) {
		valAt := input.Quote.Meta.FetchedAt
		if valAt.IsZero() {
			valAt = cutoff
		}
		usableVal = val.Current(input.Symbol, valAt) || (!val.Meta.Stale && !val.TradeTime.After(cutoff.Add(24*time.Hour)))
	}
	if !usableVal {
		val = nil
	}
	archetype := ClassifyValuationArchetype(input, val, signals, segments)
	if val == nil && signals == nil {
		return nil
	}
	snap := &ValuationSnapshot{
		Archetype:  archetype,
		Definition: "估值倍数均为客观截面计算值（PE-TTM为滚动归母净利口径，PS-TTM=总市值/滚动4季营收，EV=总市值-货币资金及理财+有息负债；隐含总股本=总市值/参考价，每100亿市值折合每股参考价用于情景估值算术换算）；不含目标价或收益承诺",
	}
	lastClose := 0.0
	if len(input.KLines) > 0 {
		bars := normalizeKLines(input.KLines)
		if len(bars) > 0 {
			lastClose = bars[len(bars)-1].Close
		}
	}
	refPrice := firstPositive(input.Quote.Price, lastClose)
	if refPrice > 0 && finite(refPrice) {
		p := round2(refPrice)
		snap.CurrentPrice = &p
	}
	if val != nil {
		snap.TradeDate = val.TradeTime.In(foundation.AStockLocation).Format("2006-01-02")
		snap.Source = val.Meta.Source
		if foundation.PositiveMultiple(val.PETTM) {
			v := round2(*val.PETTM)
			snap.PETTM = &v
		}
		snap.PETTMNegative = val.PETTMNegative
		if foundation.PositiveMultiple(val.PB) {
			v := round2(*val.PB)
			snap.PB = &v
		}
		if foundation.PositiveMultiple(val.TotalMarketCap) {
			v := round2(*val.TotalMarketCap)
			snap.TotalMarketCap = &v
		}
		if foundation.PositiveMultiple(val.FloatMarketCap) {
			v := round2(*val.FloatMarketCap)
			snap.FloatMarketCap = &v
		}
		if foundation.PositiveMultiple(val.DividendYield) {
			v := round2(*val.DividendYield)
			snap.DividendYield = &v
		}
	}
	if snap.TotalMarketCap != nil && *snap.TotalMarketCap > 0 && refPrice > 0 && finite(refPrice) {
		shares := math.Round(*snap.TotalMarketCap / refPrice)
		if shares >= 1e5 && finite(shares) {
			snap.ImpliedShares = &shares
			per100Yi := round2(1e10 / shares)
			if per100Yi > 0 && finite(per100Yi) {
				snap.PricePer100YiCap = &per100Yi
			}
		}
	}
	if signals != nil {
		snap.RevenueTTM = signals.RevenueTTM
		snap.CashAndEquivalents = signals.CashAndEquivalents
		snap.InterestBearingDebt = signals.InterestBearingDebt
		snap.NetCash = signals.NetCash
		if snap.TotalMarketCap != nil && signals.RevenueTTM != nil && *signals.RevenueTTM > 0 {
			ps := round2(*snap.TotalMarketCap / *signals.RevenueTTM)
			snap.PSTTM = &ps
			if signals.CashAndEquivalents != nil {
				debt := 0.0
				if signals.InterestBearingDebt != nil {
					debt = *signals.InterestBearingDebt
				}
				ev := round2(*snap.TotalMarketCap - *signals.CashAndEquivalents + debt)
				if ev > 0 {
					snap.EV = &ev
					evs := round2(ev / *signals.RevenueTTM)
					snap.EVSalesTTM = &evs
				}
			}
		}
	}

	// Aggregate peer valuation benchmarks from ResearchPeers when available.
	if len(input.ResearchPeers.Members) > 0 {
		pes, pbs, mcaps := []float64{}, []float64{}, []float64{}
		for _, peer := range input.ResearchPeers.Members {
			if peer.Valuation == nil {
				continue
			}
			if foundation.PositiveMultiple(peer.Valuation.PETTM) {
				pes = append(pes, *peer.Valuation.PETTM)
			}
			if foundation.PositiveMultiple(peer.Valuation.PB) {
				pbs = append(pbs, *peer.Valuation.PB)
			}
			if foundation.PositiveMultiple(peer.Valuation.TotalMarketCap) {
				mcaps = append(mcaps, *peer.Valuation.TotalMarketCap)
			}
		}
		if len(pes) >= 2 || len(pbs) >= 2 {
			peers := &PeerValuationSummary{
				PeerGroup:       input.ResearchPeers.Basis,
				SampleCount:     len(input.ResearchPeers.Members),
				PEMedian:        medianFloat(pes),
				PESampleCount:   len(pes),
				PBMedian:        medianFloat(pbs),
				PBSampleCount:   len(pbs),
				MarketCapMedian: medianFloat(mcaps),
			}
			if snap.PETTM != nil && peers.PEMedian != nil && *peers.PEMedian > 0 {
				rel := round2(*snap.PETTM / *peers.PEMedian)
				peers.RelativePE = &rel
			}
			if snap.PB != nil && peers.PBMedian != nil && *peers.PBMedian > 0 {
				rel := round2(*snap.PB / *peers.PBMedian)
				peers.RelativePB = &rel
			}
			snap.Peers = peers
		}
	}
	return snap
}

func filterValidResearchSourceIDs(ids []string, sources map[string]ResearchSource) []string {
	out := make([]string, 0, len(ids))
	for _, id := range uniqueStrings(ids, 6) {
		if _, ok := sources[id]; ok {
			out = append(out, id)
		}
	}
	return out
}

func containsForbiddenGuarantee(texts ...string) bool {
	for _, text := range texts {
		if containsAnyFold(text, "保证收益", "稳赚", "必然涨停", "必涨", "无风险套利") {
			return true
		}
	}
	return false
}

// normalizeValuationAndRedFlags validates optional buy-side valuation and
// red-flag sections against the frozen snapshot sources, stripping unverified
// entries gracefully instead of discarding an otherwise valid research report.
func normalizeValuationAndRedFlags(result *ResearchSynthesis, sources map[string]ResearchSource) []string {
	notes := []string{}
	if result.Valuation != nil {
		v := result.Valuation
		v.Archetype = truncateExactText(strings.TrimSpace(v.Archetype), 60)
		v.Method = truncateExactText(strings.TrimSpace(v.Method), 100)
		v.MethodRationale = truncateExactText(strings.TrimSpace(v.MethodRationale), 260)
		v.CurrentSummary = truncateExactText(strings.TrimSpace(v.CurrentSummary), 260)
		v.PeerComparison = truncateExactText(strings.TrimSpace(v.PeerComparison), 220)
		v.SourceIDs = filterValidResearchSourceIDs(v.SourceIDs, sources)

		cleanSegments := make([]ValuationSegmentBreakdown, 0, min(6, len(v.Segments)))
		for _, seg := range v.Segments {
			seg.Name = truncateExactText(strings.TrimSpace(seg.Name), 40)
			seg.RevenueShare = truncateExactText(strings.TrimSpace(seg.RevenueShare), 30)
			seg.GrossMargin = truncateExactText(strings.TrimSpace(seg.GrossMargin), 30)
			seg.ValuationLens = truncateExactText(strings.TrimSpace(seg.ValuationLens), 100)
			seg.Notes = truncateExactText(strings.TrimSpace(seg.Notes), 180)
			seg.SourceIDs = filterValidResearchSourceIDs(seg.SourceIDs, sources)
			if seg.Name == "" || seg.ValuationLens == "" || len(seg.SourceIDs) == 0 || containsForbiddenGuarantee(seg.ValuationLens, seg.Notes) {
				continue
			}
			cleanSegments = append(cleanSegments, seg)
			if len(cleanSegments) == 6 {
				break
			}
		}
		v.Segments = cleanSegments

		cleanBands := make([]ValuationScenarioBand, 0, 3)
		seenBand := map[string]bool{}
		for _, band := range v.ScenarioBands {
			band.Key = strings.ToLower(strings.TrimSpace(band.Key))
			switch band.Key {
			case "conservative", "base", "optimistic":
			default:
				continue
			}
			if seenBand[band.Key] {
				continue
			}
			band.Label = truncateExactText(strings.TrimSpace(band.Label), 30)
			if band.Label == "" {
				band.Label = map[string]string{"conservative": "保守情景", "base": "中性基准", "optimistic": "乐观弹性"}[band.Key]
			}
			band.Valuation = truncateExactText(strings.TrimSpace(band.Valuation), 140)
			band.ImpliedCap = truncateExactText(strings.TrimSpace(band.ImpliedCap), 60)
			band.ImpliedPrice = truncateExactText(strings.TrimSpace(band.ImpliedPrice), 60)
			band.HorizonBasis = truncateExactText(strings.TrimSpace(band.HorizonBasis), 40)
			band.Assumptions = truncateExactText(strings.TrimSpace(band.Assumptions), 240)
			band.SourceIDs = filterValidResearchSourceIDs(band.SourceIDs, sources)
			if band.Valuation == "" || band.Assumptions == "" || len(band.SourceIDs) == 0 || containsForbiddenGuarantee(band.Valuation, band.ImpliedCap, band.ImpliedPrice, band.HorizonBasis, band.Assumptions) {
				continue
			}
			seenBand[band.Key] = true
			cleanBands = append(cleanBands, band)
		}
		v.ScenarioBands = cleanBands

		if v.Method == "" || len(v.SourceIDs) == 0 || containsForbiddenGuarantee(v.Method, v.MethodRationale, v.CurrentSummary, v.PeerComparison) {
			result.Valuation = nil
			notes = append(notes, "估值评估部分缺少有效来源编号或含禁用表述，已略去未核验估值卡片")
		}
	}

	if len(result.RedFlags) > 0 {
		cleanFlags := make([]ResearchRedFlag, 0, min(5, len(result.RedFlags)))
		seenTitle := map[string]bool{}
		for _, flag := range result.RedFlags {
			flag.Title = truncateExactText(strings.TrimSpace(flag.Title), 60)
			flag.Detail = truncateExactText(strings.TrimSpace(flag.Detail), 220)
			flag.VerificationMetric = truncateExactText(strings.TrimSpace(flag.VerificationMetric), 160)
			flag.SourceIDs = filterValidResearchSourceIDs(flag.SourceIDs, sources)
			switch strings.ToLower(strings.TrimSpace(flag.Severity)) {
			case "high", "medium", "watch":
				flag.Severity = strings.ToLower(strings.TrimSpace(flag.Severity))
			default:
				flag.Severity = "medium"
			}
			switch strings.ToLower(strings.TrimSpace(flag.Category)) {
			case "financial", "dilution", "governance", "business", "valuation":
				flag.Category = strings.ToLower(strings.TrimSpace(flag.Category))
			default:
				flag.Category = "financial"
			}
			if flag.Title == "" || flag.Detail == "" || len(flag.SourceIDs) == 0 || seenTitle[flag.Title] || containsForbiddenGuarantee(flag.Title, flag.Detail, flag.VerificationMetric) {
				continue
			}
			seenTitle[flag.Title] = true
			cleanFlags = append(cleanFlags, flag)
			if len(cleanFlags) == 5 {
				break
			}
		}
		if len(cleanFlags) < len(result.RedFlags) {
			notes = append(notes, "部分排雷项缺少有效来源编号，已自动过滤")
		}
		result.RedFlags = cleanFlags
	}
	return notes
}
