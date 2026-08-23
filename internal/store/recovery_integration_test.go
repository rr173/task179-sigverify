package store_test

import (
	"context"
	"path/filepath"
	"testing"

	"task179-sigverify/internal/model"
	"task179-sigverify/internal/service"
	"task179-sigverify/internal/store"
)

func TestRulePersistsAcrossReopen(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "recovery.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	app := service.New(st)
	want, err := app.CreateRule(ctx, "persisted", "reopen", 1, 1, []model.RoundSpec{{Number: 1, MinConfirm: 1, Kinds: []string{"COMMIT"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := service.New(reopened).GetRule(ctx, want.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != want.ID || got.Name != "persisted" || got.Status != model.RuleDraft {
		t.Fatalf("reopened rule=%+v", got)
	}
}
