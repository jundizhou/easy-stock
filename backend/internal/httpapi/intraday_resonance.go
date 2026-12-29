package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"easy-stock/backend/internal/foundation"
	"easy-stock/backend/internal/resonance"
	"easy-stock/backend/internal/themelibrary"
)

type intradayTrendsChain struct {
	providers []resonance.IntradayProvider
}

func newIntradayTrendsChain(providers ...resonance.IntradayProvider) resonance.IntradayProvider {
	kept := make([]resonance.IntradayProvider, 0, len(providers))
	for _, p := range providers {
		if p != nil {
			kept = append(kept, p)
		}
	}
	if len(kept) == 1 {
		return kept[0]
	}
	return intradayTrendsChain{providers: kept}
}

// IntradayTrends tries TDX first (fast binary TCP, no EastMoney push2 rate limits)
// and falls back to EastMoney for unsupported markets (such as BJ) or outages.
func (c intradayTrendsChain) IntradayTrends(ctx context.Context, symbol string, days int) (foundation.IntradaySeries, error) {
	var firstErr error
	for _, provider := range c.providers {
		if err := ctx.Err(); err != nil {
			return foundation.IntradaySeries{}, err
		}
		series, err := provider.IntradayTrends(ctx, symbol, days)
		if err == nil && len(series.Days) > 0 {
			return series, nil
		}
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if firstErr != nil {
		return foundation.IntradaySeries{}, firstErr
	}
	return foundation.IntradaySeries{}, fmt.Errorf("分时数据源暂不可用（%s）", symbol)
}

type resonanceThemeSource struct {
	store *themelibrary.Store
}

func (source resonanceThemeSource) RelatedSymbols(ctx context.Context, symbol string) (map[string][]string, error) {
	if source.store == nil {
		return nil, nil
	}
	raw, err := source.store.RelatedStockThemes(ctx, symbol)
	if err != nil || len(raw) == 0 {
		return nil, err
	}
	out := make(map[string][]string, len(raw))
	for code, names := range raw {
		norm, normErr := foundation.NormalizeSymbol(code)
		if normErr != nil {
			continue
		}
		out[norm.Canonical] = names
	}
	return out, nil
}

// GET /api/v1/market/resonance/status
func (s *Server) marketResonanceStatusHandler(w http.ResponseWriter, r *http.Request) {
	if s.resonance == nil || s.resonanceMatrix == nil {
		writeError(w, http.StatusServiceUnavailable, "intraday resonance service is unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": s.resonanceMatrix.Status(),
	})
}

// GET /api/v1/market/resonance/compare?target=600519.SH&benchmark=000300.SH
func (s *Server) marketResonanceCompareHandler(w http.ResponseWriter, r *http.Request) {
	if s.resonance == nil {
		writeError(w, http.StatusServiceUnavailable, "intraday resonance service is unavailable")
		return
	}
	target := strings.TrimSpace(r.URL.Query().Get("target"))
	benchmark := strings.TrimSpace(r.URL.Query().Get("benchmark"))
	if target == "" {
		writeError(w, http.StatusBadRequest, "target is required")
		return
	}
	if benchmark == "" {
		benchmark = "000300.SH"
	}

	targetSym, _, err := foundation.ResolveBenchmarkSymbol(target)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid target: %v", err))
		return
	}
	benchSym, _, err := foundation.ResolveBenchmarkSymbol(benchmark)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid benchmark: %v", err))
		return
	}
	if targetSym.Canonical == benchSym.Canonical {
		writeError(w, http.StatusBadRequest, "target and benchmark must be different securities")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	key := fmt.Sprintf("resonance:compare:%s:%s", targetSym.Canonical, benchSym.Canonical)
	result, meta, err := loadMarketOverview(ctx, s.marketSnapshots, key, func(loadCtx context.Context) (resonance.CompareResult, foundation.SourceMeta, error) {
		res, compareErr := s.resonance.Compare(loadCtx, targetSym.Canonical, benchSym.Canonical)
		return res, res.Meta, compareErr
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	result.Meta = meta
	writeJSON(w, http.StatusOK, map[string]any{
		"data": result,
		"meta": meta,
	})
}

// GET /api/v1/market/resonance/scan?symbol=600519.SH&scope=market&limit=10&orthogonal=1&fast=0
func (s *Server) marketResonanceScanHandler(w http.ResponseWriter, r *http.Request) {
	if s.resonance == nil {
		writeError(w, http.StatusServiceUnavailable, "intraday resonance service is unavailable")
		return
	}
	symbol := strings.TrimSpace(r.URL.Query().Get("symbol"))
	if symbol == "" {
		writeError(w, http.StatusBadRequest, "symbol is required")
		return
	}
	sym, _, err := foundation.ResolveBenchmarkSymbol(symbol)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid symbol: %v", err))
		return
	}

	scope := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("scope")))
	if scope == "" {
		scope = "market"
	}
	if scope != "market" && scope != "sector" {
		writeError(w, http.StatusBadRequest, "scope must be market or sector")
		return
	}

	limit := 10
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		parsed, parseErr := strconv.Atoi(rawLimit)
		if parseErr != nil || parsed <= 0 || parsed > 20 {
			writeError(w, http.StatusBadRequest, "limit must be between 1 and 20")
			return
		}
		limit = parsed
	}

	orthogonal := true
	if rawOrth := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("orthogonal"))); rawOrth == "0" || rawOrth == "false" {
		orthogonal = false
	}
	fastOnly := false
	if rawFast := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("fast"))); rawFast == "1" || rawFast == "true" {
		fastOnly = true
	}

	timeout := 35 * time.Second
	if fastOnly {
		timeout = 8 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	cacheKey := fmt.Sprintf("resonance:scan:%s:%s:%d:%t:%t", sym.Canonical, scope, limit, orthogonal, fastOnly)
	result, meta, err := loadMarketOverview(ctx, s.marketSnapshots, cacheKey, func(loadCtx context.Context) (resonance.ScanResult, foundation.SourceMeta, error) {
		res, scanErr := s.resonance.ScanResonant(loadCtx, resonance.ScanRequest{
			Symbol:           sym.Canonical,
			Scope:            scope,
			Limit:            limit,
			OrthogonalMarket: orthogonal,
			FastOnly:         fastOnly,
		})
		return res, res.Meta, scanErr
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	result.Meta = meta
	writeJSON(w, http.StatusOK, map[string]any{
		"data": result,
		"meta": meta,
	})
}

// GET /api/v1/market/resonance/daily/compare?target=688220.SH&benchmark=000300.SH&range=1m&start_date=&end_date=
func (s *Server) marketDailyResonanceCompareHandler(w http.ResponseWriter, r *http.Request) {
	if s.resonance == nil {
		writeError(w, http.StatusServiceUnavailable, "daily resonance service is unavailable")
		return
	}
	target := strings.TrimSpace(r.URL.Query().Get("target"))
	benchmark := strings.TrimSpace(r.URL.Query().Get("benchmark"))
	if target == "" {
		writeError(w, http.StatusBadRequest, "target is required")
		return
	}
	if benchmark == "" {
		benchmark = "000300.SH"
	}

	targetSym, _, err := foundation.ResolveBenchmarkSymbol(target)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid target: %v", err))
		return
	}
	benchSym, _, err := foundation.ResolveBenchmarkSymbol(benchmark)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid benchmark: %v", err))
		return
	}
	if targetSym.Canonical == benchSym.Canonical {
		writeError(w, http.StatusBadRequest, "target and benchmark must be different securities")
		return
	}

	spec, err := resonance.ParseDailyRange(
		r.URL.Query().Get("range"),
		r.URL.Query().Get("start_date"),
		r.URL.Query().Get("end_date"),
	)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	key := fmt.Sprintf("resonance:daily:compare:%s:%s:%s:%s:%s", targetSym.Canonical, benchSym.Canonical, spec.Key, spec.StartDate, spec.EndDate)
	result, meta, err := loadMarketOverview(ctx, s.marketSnapshots, key, func(loadCtx context.Context) (resonance.DailyCompareResult, foundation.SourceMeta, error) {
		res, compareErr := s.resonance.CompareDaily(loadCtx, targetSym.Canonical, benchSym.Canonical, spec)
		return res, res.Meta, compareErr
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	result.Meta = meta
	writeJSON(w, http.StatusOK, map[string]any{
		"data": result,
		"meta": meta,
	})
}

// GET /api/v1/market/resonance/daily/scan?symbol=688220.SH&scope=market&limit=12&orthogonal=1&range=1m&start_date=&end_date=
func (s *Server) marketDailyResonanceScanHandler(w http.ResponseWriter, r *http.Request) {
	if s.resonance == nil {
		writeError(w, http.StatusServiceUnavailable, "daily resonance service is unavailable")
		return
	}
	symbol := strings.TrimSpace(r.URL.Query().Get("symbol"))
	if symbol == "" {
		writeError(w, http.StatusBadRequest, "symbol is required")
		return
	}
	sym, _, err := foundation.ResolveBenchmarkSymbol(symbol)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid symbol: %v", err))
		return
	}

	scope := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("scope")))
	if scope == "" {
		scope = "market"
	}
	if scope != "market" && scope != "sector" {
		writeError(w, http.StatusBadRequest, "scope must be market or sector")
		return
	}

	limit := 12
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		parsed, parseErr := strconv.Atoi(rawLimit)
		if parseErr != nil || parsed <= 0 || parsed > 20 {
			writeError(w, http.StatusBadRequest, "limit must be between 1 and 20")
			return
		}
		limit = parsed
	}

	orthogonal := true
	if rawOrth := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("orthogonal"))); rawOrth == "0" || rawOrth == "false" {
		orthogonal = false
	}

	spec, err := resonance.ParseDailyRange(
		r.URL.Query().Get("range"),
		r.URL.Query().Get("start_date"),
		r.URL.Query().Get("end_date"),
	)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()

	cacheKey := fmt.Sprintf("resonance:daily:scan:%s:%s:%d:%t:%s:%s:%s", sym.Canonical, scope, limit, orthogonal, spec.Key, spec.StartDate, spec.EndDate)
	result, meta, err := loadMarketOverview(ctx, s.marketSnapshots, cacheKey, func(loadCtx context.Context) (resonance.DailyScanResult, foundation.SourceMeta, error) {
		res, scanErr := s.resonance.ScanDailyResonant(loadCtx, resonance.DailyScanRequest{
			Symbol:           sym.Canonical,
			Scope:            scope,
			Limit:            limit,
			OrthogonalMarket: orthogonal,
			Range:            spec,
		})
		return res, res.Meta, scanErr
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	result.Meta = meta
	writeJSON(w, http.StatusOK, map[string]any{
		"data": result,
		"meta": meta,
	})
}
