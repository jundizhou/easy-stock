package cockpit

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"easy-stock/backend/internal/appsettings"
	"easy-stock/backend/internal/foundation"
)

var (
	ErrBusy                  = errors.New("已有巡查正在运行，请稍后再试")
	errAutoPatrolDisabled    = errors.New("自动巡查已关闭")
	errNoDueSlot             = errors.New("暂无到期巡查")
	ErrInvalidPatrolInterval = errors.New("巡查间隔必须为 5、10、15、30 或 60 分钟")
)

// Narrator 由 AI 运行时实现。返回不可用原因时，巡查只保留事实数据。
type Narrator interface {
	UnavailableReason() string
	Narrate(ctx context.Context, prompt string) (string, error)
}

// NarrativeDeadlineError 记录巡查时限到期时观测到的模型输出字节数和重试提示数。
type NarrativeDeadlineError struct {
	ReasoningBytes int
	TextBytes      int
	RetryCount     int
	Err            error
}

func (e *NarrativeDeadlineError) Error() string { return e.Err.Error() }

func (e *NarrativeDeadlineError) Unwrap() error { return e.Err }

type Status struct {
	IntervalMinutes   int        `json:"interval_minutes"`
	AutoPatrolEnabled bool       `json:"auto_patrol_enabled"`
	Phase             Phase      `json:"phase"`
	SessionDate       string     `json:"session_date"`
	TradingDay        bool       `json:"trading_day"`
	NextRunAt         *time.Time `json:"next_run_at,omitempty"`
	NextRunName       string     `json:"next_run_label,omitempty"`
	Running           bool       `json:"running"`
	AIAvailable       bool       `json:"ai_available"`
}

type Service struct {
	settings *appsettings.Store
	store    *Store
	feed     Feed
	narrator Narrator
	logger   *log.Logger
	now      func() time.Time

	mu               sync.Mutex
	collecting       bool
	narrating        bool
	pendingNarration *Brief
}

func NewService(store *Store, feed Feed, narrator Narrator, logger *log.Logger, settings *appsettings.Store) *Service {
	return &Service{store: store, feed: feed, narrator: narrator, logger: logger, settings: settings, now: time.Now}
}

const (
	// Collection has to fit inside the shortest configured interval of five minutes.
	patrolFactsTimeout      = 2 * time.Minute
	defaultNarrativeTimeout = 12 * time.Minute
	minNarrativeTimeout     = 6 * time.Minute
	narrativeTimeoutMargin  = 2 * time.Minute
)

// Start this budget at narration so collection cannot consume the model's wait.
// The extra time covers runtime startup and response handling.
func (s *Service) narrativeTimeout() time.Duration {
	if s.settings == nil {
		return defaultNarrativeTimeout
	}
	seconds := s.settings.Snapshot().LLM.ResponseTimeoutSeconds
	if seconds <= 0 {
		return defaultNarrativeTimeout
	}
	wait := time.Duration(appsettings.NormalizeLLMResponseTimeoutSeconds(seconds)) * time.Second
	return max(minNarrativeTimeout, wait+narrativeTimeoutMargin)
}

// SetAutoPatrolEnabled 与启动巡查共用锁：保存成功后不再启动新的定时巡查。
// 已经开始的巡查继续完成，手动巡查不受此开关限制。
func (s *Service) SetAutoPatrolEnabled(enabled bool) error {
	return s.UpdateAutoPatrol(&enabled, nil)
}

// 修改间隔从下一个时点生效，持久化生效时间以避免重启后补跑旧时点。
func (s *Service) UpdateAutoPatrol(enabled *bool, intervalMinutes *int) error {
	if intervalMinutes != nil && !appsettings.ValidCockpitPatrolIntervalMinutes(*intervalMinutes) {
		return ErrInvalidPatrolInterval
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.settings.Update(func(values *appsettings.Values) error {
		if enabled != nil {
			values.CockpitAutoPatrolEnabled = *enabled
		}
		if intervalMinutes != nil && values.CockpitPatrolIntervalMinutes != *intervalMinutes {
			values.CockpitPatrolIntervalMinutes = *intervalMinutes
			values.CockpitPatrolIntervalChangedAt = s.now()
		}
		return nil
	})
	return err
}

// Tick 由调度器周期调用：到达计划时点且本会话尚未巡查时启动一次。
func (s *Service) Tick() {
	if _, err := s.launch(Slot{}, "scheduled", s.now()); err != nil && !errors.Is(err, ErrBusy) && !errors.Is(err, errAutoPatrolDisabled) && !errors.Is(err, errNoDueSlot) {
		s.logf("level=warn event=cockpit_patrol_start_failed error=%q", err.Error())
	}
}

// RunManual 为用户手动触发的巡查，使用当前会话日，不占用计划去重键。
func (s *Service) RunManual(phase Phase) (Brief, error) {
	now := s.now()
	state := PhaseAt(now)
	if phase == PhaseRest {
		phase = state.Phase
	}
	slot := Slot{
		Key:         fmt.Sprintf("manual-%d", now.UnixNano()),
		Phase:       phase,
		SessionDate: state.SessionDate,
		Label:       "手动巡查 · " + PhaseLabel(phase),
	}
	if phase != state.Phase && state.TradingDay {
		slot.Caveat = fmt.Sprintf("当前为 %s，尚未进入%s时段，本次采集的是当时的快照，结论只能视为临时参考", now.In(foundation.AStockLocation).Format("15:04"), PhaseLabel(phase))
	}
	return s.launch(slot, "manual", now)
}

func (s *Service) Status() Status {
	now := s.now()
	state := PhaseAt(now)
	s.mu.Lock()
	running := s.collecting || s.narrating
	settings := s.settings.Snapshot()
	s.mu.Unlock()
	interval := appsettings.NormalizeCockpitPatrolIntervalMinutes(settings.CockpitPatrolIntervalMinutes)
	status := Status{AutoPatrolEnabled: settings.CockpitAutoPatrolEnabled, IntervalMinutes: interval, Phase: state.Phase, SessionDate: state.SessionDate, TradingDay: state.TradingDay, Running: running, AIAvailable: s.narratorUnavailableReason() == ""}
	if at, name := NextRun(now, interval); settings.CockpitAutoPatrolEnabled && !at.IsZero() {
		status.NextRunAt = &at
		status.NextRunName = name
	}
	return status
}

func (s *Service) Store() *Store {
	return s.store
}

func (s *Service) launch(slot Slot, trigger string, now time.Time) (Brief, error) {
	s.mu.Lock()
	if trigger == "scheduled" {
		settings := s.settings.Snapshot()
		if !settings.CockpitAutoPatrolEnabled {
			s.mu.Unlock()
			return Brief{}, errAutoPatrolDisabled
		}
		// 在与配置更新相同的锁内决定计划，避免按刚失效的间隔启动巡查。
		var ok bool
		slot, ok = DueSlot(now, settings.CockpitPatrolIntervalMinutes)
		if !ok || (slot.Phase == PhaseIntraday && !slot.RunAt.After(settings.CockpitPatrolIntervalChangedAt)) || s.store.HasKey(slot.SessionDate+"|"+slot.Key) {
			s.mu.Unlock()
			return Brief{}, errNoDueSlot
		}
	}
	if s.collecting || (trigger == "manual" && s.narrating) {
		s.mu.Unlock()
		return Brief{}, ErrBusy
	}
	s.collecting = true
	s.mu.Unlock()

	brief := Brief{
		ID:          fmt.Sprintf("cockpit-%s-%d", trigger, now.UnixNano()),
		Key:         slot.SessionDate + "|" + slot.Key,
		Phase:       slot.Phase,
		SessionDate: slot.SessionDate,
		Label:       slot.Label,
		Caveat:      slot.Caveat,
		Trigger:     trigger,
		Status:      "running",
		StartedAt:   now,
	}
	if err := s.store.Put(brief); err != nil {
		s.releaseCollection()
		return Brief{}, err
	}
	go s.execute(brief)
	return brief, nil
}

func (s *Service) execute(brief Brief) {
	ctx, cancel := context.WithTimeout(context.Background(), patrolFactsTimeout)
	brief.Facts = CollectFacts(ctx, brief.Phase, s.feed)
	cancel()

	reason := s.narratorUnavailableReason()
	if reason == "" {
		if s.startOrQueueNarration(brief) {
			return
		}
		reason = "上一轮 AI 叙述仍在生成，本轮仅提供事实数据"
	}
	brief.NarrativeStatus = "unavailable"
	brief.Error = reason
	s.finishBrief(brief)
	s.releaseCollection()
}

func (s *Service) startOrQueueNarration(brief Brief) bool {
	s.mu.Lock()
	if s.narrating {
		// 盘前、盘后等单次巡查保留一个等候位。盘中按时保存快照，避免叙述积压。
		if brief.Trigger != "scheduled" || brief.Phase == PhaseIntraday || s.pendingNarration != nil {
			s.mu.Unlock()
			return false
		}
		brief.NarrativeStatus = "queued"
		s.saveBrief(brief)
		s.pendingNarration = &brief
		s.collecting = false
		s.mu.Unlock()
		return true
	}
	s.narrating = true
	s.mu.Unlock()

	var previous *Brief
	if brief.Phase == PhaseIntraday {
		if prior, ok := s.store.Previous(brief.Phase, brief.SessionDate, brief.ID); ok {
			previous = &prior
		}
	}
	// 存下事实快照后即可开始下一次定时采集，模型可继续生成本轮叙述。
	s.saveBrief(brief)
	s.releaseCollection()
	s.runNarrations(brief, previous)
	return true
}

func (s *Service) runNarrations(brief Brief, previous *Brief) {
	for {
		s.narrate(&brief, previous)
		s.finishBrief(brief)

		s.mu.Lock()
		if s.pendingNarration == nil {
			s.narrating = false
			s.mu.Unlock()
			return
		}
		brief = *s.pendingNarration
		s.pendingNarration = nil
		s.mu.Unlock()
		previous = nil // 等候的任务只来自盘前、盘后等单次巡查。
		brief.NarrativeStatus = ""
		s.saveBrief(brief)
	}
}

func (s *Service) finishBrief(brief Brief) {
	brief.Status = "ready"
	brief.FinishedAt = s.now()
	s.saveBrief(brief)
	s.logf("level=info event=cockpit_patrol_done phase=%s trigger=%s narrative=%s sources=%d", brief.Phase, brief.Trigger, brief.NarrativeStatus, len(brief.Facts.Sources))
}

func (s *Service) saveBrief(brief Brief) {
	if err := s.store.Put(brief); err != nil {
		s.logf("level=error event=cockpit_patrol_save_failed id=%s error=%q", brief.ID, err.Error())
	}
}

func (s *Service) narrate(brief *Brief, previous *Brief) {
	prompt := BuildPrompt(brief.Phase, brief.SessionDate, brief.Label, brief.Facts, previous)
	if brief.Caveat != "" {
		prompt = "数据时效说明：" + brief.Caveat + "。请在简报开头写明这一点，不得把盘中快照写成收盘结论。\n\n" + prompt
	}

	timeout := s.narrativeTimeout()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	text, err := s.narrator.Narrate(ctx, prompt)
	text = strings.TrimSpace(text)
	if err != nil {
		brief.NarrativeStatus = "failed"
		brief.Error = narrativeFailureMessage(timeout, err)
		return
	}
	if text == "" {
		brief.NarrativeStatus = "failed"
		brief.Error = "AI 叙述为空"
		return
	}
	brief.NarrativeStatus = "ready"
	brief.Narrative = text
	// 上一次巡查的数值也在提示词中提供，核对时一并纳入。
	factSets := []Facts{brief.Facts}
	if previous != nil {
		factSets = append(factSets, previous.Facts)
	}
	brief.UnverifiedNumbers = VerifyNarrativeAgainst(text, factSets...)
}

// narrativeFailureMessage 在不改变其它错误文案的前提下，把巡查自身时限耗尽
// 与模型/运行时错误区分开，并说明模型在超时前已产出到哪一步。
func narrativeFailureMessage(timeout time.Duration, err error) string {
	var deadline *NarrativeDeadlineError
	if !errors.As(err, &deadline) {
		return "AI 叙述生成失败：" + err.Error()
	}
	var progress string
	hint := "可在设置中调高模型响应等待时间后重试"
	if timeout >= appsettings.MaxLLMResponseTimeoutSeconds*time.Second+narrativeTimeoutMargin {
		hint = "模型响应等待时间已达到设置上限"
	}
	switch {
	case deadline.TextBytes > 0:
		progress = fmt.Sprintf("模型只输出了部分正文（正文 %d 字节、思考 %d 字节），尚未完成", deadline.TextBytes, deadline.ReasoningBytes)
	case deadline.ReasoningBytes > 0:
		progress = fmt.Sprintf("模型已输出思考内容（%d 字节）但尚未返回正文", deadline.ReasoningBytes)
	default:
		progress = "未收到模型输出"
		hint = "请检查模型服务或网关是否可用"
	}
	if deadline.RetryCount > 0 {
		progress += fmt.Sprintf("，收到 %d 条重试提示", deadline.RetryCount)
	}
	return fmt.Sprintf("AI 叙述未完成：巡查已达到 %s时限，%s。%s", formatNarrativeTimeout(timeout), progress, hint)
}

func formatNarrativeTimeout(timeout time.Duration) string {
	timeout = timeout.Round(time.Second)
	if timeout < time.Minute {
		return fmt.Sprintf("%d 秒", int(timeout/time.Second))
	}
	minutes := int(timeout / time.Minute)
	seconds := int(timeout % time.Minute / time.Second)
	if seconds == 0 {
		return fmt.Sprintf("%d 分钟", minutes)
	}
	return fmt.Sprintf("%d 分 %d 秒", minutes, seconds)
}

func (s *Service) releaseCollection() {
	s.mu.Lock()
	s.collecting = false
	s.mu.Unlock()
}

func (s *Service) narratorUnavailableReason() string {
	if s.narrator == nil {
		return "AI 运行时不可用"
	}
	return s.narrator.UnavailableReason()
}

func (s *Service) logf(format string, args ...any) {
	if s.logger != nil {
		s.logger.Printf(format, args...)
	}
}
