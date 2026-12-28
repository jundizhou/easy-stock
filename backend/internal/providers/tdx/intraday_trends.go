package tdx

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"easy-stock/backend/internal/foundation"
	"github.com/bensema/gotdx"
	"github.com/bensema/gotdx/types"
)

const (
	intradayTrendsSource = "tdx:intraday-1m"
	intradayTrendsTTL    = 35 * time.Second
)

type intradayCacheEntry struct {
	series    foundation.IntradaySeries
	expiresAt time.Time
}

type intradayFlight struct {
	done   chan struct{}
	series foundation.IntradaySeries
	err    error
}

type intradayCache struct {
	mu       sync.Mutex
	entries  map[string]intradayCacheEntry
	inflight map[string]*intradayFlight
}

var (
	clientIntradayMu     sync.Mutex
	clientIntradayCaches = make(map[*Client]*intradayCache)
)

func (c *Client) intradayCache() *intradayCache {
	clientIntradayMu.Lock()
	defer clientIntradayMu.Unlock()
	cache, ok := clientIntradayCaches[c]
	if !ok {
		cache = &intradayCache{
			entries:  make(map[string]intradayCacheEntry),
			inflight: make(map[string]*intradayFlight),
		}
		clientIntradayCaches[c] = cache
	}
	return cache
}

// IntradayTrends fetches 1..5 trading days of 1-minute intraday bars for any
// Shanghai or Shenzhen stock, ETF, or index directly over TongdaXin binary TCP.
// Results are singleflight-deduplicated and cached briefly.
func (c *Client) IntradayTrends(ctx context.Context, symbol string, days int) (foundation.IntradaySeries, error) {
	resolved, fallbackName, err := foundation.ResolveBenchmarkSymbol(symbol)
	if err != nil {
		return foundation.IntradaySeries{}, err
	}
	if resolved.Market != "SH" && resolved.Market != "SZ" {
		return foundation.IntradaySeries{}, fmt.Errorf("通达信分时不支持该市场（%s）", resolved.Canonical)
	}
	if days <= 0 {
		days = 3
	}
	if days > 5 {
		days = 5
	}

	cacheKey := fmt.Sprintf("%s:%d", resolved.Canonical, days)
	cache := c.intradayCache()
	now := time.Now()

	cache.mu.Lock()
	if entry, ok := cache.entries[cacheKey]; ok && now.Before(entry.expiresAt) {
		out := cloneTDXIntradaySeries(entry.series)
		cache.mu.Unlock()
		return out, nil
	}
	// If a longer window (e.g. 5-day) is already fresh in cache, reuse it for a shorter request!
	if days < 5 {
		longerKey := fmt.Sprintf("%s:5", resolved.Canonical)
		if entry, ok := cache.entries[longerKey]; ok && now.Before(entry.expiresAt) {
			out := cloneTDXIntradaySeries(entry.series)
			cache.mu.Unlock()
			return out, nil
		}
	}
	if flight, ok := cache.inflight[cacheKey]; ok {
		cache.mu.Unlock()
		select {
		case <-flight.done:
			return cloneTDXIntradaySeries(flight.series), flight.err
		case <-ctx.Done():
			return foundation.IntradaySeries{}, ctx.Err()
		}
	}
	flight := &intradayFlight{done: make(chan struct{})}
	cache.inflight[cacheKey] = flight
	staleEntry, hasStale := cache.entries[cacheKey]
	cache.mu.Unlock()

	series, fetchErr := c.fetchIntradayTrends(ctx, resolved, fallbackName, days)
	if fetchErr != nil && hasStale {
		stale := cloneTDXIntradaySeries(staleEntry.series)
		stale.Meta.Stale = true
		stale.Meta.FallbackReason = "通达信分时刷新失败，已返回最近缓存：" + fetchErr.Error()
		series = stale
		fetchErr = nil
	}

	flight.series = series
	flight.err = fetchErr

	cache.mu.Lock()
	delete(cache.inflight, cacheKey)
	if fetchErr == nil && !series.Meta.Stale {
		if len(cache.entries) > 512 {
			pruneExpiredTDXIntraday(cache.entries, time.Now())
		}
		cache.entries[cacheKey] = intradayCacheEntry{
			series:    cloneTDXIntradaySeries(series),
			expiresAt: time.Now().Add(intradayTrendsTTL),
		}
	}
	close(flight.done)
	cache.mu.Unlock()

	return cloneTDXIntradaySeries(series), fetchErr
}

func (c *Client) fetchIntradayTrends(ctx context.Context, resolved foundation.Symbol, fallbackName string, days int) (foundation.IntradaySeries, error) {
	started := time.Now()
	market := uint16(0)
	if resolved.Market == "SH" {
		market = 1
	}
	instType := foundation.ClassifyMainlandInstrument(resolved.Canonical)
	adjust := uint16(types.AdjustQFQ)
	if instType == "index" {
		adjust = types.AdjustNone
	}

	// One TDX page is 700 1-minute bars (~2.9 trading days). For days <= 3 we keep
	// the request to a single TCP round-trip (~60ms); for 4..5 days we fetch 2 pages (~120ms).
	limit := int(gotdx.DefaultMACSymbolBarsPage)
	if days >= 4 {
		limit = min(days*240+20, 1220)
	}
	bars, err := c.bars(ctx, market, resolved.RawCode, resolved.Canonical, "1", limit, adjust)
	if err != nil {
		return foundation.IntradaySeries{}, err
	}
	parsedDays := klinesToIntradayDays(bars, days)
	if len(parsedDays) == 0 {
		return foundation.IntradaySeries{}, fmt.Errorf("通达信未返回有效分时数据（%s）", resolved.Canonical)
	}
	latest := parsedDays[len(parsedDays)-1]
	name := fallbackName
	if name == "" {
		name = resolved.Canonical
	}
	meta := foundation.SourceMeta{
		Source:          intradayTrendsSource,
		AvailableFields: []string{"open", "high", "low", "close", "volume", "amount", "average", "change_percent"},
		FetchedAt:       time.Now(),
		LatencyMS:       time.Since(started).Milliseconds(),
		TradeDate:       latest.TradeDate,
	}
	return foundation.IntradaySeries{
		Symbol:         resolved.Canonical,
		Name:           name,
		InstrumentType: instType,
		PreClose:       latest.PreClose,
		TradeDate:      latest.TradeDate,
		Days:           parsedDays,
		Meta:           meta,
	}, nil
}

// klinesToIntradayDays converts sorted 1-minute TDX K-line bars into per-day
// intraday series with accurate daily PreClose and cumulative amount-weighted VWAP.
func klinesToIntradayDays(bars []foundation.KLine, maxDays int) []foundation.IntradayDay {
	if len(bars) == 0 {
		return nil
	}
	byDate := make(map[string][]foundation.KLine, 6)
	dateOrder := make([]string, 0, 6)
	for _, bar := range bars {
		if bar.Close <= 0 {
			continue
		}
		tradeDate := bar.Time.In(foundation.AStockLocation).Format("2006-01-02")
		if _, exists := byDate[tradeDate]; !exists {
			dateOrder = append(dateOrder, tradeDate)
		}
		byDate[tradeDate] = append(byDate[tradeDate], bar)
	}
	if len(dateOrder) == 0 {
		return nil
	}
	sort.Strings(dateOrder)
	if maxDays > 0 && len(dateOrder) > maxDays {
		dateOrder = dateOrder[len(dateOrder)-maxDays:]
	}

	days := make([]foundation.IntradayDay, 0, len(dateOrder))
	prevDayClose := 0.0
	for _, tradeDate := range dateOrder {
		dayBars := byDate[tradeDate]
		if len(dayBars) == 0 {
			continue
		}
		sort.SliceStable(dayBars, func(i, j int) bool {
			return dayBars[i].Time.Before(dayBars[j].Time)
		})
		preClose := dayBars[0].PreviousClose
		if preClose <= 0 {
			preClose = prevDayClose
		}
		if preClose <= 0 {
			preClose = dayBars[0].Open
		}
		if preClose <= 0 {
			preClose = dayBars[0].Close
		}

		pts := make([]foundation.IntradayPoint, 0, len(dayBars))
		cumAmt := 0.0
		cumWeighted := 0.0
		for _, bar := range dayBars {
			amt := bar.Amount
			if amt <= 0 && bar.Volume > 0 {
				amt = bar.Volume * bar.Close
			}
			typPrice := (bar.High + bar.Low + bar.Close) / 3.0
			if typPrice <= 0 {
				typPrice = bar.Close
			}
			cumAmt += amt
			cumWeighted += amt * typPrice
			vwap := bar.Close
			if cumAmt > 0 {
				vwap = cumWeighted / cumAmt
			}
			chg := 0.0
			if preClose > 0 {
				chg = (bar.Close/preClose - 1) * 100
			}
			pts = append(pts, foundation.IntradayPoint{
				Time:          bar.Time.In(foundation.AStockLocation).Format("15:04"),
				TradeDate:     tradeDate,
				Open:          bar.Open,
				High:          bar.High,
				Low:           bar.Low,
				Close:         bar.Close,
				Volume:        bar.Volume,
				Amount:        amt,
				Average:       vwap,
				ChangePercent: chg,
			})
		}
		days = append(days, foundation.IntradayDay{
			TradeDate: tradeDate,
			PreClose:  preClose,
			Points:    pts,
		})
		prevDayClose = dayBars[len(dayBars)-1].Close
	}
	return days
}

func pruneExpiredTDXIntraday(entries map[string]intradayCacheEntry, now time.Time) {
	for k, v := range entries {
		if now.After(v.expiresAt) {
			delete(entries, k)
		}
	}
}

func cloneTDXIntradaySeries(src foundation.IntradaySeries) foundation.IntradaySeries {
	out := src
	if len(src.Days) > 0 {
		out.Days = make([]foundation.IntradayDay, len(src.Days))
		for i, day := range src.Days {
			clonedDay := day
			if len(day.Points) > 0 {
				clonedDay.Points = append([]foundation.IntradayPoint(nil), day.Points...)
			}
			out.Days[i] = clonedDay
		}
	}
	if len(src.Meta.AvailableFields) > 0 {
		out.Meta.AvailableFields = append([]string(nil), src.Meta.AvailableFields...)
	}
	return out
}
