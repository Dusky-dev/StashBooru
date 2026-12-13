//go:build integration
// +build integration

package api

import (
	"bytes"
	"context"
	"encoding/json"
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
  findStudios(filter:{per_page:-1, sort:"id", direction:ASC}) { studios { id image_path
    scene_count scene_count_all: scene_count(depth: -1) scene_count_one: scene_count(depth: 1)
    image_count image_count_all: image_count(depth: -1)
    gallery_count gallery_count_all: gallery_count(depth: -1)
    performer_count performer_count_all: performer_count(depth: -1)
    group_count group_count_all: group_count(depth: -1)
    scene_marker_count scene_marker_count_all: scene_marker_count(depth: -1)
    o_counter o_counter_all: o_counter(depth: -1) } }
}`
	perRecord := p07GraphQL(t, r, query, nil)

	body, err := json.Marshal(map[string]any{"query": query})
	require.NoError(t, err)
	server := handler.NewDefaultServer(NewExecutableSchema(Config{Resolvers: &Resolver{repository: r, hookExecutor: p06NoHooks{}}}))
	batched := loaders.Middleware{Repository: r}.Middleware(server)
	request := httptest.NewRequest(http.MethodPost, "/graphql", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	batched.ServeHTTP(response, request)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var result struct {
		Errors []json.RawMessage `json:"errors"`
		Data   json.RawMessage   `json:"data"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
	require.Empty(t, result.Errors)
	require.JSONEq(t, string(perRecord), string(result.Data))
	require.Contains(t, string(result.Data), `"primary_copyright":{"id"`)
	require.Contains(t, string(result.Data), `"member_count":2`)
	require.Contains(t, string(result.Data), `"image_count":1,"image_count_all":2`)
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
			"StudioHasImage": l.StudioHasImage,
		} {
			require.NotNil(t, loader.(*loaders.CountLoader), name)
		}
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
		} {
			require.NotNil(t, loader, name)
		}
		called = true
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	require.True(t, called)
}
