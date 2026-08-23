package proof

import "testing"

func TestMerkleRootSingle(t *testing.T) {
	if got := MerkleRoot([]string{"abc"}); got == "" {
		t.Fatalf("单叶子应返回自身哈希")
	}
}

func TestMerkleRootStable(t *testing.T) {
	leaves := []string{"a", "b", "c", "d"}
	r1 := MerkleRoot(leaves)
	r2 := MerkleRoot(leaves)
	if r1 != r2 {
		t.Fatalf("同一输入根哈希应稳定")
	}
	if r1 == "" {
		t.Fatalf("根哈希不应为空")
	}
}

func TestMerkleRootOrderSensitive(t *testing.T) {
	r1 := MerkleRoot([]string{"a", "b"})
	r2 := MerkleRoot([]string{"b", "a"})
	if r1 == r2 {
		t.Fatalf("不同顺序根哈希应不同")
	}
}

func TestMerkleRootOddPadding(t *testing.T) {
	// 奇数叶子应通过末尾复制补齐，不 panic 且稳定。
	r1 := MerkleRoot([]string{"a", "b", "c"})
	r2 := MerkleRoot([]string{"a", "b", "c"})
	if r1 != r2 || r1 == "" {
		t.Fatalf("奇数叶子应稳定: %s", r1)
	}
}

func TestMerkleRootEmpty(t *testing.T) {
	if got := MerkleRoot(nil); got != "" {
		t.Fatalf("空输入应返回空串")
	}
}

func TestFingerprintFormat(t *testing.T) {
	f := Fingerprint(2, "SHARE", "pty-1", "hash-1")
	want := "2|SHARE|pty-1|hash-1"
	if f != want {
		t.Fatalf("指纹格式错误: %s", f)
	}
}
