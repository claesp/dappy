package directory

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

var ErrNotFound = errors.New("directory entry not found")

type MemoryStore struct {
	mu        sync.RWMutex
	users     []User
	groups    []Group
	computers []Computer
	nextID    int
}

func NewMemoryStore() *MemoryStore {
	now := time.Now()
	return &MemoryStore{
		nextID: 20,
		users: []User{
			{ID: "u-101", Username: "maya.chen", FirstName: "Maya", LastName: "Chen", DisplayName: "Maya Chen", Email: "maya.chen@example.test", Department: "Engineering", Title: "Platform Engineer", Phone: "+46 70 555 01 18", Status: StatusActive, Groups: []string{"engineering", "vpn-users", "sudo-platform"}, CreatedAt: now.AddDate(-2, -3, 0), LastLogin: now.Add(-18 * time.Minute)},
			{ID: "u-102", Username: "oskar.lind", FirstName: "Oskar", LastName: "Lind", DisplayName: "Oskar Lind", Email: "oskar.lind@example.test", Department: "Operations", Title: "Systems Administrator", Phone: "+46 70 555 02 41", Status: StatusActive, Groups: []string{"operations", "vpn-users"}, CreatedAt: now.AddDate(-1, -7, 0), LastLogin: now.Add(-2 * time.Hour)},
			{ID: "u-103", Username: "amina.yusuf", FirstName: "Amina", LastName: "Yusuf", DisplayName: "Amina Yusuf", Email: "amina.yusuf@example.test", Department: "Finance", Title: "Financial Controller", Phone: "+46 70 555 03 62", Status: StatusActive, Groups: []string{"finance", "erp-users"}, CreatedAt: now.AddDate(-3, 0, 0), LastLogin: now.Add(-26 * time.Hour)},
			{ID: "u-104", Username: "noah.williams", FirstName: "Noah", LastName: "Williams", DisplayName: "Noah Williams", Email: "noah.williams@example.test", Department: "People", Title: "People Partner", Phone: "+46 70 555 04 93", Status: StatusDisabled, Groups: []string{"people"}, CreatedAt: now.AddDate(-2, -10, 0), LastLogin: now.AddDate(0, -2, 0)},
			{ID: "u-105", Username: "sara.berg", FirstName: "Sara", LastName: "Berg", DisplayName: "Sara Berg", Email: "sara.berg@example.test", Department: "Design", Title: "Product Designer", Phone: "+46 70 555 05 34", Status: StatusActive, Groups: []string{"design", "vpn-users"}, CreatedAt: now.AddDate(0, -8, 0), LastLogin: now.Add(-44 * time.Minute)},
			{ID: "u-106", Username: "leo.martin", FirstName: "Leo", LastName: "Martin", DisplayName: "Leo Martin", Email: "leo.martin@example.test", Department: "Sales", Title: "Account Executive", Phone: "+46 70 555 06 55", Status: StatusActive, Groups: []string{"sales", "crm-users"}, CreatedAt: now.AddDate(-1, -2, 0), LastLogin: now.Add(-7 * time.Hour)},
		},
		groups: []Group{
			{ID: "g-301", DN: "cn=platform-team,ou=groups,fake", Name: "Platform team", Description: "People who maintain the platform", Type: "Group of names", MemberCount: 2, Members: []GroupMember{{ID: "u-101", Name: "Maya Chen", Username: "maya.chen", Person: true}, {ID: "u-102", Name: "Oskar Lind", Username: "oskar.lind", Person: true}}},
			{ID: "g-302", DN: "cn=vpn-users,ou=groups,fake", Name: "VPN users", Description: "People who can use the private network", Type: "POSIX group", MemberCount: 3, Members: []GroupMember{{ID: "u-101", Name: "Maya Chen", Username: "maya.chen", Person: true}, {ID: "u-102", Name: "Oskar Lind", Username: "oskar.lind", Person: true}, {ID: "u-105", Name: "Sara Berg", Username: "sara.berg", Person: true}}},
		},
		computers: []Computer{
			{ID: "c-201", Name: "atlas-01", FQDN: "atlas-01.example.test", IPAddress: "10.20.1.11", OS: "Ubuntu 24.04 LTS", Owner: "Maya Chen", Location: "Stockholm · Rack A3", Status: StatusActive, LastSeen: now.Add(-4 * time.Minute), Description: "Primary build worker"},
			{ID: "c-202", Name: "fjord-07", FQDN: "fjord-07.example.test", IPAddress: "10.20.2.37", OS: "Fedora 42", Owner: "Sara Berg", Location: "Stockholm · Studio", Status: StatusActive, LastSeen: now.Add(-21 * time.Minute), Description: "Design workstation"},
			{ID: "c-203", Name: "ledger-02", FQDN: "ledger-02.example.test", IPAddress: "10.20.3.12", OS: "Rocky Linux 9", Owner: "Amina Yusuf", Location: "Stockholm · Finance", Status: StatusActive, LastSeen: now.Add(-2 * time.Hour), Description: "Finance reporting client"},
			{ID: "c-204", Name: "old-nas-01", FQDN: "old-nas-01.example.test", IPAddress: "10.20.9.20", OS: "Debian 11", Owner: "IT Operations", Location: "Stockholm · Rack C1", Status: StatusDisabled, LastSeen: now.AddDate(0, 0, -32), Description: "Decommission pending"},
		},
	}
}

func (s *MemoryStore) Schema() SchemaInfo {
	return SchemaInfo{BaseDN: "fake", PeopleDN: "fake", ComputersDN: "fake", PersonClass: "fake person", ComputerClass: "fake computer", GroupClasses: []GroupClass{{Name: "fake group", MemberAttributes: []string{"member"}}}}
}

func (s *MemoryStore) ServerInfo() (ServerInfo, error) {
	return ServerInfo{Name: "Fake development directory", URL: "memory", BaseDN: "fake", SchemaDN: "fake", Online: true, Sections: []ServerSection{{Name: "Server information", Attributes: []ServerAttribute{{Name: "description", Label: "Description", Values: []string{"In-memory development data"}}}}}}, nil
}

func (s *MemoryStore) Entries(query string) ([]DirectoryEntry, error) { return nil, nil }
func (s *MemoryStore) EntryPage(string, []string, PageRequest) (Page[DirectoryEntry], error) {
	return Page[DirectoryEntry]{}, nil
}
func (s *MemoryStore) ChildEntryPage(string, string, []string, PageRequest) (Page[DirectoryEntry], error) {
	return Page[DirectoryEntry]{}, nil
}
func (s *MemoryStore) Entry(id string) (DirectoryEntry, error) {
	if id == "admin" {
		return DirectoryEntry{ID: "admin", DN: "cn=admin,fake", Name: "Directory administrator", ObjectClasses: []string{"organizationalRole"}, Fields: []EntryField{{Name: "cn", Label: "Name", Values: []string{"Directory administrator"}}}}, nil
	}
	return DirectoryEntry{}, ErrNotFound
}
func (s *MemoryStore) EntryByUUID(string) (DirectoryEntry, error) {
	return DirectoryEntry{}, ErrNotFound
}
func (s *MemoryStore) CreateEntry(string, []string, string, map[string][]string) (DirectoryEntry, error) {
	return DirectoryEntry{}, errors.New("generic entries are unavailable in the fake store")
}
func (s *MemoryStore) UpdateEntry(string, map[string][]string) (DirectoryEntry, error) {
	return DirectoryEntry{}, ErrNotFound
}
func (s *MemoryStore) DeleteEntry(string) error { return ErrNotFound }

func (s *MemoryStore) Authenticate(identifier, password string) (Identity, error) {
	if identifier == "admin" && password == "development-only" {
		return Identity{ID: "admin", DN: "cn=admin,fake", Name: "Directory administrator", Username: "admin"}, nil
	}
	return Identity{}, errors.New("invalid credentials")
}

func (s *MemoryStore) Users(query, status string) []User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]User, 0, len(s.users))
	for _, user := range s.users {
		if matches(query, user.Username, user.DisplayName, user.Email, user.Department) && matchesStatus(status, user.Status) {
			result = append(result, user)
		}
	}
	slices.SortFunc(result, func(a, b User) int { return strings.Compare(a.DisplayName, b.DisplayName) })
	return result
}

func (s *MemoryStore) UserPage(query, status string, request PageRequest) (Page[User], error) {
	return slicePage(s.Users(query, status), request), nil
}

func (s *MemoryStore) User(id string) (User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, v := range s.users {
		if v.ID == id {
			return v, true
		}
	}
	return User{}, false
}
func (s *MemoryStore) CreateUser(in UserInput) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	v := User{ID: fmt.Sprintf("u-%d", s.nextID), Username: in.Username, FirstName: in.FirstName, LastName: in.LastName, DisplayName: strings.TrimSpace(in.FirstName + " " + in.LastName), Email: in.Email, Department: in.Department, Title: in.Title, Phone: in.Phone, Status: in.Status, Groups: []string{"all-users"}, CreatedAt: time.Now(), UIDNumber: in.UIDNumber, GIDNumber: in.GIDNumber, HomeFolder: in.HomeFolder, LoginShell: in.LoginShell}
	s.users = append(s.users, v)
	return v, nil
}
func (s *MemoryStore) UpdateUser(id string, in UserInput) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.users {
		if s.users[i].ID == id {
			old := s.users[i]
			old.Username = in.Username
			old.FirstName = in.FirstName
			old.LastName = in.LastName
			old.DisplayName = strings.TrimSpace(in.FirstName + " " + in.LastName)
			old.Email = in.Email
			old.Department = in.Department
			old.Title = in.Title
			old.Phone = in.Phone
			old.UIDNumber = in.UIDNumber
			old.GIDNumber = in.GIDNumber
			old.HomeFolder = in.HomeFolder
			old.LoginShell = in.LoginShell
			old.Status = in.Status
			s.users[i] = old
			return old, nil
		}
	}
	return User{}, ErrNotFound
}
func (s *MemoryStore) DeleteUser(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.users {
		if s.users[i].ID == id {
			s.users = append(s.users[:i], s.users[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}

func (s *MemoryStore) GroupPage(query string, request PageRequest) (Page[Group], error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	groups := make([]Group, 0, len(s.groups))
	for _, group := range s.groups {
		if matches(query, group.Name, group.Description, group.Type) {
			groups = append(groups, group)
		}
	}
	slices.SortFunc(groups, func(a, b Group) int { return strings.Compare(a.Name, b.Name) })
	return slicePage(groups, request), nil
}

func (s *MemoryStore) Group(id string) (Group, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, group := range s.groups {
		if group.ID == id {
			return group, true
		}
	}
	return Group{}, false
}

func (s *MemoryStore) Computers(query, status string) []Computer {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Computer, 0, len(s.computers))
	for _, v := range s.computers {
		if matches(query, v.Name, v.FQDN, v.IPAddress, v.Owner, v.OS) && matchesStatus(status, v.Status) {
			result = append(result, v)
		}
	}
	slices.SortFunc(result, func(a, b Computer) int { return strings.Compare(a.Name, b.Name) })
	return result
}

func (s *MemoryStore) ComputerPage(query, status string, request PageRequest) (Page[Computer], error) {
	return slicePage(s.Computers(query, status), request), nil
}
func (s *MemoryStore) Computer(id string) (Computer, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, v := range s.computers {
		if v.ID == id {
			return v, true
		}
	}
	return Computer{}, false
}
func (s *MemoryStore) CreateComputer(in ComputerInput) (Computer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	v := Computer{ID: fmt.Sprintf("c-%d", s.nextID), Name: in.Name, FQDN: in.FQDN, IPAddress: in.IPAddress, OS: in.OS, Owner: in.Owner, Location: in.Location, Status: in.Status, LastSeen: time.Now(), Description: in.Description}
	s.computers = append(s.computers, v)
	return v, nil
}
func (s *MemoryStore) UpdateComputer(id string, in ComputerInput) (Computer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.computers {
		if s.computers[i].ID == id {
			old := s.computers[i]
			old.Name = in.Name
			old.FQDN = in.FQDN
			old.IPAddress = in.IPAddress
			old.OS = in.OS
			old.Owner = in.Owner
			old.Location = in.Location
			old.Status = in.Status
			old.Description = in.Description
			s.computers[i] = old
			return old, nil
		}
	}
	return Computer{}, ErrNotFound
}
func (s *MemoryStore) DeleteComputer(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.computers {
		if s.computers[i].ID == id {
			s.computers = append(s.computers[:i], s.computers[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}

func matches(query string, values ...string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return true
	}
	for _, v := range values {
		if strings.Contains(strings.ToLower(v), query) {
			return true
		}
	}
	return false
}
func matchesStatus(filter string, status Status) bool {
	return filter == "" || filter == "all" || filter == string(status)
}

func slicePage[T any](items []T, request PageRequest) Page[T] {
	offset := 0
	if len(request.Cookie) > 0 {
		_, _ = fmt.Sscanf(string(request.Cookie), "%d", &offset)
	}
	if offset < 0 || offset > len(items) {
		offset = 0
	}
	size := int(request.Size)
	if size <= 0 {
		size = 50
	}
	end := min(offset+size, len(items))
	page := Page[T]{Items: append([]T(nil), items[offset:end]...), Total: len(items)}
	if end < len(items) {
		page.NextCookie = []byte(fmt.Sprint(end))
	}
	return page
}
