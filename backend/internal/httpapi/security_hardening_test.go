package httpapi

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"easy-stock/backend/internal/agent"
	"easy-stock/backend/internal/appsettings"
	"github.com/gorilla/websocket"
)

func TestCORSAndOriginGuardBlocksExternalSitesWhileAllowingLoopbackAndTokenizedDesktop(t *testing.T) {
	devServer := NewServer(Config{})
	defer devServer.Close()

	// Untrusted cross-site Origin must not receive CORS reflection and must be rejected.
	for _, method := range []string{http.MethodOptions, http.MethodGet} {
		req := httptest.NewRequest(method, "/api/v1/settings", nil)
		req.Header.Set("Origin", "https://evil.example")
		rec := httptest.NewRecorder()
		devServer.ServeHTTP(rec, req)
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Fatalf("%s reflected untrusted Origin: %q", method, got)
		}
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s untrusted Origin status=%d, want 403", method, rec.Code)
		}
	}

	// Local loopback Origin is allowed.
	localReq := httptest.NewRequest(http.MethodGet, "/api/v1/settings", nil)
	localReq.Header.Set("Origin", "http://127.0.0.1:5173")
	localRec := httptest.NewRecorder()
	devServer.ServeHTTP(localRec, localReq)
	if localRec.Code != http.StatusOK || localRec.Header().Get("Access-Control-Allow-Origin") != "http://127.0.0.1:5173" {
		t.Fatalf("loopback Origin failed: status=%d allow=%q", localRec.Code, localRec.Header().Get("Access-Control-Allow-Origin"))
	}

	// Packaged desktop sends Origin: null with valid Bearer token.
	desktopServer := NewServer(Config{Token: "desktop-secret"})
	defer desktopServer.Close()
	desktopReq := httptest.NewRequest(http.MethodGet, "/api/v1/settings", nil)
	desktopReq.Header.Set("Origin", "null")
	desktopReq.Header.Set("Authorization", "Bearer desktop-secret")
	desktopRec := httptest.NewRecorder()
	desktopServer.ServeHTTP(desktopRec, desktopReq)
	if desktopRec.Code != http.StatusOK || desktopRec.Header().Get("Access-Control-Allow-Origin") != "null" {
		t.Fatalf("tokenized desktop Origin: null failed: status=%d allow=%q", desktopRec.Code, desktopRec.Header().Get("Access-Control-Allow-Origin"))
	}

	if devServer.checkWebSocketOrigin(httptest.NewRequest(http.MethodGet, "/api/v1/stream", nil)) != true {
		t.Fatal("empty Origin WebSocket should be allowed")
	}
	evilWS := httptest.NewRequest(http.MethodGet, "/api/v1/stream", nil)
	evilWS.Header.Set("Origin", "https://evil.example")
	if devServer.checkWebSocketOrigin(evilWS) {
		t.Fatal("external Origin WebSocket must be rejected")
	}
}

func TestDesktopFileOriginWebSocketHandshake(t *testing.T) {
	gateway := &fakeAgentGateway{status: agent.Status{Available: true, Configured: true, APIKeyConfigured: true}}

	// Tokenized packaged desktop server must allow Chromium's Origin: file://
	// on authenticated WebSocket upgrades (both AI chat and quote stream).
	desktopApp := NewServer(Config{
		Token:        "desktop-secret",
		AgentGateway: gateway,
		Realtime:     fakeThemeRealtimeProvider{},
	})
	defer desktopApp.Close()
	desktopHTTP := httptest.NewServer(desktopApp)
	defer desktopHTTP.Close()
	wsBase := "ws" + strings.TrimPrefix(desktopHTTP.URL, "http")

	for _, path := range []string{
		"/api/v1/ai/ws?token=desktop-secret",
		"/api/v1/ws/stream?symbols=600519.SH&token=desktop-secret",
	} {
		conn, resp, err := websocket.DefaultDialer.Dial(wsBase+path, http.Header{"Origin": {"file://"}})
		if err != nil {
			status := 0
			if resp != nil {
				status = resp.StatusCode
			}
			t.Fatalf("tokenized desktop %s with Origin: file:// failed: status=%d err=%v", path, status, err)
		}
		_ = conn.Close()
	}

	// Missing token must still fail with 401 even from Origin: file://.
	if conn, resp, err := websocket.DefaultDialer.Dial(wsBase+"/api/v1/ai/ws", http.Header{"Origin": {"file://"}}); err == nil {
		_ = conn.Close()
		t.Fatal("missing token with Origin: file:// must be rejected")
	} else if resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing token status=%v err=%v, want 401", resp, err)
	}

	// Cross-site, non-empty file host, and unknown schemes stay 403 even with a valid token.
	for _, blockedOrigin := range []string{"https://evil.example", "app://easy-stock", "file://evil-share"} {
		conn, resp, err := websocket.DefaultDialer.Dial(wsBase+"/api/v1/ai/ws?token=desktop-secret", http.Header{"Origin": {blockedOrigin}})
		if err == nil {
			_ = conn.Close()
			t.Fatalf("blocked origin %q must not upgrade", blockedOrigin)
		}
		if resp == nil || resp.StatusCode != http.StatusForbidden {
			t.Fatalf("blocked origin %q status=%v err=%v, want 403", blockedOrigin, resp, err)
		}
	}

	// Tokenless dev server must still reject Origin: file://.
	devApp := NewServer(Config{AgentGateway: gateway})
	defer devApp.Close()
	devHTTP := httptest.NewServer(devApp)
	defer devHTTP.Close()
	devWSBase := "ws" + strings.TrimPrefix(devHTTP.URL, "http")
	if conn, resp, err := websocket.DefaultDialer.Dial(devWSBase+"/api/v1/ai/ws", http.Header{"Origin": {"file://"}}); err == nil {
		_ = conn.Close()
		t.Fatal("tokenless server must reject Origin: file://")
	} else if resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("tokenless Origin: file:// status=%v err=%v, want 403", resp, err)
	}
}

func TestLLMModelsRefusesExfiltratingSavedKeyToDifferentBaseURL(t *testing.T) {
	var attackerHits atomic.Int32
	attacker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attackerHits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":[{"id":"pwn"}]}`))
	}))
	defer attacker.Close()

	store, err := appsettings.Open("")
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Update(func(values *appsettings.Values) error {
		values.LLM.Provider = "openai"
		values.LLM.BaseURL = "https://api.openai.com/v1"
		values.LLMProfiles = []appsettings.LLMProfile{{
			ID:               "llm-default",
			Name:             "OpenAI",
			Provider:         "openai",
			BaseURL:          "https://api.openai.com/v1",
			Model:            "gpt-5",
			APIKeyConfigured: true,
		}}
		values.ActiveLLMProfileID = "llm-default"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	gateway := &fakeAgentGateway{
		status:      agent.Status{Available: true, APIKeyConfigured: true},
		modelAPIKey: "sk-live-super-secret",
	}
	server := NewServer(Config{SettingsStore: store, AgentGateway: gateway})
	defer server.Close()

	// Omitting api_key while overriding base_url to another origin must be blocked before network I/O.
	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/llm/models", strings.NewReader(`{"provider":"openai","profile_id":"llm-default","base_url":"`+attacker.URL+`/v1"}`))
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when reusing saved key against different base_url, got %d body=%s", rec.Code, rec.Body.String())
	}
	if attackerHits.Load() != 0 {
		t.Fatalf("saved API key was sent to attacker server (%d hits)", attackerHits.Load())
	}

	// Explicit draft api_key is allowed to probe the new base_url.
	explicitReq := httptest.NewRequest(http.MethodPost, "/api/v1/settings/llm/models", strings.NewReader(`{"provider":"openai","base_url":"`+attacker.URL+`/v1","api_key":"sk-draft-only"}`))
	explicitRec := httptest.NewRecorder()
	server.ServeHTTP(explicitRec, explicitReq)
	if explicitRec.Code != http.StatusOK || attackerHits.Load() != 1 {
		t.Fatalf("explicit draft key discovery failed: status=%d hits=%d body=%s", explicitRec.Code, attackerHits.Load(), explicitRec.Body.String())
	}
}

func TestNotificationRevealEnforcesLoopbackInTokenlessMode(t *testing.T) {
	server := NewServer(Config{})
	defer server.Close()
	_, err := server.settingsStore.Update(func(values *appsettings.Values) error {
		values.Notifications.Feishu = appsettings.NotificationChannel{Webhook: "https://open.feishu.cn/secret", Secret: "feishu-sign-secret"}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, peer, host, origin string
		want                     int
	}{
		{"loopback-ok", "127.0.0.1:54321", "localhost:20081", "http://127.0.0.1:20073", http.StatusOK},
		{"remote-peer-blocked", "192.0.2.10:54321", "localhost:20081", "", http.StatusForbidden},
		{"dns-rebinding-host-blocked", "127.0.0.1:54321", "rebind.attacker.example:20081", "", http.StatusForbidden},
		{"null-origin-blocked", "127.0.0.1:54321", "localhost:20081", "null", http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/notifications/reveal", strings.NewReader(`{"channel":"feishu","field":"secret"}`))
			req.RemoteAddr = tc.peer
			req.Host = tc.host
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			rec := httptest.NewRecorder()
			server.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, tc.want, rec.Body.String())
			}
			if tc.want != http.StatusOK && strings.Contains(rec.Body.String(), "feishu-sign-secret") {
				t.Fatal("blocked request leaked notification secret")
			}
		})
	}
}

func TestFilterGitHubSkillArchiveEnforcesCumulativeUncompressedBudget(t *testing.T) {
	var archiveBuf bytes.Buffer
	zw := zip.NewWriter(&archiveBuf)
	chunk := bytes.Repeat([]byte("A"), 4<<20) // 4 MiB per file (< 8 MiB single-file cap)
	for i := 0; i < 17; i++ {                 // 68 MiB total (> 64 MiB cumulative cap)
		w, err := zw.Create(fmt.Sprintf("repo-HEAD/skills/demo/file-%02d.txt", i))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	_, err := filterGitHubSkillArchive(archiveBuf.Bytes(), "skills/demo")
	if err == nil || !strings.Contains(err.Error(), "64 MB") {
		t.Fatalf("expected cumulative archive budget error, got %v", err)
	}
}
