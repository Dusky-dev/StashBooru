package api

import (
	"context"

	"github.com/stashapp/stash/internal/api/loaders"
	"github.com/stashapp/stash/pkg/models"
)

// loadRelatedIDs fills ids for record id from the request's batch loader l,
// or, without one, with load in a read transaction.
func (r *Resolver) loadRelatedIDs(ctx context.Context, ids *models.RelatedIDs, l *loaders.RelatedIDsLoader, id int, load func(ctx context.Context) error) error {
	if ids.Loaded() {
		return nil
	}
	if l == nil {
		return r.withReadTxn(ctx, load)
	}
	list, err := l.Load(id)
	if err != nil {
		return err
	}
	if list == nil {
		list = []int{}
	}
	*ids = models.NewRelatedIDs(list)
	return nil
}

// loadRelatedStrings is loadRelatedIDs for URLs and aliases.
func (r *Resolver) loadRelatedStrings(ctx context.Context, values *models.RelatedStrings, l *loaders.StringsLoader, id int, load func(ctx context.Context) error) error {
	if values.Loaded() {
		return nil
	}
	if l == nil {
		return r.withReadTxn(ctx, load)
	}
	list, err := l.Load(id)
	if err != nil {
		return err
	}
	if list == nil {
		list = []string{}
	}
	*values = models.NewRelatedStrings(list)
	return nil
}

// batchedStashIDs returns record id's stash ids from l, or false when there
// is no loader.
func batchedStashIDs(l *loaders.StashIDsLoader, id int) ([]*models.StashID, bool, error) {
	if l == nil {
		return nil, false, nil
	}
	list, err := l.Load(id)
	if err != nil {
		return nil, true, err
	}
	return stashIDsSliceToPtrSlice(list), true, nil
}
