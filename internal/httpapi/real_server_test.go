package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"task179-sigverify/internal/service"
	"task179-sigverify/internal/store"
)

func TestRealServerRuleRoundTrip(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "server.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	ts := httptest.NewServer(New(service.New(st)).Handler())
	defer ts.Close()
	body := []byte(`{"name":"round-trip","description":"integration","threshold":1,"totalParties":1,"rounds":[{"number":1,"minConfirm":1,"kinds":["COMMIT"]}]}`)
	resp, err := http.Post(ts.URL+"/api/rules", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status=%d", resp.StatusCode)
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if created.ID == "" {
		t.Fatal("created rule id is empty")
	}

	list, err := http.Get(ts.URL + "/api/rules")
	if err != nil {
		t.Fatal(err)
	}
	defer list.Body.Close()
	if list.StatusCode != http.StatusOK {
		t.Fatalf("list status=%d", list.StatusCode)
	}
	var rules []struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(list.Body).Decode(&rules); err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 || rules[0].ID != created.ID {
		t.Fatalf("rules=%+v", rules)
	}
}
