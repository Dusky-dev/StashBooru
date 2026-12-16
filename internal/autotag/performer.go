package autotag

import (
	"context"
	"slices"

	"github.com/stashapp/stash/pkg/gallery"
	"github.com/stashapp/stash/pkg/image"
	"github.com/stashapp/stash/pkg/match"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/scene"
	"github.com/stashapp/stash/pkg/txn"
)

type SceneQueryPerformerUpdater interface {
	models.SceneQueryer
	models.PerformerIDLoader
	models.LockedFieldLoader
	models.SceneUpdater
}

type ImageQueryPerformerUpdater interface {
	models.ImageQueryer
	models.PerformerIDLoader
	models.ImageUpdater
}

type GalleryQueryPerformerUpdater interface {
	models.GalleryQueryer
	models.PerformerIDLoader
	models.GalleryUpdater
}

type performerTagger struct {
	tagger
	disambiguation string
}

func (t performerTagger) matchesPath(path string) bool {
	if t.disambiguation == "" {
		return true
	}

	return match.PerformerCanonicalMatchesPath(&models.Performer{
		Name:           t.Name,
		Disambiguation: t.disambiguation,
	}, path, false)
}

func getPerformerTaggers(p *models.Performer, cache *match.Cache) []performerTagger {
	ret := []performerTagger{{
		tagger: tagger{
			ID:    p.ID,
			Type:  "performer",
			Name:  p.Name,
			cache: cache,
		},
		disambiguation: p.Disambiguation,
	}}

	// Aliases are an optional loaded relationship. Callers that need alias
	// matching should load them first, but an unloaded relationship must not
	// turn a valid canonical auto-tag operation into a server panic.
	if !p.Aliases.Loaded() {
		return ret
	}

	// Aliases are explicit independent auto-tag identities. Unlike the
	// canonical name they do not require the performer's disambiguation.
	for _, alias := range p.Aliases.List() {
		ret = append(ret, performerTagger{
			tagger: tagger{
				ID:    p.ID,
				Type:  "performer",
				Name:  alias,
				cache: cache,
			},
		})
	}

	return ret
}

// PerformerScenes searches for scenes whose path matches the provided performer identity and tags the scene with the performer.
func (tagger *Tagger) PerformerScenes(ctx context.Context, p *models.Performer, paths []string, rw SceneQueryPerformerUpdater) error {
	t := getPerformerTaggers(p, tagger.Cache)

	for _, tt := range t {
		if err := tt.tagScenes(ctx, paths, rw, models.SceneLockableFieldPerformers, func(o *models.Scene) (bool, error) {
			if !tt.matchesPath(o.Path) {
				return false, nil
			}

			if err := o.LoadPerformerIDs(ctx, rw); err != nil {
				return false, err
			}
			existing := o.PerformerIDs.List()

			if slices.Contains(existing, p.ID) {
				return false, nil
			}

			if err := txn.WithTxn(ctx, tagger.TxnManager, func(ctx context.Context) error {
				return scene.AddPerformer(ctx, rw, o, p.ID)
			}); err != nil {
				return false, err
			}

			return true, nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// PerformerImages searches for images whose path matches the provided performer identity and tags the image with the performer.
func (tagger *Tagger) PerformerImages(ctx context.Context, p *models.Performer, paths []string, rw ImageQueryPerformerUpdater) error {
	t := getPerformerTaggers(p, tagger.Cache)

	for _, tt := range t {
		if err := tt.tagImages(ctx, paths, rw, func(o *models.Image) (bool, error) {
			if !tt.matchesPath(o.Path) {
				return false, nil
			}

			if err := o.LoadPerformerIDs(ctx, rw); err != nil {
				return false, err
			}
			existing := o.PerformerIDs.List()

			if slices.Contains(existing, p.ID) {
				return false, nil
			}

			if err := txn.WithTxn(ctx, tagger.TxnManager, func(ctx context.Context) error {
				return image.AddPerformer(ctx, rw, o, p.ID)
			}); err != nil {
				return false, err
			}

			return true, nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// PerformerGalleries searches for galleries whose path matches the provided performer identity and tags the gallery with the performer.
func (tagger *Tagger) PerformerGalleries(ctx context.Context, p *models.Performer, paths []string, rw GalleryQueryPerformerUpdater) error {
	t := getPerformerTaggers(p, tagger.Cache)

	for _, tt := range t {
		if err := tt.tagGalleries(ctx, paths, rw, func(o *models.Gallery) (bool, error) {
			if !tt.matchesPath(o.Path) {
				return false, nil
			}

			if err := o.LoadPerformerIDs(ctx, rw); err != nil {
				return false, err
			}
			existing := o.PerformerIDs.List()

			if slices.Contains(existing, p.ID) {
				return false, nil
			}

			if err := txn.WithTxn(ctx, tagger.TxnManager, func(ctx context.Context) error {
				return gallery.AddPerformer(ctx, rw, o, p.ID)
			}); err != nil {
				return false, err
			}

			return true, nil
		}); err != nil {
			return err
		}
	}
	return nil
}
