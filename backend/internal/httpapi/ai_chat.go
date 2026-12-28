package httpapi

import (
	"bufio"
	"context"
	"easy-stock/backend/internal/agent"
	"easy-stock/backend/internal/runtimelog"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	maxAgentGatewayFrameBytes = 4 << 20
	aiChatPingInterval        = 25 * time.Second
)

func (s *Server) newHermesWebSocketUpgrader() websocket.Upgrader {
	return websocket.Upgrader{
		ReadBufferSize:  64 << 10,
		WriteBufferSize: 64 << 10,
		CheckOrigin:     s.checkWebSocketOrigin,
	}
}

func (s *Server) aiChatWebSocket(w http.ResponseWriter, r *http.Request) {
	if s.agentGateway == nil {
		writeError(w, http.StatusServiceUnavailable, "Agent 对话底座不可用")
		return
	}
	status := s.agentGateway.Status()
	if !status.Available {
		writeError(w, http.StatusServiceUnavailable, firstNonEmpty(status.Message, "Agent 运行时不可用"))
		return
	}
	if !status.Configured {
		writeError(w, http.StatusPreconditionFailed, firstNonEmpty(status.Message, "请先配置 Agent 模型"))
		return
	}

	upgrader := s.newHermesWebSocketUpgrader()
	connection, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer connection.Close()
	connection.SetReadLimit(maxAgentGatewayFrameBytes)

	var process agent.Process
	if service, ok := s.agentGateway.(*agent.Service); ok {
		process, err = service.StartWithRevision(r.Context(), r.URL.Query().Get("configuration_id"))
	} else {
		process, err = s.agentGateway.Start(r.Context())
	}
	if err != nil {
		_ = writeAgentGatewayError(connection, err.Error())
		return
	}
	waited := false
	defer func() {
		_ = process.Stop()
		if !waited {
			_ = process.Wait()
		}
	}()

	var wsWriteMu sync.Mutex
	writeText := func(data []byte) error {
		wsWriteMu.Lock()
		defer wsWriteMu.Unlock()
		return connection.WriteMessage(websocket.TextMessage, data)
	}
	emitStatus := func(text string) {
		if strings.TrimSpace(text) == "" {
			return
		}
		frame, marshalErr := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"method":  "event",
			"params": map[string]any{
				"type":    "status.update",
				"payload": map[string]string{"kind": "process", "text": strings.TrimSpace(text)},
			},
		})
		if marshalErr == nil {
			_ = writeText(frame)
		}
	}

	pingStop := make(chan struct{})
	defer close(pingStop)
	go func() {
		ticker := time.NewTicker(aiChatPingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-pingStop:
				return
			case <-r.Context().Done():
				return
			case <-ticker.C:
				wsWriteMu.Lock()
				err := connection.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second))
				wsWriteMu.Unlock()
				if err != nil {
					return
				}
			}
		}
	}()

	var stderrMu sync.Mutex
	stderrTail := ""
	go func() {
		scanner := bufio.NewScanner(process.Errors())
		scanner.Buffer(make([]byte, 16<<10), 256<<10)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			stderrMu.Lock()
			stderrTail = truncateTail(stderrTail+"\n"+line, 8<<10)
			stderrMu.Unlock()
		}
	}()

	clientDone := make(chan error, 1)
	go func() {
		for {
			messageType, payload, readErr := connection.ReadMessage()
			if readErr != nil {
				clientDone <- readErr
				_ = process.Stop()
				return
			}
			if messageType != websocket.TextMessage {
				continue
			}
			if len(payload) > maxAgentGatewayFrameBytes {
				clientDone <- errors.New("Agent 请求帧过大")
				_ = process.Stop()
				return
			}
			if errFrame := validateChatSessionPermissionFrame(payload); errFrame != nil {
				if writeErr := writeText(errFrame); writeErr != nil {
					clientDone <- writeErr
					_ = process.Stop()
					return
				}
				continue
			}
			payload = s.enrichHermesPromptWithStatus(r.Context(), payload, emitStatus)
			payload = append(payload, '\n')
			if _, writeErr := process.Input().Write(payload); writeErr != nil {
				clientDone <- writeErr
				_ = process.Stop()
				return
			}
		}
	}()

	scanner := bufio.NewScanner(process.Output())
	scanner.Buffer(make([]byte, 64<<10), maxAgentGatewayFrameBytes)
	for scanner.Scan() {
		payload := append([]byte(nil), scanner.Bytes()...)
		if len(strings.TrimSpace(string(payload))) == 0 {
			continue
		}
		if err := writeText(payload); err != nil {
			return
		}
	}

	select {
	case <-clientDone:
		return
	default:
	}
	waitErr := process.Wait()
	waited = true
	if scanErr := scanner.Err(); scanErr != nil {
		waitErr = scanErr
	}
	if waitErr != nil && !errors.Is(waitErr, io.EOF) {
		stderrMu.Lock()
		detail := strings.TrimSpace(stderrTail)
		stderrMu.Unlock()
		message := "Agent 会话意外结束"
		if detail != "" {
			message += ": " + runtimelog.Redact(detail)
		}
		wsWriteMu.Lock()
		_ = writeAgentGatewayError(connection, message)
		wsWriteMu.Unlock()
	}
}

func validateChatSessionPermissionFrame(payload []byte) []byte {
	var frame map[string]any
	if err := json.Unmarshal(payload, &frame); err != nil {
		return nil
	}
	method := rpcString(frame["method"])
	if method != "session.create" && method != "session.resume" {
		return nil
	}
	params, ok := frame["params"].(map[string]any)
	if !ok {
		return nil
	}
	rawVal, hasPerm := params["permission_mode"]
	if !hasPerm || rawVal == nil {
		return nil
	}
	rawMode, isString := rawVal.(string)
	if !isString {
		data, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      frame["id"],
			"error": map[string]any{
				"code":    -32602,
				"message": "不支持的权限模式",
			},
		})
		return data
	}
	if _, err := agent.ValidateChatPermissionMode(rawMode); err != nil {
		data, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      frame["id"],
			"error": map[string]any{
				"code":    -32602,
				"message": err.Error(),
			},
		})
		return data
	}
	return nil
}

func (s *Server) enrichHermesPrompt(parent context.Context, payload []byte) []byte {
	return s.enrichHermesPromptWithStatus(parent, payload, nil)
}

func (s *Server) enrichHermesPromptWithStatus(parent context.Context, payload []byte, emitStatus func(string)) []byte {
	var frame map[string]any
	if err := json.Unmarshal(payload, &frame); err != nil || rpcString(frame["method"]) != "prompt.submit" {
		return payload
	}
	params, ok := frame["params"].(map[string]any)
	if !ok {
		return payload
	}
	prompt := strings.TrimSpace(rpcString(params["text"]))
	_, hasAnalysisID := params["analysis_id"]
	id := strings.TrimSpace(rpcString(params["analysis_id"]))
	if hasAnalysisID {
		delete(params, "analysis_id")
	}
	if prompt == "" {
		if !hasAnalysisID {
			return payload
		}
		updated, err := json.Marshal(frame)
		if err != nil || len(updated) > maxAgentGatewayFrameBytes {
			return payload
		}
		return updated
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	contexts := []string{}
	bound := false
	if id != "" {
		bound = true
		if s.stockResearchStore != nil {
			if report, err := s.stockResearchChatContext(ctx, id); err == nil {
				contexts = append(contexts, report)
			} else {
				contexts = append(contexts, "[绑定的研究报告未找到，不得按模型记忆补齐原报告或假装已经读取证据。]")
			}
		} else {
			contexts = append(contexts, "[研究报告服务不可用，尚未读取绑定报告。不得凭记忆补齐。]")
		}
	}
	if !bound {
		var (
			stockContext   string
			masteryContext string
			wg             sync.WaitGroup
		)
		if targets := s.extractChatStockTargets(ctx, prompt); len(targets) > 0 {
			if emitStatus != nil {
				emitStatus("正在采集本机行情、估值与分部财报快照：" + fmtStockTargetNames(targets) + "…")
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				stockContext = s.chatStockFactsContext(ctx, targets, prompt)
			}()
		}
		if s.masteryLibrary != nil {
			wg.Add(1)
			go func() {
				defer wg.Done()
				masteryCtx, stopMastery := context.WithTimeout(ctx, 3*time.Second)
				defer stopMastery()
				if knowledge, err := s.masteryLibrary.ContextForPrompt(masteryCtx, prompt, 12_000); err == nil && strings.TrimSpace(knowledge) != "" {
					masteryContext = "[本地游资心法知识库]\n" + knowledge
				}
			}()
		}
		wg.Wait()
		if stockContext != "" {
			contexts = append(contexts, stockContext)
		}
		if masteryContext != "" {
			contexts = append(contexts, masteryContext)
		}
	}
	if len(contexts) > 0 {
		params["text"] = strings.Join(contexts, "\n\n") + "\n\n[用户当前问题]\n" + prompt
	}
	if !hasAnalysisID && len(contexts) == 0 {
		return payload
	}
	updated, err := json.Marshal(frame)
	if err != nil || len(updated) > maxAgentGatewayFrameBytes {
		return payload
	}
	return updated
}

func rpcString(value any) string {
	text, _ := value.(string)
	return text
}

func writeAgentGatewayError(connection *websocket.Conn, message string) error {
	payload, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"method":  "event",
		"params": map[string]any{
			"type": "gateway.error",
			"payload": map[string]string{
				"message": strings.TrimSpace(message),
			},
		},
	})
	if err != nil {
		return err
	}
	return connection.WriteMessage(websocket.TextMessage, payload)
}

func truncateTail(value string, maxBytes int) string {
	if len(value) <= maxBytes {
		return value
	}
	return fmt.Sprintf("…%s", value[len(value)-maxBytes:])
}
