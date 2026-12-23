package portfoliooptimization

import (
	"easy-stock/backend/internal/etfanalysis"
	pi "easy-stock/backend/internal/portfolioinspection"
	"easy-stock/backend/internal/stockanalysis"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

const ModelPromptVersion = "portfolio-optimization-prompts-v38"
const MaxModelPromptBytes = 80 * 1024

// Stage sizes below are compression targets, not model context limits. Rich
// evidence must not fail solely because a portfolio has ten rather than eleven
// stocks. After exhausting compact representations, allow a bounded dossier
// with 16 KiB still reserved for a repair's schema and failed response.
const MaxEvidenceModelPromptBytes = 64 * 1024

// Proposal responses contain all stock judgments. Reviews contain two concise
// scores, so each stage reserves room appropriate to its expected response.
const MaxInitialModelPromptBytes = 22 * 1024

// More than ten researched stocks have a larger initial compression target.
const MaxLargeInitialModelPromptBytes = 28 * 1024
const MaxReviewModelPromptBytes = 24 * 1024

// A revision includes prior deficiencies; reserve the same 8 KiB response
// space as a review before using the bounded evidence fallback.
const MaxRevisionModelPromptBytes = 24 * 1024

// Deliberately separate the model DTO from persisted research. Adding a field
// to a full report must never silently enlarge optimization model input.
type dossierClaim struct {
	Text    string   `json:"text"`
	Sources []string `json:"source_ids,omitempty"`
}

// Claims use one shared column definition instead of repeating JSON keys.
func (c dossierClaim) MarshalJSON() ([]byte, error) { return json.Marshal([2]any{c.Text, c.Sources}) }

type dossierDriver struct {
	Name          string       `json:"name"`
	EvidenceLevel string       `json:"evidence_level"`
	MarketStatus  string       `json:"market_status"`
	Evidence      dossierClaim `json:"evidence"`
}

func (d dossierDriver) MarshalJSON() ([]byte, error) {
	return json.Marshal([3]any{d.Name, d.MarketStatus, d.Evidence})
}

var stockDossierColumns = []string{"symbol", "name", "report_id", "cutoff_at", "purpose", "horizon", "decision_reason", "prior_position_opinion", "prior_blockers", "thesis", "support", "counter", "business", "drivers", "catalysts", "limitations", "earnings_disclosure", "anchors", "sources", "instrument_type", "etf"}

var newsDossierColumns = []string{"provider", "url", "published_at", "content_status", "traceable", "excerpt"}
var etfJudgmentColumns = []string{"status", "text", "source_ids"}

// Share provenance keys across all cited articles. The excerpt follows the
// same detail budget as the claims; provenance and citation IDs never shrink.
type dossierNews struct {
	*stockanalysis.NewsEvidenceContext
}

func (n dossierNews) MarshalJSON() ([]byte, error) {
	return json.Marshal([6]any{n.Provider, n.URL, n.PublishedAt, n.ContentStatus, n.Traceable, n.Excerpt})
}

func shortText(value string, limit int) string {
	r := []rune(value)
	if len(r) > limit {
		return string(r[:limit]) + "…"
	}
	return value
}
func stockDossier(r pi.HoldingResult, detail int) map[string]any {
	rr := r.Analysis.ResearchReport
	used := map[string]bool{}
	known := map[string]bool{}
	for _, src := range rr.Sources {
		known[src.ID] = true
	}
	refs := func(ids []string) []string {
		out := []string{}
		for _, id := range ids {
			if known[id] {
				used[id] = true
				out = append(out, id)
				if len(out) == 2 {
					break
				}
			}
		}
		return out
	}
	thesis := dossierClaim{shortText(rr.Thesis.Text, max(detail, 60)), refs(rr.Thesis.SourceIDs)}
	d := map[string]any{"symbol": r.Holding.Symbol, "name": r.Holding.Name, "report_id": r.AnalysisID, "cutoff_at": r.ResearchCutoffAt, "purpose": rr.Request.Purpose, "horizon": rr.Request.Horizon, "evidence_level": rr.EvidenceLevel, "decision": rr.Decision.Status, "thesis": thesis, "decision_reason": shortText(rr.Decision.Reason, detail)}
	counter := []dossierClaim{}
	for i, c := range rr.Counter {
		if i == 2 {
			break
		}
		counter = append(counter, dossierClaim{shortText(c.Text, max(detail, 30)), refs(c.SourceIDs)})
	}
	d["instrument_type"] = r.Analysis.InstrumentType
	if r.Analysis.InstrumentType == "etf" && r.Analysis.ETF != nil {
		fund := r.Analysis.ETF.PortfolioFacts()
		if rr.ETFJudgments != nil {
			judgments := map[string]any{}
			for _, item := range []struct {
				key   string
				value *etfanalysis.Judgment
			}{{"technical", rr.ETFJudgments.Technical}, {"news", rr.ETFJudgments.News}, {"underlying", &rr.ETFJudgments.Underlying}, {"product", &rr.ETFJudgments.Product}, {"entry", &rr.ETFJudgments.Entry}} {
				if item.value != nil {
					judgments[item.key] = map[string]any{"status": item.value.Status, "text": shortText(item.value.Text, max(detail, 100)), "source_ids": refs(item.value.SourceIDs)}
				}
			}
			fund["judgments"] = judgments
		}
		d["etf"] = fund
	}
	d["counter"] = counter
	support := []dossierClaim{}
	for _, c := range rr.Support[:min(2, len(rr.Support))] {
		support = append(support, dossierClaim{shortText(c.Text, max(detail, 40)), refs(c.SourceIDs)})
	}
	d["support"] = support
	opinion := rr.Decision.NewPosition
	if r.Holding.Weight > 0 {
		opinion = rr.Decision.ExistingPosition
	}
	d["prior_position_opinion"] = shortText(opinion, max(detail, 40))
	d["prior_blockers"] = rr.Decision.Blockers
	for _, src := range rr.Sources {
		if src.ID == "f-financial" {
			used[src.ID] = true
		}
	}

	limits := []string{}
	for _, v := range rr.Limitations {
		if stockanalysis.IsStandardResearchDisclosure(v) {
			continue
		}
		limits = append(limits, shortText(v, detail))
		if len(limits) == 2 {
			break
		}
	}
	d["limitations"] = limits
	// A legacy summary may say the notice was unavailable although the frozen
	// report contains its body. Let allocation/review inspect that evidence too.
	if earnings, ok := stockanalysis.LatestResearchEarningsDisclosure(rr.Sources, rr.CutoffAt); ok {
		used[earnings.ID] = true
		d["earnings_disclosure"] = dossierClaim{stockanalysis.ResearchEarningsExcerpt(earnings, max(180, min(600, detail*4))), []string{earnings.ID}}
	}
	if logic := rr.TradingLogic; logic != nil {
		if logic.Business != nil {
			d["business"] = dossierClaim{shortText(logic.Business.Text, max(detail, 30)), refs(logic.Business.SourceIDs)}
		}
		drivers := []dossierDriver{}
		for i, v := range logic.Mainlines {
			if i == 3 {
				break
			}
			drivers = append(drivers, dossierDriver{shortText(v.Name, 40), v.EvidenceLevel, v.MarketStatus, dossierClaim{shortText(v.Explanation.Text, max(detail, 30)), refs(v.Explanation.SourceIDs)}})
		}
		d["drivers"] = drivers
		catalysts := []dossierClaim{}
		for _, c := range logic.Catalysts[:min(2, len(logic.Catalysts))] {
			catalysts = append(catalysts, dossierClaim{shortText(c.Text, max(detail, 40)), refs(c.SourceIDs)})
		}
		d["catalysts"] = catalysts
	}
	// Original conditions remain in the report. New portfolio-level conditions
	// use frozen facts and anchors, so legacy ID/threshold narratives are not duplicated.
	anchors := [][4]any{}
	for _, a := range rr.Anchors {
		if finitePositive(a.Price) && known[a.SourceID] {
			used[a.SourceID] = true
			anchors = append(anchors, [4]any{a.ID, a.Price, a.SourceID, a.AsOf})
		}
	}
	d["anchors"] = anchors
	sources := [][3]string{}
	for _, src := range rr.Sources {
		if used[src.ID] {
			sources = append(sources, [3]string{src.ID, src.Kind, src.TimeStatus})
		}
	}
	d["sources"] = sources
	return d
}

// Available fact keys keep their exact canonical IDs and values. Unavailable
// facts remain explicit and cannot be cited as known values. Definitions and
// uncertainty notes occur once in the prompt instead of in every A/B copy.
func dossierFacts(facts map[string]pi.Fact, include func(string) bool) map[string]any {
	known := map[string]any{}
	unknown := []string{}
	for key, f := range facts {
		if !include(key) {
			continue
		}
		if f.Available {
			known[key] = f.Value
		} else {
			unknown = append(unknown, key)
		}
	}
	// Map iteration must not alter payloads or cache identity.
	sort.Strings(unknown)
	return map[string]any{"available": known, "unavailable": unknown}
}

// Share stock fact suffixes across rows without dropping values, availability
// or canonical reference identities. Cross-stock facts keep their exact keys.
func stockFactTable(facts map[string]pi.Fact, results []pi.HoldingResult) map[string]any {
	columns, symbols := map[string]bool{}, map[string]bool{}
	for _, r := range results {
		symbols[r.Holding.Symbol] = true
	}
	include := func(key string) bool {
		return strings.Contains(key, ".") && !strings.HasPrefix(key, "profile.") && !strings.HasSuffix(key, ".weight_percent") && !strings.HasSuffix(key, ".equity_weight_percent") && !strings.Contains(key, ".condition.")
	}
	for key := range facts {
		for symbol := range symbols {
			if include(key) && strings.HasPrefix(key, symbol+".") {
				columns[strings.TrimPrefix(key, symbol+".")] = true
			}
		}
	}
	names := make([]string, 0, len(columns))
	for column := range columns {
		names = append(names, column)
	}
	sort.Strings(names)
	rows := []any{}
	for _, r := range results {
		values, unavailable := make([]any, len(names)), []int{}
		for i, name := range names {
			f, exists := facts[r.Holding.Symbol+"."+name]
			if exists && f.Available {
				values[i] = f.Value
			} else {
				unavailable = append(unavailable, i)
			}
		}
		rows = append(rows, map[string]any{"symbol": r.Holding.Symbol, "values": values, "unavailable": unavailable})
	}
	cross := dossierFacts(facts, func(key string) bool {
		if !include(key) {
			return false
		}
		for symbol := range symbols {
			if strings.HasPrefix(key, symbol+".") {
				return false
			}
		}
		return true
	})
	return map[string]any{"columns": names, "rows": rows, "cross": cross}
}
func commonDossier(job Job, results []pi.HoldingResult, detail int) map[string]any {
	stocks := []any{}
	packedJudgments := false
	columns := stockDossierColumns
	if detail <= 0 {
		columns = []string{}
		for _, key := range stockDossierColumns {
			if key != "name" && key != "support" && key != "catalysts" && key != "anchors" && key != "limitations" {
				columns = append(columns, key)
			}
		}
	}
	kinds, times := []string{}, []string{}
	index := func(values *[]string, s string) int {
		for i, v := range *values {
			if v == s {
				return i
			}
		}
		*values = append(*values, s)
		return len(*values) - 1
	}
	for _, r := range results {
		d := stockDossier(r, detail)
		if detail <= 0 {
			d = compactStockDossier(r)
			if packETFJudgments(d) {
				packedJudgments = true
			}
		}
		// Dictionary encode repeated source metadata, keeping actual source IDs
		// untouched. This is lossless and never abbreviates citations.
		sources := []any{}
		newsContexts := map[string]*stockanalysis.NewsEvidenceContext{}
		for _, source := range r.Analysis.ResearchReport.Sources {
			if news := stockanalysis.ResearchNewsEvidenceContext(source, max(60, min(180, detail*2))); news != nil {
				newsContexts[source.ID] = news
			}
		}
		for _, s := range d["sources"].([][3]string) {
			row := []any{s[0], index(&kinds, s[1]), index(&times, s[2])}
			if news := newsContexts[s[0]]; news != nil {
				row = append(row, dossierNews{news})
			}
			sources = append(sources, row)
		}
		d["sources"] = sources
		row := make([]any, len(columns))
		for i, key := range columns {
			row[i] = d[key]
		}
		stocks = append(stocks, row)
	}
	// All successful candidate facts remain available for investment comparisons.
	facts := pi.OptimizationUnionReport(job.Source.Request, results, job.SnapshotAt).Facts
	table := stockFactTable(facts, results)
	if detail <= 0 {
		compactETFStockFacts(table, results)
		compactCorrelationTable(table, results)
		compactSharedStockFacts(table)
		// Lossless row encoding: null already represents unknown columns.
		rows := []any{}
		for _, item := range table["rows"].([]any) {
			row := item.(map[string]any)
			rows = append(rows, []any{row["symbol"], row["values"]})
		}
		table["rows"] = rows
		table["row_columns"] = []string{"symbol", "values"}
		compactSparseStockFacts(table)
	}
	data := map[string]any{"prompt_version": ModelPromptVersion, "horizon": job.Source.Request.Horizon, "profile": job.Source.Profile, "snapshot_at": job.SnapshotAt, "stock_columns": columns, "driver_columns": []string{"name", "market_status", "claim"}, "claim_columns": []string{"text", "source_ids"}, "anchor_columns": []string{"id", "price", "source_id", "as_of"}, "source_columns": []string{"id", "kind_index", "time_index", "news_context"}, "news_columns": newsDossierColumns, "source_kinds": kinds, "source_times": times, "stocks": stocks, "stock_facts": table}
	if packedJudgments {
		data["etf_judgment_columns"] = etfJudgmentColumns
	}
	return data
}

// The wire view shares field names, retaining every judgment and citation.
// Unknown future fields stay as objects rather than being silently discarded.
func packETFJudgments(card map[string]any) bool {
	etf, ok := card["etf"].(map[string]any)
	if !ok {
		return false
	}
	judgments, _ := etf["judgments"].(map[string]any)
	changed := false
	for key, raw := range judgments {
		judgment, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		known := true
		for field := range judgment {
			if field != "status" && field != "text" && field != "source_ids" {
				known = false
			}
		}
		if !known {
			continue
		}
		if _, status := judgment["status"]; !status {
			continue
		}
		if _, text := judgment["text"]; !text {
			continue
		}
		row := []any{judgment["status"], judgment["text"]}
		if ids, exists := judgment["source_ids"]; exists {
			row = append(row, ids)
		}
		judgments[key] = row
		changed = true
	}
	return changed
}

// Mixed stock/ETF tables have many unknown cells. Share the exact non-null
// column indices instead of repeating null placeholders in every row. Omitted
// cells remain unknown, never zero; canonical fact names and values are intact.
func compactSparseStockFacts(table map[string]any) {
	original, _ := json.Marshal(table)
	sets := [][]int{}
	rows := []any{}
	for _, item := range table["rows"].([]any) {
		row := item.([]any)
		indices, values := []int{}, []any{}
		for i, value := range row[1].([]any) {
			if value != nil {
				indices = append(indices, i)
				values = append(values, value)
			}
		}
		set := -1
		for i, known := range sets {
			if reflect.DeepEqual(indices, known) {
				set = i
				break
			}
		}
		if set < 0 {
			set = len(sets)
			sets = append(sets, indices)
		}
		rows = append(rows, []any{row[0], set, values})
	}
	trial := make(map[string]any, len(table)+1)
	for key, value := range table {
		trial[key] = value
	}
	trial["column_sets"], trial["rows"] = sets, rows
	trial["row_columns"] = []string{"symbol", "column_set", "values"}
	encoded, err := json.Marshal(trial)
	if err == nil && len(encoded) < len(original) {
		table["column_sets"], table["rows"], table["row_columns"] = sets, rows, trial["row_columns"]
	}
}

// A shared column retains the exact per-stock fact identity and availability.
// Repeated dates and unknown fields need not consume one value per stock.
func compactSharedStockFacts(table map[string]any) {
	rows := table["rows"].([]any)
	if len(rows) < 4 {
		return
	}
	names := table["columns"].([]string)
	shared, columns, indices := map[string]any{}, []string{}, []int{}
	for i, name := range names {
		value := rows[0].(map[string]any)["values"].([]any)[i]
		equal := true
		for _, item := range rows[1:] {
			if !reflect.DeepEqual(value, item.(map[string]any)["values"].([]any)[i]) {
				equal = false
				break
			}
		}
		if equal {
			shared[name] = value
		} else {
			columns = append(columns, name)
			indices = append(indices, i)
		}
	}
	if len(shared) == 0 {
		return
	}
	for _, item := range rows {
		row := item.(map[string]any)
		old, values := row["values"].([]any), []any{}
		for _, i := range indices {
			values = append(values, old[i])
		}
		row["values"] = values
	}
	table["columns"], table["shared"] = columns, shared
}

// Capacity mode uses a short investment card instead of repeating support,
// catalysts and price anchors already in the individual report. It preserves
// both counterclaim excerpts, prior blockers, business/thesis and numeric facts.
// No price anchors are offered in this mode: new conditions must be semantic.
func compactStockDossier(r pi.HoldingResult) map[string]any {
	d := stockDossier(r, 12)
	if r.Analysis.InstrumentType == "etf" && r.Analysis.ETF != nil {
		d["etf"] = compactETFEvidence(r)
	}
	for _, key := range []string{"support", "catalysts", "anchors", "limitations"} {
		d[key] = nil
	}
	for key, length := range map[string]int{"thesis": 24, "business": 20} {
		if c, ok := d[key].(dossierClaim); ok {
			c.Text = shortText(c.Text, length)
			d[key] = c
		}
	}
	for _, key := range []string{"prior_position_opinion", "decision_reason"} {
		d[key] = shortText(d[key].(string), 16)
	}
	counter := d["counter"].([]dossierClaim)
	for i := range counter {
		counter[i].Text = shortText(counter[i].Text, 24)
	}
	d["instrument_type"] = r.Analysis.InstrumentType
	d["counter"] = counter
	// Keep driver identity and status; the main explanation is in the thesis.
	if drivers, ok := d["drivers"].([]dossierDriver); ok {
		for i := range drivers {
			drivers[i].Evidence.Text = ""
		}
		d["drivers"] = drivers
	}
	used := map[string]bool{"f-financial": true}
	claim := func(c dossierClaim) {
		for _, id := range c.Sources {
			used[id] = true
		}
	}
	for _, key := range []string{"thesis", "business", "earnings_disclosure"} {
		if c, ok := d[key].(dossierClaim); ok {
			claim(c)
		}
	}
	for _, c := range counter {
		claim(c)
	}
	if drivers, ok := d["drivers"].([]dossierDriver); ok {
		for _, v := range drivers {
			claim(v.Evidence)
		}
	}
	// ETF judgments can cite evidence unused by the thesis or counterclaims.
	// Keep those sources too, after the judgments have chosen their bounded IDs.
	if etf, ok := d["etf"].(map[string]any); ok {
		judgments, _ := etf["judgments"].(map[string]any)
		for _, value := range judgments {
			judgment, _ := value.(map[string]any)
			ids, _ := judgment["source_ids"].([]string)
			for _, id := range ids {
				used[id] = true
			}
		}
	}
	sources := [][3]string{}
	for _, src := range d["sources"].([][3]string) {
		if used[src[0]] {
			sources = append(sources, src)
		}
	}
	d["sources"] = sources
	return d
}

// compactETFEvidence keeps the ETF facts that change an allocation decision:
// mandate, direction, execution state and the research's own judgments. The
// direction summary, technical trend, holdings and premium notices stay
// citable through compactETFStockFacts, but only in bounded form: repeating
// both full structures is what pushed ETF-heavy portfolios past the evidence
// budget.
func compactETFEvidence(r pi.HoldingResult) map[string]any {
	a := r.Analysis.ETF
	if a == nil {
		return nil
	}
	out := map[string]any{
		"instrument_type": "etf",
		"asset_class":     a.Profile.AssetClass,
		"cross_border":    a.Profile.CrossBorder,
		"tracking_target": a.Profile.TrackingTarget,
		"execution": map[string]any{
			"comparable":                  a.Execution.Comparable,
			"premium_percent":             a.Execution.PremiumPercent,
			"observation_premium_percent": a.Execution.ObservationPremiumPercent,
		},
	}
	if dir := a.PortfolioDirection(); dir != nil {
		d := map[string]any{
			"primary":       dir.Classification.Primary,
			"status":        dir.Classification.Status,
			"news_coverage": map[string]any{"status": dir.NewsCoverage.Status, "count": dir.NewsCoverage.Count},
		}
		if dir.Technical != nil {
			d["trend"] = dir.Technical.Trend
			d["technical_as_of"] = dir.Technical.AsOf
		}
		out["direction"] = d
	}
	if rr := r.Analysis.ResearchReport; rr != nil && rr.ETFJudgments != nil {
		known := map[string]bool{}
		for _, source := range rr.Sources {
			known[source.ID] = true
		}
		judgments := map[string]any{}
		for _, item := range []struct {
			key   string
			value *etfanalysis.Judgment
		}{{"technical", rr.ETFJudgments.Technical}, {"news", rr.ETFJudgments.News}, {"underlying", &rr.ETFJudgments.Underlying}, {"product", &rr.ETFJudgments.Product}, {"entry", &rr.ETFJudgments.Entry}} {
			if item.value == nil {
				continue
			}
			judgment := map[string]any{"status": item.value.Status, "text": shortText(item.value.Text, 30)}
			for _, id := range item.value.SourceIDs {
				if known[id] {
					judgment["source_ids"] = []string{id}
					break
				}
			}
			judgments[item.key] = judgment
		}
		out["judgments"] = judgments
	}
	return out
}

// compactETFStockFacts trims the structured ETF evidence in the shared fact
// table to the fields an allocation decision can use. Canonical keys stay
// citable; only detail is bounded. Plain numeric facts are untouched.
func compactETFStockFacts(table map[string]any, results []pi.HoldingResult) {
	etfs := map[string]bool{}
	for _, r := range results {
		if r.Analysis.InstrumentType == "etf" && r.Analysis.ETF != nil {
			etfs[r.Holding.Symbol] = true
		}
	}
	if len(etfs) == 0 {
		return
	}
	columns, _ := table["columns"].([]string)
	rows, _ := table["rows"].([]any)
	for _, item := range rows {
		row, ok := item.(map[string]any)
		if !ok {
			continue
		}
		symbol, _ := row["symbol"].(string)
		if !etfs[symbol] {
			continue
		}
		values, ok := row["values"].([]any)
		if !ok {
			continue
		}
		unavailable := map[int]bool{}
		if list, ok := row["unavailable"].([]int); ok {
			for _, i := range list {
				unavailable[i] = true
			}
		}
		for i, name := range columns {
			if unavailable[i] || i >= len(values) {
				continue
			}
			if compact, ok := compactETFStockFact(name, values[i]); ok {
				values[i] = compact
			}
		}
	}
}

func compactETFStockFact(name string, value any) (any, bool) {
	switch name {
	case "etf.direction.technical", "etf.direction.classification", "etf.direction.news_coverage", "etf.holdings", "etf.premium_announcements", "etf.execution_blockers", "etf.diversification":
	default:
		return nil, false
	}
	// Fact values are typed report structures here. Normalise them to plain
	// JSON shapes so the same bounded projection applies to every producer.
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, false
	}
	var generic any
	if json.Unmarshal(encoded, &generic) != nil {
		return nil, false
	}
	value = generic
	keep := func(m map[string]any) (map[string]any, bool) {
		keys, ok := map[string][]string{
			"etf.direction.technical":      {"relationship", "as_of", "trend"},
			"etf.direction.classification": {"primary", "status"},
			"etf.direction.news_coverage":  {"status", "count"},
			"etf.diversification":          {"bonus"},
		}[name]
		if !ok {
			return nil, false
		}
		out := map[string]any{}
		for _, key := range keys {
			if v, ok := m[key]; ok {
				out[key] = v
			}
		}
		return out, true
	}
	m, isMap := value.(map[string]any)
	switch name {
	case "etf.direction.technical":
		if !isMap {
			return nil, false
		}
		return keep(m)
	case "etf.direction.classification", "etf.direction.news_coverage", "etf.diversification":
		if !isMap {
			return nil, false
		}
		return keep(m)
	case "etf.holdings":
		list, ok := value.([]any)
		if !ok {
			return nil, false
		}
		out := []any{}
		for i, raw := range list {
			if i == 2 {
				break
			}
			group, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			compact := map[string]any{}
			for _, key := range []string{"symbol", "report_date"} {
				if v, ok := group[key]; ok {
					compact[key] = v
				}
			}
			items, _ := group["items"].([]any)
			kept := []any{}
			for n, rawItem := range items {
				if n == 3 {
					break
				}
				item, ok := rawItem.(map[string]any)
				if !ok {
					continue
				}
				row := map[string]any{}
				for _, key := range []string{"symbol", "weight_percent"} {
					if v, ok := item[key]; ok {
						row[key] = v
					}
				}
				// Overseas and other unnormalised holdings may have no symbol.
				// Preserve their disclosed identity without inferring a market.
				if symbol, _ := item["symbol"].(string); symbol == "" {
					for _, key := range []string{"code", "name"} {
						if text, ok := item[key].(string); ok && text != "" {
							if key == "name" {
								text = shortText(text, 30)
							}
							row[key] = text
						}
					}
				}
				kept = append(kept, row)
			}
			compact["items"] = kept
			out = append(out, compact)
		}
		return out, true
	case "etf.premium_announcements":
		list, ok := value.([]any)
		if !ok {
			return nil, false
		}
		out := []any{}
		for i, raw := range list {
			if i == 1 {
				break
			}
			notice, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			compact := map[string]any{}
			for _, key := range []string{"title", "published_at"} {
				if v, ok := notice[key]; ok {
					compact[key] = v
				}
			}
			out = append(out, compact)
		}
		return out, true
	case "etf.execution_blockers":
		list, ok := value.([]any)
		if !ok {
			return nil, false
		}
		out := []any{}
		for i, v := range list {
			if i == 1 {
				break
			}
			if text, ok := v.(string); ok {
				out = append(out, shortText(text, 60))
			}
		}
		return out, true
	}
	return nil, false
}

// Lossless triangular correlation encoding avoids repeating long pair keys.
// Canonical citation IDs are reconstructed from the explicit symbol table.
func compactCorrelationTable(table map[string]any, results []pi.HoldingResult) {
	cross := table["cross"].(map[string]any)
	known := cross["available"].(map[string]any)
	unknown := cross["unavailable"].([]string)
	symbols := []string{}
	for _, r := range results {
		symbols = append(symbols, r.Holding.Symbol)
	}
	unknownSet := map[string]bool{}
	for _, key := range unknown {
		unknownSet[key] = true
	}
	rows := []any{}
	for i, a := range symbols {
		for k, b := range symbols {
			if i == k {
				continue
			}
			key := "correlation." + a + "." + b
			if value, ok := known[key]; ok {
				rows = append(rows, []any{i, k, value})
				delete(known, key)
			} else if unknownSet[key] {
				rows = append(rows, []any{i, k, nil})
				delete(unknownSet, key)
			}
		}
	}
	remaining := []string{}
	for _, key := range unknown {
		if unknownSet[key] {
			remaining = append(remaining, key)
		}
	}
	cross["unavailable"] = remaining
	table["correlation_symbols"] = symbols
	table["correlations"] = rows
}
func modelConfiguration(r pi.Report, groups []pi.RiskGroup) map[string]any {
	weights := map[string]int{}
	for _, h := range r.Request.Holdings {
		weights[h.Symbol] = h.Weight
	}
	// Driver names, membership and evidence are shared. Only exposure differs.
	exposures := map[string]int{}
	for _, g := range frozenGroups(groups, r.Request.Holdings) {
		exposures[g.Name] = g.Weight
	}
	// Stock weights already occur above. Their canonical fact identity remains
	// symbol + ".weight_percent"; do not repeat the same values in both maps.
	return map[string]any{"weights": weights, "portfolio_facts": dossierFacts(r.Facts, func(key string) bool { return !strings.Contains(key, ".") && key != "max_high_risk_percent" }), "risk_exposures": exposures}
}

// Conditions are common research inputs for both sides, never an assertion that
// orders have executed. The configuration lists only exits for actual holdings.
func reviewConfiguration(job Job, plan Plan, r pi.Report) map[string]any {
	weights := map[string]float64{}
	for _, h := range r.Request.Holdings {
		weights[h.Symbol] = pi.EquityPercent(h.Weight, r.Metrics.TotalPositionPercent)
	}
	exposures := map[string]float64{}
	for _, g := range frozenGroups(job.Proposal.RiskGroups, r.Request.Holdings) {
		exposures[g.Name] = pi.EquityPercent(g.Weight, r.Metrics.TotalPositionPercent)
	}
	data := map[string]any{"weights": weights, "portfolio_facts": dossierFacts(pi.ScoringFacts(r.Facts), func(key string) bool { return !strings.Contains(key, ".") }), "equity_risk_exposures": exposures}
	exits := map[string][]any{}
	for _, holding := range r.Holdings {
		symbol := holding.Holding.Symbol
		rr := holding.Analysis.ResearchReport
		for _, id := range rr.InvalidationIDs {
			for _, c := range rr.Conditions {
				if c.ID == id && c.Text != "" {
					exits[symbol] = append(exits[symbol], []any{"research", c.ID})
				}
			}
		}
		for _, allocation := range plan.Allocations {
			if allocation.Symbol != symbol || validateAllocationConditions(job, allocation) != nil {
				continue
			}
			for index, c := range allocation.Conditions {
				if c.Kind == "exit" {
					exits[symbol] = append(exits[symbol], []any{"portfolio", index})
				}
			}
		}
	}
	data["exit_plans"] = exits
	return data
}
func boundedModelPrompt(build func(int) (string, error)) (string, error) {
	return boundedModelPromptWithLimit(MaxInitialModelPromptBytes, build)
}
func boundedModelPromptWithLimit(limit int, build func(int) (string, error)) (string, error) {
	smallest := ""
	for _, detail := range []int{90, 60, 30, 12, 0} {
		prompt, err := build(detail)
		if err != nil {
			return "", err
		}
		if len(prompt) <= limit {
			return prompt, nil
		}
		if smallest == "" || len(prompt) < len(smallest) {
			smallest = prompt
		}
	}
	if len(smallest) <= MaxEvidenceModelPromptBytes {
		return smallest, nil
	}
	return "", fmt.Errorf("优化必要证据仍为%d字节，超过%d KiB资料上限；已保留报告，不启动超大模型请求", len(smallest), MaxEvidenceModelPromptBytes/1024)
}
func modelJSON(value any) (string, error) {
	data, err := json.Marshal(value)
	return string(data), err
}
