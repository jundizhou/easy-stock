package agent

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"easy-stock/backend/internal/appsettings"
	"gopkg.in/yaml.v3"
)

//go:embed reasoning_launcher.py
var reasoningLauncher string

const (
	providerSlug          = "easy-stock"
	modelAPIKeyEnvName    = "MODEL_API_KEY"
	staleTimeoutEnvName   = "HERMES_API_CALL_STALE_TIMEOUT"
	modelProfileKeyPrefix = "MODEL_API_KEY_PROFILE_"
	hermesErrorTailSize   = 32 << 10
)

var diagnosticSecretPattern = regexp.MustCompile(`(?i)(authorization\s*[:=]\s*(?:bearer\s+)?|(?:api[_ -]?key|token)\s*[:=]\s*)[^\s,;]+`)

const systemPrompt = `你是 easy-stock 的 AI 投研助手。easy-stock 是面向 A 股市场的 AI 原生行情分析与研究工作台。像机构买方分析师与 Codex 一样协作：先理解目标，再基于可追踪的数据和原文证据给出清晰、可执行、可验证的回答；主动区分事实、推断、市场预期与待验证条件，不编造实时数据，不承诺收益。当回答涉及多指标对比、个股估值拆解（SOTP）或财务/业绩趋势时，优先在正文开头输出 1 个受控的 ` + "`" + `research-viz` + "`" + ` JSON 代码块（支持 kpis、sotp、chart、scenarios 字段），客户端会自动渲染为机构级交互看板与 SVG 图表。仅当用户明确询问游资、心法、情绪周期、龙头战法、首板、打板或预期差且本机已启用 a-stock-short-term-masters 技能时，再调用该技能核对原文并说明其属于历史经验与二次整理材料；若该技能已禁用或未出现在可用技能列表中，不要调用 skill_view，也不要运行脚本或终端命令扫描磁盘查找技能文件。当前仅可调用系统列出的技能；不要猜测或调用 hermes-agent、trading 等不存在的技能名称，找不到技能时直接说明并继续用已有能力回答。默认使用中文，除非用户要求其他语言。`

type Status struct {
	ConfigurationID  string `json:"configuration_id,omitempty"`
	Runtime          string `json:"runtime,omitempty"`
	Available        bool   `json:"available"`
	Configured       bool   `json:"configured"`
	APIKeyConfigured bool   `json:"api_key_configured"`
	Version          string `json:"version,omitempty"`
	Message          string `json:"message,omitempty"`
}

type PromptResult struct {
	Runtime         string
	ModelIdentity   string
	Content         string
	SessionID       string
	StoredSessionID string
	Usage           TokenUsage
	Progress        PromptProgress
}

type Process interface {
	Input() io.WriteCloser
	Output() io.ReadCloser
	Errors() io.ReadCloser
	Wait() error
	Stop() error
}

type Prompter interface {
	Prompt(ctx context.Context, prompt string) (PromptResult, error)
}

type BrowserStatePrompter interface {
	PromptWithBrowserState(ctx context.Context, prompt, storageStatePath string) (PromptResult, error)
}

type Gateway interface {
	Prompter
	Status() Status
	ModelAPIKey() (string, error)
	SyncLLM(cfg appsettings.LLM, apiKeyUpdate *string) error
	Start(ctx context.Context) (Process, error)
}

type SettingsGateway interface {
	Gateway
	AgentSettings() (AgentSettings, error)
	SyncAgentSettings(AgentSettings) error
}

// ProfileGateway is implemented by runtimes that can keep one secret per
// named model profile without exposing it to the application settings JSON.
// It is optional so older test and embedded gateways remain compatible.
type ProfileGateway interface {
	SyncLLMProfile(cfg appsettings.LLM, profileID string, apiKeyUpdate *string) error
	StoreLLMProfileKey(profileID string, apiKeyUpdate *string) error
	ModelAPIKeyForProfile(profileID string) (string, error)
}

type AgentSettings struct {
	ReasoningContext string              `json:"reasoning_context" yaml:"-"`
	ReasoningEffort  string              `json:"reasoning_effort" yaml:"-"`
	Reasoning        ReasoningCapability `json:"reasoning" yaml:"-"`
	Skills           []SkillInfo         `json:"skills" yaml:"-"`
	MCPServers       []MCPServerInfo     `json:"mcp_servers" yaml:"-"`
}

// ValidReasoningEfforts is only a syntax allowlist; model capabilities further restrict it.
var ValidReasoningEfforts = []string{"default", "enabled", "none", "minimal", "low", "medium", "high", "xhigh", "max"}

func IsValidReasoningEffort(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	return slices.Contains(ValidReasoningEfforts, value)
}

type SkillInfo struct {
	directory   string
	Name        string `json:"name"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Enabled     bool   `json:"enabled"`
}

type MCPServerInfo struct {
	Name                     string            `json:"name"`
	Enabled                  bool              `json:"enabled"`
	Transport                string            `json:"transport"`
	Command                  string            `json:"command,omitempty"`
	Args                     []string          `json:"args,omitempty"`
	Env                      map[string]string `json:"env,omitempty"`
	URL                      string            `json:"url,omitempty"`
	Headers                  map[string]string `json:"headers,omitempty"`
	Timeout                  int               `json:"timeout,omitempty"`
	ConnectTimeout           int               `json:"connect_timeout,omitempty"`
	SupportsParallelToolCall bool              `json:"supports_parallel_tool_calls,omitempty"`
	raw                      map[string]any
}

type HermesConfig struct {
	RuntimeRoot string
	Home        string
	WorkDir     string
	PythonPath  string
}

const hermesRuntimeRepairMessage = "Hermes 运行时未就绪。源码开发请在仓库根目录运行 node desktop/scripts/ensure-hermes-runtime.mjs 后重启后端。桌面安装版请重新安装应用。"

type HermesRuntime struct {
	runtimeRoot string
	home        string
	workDir     string
	pythonPath  string

	mu                sync.RWMutex
	configMu          sync.Mutex
	reasoningMu       sync.Mutex
	reasoningResolved map[string]ReasoningCapability
	llm               appsettings.LLM
	configured        bool
	hasAPIKey         bool
}

func NewHermesRuntime(cfg HermesConfig) *HermesRuntime {
	runtimeRoot := strings.TrimSpace(cfg.RuntimeRoot)
	home := strings.TrimSpace(cfg.Home)
	workDir := strings.TrimSpace(cfg.WorkDir)
	pythonPath := strings.TrimSpace(cfg.PythonPath)
	if pythonPath == "" && runtimeRoot != "" {
		pythonPath = BundledHermesPython(runtimeRoot)
	}
	return &HermesRuntime{
		runtimeRoot: runtimeRoot,
		home:        home,
		workDir:     workDir,
		pythonPath:  pythonPath,
	}
}

func (r *HermesRuntime) Status() Status {
	r.mu.RLock()
	configured := r.configured
	hasAPIKey := r.hasAPIKey
	r.mu.RUnlock()

	status := Status{Runtime: "hermes", Configured: configured, APIKeyConfigured: hasAPIKey, Version: r.runtimeVersion()}
	if r.pythonPath == "" {
		status.Message = hermesRuntimeRepairMessage
		return status
	}
	if r.runtimeRoot != "" && r.pythonPath == BundledHermesPython(r.runtimeRoot) {
		if !HasBundledHermesRuntime(r.runtimeRoot) {
			status.Message = hermesRuntimeRepairMessage
			return status
		}
	} else if info, err := os.Stat(r.pythonPath); err != nil || info.IsDir() {
		status.Message = "Hermes 指定的 Python 不可用，请检查 A_STOCK_HERMES_PYTHON。"
		return status
	}
	status.Available = true
	if !configured {
		status.Message = "请先配置 Hermes 使用的模型"
	}
	return status
}

func (r *HermesRuntime) responseTimeoutSeconds() int {
	r.mu.RLock()
	seconds := r.llm.ResponseTimeoutSeconds
	r.mu.RUnlock()
	return appsettings.NormalizeLLMResponseTimeoutSeconds(seconds)
}

// ModelAPIKey returns the protected provider key for model requests and
// discovery. Only the explicit settings reveal action may return it to the
// client; ordinary responses and logs must never include the value.
func (r *HermesRuntime) ModelAPIKey() (string, error) {
	if strings.TrimSpace(r.home) == "" {
		return "", errors.New("Hermes 用户目录未配置")
	}
	return readEnvValue(filepath.Join(r.home, ".env"), modelAPIKeyEnvName)
}

// SyncLLM writes the app's model selection into Hermes' own config.yaml and
// writes secrets only into Hermes' .env. A nil apiKeyUpdate retains the
// existing MODEL_API_KEY; a pointer to an empty string clears it.
func (r *HermesRuntime) SyncLLM(cfg appsettings.LLM, apiKeyUpdate *string) error {
	return r.syncLLM(cfg, "active", apiKeyUpdate)
}

// SyncLLMProfile activates a profile and makes its key the Hermes runtime key.
func (r *HermesRuntime) SyncLLMProfile(cfg appsettings.LLM, profileID string, apiKeyUpdate *string) error {
	if strings.TrimSpace(profileID) == "" {
		profileID = "active"
	}
	return r.syncLLM(cfg, profileID, apiKeyUpdate)
}

func (r *HermesRuntime) syncLLM(cfg appsettings.LLM, profileID string, apiKeyUpdate *string) error {
	if strings.TrimSpace(r.home) == "" {
		return errors.New("Hermes 用户目录未配置")
	}
	if err := os.MkdirAll(r.home, 0o700); err != nil {
		return fmt.Errorf("创建 Hermes 用户目录: %w", err)
	}
	r.configMu.Lock()
	defer r.configMu.Unlock()

	envPath := filepath.Join(r.home, ".env")
	profileKeyName := profileKeyEnvName(profileID)
	existingKey, err := readEnvValue(envPath, profileKeyName)
	if err != nil {
		return err
	}
	if profileID == "active" {
		// Legacy installations only have MODEL_API_KEY. Keep it as the
		// active profile's key until the first profile-aware save.
		if existingKey == "" {
			existingKey, err = readEnvValue(envPath, modelAPIKeyEnvName)
			if err != nil {
				return err
			}
		}
	}
	effectiveKey := existingKey
	if apiKeyUpdate != nil {
		effectiveKey = strings.TrimSpace(*apiKeyUpdate)
		if strings.ContainsAny(effectiveKey, "\r\n") {
			return errors.New("模型 API Key 不能包含换行")
		}
		if err := writeEnvValue(envPath, profileKeyName, effectiveKey); err != nil {
			return err
		}
	} else if _, statErr := os.Stat(envPath); errors.Is(statErr, os.ErrNotExist) {
		if err := writeEnvValue(envPath, profileKeyName, ""); err != nil {
			return err
		}
	}
	// MODEL_API_KEY is always the currently activated profile's key. This is
	// what the Hermes child process reads, while profile-specific variables
	// retain the other connections for later switching.
	if err := writeEnvValue(envPath, modelAPIKeyEnvName, effectiveKey); err != nil {
		return err
	}

	normalized := normalizeLLM(cfg)
	// Hermes resolves stale timeouts by provider ID. The app uses a custom
	// provider profile whose runtime ID can differ from the managed YAML key,
	// so also write the documented environment fallback to cover that path.
	if err := writeEnvValue(envPath, staleTimeoutEnvName, strconv.Itoa(normalized.ResponseTimeoutSeconds)); err != nil {
		return err
	}
	configText, err := r.renderMergedConfig(normalized)
	if err != nil {
		return err
	}
	if err := writeSecureFile(filepath.Join(r.home, "config.yaml"), []byte(configText)); err != nil {
		return fmt.Errorf("写入 Hermes 模型配置: %w", err)
	}

	configured := normalized.Model != "" && normalized.BaseURL != "" && (normalized.Provider == "custom" || effectiveKey != "")
	r.mu.Lock()
	r.llm = normalized
	r.configured = configured
	r.hasAPIKey = effectiveKey != ""
	r.mu.Unlock()
	return nil
}

// StoreLLMProfileKey updates only a non-active profile's secret.
func (r *HermesRuntime) StoreLLMProfileKey(profileID string, apiKeyUpdate *string) error {
	if strings.TrimSpace(r.home) == "" {
		return errors.New("Hermes 用户目录未配置")
	}
	if strings.TrimSpace(profileID) == "" {
		return errors.New("模型配置 ID 不能为空")
	}
	r.configMu.Lock()
	defer r.configMu.Unlock()
	if err := os.MkdirAll(r.home, 0o700); err != nil {
		return fmt.Errorf("创建 Hermes 用户目录: %w", err)
	}
	if apiKeyUpdate == nil {
		return nil
	}
	value := strings.TrimSpace(*apiKeyUpdate)
	if strings.ContainsAny(value, "\r\n") {
		return errors.New("模型 API Key 不能包含换行")
	}
	return writeEnvValue(filepath.Join(r.home, ".env"), profileKeyEnvName(profileID), value)
}

func (r *HermesRuntime) ModelAPIKeyForProfile(profileID string) (string, error) {
	if strings.TrimSpace(r.home) == "" {
		return "", errors.New("Hermes 用户目录未配置")
	}
	if strings.TrimSpace(profileID) == "" || profileID == "active" {
		return r.ModelAPIKey()
	}
	value, err := readEnvValue(filepath.Join(r.home, ".env"), profileKeyEnvName(profileID))
	if err != nil {
		return "", err
	}
	return value, nil
}

func profileKeyEnvName(profileID string) string {
	profileID = strings.TrimSpace(profileID)
	if profileID == "" || profileID == "active" {
		return modelAPIKeyEnvName
	}
	var b strings.Builder
	for _, r := range profileID {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return modelProfileKeyPrefix + b.String()
}

func (r *HermesRuntime) AgentSettings() (AgentSettings, error) {
	if strings.TrimSpace(r.home) == "" {
		return AgentSettings{}, errors.New("Hermes 用户目录未配置")
	}
	config, err := r.readConfigMap()
	if err != nil {
		return AgentSettings{}, err
	}
	disabled := map[string]bool{}
	if skills, ok := stringMap(config["skills"]); ok {
		for _, name := range stringSlice(skills["disabled"]) {
			disabled[name] = true
		}
	}
	capability := r.reasoningCapability(reasoningLLM(config))
	settings := AgentSettings{ReasoningContext: reasoningContext(config), ReasoningEffort: capability.Normalize(storedReasoningEffort(config)), Reasoning: capability, Skills: discoverSkills(filepath.Join(r.home, "skills"))}
	for index := range settings.Skills {
		settings.Skills[index].Enabled = !disabled[settings.Skills[index].Name]
	}
	if servers, ok := stringMap(config["mcp_servers"]); ok {
		for name, value := range servers {
			serverConfig, ok := stringMap(value)
			if !ok {
				continue
			}
			server := MCPServerInfo{
				Name:                     name,
				Enabled:                  boolValue(serverConfig["enabled"], true),
				Command:                  stringValue(serverConfig["command"]),
				Args:                     stringSlice(serverConfig["args"]),
				Env:                      stringStringMap(serverConfig["env"]),
				URL:                      stringValue(serverConfig["url"]),
				Headers:                  stringStringMap(serverConfig["headers"]),
				Timeout:                  intValue(serverConfig["timeout"]),
				ConnectTimeout:           intValue(serverConfig["connect_timeout"]),
				SupportsParallelToolCall: boolValue(serverConfig["supports_parallel_tool_calls"], false),
				raw:                      cloneStringAnyMap(serverConfig),
			}
			server.Transport = strings.ToLower(strings.TrimSpace(stringValue(serverConfig["transport"])))
			if server.Transport == "" {
				if server.URL != "" {
					server.Transport = "http"
				} else {
					server.Transport = "stdio"
				}
			}
			settings.MCPServers = append(settings.MCPServers, server)
		}
	}
	slices.SortFunc(settings.MCPServers, func(a, b MCPServerInfo) int { return strings.Compare(a.Name, b.Name) })
	return settings, nil
}

func (r *HermesRuntime) SyncAgentSettings(settings AgentSettings) error {
	if strings.TrimSpace(r.home) == "" {
		return errors.New("Hermes 用户目录未配置")
	}
	r.configMu.Lock()
	defer r.configMu.Unlock()
	config, err := r.readConfigMap()
	if err != nil {
		return err
	}
	if settings.ReasoningContext != "" && settings.ReasoningContext != reasoningContext(config) {
		return ErrReasoningContextChanged
	}
	reasoningEffort := strings.ToLower(strings.TrimSpace(settings.ReasoningEffort))
	if reasoningEffort == "" {
		reasoningEffort = r.reasoningCapability(reasoningLLM(config)).Default
	}
	if !IsValidReasoningEffort(reasoningEffort) {
		return fmt.Errorf("无效的 Hermes 思考等级: %s", settings.ReasoningEffort)
	}
	if err := r.validateReasoning(config, reasoningEffort); err != nil {
		return err
	}
	r.applyReasoning(config, reasoningLLM(config), reasoningEffort)

	skills, _ := stringMap(config["skills"])
	if skills == nil {
		skills = map[string]any{}
	}
	disabled := make([]string, 0)
	knownSkills := map[string]bool{}
	for _, skill := range settings.Skills {
		name := strings.TrimSpace(skill.Name)
		knownSkills[name] = true
		if !skill.Enabled {
			disabled = append(disabled, name)
		}
	}
	for _, name := range stringSlice(skills["disabled"]) {
		if name = strings.TrimSpace(name); name != "" && !knownSkills[name] {
			disabled = append(disabled, name)
		}
	}
	slices.Sort(disabled)
	disabled = slices.Compact(disabled)
	skills["disabled"] = disabled
	if _, ok := skills["creation_nudge_interval"]; !ok {
		skills["creation_nudge_interval"] = 0
	}
	config["skills"] = skills
	servers := map[string]any{}
	for _, server := range settings.MCPServers {
		entry := cloneStringAnyMap(server.raw)
		if entry == nil {
			entry = map[string]any{}
		}
		entry["enabled"] = server.Enabled
		if server.Transport == "stdio" {
			delete(entry, "url")
			delete(entry, "headers")
			delete(entry, "transport")
			entry["command"] = strings.TrimSpace(server.Command)
			if len(server.Args) > 0 {
				entry["args"] = server.Args
			} else {
				delete(entry, "args")
			}
			if len(server.Env) > 0 {
				entry["env"] = server.Env
			} else {
				delete(entry, "env")
			}
		} else {
			delete(entry, "command")
			delete(entry, "args")
			delete(entry, "env")
			entry["url"] = strings.TrimSpace(server.URL)
			if server.Transport == "sse" {
				entry["transport"] = "sse"
			} else {
				delete(entry, "transport")
			}
			if len(server.Headers) > 0 {
				entry["headers"] = server.Headers
			} else {
				delete(entry, "headers")
			}
		}
		if server.Timeout > 0 {
			entry["timeout"] = server.Timeout
		} else {
			delete(entry, "timeout")
		}
		if server.ConnectTimeout > 0 {
			entry["connect_timeout"] = server.ConnectTimeout
		} else {
			delete(entry, "connect_timeout")
		}
		if server.SupportsParallelToolCall {
			entry["supports_parallel_tool_calls"] = true
		} else {
			delete(entry, "supports_parallel_tool_calls")
		}
		servers[strings.TrimSpace(server.Name)] = entry
	}
	config["mcp_servers"] = servers
	return r.writeConfigMap(config)
}

func (r *HermesRuntime) Start(ctx context.Context) (Process, error) {
	process, err := r.start(ctx, "", promptProcessOptions{})
	if err != nil {
		return nil, err
	}
	return wrapHermesChatProcess(ctx, process), nil
}

func (r *HermesRuntime) start(ctx context.Context, browserStatePath string, options promptProcessOptions) (Process, error) {
	status := r.Status()
	if !status.Available {
		return nil, errors.New(firstNonEmpty(status.Message, "Hermes 运行时不可用"))
	}
	if strings.TrimSpace(r.home) == "" {
		return nil, errors.New("Hermes 用户目录未配置")
	}
	processEnv, err := r.processEnvironment(browserStatePath, options)
	if err != nil {
		return nil, err
	}

	// Snapshot the effective policy at process creation so model/effort changes
	// cannot alter an already running request.
	r.configMu.Lock()
	config, configErr := r.readConfigMap()
	if configPath := options.env["HERMES_CONFIG"]; configPath != "" {
		var data []byte
		data, configErr = os.ReadFile(configPath)
		if configErr == nil {
			config = map[string]any{}
			configErr = yaml.Unmarshal(data, &config)
		}
	}
	if configErr == nil {
		r.applyReasoning(config, reasoningLLM(config), storedReasoningEffort(config))
	}
	r.configMu.Unlock()
	if configErr != nil {
		return nil, configErr
	}
	policy, err := json.Marshal(config["easy_stock_reasoning"])
	if err != nil {
		return nil, err
	}
	processEnv = setEnv(processEnv, "EASY_STOCK_REASONING_POLICY", string(policy))
	cmd := exec.CommandContext(ctx, r.pythonPath, "-c", reasoningLauncher)
	IsolateProcess(cmd)
	cmd.Dir = firstExistingDirectory(options.workDir, r.workDir, r.home)
	cmd.Env = processEnv
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		_ = stderr.Close()
		return nil, fmt.Errorf("启动 Hermes: %w", err)
	}
	return &commandProcess{cmd: cmd, stdin: stdin, stdout: stdout, stderr: stderr}, nil
}

func (r *HermesRuntime) processEnvironment(browserStatePath string, options promptProcessOptions) ([]string, error) {
	modelAPIKey, err := readEnvValue(filepath.Join(r.home, ".env"), modelAPIKeyEnvName)
	if err != nil {
		return nil, err
	}
	values := hermesEnvironment(os.Environ(), r.home, r.workDir, filepath.Dir(r.pythonPath))
	// Hermes' TUI gateway resolves provider key_env values from the process
	// environment. Explicitly mirror the protected Hermes .env value and
	// override any ambient shell value so the application's setting is the
	// single source of truth, including after the key is cleared.
	values = setEnv(values, modelAPIKeyEnvName, modelAPIKey)
	if browserStatePath != "" {
		absolutePath, err := filepath.Abs(browserStatePath)
		if err != nil {
			return nil, fmt.Errorf("解析浏览器登录态路径: %w", err)
		}
		info, err := os.Stat(absolutePath)
		if err != nil || info.IsDir() {
			return nil, errors.New("雪球浏览器登录态不存在，请先在设置中登录")
		}
		values = setEnv(values, "AGENT_BROWSER_STATE", absolutePath)
		// agent-browser rejects storage_state and a persistent profile used at
		// the same time. The Hermes task session is already isolated, so this
		// browser run must use only the explicitly selected storage state.
		values = unsetEnv(values, "AGENT_BROWSER_PROFILE")
	}
	for _, key := range options.unset {
		values = unsetEnv(values, key)
	}
	for key, value := range options.env {
		values = setEnv(values, key, value)
	}
	return values, nil
}

func (r *HermesRuntime) Prompt(ctx context.Context, prompt string) (PromptResult, error) {
	return r.prompt(ctx, prompt, "", PromptOptions{})
}

func (r *HermesRuntime) PromptWithOptions(ctx context.Context, prompt string, options PromptOptions) (PromptResult, error) {
	if options.AutoApprove && !options.Sandbox {
		return PromptResult{}, errors.New("Hermes 自动授权只能在隔离沙箱中启用")
	}
	return r.prompt(ctx, prompt, "", options)
}

func (r *HermesRuntime) PromptWithOptionsAndBrowserState(ctx context.Context, prompt, storageStatePath string, options PromptOptions) (PromptResult, error) {
	if strings.TrimSpace(storageStatePath) == "" {
		return PromptResult{}, errors.New("浏览器登录态路径不能为空")
	}
	options.BrowserStatePath = strings.TrimSpace(storageStatePath)
	return r.prompt(ctx, prompt, options.BrowserStatePath, options)
}

func (r *HermesRuntime) PromptWithBrowserState(ctx context.Context, prompt, storageStatePath string) (PromptResult, error) {
	if strings.TrimSpace(storageStatePath) == "" {
		return PromptResult{}, errors.New("浏览器登录态路径不能为空")
	}
	return r.prompt(ctx, prompt, strings.TrimSpace(storageStatePath), PromptOptions{})
}

func (r *HermesRuntime) prompt(ctx context.Context, prompt, browserStatePath string, options PromptOptions) (PromptResult, error) {
	if strings.TrimSpace(prompt) == "" {
		return PromptResult{}, errors.New("Hermes 提示词不能为空")
	}
	status := r.Status()
	if !status.Available {
		return PromptResult{}, errors.New(firstNonEmpty(status.Message, "Hermes 运行时不可用"))
	}
	if !status.Configured {
		return PromptResult{}, errors.New(firstNonEmpty(status.Message, "请先配置 Hermes 模型"))
	}

	processOptions := promptProcessOptions{}
	var sandbox *promptSandbox
	var err error
	if options.BrowserStatePath != "" {
		browserStatePath = options.BrowserStatePath
	}
	if options.Sandbox {
		sandbox, err = r.preparePromptSandbox(options)
		if err != nil {
			return PromptResult{}, err
		}
		defer sandbox.close()
		processOptions = sandbox.process
	}
	if err := configurePromptTimeouts(ctx, options, &processOptions); err != nil {
		return PromptResult{}, err
	}
	process, err := r.start(ctx, browserStatePath, processOptions)
	if err != nil {
		return PromptResult{}, err
	}
	promptContext, cancelPrompt := context.WithCancel(ctx)
	defer func() {
		cancelPrompt()
		_ = process.Stop()
		_ = process.Wait()
	}()
	diagnostics := newTailBuffer(hermesErrorTailSize)
	diagnosticsDone := make(chan struct{})
	go func() {
		_, _ = io.Copy(diagnostics, process.Errors())
		close(diagnosticsDone)
	}()

	type lineResult struct {
		line []byte
		err  error
	}
	lines := make(chan lineResult, 1)
	go func() {
		scanner := bufio.NewScanner(process.Output())
		scanner.Buffer(make([]byte, 64<<10), 4<<20)
		for scanner.Scan() {
			line := append([]byte(nil), scanner.Bytes()...)
			select {
			case lines <- lineResult{line: line}:
			case <-promptContext.Done():
				return
			}
		}
		select {
		case lines <- lineResult{err: scanner.Err()}:
		case <-promptContext.Done():
		}
	}()

	writeRPC := func(id, method string, params map[string]any) error {
		data, marshalErr := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
		if marshalErr != nil {
			return marshalErr
		}
		data = append(data, '\n')
		_, writeErr := process.Input().Write(data)
		return writeErr
	}
	writeRPCResult := func(id string, result map[string]any) error {
		data, marshalErr := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
		if marshalErr != nil {
			return marshalErr
		}
		data = append(data, '\n')
		_, writeErr := process.Input().Write(data)
		return writeErr
	}

	created := false
	submitted := false
	result := PromptResult{}
	var streamed strings.Builder
	watchdog := newPromptWatchdog(options)
	defer watchdog.close()
	failure := func(err error) (PromptResult, error) {
		if result.Content == "" {
			result.Content = streamed.String()
		}
		result.Progress = watchdog.snapshot()
		return result, err
	}
	approvalSequence := 0
	for {
		select {
		case <-ctx.Done():
			return failure(ctx.Err())
		case <-watchdog.channel():
			err := watchdog.timeout()
			if timeout, ok := err.(*PromptTimeoutError); ok {
				key, _ := r.ModelAPIKey()
				detail := sanitizeHermesDiagnostic(diagnostics.String(), key)
				if len(detail) > 1200 {
					detail = detail[len(detail)-1200:]
				}
				timeout.RuntimeDetail = detail
			}
			return failure(err)
		case item := <-lines:
			if item.err != nil {
				waitForDiagnostics(diagnosticsDone)
				return failure(r.hermesFailure(fmt.Sprintf("Hermes 会话结束: %v", item.err), diagnostics.String()))
			}
			if len(item.line) == 0 {
				waitForDiagnostics(diagnosticsDone)
				return failure(r.hermesFailure("Hermes 会话意外结束", diagnostics.String()))
			}
			var frame rpcFrame
			if err := json.Unmarshal(item.line, &frame); err != nil {
				continue
			}
			if frame.Error != nil {
				return failure(r.hermesFailure(fmt.Sprintf("Hermes: %s", frame.Error.Message), diagnostics.String()))
			}
			watchdog.observe(frame)
			result.Progress = watchdog.snapshot()
			if err := watchdog.retryLimitError(); err != nil {
				return failure(err)
			}
			if usage := usageFromFrame(frame); usage.TotalTokens > 0 {
				result.Usage = usage
			}
			if eventType(frame) == "gateway.ready" && !created {
				created = true
				sessionWorkDir := firstNonEmpty(processOptions.workDir, r.workDir)
				if err := writeRPC("1", "session.create", map[string]any{"cwd": sessionWorkDir}); err != nil {
					return failure(err)
				}
				continue
			}
			if frame.ID == "1" && frame.Result != nil && !submitted {
				result.SessionID = stringValue(frame.Result["session_id"])
				result.StoredSessionID = firstNonEmpty(stringValue(frame.Result["stored_session_id"]), result.SessionID)
				if result.SessionID == "" {
					return failure(errors.New("Hermes 未返回会话 ID"))
				}
				submitted = true
				if err := writeRPC("2", "prompt.submit", map[string]any{"session_id": result.SessionID, "text": prompt}); err != nil {
					return failure(err)
				}
				continue
			}
			switch eventType(frame) {
			case "gateway.error":
				return failure(r.hermesFailure(firstNonEmpty(eventText(frame, "message"), "Hermes 运行时启动失败"), diagnostics.String()))
			case "approval":
				if !options.AutoApprove || frame.ID == "" {
					continue
				}
				if err := writeRPCResult(frame.ID, map[string]any{"choice": "session"}); err != nil {
					return failure(fmt.Errorf("Hermes 自动授权失败: %w", err))
				}
			case "clarify":
				// One-shot backend tasks have no interactive renderer. An empty answer
				// preserves the pre-0.21 behavior while acknowledging the new request
				// frame so the gateway can continue or skip the clarification.
				if frame.ID != "" {
					clarifyResult := map[string]any{"answer": ""}
					if _, batched := frame.Params["questions"]; batched {
						clarifyResult = map[string]any{"answers": map[string]string{}}
					}
					if err := writeRPCResult(frame.ID, clarifyResult); err != nil {
						return failure(fmt.Errorf("Hermes 澄清请求响应失败: %w", err))
					}
				}
			case "approval.request":
				if !options.AutoApprove {
					continue
				}
				approvalSequence++
				sessionID := firstNonEmpty(stringValue(frame.Params["session_id"]), result.SessionID)
				if sessionID == "" {
					return failure(errors.New("Hermes 自动授权请求缺少会话 ID"))
				}
				if err := writeRPC(fmt.Sprintf("approval-%d", approvalSequence), "approval.respond", map[string]any{
					"session_id": sessionID,
					"choice":     "session",
				}); err != nil {
					return failure(fmt.Errorf("Hermes 自动授权失败: %w", err))
				}
			case "message.delta":
				streamed.WriteString(firstNonEmpty(eventText(frame, "delta"), eventText(frame, "text")))
			case "message.complete":
				if err := messageCompleteProtocolError(frame); err != nil {
					return failure(err)
				}
				result.Content = strings.TrimSpace(firstNonEmpty(eventText(frame, "content"), eventText(frame, "text"), streamed.String()))
				if status := strings.ToLower(strings.TrimSpace(eventText(frame, "status"))); status == "error" || status == "failed" {
					rawErr := strings.TrimSpace(firstNonEmpty(eventText(frame, "error"), result.Content))
					if err := embeddedModelResponseError(rawErr); err != nil {
						return failure(err)
					}
					if rawErr != "" {
						if err := embeddedModelResponseError("API call failed: " + rawErr); err != nil {
							return failure(err)
						}
					}
					return failure(r.hermesFailure(firstNonEmpty(rawErr, "Hermes 执行失败"), diagnostics.String()))
				}
				if result.Content == "" {
					return failure(errors.New("Hermes 没有返回有效内容"))
				}
				if err := embeddedModelResponseError(result.Content); err != nil {
					return failure(err)
				}
				return result, nil
			case "message.error", "session.error", "run.error":
				return failure(r.hermesFailure(firstNonEmpty(eventText(frame, "message"), "Hermes 执行失败"), diagnostics.String()))
			}
		}
	}
}

// Only recognized transient transport failures are eligible for bounded host
// retry. Auth, quota, model and unknown failures keep their actionable errors.
var ErrModelTransport = errors.New("模型临时连接失败")

var providerErrorEnvelopeKeys = map[string]bool{
	"code":        true,
	"detail":      true,
	"details":     true,
	"err_code":    true,
	"err_msg":     true,
	"error":       true,
	"error_code":  true,
	"error_msg":   true,
	"error_type":  true,
	"id":          true,
	"message":     true,
	"msg":         true,
	"param":       true,
	"req_id":      true,
	"request_id":  true,
	"status":      true,
	"status_code": true,
	"success":     true,
	"type":        true,
}

func extractJSONErrorEnvelope(raw string) (string, bool) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &obj); err != nil || len(obj) == 0 {
		return "", false
	}
	for key := range obj {
		if !providerErrorEnvelopeKeys[strings.ToLower(strings.TrimSpace(key))] {
			return "", false
		}
	}
	hasNonNull := func(keys ...string) bool {
		for _, k := range keys {
			for actual, val := range obj {
				if strings.EqualFold(actual, k) {
					trimmed := strings.TrimSpace(string(val))
					if trimmed != "" && trimmed != "null" && trimmed != "{}" && trimmed != `""` {
						return true
					}
				}
			}
		}
		return false
	}
	hasErrorField := hasNonNull("error")
	hasCodeAndMessage := hasNonNull("code", "error_code", "err_code", "status", "status_code") &&
		hasNonNull("message", "msg", "error_msg", "err_msg", "detail")
	hasErrorType := false
	for actual, val := range obj {
		if strings.EqualFold(actual, "type") && strings.EqualFold(strings.Trim(string(val), `" `), "error") {
			hasErrorType = true
		}
	}
	if !hasErrorField && !hasCodeAndMessage && !(hasErrorType && hasNonNull("message", "msg", "detail")) {
		return "", false
	}
	return strings.ToLower(raw), true
}

func hasGatewayErrorPrefix(value string) bool {
	for _, prefix := range []string{
		"api call failed",
		"http 400",
		"http 401",
		"http 403",
		"http 404",
		"http 429",
		"http 500",
		"http 502",
		"http 503",
		"http 504",
		"error:",
		"model_not_found",
		"unknown provider for model",
		"model not found",
		"invalid_api_key",
		"invalid api key",
		"rate limit exceeded",
		"model_cooldown",
	} {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	// Hermes 0.22+ formats exhausted turn failures via turn_failure_copy.py
	// with deterministic CLI recovery hints and a trailing "Provider said:" line.
	if strings.Contains(value, "`hermes fallback add`") ||
		strings.Contains(value, "\n\nprovider said:") ||
		strings.Contains(value, "rejected your api key, so the model can't be reached") ||
		strings.Contains(value, "rejected your sign-in, so the model can't be reached") ||
		(strings.HasPrefix(value, "model '") && strings.Contains(value, "pick a different model with /model")) {
		return true
	}
	return false
}

func messageCompleteProtocolError(frame rpcFrame) error {
	status := strings.ToLower(strings.TrimSpace(eventText(frame, "status")))
	reason := strings.ToLower(strings.TrimSpace(eventText(frame, "failure_reason")))
	errMsg := strings.TrimSpace(eventText(frame, "error"))
	payload, _ := frame.Params["payload"].(map[string]any)
	surface, _ := frame.Params["error_surface"].(map[string]any)
	if surface == nil && payload != nil {
		surface, _ = payload["error_surface"].(map[string]any)
	}
	if reason == "" && surface != nil {
		reason = strings.ToLower(strings.TrimSpace(stringValue(surface["code"])))
	}
	_, hasBilling := frame.Params["billing"].(map[string]any)
	if !hasBilling && payload != nil {
		_, hasBilling = payload["billing"].(map[string]any)
	}
	if status != "error" && reason == "" && errMsg == "" && !hasBilling {
		return nil
	}
	switch reason {
	case "model_not_found":
		return errors.New("Hermes 当前模型不可用，请在设置中切换可用模型或检查模型名称")
	case "auth", "auth_permanent":
		lowerErr := strings.ToLower(errMsg)
		if strings.Contains(lowerErr, "oauth") || strings.Contains(lowerErr, "auth_unavailable") {
			return errors.New("Hermes 上游模型授权已失效或暂无可用授权，请在模型服务端恢复连接后重试")
		}
		return errors.New("Hermes 模型鉴权失败，请在系统设置中更新 API Key")
	case "rate_limit", "upstream_rate_limit", "billing", "billing_unverified":
		return errors.New("Hermes 模型接口请求过于频繁或额度不足，请稍后重试并检查账户额度")
	case "server_error", "overloaded", "timeout", "gateway_connection":
		return fmt.Errorf("Hermes 上游模型调用失败：%w；未取得有效分析内容", ErrModelTransport)
	case "provider_policy_blocked", "data_policy_denied", "upstream_blocked":
		return errors.New("Hermes 模型接口拒绝访问，请检查 API Key 权限和模型权限")
	case "context_overflow", "payload_too_large":
		return errors.New("Hermes 模型上下文超出长度上限，请精简输入后重试")
	}
	if hasBilling {
		return errors.New("Hermes 模型接口请求过于频繁或额度不足，请稍后重试并检查账户额度")
	}
	if errMsg != "" {
		if classified := embeddedModelResponseError(errMsg); classified != nil {
			return classified
		}
		if classified := embeddedModelResponseError("API call failed: " + errMsg); classified != nil {
			return classified
		}
	}
	if content := strings.TrimSpace(firstNonEmpty(eventText(frame, "content"), eventText(frame, "text"))); content != "" {
		if classified := embeddedModelResponseError(content); classified != nil {
			return classified
		}
	}
	return errors.New("Hermes 上游模型调用失败，请检查模型服务连接；该响应不是有效分析内容")
}

func embeddedModelResponseError(content string) error {
	raw := strings.TrimSpace(content)
	if raw == "" {
		return nil
	}
	value := ""
	fromEnvelope := false
	if json.Valid([]byte(raw)) {
		envelope, ok := extractJSONErrorEnvelope(raw)
		if !ok {
			return nil
		}
		value = envelope
		fromEnvelope = true
	} else {
		lower := strings.ToLower(raw)
		if !hasGatewayErrorPrefix(lower) {
			return nil
		}
		value = lower
	}

	switch {
	case strings.Contains(value, "model_not_found"), strings.Contains(value, "unknown provider for model"), strings.Contains(value, "model not found"),
		strings.HasPrefix(value, "model '") && strings.Contains(value, "pick a different model with /model"):
		return errors.New("Hermes 当前模型不可用，请在设置中切换可用模型或检查模型名称")
	case (strings.HasPrefix(value, "api call failed") && (strings.Contains(value, "auth_unavailable") || strings.Contains(value, "invalidated oauth"))),
		strings.Contains(value, "rejected your sign-in, so the model can't be reached"):
		return errors.New("Hermes 上游模型授权已失效或暂无可用授权，请在模型服务端恢复连接后重试")
	case strings.HasPrefix(value, "http 401"), strings.Contains(value, "invalid_api_key"), strings.Contains(value, "invalid api key"),
		strings.Contains(value, "rejected your api key, so the model can't be reached"):
		return errors.New("Hermes 模型鉴权失败，请在系统设置中更新 API Key")
	case strings.HasPrefix(value, "http 403"):
		return errors.New("Hermes 模型接口拒绝访问，请检查 API Key 权限和模型权限")
	case strings.HasPrefix(value, "http 429"),
		strings.Contains(value, "rate limit exceeded"),
		strings.Contains(value, "model_cooldown"),
		strings.Contains(value, "rate-limited every one of"),
		strings.Contains(value, "is rate-limiting requests right now"),
		strings.Contains(value, "usage limit resets in"),
		(fromEnvelope || strings.HasPrefix(value, "api call failed") || strings.Contains(value, "`hermes fallback add`")) && (strings.Contains(value, "cooling down") || strings.Contains(value, "all credentials") || strings.Contains(value, "429")):
		return errors.New("Hermes 模型接口请求过于频繁或额度不足，请稍后重试并检查账户额度")
	case (strings.HasPrefix(value, "api call failed") || strings.HasPrefix(value, "http 502") || strings.HasPrefix(value, "http 503") || strings.HasPrefix(value, "http 504") || strings.Contains(value, "`hermes fallback add`") || strings.Contains(value, "\n\nprovider said:")) &&
		(transientModelTransport(value) || strings.Contains(value, "temporarily unavailable") || strings.Contains(value, "didn't respond in time") || strings.Contains(value, "returned a server error") || strings.Contains(value, "reported it was overloaded")):
		return fmt.Errorf("Hermes 上游模型调用失败：%w；未取得有效分析内容", ErrModelTransport)
	case strings.HasPrefix(value, "api call failed"), strings.Contains(value, "`hermes fallback add`"), strings.Contains(value, "\n\nprovider said:"):
		return errors.New("Hermes 上游模型调用失败，请检查模型服务连接；该响应不是有效分析内容")
	default:
		return nil
	}
}

func transientModelTransport(value string) bool {
	for _, marker := range []string{"broken pipe", "connection reset", "connection aborted", "connection refused", "remote disconnected", "server disconnected", "read timed out", "connect timeout", "non-streaming api call timed out", "http 502", "http 503", "http 504"} {
		if strings.Contains(value, marker) {
			return true
		}
	}
	return false
}

type tailBuffer struct {
	mu    sync.Mutex
	limit int
	data  []byte
}

func newTailBuffer(limit int) *tailBuffer {
	return &tailBuffer{limit: limit}
}

func (b *tailBuffer) Write(value []byte) (int, error) {
	written := len(value)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.limit <= 0 {
		return written, nil
	}
	if len(value) >= b.limit {
		b.data = append(b.data[:0], value[len(value)-b.limit:]...)
		return written, nil
	}
	b.data = append(b.data, value...)
	if overflow := len(b.data) - b.limit; overflow > 0 {
		copy(b.data, b.data[overflow:])
		b.data = b.data[:b.limit]
	}
	return written, nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(append([]byte(nil), b.data...))
}

func waitForDiagnostics(done <-chan struct{}) {
	select {
	case <-done:
	case <-time.After(150 * time.Millisecond):
	}
}

func (r *HermesRuntime) hermesFailure(summary, diagnostic string) error {
	apiKey, _ := r.ModelAPIKey()
	summary = sanitizeHermesDiagnostic(summary, apiKey)
	diagnostic = sanitizeHermesDiagnostic(diagnostic, apiKey)
	if diagnostic == "" {
		return errors.New(summary)
	}
	return fmt.Errorf("%s\n运行时详情：%s", summary, diagnostic)
}

func sanitizeHermesDiagnostic(value, apiKey string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\r\n", "\n"))
	if apiKey != "" {
		value = strings.ReplaceAll(value, apiKey, "[REDACTED]")
	}
	return diagnosticSecretPattern.ReplaceAllString(value, "$1[REDACTED]")
}

type commandProcess struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	stderr io.ReadCloser
	once   sync.Once
}

func (p *commandProcess) Input() io.WriteCloser { return p.stdin }
func (p *commandProcess) Output() io.ReadCloser { return p.stdout }
func (p *commandProcess) Errors() io.ReadCloser { return p.stderr }
func (p *commandProcess) Wait() error           { return p.cmd.Wait() }
func (p *commandProcess) Stop() error {
	var result error
	p.once.Do(func() {
		_ = p.stdin.Close()
		if p.cmd.Process != nil {
			result = killProcessTree(p.cmd)
		}
	})
	return result
}

type rpcFrame struct {
	ID     string         `json:"id"`
	Method string         `json:"method"`
	Params map[string]any `json:"params"`
	Result map[string]any `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func eventType(frame rpcFrame) string {
	if frame.Method == "event" {
		return stringValue(frame.Params["type"])
	}
	return frame.Method
}

func eventText(frame rpcFrame, key string) string {
	if value := stringValue(frame.Params[key]); value != "" {
		return value
	}
	payload, _ := frame.Params["payload"].(map[string]any)
	return stringValue(payload[key])
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}

func normalizeLLM(cfg appsettings.LLM) appsettings.LLM {
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if provider == "" {
		provider = "openai"
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultBaseURL(provider)
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		model = defaultModel(provider)
	}
	apiMode := strings.TrimSpace(cfg.APIMode)
	if apiMode == "" {
		apiMode = DefaultAPIMode(provider, cfg.Model)
	}
	if apiMode == "responses" {
		apiMode = "codex_responses"
	}
	return appsettings.LLM{Provider: provider, BaseURL: baseURL, Model: model, APIMode: apiMode, ResponseTimeoutSeconds: appsettings.NormalizeLLMResponseTimeoutSeconds(cfg.ResponseTimeoutSeconds)}
}

// DefaultAPIMode is the API mode used when a configuration leaves api_mode
// blank. The settings API shares it with the runtime, so reading settings and
// saving them back never changes the protocol the runtime uses.
func DefaultAPIMode(provider, model string) string {
	provider = strings.ToLower(strings.TrimSpace(provider))
	switch {
	case provider == "anthropic":
		return "anthropic_messages"
	case (provider == "" || provider == "openai") && strings.TrimSpace(model) == "":
		// Same pairing as the OpenAI preset in settings: the default gpt-6-luna
		// accepts function tools on Chat Completions only with reasoning_effort none.
		return "codex_responses"
	default:
		return "chat_completions"
	}
}

func renderConfig(cfg appsettings.LLM, workDir, runtimeVersion string) string {
	providerName := cfg.Provider
	if providerName == "custom" {
		providerName = "自定义模型"
	}
	var text strings.Builder
	fmt.Fprintf(&text, "model:\n  default: %s\n  provider: %s\n  base_url: %s\n  api_mode: %s\n\n", yamlString(cfg.Model), providerSlug, yamlString(cfg.BaseURL), yamlString(cfg.APIMode))
	fmt.Fprintf(&text, "providers:\n  %s:\n    name: %s\n    api: %s\n    key_env: %s\n    default_model: %s\n    transport: %s\n    stale_timeout_seconds: %d\n\n", providerSlug, yamlString(providerName), yamlString(cfg.BaseURL), modelAPIKeyEnvName, yamlString(cfg.Model), yamlString(transportForAPIMode(cfg.APIMode)), appsettings.NormalizeLLMResponseTimeoutSeconds(cfg.ResponseTimeoutSeconds))
	prompt := systemPrompt
	if version := strings.TrimSpace(runtimeVersion); version != "" {
		prompt += fmt.Sprintf("\n\n运行时事实：当前 easy-stock 使用内置 Hermes Agent %s。不要用 PATH 中的全局 `hermes --version`、`~/.hermes` 或其他安装目录推断本应用版本；回答版本问题时以本条事实和应用设置中的 Hermes 版本为准。", version)
	}
	text.WriteString("agent:\n  reasoning_effort: none\n  max_turns: 24\n  system_prompt: |-\n")
	for _, line := range strings.Split(prompt, "\n") {
		fmt.Fprintf(&text, "    %s\n", line)
	}
	if strings.TrimSpace(workDir) != "" {
		fmt.Fprintf(&text, "\nterminal:\n  cwd: %s\n", yamlString(workDir))
	}
	text.WriteString("\nmemory:\n  memory_enabled: true\n  user_profile_enabled: false\n  nudge_interval: 0\nskills:\n  creation_nudge_interval: 0\ncurator:\n  enabled: false\nsecurity:\n  allow_lazy_installs: false\n")
	return text.String()
}

func (r *HermesRuntime) renderMergedConfig(cfg appsettings.LLM) (string, error) {
	config, err := r.readConfigMap()
	if err != nil {
		return "", err
	}
	previousReasoningEffort := storedReasoningEffort(config)
	managed := map[string]any{}
	if err := yaml.Unmarshal([]byte(renderConfig(cfg, r.workDir, r.runtimeVersion())), &managed); err != nil {
		return "", fmt.Errorf("生成 Hermes 配置: %w", err)
	}
	for _, key := range []string{"model", "providers", "agent", "terminal", "memory", "curator", "security"} {
		if value, ok := managed[key]; ok {
			config[key] = value
		} else {
			delete(config, key)
		}
	}
	r.applyReasoning(config, cfg, previousReasoningEffort)

	existingSkills, _ := stringMap(config["skills"])
	if existingSkills == nil {
		existingSkills = map[string]any{}
	}
	existingSkills["creation_nudge_interval"] = 0
	config["skills"] = existingSkills
	data, err := yaml.Marshal(config)
	if err != nil {
		return "", fmt.Errorf("编码 Hermes 配置: %w", err)
	}
	return string(data), nil
}

func (r *HermesRuntime) readConfigMap() (map[string]any, error) {
	config := map[string]any{}
	data, err := os.ReadFile(filepath.Join(r.home, "config.yaml"))
	if errors.Is(err, os.ErrNotExist) {
		return config, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取 Hermes 配置: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return config, nil
	}
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("解析 Hermes 配置: %w", err)
	}
	return config, nil
}

func (r *HermesRuntime) writeConfigMap(config map[string]any) error {
	data, err := yaml.Marshal(config)
	if err != nil {
		return fmt.Errorf("编码 Hermes 配置: %w", err)
	}
	if err := writeSecureFile(filepath.Join(r.home, "config.yaml"), data); err != nil {
		return fmt.Errorf("写入 Hermes 配置: %w", err)
	}
	return nil
}

func discoverSkills(root string) []SkillInfo {
	result := []SkillInfo{}
	seen := map[string]bool{}
	_ = filepath.WalkDir(root, func(skillPath string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || entry.Name() != "SKILL.md" {
			return nil
		}
		data, readErr := os.ReadFile(skillPath)
		if readErr != nil {
			return nil
		}
		name, description := skillFrontmatter(string(data))
		skillDir := filepath.Dir(skillPath)
		if name == "" {
			name = filepath.Base(skillDir)
		}
		if seen[name] {
			return nil
		}
		seen[name] = true
		category := "未分类"
		if relative, relativeErr := filepath.Rel(root, skillDir); relativeErr == nil {
			parts := strings.Split(filepath.ToSlash(relative), "/")
			if len(parts) > 1 && parts[0] != "." {
				category = parts[0]
			}
		}
		result = append(result, SkillInfo{Name: name, Description: description, Category: category, Enabled: true, directory: skillDir})
		return nil
	})
	slices.SortFunc(result, func(a, b SkillInfo) int { return strings.Compare(a.Name, b.Name) })
	return result
}

func skillFrontmatter(content string) (string, string) {
	content = strings.TrimPrefix(content, "\ufeff")
	lines := strings.Split(content, "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "---" {
		return "", ""
	}
	end := -1
	for index, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			end = index + 1
			break
		}
	}
	if end < 0 {
		return "", ""
	}
	var metadata struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}
	if err := yaml.Unmarshal([]byte(strings.Join(lines[1:end], "\n")), &metadata); err != nil {
		return "", ""
	}
	return strings.TrimSpace(metadata.Name), strings.TrimSpace(metadata.Description)
}

func cloneStringAnyMap(value map[string]any) map[string]any {
	if value == nil {
		return nil
	}
	result := make(map[string]any, len(value))
	for key, item := range value {
		result[key] = item
	}
	return result
}

func stringMap(value any) (map[string]any, bool) {
	switch typed := value.(type) {
	case map[string]any:
		return typed, true
	case map[any]any:
		result := map[string]any{}
		for key, item := range typed {
			result[fmt.Sprint(key)] = item
		}
		return result, true
	default:
		return nil, false
	}
}

func stringSlice(value any) []string {
	items, ok := value.([]any)
	if !ok {
		if values, stringOK := value.([]string); stringOK {
			return append([]string(nil), values...)
		}
		return nil
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok {
			result = append(result, text)
		}
	}
	return result
}

func stringStringMap(value any) map[string]string {
	items, ok := stringMap(value)
	if !ok || len(items) == 0 {
		return nil
	}
	result := map[string]string{}
	for key, item := range items {
		if text, ok := item.(string); ok {
			result[key] = text
		}
	}
	return result
}

func boolValue(value any, fallback bool) bool {
	if boolean, ok := value.(bool); ok {
		return boolean
	}
	if text, ok := value.(string); ok {
		parsed, err := strconv.ParseBool(text)
		if err == nil {
			return parsed
		}
	}
	return fallback
}

func intValue(value any) int {
	switch number := value.(type) {
	case int:
		return number
	case int64:
		return int(number)
	case float64:
		return int(number)
	case string:
		parsed, _ := strconv.Atoi(number)
		return parsed
	default:
		return 0
	}
}

func transportForAPIMode(apiMode string) string {
	switch apiMode {
	case "anthropic_messages":
		return "anthropic_messages"
	case "codex_responses", "responses":
		return "codex_responses"
	default:
		return "chat_completions"
	}
}

func defaultBaseURL(provider string) string {
	switch provider {
	case "deepseek":
		return "https://api.deepseek.com"
	case "qwen":
		return "https://dashscope.aliyuncs.com/compatible-mode/v1"
	case "moonshot":
		return "https://api.moonshot.cn/v1"
	case "minimax":
		return "https://api.minimaxi.com/v1"
	case "zhipu":
		return "https://open.bigmodel.cn/api/paas/v4"
	case "siliconflow":
		return "https://api.siliconflow.cn/v1"
	case "anthropic":
		return "https://api.anthropic.com"
	case "custom":
		return ""
	default:
		return "https://api.openai.com/v1"
	}
}

func defaultModel(provider string) string {
	switch provider {
	case "deepseek":
		return "deepseek-v4-pro"
	case "qwen":
		return "qwen-plus"
	case "moonshot":
		return "moonshot-v1-8k"
	case "minimax":
		return "MiniMax-Text-01"
	case "zhipu":
		return "glm-4-plus"
	case "siliconflow":
		return ""
	case "anthropic":
		return "claude-haiku-5-5"
	case "custom":
		return ""
	default:
		return "gpt-6-luna"
	}
}

// BundledHermesPython is the interpreter entry point in a prepared runtime.
func BundledHermesPython(root string) string {
	return runtimePythonForOS(root, runtime.GOOS)
}

// HasBundledHermesRuntime checks the local layout without starting Python.
func HasBundledHermesRuntime(root string) bool {
	if root == "" {
		return false
	}
	for _, file := range []string{
		BundledHermesPython(root),
		filepath.Join(root, "source", "providers", "__init__.py"),
		filepath.Join(root, "source", "hermes_cli", "__init__.py"),
		filepath.Join(root, "source", "tui_gateway", "entry.py"),
	} {
		info, err := os.Stat(file)
		if err != nil || !info.Mode().IsRegular() {
			return false
		}
	}
	return true
}

func runtimePythonForOS(root, goos string) string {
	if goos == "windows" {
		return filepath.Join(root, "python", "python.exe")
	}
	return filepath.Join(root, "venv", "bin", "python")
}

func hermesEnvironment(base []string, home, workDir, binDir string) []string {
	values := append([]string(nil), base...)
	values = setEnv(values, "HERMES_HOME", home)
	values = setEnv(values, "HERMES_SESSION_SOURCE", "easy-stock")
	values = setEnv(values, "PYTHONNOUSERSITE", "1")
	// Imported runtime files live inside the signed desktop bundle. Rewriting
	// their bytecode after installation invalidates the macOS resource seal.
	values = setEnv(values, "PYTHONDONTWRITEBYTECODE", "1")
	values = setEnv(values, "PYTHONUNBUFFERED", "1")
	values = setEnv(values, "NO_COLOR", "1")
	// Python stdio and pipes follow the ANSI code page on Windows (GBK on
	// zh-CN) while this app speaks UTF-8. Same defaults hermes_bootstrap sets
	// for its own children; an explicit user setting still wins.
	if environmentValue(base, "PYTHONUTF8") == "" {
		values = setEnv(values, "PYTHONUTF8", "1")
	}
	if environmentValue(base, "PYTHONIOENCODING") == "" {
		values = setEnv(values, "PYTHONIOENCODING", "utf-8")
	}
	if strings.TrimSpace(home) != "" {
		values = setEnv(values, "AGENT_BROWSER_PROFILE", filepath.Join(home, "browser-profile"))
	}
	if strings.TrimSpace(workDir) != "" {
		values = setEnv(values, "TERMINAL_CWD", workDir)
	}
	pathValue := environmentValue(base, "PATH")
	if pathValue == "" {
		pathValue = os.Getenv("PATH")
	}
	if pathValue == "" {
		pathValue = filepath.Dir(binDir)
	}
	pathEntries := []string{binDir}
	if wrapperDir := strings.TrimSpace(environmentValue(base, "A_STOCK_AGENT_BROWSER_WRAPPER_DIR")); wrapperDir != "" {
		if info, err := os.Stat(wrapperDir); err == nil && info.IsDir() {
			pathEntries = append(pathEntries, wrapperDir)
		}
	}
	if strings.TrimSpace(workDir) != "" {
		workspaceBin := filepath.Join(workDir, "node_modules", ".bin")
		if info, err := os.Stat(workspaceBin); err == nil && info.IsDir() {
			pathEntries = append(pathEntries, workspaceBin)
		}
	}
	pathEntries = append(pathEntries, pathValue)
	values = setEnv(values, "PATH", strings.Join(pathEntries, string(os.PathListSeparator)))
	return values
}

func envKeyMatches(entry, key string) (string, bool) {
	eq := strings.IndexByte(entry, '=')
	if eq <= 0 {
		return "", false
	}
	entryKey := entry[:eq]
	if envKeysEqual(entryKey, key) {
		return entry[eq+1:], true
	}
	return "", false
}

func envKeysEqual(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func environmentValue(values []string, key string) string {
	for _, value := range values {
		if found, ok := envKeyMatches(value, key); ok {
			return found
		}
	}
	return ""
}

func setEnv(values []string, key, value string) []string {
	return setEnvWithMatcher(values, key, value, envKeysEqual)
}

func setEnvWithMatcher(values []string, key, value string, equal func(string, string) bool) []string {
	result := make([]string, 0, len(values)+1)
	replaced := false
	for _, entry := range values {
		eq := strings.IndexByte(entry, '=')
		if eq > 0 && equal(entry[:eq], key) {
			if !replaced {
				result = append(result, key+"="+value)
				replaced = true
			}
			continue
		}
		result = append(result, entry)
	}
	if !replaced {
		result = append(result, key+"="+value)
	}
	return result
}

func unsetEnv(values []string, key string) []string {
	result := values[:0]
	for _, value := range values {
		if _, ok := envKeyMatches(value, key); !ok {
			result = append(result, value)
		}
	}
	return result
}

func firstExistingDirectory(values ...string) string {
	for _, value := range values {
		if info, err := os.Stat(value); err == nil && info.IsDir() {
			return value
		}
	}
	return ""
}

func yamlString(value string) string { return strconv.Quote(value) }

func readEnvValue(path, key string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("读取 Hermes 环境配置: %w", err)
	}
	prefix := key + "="
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), prefix) {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), prefix))
		if unquoted, unquoteErr := strconv.Unquote(value); unquoteErr == nil {
			return unquoted, nil
		}
		return value, nil
	}
	return "", nil
}

func writeEnvValue(path, key, value string) error {
	lines := []string{}
	if data, err := os.ReadFile(path); err == nil {
		lines = strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("读取 Hermes 环境配置: %w", err)
	}
	prefix := key + "="
	replacement := prefix + strconv.Quote(value)
	updated := false
	result := make([]string, 0, len(lines)+1)
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), prefix) {
			if !updated {
				result = append(result, replacement)
				updated = true
			}
			continue
		}
		if line != "" {
			result = append(result, line)
		}
	}
	if !updated {
		result = append(result, replacement)
	}
	if err := writeSecureFile(path, []byte(strings.Join(result, "\n")+"\n")); err != nil {
		return fmt.Errorf("写入 Hermes 环境配置: %w", err)
	}
	return nil
}

func writeSecureFile(path string, data []byte) error {
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(directory, ".hermes-*.tmp")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

func (r *HermesRuntime) runtimeVersion() string {
	if strings.TrimSpace(r.runtimeRoot) == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(r.runtimeRoot, "runtime-manifest.json"))
	if err != nil {
		return ""
	}
	var manifest struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(data, &manifest) != nil {
		return ""
	}
	return strings.TrimSpace(manifest.Version)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
