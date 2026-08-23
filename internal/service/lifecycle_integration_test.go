package service

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"path/filepath"
	"testing"

	"task179-sigverify/internal/model"
	"task179-sigverify/internal/store"
	"task179-sigverify/internal/verify"
)

func TestRulePartyCeremonyLifecycle(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "lifecycle.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app := New(st)
	ctx := context.Background()
	rule, err := app.CreateRule(ctx, "integration", "lifecycle", 2, 2, []model.RoundSpec{{Number: 1, MinConfirm: 2, Kinds: []string{"COMMIT"}}})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		pub, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		p, err := app.RegisterParty(ctx, rule.ID, "party-"+string(rune('a'+i)), hex.EncodeToString(pub))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := app.ConfirmParty(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
	}
	active, err := app.ActivateRule(ctx, rule.ID)
	if err != nil {
		t.Fatal(err)
	}
	if active.Status != model.RuleActive {
		t.Fatalf("rule status=%s", active.Status)
	}
	cer, err := app.CreateCeremony(ctx, rule.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cer.Status != model.CeremonyCollecting || len(cer.PartyIDs) != 2 {
		t.Fatalf("ceremony=%+v", cer)
	}
}

// TestRevokedPartySubmissionInvalidatesCeremony 锁定修复：
// 已撤销参与方仍提交事件时，该事件必须被判为无效，且仪式
// 不能继续被视为有效（不可封存，进入 invalid 终态）。
func TestRevokedPartySubmissionInvalidatesCeremony(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "revoke.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app := New(st)
	ctx := context.Background()

	rule, err := app.CreateRule(ctx, "revoke-rule", "revoke lifecycle", 1, 1,
		[]model.RoundSpec{{Number: 1, MinConfirm: 1, Kinds: []string{"COMMIT"}}})
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p, err := app.RegisterParty(ctx, rule.ID, "auditor", hex.EncodeToString(pub))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.ConfirmParty(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.ActivateRule(ctx, rule.ID); err != nil {
		t.Fatal(err)
	}
	cer, err := app.CreateCeremony(ctx, rule.ID)
	if err != nil {
		t.Fatal(err)
	}

	// 撤销参与方：撤销后其事件一律无效。
	revoked, err := app.RevokeParty(ctx, p.ID)
	if err != nil {
		t.Fatalf("撤销参与方: %v", err)
	}
	if revoked.Status != model.PartyRevoked {
		t.Fatalf("撤销后状态应为 revoked，实际 %s", revoked.Status)
	}
	// 撤销应可被重新加载（Get 不再过滤 revoked）。
	reloaded, err := app.GetParty(ctx, p.ID)
	if err != nil {
		t.Fatalf("撤销后查询参与方应可查到: %v", err)
	}
	if reloaded.Status != model.PartyRevoked {
		t.Fatalf("重新加载状态应为 revoked，实际 %s", reloaded.Status)
	}

	// 被撤销参与方提交一个签名合法、链合法的事件。
	payload := "round1-commit-revoked"
	sig := ed25519.Sign(priv, []byte(payload))
	in := model.EventInput{
		Round:     1,
		Kind:      model.KindCommit,
		PartyID:   p.ID,
		Payload:   payload,
		Signature: hex.EncodeToString(sig),
		PrevHash:  "",
	}
	res, err := app.ImportEvents(ctx, cer.ID, []model.EventInput{in})
	if err != nil {
		t.Fatalf("导入撤销参与方事件: %v", err)
	}
	// 该事件必须被判为无效，仪式进入 invalid 终态。
	if res.Status != model.CeremonyInvalid {
		t.Fatalf("撤销参与方提交后仪式应为 invalid，实际 %s", res.Status)
	}

	// 事件本身标记为 invalid。
	events, err := app.ListEvents(ctx, cer.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Status != model.EventInvalid {
		t.Fatalf("事件应为 invalid，实际 %+v", events)
	}

	// 失效仪式不可封存。
	if _, err := app.Seal(ctx, cer.ID); err == nil {
		t.Fatalf("失效仪式不应可封存")
	}
	// 失效为终态，不可再导入事件。
	second := model.EventInput{
		Round:     1,
		Kind:      model.KindCommit,
		PartyID:   p.ID,
		Payload:   "round1-commit-revoked-2",
		Signature: hex.EncodeToString(ed25519.Sign(priv, []byte("round1-commit-revoked-2"))),
		PrevHash:  verify.HashPayload(payload),
	}
	if _, err := app.ImportEvents(ctx, cer.ID, []model.EventInput{second}); err == nil {
		t.Fatalf("终态仪式不应再接受导入")
	}
}
