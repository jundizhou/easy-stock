package eastmoney

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"easy-stock/backend/internal/foundation"
)

const (
	intradayTrendsSource = "eastmoney:intraday-trends"
	intradayTrendsTTL    = 35 * time.Second
)

type intradayTrendsPayload struct {
	RC   int `json:"rc"`
	Data struct {
		Code     string        `json:"code"`
		Name     string        `json:"name"`
		PreClose flexibleFloat `json:"preClose"`
		PrePrice flexibleFloat `json:"prePrice"`
		Trends   []string      `json:"trends"`
	} `json:"data"`
}

type intradayTrendsCacheEntry struct {
	series    foundation.IntradaySeries
	expiresAt time.Time
}

type intradayTrendsFlight struct {
	done   chan struct{}
	series foundation.IntradaySeries
	err    error
}

type intradayTrendsCache struct {
	mu       sync.Mutex
	entries  map[string]intradayTrendsCacheEntry
	inflight map[string]*intradayTrendsFlight
}

func newIntradayTrendsCache() *intradayTrendsCache {
	return &intradayTrendsCache{
		entries:  make(map[string]intradayTrendsCacheEntry),
		inflight: make(map[string]*intradayTrendsFlight),
	}
}

var (
	clientIntradayCacheMu sync.Mutex
	clientIntradayCaches  = make(map[*Client]*intradayTrendsCache)
)

func (c *Client) intradayCache() *intradayTrendsCache {
	clientIntradayCacheMu.Lock()
	defer clientIntradayCacheMu.Unlock()
	cache, ok := clientIntradayCaches[c]
	if !ok {
		cache = newIntradayTrendsCache()
		clientIntradayCaches[c] = cache
	}
	return cache
}

// IntradayTrends fetches 1..5 trading days of 1-minute intraday bars for any
// A-share stock, ETF, or mainland index via EastMoney's trends2 endpoint.
// Results are deduplicated in-flight and cached briefly to protect upstream rate limits.
func (c *Client) IntradayTrends(ctx context.Context, symbol string, days int) (foundation.IntradaySeries, error) {
	resolved, fallbackName, err := foundation.ResolveBenchmarkSymbol(symbol)
	if err != nil {
		return foundation.IntradaySeries{}, err
	}
	if days <= 0 {
		days = 5
	}
	if days > 5 {
		days = 5
	}
	cacheKey := fmt.Sprintf("%s:%d", resolved.Canonical, days)
	cache := c.intradayCache()
	now := time.Now()

	cache.mu.Lock()
	if entry, ok := cache.entries[cacheKey]; ok && now.Before(entry.expiresAt) {
		series := cloneIntradaySeries(entry.series)
		cache.mu.Unlock()
		return series, nil
	}
	if flight, ok := cache.inflight[cacheKey]; ok {
		cache.mu.Unlock()
		select {
		case <-flight.done:
			return cloneIntradaySeries(flight.series), flight.err
		case <-ctx.Done():
			return foundation.IntradaySeries{}, ctx.Err()
		}
	}
	flight := &intradayTrendsFlight{done: make(chan struct{})}
	cache.inflight[cacheKey] = flight
	staleEntry, hasStale := cache.entries[cacheKey]
	cache.mu.Unlock()

	series, fetchErr := c.fetchIntradayTrends(ctx, resolved, fallbackName, days)
	if fetchErr != nil && hasStale {
		stale := cloneIntradaySeries(staleEntry.series)
		stale.Meta.Stale = true
		stale.Meta.FallbackReason = "分时行情刷新失败，已返回最近缓存：" + fetchErr.Error()
		series = stale
		fetchErr = nil
	}

	flight.series = series
	flight.err = fetchErr

	cache.mu.Lock()
	delete(cache.inflight, cacheKey)
	if fetchErr == nil && !series.Meta.Stale {
		if len(cache.entries) > 512 {
			pruneExpiredIntradayEntries(cache.entries, time.Now())
		}
		cache.entries[cacheKey] = intradayTrendsCacheEntry{
			series:    cloneIntradaySeries(series),
			expiresAt: time.Now().Add(intradayTrendsTTL),
		}
	}
	close(flight.done)
	cache.mu.Unlock()

	return cloneIntradaySeries(series), fetchErr
}

func (c *Client) fetchIntradayTrends(ctx context.Context, resolved foundation.Symbol, fallbackName string, days int) (foundation.IntradaySeries, error) {
	params := url.Values{}
	params.Set("secid", resolved.EastMoneySecID)
	params.Set("ndays", strconv.Itoa(days))
	params.Set("iscr", "0")
	params.Set("fields1", "f1,f2,f3,f4,f5,f6,f7,f8,f9,f10,f11,f12,f13")
	params.Set("fields2", "f51,f52,f53,f54,f55,f56,f57,f58")
	params.Set("ut", sectorFlowIntradayToken)
	query := params.Encode()

	start := time.Now()
	var payload intradayTrendsPayload
	usedURL := ""
	var lastErr error
	for _, host := range c.sectorFlowIntradayHosts() {
		requestURL := host + sectorPriceIntradayPath + "?" + query
		candidate := intradayTrendsPayload{}
		if err := c.getJSONWithHeadersAndFamilyRetry(ctx, requestURL, nil, &candidate); err != nil {
			lastErr = err
			if errors.Is(err, errPush2Cooldown) {
				break
			}
			continue
		}
		if candidate.RC != 0 {
			lastErr = fmt.Errorf("eastmoney intraday trends rc=%d for %s", candidate.RC, resolved.Canonical)
			continue
		}
		if len(candidate.Data.Trends) == 0 {
			lastErr = fmt.Errorf("eastmoney intraday trends returned no points for %s", resolved.Canonical)
			continue
		}
		payload, usedURL = candidate, requestURL
		break
	}
	if usedURL == "" {
		if lastErr == nil {
			lastErr = fmt.Errorf("eastmoney intraday trends unavailable for %s", resolved.Canonical)
		}
		return foundation.IntradaySeries{}, lastErr
	}

	parsedDays := parseIntradayTrendDays(payload.Data.Trends, float64(payload.Data.PreClose), float64(payload.Data.PrePrice))
	if len(parsedDays) == 0 {
		return foundation.IntradaySeries{}, fmt.Errorf("eastmoney intraday trends returned no valid points for %s", resolved.Canonical)
	}
	latest := parsedDays[len(parsedDays)-1]
	name := strings.TrimSpace(payload.Data.Name)
	if name == "" {
		name = fallbackName
	}
	if name == "" {
		name = resolved.Canonical
	}
	meta := foundation.SourceMeta{
		Source:          intradayTrendsSource,
		SourceURL:       usedURL,
		AvailableFields: []string{"open", "high", "low", "close", "volume", "amount", "average", "change_percent"},
		FetchedAt:       time.Now(),
		LatencyMS:       time.Since(start).Milliseconds(),
		TradeDate:       latest.TradeDate,
	}
	return foundation.IntradaySeries{
		Symbol:         resolved.Canonical,
		Name:           name,
		InstrumentType: foundation.ClassifyMainlandInstrument(resolved.Canonical),
		PreClose:       latest.PreClose,
		TradeDate:      latest.TradeDate,
		Days:           parsedDays,
		Meta:           meta,
	}, nil
}

// parseIntradayTrendDays groups trends2 rows by trade date and attaches accurate
// per-day preClose values. In EastMoney trends2:
// - when ndays=1: preClose == prePrice == previous trading day's close
// - when ndays>1: preClose is the close before day[0], while prePrice is the
//   latest session's previous close (and intermediate days' preClose equals the
//   prior day's last bar close).
func parseIntradayTrendDays(lines []string, payloadPreClose, payloadPrePrice float64) []foundation.IntradayDay {
	byDate := make(map[string][]foundation.IntradayPoint, 5)
	dateOrder := make([]string, 0, 5)
	for _, line := range lines {
		parts := strings.Split(line, ",")
		if len(parts) < 3 {
			continue
		}
		stamp := strings.TrimSpace(parts[0])
		if len(stamp) < 16 {
			continue
		}
		tradeDate := stamp[:10]
		clock := sectorFlowClock(stamp)
		if clock == "" {
			continue
		}
		open := sectorFlowValue(parts[1])
		closeVal := sectorFlowValue(parts[2])
		if closeVal <= 0 {
			continue
		}
		if open <= 0 {
			open = closeVal
		}
		high := closeVal
		low := closeVal
		if len(parts) >= 5 {
			if parsedHigh := sectorFlowValue(parts[3]); parsedHigh > 0 {
				high = parsedHigh
			}
			if parsedLow := sectorFlowValue(parts[4]); parsedLow > 0 {
				low = parsedLow
			}
		}
		var volume, amount, average float64
		if len(parts) >= 6 {
			volume = sectorFlowValue(parts[5])
		}
		if len(parts) >= 7 {
			amount = sectorFlowValue(parts[6])
		}
		if len(parts) >= 8 {
			average = sectorFlowValue(parts[7])
		}
		if _, exists := byDate[tradeDate]; !exists {
			dateOrder = append(dateOrder, tradeDate)
		}
		byDate[tradeDate] = append(byDate[tradeDate], foundation.IntradayPoint{
			Time:      clock,
			TradeDate: tradeDate,
			Open:      open,
			High:      high,
			Low:       low,
			Close:     closeVal,
			Volume:    volume,
			Amount:    amount,
			Average:   average,
		})
	}
	if len(dateOrder) == 0 {
		return nil
	}
	sort.Strings(dateOrder)

	days := make([]foundation.IntradayDay, 0, len(dateOrder))
	prevDayClose := payloadPreClose
	if prevDayClose <= 0 {
		prevDayClose = payloadPrePrice
	}
	for idx, tradeDate := range dateOrder {
		pts := byDate[tradeDate]
		if len(pts) == 0 {
			continue
		}
		sort.SliceStable(pts, func(i, j int) bool {
			return pts[i].Time < pts[j].Time
		})
		preClose := prevDayClose
		isLast := idx == len(dateOrder)-1
		if isLast && payloadPrePrice > 0 {
			// For ndays=1 there is no prior day bar so payloadPrePrice is authoritative.
			// For ndays>1 EastMoney usually puts today's yesterday-close in prePrice
			// while preClose holds day[0]'s prior close; if prePrice differs from
			// preClose, trust prePrice (it also handles ex-dividend adjustments).
			// If prePrice equals preClose while prevDayClose exists from yesterday's
			// final bar, keep prevDayClose so multi-day drift cannot corrupt today's %.
			if len(dateOrder) == 1 || preClose <= 0 || payloadPrePrice != payloadPreClose {
				preClose = payloadPrePrice
			}
		}
		if preClose <= 0 {
			preClose = pts[0].Open
		}
		for i := range pts {
			if preClose > 0 {
				pts[i].ChangePercent = (pts[i].Close/preClose - 1) * 100
			}
		}
		days = append(days, foundation.IntradayDay{
			TradeDate: tradeDate,
			PreClose:  preClose,
			Points:    pts,
		})
		prevDayClose = pts[len(pts)-1].Close
	}
	return days
}

func pruneExpiredIntradayEntries(entries map[string]intradayTrendsCacheEntry, now time.Time) {
	for k, v := range entries {
		if now.After(v.expiresAt) {
			delete(entries, k)
		}
	}
}

func cloneIntradaySeries(src foundation.IntradaySeries) foundation.IntradaySeries {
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
