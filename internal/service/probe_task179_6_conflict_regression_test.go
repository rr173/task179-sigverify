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
func fixture(t *testing.T, threshold, total int, rounds []model.RoundSpec, partyCount int) (*App, *store.Store, []*model.Party, []ed25519.PrivateKey) {
    t.Helper()
    st, err := store.Open(filepath.Join(t.TempDir(), "fixture.db")); if err != nil { t.Fatal(err) }
    app := New(st); ctx := context.Background()
    rule, err := app.CreateRule(ctx, "fixture", "integration", threshold, total, rounds); if err != nil { t.Fatal(err) }
    parties := make([]*model.Party, 0, partyCount); keys := make([]ed25519.PrivateKey, 0, partyCount)
    for i := 0; i < partyCount; i++ {
        pub, pri, err := ed25519.GenerateKey(rand.Reader); if err != nil { t.Fatal(err) }
        p, err := app.RegisterParty(ctx, rule.ID, "p-"+string(rune('0'+i)), hex.EncodeToString(pub)); if err != nil { t.Fatal(err) }
        if _, err := app.ConfirmParty(ctx, p.ID); err != nil { t.Fatal(err) }
        parties = append(parties, p); keys = append(keys, pri)
    }
    if _, err := app.ActivateRule(ctx, rule.ID); err != nil { t.Fatal(err) }
    cer, err := app.CreateCeremony(ctx, rule.ID); if err != nil { t.Fatal(err) }
    _ = cer
    return app, st, parties, keys
}

func eventInput(t *testing.T, key ed25519.PrivateKey, partyID, payload, prev string) model.EventInput {
    t.Helper()
    return model.EventInput{Round: 1, Kind: model.KindCommit, PartyID: partyID, Payload: payload, Signature: hex.EncodeToString(ed25519.Sign(key, []byte(payload))), PrevHash: prev}
}

func TestBug06DoubleCommitConflict(t *testing.T) {
    app, st, parties, keys := fixture(t, 1, 1, []model.RoundSpec{{Number: 1, MinConfirm: 1, Kinds: []string{"COMMIT"}}}, 1); defer st.Close(); ctx := context.Background()
    cer, _ := app.ListCeremonies(ctx)
    inputs := []model.EventInput{eventInput(t, keys[0], parties[0].ID, "commit-a", ""), eventInput(t, keys[0], parties[0].ID, "commit-b", "3aa706797b3b86d9984b8662f1e3def80cbcfb4ffb68123c89e0a0b2445de533")}
    res, err := app.ImportEvents(ctx, cer[0].ID, inputs); if err != nil { t.Fatal(err) }
    conflicts, err := app.Conflicts(ctx, cer[0].ID); if err != nil { t.Fatal(err) }
    if res.Status != model.CeremonyInvalid || len(conflicts.Conflicts) != 1 { t.Fatalf("status=%s conflicts=%+v", res.Status, conflicts.Conflicts) }
}
