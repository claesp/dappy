package mdm

import (
	"context"
	"time"
)

type ManagedRoot struct {
	ID, Name, BaseDN string
	CreatedAt        time.Time
}

type PolicyRevision struct {
	Policy    Policy
	Revision  int
	RootID    string
	Enabled   bool
	CreatedAt time.Time
}

type RootRepository interface {
	PutManagedRoot(context.Context, ManagedRoot) error
	ManagedRoots(context.Context) ([]ManagedRoot, error)
}

type PolicyRepository interface {
	PutPolicyRevision(context.Context, PolicyRevision) error
	Policies(context.Context, string) ([]PolicyRevision, error)
}
