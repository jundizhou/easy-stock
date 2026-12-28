package foundation

import "strings"

// IntradayPoint represents one 1-minute intraday bar from a trends feed.
type IntradayPoint struct {
	Time          string  `json:"time"`           // "09:30" .. "15:00"
	TradeDate     string  `json:"trade_date"`     // "2026-12-28"
	Open          float64 `json:"open"`
	High          float64 `json:"high"`
	Low           float64 `json:"low"`
	Close         float64 `json:"close"`
	Volume        float64 `json:"volume"`
	Amount        float64 `json:"amount"`
	Average       float64 `json:"average"`        // VWAP 分时均价
	ChangePercent float64 `json:"change_percent"` // 相对当日昨收 (%)
}

// IntradayDay groups 1-minute points for a single trading session.
type IntradayDay struct {
	TradeDate string          `json:"trade_date"`
	PreClose  float64         `json:"pre_close"`
	Points    []IntradayPoint `json:"points"`
}

// IntradaySeries holds 1..5 consecutive trading days of 1-minute intraday bars.
// Days are ordered chronologically; the last entry is the current/latest session.
type IntradaySeries struct {
	Symbol         string        `json:"symbol"`
	Name           string        `json:"name"`
	InstrumentType string        `json:"instrument_type"` // "stock" | "etf" | "index"
	PreClose       float64       `json:"pre_close"`
	TradeDate      string        `json:"trade_date"`
	Days           []IntradayDay `json:"days"`
	Meta           SourceMeta    `json:"meta"`
}

// ClassifyMainlandInstrument identifies whether a normalized mainland symbol
// represents an index, an ETF/listed fund, or an individual stock.
func ClassifyMainlandInstrument(symbol string) string {
	normalized, err := NormalizeSymbol(symbol)
	if err != nil {
		return "stock"
	}
	for _, def := range marketIndexCatalog {
		if def.Symbol.Canonical == normalized.Canonical {
			return "index"
		}
	}
	for _, def := range benchmarkIndexAliases {
		if def.Symbol.Canonical == normalized.Canonical {
			return "index"
		}
	}
	code := normalized.RawCode
	switch normalized.Market {
	case "SH":
		if strings.HasPrefix(code, "000") {
			return "index"
		}
	case "SZ":
		if strings.HasPrefix(code, "399") {
			return "index"
		}
	case "BJ":
		if strings.HasPrefix(code, "899") {
			return "index"
		}
	}
	if IsListedFundCandidate(normalized.Canonical) {
		return "etf"
	}
	return "stock"
}

// ResolveBenchmarkSymbol accepts either a built-in index alias (e.g. "csi300",
// "sse", "chinext") or any standard A-share stock/ETF/index symbol.
func ResolveBenchmarkSymbol(input string) (Symbol, string, error) {
	trimmed := strings.TrimSpace(input)
	if def, ok := FindMarketIndex(trimmed); ok && def.Symbol.Canonical != "" {
		return def.Symbol, def.Name, nil
	}
	sym, err := NormalizeSymbol(trimmed)
	if err != nil {
		return Symbol{}, "", err
	}
	for _, def := range marketIndexCatalog {
		if def.Symbol.Canonical == sym.Canonical {
			return sym, def.Name, nil
		}
	}
	for _, def := range benchmarkIndexAliases {
		if def.Symbol.Canonical == sym.Canonical {
			return sym, def.Name, nil
		}
	}
	return sym, "", nil
}
