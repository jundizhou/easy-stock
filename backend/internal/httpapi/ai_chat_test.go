package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"easy-stock/backend/internal/agent"
	"easy-stock/backend/internal/foundation"
	"easy-stock/backend/internal/methodology"
	"github.com/gorilla/websocket"
)

func TestAIChatRelaysHermesJSONRPCOverWebSocket(t *testing.T) {
	gateway := &fakeAgentGateway{status: agent.Status{Available: true, Configured: true, APIKeyConfigured: true}}
	httpServer := httptest.NewServer(NewServer(Config{AgentGateway: gateway}))
	defer httpServer.Close()

	wsURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/api/v1/ai/ws"
	connection, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial websocket: %v", err)
	}
	defer connection.Close()

	readFrame := func() map[string]any {
		_, payload, readErr := connection.ReadMessage()
		if readErr != nil {
			t.Fatalf("read websocket frame: %v", readErr)
		}
		var frame map[string]any
		if json.Unmarshal(payload, &frame) != nil {
			t.Fatalf("invalid frame: %s", payload)
		}
		return frame
	}
	if frame := readFrame(); frame["method"] != "event" {
		t.Fatalf("first frame = %+v, want gateway.ready event", frame)
	}
	if err := connection.WriteJSON(map[string]any{"jsonrpc": "2.0", "id": "1", "method": "session.create", "params": map[string]any{"cwd": t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	if frame := readFrame(); frame["id"] != "1" {
		t.Fatalf("session response = %+v", frame)
	}
	if err := connection.WriteJSON(map[string]any{"jsonrpc": "2.0", "id": "2", "method": "prompt.submit", "params": map[string]any{"session_id": "live-1", "text": "你好"}}); err != nil {
		t.Fatal(err)
	}
	_ = readFrame()
	complete := readFrame()
	params, _ := complete["params"].(map[string]any)
	if params["type"] != "message.complete" {
		t.Fatalf("complete frame = %+v", complete)
	}
}

func TestEnrichHermesPromptInjectsMatchingMasteryContext(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tree" {
			fmt.Fprint(w, `{"sha":"commit-ai","truncated":false,"tree":[{"path":"游资心法/92科比/深度研读报告.md","type":"blob"}]}`)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/raw/") {
			fmt.Fprint(w, "# 92科比深度研读报告\n\n## 首板\n首板交易需要结合赚钱效应和次日预期。")
			return
		}
		http.NotFound(w, r)
	}))
	defer upstream.Close()
	library := methodology.NewLibrary(methodology.Config{
		CacheDir:        filepath.Join(t.TempDir(), "cache"),
		HermesHome:      filepath.Join(t.TempDir(), "hermes"),
		TreeURL:         upstream.URL + "/tree",
		RawBaseURL:      upstream.URL + "/raw/",
		RefreshInterval: time.Hour,
		DisableBuiltin:  true,
	})
	if _, err := library.Snapshot(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	server := &Server{masteryLibrary: library}
	payload := []byte(`{"jsonrpc":"2.0","id":"2","method":"prompt.submit","params":{"session_id":"s1","text":"92科比怎么看首板？"}}`)
	enriched := server.enrichHermesPrompt(context.Background(), payload)
	if !strings.Contains(string(enriched), "本地游资心法知识库") || !strings.Contains(string(enriched), "首板交易需要结合赚钱效应") || !strings.Contains(string(enriched), "92科比怎么看首板") {
		t.Fatalf("prompt was not enriched: %s", enriched)
	}
}

func TestAIChatRequiresAvailableHermesRuntime(t *testing.T) {
	server := NewServer(Config{AgentGateway: &fakeAgentGateway{status: agent.Status{Message: "Hermes 运行时不可用"}}})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/ai/ws", nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "Hermes") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAIChatRejectsInvalidPermissionMode(t *testing.T) {
	gateway := &fakeAgentGateway{status: agent.Status{Available: true, Configured: true, APIKeyConfigured: true}}
	httpServer := httptest.NewServer(NewServer(Config{AgentGateway: gateway}))
	defer httpServer.Close()

	wsURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/api/v1/ai/ws"
	connection, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial websocket: %v", err)
	}
	defer connection.Close()

	readFrame := func() map[string]any {
		_, payload, readErr := connection.ReadMessage()
		if readErr != nil {
			t.Fatalf("read websocket frame: %v", readErr)
		}
		var frame map[string]any
		if json.Unmarshal(payload, &frame) != nil {
			t.Fatalf("invalid frame: %s", payload)
		}
		return frame
	}
	_ = readFrame() // gateway.ready

	if err := connection.WriteJSON(map[string]any{
		"jsonrpc": "2.0",
		"id":      "bad-perm",
		"method":  "session.create",
		"params":  map[string]any{"permission_mode": "root"},
	}); err != nil {
		t.Fatal(err)
	}
	errResp := readFrame()
	if errResp["id"] != "bad-perm" {
		t.Fatalf("expected bad-perm response, got %+v", errResp)
	}
	rpcErr, _ := errResp["error"].(map[string]any)
	if rpcErr == nil || rpcErr["code"] != float64(-32602) {
		t.Fatalf("expected -32602 error, got %+v", errResp)
	}

	// Valid session.create still succeeds on the same connection.
	if err := connection.WriteJSON(map[string]any{
		"jsonrpc": "2.0",
		"id":      "ok-perm",
		"method":  "session.create",
		"params":  map[string]any{"permission_mode": agent.PermissionModeFullAccess},
	}); err != nil {
		t.Fatal(err)
	}
	okResp := readFrame()
	if okResp["id"] != "ok-perm" || okResp["error"] != nil {
		t.Fatalf("expected valid session.create after rejected frame, got %+v", okResp)
	}
}

type fakeChatStockDirectory struct {
	entries []foundation.StockCatalogEntry
}

func (f fakeChatStockDirectory) StockCatalog(context.Context) ([]foundation.StockCatalogEntry, error) {
	return f.entries, nil
}

type fakeChatRealtimeProvider struct {
	quotes map[string]foundation.Quote
}

func (f fakeChatRealtimeProvider) Realtime(_ context.Context, symbols []string) ([]foundation.Quote, error) {
	out := make([]foundation.Quote, 0, len(symbols))
	for _, s := range symbols {
		if q, ok := f.quotes[s]; ok {
			out = append(out, q)
		}
	}
	return out, nil
}

type fakeChatKLineProvider struct {
	lines map[string][]foundation.KLine
}

func (f fakeChatKLineProvider) KLine(_ context.Context, symbol, _ string, _ int) ([]foundation.KLine, error) {
	return f.lines[symbol], nil
}

func TestEnrichHermesPromptInjectsLocalStockSnapshotWithoutFalsePositives(t *testing.T) {
	now := time.Date(2026, 12, 27, 15, 0, 0, 0, foundation.AStockLocation)
	bars := make([]foundation.KLine, 25)
	for i := range bars {
		closePrice := 80.0 + float64(i)*0.5
		bars[i] = foundation.KLine{
			Symbol: "688220.SH",
			Time:   now.AddDate(0, 0, -(len(bars) - 1 - i)),
			Open:   closePrice - 0.5,
			High:   closePrice + 1.0,
			Low:    closePrice - 1.0,
			Close:  closePrice,
			Amount: 6e8,
		}
	}
	server := &Server{
		stockDirectory: fakeChatStockDirectory{entries: []foundation.StockCatalogEntry{
			{BoardStock: foundation.BoardStock{Symbol: "688220.SH", Name: "翱捷科技"}},
			{BoardStock: foundation.BoardStock{Symbol: "000001.SZ", Name: "平安银行"}},
			{BoardStock: foundation.BoardStock{Symbol: "600000.SH", Name: "平安"}},
		}},
		stockDirectories: newStockDirectoryCache(time.Hour),
		realtimeProvider: fakeChatRealtimeProvider{quotes: map[string]foundation.Quote{
			"688220.SH": {Symbol: "688220.SH", Name: "翱捷科技", Price: 92.0, ChangePercent: 3.15, Amount: 8.5e8, TradeTime: now},
		}},
		kLinePrimary: fakeChatKLineProvider{lines: map[string][]foundation.KLine{
			"688220.SH": bars,
		}},
	}

	var statusMessages []string
	payload := []byte(`{"jsonrpc":"2.0","id":"2","method":"prompt.submit","params":{"session_id":"s1","text":"帮我分析一下翱捷科技这只股票"}}`)
	enriched := server.enrichHermesPromptWithStatus(context.Background(), payload, func(text string) {
		statusMessages = append(statusMessages, text)
	})
	text := string(enriched)
	if !strings.Contains(text, "本机实时个股事实快照") || !strings.Contains(text, "688220.SH") || !strings.Contains(text, "92") {
		t.Fatalf("expected stock snapshot injected, got: %s", text)
	}
	if len(statusMessages) != 1 || !strings.Contains(statusMessages[0], "翱捷科技") {
		t.Fatalf("expected status update for stock lookup, got: %+v", statusMessages)
	}

	// Casual sentence mentioning a 2-char name without stock intent must not trigger lookup.
	casual := []byte(`{"jsonrpc":"2.0","id":"3","method":"prompt.submit","params":{"session_id":"s1","text":"祝你一路平安顺利"}}`)
	casualOut := string(server.enrichHermesPromptWithStatus(context.Background(), casual, nil))
	if strings.Contains(casualOut, "本机实时个股事实快照") {
		t.Fatalf("unexpected false-positive stock snapshot on casual prompt: %s", casualOut)
	}
}
