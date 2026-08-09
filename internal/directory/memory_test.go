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
