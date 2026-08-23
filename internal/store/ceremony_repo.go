package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"task179-sigverify/internal/model"
)

// CeremonyRepo 仪式实例的读写仓库。
type CeremonyRepo struct{}

// NewCeremonyRepo 构造仪式仓库。
func NewCeremonyRepo() *CeremonyRepo { return &CeremonyRepo{} }

// Create 插入仪式实例。
func (r *CeremonyRepo) Create(ctx context.Context, q Querier, c *model.Ceremony) error {
	partyIDs, err := json.Marshal(c.PartyIDs)
	if err != nil {
		return fmt.Errorf("marshal party_ids: %w", err)
	}
	missing, err := json.Marshal(c.MissingRounds)
	if err != nil {
		return fmt.Errorf("marshal missing_rounds: %w", err)
	}
	_, err = q.ExecContext(ctx, `
INSERT INTO ceremonies (id, rule_id, rule_name, threshold, status, max_round, party_ids, last_event_hash, created_at, last_replay_at, sealed_at, invalid_reason, missing_rounds)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.RuleID, c.RuleName, c.Threshold, string(c.Status), c.MaxRound,
		string(partyIDs), c.LastEventHash, c.CreatedAt.Format(time.RFC3339Nano),
		formatTimePtr(c.LastReplayAt), formatTimePtr(c.SealedAt), c.InvalidReason, string(missing))
	if err != nil {
		return fmt.Errorf("insert ceremony: %w", err)
	}
	return nil
}

// Get 按 ID 查询仪式实例。
func (r *CeremonyRepo) Get(ctx context.Context, q Querier, id string) (*model.Ceremony, error) {
	row := q.QueryRowContext(ctx, `
SELECT id, rule_id, rule_name, threshold, status, max_round, party_ids, last_event_hash,
       created_at, last_replay_at, sealed_at, invalid_reason, missing_rounds
FROM ceremonies WHERE id = ?`, id)
	var (
		c           model.Ceremony
		partyIDsRaw string
		created     string
		lastReplay  sql.NullString
		sealed      sql.NullString
		missingRaw  string
	)
	if err := row.Scan(&c.ID, &c.RuleID, &c.RuleName, &c.Threshold, &c.Status, &c.MaxRound,
		&partyIDsRaw, &c.LastEventHash, &created, &lastReplay, &sealed, &c.InvalidReason, &missingRaw); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("scan ceremony: %w", err)
	}
	if err := json.Unmarshal([]byte(partyIDsRaw), &c.PartyIDs); err != nil {
		return nil, fmt.Errorf("unmarshal party_ids: %w", err)
	}
	if err := json.Unmarshal([]byte(missingRaw), &c.MissingRounds); err != nil {
		return nil, fmt.Errorf("unmarshal missing_rounds: %w", err)
	}
	var err error
	if c.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
		return nil, fmt.Errorf("parse created_at: %w", err)
	}
	c.LastReplayAt = parseTimePtr(lastReplay)
	c.SealedAt = parseTimePtr(sealed)
	return &c, nil
}

// List 列出全部仪式实例（新→旧）。
func (r *CeremonyRepo) List(ctx context.Context, q Querier) ([]*model.Ceremony, error) {
	rows, err := q.QueryContext(ctx, `
SELECT id, rule_id, rule_name, threshold, status, max_round, party_ids, last_event_hash,
       created_at, last_replay_at, sealed_at, invalid_reason, missing_rounds
FROM ceremonies ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("query ceremonies: %w", err)
	}
	defer rows.Close()
	var out []*model.Ceremony
	for rows.Next() {
		var (
			c           model.Ceremony
			partyIDsRaw string
			created     string
			lastReplay  sql.NullString
			sealed      sql.NullString
			missingRaw  string
		)
		if err := rows.Scan(&c.ID, &c.RuleID, &c.RuleName, &c.Threshold, &c.Status, &c.MaxRound,
			&partyIDsRaw, &c.LastEventHash, &created, &lastReplay, &sealed, &c.InvalidReason, &missingRaw); err != nil {
			return nil, fmt.Errorf("scan ceremony: %w", err)
		}
		if err := json.Unmarshal([]byte(partyIDsRaw), &c.PartyIDs); err != nil {
			return nil, fmt.Errorf("unmarshal party_ids: %w", err)
		}
		if err := json.Unmarshal([]byte(missingRaw), &c.MissingRounds); err != nil {
			return nil, fmt.Errorf("unmarshal missing_rounds: %w", err)
		}
		if c.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
			return nil, fmt.Errorf("parse created_at: %w", err)
		}
		c.LastReplayAt = parseTimePtr(lastReplay)
		c.SealedAt = parseTimePtr(sealed)
		out = append(out, &c)
	}
	return out, rows.Err()
}

// UpdateStatus 更新仪式实例状态（含可选补充字段）。
type CeremonyStatusUpdate struct {
	Status        model.CeremonyStatus
	LastEventHash string
	LastReplayAt  *time.Time
	SealedAt      *time.Time
	InvalidReason string
	MissingRounds []int
}

// ApplyStatus 应用状态更新。
func (r *CeremonyRepo) ApplyStatus(ctx context.Context, q Querier, id string, u CeremonyStatusUpdate) error {
	missing, err := json.Marshal(u.MissingRounds)
	if err != nil {
		return fmt.Errorf("marshal missing_rounds: %w", err)
	}
	res, err := q.ExecContext(ctx, `
UPDATE ceremonies SET status = ?, last_event_hash = ?, last_replay_at = ?, sealed_at = ?,
       invalid_reason = ?, missing_rounds = ?
WHERE id = ?`,
		string(u.Status), u.LastEventHash, formatTimePtr(u.LastReplayAt), formatTimePtr(u.SealedAt),
		u.InvalidReason, string(missing), id)
	if err != nil {
		return fmt.Errorf("update ceremony status: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.ErrNotFound
	}
	return nil
}
