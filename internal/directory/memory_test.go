package directory

import "testing"

func TestUserLifecycle(t *testing.T) {
	store := NewMemoryStore()
	created, err := store.CreateUser(UserInput{Username: "test.user", FirstName: "Test", LastName: "User", Email: "test.user@example.test", Status: StatusActive})
	if err != nil {
		t.Fatal(err)
	}
	if created.DisplayName != "Test User" {
		t.Fatalf("display name = %q", created.DisplayName)
	}
	if got := store.Users("test.user", "active"); len(got) != 1 {
		t.Fatalf("search returned %d users", len(got))
	}
	created.Title = "Updated title"
	_, err = store.UpdateUser(created.ID, UserInput{Username: created.Username, FirstName: created.FirstName, LastName: created.LastName, Email: created.Email, Title: created.Title, Status: StatusDisabled})
	if err != nil {
		t.Fatal(err)
	}
	updated, ok := store.User(created.ID)
	if !ok || updated.Status != StatusDisabled || updated.Title != "Updated title" {
		t.Fatalf("unexpected updated user: %#v", updated)
	}
	if err := store.DeleteUser(created.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.User(created.ID); ok {
		t.Fatal("deleted user still exists")
	}
}

func TestComputerSearch(t *testing.T) {
	store := NewMemoryStore()
	if got := store.Computers("ubuntu", "active"); len(got) != 1 || got[0].Name != "atlas-01" {
		t.Fatalf("unexpected search result: %#v", got)
	}
	if got := store.Computers("", "disabled"); len(got) != 1 {
		t.Fatalf("disabled filter returned %d computers", len(got))
	}
}

func TestServerAndAdministratorEntries(t *testing.T) {
	store := NewMemoryStore()
	info, err := store.ServerInfo()
	if err != nil || !info.Online || info.Name == "" || len(info.Sections) == 0 {
		t.Fatalf("server info = %#v, error = %v", info, err)
	}
	identity, err := store.Authenticate("admin", "development-only")
	if err != nil || identity.ID == "" {
		t.Fatalf("administrator identity = %#v, error = %v", identity, err)
	}
	entry, err := store.Entry(identity.ID)
	if err != nil || entry.DN != identity.DN {
		t.Fatalf("administrator entry = %#v, error = %v", entry, err)
	}
}

func TestMemoryPagination(t *testing.T) {
	store := NewMemoryStore()
	first, err := store.UserPage("", "", PageRequest{Size: 2})
	if err != nil || len(first.Items) != 2 || len(first.NextCookie) == 0 {
		t.Fatalf("first page = %#v, error = %v", first, err)
	}
	second, err := store.UserPage("", "", PageRequest{Size: 2, Cookie: first.NextCookie})
	if err != nil || len(second.Items) != 2 || second.Items[0].ID == first.Items[0].ID {
		t.Fatalf("second page = %#v, error = %v", second, err)
	}
}
