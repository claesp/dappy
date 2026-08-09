package directory

import "time"

type Status string

const (
	StatusActive   Status = "active"
	StatusDisabled Status = "disabled"
)

type User struct {
	ID          string
	DN          string
	Username    string
	FirstName   string
	LastName    string
	DisplayName string
	Email       string
	Department  string
	Title       string
	Phone       string
	Status      Status
	Groups      []string
	CreatedAt   time.Time
	LastLogin   time.Time
	UIDNumber   string
	GIDNumber   string
	HomeFolder  string
	LoginShell  string
}

type Computer struct {
	ID          string
	DN          string
	Name        string
	FQDN        string
	IPAddress   string
	OS          string
	Owner       string
	Location    string
	Status      Status
	LastSeen    time.Time
	Description string
}

type UserInput struct {
	Username, FirstName, LastName, Email, Department, Title, Phone string
	UIDNumber, GIDNumber, HomeFolder, LoginShell                   string
	Status                                                         Status
}

type ComputerInput struct {
	Name, FQDN, IPAddress, OS, Owner, Location, Description string
	Status                                                  Status
}

type SchemaInfo struct {
	BaseDN, PeopleDN, ComputersDN, SchemaDN string
	PersonClass, LinuxAccountClass          string
	ComputerClass, NetworkHostClass         string
	PersonAttributes, ComputerAttributes    []string
	Live                                    bool
	ObjectClasses                           []ObjectClass
	AttributeTypes                          []AttributeType
}

type ObjectClass struct {
	OID, Name, Description, Superior, Kind string
	Aliases, Superiors, Required, Allowed  []string
	Obsolete                               bool
}

type AttributeType struct {
	OID, Name, Description, Superior, Syntax string
	Aliases                                  []string
	SingleValue, ReadOnly, Obsolete          bool
}

type EntryField struct {
	Name, Label, Description, Syntax string
	Values                           []string
	Required, SingleValue, ReadOnly  bool
	Sensitive                        bool
}

type DirectoryEntry struct {
	ID, DN, Name  string
	ObjectClasses []string
	Fields        []EntryField
}

type Identity struct {
	DN, Name, Username string
}

type Store interface {
	Users(query, status string) []User
	User(id string) (User, bool)
	CreateUser(UserInput) (User, error)
	UpdateUser(string, UserInput) (User, error)
	DeleteUser(string) error
	Computers(query, status string) []Computer
	Computer(id string) (Computer, bool)
	CreateComputer(ComputerInput) (Computer, error)
	UpdateComputer(string, ComputerInput) (Computer, error)
	DeleteComputer(string) error
	Schema() SchemaInfo
	Entries(string) ([]DirectoryEntry, error)
	Entry(string) (DirectoryEntry, error)
	CreateEntry(string, []string, string, map[string][]string) (DirectoryEntry, error)
	UpdateEntry(string, map[string][]string) (DirectoryEntry, error)
	DeleteEntry(string) error
}

type Authenticator interface {
	Authenticate(identifier, password string) (Identity, error)
}
