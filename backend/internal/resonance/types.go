package resonance

import "easy-stock/backend/internal/foundation"

const (
	// MaxSlots covers 09:30..11:30 (0..120) and 13:00..15:00 (121..241).
	MaxSlots   = 242
	amEndSlot  = 120 // 11:30
	pmStart    = 121 // 13:00
	pmEndSlot  = 241 // 15:00
	halfLifeM  = 45.0
	recentWinM = 30
)

// SecuritySummary holds headline intraday metadata for either target or benchmark.
type SecuritySummary struct {
	Symbol         string  `json:"symbol"`
	Name           string  `json:"name"`
	InstrumentType string  `json:"instrument_type"` // "stock" | "etf" | "index"
	PreClose       float64 `json:"pre_close"`
	LatestPrice    float64 `json:"latest_price"`
	ChangePercent  float64 `json:"change_percent"`
	Amount         float64 `json:"amount"`
	CumVolumeRatio float64 `json:"cum_volume_ratio"`
	Industry       string  `json:"industry,omitempty"`
}

// DimensionScores breaks down the 0..100 composite followership score into 4 axes.
type DimensionScores struct {
	PriceSync           int `json:"price_sync"`
	ElasticityAsymmetry int `json:"elasticity_asymmetry"`
	LeadLagScore        int `json:"lead_lag_score"`
	VolumeRatioSync     int `json:"volume_ratio_sync"`
}

// OpeningAlignment compares overnight auction gaps separately from intraday trading.
type OpeningAlignment struct {
	TargetGapPercent    float64 `json:"target_gap_percent"`
	BenchmarkGapPercent float64 `json:"benchmark_gap_percent"`
	Aligned             bool    `json:"aligned"`
	Note                string  `json:"note"`
}

// LagPoint is one lag offset in the intraday cross-correlation profile.
type LagPoint struct {
	LagMinutes int     `json:"lag_minutes"` // positive = target lags benchmark
	Corr       float64 `json:"corr"`
}

// LeadLagDetail captures who moves first and by how many minutes.
type LeadLagDetail struct {
	LagMinutes int        `json:"lag_minutes"`
	ZeroCorr   float64    `json:"zero_corr"`
	BestCorr   float64    `json:"best_corr"`
	Role       string     `json:"role"`
	RoleKey    string     `json:"role_key"` // "sync" | "lag" | "lead" | "weak" | "seesaw"
	Curve      []LagPoint `json:"curve"`
}

// AsymmetryDetail characterizes upside vs downside capture and elasticity.
type AsymmetryDetail struct {
	Beta            float64 `json:"beta"`
	R2              float64 `json:"r2"`
	UpsideCapture   float64 `json:"upside_capture"`
	DownsideCapture float64 `json:"downside_capture"`
	Label           string  `json:"label"`
}

// VolumeRatioDetail summarizes cumulative and 5-minute impulse volume-ratio synchronization.
type VolumeRatioDetail struct {
	TargetCumVR           float64 `json:"target_cum_vr"`
	BenchmarkCumVR        float64 `json:"benchmark_cum_vr"`
	Recent5mVRTarget      float64 `json:"recent_5m_vr_target"`
	Recent5mVRBenchmark   float64 `json:"recent_5m_vr_benchmark"`
	DirectedSync          float64 `json:"directed_sync"`       // -1..1
	SurgeResponseRate     float64 `json:"surge_response_rate"` // 0..1
	DivergenceCount       int     `json:"divergence_count"`
	HistoryBaselineDays   int     `json:"history_baseline_days"`
	Status                string  `json:"status"`
}

// ImpulseEvent records one significant intraday surge/drop on the benchmark and
// whether the target followed within [t, t+3m] with volume confirmation.
type ImpulseEvent struct {
	Time            string  `json:"time"`
	Direction       string  `json:"direction"` // "up" | "down"
	BenchmarkChange float64 `json:"benchmark_change"`
	TargetChange    float64 `json:"target_change"`
	TargetVR5m      float64 `json:"target_vr_5m"`
	LagMinutes      int     `json:"lag_minutes"`
	Followed        bool    `json:"followed"`
	VolumeConfirmed bool    `json:"volume_confirmed"`
}

// ImpulseSummary aggregates intraday impulse-response statistics.
type ImpulseSummary struct {
	BenchmarkCount       int            `json:"benchmark_count"`
	FollowedCount        int            `json:"followed_count"`
	VolumeConfirmedCount int            `json:"volume_confirmed_count"`
	AvgLagMinutes        float64        `json:"avg_lag_minutes"`
	Summary              string         `json:"summary"`
	Events               []ImpulseEvent `json:"events"`
}

// LimitStatus records whether either security spent part of the session sealed at limit.
type LimitStatus struct {
	TargetSealed      bool   `json:"target_sealed"`
	TargetSealedAt    string `json:"target_sealed_at,omitempty"`
	BenchmarkSealed   bool   `json:"benchmark_sealed"`
	BenchmarkSealedAt string `json:"benchmark_sealed_at,omitempty"`
	Note              string `json:"note,omitempty"`
}

// MarketControl summarizes partial-correlation control against a broad market benchmark (CSI 300).
type MarketControl struct {
	IndexSymbol       string  `json:"index_symbol"`
	IndexName         string  `json:"index_name"`
	RawPriceCorr      float64 `json:"raw_price_corr"`
	ExcessPriceCorr   float64 `json:"excess_price_corr"`
	MarketDriven      bool    `json:"market_driven"`
	Note              string  `json:"note"`
}

// ChartPoint is one aligned intraday minute for dual-pane price + volume-ratio visualization.
type ChartPoint struct {
	Time                string  `json:"time"`
	TargetChange        float64 `json:"target_change"`
	BenchmarkChange     float64 `json:"benchmark_change"`
	TargetVWAPChange    float64 `json:"target_vwap_change"`
	BenchmarkVWAPChange float64 `json:"benchmark_vwap_change"`
	TargetVR5m          float64 `json:"target_vr_5m"`
	BenchmarkVR5m       float64 `json:"benchmark_vr_5m"`
	TargetAmount        float64 `json:"target_amount"`
	BenchmarkAmount     float64 `json:"benchmark_amount"`
	ImpulseDir          string  `json:"impulse_dir,omitempty"` // "up" | "down"
	ImpulseFollowed     bool    `json:"impulse_followed,omitempty"`
}

// CompareResult is the complete 1v1 intraday followership evaluation payload.
type CompareResult struct {
	Target           SecuritySummary       `json:"target"`
	Benchmark        SecuritySummary       `json:"benchmark"`
	TradeDate        string                `json:"trade_date"`
	AsOf             string                `json:"as_of"`
	EffectiveMinutes int                   `json:"effective_minutes"`
	Confidence       string                `json:"confidence"` // "high" | "medium" | "low"
	ConfidenceNote   string                `json:"confidence_note,omitempty"`
	SessionScore     int                   `json:"session_score"`
	Recent30mScore   int                   `json:"recent_30m_score"`
	RegimeDelta      int                   `json:"regime_delta"`
	RegimeChange     string                `json:"regime_change"`
	SignedCorr       float64               `json:"signed_corr"`
	Dimensions       DimensionScores       `json:"dimensions"`
	Opening          OpeningAlignment      `json:"opening"`
	LeadLag          LeadLagDetail         `json:"lead_lag"`
	Asymmetry        AsymmetryDetail       `json:"asymmetry"`
	Volume           VolumeRatioDetail     `json:"volume"`
	Impulses         ImpulseSummary        `json:"impulses"`
	LimitStatus      LimitStatus           `json:"limit_status"`
	MarketControl    *MarketControl        `json:"market_control,omitempty"`
	Tags             []string              `json:"tags"`
	Summary          string                `json:"summary"`
	Chart            []ChartPoint          `json:"chart"`
	Meta             foundation.SourceMeta `json:"meta"`
}

// ResonanceCandidate represents one ranked stock or index returned by auto-resonance discovery.
type ResonanceCandidate struct {
	Symbol           string          `json:"symbol"`
	Name             string          `json:"name"`
	InstrumentType   string          `json:"instrument_type,omitempty"` // "stock" | "index" | "etf"
	Industry         string          `json:"industry,omitempty"`
	SharedThemes     []string        `json:"shared_themes,omitempty"`
	LatestPrice      float64         `json:"latest_price"`
	ChangePercent    float64         `json:"change_percent"`
	Amount           float64         `json:"amount"`
	CumVolumeRatio   float64         `json:"cum_volume_ratio"`
	Recent5mVR       float64         `json:"recent_5m_vr"`
	SessionScore     int             `json:"session_score"`
	Recent30mScore   int             `json:"recent_30m_score"`
	RegimeDelta      int             `json:"regime_delta"`
	SignedCorr       float64         `json:"signed_corr"`
	ExcessPriceCorr  float64         `json:"excess_price_corr,omitempty"`
	CoarseScore      float64         `json:"coarse_score"`
	Refined          bool            `json:"refined"`
	Role             string          `json:"role"`
	RoleKey          string          `json:"role_key"`
	LagMinutes       int             `json:"lag_minutes"`
	AsymmetryLabel   string          `json:"asymmetry_label"`
	VolumeStatus     string          `json:"volume_status"`
	ImpulseSummary   string          `json:"impulse_summary,omitempty"`
	Dimensions       DimensionScores `json:"dimensions"`
	Tags             []string        `json:"tags"`
}

// ScanResult is the response payload for automated intraday resonance discovery.
type ScanResult struct {
	Target           SecuritySummary       `json:"target"`
	TradeDate        string                `json:"trade_date"`
	AsOf             string                `json:"as_of"`
	Scope            string                `json:"scope"`     // "market" | "sector"
	ScanMode         string                `json:"scan_mode"` // "intraday_matrix" | "cold_start_recall"
	MarketOrthogonal bool                  `json:"market_orthogonal"`
	FastOnly         bool                  `json:"fast_only"`
	UniverseCount    int                   `json:"universe_count"`
	CandidateCount   int                   `json:"candidate_count"`
	RefinedCount     int                   `json:"refined_count"`
	MatrixMinutes    int                   `json:"matrix_minutes"`
	ComputeMS        int64                 `json:"compute_ms"`
	TotalMS          int64                 `json:"total_ms"`
	Note             string                `json:"note,omitempty"`
	Items            []ResonanceCandidate  `json:"items"`
	SeesawItems      []ResonanceCandidate  `json:"seesaw_items"`
	Meta             foundation.SourceMeta `json:"meta"`
}

// MatrixStatus describes live in-memory full-market sampling readiness.
type MatrixStatus struct {
	TradeDate     string `json:"trade_date"`
	StockCount    int    `json:"stock_count"`
	MinuteCount   int    `json:"minute_count"`
	LastClock     string `json:"last_clock"`
	ReadyForScan  bool   `json:"ready_for_scan"`
	LastUpdatedAt string `json:"last_updated_at,omitempty"`
}
