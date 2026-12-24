package httpapi

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"easy-stock/backend/internal/foundation"
	"easy-stock/backend/internal/stockanalysis"
)

type stubAnnouncementPrefetchProvider struct {
	fakeMarketOverviewProvider
	mu     sync.Mutex
	bodies map[string]string
	calls  []string
}

func (p *stubAnnouncementPrefetchProvider) MarketAnnouncementContent(_ context.Context, id string) (string, error) {
	p.mu.Lock()
	p.calls = append(p.calls, id)
	body, ok := p.bodies[id]
	p.mu.Unlock()
	if ok {
		return body, nil
	}
	return "", errors.New("not found")
}

type stubPortfolioValuationProvider struct {
	rows []foundation.StockValuation
	err  error
}

func (p *stubPortfolioValuationProvider) StockValuations(_ context.Context, _ []string) ([]foundation.StockValuation, error) {
	if p.err != nil {
		return nil, p.err
	}
	return p.rows, nil
}

func TestPrefetchStockResearchAnnouncementsSelectsTopHighValueAndSkipsAdmin(t *testing.T) {
	now := time.Now().UTC()
	provider := &stubAnnouncementPrefetchProvider{
		bodies: map[string]string{
			"AN-Q3":       "2026年第三季度报告正文：营业收入同比+2.57%，归母净利润同比+4.02%。",
			"AN-DIV":      "2026年中期权益分派实施公告正文：每10股派发现金红利0.8元。",
			"AN-IR":       "投资者关系活动记录表正文：客流稳步提升，资本开支受控。",
			"AN-LOAN":     "向控股子公司提供委托贷款进展公告正文：金额2亿元，利率3.1%。",
			"AN-CONTRACT": "重大合同中标公告正文：合同金额5亿元。",
			"AN-ADMIN":    "不应被抓取的行政公告正文。",
		},
	}
	s := &Server{marketOverview: provider}
	items := []foundation.MarketResearchItem{
		{ID: "AN-ADMIN", Title: "京沪高铁:关于职工董事辞任暨补选的公告", PublishedAt: now.Add(-time.Hour)},
		{ID: "AN-RULE", Title: "京沪高铁:内幕信息管理办法", PublishedAt: now.Add(-2 * time.Hour)},
		{ID: "AN-Q3", Title: "京沪高铁:2026年第三季度报告", PublishedAt: now.Add(-10 * 24 * time.Hour)},
		{ID: "AN-DIV", Title: "京沪高铁:2026年中期权益分派实施公告", PublishedAt: now.Add(-5 * 24 * time.Hour)},
		{ID: "AN-IR", Title: "京沪高铁:投资者关系活动记录表", PublishedAt: now.Add(-3 * 24 * time.Hour)},
		{ID: "AN-CONTRACT", Title: "京沪高铁:重大合同中标公告", PublishedAt: now.Add(-4 * 24 * time.Hour)},
		{ID: "AN-LOAN", Title: "京沪高铁:关于向控股子公司提供委托贷款进展的公告", PublishedAt: now.Add(-6 * 24 * time.Hour)},
		{ID: "AN-OLD", Title: "京沪高铁:2025年年度报告", PublishedAt: now.AddDate(0, -8, 0)},
	}
	fetched := s.prefetchStockResearchAnnouncements(context.Background(), "601816.SH", items)
	if fetched != stockAnnouncementPrefetchLimit {
		t.Fatalf("expected %d prefetched announcements, got %d", stockAnnouncementPrefetchLimit, fetched)
	}
	if items[0].Content != "" || items[1].Content != "" || items[7].Content != "" {
		t.Fatalf("admin or stale announcements should not be prefetched: %+v %+v %+v", items[0], items[1], items[7])
	}
	for _, idx := range []int{2, 3, 4, 5} {
		if !strings.Contains(items[idx].Content, "正文") {
			t.Fatalf("high-value announcement %s missing prefetched body", items[idx].ID)
		}
	}
	if items[6].Content != "" {
		t.Fatalf("expected balanced Top-%d cap to skip 5th candidate, got %q", stockAnnouncementPrefetchLimit, items[6].Content)
	}
}

func TestAttachStockValuationsWiresAShareAndSkipsETFAndHK(t *testing.T) {
	pe, pb := 18.5, 1.32
	now := time.Now().UTC()
	stalePE := 99.0
	s := &Server{
		stockValuation: &stubPortfolioValuationProvider{
			rows: []foundation.StockValuation{
				{Symbol: "601816.SH", PETTM: &pe, PB: &pb, TradeTime: now, Meta: foundation.SourceMeta{Source: "fixture"}},
			},
		},
	}
	quotes := []foundation.Quote{
		{Symbol: "601816.SH", Price: 5.37, TradeTime: now, Valuation: &foundation.StockValuation{Symbol: "601816.SH", PETTM: &stalePE}},
		{Symbol: "510300.SH", Price: 4.10, TradeTime: now},
		{Symbol: "00700.HK", Price: 410.0, TradeTime: now},
	}
	s.attachStockValuations(context.Background(), quotes)
	if quotes[0].Valuation == nil || quotes[0].Valuation.PETTM == nil || *quotes[0].Valuation.PETTM != 18.5 {
		t.Fatalf("expected fresh valuation on A-share quote, got %+v", quotes[0].Valuation)
	}
	if quotes[1].Valuation != nil || quotes[2].Valuation != nil {
		t.Fatalf("ETF/HK should not carry A-share stock valuation: etf=%+v hk=%+v", quotes[1].Valuation, quotes[2].Valuation)
	}
	s.stockValuation = &stubPortfolioValuationProvider{err: fmt.Errorf("upstream timeout")}
	s.attachStockValuations(context.Background(), quotes)
	if quotes[0].Valuation != nil {
		t.Fatalf("stale valuation should be cleared when valuation refresh fails: %+v", quotes[0].Valuation)
	}
}

type stubFallbackAnnouncementProvider struct {
	fakeMarketOverviewProvider
	fallbackBodies map[string]string
}

func (p *stubFallbackAnnouncementProvider) MarketAnnouncementContent(context.Context, string) (string, error) {
	return "", errors.New("connection reset by peer")
}

func (p *stubFallbackAnnouncementProvider) FillStockAnnouncementBodies(_ context.Context, _ string, items []foundation.MarketResearchItem, targetIndices []int) int {
	filled := 0
	for _, idx := range targetIndices {
		if body, ok := p.fallbackBodies[items[idx].ID]; ok {
			items[idx].Content = body
			filled++
		}
	}
	return filled
}

func TestPrefetchStockResearchAnnouncementsFallsBackWhenPrimaryResets(t *testing.T) {
	now := time.Now().UTC()
	provider := &stubFallbackAnnouncementProvider{
		fallbackBodies: map[string]string{
			"AN-DIV": "新浪兜底正文：每股派发现金红利0.0789元。",
			"AN-Q3":  "新浪兜底正文：前三季度归母净利润同比+4.02%。",
		},
	}
	s := &Server{marketOverview: provider}
	items := []foundation.MarketResearchItem{
		{ID: "AN-DIV", Title: "京沪高铁:2026年中期权益分派实施公告", PublishedAt: now.Add(-5 * 24 * time.Hour)},
		{ID: "AN-Q3", Title: "京沪高铁:2026年第三季度报告", PublishedAt: now.Add(-10 * 24 * time.Hour)},
	}
	fetched := s.prefetchStockResearchAnnouncements(context.Background(), "601816.SH", items)
	if fetched != 2 {
		t.Fatalf("expected 2 fallback bodies, got %d", fetched)
	}
	if !strings.Contains(items[0].Content, "0.0789元") || !strings.Contains(items[1].Content, "+4.02%") {
		t.Fatalf("fallback bodies not populated: %+v", items)
	}
}

func TestPrefetchStockResearchAnnouncementsDiversifiesBuybackCluster(t *testing.T) {
	now := time.Now().UTC()
	provider := &stubAnnouncementPrefetchProvider{
		bodies: map[string]string{
			"AN-BB1":  "首次回购正文：回购16万股。",
			"AN-BB2":  "回购报告书正文：拟回购4-8亿元。",
			"AN-TOP":  "前十大股东名单。",
			"AN-BB3":  "回购方案正文：拟回购4-8亿元。",
			"AN-SUB":  "控股子公司引入战略投资者增资扩股正文：引入长鑫战投增资5亿元。",
			"AN-IR":   "投资者关系活动记录表正文：存货系订单备货，定制业务毛利率稳定。",
			"AN-HSH":  "H股境外发行上市备案反馈进展正文。",
		},
	}
	s := &Server{marketOverview: provider}
	items := []foundation.MarketResearchItem{
		{ID: "AN-BB1", Title: "翱捷科技:关于以集中竞价交易方式首次回购公司股份的公告", PublishedAt: now.Add(-1 * 24 * time.Hour)},
		{ID: "AN-BB2", Title: "翱捷科技:关于以集中竞价交易方式回购股份的回购报告书", PublishedAt: now.Add(-2 * 24 * time.Hour)},
		{ID: "AN-TOP", Title: "翱捷科技:关于回购股份事项前十大股东和前十大无限售条件股东持股情况的公告", PublishedAt: now.Add(-2 * 24 * time.Hour)},
		{ID: "AN-BB3", Title: "翱捷科技:关于以集中竞价交易方式回购股份方案的公告", PublishedAt: now.Add(-3 * 24 * time.Hour)},
		{ID: "AN-SUB", Title: "翱捷科技:关于控股子公司拟引入战略投资者实施增资扩股暨公司放弃优先认购权的公告", PublishedAt: now.Add(-10 * 24 * time.Hour)},
		{ID: "AN-IR", Title: "翱捷科技:2026年11月2日至11月11日投资者关系活动记录表", PublishedAt: now.Add(-20 * 24 * time.Hour)},
		{ID: "AN-HSH", Title: "翱捷科技:H股境外发行上市备案进展公告", PublishedAt: now.Add(-25 * 24 * time.Hour)},
	}
	fetched := s.prefetchStockResearchAnnouncements(context.Background(), "688220.SH", items)
	if fetched != stockAnnouncementPrefetchLimit {
		t.Fatalf("expected %d prefetched announcements, got %d", stockAnnouncementPrefetchLimit, fetched)
	}
	if items[2].Content != "" {
		t.Fatalf("top-10 shareholder notice should be skipped, got %q", items[2].Content)
	}
	if !strings.Contains(items[4].Content, "长鑫战投") {
		t.Fatalf("expected subsidiary strategic investment notice to be prefetched, got %q", items[4].Content)
	}
	if !strings.Contains(items[5].Content, "订单备货") {
		t.Fatalf("expected IR Q&A notice to be prefetched, got %q", items[5].Content)
	}
	if !strings.Contains(items[6].Content, "备案反馈进展") {
		t.Fatalf("expected H-share notice to be prefetched, got %q", items[6].Content)
	}
	if !strings.Contains(items[0].Content, "首次回购") {
		t.Fatalf("expected one representative buyback notice to be prefetched, got %q", items[0].Content)
	}
	if items[1].Content != "" || items[3].Content != "" {
		t.Fatalf("duplicate buyback notices should be deferred behind distinct high-value topics: %q / %q", items[1].Content, items[3].Content)
	}
}

func TestSupplementStockResearchAnnouncementsHydratesTitleOnlyMatches(t *testing.T) {
	now := time.Now().UTC()
	provider := &stubFallbackAnnouncementProvider{
		fallbackBodies: map[string]string{
			"AN-SUB": "控股子公司拟引入战略投资者实施增资扩股正文：长鑫相关主体拟增资5亿元，增资后公司持股比例由100%变更为78%。",
		},
	}
	s := &Server{marketOverview: provider}
	titleOnly := stockanalysis.NewResearchSource(
		"announcement",
		"翱捷科技:关于控股子公司拟引入战略投资者实施增资扩股暨公司放弃优先认购权的公告",
		"翱捷科技:关于控股子公司拟引入战略投资者实施增资扩股暨公司放弃优先认购权的公告",
		"eastmoney:announcement",
		"https://data.eastmoney.com/notices/detail/688220/AN-SUB.html",
		now.Add(-5*24*time.Hour),
		now,
	)
	titleOnly.ExternalID = "AN-SUB"
	titleOnly.ContentStatus = "title_only"
	snapshot := stockanalysis.ResearchSnapshot{
		Symbol:   "688220.SH",
		Name:     "翱捷科技",
		CutoffAt: now,
		Sources:  []stockanalysis.ResearchSource{titleOnly},
	}
	sources, err := s.supplementStockResearch(context.Background(), snapshot, stockanalysis.ResearchQuestion{
		Question: "控股子公司增资金额与股权稀释比例",
		Tool:     "announcements",
		Query:    "控股子公司增资 战略投资者",
	})
	if err != nil {
		t.Fatalf("supplementStockResearch failed: %v", err)
	}
	if len(sources) == 0 {
		t.Fatalf("expected hydrated announcement source, got none")
	}
	foundHydrated := false
	for _, src := range sources {
		if stockanalysis.ResearchSourceHasBody(src) && strings.Contains(src.Content, "78%") {
			foundHydrated = true
			break
		}
	}
	if !foundHydrated {
		t.Fatalf("expected hydrated full body containing 78%%, got %+v", sources)
	}
}
