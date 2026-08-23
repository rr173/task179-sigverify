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
func TestBug01ActivationThreshold(t *testing.T) {
    st, err := store.Open(filepath.Join(t.TempDir(), "threshold.db")); if err != nil { t.Fatal(err) }; defer st.Close()
    app := New(st); ctx := context.Background()
    rule, err := app.CreateRule(ctx, "threshold", "boundary", 2, 2, []model.RoundSpec{{Number: 1, MinConfirm: 2, Kinds: []string{"COMMIT"}}}); if err != nil { t.Fatal(err) }
    pub, _, err := ed25519.GenerateKey(rand.Reader); if err != nil { t.Fatal(err) }
    p, err := app.RegisterParty(ctx, rule.ID, "only", hex.EncodeToString(pub)); if err != nil { t.Fatal(err) }
    if _, err := app.ConfirmParty(ctx, p.ID); err != nil { t.Fatal(err) }
    if _, err := app.ActivateRule(ctx, rule.ID); err == nil { t.Fatal("rule activated below threshold") }
}
