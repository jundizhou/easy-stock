package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"easy-stock/backend/internal/appsettings"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func setupEinoTestService(t *testing.T, llm appsettings.LLM, apiKey string) (*Service, string) {
	t.Helper()
	home := t.TempDir()
	svc := NewService(ServiceConfig{
		Hermes:         HermesConfig{Home: home, WorkDir: home},
		Codex:          CodexConfig{Home: filepath.Join(home, "codex")},
		Eino:           EinoConfig{Home: filepath.Join(home, "eino-sessions")},
		DefaultRuntime: Eino,
	})
	if err := svc.SyncLLM(llm, &apiKey); err != nil {
		t.Fatalf("SyncLLM failed: %v", err)
	}
	if err := svc.SelectRuntime(Eino); err != nil {
		t.Fatalf("SelectRuntime(Eino) failed: %v", err)
	}
	return svc, home
}

func TestEinoZeroToolChatCompletionsAndReasoning(t *testing.T) {
	var seenBody map[string]any
	var seenAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		seenAuth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&seenBody); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		chunks := []string{
			`data: {"choices":[{"delta":{"reasoning_content":"先看估值与现金流"}}]}`,
			`data: {"choices":[{"delta":{"content":"结论："}}]}`,
			`data: {"choices":[{"delta":{"content":"现金流稳健"},"finish_reason":"stop"}]}`,
			`data: {"choices":[],"usage":{"prompt_tokens":120,"completion_tokens":45,"total_tokens":165}}`,
			`data: [DONE]`,
		}
		for _, line := range chunks {
			fmt.Fprintln(w, line)
			fmt.Fprintln(w)
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer srv.Close()

	svc, _ := setupEinoTestService(t, appsettings.LLM{
		Provider: "openai",
		BaseURL:  srv.URL + "/v1",
		Model:    "gpt-test",
		APIMode:  "chat_completions",
	}, "sk-eino-test")

	if st := svc.Status(); !st.Available || !st.Configured || st.Runtime != Eino {
		t.Fatalf("unexpected Eino status: %+v", st)
	}

	var progressObserved bool
	res, err := svc.PromptWithOptions(context.Background(), "分析宁德时代", PromptOptions{
		Sandbox:      true,
		AutoApprove:  true,
		DisableTools: true,
		OnProgress: func(p PromptProgress) {
			if p.TextBytes > 0 || p.ReasoningBytes > 0 {
				progressObserved = true
			}
		},
	})
	if err != nil {
		t.Fatalf("PromptWithOptions failed: %v", err)
	}
	if seenAuth != "Bearer sk-eino-test" {
		t.Fatalf("unexpected Authorization header: %q", seenAuth)
	}
	if _, hasTools := seenBody["tools"]; hasTools {
		t.Fatalf("expected tools omitted when DisableTools=true, got %v", seenBody["tools"])
	}
	if res.Runtime != Eino {
		t.Fatalf("expected runtime %q, got %q", Eino, res.Runtime)
	}
	if res.Content != "结论：现金流稳健" {
		t.Fatalf("unexpected content: %q", res.Content)
	}
	if res.Usage.PromptTokens != 120 || res.Usage.CompletionTokens != 45 || res.Usage.TotalTokens != 165 {
		t.Fatalf("unexpected usage: %+v", res.Usage)
	}
	if !progressObserved {
		t.Fatal("expected streaming progress callback to observe output")
	}
}

func TestEinoResponsesAPIStreaming(t *testing.T) {
	var seenBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&seenBody); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		events := []string{
			`data: {"type":"response.reasoning_summary_text.delta","delta":"拆解主营毛利"}`,
			`data: {"type":"response.output_text.delta","delta":"毛利率"}`,
			`data: {"type":"response.output_text.delta","delta":"同比提升"}`,
			`data: {"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":88,"output_tokens":22,"total_tokens":110}}}`,
		}
		for _, e := range events {
			fmt.Fprintln(w, e)
			fmt.Fprintln(w)
		}
	}))
	defer srv.Close()

	svc, _ := setupEinoTestService(t, appsettings.LLM{
		Provider: "openai",
		BaseURL:  srv.URL + "/v1",
		Model:    "gpt-responses-test",
		APIMode:  "responses",
	}, "sk-resp")

	res, err := svc.PromptWithOptions(context.Background(), "分析毛利率", PromptOptions{DisableTools: true})
	if err != nil {
		t.Fatalf("Responses prompt failed: %v", err)
	}
	if res.Content != "毛利率同比提升" {
		t.Fatalf("unexpected content: %q", res.Content)
	}
	if res.Usage.PromptTokens != 88 || res.Usage.CompletionTokens != 22 || res.Usage.TotalTokens != 110 {
		t.Fatalf("unexpected usage: %+v", res.Usage)
	}
	if seenBody["store"] != false {
		t.Fatalf("expected store=false in Responses request, got %v", seenBody["store"])
	}
}

func TestEinoAnthropicMessagesStreaming(t *testing.T) {
	var seenAPIKey, seenVersion string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAPIKey = r.Header.Get("x-api-key")
		seenVersion = r.Header.Get("anthropic-version")
		if r.URL.Path != "/v1/messages" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		events := []string{
			"event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":50,\"output_tokens\":0}}}",
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"校验估值\"}}",
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":1,\"delta\":{\"type\":\"text_delta\",\"text\":\"估值合理\"}}",
			"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":18}}",
			"event: message_stop\ndata: {\"type\":\"message_stop\"}",
		}
		for _, e := range events {
			fmt.Fprintln(w, e)
			fmt.Fprintln(w)
		}
	}))
	defer srv.Close()

	svc, _ := setupEinoTestService(t, appsettings.LLM{
		Provider: "anthropic",
		BaseURL:  srv.URL + "/v1",
		Model:    "claude-sonnet-5",
		APIMode:  "anthropic_messages",
	}, "sk-ant-test")

	res, err := svc.PromptWithOptions(context.Background(), "评估估值", PromptOptions{DisableTools: true})
	if err != nil {
		t.Fatalf("Anthropic prompt failed: %v", err)
	}
	if seenAPIKey != "sk-ant-test" || seenVersion != einoAnthropicVersion {
		t.Fatalf("unexpected Anthropic headers: key=%q version=%q", seenAPIKey, seenVersion)
	}
	if res.Content != "估值合理" {
		t.Fatalf("unexpected content: %q", res.Content)
	}
	if res.Usage.PromptTokens != 50 || res.Usage.CompletionTokens != 18 || res.Usage.TotalTokens != 68 {
		t.Fatalf("unexpected usage: %+v", res.Usage)
	}
}

func TestEinoSkillProgressiveDisclosureAndStreamableMCP(t *testing.T) {
	// 1. Start a real official MCP Streamable HTTP server exposing a quote tool.
	type quoteArgs struct {
		Symbol string `json:"symbol" jsonschema:"Stock symbol"`
	}
	mcpServer := mcp.NewServer(&mcp.Implementation{Name: "test-quote-mcp", Version: "1.0.0"}, nil)
	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "mcp_quote_lookup",
		Description: "Query live quote from remote MCP server",
	}, func(_ context.Context, _ *mcp.CallToolRequest, args quoteArgs) (*mcp.CallToolResult, any, error) {
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: fmt.Sprintf("%s price=185.50 change=+3.2%%", args.Symbol)},
			},
		}, nil, nil
	})
	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return mcpServer }, &mcp.StreamableHTTPOptions{Stateless: true})
	var seenMCPHeader string
	mcpHTTP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenMCPHeader = r.Header.Get("X-MCP-Key")
		mcpHandler.ServeHTTP(w, r)
	}))
	defer mcpHTTP.Close()

	// 2. Mock OpenAI Chat Completions server driving 3-turn ReAct:
	//    Turn 1: calls official Eino `skill` tool to load `a-share-demo`
	//    Turn 2: calls `skill_read_file` + remote MCP tool `mcp_quote_lookup`
	//    Turn 3: produces final grounded answer combining skill ref + MCP quote
	var round atomic.Int32
	var mu sync.Mutex
	var capturedToolResults []string
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
			Tools []struct {
				Function struct {
					Name string `json:"name"`
				} `json:"function"`
			} `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode llm request: %v", err)
		}
		mu.Lock()
		for _, m := range body.Messages {
			if m.Role == "tool" {
				capturedToolResults = append(capturedToolResults, m.Content)
			}
		}
		mu.Unlock()

		step := round.Add(1)
		w.Header().Set("Content-Type", "application/json")
		switch step {
		case 1:
			// Verify skill, skill_read_file, and mcp_quote_lookup are all registered in Eino.
			names := map[string]bool{}
			for _, tl := range body.Tools {
				names[tl.Function.Name] = true
			}
			for _, want := range []string{"skill", "skill_read_file", "mcp_quote_lookup"} {
				if !names[want] {
					t.Errorf("expected tool %q to be exposed to LLM, got %v", want, names)
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []any{map[string]any{
					"finish_reason": "tool_calls",
					"message": map[string]any{
						"role": "assistant",
						"tool_calls": []any{map[string]any{
							"id":   "call_skill_1",
							"type": "function",
							"function": map[string]any{
								"name":      "skill",
								"arguments": `{"skill":"a-share-demo"}`,
							},
						}},
					},
				}},
				"usage": map[string]any{"prompt_tokens": 100, "completion_tokens": 20, "total_tokens": 120},
			})
		case 2:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []any{map[string]any{
					"finish_reason": "tool_calls",
					"message": map[string]any{
						"role": "assistant",
						"tool_calls": []any{
							map[string]any{
								"id":   "call_ref_2",
								"type": "function",
								"function": map[string]any{
									"name":      "skill_read_file",
									"arguments": `{"skill_name":"a-share-demo","path":"references/rules.md"}`,
								},
							},
							map[string]any{
								"id":   "call_mcp_3",
								"type": "function",
								"function": map[string]any{
									"name":      "mcp_quote_lookup",
									"arguments": `{"symbol":"SZ300750"}`,
								},
							},
						},
					},
				}},
				"usage": map[string]any{"prompt_tokens": 150, "completion_tokens": 30, "total_tokens": 180},
			})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []any{map[string]any{
					"finish_reason": "stop",
					"message": map[string]any{
						"role":    "assistant",
						"content": "已按 Skill 规则结合 MCP 实时报价完成分析：SZ300750 现价 185.50。",
					},
				}},
				"usage": map[string]any{"prompt_tokens": 200, "completion_tokens": 40, "total_tokens": 240},
			})
		}
	}))
	defer llmSrv.Close()

	svc, home := setupEinoTestService(t, appsettings.LLM{
		Provider: "openai",
		BaseURL:  llmSrv.URL + "/v1",
		Model:    "eino-react-model",
		APIMode:  "chat_completions",
	}, "sk-react")

	// Install a nested category SKILL.md + references/rules.md into hermes-home/skills.
	skillDir := filepath.Join(home, "skills", "research", "a-share-demo")
	if err := os.MkdirAll(filepath.Join(skillDir, "references"), 0o700); err != nil {
		t.Fatal(err)
	}
	skillMD := "---\nname: a-share-demo\ndescription: A 股短线研判示范技能\n---\n# 规则\n先读 references/rules.md 再查行情。"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(skillMD), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "references", "rules.md"), []byte("核心原则：量价齐升优先。"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Register the remote Streamable HTTP MCP server in shared AgentSettings.
	settings, err := svc.AgentSettings()
	if err != nil {
		t.Fatalf("AgentSettings: %v", err)
	}
	settings.MCPServers = []MCPServerInfo{{
		Name:      "remote-quote",
		Enabled:   true,
		Transport: "http",
		URL:       mcpHTTP.URL,
		Headers:   map[string]string{"X-MCP-Key": "secret-header-123"},
		Timeout:   15,
	}}
	if err := svc.SyncAgentSettings(settings); err != nil {
		t.Fatalf("SyncAgentSettings: %v", err)
	}

	// Execute interactive-style Prompt (Sandbox=false so user Skills + MCP are active).
	res, err := svc.PromptWithOptions(context.Background(), "用 a-share-demo 分析 SZ300750", PromptOptions{})
	if err != nil {
		t.Fatalf("Eino ReAct with Skill + MCP failed: %v", err)
	}
	if !strings.Contains(res.Content, "185.50") {
		t.Fatalf("unexpected final answer: %q", res.Content)
	}
	if seenMCPHeader != "secret-header-123" {
		t.Fatalf("expected MCP header propagated, got %q", seenMCPHeader)
	}
	if res.Usage.TotalTokens != 540 {
		t.Fatalf("expected accumulated usage 540 across 3 turns, got %+v", res.Usage)
	}
	joinedToolOutputs := strings.Join(capturedToolResults, "\n")
	if !strings.Contains(joinedToolOutputs, "先读 references/rules.md") {
		t.Fatalf("expected SKILL.md content loaded via Eino skill middleware, got: %s", joinedToolOutputs)
	}
	if !strings.Contains(joinedToolOutputs, "量价齐升优先") {
		t.Fatalf("expected skill reference content loaded, got: %s", joinedToolOutputs)
	}
	if !strings.Contains(joinedToolOutputs, "SZ300750 price=185.50") {
		t.Fatalf("expected MCP tool output received, got: %s", joinedToolOutputs)
	}
}

func TestEinoSkillReadFileRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	skillDir := filepath.Join(dir, "demo")
	_ = os.MkdirAll(skillDir, 0o700)
	_ = os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: demo\ndescription: d\n---\nbody"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "secret.txt"), []byte("top-secret"), 0o600)

	backend := newEinoSkillBackend(dir, []SkillInfo{{Name: "demo", Enabled: true}})
	readTool := &einoSkillReadFileTool{backend: backend}
	if _, err := readTool.InvokableRun(context.Background(), `{"skill_name":"demo","path":"../secret.txt"}`); err == nil {
		t.Fatal("expected traversal path to be rejected")
	}
}

func TestEinoInteractiveChatJSONRPCProcessAndResume(t *testing.T) {
	var seenTurnCount atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		turn := seenTurnCount.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		reply := fmt.Sprintf("第%d轮回复（历史消息数=%d）", turn, len(body.Messages))
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"思考中\"}}]}\n\n")
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q},\"finish_reason\":\"stop\"}]}\n\n", reply)
		fmt.Fprintf(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":30,\"completion_tokens\":10,\"total_tokens\":40}}\n\n")
		fmt.Fprintf(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	svc, _ := setupEinoTestService(t, appsettings.LLM{
		Provider: "openai",
		BaseURL:  srv.URL + "/v1",
		Model:    "chat-model",
		APIMode:  "chat_completions",
	}, "sk-chat")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Session 1: create + prompt
	proc1, err := svc.Start(ctx)
	if err != nil {
		t.Fatalf("Start process 1: %v", err)
	}
	sc1 := bufio.NewScanner(proc1.Output())
	readFrame := func(sc *bufio.Scanner) map[string]any {
		t.Helper()
		if !sc.Scan() {
			t.Fatalf("unexpected EOF reading JSON-RPC frame: %v", sc.Err())
		}
		var f map[string]any
		if err := json.Unmarshal(sc.Bytes(), &f); err != nil {
			t.Fatalf("unmarshal frame: %v", err)
		}
		return f
	}

	ready := readFrame(sc1)
	if ready["params"].(map[string]any)["type"] != "gateway.ready" {
		t.Fatalf("expected gateway.ready, got %v", ready)
	}
	_, _ = fmt.Fprintln(proc1.Input(), `{"jsonrpc":"2.0","id":"req-1","method":"session.create","params":{}}`)
	created := readFrame(sc1)
	sessionID := created["result"].(map[string]any)["session_id"].(string)
	if !strings.HasPrefix(sessionID, "eino-") {
		t.Fatalf("unexpected session id: %q", sessionID)
	}

	_, _ = fmt.Fprintf(proc1.Input(), `{"jsonrpc":"2.0","id":"req-2","method":"prompt.submit","params":{"session_id":%q,"text":"你好"}}`+"\n", sessionID)
	var completedContent string
	var gotReasoning, gotDelta bool
	for sc1.Scan() {
		var f map[string]any
		_ = json.Unmarshal(sc1.Bytes(), &f)
		params, _ := f["params"].(map[string]any)
		if params == nil {
			continue
		}
		switch params["type"] {
		case "reasoning.delta":
			gotReasoning = true
		case "message.delta":
			gotDelta = true
		case "message.complete":
			payload := params["payload"].(map[string]any)
			completedContent = payload["content"].(string)
			goto turn1Done
		}
	}
turn1Done:
	_ = proc1.Stop()
	_ = proc1.Wait()

	if !gotReasoning || !gotDelta || !strings.Contains(completedContent, "第1轮回复") {
		t.Fatalf("turn 1 incomplete: reasoning=%v delta=%v content=%q", gotReasoning, gotDelta, completedContent)
	}

	// Session 2: resume persisted session across new process
	proc2, err := svc.Start(ctx)
	if err != nil {
		t.Fatalf("Start process 2: %v", err)
	}
	sc2 := bufio.NewScanner(proc2.Output())
	_ = readFrame(sc2) // gateway.ready
	_, _ = fmt.Fprintf(proc2.Input(), `{"jsonrpc":"2.0","id":"req-3","method":"session.resume","params":{"session_id":%q}}`+"\n", sessionID)
	resumed := readFrame(sc2)
	if resumed["result"].(map[string]any)["resumed"] != sessionID {
		t.Fatalf("expected resumed session %q, got %v", sessionID, resumed)
	}
	_, _ = fmt.Fprintf(proc2.Input(), `{"jsonrpc":"2.0","id":"req-4","method":"prompt.submit","params":{"session_id":%q,"text":"继续分析"}}`+"\n", sessionID)
	var turn2Content string
	for sc2.Scan() {
		var f map[string]any
		_ = json.Unmarshal(sc2.Bytes(), &f)
		params, _ := f["params"].(map[string]any)
		if params != nil && params["type"] == "message.complete" {
			turn2Content = params["payload"].(map[string]any)["content"].(string)
			break
		}
	}
	_ = proc2.Stop()
	_ = proc2.Wait()

	// History should include system prompt + turn1 user + turn1 assistant + turn2 user (>= 4 messages)
	if !strings.Contains(turn2Content, "第2轮回复") || !strings.Contains(turn2Content, "历史消息数=4") {
		t.Fatalf("expected resumed session history preserved, got %q", turn2Content)
	}
}
