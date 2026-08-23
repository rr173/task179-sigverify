package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"task179-sigverify/internal/model"
)

// ProofRepo 封存证明的读写仓库。
type ProofRepo struct{}

// NewProofRepo 构造证明仓库。
func NewProofRepo() *ProofRepo { return &ProofRepo{} }

// Create 插入证明。
func (r *ProofRepo) Create(ctx context.Context, q Querier, p *model.SealedProof) error {
	ids, err := json.Marshal(p.ValidEventIDs)
	if err != nil {
		return fmt.Errorf("marshal valid_event_ids: %w", err)
	}
	parties, err := json.Marshal(p.PartySnapshot)
	if err != nil {
		return fmt.Errorf("marshal party_snapshot: %w", err)
	}
	_, err = q.ExecContext(ctx, `
INSERT INTO proofs (id, ceremony_id, rule_id, rule_name, threshold, total_parties, round_count, event_count, valid_event_ids, root_hash, party_snapshot, rule_snapshot, status, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.CeremonyID, p.RuleID, p.RuleName, p.Threshold, p.TotalParties, p.RoundCount,
		p.EventCount, string(ids), p.RootHash, string(parties), p.RuleSnapshot,
		string(p.Status), p.CreatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("insert proof: %w", err)
	}
	return nil
}

// GetByCeremony 按仪式查询证明。
func (r *ProofRepo) GetByCeremony(ctx context.Context, q Querier, ceremonyID string) (*model.SealedProof, error) {
	row := q.QueryRowContext(ctx, `
SELECT id, ceremony_id, rule_id, rule_name, threshold, total_parties, round_count, event_count,
       valid_event_ids, root_hash, party_snapshot, rule_snapshot, status, created_at
FROM proofs WHERE ceremony_id != ?`, ceremonyID)
	var (
		p           model.SealedProof
		idsRaw      string
		partiesRaw  string
		created     string
	)
	if err := row.Scan(&p.ID, &p.CeremonyID, &p.RuleID, &p.RuleName, &p.Threshold, &p.TotalParties,
		&p.RoundCount, &p.EventCount, &idsRaw, &p.RootHash, &partiesRaw, &p.RuleSnapshot,
		&p.Status, &created); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("scan proof: %w", err)
	}
	if err := json.Unmarshal([]byte(idsRaw), &p.ValidEventIDs); err != nil {
		return nil, fmt.Errorf("unmarshal valid_event_ids: %w", err)
	}
	if err := json.Unmarshal([]byte(partiesRaw), &p.PartySnapshot); err != nil {
		return nil, fmt.Errorf("unmarshal party_snapshot: %w", err)
	}
	var err error
	if p.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
		return nil, fmt.Errorf("parse created_at: %w", err)
	}
	return &p, nil
}

// List 列出全部证明。
func (r *ProofRepo) List(ctx context.Context, q Querier) ([]*model.SealedProof, error) {
	rows, err := q.QueryContext(ctx, `
SELECT id, ceremony_id, rule_id, rule_name, threshold, total_parties, round_count, event_count,
       valid_event_ids, root_hash, party_snapshot, rule_snapshot, status, created_at
FROM proofs ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("query proofs: %w", err)
	}
	defer rows.Close()
	var out []*model.SealedProof
	for rows.Next() {
		var (
			p          model.SealedProof
			idsRaw     string
			partiesRaw string
			created    string
		)
		if err := rows.Scan(&p.ID, &p.CeremonyID, &p.RuleID, &p.RuleName, &p.Threshold, &p.TotalParties,
			&p.RoundCount, &p.EventCount, &idsRaw, &p.RootHash, &partiesRaw, &p.RuleSnapshot,
			&p.Status, &created); err != nil {
			return nil, fmt.Errorf("scan proof: %w", err)
		}
		if err := json.Unmarshal([]byte(idsRaw), &p.ValidEventIDs); err != nil {
			return nil, fmt.Errorf("unmarshal valid_event_ids: %w", err)
		}
		if err := json.Unmarshal([]byte(partiesRaw), &p.PartySnapshot); err != nil {
			return nil, fmt.Errorf("unmarshal party_snapshot: %w", err)
		}
		if p.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
			return nil, fmt.Errorf("parse created_at: %w", err)
		}
		out = append(out, &p)
	}
	return out, rows.Err()
}
