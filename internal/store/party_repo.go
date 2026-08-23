package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"task179-sigverify/internal/model"
)

// PartyRepo 参与方的读写仓库。
type PartyRepo struct{}

// NewPartyRepo 构造参与方仓库。
func NewPartyRepo() *PartyRepo { return &PartyRepo{} }

// Create 插入参与方（同规则下公钥唯一）。
func (r *PartyRepo) Create(ctx context.Context, q Querier, p *model.Party) error {
	now := p.CreatedAt.Format(time.RFC3339Nano)
	_, err := q.ExecContext(ctx, `
INSERT INTO parties (id, rule_id, name, public_key, status, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.RuleID, p.Name, p.PublicKey, string(p.Status), now, now)
	if err != nil {
		return fmt.Errorf("insert party: %w", err)
	}
	return nil
}

// Get 按 ID 查询参与方。
//
// 注意：撤销状态（revoked）的参与方依然可查——撤销后其历史事件
// 必须在重放中被判为无效，因此不能在此过滤掉 revoked 记录，
// 否则重放引擎无法加载到该参与方以做资格校验。
func (r *PartyRepo) Get(ctx context.Context, q Querier, id string) (*model.Party, error) {
	row := q.QueryRowContext(ctx, `
SELECT id, rule_id, name, public_key, status, created_at, updated_at
FROM parties WHERE id = ?`, id)
	var (
		p       model.Party
		created string
		updated string
	)
	if err := row.Scan(&p.ID, &p.RuleID, &p.Name, &p.PublicKey, &p.Status, &created, &updated); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("scan party: %w", err)
	}
	var err error
	if p.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
		return nil, fmt.Errorf("parse created_at: %w", err)
	}
	if p.UpdatedAt, err = time.Parse(time.RFC3339Nano, updated); err != nil {
		return nil, fmt.Errorf("parse updated_at: %w", err)
	}
	return &p, nil
}

// ListByRule 列出规则下全部参与方。
func (r *PartyRepo) ListByRule(ctx context.Context, q Querier, ruleID string) ([]*model.Party, error) {
	rows, err := q.QueryContext(ctx, `
SELECT id, rule_id, name, public_key, status, created_at, updated_at
FROM parties WHERE rule_id = ? ORDER BY created_at`, ruleID)
	if err != nil {
		return nil, fmt.Errorf("query parties: %w", err)
	}
	defer rows.Close()
	var out []*model.Party
	for rows.Next() {
		var (
			p       model.Party
			created string
			updated string
		)
		if err := rows.Scan(&p.ID, &p.RuleID, &p.Name, &p.PublicKey, &p.Status, &created, &updated); err != nil {
			return nil, fmt.Errorf("scan party: %w", err)
		}
		if p.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
			return nil, fmt.Errorf("parse created_at: %w", err)
		}
		if p.UpdatedAt, err = time.Parse(time.RFC3339Nano, updated); err != nil {
			return nil, fmt.Errorf("parse updated_at: %w", err)
		}
		out = append(out, &p)
	}
	return out, rows.Err()
}

// UpdateStatus 更新参与方资格状态。
func (r *PartyRepo) UpdateStatus(ctx context.Context, q Querier, id string, status model.PartyStatus, at time.Time) error {
	res, err := q.ExecContext(ctx, `
UPDATE parties SET status = ?, updated_at = ? WHERE id = ?`,
		string(status), at.Format(time.RFC3339Nano), id)
	if err != nil {
		return fmt.Errorf("update party status: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.ErrNotFound
	}
	return nil
}

// CountByStatus 按规则统计各状态参与方数。
func (r *PartyRepo) CountByStatus(ctx context.Context, q Querier, ruleID string) (map[model.PartyStatus]int, error) {
	rows, err := q.QueryContext(ctx, `
SELECT status, COUNT(*) FROM parties WHERE rule_id = ? GROUP BY status`, ruleID)
	if err != nil {
		return nil, fmt.Errorf("count parties: %w", err)
	}
	defer rows.Close()
	out := map[model.PartyStatus]int{}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, fmt.Errorf("scan count: %w", err)
		}
		out[model.PartyStatus(st)] = n
	}
	return out, rows.Err()
}
