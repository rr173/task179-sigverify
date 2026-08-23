package proof
import "testing"
func TestBug09EmptyMerkleSafe(t *testing.T) {
    if got := MerkleRoot(nil); got != "" { t.Fatalf("empty root=%q", got) }
}
