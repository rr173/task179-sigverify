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
