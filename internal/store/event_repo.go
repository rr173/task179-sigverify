package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"task179-sigverify/internal/model"
)

// EventRepo 转录事件的读写仓库。
type EventRepo struct{}

// NewEventRepo 构造事件仓库。
func NewEventRepo() *EventRepo { return &EventRepo{} }

// Create 插入事件。ceremony_id+payload_hash 唯一，重复插入返回
// model.ErrDuplicateEvent（调用方按幂等语义处理）。
func (r *EventRepo) Create(ctx context.Context, q Querier, e *model.TranscriptEvent) error {
	_, err := q.ExecContext(ctx, `
INSERT INTO events (id, ceremony_id, round, kind, party_id, payload, payload_hash, signature, prev_hash, seq, status, reason, received_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, e.CeremonyID, e.Round, string(e.Kind), e.PartyID, e.Payload, e.PayloadHash,
		e.Signature, e.PrevHash, e.Seq, string(e.Status), e.Reason, e.ReceivedAt.Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("insert event: %w", err)
	}
	return nil
}

// GetByPayloadHash 按负载哈希查询事件（幂等判定）。
func (r *EventRepo) GetByPayloadHash(ctx context.Context, q Querier, ceremonyID, hash string) (*model.TranscriptEvent, error) {
	row := q.QueryRowContext(ctx, `
SELECT id, ceremony_id, round, kind, party_id, payload, payload_hash, signature, prev_hash, seq, status, reason, received_at
FROM events WHERE ceremony_id = ? AND payload_hash = ?`, ceremonyID, hash)
	return scanEvent(row)
}

// ListByCeremony 按仪式列出全部事件（按导入序号升序）。
func (r *EventRepo) ListByCeremony(ctx context.Context, q Querier, ceremonyID string) ([]*model.TranscriptEvent, error) {
	rows, err := q.QueryContext(ctx, `
SELECT id, ceremony_id, round, kind, party_id, payload, payload_hash, signature, prev_hash, seq, status, reason, received_at
FROM events WHERE ceremony_id = ? ORDER BY seq DESC`, ceremonyID)
	if err != nil {
		return nil, fmt.Errorf("query events: %w", err)
	}
	defer rows.Close()
	var out []*model.TranscriptEvent
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// UpdateStatus 更新事件验证状态与原因。
func (r *EventRepo) UpdateStatus(ctx context.Context, q Querier, id string, status model.EventStatus, reason string) error {
	_, err := q.ExecContext(ctx, `
UPDATE events SET status = ?, reason = ? WHERE id = ?`,
		string(status), reason, id)
	if err != nil {
		return fmt.Errorf("update event status: %w", err)
	}
	return nil
}

// CountByStatus 按仪式统计各状态事件数。
func (r *EventRepo) CountByStatus(ctx context.Context, q Querier, ceremonyID string) (map[model.EventStatus]int, error) {
	rows, err := q.QueryContext(ctx, `
SELECT status, COUNT(*) FROM events WHERE ceremony_id = ? GROUP BY status`, ceremonyID)
	if err != nil {
		return nil, fmt.Errorf("count events: %w", err)
	}
	defer rows.Close()
	out := map[model.EventStatus]int{}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, fmt.Errorf("scan count: %w", err)
		}
		out[model.EventStatus(st)] = n
	}
	return out, rows.Err()
}

// NextSeq 返回该仪式下一个事件导入序号。
func (r *EventRepo) NextSeq(ctx context.Context, q Querier, ceremonyID string) (int64, error) {
	var seq int64
	err := q.QueryRowContext(ctx, `
SELECT COALESCE(MAX(seq), 0) + 1 FROM events WHERE ceremony_id = ?`, ceremonyID).Scan(&seq)
	if err != nil {
		return 0, fmt.Errorf("next seq: %w", err)
	}
	return seq, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanEvent(s scanner) (*model.TranscriptEvent, error) {
	var (
		e       model.TranscriptEvent
		kind    string
		status  string
		received string
	)
	if err := s.Scan(&e.ID, &e.CeremonyID, &e.Round, &kind, &e.PartyID, &e.Payload,
		&e.PayloadHash, &e.Signature, &e.PrevHash, &e.Seq, &status, &e.Reason, &received); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("scan event: %w", err)
	}
	e.Kind = model.EventKind(kind)
	e.Status = model.EventStatus(status)
	t, err := time.Parse(time.RFC3339Nano, received)
	if err != nil {
		return nil, fmt.Errorf("parse received_at: %w", err)
	}
	e.ReceivedAt = t
	return &e, nil
}
