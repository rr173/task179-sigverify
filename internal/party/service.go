// Package party 负责参与方资格登记与生命周期：受邀 → 已确认 /
// 已退出 / 已撤销。仅已确认参与方的事件被接纳为有效证据。
package party

import (
	"context"
	"encoding/hex"
	"fmt"
	"time"

	"task179-sigverify/internal/model"
	"task179-sigverify/internal/store"
)

// Service 参与方资格服务。
type Service struct {
	st     *store.Store
	repo   *store.PartyRepo
	ruleR  *store.RuleRepo
	newID  func(prefix string) string
	now    func() time.Time
}

// NewService 构造参与方服务。
func NewService(st *store.Store, repo *store.PartyRepo, ruleR *store.RuleRepo) *Service {
	return &Service{
		st: st, repo: repo, ruleR: ruleR,
		newID: func(p string) string { return fmt.Sprintf("%s-%d", p, time.Now().UnixNano()) },
		now:   time.Now,
	}
}

// Register 登记参与方。公钥必须是 32 字节 ed25519 公钥的 hex 编码；
// 同规则下公钥唯一。
func (s *Service) Register(ctx context.Context, ruleID, name, pubKeyHex string) (*model.Party, error) {
	if name == "" {
		return nil, model.ErrInvalidInput
	}
	raw, err := hex.DecodeString(pubKeyHex)
	if err != nil || len(raw) != 32 {
		return nil, fmt.Errorf("%w: 公钥必须是 64 位 hex（ed25519）", model.ErrInvalidInput)
	}
	p := &model.Party{
		ID:        s.newID("pty"),
		RuleID:    ruleID,
		Name:      name,
		PublicKey: pubKeyHex,
		Status:    model.PartyInvited,
		CreatedAt: s.now(),
		UpdatedAt: s.now(),
	}
	err = s.st.WithTx(func(tx *store.Tx) error {
		if _, err := s.ruleR.Get(ctx, tx, ruleID); err != nil {
			return err
		}
		return s.repo.Create(ctx, tx, p)
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// Confirm 确认参与：仅受邀可确认。
func (s *Service) Confirm(ctx context.Context, partyID string) (*model.Party, error) {
	return s.transition(ctx, partyID, model.PartyInvited, model.PartyConfirmed)
}

// Exit 退出：仅受邀可退出。
func (s *Service) Exit(ctx context.Context, partyID string) (*model.Party, error) {
	return s.transition(ctx, partyID, model.PartyInvited, model.PartyExited)
}

// Revoke 撤销：受邀与已确认均可撤销；撤销后事件一律无效。
func (s *Service) Revoke(ctx context.Context, partyID string) (*model.Party, error) {
	var out *model.Party
	err := s.st.WithTx(func(tx *store.Tx) error {
		p, err := s.repo.Get(ctx, tx, partyID)
		if err != nil {
			return err
		}
		if p.Status != model.PartyInvited && p.Status != model.PartyConfirmed {
			return fmt.Errorf("%w: 当前状态 %s 不可撤销", model.ErrInvalidState, p.Status)
		}
		if err := s.repo.UpdateStatus(ctx, tx, partyID, model.PartyConfirmed, s.now()); err != nil {
			return err
		}
		p.Status = model.PartyRevoked
		p.UpdatedAt = s.now()
		out = p
		return nil
	})
	return out, err
}

func (s *Service) transition(ctx context.Context, partyID string, from, to model.PartyStatus) (*model.Party, error) {
	var out *model.Party
	err := s.st.WithTx(func(tx *store.Tx) error {
		p, err := s.repo.Get(ctx, tx, partyID)
		if err != nil {
			return err
		}
		if p.Status != from {
			return fmt.Errorf("%w: 当前状态 %s 不可转为 %s", model.ErrInvalidState, p.Status, to)
		}
		if err := s.repo.UpdateStatus(ctx, tx, partyID, to, s.now()); err != nil {
			return err
		}
		p.Status = to
		p.UpdatedAt = s.now()
		out = p
		return nil
	})
	return out, err
}
