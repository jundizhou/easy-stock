package cockpit

import (
	"context"
	"strings"
	"testing"
	"time"

	"easy-stock/backend/internal/appsettings"
)

func setNarrativeTimeout(t *testing.T, service *Service, seconds int) {
	t.Helper()
	if _, err := service.settings.Update(func(values *appsettings.Values) error {
		values.LLM.ResponseTimeoutSeconds = seconds
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestNarrativeDeadlineExplainsReasoningOnly(t *testing.T) {
	narrator := &fakeNarrator{available: true, err: &NarrativeDeadlineError{
		ReasoningBytes: 63428,
		Err:            context.DeadlineExceeded,
	}}
	service, store := newTestService(t, narrator, at(20, 10, 15))
	setNarrativeTimeout(t, service, 600)
	if _, err := service.RunManual(PhaseIntraday); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return store.List("", 0)[0].Status == "ready" })
	brief := store.List("", 0)[0]
	if brief.NarrativeStatus != "failed" || brief.Narrative != "" {
		t.Fatalf("reasoning-only deadline must not become a narrative: %+v", brief)
	}
	for _, want := range []string{"12 分钟", "模型已输出思考内容", "63428 字节", "尚未返回正文", "调高模型响应等待时间"} {
		if !strings.Contains(brief.Error, want) {
			t.Fatalf("deadline error = %q, want it to contain %q", brief.Error, want)
		}
	}
}

func TestNarrativeDeadlineExplainsPartialText(t *testing.T) {
	narrator := &fakeNarrator{available: true, err: &NarrativeDeadlineError{
		ReasoningBytes: 1024,
		TextBytes:      4096,
		Err:            context.DeadlineExceeded,
	}}
	service, store := newTestService(t, narrator, at(20, 10, 15))
	setNarrativeTimeout(t, service, 600)
	if _, err := service.RunManual(PhaseIntraday); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return store.List("", 0)[0].Status == "ready" })
	brief := store.List("", 0)[0]
	for _, want := range []string{"12 分钟", "部分正文", "4096 字节", "1024 字节", "尚未完成"} {
		if !strings.Contains(brief.Error, want) {
			t.Fatalf("deadline error = %q, want it to contain %q", brief.Error, want)
		}
	}
}

func TestNarrativeDeadlineExplainsNoOutput(t *testing.T) {
	narrator := &fakeNarrator{available: true, err: &NarrativeDeadlineError{
		RetryCount: 22,
		Err:        context.DeadlineExceeded,
	}}
	service, store := newTestService(t, narrator, at(20, 10, 15))
	setNarrativeTimeout(t, service, 600)
	if _, err := service.RunManual(PhaseIntraday); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return store.List("", 0)[0].Status == "ready" })
	brief := store.List("", 0)[0]
	for _, want := range []string{"12 分钟", "未收到模型输出", "收到 22 条重试提示", "模型服务或网关"} {
		if !strings.Contains(brief.Error, want) {
			t.Fatalf("deadline error = %q, want it to contain %q", brief.Error, want)
		}
	}
}

func TestNarrativeDeadlineWithoutRetryNotices(t *testing.T) {
	got := narrativeFailureMessage(6*time.Minute, &NarrativeDeadlineError{Err: context.DeadlineExceeded})
	if !strings.Contains(got, "6 分钟") || !strings.Contains(got, "未收到模型输出") || strings.Contains(got, "重试") {
		t.Fatalf("silent deadline = %q", got)
	}
}

func TestNarrativeDeadlineAtMaximumWait(t *testing.T) {
	service, _ := newTestService(t, nil, at(20, 10, 15))
	setNarrativeTimeout(t, service, appsettings.MaxLLMResponseTimeoutSeconds)
	for _, textBytes := range []int{0, 1024} {
		got := narrativeFailureMessage(service.narrativeTimeout(), &NarrativeDeadlineError{
			ReasoningBytes: 64, TextBytes: textBytes, Err: context.DeadlineExceeded,
		})
		if !strings.Contains(got, "62 分钟") || !strings.Contains(got, "上限") || strings.Contains(got, "调高") {
			t.Errorf("deadline at maximum wait (text bytes %d) = %q", textBytes, got)
		}
	}
}

func TestNarrativeFailureMessageKeepsOtherErrors(t *testing.T) {
	if got := narrativeFailureMessage(12*time.Minute, context.DeadlineExceeded); got != "AI 叙述生成失败：context deadline exceeded" {
		t.Fatalf("unmarked error must keep its original text: %q", got)
	}
}

func TestFormatNarrativeTimeout(t *testing.T) {
	for _, tc := range []struct {
		timeout time.Duration
		want    string
	}{
		{7 * time.Minute, "7 分钟"},
		{12 * time.Minute, "12 分钟"},
		{90 * time.Second, "1 分 30 秒"},
		{45 * time.Second, "45 秒"},
	} {
		if got := formatNarrativeTimeout(tc.timeout); got != tc.want {
			t.Errorf("formatNarrativeTimeout(%s) = %q, want %q", tc.timeout, got, tc.want)
		}
	}
}
