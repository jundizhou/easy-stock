package mobile

import (
	"archive/zip"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type testCallback struct {
	mu            sync.Mutex
	logs          []string
	notifications []string
}

func (c *testCallback) OnNotification(channel, title, body, deepLink string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.notifications = append(c.notifications, channel+"|"+title+"|"+deepLink)
}

func (c *testCallback) OnLog(level, message string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.logs = append(c.logs, level+":"+message)
}

func TestMobileStartHealthSettingsBackupAndStop(t *testing.T) {
	dataDir := t.TempDir()
	cb := &testCallback{}

	cfgJSON, _ := json.Marshal(map[string]any{
		"data_dir":    dataDir,
		"app_version": "2.0.3-android-test",
	})
	rawStart, err := Start(string(cfgJSON), cb)
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer func() {
		if stopErr := Stop(); stopErr != nil {
			t.Fatalf("Stop failed: %v", stopErr)
		}
	}()

	var started startResponse
	if err := json.Unmarshal([]byte(rawStart), &started); err != nil {
		t.Fatalf("unmarshal start response: %v", err)
	}
	if !started.OK || started.Port <= 0 || started.Token == "" || started.Runtime != "eino" {
		t.Fatalf("unexpected start response: %+v", started)
	}

	// Verify /api/health responds over loopback.
	resp, err := http.Get(started.BackendURL + "/api/health")
	if err != nil {
		t.Fatalf("GET /api/health failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 from /api/health, got %d", resp.StatusCode)
	}

	// Verify Android WebViewAssetLoader origin + per-launch token succeeds on /api/v1/settings.
	req, _ := http.NewRequest(http.MethodGet, started.BackendURL+"/api/v1/settings", nil)
	req.Header.Set("X-A-Stock-Token", started.Token)
	req.Header.Set("Origin", "https://appassets.androidplatform.net")
	settingsResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /api/v1/settings failed: %v", err)
	}
	bodyBytes, _ := io.ReadAll(settingsResp.Body)
	settingsResp.Body.Close()
	if settingsResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 from /api/v1/settings, got %d: %s", settingsResp.StatusCode, string(bodyBytes))
	}
	if !strings.Contains(string(bodyBytes), `"agent_runtime":"eino"`) {
		t.Fatalf("expected default mobile runtime to be eino, got: %s", string(bodyBytes))
	}
	if settingsResp.Header.Get("Access-Control-Allow-Origin") != "https://appassets.androidplatform.net" {
		t.Fatalf("expected CORS allow Android WebViewAssetLoader origin, got %q", settingsResp.Header.Get("Access-Control-Allow-Origin"))
	}

	// Verify unauthenticated request is rejected.
	unauthResp, err := http.Get(started.BackendURL + "/api/v1/settings")
	if err != nil {
		t.Fatalf("GET unauth /api/v1/settings failed: %v", err)
	}
	unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", unauthResp.StatusCode)
	}

	// Verify SetMonitorActive toggles cleanly.
	if err := SetMonitorActive(true); err != nil {
		t.Fatalf("SetMonitorActive(true): %v", err)
	}
	var health healthResponse
	_ = json.Unmarshal([]byte(Health()), &health)
	if !health.Running || !health.MonitorActive || health.ActiveRuntime != "eino" {
		t.Fatalf("unexpected health while monitor active: %+v", health)
	}
	if err := SetMonitorActive(false); err != nil {
		t.Fatalf("SetMonitorActive(false): %v", err)
	}

	// Verify ExportBackupZip creates a valid archive without leaking .env.
	backupPath := filepath.Join(t.TempDir(), "easy-stock-backup.zip")
	if err := ExportBackupZip(backupPath); err != nil {
		t.Fatalf("ExportBackupZip failed: %v", err)
	}
	zr, err := zip.OpenReader(backupPath)
	if err != nil {
		t.Fatalf("open backup zip: %v", err)
	}
	defer zr.Close()
	if len(zr.File) == 0 {
		t.Fatal("expected backup zip to contain local databases")
	}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, ".env") {
			t.Fatalf("backup zip must never include secret .env file: %s", f.Name)
		}
	}

	NotifyNetworkChanged()
}
