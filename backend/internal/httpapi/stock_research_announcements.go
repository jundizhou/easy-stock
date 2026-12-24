package httpapi

import (
	"context"
	"net/url"
	"path"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"easy-stock/backend/internal/foundation"
)

const (
	stockAnnouncementPrefetchLimit       = 4
	stockAnnouncementPrefetchConcurrency = 4
	stockAnnouncementPrefetchTimeout     = 5 * time.Second
	stockAnnouncementPrefetchWindowDays  = 120
	stockAnnouncementPrefetchMaxRunes    = 4000
	stockValuationFetchTimeout           = 4 * time.Second
)

// attachStockValuations fetches a bounded valuation snapshot (PE-TTM / PB) for
// A-share equity quotes. Optional failure leaves valuation nil and never blocks
// the caller's price snapshot.
func (s *Server) attachStockValuations(ctx context.Context, quotes []foundation.Quote) {
	for i := range quotes {
		// Never carry an older optional valuation across a new price snapshot.
		quotes[i].Valuation = nil
	}
	if s.stockValuation == nil || len(quotes) == 0 {
		return
	}
	symbols := make([]string, 0, len(quotes))
	seen := make(map[string]bool, len(quotes))
	for _, quote := range quotes {
		if quote.Symbol == "" || seen[quote.Symbol] || foundation.IsListedFundCandidate(quote.Symbol) || foundation.IsHongKongSymbol(quote.Symbol) {
			continue
		}
		seen[quote.Symbol] = true
		symbols = append(symbols, quote.Symbol)
	}
	if len(symbols) == 0 {
		return
	}
	loadCtx, cancel := context.WithTimeout(ctx, stockValuationFetchTimeout)
	defer cancel()
	valuations, err := s.stockValuation.StockValuations(loadCtx, symbols)
	if err != nil || len(valuations) == 0 {
		return
	}
	bySymbol := make(map[string]foundation.StockValuation, len(valuations))
	for _, item := range valuations {
		if item.Symbol != "" {
			bySymbol[item.Symbol] = item
		}
	}
	for i := range quotes {
		if val, ok := bySymbol[quotes[i].Symbol]; ok {
			copyVal := val
			quotes[i].Valuation = &copyVal
		}
	}
}

func announcementExternalID(item foundation.MarketResearchItem) string {
	if id := strings.TrimSpace(item.ID); id != "" {
		return id
	}
	if parsed, err := url.Parse(strings.TrimSpace(item.URL)); err == nil && parsed.Hostname() == "data.eastmoney.com" {
		id := strings.TrimSuffix(path.Base(parsed.Path), ".html")
		if id != "" && id != "." && id != "/" {
			return id
		}
	}
	return ""
}

func stockAnnouncementPrefetchScore(title string) int {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return -100
	}
	for _, skip := range []string{
		"法律意见书", "核查意见", "内幕信息", "行为规范", "议事规则",
		"公司章程", "管理制度", "管理办法", "关于召开", "临时股东会通知",
		"股东大会通知", "会议资料", "职工董事", "辞任", "离任", "聘任",
		"补选", "监事会", "提示性公告", "独立董事", "简历",
		"前十大股东", "前十大无限售",
	} {
		if strings.Contains(trimmed, skip) {
			return -50
		}
	}
	for _, high := range []string{
		"业绩预告", "业绩快报", "业绩修正", "年度报告", "半年度报告",
		"第三季度报告", "第一季度报告", "主要经营数据", "经营情况",
	} {
		if strings.Contains(trimmed, high) {
			return 100
		}
	}
	for _, researchHigh := range []string{
		"投资者关系活动记录", "调研纪要", "调研记录", "业绩说明会",
		"增资", "引战", "战略投资", "H股", "境外发行",
		"重大合同", "中标", "订单",
	} {
		if strings.Contains(trimmed, researchHigh) {
			return 95
		}
	}
	for _, midHigh := range []string{
		"权益分派", "利润分配", "分红", "回购",
	} {
		if strings.Contains(trimmed, midHigh) {
			return 85
		}
	}
	for _, mid := range []string{
		"增持", "减持", "股权激励", "员工持股", "并购", "重组", "收购",
		"股权转让", "产能", "投产", "合作协议", "委托贷款", "担保",
		"问询", "监管", "诉讼", "停牌", "复牌", "退市", "定增", "可转债",
		"存货", "资产减值", "信用减值",
	} {
		if strings.Contains(trimmed, mid) {
			return 75
		}
	}
	return 20
}

type announcementBodyFallbackProvider interface {
	FillStockAnnouncementBodies(ctx context.Context, symbol string, items []foundation.MarketResearchItem, targetIndices []int) int
}

// prefetchStockResearchAnnouncements fetches body text for up to 4 high-value
// recent title-only announcements within a tight 5-second budget so standard
// stock research does not starve on title-only stubs. When the primary notice
// body host resets connections, it automatically falls back to Sina bulletins.
func (s *Server) prefetchStockResearchAnnouncements(ctx context.Context, symbol string, announcements []foundation.MarketResearchItem) int {
	primaryProvider, hasPrimary := s.marketOverview.(MarketAnnouncementContentProvider)
	fallbackProvider, hasFallback := s.marketOverview.(announcementBodyFallbackProvider)
	if (!hasPrimary && !hasFallback) || len(announcements) == 0 {
		return 0
	}
	now := time.Now().UTC()
	cutoff := now.AddDate(0, 0, -stockAnnouncementPrefetchWindowDays)
	type candidate struct {
		index int
		id    string
		score int
		at    time.Time
	}
	candidates := make([]candidate, 0, len(announcements))
	maxSnapshotAnnouncements := min(18, len(announcements))
	for i := 0; i < maxSnapshotAnnouncements; i++ {
		item := announcements[i]
		content := strings.TrimSpace(item.Content)
		title := strings.TrimSpace(item.Title)
		if content != "" && content != title {
			continue
		}
		if !item.PublishedAt.IsZero() && item.PublishedAt.Before(cutoff) {
			continue
		}
		score := stockAnnouncementPrefetchScore(title)
		if score < 0 {
			continue
		}
		id := announcementExternalID(item)
		if id == "" && !hasFallback {
			continue
		}
		candidates = append(candidates, candidate{index: i, id: id, score: score, at: item.PublishedAt})
	}
	if len(candidates) == 0 {
		return 0
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		if !candidates[i].at.Equal(candidates[j].at) {
			return candidates[i].at.After(candidates[j].at)
		}
		return candidates[i].index < candidates[j].index
	})
	if len(candidates) > stockAnnouncementPrefetchLimit {
		selected := make([]candidate, 0, stockAnnouncementPrefetchLimit)
		deferred := make([]candidate, 0, len(candidates))
		buybackPicked := 0
		for _, c := range candidates {
			if strings.Contains(announcements[c.index].Title, "回购") {
				if buybackPicked >= 1 {
					deferred = append(deferred, c)
					continue
				}
				buybackPicked++
			}
			selected = append(selected, c)
			if len(selected) == stockAnnouncementPrefetchLimit {
				break
			}
		}
		for _, c := range deferred {
			if len(selected) == stockAnnouncementPrefetchLimit {
				break
			}
			selected = append(selected, c)
		}
		candidates = selected
	}
	started := time.Now()
	totalCtx, cancelTotal := context.WithTimeout(ctx, stockAnnouncementPrefetchTimeout)
	defer cancelTotal()
	fetched := 0
	if hasPrimary {
		primaryBudget := stockAnnouncementPrefetchTimeout
		if hasFallback {
			primaryBudget = 2500 * time.Millisecond
		}
		fetchCtx, cancel := context.WithTimeout(totalCtx, primaryBudget)
		workers := make(chan struct{}, stockAnnouncementPrefetchConcurrency)
		var (
			mu             sync.Mutex
			wg             sync.WaitGroup
			consecutiveErr atomic.Int32
		)
		for _, item := range candidates {
			if item.id == "" || consecutiveErr.Load() >= 2 {
				continue
			}
			wg.Add(1)
			go func(c candidate) {
				defer wg.Done()
				if consecutiveErr.Load() >= 2 {
					return
				}
				select {
				case workers <- struct{}{}:
					defer func() { <-workers }()
				case <-fetchCtx.Done():
					return
				}
				if consecutiveErr.Load() >= 2 {
					return
				}
				body, err := primaryProvider.MarketAnnouncementContent(fetchCtx, c.id)
				if err != nil {
					consecutiveErr.Add(1)
					return
				}
				trimmed := strings.TrimSpace(body)
				if trimmed == "" {
					consecutiveErr.Add(1)
					return
				}
				consecutiveErr.Store(0)
				runes := []rune(trimmed)
				if len(runes) > stockAnnouncementPrefetchMaxRunes {
					trimmed = string(runes[:stockAnnouncementPrefetchMaxRunes])
				}
				mu.Lock()
				announcements[c.index].Content = trimmed
				if announcements[c.index].ID == "" {
					announcements[c.index].ID = c.id
				}
				fetched++
				mu.Unlock()
			}(item)
		}
		wg.Wait()
		cancel()
	}
	if hasFallback && totalCtx.Err() == nil {
		missing := make([]int, 0, len(candidates))
		for _, c := range candidates {
			content := strings.TrimSpace(announcements[c.index].Content)
			title := strings.TrimSpace(announcements[c.index].Title)
			if content == "" || content == title {
				missing = append(missing, c.index)
			}
		}
		if len(missing) > 0 {
			fetched += fallbackProvider.FillStockAnnouncementBodies(totalCtx, symbol, announcements, missing)
			for _, idx := range missing {
				runes := []rune(strings.TrimSpace(announcements[idx].Content))
				if len(runes) > stockAnnouncementPrefetchMaxRunes {
					announcements[idx].Content = string(runes[:stockAnnouncementPrefetchMaxRunes])
				}
			}
		}
	}
	status := "completed"
	if fetched < len(candidates) {
		status = "partial"
	}
	s.logStockAnalysisStage(symbol, "announcement_prefetch", status, started, fetched, nil)
	return fetched
}
