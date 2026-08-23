package verify

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"testing"

	"task179-sigverify/internal/model"
)

func TestHashPayloadDeterministic(t *testing.T) {
	a := HashPayload("hello")
	b := HashPayload("hello")
	if a != b {
		t.Fatalf("哈希应确定: %s vs %s", a, b)
	}
	if len(a) != 64 {
		t.Fatalf("SHA-256 hex 长度应为 64，实际 %d", len(a))
	}
}

func TestVerifySignature(t *testing.T) {
	pub, pri, _ := ed25519.GenerateKey(rand.Reader)
	sig := ed25519.Sign(pri, []byte("payload-1"))
	pubHex := hex.EncodeToString(pub)
	sigHex := hex.EncodeToString(sig)

	if err := VerifySignature(pubHex, "payload-1", sigHex); err != nil {
		t.Fatalf("合法签名应通过: %v", err)
	}
	if err := VerifySignature(pubHex, "payload-2", sigHex); err == nil {
		t.Fatalf("篡改负载应失败")
	}
	// 非法公钥长度。
	if err := VerifySignature("abcd", "payload-1", sigHex); err == nil {
		t.Fatalf("非法公钥应失败")
	}
	// 非法签名长度。
	if err := VerifySignature(pubHex, "payload-1", "abcd"); err == nil {
		t.Fatalf("非法签名应失败")
	}
	// 短签名不得 panic，须返回可处理的校验失败错误。
	for _, badSig := range []string{"", "00", "01", hex.EncodeToString([]byte{0})} {
		if err := VerifySignature(pubHex, "payload-1", badSig); err == nil {
			t.Fatalf("短签名应失败: %q", badSig)
		}
	}
}

func TestVerifyChain(t *testing.T) {
	if err := VerifyChain("", "", true); err != nil {
		t.Fatalf("链首空 prev 应通过: %v", err)
	}
	if err := VerifyChain("abc", "", true); err == nil {
		t.Fatalf("链首非空 prev 应失败")
	}
	if err := VerifyChain("abc", "abc", false); err != nil {
		t.Fatalf("链中 prev 匹配应通过: %v", err)
	}
	if err := VerifyChain("abc", "def", false); err == nil {
		t.Fatalf("链中 prev 不匹配应失败")
	}
	if err := VerifyChain("", "abc", false); err == nil {
		t.Fatalf("非链首缺 prev 应失败")
	}
}

func TestVerifyChainIsErrChainBroken(t *testing.T) {
	err := VerifyChain("abc", "def", false)
	if err == nil || !errors.Is(err, model.ErrChainBroken) {
		t.Fatalf("应返回 ErrChainBroken，实际 %v", err)
	}
}
