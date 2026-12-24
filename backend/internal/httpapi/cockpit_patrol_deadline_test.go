package httpapi

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"easy-stock/backend/internal/agent"
	"easy-stock/backend/internal/cockpit"
)

func TestCockpitNarratorReportsPatrolDeadlineProgress(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Time{})
	defer cancel()
	for _, tc := range []struct {
		name     string
		progress agent.PromptProgress
	}{
		{"reasoning only", agent.PromptProgress{ReasoningBytes: 63428}},
		{"partial text", agent.PromptProgress{TextBytes: 4096, ReasoningBytes: 128}},
		{"retry notices only", agent.PromptProgress{RetryCount: 22}},
		{"silent", agent.PromptProgress{ElapsedMS: 360000}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gateway := &fakeAgentGateway{
				promptResult: agent.PromptResult{Progress: tc.progress},
				promptErr:    fmt.Errorf("agent: %w", ctx.Err()),
			}
			_, err := (cockpitNarrator{gateway: gateway}).Narrate(ctx, "test")
			var deadline *cockpit.NarrativeDeadlineError
			if !errors.As(err, &deadline) || !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("patrol deadline not marked: %v", err)
			}
			if deadline.TextBytes != tc.progress.TextBytes || deadline.ReasoningBytes != tc.progress.ReasoningBytes || deadline.RetryCount != tc.progress.RetryCount {
				t.Fatalf("deadline = %+v, progress = %+v", deadline, tc.progress)
			}
		})
	}
}

func TestCockpitNarratorPreservesOtherErrors(t *testing.T) {
	expired, cancel := context.WithDeadline(context.Background(), time.Time{})
	defer cancel()
	progress := agent.PromptProgress{ReasoningBytes: 64}
	idle := &agent.PromptTimeoutError{Kind: "idle", Wait: time.Minute, Progress: progress}
	for _, tc := range []struct {
		name     string
		ctx      context.Context
		progress agent.PromptProgress
		err      error
	}{
		{"active patrol", context.Background(), progress, context.DeadlineExceeded},
		{"gateway error at deadline", expired, progress, errors.New("HTTP 429")},
		{"model timeout at deadline", expired, progress, fmt.Errorf("agent: %w", idle)},
		{"missing progress", expired, agent.PromptProgress{}, context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gateway := &fakeAgentGateway{promptResult: agent.PromptResult{Progress: tc.progress}, promptErr: tc.err}
			_, err := (cockpitNarrator{gateway: gateway}).Narrate(tc.ctx, "test")
			if err != tc.err {
				t.Fatalf("got %T (%v), want original %T (%v)", err, err, tc.err, tc.err)
			}
		})
	}
}

type cockpitOptionsGateway struct {
	*fakeAgentGateway
	captured agent.PromptOptions
}

func (g *cockpitOptionsGateway) PromptWithOptions(ctx context.Context, prompt string, options agent.PromptOptions) (agent.PromptResult, error) {
	g.captured = options
	return g.fakeAgentGateway.PromptWithOptions(ctx, prompt, options)
}

func TestCockpitNarratorConfiguresWatchdogTimeouts(t *testing.T) {
	gateway := &cockpitOptionsGateway{fakeAgentGateway: &fakeAgentGateway{promptResult: agent.PromptResult{Content: "巡查完成"}}}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	text, err := (cockpitNarrator{gateway: gateway}).Narrate(ctx, "test")
	if err != nil || text != "巡查完成" {
		t.Fatalf("unexpected narrate result: text=%q err=%v", text, err)
	}
	if !gateway.captured.DisableTools || !gateway.captured.Sandbox || gateway.captured.MaxAttempts != 1 {
		t.Fatalf("unexpected cockpit prompt options: %+v", gateway.captured)
	}
	if gateway.captured.FirstResponseTimeout <= 0 || gateway.captured.FirstResponseTimeout > 45*time.Second || gateway.captured.IdleTimeout <= 0 {
		t.Fatalf("expected watchdog timeouts bounded by context deadline, got %+v", gateway.captured)
	}
}
