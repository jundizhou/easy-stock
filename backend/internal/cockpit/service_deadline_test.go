package cockpit

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"easy-stock/backend/internal/appsettings"
)

func TestNarrativeTimeoutFollowsModelResponseBudget(t *testing.T) {
	service := NewService(nil, Feed{}, nil, nil, nil)
	if got := service.narrativeTimeout(); got != 12*time.Minute {
		t.Fatalf("timeout without settings = %s", got)
	}

	settings, err := appsettings.Open("")
	if err != nil {
		t.Fatal(err)
	}
	service.settings = settings
	for _, tc := range []struct {
		seconds int
		want    time.Duration
	}{
		{300, 7 * time.Minute},
		{600, 12 * time.Minute},
		{900, 17 * time.Minute},
		{60, 6 * time.Minute},
		{3600, 62 * time.Minute},
	} {
		if _, err := settings.Update(func(values *appsettings.Values) error {
			values.LLM.ResponseTimeoutSeconds = tc.seconds
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if got := service.narrativeTimeout(); got != tc.want {
			t.Errorf("timeout at %d seconds = %s, want %s", tc.seconds, got, tc.want)
		}
	}
}

type timedPatrolNarrator func(context.Context, string) (string, error)

func (timedPatrolNarrator) UnavailableReason() string { return "" }

func (n timedPatrolNarrator) Narrate(ctx context.Context, prompt string) (string, error) {
	return n(ctx, prompt)
}

func waitWithPatrolContext(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func newTimedPatrol(t *testing.T, feed Feed, narrator Narrator) (*Service, *Store) {
	t.Helper()
	settings, err := appsettings.Open("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := settings.Update(func(values *appsettings.Values) error {
		values.LLM.ResponseTimeoutSeconds = 600
		values.CockpitPatrolIntervalMinutes = 5
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore("")
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(store, feed, narrator, nil, settings)
	start := time.Now()
	service.now = func() time.Time { return at(20, 9, 40).Add(time.Since(start)) }
	return service, store
}

func TestSlowFactSourceDoesNotConsumeNarrativeBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var narrativeBudget time.Duration
		service, store := newTimedPatrol(t, Feed{
			CNIndexes: func(context.Context) ([]IndexQuote, error) {
				return []IndexQuote{{Name: "上证指数"}}, nil
			},
			Overseas: func(ctx context.Context) ([]IndexQuote, error) {
				return nil, waitWithPatrolContext(ctx, 3*time.Minute)
			},
		}, timedPatrolNarrator(func(ctx context.Context, _ string) (string, error) {
			deadline, _ := ctx.Deadline()
			narrativeBudget = time.Until(deadline)
			return "情绪回暖", waitWithPatrolContext(ctx, 9*time.Minute+30*time.Second)
		}))

		brief, err := service.RunManual(PhaseIntraday)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(2*time.Minute + time.Second)
		synctest.Wait()
		running, _ := store.Get(brief.ID)
		if running.Status != "running" || len(running.Facts.CNIndexes) != 1 {
			t.Fatalf("facts did not reach the store before narration finished: %+v", running)
		}
		if narrativeBudget != 12*time.Minute {
			t.Errorf("model started with %s remaining, want 12m", narrativeBudget)
		}
		if len(running.Facts.Sources) != 2 || !strings.Contains(running.Facts.Sources[1].Error, "deadline exceeded") {
			t.Errorf("slow source did not time out independently: %+v", running.Facts.Sources)
		}

		time.Sleep(12 * time.Minute)
		synctest.Wait()
		finished, _ := store.Get(brief.ID)
		if finished.NarrativeStatus != "ready" || finished.Narrative != "情绪回暖" {
			t.Fatalf("expected model to complete within its own budget: %+v", finished)
		}
	})
}

func TestScheduledPatrolSavesEveryDueSnapshotWhileNarratorIsBusy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var narrativeCalls atomic.Int32
		service, store := newTimedPatrol(t, Feed{
			CNIndexes: func(ctx context.Context) ([]IndexQuote, error) {
				if err := waitWithPatrolContext(ctx, time.Minute); err != nil {
					return nil, err
				}
				return []IndexQuote{{Name: "上证指数"}}, nil
			},
		}, timedPatrolNarrator(func(ctx context.Context, _ string) (string, error) {
			narrativeCalls.Add(1)
			return "情绪回暖", waitWithPatrolContext(ctx, 9*time.Minute+30*time.Second)
		}))

		service.Tick() // 09:40
		time.Sleep(5 * time.Minute)
		synctest.Wait()
		if narrativeCalls.Load() != 1 || !service.Status().Running {
			t.Fatal("expected the first narrative to be in progress at 09:45")
		}
		if _, err := service.RunManual(PhaseIntraday); !errors.Is(err, ErrBusy) {
			t.Fatalf("manual patrol during narration = %v, want ErrBusy", err)
		}
		service.Tick() // 09:45
		time.Sleep(time.Minute + time.Second)
		synctest.Wait()
		service.Tick() // Repeated ticks must not run an already saved slot.
		briefs := store.List("", 0)
		if len(briefs) != 2 || briefs[0].Key != "2026-10-20|09:45" || briefs[0].Status != "ready" || len(briefs[0].Facts.CNIndexes) != 1 {
			t.Fatalf("09:45 facts were not saved while narration was busy: %+v", briefs)
		}
		if briefs[0].NarrativeStatus != "unavailable" || !strings.Contains(briefs[0].Error, "上一轮") || briefs[1].Status != "running" || narrativeCalls.Load() != 1 {
			t.Fatalf("expected a facts-only brief while the first narrative continues: %+v", briefs)
		}

		time.Sleep(4*time.Minute - time.Second)
		service.Tick() // 09:50
		time.Sleep(11 * time.Minute)
		synctest.Wait()
		briefs = store.List("", 0)
		if len(briefs) != 3 || briefs[0].Key != "2026-10-20|09:50" || briefs[0].NarrativeStatus != "ready" || briefs[2].NarrativeStatus != "ready" || narrativeCalls.Load() != 2 || service.Status().Running {
			t.Fatalf("expected the first narrative to finish and narration to resume for the next slot: %+v", briefs)
		}
	})
}

func TestPostCloseKeepsSnapshotAndWaitsForNarration(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var narrativeCalls atomic.Int32
		service, store := newTimedPatrol(t, Feed{
			CNIndexes: func(context.Context) ([]IndexQuote, error) {
				return []IndexQuote{{Name: "上证指数"}}, nil
			},
		}, timedPatrolNarrator(func(ctx context.Context, _ string) (string, error) {
			if narrativeCalls.Add(1) == 1 {
				return "盘中简报", waitWithPatrolContext(ctx, 42*time.Minute)
			}
			return "盘后简报", nil
		}))
		if _, err := service.settings.Update(func(values *appsettings.Values) error {
			values.LLM.ResponseTimeoutSeconds = 3600
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		service.now = func() time.Time { return at(20, 14, 55).Add(time.Since(start)) }

		service.Tick() // 14:55
		time.Sleep(40 * time.Minute)
		service.Tick() // 15:35
		synctest.Wait()
		briefs := store.List(PhasePostClose, 0)
		if len(briefs) != 1 || briefs[0].NarrativeStatus != "queued" || len(briefs[0].Facts.CNIndexes) != 1 || narrativeCalls.Load() != 1 {
			t.Fatalf("post-close facts must be saved while waiting for the model: %+v", briefs)
		}

		time.Sleep(3 * time.Minute)
		synctest.Wait()
		briefs = store.List(PhasePostClose, 0)
		if len(briefs) != 1 || briefs[0].NarrativeStatus != "ready" || briefs[0].Narrative != "盘后简报" || narrativeCalls.Load() != 2 || service.Status().Running {
			t.Fatalf("post-close narrative did not run after the intraday narrative: %+v", briefs)
		}
	})
}
