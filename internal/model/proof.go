package model

import "time"

// ProofStatus 封存证明状态：仅存在 generated 终态（不可变）。
type ProofStatus string

const (
	// ProofGenerated 已生成：封存完成后的只读证明。
	ProofGenerated ProofStatus = "generated"
)

// SealedProof 阈值签名仪式的封存证明。不可变：绑定规则与
// 参与方快照、门限、事件指纹与根哈希，供后续引用核验。
type SealedProof struct {
	ID             string      `json:"id"`
	CeremonyID     string      `json:"ceremonyId"`
	RuleID         string      `json:"ruleId"`
	RuleName       string      `json:"ruleName"`
	Threshold      int         `json:"threshold"`
	TotalParties   int         `json:"totalParties"`
	RoundCount     int         `json:"roundCount"`
	EventCount     int         `json:"eventCount"`
	ValidEventIDs  []string    `json:"validEventIds"` // 参与证明的有效事件指纹
	RootHash       string      `json:"rootHash"`      // 事件指纹默克尔根
	PartySnapshot  []string    `json:"partySnapshot"` // 参与方公钥指纹快照
	RuleSnapshot   string      `json:"ruleSnapshot"`  // 规则参数摘要
	Status         ProofStatus `json:"status"`
	CreatedAt      time.Time   `json:"createdAt"`
}

// RecheckBatch 封存后的迟到事件复核批次：只记录与重放，
// 不修改原封存证明（审计语义）。
type RecheckBatch struct {
	ID          string    `json:"id"`
	CeremonyID  string    `json:"ceremonyId"`
	Reason      string    `json:"reason"`
	EventCount  int       `json:"eventCount"`
	AllValid    bool      `json:"allValid"`
	CreatedAt   time.Time `json:"createdAt"`
}
