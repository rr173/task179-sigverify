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
)

// newActiveRuleWithParty 建一条已激活规则（t=1, n=1）以便构造可创建仪式的前置状态。
func newActiveRuleWithParty(t *testing.T, app *service.App, ctx context.Context) *model.CeremonyRule {
	t.Helper()
	rule, err := app.CreateRule(ctx, "guard", "host eligibility", 1, 1, []model.RoundSpec{{Number: 1, MinConfirm: 1, Kinds: []string{"COMMIT"}}})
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
	return rule
}

// TestCreateCeremonyRejectsSupersededRule 被替代的规则只能保留历史，禁止承载新仪式。
func TestCreateCeremonyRejectsSupersededRule(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "guard-supersede.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app := service.New(st)
	ctx := context.Background()

	rule := newActiveRuleWithParty(t, app, ctx)

	// 替代后旧规则冻结：仅历史，不可再建仪式实例。
	if _, err := app.SupersedeRule(ctx, rule.ID); err != nil {
		t.Fatalf("替代规则: %v", err)
	}
	if _, err := app.CreateCeremony(ctx, rule.ID); !errors.Is(err, model.ErrInvalidState) {
		t.Fatalf("被替代规则创建仪式应拒绝(ErrInvalidState)，实际 err=%v", err)
	}
}

// TestCreateCeremonyRejectsDraftRule 草案规则未激活，同样不可承载仪式。
func TestCreateCeremonyRejectsDraftRule(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "guard-draft.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app := service.New(st)
	ctx := context.Background()

	rule, err := app.CreateRule(ctx, "guard", "host eligibility", 1, 1, []model.RoundSpec{{Number: 1, MinConfirm: 1, Kinds: []string{"COMMIT"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.CreateCeremony(ctx, rule.ID); !errors.Is(err, model.ErrInvalidState) {
		t.Fatalf("草案规则创建仪式应拒绝(ErrInvalidState)，实际 err=%v", err)
	}
}
