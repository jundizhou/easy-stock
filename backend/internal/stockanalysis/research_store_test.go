package stockanalysis

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestResearchStoreImmutableVersionsRecoveryAndDeletion(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "research.db")
	store, err := OpenResearchStore(path)
	if err != nil {
		t.Fatal(err)
	}
	analysis, snapshot := researchFixture(t)
	job := ResearchJob{ID: NewResearchID(), Request: ResearchRequest{Symbol: analysis.Symbol}, Status: "running", UpdatedAt: time.Now(), Analysis: &analysis, Snapshot: &snapshot}
	if err := store.Save(ctx, job); err != nil {
		t.Fatal(err)
	}
	snapshot.Limitations = append(snapshot.Limitations, "new limitation")
	if err := store.Save(ctx, job); err == nil {
		t.Fatal("same snapshot version was overwritten")
	}
	snapshot.Version++
	if err := store.Save(ctx, job); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, job.ID); err == nil {
		t.Fatal("deleted running job")
	}
	if err := store.SaveVerification(ctx, job.ID, ResearchVerification{CheckedAt: time.Now()}); err == nil {
		t.Fatal("verified running job")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = OpenResearchStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.MarkInterrupted(ctx); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Get(ctx, job.ID)
	if err != nil || loaded.Status != "interrupted" || loaded.Analysis == nil || loaded.Snapshot.Version != 2 {
		t.Fatalf("recovery failed: %+v %v", loaded, err)
	}
	if err := store.SaveVerification(ctx, job.ID, ResearchVerification{CheckedAt: time.Now(), Summary: "no accuracy claim"}); err != nil {
		t.Fatal(err)
	}
	loaded, err = store.Get(ctx, job.ID)
	if err != nil || loaded.Verification == nil {
		t.Fatal("verification not persisted")
	}
	var count int
	if err := store.db.QueryRow(`SELECT count(*) FROM stock_research_snapshots`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("snapshot versions: %d %v", count, err)
	}
	if err := store.Delete(ctx, job.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(ctx, job.ID); err == nil {
		t.Fatal("deleted job still exists")
	}
	if err := store.SaveVerification(ctx, job.ID, ResearchVerification{CheckedAt: time.Now()}); err == nil {
		t.Fatal("orphan verification written")
	}
}

func TestResearchServiceDeduplicatesCancelsAndBoundsQueue(t *testing.T) {
	store, err := OpenResearchStore("")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var concurrent, peak atomic.Int32
	runner := func(ctx context.Context, r ResearchRequest, publish ResearchPublisher) (Analysis, *ResearchSnapshot, error) {
		active := concurrent.Add(1)
		defer concurrent.Add(-1)
		for old := peak.Load(); active > old && !peak.CompareAndSwap(old, active); old = peak.Load() {
		}
		if err := publish("collecting", "loading", nil, nil); err != nil {
			return Analysis{}, nil, err
		}
		<-ctx.Done()
		return Analysis{}, nil, ctx.Err()
	}
	service := NewResearchService(store, runner)
	defer service.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	first, err := service.Start(ctx, ResearchRequest{Symbol: "600519"})
	if err != nil {
		t.Fatal(err)
	}
	again, err := service.Start(ctx, ResearchRequest{Symbol: "600519.SH", Purpose: "observe", Horizon: "swing"})
	if err != nil || again.ID != first.ID {
		t.Fatal("duplicate active job")
	}
	for _, symbol := range []string{"300750", "601138", "688981", "600770", "000001", "000002", "000003"} {
		if _, err := service.Start(ctx, ResearchRequest{Symbol: symbol}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := service.Start(ctx, ResearchRequest{Symbol: "000004"}); !errors.Is(err, ErrResearchBusy) {
		t.Fatalf("unbounded queue: %v", err)
	}
	if !service.Cancel(first.ID) {
		t.Fatal("cancel not delivered")
	}
	job, err := service.Wait(ctx, first.ID)
	if err != nil || job.Status != "cancelled" {
		t.Fatalf("cancel: %s %v", job.Status, err)
	}
	service.Close()
	if peak.Load() > 2 {
		t.Fatalf("exceeded worker limit: %d", peak.Load())
	}
	if _, err := service.Start(ctx, ResearchRequest{Symbol: "600519"}); err == nil {
		t.Fatal("closed service accepted work")
	}
}

func TestResearchServicePersistsFailureAndRecoversWorkerPanic(t *testing.T) {
	store, err := OpenResearchStore("")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	service := NewResearchService(store, func(context.Context, ResearchRequest, ResearchPublisher) (Analysis, *ResearchSnapshot, error) {
		panic("test panic")
	})
	defer service.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	job, err := service.Start(ctx, ResearchRequest{Symbol: "600519"})
	if err != nil {
		t.Fatal(err)
	}
	job, err = service.Wait(ctx, job.ID)
	if err != nil || job.Status != "failed" {
		t.Fatalf("panic not contained: %+v %v", job, err)
	}
	data, _ := json.Marshal(job.Public())
	var public map[string]any
	_ = json.Unmarshal(data, &public)
	if _, exists := public["snapshot"]; exists {
		t.Fatal("poll payload duplicated full snapshot")
	}
}

func TestResearchServiceQuantitativeCompletesWithoutAI(t *testing.T) {
	store, err := OpenResearchStore("")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	service := NewResearchService(store, func(_ context.Context, request ResearchRequest, _ ResearchPublisher) (Analysis, *ResearchSnapshot, error) {
		return Analysis{Symbol: request.Symbol, AI: AISynthesisStatus{Status: "skipped"}}, nil, nil
	})
	defer service.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	job, err := service.Start(ctx, ResearchRequest{Symbol: "000930", AnalysisLevel: ResearchLevelQuantitative})
	if err != nil {
		t.Fatal(err)
	}
	job, err = service.Wait(ctx, job.ID)
	if err != nil || job.Status != "succeeded" || job.Analysis.AI.Status == "ready" || job.Analysis.ResearchReport != nil {
		t.Fatalf("quantitative completion = %+v, error = %v", job, err)
	}
}

func TestResearchCompletionHandlerReceivesPersistedTerminalResult(t *testing.T) {
	for _, failed := range []bool{false, true} {
		store, err := OpenResearchStore("")
		if err != nil {
			t.Fatal(err)
		}
		completed := make(chan ResearchJob, 1)
		service := NewResearchService(store, func(_ context.Context, request ResearchRequest, _ ResearchPublisher) (Analysis, *ResearchSnapshot, error) {
			if failed {
				return Analysis{}, nil, errors.New("test failure")
			}
			return Analysis{Symbol: request.Symbol, AI: AISynthesisStatus{Status: "ready"}}, nil, nil
		}, func(job ResearchJob) {
			stored, err := store.Get(context.Background(), job.ID)
			if err != nil || stored.Status != job.Status || stored.CompletedAt == nil {
				t.Errorf("callback preceded result persistence: %v", err)
			}
			completed <- job
		})
		job, err := service.Start(context.Background(), ResearchRequest{Symbol: "600519"})
		if err != nil {
			t.Fatal(err)
		}
		select {
		case result := <-completed:
			want := "succeeded"
			if failed {
				want = "failed"
			}
			if result.ID != job.ID || result.Status != want {
				t.Fatalf("wrong completion: %s", result.Status)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("completion handler not called")
		}
		service.Close()
		if len(completed) != 0 {
			t.Fatal("duplicate task notification")
		}
		store.Close()
	}
}

func TestAppendResearchSourcesVersionsOnlyOnActualSnapshotChange(t *testing.T) {
	_, snapshot := researchFixture(t)
	startVersion := snapshot.Version
	existing := snapshot.Sources[0]
	if added := AppendResearchSources(&snapshot, []ResearchSource{existing}); added != 0 || snapshot.Version != startVersion {
		t.Fatalf("duplicate source bumped version: added=%d version=%d want=%d", added, snapshot.Version, startVersion)
	}
	afterCutoff := ResearchSource{ID: "s-after-cutoff-1", Content: "late disclosure", PublishedAt: snapshot.CutoffAt.Add(time.Hour)}
	if added := AppendResearchSources(&snapshot, []ResearchSource{afterCutoff}); added != 0 || snapshot.Version != startVersion+1 {
		t.Fatalf("limitation-only change did not bump version: added=%d version=%d want=%d", added, snapshot.Version, startVersion+1)
	}
	afterCutoffRepeat := ResearchSource{ID: "s-after-cutoff-2", Content: "second late disclosure", PublishedAt: snapshot.CutoffAt.Add(2 * time.Hour)}
	if added := AppendResearchSources(&snapshot, []ResearchSource{afterCutoffRepeat}); added != 0 || snapshot.Version != startVersion+1 {
		t.Fatalf("repeated limitation without snapshot change bumped version: added=%d version=%d want=%d", added, snapshot.Version, startVersion+1)
	}
}

func TestResearchServiceFilteredSupplementAndSaveFailureIsolation(t *testing.T) {
	t.Run("filtered supplement bumps version and unblocks next symbol", func(t *testing.T) {
		store, err := OpenResearchStore("")
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()
		svc := NewResearchService(store, func(_ context.Context, req ResearchRequest, publish ResearchPublisher) (Analysis, *ResearchSnapshot, error) {
			a, s := researchFixture(t)
			a.Symbol, s.Symbol = req.Symbol, req.Symbol
			a.AI = AISynthesisStatus{Status: "ready"}
			if err := publish("baseline", "baseline", &a, &s); err != nil {
				return a, &s, err
			}
			AppendResearchSources(&s, []ResearchSource{{ID: "after-cutoff", Content: "late", PublishedAt: s.CutoffAt.Add(time.Hour)}})
			return a, &s, nil
		})
		defer svc.Close()

		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		first, err := svc.Start(ctx, ResearchRequest{Symbol: "600519"})
		if err != nil {
			t.Fatal(err)
		}
		doneFirst, err := svc.Wait(ctx, first.ID)
		if err != nil || doneFirst.Status != "succeeded" || doneFirst.Snapshot == nil || doneFirst.Snapshot.Version != 2 {
			t.Fatalf("first job = %+v, err = %v", doneFirst, err)
		}
		second, err := svc.Start(ctx, ResearchRequest{Symbol: "000858"})
		if err != nil {
			t.Fatalf("second symbol blocked: %v", err)
		}
		doneSecond, err := svc.Wait(ctx, second.ID)
		if err != nil || doneSecond.Status != "succeeded" {
			t.Fatalf("second job = %+v, err = %v", doneSecond, err)
		}
	})

	t.Run("version conflict falls back to last valid snapshot as failed without blocking next symbol", func(t *testing.T) {
		store, err := OpenResearchStore("")
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()
		var conflictFirst atomic.Bool
		conflictFirst.Store(true)
		svc := NewResearchService(store, func(_ context.Context, req ResearchRequest, publish ResearchPublisher) (Analysis, *ResearchSnapshot, error) {
			a, s := researchFixture(t)
			a.Symbol, s.Symbol = req.Symbol, req.Symbol
			a.AI = AISynthesisStatus{Status: "ready"}
			if err := publish("baseline", "baseline", &a, &s); err != nil {
				return a, &s, err
			}
			if conflictFirst.Swap(false) {
				// Simulate unversioned mutation conflict at terminal save.
				s.Limitations = append(s.Limitations, "unversioned direct mutation")
				a.ResearchReport = &ResearchReport{}
			}
			return a, &s, nil
		})
		defer svc.Close()

		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		first, err := svc.Start(ctx, ResearchRequest{Symbol: "600519"})
		if err != nil {
			t.Fatal(err)
		}
		doneFirst, err := svc.Wait(ctx, first.ID)
		if err != nil {
			t.Fatalf("wait returned unexpected error: %v", err)
		}
		if doneFirst.Status != "failed" || !strings.Contains(doneFirst.Error, ErrSnapshotImmutable.Error()) {
			t.Fatalf("expected failed status with immutable error, got status=%s err=%q", doneFirst.Status, doneFirst.Error)
		}
		if doneFirst.Analysis != nil && doneFirst.Analysis.ResearchReport != nil {
			t.Fatal("version-conflicted job leaked fake-success ResearchReport")
		}
		if doneFirst.Snapshot == nil || slices.Contains(doneFirst.Snapshot.Limitations, "unversioned direct mutation") {
			t.Fatalf("last valid snapshot was not restored: %+v", doneFirst.Snapshot)
		}
		second, err := svc.Start(ctx, ResearchRequest{Symbol: "000858"})
		if err != nil {
			t.Fatalf("next symbol blocked after version conflict: %v", err)
		}
		doneSecond, err := svc.Wait(ctx, second.ID)
		if err != nil || doneSecond.Status != "succeeded" {
			t.Fatalf("second job = %+v, err = %v", doneSecond, err)
		}
	})

	t.Run("transient terminal write error retries and persistent write error reports to waiter without bricking service", func(t *testing.T) {
		store, err := OpenResearchStore("")
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()

		var transientFailures atomic.Int32
		var persistentFail atomic.Bool
		store.beforeSave = func(job ResearchJob) error {
			if job.CompletedAt == nil {
				return nil
			}
			if persistentFail.Load() {
				return errors.New("disk full")
			}
			if transientFailures.Add(-1) >= 0 {
				return errors.New("database is locked")
			}
			return nil
		}

		svc := NewResearchService(store, func(_ context.Context, req ResearchRequest, publish ResearchPublisher) (Analysis, *ResearchSnapshot, error) {
			a, s := researchFixture(t)
			a.Symbol, s.Symbol = req.Symbol, req.Symbol
			a.AI = AISynthesisStatus{Status: "ready"}
			if err := publish("baseline", "baseline", &a, &s); err != nil {
				return a, &s, err
			}
			return a, &s, nil
		})
		defer svc.Close()

		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()

		transientFailures.Store(2)
		first, err := svc.Start(ctx, ResearchRequest{Symbol: "600519"})
		if err != nil {
			t.Fatal(err)
		}
		doneFirst, err := svc.Wait(ctx, first.ID)
		if err != nil || doneFirst.Status != "succeeded" {
			t.Fatalf("transient retry failed: job=%+v err=%v", doneFirst, err)
		}

		persistentFail.Store(true)
		second, err := svc.Start(ctx, ResearchRequest{Symbol: "000858"})
		if err != nil {
			t.Fatal(err)
		}
		_, waitErr := svc.Wait(ctx, second.ID)
		if waitErr == nil || !strings.Contains(waitErr.Error(), "disk full") {
			t.Fatalf("expected waiter to receive persistent storage error, got %v", waitErr)
		}

		persistentFail.Store(false)
		third, err := svc.Start(ctx, ResearchRequest{Symbol: "300750"})
		if err != nil {
			t.Fatalf("service bricked after persistent terminal save failure: %v", err)
		}
		doneThird, err := svc.Wait(ctx, third.ID)
		if err != nil || doneThird.Status != "succeeded" {
			t.Fatalf("third job after recovery = %+v, err = %v", doneThird, err)
		}
	})
}
