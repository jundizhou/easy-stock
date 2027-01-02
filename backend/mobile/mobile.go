// Package mobile exposes a gomobile-compatible embedded entrypoint for the
// easy-stock Go backend so Android (via gomobile bind / libeasystock.so) can
// host the full local SQLite + market data + CloudWeGo Eino AI server in-process.
package mobile

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"easy-stock/backend/internal/agent"
	"easy-stock/backend/internal/httpapi"
	"easy-stock/backend/internal/methodology"
	"easy-stock/backend/internal/notification"
	"easy-stock/backend/internal/runtimelog"
)

// HostCallback is implemented by the Android Kotlin host to receive native
// push alerts (monitor triggers, AI report completion, nightly reviews) and
// structured runtime logs without polling.
type HostCallback interface {
	OnNotification(channel, title, body, deepLink string)
	OnLog(level, message string)
}

type startConfig struct {
	DataDir                     string `json:"data_dir"`
	Addr                        string `json:"addr"`
	Token                       string `json:"token"`
	AppVersion                  string `json:"app_version"`
	DefaultRuntime              string `json:"default_runtime"`
	EnableContinuousSchedulers  bool   `json:"enable_continuous_schedulers"`
	EastmoneyPush2BridgeURL     string `json:"eastmoney_push2_bridge_url"`
	EastmoneyPush2BridgeToken   string `json:"eastmoney_push2_bridge_token"`
	EastmoneySessionBridgeURL   string `json:"eastmoney_session_bridge_url"`
	EastmoneySessionBridgeToken string `json:"eastmoney_session_bridge_token"`
	XueqiuBridgeURL             string `json:"xueqiu_bridge_url"`
	XueqiuBridgeToken           string `json:"xueqiu_bridge_token"`
	TaogubaBridgeURL            string `json:"taoguba_bridge_url"`
	TaogubaBridgeToken          string `json:"taoguba_bridge_token"`
	XBridgeURL                  string `json:"x_bridge_url"`
	XBridgeToken                string `json:"x_bridge_token"`
}

type startResponse struct {
	OK         bool   `json:"ok"`
	BackendURL string `json:"backend_url"`
	Port       int    `json:"port"`
	Token      string `json:"token"`
	Runtime    string `json:"runtime"`
}

type healthResponse struct {
	Running       bool   `json:"running"`
	BackendURL    string `json:"backend_url,omitempty"`
	Port          int    `json:"port,omitempty"`
	MonitorActive bool   `json:"monitor_active"`
	ActiveRuntime string `json:"active_runtime,omitempty"`
	DataDir       string `json:"data_dir,omitempty"`
}

type engineInstance struct {
	dataDir        string
	backendURL     string
	port           int
	token          string
	server         *httpapi.Server
	httpServer     *http.Server
	agentService   *agent.Service
	logCloser      io.Closer
	rootCtx        context.Context
	rootCancel     context.CancelFunc
	monitorCancel  context.CancelFunc
	monitorActive  bool
	callback       HostCallback
}

var (
	engineMu sync.Mutex
	active   *engineInstance
)

// Start initializes and launches the embedded Go HTTP/WebSocket server on
// loopback. Calling Start while already running returns the existing endpoint.
func Start(configJSON string, callback HostCallback) (string, error) {
	engineMu.Lock()
	defer engineMu.Unlock()

	if active != nil {
		return marshalJSON(startResponse{
			OK:         true,
			BackendURL: active.backendURL,
			Port:       active.port,
			Token:      active.token,
			Runtime:    active.agentService.ActiveRuntime(),
		})
	}

	var cfg startConfig
	if strings.TrimSpace(configJSON) != "" {
		if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
			return "", fmt.Errorf("解析移动端启动配置失败: %w", err)
		}
	}
	dataDir := strings.TrimSpace(cfg.DataDir)
	if dataDir == "" {
		return "", errors.New("data_dir 不能为空")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return "", fmt.Errorf("初始化应用数据目录失败: %w", err)
	}
	// Android denies unprivileged apps write access to /data/local/tmp, which Go's
	// os.TempDir() falls back to when TMPDIR is unset. Route all os.MkdirTemp /
	// os.CreateTemp calls into the app's private writable tmp directory.
	tmpDir := filepath.Join(dataDir, "tmp")
	if err := os.MkdirAll(tmpDir, 0o700); err == nil {
		_ = os.Setenv("TMPDIR", tmpDir)
	}

	addr := strings.TrimSpace(cfg.Addr)
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	token := strings.TrimSpace(cfg.Token)
	if token == "" {
		token = generateToken()
	}
	defaultRuntime := strings.TrimSpace(cfg.DefaultRuntime)
	if defaultRuntime == "" {
		defaultRuntime = agent.Eino
	}

	applyBridgeEnv(cfg)

	logDir := filepath.Join(dataDir, "logs")
	var logCloser io.Closer
	logger := log.Default()
	if configuredLogger, closer, err := runtimelog.ConfigureStandard(logDir, "backend-mobile"); err == nil {
		logger = configuredLogger
		logCloser = closer
		logger.Printf("level=info event=runtime_start component=backend-mobile version=%q runtime=%q", cfg.AppVersion, defaultRuntime)
	}

	hermesHome := filepath.Join(dataDir, "hermes-home")
	codexHome := filepath.Join(dataDir, "codex-home")
	einoHome := filepath.Join(dataDir, "eino-sessions")
	masteryDir := filepath.Join(dataDir, "trading-mastery")
	for _, dir := range []string{hermesHome, einoHome, masteryDir} {
		_ = os.MkdirAll(dir, 0o700)
	}

	agentService := agent.NewService(agent.ServiceConfig{
		Hermes: agent.HermesConfig{
			Home:    hermesHome,
			WorkDir: dataDir,
		},
		Codex: agent.CodexConfig{
			Home:    codexHome,
			WorkDir: filepath.Join(codexHome, "workspace"),
		},
		Eino: agent.EinoConfig{
			Home: einoHome,
		},
		DefaultRuntime: defaultRuntime,
	})

	masteryLibrary := methodology.NewLibrary(methodology.Config{
		CacheDir:   masteryDir,
		HermesHome: hermesHome,
	})

	server := httpapi.NewServer(httpapi.Config{
		MonitorDBPath:          filepath.Join(dataDir, "monitor.db"),
		Token:                  token,
		ReviewDBPath:           filepath.Join(dataDir, "reviews.db"),
		PortfolioDBPath:        filepath.Join(dataDir, "portfolio-inspections.db"),
		StockResearchDBPath:    filepath.Join(dataDir, "stock-research.db"),
		MarketEmotionDBPath:    filepath.Join(dataDir, "market-emotion.db"),
		ThemeRadarDBPath:       filepath.Join(dataDir, "theme-radar.db"),
		ThemeLibraryDBPath:     filepath.Join(dataDir, "theme-library.db"),
		SectorFlowSampleDBPath: filepath.Join(dataDir, "sector-flow-samples.db"),
		SettingsPath:           filepath.Join(dataDir, "settings.json"),
		AgentGateway:           agentService,
		MasteryLibrary:         masteryLibrary,
		Logger:                 logger,
		StrictPersistence:      true,
		OnLocalNotification: func(evt notification.Event) {
			if callback == nil {
				return
			}
			body := strings.TrimSpace(evt.Message.Text)
			if len([]rune(body)) > 240 {
				body = string([]rune(body)[:240]) + "…"
			}
			callback.OnNotification(evt.Kind, strings.TrimSpace(evt.Message.Title), body, deepLinkForNotification(evt.Kind))
		},
	})
	if err := server.StartupError(); err != nil {
		if logCloser != nil {
			_ = logCloser.Close()
		}
		return "", fmt.Errorf("移动端数据库初始化失败: %w", err)
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		_ = server.Close()
		if logCloser != nil {
			_ = logCloser.Close()
		}
		return "", fmt.Errorf("监听本机端口失败: %w", err)
	}
	tcpAddr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		_ = listener.Close()
		_ = server.Close()
		if logCloser != nil {
			_ = logCloser.Close()
		}
		return "", errors.New("无法解析本机监听端口")
	}

	rootCtx, rootCancel := context.WithCancel(context.Background())
	httpServer := &http.Server{Handler: server}
	go func() {
		if serveErr := httpServer.Serve(listener); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			if callback != nil {
				callback.OnLog("error", "embedded http server exited: "+serveErr.Error())
			}
		}
	}()

	if cfg.EnableContinuousSchedulers {
		go server.RunReviewScheduler(rootCtx)
		go server.RunDailySummaryScheduler(rootCtx)
		go server.RunMarketEmotionScheduler(rootCtx)
		go server.RunSectorFlowSampler(rootCtx)
		go server.RunMasteryScheduler(rootCtx)
		go server.RunPortfolioScheduler(rootCtx)
		go server.RunCockpitPatrol(rootCtx)
		go server.RunThemeLibraryDailyRefresh(rootCtx)
	}

	backendURL := fmt.Sprintf("http://127.0.0.1:%d", tcpAddr.Port)
	active = &engineInstance{
		dataDir:      dataDir,
		backendURL:   backendURL,
		port:         tcpAddr.Port,
		token:        token,
		server:       server,
		httpServer:   httpServer,
		agentService: agentService,
		logCloser:    logCloser,
		rootCtx:      rootCtx,
		rootCancel:   rootCancel,
		callback:     callback,
	}
	if callback != nil {
		callback.OnLog("info", fmt.Sprintf("easy-stock mobile backend listening on %s (runtime=%s)", backendURL, agentService.ActiveRuntime()))
	}
	return marshalJSON(startResponse{
		OK:         true,
		BackendURL: backendURL,
		Port:       tcpAddr.Port,
		Token:      token,
		Runtime:    agentService.ActiveRuntime(),
	})
}

// Stop gracefully shuts down the embedded HTTP server, stops active monitors,
// and closes all SQLite databases cleanly.
func Stop() error {
	engineMu.Lock()
	inst := active
	active = nil
	engineMu.Unlock()
	if inst == nil {
		return nil
	}
	if inst.monitorCancel != nil {
		inst.monitorCancel()
	}
	inst.rootCancel()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = inst.httpServer.Shutdown(ctx)
	err := inst.server.Close()
	if inst.logCloser != nil {
		_ = inst.logCloser.Close()
	}
	return err
}

// Health returns a JSON snapshot of the embedded backend state.
func Health() string {
	engineMu.Lock()
	inst := active
	engineMu.Unlock()
	if inst == nil {
		out, _ := marshalJSON(healthResponse{Running: false})
		return out
	}
	out, _ := marshalJSON(healthResponse{
		Running:       true,
		BackendURL:    inst.backendURL,
		Port:          inst.port,
		MonitorActive: inst.monitorActive,
		ActiveRuntime: inst.agentService.ActiveRuntime(),
		DataDir:       inst.dataDir,
	})
	return out
}

// SetMonitorActive toggles the real-time stock monitor engine on or off.
// Android invokes this from MarketMonitorForegroundService during trading hours.
func SetMonitorActive(enabled bool) error {
	engineMu.Lock()
	defer engineMu.Unlock()
	if active == nil {
		return errors.New("后端引擎尚未启动")
	}
	if enabled {
		if active.monitorActive {
			return nil
		}
		monCtx, monCancel := context.WithCancel(active.rootCtx)
		active.monitorCancel = monCancel
		active.monitorActive = true
		srv := active.server
		go srv.RunMonitorEngine(monCtx)
		return nil
	}
	if active.monitorCancel != nil {
		active.monitorCancel()
		active.monitorCancel = nil
	}
	active.monitorActive = false
	return nil
}

// RunScheduledJob runs one bounded background maintenance job triggered by
// Android WorkManager / AlarmManager (e.g. "mastery-refresh", "review-sync",
// "market-emotion", "theme-library").
func RunScheduledJob(jobName string) (string, error) {
	engineMu.Lock()
	inst := active
	engineMu.Unlock()
	if inst == nil {
		return "", errors.New("后端引擎尚未启动")
	}
	ctx, cancel := context.WithTimeout(inst.rootCtx, 10*time.Minute)
	defer cancel()
	started := time.Now()
	err := inst.server.RunSingleJob(ctx, jobName)
	resp := map[string]any{
		"ok":          err == nil,
		"job":         jobName,
		"duration_ms": time.Since(started).Milliseconds(),
	}
	if err != nil {
		resp["error"] = err.Error()
		raw, _ := marshalJSON(resp)
		return raw, err
	}
	return marshalJSON(resp)
}

// NotifyNetworkChanged drops pooled idle sockets after Wi-Fi / 5G handovers so
// subsequent market quotes and LLM requests reconnect immediately.
func NotifyNetworkChanged() {
	if tr, ok := http.DefaultTransport.(*http.Transport); ok && tr != nil {
		tr.CloseIdleConnections()
	}
}

// ExportBackupZip packages local SQLite databases and settings (excluding secret
// .env files) into a portable archive that can also be opened on desktop.
func ExportBackupZip(destPath string) error {
	engineMu.Lock()
	inst := active
	engineMu.Unlock()
	if inst == nil {
		return errors.New("后端引擎尚未启动")
	}
	destPath = strings.TrimSpace(destPath)
	if destPath == "" {
		return errors.New("备份路径不能为空")
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o700); err != nil {
		return err
	}
	outFile, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer outFile.Close()
	zw := zip.NewWriter(outFile)
	defer zw.Close()

	candidates := []string{
		"settings.json",
		"monitor.db",
		"reviews.db",
		"portfolio-inspections.db",
		"stock-research.db",
		"market-emotion.db",
		"theme-radar.db",
	}
	for _, name := range candidates {
		full := filepath.Join(inst.dataDir, name)
		data, readErr := os.ReadFile(full)
		if readErr != nil {
			continue
		}
		w, createErr := zw.Create(name)
		if createErr != nil {
			return createErr
		}
		if _, writeErr := w.Write(data); writeErr != nil {
			return writeErr
		}
	}
	return nil
}

func applyBridgeEnv(cfg startConfig) {
	setIfNotEmpty := func(key, value string) {
		if strings.TrimSpace(value) != "" {
			_ = os.Setenv(key, strings.TrimSpace(value))
		}
	}
	setIfNotEmpty("A_STOCK_APP_VERSION", cfg.AppVersion)
	setIfNotEmpty("A_STOCK_EASTMONEY_PUSH2_BRIDGE_URL", cfg.EastmoneyPush2BridgeURL)
	setIfNotEmpty("A_STOCK_EASTMONEY_PUSH2_BRIDGE_TOKEN", cfg.EastmoneyPush2BridgeToken)
	setIfNotEmpty("A_STOCK_EASTMONEY_SESSION_BRIDGE_URL", cfg.EastmoneySessionBridgeURL)
	setIfNotEmpty("A_STOCK_EASTMONEY_SESSION_BRIDGE_TOKEN", cfg.EastmoneySessionBridgeToken)
	setIfNotEmpty("A_STOCK_BROWSER_BRIDGE_URL", cfg.XueqiuBridgeURL)
	setIfNotEmpty("A_STOCK_BROWSER_BRIDGE_TOKEN", cfg.XueqiuBridgeToken)
	setIfNotEmpty("A_STOCK_TAOGUBA_BROWSER_BRIDGE_URL", cfg.TaogubaBridgeURL)
	setIfNotEmpty("A_STOCK_TAOGUBA_BROWSER_BRIDGE_TOKEN", cfg.TaogubaBridgeToken)
	setIfNotEmpty("A_STOCK_X_BROWSER_BRIDGE_URL", cfg.XBridgeURL)
	setIfNotEmpty("A_STOCK_X_BROWSER_BRIDGE_TOKEN", cfg.XBridgeToken)
}

func deepLinkForNotification(kind string) string {
	switch kind {
	case "monitor_alert":
		return "easystock://monitor"
	case "stock_research":
		return "easystock://research"
	case "portfolio_inspection":
		return "easystock://portfolio"
	case "daily_review":
		return "easystock://reviews"
	default:
		return "easystock://cockpit"
	}
}

func generateToken() string {
	buf := make([]byte, 24)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func marshalJSON(v any) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
