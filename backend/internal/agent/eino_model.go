package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"easy-stock/backend/internal/appsettings"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

const (
	einoAnthropicVersion  = "2023-06-01"
	einoMaxErrorBodyBytes = 64 << 10
	einoMaxSSELineBytes   = 4 << 20
)

type einoModelConfig struct {
	LLM        appsettings.LLM
	APIKey     string
	Reasoning  ReasoningCapability
	Effort     string
	HTTPClient *http.Client
	Tools      []*schema.ToolInfo
}

// einoNativeChatModel implements Eino's ToolCallingChatModel directly against
// the provider's native protocol (Responses API, Chat Completions, or Anthropic
// Messages) without a protocol translation proxy, preserving easy-stock's exact
// reasoning wire semantics across all supported providers.
type einoNativeChatModel struct {
	cfg einoModelConfig
}

func newEinoNativeChatModel(cfg einoModelConfig) *einoNativeChatModel {
	if cfg.HTTPClient == nil {
		timeout := time.Duration(appsettings.NormalizeLLMResponseTimeoutSeconds(cfg.LLM.ResponseTimeoutSeconds)) * time.Second
		if timeout <= 0 {
			timeout = 180 * time.Second
		}
		cfg.HTTPClient = &http.Client{Timeout: timeout + 30*time.Second}
	}
	return &einoNativeChatModel{cfg: cfg}
}

func (m *einoNativeChatModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	clone := m.cfg
	clone.Tools = append([]*schema.ToolInfo(nil), tools...)
	return &einoNativeChatModel{cfg: clone}, nil
}

func (m *einoNativeChatModel) effectiveTools(opts ...model.Option) []*schema.ToolInfo {
	common := model.GetCommonOptions(nil, opts...)
	if len(common.Tools) > 0 {
		return common.Tools
	}
	return m.cfg.Tools
}

func (m *einoNativeChatModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	sr, err := m.Stream(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	defer sr.Close()

	var chunks []*schema.Message
	for {
		chunk, recvErr := sr.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}
		if recvErr != nil {
			return nil, recvErr
		}
		if chunk != nil {
			chunks = append(chunks, chunk)
		}
	}
	if len(chunks) == 0 {
		return &schema.Message{Role: schema.Assistant}, nil
	}
	return concatEinoStreamChunks(chunks), nil
}

func (m *einoNativeChatModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	tools := m.effectiveTools(opts...)
	mode := m.resolvedAPIMode()

	sr, sw := schema.Pipe[*schema.Message](64)
	go func() {
		defer sw.Close()
		var err error
		switch mode {
		case "anthropic_messages":
			err = m.streamAnthropicMessages(ctx, input, tools, sw)
		case "responses", "codex_responses":
			err = m.streamOpenAIResponses(ctx, input, tools, sw)
		default:
			err = m.streamOpenAIChat(ctx, input, tools, sw)
		}
		if err != nil {
			sw.Send(nil, err)
		}
	}()
	return sr, nil
}

func (m *einoNativeChatModel) resolvedAPIMode() string {
	mode := strings.ToLower(strings.TrimSpace(m.cfg.LLM.APIMode))
	if mode == "" || mode == "auto" {
		if strings.EqualFold(strings.TrimSpace(m.cfg.LLM.Provider), "anthropic") {
			return "anthropic_messages"
		}
		return "chat_completions"
	}
	return mode
}

func (m *einoNativeChatModel) effectiveReasoningEffort() string {
	if len(m.cfg.Reasoning.Options) == 0 {
		return ""
	}
	if len(m.cfg.Reasoning.Options) == 1 && m.cfg.Reasoning.Options[0].Value == "default" {
		return ""
	}
	selected := m.cfg.Reasoning.Normalize(m.cfg.Effort)
	if selected == "" || selected == "default" {
		return ""
	}
	return selected
}

func (m *einoNativeChatModel) applyChatReasoningParams(body map[string]any) {
	selected := m.effectiveReasoningEffort()
	if selected == "" {
		return
	}
	switch m.cfg.Reasoning.Wire {
	case "qwen_toggle":
		body["enable_thinking"] = selected != "none"
	case "siliconflow_budget", "qwen_budget":
		if selected == "none" {
			body["enable_thinking"] = false
		} else {
			body["enable_thinking"] = true
			budgets := map[string]int{"low": 1024, "medium": 4096, "high": 8192}
			if b, ok := budgets[selected]; ok {
				body["thinking_budget"] = b
			}
		}
	case "thinking_toggle":
		if selected == "none" {
			body["thinking"] = map[string]any{"type": "disabled"}
		} else {
			body["thinking"] = map[string]any{"type": "enabled"}
		}
	case "glm":
		if selected == "none" {
			body["thinking"] = map[string]any{"type": "disabled"}
		} else {
			body["thinking"] = map[string]any{"type": "enabled"}
			if selected != "enabled" {
				body["reasoning_effort"] = selected
			}
		}
	case "minimax":
		body["reasoning_split"] = true
		if selected == "none" {
			body["thinking"] = map[string]any{"type": "disabled"}
		} else {
			body["thinking"] = map[string]any{"type": "adaptive"}
			if selected != "enabled" {
				body["reasoning_effort"] = selected
			}
		}
	case "deepseek":
		if selected == "none" {
			body["thinking"] = map[string]any{"type": "disabled"}
		} else {
			body["thinking"] = map[string]any{"type": "enabled"}
			if selected != "enabled" {
				body["reasoning_effort"] = selected
			}
		}
	default:
		if selected == "enabled" {
			body["reasoning_effort"] = "medium"
		} else {
			body["reasoning_effort"] = selected
		}
	}
}

func (m *einoNativeChatModel) applyResponsesReasoningParams(body map[string]any) {
	selected := m.effectiveReasoningEffort()
	if selected == "" {
		return
	}
	if selected == "enabled" {
		selected = "medium"
	}
	body["reasoning"] = map[string]any{"effort": selected}
}

func (m *einoNativeChatModel) applyAnthropicReasoningParams(body map[string]any) int {
	maxTokens := 8192
	selected := m.effectiveReasoningEffort()
	if selected == "" {
		return maxTokens
	}
	switch m.cfg.Reasoning.Wire {
	case "anthropic_budget":
		if selected == "none" {
			body["thinking"] = map[string]any{"type": "disabled"}
		} else {
			budgets := map[string]int{"low": 4000, "medium": 8000, "high": 16000}
			budget := budgets[selected]
			if budget <= 0 {
				budget = 8000
			}
			body["thinking"] = map[string]any{"type": "enabled", "budget_tokens": budget}
			maxTokens = budget + 8192
		}
	default:
		if selected == "none" {
			body["thinking"] = map[string]any{"type": "disabled"}
		} else {
			effort := selected
			if effort == "enabled" {
				effort = "high"
			}
			body["thinking"] = map[string]any{"type": "adaptive"}
			body["output_config"] = map[string]any{"effort": effort}
			maxTokens = 16384
		}
	}
	return maxTokens
}

func (m *einoNativeChatModel) doJSONPost(ctx context.Context, endpoint string, body map[string]any, headers map[string]string) (*http.Response, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("编码模型请求失败: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("构造模型请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream, application/json")
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := m.cfg.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("连接模型服务失败: %w", err)
	}
	return resp, nil
}

func sanitizeAgentDiagnostic(value string) string {
	return sanitizeHermesDiagnostic(value, "")
}

func readProviderError(resp *http.Response) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, einoMaxErrorBodyBytes))
	text := strings.TrimSpace(string(raw))
	var envelope struct {
		Error struct {
			Message string `json:"message"`
			Type    string `json:"type"`
			Code    any    `json:"code"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &envelope) == nil {
		if msg := strings.TrimSpace(envelope.Error.Message); msg != "" {
			return fmt.Errorf("模型服务返回 HTTP %d: %s", resp.StatusCode, sanitizeAgentDiagnostic(msg))
		}
		if msg := strings.TrimSpace(envelope.Message); msg != "" {
			return fmt.Errorf("模型服务返回 HTTP %d: %s", resp.StatusCode, sanitizeAgentDiagnostic(msg))
		}
	}
	if text == "" {
		return fmt.Errorf("模型服务返回 HTTP %d", resp.StatusCode)
	}
	if len(text) > 512 {
		text = text[:512] + "…"
	}
	return fmt.Errorf("模型服务返回 HTTP %d: %s", resp.StatusCode, sanitizeAgentDiagnostic(text))
}

func toolSchemaObject(t *schema.ToolInfo) map[string]any {
	if t == nil || t.ParamsOneOf == nil {
		return map[string]any{"type": "object", "properties": map[string]any{}}
	}
	js, err := t.ParamsOneOf.ToJSONSchema()
	if err != nil || js == nil {
		return map[string]any{"type": "object", "properties": map[string]any{}}
	}
	raw, err := json.Marshal(js)
	if err != nil {
		return map[string]any{"type": "object", "properties": map[string]any{}}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return map[string]any{"type": "object", "properties": map[string]any{}}
	}
	if _, ok := out["type"]; !ok {
		out["type"] = "object"
	}
	if out["type"] == "object" {
		if _, ok := out["properties"]; !ok {
			out["properties"] = map[string]any{}
		}
	}
	delete(out, "$schema")
	return out
}

// --- OpenAI Chat Completions ---

func (m *einoNativeChatModel) streamOpenAIChat(ctx context.Context, input []*schema.Message, tools []*schema.ToolInfo, sw *schema.StreamWriter[*schema.Message]) error {
	endpoint := strings.TrimRight(m.cfg.LLM.BaseURL, "/") + "/chat/completions"
	buildBody := func(includeStreamOptions bool) map[string]any {
		msgs := make([]map[string]any, 0, len(input))
		for _, msg := range input {
			if msg == nil {
				continue
			}
			item := map[string]any{"role": string(msg.Role)}
			switch msg.Role {
			case schema.Tool:
				item["tool_call_id"] = msg.ToolCallID
				item["content"] = msg.Content
			case schema.Assistant:
				if msg.Content != "" || len(msg.ToolCalls) == 0 {
					item["content"] = msg.Content
				}
				if len(msg.ToolCalls) > 0 {
					calls := make([]map[string]any, 0, len(msg.ToolCalls))
					for _, tc := range msg.ToolCalls {
						calls = append(calls, map[string]any{
							"id":   tc.ID,
							"type": "function",
							"function": map[string]any{
								"name":      tc.Function.Name,
								"arguments": tc.Function.Arguments,
							},
						})
					}
					item["tool_calls"] = calls
				}
			default:
				item["content"] = msg.Content
			}
			msgs = append(msgs, item)
		}
		body := map[string]any{
			"model":    m.cfg.LLM.Model,
			"messages": msgs,
			"stream":   true,
		}
		if includeStreamOptions {
			body["stream_options"] = map[string]any{"include_usage": true}
		}
		if len(tools) > 0 {
			encodedTools := make([]map[string]any, 0, len(tools))
			for _, t := range tools {
				encodedTools = append(encodedTools, map[string]any{
					"type": "function",
					"function": map[string]any{
						"name":        t.Name,
						"description": t.Desc,
						"parameters":  toolSchemaObject(t),
					},
				})
			}
			body["tools"] = encodedTools
		}
		m.applyChatReasoningParams(body)
		return body
	}

	headers := map[string]string{}
	if m.cfg.APIKey != "" {
		headers["Authorization"] = "Bearer " + m.cfg.APIKey
	}
	resp, err := m.doJSONPost(ctx, endpoint, buildBody(true), headers)
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusBadRequest {
		firstErr := readProviderError(resp)
		resp.Body.Close()
		if strings.Contains(strings.ToLower(firstErr.Error()), "stream_options") {
			resp, err = m.doJSONPost(ctx, endpoint, buildBody(false), headers)
			if err != nil {
				return err
			}
		} else {
			return firstErr
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return readProviderError(resp)
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if !strings.Contains(contentType, "text/event-stream") {
		return parseOpenAIChatJSON(resp.Body, sw)
	}

	return readSSE(resp.Body, func(_ string, data []byte) (bool, error) {
		if string(data) == "[DONE]" {
			return true, nil
		}
		var chunk struct {
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
			Choices []struct {
				Delta struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
					Reasoning        string `json:"reasoning"`
					ToolCalls        []struct {
						Index    *int   `json:"index"`
						ID       string `json:"id"`
						Type     string `json:"type"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
				TotalTokens      int `json:"total_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal(data, &chunk); err != nil {
			return false, nil
		}
		if chunk.Error != nil && strings.TrimSpace(chunk.Error.Message) != "" {
			return true, errors.New(sanitizeAgentDiagnostic(chunk.Error.Message))
		}
		msg := &schema.Message{Role: schema.Assistant}
		hasPayload := false
		if len(chunk.Choices) > 0 {
			c := chunk.Choices[0]
			if c.Delta.Content != "" {
				msg.Content = c.Delta.Content
				hasPayload = true
			}
			reasoning := c.Delta.ReasoningContent
			if reasoning == "" {
				reasoning = c.Delta.Reasoning
			}
			if reasoning != "" {
				msg.ReasoningContent = reasoning
				hasPayload = true
			}
			if len(c.Delta.ToolCalls) > 0 {
				hasPayload = true
				for i, tc := range c.Delta.ToolCalls {
					idx := i
					if tc.Index != nil {
						idx = *tc.Index
					}
					idxCopy := idx
					typ := tc.Type
					if typ == "" {
						typ = "function"
					}
					msg.ToolCalls = append(msg.ToolCalls, schema.ToolCall{
						Index: &idxCopy,
						ID:    tc.ID,
						Type:  typ,
						Function: schema.FunctionCall{
							Name:      tc.Function.Name,
							Arguments: tc.Function.Arguments,
						},
					})
				}
			}
			if c.FinishReason != "" {
				msg.ResponseMeta = &schema.ResponseMeta{FinishReason: c.FinishReason}
				hasPayload = true
			}
		}
		if chunk.Usage != nil && (chunk.Usage.PromptTokens > 0 || chunk.Usage.CompletionTokens > 0 || chunk.Usage.TotalTokens > 0) {
			if msg.ResponseMeta == nil {
				msg.ResponseMeta = &schema.ResponseMeta{}
			}
			total := chunk.Usage.TotalTokens
			if total == 0 {
				total = chunk.Usage.PromptTokens + chunk.Usage.CompletionTokens
			}
			msg.ResponseMeta.Usage = &schema.TokenUsage{
				PromptTokens:     chunk.Usage.PromptTokens,
				CompletionTokens: chunk.Usage.CompletionTokens,
				TotalTokens:      total,
			}
			hasPayload = true
		}
		if hasPayload {
			sw.Send(msg, nil)
		}
		return false, nil
	})
}

func parseOpenAIChatJSON(r io.Reader, sw *schema.StreamWriter[*schema.Message]) error {
	raw, err := io.ReadAll(io.LimitReader(r, 8<<20))
	if err != nil {
		return err
	}
	var payload struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		Choices []struct {
			Message struct {
				Content          string `json:"content"`
				ReasoningContent string `json:"reasoning_content"`
				Reasoning        string `json:"reasoning"`
				ToolCalls        []struct {
					ID       string `json:"id"`
					Type     string `json:"type"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage *struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return fmt.Errorf("解析模型响应失败: %w", err)
	}
	if payload.Error != nil && strings.TrimSpace(payload.Error.Message) != "" {
		return errors.New(sanitizeAgentDiagnostic(payload.Error.Message))
	}
	msg := &schema.Message{Role: schema.Assistant}
	if len(payload.Choices) > 0 {
		c := payload.Choices[0]
		msg.Content = c.Message.Content
		msg.ReasoningContent = c.Message.ReasoningContent
		if msg.ReasoningContent == "" {
			msg.ReasoningContent = c.Message.Reasoning
		}
		for i, tc := range c.Message.ToolCalls {
			idx := i
			msg.ToolCalls = append(msg.ToolCalls, schema.ToolCall{
				Index: &idx,
				ID:    tc.ID,
				Type:  "function",
				Function: schema.FunctionCall{
					Name:      tc.Function.Name,
					Arguments: tc.Function.Arguments,
				},
			})
		}
		msg.ResponseMeta = &schema.ResponseMeta{FinishReason: c.FinishReason}
	}
	if payload.Usage != nil {
		if msg.ResponseMeta == nil {
			msg.ResponseMeta = &schema.ResponseMeta{}
		}
		total := payload.Usage.TotalTokens
		if total == 0 {
			total = payload.Usage.PromptTokens + payload.Usage.CompletionTokens
		}
		msg.ResponseMeta.Usage = &schema.TokenUsage{
			PromptTokens:     payload.Usage.PromptTokens,
			CompletionTokens: payload.Usage.CompletionTokens,
			TotalTokens:      total,
		}
	}
	sw.Send(msg, nil)
	return nil
}

// --- OpenAI Responses API ---

func (m *einoNativeChatModel) streamOpenAIResponses(ctx context.Context, input []*schema.Message, tools []*schema.ToolInfo, sw *schema.StreamWriter[*schema.Message]) error {
	endpoint := strings.TrimRight(m.cfg.LLM.BaseURL, "/") + "/responses"
	var instructions []string
	items := make([]any, 0, len(input))
	for _, msg := range input {
		if msg == nil {
			continue
		}
		switch msg.Role {
		case schema.System:
			if text := strings.TrimSpace(msg.Content); text != "" {
				instructions = append(instructions, text)
			}
		case schema.User:
			items = append(items, map[string]any{
				"role": "user",
				"content": []any{
					map[string]any{"type": "input_text", "text": msg.Content},
				},
			})
		case schema.Assistant:
			if msg.Content != "" {
				items = append(items, map[string]any{
					"role": "assistant",
					"content": []any{
						map[string]any{"type": "output_text", "text": msg.Content},
					},
				})
			}
			for _, tc := range msg.ToolCalls {
				items = append(items, map[string]any{
					"type":      "function_call",
					"call_id":   tc.ID,
					"name":      tc.Function.Name,
					"arguments": tc.Function.Arguments,
				})
			}
		case schema.Tool:
			items = append(items, map[string]any{
				"type":    "function_call_output",
				"call_id": msg.ToolCallID,
				"output":  msg.Content,
			})
		}
	}

	body := map[string]any{
		"model":  m.cfg.LLM.Model,
		"input":  items,
		"store":  false,
		"stream": true,
	}
	if len(instructions) > 0 {
		body["instructions"] = strings.Join(instructions, "\n\n")
	}
	if len(tools) > 0 {
		encodedTools := make([]map[string]any, 0, len(tools))
		for _, t := range tools {
			encodedTools = append(encodedTools, map[string]any{
				"type":        "function",
				"name":        t.Name,
				"description": t.Desc,
				"parameters":  toolSchemaObject(t),
			})
		}
		body["tools"] = encodedTools
	}
	m.applyResponsesReasoningParams(body)

	headers := map[string]string{}
	if m.cfg.APIKey != "" {
		headers["Authorization"] = "Bearer " + m.cfg.APIKey
	}
	resp, err := m.doJSONPost(ctx, endpoint, body, headers)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return readProviderError(resp)
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if !strings.Contains(contentType, "text/event-stream") {
		return parseOpenAIResponsesJSON(resp.Body, sw)
	}

	// Track active function_call indices mapped from output_index -> compact tool index.
	toolIndexByOutput := map[int]int{}
	nextToolIdx := 0
	emittedText := false
	emittedTools := false

	return readSSE(resp.Body, func(_ string, data []byte) (bool, error) {
		if string(data) == "[DONE]" {
			return true, nil
		}
		var evt struct {
			Type        string `json:"type"`
			Delta       string `json:"delta"`
			OutputIndex int    `json:"output_index"`
			CallID      string `json:"call_id"`
			Name        string `json:"name"`
			Item        *struct {
				Type      string `json:"type"`
				ID        string `json:"id"`
				CallID    string `json:"call_id"`
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
			} `json:"item"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
			Response *struct {
				Status string `json:"status"`
				Error  *struct {
					Message string `json:"message"`
				} `json:"error"`
				Output []struct {
					Type      string `json:"type"`
					CallID    string `json:"call_id"`
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
					Content   []struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"content"`
				} `json:"output"`
				Usage *struct {
					InputTokens  int `json:"input_tokens"`
					OutputTokens int `json:"output_tokens"`
					TotalTokens  int `json:"total_tokens"`
				} `json:"usage"`
			} `json:"response"`
		}
		if err := json.Unmarshal(data, &evt); err != nil {
			return false, nil
		}
		switch evt.Type {
		case "error", "response.failed":
			if evt.Error != nil && evt.Error.Message != "" {
				return true, errors.New(sanitizeAgentDiagnostic(evt.Error.Message))
			}
			if evt.Response != nil && evt.Response.Error != nil && evt.Response.Error.Message != "" {
				return true, errors.New(sanitizeAgentDiagnostic(evt.Response.Error.Message))
			}
			return true, errors.New("Responses API 返回错误")
		case "response.output_text.delta":
			if evt.Delta != "" {
				emittedText = true
				sw.Send(&schema.Message{Role: schema.Assistant, Content: evt.Delta}, nil)
			}
		case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
			if evt.Delta != "" {
				sw.Send(&schema.Message{Role: schema.Assistant, ReasoningContent: evt.Delta}, nil)
			}
		case "response.output_item.added":
			if evt.Item != nil && evt.Item.Type == "function_call" {
				idx := nextToolIdx
				nextToolIdx++
				toolIndexByOutput[evt.OutputIndex] = idx
				callID := evt.Item.CallID
				if callID == "" {
					callID = evt.Item.ID
				}
				emittedTools = true
				idxCopy := idx
				sw.Send(&schema.Message{
					Role: schema.Assistant,
					ToolCalls: []schema.ToolCall{{
						Index: &idxCopy,
						ID:    callID,
						Type:  "function",
						Function: schema.FunctionCall{
							Name:      evt.Item.Name,
							Arguments: evt.Item.Arguments,
						},
					}},
				}, nil)
			}
		case "response.function_call_arguments.delta":
			idx, ok := toolIndexByOutput[evt.OutputIndex]
			if !ok {
				idx = nextToolIdx
				nextToolIdx++
				toolIndexByOutput[evt.OutputIndex] = idx
			}
			emittedTools = true
			idxCopy := idx
			sw.Send(&schema.Message{
				Role: schema.Assistant,
				ToolCalls: []schema.ToolCall{{
					Index: &idxCopy,
					ID:    evt.CallID,
					Type:  "function",
					Function: schema.FunctionCall{
						Name:      evt.Name,
						Arguments: evt.Delta,
					},
				}},
			}, nil)
		case "response.completed", "response.incomplete":
			final := &schema.Message{
				Role:         schema.Assistant,
				ResponseMeta: &schema.ResponseMeta{FinishReason: "stop"},
			}
			if evt.Response != nil {
				if !emittedText && !emittedTools {
					for _, out := range evt.Response.Output {
						if out.Type == "function_call" {
							idx := nextToolIdx
							nextToolIdx++
							idxCopy := idx
							final.ToolCalls = append(final.ToolCalls, schema.ToolCall{
								Index: &idxCopy,
								ID:    out.CallID,
								Type:  "function",
								Function: schema.FunctionCall{
									Name:      out.Name,
									Arguments: out.Arguments,
								},
							})
						}
						for _, part := range out.Content {
							if part.Text != "" {
								final.Content += part.Text
							}
						}
					}
				}
				if evt.Response.Usage != nil {
					u := evt.Response.Usage
					total := u.TotalTokens
					if total == 0 {
						total = u.InputTokens + u.OutputTokens
					}
					final.ResponseMeta.Usage = &schema.TokenUsage{
						PromptTokens:     u.InputTokens,
						CompletionTokens: u.OutputTokens,
						TotalTokens:      total,
					}
				}
			}
			if len(final.ToolCalls) > 0 || emittedTools {
				final.ResponseMeta.FinishReason = "tool_calls"
			}
			sw.Send(final, nil)
			return true, nil
		}
		return false, nil
	})
}

func parseOpenAIResponsesJSON(r io.Reader, sw *schema.StreamWriter[*schema.Message]) error {
	raw, err := io.ReadAll(io.LimitReader(r, 8<<20))
	if err != nil {
		return err
	}
	var payload struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		OutputText string `json:"output_text"`
		Output     []struct {
			Type      string `json:"type"`
			CallID    string `json:"call_id"`
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
			Summary   []struct {
				Text string `json:"text"`
			} `json:"summary"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
		Usage *struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
			TotalTokens  int `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return fmt.Errorf("解析 Responses 响应失败: %w", err)
	}
	if payload.Error != nil && payload.Error.Message != "" {
		return errors.New(sanitizeAgentDiagnostic(payload.Error.Message))
	}
	msg := &schema.Message{
		Role:         schema.Assistant,
		Content:      payload.OutputText,
		ResponseMeta: &schema.ResponseMeta{FinishReason: "stop"},
	}
	var contentBuf, reasonBuf strings.Builder
	for _, out := range payload.Output {
		switch out.Type {
		case "function_call":
			idx := len(msg.ToolCalls)
			msg.ToolCalls = append(msg.ToolCalls, schema.ToolCall{
				Index: &idx,
				ID:    out.CallID,
				Type:  "function",
				Function: schema.FunctionCall{
					Name:      out.Name,
					Arguments: out.Arguments,
				},
			})
		case "reasoning":
			for _, s := range out.Summary {
				if s.Text != "" {
					reasonBuf.WriteString(s.Text)
				}
			}
		default:
			for _, part := range out.Content {
				if part.Text != "" {
					contentBuf.WriteString(part.Text)
				}
			}
		}
	}
	if msg.Content == "" {
		msg.Content = contentBuf.String()
	}
	msg.ReasoningContent = reasonBuf.String()
	if len(msg.ToolCalls) > 0 {
		msg.ResponseMeta.FinishReason = "tool_calls"
	}
	if payload.Usage != nil {
		total := payload.Usage.TotalTokens
		if total == 0 {
			total = payload.Usage.InputTokens + payload.Usage.OutputTokens
		}
		msg.ResponseMeta.Usage = &schema.TokenUsage{
			PromptTokens:     payload.Usage.InputTokens,
			CompletionTokens: payload.Usage.OutputTokens,
			TotalTokens:      total,
		}
	}
	sw.Send(msg, nil)
	return nil
}

// --- Anthropic Messages API ---

func (m *einoNativeChatModel) streamAnthropicMessages(ctx context.Context, input []*schema.Message, tools []*schema.ToolInfo, sw *schema.StreamWriter[*schema.Message]) error {
	base := strings.TrimRight(m.cfg.LLM.BaseURL, "/")
	endpoint := base + "/messages"
	if !strings.HasSuffix(base, "/v1") && !strings.Contains(base, "/v1/") && !strings.HasSuffix(base, "/anthropic") {
		endpoint = base + "/v1/messages"
	}

	var systemParts []string
	type anthropicMsg struct {
		Role    string `json:"role"`
		Content []any  `json:"content"`
	}
	var messages []anthropicMsg
	appendMsg := func(role string, blocks ...any) {
		if len(blocks) == 0 {
			return
		}
		if len(messages) > 0 && messages[len(messages)-1].Role == role {
			messages[len(messages)-1].Content = append(messages[len(messages)-1].Content, blocks...)
			return
		}
		messages = append(messages, anthropicMsg{Role: role, Content: blocks})
	}

	for _, msg := range input {
		if msg == nil {
			continue
		}
		switch msg.Role {
		case schema.System:
			if text := strings.TrimSpace(msg.Content); text != "" {
				systemParts = append(systemParts, text)
			}
		case schema.User:
			appendMsg("user", map[string]any{"type": "text", "text": msg.Content})
		case schema.Assistant:
			var blocks []any
			if msg.Content != "" {
				blocks = append(blocks, map[string]any{"type": "text", "text": msg.Content})
			}
			for _, tc := range msg.ToolCalls {
				var parsedInput any = map[string]any{}
				if strings.TrimSpace(tc.Function.Arguments) != "" {
					var obj map[string]any
					if json.Unmarshal([]byte(tc.Function.Arguments), &obj) == nil && obj != nil {
						parsedInput = obj
					}
				}
				blocks = append(blocks, map[string]any{
					"type":  "tool_use",
					"id":    tc.ID,
					"name":  tc.Function.Name,
					"input": parsedInput,
				})
			}
			appendMsg("assistant", blocks...)
		case schema.Tool:
			appendMsg("user", map[string]any{
				"type":        "tool_result",
				"tool_use_id": msg.ToolCallID,
				"content":     msg.Content,
			})
		}
	}

	body := map[string]any{
		"model":    m.cfg.LLM.Model,
		"messages": messages,
		"stream":   true,
	}
	if len(systemParts) > 0 {
		body["system"] = strings.Join(systemParts, "\n\n")
	}
	if len(tools) > 0 {
		encodedTools := make([]map[string]any, 0, len(tools))
		for _, t := range tools {
			encodedTools = append(encodedTools, map[string]any{
				"name":         t.Name,
				"description":  t.Desc,
				"input_schema": toolSchemaObject(t),
			})
		}
		body["tools"] = encodedTools
	}
	body["max_tokens"] = m.applyAnthropicReasoningParams(body)

	headers := map[string]string{
		"anthropic-version": einoAnthropicVersion,
	}
	if m.cfg.APIKey != "" {
		headers["x-api-key"] = m.cfg.APIKey
	}
	resp, err := m.doJSONPost(ctx, endpoint, body, headers)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return readProviderError(resp)
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if !strings.Contains(contentType, "text/event-stream") {
		return parseAnthropicMessagesJSON(resp.Body, sw)
	}

	var inputTokens, outputTokens int
	toolIndexByBlock := map[int]int{}
	nextToolIdx := 0

	return readSSE(resp.Body, func(eventName string, data []byte) (bool, error) {
		var evt struct {
			Type    string `json:"type"`
			Index   int    `json:"index"`
			Message *struct {
				Usage struct {
					InputTokens  int `json:"input_tokens"`
					OutputTokens int `json:"output_tokens"`
				} `json:"usage"`
			} `json:"message"`
			ContentBlock *struct {
				Type string `json:"type"`
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"content_block"`
			Delta *struct {
				Type        string `json:"type"`
				Text        string `json:"text"`
				Thinking    string `json:"thinking"`
				PartialJSON string `json:"partial_json"`
				StopReason  string `json:"stop_reason"`
			} `json:"delta"`
			Usage *struct {
				OutputTokens int `json:"output_tokens"`
			} `json:"usage"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(data, &evt); err != nil {
			return false, nil
		}
		kind := evt.Type
		if kind == "" {
			kind = eventName
		}
		switch kind {
		case "error":
			if evt.Error != nil && evt.Error.Message != "" {
				return true, errors.New(sanitizeAgentDiagnostic(evt.Error.Message))
			}
			return true, errors.New("Anthropic 接口返回错误")
		case "message_start":
			if evt.Message != nil {
				inputTokens = evt.Message.Usage.InputTokens
				if evt.Message.Usage.OutputTokens > 0 {
					outputTokens = evt.Message.Usage.OutputTokens
				}
			}
		case "content_block_start":
			if evt.ContentBlock != nil && evt.ContentBlock.Type == "tool_use" {
				idx := nextToolIdx
				nextToolIdx++
				toolIndexByBlock[evt.Index] = idx
				idxCopy := idx
				sw.Send(&schema.Message{
					Role: schema.Assistant,
					ToolCalls: []schema.ToolCall{{
						Index: &idxCopy,
						ID:    evt.ContentBlock.ID,
						Type:  "function",
						Function: schema.FunctionCall{
							Name: evt.ContentBlock.Name,
						},
					}},
				}, nil)
			}
		case "content_block_delta":
			if evt.Delta == nil {
				return false, nil
			}
			switch evt.Delta.Type {
			case "text_delta":
				if evt.Delta.Text != "" {
					sw.Send(&schema.Message{Role: schema.Assistant, Content: evt.Delta.Text}, nil)
				}
			case "thinking_delta":
				if evt.Delta.Thinking != "" {
					sw.Send(&schema.Message{Role: schema.Assistant, ReasoningContent: evt.Delta.Thinking}, nil)
				}
			case "input_json_delta":
				if idx, ok := toolIndexByBlock[evt.Index]; ok && evt.Delta.PartialJSON != "" {
					idxCopy := idx
					sw.Send(&schema.Message{
						Role: schema.Assistant,
						ToolCalls: []schema.ToolCall{{
							Index: &idxCopy,
							Type:  "function",
							Function: schema.FunctionCall{
								Arguments: evt.Delta.PartialJSON,
							},
						}},
					}, nil)
				}
			}
		case "message_delta":
			if evt.Usage != nil && evt.Usage.OutputTokens > 0 {
				outputTokens = evt.Usage.OutputTokens
			}
			finishReason := "stop"
			if evt.Delta != nil && evt.Delta.StopReason == "tool_use" {
				finishReason = "tool_calls"
			}
			sw.Send(&schema.Message{
				Role: schema.Assistant,
				ResponseMeta: &schema.ResponseMeta{
					FinishReason: finishReason,
					Usage: &schema.TokenUsage{
						PromptTokens:     inputTokens,
						CompletionTokens: outputTokens,
						TotalTokens:      inputTokens + outputTokens,
					},
				},
			}, nil)
		case "message_stop":
			return true, nil
		}
		return false, nil
	})
}

func parseAnthropicMessagesJSON(r io.Reader, sw *schema.StreamWriter[*schema.Message]) error {
	raw, err := io.ReadAll(io.LimitReader(r, 8<<20))
	if err != nil {
		return err
	}
	var payload struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		StopReason string `json:"stop_reason"`
		Content    []struct {
			Type     string          `json:"type"`
			Text     string          `json:"text"`
			Thinking string          `json:"thinking"`
			ID       string          `json:"id"`
			Name     string          `json:"name"`
			Input    json.RawMessage `json:"input"`
		} `json:"content"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return fmt.Errorf("解析 Anthropic 响应失败: %w", err)
	}
	if payload.Error != nil && payload.Error.Message != "" {
		return errors.New(sanitizeAgentDiagnostic(payload.Error.Message))
	}
	msg := &schema.Message{
		Role: schema.Assistant,
		ResponseMeta: &schema.ResponseMeta{
			FinishReason: "stop",
			Usage: &schema.TokenUsage{
				PromptTokens:     payload.Usage.InputTokens,
				CompletionTokens: payload.Usage.OutputTokens,
				TotalTokens:      payload.Usage.InputTokens + payload.Usage.OutputTokens,
			},
		},
	}
	for _, blk := range payload.Content {
		switch blk.Type {
		case "text":
			msg.Content += blk.Text
		case "thinking":
			msg.ReasoningContent += blk.Thinking
		case "tool_use":
			idx := len(msg.ToolCalls)
			args := strings.TrimSpace(string(blk.Input))
			if args == "" {
				args = "{}"
			}
			msg.ToolCalls = append(msg.ToolCalls, schema.ToolCall{
				Index: &idx,
				ID:    blk.ID,
				Type:  "function",
				Function: schema.FunctionCall{
					Name:      blk.Name,
					Arguments: args,
				},
			})
		}
	}
	if payload.StopReason == "tool_use" || len(msg.ToolCalls) > 0 {
		msg.ResponseMeta.FinishReason = "tool_calls"
	}
	sw.Send(msg, nil)
	return nil
}

// readSSE streams Server-Sent Events lines and invokes handler per event payload.
func readSSE(r io.Reader, handler func(eventName string, data []byte) (done bool, err error)) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 16<<10), einoMaxSSELineBytes)
	var eventName string
	var dataLines [][]byte
	flush := func() (bool, error) {
		if len(dataLines) == 0 {
			eventName = ""
			return false, nil
		}
		joined := bytes.Join(dataLines, []byte("\n"))
		dataLines = dataLines[:0]
		name := eventName
		eventName = ""
		return handler(name, bytes.TrimSpace(joined))
	}
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			done, err := flush()
			if err != nil || done {
				return err
			}
			continue
		}
		if bytes.HasPrefix(line, []byte(":")) {
			continue
		}
		if bytes.HasPrefix(line, []byte("event:")) {
			eventName = strings.TrimSpace(string(line[6:]))
			continue
		}
		if bytes.HasPrefix(line, []byte("data:")) {
			payload := bytes.TrimPrefix(line[5:], []byte(" "))
			dataLines = append(dataLines, append([]byte(nil), payload...))
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	_, err := flush()
	return err
}

func concatEinoStreamChunks(chunks []*schema.Message) *schema.Message {
	merged, err := schema.ConcatMessages(chunks)
	if err == nil && merged != nil {
		return merged
	}
	out := &schema.Message{Role: schema.Assistant}
	byIdx := map[int]*schema.ToolCall{}
	var order []int
	for _, chunk := range chunks {
		if chunk == nil {
			continue
		}
		out.Content += chunk.Content
		out.ReasoningContent += chunk.ReasoningContent
		for i, tc := range chunk.ToolCalls {
			idx := i
			if tc.Index != nil {
				idx = *tc.Index
			}
			existing, ok := byIdx[idx]
			if !ok {
				idxCopy := idx
				copyTC := schema.ToolCall{Index: &idxCopy, ID: tc.ID, Type: tc.Type, Function: tc.Function}
				byIdx[idx] = &copyTC
				order = append(order, idx)
			} else {
				if tc.ID != "" {
					existing.ID = tc.ID
				}
				if tc.Type != "" {
					existing.Type = tc.Type
				}
				existing.Function.Name += tc.Function.Name
				existing.Function.Arguments += tc.Function.Arguments
			}
		}
		if chunk.ResponseMeta != nil {
			if out.ResponseMeta == nil {
				out.ResponseMeta = &schema.ResponseMeta{}
			}
			if chunk.ResponseMeta.FinishReason != "" {
				out.ResponseMeta.FinishReason = chunk.ResponseMeta.FinishReason
			}
			if chunk.ResponseMeta.Usage != nil {
				out.ResponseMeta.Usage = chunk.ResponseMeta.Usage
			}
		}
	}
	for _, idx := range order {
		out.ToolCalls = append(out.ToolCalls, *byIdx[idx])
	}
	return out
}
