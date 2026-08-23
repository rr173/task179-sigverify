package verify
import (
    "errors"
    "testing"
    "task179-sigverify/internal/model"
)
func TestBug04BrokenChainRejected(t *testing.T) {
    if err := VerifyChain("wrong", "expected", false); !errors.Is(err, model.ErrChainBroken) { t.Fatalf("chain error=%v", err) }
}
