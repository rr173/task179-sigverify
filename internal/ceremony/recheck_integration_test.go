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
