package model

import "time"

// EventKind 转录事件类型。
type EventKind string

const (
	// KindCommit 承诺：参与方对随机 nonce 的承诺值。
	KindCommit EventKind = "COMMIT"
	// KindConfirm 确认：参与方确认收到前序承诺集合。
	KindConfirm EventKind = "CONFIRM"
	// KindShare 份额：参与方提交签名份额。
	KindShare EventKind = "SHARE"
	// KindAggregate 聚合：聚合者提交聚合证明。
	KindAggregate EventKind = "AGGREGATE"
)

// EventStatus 事件验证状态：待验证 → 有效/重复/冲突/无效。
type EventStatus string

const (
	// EventPending 待验证：已导入但尚未重放。
	EventPending EventStatus = "pending"
	// EventValid 有效：签名、链、轮次、资格全部通过。
	EventValid EventStatus = "valid"
	// EventDuplicate 重复：负载哈希与既有事件一致，幂等跳过。
	EventDuplicate EventStatus = "duplicate"
	// EventConflict 冲突：同一参与方同轮提交不同承诺，或轮次矛盾。
	EventConflict EventStatus = "conflict"
	// EventInvalid 无效：签名不匹配/链断裂/轮次倒退/参与方无资格。
	EventInvalid EventStatus = "invalid"
)

// TranscriptEvent 一次转录事件。导入时只记录原文与签名，
// 状态在重放（replay）阶段确定性推导并落库。
type TranscriptEvent struct {
	ID          string      `json:"id"`
	CeremonyID  string      `json:"ceremonyId"`
	Round       int         `json:"round"`
	Kind        EventKind   `json:"kind"`
	PartyID     string      `json:"partyId"`
	Payload     string      `json:"payload"`     // 事件原文（签名对象）
	PayloadHash string      `json:"payloadHash"` // SHA-256(payload)，幂等键
	Signature   string      `json:"signature"`   // 参与方 ed25519 签名，hex
	PrevHash    string      `json:"prevHash"`    // 链式引用：前序有效事件哈希
	Seq         int64       `json:"seq"`         // 全局导入序号（重放顺序）
	Status      EventStatus `json:"status"`
	Reason      string      `json:"reason,omitempty"`
	ReceivedAt  time.Time   `json:"receivedAt"`
}

// EventInput 是 API 导入的事件载荷（不含服务端派生字段）。
type EventInput struct {
	Round     int       `json:"round"`
	Kind      EventKind `json:"kind"`
	PartyID   string    `json:"partyId"`
	Payload   string    `json:"payload"`
	Signature string    `json:"signature"`
	PrevHash  string    `json:"prevHash"`
}
