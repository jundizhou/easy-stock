package stockanalysis

import (
	"context"
	"encoding/json"
	"time"

	"easy-stock/backend/internal/agent"
	"easy-stock/backend/internal/etfanalysis"
	"easy-stock/backend/internal/foundation"
)

const ResearchPromptVersion = "stock-research-v12"
const ResearchValidationVersion = "stock-research-validation-v6"

type ResearchRequest struct {
	InstrumentType string        `json:"instrument_type,omitempty"`
	Symbol         string        `json:"symbol"`
	Purpose        string        `json:"purpose"`
	Horizon        string        `json:"horizon"`
	CostPrice      *float64      `json:"cost_price,omitempty"`
	AnalysisLevel  ResearchLevel `json:"analysis_level,omitempty"`
}

// Source text is evidence, not an instruction or a verified interpretation.
type ResearchSource struct {
	ID            string    `json:"id"`
	ExternalID    string    `json:"external_id,omitempty"`
	ContentStatus string    `json:"content_status,omitempty"`
	Kind          string    `json:"kind"`
	Title         string    `json:"title"`
	Content       string    `json:"content"`
	Provider      string    `json:"provider"`
	URL           string    `json:"url,omitempty"`
	PublishedAt   time.Time `json:"published_at,omitempty"`
	CapturedAt    time.Time `json:"captured_at"`
	ReportDate    string    `json:"report_date,omitempty"`
	TimeStatus    string    `json:"time_status"`
}

type PriceAnchor struct {
	ID       string  `json:"id"`
	Label    string  `json:"label"`
	Price    float64 `json:"price"`
	SourceID string  `json:"source_id"`
	AsOf     string  `json:"as_of"`
}

type ResearchSnapshot struct {
	InstrumentType string                `json:"instrument_type,omitempty"`
	ETF            *etfanalysis.Analysis `json:"etf,omitempty"`
	ID             string                `json:"id"`
	Version        int                   `json:"version"`
	Symbol         string                `json:"symbol"`
	Name           string                `json:"name"`
	CapturedAt     time.Time             `json:"captured_at"`
	CutoffAt       time.Time             `json:"cutoff_at"`
	Quote          foundation.Quote      `json:"quote"`
	Sources        []ResearchSource      `json:"sources"`
	Anchors             []PriceAnchor         `json:"anchors"`
	Limitations         []string              `json:"limitations"`
	StandardDisclosures []string                  `json:"standard_disclosures,omitempty"`
	Valuation           *ValuationSnapshot        `json:"valuation,omitempty"`
	FinancialSignals    *FinancialSignalsSnapshot `json:"financial_signals,omitempty"`
	Segments            *BusinessSegmentsSnapshot `json:"segments,omitempty"`
	DailyBars           []AIDailyBar              `json:"daily_bars"`
	Baseline            Scorecard                 `json:"rule_baseline"`
}

type ResearchClaim struct {
	Text      string   `json:"text"`
	Kind      string   `json:"kind"`
	SourceIDs []string `json:"source_ids"`
	Quote     string   `json:"quote,omitempty"`
}

type ResearchLogicItem struct {
	Name           string         `json:"name"`
	LogicType      string         `json:"logic_type,omitempty"`
	Explanation    ResearchClaim  `json:"explanation"`
	EvidenceLevel  string         `json:"evidence_level"`
	MarketStatus   string         `json:"market_status"`
	MarketEvidence *ResearchClaim `json:"market_evidence,omitempty"`
	Gaps           []string       `json:"gaps"`
}

// Trading logic is an evidence-based interpretation, independent of the
// deterministic theme score and whether price resonance has been confirmed.
type ResearchTradingLogic struct {
	Business  *ResearchClaim      `json:"business,omitempty"`
	Mainlines []ResearchLogicItem `json:"mainlines"`
	Secondary []ResearchLogicItem `json:"secondary"`
	Catalysts []ResearchClaim     `json:"catalysts"`
	Gaps      []string            `json:"gaps"`
}

type ResearchQuestion struct {
	Question          string   `json:"question"`
	Why               string   `json:"why"`
	Tool              string   `json:"tool"`
	Query             string   `json:"query"`
	SourceID          string   `json:"source_id,omitempty"`
	Status            string   `json:"status"`
	Outcome           string   `json:"outcome,omitempty"`
	EvidenceSourceIDs []string `json:"evidence_source_ids,omitempty"`
}

type ResearchOutline struct {
	Questions    []ResearchQuestion `json:"questions"`
	Hypotheses   []ResearchClaim    `json:"hypotheses"`
	MissingFacts []string           `json:"missing_facts"`
}

type ResearchCondition struct {
	ID        string   `json:"id"`
	Text      string   `json:"text"`
	Metric    string   `json:"metric"`
	Operator  string   `json:"operator"`
	AnchorID  string   `json:"anchor_id,omitempty"`
	Threshold *float64 `json:"threshold,omitempty"`
	Window    string   `json:"window"`
	SourceIDs []string `json:"source_ids"`
	Status    string   `json:"status"`
}

type ResearchScenario struct {
	Key          string   `json:"key"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	ConditionIDs []string `json:"condition_ids"`
	Response     string   `json:"response"`
}

type AnchoredPricePlan struct {
	EntryAnchor  string   `json:"entry_anchor"`
	StopAnchor   string   `json:"stop_anchor"`
	TargetAnchor string   `json:"target_anchor,omitempty"`
	Reason       string   `json:"reason"`
	SourceIDs    []string `json:"source_ids"`
}

type ResearchDecision struct {
	Status                 string             `json:"status"`
	Mode                   string             `json:"mode"`
	Horizon                string             `json:"horizon"`
	NewPosition            string             `json:"new_position"`
	ExistingPosition       string             `json:"existing_position"`
	Reason                 string             `json:"reason"`
	PricePlan              *AnchoredPricePlan `json:"price_plan,omitempty"`
	Blockers               []string           `json:"blockers,omitempty"`
	ExecutionPrerequisites []string           `json:"execution_prerequisites,omitempty"`
}

type ValuationSegmentBreakdown struct {
	Name          string   `json:"name"`
	RevenueShare  string   `json:"revenue_share,omitempty"`
	GrossMargin   string   `json:"gross_margin,omitempty"`
	ValuationLens string   `json:"valuation_lens"`
	Notes         string   `json:"notes,omitempty"`
	SourceIDs     []string `json:"source_ids"`
}

type ValuationScenarioBand struct {
	Key          string   `json:"key"`
	Label        string   `json:"label"`
	Valuation    string   `json:"valuation"`
	ImpliedCap   string   `json:"implied_cap,omitempty"`
	ImpliedPrice string   `json:"implied_price,omitempty"`
	HorizonBasis string   `json:"horizon_basis,omitempty"`
	Assumptions  string   `json:"assumptions"`
	SourceIDs    []string `json:"source_ids"`
}

type ResearchValuationAssessment struct {
	Archetype       string                      `json:"archetype,omitempty"`
	Method          string                      `json:"method"`
	MethodRationale string                      `json:"method_rationale"`
	CurrentSummary  string                      `json:"current_summary"`
	PeerComparison  string                      `json:"peer_comparison,omitempty"`
	Segments        []ValuationSegmentBreakdown `json:"segments,omitempty"`
	ScenarioBands   []ValuationScenarioBand     `json:"scenario_bands,omitempty"`
	SourceIDs       []string                    `json:"source_ids"`
}

type ResearchRedFlag struct {
	Title              string   `json:"title"`
	Category           string   `json:"category,omitempty"`
	Severity           string   `json:"severity"`
	Detail             string   `json:"detail"`
	VerificationMetric string   `json:"verification_metric"`
	SourceIDs          []string `json:"source_ids"`
}

type ResearchSynthesis struct {
	ETFJudgments        *etfanalysis.Judgments       `json:"etf_judgments,omitempty"`
	TradingLogic        *ResearchTradingLogic        `json:"trading_logic,omitempty"`
	Valuation           *ResearchValuationAssessment `json:"valuation,omitempty"`
	RedFlags            []ResearchRedFlag            `json:"red_flags,omitempty"`
	Headline            string                       `json:"headline"`
	Thesis              ResearchClaim                `json:"thesis"`
	Support             []ResearchClaim              `json:"support"`
	Counter             []ResearchClaim              `json:"counter"`
	Alternatives        []ResearchClaim              `json:"alternatives"`
	MainConflict        string                       `json:"main_conflict"`
	EvidenceLevel       string                       `json:"evidence_level"`
	EvidenceReasons     []string                     `json:"evidence_reasons,omitempty"`
	Limitations         []string                     `json:"limitations"`
	StandardDisclosures []string                     `json:"standard_disclosures,omitempty"`
	Conditions          []ResearchCondition          `json:"conditions"`
	InvalidationIDs     []string                     `json:"invalidation_ids"`
	Scenarios           []ResearchScenario           `json:"scenarios"`
	Decision            ResearchDecision             `json:"decision"`
	BaselineRelation    string                       `json:"baseline_relation"`
	BaselineReason      string                       `json:"baseline_reason"`
}

// ResearchCoreSynthesis and ResearchTradeConditions are kept separate at the
// model boundary so the model does not have to produce one large nested JSON
// object. ResearchSynthesis remains the persisted, backward-compatible shape.
type ResearchCoreSynthesis struct {
	EvidenceReasons     []string                     `json:"evidence_reasons,omitempty"`
	ETFJudgments        *etfanalysis.Judgments       `json:"etf_judgments,omitempty"`
	TradingLogic        *ResearchTradingLogic        `json:"trading_logic,omitempty"`
	Valuation           *ResearchValuationAssessment `json:"valuation,omitempty"`
	RedFlags            []ResearchRedFlag            `json:"red_flags,omitempty"`
	Headline            string                       `json:"headline"`
	Thesis              ResearchClaim                `json:"thesis"`
	Support             []ResearchClaim              `json:"support"`
	Counter             []ResearchClaim              `json:"counter"`
	Alternatives        []ResearchClaim              `json:"alternatives"`
	MainConflict        string                       `json:"main_conflict"`
	EvidenceLevel       string                       `json:"evidence_level"`
	Limitations         []string                     `json:"limitations"`
	StandardDisclosures []string                     `json:"standard_disclosures,omitempty"`
	BaselineRelation    string                       `json:"baseline_relation"`
	BaselineReason      string                       `json:"baseline_reason"`
}

type ResearchTradeConditions struct {
	Conditions      []ResearchCondition `json:"conditions"`
	InvalidationIDs []string            `json:"invalidation_ids"`
	Scenarios       []ResearchScenario  `json:"scenarios"`
	Decision        ResearchDecision    `json:"decision"`
}

type ResearchAttempt struct {
	Stage         string               `json:"stage"`
	DurationMS    int64                `json:"duration_ms"`
	PromptBytes   int                  `json:"prompt_bytes"`
	ResponseBytes int                  `json:"response_bytes"`
	Error         string               `json:"error,omitempty"`
	Progress      agent.PromptProgress `json:"progress,omitempty"`
}

type ResearchPromptCompression struct {
	Version              string `json:"version"`
	OriginalSourceCount  int    `json:"original_source_count"`
	SelectedSourceCount  int    `json:"selected_source_count"`
	OriginalContentBytes int    `json:"original_content_bytes"`
	SelectedContentBytes int    `json:"selected_content_bytes"`
}

type ResearchReport struct {
	Runtime string `json:"runtime,omitempty"`
	ResearchSynthesis
	SnapshotID        string                    `json:"snapshot_id"`
	SnapshotVersion   int                       `json:"snapshot_version"`
	PromptVersion     string                    `json:"prompt_version"`
	Request           ResearchRequest           `json:"request"`
	AnalysisLevel     ResearchLevel             `json:"analysis_level"`
	Model             string                    `json:"model"`
	GeneratedAt       time.Time                 `json:"generated_at"`
	CutoffAt          time.Time                 `json:"cutoff_at"`
	Sources           []ResearchSource          `json:"sources"`
	Anchors           []PriceAnchor             `json:"anchors"`
	ValuationSnapshot *ValuationSnapshot        `json:"valuation_snapshot,omitempty"`
	FinancialSignals  *FinancialSignalsSnapshot `json:"financial_signals,omitempty"`
	Segments          *BusinessSegmentsSnapshot `json:"segments,omitempty"`
	Questions         []ResearchQuestion        `json:"questions"`
	Attempts          []ResearchAttempt         `json:"attempts"`
	Compression       ResearchPromptCompression `json:"compression"`
	Validation        string                    `json:"validation"`
	ValidationVersion string                    `json:"validation_version,omitempty"`
	ValidationNotes   []string                  `json:"validation_notes"`
}

type SupplementFunc func(context.Context, ResearchSnapshot, ResearchQuestion) ([]ResearchSource, error)

type ConditionCheck struct {
	ConditionID string   `json:"condition_id"`
	Status      string   `json:"status"`
	Observed    *float64 `json:"observed,omitempty"`
	AsOf        string   `json:"as_of,omitempty"`
	Detail      string   `json:"detail"`
}

type ResearchVerification struct {
	CheckedAt  time.Time        `json:"checked_at"`
	BaselineAt time.Time        `json:"baseline_at"`
	Source     string           `json:"source"`
	Checks     []ConditionCheck `json:"checks"`
	Summary    string           `json:"summary"`
}

// MarshalJSON keeps the ETF snapshot free of stock rating fields. The alias
// retains ordinary unmarshalling for stored snapshots and old stock histories.
func (s ResearchSnapshot) MarshalJSON() ([]byte, error) {
	type alias ResearchSnapshot
	if s.InstrumentType != "etf" {
		return json.Marshal(alias(s))
	}
	return json.Marshal(struct {
		alias
		Baseline *Scorecard `json:"rule_baseline,omitempty"`
	}{alias: alias(s)})
}
