package monitor

import (
	"context"
	"testing"

	"easy-stock/backend/internal/foundation"
)

// fakePositionPortfolio 给同步测试提供一笔 600000 的持仓。
type fakePositionPortfolio struct{}

func (fakePositionPortfolio) Holdings(ctx context.Context) ([]Holding, error) {
	return []Holding{{
		Symbol: "600000", Name: "浦发银行", Quantity: 100, AverageCost: 10,
		StopLossPrice: 9.2, TakeProfitPrice: 12, AccountID: "paper-main",
	}}, nil
}

func (fakePositionPortfolio) WatchSymbols(ctx context.Context) ([]string, error) {
	return nil, nil
}

// 批次托管规则删除 = 该批次退出监控：规则清掉、批次保留但标记不再托管。
func TestRemoveLotRuleStopsMonitoring(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	engine := NewEngine(EngineConfig{Store: store})
	lot := Lot{
		ID: positionLotID("paper-main", "600000"), Symbol: "600000", Name: "浦发银行",
		Quantity: 100, CostPrice: 10, TargetPct: 20, StopPct: 8,
		Source: SourcePosition, PositionAccount: "paper-main", Enabled: true,
	}
	if err := store.UpsertLot(ctx, lot); err != nil {
		t.Fatalf("保存批次失败: %v", err)
	}
	if err := engine.ensureLotRules(ctx, lot); err != nil {
		t.Fatalf("派生规则失败: %v", err)
	}
	rules, _ := store.ListRules(ctx, "", false)
	if len(rules) != 1 {
		t.Fatalf("应只有一条止盈止损规则，实际 %d", len(rules))
	}

	if err := engine.RemoveRule(ctx, lotPriceRuleID(lot.ID)); err != nil {
		t.Fatalf("删除批次托管规则应成功，实际 %v", err)
	}
	if rules, _ := store.ListRules(ctx, "", false); len(rules) != 0 {
		t.Fatalf("删除后不应留下规则，实际 %d 条", len(rules))
	}
	updated, ok, err := store.GetLot(ctx, lot.ID)
	if err != nil || !ok {
		t.Fatalf("批次应保留：ok=%v err=%v", ok, err)
	}
	if !updated.Detached || updated.Enabled {
		t.Fatalf("批次应标记为退出监控：detached=%v enabled=%v", updated.Detached, updated.Enabled)
	}
	// 再跑一次派生逻辑也不能把规则生回来。
	if err := engine.ensureLotRules(ctx, updated); err != nil {
		t.Fatalf("重新派生应静默跳过: %v", err)
	}
	if rules, _ := store.ListRules(ctx, "", false); len(rules) != 0 {
		t.Fatalf("退出监控后不应重新生成规则，实际 %d 条", len(rules))
	}
}

// 删除规则后再次同步持仓：只刷新数量成本，不把托管状态和规则生回来。
func TestSyncPositionsKeepsStoppedLotDetached(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	engine := NewEngine(EngineConfig{Store: store, Portfolio: fakePositionPortfolio{}})
	if _, err := engine.SyncPositions(ctx); err != nil {
		t.Fatalf("同步持仓失败: %v", err)
	}
	id := positionLotID("paper-main", "600000")
	if rules, _ := store.ListRules(ctx, "", false); len(rules) != 1 {
		t.Fatalf("同步后应派生一条规则，实际 %d", len(rules))
	}
	if err := engine.RemoveRule(ctx, lotPriceRuleID(id)); err != nil {
		t.Fatalf("删除规则失败: %v", err)
	}
	if _, err := engine.SyncPositions(ctx); err != nil {
		t.Fatalf("二次同步失败: %v", err)
	}
	lot, ok, err := store.GetLot(ctx, id)
	if err != nil || !ok {
		t.Fatalf("批次应存在：ok=%v err=%v", ok, err)
	}
	if !lot.Detached || lot.Enabled {
		t.Fatalf("同步不应恢复托管：detached=%v enabled=%v", lot.Detached, lot.Enabled)
	}
	if lot.Quantity != 100 || lot.CostPrice != 10 {
		t.Fatalf("同步应继续刷新持仓事实：数量 %d 成本 %v", lot.Quantity, lot.CostPrice)
	}
	if rules, _ := store.ListRules(ctx, "", false); len(rules) != 0 {
		t.Fatalf("同步后不应复活规则，实际 %d 条", len(rules))
	}
}

// 批次托管规则的启停走批次 ID（规则 ID 形如 lot:<批次ID>:price，传错会报批次不存在）。
func TestToggleLotRuleUpdatesLot(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	engine := NewEngine(EngineConfig{Store: store})
	lot := Lot{
		ID: positionLotID("paper-main", "600000"), Symbol: "600000", Name: "浦发银行",
		Quantity: 100, CostPrice: 10, StopPct: 8,
		Source: SourcePosition, PositionAccount: "paper-main", Enabled: true,
	}
	if err := store.UpsertLot(ctx, lot); err != nil {
		t.Fatalf("保存批次失败: %v", err)
	}
	if err := engine.ensureLotRules(ctx, lot); err != nil {
		t.Fatalf("派生规则失败: %v", err)
	}
	if err := engine.ToggleRule(ctx, lotPriceRuleID(lot.ID), false); err != nil {
		t.Fatalf("停用批次托管规则应成功，实际 %v", err)
	}
	updated, _, _ := store.GetLot(ctx, lot.ID)
	if updated.Enabled {
		t.Fatal("停用后批次应同步为 disabled")
	}
	if rules, _ := store.ListRules(ctx, "", false); len(rules) != 1 || rules[0].Enabled {
		t.Fatalf("规则应停用：%+v", rules)
	}
}

func TestLotStatusProfitHitWithoutStopLoss(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	quotes := &reliabilityQuotes{rows: []foundation.Quote{{Symbol: "600519", Price: 120}}}
	engine := NewEngine(EngineConfig{Store: store, Realtime: quotes})

	_, err := engine.SaveLot(ctx, Lot{
		ID: "lot_profit_only", Symbol: "600519", Name: "贵州茅台",
		Quantity: 100, CostPrice: 100, TargetPct: 15, StopPct: 0,
		Source: SourceManual, Enabled: true,
	})
	if err != nil {
		t.Fatalf("SaveLot failed: %v", err)
	}
	views, err := engine.Lots(ctx, "")
	if err != nil {
		t.Fatalf("Lots failed: %v", err)
	}
	if len(views) != 1 {
		t.Fatalf("expected 1 lot view, got %d", len(views))
	}
	if views[0].Status != "profit_hit" {
		t.Fatalf("expected status profit_hit when StopPct==0, got %q (price=%.2f target=%.2f)", views[0].Status, views[0].Price, views[0].TargetPrice)
	}
}

func TestDetachLotRebuildsManagedRulesForManualLot(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	engine := NewEngine(EngineConfig{Store: store})
	lot := Lot{
		ID: positionLotID("paper-main", "600000"), Symbol: "600000", Name: "浦发银行",
		Quantity: 100, CostPrice: 10, TargetPct: 20, StopPct: 8, RemindDate: "2026-12-31",
		Source: SourcePosition, PositionAccount: "paper-main", Enabled: true,
	}
	if err := store.UpsertLot(ctx, lot); err != nil {
		t.Fatalf("UpsertLot failed: %v", err)
	}
	if err := engine.ensureLotRules(ctx, lot); err != nil {
		t.Fatalf("ensureLotRules failed: %v", err)
	}

	detached, err := engine.DetachLot(ctx, lot.ID)
	if err != nil {
		t.Fatalf("DetachLot failed: %v", err)
	}
	if detached.Source != SourceManual || !detached.Enabled {
		t.Fatalf("unexpected detached lot: %+v", detached)
	}
	rules, err := store.ListRules(ctx, "", false)
	if err != nil {
		t.Fatalf("ListRules failed: %v", err)
	}
	found := map[string]bool{}
	for _, r := range rules {
		found[r.ID] = true
		if r.LotID == lot.ID {
			t.Fatalf("old position lot rule survived detach: %s", r.ID)
		}
	}
	if !found[lotPriceRuleID(detached.ID)] || !found[lotDateRuleID(detached.ID)] {
		t.Fatalf("detached manual lot missing rebuilt managed rules: got %v", found)
	}
}

func TestMonitorStatePrefixDeletesIgnoreLikeWildcards(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	insertState := func(key string) {
		t.Helper()
		if _, err := store.db.ExecContext(ctx, `INSERT INTO monitor_state (state_key,armed,last_value,last_fired_at,last_fired_date,cooldown_until,updated_at) VALUES (?,1,0,'','','','')`, key); err != nil {
			t.Fatalf("insert monitor_state(%s): %v", key, err)
		}
	}
	assertExists := func(key string, want bool) {
		t.Helper()
		var count int
		if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM monitor_state WHERE state_key=?`, key).Scan(&count); err != nil {
			t.Fatalf("query monitor_state(%s): %v", key, err)
		}
		if (count > 0) != want {
			t.Fatalf("state %q exists=%v, want %v", key, count > 0, want)
		}
	}

	// DeleteRule must not treat "_" as a LIKE single-char wildcard.
	insertState("rule_a|600000")
	insertState("ruleXa|600000")
	if err := store.DeleteRule(ctx, "rule_a"); err != nil {
		t.Fatal(err)
	}
	assertExists("rule_a|600000", false)
	assertExists("ruleXa|600000", true)

	// ResetState must not treat "_" as a LIKE single-char wildcard.
	insertState("rule_b|600000")
	insertState("ruleXb|600000")
	if err := store.ResetState(ctx, "rule_b"); err != nil {
		t.Fatal(err)
	}
	assertExists("rule_b|600000", false)
	assertExists("ruleXb|600000", true)

	// DeleteLot must clear exact lot and lot-rule prefixes without affecting wildcard siblings.
	insertState("lot:lot_1|600000")
	insertState("lot:lot_1:price|600000")
	insertState("lot:lot_1:date|600000")
	insertState("lot:lotX1|600000")
	insertState("lot:lotX1:price|600000")
	if err := store.DeleteLot(ctx, "lot_1"); err != nil {
		t.Fatal(err)
	}
	assertExists("lot:lot_1|600000", false)
	assertExists("lot:lot_1:price|600000", false)
	assertExists("lot:lot_1:date|600000", false)
	assertExists("lot:lotX1|600000", true)
	assertExists("lot:lotX1:price|600000", true)
}
