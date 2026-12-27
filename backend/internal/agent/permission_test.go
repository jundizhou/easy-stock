package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"easy-stock/backend/internal/appsettings"
)

func TestValidateChatPermissionMode(t *testing.T) {
	cases := []struct {
		raw     string
		want    string
		wantErr bool
	}{
		{raw: "", want: PermissionModeDefault},
		{raw: "default", want: PermissionModeDefault},
		{raw: "  DEFAULT  ", want: PermissionModeDefault},
		{raw: "read_only", want: PermissionModeReadOnly},
		{raw: "workspace_auto", want: PermissionModeWorkspaceAuto},
		{raw: "full_access", want: PermissionModeFullAccess},
		{raw: "sudo", wantErr: true},
		{raw: "danger-full-access", wantErr: true},
	}
	for _, tc := range cases {
		got, err := ValidateChatPermissionMode(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("ValidateChatPermissionMode(%q): expected error, got %q", tc.raw, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("ValidateChatPermissionMode(%q): unexpected error: %v", tc.raw, err)
		}
		if got != tc.want {
			t.Fatalf("ValidateChatPermissionMode(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestHermesChatProtocolPermissionModes(t *testing.T) {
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
	go func() { done <- runHermesChatProtocol(ctx, ci, ow, sw, so) }()
	client := protocolPeer{cw, json.NewDecoder(co), co}
	server := protocolPeer{sow, json.NewDecoder(si), si}

	// 1. Invalid permission_mode fails with -32602 without reaching Hermes.
	client.send(t, map[string]any{
		"jsonrpc": "2.0",
		"id":      "bad-1",
		"method":  "session.create",
		"params":  map[string]any{"permission_mode": "unlimited"},
	})
	badResp := client.next(t)
	if badResp["id"] != "bad-1" {
		t.Fatalf("expected bad-1 error response, got %+v", badResp)
	}
	errObj, _ := badResp["error"].(map[string]any)
	if errObj["code"] != float64(-32602) {
		t.Fatalf("expected -32602 error, got %+v", badResp)
	}

	// 2. full_access strips permission_mode and sends config.set(yolo=on, scope=session) before returning session.create result.
	client.send(t, map[string]any{
		"jsonrpc": "2.0",
		"id":      "create-full",
		"method":  "session.create",
		"params":  map[string]any{"permission_mode": "full_access", "messages": []any{}},
	})
	createReq := server.next(t)
	if createReq["method"] != "session.create" {
		t.Fatalf("expected session.create, got %+v", createReq)
	}
	if _, leaked := createReq["params"].(map[string]any)["permission_mode"]; leaked {
		t.Fatalf("permission_mode leaked to Hermes: %+v", createReq)
	}
	server.send(t, map[string]any{
		"jsonrpc": "2.0",
		"id":      "create-full",
		"result":  map[string]any{"session_id": "live-1", "stored_session_id": "stored-1"},
	})
	cfgReq := server.next(t)
	if cfgReq["method"] != "config.set" {
		t.Fatalf("expected config.set after session.create, got %+v", cfgReq)
	}
	cfgParams := cfgReq["params"].(map[string]any)
	if cfgParams["key"] != "yolo" || cfgParams["value"] != "on" || cfgParams["scope"] != "session" || cfgParams["session_id"] != "live-1" {
		t.Fatalf("unexpected config.set params: %+v", cfgParams)
	}
	// An intervening event notification must pass through cleanly.
	server.send(t, map[string]any{"jsonrpc": "2.0", "method": "event", "params": map[string]any{"type": "session.info", "payload": map[string]any{}}})
	if ev := client.next(t); ev["method"] != "event" {
		t.Fatalf("expected session.info event passthrough, got %+v", ev)
	}
	server.send(t, map[string]any{"jsonrpc": "2.0", "id": cfgReq["id"], "result": map[string]any{"key": "yolo", "value": "1"}})
	createResp := client.next(t)
	if createResp["id"] != "create-full" || createResp["result"].(map[string]any)["session_id"] != "live-1" {
		t.Fatalf("expected original session.create response, got %+v", createResp)
	}

	// 3. Resuming with workspace_auto on Hermes must never escalate to yolo=on (forces yolo=off).
	client.send(t, map[string]any{
		"jsonrpc": "2.0",
		"id":      "resume-safe",
		"method":  "session.resume",
		"params":  map[string]any{"session_id": "stored-1", "permission_mode": "workspace_auto"},
	})
	resumeReq := server.next(t)
	if resumeReq["method"] != "session.resume" {
		t.Fatalf("expected session.resume, got %+v", resumeReq)
	}
	if _, leaked := resumeReq["params"].(map[string]any)["permission_mode"]; leaked {
		t.Fatalf("permission_mode leaked on resume: %+v", resumeReq)
	}
	server.send(t, map[string]any{
		"jsonrpc": "2.0",
		"id":      "resume-safe",
		"result":  map[string]any{"session_id": "live-2", "stored_session_id": "stored-1"},
	})
	cfgOffReq := server.next(t)
	cfgOffParams := cfgOffReq["params"].(map[string]any)
	if cfgOffReq["method"] != "config.set" || cfgOffParams["value"] != "off" || cfgOffParams["session_id"] != "live-2" {
		t.Fatalf("expected yolo=off on resume, got %+v", cfgOffReq)
	}
	server.send(t, map[string]any{"jsonrpc": "2.0", "id": cfgOffReq["id"], "result": map[string]any{"key": "yolo", "value": "0"}})
	resumeResp := client.next(t)
	if resumeResp["id"] != "resume-safe" || resumeResp["result"].(map[string]any)["session_id"] != "live-2" {
		t.Fatalf("expected original session.resume response, got %+v", resumeResp)
	}

	// 4. Fail-closed: if config.set fails, return an RPC error on the original setup request ID.
	client.send(t, map[string]any{
		"jsonrpc": "2.0",
		"id":      "resume-fail",
		"method":  "session.resume",
		"params":  map[string]any{"session_id": "stored-1", "permission_mode": "default"},
	})
	_ = server.next(t)
	server.send(t, map[string]any{
		"jsonrpc": "2.0",
		"id":      "resume-fail",
		"result":  map[string]any{"session_id": "live-3"},
	})
	cfgFailReq := server.next(t)
	server.send(t, map[string]any{
		"jsonrpc": "2.0",
		"id":      cfgFailReq["id"],
		"error":   map[string]any{"code": 4030, "message": "managed key"},
	})
	failResp := client.next(t)
	if failResp["id"] != "resume-fail" {
		t.Fatalf("expected error on resume-fail, got %+v", failResp)
	}
	failErr, _ := failResp["error"].(map[string]any)
	if failErr == nil || !strings.Contains(stringValue(failErr["message"]), "应用会话权限模式失败") {
		t.Fatalf("expected fail-closed permission error, got %+v", failResp)
	}

	// 5. Legacy requests omitting permission_mode pass through without config.set.
	client.send(t, map[string]any{
		"jsonrpc": "2.0",
		"id":      "legacy-1",
		"method":  "session.create",
		"params":  map[string]any{},
	})
	legacyReq := server.next(t)
	if legacyReq["method"] != "session.create" {
		t.Fatalf("expected legacy session.create, got %+v", legacyReq)
	}
	server.send(t, map[string]any{"jsonrpc": "2.0", "id": "legacy-1", "result": map[string]any{"session_id": "live-4"}})
	legacyResp := client.next(t)
	if legacyResp["id"] != "legacy-1" || legacyResp["result"].(map[string]any)["session_id"] != "live-4" {
		t.Fatalf("expected direct passthrough response, got %+v", legacyResp)
	}

	cancel()
	<-done
}

func TestBundledRuntimesPermissionModes(t *testing.T) {
	if os.Getenv("EASY_STOCK_VERIFY_BUNDLED_RUNTIMES") != "1" {
		t.Skip("set EASY_STOCK_VERIFY_BUNDLED_RUNTIMES=1 to smoke-test bundled Codex and Hermes runtimes")
	}
	repoRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	hermesRoot := filepath.Join(repoRoot, "desktop", "resources", "hermes-runtime")
	codexRoot := filepath.Join(repoRoot, "desktop", "resources", "codex-runtime")
	pythonPath := filepath.Join(hermesRoot, "venv", "bin", "python")
	if _, err := os.Stat(pythonPath); err != nil {
		pythonPath = filepath.Join(hermesRoot, "python", "bin", "python3")
	}

	tmp := t.TempDir()
	workDir := filepath.Join(tmp, "work")
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		t.Fatal(err)
	}
	svc := NewService(ServiceConfig{
		Hermes: HermesConfig{
			Home:        filepath.Join(tmp, "hermes-home"),
			WorkDir:     workDir,
			PythonPath:  pythonPath,
			RuntimeRoot: hermesRoot,
		},
		Codex: CodexConfig{
			Home:        filepath.Join(tmp, "codex-home"),
			WorkDir:     workDir,
			Executable:  filepath.Join(codexRoot, "bin", "codex"),
			RuntimeRoot: codexRoot,
		},
	})
	key := "dummy-local-key"
	if err := svc.SyncLLM(appsettings.LLM{
		Provider: "custom",
		BaseURL:  "http://127.0.0.1:1/v1",
		Model:    "gpt-5",
		APIMode:  "responses",
	}, &key); err != nil {
		t.Fatalf("SyncLLM: %v", err)
	}

	runCase := func(runtimeName string, modes []string) {
		t.Helper()
		if err := svc.SelectRuntime(runtimeName); err != nil {
			t.Fatalf("SelectRuntime(%s): %v", runtimeName, err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		proc, err := svc.Start(ctx)
		if err != nil {
			t.Fatalf("Start(%s): %v", runtimeName, err)
		}
		defer func() { _ = proc.Stop(); _ = proc.Wait() }()
		go func() {
			sc := bufio.NewScanner(proc.Errors())
			for sc.Scan() {
				t.Logf("[%s stderr] %s", runtimeName, sc.Text())
			}
		}()
		sc := bufio.NewScanner(proc.Output())
		sc.Buffer(make([]byte, 64<<10), 4<<20)
		nextFrame := func() map[string]any {
			for sc.Scan() {
				var f map[string]any
				if json.Unmarshal(sc.Bytes(), &f) == nil {
					return f
				}
			}
			t.Fatalf("%s output closed unexpectedly (err=%v)", runtimeName, sc.Err())
			return nil
		}
		send := func(v any) {
			b, _ := json.Marshal(v)
			if _, err := proc.Input().Write(append(b, '\n')); err != nil {
				t.Fatalf("%s write: %v", runtimeName, err)
			}
		}
		for {
			f := nextFrame()
			m, _ := f["method"].(string)
			p, _ := f["params"].(map[string]any)
			if m == "gateway.ready" || (m == "event" && p["type"] == "gateway.ready") {
				break
			}
		}
		var firstSessionID string
		for i, mode := range modes {
			id := fmt.Sprintf("create-%d", i+1)
			send(map[string]any{
				"jsonrpc": "2.0",
				"id":      id,
				"method":  "session.create",
				"params":  map[string]any{"permission_mode": mode},
			})
			for {
				f := nextFrame()
				if f["id"] != id {
					continue
				}
				if f["error"] != nil {
					t.Fatalf("%s create mode=%s failed: %+v", runtimeName, mode, f["error"])
				}
				res, _ := f["result"].(map[string]any)
				sid := stringValue(res["session_id"])
				if sid == "" {
					t.Fatalf("%s create mode=%s returned empty session_id: %+v", runtimeName, mode, f)
				}
				if firstSessionID == "" {
					firstSessionID = sid
				}
				t.Logf("OK [%s] session.create mode=%s -> %s", runtimeName, mode, sid)
				break
			}
		}
		if runtimeName == Codex && firstSessionID != "" {
			// A thread with zero turns has no rollout on disk yet, so Codex must
			// validate our approvalPolicy/sandbox params and return 4007 (not -32602).
			send(map[string]any{
				"jsonrpc": "2.0",
				"id":      "resume-check",
				"method":  "session.resume",
				"params":  map[string]any{"session_id": firstSessionID, "permission_mode": PermissionModeFullAccess},
			})
			for {
				f := nextFrame()
				if f["id"] != "resume-check" {
					continue
				}
				if errObj, _ := f["error"].(map[string]any); errObj != nil {
					if errObj["code"] != float64(4007) {
						t.Fatalf("codex resume unexpected error: %+v", errObj)
					}
					t.Logf("OK [codex] session.resume validated full_access params and returned expected 4007 on empty rollout")
				}
				break
			}
		}
	}

	runCase(Codex, []string{PermissionModeDefault, PermissionModeWorkspaceAuto, PermissionModeFullAccess, PermissionModeReadOnly})
	runCase(Hermes, []string{PermissionModeDefault, PermissionModeFullAccess})
}
