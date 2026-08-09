package main

import (
	"context"

	"dappy/internal/development"
	"dappy/internal/management"
)

type operationalSeedStore interface {
	PutManagedRoot(context.Context, management.ManagedRoot) error
	Policies(context.Context, string) ([]management.PolicyRevision, error)
	PutPolicyRevision(context.Context, management.PolicyRevision) error
}

func seedOperationalData(ctx context.Context, store operationalSeedStore, baseDN, primaryRootID string, developmentData bool) error {
	seed := development.NewManagementSeed(baseDN, primaryRootID)
	if !developmentData {
		seed.Roots = seed.Roots[:1]
		seed.Revisions = seed.Revisions[:1]
	}
	for _, root := range seed.Roots {
		if err := store.PutManagedRoot(ctx, root); err != nil {
			return err
		}
		existing, err := store.Policies(ctx, root.ID)
		if err != nil {
			return err
		}
		if len(existing) > 0 {
			continue
		}
		for _, revision := range seed.Revisions {
			if revision.RootID == root.ID {
				if err := store.PutPolicyRevision(ctx, revision); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
