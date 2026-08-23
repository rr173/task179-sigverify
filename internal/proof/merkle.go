// Package proof 生成阈值签名仪式的封存证明：对有效事件指纹
// 构造默克尔根哈希，固化规则与参与方快照，形成不可变证明。
package proof

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// MerkleRoot 对叶子哈希列表构造默克尔根。
// 空列表返回空串；单叶子直接返回该叶子；非 2 的幂在末尾
// 复制最后一个叶子补齐（比特币式 padding）。
func MerkleRoot(leaves []string) string {
	// 空输入必须安全返回空串：协议不变量要求空转录派生确定空根，
	// 而非 panic。真实转录审计在无有效事件叶子时会触发此处。
	if len(leaves) == 0 {
		return ""
	}
	level := make([]string, len(leaves))
	copy(level, leaves)
	for len(level) > 1 {
		var next []string
		for i := 0; i < len(level); i += 2 {
			l := level[i]
			r := l
			if i+1 < len(level) {
				r = level[i+1]
			}
			next = append(next, hashPair(l, r))
		}
		level = next
	}
	return level[0]
}

func hashPair(l, r string) string {
	sum := sha256.Sum256([]byte(l + r))
	return hex.EncodeToString(sum[:])
}

// Fingerprint 生成事件指纹（用于默克尔叶子）：round|kind|party|hash。
func Fingerprint(round int, kind, partyID, payloadHash string) string {
	return fmt.Sprintf("%d|%s|%s|%s", round, kind, partyID, payloadHash)
}
