package resonance

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"easy-stock/backend/internal/foundation"
)

const (
	defaultMarketControlSymbol = "000300.SH"
	defaultRefineConcurrency   = 6
	defaultScanLimit           = 10
	maxScanLimit               = 20
)

// majorResonanceIndices lists the core A-share broad and board indices that are
// evaluated alongside resonant stocks in the unified auto-resonance ranking.
var majorResonanceIndices = []struct {
	Symbol string
	Name   string
}{
	{Symbol: "000688.SH", Name: "科创50"},
	{Symbol: "000698.SH", Name: "科创100"},
	{Symbol: "000680.SH", Name: "科创综指"},
	{Symbol: "399006.SZ", Name: "创业板指"},
	{Symbol: "000001.SH", Name: "上证指数"},
	{Symbol: "399001.SZ", Name: "深证成指"},
	{Symbol: "000300.SH", Name: "沪深300"},
	{Symbol: "000016.SH", Name: "上证50"},
	{Symbol: "000905.SH", Name: "中证500"},
	{Symbol: "000852.SH", Name: "中证1000"},
	{Symbol: "399303.SZ", Name: "国证2000"},
}

// IntradayProvider fetches 1..5 days of 1-minute intraday bars for a security.
type IntradayProvider interface {
	IntradayTrends(ctx context.Context, symbol string, days int) (foundation.IntradaySeries, error)
}

// QuoteNameProvider optionally supplies live quotes to resolve display names
// for ETFs/stocks when the primary intraday feed (such as TDX) omits names.
type QuoteNameProvider interface {
	Realtime(ctx context.Context, symbols []string) ([]foundation.Quote, error)
}

// SnapshotProvider supplies the latest full-market snapshot rows for cold-start recall.
type SnapshotProvider interface {
	SharedMarketSnapshot(ctx context.Context) ([]foundation.MarketSnapshotRow, foundation.SourceMeta, error)
}

// CatalogProvider supplies industry and concept membership for sector-scope filtering.
type CatalogProvider interface {
	StockCatalog(ctx context.Context) ([]foundation.StockCatalogEntry, error)
}

// ThemeMembersProvider supplies related theme memberships for a target symbol.
type ThemeMembersProvider interface {
	RelatedSymbols(ctx context.Context, symbol string) (members map[string][]string, err error)
}

// ServiceConfig wires data dependencies into the intraday & daily resonance service.
type ServiceConfig struct {
	Intraday          IntradayProvider
	DailyKLine        DailyKLineProvider
	Quotes            QuoteNameProvider
	Matrix            *IntradayMatrix
	Snapshot          SnapshotProvider
	Catalog           CatalogProvider
	Themes            ThemeMembersProvider
	RefineConcurrency int
}

// Service orchestrates 1v1 intraday/daily followership comparison and
// automated full-market / sector resonance discovery.
type Service struct {
	intraday          IntradayProvider
	dailyKLine        DailyKLineProvider
	quotes            QuoteNameProvider
	matrix            *IntradayMatrix
	snapshot          SnapshotProvider
	catalog           CatalogProvider
	themes            ThemeMembersProvider
	refineConcurrency int

	nameMu    sync.RWMutex
	nameCache map[string]string

	dailyCacheMu  sync.Mutex
	dailyCache    map[string]dailyKLineCacheEntry
	dailyInflight map[string]*dailyKLineFlight

	catalogMu         sync.Mutex
	catalogBySym      map[string]foundation.StockCatalogEntry
	catalogByInd      map[string][]string
	catalogByConcept  map[string][]string
	catalogExpiresAt  time.Time
	catalogRetryAfter time.Time
}

func NewService(cfg ServiceConfig) *Service {
	conc := cfg.RefineConcurrency
	if conc <= 0 {
		conc = defaultRefineConcurrency
	}
	matrix := cfg.Matrix
	if matrix == nil {
		matrix = NewIntradayMatrix()
	}
	return &Service{
		intraday:          cfg.Intraday,
		dailyKLine:        cfg.DailyKLine,
		quotes:            cfg.Quotes,
		matrix:            matrix,
		snapshot:          cfg.Snapshot,
		catalog:           cfg.Catalog,
		themes:            cfg.Themes,
		refineConcurrency: conc,
		nameCache:         make(map[string]string, 64),
		dailyCache:        make(map[string]dailyKLineCacheEntry, 128),
		dailyInflight:     make(map[string]*dailyKLineFlight, 32),
	}
}

func (s *Service) Matrix() *IntradayMatrix {
	if s == nil {
		return nil
	}
	return s.matrix
}

// Compare calculates 4D intraday followership between target stock and benchmark (stock/index/ETF).
func (s *Service) Compare(ctx context.Context, targetInput, benchmarkInput string) (CompareResult, error) {
	if s == nil || s.intraday == nil {
		return CompareResult{}, fmt.Errorf("intraday resonance provider unavailable")
	}
	targetSym, _, err := foundation.ResolveBenchmarkSymbol(targetInput)
	if err != nil {
		return CompareResult{}, fmt.Errorf("无效目标标的 %q: %w", targetInput, err)
	}
	benchSym, _, err := foundation.ResolveBenchmarkSymbol(benchmarkInput)
	if err != nil {
		return CompareResult{}, fmt.Errorf("无效对比基准 %q: %w", benchmarkInput, err)
	}
	if targetSym.Canonical == benchSym.Canonical {
		return CompareResult{}, fmt.Errorf("目标标的与对比基准不能相同（%s）", targetSym.Canonical)
	}

	needMarketControl := foundation.ClassifyMainlandInstrument(benchSym.Canonical) != "index" &&
		targetSym.Canonical != defaultMarketControlSymbol &&
		benchSym.Canonical != defaultMarketControlSymbol

	var (
		targetSeries foundation.IntradaySeries
		benchSeries  foundation.IntradaySeries
		marketSeries foundation.IntradaySeries
		targetErr    error
		benchErr     error
		marketErr    error
		wg           sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		targetSeries, targetErr = s.intraday.IntradayTrends(ctx, targetSym.Canonical, 5)
	}()
	go func() {
		defer wg.Done()
		benchSeries, benchErr = s.intraday.IntradayTrends(ctx, benchSym.Canonical, 5)
	}()
	if needMarketControl {
		wg.Add(1)
		go func() {
			defer wg.Done()
			marketSeries, marketErr = s.intraday.IntradayTrends(ctx, defaultMarketControlSymbol, 2)
		}()
	}
	wg.Wait()

	if targetErr != nil {
		return CompareResult{}, fmt.Errorf("获取目标分时失败（%s）: %w", targetSym.Canonical, targetErr)
	}
	if benchErr != nil {
		return CompareResult{}, fmt.Errorf("获取基准分时失败（%s）: %w", benchSym.Canonical, benchErr)
	}

	targetSeries.Name = s.resolveDisplayName(ctx, targetSym.Canonical, targetSeries.Name)
	benchSeries.Name = s.resolveDisplayName(ctx, benchSym.Canonical, benchSeries.Name)
	if needMarketControl && marketErr == nil && len(marketSeries.Days) > 0 {
		marketSeries.Name = s.resolveDisplayName(ctx, defaultMarketControlSymbol, marketSeries.Name)
	}

	opts := CompareOptions{}
	if needMarketControl && marketErr == nil && len(marketSeries.Days) > 0 {
		opts.MarketSeries = &marketSeries
	}
	if row, ok := s.matrix.LatestSnapshot(targetSym.Canonical); ok {
		opts.TargetSnapshotVR = row.VolumeRatio
	}
	if row, ok := s.matrix.LatestSnapshot(benchSym.Canonical); ok {
		opts.BenchmarkSnapshotVR = row.VolumeRatio
	}
	if cat, ok := s.lookupCatalog(ctx, targetSym.Canonical); ok {
		opts.TargetIndustry = cat.Industry
	}
	if cat, ok := s.lookupCatalog(ctx, benchSym.Canonical); ok {
		opts.BenchmarkIndustry = cat.Industry
	}
	return Compare(targetSeries, benchSeries, opts)
}

// ScanRequest configures automated intraday resonance discovery for a target stock.
type ScanRequest struct {
	Symbol           string
	Scope            string // "market" | "sector"
	Limit            int
	OrthogonalMarket bool
	FastOnly         bool
}

// ScanResonant automatically discovers the most resonant stocks for a target
// stock using a two-stage funnel:
//   - Stage 1: ultra-fast in-memory vectorized coarse scan (or cold-start multi-channel recall)
//   - Stage 2: bounded parallel 4D exact intraday refinement via trends2(ndays=5)
func (s *Service) ScanResonant(ctx context.Context, req ScanRequest) (ScanResult, error) {
	started := time.Now()
	if s == nil || s.intraday == nil {
		return ScanResult{}, fmt.Errorf("intraday resonance provider unavailable")
	}
	targetSym, _, err := foundation.ResolveBenchmarkSymbol(req.Symbol)
	if err != nil {
		return ScanResult{}, fmt.Errorf("无效目标标的 %q: %w", req.Symbol, err)
	}
	scope := strings.ToLower(strings.TrimSpace(req.Scope))
	if scope != "sector" {
		scope = "market"
	}
	limit := req.Limit
	if limit <= 0 {
		limit = defaultScanLimit
	}
	if limit > maxScanLimit {
		limit = maxScanLimit
	}

	// Build sector/theme overlap map (used both for scope="sector" filtering and shared-theme badges).
	relatedThemes, sectorSet, targetIndustry := s.buildRelatedPool(ctx, targetSym.Canonical)

	var (
		scanMode      = "intraday_matrix"
		coarseRes     CoarseScanResult
		positiveCands []CoarseCandidate
		seesawCands   []CoarseCandidate
		universeCount int
		note          string
		snapshotRows  []foundation.MarketSnapshotRow
		snapshotMeta  foundation.SourceMeta
	)

	var allowed map[string]bool
	if scope == "sector" && len(sectorSet) > 0 {
		allowed = sectorSet
	}

	// Stage 1A: Try ultra-fast in-memory full-market matrix first.
	// If the target is an ETF/index (not in the A-share snapshot matrix), prefetch its
	// intraday curve once so Stage 1 can still scan all 5,000+ stocks in < 5ms!
	var prefetchedTarget *foundation.IntradaySeries
	if _, inMatrix := s.matrix.LatestSnapshot(targetSym.Canonical); !inMatrix && s.matrix.Status().ReadyForScan {
		if fetched, fetchErr := s.intraday.IntradayTrends(ctx, targetSym.Canonical, 3); fetchErr == nil {
			prefetchedTarget = &fetched
		}
	}
	refinePoolSize := min(28, max(16, limit*2+4))
	coarseRes = s.matrix.CoarseScan(targetSym.Canonical, CoarseScanOptions{
		AllowedSymbols:   allowed,
		TargetSeries:     prefetchedTarget,
		OrthogonalMarket: req.OrthogonalMarket,
		PositiveLimit:    refinePoolSize,
		SeesawLimit:      3,
	})
	if coarseRes.Ready && len(coarseRes.Positive) > 0 {
		positiveCands = coarseRes.Positive
		seesawCands = coarseRes.Seesaw
		universeCount = coarseRes.UniverseCount
		note = fmt.Sprintf("基于全市场内存分时矩阵（已采样 %d 分钟，扫描 %d 只活跃股，耗时 %d ms）初筛",
			coarseRes.MatrixMinutes, coarseRes.UniverseCount, coarseRes.ComputeMS)
	} else {
		// Stage 1B: Cold-start multi-channel recall from single full-market snapshot + industry/theme catalog.
		scanMode = "cold_start_recall"
		if s.snapshot != nil {
			rows, meta, snapErr := s.snapshot.SharedMarketSnapshot(ctx)
			if snapErr == nil && len(rows) > 0 {
				snapshotRows = rows
				snapshotMeta = meta
				// Feed the matrix passively so subsequent calls accumulate minutes!
				s.matrix.RecordSnapshot(rows, meta, time.Now())
			}
		}
		if len(snapshotRows) == 0 {
			return ScanResult{}, fmt.Errorf("全市场行情快照暂不可用，无法执行共振扫描")
		}
		recallStart := time.Now()
		positiveCands, seesawCands, universeCount = SnapshotRecall(
			targetSym.Canonical,
			snapshotRows,
			sectorSet,
			scope == "sector" && len(sectorSet) > 0,
			refinePoolSize,
		)
		coarseRes.ComputeMS = time.Since(recallStart).Milliseconds()
		coarseRes.MatrixMinutes = s.matrix.Status().MinuteCount
		coarseRes.TradeDate = snapshotMeta.TradeDate
		note = fmt.Sprintf("当前内存分时采样 %d 分钟（未满 %d 分钟），已启用「同行业题材 + 全市场形态」冷启动多路召回并进入 4D 精排",
			coarseRes.MatrixMinutes, MinMatrixMinutesForScan)
	}

	if len(positiveCands) == 0 {
		return ScanResult{}, fmt.Errorf("未检索到符合条件的活跃共振候选股")
	}

	// Fast-only mode returns Stage 1 results immediately (< 50ms) for progressive UI previews.
	if req.FastOnly && coarseRes.Ready {
		targetRow, _ := s.matrix.LatestSnapshot(targetSym.Canonical)
		items := make([]ResonanceCandidate, 0, min(limit, len(positiveCands)))
		for i := 0; i < len(positiveCands) && i < limit; i++ {
			items = append(items, s.coarseToCandidate(ctx, positiveCands[i], relatedThemes, false))
		}
		seesaws := make([]ResonanceCandidate, 0, len(seesawCands))
		for _, c := range seesawCands {
			seesaws = append(seesaws, s.coarseToCandidate(ctx, c, relatedThemes, true))
		}
		return ScanResult{
			Target: SecuritySummary{
				Symbol:         targetSym.Canonical,
				Name:           firstNonEmptyString(targetRow.Name, targetSym.Canonical),
				InstrumentType: foundation.ClassifyMainlandInstrument(targetSym.Canonical),
				PreClose:       targetRow.PreviousClose,
				LatestPrice:    targetRow.Price,
				ChangePercent:  round2(targetRow.ChangePercent),
				Amount:         targetRow.Amount,
				CumVolumeRatio: round2(targetRow.VolumeRatio),
				Industry:       targetIndustry,
			},
			TradeDate:        coarseRes.TradeDate,
			AsOf:             coarseRes.AsOf,
			Scope:            scope,
			ScanMode:         scanMode,
			MarketOrthogonal: req.OrthogonalMarket,
			FastOnly:         true,
			UniverseCount:    universeCount,
			CandidateCount:   len(positiveCands) + len(seesawCands),
			RefinedCount:     0,
			MatrixMinutes:    coarseRes.MatrixMinutes,
			ComputeMS:        coarseRes.ComputeMS,
			TotalMS:          time.Since(started).Milliseconds(),
			Note:             note,
			Items:            items,
			SeesawItems:      seesaws,
			Meta: foundation.SourceMeta{
				Source:    "resonance:intraday-matrix",
				FetchedAt: time.Now(),
				TradeDate: coarseRes.TradeDate,
			},
		}, nil
	}

	// Stage 2: Fetch target + market benchmark + candidate trends2(ndays=5) with bounded concurrency.
	var (
		targetSeries foundation.IntradaySeries
		marketSeries foundation.IntradaySeries
		targetErr    error
		marketErr    error
		initWG       sync.WaitGroup
	)
	initWG.Add(1)
	go func() {
		defer initWG.Done()
		if prefetchedTarget != nil {
			targetSeries = *prefetchedTarget
			return
		}
		targetSeries, targetErr = s.intraday.IntradayTrends(ctx, targetSym.Canonical, 3)
	}()
	if req.OrthogonalMarket && targetSym.Canonical != defaultMarketControlSymbol {
		initWG.Add(1)
		go func() {
			defer initWG.Done()
			marketSeries, marketErr = s.intraday.IntradayTrends(ctx, defaultMarketControlSymbol, 3)
		}()
	}
	initWG.Wait()
	if targetErr != nil {
		return ScanResult{}, fmt.Errorf("获取目标分时失败（%s）: %w", targetSym.Canonical, targetErr)
	}
	targetSeries.Name = s.resolveDisplayName(ctx, targetSym.Canonical, targetSeries.Name)

	var marketPtr *foundation.IntradaySeries
	if req.OrthogonalMarket && marketErr == nil && len(marketSeries.Days) > 0 {
		marketPtr = &marketSeries
	}
	targetVR := 0.0
	if row, ok := s.matrix.LatestSnapshot(targetSym.Canonical); ok {
		targetVR = row.VolumeRatio
	}

	// Merge positive stocks, seesaw stocks, and major A-share indices for a single
	// bounded-concurrency 4D refinement pass so indices participate in the unified ranking.
	type refineJob struct {
		cand     CoarseCandidate
		isSeesaw bool
		isIndex  bool
	}
	jobs := make([]refineJob, 0, len(positiveCands)+len(seesawCands)+len(majorResonanceIndices))
	seenJob := make(map[string]bool, len(positiveCands)+len(seesawCands)+len(majorResonanceIndices))
	for _, c := range positiveCands {
		if !seenJob[c.Symbol] {
			seenJob[c.Symbol] = true
			jobs = append(jobs, refineJob{cand: c, isSeesaw: false})
		}
	}
	for _, c := range seesawCands {
		if !seenJob[c.Symbol] {
			seenJob[c.Symbol] = true
			jobs = append(jobs, refineJob{cand: c, isSeesaw: true})
		}
	}
	for _, idxDef := range majorResonanceIndices {
		if idxDef.Symbol == targetSym.Canonical || seenJob[idxDef.Symbol] {
			continue
		}
		seenJob[idxDef.Symbol] = true
		jobs = append(jobs, refineJob{
			cand:    CoarseCandidate{Symbol: idxDef.Symbol, Name: idxDef.Name},
			isIndex: true,
		})
	}

	type refineOut struct {
		candidate ResonanceCandidate
		isSeesaw  bool
		isIndex   bool
		ok        bool
	}
	results := make([]refineOut, len(jobs))
	sem := make(chan struct{}, s.refineConcurrency)
	var wg sync.WaitGroup

	for idx, job := range jobs {
		wg.Add(1)
		go func(i int, j refineJob) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			var candSeries foundation.IntradaySeries
			var err error
			if j.cand.Symbol == defaultMarketControlSymbol && marketPtr != nil {
				candSeries = *marketPtr
			} else {
				candSeries, err = s.intraday.IntradayTrends(ctx, j.cand.Symbol, 3)
			}
			if err != nil {
				return
			}
			if candSeries.Name == "" || candSeries.Name == candSeries.Symbol {
				if j.cand.Name != "" {
					candSeries.Name = j.cand.Name
				} else {
					candSeries.Name = s.resolveDisplayName(ctx, j.cand.Symbol, candSeries.Name)
				}
			}
			cmp, err := Compare(targetSeries, candSeries, CompareOptions{
				MarketSeries:        marketPtr,
				TargetSnapshotVR:    targetVR,
				BenchmarkSnapshotVR: j.cand.VolumeRatio,
				TargetIndustry:      targetIndustry,
			})
			if err != nil {
				return
			}
			industry := ""
			if !j.isIndex {
				if cat, ok := s.lookupCatalog(ctx, j.cand.Symbol); ok {
					industry = cat.Industry
				}
			}
			excessCorr := 0.0
			if cmp.MarketControl != nil {
				excessCorr = cmp.MarketControl.ExcessPriceCorr
			}
			rc := ResonanceCandidate{
				Symbol:          cmp.Benchmark.Symbol,
				Name:            cmp.Benchmark.Name,
				InstrumentType:  cmp.Benchmark.InstrumentType,
				Industry:        industry,
				SharedThemes:    relatedThemes[cmp.Benchmark.Symbol],
				LatestPrice:     cmp.Benchmark.LatestPrice,
				ChangePercent:   cmp.Benchmark.ChangePercent,
				Amount:          cmp.Benchmark.Amount,
				CumVolumeRatio:  cmp.Volume.BenchmarkCumVR,
				Recent5mVR:      cmp.Volume.Recent5mVRBenchmark,
				SessionScore:    cmp.SessionScore,
				Recent30mScore:  cmp.Recent30mScore,
				RegimeDelta:     cmp.RegimeDelta,
				SignedCorr:      cmp.SignedCorr,
				ExcessPriceCorr: excessCorr,
				CoarseScore:     round3(j.cand.CoarseScore),
				Refined:         true,
				Role:            cmp.LeadLag.Role,
				RoleKey:         cmp.LeadLag.RoleKey,
				LagMinutes:      cmp.LeadLag.LagMinutes,
				AsymmetryLabel:  cmp.Asymmetry.Label,
				VolumeStatus:    cmp.Volume.Status,
				ImpulseSummary:  cmp.Impulses.Summary,
				Dimensions:      cmp.Dimensions,
				Tags:            cmp.Tags,
			}
			results[i] = refineOut{candidate: rc, isSeesaw: j.isSeesaw || cmp.SignedCorr <= -0.25, isIndex: j.isIndex, ok: true}
		}(idx, job)
	}
	wg.Wait()

	refinedStocks := make([]ResonanceCandidate, 0, len(jobs))
	refinedIndices := make([]ResonanceCandidate, 0, len(majorResonanceIndices))
	refinedSeesaw := make([]ResonanceCandidate, 0, 6)
	refinedCount := 0
	for _, r := range results {
		if !r.ok {
			continue
		}
		refinedCount++
		if r.candidate.SignedCorr <= -0.22 {
			refinedSeesaw = append(refinedSeesaw, r.candidate)
		} else if r.isIndex {
			refinedIndices = append(refinedIndices, r.candidate)
		} else if !r.isSeesaw {
			refinedStocks = append(refinedStocks, r.candidate)
		}
	}

	// Keep top `limit` resonant stocks and all major indices, then sort together in
	// one unified ranking so major indices compete directly alongside resonant stocks
	// without crowding out the stock picks.
	sort.Slice(refinedStocks, func(i, j int) bool {
		si := rankScore(refinedStocks[i], req.OrthogonalMarket)
		sj := rankScore(refinedStocks[j], req.OrthogonalMarket)
		if si != sj {
			return si > sj
		}
		return refinedStocks[i].Recent30mScore > refinedStocks[j].Recent30mScore
	})
	if len(refinedStocks) > limit {
		refinedStocks = refinedStocks[:limit]
	}

	refinedPos := make([]ResonanceCandidate, 0, len(refinedStocks)+len(refinedIndices))
	refinedPos = append(refinedPos, refinedStocks...)
	refinedPos = append(refinedPos, refinedIndices...)
	sort.Slice(refinedPos, func(i, j int) bool {
		si := unifiedDisplayScore(refinedPos[i])
		sj := unifiedDisplayScore(refinedPos[j])
		if si != sj {
			return si > sj
		}
		return refinedPos[i].SessionScore > refinedPos[j].SessionScore
	})

	sort.Slice(refinedSeesaw, func(i, j int) bool {
		return refinedSeesaw[i].SignedCorr < refinedSeesaw[j].SignedCorr
	})
	if len(refinedSeesaw) > 4 {
		refinedSeesaw = refinedSeesaw[:4]
	}

	// Build target headline summary from targetSeries.
	tTrack, _ := buildAlignedTrack(targetSeries, targetVR)
	asOf := slotClock(max(0, tTrack.lastSlot))
	targetSummary := SecuritySummary{
		Symbol:         tTrack.symbol,
		Name:           tTrack.name,
		InstrumentType: tTrack.instrumentType,
		PreClose:       round4(tTrack.preClose),
		LatestPrice:    round4(tTrack.close[max(0, tTrack.lastSlot)]),
		ChangePercent:  round2(pctChange(tTrack.close[max(0, tTrack.lastSlot)], tTrack.preClose)),
		Amount:         tTrack.cumAmt[max(0, tTrack.lastSlot)],
		CumVolumeRatio: round2(tTrack.vrCum[max(0, tTrack.lastSlot)]),
		Industry:       targetIndustry,
	}

	return ScanResult{
		Target:           targetSummary,
		TradeDate:        tTrack.tradeDate,
		AsOf:             asOf,
		Scope:            scope,
		ScanMode:         scanMode,
		MarketOrthogonal: req.OrthogonalMarket,
		FastOnly:         false,
		UniverseCount:    universeCount,
		CandidateCount:   len(jobs),
		RefinedCount:     refinedCount,
		MatrixMinutes:    coarseRes.MatrixMinutes,
		ComputeMS:        coarseRes.ComputeMS,
		TotalMS:          time.Since(started).Milliseconds(),
		Note:             note,
		Items:            refinedPos,
		SeesawItems:      refinedSeesaw,
		Meta: foundation.SourceMeta{
			Source:    targetSeries.Meta.Source,
			FetchedAt: time.Now(),
			LatencyMS: time.Since(started).Milliseconds(),
			TradeDate: tTrack.tradeDate,
		},
	}, nil
}

func rankScore(c ResonanceCandidate, orthogonal bool) float64 {
	// Blend full-session and recent-30m score; reward pure excess correlation when orthogonal enabled.
	base := 0.72*float64(c.SessionScore) + 0.28*float64(c.Recent30mScore)
	if orthogonal && c.ExcessPriceCorr != 0 {
		base += clampFloat(c.ExcessPriceCorr, -0.5, 1.0) * 12.0
	}
	return base
}

func unifiedDisplayScore(c ResonanceCandidate) float64 {
	// Fair unified score for sorting stocks and major indices side by side.
	return 0.72*float64(c.SessionScore) + 0.28*float64(c.Recent30mScore)
}

func (s *Service) coarseToCandidate(ctx context.Context, c CoarseCandidate, related map[string][]string, seesaw bool) ResonanceCandidate {
	cat, _ := s.lookupCatalog(ctx, c.Symbol)
	score := clampInt(int(math.Round(mapCorrToScore(math.Max(0, c.CoarseScore)))), 0, 100)
	recScore := clampInt(int(math.Round(mapCorrToScore(math.Max(0, c.RecentCorr)))), 0, 100)
	role, roleKey := "同步共振", "sync"
	switch {
	case seesaw || c.PriceCorr <= -0.22:
		role, roleKey = "反向跷跷板", "seesaw"
		score = clampInt(int(math.Round(12*(1+c.PriceCorr))), 0, 20)
	case c.LagMinutes > 0:
		role, roleKey = fmt.Sprintf("约滞后 %d 分钟", c.LagMinutes), "lag"
	case c.LagMinutes < 0:
		role, roleKey = fmt.Sprintf("约领先 %d 分钟", -c.LagMinutes), "lead"
	}
	return ResonanceCandidate{
		Symbol:         c.Symbol,
		Name:           c.Name,
		InstrumentType: foundation.ClassifyMainlandInstrument(c.Symbol),
		Industry:       cat.Industry,
		SharedThemes:   related[c.Symbol],
		LatestPrice:    round4(c.LatestPrice),
		ChangePercent:  round2(c.ChangePercent),
		Amount:         c.Amount,
		CumVolumeRatio: round2(c.VolumeRatio),
		SessionScore:   score,
		Recent30mScore: recScore,
		RegimeDelta:    recScore - score,
		SignedCorr:     round3(c.PriceCorr),
		CoarseScore:    round3(c.CoarseScore),
		Refined:        false,
		Role:           role,
		RoleKey:        roleKey,
		LagMinutes:     c.LagMinutes,
		AsymmetryLabel: "精算中…",
		VolumeStatus:   "初筛估计",
		Tags:           []string{"初筛预览", role},
	}
}

func (s *Service) buildRelatedPool(ctx context.Context, targetSym string) (shared map[string][]string, sectorSet map[string]bool, targetIndustry string) {
	shared = make(map[string][]string)
	sectorSet = make(map[string]bool)

	s.ensureCatalog(ctx)
	s.catalogMu.Lock()
	entry, ok := s.catalogBySym[targetSym]
	if ok {
		targetIndustry = entry.Industry
		if entry.Industry != "" {
			for _, sym := range s.catalogByInd[entry.Industry] {
				if sym == targetSym {
					continue
				}
				sectorSet[sym] = true
				shared[sym] = appendUnique(shared[sym], entry.Industry)
			}
		}
		for _, concept := range entry.Concepts {
			if concept == "" {
				continue
			}
			for _, sym := range s.catalogByConcept[concept] {
				if sym == targetSym {
					continue
				}
				sectorSet[sym] = true
				if len(shared[sym]) < 3 {
					shared[sym] = appendUnique(shared[sym], concept)
				}
			}
		}
	}
	s.catalogMu.Unlock()

	if s.themes != nil {
		if themeMembers, err := s.themes.RelatedSymbols(ctx, targetSym); err == nil {
			for sym, names := range themeMembers {
				if sym == targetSym {
					continue
				}
				sectorSet[sym] = true
				for _, n := range names {
					if len(shared[sym]) < 3 {
						shared[sym] = appendUnique(shared[sym], n)
					}
				}
			}
		}
	}
	return shared, sectorSet, targetIndustry
}

func (s *Service) lookupCatalog(ctx context.Context, symbol string) (foundation.StockCatalogEntry, bool) {
	s.ensureCatalog(ctx)
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()
	if s.catalogBySym == nil {
		return foundation.StockCatalogEntry{}, false
	}
	entry, ok := s.catalogBySym[symbol]
	return entry, ok
}

func (s *Service) ensureCatalog(ctx context.Context) {
	if s.catalog == nil {
		return
	}
	s.catalogMu.Lock()
	now := time.Now()
	if (len(s.catalogBySym) > 0 && now.Before(s.catalogExpiresAt)) || now.Before(s.catalogRetryAfter) {
		s.catalogMu.Unlock()
		return
	}
	s.catalogMu.Unlock()

	catalogCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	entries, err := s.catalog.StockCatalog(catalogCtx)
	if err != nil || len(entries) == 0 {
		s.catalogMu.Lock()
		s.catalogRetryAfter = time.Now().Add(45 * time.Second)
		s.catalogMu.Unlock()
		return
	}
	bySym := make(map[string]foundation.StockCatalogEntry, len(entries))
	byInd := make(map[string][]string, 128)
	byCon := make(map[string][]string, 512)
	for _, entry := range entries {
		sym := normalizeRowSymbol(entry.Symbol)
		if sym == "" {
			continue
		}
		entry.Symbol = sym
		bySym[sym] = entry
		if entry.Industry != "" {
			byInd[entry.Industry] = append(byInd[entry.Industry], sym)
		}
		for _, concept := range entry.Concepts {
			if concept != "" {
				byCon[concept] = append(byCon[concept], sym)
			}
		}
	}
	s.catalogMu.Lock()
	s.catalogBySym = bySym
	s.catalogByInd = byInd
	s.catalogByConcept = byCon
	s.catalogExpiresAt = time.Now().Add(2 * time.Hour)
	s.catalogMu.Unlock()
}

func appendUnique(items []string, value string) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return items
	}
	for _, existing := range items {
		if existing == value {
			return items
		}
	}
	return append(items, value)
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func (s *Service) resolveDisplayName(ctx context.Context, canonical, current string) string {
	trimmed := strings.TrimSpace(current)
	if trimmed != "" && trimmed != canonical {
		return trimmed
	}
	if _, builtIn, err := foundation.ResolveBenchmarkSymbol(canonical); err == nil && builtIn != "" {
		return builtIn
	}
	if row, ok := s.matrix.LatestSnapshot(canonical); ok && strings.TrimSpace(row.Name) != "" {
		return strings.TrimSpace(row.Name)
	}
	s.nameMu.RLock()
	cached := s.nameCache[canonical]
	s.nameMu.RUnlock()
	if cached != "" {
		return cached
	}
	if cat, ok := s.lookupCatalog(ctx, canonical); ok && strings.TrimSpace(cat.Name) != "" {
		name := strings.TrimSpace(cat.Name)
		s.nameMu.Lock()
		s.nameCache[canonical] = name
		s.nameMu.Unlock()
		return name
	}
	if s.quotes != nil {
		qCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		quotes, err := s.quotes.Realtime(qCtx, []string{canonical})
		cancel()
		if err == nil && len(quotes) > 0 && strings.TrimSpace(quotes[0].Name) != "" {
			name := strings.TrimSpace(quotes[0].Name)
			s.nameMu.Lock()
			s.nameCache[canonical] = name
			s.nameMu.Unlock()
			return name
		}
	}
	return canonical
}
