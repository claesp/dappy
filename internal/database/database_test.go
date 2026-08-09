package database

import (
	"os"
	"path/filepath"
	"testing"

	"dappy/internal/audit"
	"dappy/internal/management"
)

func TestSQLiteManagedRootsAndPolicyRevisions(t *testing.T) {
	fileName := filepath.Join(t.TempDir(), "dappy.db")
	db, err := OpenSQLite(t.Context(), fileName)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	root := management.ManagedRoot{ID: "sweden", Name: "Sweden", BaseDN: "ou=Sweden,dc=example,dc=test"}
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
		item := management.PolicyRevision{
			Policy: management.Policy{
				ID: "baseline", Name: "Baseline", RootDN: root.BaseDN,
				Scope: management.ScopeRoot, ScopeDN: root.BaseDN,
				Settings: []management.Setting{{Key: management.SettingMinimumOSVersion, Value: value}},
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

func TestSQLiteStoresListPolicyValues(t *testing.T) {
	db, err := OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "dappy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := management.ManagedRoot{ID: "example", Name: "Example", BaseDN: "dc=example,dc=test"}
	if err := db.PutManagedRoot(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	values := []string{"org.example.auth", "org.example.vpn"}
	if err := db.PutPolicyRevision(t.Context(), management.PolicyRevision{
		Policy:   management.Policy{ID: "applications", Name: "Applications", RootDN: root.BaseDN, Scope: management.ScopeRoot, ScopeDN: root.BaseDN, Settings: []management.Setting{management.NewSetting(management.SettingRequiredApp, values, true)}},
		Revision: 1, RootID: root.ID, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	revisions, err := db.PolicyRevisions(t.Context(), "applications")
	if err != nil {
		t.Fatal(err)
	}
	got := revisions[0].Policy.Settings[0].ValuesList()
	if len(got) != 2 || got[0] != values[0] || got[1] != values[1] {
		t.Fatalf("stored values = %q, want %q", got, values)
	}
}

func TestSQLiteStoresPlatformPolicyValues(t *testing.T) {
	db, err := OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "dappy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := management.ManagedRoot{ID: "example", Name: "Example", BaseDN: "dc=example,dc=test"}
	if err := db.PutManagedRoot(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	setting := management.Setting{Key: management.SettingMinimumOSVersion, Variants: []management.SettingVariant{
		{Platform: management.PlatformApple, Values: []string{"17"}},
		{Platform: management.PlatformAndroid, Values: []string{"12"}},
	}}
	if err := db.PutPolicyRevision(t.Context(), management.PolicyRevision{
		Policy:   management.Policy{ID: "versions", Name: "Versions", RootDN: root.BaseDN, Scope: management.ScopeRoot, ScopeDN: root.BaseDN, Settings: []management.Setting{setting}},
		Revision: 1, RootID: root.ID, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	revisions, err := db.PolicyRevisions(t.Context(), "versions")
	if err != nil {
		t.Fatal(err)
	}
	got := revisions[0].Policy.Settings[0]
	if got.ValuesFor(management.PlatformApple)[0] != "17" || got.ValuesFor(management.PlatformAndroid)[0] != "12" {
		t.Fatalf("stored setting = %#v", got)
	}
}

func TestSQLiteOperationalRepositories(t *testing.T) {
	db, err := OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "dappy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	link := management.DirectoryLink{EntryUUID: "stable-1", Kind: "device", CurrentDN: "cn=device-1,dc=example,dc=test"}
	if err := db.PutDirectoryLink(t.Context(), link); err != nil {
		t.Fatal(err)
	}
	links, err := db.DirectoryLinks(t.Context(), "device")
	if err != nil || len(links) != 1 || links[0].CurrentDN != link.CurrentDN {
		t.Fatalf("DirectoryLinks() = %#v, %v", links, err)
	}
	catalog := management.BuiltInCatalog()
	if err := db.PutCatalog(t.Context(), catalog); err != nil {
		t.Fatal(err)
	}
	storedCatalog, err := db.Catalog(t.Context())
	if err != nil || storedCatalog.ID != catalog.ID {
		t.Fatalf("Catalog() = %#v, %v", storedCatalog, err)
	}
	if err := db.Record(t.Context(), audit.Event{Actor: "admin", Action: "create", TargetType: "policy", TargetID: "one", TargetName: "One", Result: "success"}); err != nil {
		t.Fatal(err)
	}
	events, total, err := db.Events(t.Context(), 25, 0)
	if err != nil || total != 1 || len(events) != 1 || events[0].Actor != "admin" {
		t.Fatalf("Events() = %#v, %d, %v", events, total, err)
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
