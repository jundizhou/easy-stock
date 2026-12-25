package agent

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"easy-stock/backend/internal/appsettings"
	"gopkg.in/yaml.v3"
)

func TestRuntimeSyncLLMWritesHermesConfigAndKeepsSecretInEnv(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "runtime-manifest.json"), []byte(`{"version":"0.21.3"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	python := filepath.Join(root, "python")
	if err := os.WriteFile(python, []byte("test"), 0o700); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "hermes-home")
	runtime := NewHermesRuntime(HermesConfig{RuntimeRoot: root, Home: home, WorkDir: root, PythonPath: python})
	key := "sk-hermes-private"
	if err := runtime.SyncLLM(appsettings.LLM{Provider: "deepseek", BaseURL: "https://api.deepseek.com", Model: "deepseek-v4-pro", APIMode: "chat_completions"}, &key); err != nil {
		t.Fatal(err)
	}

	configData, err := os.ReadFile(filepath.Join(home, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	configText := string(configData)
	var config map[string]any
	if err := yaml.Unmarshal(configData, &config); err != nil {
		t.Fatalf("invalid Hermes config: %v\n%s", err, configText)
	}
	model, _ := stringMap(config["model"])
	providers, _ := stringMap(config["providers"])
	provider, _ := stringMap(providers[providerSlug])
	if stringValue(model["provider"]) != providerSlug || stringValue(model["default"]) != "deepseek-v4-pro" || stringValue(provider["transport"]) != "chat_completions" || intValue(provider["stale_timeout_seconds"]) != appsettings.DefaultLLMResponseTimeoutSeconds {
		t.Fatalf("unexpected Hermes config:\n%s", configText)
	}
	if timeout, err := readEnvValue(filepath.Join(home, ".env"), staleTimeoutEnvName); err != nil || timeout != strconv.Itoa(appsettings.DefaultLLMResponseTimeoutSeconds) {
		t.Fatalf("initial stale timeout env = %q, %v; want %d", timeout, err, appsettings.DefaultLLMResponseTimeoutSeconds)
	}
	if err := runtime.SyncLLM(appsettings.LLM{Provider: "deepseek", BaseURL: "https://api.deepseek.com", Model: "deepseek-v4-pro", APIMode: "chat_completions", ResponseTimeoutSeconds: 600}, nil); err != nil {
		t.Fatal(err)
	}
	configData, err = os.ReadFile(filepath.Join(home, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	config = map[string]any{}
	if err := yaml.Unmarshal(configData, &config); err != nil {
		t.Fatalf("invalid Hermes config after timeout update: %v", err)
	}
	providers, _ = stringMap(config["providers"])
	provider, _ = stringMap(providers[providerSlug])
	if intValue(provider["stale_timeout_seconds"]) != 600 {
		t.Fatalf("updated stale timeout=%v, want 600", provider["stale_timeout_seconds"])
	}
	if strings.Contains(configText, key) {
		t.Fatal("Hermes config.yaml leaked model API key")
	}
	if !strings.Contains(configText, "内置 Hermes Agent 0.21.3") || !strings.Contains(configText, "不要用 PATH 中的全局") {
		t.Fatalf("Hermes config missing embedded runtime version guidance:\n%s", configText)
	}
	if storedKey, err := runtime.ModelAPIKey(); err != nil || storedKey != key {
		t.Fatalf("ModelAPIKey() = %q, %v; want saved key", storedKey, err)
	}
	if timeout, err := readEnvValue(filepath.Join(home, ".env"), staleTimeoutEnvName); err != nil || timeout != "600" {
		t.Fatalf("updated stale timeout env = %q, %v; want 600", timeout, err)
	}
	envData, err := os.ReadFile(filepath.Join(home, ".env"))
	if err != nil || !strings.Contains(string(envData), key) {
		t.Fatalf("Hermes .env missing key: err=%v data=%s", err, envData)
	}
	status := runtime.Status()
	if !status.Available || !status.Configured || !status.APIKeyConfigured {
		t.Fatalf("unexpected runtime status: %+v", status)
	}
}

func TestEmbeddedModelResponseErrorMapsProviderFailures(t *testing.T) {
	tests := []struct {
		content string
		want    string
	}{
		{content: "HTTP 401: Invalid API key", want: "更新 API Key"},
		{content: `{"code":"INVALID_API_KEY","message":"Invalid API key"}`, want: "更新 API Key"},
		{content: "HTTP 403: access denied", want: "模型权限"},
		{content: "HTTP 429: rate limit exceeded", want: "额度"},
		{content: "API call failed after 3 retries: All credentials are cooling down", want: "额度"},
		{content: `{"error":{"code":"model_not_found","message":"unknown provider for model gpt-5.6-sol"}}`, want: "模型不可用"},
		{content: "API call failed after 3 retries: HTTP 503: auth_unavailable: no auth available", want: "授权已失效"},
		{content: "API call failed after 3 retries: HTTP 502", want: "上游模型调用失败"},
		{content: "Custom returned a server error on all 4 attempts — it looks temporarily unavailable. Wait a minute and send /retry, or switch models with /model. To avoid this in future, add a backup provider with `hermes fallback add`.\n\nProvider said: HTTP 502 Bad Gateway", want: "模型临时连接失败"},
		{content: "Custom rejected your API key, so the model can't be reached. Update it in Settings → Providers, or run `hermes setup` in a terminal.", want: "更新 API Key"},
		{content: "Model 'gpt-5.6-sol' isn't available on Custom. Pick a different model with /model (or `hermes model` in a terminal).", want: "模型不可用"},
	}
	for _, test := range tests {
		err := embeddedModelResponseError(test.content)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Fatalf("embeddedModelResponseError(%q) = %v, want %q", test.content, err, test.want)
		}
	}
	if err := messageCompleteProtocolError(rpcFrame{Params: map[string]any{"status": "error", "failure_reason": "server_error", "error": "upstream 502"}}); !errors.Is(err, ErrModelTransport) {
		t.Fatalf("expected structured protocol server_error mapped to ErrModelTransport, got %v", err)
	}
	if err := messageCompleteProtocolError(rpcFrame{Params: map[string]any{"failure_reason": "rate_limit"}}); err == nil || !strings.Contains(err.Error(), "额度") {
		t.Fatalf("expected structured protocol rate_limit error, got %v", err)
	}
	if err := embeddedModelResponseError(`{"core_view":"正常观点"}`); err != nil {
		t.Fatalf("valid model content was rejected: %v", err)
	}
	for _, validContent := range []string{
		`{"executive_summary":"US inflation is cooling down."}`,
		`{"core_view":"海外云厂商曾出现 HTTP 429 rate limit exceeded 与 model not found 报错，当前板块热度正在 cooling down"}`,
		`{"error":null,"core_view":"正常返回且附带空 error 字段"}`,
		"板块情绪正在 cooling down，虽然昨日某海外服务曾出现 HTTP 429 rate limit exceeded 的新闻，但与当前 A 股主线无关。",
	} {
		if err := embeddedModelResponseError(validContent); err != nil {
			t.Fatalf("business content %q was misclassified as provider error: %v", validContent, err)
		}
	}
}

func TestRuntimeAgentSettingsPreservesSecretsAndModelConfig(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	skillDir := filepath.Join(home, "skills", "trading", "test-skill")
	if err := os.MkdirAll(skillDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: test-skill\ndescription: test description\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runtime := NewHermesRuntime(HermesConfig{Home: home, WorkDir: root, PythonPath: filepath.Join(root, "python")})
	key := "model-secret"
	if err := runtime.SyncLLM(appsettings.LLM{Provider: "openai", BaseURL: "https://api.openai.com/v1", Model: "gpt-5.5"}, &key); err != nil {
		t.Fatal(err)
	}
	config, err := runtime.readConfigMap()
	if err != nil {
		t.Fatal(err)
	}
	skills, _ := stringMap(config["skills"])
	skills["disabled"] = []string{"missing-local-skill"}
	config["skills"] = skills
	config["mcp_servers"] = map[string]any{"github": map[string]any{
		"enabled": true, "command": "npx", "args": []string{"-y", "server"},
		"env": map[string]string{"TOKEN": "mcp-secret"}, "keepalive_interval": 15,
	}}
	if err := runtime.writeConfigMap(config); err != nil {
		t.Fatal(err)
	}
	view, err := runtime.AgentSettings()
	if err != nil {
		t.Fatal(err)
	}
	if view.ReasoningEffort != "medium" || len(view.Skills) != 1 || !view.Skills[0].Enabled || len(view.MCPServers) != 1 || view.MCPServers[0].Env["TOKEN"] != "mcp-secret" {
		t.Fatalf("unexpected agent settings: %+v", view)
	}
	view.ReasoningEffort = "xhigh"
	view.Skills[0].Enabled = false
	view.MCPServers[0].SupportsParallelToolCall = true
	if err := runtime.SyncAgentSettings(view); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(home, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "mcp_servers:") || !strings.Contains(text, "disabled:") || !strings.Contains(text, "gpt-5.5") {
		t.Fatalf("merged config missing managed sections:\n%s", text)
	}
	merged, _ := runtime.readConfigMap()
	mergedSkills, _ := stringMap(merged["skills"])
	servers, _ := stringMap(merged["mcp_servers"])
	github, _ := stringMap(servers["github"])
	if !slices.Contains(stringSlice(mergedSkills["disabled"]), "missing-local-skill") || intValue(github["keepalive_interval"]) != 15 {
		t.Fatalf("unmanaged Hermes settings were overwritten:\n%s", text)
	}
	if err := runtime.SyncLLM(appsettings.LLM{Provider: "openai", BaseURL: "https://api.openai.com/v1", Model: "gpt-5.2"}, nil); err != nil {
		t.Fatal(err)
	}
	after, _ := runtime.AgentSettings()
	if after.ReasoningEffort != "xhigh" || len(after.MCPServers) != 1 || after.MCPServers[0].Env["TOKEN"] != "mcp-secret" || after.Skills[0].Enabled {
		t.Fatalf("model save overwrote agent settings: %+v", after)
	}
}

func TestRuntimeSyncAgentSettingsRejectsInvalidReasoningEffort(t *testing.T) {
	runtime := NewHermesRuntime(HermesConfig{Home: t.TempDir()})
	err := runtime.SyncAgentSettings(AgentSettings{ReasoningEffort: "turbo"})
	if err == nil || !strings.Contains(err.Error(), "思考等级") {
		t.Fatalf("SyncAgentSettings() error = %v, want invalid reasoning effort", err)
	}
}

func TestRuntimeSyncLLMRetainsAndClearsExistingKey(t *testing.T) {
	root := t.TempDir()
	python := filepath.Join(root, "python")
	_ = os.WriteFile(python, []byte("test"), 0o700)
	runtime := NewHermesRuntime(HermesConfig{Home: filepath.Join(root, "home"), PythonPath: python})
	key := "first-key"
	cfg := appsettings.LLM{Provider: "openai", BaseURL: "https://api.openai.com/v1", Model: "gpt-test"}
	if err := runtime.SyncLLM(cfg, &key); err != nil {
		t.Fatal(err)
	}
	cfg.Model = "gpt-test-2"
	if err := runtime.SyncLLM(cfg, nil); err != nil {
		t.Fatal(err)
	}
	if value, _ := readEnvValue(filepath.Join(root, "home", ".env"), modelAPIKeyEnvName); value != key {
		t.Fatalf("retained key = %q, want %q", value, key)
	}
	clear := ""
	if err := runtime.SyncLLM(cfg, &clear); err != nil {
		t.Fatal(err)
	}
	if runtime.Status().Configured || runtime.Status().APIKeyConfigured {
		t.Fatalf("runtime should be unconfigured after key clear: %+v", runtime.Status())
	}
}

func TestRuntimeProcessEnvironmentUsesHermesEnvInsteadOfAmbientKey(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeEnvValue(filepath.Join(home, ".env"), modelAPIKeyEnvName, "hermes-file-key"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(modelAPIKeyEnvName, "ambient-shell-key")
	runtime := NewHermesRuntime(HermesConfig{Home: home, WorkDir: root, PythonPath: filepath.Join(root, "python")})

	values, err := runtime.processEnvironment("", promptProcessOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := envValue(values, modelAPIKeyEnvName); got != "hermes-file-key" {
		t.Fatalf("process key = %q, want Hermes .env value", got)
	}

	if err := writeEnvValue(filepath.Join(home, ".env"), modelAPIKeyEnvName, ""); err != nil {
		t.Fatal(err)
	}
	values, err = runtime.processEnvironment("", promptProcessOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := envValue(values, modelAPIKeyEnvName); got != "" {
		t.Fatalf("cleared process key = %q, want empty", got)
	}
}

func TestHermesEnvironmentKeepsBundledResourcesReadOnly(t *testing.T) {
	base := []string{"PYTHONDONTWRITEBYTECODE=0"}
	values := hermesEnvironment(base, t.TempDir(), "", "")
	if got := envValue(values, "PYTHONDONTWRITEBYTECODE"); got != "1" {
		t.Fatalf("runtime must not rewrite signed Python caches: %q", got)
	}
	if base[0] != "PYTHONDONTWRITEBYTECODE=0" {
		t.Fatal("runtime environment modified its input")
	}
}

func TestRuntimeProcessEnvironmentUsesBrowserStateWithoutConflictingProfile(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeEnvValue(filepath.Join(home, ".env"), modelAPIKeyEnvName, "test-key"); err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(root, "browser-auth", "xueqiu", "profile.json")
	if err := os.MkdirAll(filepath.Dir(statePath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, []byte(`{"cookies":[],"origins":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	runtime := NewHermesRuntime(HermesConfig{Home: home, WorkDir: root, PythonPath: filepath.Join(root, "python")})

	values, err := runtime.processEnvironment(statePath, promptProcessOptions{})
	if err != nil {
		t.Fatal(err)
	}
	absolutePath, _ := filepath.Abs(statePath)
	if got := envValue(values, "AGENT_BROWSER_STATE"); got != absolutePath {
		t.Fatalf("AGENT_BROWSER_STATE = %q, want %q", got, absolutePath)
	}
	for _, value := range values {
		if strings.HasPrefix(value, "AGENT_BROWSER_PROFILE=") {
			t.Fatalf("browser state environment must not include AGENT_BROWSER_PROFILE: %q", value)
		}
	}
}

func TestHermesEnvironmentIncludesWorkspaceNodeBin(t *testing.T) {
	workDir := t.TempDir()
	wrapperDir := filepath.Join(workDir, "browser-wrapper")
	if err := os.MkdirAll(wrapperDir, 0o755); err != nil {
		t.Fatal(err)
	}
	workspaceBin := filepath.Join(workDir, "node_modules", ".bin")
	if err := os.MkdirAll(workspaceBin, 0o755); err != nil {
		t.Fatal(err)
	}
	values := hermesEnvironment([]string{"PATH=/usr/bin", "A_STOCK_AGENT_BROWSER_WRAPPER_DIR=" + wrapperDir}, filepath.Join(workDir, "home"), workDir, filepath.Join(workDir, "runtime", "bin"))
	pathValue := envValue(values, "PATH")
	if !strings.Contains(pathValue, workspaceBin) {
		t.Fatalf("PATH = %q, want workspace node_modules/.bin", pathValue)
	}
	if !strings.Contains(pathValue, wrapperDir) {
		t.Fatalf("PATH = %q, want browser wrapper directory", pathValue)
	}
	if got := envValue(values, "AGENT_BROWSER_PROFILE"); got != filepath.Join(workDir, "home", "browser-profile") {
		t.Fatalf("AGENT_BROWSER_PROFILE = %q", got)
	}
}

func TestHermesEnvironmentDefaultsPythonToUTF8(t *testing.T) {
	values := hermesEnvironment([]string{"PATH=/usr/bin"}, t.TempDir(), "", "")
	if got := envValue(values, "PYTHONUTF8"); got != "1" {
		t.Fatalf("PYTHONUTF8 = %q, want 1", got)
	}
	if got := envValue(values, "PYTHONIOENCODING"); got != "utf-8" {
		t.Fatalf("PYTHONIOENCODING = %q, want utf-8", got)
	}
	values = hermesEnvironment([]string{"PATH=/usr/bin", "PYTHONUTF8=0", "PYTHONIOENCODING=gbk"}, t.TempDir(), "", "")
	if got := envValue(values, "PYTHONUTF8"); got != "0" {
		t.Fatalf("PYTHONUTF8 = %q, want user setting 0", got)
	}
	if got := envValue(values, "PYTHONIOENCODING"); got != "gbk" {
		t.Fatalf("PYTHONIOENCODING = %q, want user setting gbk", got)
	}
}

func TestRuntimePythonUsesStandaloneWindowsInterpreter(t *testing.T) {
	root := filepath.Join("runtime", "hermes")
	if got := runtimePythonForOS(root, "windows"); got != filepath.Join(root, "python", "python.exe") {
		t.Fatalf("Windows runtime Python = %q", got)
	}
	if got := runtimePythonForOS(root, "darwin"); got != filepath.Join(root, "venv", "bin", "python") {
		t.Fatalf("macOS runtime Python = %q", got)
	}
}

func TestSetEnvDeduplicatesCaseInsensitiveMatches(t *testing.T) {
	base := []string{`Path=C:\Windows\System32`, `PATH=C:\Old`, `SystemRoot=C:\Windows`}
	got := setEnvWithMatcher(base, "PATH", `C:\App\python;C:\Windows\System32`, strings.EqualFold)
	pathCount := 0
	var pathVal string
	for _, entry := range got {
		key, val, ok := strings.Cut(entry, "=")
		if ok && strings.EqualFold(key, "PATH") {
			pathCount++
			pathVal = val
		}
	}
	if pathCount != 1 || pathVal != `C:\App\python;C:\Windows\System32` {
		t.Fatalf("expected single deduplicated PATH entry, got %v", got)
	}
	if envValue(got, "SystemRoot") != `C:\Windows` {
		t.Fatalf("SystemRoot lost: %v", got)
	}
}

func TestChineseLLMProviderDefaults(t *testing.T) {
	tests := []struct {
		provider string
		baseURL  string
		model    string
	}{
		{provider: "moonshot", baseURL: "https://api.moonshot.cn/v1", model: "moonshot-v1-8k"},
		{provider: "minimax", baseURL: "https://api.minimaxi.com/v1", model: "MiniMax-Text-01"},
		{provider: "zhipu", baseURL: "https://open.bigmodel.cn/api/paas/v4", model: "glm-4-plus"},
		{provider: "siliconflow", baseURL: "https://api.siliconflow.cn/v1", model: ""},
	}
	for _, tt := range tests {
		t.Run(tt.provider, func(t *testing.T) {
			if got := defaultBaseURL(tt.provider); got != tt.baseURL {
				t.Fatalf("base URL = %q, want %q", got, tt.baseURL)
			}
			if got := defaultModel(tt.provider); got != tt.model {
				t.Fatalf("model = %q, want %q", got, tt.model)
			}
		})
	}
}

func TestOpenAIFallbackUsesGPT6LunaOnResponses(t *testing.T) {
	if got := defaultModel("openai"); got != "gpt-6-luna" {
		t.Fatalf("OpenAI default model = %q", got)
	}
	tests := []struct {
		name      string
		cfg       appsettings.LLM
		wantModel string
		wantMode  string
	}{
		{name: "blank provider, model and API mode", cfg: appsettings.LLM{}, wantModel: "gpt-6-luna", wantMode: "codex_responses"},
		{name: "OpenAI with blank model and API mode", cfg: appsettings.LLM{Provider: "openai"}, wantModel: "gpt-6-luna", wantMode: "codex_responses"},
		{name: "provider name is trimmed and lowercased", cfg: appsettings.LLM{Provider: " OpenAI "}, wantModel: "gpt-6-luna", wantMode: "codex_responses"},
		{name: "explicit API mode is honored", cfg: appsettings.LLM{Provider: "openai", APIMode: "chat_completions"}, wantModel: "gpt-6-luna", wantMode: "chat_completions"},
		{name: "named model keeps the current mode selection", cfg: appsettings.LLM{Provider: "openai", Model: "gpt-4o-mini"}, wantModel: "gpt-4o-mini", wantMode: "chat_completions"},
		{name: "named model with explicit API mode", cfg: appsettings.LLM{Provider: "openai", Model: "gpt-4o-mini", APIMode: "codex_responses"}, wantModel: "gpt-4o-mini", wantMode: "codex_responses"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := normalizeLLM(tt.cfg)
			if got.Provider != "openai" || got.Model != tt.wantModel || got.APIMode != tt.wantMode {
				t.Fatalf("normalizeLLM(%+v) = %+v, want model %q and API mode %q", tt.cfg, got, tt.wantModel, tt.wantMode)
			}
		})
	}
}

func TestDefaultAPIModeMatchesRuntime(t *testing.T) {
	for _, tt := range []struct{ provider, model, want string }{
		{"", "", "codex_responses"},
		{"openai", "", "codex_responses"},
		{" OpenAI ", " ", "codex_responses"},
		{"openai", "gpt-4o-mini", "chat_completions"},
		{"anthropic", "", "anthropic_messages"},
		{"custom", "", "chat_completions"},
		{"deepseek", "deepseek-v4-pro", "chat_completions"},
	} {
		if got := DefaultAPIMode(tt.provider, tt.model); got != tt.want {
			t.Fatalf("DefaultAPIMode(%q, %q) = %q, want %q", tt.provider, tt.model, got, tt.want)
		}
		if got := normalizeLLM(appsettings.LLM{Provider: tt.provider, Model: tt.model}).APIMode; got != tt.want {
			t.Fatalf("normalizeLLM API mode for %q/%q = %q, want %q", tt.provider, tt.model, got, tt.want)
		}
	}
}

func TestAnthropicFallbackUsesClaudeHaiku55(t *testing.T) {
	if got := defaultModel("anthropic"); got != "claude-haiku-5-5" {
		t.Fatalf("Anthropic default model = %q", got)
	}
	tests := []struct {
		name      string
		cfg       appsettings.LLM
		wantModel string
	}{
		{name: "blank model", cfg: appsettings.LLM{Provider: "anthropic"}, wantModel: "claude-haiku-5-5"},
		{name: "named model is kept", cfg: appsettings.LLM{Provider: "anthropic", Model: "claude-sonnet-4-6"}, wantModel: "claude-sonnet-4-6"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := normalizeLLM(tt.cfg)
			if got.Provider != "anthropic" || got.Model != tt.wantModel || got.APIMode != "anthropic_messages" || got.BaseURL != "https://api.anthropic.com" {
				t.Fatalf("normalizeLLM(%+v) = %+v, want model %q", tt.cfg, got, tt.wantModel)
			}
		})
	}
}

func TestHermesFailureIncludesRuntimeDetailAndRedactsSecrets(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	const key = "test-model-key-value"
	if err := writeEnvValue(filepath.Join(home, ".env"), modelAPIKeyEnvName, key); err != nil {
		t.Fatal(err)
	}
	runtime := NewHermesRuntime(HermesConfig{Home: home})
	err := runtime.hermesFailure("Hermes 会话意外结束", "Authorization: Bearer "+key+"\nMODEL_API_KEY="+key+"\npython runtime missing")
	message := err.Error()
	if strings.Contains(message, key) {
		t.Fatalf("Hermes error leaked API key: %s", message)
	}
	if !strings.Contains(message, "[REDACTED]") || !strings.Contains(message, "python runtime missing") {
		t.Fatalf("Hermes error omitted safe diagnostic detail: %s", message)
	}
}

func TestTailBufferKeepsOnlyTheLatestDiagnosticBytes(t *testing.T) {
	buffer := newTailBuffer(8)
	_, _ = buffer.Write([]byte("first-"))
	_, _ = buffer.Write([]byte("second"))
	if got := buffer.String(); got != "t-second" {
		t.Fatalf("tail buffer = %q, want %q", got, "t-second")
	}
}

func envValue(values []string, key string) string {
	prefix := key + "="
	for _, value := range values {
		if strings.HasPrefix(value, prefix) {
			return strings.TrimPrefix(value, prefix)
		}
	}
	return ""
}

func TestEmbeddedModelResponseTransientClassification(t *testing.T) {
	for _, text := range []string{"API call failed after 1 retries: [Errno 32] Broken pipe", "API call failed: connection reset by peer", "HTTP 502: upstream unavailable", "API call failed: HTTP 504", "API call failed after 1 retries: Non-streaming API call timed out after 813s with no response (threshold: 490s)"} {
		if err := embeddedModelResponseError(text); !errors.Is(err, ErrModelTransport) {
			t.Fatal("transport failure lost classification", err)
		}
	}
	for _, text := range []string{"API call failed: HTTP 401 invalid_api_key", "API call failed: HTTP 429 rate limit exceeded", "API call failed: HTTP 503 auth_unavailable", "API call failed: HTTP 400 invalid request", "API call failed: unknown failure", `{"analysis":"broken pipe HTTP 502 was mentioned in a source"}`} {
		if err := embeddedModelResponseError(text); errors.Is(err, ErrModelTransport) {
			t.Fatal("non-transient failure automatically retryable", text)
		}
	}
}
