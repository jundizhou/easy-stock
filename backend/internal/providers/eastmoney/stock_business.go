package eastmoney

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"easy-stock/backend/internal/foundation"
)

// StockBusinessProfile reads the company's F10 profile. Main business is
// deliberately independent from CONCEPT because concept membership often
// contains broad regional or policy labels that are not the current trade.
func (c *Client) StockBusinessProfile(ctx context.Context, symbol string) (foundation.StockBusinessProfile, error) {
	normalized, err := foundation.NormalizeSymbol(symbol)
	if err != nil {
		return foundation.StockBusinessProfile{}, err
	}
	endpoint := c.f10BaseURL + "/api/data/v1/get"
	params := url.Values{}
	params.Set("reportName", "RPT_F10_ORG_BASICINFO")
	params.Set("columns", "SECUCODE,SECURITY_NAME_ABBR,EM2016,ORG_PROFIE,BUSINESS_SCOPE")
	params.Set("filter", fmt.Sprintf("(SECUCODE=\"%s\")", escapeEastMoneyFilter(normalized.Canonical)))
	params.Set("pageNumber", "1")
	params.Set("pageSize", "1")
	params.Set("source", "HSF10")
	params.Set("client", "PC")
	requestURL := endpoint + "?" + params.Encode()
	start := time.Now()
	var payload struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Result  *struct {
			Data []struct {
				Symbol        string `json:"SECUCODE"`
				Name          string `json:"SECURITY_NAME_ABBR"`
				IndustryPath  string `json:"EM2016"`
				Profile       string `json:"ORG_PROFIE"`
				BusinessScope string `json:"BUSINESS_SCOPE"`
			} `json:"data"`
		} `json:"result"`
	}
	if err := c.getJSONWithRetry(ctx, requestURL, &payload); err != nil {
		return foundation.StockBusinessProfile{}, fmt.Errorf("eastmoney stock business: %w", err)
	}
	if !payload.Success {
		return foundation.StockBusinessProfile{}, fmt.Errorf("eastmoney stock business: %s", payload.Message)
	}
	if payload.Result == nil || len(payload.Result.Data) == 0 {
		return foundation.StockBusinessProfile{}, fmt.Errorf("eastmoney stock business returned no profile for %s", normalized.Canonical)
	}
	raw := payload.Result.Data[0]
	industryPath := strings.TrimSpace(raw.IndustryPath)
	industry := lastBusinessSegment(industryPath)
	description := normalizeBusinessText(raw.Profile)
	if description == "" {
		description = normalizeBusinessText(raw.BusinessScope)
	}
	mainBusiness := extractMainBusiness(description)
	if mainBusiness == "" {
		mainBusiness = industry
	}
	return foundation.StockBusinessProfile{
		Symbol: normalized.Canonical, Name: strings.TrimSpace(raw.Name), MainBusiness: mainBusiness,
		Industry: industry, IndustryPath: industryPath, Description: description,
		Meta: foundation.SourceMeta{Source: "eastmoney:f10-business", SourceURL: requestURL, FetchedAt: time.Now(), LatencyMS: time.Since(start).Milliseconds()},
	}, nil
}

// StockFundamentals returns the most recent published main financial metrics.
func (c *Client) StockFundamentals(ctx context.Context, symbol string) (foundation.StockFundamentals, error) {
	items, err := c.StockFinancialHistory(ctx, symbol, 1)
	if err != nil {
		return foundation.StockFundamentals{}, err
	}
	return items[0], nil
}

// StockFinancialHistory returns bounded, newest-first cumulative disclosures.
func (c *Client) StockFinancialHistory(ctx context.Context, symbol string, limit int) ([]foundation.StockFundamentals, error) {
	limit = max(1, min(limit, 8))
	normalized, err := foundation.NormalizeSymbol(symbol)
	if err != nil {
		return nil, err
	}
	endpoint := c.f10BaseURL + "/api/data/v1/get"
	params := url.Values{}
	params.Set("reportName", "RPT_F10_FINANCE_MAINFINADATA")
	params.Set("columns", "SECUCODE,REPORT_DATE,NOTICE_DATE,REPORT_DATE_NAME,TOTALOPERATEREVE,TOTALOPERATEREVETZ,PARENTNETPROFIT,PARENTNETPROFITTZ,KCFJCXSYJLR,KCFJCXSYJLRTZ,EPSJB,ROEJQ,XSMLL,ZCFZL,MGJYXJJE,NETCASH_OPERATE_PK,TOTAL_ASSETS_PK,TOTAL_EQUITY_PK")
	params.Set("filter", fmt.Sprintf("(SECUCODE=\"%s\")", escapeEastMoneyFilter(normalized.Canonical)))
	params.Set("pageNumber", "1")
	params.Set("pageSize", strconv.Itoa(limit))
	params.Set("sortTypes", "-1")
	params.Set("sortColumns", "REPORT_DATE")
	params.Set("source", "HSF10")
	params.Set("client", "PC")
	requestURL := endpoint + "?" + params.Encode()
	start := time.Now()
	var payload struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Result  *struct {
			Data []struct {
				Symbol                    string          `json:"SECUCODE"`
				ReportDate                string          `json:"REPORT_DATE"`
				NoticeDate                string          `json:"NOTICE_DATE"`
				ReportName                string          `json:"REPORT_DATE_NAME"`
				Revenue                   financialNumber `json:"TOTALOPERATEREVE"`
				RevenueYearOverYear       financialNumber `json:"TOTALOPERATEREVETZ"`
				NetProfit                 financialNumber `json:"PARENTNETPROFIT"`
				NetProfitYearOverYear     financialNumber `json:"PARENTNETPROFITTZ"`
				DeductedNetProfit         financialNumber `json:"KCFJCXSYJLR"`
				DeductedNetProfitYoY      financialNumber `json:"KCFJCXSYJLRTZ"`
				EPS                       financialNumber `json:"EPSJB"`
				ROE                       financialNumber `json:"ROEJQ"`
				GrossMargin               financialNumber `json:"XSMLL"`
				DebtRatio                 financialNumber `json:"ZCFZL"`
				OperatingCashFlowPerShare financialNumber `json:"MGJYXJJE"`
				OperatingCashFlow         financialNumber `json:"NETCASH_OPERATE_PK"`
				TotalAssets               financialNumber `json:"TOTAL_ASSETS_PK"`
				ParentEquity              financialNumber `json:"TOTAL_EQUITY_PK"`
			} `json:"data"`
		} `json:"result"`
	}
	if err := c.getJSONWithRetry(ctx, requestURL, &payload); err != nil {
		return nil, fmt.Errorf("eastmoney stock fundamentals: %w", err)
	}
	if !payload.Success {
		return nil, fmt.Errorf("eastmoney stock fundamentals: %s", payload.Message)
	}
	if payload.Result == nil || len(payload.Result.Data) == 0 {
		return nil, fmt.Errorf("eastmoney stock fundamentals returned no data for %s", normalized.Canonical)
	}
	items := make([]foundation.StockFundamentals, 0, min(limit, len(payload.Result.Data)))
	for _, raw := range payload.Result.Data {
		if len(items) >= limit {
			break
		}
		deductedAvailable := raw.DeductedNetProfit.Available
		deductedNetProfit := 0.0
		deductedNetProfitYearOverYear := 0.0
		deductedReportDate := ""
		if raw.DeductedNetProfit.Available {
			deductedNetProfit = raw.DeductedNetProfit.Value
			deductedReportDate = strings.TrimSpace(raw.ReportDate)
		}
		if raw.DeductedNetProfitYoY.Available {
			deductedNetProfitYearOverYear = raw.DeductedNetProfitYoY.Value
		}
		fields := []string{}
		for name, number := range map[string]financialNumber{
			"revenue": raw.Revenue, "revenue_yoy": raw.RevenueYearOverYear, "net_profit": raw.NetProfit, "net_profit_yoy": raw.NetProfitYearOverYear,
			"deducted_net_profit": raw.DeductedNetProfit, "deducted_net_profit_yoy": raw.DeductedNetProfitYoY, "eps": raw.EPS, "roe": raw.ROE,
			"gross_margin": raw.GrossMargin, "debt_ratio": raw.DebtRatio, "operating_cash_flow_per_share": raw.OperatingCashFlowPerShare,
			"operating_cash_flow": raw.OperatingCashFlow, "total_assets": raw.TotalAssets, "parent_equity": raw.ParentEquity,
		} {
			if number.Available {
				fields = append(fields, name)
			}
		}
		sort.Strings(fields)
		items = append(items, foundation.StockFundamentals{
			PublishedAt: parseEastMoneyTime(raw.NoticeDate),
			Symbol:      normalized.Canonical, ReportDate: strings.TrimSpace(raw.ReportDate), ReportName: strings.TrimSpace(raw.ReportName),
			Revenue: raw.Revenue.Value, RevenueYearOverYear: raw.RevenueYearOverYear.Value,
			NetProfit: raw.NetProfit.Value, NetProfitYearOverYear: raw.NetProfitYearOverYear.Value,
			DeductedNetProfit: deductedNetProfit, DeductedNetProfitYearOverYear: deductedNetProfitYearOverYear,
			DeductedNetProfitAvailable: deductedAvailable, DeductedNetProfitReportDate: deductedReportDate, EPS: raw.EPS.Value,
			ROE: raw.ROE.Value, GrossMargin: raw.GrossMargin.Value, DebtRatio: raw.DebtRatio.Value,
			OperatingCashFlowPerShare: raw.OperatingCashFlowPerShare.Value,
			OperatingCashFlow:         raw.OperatingCashFlow.Value,
			TotalAssets:               raw.TotalAssets.Value,
			ParentEquity:              raw.ParentEquity.Value,
			Meta:                      foundation.SourceMeta{Source: "eastmoney:f10-financials", AvailableFields: fields, SourceURL: requestURL, FetchedAt: time.Now(), LatencyMS: time.Since(start).Milliseconds()},
		})
	}
	return items, nil
}

// StockBusinessSegments fetches disclosed main-operation composition (by product,
// region, and industry) from EastMoney F10 RPT_F10_FN_MAINOP, keeping the latest
// reporting period available per classification.
func (c *Client) StockBusinessSegments(ctx context.Context, symbol string) ([]foundation.StockBusinessSegment, error) {
	normalized, err := foundation.NormalizeSymbol(symbol)
	if err != nil {
		return nil, err
	}
	endpoint := c.f10BaseURL + "/api/data/v1/get"
	params := url.Values{}
	params.Set("reportName", "RPT_F10_FN_MAINOP")
	params.Set("columns", "SECUCODE,REPORT_DATE,MAINOP_TYPE,ITEM_NAME,MAIN_BUSINESS_INCOME,MBI_RATIO,GROSS_RPOFIT_RATIO")
	params.Set("filter", fmt.Sprintf("(SECUCODE=\"%s\")", escapeEastMoneyFilter(normalized.Canonical)))
	params.Set("pageNumber", "1")
	params.Set("pageSize", "40")
	params.Set("sortTypes", "-1")
	params.Set("sortColumns", "REPORT_DATE")
	params.Set("source", "HSF10")
	params.Set("client", "PC")
	requestURL := endpoint + "?" + params.Encode()
	start := time.Now()
	var payload struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Result  *struct {
			Data []struct {
				ReportDate  string          `json:"REPORT_DATE"`
				MainOpType  string          `json:"MAINOP_TYPE"`
				ItemName    string          `json:"ITEM_NAME"`
				Income      financialNumber `json:"MAIN_BUSINESS_INCOME"`
				Ratio       financialNumber `json:"MBI_RATIO"`
				GrossMargin financialNumber `json:"GROSS_RPOFIT_RATIO"`
			} `json:"data"`
		} `json:"result"`
	}
	if err := c.getJSONWithRetry(ctx, requestURL, &payload); err != nil {
		return nil, fmt.Errorf("eastmoney stock segments: %w", err)
	}
	if !payload.Success || payload.Result == nil || len(payload.Result.Data) == 0 {
		return nil, nil
	}
	meta := foundation.SourceMeta{
		Source:    "eastmoney:f10-segments",
		SourceURL: requestURL,
		FetchedAt: time.Now(),
		LatencyMS: time.Since(start).Milliseconds(),
	}
	latestDateByClass := map[string]string{}
	parsed := make([]foundation.StockBusinessSegment, 0, len(payload.Result.Data))
	for _, raw := range payload.Result.Data {
		name := strings.TrimSpace(raw.ItemName)
		if name == "" || !raw.Income.Available {
			continue
		}
		class := ""
		switch strings.TrimSpace(raw.MainOpType) {
		case "2":
			class = "product"
		case "3":
			class = "region"
		case "1":
			class = "industry"
		default:
			continue
		}
		reportDate := strings.Split(strings.TrimSpace(raw.ReportDate), " ")[0]
		if reportDate == "" {
			continue
		}
		if latestDateByClass[class] == "" || reportDate > latestDateByClass[class] {
			latestDateByClass[class] = reportDate
		}
		ratioPct := 0.0
		if raw.Ratio.Available {
			ratioPct = raw.Ratio.Value * 100
		}
		var gm *float64
		if raw.GrossMargin.Available {
			v := raw.GrossMargin.Value * 100
			gm = &v
		}
		parsed = append(parsed, foundation.StockBusinessSegment{
			Symbol:         normalized.Canonical,
			ReportDate:     reportDate,
			Classification: class,
			Name:           name,
			Revenue:        raw.Income.Value,
			RevenueRatio:   ratioPct,
			GrossMargin:    gm,
			Meta:           meta,
		})
	}
	filtered := make([]foundation.StockBusinessSegment, 0, len(parsed))
	for _, item := range parsed {
		if item.ReportDate == latestDateByClass[item.Classification] {
			filtered = append(filtered, item)
		}
	}
	classRank := map[string]int{"product": 0, "region": 1, "industry": 2}
	sort.SliceStable(filtered, func(i, j int) bool {
		if classRank[filtered[i].Classification] != classRank[filtered[j].Classification] {
			return classRank[filtered[i].Classification] < classRank[filtered[j].Classification]
		}
		return filtered[i].Revenue > filtered[j].Revenue
	})
	return filtered, nil
}

// EnrichStockFinancialHistory best-effort merges R&D expense (RPT_F10_FINANCE_GINCOME)
// and balance-sheet quality items (RPT_F10_FINANCE_GBALANCE) into existing
// StockFundamentals rows matched by normalized REPORT_DATE. Non-general issuers
// (e.g., banks/insurers) may return empty from GINCOME/GBALANCE and are left intact.
func (c *Client) EnrichStockFinancialHistory(ctx context.Context, symbol string, items []foundation.StockFundamentals) []foundation.StockFundamentals {
	if len(items) == 0 {
		return items
	}
	normalized, err := foundation.NormalizeSymbol(symbol)
	if err != nil {
		return items
	}
	limit := min(max(len(items), 1), 8)
	type incomeRow struct {
		ReportDate         string          `json:"REPORT_DATE"`
		ResearchExpense    financialNumber `json:"RESEARCH_EXPENSE"`
		ResearchExpenseYoY financialNumber `json:"RESEARCH_EXPENSE_YOY"`
	}
	type balanceRow struct {
		ReportDate           string          `json:"REPORT_DATE"`
		MonetaryFunds        financialNumber `json:"MONETARYFUNDS"`
		TradingFinAssets     financialNumber `json:"TRADE_FINASSET_NOTFVTPL"`
		Inventory            financialNumber `json:"INVENTORY"`
		InventoryYoY         financialNumber `json:"INVENTORY_YOY"`
		AccountsReceivable   financialNumber `json:"ACCOUNTS_RECE"`
		ContractLiabilities  financialNumber `json:"CONTRACT_LIAB"`
		ContractLiabYoY      financialNumber `json:"CONTRACT_LIAB_YOY"`
		Goodwill             financialNumber `json:"GOODWILL"`
		ShortLoan            financialNumber `json:"SHORT_LOAN"`
		NonCurrentLiab1Year  financialNumber `json:"NONCURRENT_LIAB_1YEAR"`
		LongLoan             financialNumber `json:"LONG_LOAN"`
		BondPayable          financialNumber `json:"BOND_PAYABLE"`
		TotalParentEquity    financialNumber `json:"TOTAL_PARENT_EQUITY"`
		TotalEquity          financialNumber `json:"TOTAL_EQUITY"`
		MinorityEquity       financialNumber `json:"MINORITY_EQUITY"`
	}
	incomeByDate := map[string]incomeRow{}
	balanceByDate := map[string]balanceRow{}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		params := url.Values{}
		params.Set("reportName", "RPT_F10_FINANCE_GINCOME")
		params.Set("columns", "SECUCODE,REPORT_DATE,RESEARCH_EXPENSE,RESEARCH_EXPENSE_YOY")
		params.Set("filter", fmt.Sprintf("(SECUCODE=\"%s\")", escapeEastMoneyFilter(normalized.Canonical)))
		params.Set("pageNumber", "1")
		params.Set("pageSize", strconv.Itoa(limit))
		params.Set("sortTypes", "-1")
		params.Set("sortColumns", "REPORT_DATE")
		params.Set("source", "HSF10")
		params.Set("client", "PC")
		var payload struct {
			Success bool `json:"success"`
			Result  *struct {
				Data []incomeRow `json:"data"`
			} `json:"result"`
		}
		if err := c.getJSONWithRetry(ctx, c.f10BaseURL+"/api/data/v1/get?"+params.Encode(), &payload); err == nil && payload.Success && payload.Result != nil {
			for _, row := range payload.Result.Data {
				if key := strings.Split(strings.TrimSpace(row.ReportDate), " ")[0]; key != "" {
					incomeByDate[key] = row
				}
			}
		}
	}()
	go func() {
		defer wg.Done()
		params := url.Values{}
		params.Set("reportName", "RPT_F10_FINANCE_GBALANCE")
		params.Set("columns", "SECUCODE,REPORT_DATE,MONETARYFUNDS,TRADE_FINASSET_NOTFVTPL,INVENTORY,INVENTORY_YOY,ACCOUNTS_RECE,CONTRACT_LIAB,CONTRACT_LIAB_YOY,GOODWILL,SHORT_LOAN,NONCURRENT_LIAB_1YEAR,LONG_LOAN,BOND_PAYABLE,TOTAL_PARENT_EQUITY,TOTAL_EQUITY,MINORITY_EQUITY")
		params.Set("filter", fmt.Sprintf("(SECUCODE=\"%s\")", escapeEastMoneyFilter(normalized.Canonical)))
		params.Set("pageNumber", "1")
		params.Set("pageSize", strconv.Itoa(limit))
		params.Set("sortTypes", "-1")
		params.Set("sortColumns", "REPORT_DATE")
		params.Set("source", "HSF10")
		params.Set("client", "PC")
		var payload struct {
			Success bool `json:"success"`
			Result  *struct {
				Data []balanceRow `json:"data"`
			} `json:"result"`
		}
		if err := c.getJSONWithRetry(ctx, c.f10BaseURL+"/api/data/v1/get?"+params.Encode(), &payload); err == nil && payload.Success && payload.Result != nil {
			for _, row := range payload.Result.Data {
				if key := strings.Split(strings.TrimSpace(row.ReportDate), " ")[0]; key != "" {
					balanceByDate[key] = row
				}
			}
		}
	}()
	wg.Wait()

	enriched := append([]foundation.StockFundamentals(nil), items...)
	addField := func(fields *[]string, name string) {
		for _, existing := range *fields {
			if existing == name {
				return
			}
		}
		*fields = append(*fields, name)
	}
	for i := range enriched {
		key := strings.Split(strings.TrimSpace(enriched[i].ReportDate), " ")[0]
		fields := append([]string(nil), enriched[i].Meta.AvailableFields...)
		if inc, ok := incomeByDate[key]; ok {
			if inc.ResearchExpense.Available {
				enriched[i].ResearchExpense = inc.ResearchExpense.Value
				addField(&fields, "research_expense")
			}
			if inc.ResearchExpenseYoY.Available {
				enriched[i].ResearchExpenseYearOverYear = inc.ResearchExpenseYoY.Value
				addField(&fields, "research_expense_yoy")
			}
		}
		if bal, ok := balanceByDate[key]; ok {
			if bal.MonetaryFunds.Available {
				enriched[i].MonetaryFunds = bal.MonetaryFunds.Value
				addField(&fields, "monetary_funds")
			}
			if bal.TradingFinAssets.Available {
				enriched[i].TradingFinancialAssets = bal.TradingFinAssets.Value
				addField(&fields, "trading_financial_assets")
			}
			if bal.Inventory.Available {
				enriched[i].Inventory = bal.Inventory.Value
				addField(&fields, "inventory")
			}
			if bal.InventoryYoY.Available {
				enriched[i].InventoryYearOverYear = bal.InventoryYoY.Value
				addField(&fields, "inventory_yoy")
			}
			if bal.AccountsReceivable.Available {
				enriched[i].AccountsReceivable = bal.AccountsReceivable.Value
				addField(&fields, "accounts_receivable")
			}
			if bal.ContractLiabilities.Available {
				enriched[i].ContractLiabilities = bal.ContractLiabilities.Value
				addField(&fields, "contract_liabilities")
			}
			if bal.ContractLiabYoY.Available {
				enriched[i].ContractLiabilitiesYearOverYear = bal.ContractLiabYoY.Value
				addField(&fields, "contract_liabilities_yoy")
			}
			if bal.Goodwill.Available {
				enriched[i].Goodwill = bal.Goodwill.Value
				addField(&fields, "goodwill")
			}
			if bal.TotalParentEquity.Available && enriched[i].ParentEquity == 0 {
				enriched[i].ParentEquity = bal.TotalParentEquity.Value
				addField(&fields, "parent_equity")
			}
			if bal.MinorityEquity.Available {
				enriched[i].MinorityEquity = bal.MinorityEquity.Value
				addField(&fields, "minority_equity")
			} else if bal.TotalEquity.Available && bal.TotalParentEquity.Available {
				diff := bal.TotalEquity.Value - bal.TotalParentEquity.Value
				if diff > 1 {
					enriched[i].MinorityEquity = diff
					addField(&fields, "minority_equity")
				}
			}
			debtSum := 0.0
			hasDebt := false
			for _, item := range []financialNumber{bal.ShortLoan, bal.NonCurrentLiab1Year, bal.LongLoan, bal.BondPayable} {
				if item.Available {
					debtSum += item.Value
					hasDebt = true
				}
			}
			if hasDebt {
				enriched[i].InterestBearingDebt = debtSum
				addField(&fields, "interest_bearing_debt")
			}
		}
		sort.Strings(fields)
		enriched[i].Meta.AvailableFields = fields
	}
	return enriched
}

func normalizeBusinessText(value string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(value)), "")
}

func extractMainBusiness(profile string) string {
	profile = normalizeBusinessText(profile)
	for _, prefix := range []string{"核心业务主要是", "核心业务为", "主要从事于", "主要从事", "主营业务为", "主营业务是", "主营"} {
		start := strings.Index(profile, prefix)
		if start < 0 {
			continue
		}
		value := profile[start+len(prefix):]
		if end := strings.IndexAny(value, "，,。；;"); end >= 0 {
			value = value[:end]
		}
		for _, marker := range []string{"的设计研发", "的设计", "的研发", "的研究", "的生产", "的制造", "的开发", "的运营", "的销售", "的服务"} {
			if end := strings.Index(value, marker); end > 0 {
				value = value[:end]
				break
			}
		}
		value = strings.Trim(value, "：:、 ")
		if utf8.RuneCountInString(value) >= 2 && utf8.RuneCountInString(value) <= 30 {
			return value
		}
	}
	return ""
}

func lastBusinessSegment(value string) string {
	parts := strings.FieldsFunc(strings.TrimSpace(value), func(r rune) bool { return r == '-' || r == '—' || r == '>' || r == '/' })
	for index := len(parts) - 1; index >= 0; index-- {
		if part := strings.TrimSpace(parts[index]); part != "" {
			return part
		}
	}
	return ""
}

// Preserve the difference between explicitly reported zero growth and a
// missing/placeholder field. Value's zero default alone must not prove stability.
type financialNumber struct {
	Value     float64
	Available bool
}

func (n *financialNumber) UnmarshalJSON(data []byte) error {
	*n = financialNumber{}
	raw := strings.TrimSpace(string(data))
	if strings.HasPrefix(raw, "\"") {
		if err := json.Unmarshal(data, &raw); err != nil {
			return err
		}
		raw = strings.TrimSpace(raw)
	}
	if raw == "" || raw == "null" || raw == "-" || raw == "--" {
		return nil
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return err
	}
	if !math.IsNaN(value) && !math.IsInf(value, 0) {
		n.Value = value
		n.Available = true
	}
	return nil
}
