package tencent

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"easy-stock/backend/internal/foundation"
)

// The full A-share quote uses field 39 for trailing PE, 46 for PB,
// 44 for float market cap (100M CNY), 45 for total market cap (100M CNY),
// and 64 for trailing dividend yield (%).
// Fields 52/53 are dynamic/static PE and must not replace trailing earnings.
func (c *Client) StockValuations(ctx context.Context, symbols []string) ([]foundation.StockValuation, error) {
	keys, canonical := []string{}, map[string]string{}
	for _, symbol := range symbols {
		n, err := foundation.NormalizeSymbol(symbol)
		if err != nil {
			return nil, err
		}
		if _, ok := canonical[n.Sina]; !ok {
			keys = append(keys, n.Sina)
			canonical[n.Sina] = n.Canonical
		}
	}
	if len(keys) == 0 {
		return nil, nil
	}
	if len(keys) > 80 {
		return nil, fmt.Errorf("valuation request exceeds 80 symbols")
	}
	requestURL := c.quoteBaseURL + "?" + url.Values{"q": {strings.Join(keys, ",")}}.Encode()
	start := time.Now()
	body, err := c.get(ctx, requestURL)
	if err != nil {
		return nil, err
	}
	meta := foundation.SourceMeta{Source: "tencent:stock-valuation", SourceURL: requestURL, FetchedAt: time.Now(), LatencyMS: time.Since(start).Milliseconds()}
	byKey := parseTencentQuoteLines(body)
	out := []foundation.StockValuation{}
	for _, key := range keys {
		f := byKey[key]
		if len(f) < 47 || fieldAt(f, 2) != strings.Split(canonical[key], ".")[0] {
			continue
		}
		at, err := time.ParseInLocation("20060102150405", fieldAt(f, 30), foundation.AStockLocation)
		if err != nil {
			continue
		}
		v := foundation.StockValuation{Symbol: canonical[key], TradeTime: at, Meta: meta}
		if rawPE, err := strconv.ParseFloat(strings.TrimSpace(fieldAt(f, 39)), 64); err == nil {
			if foundation.PositiveMultiple(&rawPE) {
				v.PETTM = &rawPE
				v.Meta.AvailableFields = append(v.Meta.AvailableFields, "pe_ttm")
			} else if rawPE < 0 {
				v.PETTMNegative = true
				v.Meta.AvailableFields = append(v.Meta.AvailableFields, "pe_ttm_negative")
			}
		}
		if rawPB, err := strconv.ParseFloat(strings.TrimSpace(fieldAt(f, 46)), 64); err == nil && foundation.PositiveMultiple(&rawPB) {
			v.PB = &rawPB
			v.Meta.AvailableFields = append(v.Meta.AvailableFields, "pb")
		}
		if rawFloat, err := strconv.ParseFloat(strings.TrimSpace(fieldAt(f, 44)), 64); err == nil && foundation.PositiveMultiple(&rawFloat) {
			val := rawFloat * 1e8
			v.FloatMarketCap = &val
			v.Meta.AvailableFields = append(v.Meta.AvailableFields, "float_market_cap")
		}
		if rawTotal, err := strconv.ParseFloat(strings.TrimSpace(fieldAt(f, 45)), 64); err == nil && foundation.PositiveMultiple(&rawTotal) {
			val := rawTotal * 1e8
			v.TotalMarketCap = &val
			v.Meta.AvailableFields = append(v.Meta.AvailableFields, "total_market_cap")
		}
		if len(f) > 64 {
			if rawDiv, err := strconv.ParseFloat(strings.TrimSpace(fieldAt(f, 64)), 64); err == nil && foundation.PositiveMultiple(&rawDiv) {
				v.DividendYield = &rawDiv
				v.Meta.AvailableFields = append(v.Meta.AvailableFields, "dividend_yield")
			}
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("tencent returned no stock valuations")
	}
	return out, nil
}
