package ceremony_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"path/filepath"
	"testing"

	"task179-sigverify/internal/model"
	"task179-sigverify/internal/service"
	"task179-sigverify/internal/store"
	"task179-sigverify/internal/verify"
)

// TestBrokenChainRejectsEvent 锁定引用链连续性：当事件 prev_hash
// 指向错误的上一条摘要（与链上最后有效事件哈希不符）时，重放必须
// 判定该事件无效并使仪式失效，而非把断开的记录链当作正常链路接受。
func TestBrokenChainRejectsEvent(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "chain.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app := service.New(st)
	ctx := context.Background()

	// 规则：t=1, n=1，两轮均允许 COMMIT（便于单参与方构造多事件链）。
	rule, err := app.CreateRule(ctx, "chain", "broken chain guard", 1, 1,
		[]model.RoundSpec{
			{Number: 1, MinConfirm: 1, Kinds: []string{string(model.KindCommit)}},
			{Number: 2, MinConfirm: 1, Kinds: []string{string(model.KindCommit)}},
		})
	if err != nil {
		t.Fatal(err)
	}
	pub, pri, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	party, err := app.RegisterParty(ctx, rule.ID, "party", hex.EncodeToString(pub))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.ConfirmParty(ctx, party.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.ActivateRule(ctx, rule.ID); err != nil {
		t.Fatal(err)
	}

	// 链首事件：prev_hash 为空。
	first := model.EventInput{
		Round:     1,
		Kind:      model.KindCommit,
		PartyID:   party.ID,
		Payload:   "first",
		Signature: hex.EncodeToString(ed25519.Sign(pri, []byte("first"))),
		PrevHash:  "",
	}
	firstHash := verify.HashPayload(first.Payload)

	// 断裂引用：第二个事件 prev_hash 指向不存在的摘要（与链上 first 哈希不符）。
	broken := model.EventInput{
		Round:     2,
		Kind:      model.KindCommit,
		PartyID:   party.ID,
		Payload:   "second-broken",
		Signature: hex.EncodeToString(ed25519.Sign(pri, []byte("second-broken"))),
		PrevHash:  firstHash + "deadbeef",
	}

	// 断链场景：仪式应进入失效状态。
	cerBroken, err := app.CreateCeremony(ctx, rule.ID)
	if err != nil {
		t.Fatal(err)
	}
	res, err := app.ImportEvents(ctx, cerBroken.ID, []model.EventInput{first, broken})
	if err != nil {
		t.Fatalf("导入断链事件不应返回错误: %v", err)
	}
	if res.Status != model.CeremonyInvalid {
		t.Fatalf("断链应使仪式失效，实际状态 %s", res.Status)
	}

	// 对照组：同一链首，第二个事件 prev_hash 正确衔接 → 仪式可封存。
	cerOK, err := app.CreateCeremony(ctx, rule.ID)
	if err != nil {
		t.Fatal(err)
	}
	secondOK := model.EventInput{
		Round:     2,
		Kind:      model.KindCommit,
		PartyID:   party.ID,
		Payload:   "second-ok",
		Signature: hex.EncodeToString(ed25519.Sign(pri, []byte("second-ok"))),
		PrevHash:  firstHash, // 正确衔接链首
	}
	resOK, err := app.ImportEvents(ctx, cerOK.ID, []model.EventInput{first, secondOK})
	if err != nil {
		t.Fatalf("导入合法链事件不应返回错误: %v", err)
	}
	if resOK.Status != model.CeremonySealable {
		t.Fatalf("合法链应可封存，实际状态 %s", resOK.Status)
	}
}
