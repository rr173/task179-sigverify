package verify
import (
    "crypto/ed25519"
    "crypto/rand"
    "encoding/hex"
    "testing"
)
func TestBug10ShortSignatureReturnsError(t *testing.T) {
    pub, _, err := ed25519.GenerateKey(rand.Reader); if err != nil { t.Fatal(err) }
    if err := VerifySignature(hex.EncodeToString(pub), "payload", "00"); err == nil { t.Fatal("short signature accepted") }
}
