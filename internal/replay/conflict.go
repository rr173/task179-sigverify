package replay

import (
	"context"

	"task179-sigverify/internal/model"
)

// ConflictItem 描述一个冲突证据：同一参与方同一轮次的多个不同承诺。
type ConflictItem struct {
	Round    int      `json:"round"`
	PartyID  string   `json:"partyId"`
	Hashes   []string `json:"hashes"` // 冲突的负载哈希
	EventIDs []string `json:"eventIds"`
}

// ConflictsReport 冲突证据报告。
type ConflictsReport struct {
	CeremonyID string         `json:"ceremonyId"`
	Conflicts  []ConflictItem `json:"conflicts"`
}

// Conflicts 定位仪式内的全部双重提交冲突。
func (e *Engine) Conflicts(ctx context.Context, ceremonyID string) (*ConflictsReport, error) {
	if _, err := e.ceremonyR.Get(ctx, e.st.DB(), ceremonyID); err != nil {
		return nil, err
	}
	events, err := e.eventR.ListByCeremony(ctx, e.st.DB(), ceremonyID)
	if err != nil {
		return nil, err
	}
	byKey := map[string]*ConflictItem{} // round|partyID
	order := []string{}
	for _, ev := range events {
		if ev.Kind != model.KindCommit {
			continue
		}
		if ev.Status != model.EventValid && ev.Status != model.EventConflict {
			continue
		}
		key := itoa(ev.Round) + "|" + ev.PartyID
		item, ok := byKey[key]
		if !ok {
			item = &ConflictItem{Round: ev.Round, PartyID: ev.PartyID}
			byKey[key] = item
			order = append(order, key)
		}
		item.Hashes = append(item.Hashes, ev.PayloadHash)
		item.EventIDs = append(item.EventIDs, ev.ID)
	}
	report := &ConflictsReport{CeremonyID: ceremonyID}
	for _, key := range order {
		item := byKey[key]
		// 仅保留超过一个不同承诺的组（双重提交即两份不同内容）。
		distinct := map[string]bool{}
		for _, h := range item.Hashes {
			distinct[h] = true
		}
		if len(distinct) > 1 {
			report.Conflicts = append(report.Conflicts, *item)
		}
	}
	return report, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
