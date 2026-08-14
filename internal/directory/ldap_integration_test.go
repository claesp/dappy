//go:build integration

package directory

import (
	"os"
	"testing"
)

func TestLDAPStoreIntegration(t *testing.T) {
	url := os.Getenv("DAPPY_TEST_LDAP_URL")
	if url == "" {
		t.Skip("DAPPY_TEST_LDAP_URL is not set")
	}
	store, err := NewLDAPStore(LDAPConfig{URL: url, BaseDN: "dc=example,dc=test", BindDN: "cn=admin,dc=example,dc=test", BindPassword: "development-only", CAFile: os.Getenv("DAPPY_TEST_LDAP_CA_FILE")})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.Schema().ObjectClasses) == 0 || len(store.Schema().AttributeTypes) == 0 {
		t.Fatal("schema catalog is empty")
	}
	identity, err := store.Authenticate("admin", "development-only")
	if err != nil || identity.DN == "" || identity.ID == "" {
		t.Fatalf("administrator login failed: %v", err)
	}
	adminEntry, err := store.Entry(identity.ID)
	if err != nil || adminEntry.DN != identity.DN {
		t.Fatalf("administrator entry failed: %#v, %v", adminEntry, err)
	}
	for _, field := range adminEntry.Fields {
		if field.Name == "entryUUID" && len(field.Values) > 0 {
			stableEntry, err := store.EntryByUUID(field.Values[0])
			if err != nil || stableEntry.DN != adminEntry.DN {
				t.Fatalf("stable entry lookup failed: %#v, %v", stableEntry, err)
			}
		}
	}
	serverInfo, err := store.ServerInfo()
	if err != nil || !serverInfo.Online || serverInfo.Name == "" || len(serverInfo.Sections) != 2 {
		t.Fatalf("server information failed: %#v, %v", serverInfo, err)
	}
	children, err := store.ChildEntryPage(store.Schema().BaseDN, "", nil, PageRequest{Size: 50})
	if err != nil || len(children.Items) == 0 || len(children.Items) > 50 {
		t.Fatalf("directory children = %#v, error = %v", children, err)
	}
	foundOtherEntry := false
	for _, child := range children.Items {
		if child.DN == identity.DN {
			foundOtherEntry = true
			break
		}
	}
	if !foundOtherEntry {
		t.Fatal("directory children do not include the administrator entry")
	}
	firstPage, err := store.UserPage("", "", PageRequest{Size: 25})
	if err != nil || len(firstPage.Items) != 25 || len(firstPage.NextCookie) == 0 {
		t.Fatalf("first user page failed: %d items, %v", len(firstPage.Items), err)
	}
	secondPage, err := store.UserPage("", "", PageRequest{Size: 25, Cookie: firstPage.NextCookie})
	if err != nil || len(secondPage.Items) != 25 || secondPage.Items[0].ID == firstPage.Items[0].ID {
		t.Fatalf("second user page failed: %d items, %v", len(secondPage.Items), err)
	}
	groupPage, err := store.GroupPage("", PageRequest{Size: 25})
	if err != nil || len(groupPage.Items) != 25 || len(groupPage.NextCookie) == 0 {
		t.Fatalf("first Group page failed: %d items, %v", len(groupPage.Items), err)
	}
	group, ok := store.Group(groupPage.Items[0].ID)
	if !ok || group.MemberCount == 0 || len(group.Members) == 0 {
		t.Fatalf("Group detail failed: %#v", group)
	}
	entries, err := store.Entries("maya")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("search returned %d entries", len(entries))
	}
	created, err := store.CreateEntry("dc=example,dc=test", []string{"organizationalUnit"}, "ou", map[string][]string{"ou": {"Dappy integration test"}, "description": {"Created by an integration test"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.DeleteEntry(created.ID) })
	updated, err := store.UpdateEntry(created.ID, map[string][]string{"ou": {"Dappy integration test"}, "description": {"Updated by an integration test"}})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, field := range updated.Fields {
		if field.Name == "description" && len(field.Values) == 1 && field.Values[0] == "Updated by an integration test" {
			found = true
		}
	}
	if !found {
		t.Fatal("generic entry update was not stored")
	}
}
