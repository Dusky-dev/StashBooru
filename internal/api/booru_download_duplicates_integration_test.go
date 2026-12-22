//go:build integration

package api

import (
	"context"
	"testing"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stretchr/testify/require"
)

// The kept image gains what only the removed copy has, and keeps its own
// rating, title and higher counts.
func TestBooruDuplicateMergeAddsOnlyMissingMetadata(t *testing.T) {
	f := newP06SQLiteFixture(t)
	ctx := context.Background()
	var keepID, copyID, galleryID int
	require.NoError(t, f.repository.WithTxn(ctx, func(ctx context.Context) error {
		gallery := models.NewGallery()
		gallery.Title = "Gallery"
		require.NoError(t, f.repository.Gallery.Create(ctx, &models.CreateGalleryInput{Gallery: &gallery}))
		galleryID = gallery.ID
		keepRating, copyRating := 80, 20
		keep := models.NewImage()
		keep.Title, keep.Rating, keep.OCounter = "Mine", &keepRating, 1
		keep.URLs = models.NewRelatedStrings([]string{"https://pawchive.pw/patreon/user/1/post/2"})
		require.NoError(t, f.repository.Image.Create(ctx, &models.CreateImageInput{Image: &keep}))
		keepID = keep.ID
		dup := models.NewImage()
		dup.Title, dup.Rating, dup.OCounter, dup.Details, dup.Organized = "Other", &copyRating, 3, "From the copy", true
		dup.Photographer, dup.Code = "Someone", "C-1"
		dup.URLs = models.NewRelatedStrings([]string{"https://pawchive.pw/patreon/user/1/post/2", "https://example.org/extra"})
		dup.GalleryIDs = models.NewRelatedIDs([]int{gallery.ID})
		dup.TagIDs = models.NewRelatedIDs([]int{f.profileTag.ID})
		require.NoError(t, f.repository.Image.Create(ctx, &models.CreateImageInput{Image: &dup}))
		copyID = dup.ID
		require.NoError(t, f.repository.Image.SetCustomFields(ctx, keep.ID, models.CustomFieldsInput{Full: map[string]interface{}{"source": "mine"}}))
		require.NoError(t, f.repository.Image.SetCustomFields(ctx, dup.ID, models.CustomFieldsInput{Full: map[string]interface{}{"source": "copy", "pixiv": "123"}}))
		return f.repository.ImageArtist.SetImageArtists(ctx, dup.ID, []int{f.artist.ID})
	}))
	var added similarityMetadataCopyCounts
	require.NoError(t, f.repository.WithTxn(ctx, func(ctx context.Context) error {
		from, err := f.repository.Image.Find(ctx, copyID)
		require.NoError(t, err)
		to, err := f.repository.Image.Find(ctx, keepID)
		require.NoError(t, err)
		added, err = mergeBooruDuplicateInto(ctx, f.repository, from, to)
		return err
	}))
	require.Equal(t, 1, added.Tags)
	require.Equal(t, 1, added.Artists)
	require.NoError(t, f.repository.WithReadTxn(ctx, func(ctx context.Context) error {
		kept, err := f.repository.Image.Find(ctx, keepID)
		require.NoError(t, err)
		require.NoError(t, kept.LoadURLs(ctx, f.repository.Image))
		require.NoError(t, kept.LoadGalleryIDs(ctx, f.repository.Image))
		require.NoError(t, kept.LoadTagIDs(ctx, f.repository.Image))
		require.Equal(t, "Mine", kept.Title)
		require.Equal(t, 80, *kept.Rating)
		require.Equal(t, "From the copy", kept.Details)
		require.True(t, kept.Organized)
		require.Equal(t, 3, kept.OCounter)
		require.ElementsMatch(t, []string{"https://pawchive.pw/patreon/user/1/post/2", "https://example.org/extra"}, kept.URLs.List())
		require.Equal(t, []int{galleryID}, kept.GalleryIDs.List())
		require.Equal(t, []int{f.profileTag.ID}, kept.TagIDs.List())
		require.Equal(t, "Someone", kept.Photographer)
		require.Equal(t, "C-1", kept.Code)
		fields, err := f.repository.Image.GetCustomFields(ctx, keepID)
		require.NoError(t, err)
		require.Equal(t, "mine", fields["source"])
		require.Equal(t, "123", fields["pixiv"])
		return nil
	}))
}
