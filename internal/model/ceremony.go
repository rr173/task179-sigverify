package model

import "time"

// CeremonyStatus 仪式实例状态机。
//
//	收集中 → 待补充 → 可封存 → 已封存
//	   ↓        ↑
//	失效（存在无效/冲突证据，不可恢复）
type CeremonyStatus string

const (
	// CeremonyCollecting 收集中：正在导入事件，尚未重放。
	CeremonyCollecting CeremonyStatus = "collecting"
	// CeremonyPendingSupplement 待补充：重放后门限未满足，需补事件。
	CeremonyPendingSupplement CeremonyStatus = "pending_supplement"
	// CeremonySealable 可封存：所有轮次有效确认达门限，可生成证明。
	CeremonySealable CeremonyStatus = "sealable"
	// CeremonyInvalid 失效：存在无效/冲突事件，证明不可形成。
	CeremonyInvalid CeremonyStatus = "invalid"
	// CeremonySealed 已封存：证明已生成，只读；迟到事件仅入复核批次。
	CeremonySealed CeremonyStatus = "sealed"
)

// Ceremony 一次阈值签名仪式实例。绑定规则 ID 与参与方快照集合。
type Ceremony struct {
	ID             string         `json:"id"`
	RuleID         string         `json:"ruleId"`
	RuleName       string         `json:"ruleName"`
	Threshold      int            `json:"threshold"`
	Status         CeremonyStatus `json:"status"`
	MaxRound       int            `json:"maxRound"`
	PartyIDs       []string       `json:"partyIds"` // 已确认参与方 ID 快照
	LastEventHash  string         `json:"lastEventHash"`
	CreatedAt      time.Time      `json:"createdAt"`
	LastReplayAt   *time.Time     `json:"lastReplayAt,omitempty"`
	SealedAt       *time.Time     `json:"sealedAt,omitempty"`
	InvalidReason  string         `json:"invalidReason,omitempty"`
	MissingRounds  []int          `json:"missingRounds,omitempty"`
}

// CanImport 判断是否还能导入事件（封存后仅允许迟到事件→复核批次）。
func (c *Ceremony) CanImport() bool {
	return c.Status == CeremonyCollecting ||
		c.Status == CeremonyPendingSupplement ||
		c.Status == CeremonySealable
}

// Terminal 判断实例是否进入终态（失效/已封存不可再变）。
func (c *Ceremony) Terminal() bool {
	return c.Status == CeremonyInvalid || c.Status == CeremonySealed
}
