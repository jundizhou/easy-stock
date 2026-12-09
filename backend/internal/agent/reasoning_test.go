package agent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"easy-stock/backend/internal/appsettings"
)

func optionValues(c ReasoningCapability) []string {
	values := []string{}
	for _, o := range c.Options {
		values = append(values, o.Value)
	}
	return values
}
func TestOfficialReasoningCapabilities(t *testing.T) {
	for _, tc := range []struct {
		model, url, mode string
		want             []string
	}{
		{"glm-5.3-flash", "https://open.bigmodel.cn/api/paas/v4", "chat_completions", []string{"low", "high", "max"}},
		{"glm-5.3-flash", "https://open.bigmodel.cn/api/v1", "codex_responses", []string{"low", "high", "max"}},
		{"glm-5.3", "https://open.bigmodel.cn/api/v1/", "responses", []string{"low", "high", "max"}},
		{"glm-5.3-flash", "https://open.bigmodel.cn/api/paas/v4", "codex_responses", []string{"default"}},
		{"glm-5.3-flash", "https://proxy.example/v1", "codex_responses", []string{"default"}},
		{"glm-5-turbo", "https://open.bigmodel.cn/api/v1", "codex_responses", []string{"default"}},
		{"GLM-5.3-FLASH", "https://open.bigmodel.cn/api/coding/paas/v4", "chat_completions", []string{"low", "high", "max"}},
		{"glm-5.2", "https://open.bigmodel.cn/api/paas/v4", "chat_completions", []string{"none", "high", "max"}},
		{"glm-4.7", "https://open.bigmodel.cn/api/paas/v4", "chat_completions", []string{"none", "enabled"}},
		{"glm-5.3-flash", "https://proxy.example/v1", "chat_completions", []string{"default"}},
		{"glm-5.3-flash", "https://open.bigmodel.cn/api/paas/v4", "anthropic_messages", []string{"default"}},
		{"glm-6", "https://open.bigmodel.cn/api/paas/v4", "chat_completions", []string{"default"}},
		{"gpt-5", "https://api.openai.com/v1", "codex_responses", []string{"minimal", "low", "medium", "high"}},
		{"gpt-5.1", "https://api.openai.com/v1", "chat_completions", []string{"none", "low", "medium", "high"}},
		{"gpt-5.5", "https://api.openai.com/v1", "codex_responses", []string{"none", "low", "medium", "high", "xhigh"}},
		{"gpt-5.5-pro", "https://api.openai.com/v1", "codex_responses", []string{"default"}},
		{"gpt-6-luna", "https://api.openai.com/v1", "chat_completions", []string{"none"}},
		{"gpt-6-luna", "https://api.openai.com/v1", "codex_responses", []string{"none", "low", "medium", "high", "xhigh", "max"}},
		{"gpt-4o", "https://api.openai.com/v1", "chat_completions", []string{"default"}},
	} {
		t.Run(tc.model+tc.url+tc.mode, func(t *testing.T) {
			got := OfficialReasoningCapability(appsettings.LLM{Model: tc.model, BaseURL: tc.url, APIMode: tc.mode})
			if !reflect.DeepEqual(optionValues(got), tc.want) {
				t.Fatalf("got %v want %v", optionValues(got), tc.want)
			}
		})
	}
}

func TestResponsesModelReasoningMetadata(t *testing.T) {
	metadata := json.RawMessage(`{"slug":"custom-model","default_reasoning_level":"max","supported_reasoning_levels":[{"effort":"low"},{"effort":"high"},{"effort":"max"},{"effort":"max"}]}`)
	for _, mode := range []string{"responses", "codex_responses"} {
		c, ok := DiscoveredModelReasoningCapability(mode, metadata)
		if !ok || c.Source != "model_api" || c.Wire != "openai_responses" || c.Default != "max" || !reflect.DeepEqual(optionValues(c), []string{"low", "high", "max"}) {
			t.Fatalf("native metadata ignored: %+v", c)
		}
		r := NewHermesRuntime(HermesConfig{Home: t.TempDir()})
		resolved, err := r.ResolveModelCapabilities("https://custom.example/v1", mode, map[string]json.RawMessage{"custom-model": metadata})
		if err != nil || !reflect.DeepEqual(resolved["custom-model"], c) {
			t.Fatalf("resolver dropped native metadata: %v %v", resolved, err)
		}
	}
	for _, mode := range []string{"chat_completions", "anthropic_messages", "auto"} {
		if _, ok := DiscoveredModelReasoningCapability(mode, metadata); ok {
			t.Fatalf("Responses metadata leaked into %s", mode)
		}
	}
	for _, raw := range []string{`{}`, `{"supports_reasoning_summaries":true}`, `{"supported_reasoning_levels":null}`, `{"supported_reasoning_levels":[{"effort":"invented"}]}`} {
		if _, ok := DiscoveredModelReasoningCapability("responses", json.RawMessage(raw)); ok {
			t.Fatalf("invented levels from %s", raw)
		}
	}
	c, ok := DiscoveredModelReasoningCapability("responses", json.RawMessage(`{"default_reasoning_level":"max","supported_reasoning_levels":[]}`))
	if !ok || !reflect.DeepEqual(optionValues(c), []string{"default"}) {
		t.Fatal("an explicitly empty catalog should not offer effort choices")
	}
	c, ok = DiscoveredModelReasoningCapability("anthropic_messages", json.RawMessage(`{"capabilities":`+anthropicCapabilityFixture+`}`))
	if !ok || c.Wire != "anthropic" {
		t.Fatal("Anthropic discovery regressed")
	}
}

func TestGLMResponsesRefreshesLegacyUnknownCapability(t *testing.T) {
	home := t.TempDir()
	cfg := appsettings.LLM{Model: "glm-5.3-flash", BaseURL: "https://open.bigmodel.cn/api/v1", APIMode: "codex_responses"}
	cache := map[string]capabilityCacheEntry{capabilityKey(cfg.BaseURL, cfg.APIMode): {BridgeVersion: 2, Updated: time.Now(), Models: map[string]ReasoningCapability{cfg.Model: reasoningCapability("unknown", "", "legacy", "default", "default")}}}
	data, _ := json.Marshal(cache)
	if err := os.WriteFile(filepath.Join(home, "model-capabilities.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	r := NewHermesRuntime(HermesConfig{Home: home})
	if err := r.SyncLLM(cfg, nil); err != nil {
		t.Fatal(err)
	}
	s, err := r.AgentSettings()
	if err != nil || s.ReasoningEffort != "max" || !s.Reasoning.Allows("low") || s.Reasoning.Wire != "openai_responses" {
		t.Fatalf("legacy unknown survived: %+v err=%v", s.Reasoning, err)
	}
	for _, effort := range []string{"low", "high", "max"} {
		s.ReasoningEffort = effort
		if err := r.SyncAgentSettings(s); err != nil {
			t.Fatal(err)
		}
		saved, err := NewHermesRuntime(HermesConfig{Home: home}).AgentSettings()
		if err != nil || saved.ReasoningEffort != effort {
			t.Fatalf("effort %s did not survive reopening: %v", effort, err)
		}
	}
}

func TestReasoningMigrationValidationAndModelSwitch(t *testing.T) {
	r := NewHermesRuntime(HermesConfig{Home: t.TempDir()})
	cfg := appsettings.LLM{Provider: "zhipu", BaseURL: "https://open.bigmodel.cn/api/paas/v4", Model: "glm-5.3-flash", APIMode: "chat_completions"}
	// An old seven-level selection must not survive as an invalid wire value.
	if err := os.WriteFile(filepath.Join(r.home, "config.yaml"), []byte("agent:\n  reasoning_effort: xhigh\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := r.SyncLLM(cfg, nil); err != nil {
		t.Fatal(err)
	}
	settings, err := r.AgentSettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings.ReasoningEffort != "max" {
		t.Fatalf("migration: %+v", settings)
	}
	for _, v := range []string{"none", "minimal", "medium", "xhigh"} {
		bad := settings
		bad.ReasoningEffort = v
		if err := r.SyncAgentSettings(bad); err == nil {
			t.Fatalf("accepted unsupported %s", v)
		}
	}
	settings.ReasoningEffort = "low"
	if err := r.SyncAgentSettings(settings); err != nil {
		t.Fatal(err)
	}
	saved, _ := r.readConfigMap()
	policy, _ := stringMap(saved["easy_stock_reasoning"])
	capability, ok := policy["capability"].(map[string]any)
	if !ok || capability["source"] != "https://docs.bigmodel.cn/cn/guide/capabilities/thinking" {
		t.Fatalf("missing native provider policy: %v", policy)
	}
	agent, _ := stringMap(saved["agent"])
	if agent["reasoning_effort"] != "low" {
		t.Fatalf("effort not passed to Hermes: %v", agent)
	}
	cfg.Model = "unknown-model"
	if err := r.SyncLLM(cfg, nil); err != nil {
		t.Fatal(err)
	}
	if err := r.SyncAgentSettings(settings); !errors.Is(err, ErrReasoningContextChanged) {
		t.Fatalf("stale update: %v", err)
	}
	current, _ := r.AgentSettings()
	if current.ReasoningEffort != "default" {
		t.Fatalf("unknown: %+v", current)
	}
	saved, _ = r.readConfigMap()
	policy, _ = stringMap(saved["easy_stock_reasoning"])
	if _, ok := policy["body"]; ok {
		t.Fatal("SDK request override policy survived")
	}
	agent, _ = stringMap(saved["agent"])
	if agent["reasoning_effort"] != "" {
		t.Fatalf("unknown retained effort: %v", agent)
	}
}

const anthropicCapabilityFixture = `{"effort":{"supported":true,"low":{"supported":true},"medium":{"supported":true},"high":{"supported":true},"max":{"supported":false}},"thinking":{"supported":true,"types":{"adaptive":{"supported":true}}}}`

func TestDiscoveredCapabilitiesPersistAndStayRouteScoped(t *testing.T) {
	c, ok := DiscoveredReasoningCapability("anthropic_messages", json.RawMessage(anthropicCapabilityFixture))
	if !ok || !reflect.DeepEqual(optionValues(c), []string{"low", "medium", "high"}) {
		t.Fatalf("bad discovery: %+v", c)
	}
	if _, ok := DiscoveredReasoningCapability("chat_completions", json.RawMessage(anthropicCapabilityFixture)); ok {
		t.Fatal("applied Anthropic schema to Chat Completions")
	}
	for _, raw := range []string{`{}`, `{"reasoning":true}`, `{"effort":{"supported":true}}`, `{"effort":{"supported":false}}`} {
		if _, ok := DiscoveredReasoningCapability("anthropic_messages", json.RawMessage(raw)); ok {
			t.Fatalf("invented effort levels from %s", raw)
		}
	}
	home := t.TempDir()
	r := NewHermesRuntime(HermesConfig{Home: home})
	cfg := appsettings.LLM{Provider: "anthropic", BaseURL: "https://api.anthropic.com", Model: "claude-from-api", APIMode: "anthropic_messages"}
	if err := r.SyncLLM(cfg, nil); err != nil {
		t.Fatal(err)
	}
	if err := r.SyncModelCapabilities(cfg.BaseURL, cfg.APIMode, map[string]ReasoningCapability{cfg.Model: c}); err != nil {
		t.Fatal(err)
	}
	restarted := NewHermesRuntime(HermesConfig{Home: home})
	s, err := restarted.AgentSettings()
	if err != nil {
		t.Fatal(err)
	}
	if s.Reasoning.Source != "model_api" || s.ReasoningEffort != "high" {
		t.Fatalf("cache not restored: %+v", s)
	}
	cfg.BaseURL = "https://other.example"
	if got := r.reasoningCapability(cfg); got.Source != "unknown" {
		t.Fatal("metadata leaked to another endpoint")
	}
	if err := r.SyncModelCapabilities("https://api.anthropic.com", cfg.APIMode, map[string]ReasoningCapability{}); err != nil {
		t.Fatal(err)
	}
	s, _ = r.AgentSettings()
	if s.Reasoning.Source != "unknown" {
		t.Fatal("removed metadata was retained")
	}
}

func TestMiniMaxFlashCapabilityAfterUpgrade(t *testing.T) {
	home := t.TempDir()
	cfg := appsettings.LLM{Model: "MiniMax-M3.1-Flash", BaseURL: "https://api.minimaxi.com/v1", APIMode: "chat_completions"}
	r := NewHermesRuntime(HermesConfig{Home: home})
	unknown := OfficialReasoningCapability(appsettings.LLM{})
	if err := r.SyncModelCapabilities(cfg.BaseURL, cfg.APIMode, map[string]ReasoningCapability{cfg.Model: unknown}); err != nil {
		t.Fatal(err)
	}
	r = NewHermesRuntime(HermesConfig{Home: home})
	if err := r.SyncLLM(cfg, nil); err != nil {
		t.Fatal(err)
	}
	settings, err := r.AgentSettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings.ReasoningEffort != "max" || !settings.Reasoning.Allows("low") {
		t.Fatalf("cached unknown masked the built-in capability: %+v", settings.Reasoning)
	}

	declared := reasoningCapability("model_api", "minimax", "", "high", "low", "high")
	if err := r.SyncModelCapabilities(cfg.BaseURL, cfg.APIMode, map[string]ReasoningCapability{cfg.Model: declared}); err != nil {
		t.Fatal(err)
	}
	if got := r.reasoningCapability(cfg); got.Source != "model_api" || got.Allows("max") {
		t.Fatalf("built-in capability overrode model metadata: %+v", got)
	}
}

// Opt in with the bundled Python to verify the Go -> Hermes catalog boundary.
func TestBundledReasoningBridge(t *testing.T) {
	python := os.Getenv("HERMES_TEST_PYTHON")
	if python == "" {
		t.Skip("set HERMES_TEST_PYTHON to the bundled runtime Python")
	}
	r := NewHermesRuntime(HermesConfig{Home: t.TempDir(), PythonPath: python})
	caps, err := r.ResolveModelCapabilities("https://api.deepseek.com/v1", "chat_completions", map[string]json.RawMessage{"deepseek-v4-pro": nil})
	if err != nil {
		t.Fatal(err)
	}
	c := caps["deepseek-v4-pro"]
	if c.Source != "hermes" || c.Profile != "deepseek" || !c.Allows("max") || c.Allows("xhigh") {
		t.Fatalf("native bridge: %+v", c)
	}
	caps, err = r.ResolveModelCapabilities("https://open.bigmodel.cn/api/paas/v4", "chat_completions", map[string]json.RawMessage{"glm-5.3-flash": nil})
	if err != nil {
		t.Fatal(err)
	}
	if c = caps["glm-5.3-flash"]; c.Profile != "zai" || !reflect.DeepEqual(optionValues(c), []string{"low", "high", "max"}) {
		t.Fatalf("documented supplement: %+v", c)
	}
	caps, err = r.ResolveModelCapabilities("https://open.bigmodel.cn/api/v1", "codex_responses", map[string]json.RawMessage{"glm-5.3-flash": nil})
	if err != nil {
		t.Fatal(err)
	}
	if c = caps["glm-5.3-flash"]; c.Profile != "custom" || c.Wire != "openai_responses" || c.Default != "max" || !reflect.DeepEqual(optionValues(c), []string{"low", "high", "max"}) {
		t.Fatalf("Responses supplement used the wrong wire: %+v", c)
	}
}

// gpt-6-luna rejects function tools on Chat Completions unless reasoning_effort
// is none, so Hermes must be told to send none whatever was selected before.
func TestGPT6LunaChatCompletionsSendsReasoningNone(t *testing.T) {
	cfg := appsettings.LLM{Provider: "openai", BaseURL: "https://api.openai.com/v1", Model: "gpt-6-luna", APIMode: "chat_completions"}
	for name, previous := range map[string]string{"default setting": "", "medium selected earlier": "agent:\n  reasoning_effort: medium\n"} {
		t.Run(name, func(t *testing.T) {
			r := NewHermesRuntime(HermesConfig{Home: t.TempDir()})
			if previous != "" {
				if err := os.WriteFile(filepath.Join(r.home, "config.yaml"), []byte(previous), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := r.SyncLLM(cfg, nil); err != nil {
				t.Fatal(err)
			}
			settings, err := r.AgentSettings()
			if err != nil {
				t.Fatal(err)
			}
			if settings.ReasoningEffort != "none" || settings.Reasoning.Default != "none" || settings.Reasoning.Wire != "openai_chat" || settings.Reasoning.Profile != "custom" || !reflect.DeepEqual(optionValues(settings.Reasoning), []string{"none"}) {
				t.Fatalf("capability: effort=%q %+v", settings.ReasoningEffort, settings.Reasoning)
			}
			config, err := r.readConfigMap()
			if err != nil {
				t.Fatal(err)
			}
			agent, _ := stringMap(config["agent"])
			if agent["reasoning_effort"] != "none" || agent["easy_stock_reasoning_effort"] != "none" {
				t.Fatalf("Hermes effort: %v", agent)
			}
			// The launcher policy is what the managed custom profile reads per request.
			policy, _ := stringMap(config["easy_stock_reasoning"])
			policyConfig, _ := stringMap(policy["config"])
			capability, _ := stringMap(policy["capability"])
			if policyConfig["model"] != "gpt-6-luna" || policyConfig["api_mode"] != "chat_completions" || capability["default"] != "none" || capability["wire"] != "openai_chat" || capability["profile"] != "custom" {
				t.Fatalf("launcher policy: %v", policy)
			}
			// Chat Completions carries the top-level reasoning_effort from Hermes; the
			// Responses-only extra_body override must not leak onto this wire.
			providers, _ := stringMap(config["providers"])
			provider, _ := stringMap(providers[providerSlug])
			if _, exists := provider["extra_body"]; exists {
				t.Fatalf("Responses override on Chat Completions: %v", provider)
			}
			settings.ReasoningEffort = "medium"
			if err := r.SyncAgentSettings(settings); err == nil || errors.Is(err, ErrReasoningContextChanged) {
				t.Fatalf("medium for gpt-6-luna on Chat Completions: %v", err)
			}
		})
	}
}

func TestResponsesDisableSurvivesIsolatedConfig(t *testing.T) {
	r := NewHermesRuntime(HermesConfig{Home: t.TempDir()})
	cfg := appsettings.LLM{Provider: "openai", BaseURL: "https://api.openai.com/v1", Model: "gpt-5.5", APIMode: "codex_responses"}
	if err := r.SyncLLM(cfg, nil); err != nil {
		t.Fatal(err)
	}
	settings, err := r.AgentSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.ReasoningEffort = "none"
	if err := r.SyncAgentSettings(settings); err != nil {
		t.Fatal(err)
	}
	config, err := r.readConfigMap()
	if err != nil {
		t.Fatal(err)
	}
	isolated := minimalSandboxConfig(config, t.TempDir())
	providers, _ := stringMap(isolated["providers"])
	provider, _ := stringMap(providers[providerSlug])
	extra, _ := stringMap(provider["extra_body"])
	reasoning, _ := stringMap(extra["reasoning"])
	if reasoning["effort"] != "none" {
		t.Fatalf("isolated disable lost: %v", provider)
	}
	settings.ReasoningEffort = "high"
	if err := r.SyncAgentSettings(settings); err != nil {
		t.Fatal(err)
	}
	config, _ = r.readConfigMap()
	providers, _ = stringMap(config["providers"])
	provider, _ = stringMap(providers[providerSlug])
	if _, exists := provider["extra_body"]; exists {
		t.Fatalf("old disable retained: %v", provider)
	}
}
