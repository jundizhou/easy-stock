package httpapi

import (
	"context"
	"errors"
	"testing"
	"time"

	"easy-stock/backend/internal/agent"
	"easy-stock/backend/internal/cockpit"
)

func TestCockpitNarratorReportsPatrolDeadlineProgress(t *testing.T) {
	gateway := &fakeAgentGateway{promptFunc: func(ctx context.Context, _ string) (agent.PromptResult, error) {
		<-ctx.Done()
		return agent.PromptResult{Progress: agent.PromptProgress{ReasoningBytes: 63428}}, ctx.Err()
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := (cockpitNarrator{gateway: gateway}).Narrate(ctx, "test")
	var deadline *cockpit.NarrativeDeadlineError
	if !errors.As(err, &deadline) {
		t.Fatalf("patrol deadline not marked: %v", err)
	}
	if deadline.ReasoningBytes != 63428 || deadline.TextBytes != 0 || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline progress = %+v, err = %v", deadline, err)
	}
}

func TestCockpitNarratorReportsRetryOnlyDeadline(t *testing.T) {
	gateway := &fakeAgentGateway{promptFunc: func(ctx context.Context, _ string) (agent.PromptResult, error) {
		<-ctx.Done()
		return agent.PromptResult{Progress: agent.PromptProgress{RetryCount: 22}}, ctx.Err()
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := (cockpitNarrator{gateway: gateway}).Narrate(ctx, "test")
	var deadline *cockpit.NarrativeDeadlineError
	if !errors.As(err, &deadline) || deadline.RetryCount != 22 || deadline.ReasoningBytes != 0 || deadline.TextBytes != 0 {
		t.Fatalf("retry-only deadline not reported: %+v, %v", deadline, err)
	}
}

func TestCockpitNarratorLeavesModelTimeoutsUnchanged(t *testing.T) {
	idle := &agent.PromptTimeoutError{Kind: "idle", Wait: time.Minute, Progress: agent.PromptProgress{ReasoningBytes: 64}}
	gateway := &fakeAgentGateway{promptErr: idle}
	_, err := (cockpitNarrator{gateway: gateway}).Narrate(context.Background(), "test")
	var deadline *cockpit.NarrativeDeadlineError
	if errors.As(err, &deadline) || !errors.As(err, &idle) {
		t.Fatalf("internal model timeout must stay a model timeout: %v", err)
	}
}
