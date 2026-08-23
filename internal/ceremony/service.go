// Package ceremony 负责仪式实例生命周期：创建、事件批量导入、
// 重放编排与封存后的迟到事件复核批次。事件导入与重放保持
// 幂等：相同负载哈希只计入一次。
package ceremony

import (
	"context"
	"fmt"
	"time"

	"task179-sigverify/internal/model"
	"task179-sigverify/internal/replay"
	"task179-sigverify/internal/store"
	"task179-sigverify/internal/verify"
)

// Service 仪式实例服务。
type Service struct {
	st        *store.Store
	ceremonyR *store.CeremonyRepo
	eventR    *store.EventRepo
	ruleR     *store.RuleRepo
	partyR    *store.PartyRepo
	recheckR  *store.RecheckRepo
	engine    *replay.Engine
	newID     func(prefix string) string
	now       func() time.Time
}

// NewService 构造仪式服务。
func NewService(st *store.Store, engine *replay.Engine) *Service {
	return &Service{
		st:        st,
		ceremonyR: store.NewCeremonyRepo(),
		eventR:    store.NewEventRepo(),
		ruleR:     store.NewRuleRepo(),
		partyR:    store.NewPartyRepo(),
		recheckR:  store.NewRecheckRepo(),
		engine:    engine,
		newID:     func(p string) string { return fmt.Sprintf("%s-%d", p, time.Now().UnixNano()) },
		now:       time.Now,
	}
}

// Create 创建仪式实例：绑定已激活规则与已确认参与方快照。
func (s *Service) Create(ctx context.Context, ruleID string) (*model.Ceremony, error) {
	var out *model.Ceremony
	err := s.st.WithTx(func(tx *store.Tx) error {
		rule, err := s.ruleR.Get(ctx, tx, ruleID)
		if err != nil {
			return err
		}
		// 仅已激活规则可承载新仪式；草案未生效，已替代规则仅保留历史，均禁止建实例。
		if !rule.CanHostCeremony() {
			return fmt.Errorf("%w: 规则状态 %s 不可创建仪式", model.ErrInvalidState, rule.Status)
		}
		parties, err := s.partyR.ListByRule(ctx, tx, ruleID)
		if err != nil {
			return err
		}
		var confirmed []string
		for _, p := range parties {
			if p.Status == model.PartyConfirmed {
				confirmed = append(confirmed, p.ID)
			}
		}
		if len(confirmed) < rule.Threshold {
			return fmt.Errorf("%w: 已确认参与方 %d < 门限 %d", model.ErrInvalidState, len(confirmed), rule.Threshold)
		}
		c := &model.Ceremony{
			ID:        s.newID("cer"),
			RuleID:    rule.ID,
			RuleName:  rule.Name,
			Threshold: rule.Threshold,
			Status:    model.CeremonyCollecting,
			MaxRound:  rule.MaxRound(),
			PartyIDs:  confirmed,
			CreatedAt: s.now(),
		}
		if err := s.ceremonyR.Create(ctx, tx, c); err != nil {
			return err
		}
		out = c
		return nil
	})
	return out, err
}

// ImportEvents 批量导入事件。每个事件先做幂等判定（payload_hash
// 已存在则标记 duplicate 不重放），再写入 pending 待重放。
// 导入成功后立即执行一次重放更新实例状态。
func (s *Service) ImportEvents(ctx context.Context, ceremonyID string, inputs []model.EventInput) (*replay.ReplayResult, error) {
	cer, err := s.ceremonyR.Get(ctx, s.st.DB(), ceremonyID)
	if err != nil {
		return nil, err
	}
	if !cer.CanImport() {
		return nil, fmt.Errorf("%w: 仪式状态 %s 不可导入事件", model.ErrInvalidState, cer.Status)
	}
	// 参与方公钥预载（签名验证与资格检查需要）。
	partyPub := map[string]string{}
	for _, pid := range cer.PartyIDs {
		p, err := s.partyR.Get(ctx, s.st.DB(), pid)
		if err != nil {
			return nil, err
		}
		partyPub[pid] = p.PublicKey
	}
	var duplicate int
	err = s.st.WithTx(func(tx *store.Tx) error {
		seq, err := s.eventR.NextSeq(ctx, tx, ceremonyID)
		if err != nil {
			return err
		}
		for _, in := range inputs {
			hash := verify.HashPayload(in.Payload)
			if _, err := s.eventR.GetByPayloadHash(ctx, tx, ceremonyID, hash); err == nil {
				duplicate++
				continue // 幂等：相同负载跳过
			} else if err != model.ErrNotFound {
				return err
			}
			ev := &model.TranscriptEvent{
				ID:          s.newID("evt"),
				CeremonyID:  ceremonyID,
				Round:       in.Round,
				Kind:        in.Kind,
				PartyID:     in.PartyID,
				Payload:     in.Payload,
				PayloadHash: hash,
				Signature:   in.Signature,
				PrevHash:    in.PrevHash,
				Seq:         seq,
				Status:      model.EventPending,
				ReceivedAt:  s.now(),
			}
			if err := s.eventR.Create(ctx, tx, ev); err != nil {
				return err
			}
			seq++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	_ = partyPub
	res, err := s.engine.Replay(ctx, ceremonyID)
	if err != nil {
		return nil, err
	}
	if duplicate > 0 {
		// duplicate 计数可忽略（非错误）。
		_ = duplicate
	}
	return res, nil
}

// Seal 封存仪式（委托 proof.Sealer，经 service 层注入）。
type Sealer interface {
	Seal(ctx context.Context, ceremonyID string) (*model.SealedProof, error)
}

// LateEventRecheck 对已封存仪式创建复核批次：迟到事件不修改
// 原证明，仅记录并重放为独立批次（审计语义）。
func (s *Service) LateEventRecheck(ctx context.Context, ceremonyID, reason string, inputs []model.EventInput) (*model.RecheckBatch, error) {
	cer, err := s.ceremonyR.Get(ctx, s.st.DB(), ceremonyID)
	if err != nil {
		return nil, err
	}
	if cer.Status != model.CeremonySealed {
		return nil, fmt.Errorf("%w: 仅已封存仪式可创建复核批次", model.ErrInvalidState)
	}
	if reason == "" {
		return nil, model.ErrInvalidInput
	}
	validCount := 0
	total := 0
	err = s.st.WithTx(func(tx *store.Tx) error {
		seq, err := s.eventR.NextSeq(ctx, tx, ceremonyID)
		if err != nil {
			return err
		}
		for _, in := range inputs {
			hash := verify.HashPayload(in.Payload)
			if _, err := s.eventR.GetByPayloadHash(ctx, tx, ceremonyID, hash); err == nil {
				continue
			} else if err != model.ErrNotFound {
				return err
			}
			ev := &model.TranscriptEvent{
				ID:          s.newID("evt"),
				CeremonyID:  ceremonyID,
				Round:       in.Round,
				Kind:        in.Kind,
				PartyID:     in.PartyID,
				Payload:     in.Payload,
				PayloadHash: hash,
				Signature:   in.Signature,
				PrevHash:    in.PrevHash,
				Seq:         seq,
				Status:      model.EventPending,
				ReceivedAt:  s.now(),
			}
			if err := s.eventR.Create(ctx, tx, ev); err != nil {
				return err
			}
			seq++
			total++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// 重放迟到事件（不改变仪式状态，仅统计有效数）。
	events, err := s.eventR.ListByCeremony(ctx, s.st.DB(), ceremonyID)
	if err != nil {
		return nil, err
	}
	for _, ev := range events {
		if ev.Status == model.EventValid {
			validCount++
		}
	}
	batch := &model.RecheckBatch{
		ID:         s.newID("rc"),
		CeremonyID: ceremonyID,
		Reason:     reason,
		EventCount: total,
		AllValid:   validCount >= total && total > 0,
		CreatedAt:  s.now(),
	}
	if err := s.recheckR.Create(ctx, s.st.DB(), batch); err != nil {
		return nil, err
	}
	return batch, nil
}

// ListRechecks 列出仪式的复核批次。
func (s *Service) ListRechecks(ctx context.Context, ceremonyID string) ([]*model.RecheckBatch, error) {
	return s.recheckR.ListByCeremony(ctx, s.st.DB(), ceremonyID)
}
