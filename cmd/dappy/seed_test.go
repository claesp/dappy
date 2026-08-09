package main

import (
	"path/filepath"
	"testing"

	"dappy/internal/database"
)

func TestSeedOperationalDataIsRepeatable(t *testing.T) {
	db, err := database.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "dappy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	for range 2 {
		if err := seedOperationalData(t.Context(), db, "dc=example,dc=test", "primary", true); err != nil {
			t.Fatal(err)
		}
	}
	roots, err := db.ManagedRoots(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(roots) != 2 {
		t.Fatalf("ManagedRoots() has %d roots", len(roots))
	}
	counts := map[string]int{}
	for _, root := range roots {
		policies, err := db.Policies(t.Context(), root.ID)
		if err != nil {
			t.Fatal(err)
		}
		counts[root.ID] = len(policies)
	}
	if counts["primary"] != 2 || counts["development-nordic-devices"] != 5 {
		t.Fatalf("policy counts = %#v", counts)
	}
}

func TestSeedOperationalDataUsesOneRootOutsideDevelopment(t *testing.T) {
	db, err := database.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "dappy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := seedOperationalData(t.Context(), db, "dc=example,dc=test", "primary", false); err != nil {
		t.Fatal(err)
	}
	roots, err := db.ManagedRoots(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	policies, err := db.Policies(t.Context(), "primary")
	if err != nil {
		t.Fatal(err)
	}
	if len(roots) != 1 || len(policies) != 1 {
		t.Fatalf("seed has %d roots and %d policies", len(roots), len(policies))
	}
}
