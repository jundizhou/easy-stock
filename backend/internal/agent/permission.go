package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

const (
	PermissionModeDefault       = "default"
	PermissionModeReadOnly      = "read_only"
	PermissionModeWorkspaceAuto = "workspace_auto"
	PermissionModeFullAccess    = "full_access"
)

// ValidateChatPermissionMode validates an interactive AI chat permission preset.
// Empty values normalize to PermissionModeDefault for backward compatibility.
func ValidateChatPermissionMode(raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	switch mode {
	case "", PermissionModeDefault:
		return PermissionModeDefault, nil
	case PermissionModeReadOnly, PermissionModeWorkspaceAuto, PermissionModeFullAccess:
		return mode, nil
	default:
		return "", fmt.Errorf("不支持的权限模式: %s", strings.TrimSpace(raw))
	}
}

func codexSessionPolicy(mode string) (approvalPolicy, sandbox string) {
	switch mode {
	case PermissionModeReadOnly:
		return "on-request", "read-only"
	case PermissionModeWorkspaceAuto:
		return "never", "workspace-write"
	case PermissionModeFullAccess:
		return "never", "danger-full-access"
	default:
		return "on-request", "workspace-write"
	}
}

type hermesChatProcess struct {
	raw      Process
	input    *io.PipeWriter
	output   *io.PipeReader
	cancel   context.CancelFunc
	done     chan struct{}
	waitErr  error
	stopOnce sync.Once
}

func (p *hermesChatProcess) Input() io.WriteCloser { return p.input }
func (p *hermesChatProcess) Output() io.ReadCloser { return p.output }
func (p *hermesChatProcess) Errors() io.ReadCloser { return p.raw.Errors() }
func (p *hermesChatProcess) Wait() error           { <-p.done; return p.waitErr }
func (p *hermesChatProcess) Stop() error {
	var err error
	p.stopOnce.Do(func() {
		p.cancel()
		_ = p.input.Close()
		_ = p.output.Close()
		err = p.raw.Stop()
	})
	return err
}

func wrapHermesChatProcess(parent context.Context, raw Process) Process {
	ctx, cancel := context.WithCancel(parent)
	inReader, inWriter := io.Pipe()
	outReader, outWriter := io.Pipe()
	p := &hermesChatProcess{
		raw:    raw,
		input:  inWriter,
		output: outReader,
		cancel: cancel,
		done:   make(chan struct{}),
	}
	go func() {
		defer close(p.done)
		defer cancel()
		defer inReader.Close()
		defer outWriter.Close()
		_ = runHermesChatProtocol(ctx, inReader, outWriter, raw.Input(), raw.Output())
		_ = raw.Input().Close()
		p.waitErr = raw.Wait()
	}()
	return p
}

func scanRawLines(ctx context.Context, reader io.Reader) <-chan []byte {
	ch := make(chan []byte, 8)
	go func() {
		defer close(ch)
		scanner := bufio.NewScanner(reader)
		scanner.Buffer(make([]byte, 64<<10), 4<<20)
		for scanner.Scan() {
			line := append([]byte(nil), scanner.Bytes()...)
			select {
			case ch <- line:
			case <-ctx.Done():
				return
			}
		}
	}()
	return ch
}

type hermesSetupIntent struct {
	mode string
}

type hermesPendingConfigSet struct {
	originalResponse []byte
	originalID       json.RawMessage
}

type rawRPCEnvelope struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Result map[string]any  `json:"result,omitempty"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func canonicalRPCID(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return ""
	}
	var compact bytes.Buffer
	if json.Compact(&compact, trimmed) == nil {
		return compact.String()
	}
	return string(trimmed)
}

func writeLine(w io.Writer, line []byte) error {
	buf := make([]byte, len(line)+1)
	copy(buf, line)
	buf[len(line)] = '\n'
	_, err := w.Write(buf)
	return err
}

func writeJSONRPCError(w io.Writer, id any, code int, message string) error {
	payload, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	})
	if err != nil {
		return err
	}
	return writeLine(w, payload)
}

// runHermesChatProtocol adapts interactive chat permission_mode on session.create
// and session.resume to Hermes' session-scoped yolo toggle without leaking the
// easy-stock extension field to Hermes or altering background sandbox runs.
func runHermesChatProtocol(ctx context.Context, clientIn io.Reader, clientOut io.Writer, serverIn io.Writer, serverOut io.Reader) error {
	clientLines := scanRawLines(ctx, clientIn)
	upstreamLines := scanRawLines(ctx, serverOut)
	pendingSetup := map[string]hermesSetupIntent{}
	pendingConfigSet := map[string]hermesPendingConfigSet{}
	configSeq := 0

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case line, ok := <-clientLines:
			if !ok {
				return nil
			}
			forwarded, err := handleHermesClientLine(line, clientOut, pendingSetup)
			if err != nil {
				return err
			}
			if forwarded == nil {
				continue
			}
			if err := writeLine(serverIn, forwarded); err != nil {
				return err
			}
		case line, ok := <-upstreamLines:
			if !ok {
				return nil
			}
			if len(pendingSetup) == 0 && len(pendingConfigSet) == 0 {
				if err := writeLine(clientOut, line); err != nil {
					return err
				}
				continue
			}
			var env rawRPCEnvelope
			if json.Unmarshal(line, &env) != nil || env.Method != "" || len(bytes.TrimSpace(env.ID)) == 0 {
				if err := writeLine(clientOut, line); err != nil {
					return err
				}
				continue
			}
			idKey := canonicalRPCID(env.ID)
			if pending, ok := pendingConfigSet[idKey]; ok {
				delete(pendingConfigSet, idKey)
				if env.Error != nil {
					code := env.Error.Code
					if code == 0 {
						code = -32000
					}
					if err := writeJSONRPCError(clientOut, pending.originalID, code, "应用会话权限模式失败: "+env.Error.Message); err != nil {
						return err
					}
					continue
				}
				if err := writeLine(clientOut, pending.originalResponse); err != nil {
					return err
				}
				continue
			}
			if intent, ok := pendingSetup[idKey]; ok {
				delete(pendingSetup, idKey)
				if env.Error != nil {
					if err := writeLine(clientOut, line); err != nil {
						return err
					}
					continue
				}
				sessionID := stringValue(env.Result["session_id"])
				if sessionID == "" {
					if err := writeLine(clientOut, line); err != nil {
						return err
					}
					continue
				}
				// Hermes has no OS-level directory sandbox; only explicit full_access
				// enables session-scoped yolo, while all other modes enforce manual
				// approval and clear any previously persisted yolo flag on resume.
				yoloValue := "off"
				if intent.mode == PermissionModeFullAccess {
					yoloValue = "on"
				}
				configSeq++
				internalID := fmt.Sprintf("__easy_stock_perm_%d", configSeq)
				pendingConfigSet[strconv.Quote(internalID)] = hermesPendingConfigSet{
					originalResponse: line,
					originalID:       append(json.RawMessage(nil), bytes.TrimSpace(env.ID)...),
				}
				req, err := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"id":      internalID,
					"method":  "config.set",
					"params": map[string]any{
						"key":        "yolo",
						"value":      yoloValue,
						"scope":      "session",
						"session_id": sessionID,
					},
				})
				if err != nil {
					return err
				}
				if err := writeLine(serverIn, req); err != nil {
					return err
				}
				continue
			}
			if err := writeLine(clientOut, line); err != nil {
				return err
			}
		}
	}
}

func handleHermesClientLine(line []byte, clientOut io.Writer, pendingSetup map[string]hermesSetupIntent) ([]byte, error) {
	if !bytes.Contains(line, []byte("permission_mode")) {
		return line, nil
	}
	var frame map[string]any
	if json.Unmarshal(line, &frame) != nil {
		return line, nil
	}
	method := stringValue(frame["method"])
	if method != "session.create" && method != "session.resume" {
		return line, nil
	}
	params, ok := frame["params"].(map[string]any)
	if !ok {
		return line, nil
	}
	rawVal, hasPerm := params["permission_mode"]
	if !hasPerm {
		return line, nil
	}
	rawStr := ""
	if rawVal != nil {
		text, isString := rawVal.(string)
		if !isString {
			return nil, writeJSONRPCError(clientOut, frame["id"], -32602, "不支持的权限模式")
		}
		rawStr = strings.TrimSpace(text)
	}
	mode, err := ValidateChatPermissionMode(rawStr)
	if err != nil {
		return nil, writeJSONRPCError(clientOut, frame["id"], -32602, err.Error())
	}
	delete(params, "permission_mode")
	if rawStr != "" {
		if idBytes, marshalErr := json.Marshal(frame["id"]); marshalErr == nil && len(bytes.TrimSpace(idBytes)) > 0 && string(bytes.TrimSpace(idBytes)) != "null" {
			pendingSetup[canonicalRPCID(idBytes)] = hermesSetupIntent{mode: mode}
		}
	}
	updated, err := json.Marshal(frame)
	if err != nil {
		return line, nil
	}
	return updated, nil
}
