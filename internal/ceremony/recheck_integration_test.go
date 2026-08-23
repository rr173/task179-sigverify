package ceremony_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"path/filepath"
	"testing"

	"task179-sigverify/internal/model"
	"task179-sigverify/internal/service"
	"task179-sigverify/internal/store"
	"task179-sigverify/internal/verify"
)

func TestLateRecheckRequiresSealedCeremony(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "recheck.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app := service.New(st)
	ctx := context.Background()
	rule, err := app.CreateRule(ctx, "recheck", "state boundary", 1, 1, []model.RoundSpec{{Number: 1, MinConfirm: 1, Kinds: []string{"COMMIT"}}})
	if err != nil {
		t.Fatal(err)
	}
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	party, err := app.RegisterParty(ctx, rule.ID, "auditor", hex.EncodeToString(pub))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.ConfirmParty(ctx, party.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.ActivateRule(ctx, rule.ID); err != nil {
		t.Fatal(err)
	}
	cer, err := app.CreateCeremony(ctx, rule.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = app.LateEventRecheck(ctx, cer.ID, "late evidence", []model.EventInput{{Round: 1, Kind: model.KindCommit, PartyID: party.ID, Payload: "late", Signature: "", PrevHash: ""}})
	if !errors.Is(err, model.ErrInvalidState) {
		t.Fatalf("recheck error=%v", err)
	}
}

// TestImportIdempotentRetransmit 验证重传场景：转录服务重试导入同一批签名事件时，
// 已保留的有效事件不被清空，相同负载哈希只保留一条记录。
func TestImportIdempotentRetransmit(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "retransmit.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app := service.New(st)
	ctx := context.Background()
	rule, err := app.CreateRule(ctx, "retransmit", "幂等重传", 2, 3, []model.RoundSpec{
		{Number: 1, MinConfirm: 2, Kinds: []string{string(model.KindCommit), string(model.KindConfirm)}},
		{Number: 2, MinConfirm: 2, Kinds: []string{string(model.KindShare), string(model.KindAggregate)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	mk := func() (string, ed25519.PrivateKey) {
		pub, pri, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			panic(err)
		}
		return hex.EncodeToString(pub), pri
	}
	aPub, aPri := mk()
	bPub, bPri := mk()
	cPub, _ := mk()
	var ids []string
	for _, kp := range []struct{ pub, name string }{{aPub, "alice"}, {bPub, "bob"}, {cPub, "carol"}} {
		p, err := app.RegisterParty(ctx, rule.ID, "party-"+kp.name, kp.pub)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
		if _, err := app.ConfirmParty(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := app.ActivateRule(ctx, rule.ID); err != nil {
		t.Fatal(err)
	}
	cer, err := app.CreateCeremony(ctx, rule.ID)
	if err != nil {
		t.Fatal(err)
	}

	pri := []ed25519.PrivateKey{aPri, bPri}
	build := func(round int, kind model.EventKind, partyIdx int, payload, prev string) model.EventInput {
		sig := ed25519.Sign(pri[partyIdx], []byte(payload))
		return model.EventInput{
			Round: round, Kind: kind, PartyID: ids[partyIdx],
			Payload: payload, Signature: hex.EncodeToString(sig), PrevHash: prev,
		}
	}
	var batch []model.EventInput
	lastHash := ""
	add := func(round int, kind model.EventKind, partyIdx int, payload string) {
		batch = append(batch, build(round, kind, partyIdx, payload, lastHash))
		lastHash = verify.HashPayload(payload)
	}
	add(1, model.KindCommit, 0, "round1-commit-alice")
	add(1, model.KindCommit, 1, "round1-commit-bob")
	add(1, model.KindConfirm, 0, "round1-confirm-alice")
	add(1, model.KindConfirm, 1, "round1-confirm-bob")
	add(2, model.KindShare, 0, "round2-share-alice")
	add(2, model.KindShare, 1, "round2-share-bob")
	add(2, model.KindAggregate, 0, "round2-aggregate-alice")
	add(2, model.KindAggregate, 1, "round2-aggregate-bob")

	// 首次导入：事件应被持久化并通过重放。
	res, err := app.ImportEvents(ctx, cer.ID, batch)
	if err != nil {
		t.Fatalf("首次导入: %v", err)
	}
	if res.ValidCount != 8 {
		t.Fatalf("首次导入有效事件应为 8，实际 %d（status=%s missing=%v）", res.ValidCount, res.Status, res.MissingRounds)
	}
	if res.Status != model.CeremonySealable {
		t.Fatalf("首次导入应可封存，实际 %s", res.Status)
	}
	firstEvents, err := app.ListEvents(ctx, cer.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(firstEvents) != 8 {
		t.Fatalf("首次导入后应保留 8 条事件，实际 %d（审计记录被清空）", len(firstEvents))
	}

	// 重传：重试导入完全相同的批次。
	res2, err := app.ImportEvents(ctx, cer.ID, batch)
	if err != nil {
		t.Fatalf("重传导入: %v", err)
	}
	if res2.ValidCount != 8 {
		t.Fatalf("重传后有效事件应保持 8，实际 %d", res2.ValidCount)
	}
	if res2.Status != model.CeremonySealable {
		t.Fatalf("重传后仪式状态应仍可封存，实际 %s", res2.Status)
	}
	afterEvents, err := app.ListEvents(ctx, cer.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(afterEvents) != 8 {
		t.Fatalf("重传后事件数应仍为 8（相同内容只保留一条），实际 %d", len(afterEvents))
	}
	// 确认没有重复行：每个 payload_hash 唯一。
	seen := map[string]bool{}
	for _, ev := range afterEvents {
		if seen[ev.PayloadHash] {
			t.Fatalf("出现重复 payload_hash %s", ev.PayloadHash)
		}
		seen[ev.PayloadHash] = true
		if ev.Status != model.EventValid {
			t.Fatalf("重传后事件 %s 应保持 valid，实际 %s", ev.ID, ev.Status)
		}
	}
}

