package database

import (
	"context"
	"database/sql"
	"fmt"
)

var migrations = []string{
	`CREATE TABLE managed_roots (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		base_dn TEXT NOT NULL UNIQUE COLLATE NOCASE,
		created_at TEXT NOT NULL
	);
	CREATE TABLE policies (
		id TEXT NOT NULL,
		revision INTEGER NOT NULL CHECK (revision > 0),
		name TEXT NOT NULL,
		root_id TEXT NOT NULL REFERENCES managed_roots(id),
		scope TEXT NOT NULL,
		scope_dn TEXT NOT NULL DEFAULT '',
		scope_id TEXT NOT NULL DEFAULT '',
		enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
		created_at TEXT NOT NULL,
		PRIMARY KEY (id, revision)
	);
	CREATE INDEX policies_root_id ON policies(root_id);
	CREATE TABLE policy_settings (
		policy_id TEXT NOT NULL,
		policy_revision INTEGER NOT NULL,
		position INTEGER NOT NULL CHECK (position >= 0),
		name TEXT NOT NULL,
		value TEXT NOT NULL,
		PRIMARY KEY (policy_id, policy_revision, position),
		FOREIGN KEY (policy_id, policy_revision) REFERENCES policies(id, revision) ON DELETE CASCADE
	);`,
	`CREATE TABLE directory_links (
		entry_uuid TEXT PRIMARY KEY,
		entry_kind TEXT NOT NULL,
		current_dn TEXT NOT NULL,
		last_seen_at TEXT NOT NULL,
		missing_since TEXT
	);
	CREATE INDEX directory_links_kind ON directory_links(entry_kind);
	CREATE TABLE policy_catalogs (
		id TEXT NOT NULL,
		revision TEXT NOT NULL,
		document TEXT NOT NULL,
		imported_at TEXT NOT NULL,
		PRIMARY KEY (id, revision)
	);
	CREATE TABLE audit_events (
		id TEXT PRIMARY KEY,
		actor TEXT NOT NULL,
		action TEXT NOT NULL,
		target_type TEXT NOT NULL,
		target_id TEXT NOT NULL,
		target_name TEXT NOT NULL,
		result TEXT NOT NULL,
		detail TEXT NOT NULL,
		created_at TEXT NOT NULL
	);
	CREATE INDEX audit_events_created_at ON audit_events(created_at DESC);`,
	`ALTER TABLE policies ADD COLUMN created_by TEXT NOT NULL DEFAULT 'system';`,
}

func (d *Database) migrate(ctx context.Context) error {
	if _, err := d.sql.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		return fmt.Errorf("create migration table: %w", err)
	}
	for index, statement := range migrations {
		version := index + 1
		var exists int
		err := d.sql.QueryRowContext(ctx, `SELECT 1 FROM schema_migrations WHERE version = ?`, version).Scan(&exists)
		if err == nil {
			continue
		}
		if err != sql.ErrNoRows {
			return fmt.Errorf("read migration version %d: %w", version, err)
		}
		tx, err := d.sql.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %d: %w", version, err)
		}
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration %d: %w", version, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`, version, nowText()); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %d: %w", version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", version, err)
		}
	}
	return nil
}

func nowText() string { return timeNow().UTC().Format(timeFormat) }
