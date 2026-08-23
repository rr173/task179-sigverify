package store

import (
	"context"
	"fmt"
	"time"

	"task179-sigverify/internal/model"
)

// RecheckRepo 复核批次的读写仓库。
type RecheckRepo struct{}

// NewRecheckRepo 构造复核仓库。
func NewRecheckRepo() *RecheckRepo { return &RecheckRepo{} }

// Create 插入复核批次。
func (r *RecheckRepo) Create(ctx context.Context, q Querier, b *model.RecheckBatch) error {
	_, err := q.ExecContext(ctx, `
INSERT INTO rechecks (id, ceremony_id, reason, event_count, all_valid, created_at)
VALUES (?, ?, ?, ?, ?, ?)`,
		b.ID, b.CeremonyID, b.Reason, b.EventCount, boolToInt(b.AllValid), b.CreatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("insert recheck: %w", err)
	}
	return nil
}

// ListByCeremony 按仪式列出复核批次。
func (r *RecheckRepo) ListByCeremony(ctx context.Context, q Querier, ceremonyID string) ([]*model.RecheckBatch, error) {
	rows, err := q.QueryContext(ctx, `
SELECT id, ceremony_id, reason, event_count, all_valid, created_at
FROM rechecks WHERE ceremony_id = ? ORDER BY created_at`, ceremonyID)
	if err != nil {
		return nil, fmt.Errorf("query rechecks: %w", err)
	}
	defer rows.Close()
	var out []*model.RecheckBatch
	for rows.Next() {
		var (
			b       model.RecheckBatch
			allVal  int
			created string
		)
		if err := rows.Scan(&b.ID, &b.CeremonyID, &b.Reason, &b.EventCount, &allVal, &created); err != nil {
			return nil, fmt.Errorf("scan recheck: %w", err)
		}
		b.AllValid = allVal == 1
		t, err := time.Parse(time.RFC3339Nano, created)
		if err != nil {
			return nil, fmt.Errorf("parse created_at: %w", err)
		}
		b.CreatedAt = t
		out = append(out, &b)
	}
	return out, rows.Err()
}

// ListAll 列出全部复核批次。
func (r *RecheckRepo) ListAll(ctx context.Context, q Querier) ([]*model.RecheckBatch, error) {
	rows, err := q.QueryContext(ctx, `
SELECT id, ceremony_id, reason, event_count, all_valid, created_at
FROM rechecks ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("query all rechecks: %w", err)
	}
	defer rows.Close()
	var out []*model.RecheckBatch
	for rows.Next() {
		var (
			b       model.RecheckBatch
			allVal  int
			created string
		)
		if err := rows.Scan(&b.ID, &b.CeremonyID, &b.Reason, &b.EventCount, &allVal, &created); err != nil {
			return nil, fmt.Errorf("scan recheck: %w", err)
		}
		b.AllValid = allVal == 1
		t, err := time.Parse(time.RFC3339Nano, created)
		if err != nil {
			return nil, fmt.Errorf("parse created_at: %w", err)
		}
		b.CreatedAt = t
		out = append(out, &b)
	}
	return out, rows.Err()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
