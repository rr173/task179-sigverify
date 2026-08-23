package model

import (
	"time"
)

// RuleStatus 仪式规则状态机：草案 → 已激活 → 已替代。
type RuleStatus string

const (
	// RuleDraft 草案：可编辑参数，不可被仪式实例引用。
	RuleDraft RuleStatus = "draft"
	// RuleActive 已激活：可创建仪式实例。
	RuleActive RuleStatus = "active"
	// RuleSuperseded 已替代：冻结，禁止新建仪式实例。
	RuleSuperseded RuleStatus = "superseded"
)

// RoundSpec 声明一轮转录需要的最小确认数与允许的事件类型集合。
type RoundSpec struct {
	Number     int      `json:"number"`
	MinConfirm int      `json:"minConfirm"` // 本轮至少需要多少个参与方的有效确认
	Kinds      []string `json:"kinds"`      // 本轮允许的事件类型，如 ["COMMIT","CONFIRM"]
}

// CeremonyRule 一次阈值签名仪式的规则模板。激活后参数不可变，
// 后续修订通过创建新规则替代旧规则（快照语义）。
type CeremonyRule struct {
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	Description  string      `json:"description"`
	Threshold    int         `json:"threshold"`    // 门限 t：参与集合的最小规模
	TotalParties int         `json:"totalParties"` // 期望参与方规模 n
	Rounds       []RoundSpec `json:"rounds"`
	Status       RuleStatus  `json:"status"`
	CreatedAt    time.Time   `json:"createdAt"`
	ActivatedAt  *time.Time  `json:"activatedAt,omitempty"`
	SupersededAt *time.Time  `json:"supersededAt,omitempty"`
}

// CanHostCeremony 判断规则当前是否允许承载新仪式实例。
func (r *CeremonyRule) CanHostCeremony() bool {
	return r.Status == RuleActive && len(r.Rounds) > 0
}

// MaxRound 返回规则定义的最大轮次号。
func (r *CeremonyRule) MaxRound() int {
	max := 0
	for _, rd := range r.Rounds {
		if rd.Number > max {
			max = rd.Number
		}
	}
	return max
}

// Round 按轮次号查找轮次定义；不存在返回 ok=false。
func (r *CeremonyRule) Round(num int) (RoundSpec, bool) {
	for _, rd := range r.Rounds {
		if rd.Number == num {
			return rd, true
		}
	}
	return RoundSpec{}, false
}

// KindAllowed 判断某事件类型是否允许出现在该轮次。
func (rd RoundSpec) KindAllowed(kind string) bool {
	for _, k := range rd.Kinds {
		if k == kind {
			return true
		}
	}
	return false
}
