package duanxianxia

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"easy-stock/backend/internal/foundation"
)

func TestFetchLimitUpPoolDecryptsKaipanlaPayload(t *testing.T) {
	location := time.FixedZone("CST", 8*60*60)
	now := time.Date(2026, 8, 9, 11, 40, 0, 0, location)
	plain := []byte(`{"date":"2026-08-07","list":[["603629","利通电子",10.01,120000000,2,"09:31:02","算力租赁+云计算","6天5板",880000000,9200000000,"回封","4","10:22:08"]]}`)
	encrypted := encryptPoolFixture(t, plain)
	data := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/vendor/stockdata/ztpool.json" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Last-Modified", "Sun, 09 Aug 2026 03:30:20 GMT")
		_, _ = w.Write([]byte(encrypted))
	}))
	defer data.Close()
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/vendor/stockdata/datasource.json" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"data_url": data.URL})
	}))
	defer remote.Close()

	client := NewClient(ClientConfig{BaseURL: remote.URL, Now: func() time.Time { return now }})
	snapshot, err := client.FetchLimitUpPool(context.Background())
	if err != nil {
		t.Fatalf("FetchLimitUpPool: %v", err)
	}
	if snapshot.SourceURL != data.URL+"/vendor/stockdata/ztpool.json" || snapshot.TradeDate != "2026-08-07" || len(snapshot.Events) != 1 {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}
	event := snapshot.Events[0]
	if event.Meta.TradeDate != snapshot.TradeDate || event.Date.Format(time.DateOnly) != snapshot.TradeDate {
		t.Fatalf("unexpected event date: %+v", event)
	}
	if event.Symbol != "603629.SH" || event.Streak != 4 || event.Days != 6 || event.Count != 5 || event.BoardType != "回封" {
		t.Fatalf("unexpected event: %+v", event)
	}
	if len(event.Concepts) != 2 || event.Concepts[0] != "算力租赁" || event.Meta.Source != "duanxianxia:kaipanla-limit-up" {
		t.Fatalf("unexpected concepts/meta: %+v", event)
	}
}

func TestFetchLimitUpPoolPrefersPlainSnapshot(t *testing.T) {
	location := time.FixedZone("CST", 8*60*60)
	now := time.Date(2026, 12, 25, 16, 15, 0, 0, location)
	plain := `{"date":"2026-12-25","count":1,"list":[["603232","格尔软件",10.01,106262677,0,"14:30:12","抗量子密码+AI安全","首板",1658560000,4091530981,"长腿",1,"14:30:12"]]}`
	data := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/vendor/stockdata/plain/ztpool.json" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Last-Modified", "Fri, 25 Dec 2026 07:32:40 GMT")
		_, _ = w.Write([]byte(plain))
	}))
	defer data.Close()
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/vendor/stockdata/datasource.json" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"data_url": data.URL})
	}))
	defer remote.Close()

	client := NewClient(ClientConfig{BaseURL: remote.URL, Now: func() time.Time { return now }})
	snapshot, err := client.FetchLimitUpPool(context.Background())
	if err != nil {
		t.Fatalf("FetchLimitUpPool: %v", err)
	}
	if snapshot.SourceURL != data.URL+"/vendor/stockdata/plain/ztpool.json" || snapshot.TradeDate != "2026-12-25" || len(snapshot.Events) != 1 {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}
	if snapshot.Events[0].Symbol != "603232.SH" || snapshot.Events[0].Streak != 1 || len(snapshot.Events[0].Concepts) != 2 {
		t.Fatalf("unexpected event: %+v", snapshot.Events[0])
	}
}

func TestFetchLimitUpPoolFallsBackToDynamicAPIWhenStaticSnapshots404(t *testing.T) {
	location := time.FixedZone("CST", 8*60*60)
	now := time.Date(2026, 12, 25, 16, 15, 0, 0, location)
	dynamicPayload := `{"count":1,"list":[["600579","中化装备",9.95,80186355,0,"14:13:44","机器人概念+并购重组","首板",1200000000,5100000000,"换手",1,"14:13:44"]]}`
	data := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer data.Close()
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/vendor/stockdata/datasource.json":
			_ = json.NewEncoder(w).Encode(map[string]string{"data_url": data.URL})
		case "/data/getZtPoolData/":
			if r.Method != http.MethodPost {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			_, _ = w.Write([]byte(dynamicPayload))
		default:
			http.NotFound(w, r)
		}
	}))
	defer remote.Close()

	client := NewClient(ClientConfig{BaseURL: remote.URL, Now: func() time.Time { return now }})
	snapshot, err := client.FetchLimitUpPool(context.Background())
	if err != nil {
		t.Fatalf("FetchLimitUpPool fallback: %v", err)
	}
	if snapshot.SourceURL != remote.URL+"/data/getZtPoolData/" || snapshot.TradeDate != "2026-12-25" || len(snapshot.Events) != 1 {
		t.Fatalf("unexpected fallback snapshot: %+v", snapshot)
	}
	if snapshot.Events[0].Symbol != "600579.SH" || snapshot.Events[0].Name != "中化装备" {
		t.Fatalf("unexpected fallback event: %+v", snapshot.Events[0])
	}
}

func TestLimitUpProviderPrefersKaipanlaAndFillsFromEastMoney(t *testing.T) {
	location := time.FixedZone("CST", 8*60*60)
	date := time.Date(2026, 8, 7, 0, 0, 0, 0, location)
	primary := []foundation.LimitUpEvent{{
		Symbol: "603629.SH", Name: "利通电子", Date: date, Streak: 3,
		Concepts: []string{"算力租赁"}, BoardType: "回封",
		Meta: foundation.SourceMeta{Source: "duanxianxia:kaipanla-limit-up"},
	}}
	fallback := []foundation.LimitUpEvent{
		{Symbol: "603629.SH", Name: "利通电子", Date: date, Streak: 2, Price: 18.8, TurnoverRate: 9.6, Industry: "消费电子", Meta: foundation.SourceMeta{Source: "eastmoney:limit-up-pool"}},
		{Symbol: "600001.SH", Name: "东财补位", Date: date, Streak: 1, Meta: foundation.SourceMeta{Source: "eastmoney:limit-up-pool"}},
	}
	merged := mergeLimitUpEvents(primary, fallback, nil)
	if len(merged) != 2 {
		t.Fatalf("merged=%+v", merged)
	}
	if merged[0].Streak != 3 || merged[0].Price != 18.8 || merged[0].TurnoverRate != 9.6 || merged[0].Industry != "消费电子" || merged[0].Meta.Source != "duanxianxia:kaipanla-limit-up" {
		t.Fatalf("primary event was not preserved and hydrated: %+v", merged[0])
	}
	if len(merged[0].Concepts) != 1 || merged[0].Concepts[0] != "算力租赁" || merged[1].Symbol != "600001.SH" {
		t.Fatalf("unexpected merge order/concepts: %+v", merged)
	}
}

func TestApplyKaipanlaThemeLeadersAttributesMatchingTradingDay(t *testing.T) {
	location := time.FixedZone("CST", 8*60*60)
	previousDate := time.Date(2026, 8, 6, 0, 0, 0, 0, location)
	currentDate := time.Date(2026, 8, 7, 0, 0, 0, 0, location)
	events := []foundation.LimitUpEvent{
		{Symbol: "600892.SH", Name: "大晟文化", Date: previousDate, Concepts: []string{"创投", "影视"}},
		{Symbol: "600892.SH", Name: "大晟文化", Date: currentDate, Concepts: []string{"创投"}},
	}
	snapshots := []Snapshot{{
		TradeDate: "2026-08-06",
		Themes: []Theme{{
			Code: "803023", Name: "AI应用", Rank: 3, LeadersLoaded: true,
			Leaders: []Leader{{Rank: 2, Role: "龙二", Symbol: "600892.SH", Name: "大晟文化"}},
		}},
	}}

	result := applyKaipanlaThemeLeaders(events, snapshots)
	previous := result[0]
	if previous.PrimaryTheme != "AI应用" || previous.ThemeSource != kaipanlaThemeLeaderSource || previous.ThemeRank != 3 || previous.ThemeLeaderRole != "龙二" {
		t.Fatalf("Kaipanla theme leader attribution missing: %+v", previous)
	}
	if len(previous.Concepts) == 0 || previous.Concepts[0] != "AI应用" {
		t.Fatalf("authoritative theme was not added to concepts: %+v", previous.Concepts)
	}
	if result[1].PrimaryTheme != "" {
		t.Fatalf("theme attribution leaked across trading days: %+v", result[1])
	}
}

func TestStockThemesReturnsPoolAndLeaderAttributionsSeparately(t *testing.T) {
	store, err := OpenStore("")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	location := time.FixedZone("CST", 8*60*60)
	tradeDate := time.Date(2026, 8, 7, 0, 0, 0, 0, location)
	if err := store.SaveLimitUpSuccess(context.Background(), LimitUpPoolSnapshot{
		ID: "pool", TradeDate: "2026-08-07", FetchedAt: tradeDate.Add(10 * time.Hour),
		Events: []foundation.LimitUpEvent{{
			Symbol: "003032.SZ", Name: "传智教育", Date: tradeDate,
			Concepts: []string{"机器人概念", "职业教育"},
			Meta:     foundation.SourceMeta{Source: "duanxianxia:kaipanla-limit-up"},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveSuccess(context.Background(), Snapshot{
		ID: "themes", TradeDate: "2026-08-07", FetchedAt: tradeDate.Add(10 * time.Hour),
		Themes: []Theme{{
			Name: "机器人概念", Rank: 2, LeadersLoaded: true,
			Leaders: []Leader{{Rank: 2, Role: "龙二", Symbol: "003032.SZ", Name: "传智教育"}},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	now := tradeDate.Add(11 * time.Hour)
	if allowed, _, err := store.TryBegin(context.Background(), now, 5*time.Minute); err != nil || !allowed {
		t.Fatalf("reserve refresh gate: allowed=%v err=%v", allowed, err)
	}
	provider := NewLimitUpProvider(NewService(nil, store, ServiceConfig{Now: func() time.Time { return now }}), nil)
	items, err := provider.StockThemes(context.Background(), "003032.SZ", 40)
	if err != nil {
		t.Fatal(err)
	}
	bySource := map[string]foundation.StockThemeAttribution{}
	for _, item := range items {
		bySource[item.Source] = item
	}
	pool := bySource["duanxianxia:kaipanla-limit-up"]
	leader := bySource[kaipanlaThemeLeaderSource]
	if pool.Theme != "机器人概念" || len(pool.Concepts) != 2 {
		t.Fatalf("pool attribution missing: %+v", items)
	}
	if leader.Theme != "机器人概念" || leader.Role != "龙二" {
		t.Fatalf("leader attribution missing: %+v", items)
	}
}

func encryptPoolFixture(t *testing.T, plain []byte) string {
	t.Helper()
	block, err := aes.NewCipher(poolCipherKey)
	if err != nil {
		t.Fatal(err)
	}
	padding := block.BlockSize() - len(plain)%block.BlockSize()
	padded := append(append([]byte(nil), plain...), make([]byte, padding)...)
	for index := len(padded) - padding; index < len(padded); index++ {
		padded[index] = byte(padding)
	}
	ciphertext := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, poolCipherIV).CryptBlocks(ciphertext, padded)
	return base64.StdEncoding.EncodeToString(ciphertext)
}
