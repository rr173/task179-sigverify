package model

import "time"

// PartyStatus 参与方资格状态：受邀 → 已确认 / 已退出 / 已撤销。
type PartyStatus string

const (
	// PartyInvited 受邀：已登记公钥但尚未确认参与。
	PartyInvited PartyStatus = "invited"
	// PartyConfirmed 已确认：正式参与本轮仪式，事件才被采纳。
	PartyConfirmed PartyStatus = "confirmed"
	// PartyExited 已退出：在仪式开始前主动退出。
	PartyExited PartyStatus = "exited"
	// PartyRevoked 已撤销：资格被审计员撤销，其后续事件一律无效。
	PartyRevoked PartyStatus = "revoked"
)

// Party 参与方：绑定唯一公钥，事件签名由该公钥验证。
type Party struct {
	ID        string      `json:"id"`
	RuleID    string      `json:"ruleId"`
	Name      string      `json:"name"`
	PublicKey string      `json:"publicKey"` // ed25519 公钥，hex 编码
	Status    PartyStatus `json:"status"`
	CreatedAt time.Time   `json:"createdAt"`
	UpdatedAt time.Time   `json:"updatedAt"`
}

// Eligible 判断该参与方当前是否有资格贡献事件。
// 仅已确认的参与方事件会被接纳为有效证据。
func (p *Party) Eligible() bool {
	return p.Status == PartyConfirmed
}
