package database

import (
	"os"
	"path/filepath"
	"testing"

	"dappy/internal/mdm"
)

func TestSQLiteManagedRootsAndPolicyRevisions(t *testing.T) {
	fileName := filepath.Join(t.TempDir(), "dappy.db")
	db, err := OpenSQLite(t.Context(), fileName)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	root := mdm.ManagedRoot{ID: "sweden", Name: "Sweden", BaseDN: "ou=Sweden,dc=example,dc=test"}
	if err := db.PutManagedRoot(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	roots, err := db.ManagedRoots(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(roots) != 1 || roots[0].BaseDN != root.BaseDN {
		t.Fatalf("ManagedRoots() = %#v", roots)
	}

	for revision, value := range []string{"17.0", "18.0"} {
		item := mdm.PolicyRevision{
			Policy: mdm.Policy{
				ID: "baseline", Name: "Baseline", RootDN: root.BaseDN,
				Scope: mdm.ScopeRoot, ScopeDN: root.BaseDN,
				Settings: []mdm.Setting{{Key: mdm.SettingMinimumOSVersion, Value: value}},
			},
			Revision: revision + 1, RootID: root.ID, Enabled: true,
		}
		if err := db.PutPolicyRevision(t.Context(), item); err != nil {
			t.Fatal(err)
		}
	}
	policies, err := db.Policies(t.Context(), root.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(policies) != 1 || policies[0].Revision != 2 || policies[0].Policy.Settings[0].Value != "18.0" {
		t.Fatalf("Policies() = %#v", policies)
	}
}

func TestSQLiteReopensAppliedMigrations(t *testing.T) {
	fileName := filepath.Join(t.TempDir(), "dappy.db")
	first, err := OpenSQLite(t.Context(), fileName)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := OpenSQLite(t.Context(), fileName)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = second.Close() })
	if err := second.Ping(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestSQLiteFileIsPrivate(t *testing.T) {
	fileName := filepath.Join(t.TempDir(), "data", "dappy.db")
	db, err := OpenSQLite(t.Context(), fileName)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	info, err := filepath.Glob(fileName)
	if err != nil || len(info) != 1 {
		t.Fatalf("database file not found: %v", err)
	}
	fileInfo, err := os.Stat(fileName)
	if err != nil {
		t.Fatal(err)
	}
	if fileInfo.Mode().Perm() != 0o600 {
		t.Fatalf("database permissions = %o, want 600", fileInfo.Mode().Perm())
	}
}
