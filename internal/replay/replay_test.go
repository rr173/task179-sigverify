package replay_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"task179-sigverify/internal/model"
	"task179-sigverify/internal/replay"
	"task179-sigverify/internal/store"
	"task179-sigverify/internal/verify"
)

// staticResolver 实现 replay.PartyResolver，按内存快照返回参与方。
type staticResolver map[string]*model.Party

func (r staticResolver) PartyByID(_ context.Context, id string) (*model.Party, error) {
	p, ok := r[id]
	if !ok {
		return nil, model.ErrNotFound
	}
	return p, nil
}

// harness 装配真实存储 + 重放引擎，并写入规则、参与方、仪式实例。
type harness struct {
	st      *store.Store
	engine  *replay.Engine
	eventR  *store.EventRepo
	cerR    *store.CeremonyRepo
	rule    *model.CeremonyRule
	party   *model.Party
	pri     ed25519.PrivateKey
	ceremony *model.Ceremony
}

func newHarness(t *testing.T, minConfirm int) *harness {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "replay.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	rule := &model.CeremonyRule{
		ID:           "rule-test",
		Name:         "double-commit",
		Description:  "regression",
		Threshold:    minConfirm,
		TotalParties: minConfirm,
		Rounds: []model.RoundSpec{{
			Number:     1,
			MinConfirm: minConfirm,
			Kinds:      []string{string(model.KindCommit), string(model.KindConfirm)},
		}},
		Status:     model.RuleActive,
		CreatedAt:  time.Now(),
		ActivatedAt: ptrTime(time.Now()),
	}
	if err := store.NewRuleRepo().Create(context.Background(), st.DB(), rule); err != nil {
		t.Fatalf("create rule: %v", err)
	}

	pub, pri, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gen key: %v", err)
	}
	party := &model.Party{
		ID:        "pty-1",
		RuleID:    rule.ID,
		Name:      "party-1",
		PublicKey: hex.EncodeToString(pub),
		Status:    model.PartyConfirmed,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if err := store.NewPartyRepo().Create(context.Background(), st.DB(), party); err != nil {
		t.Fatalf("create party: %v", err)
	}

	ceremony := &model.Ceremony{
		ID:        "cer-test",
		RuleID:    rule.ID,
		RuleName:  rule.Name,
		Threshold: rule.Threshold,
		Status:    model.CeremonyCollecting,
		MaxRound:  rule.MaxRound(),
		PartyIDs:  []string{party.ID},
		CreatedAt: time.Now(),
	}
	if err := store.NewCeremonyRepo().Create(context.Background(), st.DB(), ceremony); err != nil {
		t.Fatalf("create ceremony: %v", err)
	}

	eventR := store.NewEventRepo()
	cerR := store.NewCeremonyRepo()
	engine := replay.NewEngine(st, eventR, cerR, staticResolver{party.ID: party})
	return &harness{st: st, engine: engine, eventR: eventR, cerR: cerR, rule: rule, party: party, pri: pri, ceremony: ceremony}
}

func (h *harness) commit(seq int64, payload, prev string) *model.TranscriptEvent {
	sig := ed25519.Sign(h.pri, []byte(payload))
	return &model.TranscriptEvent{
		ID:          fmt.Sprintf("evt-%d", seq),
		CeremonyID:  h.ceremony.ID,
		Round:       1,
		Kind:        model.KindCommit,
		PartyID:     h.party.ID,
		Payload:     payload,
		PayloadHash: verify.HashPayload(payload),
		Signature:   hex.EncodeToString(sig),
		PrevHash:    prev,
		Seq:         seq,
		Status:      model.EventPending,
		ReceivedAt:  time.Now(),
	}
}

func (h *harness) insert(t *testing.T, ev *model.TranscriptEvent) {
	t.Helper()
	if err := h.eventR.Create(context.Background(), h.st.DB(), ev); err != nil {
		t.Fatalf("insert event %s: %v", ev.ID, err)
	}
}

// TestDoubleCommitMarksConflictAndInvalidates 验证：同一参与方同轮提交两份
// 不同承诺时，第二份被标记为 conflict，仪式被判为失效，且冲突证据可追溯。
func TestDoubleCommitMarksConflictAndInvalidates(t *testing.T) {
	h := newHarness(t, 1)

	first := h.commit(1, "alice-commit-A", "")
	second := h.commit(2, "alice-commit-B", verify.HashPayload(first.Payload))
	h.insert(t, first)
	h.insert(t, second)

	res, err := h.engine.Replay(context.Background(), h.ceremony.ID)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if res.Status != model.CeremonyInvalid {
		t.Fatalf("双重提交应使仪式失效，实际 %s（reason=%s）", res.Status, res.InvalidReason)
	}

	// 第二份承诺应为 conflict；首份仍为 valid。
	events, err := h.eventR.ListByCeremony(context.Background(), h.st.DB(), h.ceremony.ID)
	if err != nil {
		t.Fatalf("list events: %v", err)
	}
	got := map[string]model.EventStatus{}
	for _, ev := range events {
		got[ev.ID] = ev.Status
	}
	if got[second.ID] != model.EventConflict {
		t.Fatalf("第二份承诺应标记 conflict，实际 %s", got[second.ID])
	}
	if got[first.ID] != model.EventValid {
		t.Fatalf("首份承诺应保持 valid，实际 %s", got[first.ID])
	}

	// 冲突证据可追溯：1 组、2 个事件、2 个不同哈希。
	report, err := h.engine.Conflicts(context.Background(), h.ceremony.ID)
	if err != nil {
		t.Fatalf("conflicts: %v", err)
	}
	if len(report.Conflicts) != 1 {
		t.Fatalf("应有 1 组冲突，实际 %d", len(report.Conflicts))
	}
	c := report.Conflicts[0]
	if c.Round != 1 || c.PartyID != h.party.ID {
		t.Fatalf("冲突定位错位: %+v", c)
	}
	if len(c.Hashes) != 2 || len(c.EventIDs) != 2 {
		t.Fatalf("冲突组应含 2 哈希/2 事件，实际 hashes=%d events=%d", len(c.Hashes), len(c.EventIDs))
	}
}

// TestDoubleCommitBlocksSeal 验证：双重提交导致的失效仪式不可封存，
// 从而阻止继续使用该仪式的结果。
func TestDoubleCommitBlocksSeal(t *testing.T) {
	h := newHarness(t, 1)

	first := h.commit(1, "seal-block-A", "")
	second := h.commit(2, "seal-block-B", verify.HashPayload(first.Payload))
	h.insert(t, first)
	h.insert(t, second)

	if _, err := h.engine.Replay(context.Background(), h.ceremony.ID); err != nil {
		t.Fatalf("replay: %v", err)
	}

	// 失效仪式不可封存：proof.Seal 仅在 sealable 状态下封存。
	// 这里通过仪式状态间接断言封存前置条件不可达。
	cer, err := h.cerR.Get(context.Background(), h.st.DB(), h.ceremony.ID)
	if err != nil {
		t.Fatalf("get ceremony: %v", err)
	}
	if cer.Status != model.CeremonyInvalid {
		t.Fatalf("仪式应处于 invalid 终态，实际 %s", cer.Status)
	}
	if !cer.Terminal() {
		t.Fatalf("失效仪式应为终态，Terminal()=false")
	}
}

// TestSamePartyDifferentRoundNotConflict 验证：同一参与方在不同轮次提交
// 不同承诺不构成双重提交——只有“同参与方同轮次”才冲突。
func TestSamePartyDifferentRoundNotConflict(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "multiround.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	rule := &model.CeremonyRule{
		ID:           "rule-multi",
		Name:         "multi-round",
		Threshold:    1,
		TotalParties: 1,
		Rounds: []model.RoundSpec{
			{Number: 1, MinConfirm: 1, Kinds: []string{string(model.KindCommit)}},
			{Number: 2, MinConfirm: 1, Kinds: []string{string(model.KindShare)}},
		},
		Status:     model.RuleActive,
		CreatedAt:  time.Now(),
		ActivatedAt: ptrTime(time.Now()),
	}
	if err := store.NewRuleRepo().Create(context.Background(), st.DB(), rule); err != nil {
		t.Fatalf("create rule: %v", err)
	}
	pub, pri, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gen key: %v", err)
	}
	party := &model.Party{
		ID:        "pty-m",
		RuleID:    rule.ID,
		Name:      "party-m",
		PublicKey: hex.EncodeToString(pub),
		Status:    model.PartyConfirmed,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if err := store.NewPartyRepo().Create(context.Background(), st.DB(), party); err != nil {
		t.Fatalf("create party: %v", err)
	}
	ceremony := &model.Ceremony{
		ID:        "cer-multi",
		RuleID:    rule.ID,
		RuleName:  rule.Name,
		Threshold: rule.Threshold,
		Status:    model.CeremonyCollecting,
		MaxRound:  rule.MaxRound(),
		PartyIDs:  []string{party.ID},
		CreatedAt: time.Now(),
	}
	if err := store.NewCeremonyRepo().Create(context.Background(), st.DB(), ceremony); err != nil {
		t.Fatalf("create ceremony: %v", err)
	}
	eventR := store.NewEventRepo()
	engine := replay.NewEngine(st, eventR, store.NewCeremonyRepo(), staticResolver{party.ID: party})

	mk := func(id string, round int, kind model.EventKind, payload, prev string, seq int64) *model.TranscriptEvent {
		return &model.TranscriptEvent{
			ID: id, CeremonyID: ceremony.ID, Round: round, Kind: kind, PartyID: party.ID,
			Payload: payload, PayloadHash: verify.HashPayload(payload),
			Signature:  hex.EncodeToString(ed25519.Sign(pri, []byte(payload))),
			PrevHash:   prev, Seq: seq, Status: model.EventPending, ReceivedAt: time.Now(),
		}
	}
	commit1 := mk("evt-1", 1, model.KindCommit, "round1-commit", "", 1)
	share2 := mk("evt-2", 2, model.KindShare, "round2-share", commit1.PayloadHash, 2)
	if err := eventR.Create(context.Background(), st.DB(), commit1); err != nil {
		t.Fatalf("insert commit: %v", err)
	}
	if err := eventR.Create(context.Background(), st.DB(), share2); err != nil {
		t.Fatalf("insert share: %v", err)
	}

	res, err := engine.Replay(context.Background(), ceremony.ID)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if res.Status != model.CeremonySealable {
		t.Fatalf("跨轮不同内容不应冲突，应可封存，实际 %s（缺失 %v）", res.Status, res.MissingRounds)
	}
	report, err := engine.Conflicts(context.Background(), ceremony.ID)
	if err != nil {
		t.Fatalf("conflicts: %v", err)
	}
	if len(report.Conflicts) != 0 {
		t.Fatalf("跨轮提交不应产生冲突组，实际 %d", len(report.Conflicts))
	}
}

// TestOrderedReplayPreservesChain 验证：事件按导入序号升序重放，
// 引用链连续可成链、仪式可达 sealable——防止排序倒退导致全链断裂。
func TestOrderedReplayPreservesChain(t *testing.T) {
	h := newHarness(t, 1)

	var prev string
	for i, payload := range []string{"round1-commit-A", "round1-confirm-A"} {
		ev := &model.TranscriptEvent{
			ID:          fmt.Sprintf("evt-%d", i+1),
			CeremonyID:  h.ceremony.ID,
			Round:       1,
			Kind:        model.KindCommit,
			PartyID:     h.party.ID,
			Payload:     payload,
			PayloadHash: verify.HashPayload(payload),
			Signature:   hex.EncodeToString(ed25519.Sign(h.pri, []byte(payload))),
			PrevHash:    prev,
			Seq:         int64(i + 1),
			Status:      model.EventPending,
			ReceivedAt:  time.Now(),
		}
		if i == 1 {
			ev.Kind = model.KindConfirm
		}
		h.insert(t, ev)
		prev = ev.PayloadHash
	}

	res, err := h.engine.Replay(context.Background(), h.ceremony.ID)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if res.ValidCount != 2 {
		t.Fatalf("链式引用应让两事件均有效，实际有效数 %d", res.ValidCount)
	}
	if res.Status != model.CeremonySealable {
		t.Fatalf("门限满足应可封存，实际 %s（缺失 %v）", res.Status, res.MissingRounds)
	}
}

func ptrTime(t time.Time) *time.Time { return &t }
