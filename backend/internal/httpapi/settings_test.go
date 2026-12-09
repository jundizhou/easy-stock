package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"easy-stock/backend/internal/agent"
	"easy-stock/backend/internal/appsettings"
	"gopkg.in/yaml.v3"
)

func TestSettingsAPIStoresSecretsWithoutReturningThem(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store, err := appsettings.Open(path)
	if err != nil {
		t.Fatalf("open settings: %v", err)
	}
	gateway := &fakeAgentGateway{status: agent.Status{Available: true}}
	server := NewServer(Config{SettingsStore: store, AgentGateway: gateway})
	body := `{
		"llm":{"provider":"deepseek","base_url":"https://api.deepseek.com","model":"deepseek-v4-pro","api_mode":"chat_completions","api_key":"sk-private-12345678"},
		"credentials":{"tushare_token":"tushare-private-87654321"}
	}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/settings", strings.NewReader(body))
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "sk-private") || strings.Contains(rec.Body.String(), "tushare-private") {
		t.Fatalf("settings response leaked a secret: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"api_key":{"configured":true}`) || !strings.Contains(rec.Body.String(), "••••••4321") {
		t.Fatalf("settings response missing masked status: %s", rec.Body.String())
	}

	reopened, err := appsettings.Open(path)
	if err != nil {
		t.Fatalf("reopen settings: %v", err)
	}
	values := reopened.Snapshot()
	if values.LLM.APIKey != "" || values.LLM.APIMode != "chat_completions" || values.Credentials.TushareToken != "tushare-private-87654321" {
		t.Fatalf("stored settings mismatch: %+v", values)
	}
	if gateway.lastKey == nil || *gateway.lastKey != "sk-private-12345678" {
		t.Fatalf("Hermes did not receive model secret: %+v", gateway.lastKey)
	}
	storedFile, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(storedFile), "sk-private") {
		t.Fatalf("general settings file contains model secret: err=%v data=%s", err, storedFile)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/settings", nil)
	getRec := httptest.NewRecorder()
	server.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK || strings.Contains(getRec.Body.String(), "sk-private") {
		t.Fatalf("GET settings leaked or failed: status=%d body=%s", getRec.Code, getRec.Body.String())
	}
}

func TestSettingsLLMConnectionUsesSavedOpenAICompatibleConfig(t *testing.T) {
	store, err := appsettings.Open("")
	if err != nil {
		t.Fatalf("open memory settings: %v", err)
	}
	_, _ = store.Update(func(values *appsettings.Values) error {
		values.LLM = appsettings.LLM{
			Provider: "custom",
			BaseURL:  "https://model.example/v1",
			Model:    "gpt-test",
			APIMode:  "chat_completions",
		}
		return nil
	})
	gateway := &fakeAgentGateway{
		status:       agent.Status{Available: true, Configured: true, APIKeyConfigured: true, Version: "0.21.3"},
		promptResult: agent.PromptResult{Content: llmProbeMarker},
	}
	server := NewServer(Config{SettingsStore: store, AgentGateway: gateway})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/llm/test", nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"ok":true`) || !strings.Contains(rec.Body.String(), llmProbeMarker) || !strings.Contains(rec.Body.String(), `"runtime":"hermes"`) {
		t.Fatalf("connection response missing success details: %s", rec.Body.String())
	}
}

func TestSettingsLLMConnectionHidesProviderErrorBody(t *testing.T) {
	store, _ := appsettings.Open("")
	_, _ = store.Update(func(values *appsettings.Values) error {
		values.LLM = appsettings.LLM{Provider: "custom", BaseURL: "https://model.example", Model: "gpt-test"}
		return nil
	})
	gateway := &fakeAgentGateway{status: agent.Status{Available: true, Configured: true}, promptErr: errors.New("provider authentication failed")}
	server := NewServer(Config{SettingsStore: store, AgentGateway: gateway})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/llm/test", nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502; body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "secret-provider-detail") || !strings.Contains(rec.Body.String(), "Agent") {
		t.Fatalf("provider error was not safely categorized: %s", rec.Body.String())
	}
}

func TestSettingsAPIValidatesAndClearsSecrets(t *testing.T) {
	store, err := appsettings.Open("")
	if err != nil {
		t.Fatalf("open memory settings: %v", err)
	}
	_, _ = store.Update(func(values *appsettings.Values) error {
		values.LLM.APIKey = "secret"
		return nil
	})
	gateway := &fakeAgentGateway{status: agent.Status{Available: true, Configured: true, APIKeyConfigured: true}}
	server := NewServer(Config{SettingsStore: store, AgentGateway: gateway})

	badReq := httptest.NewRequest(http.MethodPut, "/api/v1/settings", strings.NewReader(`{"llm":{"base_url":"file:///tmp/key"}}`))
	badRec := httptest.NewRecorder()
	server.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("invalid base URL status = %d, want 400", badRec.Code)
	}

	clearReq := httptest.NewRequest(http.MethodPut, "/api/v1/settings", strings.NewReader(`{"clear_secrets":["llm_api_key"]}`))
	clearRec := httptest.NewRecorder()
	server.ServeHTTP(clearRec, clearReq)
	if clearRec.Code != http.StatusOK {
		t.Fatalf("clear status = %d, want 200; body=%s", clearRec.Code, clearRec.Body.String())
	}
	if store.Snapshot().LLM.APIKey != "" {
		t.Fatal("llm api key was not cleared")
	}
	if gateway.lastKey == nil || *gateway.lastKey != "" {
		t.Fatal("Hermes model api key was not cleared")
	}
}

func TestSettingsAPISupportsReviewProfilesAndRejectsWechatAutomation(t *testing.T) {
	store, err := appsettings.Open("")
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(Config{SettingsStore: store})
	bad := httptest.NewRecorder()
	server.ServeHTTP(bad, httptest.NewRequest(http.MethodPut, "/api/v1/settings", strings.NewReader(`{"review_automation":{"profiles":[{"id":"wx-1","source":"wechat","name":"旧公众号","sync_hour":7,"enabled":true}]}}`)))
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("wechat profile status = %d", bad.Code)
	}
	body := `{"review_automation":{"profiles":[{"id":"xq-1","source":"xueqiu","name":"雪球账号一","base_url":"https://xueqiu.com","sync_hour":8,"auto_analyze":true,"enabled":true},{"id":"tgb-1","source":"taoguba","name":"淘股吧账号一","base_url":"https://www.tgb.cn","credential":"secret-5678","sync_hour":9,"auto_analyze":true,"enabled":true}]}}`
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/settings", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "secret-5678") {
		t.Fatalf("profile secret leaked: %s", rec.Body.String())
	}
	profiles := store.Snapshot().ReviewAutomation.Profiles
	if len(profiles) != 2 || profiles[0].Credential != "" || profiles[1].Credential != "secret-5678" {
		t.Fatalf("profiles=%+v", profiles)
	}
}

func TestSettingsAPISavesDefaultReviewProfilesWithZsxq(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store, err := appsettings.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(Config{SettingsStore: store})
	profiles := append([]appsettings.ReviewSourceProfile(nil), store.Snapshot().ReviewAutomation.Profiles...)
	found := false
	for index := range profiles {
		if profiles[index].Source == "zsxq" {
			found = true
			profiles[index].SyncHour = 9
			profiles[index].AutoAnalyze = true
		}
	}
	if !found {
		t.Fatal("default settings must include the knowledge planet profile")
	}
	body, err := json.Marshal(map[string]any{"review_automation": map[string]any{"profiles": profiles}})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/settings", strings.NewReader(string(body))))
	if rec.Code != http.StatusOK {
		t.Fatalf("save default profiles: status=%d body=%s", rec.Code, rec.Body.String())
	}
	reopened, err := appsettings.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range reopened.Snapshot().ReviewAutomation.Profiles {
		if profile.Source == "zsxq" {
			if profile.SyncHour != 9 || !profile.AutoAnalyze {
				t.Fatalf("knowledge planet settings were not persisted: %+v", profile)
			}
			return
		}
	}
	t.Fatal("saved knowledge planet profile is missing")
}

func TestSettingsAPIAcceptsAdditionalLLMProviders(t *testing.T) {
	store, err := appsettings.Open("")
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(Config{SettingsStore: store, AgentGateway: &fakeAgentGateway{status: agent.Status{Available: true}}})
	providers := []struct {
		provider string
		baseURL  string
		model    string
	}{
		{provider: "moonshot", baseURL: "https://api.moonshot.cn/v1", model: "moonshot-v1-8k"},
		{provider: "minimax", baseURL: "https://api.minimaxi.com/v1", model: "MiniMax-Text-01"},
		{provider: "zhipu", baseURL: "https://open.bigmodel.cn/api/paas/v4", model: "glm-4-plus"},
		{provider: "siliconflow", baseURL: "https://api.siliconflow.cn/v1", model: "vendor/model"},
	}
	for _, tt := range providers {
		t.Run(tt.provider, func(t *testing.T) {
			body := fmt.Sprintf(`{"llm":{"provider":%q,"base_url":%q,"model":%q,"api_mode":"chat_completions"}}`, tt.provider, tt.baseURL, tt.model)
			req := httptest.NewRequest(http.MethodPut, "/api/v1/settings", strings.NewReader(body))
			rec := httptest.NewRecorder()
			server.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if got := store.Snapshot().LLM.Provider; got != tt.provider {
				t.Fatalf("stored provider=%q, want %q", got, tt.provider)
			}
		})
	}
}

func TestSettingsAPISupportsMultipleLLMProfilesAndSelection(t *testing.T) {
	store, err := appsettings.Open("")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	python := filepath.Join(root, "python")
	if err := os.WriteFile(python, []byte("test"), 0o700); err != nil {
		t.Fatal(err)
	}
	runtime := agent.NewHermesRuntime(agent.HermesConfig{Home: filepath.Join(root, "hermes"), PythonPath: python})
	server := NewServer(Config{SettingsStore: store, AgentGateway: runtime})
	body := `{"llm_profiles":[
		{"id":"deepseek","name":"DeepSeek","provider":"deepseek","base_url":"https://api.deepseek.com","model":"deepseek-v4-pro","api_mode":"chat_completions","api_key":"ds-private"},
		{"id":"sol","name":"GPT-5.6 Sol","provider":"custom","base_url":"https://model.example/v1","model":"gpt-5.6-sol","api_mode":"codex_responses","api_key":"sol-private"}
	],"active_llm_profile_id":"sol"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/settings", strings.NewReader(body))
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "private") {
		t.Fatalf("profile key leaked: %s", rec.Body.String())
	}
	values := store.Snapshot()
	if len(values.LLMProfiles) != 2 || values.ActiveLLMProfileID != "sol" || values.LLM.Model != "gpt-5.6-sol" {
		t.Fatalf("profiles not saved: %+v", values)
	}

	switchReq := httptest.NewRequest(http.MethodPut, "/api/v1/settings", strings.NewReader(`{"active_llm_profile_id":"deepseek"}`))
	switchRec := httptest.NewRecorder()
	server.ServeHTTP(switchRec, switchReq)
	if switchRec.Code != http.StatusOK || store.Snapshot().LLM.Model != "deepseek-v4-pro" {
		t.Fatalf("profile switch failed: status=%d body=%s", switchRec.Code, switchRec.Body.String())
	}
	if key, err := runtime.ModelAPIKey(); err != nil || key != "ds-private" {
		t.Fatalf("active key=%q err=%v", key, err)
	}
	if key, err := runtime.ModelAPIKeyForProfile("sol"); err != nil || key != "sol-private" {
		t.Fatalf("saved sol key=%q err=%v", key, err)
	}
}

// A blank OpenAI model and api_mode run gpt-6-luna on Responses. Reading the
// settings and saving them back must not switch the runtime to Chat Completions.
func TestSettingsRoundTripKeepsRuntimeDefaultAPIMode(t *testing.T) {
	root := t.TempDir()
	settingsPath := filepath.Join(root, "settings.json")
	saved := `{"llm":{"provider":"openai","base_url":"https://api.openai.com/v1"},"llm_profiles":[{"id":"openai","name":"OpenAI","provider":"openai","base_url":"https://api.openai.com/v1"}],"active_llm_profile_id":"openai"}`
	if err := os.WriteFile(settingsPath, []byte(saved), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := appsettings.Open(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "hermes")
	runtime := agent.NewService(agent.ServiceConfig{Hermes: agent.HermesConfig{Home: home}, Codex: agent.CodexConfig{Home: filepath.Join(root, "codex")}})
	server := NewServer(Config{SettingsStore: store, AgentGateway: runtime})
	t.Cleanup(func() { server.Close() })
	checkRuntime := func(step string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(home, "config.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		var config struct {
			Model struct {
				Default string `yaml:"default"`
				APIMode string `yaml:"api_mode"`
			} `yaml:"model"`
		}
		if err := yaml.Unmarshal(data, &config); err != nil {
			t.Fatal(err)
		}
		if config.Model.Default != "gpt-6-luna" || config.Model.APIMode != "codex_responses" {
			t.Fatalf("%s: runtime model=%q api_mode=%q", step, config.Model.Default, config.Model.APIMode)
		}
	}
	checkRuntime("startup")

	type profileJSON struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Provider string `json:"provider"`
		BaseURL  string `json:"base_url"`
		Model    string `json:"model"`
		APIMode  string `json:"api_mode"`
	}
	type llmJSON struct {
		Provider string `json:"provider"`
		BaseURL  string `json:"base_url"`
		Model    string `json:"model"`
		APIMode  string `json:"api_mode"`
	}
	var view struct {
		Data struct {
			ActiveLLMProfileID string        `json:"active_llm_profile_id"`
			LLM                llmJSON       `json:"llm"`
			LLMProfiles        []profileJSON `json:"llm_profiles"`
		} `json:"data"`
	}
	getRec := notificationRequest(server, http.MethodGet, "/api/v1/settings", "")
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET status=%d body=%s", getRec.Code, getRec.Body)
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.Data.LLM.APIMode != "codex_responses" || len(view.Data.LLMProfiles) != 1 || view.Data.LLMProfiles[0].APIMode != "codex_responses" {
		t.Fatalf("GET api_mode differs from the runtime: llm=%+v profiles=%+v", view.Data.LLM, view.Data.LLMProfiles)
	}

	save := func(step string, body any, wantName string) {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rec := notificationRequest(server, http.MethodPut, "/api/v1/settings", string(data))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status=%d body=%s", step, rec.Code, rec.Body)
		}
		values := store.Snapshot()
		if values.LLM.APIMode != "codex_responses" || len(values.LLMProfiles) != 1 || values.LLMProfiles[0].APIMode != "codex_responses" || values.LLMProfiles[0].Name != wantName {
			t.Fatalf("%s: stored llm=%+v profiles=%+v", step, values.LLM, values.LLMProfiles)
		}
		checkRuntime(step)
	}
	request := map[string]any{"llm": view.Data.LLM, "llm_profiles": view.Data.LLMProfiles, "active_llm_profile_id": view.Data.ActiveLLMProfileID}
	save("unchanged GET response", request, "OpenAI")
	renamed := append([]profileJSON(nil), view.Data.LLMProfiles...)
	renamed[0].Name = "OpenAI 默认"
	request["llm_profiles"] = renamed
	save("profile renamed", request, "OpenAI 默认")
	blank := profileJSON{ID: "openai", Name: "OpenAI", Provider: "openai", BaseURL: "https://api.openai.com/v1"}
	save("blank model and api_mode submitted", map[string]any{"llm_profiles": []profileJSON{blank}, "active_llm_profile_id": "openai"}, "OpenAI")
}

func TestSettingsAPIStoresResponseTimeoutAndPreservesItWhenSwitchingProfiles(t *testing.T) {
	store, err := appsettings.Open("")
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(Config{SettingsStore: store, AgentGateway: &fakeAgentGateway{status: agent.Status{Available: true}}})
	body := `{"llm":{"response_timeout_seconds":600},"llm_profiles":[
		{"id":"one","name":"模型一","provider":"custom","base_url":"https://model.example/v1","model":"model-one","api_mode":"chat_completions"},
		{"id":"two","name":"模型二","provider":"custom","base_url":"https://model.example/v1","model":"model-two","api_mode":"chat_completions"}
	],"active_llm_profile_id":"one"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/settings", strings.NewReader(body))
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("save status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := store.Snapshot().LLM.ResponseTimeoutSeconds; got != 600 {
		t.Fatalf("saved timeout=%d, want 600", got)
	}
	switchReq := httptest.NewRequest(http.MethodPut, "/api/v1/settings", strings.NewReader(`{"active_llm_profile_id":"two"}`))
	switchRec := httptest.NewRecorder()
	server.ServeHTTP(switchRec, switchReq)
	if switchRec.Code != http.StatusOK || store.Snapshot().LLM.ResponseTimeoutSeconds != 600 {
		t.Fatalf("switch changed timeout: status=%d values=%+v", switchRec.Code, store.Snapshot().LLM)
	}
	badReq := httptest.NewRequest(http.MethodPut, "/api/v1/settings", strings.NewReader(`{"llm":{"response_timeout_seconds":29}}`))
	badRec := httptest.NewRecorder()
	server.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("invalid timeout status=%d, want 400", badRec.Code)
	}
}

func TestModelResponseTimeoutFollowsSettings(t *testing.T) {
	store, err := appsettings.Open("")
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(Config{SettingsStore: store})
	if got := server.modelResponseTimeout(); got != 315*time.Second {
		t.Fatalf("default model response timeout=%s, want 5m15s", got)
	}
	_, err = store.Update(func(values *appsettings.Values) error {
		values.LLM.ResponseTimeoutSeconds = 600
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := server.modelResponseTimeout(); got != 615*time.Second {
		t.Fatalf("configured model response timeout=%s, want 10m15s", got)
	}
}

func TestStockAnalysisTimeoutCoversBoundedThemeAndFinalStages(t *testing.T) {
	store, err := appsettings.Open("")
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(Config{SettingsStore: store})
	if _, err := store.Update(func(values *appsettings.Values) error {
		values.LLM.ResponseTimeoutSeconds = 60
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := server.stockAnalysisModelTimeout(); got != 195*time.Second {
		t.Fatalf("stock analysis stage timeout=%s, want 3m15s minimum", got)
	}
	if got := server.stockAnalysisThemeTimeout(); got != 45*time.Second {
		t.Fatalf("theme evidence timeout=%s, want 45s", got)
	}
	if got := server.stockAnalysisQuickTimeout(); got != 45*time.Second {
		t.Fatalf("quick analysis timeout=%s, want 45s", got)
	}
	if got := server.stockAnalysisTimeout(); got != 12*time.Minute+15*time.Second {
		t.Fatalf("stock analysis pipeline timeout=%s, want 12m15s", got)
	}
}
