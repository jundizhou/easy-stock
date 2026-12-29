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
	defaultDailyRangeKey     = "1m"
	dailyVRBaselineDays      = 20
	dailyKLineBaselineBuffer = 35
	dailyMinCacheFetchLimit  = 280
	dailyMaxFetchLimit       = 760
	dailyCacheTTL            = 5 * time.Minute
	dailyRefineConcurrency   = 8
)

// DailyKLineProvider fetches daily K-line bars for stocks, ETFs, and indices.
type DailyKLineProvider interface {
	KLine(ctx context.Context, symbol, period string, limit int) ([]foundation.KLine, error)
}

// DailyRangeSpec defines a normalized time window for daily K-line resonance.
type DailyRangeSpec struct {
	Key          string // "1w" | "2w" | "1m" | "3m" | "6m" | "1y" | "custom"
	Label        string
	TradingDays  int    // target trading-day window for presets (0 when custom)
	StartDate    string // YYYY-MM-DD (optional when preset)
	EndDate      string // YYYY-MM-DD (optional when preset)
	RequiredBars int    // bars to fetch including rolling baseline buffer
}

// ParseDailyRange validates and normalizes preset or custom daily resonance ranges.
// When all arguments are empty, it defaults to "1m" (approximately 1 month / 22 trading days).
func ParseDailyRange(rangeKey, startDate, endDate string) (DailyRangeSpec, error) {
	key := strings.ToLower(strings.TrimSpace(rangeKey))
	start := strings.TrimSpace(startDate)
	end := strings.TrimSpace(endDate)

	if start != "" || end != "" {
		if start == "" || end == "" {
			return DailyRangeSpec{}, fmt.Errorf("自定义时间范围需同时提供开始日期与结束日期")
		}
		startTime, err := time.Parse("2006-01-02", start)
		if err != nil {
			return DailyRangeSpec{}, fmt.Errorf("无效开始日期 %q（格式应为 YYYY-MM-DD）", start)
		}
		endTime, err := time.Parse("2006-01-02", end)
		if err != nil {
			return DailyRangeSpec{}, fmt.Errorf("无效结束日期 %q（格式应为 YYYY-MM-DD）", end)
		}
		if startTime.After(endTime) {
			return DailyRangeSpec{}, fmt.Errorf("开始日期不能晚于结束日期")
		}
		// Estimate how many trading days back from today we need to fetch to cover startTime + baseline buffer.
		now := time.Now().In(foundation.AStockLocation)
		calDaysFromStart := int(now.Sub(startTime).Hours()/24) + 14
		if calDaysFromStart < 30 {
			calDaysFromStart = 30
		}
		estTradingDays := int(math.Ceil(float64(calDaysFromStart)*0.74)) + dailyKLineBaselineBuffer
		required := clampInt(estTradingDays, dailyMinCacheFetchLimit, dailyMaxFetchLimit)
		return DailyRangeSpec{
			Key:          "custom",
			Label:        fmt.Sprintf("%s ~ %s", start, end),
			StartDate:    start,
			EndDate:      end,
			RequiredBars: required,
		}, nil
	}

	if key == "" {
		key = defaultDailyRangeKey
	}
	switch key {
	case "1w", "5d":
		return DailyRangeSpec{Key: "1w", Label: "近1周", TradingDays: 5, RequiredBars: dailyMinCacheFetchLimit}, nil
	case "2w", "10d":
		return DailyRangeSpec{Key: "2w", Label: "近2周", TradingDays: 10, RequiredBars: dailyMinCacheFetchLimit}, nil
	case "1m", "20d", "30d":
		return DailyRangeSpec{Key: "1m", Label: "近1个月", TradingDays: 22, RequiredBars: dailyMinCacheFetchLimit}, nil
	case "3m", "60d":
		return DailyRangeSpec{Key: "3m", Label: "近3个月", TradingDays: 63, RequiredBars: dailyMinCacheFetchLimit}, nil
	case "6m", "120d":
		return DailyRangeSpec{Key: "6m", Label: "近6个月", TradingDays: 126, RequiredBars: dailyMinCacheFetchLimit}, nil
	case "1y", "250d":
		return DailyRangeSpec{Key: "1y", Label: "近1年", TradingDays: 245, RequiredBars: max(dailyMinCacheFetchLimit, 245+dailyKLineBaselineBuffer)}, nil
	default:
		return DailyRangeSpec{}, fmt.Errorf("不支持的时间范围 %q（可选：1w / 2w / 1m / 3m / 6m / 1y 或自定义起止日期）", rangeKey)
	}
}

// DailySecuritySummary holds headline multi-day summary metrics for target or benchmark.
type DailySecuritySummary struct {
	Symbol              string  `json:"symbol"`
	Name                string  `json:"name"`
	InstrumentType      string  `json:"instrument_type"` // "stock" | "etf" | "index"
	StartClose          float64 `json:"start_close"`
	EndClose            float64 `json:"end_close"`
	PeriodReturn        float64 `json:"period_return"`
	LatestChangePercent float64 `json:"latest_change_percent"`
	AvgAmount           float64 `json:"avg_amount"`
	AvgVolumeRatio      float64 `json:"avg_volume_ratio"`
	Industry            string  `json:"industry,omitempty"`
}

// DailyLagPoint is one day-offset point in the daily cross-correlation curve.
type DailyLagPoint struct {
	LagDays int     `json:"lag_days"` // positive = target lags benchmark
	Corr    float64 `json:"corr"`
}

// DailyLeadLagDetail captures daily-level lead/lag direction between two securities.
type DailyLeadLagDetail struct {
	LagDays  int             `json:"lag_days"`
	ZeroCorr float64         `json:"zero_corr"`
	BestCorr float64         `json:"best_corr"`
	Role     string          `json:"role"`
	RoleKey  string          `json:"role_key"` // "sync" | "lag" | "lead" | "weak" | "seesaw"
	Curve    []DailyLagPoint `json:"curve"`
}

// DailyVolumeDetail summarizes daily 20-day volume-ratio synchronization.
type DailyVolumeDetail struct {
	TargetAvgVR        float64 `json:"target_avg_vr"`
	BenchmarkAvgVR     float64 `json:"benchmark_avg_vr"`
	Recent5dVRTarget   float64 `json:"recent_5d_vr_target"`
	Recent5dVRBench    float64 `json:"recent_5d_vr_benchmark"`
	DirectedSync       float64 `json:"directed_sync"`
	SurgeResponseRate  float64 `json:"surge_response_rate"`
	DivergenceCount    int     `json:"divergence_count"`
	BaselineDays       int     `json:"baseline_days"`
	Status             string  `json:"status"`
}

// DailyImpulseEvent records one significant daily surge/drop on the benchmark and
// whether the target followed on day t or t+1 with volume confirmation.
type DailyImpulseEvent struct {
	Date            string  `json:"date"`
	Direction       string  `json:"direction"` // "up" | "down"
	BenchmarkChange float64 `json:"benchmark_change"`
	TargetChange    float64 `json:"target_change"`
	TargetVR        float64 `json:"target_vr"`
	LagDays         int     `json:"lag_days"`
	Followed        bool    `json:"followed"`
	VolumeConfirmed bool    `json:"volume_confirmed"`
}

// DailyImpulseSummary aggregates significant-day impulse-response statistics.
type DailyImpulseSummary struct {
	BenchmarkCount       int                 `json:"benchmark_count"`
	FollowedCount        int                 `json:"followed_count"`
	VolumeConfirmedCount int                 `json:"volume_confirmed_count"`
	AvgLagDays           float64             `json:"avg_lag_days"`
	Summary              string              `json:"summary"`
	Events               []DailyImpulseEvent `json:"events"`
}

// DailyLimitStatus tracks limit-up / limit-down and one-word-board days in the range.
type DailyLimitStatus struct {
	TargetLimitDays      int    `json:"target_limit_days"`
	BenchmarkLimitDays   int    `json:"benchmark_limit_days"`
	TargetOneWordDays    int    `json:"target_one_word_days"`
	BenchmarkOneWordDays int    `json:"benchmark_one_word_days"`
	Note                 string `json:"note,omitempty"`
}

// DailyChartPoint is one aligned trading day for dual-pane cumulative return & volume-ratio chart.
type DailyChartPoint struct {
	Date                string  `json:"date"`
	TargetCumReturn     float64 `json:"target_cum_return"`
	BenchmarkCumReturn  float64 `json:"benchmark_cum_return"`
	TargetDailyChange   float64 `json:"target_daily_change"`
	BenchmarkDailyChange float64 `json:"benchmark_daily_change"`
	TargetMA5Return     float64 `json:"target_ma5_return"`
	BenchmarkMA5Return  float64 `json:"benchmark_ma5_return"`
	TargetVR            float64 `json:"target_vr"`
	BenchmarkVR         float64 `json:"benchmark_vr"`
	TargetAmount        float64 `json:"target_amount"`
	BenchmarkAmount     float64 `json:"benchmark_amount"`
	ImpulseDir          string  `json:"impulse_dir,omitempty"`
	ImpulseFollowed     bool    `json:"impulse_followed,omitempty"`
}

// DailyCompareResult is the complete 1v1 daily K-line 4D resonance payload.
type DailyCompareResult struct {
	Target            DailySecuritySummary  `json:"target"`
	Benchmark         DailySecuritySummary  `json:"benchmark"`
	RangeKey          string                `json:"range_key"`
	RangeLabel        string                `json:"range_label"`
	StartDate         string                `json:"start_date"`
	EndDate           string                `json:"end_date"`
	TradingDays       int                   `json:"trading_days"`
	Confidence        string                `json:"confidence"` // "high" | "medium" | "low"
	ConfidenceNote    string                `json:"confidence_note,omitempty"`
	PeriodScore       int                   `json:"period_score"`
	RecentScore       int                   `json:"recent_score"`
	RecentWindowDays  int                   `json:"recent_window_days"`
	RegimeDelta       int                   `json:"regime_delta"`
	RegimeChange      string                `json:"regime_change"`
	SignedCorr        float64               `json:"signed_corr"`
	SameDirectionRate float64               `json:"same_direction_rate"`
	Dimensions        DimensionScores       `json:"dimensions"`
	LeadLag           DailyLeadLagDetail    `json:"lead_lag"`
	Asymmetry         AsymmetryDetail       `json:"asymmetry"`
	Volume            DailyVolumeDetail     `json:"volume"`
	Impulses          DailyImpulseSummary   `json:"impulses"`
	LimitStatus       DailyLimitStatus      `json:"limit_status"`
	MarketControl     *MarketControl        `json:"market_control,omitempty"`
	Tags              []string              `json:"tags"`
	Summary           string                `json:"summary"`
	Chart             []DailyChartPoint     `json:"chart"`
	Meta              foundation.SourceMeta `json:"meta"`
}

// DailyResonanceCandidate represents one ranked stock or major index in the daily auto-resonance scan.
type DailyResonanceCandidate struct {
	Symbol              string          `json:"symbol"`
	Name                string          `json:"name"`
	InstrumentType      string          `json:"instrument_type,omitempty"`
	Industry            string          `json:"industry,omitempty"`
	SharedThemes        []string        `json:"shared_themes,omitempty"`
	LatestPrice         float64         `json:"latest_price"`
	PeriodReturn        float64         `json:"period_return"`
	LatestChangePercent float64         `json:"latest_change_percent"`
	AvgAmount           float64         `json:"avg_amount"`
	AvgVolumeRatio      float64         `json:"avg_volume_ratio"`
	Recent5dVR          float64         `json:"recent_5d_vr"`
	PeriodScore         int             `json:"period_score"`
	RecentScore         int             `json:"recent_score"`
	RegimeDelta         int             `json:"regime_delta"`
	SignedCorr          float64         `json:"signed_corr"`
	SameDirectionRate   float64         `json:"same_direction_rate"`
	ExcessPriceCorr     float64         `json:"excess_price_corr,omitempty"`
	Role                string          `json:"role"`
	RoleKey             string          `json:"role_key"`
	LagDays             int             `json:"lag_days"`
	AsymmetryLabel      string          `json:"asymmetry_label"`
	VolumeStatus        string          `json:"volume_status"`
	ImpulseSummary      string          `json:"impulse_summary,omitempty"`
	Dimensions          DimensionScores `json:"dimensions"`
	Tags                []string        `json:"tags"`
}

// DailyScanResult is the response payload for automated daily K-line resonance discovery.
type DailyScanResult struct {
	Target           DailySecuritySummary      `json:"target"`
	RangeKey         string                    `json:"range_key"`
	RangeLabel       string                    `json:"range_label"`
	StartDate        string                    `json:"start_date"`
	EndDate          string                    `json:"end_date"`
	TradingDays      int                       `json:"trading_days"`
	Scope            string                    `json:"scope"`
	MarketOrthogonal bool                      `json:"market_orthogonal"`
	UniverseCount    int                       `json:"universe_count"`
	CandidateCount   int                       `json:"candidate_count"`
	RefinedCount     int                       `json:"refined_count"`
	CacheHits        int                       `json:"cache_hits"`
	TotalMS          int64                     `json:"total_ms"`
	Note             string                    `json:"note,omitempty"`
	Items            []DailyResonanceCandidate `json:"items"`
	SeesawItems      []DailyResonanceCandidate `json:"seesaw_items"`
	Meta             foundation.SourceMeta     `json:"meta"`
}

// DailyCompareOptions holds optional context for daily K-line comparison.
type DailyCompareOptions struct {
	Range             DailyRangeSpec
	TargetSymbol      string
	TargetName        string
	TargetIndustry    string
	BenchmarkSymbol   string
	BenchmarkName     string
	BenchmarkIndustry string
	MarketBars        []foundation.KLine
	MarketSymbol      string
	MarketName        string
}

// DailyScanRequest configures automated daily K-line resonance scanning.
type DailyScanRequest struct {
	Symbol           string
	Scope            string // "market" | "sector"
	Limit            int
	OrthogonalMarket bool
	Range            DailyRangeSpec
}

type dailyBarPoint struct {
	date       string
	open       float64
	high       float64
	low        float64
	close      float64
	prevClose  float64
	amount     float64
	volume     float64
	dailyPct   float64 // percentage change, e.g. 2.5 means +2.5%
	logRet     float64
	vr20       float64 // daily amount / trailing 20d avg amount
	isLimit    bool
	isOneWord  bool
}

type dailyKLineCacheEntry struct {
	bars           []foundation.KLine
	requestedLimit int
	expiresAt      time.Time
}

type dailyKLineFlight struct {
	done chan struct{}
	bars []foundation.KLine
	err  error
}

// CompareDaily calculates 4D daily K-line resonance between target and benchmark within opts.Range.
func CompareDaily(targetBars, benchBars []foundation.KLine, opts DailyCompareOptions) (DailyCompareResult, error) {
	spec := opts.Range
	if spec.Key == "" {
		var err error
		spec, err = ParseDailyRange(defaultDailyRangeKey, "", "")
		if err != nil {
			return DailyCompareResult{}, err
		}
	}
	targetSym := strings.TrimSpace(opts.TargetSymbol)
	if targetSym == "" && len(targetBars) > 0 {
		targetSym = targetBars[len(targetBars)-1].Symbol
	}
	benchSym := strings.TrimSpace(opts.BenchmarkSymbol)
	if benchSym == "" && len(benchBars) > 0 {
		benchSym = benchBars[len(benchBars)-1].Symbol
	}
	targetName := firstNonEmptyString(opts.TargetName, targetSym)
	benchName := firstNonEmptyString(opts.BenchmarkName, benchSym)

	tAll := prepareDailySeries(targetBars, targetSym, targetName)
	bAll := prepareDailySeries(benchBars, benchSym, benchName)
	if len(tAll) < 3 {
		return DailyCompareResult{}, fmt.Errorf("目标标的 %s 有效日线不足（仅 %d 根）", targetSym, len(tAll))
	}
	if len(bAll) < 3 {
		return DailyCompareResult{}, fmt.Errorf("对比基准 %s 有效日线不足（仅 %d 根）", benchSym, len(bAll))
	}

	tAligned, bAligned := alignDailyWindow(tAll, bAll, spec)
	n := len(tAligned)
	if n < 3 {
		return DailyCompareResult{}, fmt.Errorf("所选时间范围内共同有效交易日不足（仅 %d 天，至少需要 3 天）", n)
	}

	startDate := tAligned[0].date
	endDate := tAligned[n-1].date

	// Confidence tiers by trading day count.
	confidence := "high"
	confidenceNote := ""
	switch {
	case n < 8:
		confidence = "low"
		confidenceNote = fmt.Sprintf("当前区间共 %d 个有效交易日（短周期样本较少），共振评分对单日波动更敏感，建议结合近1个月/近3个月交叉印证。", n)
	case n < 15:
		confidence = "medium"
		confidenceNote = fmt.Sprintf("当前区间共 %d 个有效交易日（中等样本），趋势联动已初步显现。", n)
	}

	// Build daily log-return arrays and EWMA weights (downweighting one-word limit days).
	tRet := make([]float64, n)
	bRet := make([]float64, n)
	weights := make([]float64, n)
	halfLife := clampFloat(float64(n)*0.45, 5.0, 45.0)
	tLimitDays, bLimitDays, tOneWord, bOneWord := 0, 0, 0, 0
	for i := 0; i < n; i++ {
		tRet[i] = tAligned[i].logRet
		bRet[i] = bAligned[i].logRet
		age := float64(n - 1 - i)
		w := math.Exp(-math.Ln2 * age / halfLife)
		if tAligned[i].isOneWord || bAligned[i].isOneWord {
			w *= 0.25
		}
		weights[i] = w
		if tAligned[i].isLimit {
			tLimitDays++
		}
		if bAligned[i].isLimit {
			bLimitDays++
		}
		if tAligned[i].isOneWord {
			tOneWord++
		}
		if bAligned[i].isOneWord {
			bOneWord++
		}
	}

	// Cumulative return paths anchored to the pre-window close (0% at baseline).
	tBase := tAligned[0].prevClose
	if tBase <= 0 {
		tBase = tAligned[0].open
	}
	if tBase <= 0 {
		tBase = tAligned[0].close
	}
	bBase := bAligned[0].prevClose
	if bBase <= 0 {
		bBase = bAligned[0].open
	}
	if bBase <= 0 {
		bBase = bAligned[0].close
	}
	tCum := make([]float64, n)
	bCum := make([]float64, n)
	for i := 0; i < n; i++ {
		tCum[i] = pctChange(tAligned[i].close, tBase)
		bCum[i] = pctChange(bAligned[i].close, bBase)
	}

	// Dimension 1 (35%): Daily price sync + 3-day swing sync + direction agreement + cumulative path cosine.
	priceSync, signedCorr, sameDirRate := computeDailyPriceSync(tRet, bRet, tCum, bCum, weights)

	// Dimension 3 (15%): Daily lead/lag cross-correlation (-3d..+3d).
	leadLag := computeDailyLeadLag(tRet, bRet, weights, signedCorr)
	leadLagScore := dailyLeadLagScoreValue(leadLag)

	// Impulse trading days on benchmark & target response on day t / t+1.
	benchType := foundation.ClassifyMainlandInstrument(benchSym)
	impulses, impulseByIdx := computeDailyImpulses(tAligned, bAligned, benchType)

	// Dimension 2 (20%): Daily Beta, R², upside/downside capture & impulse response.
	asymmetry, elasticityScore := computeDailyElasticityAsymmetry(tRet, bRet, weights, impulses, signedCorr, benchType)

	// Dimension 4 (30%): Daily 20-day volume-ratio synchronization.
	volumeDetail, volumeScore := computeDailyVolumeSync(tAligned, bAligned, weights)

	// Composite period score (0..100).
	periodScore := compositeFollowScore(priceSync, elasticityScore, leadLagScore, volumeScore, signedCorr)

	// Recent short-window score (last 5 trading days, or half window when n < 7) to spot strengthening/decoupling.
	recentDays := 5
	if n < 7 {
		recentDays = max(3, n/2)
	}
	recentStart := max(0, n-recentDays)
	recentScore := computeDailySubWindowScore(tAligned[recentStart:], bAligned[recentStart:], tRet[recentStart:], bRet[recentStart:], tCum[recentStart:], bCum[recentStart:], benchType)
	regimeDelta := recentScore - periodScore
	regimeChange := describeDailyRegimeChange(regimeDelta, recentDays, n)

	// Optional broad-market partial-correlation control (CSI 300).
	var marketControl *MarketControl
	if len(opts.MarketBars) >= 3 && benchType != "index" && targetSym != defaultMarketControlSymbol && benchSym != defaultMarketControlSymbol {
		mSym := firstNonEmptyString(opts.MarketSymbol, defaultMarketControlSymbol)
		mName := firstNonEmptyString(opts.MarketName, "沪深300")
		marketControl = evaluateDailyMarketControl(tAligned, bAligned, prepareDailySeries(opts.MarketBars, mSym, mName), mSym, mName, signedCorr)
	}

	// Limit-status summary.
	limitStatus := buildDailyLimitStatus(tLimitDays, bLimitDays, tOneWord, bOneWord)

	dims := DimensionScores{
		PriceSync:           clampInt(int(math.Round(priceSync)), 0, 100),
		ElasticityAsymmetry: clampInt(int(math.Round(elasticityScore)), 0, 100),
		LeadLagScore:        clampInt(int(math.Round(leadLagScore)), 0, 100),
		VolumeRatioSync:     clampInt(int(math.Round(volumeScore)), 0, 100),
	}

	tags := buildDailyResonanceTags(periodScore, signedCorr, leadLag, asymmetry, volumeDetail, marketControl, limitStatus)
	summary := buildDailyResonanceSummary(targetName, benchName, spec.Label, n, periodScore, recentScore, recentDays, signedCorr, leadLag, asymmetry, volumeDetail, impulses, marketControl)
	chart := buildDailyChartPoints(tAligned, bAligned, tCum, bCum, impulseByIdx)

	targetSummary := buildDailySecuritySummary(targetSym, targetName, opts.TargetIndustry, tBase, tAligned, volumeDetail.TargetAvgVR)
	benchSummary := buildDailySecuritySummary(benchSym, benchName, opts.BenchmarkIndustry, bBase, bAligned, volumeDetail.BenchmarkAvgVR)

	meta := foundation.SourceMeta{
		Source:    "resonance:daily-kline",
		FetchedAt: time.Now(),
		TradeDate: endDate,
	}
	if len(targetBars) > 0 && targetBars[len(targetBars)-1].Meta.Source != "" {
		meta.Source = targetBars[len(targetBars)-1].Meta.Source
	}

	return DailyCompareResult{
		Target:            targetSummary,
		Benchmark:         benchSummary,
		RangeKey:          spec.Key,
		RangeLabel:        spec.Label,
		StartDate:         startDate,
		EndDate:           endDate,
		TradingDays:       n,
		Confidence:        confidence,
		ConfidenceNote:    confidenceNote,
		PeriodScore:       periodScore,
		RecentScore:       recentScore,
		RecentWindowDays:  recentDays,
		RegimeDelta:       regimeDelta,
		RegimeChange:      regimeChange,
		SignedCorr:        round3(signedCorr),
		SameDirectionRate: round3(sameDirRate),
		Dimensions:        dims,
		LeadLag:           leadLag,
		Asymmetry:         asymmetry,
		Volume:            volumeDetail,
		Impulses:          impulses,
		LimitStatus:       limitStatus,
		MarketControl:     marketControl,
		Tags:              tags,
		Summary:           summary,
		Chart:             chart,
		Meta:              meta,
	}, nil
}

func prepareDailySeries(raw []foundation.KLine, symbol, name string) []dailyBarPoint {
	if len(raw) == 0 {
		return nil
	}
	byDate := make(map[string]foundation.KLine, len(raw))
	dates := make([]string, 0, len(raw))
	for _, bar := range raw {
		if bar.Close <= 0 || bar.Time.IsZero() {
			continue
		}
		d := bar.Time.In(foundation.AStockLocation).Format("2006-01-02")
		if _, exists := byDate[d]; !exists {
			dates = append(dates, d)
		}
		byDate[d] = bar
	}
	if len(dates) == 0 {
		return nil
	}
	sort.Strings(dates)

	instType := foundation.ClassifyMainlandInstrument(symbol)
	limitPct := float64(inferLimitPercent(symbol, name))
	out := make([]dailyBarPoint, 0, len(dates))
	var prevClose float64

	for idx, d := range dates {
		bar := byDate[d]
		pc := bar.PreviousClose
		if pc <= 0 && prevClose > 0 {
			pc = prevClose
		}
		if pc <= 0 {
			pc = bar.Open
		}
		if pc <= 0 {
			pc = bar.Close
		}
		dailyPct := bar.ChangePercent
		if pc > 0 && (dailyPct == 0 || math.Abs(dailyPct-((bar.Close-pc)/pc*100)) > 0.25) {
			dailyPct = (bar.Close - pc) / pc * 100
		}
		logRet := 0.0
		if pc > 0 && bar.Close > 0 {
			logRet = math.Log(bar.Close / pc)
		}
		amt := bar.Amount
		if amt <= 0 && bar.Volume > 0 {
			amt = bar.Volume * bar.Close
		}

		// Trailing 20-day average amount baseline (strictly prior days to avoid self-leakage).
		vr := 1.0
		if amt > 0 && idx > 0 {
			winStart := max(0, idx-dailyVRBaselineDays)
			sumAmt := 0.0
			cnt := 0
			for j := winStart; j < idx; j++ {
				if out[j].amount > 0 {
					sumAmt += out[j].amount
					cnt++
				}
			}
			if cnt >= 1 && sumAmt > 0 {
				avgAmt := sumAmt / float64(cnt)
				vr = clampFloat(amt/avgAmt, 0.1, 10.0)
			}
		}

		isLimit := false
		isOneWord := false
		if instType == "stock" && limitPct > 0 {
			if math.Abs(dailyPct) >= limitPct-0.35 {
				isLimit = true
				if bar.High > 0 && bar.Low > 0 && math.Abs(bar.High-bar.Low)/bar.Close <= 0.002 {
					isOneWord = true
				}
			}
		}

		out = append(out, dailyBarPoint{
			date:      d,
			open:      bar.Open,
			high:      bar.High,
			low:       bar.Low,
			close:     bar.Close,
			prevClose: pc,
			amount:    amt,
			volume:    bar.Volume,
			dailyPct:  dailyPct,
			logRet:    logRet,
			vr20:      vr,
			isLimit:   isLimit,
			isOneWord: isOneWord,
		})
		prevClose = bar.Close
	}
	return out
}

func alignDailyWindow(tAll, bAll []dailyBarPoint, spec DailyRangeSpec) ([]dailyBarPoint, []dailyBarPoint) {
	bByDate := make(map[string]dailyBarPoint, len(bAll))
	for _, pt := range bAll {
		bByDate[pt.date] = pt
	}
	tCommon := make([]dailyBarPoint, 0, min(len(tAll), len(bAll)))
	bCommon := make([]dailyBarPoint, 0, min(len(tAll), len(bAll)))
	for _, tPt := range tAll {
		bPt, ok := bByDate[tPt.date]
		if !ok {
			continue
		}
		if spec.Key == "custom" {
			if spec.StartDate != "" && tPt.date < spec.StartDate {
				continue
			}
			if spec.EndDate != "" && tPt.date > spec.EndDate {
				continue
			}
		}
		tCommon = append(tCommon, tPt)
		bCommon = append(bCommon, bPt)
	}
	if spec.Key != "custom" && spec.TradingDays > 0 && len(tCommon) > spec.TradingDays {
		cut := len(tCommon) - spec.TradingDays
		tCommon = tCommon[cut:]
		bCommon = bCommon[cut:]
	}
	return tCommon, bCommon
}

func computeDailyPriceSync(tRet, bRet, tCum, bCum, weights []float64) (score, signedCorr, sameDirRate float64) {
	n := len(tRet)
	if n < 2 {
		return 0, 0, 0
	}
	corr1d := weightedPearson(tRet, bRet, weights)

	// 3-day rolling swing return correlation smooths out single-day timing jitter.
	corr3d := corr1d
	if n >= 6 {
		m := n - 2
		t3 := make([]float64, m)
		b3 := make([]float64, m)
		w3 := make([]float64, m)
		for i := 0; i < m; i++ {
			t3[i] = tRet[i] + tRet[i+1] + tRet[i+2]
			b3[i] = bRet[i] + bRet[i+1] + bRet[i+2]
			w3[i] = weights[i+2]
		}
		corr3d = weightedPearson(t3, b3, w3)
	}

	// Same-direction trading day agreement (filtering flat noise < 0.08%).
	sameW, totalW := 0.0, 0.0
	for i := 0; i < n; i++ {
		if math.Abs(bRet[i]) < 0.0008 && math.Abs(tRet[i]) < 0.0008 {
			continue
		}
		totalW += weights[i]
		if (tRet[i] >= 0 && bRet[i] >= 0) || (tRet[i] <= 0 && bRet[i] <= 0) {
			sameW += weights[i]
		}
	}
	if totalW > 0 {
		sameDirRate = sameW / totalW
	} else {
		sameDirRate = 0.5
	}

	// Cosine similarity of cumulative return paths.
	pathCos := weightedCosine(tCum, bCum, weights)

	signedCorr = clampFloat(0.68*corr1d+0.32*corr3d, -1, 1)
	if signedCorr < 0 {
		return clampFloat(10*(1+signedCorr), 0, 12), signedCorr, sameDirRate
	}
	dirScore := clampFloat((sameDirRate-0.42)/0.50*100, 0, 100)
	pathScore := mapCorrToScore(math.Max(0, pathCos))
	raw := 0.62*mapCorrToScore(signedCorr) + 0.20*dirScore + 0.18*pathScore
	return clampFloat(raw, 0, 100), signedCorr, sameDirRate
}

func computeDailyLeadLag(tRet, bRet, weights []float64, signedCorr float64) DailyLeadLagDetail {
	n := len(tRet)
	maxLag := 3
	if n < 10 {
		maxLag = max(1, (n-3)/2)
	}
	curve := make([]DailyLagPoint, 0, 2*maxLag+1)
	zeroCorr := weightedPearson(tRet, bRet, weights)
	bestLag := 0
	bestCorr := zeroCorr

	for lag := -maxLag; lag <= maxLag; lag++ {
		var xs, ys, ws []float64
		for i := 0; i < n; i++ {
			bIdx := i - lag // positive lag => target[i] follows benchmark[i-lag]
			if bIdx < 0 || bIdx >= n {
				continue
			}
			xs = append(xs, tRet[i])
			ys = append(ys, bRet[bIdx])
			ws = append(ws, weights[i])
		}
		c := 0.0
		if len(xs) >= 3 {
			c = weightedPearson(xs, ys, ws)
		}
		curve = append(curve, DailyLagPoint{LagDays: lag, Corr: round3(c)})
		if lag == 0 {
			zeroCorr = c
		}
		if c > bestCorr {
			bestCorr = c
			bestLag = lag
		}
	}

	// Require a meaningful margin over lag=0 before labeling a daily lead/lag.
	if bestLag != 0 && (bestCorr-zeroCorr < 0.06 || bestCorr < 0.25) {
		bestLag = 0
		bestCorr = zeroCorr
	}

	role, roleKey := "独立弱联动", "weak"
	switch {
	case signedCorr <= -0.25:
		role, roleKey = "反向跷跷板", "seesaw"
	case bestCorr < 0.22:
		role, roleKey = "独立弱联动", "weak"
	case bestLag == 0:
		role, roleKey = "同日同步共振", "sync"
	case bestLag > 0:
		role, roleKey = fmt.Sprintf("滞后 %d 日跟风", bestLag), "lag"
	default:
		role, roleKey = fmt.Sprintf("领先 %d 日先手", -bestLag), "lead"
	}

	return DailyLeadLagDetail{
		LagDays:  bestLag,
		ZeroCorr: round3(zeroCorr),
		BestCorr: round3(bestCorr),
		Role:     role,
		RoleKey:  roleKey,
		Curve:    curve,
	}
}

func dailyLeadLagScoreValue(detail DailyLeadLagDetail) float64 {
	if detail.RoleKey == "seesaw" {
		return 8
	}
	if detail.BestCorr <= 0 {
		return 0
	}
	base := mapCorrToScore(detail.BestCorr)
	penalty := math.Abs(float64(detail.LagDays)) * 5.0
	return clampFloat(base-penalty, 0, 100)
}

func computeDailyImpulses(tAligned, bAligned []dailyBarPoint, benchType string) (DailyImpulseSummary, map[int]DailyImpulseEvent) {
	n := len(bAligned)
	eventsByIdx := make(map[int]DailyImpulseEvent)
	if n < 3 {
		return DailyImpulseSummary{Summary: "区间样本较短，暂未识别显著异动日"}, eventsByIdx
	}

	bPcts := make([]float64, n)
	for i := 0; i < n; i++ {
		bPcts[i] = bAligned[i].dailyPct
	}
	_, std := meanStd(bPcts)
	floor := 1.8
	if benchType == "index" {
		floor = 1.1
	} else if benchType == "etf" {
		floor = 1.4
	}
	threshold := math.Max(floor, 1.3*std)

	type candidateDay struct {
		idx int
		abs float64
	}
	cands := make([]candidateDay, 0, n)
	for i := 0; i < n; i++ {
		if math.Abs(bAligned[i].dailyPct) >= threshold {
			cands = append(cands, candidateDay{idx: i, abs: math.Abs(bAligned[i].dailyPct)})
		}
	}
	if len(cands) > 8 {
		sort.Slice(cands, func(i, j int) bool { return cands[i].abs > cands[j].abs })
		cands = cands[:8]
		sort.Slice(cands, func(i, j int) bool { return cands[i].idx < cands[j].idx })
	}

	events := make([]DailyImpulseEvent, 0, len(cands))
	followedCount := 0
	volConfirmedCount := 0
	lagSum := 0.0

	for _, c := range cands {
		i := c.idx
		bPct := bAligned[i].dailyPct
		dir := "up"
		sign := 1.0
		if bPct < 0 {
			dir = "down"
			sign = -1.0
		}
		followFloor := math.Max(0.45, math.Abs(bPct)*0.30)

		tSame := tAligned[i].dailyPct
		vrSame := tAligned[i].vr20
		bestChange := tSame
		bestVR := vrSame
		bestLag := 0
		followed := sign*tSame >= followFloor

		if !followed && i+1 < n {
			tNext := tAligned[i+1].dailyPct
			if sign*tNext >= followFloor {
				followed = true
				bestChange = tNext
				bestVR = tAligned[i+1].vr20
				bestLag = 1
			}
		}
		volConfirmed := followed && bestVR >= 1.25
		if followed {
			followedCount++
			lagSum += float64(bestLag)
		}
		if volConfirmed {
			volConfirmedCount++
		}

		evt := DailyImpulseEvent{
			Date:            bAligned[i].date,
			Direction:       dir,
			BenchmarkChange: round2(bPct),
			TargetChange:    round2(bestChange),
			TargetVR:        round2(bestVR),
			LagDays:         bestLag,
			Followed:        followed,
			VolumeConfirmed: volConfirmed,
		}
		events = append(events, evt)
		eventsByIdx[i] = evt
	}

	avgLag := 0.0
	if followedCount > 0 {
		avgLag = round2(lagSum / float64(followedCount))
	}
	summary := "基准区间内走势平稳，未触发显著放量异动日"
	if len(events) > 0 {
		summary = fmt.Sprintf("基准区间 %d 个显著异动日，目标跟进 %d 次（%d 次放量确认，平均滞后 %.1f 日）",
			len(events), followedCount, volConfirmedCount, avgLag)
	}
	return DailyImpulseSummary{
		BenchmarkCount:       len(events),
		FollowedCount:        followedCount,
		VolumeConfirmedCount: volConfirmedCount,
		AvgLagDays:           avgLag,
		Summary:              summary,
		Events:               events,
	}, eventsByIdx
}

func computeDailyElasticityAsymmetry(tRet, bRet, weights []float64, impulses DailyImpulseSummary, signedCorr float64, benchType string) (AsymmetryDetail, float64) {
	beta, r2 := weightedOLS(bRet, tRet, weights)
	beta = clampFloat(beta, -4.0, 4.0)

	upNum, upDen := 0.0, 0.0
	dnNum, dnDen := 0.0, 0.0
	for i := range bRet {
		if bRet[i] > 0.0025 {
			upNum += weights[i] * tRet[i]
			upDen += weights[i] * bRet[i]
		} else if bRet[i] < -0.0025 {
			dnNum += weights[i] * tRet[i]
			dnDen += weights[i] * bRet[i]
		}
	}
	upCap := 0.0
	if upDen > 1e-9 {
		upCap = clampFloat(upNum/upDen, -3.0, 5.0)
	}
	dnCap := 0.0
	if dnDen < -1e-9 {
		dnCap = clampFloat(dnNum/dnDen, -3.0, 5.0)
	}

	refScale := 1.0
	if benchType == "index" {
		refScale = 1.6
	} else if benchType == "etf" {
		refScale = 1.25
	}
	uNorm := upCap / refScale
	dNorm := dnCap / refScale

	label := "弹性一般"
	switch {
	case signedCorr <= -0.25 || beta < -0.15:
		label = "反向波动"
	case uNorm >= 0.70 && dNorm <= 0.55 && uNorm-dNorm >= 0.25:
		label = "跟涨抗跌"
	case dNorm >= 0.70 && uNorm <= 0.45 && dNorm-uNorm >= 0.25:
		label = "跟跌不跟涨"
	case uNorm >= 1.25 && dNorm >= 1.15:
		label = "放大弹性"
	case uNorm >= 0.65 && dNorm >= 0.65:
		label = "同涨同跌"
	case math.Abs(uNorm) < 0.35 && math.Abs(dNorm) < 0.35:
		label = "弹性偏弱"
	case uNorm > dNorm:
		label = "偏强跟随"
	default:
		label = "偏弱跟随"
	}

	detail := AsymmetryDetail{
		Beta:            round2(beta),
		R2:              round3(r2),
		UpsideCapture:   round2(upCap),
		DownsideCapture: round2(dnCap),
		Label:           label,
	}

	if signedCorr < 0 {
		return detail, clampFloat(10*(1+signedCorr), 0, 12)
	}
	r2Score := clampFloat(math.Sqrt(clampFloat(r2, 0, 1))*100, 0, 100)
	effBeta := beta / refScale
	betaFit := 0.0
	if effBeta > 0 {
		if effBeta <= 1.0 {
			betaFit = effBeta * 100.0
		} else if effBeta <= 2.2 {
			betaFit = 100.0 - (effBeta-1.0)*18.0
		} else {
			betaFit = math.Max(40, 78.4-(effBeta-2.2)*20.0)
		}
	}
	impulseRate := 0.55
	if impulses.BenchmarkCount > 0 {
		impulseRate = float64(impulses.FollowedCount) / float64(impulses.BenchmarkCount)
	}
	score := 0.50*r2Score + 0.22*betaFit + 0.28*(impulseRate*100)
	return detail, clampFloat(score, 0, 100)
}

func computeDailyVolumeSync(tAligned, bAligned []dailyBarPoint, weights []float64) (DailyVolumeDetail, float64) {
	n := len(tAligned)
	tVRs := make([]float64, n)
	bVRs := make([]float64, n)
	tDir := make([]float64, n)
	bDir := make([]float64, n)
	tSum, bSum := 0.0, 0.0
	surgeDays, surgeResp, divCount := 0, 0, 0

	for i := 0; i < n; i++ {
		tVRs[i] = tAligned[i].vr20
		bVRs[i] = bAligned[i].vr20
		tSum += tAligned[i].vr20
		bSum += bAligned[i].vr20

		tSign := 1.0
		if tAligned[i].dailyPct < 0 {
			tSign = -1.0
		}
		bSign := 1.0
		if bAligned[i].dailyPct < 0 {
			bSign = -1.0
		}
		tDir[i] = tSign * math.Log1p(math.Max(0, tAligned[i].vr20-0.5))
		bDir[i] = bSign * math.Log1p(math.Max(0, bAligned[i].vr20-0.5))

		if bAligned[i].vr20 >= 1.35 {
			surgeDays++
			if tAligned[i].vr20 >= 1.20 && tSign == bSign {
				surgeResp++
			} else if tAligned[i].vr20 >= 1.35 && tSign != bSign {
				divCount++
			}
		} else if tAligned[i].vr20 >= 1.50 && bAligned[i].dailyPct >= 1.0 && tAligned[i].dailyPct <= -0.5 {
			divCount++
		}
	}

	tAvg := tSum / float64(max(1, n))
	bAvg := bSum / float64(max(1, n))
	rStart := max(0, n-5)
	r5T, r5B := 0.0, 0.0
	for i := rStart; i < n; i++ {
		r5T += tAligned[i].vr20
		r5B += bAligned[i].vr20
	}
	r5Cnt := float64(max(1, n-rStart))
	r5T /= r5Cnt
	r5B /= r5Cnt

	vrCorr := weightedPearson(tVRs, bVRs, weights)
	dirSync := weightedCosine(tDir, bDir, weights)
	surgeRate := 0.5
	if surgeDays > 0 {
		surgeRate = float64(surgeResp) / float64(surgeDays)
	}

	status := "量能温和同步"
	switch {
	case dirSync <= -0.25:
		status = "资金反向背离"
	case divCount >= 2 && surgeRate < 0.4:
		status = "放量滞涨预警"
	case dirSync >= 0.45 && (surgeRate >= 0.55 || (tAvg >= 1.15 && bAvg >= 1.15)):
		status = "量价同步放大"
	case dirSync >= 0.28 && tAvg < 0.90 && bAvg < 0.90:
		status = "缩量同步震荡"
	case dirSync < 0.18 && vrCorr < 0.20:
		status = "量能联动偏弱"
	}

	detail := DailyVolumeDetail{
		TargetAvgVR:       round2(tAvg),
		BenchmarkAvgVR:    round2(bAvg),
		Recent5dVRTarget:  round2(r5T),
		Recent5dVRBench:   round2(r5B),
		DirectedSync:      round3(dirSync),
		SurgeResponseRate: round3(surgeRate),
		DivergenceCount:   divCount,
		BaselineDays:      dailyVRBaselineDays,
		Status:            status,
	}

	if dirSync < -0.20 {
		return detail, clampFloat(14*(1+dirSync), 0, 18)
	}
	score := 0.48*mapCorrToScore(math.Max(0, dirSync)) + 0.27*mapCorrToScore(math.Max(0, vrCorr)) + 0.25*(surgeRate*100)
	if divCount >= 2 {
		score -= float64(min(divCount, 4)) * 4.5
	}
	return detail, clampFloat(score, 0, 100)
}

func computeDailySubWindowScore(tSub, bSub []dailyBarPoint, tRet, bRet, tCum, bCum []float64, benchType string) int {
	n := len(tSub)
	if n < 2 {
		return 0
	}
	w := make([]float64, n)
	for i := range w {
		w[i] = 1.0
	}
	priceSync, signedCorr, _ := computeDailyPriceSync(tRet, bRet, tCum, bCum, w)
	_, elast := computeDailyElasticityAsymmetry(tRet, bRet, w, DailyImpulseSummary{}, signedCorr, benchType)
	_, vol := computeDailyVolumeSync(tSub, bSub, w)
	lead := mapCorrToScore(math.Max(0, signedCorr))
	return compositeFollowScore(priceSync, elast, lead, vol, signedCorr)
}

func evaluateDailyMarketControl(tAligned, bAligned, mAll []dailyBarPoint, mSym, mName string, rawCorr float64) *MarketControl {
	if len(mAll) < 3 {
		return nil
	}
	mByDate := make(map[string]dailyBarPoint, len(mAll))
	for _, pt := range mAll {
		mByDate[pt.date] = pt
	}
	var tR, bR, mR, w []float64
	for i := range tAligned {
		mPt, ok := mByDate[tAligned[i].date]
		if !ok {
			continue
		}
		tR = append(tR, tAligned[i].logRet)
		bR = append(bR, bAligned[i].logRet)
		mR = append(mR, mPt.logRet)
		w = append(w, 1.0)
	}
	if len(tR) < 4 {
		return nil
	}
	betaT, _ := weightedOLS(mR, tR, w)
	betaB, _ := weightedOLS(mR, bR, w)
	resT := make([]float64, len(tR))
	resB := make([]float64, len(bR))
	for i := range tR {
		resT[i] = tR[i] - betaT*mR[i]
		resB[i] = bR[i] - betaB*mR[i]
	}
	excess := weightedPearson(resT, resB, w)
	marketDriven := rawCorr >= 0.45 && excess < 0.22 && (rawCorr-excess) >= 0.25
	note := fmt.Sprintf("剔除%s后超额收益相关 %.2f（原始 %.2f），存在独立于大盘的真实共振", mName, excess, rawCorr)
	if marketDriven {
		note = fmt.Sprintf("剔除%s后超额相关由 %.2f 降至 %.2f，区间同步主要由大盘同涨同跌驱动", mName, rawCorr, excess)
	} else if excess <= -0.22 {
		note = fmt.Sprintf("剔除%s后超额相关 %.2f，板块内部存在资金跷跷板效应", mName, excess)
	}
	return &MarketControl{
		IndexSymbol:     mSym,
		IndexName:       mName,
		RawPriceCorr:    round3(rawCorr),
		ExcessPriceCorr: round3(excess),
		MarketDriven:    marketDriven,
		Note:            note,
	}
}

func describeDailyRegimeChange(delta, recentDays, totalDays int) string {
	if totalDays <= recentDays {
		return fmt.Sprintf("短周期全段（共 %d 日）", totalDays)
	}
	switch {
	case delta >= 12:
		return fmt.Sprintf("近期明显增强（近%d日 +%d）", recentDays, delta)
	case delta >= 5:
		return fmt.Sprintf("近期温和增强（近%d日 +%d）", recentDays, delta)
	case delta <= -18:
		return fmt.Sprintf("近期明显脱钩（近%d日 %d）", recentDays, delta)
	case delta <= -7:
		return fmt.Sprintf("近期同步走弱（近%d日 %d）", recentDays, delta)
	default:
		if delta >= 0 {
			return fmt.Sprintf("节奏延续平稳（近%d日 +%d）", recentDays, delta)
		}
		return fmt.Sprintf("节奏延续平稳（近%d日 %d）", recentDays, delta)
	}
}

func buildDailyLimitStatus(tLim, bLim, tOne, bOne int) DailyLimitStatus {
	st := DailyLimitStatus{
		TargetLimitDays:      tLim,
		BenchmarkLimitDays:   bLim,
		TargetOneWordDays:    tOne,
		BenchmarkOneWordDays: bOne,
	}
	var notes []string
	if tOne > 0 || bOne > 0 {
		notes = append(notes, fmt.Sprintf("区间含一字板交易日（目标 %d 日 / 基准 %d 日），已自动降低权重防回归失真", tOne, bOne))
	} else if tLim > 0 || bLim > 0 {
		notes = append(notes, fmt.Sprintf("区间触及涨跌停（目标 %d 日 / 基准 %d 日）", tLim, bLim))
	}
	st.Note = strings.Join(notes, "；")
	return st
}

func buildDailyResonanceTags(
	score int,
	signedCorr float64,
	leadLag DailyLeadLagDetail,
	asym AsymmetryDetail,
	vol DailyVolumeDetail,
	mc *MarketControl,
	lim DailyLimitStatus,
) []string {
	tags := make([]string, 0, 6)
	switch {
	case signedCorr <= -0.25:
		tags = append(tags, "反向跷跷板")
	case score >= 75:
		tags = append(tags, "强波段共振")
	case score >= 55:
		tags = append(tags, "中度跟随")
	case score >= 35:
		tags = append(tags, "弱跟随")
	default:
		tags = append(tags, "独立走势")
	}
	if leadLag.Role != "" && leadLag.RoleKey != "weak" && leadLag.RoleKey != "seesaw" {
		tags = append(tags, leadLag.Role)
	}
	if vol.Status != "" {
		tags = append(tags, vol.Status)
	}
	if asym.Label != "" && asym.Label != "反向波动" {
		tags = append(tags, asym.Label)
	}
	if mc != nil && mc.MarketDriven {
		tags = append(tags, "大盘驱动为主")
	}
	if lim.TargetOneWordDays > 0 || lim.BenchmarkOneWordDays > 0 {
		tags = append(tags, "含一字板降权")
	}
	return uniqueStrings(tags)
}

func buildDailyResonanceSummary(
	targetName, benchName, rangeLabel string,
	tradingDays, periodScore, recentScore, recentDays int,
	signedCorr float64,
	leadLag DailyLeadLagDetail,
	asym AsymmetryDetail,
	vol DailyVolumeDetail,
	imp DailyImpulseSummary,
	mc *MarketControl,
) string {
	var b strings.Builder
	if signedCorr <= -0.25 {
		fmt.Fprintf(&b, "%s 对 %s 在%s（%d 个交易日）呈反向跷跷板（有向相关 %.2f），表现为「%s · %s」；",
			targetName, benchName, rangeLabel, tradingDays, signedCorr, asym.Label, vol.Status)
	} else {
		fmt.Fprintf(&b, "%s 对 %s 在%s（%d 个交易日）日K共振度 %d 分（近%d日 %d 分），表现为「%s · %s · %s」；",
			targetName, benchName, rangeLabel, tradingDays, periodScore, recentDays, recentScore, leadLag.Role, asym.Label, vol.Status)
	}
	b.WriteString(imp.Summary)
	if mc != nil && mc.MarketDriven {
		b.WriteString("；注意去大盘后超额相关明显衰减，主要受大盘共性驱动。")
	} else {
		b.WriteString("。")
	}
	return b.String()
}

func buildDailyChartPoints(tAligned, bAligned []dailyBarPoint, tCum, bCum []float64, impulses map[int]DailyImpulseEvent) []DailyChartPoint {
	n := len(tAligned)
	points := make([]DailyChartPoint, 0, n)
	for i := 0; i < n; i++ {
		maStart := max(0, i-4)
		tMA, bMA := 0.0, 0.0
		cnt := float64(i - maStart + 1)
		for j := maStart; j <= i; j++ {
			tMA += tCum[j]
			bMA += bCum[j]
		}
		pt := DailyChartPoint{
			Date:                 tAligned[i].date,
			TargetCumReturn:      round2(tCum[i]),
			BenchmarkCumReturn:   round2(bCum[i]),
			TargetDailyChange:    round2(tAligned[i].dailyPct),
			BenchmarkDailyChange: round2(bAligned[i].dailyPct),
			TargetMA5Return:      round2(tMA / cnt),
			BenchmarkMA5Return:   round2(bMA / cnt),
			TargetVR:             round2(tAligned[i].vr20),
			BenchmarkVR:          round2(bAligned[i].vr20),
			TargetAmount:         tAligned[i].amount,
			BenchmarkAmount:      bAligned[i].amount,
		}
		if imp, ok := impulses[i]; ok {
			pt.ImpulseDir = imp.Direction
			pt.ImpulseFollowed = imp.Followed
		}
		points = append(points, pt)
	}
	return points
}

func buildDailySecuritySummary(symbol, name, industry string, baseClose float64, aligned []dailyBarPoint, avgVR float64) DailySecuritySummary {
	last := aligned[len(aligned)-1]
	amtSum := 0.0
	for _, pt := range aligned {
		amtSum += pt.amount
	}
	return DailySecuritySummary{
		Symbol:              symbol,
		Name:                name,
		InstrumentType:      foundation.ClassifyMainlandInstrument(symbol),
		StartClose:          round4(baseClose),
		EndClose:            round4(last.close),
		PeriodReturn:        round2(pctChange(last.close, baseClose)),
		LatestChangePercent: round2(last.dailyPct),
		AvgAmount:           amtSum / float64(max(1, len(aligned))),
		AvgVolumeRatio:      round2(avgVR),
		Industry:            industry,
	}
}

// fetchDailyKLine fetches daily bars with in-memory TTL caching and singleflight deduplication.
// It always requests at least dailyMinCacheFetchLimit bars so switching presets (1w..1y) is instant.
func (s *Service) fetchDailyKLine(ctx context.Context, symbol string, minBars int) ([]foundation.KLine, bool, error) {
	if s == nil || s.dailyKLine == nil {
		return nil, false, fmt.Errorf("daily K-line provider unavailable")
	}
	need := max(dailyMinCacheFetchLimit, minBars)
	if need > dailyMaxFetchLimit {
		need = dailyMaxFetchLimit
	}
	now := time.Now()

	s.dailyCacheMu.Lock()
	if s.dailyCache == nil {
		s.dailyCache = make(map[string]dailyKLineCacheEntry, 128)
		s.dailyInflight = make(map[string]*dailyKLineFlight, 32)
	}
	if entry, ok := s.dailyCache[symbol]; ok && now.Before(entry.expiresAt) && entry.requestedLimit >= need {
		bars := entry.bars
		s.dailyCacheMu.Unlock()
		return bars, true, nil
	}
	if flight, ok := s.dailyInflight[symbol]; ok {
		s.dailyCacheMu.Unlock()
		select {
		case <-flight.done:
			if flight.err == nil && len(flight.bars) > 0 {
				return flight.bars, true, nil
			}
			return flight.bars, false, flight.err
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
	}
	flight := &dailyKLineFlight{done: make(chan struct{})}
	s.dailyInflight[symbol] = flight
	s.dailyCacheMu.Unlock()

	bars, err := s.dailyKLine.KLine(ctx, symbol, "day", need)
	flight.bars = bars
	flight.err = err

	s.dailyCacheMu.Lock()
	delete(s.dailyInflight, symbol)
	if err == nil && len(bars) > 0 {
		if len(s.dailyCache) > 600 {
			pruneDailyCacheLocked(s.dailyCache, time.Now())
		}
		s.dailyCache[symbol] = dailyKLineCacheEntry{
			bars:           bars,
			requestedLimit: need,
			expiresAt:      time.Now().Add(dailyCacheTTL),
		}
	}
	close(flight.done)
	s.dailyCacheMu.Unlock()

	return bars, false, err
}

func pruneDailyCacheLocked(cache map[string]dailyKLineCacheEntry, now time.Time) {
	for sym, entry := range cache {
		if now.After(entry.expiresAt) {
			delete(cache, sym)
		}
	}
	if len(cache) <= 500 {
		return
	}
	for sym := range cache {
		delete(cache, sym)
		if len(cache) <= 400 {
			break
		}
	}
}

// CompareDaily calculates 1v1 daily K-line 4D resonance between target and benchmark for a range.
func (s *Service) CompareDaily(ctx context.Context, targetInput, benchmarkInput string, spec DailyRangeSpec) (DailyCompareResult, error) {
	if s == nil || s.dailyKLine == nil {
		return DailyCompareResult{}, fmt.Errorf("daily resonance provider unavailable")
	}
	targetSym, targetFallbackName, err := foundation.ResolveBenchmarkSymbol(targetInput)
	if err != nil {
		return DailyCompareResult{}, fmt.Errorf("无效目标标的 %q: %w", targetInput, err)
	}
	benchSym, benchFallbackName, err := foundation.ResolveBenchmarkSymbol(benchmarkInput)
	if err != nil {
		return DailyCompareResult{}, fmt.Errorf("无效对比基准 %q: %w", benchmarkInput, err)
	}
	if targetSym.Canonical == benchSym.Canonical {
		return DailyCompareResult{}, fmt.Errorf("目标标的与对比基准不能相同（%s）", targetSym.Canonical)
	}

	needMarketControl := foundation.ClassifyMainlandInstrument(benchSym.Canonical) != "index" &&
		targetSym.Canonical != defaultMarketControlSymbol &&
		benchSym.Canonical != defaultMarketControlSymbol

	var (
		targetBars []foundation.KLine
		benchBars  []foundation.KLine
		marketBars []foundation.KLine
		targetErr  error
		benchErr   error
		marketErr  error
		wg         sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		targetBars, _, targetErr = s.fetchDailyKLine(ctx, targetSym.Canonical, spec.RequiredBars)
	}()
	go func() {
		defer wg.Done()
		benchBars, _, benchErr = s.fetchDailyKLine(ctx, benchSym.Canonical, spec.RequiredBars)
	}()
	if needMarketControl {
		wg.Add(1)
		go func() {
			defer wg.Done()
			marketBars, _, marketErr = s.fetchDailyKLine(ctx, defaultMarketControlSymbol, spec.RequiredBars)
		}()
	}
	wg.Wait()

	if targetErr != nil {
		return DailyCompareResult{}, fmt.Errorf("获取目标日线失败（%s）: %w", targetSym.Canonical, targetErr)
	}
	if benchErr != nil {
		return DailyCompareResult{}, fmt.Errorf("获取基准日线失败（%s）: %w", benchSym.Canonical, benchErr)
	}

	targetName := s.resolveDailyDisplayName(ctx, targetSym.Canonical, targetFallbackName)
	benchName := s.resolveDailyDisplayName(ctx, benchSym.Canonical, benchFallbackName)
	targetInd, benchInd := "", ""
	if cat, ok := s.lookupCatalog(ctx, targetSym.Canonical); ok {
		targetInd = cat.Industry
	}
	if cat, ok := s.lookupCatalog(ctx, benchSym.Canonical); ok {
		benchInd = cat.Industry
	}

	opts := DailyCompareOptions{
		Range:             spec,
		TargetSymbol:      targetSym.Canonical,
		TargetName:        targetName,
		TargetIndustry:    targetInd,
		BenchmarkSymbol:   benchSym.Canonical,
		BenchmarkName:     benchName,
		BenchmarkIndustry: benchInd,
	}
	if needMarketControl && marketErr == nil && len(marketBars) >= 3 {
		opts.MarketBars = marketBars
		opts.MarketSymbol = defaultMarketControlSymbol
		opts.MarketName = "沪深300"
	}
	return CompareDaily(targetBars, benchBars, opts)
}

type dailyCandidateJob struct {
	symbol   string
	name     string
	industry string
	isIndex  bool
}

// ScanDailyResonant discovers the most resonant stocks and major indices over the chosen daily range.
func (s *Service) ScanDailyResonant(ctx context.Context, req DailyScanRequest) (DailyScanResult, error) {
	started := time.Now()
	if s == nil || s.dailyKLine == nil {
		return DailyScanResult{}, fmt.Errorf("daily resonance provider unavailable")
	}
	targetSym, targetFallbackName, err := foundation.ResolveBenchmarkSymbol(req.Symbol)
	if err != nil {
		return DailyScanResult{}, fmt.Errorf("无效目标标的 %q: %w", req.Symbol, err)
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
	spec := req.Range
	if spec.Key == "" {
		spec, _ = ParseDailyRange(defaultDailyRangeKey, "", "")
	}

	relatedThemes, sectorSet, targetIndustry := s.buildRelatedPool(ctx, targetSym.Canonical)

	// Gather snapshot rows for liquidity filtering and display names.
	var snapRows []foundation.MarketSnapshotRow
	if s.snapshot != nil {
		if rows, _, snapErr := s.snapshot.SharedMarketSnapshot(ctx); snapErr == nil && len(rows) > 0 {
			snapRows = rows
		}
	}

	jobs, universeCount := s.buildDailyCandidatePool(ctx, targetSym.Canonical, scope, sectorSet, snapRows)
	for _, idxDef := range majorResonanceIndices {
		if idxDef.Symbol == targetSym.Canonical {
			continue
		}
		jobs = append(jobs, dailyCandidateJob{symbol: idxDef.Symbol, name: idxDef.Name, isIndex: true})
	}
	if len(jobs) == 0 {
		return DailyScanResult{}, fmt.Errorf("未检索到符合条件的日K共振候选标的")
	}

	// Prefetch target + CSI300 daily bars concurrently.
	var (
		targetBars []foundation.KLine
		marketBars []foundation.KLine
		targetErr  error
		marketErr  error
		initWG     sync.WaitGroup
	)
	initWG.Add(1)
	go func() {
		defer initWG.Done()
		targetBars, _, targetErr = s.fetchDailyKLine(ctx, targetSym.Canonical, spec.RequiredBars)
	}()
	if req.OrthogonalMarket && targetSym.Canonical != defaultMarketControlSymbol {
		initWG.Add(1)
		go func() {
			defer initWG.Done()
			marketBars, _, marketErr = s.fetchDailyKLine(ctx, defaultMarketControlSymbol, spec.RequiredBars)
		}()
	}
	initWG.Wait()
	if targetErr != nil {
		return DailyScanResult{}, fmt.Errorf("获取目标日线失败（%s）: %w", targetSym.Canonical, targetErr)
	}
	targetName := s.resolveDailyDisplayName(ctx, targetSym.Canonical, targetFallbackName)

	var marketControlBars []foundation.KLine
	if req.OrthogonalMarket && marketErr == nil && len(marketBars) >= 3 {
		marketControlBars = marketBars
	}

	type dailyRefineOut struct {
		candidate DailyResonanceCandidate
		isIndex   bool
		cacheHit  bool
		ok        bool
	}
	results := make([]dailyRefineOut, len(jobs))
	conc := max(s.refineConcurrency, dailyRefineConcurrency)
	sem := make(chan struct{}, conc)
	var wg sync.WaitGroup

	for idx, job := range jobs {
		wg.Add(1)
		go func(i int, j dailyCandidateJob) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			var candBars []foundation.KLine
			var hit bool
			var fetchErr error
			if j.symbol == defaultMarketControlSymbol && len(marketControlBars) >= 3 {
				candBars, hit = marketControlBars, true
			} else {
				candBars, hit, fetchErr = s.fetchDailyKLine(ctx, j.symbol, spec.RequiredBars)
			}
			if fetchErr != nil || len(candBars) < 3 {
				return
			}
			candName := j.name
			if candName == "" || candName == j.symbol {
				candName = s.resolveDailyDisplayName(ctx, j.symbol, candName)
			}
			cmp, cmpErr := CompareDaily(targetBars, candBars, DailyCompareOptions{
				Range:             spec,
				TargetSymbol:      targetSym.Canonical,
				TargetName:        targetName,
				TargetIndustry:    targetIndustry,
				BenchmarkSymbol:   j.symbol,
				BenchmarkName:     candName,
				BenchmarkIndustry: j.industry,
				MarketBars:        marketControlBars,
				MarketSymbol:      defaultMarketControlSymbol,
				MarketName:        "沪深300",
			})
			if cmpErr != nil {
				return
			}
			excessCorr := 0.0
			if cmp.MarketControl != nil {
				excessCorr = cmp.MarketControl.ExcessPriceCorr
			}
			rc := DailyResonanceCandidate{
				Symbol:              cmp.Benchmark.Symbol,
				Name:                cmp.Benchmark.Name,
				InstrumentType:      cmp.Benchmark.InstrumentType,
				Industry:            j.industry,
				SharedThemes:        relatedThemes[cmp.Benchmark.Symbol],
				LatestPrice:         cmp.Benchmark.EndClose,
				PeriodReturn:        cmp.Benchmark.PeriodReturn,
				LatestChangePercent: cmp.Benchmark.LatestChangePercent,
				AvgAmount:           cmp.Benchmark.AvgAmount,
				AvgVolumeRatio:      cmp.Volume.BenchmarkAvgVR,
				Recent5dVR:          cmp.Volume.Recent5dVRBench,
				PeriodScore:         cmp.PeriodScore,
				RecentScore:         cmp.RecentScore,
				RegimeDelta:         cmp.RegimeDelta,
				SignedCorr:          cmp.SignedCorr,
				SameDirectionRate:   cmp.SameDirectionRate,
				ExcessPriceCorr:     excessCorr,
				Role:                cmp.LeadLag.Role,
				RoleKey:             cmp.LeadLag.RoleKey,
				LagDays:             cmp.LeadLag.LagDays,
				AsymmetryLabel:      cmp.Asymmetry.Label,
				VolumeStatus:        cmp.Volume.Status,
				ImpulseSummary:      cmp.Impulses.Summary,
				Dimensions:          cmp.Dimensions,
				Tags:                cmp.Tags,
			}
			results[i] = dailyRefineOut{candidate: rc, isIndex: j.isIndex, cacheHit: hit, ok: true}
		}(idx, job)
	}
	wg.Wait()

	refinedStocks := make([]DailyResonanceCandidate, 0, len(jobs))
	refinedIndices := make([]DailyResonanceCandidate, 0, len(majorResonanceIndices))
	refinedSeesaw := make([]DailyResonanceCandidate, 0, 6)
	refinedCount := 0
	cacheHits := 0

	for _, r := range results {
		if !r.ok {
			continue
		}
		refinedCount++
		if r.cacheHit {
			cacheHits++
		}
		if r.candidate.SignedCorr <= -0.22 {
			refinedSeesaw = append(refinedSeesaw, r.candidate)
		} else if r.isIndex {
			refinedIndices = append(refinedIndices, r.candidate)
		} else {
			refinedStocks = append(refinedStocks, r.candidate)
		}
	}

	sort.Slice(refinedStocks, func(i, j int) bool {
		si := dailyRankScore(refinedStocks[i], req.OrthogonalMarket)
		sj := dailyRankScore(refinedStocks[j], req.OrthogonalMarket)
		if si != sj {
			return si > sj
		}
		return refinedStocks[i].RecentScore > refinedStocks[j].RecentScore
	})
	if len(refinedStocks) > limit {
		refinedStocks = refinedStocks[:limit]
	}

	refinedPos := make([]DailyResonanceCandidate, 0, len(refinedStocks)+len(refinedIndices))
	refinedPos = append(refinedPos, refinedStocks...)
	refinedPos = append(refinedPos, refinedIndices...)
	sort.Slice(refinedPos, func(i, j int) bool {
		si := dailyUnifiedDisplayScore(refinedPos[i])
		sj := dailyUnifiedDisplayScore(refinedPos[j])
		if si != sj {
			return si > sj
		}
		return refinedPos[i].PeriodScore > refinedPos[j].PeriodScore
	})

	sort.Slice(refinedSeesaw, func(i, j int) bool {
		return refinedSeesaw[i].SignedCorr < refinedSeesaw[j].SignedCorr
	})
	if len(refinedSeesaw) > 4 {
		refinedSeesaw = refinedSeesaw[:4]
	}

	// Build target daily summary aligned to the requested range.
	tAll := prepareDailySeries(targetBars, targetSym.Canonical, targetName)
	tWin, _ := alignDailyWindow(tAll, tAll, spec)
	if len(tWin) == 0 {
		return DailyScanResult{}, fmt.Errorf("所选时间范围内目标日线为空（%s）", targetSym.Canonical)
	}
	tBase := tWin[0].prevClose
	if tBase <= 0 {
		tBase = tWin[0].close
	}
	vrSum := 0.0
	for _, pt := range tWin {
		vrSum += pt.vr20
	}
	targetSummary := buildDailySecuritySummary(targetSym.Canonical, targetName, targetIndustry, tBase, tWin, vrSum/float64(len(tWin)))

	note := fmt.Sprintf("日K四维精算覆盖 %d 个候选标的（命中缓存 %d），含 %d 个主要指数统一排序",
		refinedCount, cacheHits, len(refinedIndices))

	return DailyScanResult{
		Target:           targetSummary,
		RangeKey:         spec.Key,
		RangeLabel:       spec.Label,
		StartDate:        tWin[0].date,
		EndDate:          tWin[len(tWin)-1].date,
		TradingDays:      len(tWin),
		Scope:            scope,
		MarketOrthogonal: req.OrthogonalMarket,
		UniverseCount:    universeCount,
		CandidateCount:   len(jobs),
		RefinedCount:     refinedCount,
		CacheHits:        cacheHits,
		TotalMS:          time.Since(started).Milliseconds(),
		Note:             note,
		Items:            refinedPos,
		SeesawItems:      refinedSeesaw,
		Meta: foundation.SourceMeta{
			Source:    "resonance:daily-kline",
			FetchedAt: time.Now(),
			LatencyMS: time.Since(started).Milliseconds(),
			TradeDate: tWin[len(tWin)-1].date,
		},
	}, nil
}

type dailyPoolItem struct {
	symbol   string
	name     string
	industry string
	amount   float64
}

func (s *Service) buildDailyCandidatePool(
	ctx context.Context,
	targetSym string,
	scope string,
	sectorSet map[string]bool,
	snapRows []foundation.MarketSnapshotRow,
) ([]dailyCandidateJob, int) {
	s.ensureCatalog(ctx)
	s.catalogMu.Lock()
	catalogCopy := make(map[string]foundation.StockCatalogEntry, len(s.catalogBySym))
	for k, v := range s.catalogBySym {
		catalogCopy[k] = v
	}
	s.catalogMu.Unlock()

	snapBySym := make(map[string]foundation.MarketSnapshotRow, len(snapRows))
	for _, row := range snapRows {
		sym := normalizeRowSymbol(row.Symbol)
		if sym == "" || sym == targetSym {
			continue
		}
		if row.Price <= 0 || strings.Contains(strings.ToUpper(row.Name), "ST") {
			continue
		}
		snapBySym[sym] = row
	}

	universeCount := len(snapBySym)
	if universeCount == 0 {
		universeCount = len(catalogCopy)
	}

	sectorItems := make([]dailyPoolItem, 0, len(sectorSet))
	for sym := range sectorSet {
		if sym == targetSym {
			continue
		}
		entry := catalogCopy[sym]
		row, hasRow := snapBySym[sym]
		name := firstNonEmptyString(row.Name, entry.Name, sym)
		if strings.Contains(strings.ToUpper(name), "ST") {
			continue
		}
		if hasRow && row.Amount > 0 && row.Amount < 1.5e7 {
			continue
		}
		sectorItems = append(sectorItems, dailyPoolItem{
			symbol:   sym,
			name:     name,
			industry: entry.Industry,
			amount:   row.Amount,
		})
	}
	sort.Slice(sectorItems, func(i, j int) bool {
		if sectorItems[i].amount != sectorItems[j].amount {
			return sectorItems[i].amount > sectorItems[j].amount
		}
		return sectorItems[i].symbol < sectorItems[j].symbol
	})

	out := make([]dailyCandidateJob, 0, 56)
	seen := map[string]bool{targetSym: true}

	addItem := func(sym, name, industry string) {
		if sym == "" || seen[sym] {
			return
		}
		seen[sym] = true
		out = append(out, dailyCandidateJob{symbol: sym, name: name, industry: industry})
	}

	if scope == "sector" && len(sectorItems) > 0 {
		capN := min(42, len(sectorItems))
		for _, item := range sectorItems[:capN] {
			addItem(item.symbol, item.name, item.industry)
		}
		return out, max(universeCount, len(sectorItems))
	}

	// Full-market scope: blend same-sector peers + matrix intraday top correlated + diversified broad-market leaders.
	for i := 0; i < len(sectorItems) && i < 20; i++ {
		addItem(sectorItems[i].symbol, sectorItems[i].name, sectorItems[i].industry)
	}

	// If the intraday matrix is warmed up, include top 8 correlated stocks from today too.
	if s.matrix != nil && s.matrix.Status().ReadyForScan {
		coarse := s.matrix.CoarseScan(targetSym, CoarseScanOptions{
			OrthogonalMarket: true,
			PositiveLimit:    8,
			SeesawLimit:      2,
		})
		for _, c := range append(coarse.Positive, coarse.Seesaw...) {
			entry := catalogCopy[c.Symbol]
			addItem(c.Symbol, firstNonEmptyString(c.Name, entry.Name, c.Symbol), entry.Industry)
		}
	}

	// Diversified broad-market active leaders (at most 2 per industry so the pool spans the whole A-share market).
	marketItems := make([]dailyPoolItem, 0, len(snapBySym))
	for sym, row := range snapBySym {
		if seen[sym] || row.Amount < 5e7 {
			continue
		}
		entry := catalogCopy[sym]
		marketItems = append(marketItems, dailyPoolItem{
			symbol:   sym,
			name:     firstNonEmptyString(row.Name, entry.Name, sym),
			industry: entry.Industry,
			amount:   row.Amount,
		})
	}
	sort.Slice(marketItems, func(i, j int) bool {
		return marketItems[i].amount > marketItems[j].amount
	})
	indCount := make(map[string]int, 64)
	for _, item := range marketItems {
		if len(out) >= 48 {
			break
		}
		if item.industry != "" && indCount[item.industry] >= 2 {
			continue
		}
		indCount[item.industry]++
		addItem(item.symbol, item.name, item.industry)
	}
	// If snapshot was sparse (e.g. unit test / non-trading fallback), fall back to catalog entries.
	if len(out) < 12 && len(catalogCopy) > 0 {
		syms := make([]string, 0, len(catalogCopy))
		for sym := range catalogCopy {
			if !seen[sym] {
				syms = append(syms, sym)
			}
		}
		sort.Strings(syms)
		for _, sym := range syms {
			if len(out) >= 30 {
				break
			}
			entry := catalogCopy[sym]
			if strings.Contains(strings.ToUpper(entry.Name), "ST") {
				continue
			}
			addItem(sym, firstNonEmptyString(entry.Name, sym), entry.Industry)
		}
	}
	return out, max(universeCount, len(out))
}

func (s *Service) resolveDailyDisplayName(ctx context.Context, symbol, fallback string) string {
	for _, idx := range majorResonanceIndices {
		if idx.Symbol == symbol {
			return idx.Name
		}
	}
	if row, ok := s.matrix.LatestSnapshot(symbol); ok && strings.TrimSpace(row.Name) != "" {
		return strings.TrimSpace(row.Name)
	}
	if cat, ok := s.lookupCatalog(ctx, symbol); ok && strings.TrimSpace(cat.Name) != "" {
		return strings.TrimSpace(cat.Name)
	}
	return s.resolveDisplayName(ctx, symbol, fallback)
}

func dailyRankScore(c DailyResonanceCandidate, orthogonal bool) float64 {
	base := 0.75*float64(c.PeriodScore) + 0.25*float64(c.RecentScore)
	if orthogonal && c.ExcessPriceCorr != 0 {
		base += clampFloat(c.ExcessPriceCorr, -0.5, 1.0) * 12.0
	}
	return base
}

func dailyUnifiedDisplayScore(c DailyResonanceCandidate) float64 {
	return 0.75*float64(c.PeriodScore) + 0.25*float64(c.RecentScore)
}
