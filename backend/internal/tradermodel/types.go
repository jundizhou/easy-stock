package tradermodel

import "time"

// BenchmarkIndex defines an A-share index supported by the XueZong multi-cycle view.
type BenchmarkIndex struct {
	Symbol string `json:"symbol"`
	Name   string `json:"name"`
	Role   string `json:"role"`
}

// DefaultSymbol is the default benchmark index for the XueZong market analyzer.
const DefaultSymbol = "000001.SH"

// SupportedIndexes lists the core A-share market indices selectable in the workspace.
var SupportedIndexes = []BenchmarkIndex{
	{Symbol: "000001.SH", Name: "上证指数", Role: "全市场主基准"},
	{Symbol: "000985.SH", Name: "中证全指", Role: "全市场宽基"},
	{Symbol: "399006.SZ", Name: "创业板指", Role: "成长弹性基准"},
	{Symbol: "000300.SH", Name: "沪深300", Role: "权重机构基准"},
	{Symbol: "000852.SH", Name: "中证1000", Role: "中小盘情绪基准"},
	{Symbol: "399303.SZ", Name: "国证2000", Role: "题材宽度基准"},
	{Symbol: "000688.SH", Name: "科创50", Role: "硬科技基准"},
}

// LookupBenchmark returns metadata for a supported index symbol, falling back to a generic descriptor.
func LookupBenchmark(symbol string) BenchmarkIndex {
	for _, item := range SupportedIndexes {
		if item.Symbol == symbol {
			return item
		}
	}
	return BenchmarkIndex{Symbol: symbol, Name: symbol, Role: "自定义标的"}
}

// CycleSpec describes one cycle slot in one of the two parallel XueZong cycle groups.
type CycleSpec struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	Group        string `json:"group"` // "group1" or "group2"
	Order        int    `json:"order"` // 0..6 within its group
	SourcePeriod string `json:"source_period"`
	Synthetic    bool   `json:"synthetic"`
	ResampleRule string `json:"resample_rule,omitempty"`
}

// Group1Specs defines the primary cycle chain: 3F - 15F - 60F - 日 - 周 - 月 - 季.
var Group1Specs = []CycleSpec{
	{ID: "3m", Label: "3F", Group: "group1", Order: 0, SourcePeriod: "1", Synthetic: true, ResampleRule: "1m 按交易时段每3分钟聚合"},
	{ID: "15m", Label: "15F", Group: "group1", Order: 1, SourcePeriod: "15"},
	{ID: "60m", Label: "60F", Group: "group1", Order: 2, SourcePeriod: "60"},
	{ID: "day", Label: "日线", Group: "group1", Order: 3, SourcePeriod: "day"},
	{ID: "week", Label: "周线", Group: "group1", Order: 4, SourcePeriod: "week"},
	{ID: "month", Label: "月线", Group: "group1", Order: 5, SourcePeriod: "month"},
	{ID: "quarter", Label: "季线", Group: "group1", Order: 6, SourcePeriod: "month", Synthetic: true, ResampleRule: "月线按自然季度聚合"},
}

// Group2Specs defines the parallel cycle chain: 1F - 5F - 30F - 120F - 双日 - 双周 - 双月.
var Group2Specs = []CycleSpec{
	{ID: "1m", Label: "1F", Group: "group2", Order: 0, SourcePeriod: "1"},
	{ID: "5m", Label: "5F", Group: "group2", Order: 1, SourcePeriod: "5"},
	{ID: "30m", Label: "30F", Group: "group2", Order: 2, SourcePeriod: "30"},
	{ID: "120m", Label: "120F", Group: "group2", Order: 3, SourcePeriod: "60", Synthetic: true, ResampleRule: "60m 按上下午半日聚合"},
	{ID: "2d", Label: "双日", Group: "group2", Order: 4, SourcePeriod: "day", Synthetic: true, ResampleRule: "日线按自然年内连续2交易日聚合"},
	{ID: "2w", Label: "双周", Group: "group2", Order: 5, SourcePeriod: "week", Synthetic: true, ResampleRule: "周线按自然年内连续2周聚合"},
	{ID: "2m", Label: "双月", Group: "group2", Order: 6, SourcePeriod: "month", Synthetic: true, ResampleRule: "月线按自然双月(1-2/3-4/...)聚合"},
}

// AllCycleSpecs returns all 14 cycles in deterministic order (Group 1 then Group 2).
func AllCycleSpecs() []CycleSpec {
	out := make([]CycleSpec, 0, len(Group1Specs)+len(Group2Specs))
	out = append(out, Group1Specs...)
	out = append(out, Group2Specs...)
	return out
}

// ValidCycleID checks whether id is one of the 14 supported XueZong cycle IDs.
func ValidCycleID(id string) bool {
	for _, spec := range Group1Specs {
		if spec.ID == id {
			return true
		}
	}
	for _, spec := range Group2Specs {
		if spec.ID == id {
			return true
		}
	}
	return false
}

// MACDStateSnapshot records MACD(12,26,9) values and the 6-state classification.
type MACDStateSnapshot struct {
	State      int     `json:"state"`       // +3, +2, +1, 0, -1, -2, -3
	Label      string  `json:"label"`       // 极强 / 强 / 中性偏强 / 边界 / 中性偏弱 / 弱 / 极弱
	DIF        float64 `json:"dif"`
	DEA        float64 `json:"dea"`
	Hist       float64 `json:"hist"`
	Streak     int     `json:"streak"`      // consecutive bars in current state
	PrevState  int     `json:"prev_state"`  // previous distinct state
	PrevLabel  string  `json:"prev_label"`
	BarTime    string  `json:"bar_time"`
}

// LineRelation tracks price position, effective break, and pullback behavior around a key MA line.
type LineRelation struct {
	Value                float64 `json:"value"`
	Available            bool    `json:"available"`
	DistancePct          float64 `json:"distance_pct"`
	Position             string  `json:"position"` // "above" | "below" | "touch"
	ConsecutiveAbove     int     `json:"consecutive_above"`
	ConsecutiveBelow     int     `json:"consecutive_below"`
	EffectiveBreakDown   bool    `json:"effective_break_down"`
	EffectiveBreakUp     bool    `json:"effective_break_up"`
	LongCandleBreakDown  bool    `json:"long_candle_break_down,omitempty"`
	LongCandleBreakUp    bool    `json:"long_candle_break_up,omitempty"`
	SpikeOnly            bool    `json:"spike_only,omitempty"`
	BreakNote            string  `json:"break_note,omitempty"`
	PullbackCount        int     `json:"pullback_count"`
	PullbackResetHigher  bool    `json:"pullback_reset_higher,omitempty"`
	DEAConfirmed         bool    `json:"dea_confirmed,omitempty"` // MA55 break confirmed by DIF & DEA side of zero
}

// FirstTouchStatus tracks the fixed first-touch state machine on MA55 under extreme protection.
type FirstTouchStatus struct {
	Direction string  `json:"direction"` // "support" (+3) | "resistance" (-3) | "none"
	Status    string  `json:"status"`    // "none" | "armed" | "triggered" | "held" | "invalidated"
	Label     string  `json:"label"`
	TriggerAt string  `json:"trigger_at,omitempty"`
	Level     float64 `json:"level,omitempty"`
	Note      string  `json:"note,omitempty"`
}

// DivergenceSignal describes a swing-aware MACD divergence and its protection state.
type DivergenceSignal struct {
	Kind             string  `json:"kind"`              // "none" | "top" | "bottom"
	Label            string  `json:"label"`             // 无明显背离 / 顶背离 / 底背离
	ProtectionStatus string  `json:"protection_status"` // "none" | "protected" | "active"
	ProtectionLabel  string  `json:"protection_label"`  // 受保护暂无效 / 保护解除·已生效
	ProtectionReason string  `json:"protection_reason,omitempty"`
	Pivot1Time       string  `json:"pivot1_time,omitempty"`
	Pivot1Price      float64 `json:"pivot1_price,omitempty"`
	Pivot1DIF        float64 `json:"pivot1_dif,omitempty"`
	Pivot2Time       string  `json:"pivot2_time,omitempty"`
	Pivot2Price      float64 `json:"pivot2_price,omitempty"`
	Pivot2DIF        float64 `json:"pivot2_dif,omitempty"`
}

// CycleSnapshot is the complete deterministic structural reading of one timeframe.
type CycleSnapshot struct {
	ID              string            `json:"id"`
	Label           string            `json:"label"`
	Group           string            `json:"group"`
	Order           int               `json:"order"`
	SourcePeriod    string            `json:"source_period"`
	Synthetic       bool              `json:"synthetic"`
	ResampleRule    string            `json:"resample_rule,omitempty"`
	Available       bool              `json:"available"`
	Warning         string            `json:"warning,omitempty"`
	BarCount        int               `json:"bar_count"`
	Close           float64           `json:"close"`
	ChangePct       float64           `json:"change_pct"`
	LastBarTime     string            `json:"last_bar_time"`
	IntradayForming bool              `json:"intraday_forming"`
	PartialBar      bool              `json:"partial_bar,omitempty"`
	Confirmed       MACDStateSnapshot `json:"confirmed"`
	Live            MACDStateSnapshot `json:"live"`
	LiveShiftHint   string            `json:"live_shift_hint,omitempty"`
	MA20            LineRelation      `json:"ma20"`
	MA55            LineRelation      `json:"ma55"`
	MA233           LineRelation      `json:"ma233"`
	BollUpper       float64           `json:"boll_upper"`
	BollLower       float64           `json:"boll_lower"`
	FirstTouch      FirstTouchStatus  `json:"first_touch"`
	N2Protection    string            `json:"n2_protection,omitempty"` // e.g. "受日线(+3极强)保护，本周期MA55为首触支撑锚"
	N1MaintainRef   string            `json:"n1_maintain_ref,omitempty"`
	Divergence      DivergenceSignal  `json:"divergence"`
	TrendSegment    string            `json:"trend_segment"`       // "main_up" | "main_down" | "x_candidate_up" | "x_candidate_down" | "range"
	TrendLabel      string            `json:"trend_label"`         // 主涨段 / 主跌段 / 疑似上涨X段(待确认) / 疑似下跌X段(待确认) / 震荡过渡
	RejectCross     string            `json:"reject_cross"`        // "none" | "reject_death" | "reject_golden"
	RejectCrossNote string            `json:"reject_cross_note,omitempty"`
	ActionHint      string            `json:"action_hint"`
}

// ConfluenceContributor identifies one cycle+MA line inside a confluence band.
type ConfluenceContributor struct {
	CycleID    string  `json:"cycle_id"`
	CycleLabel string  `json:"cycle_label"`
	Group      string  `json:"group"`
	Line       string  `json:"line"` // MA20 / MA55 / MA233
	Value      float64 `json:"value"`
}

// ConfluenceZone represents clustered multi-cycle moving average support or resistance.
type ConfluenceZone struct {
	Kind         string                  `json:"kind"` // "support" | "resistance" | "contested"
	Label        string                  `json:"label"`
	Center       float64                 `json:"center"`
	Low          float64                 `json:"low"`
	High         float64                 `json:"high"`
	DistancePct  float64                 `json:"distance_pct"`
	Strength     int                     `json:"strength"` // number of distinct contributors
	Contributors []ConfluenceContributor `json:"contributors"`
}

// FibLevel marks one Fibonacci retracement reference derived from the active swing.
type FibLevel struct {
	Ratio       string  `json:"ratio"`
	Price       float64 `json:"price"`
	DistancePct float64 `json:"distance_pct"`
}

// SwingFibonacci captures the recent swing high/low retracement reference.
type SwingFibonacci struct {
	CycleID   string     `json:"cycle_id"`
	CycleLabel string    `json:"cycle_label"`
	Direction string     `json:"direction"` // "up_swing" | "down_swing"
	SwingLow  float64    `json:"swing_low"`
	SwingHigh float64    `json:"swing_high"`
	LowTime   string     `json:"low_time"`
	HighTime  string     `json:"high_time"`
	Levels    []FibLevel `json:"levels"`
}

// TransmissionItem summarizes a cascade or skip-level signal between adjacent cycles.
type TransmissionItem struct {
	Group       string `json:"group"`
	Kind        string `json:"kind"` // "cascade_up" | "cascade_down" | "skip_up" | "skip_down" | "protection"
	Title       string `json:"title"`
	Detail      string `json:"detail"`
	Severity    string `json:"severity"` // "positive" | "warning" | "danger" | "neutral"
}

// DisciplinePlan provides zero-token deterministic conditional guidance grounded in the 14 cycles.
type DisciplinePlan struct {
	DominantGroup      string   `json:"dominant_group"`       // "group1" | "group2"
	DominantGroupLabel string   `json:"dominant_group_label"` // "第一组（3F→季）" | "第二组（1F→双月）"
	DominantReason     string   `json:"dominant_reason"`
	RecommendedOpCycle string   `json:"recommended_op_cycle"` // e.g. "15m" or "30m" or "60m"
	RecommendedOpLabel string   `json:"recommended_op_label"`
	Bias               string   `json:"bias"` // "bullish_protected" | "bullish_cautious" | "neutral_range" | "bearish_cautious" | "bearish_protected"
	BiasLabel          string   `json:"bias_label"`
	HardGuardrail      string   `json:"hard_guardrail"`
	PositionPosture    string   `json:"position_posture"`
	IfThenRules        []string `json:"if_then_rules"`
	WatchTriggers      []string `json:"watch_triggers"`
	RiskWarnings       []string `json:"risk_warnings"`
}

// BreadthOverlay carries the A-share liquidity & breadth overlay (老韭菜过滤层).
type BreadthOverlay struct {
	Available          bool    `json:"available"`
	TradeDate          string  `json:"trade_date,omitempty"`
	SessionStatus      string  `json:"session_status,omitempty"`
	Source             string  `json:"source,omitempty"`
	Stale              bool    `json:"stale,omitempty"`
	Warning            string  `json:"warning,omitempty"`
	Temperature        float64 `json:"temperature,omitempty"`
	SampleCount        int     `json:"sample_count,omitempty"`
	UpCount            int     `json:"up_count,omitempty"`
	DownCount          int     `json:"down_count,omitempty"`
	FlatCount          int     `json:"flat_count,omitempty"`
	UpPercent          float64 `json:"up_percent,omitempty"`
	MedianChangePct    float64 `json:"median_change_pct,omitempty"`
	EmotionScore       float64 `json:"emotion_score,omitempty"`
	EmotionPhase       string  `json:"emotion_phase,omitempty"`
	LimitUpCount       int     `json:"limit_up_count,omitempty"`
	LimitDownCount     int     `json:"limit_down_count,omitempty"`
	MaxBoardHeight     int     `json:"max_board_height,omitempty"`
	TotalAmountBillion float64 `json:"total_amount_billion,omitempty"` // SH + SZ index turnover in 亿元 when available
	DivergenceAlert    string  `json:"divergence_alert,omitempty"`
	FilterConclusion   string  `json:"filter_conclusion"`
	DataGapNote        string  `json:"data_gap_note"`
}

// ChartMarker annotates a structural event on the selected cycle chart.
type ChartMarker struct {
	BarIndex int     `json:"bar_index"`
	Time     string  `json:"time"`
	Price    float64 `json:"price"`
	Kind     string  `json:"kind"` // "first_touch_up" | "first_touch_down" | "break4_down" | "break4_up" | "ma55_down" | "ma55_up" | "div_top" | "div_bottom"
	Label    string  `json:"label"`
	Tone     string  `json:"tone"` // "up" | "down" | "warn"
}

// ChartBar is one OHLCV + indicator bar returned for the active chart cycle.
type ChartBar struct {
	Time       string   `json:"time"`
	Open       float64  `json:"open"`
	High       float64  `json:"high"`
	Low        float64  `json:"low"`
	Close      float64  `json:"close"`
	Volume     float64  `json:"volume"`
	Amount     float64  `json:"amount"`
	MA20       *float64 `json:"ma20,omitempty"`
	MA55       *float64 `json:"ma55,omitempty"`
	MA233      *float64 `json:"ma233,omitempty"`
	BollUpper  *float64 `json:"boll_upper,omitempty"`
	BollLower  *float64 `json:"boll_lower,omitempty"`
	DIF        float64  `json:"dif"`
	DEA        float64  `json:"dea"`
	Hist       float64  `json:"hist"`
	MACDState  int      `json:"macd_state"`
	Forming    bool     `json:"forming,omitempty"`
}

// ChartSeries holds the visual data for the selected timeframe.
type ChartSeries struct {
	CycleID         string        `json:"cycle_id"`
	CycleLabel      string        `json:"cycle_label"`
	Group           string        `json:"group"`
	IntradayForming bool          `json:"intraday_forming"`
	Bars            []ChartBar    `json:"bars"`
	Markers         []ChartMarker `json:"markers"`
}

// PlaybookScenario defines one of the 3 structured conditional paths in the AI 9-step playbook.
type PlaybookScenario struct {
	Name         string   `json:"name"`         // 强情景 / 中性情景 / 弱情景
	Trigger      string   `json:"trigger"`      // 如果...
	Expectation  string   `json:"expectation"`  // 则...
	Confirmation string   `json:"confirmation"` // 确认信号
	Invalidation string   `json:"invalidation"` // 失效锚点
	Posture      string   `json:"posture"`      // 仓位/应对姿态
	KeyLevels    []string `json:"key_levels,omitempty"`
}

// XueZongAIPlaybook is the optional on-demand AI 9-step structural synthesis.
type XueZongAIPlaybook struct {
	Symbol           string             `json:"symbol"`
	Name             string             `json:"name"`
	GeneratedAt      string             `json:"generated_at"`
	Model            string             `json:"model,omitempty"`
	Headline         string             `json:"headline"`
	CyclePositioning string             `json:"cycle_positioning"`
	CoreConflict     string             `json:"core_conflict"`
	BreadthSynthesis string             `json:"breadth_synthesis"`
	Scenarios        []PlaybookScenario `json:"scenarios"`
	ExecutionRules   []string           `json:"execution_rules"`
	DataGaps         []string           `json:"data_gaps"`
	Disclaimer       string             `json:"disclaimer"`
}

// XueZongMarketAnalysis is the full response returned by GET /api/v1/trader-models/xuezong.
type XueZongMarketAnalysis struct {
	Symbol         string              `json:"symbol"`
	Name           string              `json:"name"`
	Role           string              `json:"role"`
	Supported      []BenchmarkIndex    `json:"supported_indexes"`
	GeneratedAt    time.Time           `json:"generated_at"`
	SessionPhase   string              `json:"session_phase"` // "盘前" | "盘中" | "盘后" | "休市"
	LatestPrice    float64             `json:"latest_price"`
	DailyChangePct float64             `json:"daily_change_pct"`
	Group1         []CycleSnapshot     `json:"group1"`
	Group2         []CycleSnapshot     `json:"group2"`
	Confluences    []ConfluenceZone    `json:"confluences"`
	Fibonacci      *SwingFibonacci     `json:"fibonacci,omitempty"`
	Transmissions  []TransmissionItem  `json:"transmissions"`
	Discipline     DisciplinePlan      `json:"discipline"`
	Breadth        BreadthOverlay      `json:"breadth"`
	Chart          ChartSeries         `json:"chart"`
	AIPlaybook     *XueZongAIPlaybook  `json:"ai_playbook,omitempty"`
	Warnings       []string            `json:"warnings,omitempty"`
	Disclaimer     string              `json:"disclaimer"`
}
