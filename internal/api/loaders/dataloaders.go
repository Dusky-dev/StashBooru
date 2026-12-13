// Package loaders contains the dataloaders used by the resolver in [api].
// They are generated with `make generate-dataloaders`.
// The dataloaders are used to batch requests to the database.

//go:generate go run github.com/vektah/dataloaden SceneLoader int *github.com/stashapp/stash/pkg/models.Scene
//go:generate go run github.com/vektah/dataloaden GalleryLoader int *github.com/stashapp/stash/pkg/models.Gallery
//go:generate go run github.com/vektah/dataloaden ImageLoader int *github.com/stashapp/stash/pkg/models.Image
//go:generate go run github.com/vektah/dataloaden PerformerLoader int *github.com/stashapp/stash/pkg/models.Performer
//go:generate go run github.com/vektah/dataloaden CopyrightLoader int *github.com/stashapp/stash/pkg/models.Copyright
//go:generate go run github.com/vektah/dataloaden StudioLoader int *github.com/stashapp/stash/pkg/models.Studio
//go:generate go run github.com/vektah/dataloaden TagLoader int *github.com/stashapp/stash/pkg/models.Tag
//go:generate go run github.com/vektah/dataloaden GroupLoader int *github.com/stashapp/stash/pkg/models.Group
//go:generate go run github.com/vektah/dataloaden FileLoader github.com/stashapp/stash/pkg/models.FileID github.com/stashapp/stash/pkg/models.File
//go:generate go run github.com/vektah/dataloaden FolderLoader github.com/stashapp/stash/pkg/models.FolderID *github.com/stashapp/stash/pkg/models.Folder
//go:generate go run github.com/vektah/dataloaden FolderRelatedFolderIDsLoader github.com/stashapp/stash/pkg/models.FolderID []github.com/stashapp/stash/pkg/models.FolderID
//go:generate go run github.com/vektah/dataloaden RelatedFileIDsLoader int []github.com/stashapp/stash/pkg/models.FileID
//go:generate go run github.com/vektah/dataloaden FileIDsRelatedIDsLoader github.com/stashapp/stash/pkg/models.FileID []int
//go:generate go run github.com/vektah/dataloaden CustomFieldsLoader int github.com/stashapp/stash/pkg/models.CustomFieldMap
//go:generate go run github.com/vektah/dataloaden SceneOCountLoader int int
//go:generate go run github.com/vektah/dataloaden ScenePlayCountLoader int int
//go:generate go run github.com/vektah/dataloaden SceneOHistoryLoader int []time.Time
//go:generate go run github.com/vektah/dataloaden ScenePlayHistoryLoader int []time.Time
//go:generate go run github.com/vektah/dataloaden SceneLastPlayedLoader int *time.Time
//go:generate go run github.com/vektah/dataloaden CountLoader int int
//go:generate go run github.com/vektah/dataloaden RelatedIDsLoader int []int
//go:generate go run github.com/vektah/dataloaden StringsLoader int []string
//go:generate go run github.com/vektah/dataloaden StashIDsLoader int []github.com/stashapp/stash/pkg/models.StashID
//go:generate go run github.com/vektah/dataloaden SceneMarkersLoader int []*github.com/stashapp/stash/pkg/models.SceneMarker
//go:generate go run github.com/vektah/dataloaden GalleryChaptersLoader int []*github.com/stashapp/stash/pkg/models.GalleryChapter
//go:generate go run github.com/vektah/dataloaden SceneGroupsLoader int []github.com/stashapp/stash/pkg/models.GroupsScenes
package loaders

import (
	"context"
	"net/http"
	"time"

	"github.com/stashapp/stash/pkg/models"
)

type contextKey struct{ name string }

var (
	loadersCtxKey = &contextKey{"loaders"}
)

const (
	wait     = 1 * time.Millisecond
	maxBatch = 100
)

type Loaders struct {
	SceneByID         *SceneLoader
	SceneIDsByFileID  *FileIDsRelatedIDsLoader
	SceneFiles        *RelatedFileIDsLoader
	ScenePlayCount    *ScenePlayCountLoader
	SceneOCount       *SceneOCountLoader
	ScenePlayHistory  *ScenePlayHistoryLoader
	SceneOHistory     *SceneOHistoryLoader
	SceneLastPlayed   *SceneLastPlayedLoader
	SceneCustomFields *CustomFieldsLoader
	// Per-card relations of Videos, Images, Galleries and Artists. A nil
	// loader means the store cannot batch; resolve one record at a time.
	SceneTagIDs         *RelatedIDsLoader
	ScenePerformerIDs   *RelatedIDsLoader
	SceneGalleryIDs     *RelatedIDsLoader
	SceneVisualStackIDs *RelatedIDsLoader
	SceneCopyrightIDs   *RelatedIDsLoader
	SceneURLs           *StringsLoader
	SceneStashIDs       *StashIDsLoader
	SceneMarkers        *SceneMarkersLoader
	SceneGroups         *SceneGroupsLoader
	GalleryChapters     *GalleryChaptersLoader
	ImageTagIDs         *RelatedIDsLoader
	ImagePerformerIDs   *RelatedIDsLoader
	ImageGalleryIDs     *RelatedIDsLoader
	ImageURLs           *StringsLoader
	GalleryTagIDs       *RelatedIDsLoader
	GalleryPerformerIDs *RelatedIDsLoader
	GallerySceneIDs     *RelatedIDsLoader
	GalleryURLs         *StringsLoader
	GalleryImageCount   *CountLoader
	StudioTagIDs        *RelatedIDsLoader
	StudioChildIDs      *RelatedIDsLoader
	StudioURLs          *StringsLoader
	StudioAliases       *StringsLoader
	StudioStashIDs      *StashIDsLoader
	PerformerHasImage   *CountLoader

	ImageFiles   *RelatedFileIDsLoader
	GalleryFiles *RelatedFileIDsLoader

	GalleryByID         *GalleryLoader
	GalleryIDsByFileID  *FileIDsRelatedIDsLoader
	GalleryCustomFields *CustomFieldsLoader
	ImageByID           *ImageLoader
	ImageIDsByFileID    *FileIDsRelatedIDsLoader
	ImageCustomFields   *CustomFieldsLoader
	// Ids behind each Image card's stack, Artists and Copyrights. A nil
	// loader means the store cannot batch; resolve one Image at a time.
	ImageVisualStackIDs      *RelatedIDsLoader
	ImageArtistIDs           *RelatedIDsLoader
	ImageCopyrightIDs        *RelatedIDsLoader
	ImagePrimaryCopyrightIDs *RelatedIDsLoader

	PerformerByID         *PerformerLoader
	PerformerCustomFields *CustomFieldsLoader
	CopyrightByID         *CopyrightLoader

	StudioByID         *StudioLoader
	StudioCustomFields *CustomFieldsLoader
	// Artist card counts, for depth 0 and -1, and whether it has an image.
	StudioSceneCount     *StudioCountLoaders
	StudioImageCount     *StudioCountLoaders
	StudioGalleryCount   *StudioCountLoaders
	StudioPerformerCount *StudioCountLoaders
	StudioGroupCount     *StudioCountLoaders
	StudioMarkerCount    *StudioCountLoaders
	StudioOCount         *StudioCountLoaders
	StudioHasImage       *CountLoader

	TagByID         *TagLoader
	TagCustomFields *CustomFieldsLoader
	// Counts for list cards, one query per page instead of one per card.
	TagImageCount         *CountLoader
	TagSceneCount         *CountLoader
	PerformerSceneCount   *CountLoader
	PerformerImageCount   *CountLoader
	PerformerGalleryCount *CountLoader
	PerformerOCount       *CountLoader

	GroupByID         *GroupLoader
	GroupCustomFields *CustomFieldsLoader

	FileByID *FileLoader

	FolderByID            *FolderLoader
	FolderParentFolderIDs *FolderRelatedFolderIDsLoader
	FolderSubFolderIDs    *FolderRelatedFolderIDsLoader
}

type Middleware struct {
	Repository models.Repository
}

func (m Middleware) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		related := newImageRelatedIDs(m.Repository)
		repo := m.Repository
		ldrs := Loaders{
			SceneTagIDs:         m.relatedIDsLoader(ctx, manyIDs(repo.Scene, "tags")),
			ScenePerformerIDs:   m.relatedIDsLoader(ctx, manyIDs(repo.Scene, "performers")),
			SceneGalleryIDs:     m.relatedIDsLoader(ctx, manyIDs(repo.Scene, "galleries")),
			SceneVisualStackIDs: m.relatedIDsLoader(ctx, related.sceneStacks),
			SceneCopyrightIDs:   m.relatedIDsLoader(ctx, related.sceneCopyrights),
			SceneURLs:           m.stringsLoader(ctx, manyStrings(repo.Scene, "urls")),
			SceneStashIDs:       m.stashIDsLoader(ctx, manyStashIDs(repo.Scene)),
			SceneMarkers:        m.sceneMarkersLoader(ctx),
			SceneGroups:         m.sceneGroupsLoader(ctx),
			GalleryChapters:     m.galleryChaptersLoader(ctx),
			ImageTagIDs:         m.relatedIDsLoader(ctx, manyIDs(repo.Image, "tags")),
			ImagePerformerIDs:   m.relatedIDsLoader(ctx, manyIDs(repo.Image, "performers")),
			ImageGalleryIDs:     m.relatedIDsLoader(ctx, manyIDs(repo.Image, "galleries")),
			ImageURLs:           m.stringsLoader(ctx, manyStrings(repo.Image, "urls")),
			GalleryTagIDs:       m.relatedIDsLoader(ctx, manyIDs(repo.Gallery, "tags")),
			GalleryPerformerIDs: m.relatedIDsLoader(ctx, manyIDs(repo.Gallery, "performers")),
			GallerySceneIDs:     m.relatedIDsLoader(ctx, manyIDs(repo.Gallery, "scenes")),
			GalleryURLs:         m.stringsLoader(ctx, manyStrings(repo.Gallery, "urls")),
			GalleryImageCount:   m.countLoader(ctx, galleryImageCounts(repo.Image)),
			StudioTagIDs:        m.relatedIDsLoader(ctx, manyIDs(repo.Studio, "tags")),
			StudioChildIDs:      m.relatedIDsLoader(ctx, manyIDs(repo.Studio, "children")),
			StudioURLs:          m.stringsLoader(ctx, manyStrings(repo.Studio, "urls")),
			StudioAliases:       m.stringsLoader(ctx, manyStrings(repo.Studio, "aliases")),
			StudioStashIDs:      m.stashIDsLoader(ctx, manyStashIDs(repo.Studio)),
			PerformerHasImage:   m.countLoader(ctx, hasImages(repo.Performer)),
			SceneByID: &SceneLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchScenes(ctx),
			},
			SceneIDsByFileID: &FileIDsRelatedIDsLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchSceneIDsByFileID(ctx),
			},
			GalleryByID: &GalleryLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchGalleries(ctx),
			},
			GalleryIDsByFileID: &FileIDsRelatedIDsLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchGalleryIDsByFileID(ctx),
			},
			GalleryCustomFields: &CustomFieldsLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchGalleryCustomFields(ctx),
			},
			ImageByID: &ImageLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchImages(ctx),
			},
			ImageIDsByFileID: &FileIDsRelatedIDsLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchImageIDsByFileID(ctx),
			},
			ImageCustomFields: &CustomFieldsLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchImageCustomFields(ctx),
			},
			ImageVisualStackIDs:      m.relatedIDsLoader(ctx, related.stacks),
			ImageArtistIDs:           m.relatedIDsLoader(ctx, related.artists),
			ImageCopyrightIDs:        m.relatedIDsLoader(ctx, related.copyrights),
			ImagePrimaryCopyrightIDs: m.relatedIDsLoader(ctx, related.primaryCopyrights),
			TagImageCount:            m.countLoader(ctx, tagCounts(m.Repository.Image)),
			TagSceneCount:            m.countLoader(ctx, tagCounts(m.Repository.Scene)),
			PerformerSceneCount:      m.countLoader(ctx, performerCounts(m.Repository.Scene)),
			PerformerImageCount:      m.countLoader(ctx, performerCounts(m.Repository.Image)),
			PerformerGalleryCount:    m.countLoader(ctx, performerCounts(m.Repository.Gallery)),
			PerformerOCount:          m.countLoader(ctx, performerOCounts(m.Repository)),
			StudioSceneCount:         m.studioCountLoaders(ctx, studioCounts(m.Repository.Scene)),
			StudioImageCount:         m.studioCountLoaders(ctx, studioCounts(m.Repository.Image)),
			StudioGalleryCount:       m.studioCountLoaders(ctx, studioCounts(m.Repository.Gallery)),
			StudioPerformerCount:     m.studioCountLoaders(ctx, studioCounts(m.Repository.Performer)),
			StudioGroupCount:         m.studioCountLoaders(ctx, studioCounts(m.Repository.Group)),
			StudioMarkerCount:        m.studioCountLoaders(ctx, studioCounts(m.Repository.SceneMarker)),
			StudioOCount:             m.studioCountLoaders(ctx, studioOCounts(m.Repository)),
			StudioHasImage:           m.countLoader(ctx, hasImages(m.Repository.Studio)),
			PerformerByID: &PerformerLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchPerformers(ctx),
			},
			PerformerCustomFields: &CustomFieldsLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchPerformerCustomFields(ctx),
			},
			CopyrightByID: &CopyrightLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchCopyrights(ctx),
			},
			StudioCustomFields: &CustomFieldsLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchStudioCustomFields(ctx),
			},
			SceneCustomFields: &CustomFieldsLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchSceneCustomFields(ctx),
			},
			StudioByID: &StudioLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchStudios(ctx),
			},
			TagByID: &TagLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchTags(ctx),
			},
			TagCustomFields: &CustomFieldsLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchTagCustomFields(ctx),
			},
			GroupByID: &GroupLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchGroups(ctx),
			},
			GroupCustomFields: &CustomFieldsLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchGroupCustomFields(ctx),
			},
			FileByID: &FileLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchFiles(ctx),
			},
			FolderByID: &FolderLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchFolders(ctx),
			},
			FolderParentFolderIDs: &FolderRelatedFolderIDsLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchFoldersParentFolderIDs(ctx),
			},
			FolderSubFolderIDs: &FolderRelatedFolderIDsLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchFoldersSubFolderIDs(ctx),
			},
			SceneFiles: &RelatedFileIDsLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchScenesFileIDs(ctx),
			},
			ImageFiles: &RelatedFileIDsLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchImagesFileIDs(ctx),
			},
			GalleryFiles: &RelatedFileIDsLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchGalleriesFileIDs(ctx),
			},
			ScenePlayCount: &ScenePlayCountLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchScenesPlayCount(ctx),
			},
			SceneOCount: &SceneOCountLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchScenesOCount(ctx),
			},
			ScenePlayHistory: &ScenePlayHistoryLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchScenesPlayHistory(ctx),
			},
			SceneLastPlayed: &SceneLastPlayedLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchScenesLastPlayed(ctx),
			},
			SceneOHistory: &SceneOHistoryLoader{
				wait:     wait,
				maxBatch: maxBatch,
				fetch:    m.fetchScenesOHistory(ctx),
			},
		}

		newCtx := context.WithValue(r.Context(), loadersCtxKey, ldrs)
		next.ServeHTTP(w, r.WithContext(newCtx))
	})
}

// From returns the request's loaders. Outside the HTTP middleware, as in
// some tests, it returns empty Loaders, so optional batch loaders are nil and
// their resolvers query one record at a time.
func From(ctx context.Context) Loaders {
	ldrs, _ := ctx.Value(loadersCtxKey).(Loaders)
	return ldrs
}

func toErrorSlice(err error) []error {
	if err != nil {
		return []error{err}
	}

	return nil
}

func (m Middleware) fetchScenes(ctx context.Context) func(keys []int) ([]*models.Scene, []error) {
	return func(keys []int) (ret []*models.Scene, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Scene.FindMany(ctx, keys)
			return err
		})
		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchSceneIDsByFileID(ctx context.Context) func(keys []models.FileID) ([][]int, []error) {
	return func(keys []models.FileID) (ret [][]int, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Scene.GetManyIDsByFileIDs(ctx, keys)
			return err
		})
		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchSceneCustomFields(ctx context.Context) func(keys []int) ([]models.CustomFieldMap, []error) {
	return func(keys []int) (ret []models.CustomFieldMap, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Scene.GetCustomFieldsBulk(ctx, keys)
			return err
		})

		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchImages(ctx context.Context) func(keys []int) ([]*models.Image, []error) {
	return func(keys []int) (ret []*models.Image, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Image.FindMany(ctx, keys)
			return err
		})

		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchImageIDsByFileID(ctx context.Context) func(keys []models.FileID) ([][]int, []error) {
	return func(keys []models.FileID) (ret [][]int, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Image.GetManyIDsByFileIDs(ctx, keys)
			return err
		})
		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchImageCustomFields(ctx context.Context) func(keys []int) ([]models.CustomFieldMap, []error) {
	return func(keys []int) (ret []models.CustomFieldMap, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Image.GetCustomFieldsBulk(ctx, keys)
			return err
		})

		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchGalleries(ctx context.Context) func(keys []int) ([]*models.Gallery, []error) {
	return func(keys []int) (ret []*models.Gallery, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Gallery.FindMany(ctx, keys)
			return err
		})

		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchGalleryIDsByFileID(ctx context.Context) func(keys []models.FileID) ([][]int, []error) {
	return func(keys []models.FileID) (ret [][]int, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Gallery.GetManyIDsByFileIDs(ctx, keys)
			return err
		})
		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchPerformers(ctx context.Context) func(keys []int) ([]*models.Performer, []error) {
	return func(keys []int) (ret []*models.Performer, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Performer.FindMany(ctx, keys)
			return err
		})

		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchPerformerCustomFields(ctx context.Context) func(keys []int) ([]models.CustomFieldMap, []error) {
	return func(keys []int) (ret []models.CustomFieldMap, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Performer.GetCustomFieldsBulk(ctx, keys)
			return err
		})

		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchStudios(ctx context.Context) func(keys []int) ([]*models.Studio, []error) {
	return func(keys []int) (ret []*models.Studio, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Studio.FindMany(ctx, keys)
			return err
		})
		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchCopyrights(ctx context.Context) func(keys []int) ([]*models.Copyright, []error) {
	return func(keys []int) (ret []*models.Copyright, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			found, err := m.Repository.Copyright.FindMany(ctx, keys)
			if err != nil {
				return err
			}
			// FindMany sorts by name and skips missing ids; a loader
			// needs one result per key, in key order.
			byID := make(map[int]*models.Copyright, len(found))
			for _, c := range found {
				byID[c.ID] = c
			}
			ret = make([]*models.Copyright, len(keys))
			for i, key := range keys {
				ret[i] = byID[key]
			}
			return nil
		})
		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchStudioCustomFields(ctx context.Context) func(keys []int) ([]models.CustomFieldMap, []error) {
	return func(keys []int) (ret []models.CustomFieldMap, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Studio.GetCustomFieldsBulk(ctx, keys)
			return err
		})

		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchTags(ctx context.Context) func(keys []int) ([]*models.Tag, []error) {
	return func(keys []int) (ret []*models.Tag, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Tag.FindMany(ctx, keys)
			return err
		})
		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchTagCustomFields(ctx context.Context) func(keys []int) ([]models.CustomFieldMap, []error) {
	return func(keys []int) (ret []models.CustomFieldMap, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Tag.GetCustomFieldsBulk(ctx, keys)
			return err
		})

		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchGroupCustomFields(ctx context.Context) func(keys []int) ([]models.CustomFieldMap, []error) {
	return func(keys []int) (ret []models.CustomFieldMap, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Group.GetCustomFieldsBulk(ctx, keys)
			return err
		})

		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchGalleryCustomFields(ctx context.Context) func(keys []int) ([]models.CustomFieldMap, []error) {
	return func(keys []int) (ret []models.CustomFieldMap, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Gallery.GetCustomFieldsBulk(ctx, keys)
			return err
		})

		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchGroups(ctx context.Context) func(keys []int) ([]*models.Group, []error) {
	return func(keys []int) (ret []*models.Group, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Group.FindMany(ctx, keys)
			return err
		})
		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchFiles(ctx context.Context) func(keys []models.FileID) ([]models.File, []error) {
	return func(keys []models.FileID) (ret []models.File, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.File.Find(ctx, keys...)
			return err
		})
		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchFolders(ctx context.Context) func(keys []models.FolderID) ([]*models.Folder, []error) {
	return func(keys []models.FolderID) (ret []*models.Folder, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Folder.FindMany(ctx, keys)
			return err
		})
		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchFoldersParentFolderIDs(ctx context.Context) func(keys []models.FolderID) ([][]models.FolderID, []error) {
	return func(keys []models.FolderID) (ret [][]models.FolderID, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Folder.GetManyParentFolderIDs(ctx, keys)
			return err
		})
		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchFoldersSubFolderIDs(ctx context.Context) func(keys []models.FolderID) ([][]models.FolderID, []error) {
	return func(keys []models.FolderID) (ret [][]models.FolderID, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Folder.GetManySubFolderIDs(ctx, keys)
			return err
		})
		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchScenesFileIDs(ctx context.Context) func(keys []int) ([][]models.FileID, []error) {
	return func(keys []int) (ret [][]models.FileID, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Scene.GetManyFileIDs(ctx, keys)
			return err
		})
		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchImagesFileIDs(ctx context.Context) func(keys []int) ([][]models.FileID, []error) {
	return func(keys []int) (ret [][]models.FileID, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Image.GetManyFileIDs(ctx, keys)
			return err
		})
		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchGalleriesFileIDs(ctx context.Context) func(keys []int) ([][]models.FileID, []error) {
	return func(keys []int) (ret [][]models.FileID, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Gallery.GetManyFileIDs(ctx, keys)
			return err
		})
		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchScenesOCount(ctx context.Context) func(keys []int) ([]int, []error) {
	return func(keys []int) (ret []int, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Scene.GetManyOCount(ctx, keys)
			return err
		})
		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchScenesPlayCount(ctx context.Context) func(keys []int) ([]int, []error) {
	return func(keys []int) (ret []int, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Scene.GetManyViewCount(ctx, keys)
			return err
		})
		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchScenesOHistory(ctx context.Context) func(keys []int) ([][]time.Time, []error) {
	return func(keys []int) (ret [][]time.Time, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Scene.GetManyODates(ctx, keys)
			return err
		})
		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchScenesPlayHistory(ctx context.Context) func(keys []int) ([][]time.Time, []error) {
	return func(keys []int) (ret [][]time.Time, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Scene.GetManyViewDates(ctx, keys)
			return err
		})
		return ret, toErrorSlice(err)
	}
}

func (m Middleware) fetchScenesLastPlayed(ctx context.Context) func(keys []int) ([]*time.Time, []error) {
	return func(keys []int) (ret []*time.Time, errs []error) {
		err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
			var err error
			ret, err = m.Repository.Scene.GetManyLastViewed(ctx, keys)
			return err
		})
		return ret, toErrorSlice(err)
	}
}

type batchCounter func(ctx context.Context, ids []int) ([]int, error)

type tagCounter interface {
	CountByTagIDs(ctx context.Context, ids []int) ([]int, error)
}

type performerCounter interface {
	CountByPerformerIDs(ctx context.Context, ids []int) ([]int, error)
}

func tagCounts(store interface{}) batchCounter {
	if s, ok := store.(tagCounter); ok {
		return s.CountByTagIDs
	}
	return nil
}

func performerCounts(store interface{}) batchCounter {
	if s, ok := store.(performerCounter); ok {
		return s.CountByPerformerIDs
	}
	return nil
}

type performerOCounter interface {
	OCountByPerformerIDs(ctx context.Context, ids []int) ([]int, error)
}

// performerOCounts adds each Character's Video and Image O counts, as the
// o_counter field does.
func performerOCounts(r models.Repository) batchCounter {
	scenes, okScenes := r.Scene.(performerOCounter)
	images, okImages := r.Image.(performerOCounter)
	if !okScenes || !okImages {
		return nil
	}
	return func(ctx context.Context, ids []int) ([]int, error) {
		ret, err := scenes.OCountByPerformerIDs(ctx, ids)
		if err != nil {
			return nil, err
		}
		imageCounts, err := images.OCountByPerformerIDs(ctx, ids)
		if err != nil {
			return nil, err
		}
		for i := range ret {
			ret[i] += imageCounts[i]
		}
		return ret, nil
	}
}

// countLoader batches a many-id count. A store without one, such as a test
// mock, leaves the loader nil and the resolver counts one id at a time.
func (m Middleware) countLoader(ctx context.Context, count batchCounter) *CountLoader {
	if count == nil {
		return nil
	}
	return &CountLoader{
		wait:     wait,
		maxBatch: maxBatch,
		fetch: func(keys []int) (ret []int, errs []error) {
			err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
				var err error
				ret, err = count(ctx, keys)
				return err
			})
			return ret, toErrorSlice(err)
		},
	}
}

// StudioCountLoaders holds an Artist count's loaders for depth 0 and -1.
type StudioCountLoaders struct {
	direct, nested *CountLoader
}

// For returns the loader for depth, or nil when depth has none or the store
// cannot batch, so the resolver counts one Artist at a time.
func (l *StudioCountLoaders) For(depth *int) *CountLoader {
	switch {
	case l == nil:
		return nil
	case depth == nil || *depth == 0:
		return l.direct
	case *depth == -1:
		return l.nested
	}
	return nil
}

type studioBatchCounter func(ctx context.Context, ids []int, nested bool) ([]int, error)

type studioCounter interface {
	CountByStudioIDs(ctx context.Context, ids []int, nested bool) ([]int, error)
}

type studioOCounter interface {
	OCountByStudioIDs(ctx context.Context, ids []int, nested bool) ([]int, error)
}

func studioCounts(store interface{}) studioBatchCounter {
	if s, ok := store.(studioCounter); ok {
		return s.CountByStudioIDs
	}
	return nil
}

// studioOCounts adds each Artist's Video and Image O counts, as the
// o_counter field does.
func studioOCounts(r models.Repository) studioBatchCounter {
	scenes, okScenes := r.Scene.(studioOCounter)
	images, okImages := r.Image.(studioOCounter)
	if !okScenes || !okImages {
		return nil
	}
	return func(ctx context.Context, ids []int, nested bool) ([]int, error) {
		ret, err := scenes.OCountByStudioIDs(ctx, ids, nested)
		if err != nil {
			return nil, err
		}
		imageCounts, err := images.OCountByStudioIDs(ctx, ids, nested)
		if err != nil {
			return nil, err
		}
		for i := range ret {
			ret[i] += imageCounts[i]
		}
		return ret, nil
	}
}

func hasImages(store interface{}) batchCounter {
	if s, ok := store.(interface {
		HasImageByIDs(ctx context.Context, ids []int) ([]int, error)
	}); ok {
		return s.HasImageByIDs
	}
	return nil
}

func galleryImageCounts(store interface{}) batchCounter {
	if s, ok := store.(interface {
		CountByGalleryIDs(ctx context.Context, ids []int) ([]int, error)
	}); ok {
		return s.CountByGalleryIDs
	}
	return nil
}

// manyIDs returns the store's many-record lookup of the named relation's
// ids, or nil if it has none.
func manyIDs(store interface{}, relation string) relatedIDsBatch {
	switch relation {
	case "tags":
		if s, ok := store.(interface {
			GetManyTagIDs(ctx context.Context, ids []int) ([][]int, error)
		}); ok {
			return s.GetManyTagIDs
		}
	case "performers":
		if s, ok := store.(interface {
			GetManyPerformerIDs(ctx context.Context, ids []int) ([][]int, error)
		}); ok {
			return s.GetManyPerformerIDs
		}
	case "galleries":
		if s, ok := store.(interface {
			GetManyGalleryIDs(ctx context.Context, ids []int) ([][]int, error)
		}); ok {
			return s.GetManyGalleryIDs
		}
	case "scenes":
		if s, ok := store.(interface {
			GetManySceneIDs(ctx context.Context, ids []int) ([][]int, error)
		}); ok {
			return s.GetManySceneIDs
		}
	case "children":
		if s, ok := store.(interface {
			ChildIDsByIDs(ctx context.Context, ids []int) ([][]int, error)
		}); ok {
			return s.ChildIDsByIDs
		}
	}
	return nil
}

type stringsBatch func(ctx context.Context, ids []int) ([][]string, error)

// manyStrings returns the store's many-record lookup of the named string
// list, or nil if it has none.
func manyStrings(store interface{}, list string) stringsBatch {
	switch list {
	case "urls":
		if s, ok := store.(interface {
			GetManyURLs(ctx context.Context, ids []int) ([][]string, error)
		}); ok {
			return s.GetManyURLs
		}
	case "aliases":
		if s, ok := store.(interface {
			GetManyAliases(ctx context.Context, ids []int) ([][]string, error)
		}); ok {
			return s.GetManyAliases
		}
	}
	return nil
}

type stashIDsBatch func(ctx context.Context, ids []int) ([][]models.StashID, error)

func manyStashIDs(store interface{}) stashIDsBatch {
	if s, ok := store.(interface {
		GetManyStashIDs(ctx context.Context, ids []int) ([][]models.StashID, error)
	}); ok {
		return s.GetManyStashIDs
	}
	return nil
}

func (m Middleware) stringsLoader(ctx context.Context, fetch stringsBatch) *StringsLoader {
	if fetch == nil {
		return nil
	}
	return &StringsLoader{
		wait:     wait,
		maxBatch: maxBatch,
		fetch: func(keys []int) (ret [][]string, errs []error) {
			err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
				var err error
				ret, err = fetch(ctx, keys)
				return err
			})
			return ret, toErrorSlice(err)
		},
	}
}

func (m Middleware) stashIDsLoader(ctx context.Context, fetch stashIDsBatch) *StashIDsLoader {
	if fetch == nil {
		return nil
	}
	return &StashIDsLoader{
		wait:     wait,
		maxBatch: maxBatch,
		fetch: func(keys []int) (ret [][]models.StashID, errs []error) {
			err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
				var err error
				ret, err = fetch(ctx, keys)
				return err
			})
			return ret, toErrorSlice(err)
		},
	}
}

func (m Middleware) studioCountLoaders(ctx context.Context, count studioBatchCounter) *StudioCountLoaders {
	if count == nil {
		return nil
	}
	return &StudioCountLoaders{
		direct: m.countLoader(ctx, func(ctx context.Context, ids []int) ([]int, error) {
			return count(ctx, ids, false)
		}),
		nested: m.countLoader(ctx, func(ctx context.Context, ids []int) ([]int, error) {
			return count(ctx, ids, true)
		}),
	}
}

type relatedIDsBatch func(ctx context.Context, ids []int) ([][]int, error)

// imageRelatedIDs holds the stores' many-Image lookups. A store without one,
// such as a test mock, leaves it nil.
type imageRelatedIDs struct {
	stacks, artists, copyrights, primaryCopyrights relatedIDsBatch
	sceneStacks, sceneCopyrights                   relatedIDsBatch
}

func newImageRelatedIDs(r models.Repository) imageRelatedIDs {
	var ret imageRelatedIDs
	if s, ok := r.VisualStack.(interface {
		StackIDsByImageIDs(ctx context.Context, ids []int) ([][]int, error)
	}); ok {
		ret.stacks = s.StackIDsByImageIDs
	}
	if s, ok := r.VisualStack.(interface {
		StackIDsBySceneIDs(ctx context.Context, ids []int) ([][]int, error)
	}); ok {
		ret.sceneStacks = s.StackIDsBySceneIDs
	}
	if s, ok := r.Copyright.(interface {
		CopyrightIDsBySceneIDs(ctx context.Context, ids []int) ([][]int, error)
	}); ok {
		ret.sceneCopyrights = s.CopyrightIDsBySceneIDs
	}
	if s, ok := r.ImageArtist.(interface {
		ArtistIDsByImageIDs(ctx context.Context, ids []int) ([][]int, error)
	}); ok {
		ret.artists = s.ArtistIDsByImageIDs
	}
	if s, ok := r.Copyright.(interface {
		CopyrightIDsByImageIDs(ctx context.Context, ids []int) ([][]int, error)
		PrimaryCopyrightIDsByImageIDs(ctx context.Context, ids []int) ([][]int, error)
	}); ok {
		ret.copyrights = s.CopyrightIDsByImageIDs
		ret.primaryCopyrights = s.PrimaryCopyrightIDsByImageIDs
	}
	return ret
}

func (m Middleware) relatedIDsLoader(ctx context.Context, fetch relatedIDsBatch) *RelatedIDsLoader {
	if fetch == nil {
		return nil
	}
	return &RelatedIDsLoader{
		wait:     wait,
		maxBatch: maxBatch,
		fetch: func(keys []int) (ret [][]int, errs []error) {
			err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
				var err error
				ret, err = fetch(ctx, keys)
				return err
			})
			return ret, toErrorSlice(err)
		},
	}
}

func (m Middleware) sceneMarkersLoader(ctx context.Context) *SceneMarkersLoader {
	s, ok := m.Repository.SceneMarker.(interface {
		FindBySceneIDs(ctx context.Context, ids []int) ([][]*models.SceneMarker, error)
	})
	if !ok {
		return nil
	}
	return &SceneMarkersLoader{
		wait:     wait,
		maxBatch: maxBatch,
		fetch: func(keys []int) (ret [][]*models.SceneMarker, errs []error) {
			err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
				var err error
				ret, err = s.FindBySceneIDs(ctx, keys)
				return err
			})
			return ret, toErrorSlice(err)
		},
	}
}

func (m Middleware) sceneGroupsLoader(ctx context.Context) *SceneGroupsLoader {
	s, ok := m.Repository.Scene.(interface {
		GetManyGroups(ctx context.Context, ids []int) ([][]models.GroupsScenes, error)
	})
	if !ok {
		return nil
	}
	return &SceneGroupsLoader{
		wait:     wait,
		maxBatch: maxBatch,
		fetch: func(keys []int) (ret [][]models.GroupsScenes, errs []error) {
			err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
				var err error
				ret, err = s.GetManyGroups(ctx, keys)
				return err
			})
			return ret, toErrorSlice(err)
		},
	}
}

func (m Middleware) galleryChaptersLoader(ctx context.Context) *GalleryChaptersLoader {
	s, ok := m.Repository.GalleryChapter.(interface {
		FindByGalleryIDs(ctx context.Context, ids []int) ([][]*models.GalleryChapter, error)
	})
	if !ok {
		return nil
	}
	return &GalleryChaptersLoader{
		wait:     wait,
		maxBatch: maxBatch,
		fetch: func(keys []int) (ret [][]*models.GalleryChapter, errs []error) {
			err := m.Repository.WithDB(ctx, func(ctx context.Context) error {
				var err error
				ret, err = s.FindByGalleryIDs(ctx, keys)
				return err
			})
			return ret, toErrorSlice(err)
		},
	}
}
