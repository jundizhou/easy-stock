package eastmoney

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestStockBusinessProfileExtractsMainBusiness(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("reportName") != "RPT_F10_ORG_BASICINFO" || !strings.Contains(r.URL.Query().Get("filter"), "688297.SH") {
			t.Fatalf("unexpected request: %s", r.URL.String())
		}
		_, _ = w.Write([]byte(`{"result":{"data":[{"SECUCODE":"688297.SH","SECURITY_NAME_ABBR":"中无人机","EM2016":"国防与装备-航空航天装备-航天装备","ORG_PROFIE":"公司主要从事于无人机系统的设计研发、生产制造、销售和服务。","BUSINESS_SCOPE":"无人机系统设计生产"}]},"success":true}`))
	}))
	defer server.Close()

	client := NewClient(WithF10BaseURL(server.URL))
	profile, err := client.StockBusinessProfile(context.Background(), "688297.SH")
	if err != nil {
		t.Fatal(err)
	}
	if profile.MainBusiness != "无人机系统" || profile.Industry != "航天装备" || profile.Meta.Source != "eastmoney:f10-business" {
		t.Fatalf("unexpected business profile: %+v", profile)
	}
}

func TestExtractMainBusinessSupportsCoreBusinessWording(t *testing.T) {
	profile := "公司专注于金融行业IT系统的研究、开发及服务，核心业务主要是金融机构资产管理和托管业务系统的应用软件及服务，服务银行、证券、保险等金融客户。"
	if got := extractMainBusiness(profile); got != "金融机构资产管理和托管业务系统的应用软件及服务" {
		t.Fatalf("extractMainBusiness()=%q", got)
	}
}

func TestStockFundamentalsReturnsLatestReport(t *testing.T) {
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		if r.URL.Query().Get("sortColumns") != "REPORT_DATE" {
			t.Fatalf("unexpected request: %s", r.URL.String())
		}
		if r.URL.Query().Get("reportName") != "RPT_F10_FINANCE_MAINFINADATA" {
			t.Fatalf("unexpected report: %s", r.URL.String())
		}
		if !strings.Contains(r.URL.Query().Get("columns"), "KCFJCXSYJLR") {
			t.Fatalf("cumulative deducted profit columns missing: %s", r.URL.String())
		}
		_, _ = w.Write([]byte(`{"result":{"data":[{"SECUCODE":"688297.SH","REPORT_DATE":"2026-03-31 00:00:00","REPORT_DATE_NAME":"2026一季报","TOTALOPERATEREVE":574284022.39,"TOTALOPERATEREVETZ":143.59,"PARENTNETPROFIT":16864497.49,"PARENTNETPROFITTZ":0.11,"KCFJCXSYJLR":12000000,"KCFJCXSYJLRTZ":18.5,"EPSJB":0.025,"ROEJQ":0.29,"XSMLL":13.82,"ZCFZL":42.5,"MGJYXJJE":0.32}]},"success":true}`))
	}))
	defer server.Close()

	client := NewClient(WithF10BaseURL(server.URL))
	item, err := client.StockFundamentals(context.Background(), "688297.SH")
	if err != nil {
		t.Fatal(err)
	}
	if requestCount != 1 || item.ReportName != "2026一季报" || item.RevenueYearOverYear != 143.59 || item.DeductedNetProfit != 12000000 || item.DeductedNetProfitYearOverYear != 18.5 || !item.DeductedNetProfitAvailable || item.DeductedNetProfitReportDate == "" || item.GrossMargin != 13.82 || item.Meta.Source != "eastmoney:f10-financials" {
		t.Fatalf("unexpected fundamentals: %+v", item)
	}
}

func TestStockFundamentalsMarksMissingDeductedProfitUnavailable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"result":{"data":[{"SECUCODE":"688297.SH","REPORT_DATE":"2026-03-31 00:00:00","KCFJCXSYJLR":null,"KCFJCXSYJLRTZ":null}]},"success":true}`))
	}))
	defer server.Close()

	item, err := NewClient(WithF10BaseURL(server.URL)).StockFundamentals(context.Background(), "688297.SH")
	if err != nil {
		t.Fatal(err)
	}
	if item.DeductedNetProfitAvailable || item.DeductedNetProfit != 0 || item.DeductedNetProfitYearOverYear != 0 {
		t.Fatalf("missing deducted profit was treated as available: %+v", item)
	}
}

func TestStockFinancialHistoryRequestsComparablePeriodsAndPublicationDate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("pageSize") != "8" || !strings.Contains(r.URL.Query().Get("columns"), "NOTICE_DATE") {
			t.Errorf("history request missing periods or publication date: %s", r.URL)
		}
		_, _ = w.Write([]byte(`{"success":true,"result":{"data":[{"REPORT_DATE":"2026-06-30 00:00:00","NOTICE_DATE":"2026-08-25 00:00:00","TOTALOPERATEREVE":260,"KCFJCXSYJLR":12},{"REPORT_DATE":"2026-03-31 00:00:00","NOTICE_DATE":"2026-04-29 00:00:00","TOTALOPERATEREVE":100,"KCFJCXSYJLR":null}]}}`))
	}))
	defer server.Close()
	items, err := NewClient(WithF10BaseURL(server.URL)).StockFinancialHistory(context.Background(), "002074.SZ", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Revenue != 260 || items[0].PublishedAt.IsZero() || items[0].PublishedAt.Equal(items[1].PublishedAt) || items[1].DeductedNetProfitAvailable {
		t.Fatalf("history dates or missing-value semantics lost: %+v", items)
	}
}

func TestFinancialHistoryDistinguishesFlatGrowthFromMissing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"result":{"data":[{"TOTALOPERATEREVETZ":0,"PARENTNETPROFITTZ":"0","KCFJCXSYJLRTZ":0},{"TOTALOPERATEREVETZ":null,"PARENTNETPROFITTZ":"--"}]}}`))
	}))
	defer server.Close()
	rows, err := NewClient(WithF10BaseURL(server.URL)).StockFinancialHistory(context.Background(), "600519.SH", 2)
	if err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
	for _, name := range []string{"revenue_yoy", "net_profit_yoy", "deducted_net_profit_yoy"} {
		if !slices.Contains(rows[0].Meta.AvailableFields, name) || slices.Contains(rows[1].Meta.AvailableFields, name) {
			t.Fatal("zero/missing distinction lost", rows)
		}
	}
}

func TestStockBusinessSegmentsKeepsLatestPeriodPerClassification(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("reportName") != "RPT_F10_FN_MAINOP" {
			t.Fatalf("unexpected reportName: %s", r.URL.String())
		}
		_, _ = w.Write([]byte(`{"success":true,"result":{"data":[
			{"REPORT_DATE":"2026-06-30 00:00:00","MAINOP_TYPE":"2","ITEM_NAME":"芯片产品销售","MAIN_BUSINESS_INCOME":2113622293.11,"MBI_RATIO":0.862254,"GROSS_RPOFIT_RATIO":0.27767},
			{"REPORT_DATE":"2026-06-30 00:00:00","MAINOP_TYPE":"2","ITEM_NAME":"芯片定制业务","MAIN_BUSINESS_INCOME":321902456.53,"MBI_RATIO":0.13132,"GROSS_RPOFIT_RATIO":0.369626},
			{"REPORT_DATE":"2025-12-31 00:00:00","MAINOP_TYPE":"2","ITEM_NAME":"旧期产品","MAIN_BUSINESS_INCOME":3000000000,"MBI_RATIO":0.9,"GROSS_RPOFIT_RATIO":0.21},
			{"REPORT_DATE":"2025-12-31 00:00:00","MAINOP_TYPE":"3","ITEM_NAME":"境外","MAIN_BUSINESS_INCOME":3264538880,"MBI_RATIO":0.855307,"GROSS_RPOFIT_RATIO":0.248178}
		]}}`))
	}))
	defer server.Close()
	segs, err := NewClient(WithF10BaseURL(server.URL)).StockBusinessSegments(context.Background(), "688220.SH")
	if err != nil {
		t.Fatal(err)
	}
	if len(segs) != 3 {
		t.Fatalf("expected 2 latest products + 1 latest region, got %d: %+v", len(segs), segs)
	}
	if segs[0].Classification != "product" || segs[0].Name != "芯片产品销售" || segs[0].GrossMargin == nil || *segs[0].GrossMargin < 27.7 || *segs[0].GrossMargin > 27.8 {
		t.Fatalf("unexpected top product segment: %+v", segs[0])
	}
	if segs[2].Classification != "region" || segs[2].Name != "境外" {
		t.Fatalf("unexpected region segment: %+v", segs[2])
	}
}

func TestEnrichStockFinancialHistoryMergesRDAndBalanceItems(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("reportName") {
		case "RPT_F10_FINANCE_MAINFINADATA":
			_, _ = w.Write([]byte(`{"success":true,"result":{"data":[{"SECUCODE":"688220.SH","REPORT_DATE":"2026-09-30 00:00:00","REPORT_DATE_NAME":"2026三季报","TOTALOPERATEREVE":3814370654.82,"PARENTNETPROFIT":358499495.32,"NETCASH_OPERATE_PK":-236768647.62,"TOTAL_EQUITY_PK":6004235611.21}]}}`))
		case "RPT_F10_FINANCE_GINCOME":
			_, _ = w.Write([]byte(`{"success":true,"result":{"data":[{"REPORT_DATE":"2026-09-30 00:00:00","RESEARCH_EXPENSE":903545201.68,"RESEARCH_EXPENSE_YOY":-10.06}]}}`))
		case "RPT_F10_FINANCE_GBALANCE":
			_, _ = w.Write([]byte(`{"success":true,"result":{"data":[{"REPORT_DATE":"2026-09-30 00:00:00","MONETARYFUNDS":2703127793.83,"TRADE_FINASSET_NOTFVTPL":40034147.95,"INVENTORY":2612808444.96,"INVENTORY_YOY":70.01,"CONTRACT_LIAB":887030121.79,"CONTRACT_LIAB_YOY":346.37,"SHORT_LOAN":362341074.43,"NONCURRENT_LIAB_1YEAR":90931370.89,"TOTAL_PARENT_EQUITY":6004235611.21,"TOTAL_EQUITY":6104235611.21}]}}`))
		default:
			t.Fatalf("unexpected report: %s", r.URL.String())
		}
	}))
	defer server.Close()
	client := NewClient(WithF10BaseURL(server.URL))
	items, err := client.StockFinancialHistory(context.Background(), "688220.SH", 4)
	if err != nil {
		t.Fatal(err)
	}
	items = client.EnrichStockFinancialHistory(context.Background(), "688220.SH", items)
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	got := items[0]
	if got.ResearchExpense < 9e8 || got.MonetaryFunds < 2.7e9 || got.Inventory < 2.6e9 || got.ContractLiabilities < 8.8e8 || got.InterestBearingDebt < 4.5e8 || got.MinorityEquity < 9.9e7 {
		t.Fatalf("enrichment missing expected fields: %+v", got)
	}
	for _, field := range []string{"operating_cash_flow", "research_expense", "monetary_funds", "inventory", "contract_liabilities", "interest_bearing_debt", "minority_equity"} {
		if !slices.Contains(got.Meta.AvailableFields, field) {
			t.Fatalf("missing AvailableField %q in %v", field, got.Meta.AvailableFields)
		}
	}
}
