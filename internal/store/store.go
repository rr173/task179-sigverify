// Package store 提供基于 SQLite（modernc.org/sqlite 纯 Go 驱动）的
// 持久化层：建表迁移、实体仓库与事务包装。所有状态落盘后
// 支持重启重新打开并恢复（smoke-test 关闭重开同一数据库验证）。
package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

// Store 封装 SQLite 连接。
type Store struct {
	db *sql.DB
}

// Querier 被 *sql.DB 与 *sql.Tx 同时满足，便于仓库方法事务内复用。
type Querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Tx 是事务句柄别名。
type Tx = sql.Tx

// Open 打开（或创建）SQLite 数据库并执行建表迁移。
// path 为空时使用内存临时库（smoke-test 场景）。
func Open(path string) (*Store, error) {
	if path == "" {
		path = fmt.Sprintf("file:sigverify-%d.db?_pragma=busy_timeout(5000)", time.Now().UnixNano())
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("sqlite open: %w", err)
	}
	db.SetMaxOpenConns(1) // SQLite 单写者模型，串行化写入
	st := &Store{db: db}
	if err := st.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return st, nil
}

// DB 暴露底层连接。
func (s *Store) DB() *sql.DB { return s.db }

// Close 关闭数据库连接。
func (s *Store) Close() error { return s.db.Close() }

// WithTx 在事务中执行 fn；fn 返回错误则回滚。
func (s *Store) WithTx(fn func(tx *sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// migrate 建表。时间统一以 RFC3339Nano 文本存储，JSON 列存结构化数据。
func (s *Store) migrate() error {
	const schema = `
CREATE TABLE IF NOT EXISTS rules (
	id             TEXT PRIMARY KEY,
	name           TEXT NOT NULL,
	description    TEXT NOT NULL DEFAULT '',
	threshold      INTEGER NOT NULL,
	total_parties  INTEGER NOT NULL,
	rounds         TEXT NOT NULL,
	status         TEXT NOT NULL,
	created_at     TEXT NOT NULL,
	activated_at   TEXT,
	superseded_at  TEXT
);

CREATE TABLE IF NOT EXISTS parties (
	id         TEXT PRIMARY KEY,
	rule_id    TEXT NOT NULL,
	name       TEXT NOT NULL,
	public_key TEXT NOT NULL,
	status     TEXT NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	UNIQUE (rule_id, public_key)
);

CREATE TABLE IF NOT EXISTS ceremonies (
	id               TEXT PRIMARY KEY,
	rule_id          TEXT NOT NULL,
	rule_name        TEXT NOT NULL,
	threshold        INTEGER NOT NULL,
	status           TEXT NOT NULL,
	max_round        INTEGER NOT NULL,
	party_ids        TEXT NOT NULL,
	last_event_hash  TEXT NOT NULL DEFAULT '',
	created_at       TEXT NOT NULL,
	last_replay_at   TEXT,
	sealed_at        TEXT,
	invalid_reason   TEXT NOT NULL DEFAULT '',
	missing_rounds   TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE IF NOT EXISTS events (
	id           TEXT PRIMARY KEY,
	ceremony_id  TEXT NOT NULL,
	round        INTEGER NOT NULL,
	kind         TEXT NOT NULL,
	party_id     TEXT NOT NULL,
	payload      TEXT NOT NULL,
	payload_hash TEXT NOT NULL,
	signature    TEXT NOT NULL,
	prev_hash    TEXT NOT NULL DEFAULT '',
	seq          INTEGER NOT NULL,
	status       TEXT NOT NULL,
	reason       TEXT NOT NULL DEFAULT '',
	received_at  TEXT NOT NULL,
	UNIQUE (ceremony_id, payload_hash)
);
CREATE INDEX IF NOT EXISTS idx_events_ceremony ON events(ceremony_id, seq);

CREATE TABLE IF NOT EXISTS proofs (
	id              TEXT PRIMARY KEY,
	ceremony_id     TEXT NOT NULL UNIQUE,
	rule_id         TEXT NOT NULL,
	rule_name       TEXT NOT NULL,
	threshold       INTEGER NOT NULL,
	total_parties   INTEGER NOT NULL,
	round_count     INTEGER NOT NULL,
	event_count     INTEGER NOT NULL,
	valid_event_ids TEXT NOT NULL,
	root_hash       TEXT NOT NULL,
	party_snapshot  TEXT NOT NULL,
	rule_snapshot   TEXT NOT NULL,
	status          TEXT NOT NULL,
	created_at      TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS rechecks (
	id          TEXT PRIMARY KEY,
	ceremony_id TEXT NOT NULL,
	reason      TEXT NOT NULL,
	event_count INTEGER NOT NULL,
	all_valid   INTEGER NOT NULL,
	created_at  TEXT NOT NULL
);
`
	_, err := s.db.Exec(schema)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return nil
}
