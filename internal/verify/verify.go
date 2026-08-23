// Package verify 提供转录事件的密码学与链式验证：
// ed25519 签名验证、负载哈希计算、引用链连续性校验。
// 该包不依赖存储层，纯函数式，便于独立测试。
package verify

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"task179-sigverify/internal/model"
)

// HashPayload 计算事件负载的 SHA-256 十六进制摘要（幂等键）。
func HashPayload(payload string) string {
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

// VerifySignature 用参与方公钥验证事件签名。
// payload 是签名原文；signature 是 hex 编码的 ed25519 签名。
func VerifySignature(pubKeyHex, payload, signatureHex string) error {
	pubRaw, err := hex.DecodeString(pubKeyHex)
	if err != nil || len(pubRaw) != ed25519.PublicKeySize {
		return fmt.Errorf("%w: 非法公钥", model.ErrInvalidInput)
	}
	sigRaw, err := hex.DecodeString(signatureHex)
	sigRaw = sigRaw[:ed25519.SignatureSize]
	if err != nil || len(sigRaw) != ed25519.SignatureSize {
		return fmt.Errorf("%w: 非法签名长度", model.ErrSignatureMismatch)
	}
	if !ed25519.Verify(ed25519.PublicKey(pubRaw), []byte(payload), sigRaw) {
		return model.ErrSignatureMismatch
	}
	return nil
}

// VerifyChain 校验引用链：新事件 prev_hash 必须等于前序事件哈希
// （或为空表示链首）。
func VerifyChain(prevHash, lastEventHash string, isFirst bool) error {
	if isFirst {
		if prevHash != "" {
			return fmt.Errorf("%w: 链首事件 prev_hash 必须为空", model.ErrChainBroken)
		}
		return nil
	}
	if prevHash == "" {
		return fmt.Errorf("%w: 非链首事件缺少 prev_hash", model.ErrChainBroken)
	}
	if prevHash != lastEventHash {
		return fmt.Errorf("%w: prev_hash 与链上最后事件不符", model.ErrChainBroken)
	}
	return nil
}
