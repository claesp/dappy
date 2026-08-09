// Package database owns Dappy's operational SQL database.
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type Database struct {
	sql *sql.DB
}

func OpenSQLite(ctx context.Context, fileName string) (*Database, error) {
	if fileName == "" {
		return nil, errors.New("SQLite database path is required")
	}
	absolute, err := filepath.Abs(fileName)
	if err != nil {
		return nil, fmt.Errorf("resolve SQLite database path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(absolute), 0o700); err != nil {
		return nil, fmt.Errorf("create SQLite database directory: %w", err)
	}
	dsn := (&url.URL{Scheme: "file", Path: absolute, RawQuery: "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open SQLite database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxIdleTime(5 * time.Minute)
	database := &Database{sql: db}
	if err := database.Ping(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := os.Chmod(absolute, 0o600); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("protect SQLite database: %w", err)
	}
	if err := database.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return database, nil
}

func (d *Database) Close() error {
	return d.sql.Close()
}

func (d *Database) Ping(ctx context.Context) error {
	if err := d.sql.PingContext(ctx); err != nil {
		return fmt.Errorf("ping operational database: %w", err)
	}
	return nil
}
