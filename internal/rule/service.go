// Package rule 负责仪式规则的创建、激活与替代生命周期。
// 规则激活后参数不可变；修订通过新建规则并替代旧规则实现快照语义。
package rule

import (
	"context"
	"fmt"
	"time"

	"task179-sigverify/internal/model"
	"task179-sigverify/internal/store"
)

// Service 规则生命周期服务。
type Service struct {
	st       *store.Store
	repo     *store.RuleRepo
	partyR   *store.PartyRepo
	newID    func(prefix string) string
	now      func() time.Time
}

// NewService 构造规则服务。
func NewService(st *store.Store, repo *store.RuleRepo, partyR *store.PartyRepo) *Service {
	return &Service{
		st: st, repo: repo, partyR: partyR,
		newID: defaultNewID, now: time.Now,
	}
}

func defaultNewID(prefix string) string { return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano()) }

// Create 创建规则草案。校验：名称非空、门限 ≥1、总参与方 ≥ 门限、
// 轮次至少一轮且轮次号连续、每轮最小确认数 ≤ 总参与方。
func (s *Service) Create(ctx context.Context, name, desc string, threshold, totalParties int, rounds []model.RoundSpec) (*model.CeremonyRule, error) {
	if name == "" {
		return nil, model.ErrInvalidInput
	}
	if threshold < 1 {
		return nil, fmt.Errorf("%w: threshold 必须 ≥ 1", model.ErrInvalidInput)
	}
	if totalParties < threshold {
		return nil, fmt.Errorf("%w: totalParties(%d) < threshold(%d)", model.ErrInvalidInput, totalParties, threshold)
	}
	if len(rounds) == 0 {
		return nil, fmt.Errorf("%w: 至少需要一轮", model.ErrInvalidInput)
	}
	seen := map[int]bool{}
	max := 0
	for i, rd := range rounds {
		if rd.Number < 1 {
			return nil, fmt.Errorf("%w: 轮次号必须 ≥ 1", model.ErrInvalidInput)
		}
		if seen[rd.Number] {
			return nil, fmt.Errorf("%w: 轮次号 %d 重复", model.ErrInvalidInput, rd.Number)
		}
		seen[rd.Number] = true
		if rd.MinConfirm < 1 || rd.MinConfirm > totalParties {
			return nil, fmt.Errorf("%w: 轮 %d 的最小确认数越界", model.ErrInvalidInput, rd.Number)
		}
		if len(rd.Kinds) == 0 {
			return nil, fmt.Errorf("%w: 轮 %d 未声明事件类型", model.ErrInvalidInput, rd.Number)
		}
		for _, k := range rd.Kinds {
			if !validKind(k) {
				return nil, fmt.Errorf("%w: 未知事件类型 %q", model.ErrInvalidInput, k)
			}
		}
		if rd.Number > max {
			max = rd.Number
		}
		_ = i
	}
	for n := 1; n <= max; n++ {
		if !seen[n] {
			return nil, fmt.Errorf("%w: 轮次号 %d 缺失（须从 1 连续）", model.ErrInvalidInput, n)
		}
	}
	r := &model.CeremonyRule{
		ID:           s.newID("rule"),
		Name:         name,
		Description:  desc,
		Threshold:    threshold,
		TotalParties: totalParties,
		Rounds:       rounds,
		Status:       model.RuleDraft,
		CreatedAt:    s.now(),
	}
	if err := s.repo.Create(ctx, s.st.DB(), r); err != nil {
		return nil, err
	}
	return r, nil
}

func validKind(k string) bool {
	switch model.EventKind(k) {
	case model.KindCommit, model.KindConfirm, model.KindShare, model.KindAggregate:
		return true
	}
	return false
}

// Activate 激活规则：仅草案可激活；激活前校验参与方规模已达阈值要求。
func (s *Service) Activate(ctx context.Context, ruleID string) (*model.CeremonyRule, error) {
	var out *model.CeremonyRule
	err := s.st.WithTx(func(tx *store.Tx) error {
		r, err := s.repo.Get(ctx, tx, ruleID)
		if err != nil {
			return err
		}
		if r.Status != model.RuleDraft {
			return fmt.Errorf("%w: 仅草案可激活（当前 %s）", model.ErrInvalidState, r.Status)
		}
		// 已确认参与方数量必须达到门限；未达门限前规则保持不可用，
		// 否则后续仪式会建立在未满足门限的规则之上。
		cnt, err := s.partyR.CountByStatus(ctx, tx, ruleID)
		if err != nil {
			return err
		}
		if cnt[model.PartyConfirmed] < r.Threshold {
			return fmt.Errorf("%w: 已确认参与方 %d < 门限 %d", model.ErrInvalidState, cnt[model.PartyConfirmed], r.Threshold)
		}
		if err := s.repo.UpdateStatus(ctx, tx, ruleID, model.RuleActive, s.now()); err != nil {
			return err
		}
		r.Status = model.RuleActive
		at := s.now()
		r.ActivatedAt = &at
		out = r
		return nil
	})
	return out, err
}

// Supersede 替代规则：仅激活状态可替代；替代后旧规则冻结。
func (s *Service) Supersede(ctx context.Context, ruleID string) (*model.CeremonyRule, error) {
	var out *model.CeremonyRule
	err := s.st.WithTx(func(tx *store.Tx) error {
		r, err := s.repo.Get(ctx, tx, ruleID)
		if err != nil {
			return err
		}
		if r.Status != model.RuleActive {
			return fmt.Errorf("%w: 仅激活规则可替代（当前 %s）", model.ErrInvalidState, r.Status)
		}
		if err := s.repo.UpdateStatus(ctx, tx, ruleID, model.RuleSuperseded, s.now()); err != nil {
			return err
		}
		r.Status = model.RuleSuperseded
		at := s.now()
		r.SupersededAt = &at
		out = r
		return nil
	})
	return out, err
}
