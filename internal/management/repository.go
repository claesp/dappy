package management

import (
	"context"
	"time"
)

type ManagedRoot struct {
	ID, Name, BaseDN string
	CreatedAt        time.Time
}

type PolicyRevision struct {
	Policy    Policy    `json:"policy"`
	Revision  int       `json:"revision"`
	RootID    string    `json:"root_id"`
	Enabled   bool      `json:"enabled"`
	CreatedBy string    `json:"created_by,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type RootRepository interface {
	PutManagedRoot(context.Context, ManagedRoot) error
	ManagedRoots(context.Context) ([]ManagedRoot, error)
	DeleteManagedRoot(context.Context, string) error
}

type PolicyRepository interface {
	PutPolicyRevision(context.Context, PolicyRevision) error
	Policies(context.Context, string) ([]PolicyRevision, error)
	PolicyRevisions(context.Context, string) ([]PolicyRevision, error)
}

type DirectoryLink struct {
	EntryUUID, Kind, CurrentDN string
	LastSeenAt                 time.Time
	MissingSince               *time.Time
}

type LinkRepository interface {
	PutDirectoryLink(context.Context, DirectoryLink) error
	DirectoryLinks(context.Context, string) ([]DirectoryLink, error)
	MarkDirectoryLinkMissing(context.Context, string, time.Time) error
}

type CatalogRepository interface {
	PutCatalog(context.Context, Catalog) error
	Catalog(context.Context) (Catalog, error)
}
