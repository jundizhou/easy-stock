package tradermodel

import (
	"math"
	"strings"
	"testing"
	"time"

	"easy-stock/backend/internal/foundation"
)

func makeBar(t time.Time, o, h, l, c float64) foundation.KLine {
	return foundation.KLine{
		Symbol: "000001.SH",
		Time:   t,
		Open:   o,
		High:   h,
		Low:    l,
		Close:  c,
		Volume: 1000,
		Amount: 100000,
	}
}

func TestClassifyMACDState(t *testing.T) {
	cases := []struct {
		dif, dea float64
		want     int
	}{
		{0.5, -0.2, 3},   // 极强
		{0.0, -0.1, 3},   // 极强边界
		{1.2, 0.4, 2},    // 强
		{-0.2, -0.8, 1},  // 中性偏强
		{0.3, 0.7, -1},   // 中性偏弱
		{-0.8, -0.3, -2}, // 弱
		{-0.2, 0.1, -3},  // 极弱
		{0.0, 0.1, -3},   // 极弱边界
		{0.5, 0.5, 0},    // 边界
	}
	for _, tc := range cases {
		if got := ClassifyMACDState(tc.dif, tc.dea); got != tc.want {
			t.Fatalf("ClassifyMACDState(%.2f, %.2f) = %d, want %d", tc.dif, tc.dea, got, tc.want)
		}
	}
}

func TestResample3MAnd120M(t *testing.T) {
	loc := foundation.AStockLocation
	// Build a full trading day of 240 1-minute bars (09:31..11:30, 13:01..15:00).
	var oneMin []foundation.KLine
	for m := 1; m <= 120; m++ {
		ts := time.Date(2026, 12, 28, 9, 30, 0, 0, loc).Add(time.Duration(m) * time.Minute)
		p := 3300 + float64(m)*0.1
		oneMin = append(oneMin, makeBar(ts, p, p+0.5, p-0.5, p+0.1))
	}
	for m := 1; m <= 120; m++ {
		ts := time.Date(2026, 12, 28, 13, 0, 0, 0, loc).Add(time.Duration(m) * time.Minute)
		p := 3315 + float64(m)*0.1
		oneMin = append(oneMin, makeBar(ts, p, p+0.5, p-0.5, p+0.1))
	}
	threeMin := Resample3M(oneMin)
	if len(threeMin) != 80 {
		t.Fatalf("expected 80 3m bars in a full A-share day, got %d", len(threeMin))
	}
	if threeMin[0].Bar.Time.Format("15:04") != "09:33" {
		t.Fatalf("expected first 3m bar at 09:33, got %s", threeMin[0].Bar.Time.Format("15:04"))
	}
	if threeMin[39].Bar.Time.Format("15:04") != "11:30" {
		t.Fatalf("expected 40th 3m bar at 11:30, got %s", threeMin[39].Bar.Time.Format("15:04"))
	}
	if threeMin[79].Bar.Time.Format("15:04") != "15:00" {
		t.Fatalf("expected last 3m bar at 15:00, got %s", threeMin[79].Bar.Time.Format("15:04"))
	}
	if threeMin[79].Partial {
		t.Fatalf("full 3m bar should not be marked partial")
	}

	// Build 4 60m bars across 1 day -> 2 120m bars.
	hours := []foundation.KLine{
		makeBar(time.Date(2026, 12, 28, 10, 30, 0, 0, loc), 3300, 3310, 3295, 3308),
		makeBar(time.Date(2026, 12, 28, 11, 30, 0, 0, loc), 3308, 3320, 3305, 3318),
		makeBar(time.Date(2026, 12, 28, 14, 0, 0, 0, loc), 3318, 3325, 3312, 3315),
		makeBar(time.Date(2026, 12, 28, 15, 0, 0, 0, loc), 3315, 3330, 3310, 3328),
	}
	h120 := Resample120M(hours)
	if len(h120) != 2 {
		t.Fatalf("expected 2 120m bars, got %d", len(h120))
	}
	if h120[0].Bar.High != 3320 || h120[0].Bar.Low != 3295 || h120[0].Bar.Close != 3318 {
		t.Fatalf("unexpected morning 120m bar OHLC: %+v", h120[0].Bar)
	}
	if h120[1].Bar.Time.Format("15:04") != "15:00" || h120[1].Bar.Close != 3328 {
		t.Fatalf("unexpected afternoon 120m bar: %+v", h120[1].Bar)
	}
}

func TestResamplePairByYearAndMonthGroup(t *testing.T) {
	loc := foundation.AStockLocation
	days := []foundation.KLine{
		makeBar(time.Date(2025, 12, 30, 15, 0, 0, 0, loc), 3000, 3010, 2990, 3005),
		makeBar(time.Date(2025, 12, 31, 15, 0, 0, 0, loc), 3005, 3020, 3000, 3015),
		makeBar(time.Date(2026, 1, 2, 15, 0, 0, 0, loc), 3015, 3030, 3010, 3025),
		makeBar(time.Date(2026, 1, 5, 15, 0, 0, 0, loc), 3025, 3040, 3020, 3035),
		makeBar(time.Date(2026, 1, 6, 15, 0, 0, 0, loc), 3035, 3050, 3030, 3045),
	}
	pairs := ResamplePairByYear(days)
	if len(pairs) != 3 {
		t.Fatalf("expected 3 2D bars, got %d", len(pairs))
	}
	if !pairs[2].Partial || pairs[2].SourceCount != 1 {
		t.Fatalf("expected final unpaired 2D bar to be partial, got %+v", pairs[2])
	}

	months := []foundation.KLine{
		makeBar(time.Date(2026, 1, 30, 15, 0, 0, 0, loc), 3000, 3100, 2950, 3050),
		makeBar(time.Date(2026, 2, 27, 15, 0, 0, 0, loc), 3050, 3120, 3010, 3100),
		makeBar(time.Date(2026, 3, 31, 15, 0, 0, 0, loc), 3100, 3200, 3080, 3180),
		makeBar(time.Date(2026, 4, 30, 15, 0, 0, 0, loc), 3180, 3250, 3150, 3220),
	}
	biMonth := ResampleMonthGroup(months, 2)
	if len(biMonth) != 2 || biMonth[0].Bar.Close != 3100 || biMonth[1].Bar.Close != 3220 {
		t.Fatalf("unexpected 2M resampling: %+v", biMonth)
	}
	quarters := ResampleMonthGroup(months, 3)
	if len(quarters) != 2 || quarters[0].SourceCount != 3 || !quarters[1].Partial {
		t.Fatalf("unexpected quarter resampling: %+v", quarters)
	}
}

func TestFirstTouchFixesPrematureBurnBug(t *testing.T) {
	loc := foundation.AStockLocation
	// Simulate 65 bars:
	// 0..54 flat around 100 so MA55 = 100.
	// 55: enters +3 state WHILE Low=99.5 touches below MA55 (old XZ15 bug burned XTEST here!).
	// 56..58: establishes cleanly above MA55 (Low > MA55).
	// 59: first clean pullback touching MA55 (Low=100.0, Close=102.0).
	n := 62
	bars := make([]ResampledBar, n)
	ma55 := make([]float64, n)
	states := make([]int, n)
	for i := 0; i < n; i++ {
		ts := time.Date(2026, 10, 1, 15, 0, 0, 0, loc).AddDate(0, 0, i)
		ma55[i] = 100.0
		states[i] = 1
		bars[i] = ResampledBar{Bar: makeBar(ts, 100, 101, 99, 100)}
	}
	// Bar 55: enters +3 while still straddling MA55 (must NOT burn first touch!)
	states[55] = 3
	bars[55].Bar.Open, bars[55].Bar.High, bars[55].Bar.Low, bars[55].Bar.Close = 99.5, 101.2, 99.2, 100.8
	// Bars 56..58: cleanly above MA55 (arms first touch)
	for i := 56; i <= 58; i++ {
		states[i] = 3
		bars[i].Bar.Open, bars[i].Bar.High, bars[i].Bar.Low, bars[i].Bar.Close = 103, 105, 102.5, 104
	}
	// Before bar 59: status should be "armed", NOT already triggered on bar 55.
	ftBefore, markersBefore := evaluateFirstTouch("day", bars, ma55, states, 58)
	if ftBefore.Status != "armed" || len(markersBefore) != 0 {
		t.Fatalf("expected armed with 0 triggers before clean pullback, got status=%s markers=%d", ftBefore.Status, len(markersBefore))
	}
	// Bar 59: first clean touch to MA55 from above.
	states[59] = 2
	bars[59].Bar.Open, bars[59].Bar.High, bars[59].Bar.Low, bars[59].Bar.Close = 103.5, 104.0, 100.0, 102.5
	states[60] = 2
	bars[60].Bar.Open, bars[60].Bar.High, bars[60].Bar.Low, bars[60].Bar.Close = 102.5, 104.5, 102.0, 104.0
	ftAfter, markersAfter := evaluateFirstTouch("day", bars, ma55, states, 60)
	if ftAfter.Status != "triggered" || len(markersAfter) != 1 || markersAfter[0].BarIndex != 59 {
		t.Fatalf("expected clean first-touch triggered at bar 59, got status=%s markers=%+v", ftAfter.Status, markersAfter)
	}
}

func TestEffectiveBreakVsSpikeAndLongCandle(t *testing.T) {
	loc := foundation.AStockLocation
	n := 30
	bars := make([]ResampledBar, n)
	ma20 := make([]float64, n)
	ma55 := make([]float64, n)
	dif := make([]float64, n)
	dea := make([]float64, n)
	for i := 0; i < n; i++ {
		ts := time.Date(2026, 11, 1, 15, 0, 0, 0, loc).AddDate(0, 0, i)
		ma20[i] = 100
		ma55[i] = 97
		dif[i] = -0.5
		dea[i] = -0.3
		bars[i] = ResampledBar{Bar: makeBar(ts, 101, 102, 100.5, 101.5)}
	}

	// Case 1: Single bar spike below MA20 but closes above -> spike_only, NOT effective break.
	bars[25].Bar.Low = 98.5
	bars[25].Bar.Close = 100.5
	relSpike := evaluateLineRelation(bars, ma20, ma55, dif, dea, 25, false)
	if relSpike.EffectiveBreakDown || !relSpike.SpikeOnly {
		t.Fatalf("expected spike_only without effective break, got %+v", relSpike)
	}

	// Case 2: 4 consecutive closes below MA20 -> effective break down.
	for i := 26; i <= 29; i++ {
		bars[i].Bar.Open = 99.5
		bars[i].Bar.Close = 99.0
		bars[i].Bar.Low = 98.5
	}
	rel4 := evaluateLineRelation(bars, ma20, ma55, dif, dea, 29, false)
	if !rel4.EffectiveBreakDown || rel4.ConsecutiveBelow != 4 {
		t.Fatalf("expected 4-close effective break down, got %+v", rel4)
	}

	// Case 3: Single long candle piercing straight across MA20-MA55 error band -> immediate effective break!
	bars[26].Bar.Open = 101.0
	bars[26].Bar.Close = 96.0 // strictly below MA55 (97)
	bars[26].Bar.Low = 95.8
	relLong := evaluateLineRelation(bars, ma20, ma55, dif, dea, 26, false)
	if !relLong.EffectiveBreakDown || !relLong.LongCandleBreakDown {
		t.Fatalf("expected long-candle effective break across MA20-MA55 band, got %+v", relLong)
	}
}

func TestConfirmedVsIntradaySeparationAndProtectionDivergence(t *testing.T) {
	loc := foundation.AStockLocation
	// Build 90 daily bars trending steadily upward, with the final bar still forming intraday.
	dayBars := make([]foundation.KLine, 90)
	baseDay := time.Date(2026, 8, 1, 15, 0, 0, 0, loc)
	for i := 0; i < 89; i++ {
		p := 3000 + float64(i)*3.5 + math.Sin(float64(i)/4.0)*12
		dayBars[i] = makeBar(baseDay.AddDate(0, 0, i), p-2, p+8, p-6, p)
	}
	// Last bar is "today" (2026-12-28) at 11:00 intraday plunging hard — confirmed must stay on bar[88]!
	today := time.Date(2026, 12, 28, 11, 0, 0, 0, loc)
	dayBars[89] = makeBar(time.Date(2026, 12, 28, 15, 0, 0, 0, loc), 3310, 3315, 3150, 3160)

	analysis := AnalyzeXueZong(AnalyzeInput{
		Symbol:      "000001.SH",
		ChartPeriod: "day",
		Now:         today,
		NativeBars: map[string][]foundation.KLine{
			"day": dayBars,
		},
		Breadth: BreadthOverlay{
			Available:       true,
			UpPercent:       32.0,
			MedianChangePct: -0.85,
			EmotionPhase:    "退潮",
			LimitUpCount:    25,
			LimitDownCount:  30,
		},
	})

	daySnap := analysis.Group1[3]
	if !daySnap.IntradayForming {
		t.Fatalf("expected day cycle to be marked intraday_forming at 11:00")
	}
	if daySnap.Confirmed.BarTime == daySnap.Live.BarTime {
		t.Fatalf("confirmed bar (%s) must not equal live forming bar (%s)", daySnap.Confirmed.BarTime, daySnap.Live.BarTime)
	}
	if analysis.SessionPhase != "盘中" {
		t.Fatalf("expected session phase 盘中, got %s", analysis.SessionPhase)
	}
	if analysis.Chart.CycleID != "day" || len(analysis.Chart.Bars) != 90 {
		t.Fatalf("unexpected chart series: cycle=%s len=%d", analysis.Chart.CycleID, len(analysis.Chart.Bars))
	}
	if !strings.Contains(analysis.Breadth.DivergenceAlert, "跌停") {
		t.Fatalf("expected breadth divergence alert for limit-down heavy day, got %q", analysis.Breadth.DivergenceAlert)
	}
}

func TestPlaybookPromptAndParser(t *testing.T) {
	analysis := XueZongMarketAnalysis{
		Symbol:         "000001.SH",
		Name:           "上证指数",
		Role:           "全市场主基准",
		SessionPhase:   "盘后",
		LatestPrice:    3380.5,
		DailyChangePct: 0.45,
		Discipline: DisciplinePlan{
			DominantGroup:      "group1",
			DominantGroupLabel: "第一组",
			HardGuardrail:      "日线极强(+3)保护，禁空",
		},
	}
	prompt, err := BuildXueZongPlaybookPrompt(analysis)
	if err != nil || !strings.Contains(prompt, "学总") || !strings.Contains(prompt, "000001.SH") {
		t.Fatalf("unexpected prompt build result: err=%v len=%d", err, len(prompt))
	}
	sampleJSON := "```json\n" + `{
  "headline": "第一组日线极强保护，回踩15F MA55观察承接",
  "cycle_positioning": "第一组主导，日线+3极强，60F强态运行。",
  "core_conflict": "15F短线超买与日线极强保护的节奏博弈。",
  "breadth_synthesis": "全市场62%红盘，宽度配合良好。",
  "scenarios": [
    {
      "name": "强情景",
      "trigger": "如果15F站稳3385上方",
      "expectation": "则延续主涨段测试3420压力带",
      "confirmation": "60F收盘不破MA20且成交额放大",
      "invalidation": "15F连收4根跌破3365",
      "posture": "顺势持有为主",
      "key_levels": ["3385", "3420"]
    }
  ],
  "execution_rules": ["极强期禁止逆势做空"],
  "data_gaps": ["未含两融数据"]
}` + "\n```"

	pb, err := ParseXueZongPlaybook(sampleJSON, "000001.SH", "上证指数", "test-model", time.Now())
	if err != nil {
		t.Fatalf("ParseXueZongPlaybook failed: %v", err)
	}
	if pb.Headline == "" || len(pb.Scenarios) != 1 || pb.Disclaimer == "" {
		t.Fatalf("unexpected parsed playbook: %+v", pb)
	}
}
