package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"task179-sigverify/internal/model"
)

// RuleRepo 仪式规则的读写仓库。
type RuleRepo struct{}

// NewRuleRepo 构造规则仓库。
func NewRuleRepo() *RuleRepo { return &RuleRepo{} }

// Create 插入新规则。
func (r *RuleRepo) Create(ctx context.Context, q Querier, rule *model.CeremonyRule) error {
	rounds, err := json.Marshal(rule.Rounds)
	if err != nil {
		return fmt.Errorf("marshal rounds: %w", err)
	}
	_, err = q.ExecContext(ctx, `
INSERT INTO rules (id, name, description, threshold, total_parties, rounds, status, created_at, activated_at, superseded_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rule.ID, rule.Name, rule.Description, rule.Threshold, rule.TotalParties,
		string(rounds), string(rule.Status), rule.CreatedAt.Format(time.RFC3339Nano),
		formatTimePtr(rule.ActivatedAt), formatTimePtr(rule.SupersededAt))
	if err != nil {
		return fmt.Errorf("insert rule: %w", err)
	}
	return nil
}

// Get 按 ID 查询规则。
func (r *RuleRepo) Get(ctx context.Context, q Querier, id string) (*model.CeremonyRule, error) {
	row := q.QueryRowContext(ctx, `
SELECT id, name, description, threshold, total_parties, rounds, status, created_at, activated_at, superseded_at
FROM rules WHERE id = ?`, id)
	var (
		rule      model.CeremonyRule
		roundsRaw string
		created   string
		activated sql.NullString
		supersede sql.NullString
	)
	if err := row.Scan(&rule.ID, &rule.Name, &rule.Description, &rule.Threshold,
		&rule.TotalParties, &roundsRaw, &rule.Status, &created, &activated, &supersede); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("scan rule: %w", err)
	}
	if err := json.Unmarshal([]byte(roundsRaw), &rule.Rounds); err != nil {
		return nil, fmt.Errorf("unmarshal rounds: %w", err)
	}
	t, err := time.Parse(time.RFC3339Nano, created)
	if err != nil {
		return nil, fmt.Errorf("parse created_at: %w", err)
	}
	rule.CreatedAt = t
	rule.ActivatedAt = parseTimePtr(activated)
	rule.SupersededAt = parseTimePtr(supersede)
	return &rule, nil
}

// List 列出全部规则。
func (r *RuleRepo) List(ctx context.Context, q Querier) ([]*model.CeremonyRule, error) {
	rows, err := q.QueryContext(ctx, `
SELECT id, name, description, threshold, total_parties, rounds, status, created_at, activated_at, superseded_at
FROM rules ORDER BY created_at`)
	if err != nil {
		return nil, fmt.Errorf("query rules: %w", err)
	}
	defer rows.Close()
	var out []*model.CeremonyRule
	for rows.Next() {
		var (
			rule      model.CeremonyRule
			roundsRaw string
			created   string
			activated sql.NullString
			supersede sql.NullString
		)
		if err := rows.Scan(&rule.ID, &rule.Name, &rule.Description, &rule.Threshold,
			&rule.TotalParties, &roundsRaw, &rule.Status, &created, &activated, &supersede); err != nil {
			return nil, fmt.Errorf("scan rule: %w", err)
		}
		if err := json.Unmarshal([]byte(roundsRaw), &rule.Rounds); err != nil {
			return nil, fmt.Errorf("unmarshal rounds: %w", err)
		}
		t, err := time.Parse(time.RFC3339Nano, created)
		if err != nil {
			return nil, fmt.Errorf("parse created_at: %w", err)
		}
		rule.CreatedAt = t
		rule.ActivatedAt = parseTimePtr(activated)
		rule.SupersededAt = parseTimePtr(supersede)
		out = append(out, &rule)
	}
	return out, rows.Err()
}

// UpdateStatus 更新规则状态与对应时间戳。
func (r *RuleRepo) UpdateStatus(ctx context.Context, q Querier, id string, status model.RuleStatus, at time.Time) error {
	res, err := q.ExecContext(ctx, `
UPDATE rules SET status = ?, activated_at = ?, superseded_at = ? WHERE id = ? AND status != 'superseded'`,
		string(status), formatTimePtr(&at), formatTimePtr(&at), id)
	if err != nil {
		return fmt.Errorf("update rule status: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.ErrNotFound
	}
	return nil
}

func formatTimePtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format(time.RFC3339Nano)
}

func parseTimePtr(s sql.NullString) *time.Time {
	if !s.Valid || s.String == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, s.String)
	if err != nil {
		return nil
	}
	return &t
}
