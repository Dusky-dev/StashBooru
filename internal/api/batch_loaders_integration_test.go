//go:build integration
// +build integration

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/stashapp/stash/internal/api/loaders"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stretchr/testify/require"
)

// Batched list fields must answer exactly like the per-record resolvers.
func TestBatchedListFieldsMatchPerRecordResolvers(t *testing.T) {
	r := p07Fixture(t)
	require.NoError(t, r.WithTxn(context.Background(), func(ctx context.Context) error {
		names := []string{"Zeta", "alpha", "Mid"}
		var copyrights []int
		for _, name := range names {
			c, err := r.Copyright.Create(ctx, models.CopyrightCreateInput{Name: name})
			if err != nil {
				return err
			}
			copyrights = append(copyrights, c.ID)
		}
		var artists []int
		for _, name := range []string{"Artist B", "Artist A", "Artist C"} {
			studio := models.NewStudio()
			studio.Name = name
			if err := r.Studio.Create(ctx, &models.CreateStudioInput{Studio: &studio}); err != nil {
				return err
			}
			artists = append(artists, studio.ID)
		}
		// Artist B is nested under Artist A, so depth -1 counts differ.
		if _, err := r.Studio.UpdatePartial(ctx, models.StudioPartial{ID: artists[0], ParentID: models.NewOptionalInt(artists[1])}); err != nil {
			return err
		}
		// Image 1: native Studio also linked, out-of-order Artists, three Copyrights.
		studioID := artists[2]
		if _, err := r.Image.UpdatePartial(ctx, 1, models.ImagePartial{StudioID: models.NewOptionalInt(studioID)}); err != nil {
			return err
		}
		if err := r.ImageArtist.SetImageArtists(ctx, 1, []int{artists[1], artists[2], artists[0]}); err != nil {
			return err
		}
		if err := r.Copyright.SetImageCopyrights(ctx, 1, copyrights); err != nil {
			return err
		}
		if err := r.Copyright.SetPrimaryImageCopyright(ctx, 1, &copyrights[2]); err != nil {
			return err
		}
		// Image 3: only a native Studio and one Copyright.
		if _, err := r.Image.UpdatePartial(ctx, 3, models.ImagePartial{StudioID: models.NewOptionalInt(artists[0])}); err != nil {
			return err
		}
		if err := r.Copyright.SetImageCopyrights(ctx, 3, copyrights[:1]); err != nil {
			return err
		}
		if _, err := r.VisualStack.Create(ctx, models.VisualStackCreateInput{
			Members:        p08Members(p08Ref(models.MediaKindVideo, 2), p08Ref(models.MediaKindVideo, 3)),
			Representative: p08Ref(models.MediaKindVideo, 3),
		}); err != nil {
			return err
		}
		if err := r.Copyright.SetSceneCopyrights(ctx, 1, copyrights); err != nil {
			return err
		}
		if err := batchRelationsFixture(ctx, r, artists); err != nil {
			return err
		}
		_, err := r.VisualStack.Create(ctx, models.VisualStackCreateInput{
			Members:        p08Members(p08Ref(models.MediaKindImage, 2), p08Ref(models.MediaKindImage, 4)),
			Representative: p08Ref(models.MediaKindImage, 4),
		})
		return err
	}))

	query := `query {
  findImages(filter:{per_page:-1, sort:"id", direction:ASC}) { images { id
    artists { id name } copyrights { id name } primary_copyright { id }
    visual_stack { id member_count } } }
  findTags(filter:{per_page:-1}) { tags { id image_count scene_count } }
  findPerformers(filter:{per_page:-1}) { performers { id scene_count image_count gallery_count o_counter } }
  findScenes(filter:{per_page:-1, sort:"id", direction:ASC}) { scenes { id urls
    tags { id name } performers { id name image_path } galleries { id title }
    copyrights { id name } visual_stack { id member_count } stash_ids { endpoint stash_id }
    scene_markers { id title seconds primary_tag { id name } }
    groups { group { id name } scene_index } movies { movie { id } scene_index } } }
  findGalleries(filter:{per_page:-1, sort:"id", direction:ASC}) { galleries { id urls image_count
    tags { id } performers { id image_path } scenes { id } chapters { id title image_index } } }
  imageRelations: findImages(filter:{per_page:-1, sort:"id", direction:ASC}) { images { id urls
    tags { id } performers { id image_path } galleries { id } } }
  findStudios(filter:{per_page:-1, sort:"id", direction:ASC}) { studios { id image_path
    url urls aliases tags { id } stash_ids { endpoint stash_id }
    parent_studio { id image_path } child_studios { id name image_path }
    scene_count scene_count_all: scene_count(depth: -1) scene_count_one: scene_count(depth: 1)
    image_count image_count_all: image_count(depth: -1)
    gallery_count gallery_count_all: gallery_count(depth: -1)
    performer_count performer_count_all: performer_count(depth: -1)
    group_count group_count_all: group_count(depth: -1)
    scene_marker_count scene_marker_count_all: scene_marker_count(depth: -1)
    o_counter o_counter_all: o_counter(depth: -1) } }
}`
	// The same stores without their many-record methods leave every batch
	// loader nil, so each field resolves one record at a time.
	perRecordRepo := unbatchedRepository(r)
	perRecordHandler := loaders.Middleware{Repository: perRecordRepo}.Middleware(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		l := loaders.From(req.Context())
		require.Nil(t, l.SceneTagIDs)
		require.Nil(t, l.StudioSceneCount.For(nil))
		require.Nil(t, l.ImageArtistIDs)
		require.Nil(t, l.SceneMarkers)
		require.Nil(t, l.GalleryChapters)
	}))
	perRecordHandler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	perRecord := loaderGraphQL(t, perRecordRepo, query)
	result := loaderGraphQL(t, r, query)
	require.JSONEq(t, string(perRecord), string(result))
	require.Contains(t, string(result), `"primary_copyright":{"id"`)
	require.Contains(t, string(result), `"member_count":2`)
	require.Contains(t, string(result), `"image_count":1,"image_count_all":2`)
	for _, want := range []string{`"urls":["https://b.example","https://a.example"]`, `"aliases":["alpha","zed"]`,
		`"child_studios":[{"id":"1"`, `"image_count":2,"tags":[{"id"`, `"stash_ids":[{"endpoint":"https://e1"`,
		`"visual_stack":{"id":"1","member_count":2}`, `"seconds":5,`, `"scene_index":4`, `"image_index":1}`} {
		require.Contains(t, string(result), want)
	}
}

// Every batch loader is built for a real repository; a nil one silently
// falls back to per-record queries.
func TestBatchLoadersAreBuiltForSQLiteRepository(t *testing.T) {
	r := p07Fixture(t)
	called := false
	handler := loaders.Middleware{Repository: r}.Middleware(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		l := loaders.From(req.Context())
		for name, loader := range map[string]any{
			"TagImageCount": l.TagImageCount, "TagSceneCount": l.TagSceneCount,
			"PerformerSceneCount": l.PerformerSceneCount, "PerformerImageCount": l.PerformerImageCount,
			"PerformerGalleryCount": l.PerformerGalleryCount, "PerformerOCount": l.PerformerOCount,
			"StudioHasImage": l.StudioHasImage, "PerformerHasImage": l.PerformerHasImage,
			"GalleryImageCount": l.GalleryImageCount,
		} {
			require.NotNil(t, loader.(*loaders.CountLoader), name)
		}
		for name, loader := range map[string]any{
			"SceneURLs": l.SceneURLs, "ImageURLs": l.ImageURLs, "GalleryURLs": l.GalleryURLs,
			"StudioURLs": l.StudioURLs, "StudioAliases": l.StudioAliases,
		} {
			require.NotNil(t, loader.(*loaders.StringsLoader), name)
		}
		require.NotNil(t, l.SceneStashIDs, "SceneStashIDs")
		require.NotNil(t, l.SceneMarkers, "SceneMarkers")
		require.NotNil(t, l.SceneGroups, "SceneGroups")
		require.NotNil(t, l.GalleryChapters, "GalleryChapters")
		require.NotNil(t, l.StudioStashIDs, "StudioStashIDs")
		for name, loader := range map[string]*loaders.StudioCountLoaders{
			"StudioSceneCount": l.StudioSceneCount, "StudioImageCount": l.StudioImageCount,
			"StudioGalleryCount": l.StudioGalleryCount, "StudioPerformerCount": l.StudioPerformerCount,
			"StudioGroupCount": l.StudioGroupCount, "StudioMarkerCount": l.StudioMarkerCount,
			"StudioOCount": l.StudioOCount,
		} {
			for _, depth := range []int{0, -1} {
				require.NotNil(t, loader.For(&depth), "%s depth %d", name, depth)
			}
			require.NotNil(t, loader.For(nil), name)
		}
		for name, loader := range map[string]*loaders.RelatedIDsLoader{
			"ImageVisualStackIDs": l.ImageVisualStackIDs, "ImageArtistIDs": l.ImageArtistIDs,
			"ImageCopyrightIDs": l.ImageCopyrightIDs, "ImagePrimaryCopyrightIDs": l.ImagePrimaryCopyrightIDs,
			"SceneTagIDs": l.SceneTagIDs, "ScenePerformerIDs": l.ScenePerformerIDs,
			"SceneGalleryIDs": l.SceneGalleryIDs, "SceneVisualStackIDs": l.SceneVisualStackIDs,
			"SceneCopyrightIDs": l.SceneCopyrightIDs, "ImageTagIDs": l.ImageTagIDs,
			"ImagePerformerIDs": l.ImagePerformerIDs, "ImageGalleryIDs": l.ImageGalleryIDs,
			"GalleryTagIDs": l.GalleryTagIDs, "GalleryPerformerIDs": l.GalleryPerformerIDs,
			"GallerySceneIDs": l.GallerySceneIDs, "StudioTagIDs": l.StudioTagIDs,
			"StudioChildIDs": l.StudioChildIDs,
		} {
			require.NotNil(t, loader, name)
		}
		called = true
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	require.True(t, called)
}

// batchRelationsFixture gives Videos, Images, Galleries and Artists several
// ordered relations of each kind that list cards show.
func batchRelationsFixture(ctx context.Context, r models.Repository, artists []int) error {
	var tags []int
	for _, name := range []string{"tag b", "tag a", "tag c"} {
		tag := models.NewTag()
		tag.Name = name
		if err := r.Tag.Create(ctx, &models.CreateTagInput{Tag: &tag}); err != nil {
			return err
		}
		tags = append(tags, tag.ID)
	}
	var performers []int
	for _, name := range []string{"Character B", "Character A"} {
		performer := models.NewPerformer()
		performer.Name = name
		if err := r.Performer.Create(ctx, &models.CreatePerformerInput{Performer: &performer}); err != nil {
			return err
		}
		performers = append(performers, performer.ID)
	}
	gallery := models.NewGallery()
	gallery.Title = "Gallery"
	if err := r.Gallery.Create(ctx, &models.CreateGalleryInput{Gallery: &gallery}); err != nil {
		return err
	}
	if err := r.Gallery.AddImages(ctx, gallery.ID, 1, 3); err != nil {
		return err
	}
	for i, seconds := range []float64{20, 5} {
		marker := models.NewSceneMarker()
		marker.SceneID, marker.PrimaryTagID, marker.Seconds = 1, tags[i], seconds
		if err := r.SceneMarker.Create(ctx, &marker); err != nil {
			return err
		}
	}
	for i, index := range []int{2, 1} {
		chapter := models.NewGalleryChapter()
		chapter.GalleryID, chapter.Title, chapter.ImageIndex = gallery.ID, fmt.Sprintf("Chapter %d", i), index
		if err := r.GalleryChapter.Create(ctx, &chapter); err != nil {
			return err
		}
	}
	var groups []models.GroupsScenes
	for i, name := range []string{"Collection B", "Collection A"} {
		group := models.NewGroup()
		group.Name = name
		if err := r.Group.Create(ctx, &group); err != nil {
			return err
		}
		index := i + 3
		groups = append(groups, models.GroupsScenes{GroupID: group.ID, SceneIndex: &index})
	}
	if _, err := r.Scene.UpdatePartial(ctx, 2, models.ScenePartial{
		GroupIDs: &models.UpdateGroupIDs{Groups: groups, Mode: models.RelationshipUpdateModeSet},
	}); err != nil {
		return err
	}
	urls := &models.UpdateStrings{Values: []string{"https://b.example", "https://a.example"}, Mode: models.RelationshipUpdateModeSet}
	tagIDs := &models.UpdateIDs{IDs: tags, Mode: models.RelationshipUpdateModeSet}
	performerIDs := &models.UpdateIDs{IDs: performers, Mode: models.RelationshipUpdateModeSet}
	galleryIDs := &models.UpdateIDs{IDs: []int{gallery.ID}, Mode: models.RelationshipUpdateModeSet}
	if _, err := r.Scene.UpdatePartial(ctx, 1, models.ScenePartial{
		URLs: urls, TagIDs: tagIDs, PerformerIDs: performerIDs, GalleryIDs: galleryIDs,
		StashIDs: &models.UpdateStashIDs{StashIDs: []models.StashID{
			{StashID: "b", Endpoint: "https://e2"}, {StashID: "a", Endpoint: "https://e1"},
		}, Mode: models.RelationshipUpdateModeSet},
	}); err != nil {
		return err
	}
	if _, err := r.Scene.UpdatePartial(ctx, 4, models.ScenePartial{TagIDs: &models.UpdateIDs{IDs: tags[1:], Mode: models.RelationshipUpdateModeSet}}); err != nil {
		return err
	}
	if _, err := r.Image.UpdatePartial(ctx, 3, models.ImagePartial{URLs: urls, TagIDs: tagIDs, PerformerIDs: performerIDs}); err != nil {
		return err
	}
	if _, err := r.Gallery.UpdatePartial(ctx, gallery.ID, models.GalleryPartial{URLs: urls, TagIDs: tagIDs, PerformerIDs: performerIDs}); err != nil {
		return err
	}
	_, err := r.Studio.UpdatePartial(ctx, models.StudioPartial{
		ID: artists[1], URLs: urls, TagIDs: tagIDs,
		Aliases: &models.UpdateStrings{Values: []string{"zed", "alpha"}, Mode: models.RelationshipUpdateModeSet},
		StashIDs: &models.UpdateStashIDs{StashIDs: []models.StashID{
			{StashID: "b", Endpoint: "https://e2"}, {StashID: "a", Endpoint: "https://e1"},
		}, Mode: models.RelationshipUpdateModeSet},
	})
	return err
}

// loaderGraphQL runs query through the request loaders, as the server does.
func loaderGraphQL(t *testing.T, r models.Repository, query string) json.RawMessage {
	t.Helper()
	body, err := json.Marshal(map[string]any{"query": query})
	require.NoError(t, err)
	server := handler.NewDefaultServer(NewExecutableSchema(Config{Resolvers: &Resolver{repository: r, hookExecutor: p06NoHooks{}}}))
	request := httptest.NewRequest(http.MethodPost, "/graphql", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	loaders.Middleware{Repository: r}.Middleware(server).ServeHTTP(response, request)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var result struct {
		Errors []json.RawMessage `json:"errors"`
		Data   json.RawMessage   `json:"data"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
	require.Empty(t, result.Errors, response.Body.String())
	return result.Data
}

// unbatchedRepository hides the stores' many-record methods behind their
// interfaces.
func unbatchedRepository(r models.Repository) models.Repository {
	r.Scene = struct{ models.SceneReaderWriter }{r.Scene}
	r.Image = struct{ models.ImageReaderWriter }{r.Image}
	r.Gallery = struct{ models.GalleryReaderWriter }{r.Gallery}
	r.Studio = struct{ models.StudioReaderWriter }{r.Studio}
	r.Performer = struct{ models.PerformerReaderWriter }{r.Performer}
	r.Group = struct{ models.GroupReaderWriter }{r.Group}
	r.SceneMarker = struct{ models.SceneMarkerReaderWriter }{r.SceneMarker}
	r.Tag = struct{ models.TagReaderWriter }{r.Tag}
	r.VisualStack = struct{ models.VisualStackReaderWriter }{r.VisualStack}
	r.Copyright = struct{ models.CopyrightReaderWriter }{r.Copyright}
	r.ImageArtist = struct{ models.ImageArtistReaderWriter }{r.ImageArtist}
	r.GalleryChapter = struct {
		models.GalleryChapterReaderWriter
	}{r.GalleryChapter}
	return r
}
