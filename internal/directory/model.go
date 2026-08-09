package directory

import "time"

type Status string

const (
	StatusActive   Status = "active"
	StatusDisabled Status = "disabled"
)

type User struct {
	ID          string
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
}

type Computer struct {
	ID          string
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
	Status                                                         Status
}

type ComputerInput struct {
	Name, FQDN, IPAddress, OS, Owner, Location, Description string
	Status                                                  Status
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
}
