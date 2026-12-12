package api

import (
	"context"
	"strconv"

	"github.com/stashapp/stash/internal/api/loaders"
	"github.com/stashapp/stash/pkg/models"
)

func (r *mutationResolver) ImageArtistsUpdate(ctx context.Context, imageID string, artistIds []string) (ret *models.Image, err error) {
	id, err := strconv.Atoi(imageID)
	if err != nil {
		return nil, err
	}
	ids, err := copyrightIDsToInts(artistIds)
	if err != nil {
		return nil, err
	}
	if err := r.withTxn(ctx, func(ctx context.Context) error {
		if err := r.repository.ImageArtist.SetImageArtists(ctx, id, ids); err != nil {
			return err
		}
		ret, err = r.repository.Image.Find(ctx, id)
		return err
	}); err != nil {
		return nil, err
	}
	return ret, nil
}

func (r *imageResolver) Artists(ctx context.Context, obj *models.Image) (ret []*models.Studio, err error) {
	if l := loaders.From(ctx).ImageArtistIDs; l != nil {
		ids, err := l.Load(obj.ID)
		if err != nil {
			return nil, err
		}
		studios, errs := loaders.From(ctx).StudioByID.LoadAll(ids)
		if err := firstError(errs); err != nil {
			return nil, err
		}
		ret = make([]*models.Studio, 0, len(studios))
		for _, studio := range studios {
			if studio != nil {
				ret = append(ret, studio)
			}
		}
		return ret, nil
	}
	if err := r.withReadTxn(ctx, func(ctx context.Context) error {
		ret, err = r.repository.ImageArtist.FindByImageID(ctx, obj.ID)
		return err
	}); err != nil {
		return nil, err
	}
	return ret, nil
}
