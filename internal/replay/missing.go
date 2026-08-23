package replay

import (
	"context"

	"task179-sigverify/internal/model"
)

// MissingItem 描述一个缺失项：某轮次有效确认数不足。
type MissingItem struct {
	Round       int `json:"round"`
	Need        int `json:"need"`
	Have        int `json:"have"`
	PartyNeeded []string `json:"partyNeeded,omitempty"` // 建议补交的参与方
}

// MissingReport 仪式缺失项报告。
type MissingReport struct {
	CeremonyID  string        `json:"ceremonyId"`
	Status      model.CeremonyStatus `json:"status"`
	Missing     []MissingItem `json:"missing"`
}

// Missing 计算仪式缺失项：轮次号、需要/已有确认数、缺口参与方。
// 仅在待补充/收集中状态有意义。
func (e *Engine) Missing(ctx context.Context, ceremonyID string) (*MissingReport, error) {
	cer, err := e.ceremonyR.Get(ctx, e.st.DB(), ceremonyID)
	if err != nil {
		return nil, err
	}
	events, err := e.eventR.ListByCeremony(ctx, e.st.DB(), ceremonyID)
	if err != nil {
		return nil, err
	}
	rule, err := e.loadRule(ctx, cer.RuleID)
	if err != nil {
		return nil, err
	}
	validByRound := map[int]map[string]bool{}
	for _, ev := range events {
		if ev.Status != model.EventValid {
			continue
		}
		if validByRound[ev.Round] == nil {
			validByRound[ev.Round] = map[string]bool{}
		}
		validByRound[ev.Round][ev.PartyID] = true
	}
	report := &MissingReport{CeremonyID: ceremonyID, Status: cer.Status}
	for _, rd := range rule.Rounds {
		have := len(validByRound[rd.Number])
		// 门限已满足（有效确认数达到 MinConfirm）即视为该轮不缺失，不再报告。
		if have >= rd.MinConfirm {
			continue
		}
		item := MissingItem{Round: rd.Number, Need: rd.MinConfirm, Have: have}
		for _, pid := range cer.PartyIDs {
			if !validByRound[rd.Number][pid] {
				item.PartyNeeded = append(item.PartyNeeded, pid)
			}
		}
		report.Missing = append(report.Missing, item)
	}
	return report, nil
}
