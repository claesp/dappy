package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"dappy/internal/management"
)

const timeFormat = time.RFC3339Nano
const listValuePrefix = "dappy:list:"
const settingValuePrefix = "dappy:setting:"

var timeNow = time.Now

var (
	_ management.RootRepository   = (*Database)(nil)
	_ management.PolicyRepository = (*Database)(nil)
)

func (d *Database) PutManagedRoot(ctx context.Context, root management.ManagedRoot) error {
	if root.ID == "" || root.Name == "" || root.BaseDN == "" {
		return errors.New("managed root identifier, name, and base DN are required")
	}
	if root.CreatedAt.IsZero() {
		root.CreatedAt = timeNow().UTC()
	}
	_, err := d.sql.ExecContext(ctx, `INSERT INTO managed_roots (id, name, base_dn, created_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET name = excluded.name, base_dn = excluded.base_dn`,
		root.ID, root.Name, root.BaseDN, root.CreatedAt.Format(timeFormat))
	if err != nil {
		return fmt.Errorf("store managed root: %w", err)
	}
	return nil
}

func (d *Database) ManagedRoots(ctx context.Context) ([]management.ManagedRoot, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT id, name, base_dn, created_at FROM managed_roots ORDER BY name, id`)
	if err != nil {
		return nil, fmt.Errorf("query managed roots: %w", err)
	}
	defer rows.Close()
	roots := []management.ManagedRoot{}
	for rows.Next() {
		var root management.ManagedRoot
		var createdAt string
		if err := rows.Scan(&root.ID, &root.Name, &root.BaseDN, &createdAt); err != nil {
			return nil, fmt.Errorf("scan managed root: %w", err)
		}
		root.CreatedAt, err = time.Parse(timeFormat, createdAt)
		if err != nil {
			return nil, fmt.Errorf("parse managed root creation time: %w", err)
		}
		roots = append(roots, root)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate managed roots: %w", err)
	}
	return roots, nil
}

func (d *Database) DeleteManagedRoot(ctx context.Context, id string) error {
	result, err := d.sql.ExecContext(ctx, `DELETE FROM managed_roots WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete managed root: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted root count: %w", err)
	}
	if count == 0 {
		return errors.New("managed root not found")
	}
	return nil
}

func (d *Database) PutPolicyRevision(ctx context.Context, revision management.PolicyRevision) error {
	if revision.Policy.ID == "" || revision.Policy.Name == "" || revision.RootID == "" || revision.Revision < 1 {
		return errors.New("policy identifier, name, root, and positive revision are required")
	}
	if revision.CreatedAt.IsZero() {
		revision.CreatedAt = timeNow().UTC()
	}
	if revision.CreatedBy == "" {
		revision.CreatedBy = "system"
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin policy revision: %w", err)
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO policies
		(id, revision, name, root_id, scope, scope_dn, scope_id, enabled, created_at, created_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, revision.Policy.ID, revision.Revision,
		revision.Policy.Name, revision.RootID, revision.Policy.Scope, revision.Policy.ScopeDN,
		revision.Policy.ScopeID, revision.Enabled, revision.CreatedAt.Format(timeFormat), revision.CreatedBy)
	if err != nil {
		return fmt.Errorf("store policy revision: %w", err)
	}
	for position, setting := range revision.Policy.Settings {
		value := setting.Value
		if len(setting.Variants) > 0 {
			document, err := json.Marshal(setting)
			if err != nil {
				return fmt.Errorf("encode policy setting variants: %w", err)
			}
			value = settingValuePrefix + string(document)
		} else if setting.Values != nil {
			document, err := json.Marshal(setting.Values)
			if err != nil {
				return fmt.Errorf("encode policy setting values: %w", err)
			}
			value = listValuePrefix + string(document)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO policy_settings
			(policy_id, policy_revision, position, name, value) VALUES (?, ?, ?, ?, ?)`,
			revision.Policy.ID, revision.Revision, position, setting.Key, value); err != nil {
			return fmt.Errorf("store policy setting: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit policy revision: %w", err)
	}
	return nil
}

func (d *Database) Policies(ctx context.Context, rootID string) ([]management.PolicyRevision, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT p.id, p.revision, p.name, r.base_dn, p.scope, p.scope_dn,
		p.scope_id, p.enabled, p.created_at FROM policies p JOIN managed_roots r ON r.id = p.root_id
		JOIN (SELECT id, MAX(revision) AS revision FROM policies GROUP BY id) latest
		ON latest.id = p.id AND latest.revision = p.revision WHERE p.root_id = ? ORDER BY p.name, p.id`, rootID)
	if err != nil {
		return nil, fmt.Errorf("query policies: %w", err)
	}
	defer rows.Close()
	revisions := []management.PolicyRevision{}
	for rows.Next() {
		var revision management.PolicyRevision
		var enabled int
		var createdAt string
		revision.RootID = rootID
		if err := rows.Scan(&revision.Policy.ID, &revision.Revision, &revision.Policy.Name,
			&revision.Policy.RootDN, &revision.Policy.Scope, &revision.Policy.ScopeDN,
			&revision.Policy.ScopeID, &enabled, &createdAt); err != nil {
			return nil, fmt.Errorf("scan policy: %w", err)
		}
		revision.Enabled = enabled == 1
		revision.CreatedAt, err = time.Parse(timeFormat, createdAt)
		if err != nil {
			return nil, fmt.Errorf("parse policy creation time: %w", err)
		}
		revisions = append(revisions, revision)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate policies: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close policy rows: %w", err)
	}
	for index := range revisions {
		settings, err := d.policySettings(ctx, revisions[index].Policy.ID, revisions[index].Revision)
		if err != nil {
			return nil, err
		}
		revisions[index].Policy.Settings = settings
	}
	return revisions, nil
}

func (d *Database) PolicyRevisions(ctx context.Context, policyID string) ([]management.PolicyRevision, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT p.id, p.revision, p.name, p.root_id, r.base_dn, p.scope,
		p.scope_dn, p.scope_id, p.enabled, p.created_at, p.created_by FROM policies p JOIN managed_roots r ON r.id = p.root_id
		WHERE p.id = ? ORDER BY p.revision DESC`, policyID)
	if err != nil {
		return nil, fmt.Errorf("query policy revisions: %w", err)
	}
	defer rows.Close()
	revisions := []management.PolicyRevision{}
	for rows.Next() {
		var revision management.PolicyRevision
		var enabled int
		var createdAt string
		if err := rows.Scan(&revision.Policy.ID, &revision.Revision, &revision.Policy.Name, &revision.RootID,
			&revision.Policy.RootDN, &revision.Policy.Scope, &revision.Policy.ScopeDN,
			&revision.Policy.ScopeID, &enabled, &createdAt, &revision.CreatedBy); err != nil {
			return nil, fmt.Errorf("scan policy revision: %w", err)
		}
		revision.Enabled = enabled == 1
		revision.CreatedAt, err = time.Parse(timeFormat, createdAt)
		if err != nil {
			return nil, fmt.Errorf("parse policy revision time: %w", err)
		}
		revisions = append(revisions, revision)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate policy revisions: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close policy revision rows: %w", err)
	}
	for index := range revisions {
		settings, err := d.policySettings(ctx, revisions[index].Policy.ID, revisions[index].Revision)
		if err != nil {
			return nil, err
		}
		revisions[index].Policy.Settings = settings
	}
	return revisions, nil
}

func (d *Database) policySettings(ctx context.Context, policyID string, revision int) ([]management.Setting, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT name, value FROM policy_settings
		WHERE policy_id = ? AND policy_revision = ? ORDER BY position`, policyID, revision)
	if err != nil {
		return nil, fmt.Errorf("query policy settings: %w", err)
	}
	defer rows.Close()
	settings := []management.Setting{}
	for rows.Next() {
		var setting management.Setting
		var value string
		if err := rows.Scan(&setting.Key, &value); err != nil {
			return nil, fmt.Errorf("scan policy setting: %w", err)
		}
		if strings.HasPrefix(value, settingValuePrefix) {
			if err := json.Unmarshal([]byte(strings.TrimPrefix(value, settingValuePrefix)), &setting); err != nil {
				return nil, fmt.Errorf("decode policy setting variants: %w", err)
			}
		} else if strings.HasPrefix(value, listValuePrefix) {
			if err := json.Unmarshal([]byte(strings.TrimPrefix(value, listValuePrefix)), &setting.Values); err != nil {
				return nil, fmt.Errorf("decode policy setting values: %w", err)
			}
		} else {
			setting.Value = value
		}
		settings = append(settings, setting)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate policy settings: %w", err)
	}
	return settings, nil
}
