package eastmoney

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestIntradayTrendsParsesMultiDayAndCaches(t *testing.T) {
	var hits int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		if r.URL.Path != "/api/qt/stock/trends2/get" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("secid") != "1.600519" {
			t.Errorf("unexpected secid %q", r.URL.Query().Get("secid"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"rc": 0,
			"data": {
				"code": "600519",
				"name": "贵州茅台",
				"preClose": 1500.0,
				"prePrice": 1520.0,
				"trends": [
					"2026-12-25 09:30,1505.0,1510.0,1512.0,1504.0,1000,151000000,1508.0",
					"2026-12-25 15:00,1518.0,1520.0,1521.0,1517.0,900,136800000,1515.0",
					"2026-12-28 09:30,1525.0,1535.2,1536.0,1524.0,1200,184224000,1530.0",
					"2026-12-28 09:31,1535.2,1550.4,1551.0,1535.0,1500,232560000,1540.0"
				]
			}
		}`))
	}))
	defer server.Close()

	client := NewClient(WithQuoteBaseURL(server.URL))
	series, err := client.IntradayTrends(context.Background(), "600519.SH", 5)
	if err != nil {
		t.Fatalf("IntradayTrends failed: %v", err)
	}
	if series.Symbol != "600519.SH" || series.Name != "贵州茅台" || series.InstrumentType != "stock" {
		t.Fatalf("unexpected header: %+v", series)
	}
	if len(series.Days) != 2 {
		t.Fatalf("expected 2 trading days, got %d", len(series.Days))
	}
	today := series.Days[1]
	if today.TradeDate != "2026-12-28" || today.PreClose != 1520.0 {
		t.Fatalf("unexpected today metadata: %+v", today)
	}
	if len(today.Points) != 2 {
		t.Fatalf("expected 2 today points, got %d", len(today.Points))
	}
	// (1550.4 / 1520.0 - 1) * 100 = +2.00%
	if today.Points[1].ChangePercent < 1.99 || today.Points[1].ChangePercent > 2.01 {
		t.Fatalf("unexpected change percent: %.4f", today.Points[1].ChangePercent)
	}

	// Second call within TTL must hit in-memory cache.
	if _, err := client.IntradayTrends(context.Background(), "600519.SH", 5); err != nil {
		t.Fatalf("cached IntradayTrends failed: %v", err)
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("expected 1 upstream hit due to cache, got %d", got)
	}
}

func TestParseIntradayTrendDaysPrefersPrevDayCloseWhenPrePriceRepeatsDayZero(t *testing.T) {
	days := parseIntradayTrendDays([]string{
		"2026-12-25 09:30,10.0,10.5,10.6,10.0,100,1050,10.3",
		"2026-12-25 15:00,11.8,12.0,12.0,11.7,100,1200,11.2",
		"2026-12-28 09:30,12.1,12.12,12.15,12.05,100,1212,12.1",
	}, 10.0, 10.0)
	if len(days) != 2 {
		t.Fatalf("expected 2 days, got %d", len(days))
	}
	if days[1].PreClose != 12.0 {
		t.Fatalf("expected today preClose=12.0 from previous day's close, got %.2f", days[1].PreClose)
	}
	if days[1].Points[0].ChangePercent < 0.99 || days[1].Points[0].ChangePercent > 1.01 {
		t.Fatalf("expected +1.00%% change, got %.4f%%", days[1].Points[0].ChangePercent)
	}
}
