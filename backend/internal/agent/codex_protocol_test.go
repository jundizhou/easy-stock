package agent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"easy-stock/backend/internal/appsettings"
)

type protocolPeer struct {
	input  *io.PipeWriter
	output *json.Decoder
	reader *io.PipeReader
}

func (p protocolPeer) send(t *testing.T, v any) {
	t.Helper()
	if err := json.NewEncoder(p.input).Encode(v); err != nil {
		t.Fatal(err)
	}
}
func (p protocolPeer) next(t *testing.T) map[string]any {
	t.Helper()
	var v map[string]any
	if err := p.output.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestCodexProtocolApprovalsHistoryAndUsage(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ci, cw := io.Pipe()
	co, ow := io.Pipe()
	si, sw := io.Pipe()
	so, sow := io.Pipe()
	defer ci.Close()
	defer cw.Close()
	defer co.Close()
	defer ow.Close()
	defer si.Close()
	defer sw.Close()
	defer so.Close()
	defer sow.Close()
	go func() { <-ctx.Done(); ci.Close(); co.Close(); si.Close(); so.Close() }()
	done := make(chan error, 1)
	go func() { done <- runCodexProtocol(ctx, ci, ow, sw, so, t.TempDir(), PromptOptions{}, "test-secret") }()
	client := protocolPeer{cw, json.NewDecoder(co), co}
	server := protocolPeer{sow, json.NewDecoder(si), si}
	init := server.next(t)
	if init["method"] != "initialize" {
		t.Fatal(init)
	}
	server.send(t, map[string]any{"id": init["id"], "result": map[string]any{}})
	if f := server.next(t); f["method"] != "initialized" {
		t.Fatal(f)
	}
	if f := client.next(t); f["method"] != "gateway.ready" {
		t.Fatal(f)
	}
	client.send(t, map[string]any{"id": "create", "method": "session.create", "params": map[string]any{"messages": []any{map[string]any{"role": "user", "content": "PRIOR_CONTEXT"}}}})
	start := server.next(t)
	if start["method"] != "thread/start" {
		t.Fatal(start)
	}
	server.send(t, map[string]any{"id": "create", "result": map[string]any{"model": "fixture", "thread": map[string]any{"id": "native"}}})
	session := client.next(t)
	if session["result"].(map[string]any)["session_id"] != "codex:native" {
		t.Fatal(session)
	}
	client.send(t, map[string]any{"id": "prompt", "method": "prompt.submit", "params": map[string]any{"text": "CURRENT"}})
	turn := server.next(t)
	params := turn["params"].(map[string]any)
	input := params["input"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(input, "PRIOR_CONTEXT") || !strings.Contains(input, "CURRENT") {
		t.Fatal("history omitted")
	}
	server.send(t, map[string]any{"id": "prompt", "result": map[string]any{"turn": map[string]any{"id": "turn1"}}})
	client.next(t)
	for _, method := range []string{"item/commandExecution/requestApproval", "item/fileChange/requestApproval", "item/permissions/requestApproval"} {
		server.send(t, map[string]any{"id": 42, "method": method, "params": map[string]any{"command": "echo ok", "permissions": map[string]any{"network": map[string]any{"enabled": true}}}})
		approval := client.next(t)
		if approval["method"] != "approval" {
			t.Fatal(approval)
		}
		client.send(t, map[string]any{"id": approval["id"], "result": map[string]any{"choice": "once"}})
		reply := server.next(t)
		result := reply["result"].(map[string]any)
		if method == "item/permissions/requestApproval" {
			if len(result["permissions"].(map[string]any)) == 0 {
				t.Fatal("approved permissions lost")
			}
		} else if result["decision"] != "accept" {
			t.Fatal(result)
		}
	}
	server.send(t, map[string]any{"id": 43, "method": "item/tool/requestUserInput", "params": map[string]any{"questions": []any{map[string]any{"id": "question1", "question": "Which?", "options": []any{map[string]any{"label": "A"}}}}}})
	question := client.next(t)
	if question["method"] != "clarify" {
		t.Fatal(question)
	}
	client.send(t, map[string]any{"id": question["id"], "result": map[string]any{"answers": map[string]any{"question1": "A"}}})
	answer := server.next(t)
	if answer["id"] != float64(43) {
		t.Fatal(answer)
	}
	for _, count := range []int{10, 20} {
		server.send(t, map[string]any{"method": "thread/tokenUsage/updated", "params": map[string]any{"tokenUsage": map[string]any{"last": map[string]any{"inputTokens": 10, "outputTokens": 5, "totalTokens": 15}, "total": map[string]any{"inputTokens": count + 100, "outputTokens": count/2 + 50, "totalTokens": count*3/2 + 150}}}})
	}
	server.send(t, map[string]any{"method": "item/agentMessage/delta", "params": map[string]any{"itemId": "msg", "delta": "RESULT"}})
	if f := client.next(t); f["method"] != "message.delta" {
		t.Fatal(f)
	}
	server.send(t, map[string]any{"method": "turn/completed", "params": map[string]any{"turn": map[string]any{"status": "completed"}}})
	complete := client.next(t)
	usage := complete["params"].(map[string]any)["usage"].(map[string]any)
	if usage["total_tokens"] != float64(30) {
		t.Fatalf("multi-round usage lost: %v", usage)
	}
	// User cancellation maps to the native turn, never to another submit.
	client.send(t, map[string]any{"id": "stop", "method": "session.interrupt"})
	interrupted := server.next(t)
	if interrupted["method"] != "turn/interrupt" {
		t.Fatal(interrupted)
	}
	cancel()
	<-done
}

func TestCodexProtocolItemCompletedEmptyTextPreservesDeltas(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ci, cw := io.Pipe()
	co, ow := io.Pipe()
	si, sw := io.Pipe()
	so, sow := io.Pipe()
	defer ci.Close()
	defer cw.Close()
	defer co.Close()
	defer ow.Close()
	defer si.Close()
	defer sw.Close()
	defer so.Close()
	defer sow.Close()
	go func() { <-ctx.Done(); ci.Close(); co.Close(); si.Close(); so.Close() }()
	done := make(chan error, 1)
	go func() { done <- runCodexProtocol(ctx, ci, ow, sw, so, t.TempDir(), PromptOptions{}, "test-secret") }()
	client := protocolPeer{cw, json.NewDecoder(co), co}
	server := protocolPeer{sow, json.NewDecoder(si), si}

	init := server.next(t)
	server.send(t, map[string]any{"id": init["id"], "result": map[string]any{}})
	_ = server.next(t) // initialized
	_ = client.next(t) // gateway.ready

	client.send(t, map[string]any{"id": "create", "method": "session.create", "params": map[string]any{}})
	_ = server.next(t) // thread/start
	server.send(t, map[string]any{"id": "create", "result": map[string]any{"model": "fixture", "thread": map[string]any{"id": "native"}}})
	_ = client.next(t) // session.create response

	client.send(t, map[string]any{"id": "prompt", "method": "prompt.submit", "params": map[string]any{"text": "hi"}})
	_ = server.next(t) // turn/start
	server.send(t, map[string]any{"id": "prompt", "result": map[string]any{"turn": map[string]any{"id": "turn1"}}})
	_ = client.next(t) // prompt response

	server.send(t, map[string]any{"method": "item/agentMessage/delta", "params": map[string]any{"itemId": "msg-1", "delta": "part-1 "}})
	_ = client.next(t)
	server.send(t, map[string]any{"method": "item/agentMessage/delta", "params": map[string]any{"itemId": "msg-1", "delta": "part-2"}})
	_ = client.next(t)
	// Completion omits text; previously streamed deltas must remain intact.
	server.send(t, map[string]any{"method": "item/completed", "params": map[string]any{"item": map[string]any{"id": "msg-1", "type": "agentMessage", "phase": "final_answer", "text": ""}}})
	server.send(t, map[string]any{"method": "turn/completed", "params": map[string]any{"turn": map[string]any{"status": "completed"}}})

	complete := client.next(t)
	if complete["method"] != "message.complete" {
		t.Fatalf("expected message.complete, got %+v", complete)
	}
	got := complete["params"].(map[string]any)["content"]
	if got != "part-1 part-2" {
		t.Fatalf("streamed deltas overwritten by empty item/completed: got %q", got)
	}
	cancel()
	<-done
}

func TestCodexRenderConfigurationAlignsStreamIdleTimeout(t *testing.T) {
	h := NewHermesRuntime(HermesConfig{Home: t.TempDir()})
	key := "test-key"
	if err := h.SyncLLM(appsettings.LLM{
		Provider:               "custom",
		BaseURL:                "https://example.com/v1",
		Model:                  "test-model",
		APIMode:                "responses",
		ResponseTimeoutSeconds: 60,
	}, &key); err != nil {
		t.Fatal(err)
	}
	c := NewCodexRuntime(CodexConfig{Home: t.TempDir()}, h)

	baseConfig, _, err := c.renderConfiguration(PromptOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(baseConfig, "stream_idle_timeout_ms = 60000\n") {
		t.Fatalf("expected default stream_idle_timeout_ms = 60000, got:\n%s", baseConfig)
	}

	scopedConfig, _, err := c.renderConfiguration(PromptOptions{
		Sandbox:              true,
		DisableTools:         true,
		FirstResponseTimeout: 150 * time.Second,
		IdleTimeout:          90 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(scopedConfig, "stream_idle_timeout_ms = 160000\n") {
		t.Fatalf("expected aligned stream_idle_timeout_ms = 160000, got:\n%s", scopedConfig)
	}
}

type fakeCodexProcess struct {
	inReader  *io.PipeReader
	inWriter  *io.PipeWriter
	outReader *io.PipeReader
	outWriter *io.PipeWriter
	errReader *io.PipeReader
	errWriter *io.PipeWriter
	stopOnce  sync.Once
	done      chan struct{}
}

func newFakeCodexProcess() *fakeCodexProcess {
	ir, iw := io.Pipe()
	or, ow := io.Pipe()
	er, ew := io.Pipe()
	return &fakeCodexProcess{
		inReader: ir, inWriter: iw,
		outReader: or, outWriter: ow,
		errReader: er, errWriter: ew,
		done: make(chan struct{}),
	}
}

func (p *fakeCodexProcess) Input() io.WriteCloser { return p.inWriter }
func (p *fakeCodexProcess) Output() io.ReadCloser { return p.outReader }
func (p *fakeCodexProcess) Errors() io.ReadCloser { return p.errReader }
func (p *fakeCodexProcess) Wait() error           { <-p.done; return nil }
func (p *fakeCodexProcess) Stop() error {
	p.stopOnce.Do(func() {
		_ = p.inWriter.Close()
		_ = p.inReader.Close()
		_ = p.outWriter.Close()
		_ = p.errWriter.Close()
		close(p.done)
	})
	return nil
}

func TestCodexPromptWithProcessCapturesStderrRedactsSecretsAndHonorsAutoApprove(t *testing.T) {
	h := NewHermesRuntime(HermesConfig{Home: t.TempDir()})
	key := "super-secret-codex-key-999"
	if err := h.SyncLLM(appsettings.LLM{
		Provider: "custom",
		BaseURL:  "https://example.com/v1",
		Model:    "test-model",
		APIMode:  "responses",
	}, &key); err != nil {
		t.Fatal(err)
	}
	c := NewCodexRuntime(CodexConfig{Home: t.TempDir()}, h)

	t.Run("unexpected exit includes redacted stderr", func(t *testing.T) {
		p := newFakeCodexProcess()
		go func() {
			_, _ = p.errWriter.Write([]byte("fatal: upstream 401 with key " + key + "\n"))
			_ = p.errWriter.Close()
			_ = p.outWriter.Close()
		}()
		_, err := c.promptWithProcess(context.Background(), p, "hello", PromptOptions{})
		if err == nil {
			t.Fatal("expected error on unexpected exit")
		}
		if !strings.Contains(err.Error(), "运行时详情：") || !strings.Contains(err.Error(), "upstream 401") {
			t.Fatalf("expected stderr diagnostic in error, got: %v", err)
		}
		if strings.Contains(err.Error(), key) {
			t.Fatalf("secret leaked in error: %v", err)
		}
	})

	t.Run("auto approve and empty complete content preservation", func(t *testing.T) {
		p := newFakeCodexProcess()
		var approvalChoice string
		go func() {
			dec := json.NewDecoder(p.inReader)
			enc := json.NewEncoder(p.outWriter)
			_ = enc.Encode(map[string]any{"method": "gateway.ready"})
			var req map[string]any
			if err := dec.Decode(&req); err != nil {
				return
			}
			_ = enc.Encode(map[string]any{"id": "create", "result": map[string]any{"session_id": "codex:1"}})
			if err := dec.Decode(&req); err != nil {
				return
			}
			_ = enc.Encode(map[string]any{"id": "app-1", "method": "approval", "params": map[string]any{"command": "python3"}})
			var reply map[string]any
			if err := dec.Decode(&reply); err == nil {
				if res, ok := reply["result"].(map[string]any); ok {
					approvalChoice = stringValue(res["choice"])
				}
			}
			_ = enc.Encode(map[string]any{"method": "message.delta", "params": map[string]any{"delta": "streamed answer"}})
			_ = enc.Encode(map[string]any{"method": "message.complete", "params": map[string]any{"content": ""}})
		}()
		res, err := c.promptWithProcess(context.Background(), p, "hello", PromptOptions{Sandbox: true, AutoApprove: true})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if approvalChoice != "session" {
			t.Fatalf("expected AutoApprove choice=session, got %q", approvalChoice)
		}
		if res.Content != "streamed answer" {
			t.Fatalf("expected preserved streamed content, got %q", res.Content)
		}
	})

	t.Run("watchdog timeout attaches redacted stderr", func(t *testing.T) {
		p := newFakeCodexProcess()
		go func() {
			_, _ = p.errWriter.Write([]byte("slow proxy warning token=" + key + "\n"))
		}()
		_, err := c.promptWithProcess(context.Background(), p, "hello", PromptOptions{FirstResponseTimeout: 120 * time.Millisecond})
		var timeoutErr *PromptTimeoutError
		if !errors.As(err, &timeoutErr) {
			t.Fatalf("expected PromptTimeoutError, got %v", err)
		}
		if !strings.Contains(timeoutErr.RuntimeDetail, "slow proxy warning") {
			t.Fatalf("expected stderr detail on timeout, got %q", timeoutErr.RuntimeDetail)
		}
		if strings.Contains(timeoutErr.RuntimeDetail, key) {
			t.Fatalf("secret leaked in timeout detail: %q", timeoutErr.RuntimeDetail)
		}
	})
}

func TestCodexProtocolPermissionModesAndSandboxIsolation(t *testing.T) {
	t.Run("maps interactive permission modes on create and resume", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ci, cw := io.Pipe()
		co, ow := io.Pipe()
		si, sw := io.Pipe()
		so, sow := io.Pipe()
		defer ci.Close()
		defer cw.Close()
		defer co.Close()
		defer ow.Close()
		defer si.Close()
		defer sw.Close()
		defer so.Close()
		defer sow.Close()
		go func() { <-ctx.Done(); ci.Close(); co.Close(); si.Close(); so.Close() }()
		done := make(chan error, 1)
		go func() { done <- runCodexProtocol(ctx, ci, ow, sw, so, t.TempDir(), PromptOptions{}, "test-secret") }()
		client := protocolPeer{cw, json.NewDecoder(co), co}
		server := protocolPeer{sow, json.NewDecoder(si), si}

		init := server.next(t)
		server.send(t, map[string]any{"id": init["id"], "result": map[string]any{}})
		_ = server.next(t) // initialized
		_ = client.next(t) // gateway.ready

		// Invalid mode is rejected with -32602 without touching Codex app-server.
		client.send(t, map[string]any{"id": "bad", "method": "session.create", "params": map[string]any{"permission_mode": "invalid"}})
		badResp := client.next(t)
		if badResp["id"] != "bad" || badResp["error"].(map[string]any)["code"] != float64(-32602) {
			t.Fatalf("expected -32602 for invalid permission_mode, got %+v", badResp)
		}

		cases := []struct {
			id             string
			method         string
			mode           string
			wantMethod     string
			wantApproval   string
			wantSandbox    string
			extraParams    map[string]any
		}{
			{id: "c1", method: "session.create", mode: PermissionModeReadOnly, wantMethod: "thread/start", wantApproval: "on-request", wantSandbox: "read-only"},
			{id: "c2", method: "session.resume", mode: PermissionModeWorkspaceAuto, wantMethod: "thread/resume", wantApproval: "never", wantSandbox: "workspace-write", extraParams: map[string]any{"session_id": "codex:t1"}},
			{id: "c3", method: "session.resume", mode: PermissionModeFullAccess, wantMethod: "thread/resume", wantApproval: "never", wantSandbox: "danger-full-access", extraParams: map[string]any{"session_id": "codex:t1"}},
			{id: "c4", method: "session.create", mode: PermissionModeDefault, wantMethod: "thread/start", wantApproval: "on-request", wantSandbox: "workspace-write"},
		}
		for _, tc := range cases {
			params := map[string]any{"permission_mode": tc.mode}
			for k, v := range tc.extraParams {
				params[k] = v
			}
			client.send(t, map[string]any{"id": tc.id, "method": tc.method, "params": params})
			forwarded := server.next(t)
			if forwarded["method"] != tc.wantMethod {
				t.Fatalf("%s: got method %v, want %s", tc.id, forwarded["method"], tc.wantMethod)
			}
			fwdParams := forwarded["params"].(map[string]any)
			if fwdParams["approvalPolicy"] != tc.wantApproval || fwdParams["sandbox"] != tc.wantSandbox {
				t.Fatalf("%s: got approvalPolicy=%v sandbox=%v, want %s/%s", tc.id, fwdParams["approvalPolicy"], fwdParams["sandbox"], tc.wantApproval, tc.wantSandbox)
			}
			server.send(t, map[string]any{"id": tc.id, "result": map[string]any{"model": "fixture", "thread": map[string]any{"id": "t1"}}})
			_ = client.next(t)
		}
		cancel()
		<-done
	})

	t.Run("sandbox task ignores permission_mode escalation", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ci, cw := io.Pipe()
		co, ow := io.Pipe()
		si, sw := io.Pipe()
		so, sow := io.Pipe()
		defer ci.Close()
		defer cw.Close()
		defer co.Close()
		defer ow.Close()
		defer si.Close()
		defer sw.Close()
		defer so.Close()
		defer sow.Close()
		go func() { <-ctx.Done(); ci.Close(); co.Close(); si.Close(); so.Close() }()
		done := make(chan error, 1)
		go func() { done <- runCodexProtocol(ctx, ci, ow, sw, so, t.TempDir(), PromptOptions{Sandbox: true}, "test-secret") }()
		client := protocolPeer{cw, json.NewDecoder(co), co}
		server := protocolPeer{sow, json.NewDecoder(si), si}

		init := server.next(t)
		server.send(t, map[string]any{"id": init["id"], "result": map[string]any{}})
		_ = server.next(t)
		_ = client.next(t)

		client.send(t, map[string]any{"id": "s1", "method": "session.create", "params": map[string]any{"permission_mode": PermissionModeFullAccess}})
		forwarded := server.next(t)
		fwdParams := forwarded["params"].(map[string]any)
		if fwdParams["approvalPolicy"] != "never" || fwdParams["sandbox"] != "read-only" || fwdParams["ephemeral"] != true {
			t.Fatalf("sandbox task policy was weakened: %+v", fwdParams)
		}
		cancel()
		<-done
	})
}

func TestCodexProtocolRetryStatusAndServerRequestResolved(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ci, cw := io.Pipe()
	co, ow := io.Pipe()
	si, sw := io.Pipe()
	so, sow := io.Pipe()
	defer ci.Close()
	defer cw.Close()
	defer co.Close()
	defer ow.Close()
	defer si.Close()
	defer sw.Close()
	defer so.Close()
	defer sow.Close()
	go func() { <-ctx.Done(); ci.Close(); co.Close(); si.Close(); so.Close() }()
	done := make(chan error, 1)
	go func() { done <- runCodexProtocol(ctx, ci, ow, sw, so, t.TempDir(), PromptOptions{}, "test-secret") }()
	client := protocolPeer{cw, json.NewDecoder(co), co}
	server := protocolPeer{sow, json.NewDecoder(si), si}

	init := server.next(t)
	server.send(t, map[string]any{"id": init["id"], "result": map[string]any{}})
	_ = server.next(t)
	_ = client.next(t)

	// userMessage item/started is ignored; commandExecution emits readable status.
	server.send(t, map[string]any{"method": "item/started", "params": map[string]any{"item": map[string]any{"id": "u1", "type": "userMessage"}}})
	server.send(t, map[string]any{"method": "item/started", "params": map[string]any{"item": map[string]any{"id": "c1", "type": "commandExecution", "command": "echo hi"}}})
	statusFrame := client.next(t)
	if statusFrame["method"] != "status.update" || !strings.Contains(stringValue(statusFrame["params"].(map[string]any)["text"]), "正在执行命令：echo hi") {
		t.Fatalf("unexpected command status frame: %+v", statusFrame)
	}

	// Retryable error emits status.update instead of silently disappearing.
	server.send(t, map[string]any{"method": "error", "params": map[string]any{"willRetry": true, "error": map[string]any{"message": "upstream 502"}}})
	retryFrame := client.next(t)
	if retryFrame["method"] != "status.update" || retryFrame["params"].(map[string]any)["kind"] != "retry" {
		t.Fatalf("expected retry status.update, got %+v", retryFrame)
	}

	// serverRequest/resolved cancels the mapped client approval request ID.
	server.send(t, map[string]any{"id": 0, "method": "item/commandExecution/requestApproval", "params": map[string]any{"command": "curl https://example.com"}})
	approval := client.next(t)
	if approval["method"] != "approval" {
		t.Fatalf("expected approval frame, got %+v", approval)
	}
	server.send(t, map[string]any{"method": "serverRequest/resolved", "params": map[string]any{"requestId": 0}})
	cancelFrame := client.next(t)
	if cancelFrame["method"] != "request.cancel" || cancelFrame["params"].(map[string]any)["id"] != approval["id"] {
		t.Fatalf("expected request.cancel for %v, got %+v", approval["id"], cancelFrame)
	}

	cancel()
	<-done
}
