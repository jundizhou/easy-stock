package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"easy-stock/backend/internal/agent"
	"easy-stock/backend/internal/appsettings"
	"easy-stock/backend/internal/foundation"
	"easy-stock/backend/internal/tradermodel"
)

type stubXueZongGateway struct {
	status agent.Status
	reply  string
	model  string
}

func (g *stubXueZongGateway) Status() agent.Status { return g.status }
func (g *stubXueZongGateway) ModelAPIKey() (string, error) {
	return "", nil
}
func (g *stubXueZongGateway) SyncLLM(appsettings.LLM, *string) error { return nil }
func (g *stubXueZongGateway) Start(context.Context) (agent.Process, error) {
	return nil, nil
}
func (g *stubXueZongGateway) Prompt(context.Context, string) (agent.PromptResult, error) {
	return agent.PromptResult{Content: g.reply, ModelIdentity: g.model}, nil
}
func (g *stubXueZongGateway) PromptWithOptions(ctx context.Context, prompt string, _ agent.PromptOptions) (agent.PromptResult, error) {
	return g.Prompt(ctx, prompt)
}

type stubMultiPeriodKLine struct {
	bars map[string][]foundation.KLine
}

func (s stubMultiPeriodKLine) KLine(_ context.Context, symbol, period string, _ int) ([]foundation.KLine, error) {
	lines := s.bars[period]
	out := make([]foundation.KLine, len(lines))
	copy(out, lines)
	for i := range out {
		out[i].Symbol = symbol
	}
	return out, nil
}

func buildStubNativeBars() map[string][]foundation.KLine {
	loc := foundation.AStockLocation
	bars := map[string][]foundation.KLine{}

	// 1-minute bars across 3 trading days (720 bars -> 240 3m bars).
	var m1 []foundation.KLine
	for d := 0; d < 3; d++ {
		day := time.Date(2026, 12, 24+d, 0, 0, 0, 0, loc)
		for m := 1; m <= 120; m++ {
			ts := time.Date(day.Year(), day.Month(), day.Day(), 9, 30, 0, 0, loc).Add(time.Duration(m) * time.Minute)
			p := 3300 + float64(d*15) + float64(m)*0.08
			m1 = append(m1, foundation.KLine{Time: ts, Open: p - 0.5, High: p + 1, Low: p - 1, Close: p, Volume: 1000, Amount: 1e7})
		}
		for m := 1; m <= 120; m++ {
			ts := time.Date(day.Year(), day.Month(), day.Day(), 13, 0, 0, 0, loc).Add(time.Duration(m) * time.Minute)
			p := 3310 + float64(d*15) + float64(m)*0.08
			m1 = append(m1, foundation.KLine{Time: ts, Open: p - 0.5, High: p + 1, Low: p - 1, Close: p, Volume: 1000, Amount: 1e7})
		}
	}
	bars["1"] = m1

	// Generate synthetic rising bars for 5, 15, 30, 60, day, week, month.
	gen := func(count int, step time.Duration, start time.Time) []foundation.KLine {
		out := make([]foundation.KLine, count)
		for i := 0; i < count; i++ {
			p := 3100 + float64(i)*1.8 + math.Sin(float64(i)/5.0)*10
			out[i] = foundation.KLine{
				Time:   start.Add(time.Duration(i) * step),
				Open:   p - 2,
				High:   p + 5,
				Low:    p - 4,
				Close:  p,
				Volume: 2000,
				Amount: 2e8,
			}
		}
		return out
	}
	bars["5"] = gen(120, 5*time.Minute, time.Date(2026, 12, 20, 9, 35, 0, 0, loc))
	bars["15"] = gen(120, 15*time.Minute, time.Date(2026, 12, 10, 9, 45, 0, 0, loc))
	bars["30"] = gen(120, 30*time.Minute, time.Date(2026, 11, 20, 10, 0, 0, 0, loc))
	// 60m bars at 10:30, 11:30, 14:00, 15:00 across 30 days -> 120 60m bars & 60 120m bars.
	var m60 []foundation.KLine
	for d := 0; d < 30; d++ {
		day := time.Date(2026, 11, 20, 0, 0, 0, 0, loc).AddDate(0, 0, d)
		hours := [][2]int{{10, 30}, {11, 30}, {14, 0}, {15, 0}}
		for hi, hm := range hours {
			p := 3200 + float64(d)*3.5 + float64(hi)*1.2
			ts := time.Date(day.Year(), day.Month(), day.Day(), hm[0], hm[1], 0, 0, loc)
			m60 = append(m60, foundation.KLine{Time: ts, Open: p - 2, High: p + 4, Low: p - 3, Close: p, Volume: 3000, Amount: 3e8})
		}
	}
	bars["60"] = m60
	bars["day"] = gen(140, 24*time.Hour, time.Date(2026, 7, 1, 15, 0, 0, 0, loc))
	bars["week"] = gen(90, 7*24*time.Hour, time.Date(2025, 1, 10, 15, 0, 0, 0, loc))
	var months []foundation.KLine
	for i := 0; i < 72; i++ {
		ts := time.Date(2021, 1, 28, 15, 0, 0, 0, loc).AddDate(0, i, 0)
		p := 2900 + float64(i)*7
		months = append(months, foundation.KLine{Time: ts, Open: p - 15, High: p + 25, Low: p - 20, Close: p, Volume: 50000, Amount: 5e9})
	}
	bars["month"] = months
	return bars
}

func TestTraderModelXueZongEndpointAndAIPlaybook(t *testing.T) {
	stubBars := stubMultiPeriodKLine{bars: buildStubNativeBars()}
	gateway := &stubXueZongGateway{
		status: agent.Status{Available: true, Configured: true},
		model:  "stub-xuezong-model",
		reply: `{
  "headline": "第一组多周期共振偏多，沿15F中轨顺势防守",
  "cycle_positioning": "第一组日线与60F同步偏多，15F处于主涨段。",
  "core_conflict": "短周期乖离偏大与中周期支撑保护的节奏博弈。",
  "breadth_synthesis": "全市场快照未接入，仅依据指数结构研判。",
  "scenarios": [
    {
      "name": "强情景",
      "trigger": "如果15F站稳MA20上方",
      "expectation": "则延续多头结构推进",
      "confirmation": "60F收盘不破中轨",
      "invalidation": "15F连收4根跌破中轨",
      "posture": "顺势偏多",
      "key_levels": ["3350"]
    }
  ],
  "execution_rules": ["极强期严禁逆势做空"],
  "data_gaps": ["测试环境未含两融与实时宽度数据"]
}`,
	}

	server := NewServer(Config{
		KLinePrimary:  stubBars,
		KLineFallback: stubBars,
		AgentGateway:  gateway,
		ReviewDBPath:  ":memory:",
	})
	// Keep unit test strictly offline without scraping external pools.
	server.marketEmotion = nil
	server.monitor = nil

	// 1. GET deterministic 14-cycle analysis
	req := httptest.NewRequest(http.MethodGet, "/api/v1/trader-models/xuezong?symbol=000001.SH&chart_period=120m", nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET xuezong status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Data tradermodel.XueZongMarketAnalysis `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response failed: %v", err)
	}
	if resp.Data.Symbol != "000001.SH" || len(resp.Data.Group1) != 7 || len(resp.Data.Group2) != 7 {
		t.Fatalf("expected 7+7 cycles for 000001.SH, got symbol=%s g1=%d g2=%d", resp.Data.Symbol, len(resp.Data.Group1), len(resp.Data.Group2))
	}
	if resp.Data.Chart.CycleID != "120m" || len(resp.Data.Chart.Bars) == 0 {
		t.Fatalf("expected 120m chart series, got id=%s bars=%d", resp.Data.Chart.CycleID, len(resp.Data.Chart.Bars))
	}
	// Verify 3F got multi-day unclipped bars (240 bars instead of truncated <=80).
	if resp.Data.Group1[0].ID != "3m" || resp.Data.Group1[0].BarCount < 200 {
		t.Fatalf("expected 3m cycle to receive multi-day unclipped 1m bars, got count=%d", resp.Data.Group1[0].BarCount)
	}

	// 2. POST on-demand AI 9-step playbook
	aiBody := bytes.NewBufferString(`{"symbol":"000001.SH","chart_period":"15m"}`)
	aiReq := httptest.NewRequest(http.MethodPost, "/api/v1/trader-models/xuezong/ai", aiBody)
	aiRec := httptest.NewRecorder()
	server.ServeHTTP(aiRec, aiReq)
	if aiRec.Code != http.StatusOK {
		t.Fatalf("POST xuezong ai status=%d body=%s", aiRec.Code, aiRec.Body.String())
	}
	var aiResp struct {
		Data tradermodel.XueZongAIPlaybook `json:"data"`
	}
	if err := json.Unmarshal(aiRec.Body.Bytes(), &aiResp); err != nil {
		t.Fatalf("decode ai playbook failed: %v", err)
	}
	if aiResp.Data.Headline == "" || len(aiResp.Data.Scenarios) != 1 {
		t.Fatalf("unexpected playbook response: %+v", aiResp.Data)
	}

	// 3. Subsequent GET should attach cached AI playbook automatically.
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/trader-models/xuezong?symbol=000001.SH&chart_period=15m", nil)
	rec2 := httptest.NewRecorder()
	server.ServeHTTP(rec2, req2)
	var resp2 struct {
		Data tradermodel.XueZongMarketAnalysis `json:"data"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &resp2); err != nil {
		t.Fatalf("decode second response failed: %v", err)
	}
	if resp2.Data.AIPlaybook == nil || resp2.Data.AIPlaybook.Headline != aiResp.Data.Headline {
		t.Fatalf("expected cached AI playbook to be attached on subsequent GET")
	}
}
