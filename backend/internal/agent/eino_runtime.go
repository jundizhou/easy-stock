package agent

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/adk/middlewares/skill"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

const (
	Eino                 = "eino"
	einoRuntimeVersion   = "eino-adk-0.9.24"
	einoMaxChatHistory   = 40
	einoMaxAgentSteps    = 20
)

type EinoConfig struct {
	Home string
}

// EinoRuntime is a pure-Go agent runtime powered by CloudWeGo Eino ADK,
// official Eino SKILL.md progressive-disclosure middleware, and the official
// Go MCP SDK. It requires zero Python/Node/external binaries and runs natively
// on both desktop and Android (gomobile/arm64).
type EinoRuntime struct {
	config EinoConfig
	shared *HermesRuntime
}

func NewEinoRuntime(cfg EinoConfig, shared *HermesRuntime) *EinoRuntime {
	return &EinoRuntime{config: cfg, shared: shared}
}

func (r *EinoRuntime) Status() Status {
	r.shared.mu.RLock()
	configured, hasKey := r.shared.configured, r.shared.hasAPIKey
	r.shared.mu.RUnlock()
	status := Status{
		Runtime:          Eino,
		Available:        true,
		APIKeyConfigured: hasKey,
		Version:          einoRuntimeVersion,
	}
	if !configured {
		status.Message = "请先配置模型连接"
		return status
	}
	status.Configured = true
	return status
}

func (r *EinoRuntime) sessionDir() string {
	base := strings.TrimSpace(r.config.Home)
	if base == "" && r.shared != nil {
		base = filepath.Join(r.shared.home, "eino-sessions")
	}
	return base
}

func (r *EinoRuntime) Prompt(ctx context.Context, prompt string) (PromptResult, error) {
	return r.PromptWithOptions(ctx, prompt, PromptOptions{})
}

func (r *EinoRuntime) PromptWithOptions(ctx context.Context, prompt string, options PromptOptions) (PromptResult, error) {
	r.shared.mu.RLock()
	cfg, configured := r.shared.llm, r.shared.configured
	r.shared.mu.RUnlock()
	if !configured {
		return PromptResult{}, errors.New("请先配置模型连接")
	}
	apiKey, err := r.shared.ModelAPIKey()
	if err != nil {
		return PromptResult{}, err
	}
	settings, err := r.shared.AgentSettings()
	if err != nil {
		settings = AgentSettings{Reasoning: OfficialReasoningCapability(cfg)}
	}
	effort := settings.ReasoningEffort
	if options.Sandbox && options.ReasoningEffortCap != "" {
		effort = cappedReasoningEffort(effort, options.ReasoningEffortCap, settings.Reasoning)
	}

	nativeModel := newEinoNativeChatModel(einoModelConfig{
		LLM:       cfg,
		APIKey:    apiKey,
		Reasoning: settings.Reasoning,
		Effort:    effort,
	})

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var progressTracker *einoProgressTracker
	if options.FirstResponseTimeout > 0 || options.IdleTimeout > 0 || options.OnProgress != nil {
		progressTracker = newEinoProgressTracker(runCtx, cancel, options)
		defer progressTracker.Stop()
	}

	// Zero-tool mode (used by stock research / portfolio inspection / structured
	// analysis): invoke the native chat model directly so the request carries no
	// tools schema and minimal overhead.
	if options.DisableTools {
		msgs := []*schema.Message{
			schema.UserMessage(prompt),
		}
		res, streamErr := r.streamDirectModel(runCtx, nativeModel, msgs, progressTracker, nil, nil)
		if streamErr != nil {
			if progressTracker != nil {
				if timeoutErr := progressTracker.TimeoutError(); timeoutErr != nil {
					return PromptResult{}, timeoutErr
				}
			}
			return PromptResult{}, streamErr
		}
		res.Runtime = Eino
		res.Usage.Model = firstNonEmptyString(res.Usage.Model, cfg.Model)
		return res, nil
	}

	// Tool-enabled mode: run CloudWeGo Eino ADK ChatModelAgent with optional
	// skills middleware and MCP / builtin tools.
	agentCfg, cleanup, err := r.buildADKAgentConfig(runCtx, nativeModel, settings, options, !options.Sandbox)
	if err != nil {
		return PromptResult{}, err
	}
	defer cleanup()

	chatAgent, err := adk.NewChatModelAgent(runCtx, agentCfg)
	if err != nil {
		return PromptResult{}, fmt.Errorf("初始化 Eino Agent 失败: %w", err)
	}
	runner := adk.NewRunner(runCtx, adk.RunnerConfig{
		Agent:           chatAgent,
		EnableStreaming: true,
	})
	iter := runner.Run(runCtx, []*schema.Message{schema.UserMessage(prompt)})
	res, err := collectEinoRunnerEvents(iter, cfg.Model, progressTracker, nil)
	if err != nil {
		if progressTracker != nil {
			if timeoutErr := progressTracker.TimeoutError(); timeoutErr != nil {
				return PromptResult{}, timeoutErr
			}
		}
		return PromptResult{}, err
	}
	res.Runtime = Eino
	return res, nil
}

func (r *EinoRuntime) buildADKAgentConfig(
	ctx context.Context,
	nativeModel *einoNativeChatModel,
	settings AgentSettings,
	options PromptOptions,
	includeUserExtensions bool,
) (*adk.ChatModelAgentConfig, func(), error) {
	var tools []tool.BaseTool
	var handlers []adk.ChatModelAgentMiddleware
	var mcpBundle *einoMCPBundle

	allowWeb := includeUserExtensions || slices.Contains(options.Toolsets, "web")
	if allowWeb {
		tools = append(tools, newEinoWebFetchTool())
	}

	if includeUserExtensions {
		skillsDir := filepath.Join(r.shared.home, "skills")
		skillBackend := newEinoSkillBackend(skillsDir, settings.Skills)
		if listed, _ := skillBackend.List(ctx); len(listed) > 0 {
			skillMW, err := skill.NewMiddleware(ctx, &skill.Config{
				Backend: skillBackend,
			})
			if err != nil {
				return nil, func() {}, fmt.Errorf("初始化 Eino Skill 中间件失败: %w", err)
			}
			handlers = append(handlers, skillMW)
			tools = append(tools, &einoSkillReadFileTool{backend: skillBackend})
		}

		mcpBundle = loadEinoMCPTools(ctx, settings.MCPServers)
		if len(mcpBundle.Tools) > 0 {
			tools = append(tools, mcpBundle.Tools...)
		}
	}

	instruction := systemPrompt
	if options.Sandbox {
		instruction = ""
	}

	agentCfg := &adk.ChatModelAgentConfig{
		Name:        "easy-stock-eino",
		Description: "easy-stock pure-Go Eino research agent",
		Instruction: instruction,
		Model:       nativeModel,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{
				Tools: tools,
			},
		},
		Handlers:      handlers,
		MaxIterations: einoMaxAgentSteps,
	}
	cleanup := func() {
		if mcpBundle != nil {
			mcpBundle.Close()
		}
	}
	return agentCfg, cleanup, nil
}

func (r *EinoRuntime) streamDirectModel(
	ctx context.Context,
	nativeModel *einoNativeChatModel,
	messages []*schema.Message,
	tracker *einoProgressTracker,
	onDelta func(string),
	onReasoning func(string),
) (PromptResult, error) {
	sr, err := nativeModel.Stream(ctx, messages)
	if err != nil {
		return PromptResult{}, err
	}
	defer sr.Close()

	var contentBuf, reasoningBuf strings.Builder
	var usage TokenUsage
	for {
		chunk, recvErr := sr.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}
		if recvErr != nil {
			return PromptResult{}, recvErr
		}
		if chunk == nil {
			continue
		}
		if chunk.ReasoningContent != "" {
			reasoningBuf.WriteString(chunk.ReasoningContent)
			if tracker != nil {
				tracker.TouchReasoning(chunk.ReasoningContent)
			}
			if onReasoning != nil {
				onReasoning(chunk.ReasoningContent)
			}
		}
		if chunk.Content != "" {
			contentBuf.WriteString(chunk.Content)
			if tracker != nil {
				tracker.TouchAnswer(chunk.Content)
			}
			if onDelta != nil {
				onDelta(chunk.Content)
			}
		}
		if chunk.ResponseMeta != nil && chunk.ResponseMeta.Usage != nil {
			u := chunk.ResponseMeta.Usage
			usage.PromptTokens += u.PromptTokens
			usage.CompletionTokens += u.CompletionTokens
			if u.TotalTokens > 0 {
				usage.TotalTokens += u.TotalTokens
			} else {
				usage.TotalTokens += u.PromptTokens + u.CompletionTokens
			}
		}
	}
	res := PromptResult{
		Content: strings.TrimSpace(contentBuf.String()),
		Usage:   usage,
	}
	if tracker != nil {
		res.Progress = tracker.Snapshot()
	}
	return res, nil
}

type einoEventCallbacks struct {
	onDelta     func(string)
	onReasoning func(string)
	onToolStart func(name, context string)
	onToolDone  func(name string)
}

func collectEinoRunnerEvents(
	iter *adk.AsyncIterator[*adk.AgentEvent],
	modelName string,
	tracker *einoProgressTracker,
	cb *einoEventCallbacks,
) (PromptResult, error) {
	var finalContent strings.Builder
	var allUsage TokenUsage
	allUsage.Model = modelName

	for {
		event, ok := iter.Next()
		if !ok {
			break
		}
		if event == nil {
			continue
		}
		if event.Err != nil {
			return PromptResult{}, event.Err
		}
		if event.Output == nil || event.Output.MessageOutput == nil {
			continue
		}
		mv := event.Output.MessageOutput
		if mv.Role == schema.Tool {
			if mv.IsStreaming && mv.MessageStream != nil {
				for {
					_, err := mv.MessageStream.Recv()
					if errors.Is(err, io.EOF) || err != nil {
						break
					}
				}
				mv.MessageStream.Close()
			}
			if cb != nil && cb.onToolDone != nil {
				cb.onToolDone(mv.ToolName)
			}
			continue
		}

		if mv.IsStreaming && mv.MessageStream != nil {
			var roundText strings.Builder
			var roundToolCalls []*schema.ToolCall
			toolByIdx := map[int]*schema.ToolCall{}
			for {
				chunk, err := mv.MessageStream.Recv()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					mv.MessageStream.Close()
					return PromptResult{}, err
				}
				if chunk == nil {
					continue
				}
				if chunk.ReasoningContent != "" {
					if tracker != nil {
						tracker.TouchReasoning(chunk.ReasoningContent)
					}
					if cb != nil && cb.onReasoning != nil {
						cb.onReasoning(chunk.ReasoningContent)
					}
				}
				if chunk.Content != "" {
					roundText.WriteString(chunk.Content)
					if tracker != nil {
						tracker.TouchAnswer(chunk.Content)
					}
					if cb != nil && cb.onDelta != nil {
						cb.onDelta(chunk.Content)
					}
				}
				for i, tc := range chunk.ToolCalls {
					idx := i
					if tc.Index != nil {
						idx = *tc.Index
					}
					existing, exists := toolByIdx[idx]
					if !exists {
						copyTC := tc
						toolByIdx[idx] = &copyTC
						roundToolCalls = append(roundToolCalls, &copyTC)
					} else {
						if tc.Function.Name != "" {
							existing.Function.Name += tc.Function.Name
						}
						existing.Function.Arguments += tc.Function.Arguments
					}
				}
				if chunk.ResponseMeta != nil && chunk.ResponseMeta.Usage != nil {
					addEinoUsage(&allUsage, chunk.ResponseMeta.Usage)
				}
			}
			mv.MessageStream.Close()
			if len(roundToolCalls) > 0 {
				if cb != nil && cb.onToolStart != nil {
					for _, tc := range roundToolCalls {
						cb.onToolStart(tc.Function.Name, tc.Function.Arguments)
					}
				}
			} else if roundText.Len() > 0 {
				finalContent.Reset()
				finalContent.WriteString(roundText.String())
			}
		} else if mv.Message != nil {
			msg := mv.Message
			if msg.ReasoningContent != "" {
				if tracker != nil {
					tracker.TouchReasoning(msg.ReasoningContent)
				}
				if cb != nil && cb.onReasoning != nil {
					cb.onReasoning(msg.ReasoningContent)
				}
			}
			if len(msg.ToolCalls) > 0 {
				if cb != nil && cb.onToolStart != nil {
					for _, tc := range msg.ToolCalls {
						cb.onToolStart(tc.Function.Name, tc.Function.Arguments)
					}
				}
			} else if msg.Content != "" {
				finalContent.Reset()
				finalContent.WriteString(msg.Content)
				if tracker != nil {
					tracker.TouchAnswer(msg.Content)
				}
				if cb != nil && cb.onDelta != nil {
					cb.onDelta(msg.Content)
				}
			}
			if msg.ResponseMeta != nil && msg.ResponseMeta.Usage != nil {
				addEinoUsage(&allUsage, msg.ResponseMeta.Usage)
			}
		}
	}

	res := PromptResult{
		Content: strings.TrimSpace(finalContent.String()),
		Usage:   allUsage,
	}
	if tracker != nil {
		res.Progress = tracker.Snapshot()
	}
	return res, nil
}

func addEinoUsage(dst *TokenUsage, src *schema.TokenUsage) {
	if dst == nil || src == nil {
		return
	}
	dst.PromptTokens += src.PromptTokens
	dst.CompletionTokens += src.CompletionTokens
	if src.TotalTokens > 0 {
		dst.TotalTokens += src.TotalTokens
	} else {
		dst.TotalTokens += src.PromptTokens + src.CompletionTokens
	}
}

// --- Progress & Timeout Watchdog ---

type einoProgressTracker struct {
	mu          sync.Mutex
	startedAt   time.Time
	firstAt     time.Time
	lastAt      time.Time
	reasoning   int
	answer      int
	kind        string
	timeoutErr  error
	cancel      context.CancelFunc
	stopCh      chan struct{}
	stopOnce    sync.Once
	onProgress  func(PromptProgress)
	firstLimit  time.Duration
	idleLimit   time.Duration
}

func newEinoProgressTracker(ctx context.Context, cancel context.CancelFunc, options PromptOptions) *einoProgressTracker {
	now := time.Now()
	t := &einoProgressTracker{
		startedAt:  now,
		lastAt:     now,
		cancel:     cancel,
		stopCh:     make(chan struct{}),
		onProgress: options.OnProgress,
		firstLimit: options.FirstResponseTimeout,
		idleLimit:  options.IdleTimeout,
	}
	if t.firstLimit > 0 || t.idleLimit > 0 {
		go t.watch(ctx)
	}
	return t
}

func (t *einoProgressTracker) watch(ctx context.Context) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.stopCh:
			return
		case now := <-ticker.C:
			t.mu.Lock()
			if t.firstAt.IsZero() && t.firstLimit > 0 && now.Sub(t.startedAt) > t.firstLimit {
				t.timeoutErr = &PromptTimeoutError{Kind: "first_response", Wait: t.firstLimit, Progress: t.snapshotLocked()}
				t.mu.Unlock()
				t.cancel()
				return
			}
			if !t.firstAt.IsZero() && t.idleLimit > 0 && now.Sub(t.lastAt) > t.idleLimit {
				t.timeoutErr = &PromptTimeoutError{Kind: "idle", Wait: t.idleLimit, Progress: t.snapshotLocked()}
				t.mu.Unlock()
				t.cancel()
				return
			}
			t.mu.Unlock()
		}
	}
}

func (t *einoProgressTracker) TouchReasoning(delta string) {
	t.mu.Lock()
	now := time.Now()
	if t.firstAt.IsZero() {
		t.firstAt = now
	}
	t.lastAt = now
	t.reasoning += len(delta)
	t.kind = "reasoning.delta"
	snap := t.snapshotLocked()
	cb := t.onProgress
	t.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
}

func (t *einoProgressTracker) TouchAnswer(delta string) {
	t.mu.Lock()
	now := time.Now()
	if t.firstAt.IsZero() {
		t.firstAt = now
	}
	t.lastAt = now
	t.answer += len(delta)
	t.kind = "message.delta"
	snap := t.snapshotLocked()
	cb := t.onProgress
	t.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
}

func (t *einoProgressTracker) snapshotLocked() PromptProgress {
	var firstMS int64
	if !t.firstAt.IsZero() {
		firstMS = t.firstAt.Sub(t.startedAt).Milliseconds()
		if firstMS <= 0 {
			firstMS = 1
		}
	}
	return PromptProgress{
		Event:           t.kind,
		ElapsedMS:       time.Since(t.startedAt).Milliseconds(),
		FirstResponseMS: firstMS,
		TextBytes:       t.answer,
		ReasoningBytes:  t.reasoning,
	}
}

func (t *einoProgressTracker) Snapshot() PromptProgress {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.snapshotLocked()
}

func (t *einoProgressTracker) TimeoutError() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.timeoutErr
}

func (t *einoProgressTracker) Stop() {
	t.stopOnce.Do(func() {
		close(t.stopCh)
	})
}

// --- Interactive AI Chat WebSocket Process (JSON-RPC 2.0 over in-memory pipes) ---

func (r *EinoRuntime) Start(ctx context.Context) (Process, error) {
	status := r.Status()
	if !status.Configured {
		return nil, errors.New(firstNonEmptyString(status.Message, "请先配置模型连接"))
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	errR, errW := io.Pipe()

	procCtx, cancel := context.WithCancel(ctx)
	p := &einoProcess{
		runtime:   r,
		ctx:       procCtx,
		cancel:    cancel,
		inR:       inR,
		inW:       inW,
		outR:      outR,
		outW:      outW,
		errR:      errR,
		errW:      errW,
		sessions:  map[string][]*schema.Message{},
		done:      make(chan struct{}),
	}
	go p.serve()
	return p, nil
}

type einoProcess struct {
	runtime *EinoRuntime
	ctx     context.Context
	cancel  context.CancelFunc

	inR  *io.PipeReader
	inW  *io.PipeWriter
	outR *io.PipeReader
	outW *io.PipeWriter
	errR *io.PipeReader
	errW *io.PipeWriter

	writeMu     sync.Mutex
	mu          sync.Mutex
	sessions    map[string][]*schema.Message
	turnCancels map[string]context.CancelFunc
	stopOnce    sync.Once
	done        chan struct{}
}

func (p *einoProcess) Input() io.WriteCloser { return p.inW }
func (p *einoProcess) Output() io.ReadCloser { return p.outR }
func (p *einoProcess) Errors() io.ReadCloser { return p.errR }

func (p *einoProcess) Wait() error {
	<-p.done
	return nil
}

func (p *einoProcess) Stop() error {
	p.stopOnce.Do(func() {
		p.cancel()
		_ = p.inW.Close()
		_ = p.inR.Close()
	})
	return nil
}

func (p *einoProcess) writeFrame(frame map[string]any) {
	data, err := json.Marshal(frame)
	if err != nil {
		return
	}
	data = append(data, '\n')
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	_, _ = p.outW.Write(data)
}

func (p *einoProcess) emitEvent(eventType string, payload map[string]any) {
	p.writeFrame(map[string]any{
		"jsonrpc": "2.0",
		"method":  "event",
		"params": map[string]any{
			"type":    eventType,
			"payload": payload,
		},
	})
}

func (p *einoProcess) serve() {
	defer func() {
		p.cancel()
		_ = p.outW.Close()
		_ = p.errW.Close()
		close(p.done)
	}()

	p.turnCancels = map[string]context.CancelFunc{}
	p.emitEvent("gateway.ready", map[string]any{
		"runtime": Eino,
		"version": einoRuntimeVersion,
	})

	scanner := bufio.NewScanner(p.inR)
	scanner.Buffer(make([]byte, 64<<10), 4<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req struct {
			ID     any             `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			continue
		}
		switch req.Method {
		case "session.create":
			p.handleSessionCreate(req.ID, req.Params)
		case "session.resume":
			p.handleSessionResume(req.ID, req.Params)
		case "prompt.submit":
			p.handlePromptSubmit(req.ID, req.Params)
		case "session.interrupt":
			p.handleSessionInterrupt(req.ID, req.Params)
		default:
			if req.ID != nil {
				p.writeFrame(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result":  map[string]any{"ok": true},
				})
			}
		}
	}
}

func (p *einoProcess) handleSessionCreate(id any, raw json.RawMessage) {
	var params struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(raw, &params)
	sessionID := "eino-" + randomHexID(8)
	history := make([]*schema.Message, 0, len(params.Messages))
	for _, m := range params.Messages {
		text := strings.TrimSpace(m.Content)
		if text == "" {
			continue
		}
		if strings.EqualFold(m.Role, "assistant") {
			history = append(history, schema.AssistantMessage(text, nil))
		} else {
			history = append(history, schema.UserMessage(text))
		}
	}
	p.mu.Lock()
	p.sessions[sessionID] = history
	p.mu.Unlock()
	p.saveSessionHistory(sessionID, history)
	p.writeFrame(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"result": map[string]any{
			"session_id":        sessionID,
			"stored_session_id": sessionID,
		},
	})
}

func (p *einoProcess) handleSessionResume(id any, raw json.RawMessage) {
	var params struct {
		SessionID string `json:"session_id"`
	}
	_ = json.Unmarshal(raw, &params)
	sessionID := strings.TrimSpace(params.SessionID)
	history, ok := p.loadSessionHistory(sessionID)
	if !ok {
		p.writeFrame(map[string]any{
			"jsonrpc": "2.0",
			"id":      id,
			"error": map[string]any{
				"code":    4007,
				"message": "会话不存在，需要重新创建",
			},
		})
		return
	}
	p.mu.Lock()
	p.sessions[sessionID] = history
	p.mu.Unlock()
	p.writeFrame(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"result": map[string]any{
			"session_id":        sessionID,
			"stored_session_id": sessionID,
			"resumed":           sessionID,
		},
	})
}

func (p *einoProcess) handleSessionInterrupt(id any, raw json.RawMessage) {
	var params struct {
		SessionID string `json:"session_id"`
	}
	_ = json.Unmarshal(raw, &params)
	p.mu.Lock()
	if cancel, ok := p.turnCancels[params.SessionID]; ok {
		cancel()
		delete(p.turnCancels, params.SessionID)
	}
	p.mu.Unlock()
	if id != nil {
		p.writeFrame(map[string]any{
			"jsonrpc": "2.0",
			"id":      id,
			"result":  map[string]any{"interrupted": true},
		})
	}
}

func (p *einoProcess) handlePromptSubmit(id any, raw json.RawMessage) {
	var params struct {
		SessionID string `json:"session_id"`
		Text      string `json:"text"`
	}
	if err := json.Unmarshal(raw, &params); err != nil || strings.TrimSpace(params.Text) == "" {
		p.writeFrame(map[string]any{
			"jsonrpc": "2.0",
			"id":      id,
			"error":   map[string]any{"code": -32602, "message": "提示词不能为空"},
		})
		return
	}
	p.writeFrame(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"result":  map[string]any{"accepted": true},
	})

	sessionID := strings.TrimSpace(params.SessionID)
	turnCtx, turnCancel := context.WithCancel(p.ctx)
	p.mu.Lock()
	if prev, ok := p.turnCancels[sessionID]; ok {
		prev()
	}
	p.turnCancels[sessionID] = turnCancel
	history := append([]*schema.Message(nil), p.sessions[sessionID]...)
	p.mu.Unlock()

	go func() {
		defer func() {
			turnCancel()
			p.mu.Lock()
			delete(p.turnCancels, sessionID)
			p.mu.Unlock()
		}()
		p.runChatTurn(turnCtx, sessionID, history, params.Text)
	}()
}

func (p *einoProcess) runChatTurn(ctx context.Context, sessionID string, history []*schema.Message, userText string) {
	p.emitEvent("message.start", map[string]any{"session_id": sessionID})

	p.runtime.shared.mu.RLock()
	cfg := p.runtime.shared.llm
	p.runtime.shared.mu.RUnlock()

	apiKey, err := p.runtime.shared.ModelAPIKey()
	if err != nil {
		p.emitEvent("message.complete", map[string]any{"status": "error", "error": err.Error()})
		return
	}
	settings, err := p.runtime.shared.AgentSettings()
	if err != nil {
		settings = AgentSettings{Reasoning: OfficialReasoningCapability(cfg)}
	}
	nativeModel := newEinoNativeChatModel(einoModelConfig{
		LLM:       cfg,
		APIKey:    apiKey,
		Reasoning: settings.Reasoning,
		Effort:    settings.ReasoningEffort,
	})

	agentCfg, cleanup, err := p.runtime.buildADKAgentConfig(ctx, nativeModel, settings, PromptOptions{}, true)
	if err != nil {
		p.emitEvent("message.complete", map[string]any{"status": "error", "error": err.Error()})
		return
	}
	defer cleanup()

	chatAgent, err := adk.NewChatModelAgent(ctx, agentCfg)
	if err != nil {
		p.emitEvent("message.complete", map[string]any{"status": "error", "error": err.Error()})
		return
	}
	runner := adk.NewRunner(ctx, adk.RunnerConfig{
		Agent:           chatAgent,
		EnableStreaming: true,
	})

	turnInput := append(history, schema.UserMessage(userText))
	if len(turnInput) > einoMaxChatHistory {
		turnInput = turnInput[len(turnInput)-einoMaxChatHistory:]
	}

	var reasoningBuf strings.Builder
	cb := &einoEventCallbacks{
		onDelta: func(delta string) {
			p.emitEvent("message.delta", map[string]any{"delta": delta})
		},
		onReasoning: func(delta string) {
			reasoningBuf.WriteString(delta)
			p.emitEvent("reasoning.delta", map[string]any{"text": delta})
		},
		onToolStart: func(name, context string) {
			p.emitEvent("tool.start", map[string]any{"name": name, "context": context})
		},
		onToolDone: func(name string) {
			p.emitEvent("tool.complete", map[string]any{"name": name})
		},
	}

	iter := runner.Run(ctx, turnInput)
	res, err := collectEinoRunnerEvents(iter, cfg.Model, nil, cb)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			p.emitEvent("message.complete", map[string]any{"status": "error", "error": "AI 对话已停止"})
			return
		}
		p.emitEvent("message.complete", map[string]any{"status": "error", "error": sanitizeAgentDiagnostic(err.Error())})
		return
	}

	updatedHistory := append(turnInput, schema.AssistantMessage(res.Content, nil))
	if len(updatedHistory) > einoMaxChatHistory {
		updatedHistory = updatedHistory[len(updatedHistory)-einoMaxChatHistory:]
	}
	p.mu.Lock()
	p.sessions[sessionID] = updatedHistory
	p.mu.Unlock()
	p.saveSessionHistory(sessionID, updatedHistory)

	payload := map[string]any{
		"status":  "completed",
		"content": res.Content,
		"usage": map[string]any{
			"prompt_tokens":     res.Usage.PromptTokens,
			"completion_tokens": res.Usage.CompletionTokens,
			"total_tokens":      res.Usage.TotalTokens,
			"model":             firstNonEmptyString(res.Usage.Model, cfg.Model),
		},
	}
	if reasoningBuf.Len() > 0 {
		payload["reasoning"] = reasoningBuf.String()
	}
	p.emitEvent("message.complete", payload)
}

type persistedEinoMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (p *einoProcess) sessionFilePath(sessionID string) string {
	dir := p.runtime.sessionDir()
	if dir == "" || sessionID == "" || strings.ContainsAny(sessionID, "/\\..") {
		return ""
	}
	return filepath.Join(dir, sessionID+".json")
}

func (p *einoProcess) saveSessionHistory(sessionID string, history []*schema.Message) {
	path := p.sessionFilePath(sessionID)
	if path == "" {
		return
	}
	items := make([]persistedEinoMessage, 0, len(history))
	for _, msg := range history {
		if msg == nil || strings.TrimSpace(msg.Content) == "" {
			continue
		}
		items = append(items, persistedEinoMessage{Role: string(msg.Role), Content: msg.Content})
	}
	data, err := json.Marshal(items)
	if err != nil {
		return
	}
	_ = writeSecureFile(path, data)
}

func (p *einoProcess) loadSessionHistory(sessionID string) ([]*schema.Message, bool) {
	p.mu.Lock()
	if existing, ok := p.sessions[sessionID]; ok {
		out := append([]*schema.Message(nil), existing...)
		p.mu.Unlock()
		return out, true
	}
	p.mu.Unlock()

	path := p.sessionFilePath(sessionID)
	if path == "" {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var items []persistedEinoMessage
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, false
	}
	history := make([]*schema.Message, 0, len(items))
	for _, item := range items {
		if strings.EqualFold(item.Role, "assistant") {
			history = append(history, schema.AssistantMessage(item.Content, nil))
		} else {
			history = append(history, schema.UserMessage(item.Content))
		}
	}
	return history, true
}

func randomHexID(numBytes int) string {
	buf := make([]byte, numBytes)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
