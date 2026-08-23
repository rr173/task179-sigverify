package proof

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"task179-sigverify/internal/model"
	"task179-sigverify/internal/store"
)

// Sealer 封存证明生成器：读取仪式、规则与有效事件，
// 构造指纹叶子与默克尔根，写入 proofs 表。
type Sealer struct {
	st        *store.Store
	ceremonyR *store.CeremonyRepo
	eventR    *store.EventRepo
	proofR    *store.ProofRepo
	partyR    *store.PartyRepo
	now       func() time.Time
	newID     func(prefix string) string
}

// NewSealer 构造证明生成器。
func NewSealer(st *store.Store, ceremonyR *store.CeremonyRepo, eventR *store.EventRepo, proofR *store.ProofRepo, partyR *store.PartyRepo) *Sealer {
	return &Sealer{
		st: st, ceremonyR: ceremonyR, eventR: eventR, proofR: proofR, partyR: partyR,
		now:   time.Now,
		newID: func(p string) string { return fmt.Sprintf("%s-%d", p, time.Now().UnixNano()) },
	}
}

// Seal 封存仪式：仅 sealable 状态可封存；生成证明并原子写入，
// 仪式状态转为 sealed。
func (s *Sealer) Seal(ctx context.Context, ceremonyID string) (*model.SealedProof, error) {
	var out *model.SealedProof
	err := s.st.WithTx(func(tx *store.Tx) error {
		cer, err := s.ceremonyR.Get(ctx, tx, ceremonyID)
		if err != nil {
			return err
		}
		if cer.Status != model.CeremonySealable {
			return fmt.Errorf("%w: 当前状态 %s 不可封存", model.ErrNotSealable, cer.Status)
		}
		ruleRepo := store.NewRuleRepo()
		rule, err := ruleRepo.Get(ctx, tx, cer.RuleID)
		if err != nil {
			return err
		}
		events, err := s.eventR.ListByCeremony(ctx, tx, ceremonyID)
		if err != nil {
			return err
		}
		var valid []*model.TranscriptEvent
		for _, ev := range events {
			if ev.Status == model.EventValid {
				valid = append(valid, ev)
			}
		}
		if len(valid) == 0 {
			return fmt.Errorf("%w: 无有效事件可封存", model.ErrNotSealable)
		}
		// 参与方快照（公钥指纹）。
		parties, err := s.partyR.ListByRule(ctx, tx, cer.RuleID)
		if err != nil {
			return err
		}
		var partySnap []string
		for _, p := range parties {
			if p.Status == model.PartyConfirmed {
				partySnap = append(partySnap, p.PublicKey)
			}
		}
		// 规则快照摘要。
		ruleSnap := snapshotRule(rule)
		// 事件指纹叶子。
		var leaves []string
		var validIDs []string
		for _, ev := range valid {
			leaves = append(leaves, Fingerprint(ev.Round, string(ev.Kind), ev.PartyID, ev.PayloadHash))
			validIDs = append(validIDs, ev.PayloadHash)
		}
		p := &model.SealedProof{
			ID:            s.newID("proof"),
			CeremonyID:    ceremonyID,
			RuleID:        cer.RuleID,
			RuleName:      cer.RuleName,
			Threshold:     cer.Threshold,
			TotalParties:  rule.TotalParties,
			RoundCount:    len(rule.Rounds),
			EventCount:    len(valid),
			ValidEventIDs: validIDs,
			RootHash:      MerkleRoot(leaves),
			PartySnapshot: partySnap,
			RuleSnapshot:  ruleSnap,
			Status:        model.ProofGenerated,
			CreatedAt:     s.now(),
		}
		if err := s.proofR.Create(ctx, tx, p); err != nil {
			return err
		}
		at := s.now()
		if err := s.ceremonyR.ApplyStatus(ctx, tx, ceremonyID, store.CeremonyStatusUpdate{
			Status:       model.CeremonySealed,
			LastReplayAt: &at,
			SealedAt:     &at,
		}); err != nil {
			return err
		}
		out = p
		return nil
	})
	return out, err
}

// VerifyRoot 重新计算给定事件指纹的默克尔根并与证明比对
// （外部引用核验入口）。
func (s *Sealer) VerifyRoot(ctx context.Context, ceremonyID string, leaves []string) (bool, error) {
	p, err := s.proofR.GetByCeremony(ctx, s.st.DB(), ceremonyID)
	if err != nil {
		return false, err
	}
	computed := MerkleRoot(leaves)
	return computed == p.RootHash, nil
}

// snapshotRule 生成规则参数的确定性摘要。
func snapshotRule(rule *model.CeremonyRule) string {
	rounds := make([]string, 0, len(rule.Rounds))
	for _, rd := range rule.Rounds {
		kinds, _ := json.Marshal(rd.Kinds)
		rounds = append(rounds, fmt.Sprintf("%d:%d:%s", rd.Number, rd.MinConfirm, kinds))
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|t=%d|n=%d|%v", rule.ID, rule.Threshold, rule.TotalParties, rounds)))
	return hex.EncodeToString(sum[:16])
}
