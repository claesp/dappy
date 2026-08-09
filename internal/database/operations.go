package database

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"dappy/internal/audit"
	"dappy/internal/management"
)

func (d *Database) PutDirectoryLink(ctx context.Context, link management.DirectoryLink) error {
	if link.EntryUUID == "" || link.Kind == "" || link.CurrentDN == "" {
		return errors.New("directory link identifier, kind, and current DN are required")
	}
	if link.LastSeenAt.IsZero() {
		link.LastSeenAt = timeNow().UTC()
	}
	_, err := d.sql.ExecContext(ctx, `INSERT INTO directory_links (entry_uuid, entry_kind, current_dn, last_seen_at, missing_since)
		VALUES (?, ?, ?, ?, NULL) ON CONFLICT(entry_uuid) DO UPDATE SET entry_kind = excluded.entry_kind,
		current_dn = excluded.current_dn, last_seen_at = excluded.last_seen_at, missing_since = NULL`,
		link.EntryUUID, link.Kind, link.CurrentDN, link.LastSeenAt.Format(timeFormat))
	if err != nil {
		return fmt.Errorf("store directory link: %w", err)
	}
	return nil
}

func (d *Database) DirectoryLinks(ctx context.Context, kind string) ([]management.DirectoryLink, error) {
	query := `SELECT entry_uuid, entry_kind, current_dn, last_seen_at, missing_since FROM directory_links`
	args := []any{}
	if kind != "" {
		query += ` WHERE entry_kind = ?`
		args = append(args, kind)
	}
	query += ` ORDER BY current_dn COLLATE NOCASE`
	rows, err := d.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query directory links: %w", err)
	}
	defer rows.Close()
	links := []management.DirectoryLink{}
	for rows.Next() {
		var link management.DirectoryLink
		var lastSeen string
		var missing *string
		if err := rows.Scan(&link.EntryUUID, &link.Kind, &link.CurrentDN, &lastSeen, &missing); err != nil {
			return nil, fmt.Errorf("scan directory link: %w", err)
		}
		link.LastSeenAt, err = time.Parse(timeFormat, lastSeen)
		if err != nil {
			return nil, fmt.Errorf("parse directory link time: %w", err)
		}
		if missing != nil {
			parsed, err := time.Parse(timeFormat, *missing)
			if err != nil {
				return nil, fmt.Errorf("parse missing directory link time: %w", err)
			}
			link.MissingSince = &parsed
		}
		links = append(links, link)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate directory links: %w", err)
	}
	return links, nil
}

func (d *Database) MarkDirectoryLinkMissing(ctx context.Context, entryUUID string, missingAt time.Time) error {
	if missingAt.IsZero() {
		missingAt = timeNow().UTC()
	}
	_, err := d.sql.ExecContext(ctx, `UPDATE directory_links SET missing_since = COALESCE(missing_since, ?) WHERE entry_uuid = ?`, missingAt.Format(timeFormat), entryUUID)
	if err != nil {
		return fmt.Errorf("mark directory link missing: %w", err)
	}
	return nil
}

func (d *Database) PutCatalog(ctx context.Context, catalog management.Catalog) error {
	if err := catalog.Validate(); err != nil {
		return err
	}
	document, err := json.Marshal(catalog)
	if err != nil {
		return fmt.Errorf("encode policy catalog: %w", err)
	}
	_, err = d.sql.ExecContext(ctx, `INSERT INTO policy_catalogs (id, revision, document, imported_at)
		VALUES (?, ?, ?, ?) ON CONFLICT(id, revision) DO UPDATE SET document = excluded.document, imported_at = excluded.imported_at`,
		catalog.ID, catalog.Revision, string(document), nowText())
	if err != nil {
		return fmt.Errorf("store policy catalog: %w", err)
	}
	return nil
}

func (d *Database) Catalog(ctx context.Context) (management.Catalog, error) {
	var document string
	err := d.sql.QueryRowContext(ctx, `SELECT document FROM policy_catalogs ORDER BY imported_at DESC LIMIT 1`).Scan(&document)
	if errors.Is(err, sql.ErrNoRows) {
		return management.BuiltInCatalog(), nil
	}
	if err != nil {
		return management.Catalog{}, fmt.Errorf("read policy catalog: %w", err)
	}
	return management.ParseCatalog([]byte(document))
}

func (d *Database) Record(ctx context.Context, event audit.Event) error {
	if event.ID == "" {
		value := make([]byte, 16)
		if _, err := rand.Read(value); err != nil {
			return fmt.Errorf("create audit identifier: %w", err)
		}
		event.ID = hex.EncodeToString(value)
	}
	if event.CreatedAt.IsZero() {
		event.CreatedAt = timeNow().UTC()
	}
	_, err := d.sql.ExecContext(ctx, `INSERT INTO audit_events
		(id, actor, action, target_type, target_id, target_name, result, detail, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, event.ID, event.Actor, event.Action, event.TargetType,
		event.TargetID, event.TargetName, event.Result, event.Detail, event.CreatedAt.Format(timeFormat))
	if err != nil {
		return fmt.Errorf("store audit event: %w", err)
	}
	return nil
}

func (d *Database) Events(ctx context.Context, limit, offset int) ([]audit.Event, int, error) {
	if limit < 1 || limit > 100 {
		limit = 25
	}
	if offset < 0 {
		offset = 0
	}
	var total int
	if err := d.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count audit events: %w", err)
	}
	rows, err := d.sql.QueryContext(ctx, `SELECT id, actor, action, target_type, target_id, target_name,
		result, detail, created_at FROM audit_events ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("query audit events: %w", err)
	}
	defer rows.Close()
	events := []audit.Event{}
	for rows.Next() {
		var event audit.Event
		var createdAt string
		if err := rows.Scan(&event.ID, &event.Actor, &event.Action, &event.TargetType, &event.TargetID,
			&event.TargetName, &event.Result, &event.Detail, &createdAt); err != nil {
			return nil, 0, fmt.Errorf("scan audit event: %w", err)
		}
		event.CreatedAt, err = time.Parse(timeFormat, createdAt)
		if err != nil {
			return nil, 0, fmt.Errorf("parse audit event time: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate audit events: %w", err)
	}
	return events, total, nil
}

var _ audit.Repository = (*Database)(nil)
var _ management.LinkRepository = (*Database)(nil)
var _ management.CatalogRepository = (*Database)(nil)
