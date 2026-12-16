package manager

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/mocks"
	"github.com/stashapp/stash/pkg/visualembedding"
)

type fakeEmbedder struct {
	status    visualembedding.ModelStatus
	statusErr error
	embeds    int
	closed    int
}

func (f *fakeEmbedder) Status(context.Context) (visualembedding.ModelStatus, error) {
	return f.status, f.statusErr
}

func (f *fakeEmbedder) Embed(context.Context, string) ([]float32, error) {
	f.embeds++
	return nil, errors.New("not used")
}

func (f *fakeEmbedder) Tag(context.Context, string, float64, int) ([]visualembedding.TagPrediction, error) {
	return nil, nil
}

func (f *fakeEmbedder) Close() error {
	f.closed++
	return nil
}

func withVisualEmbedderFactory(t *testing.T, client *fakeEmbedder, backend string, err error) *int {
	t.Helper()
	previous := VisualEmbedderFactory
	t.Cleanup(func() { VisualEmbedderFactory = previous })
	calls := 0
	VisualEmbedderFactory = func() (visualembedding.Embedder, string, error) {
		calls++
		if err != nil {
			return nil, backend, err
		}
		return client, backend, nil
	}
	return &calls
}

func TestVisualEmbeddingSessionOpen(t *testing.T) {
	ctx := context.Background()

	t.Run("model not installed", func(t *testing.T) {
		client := &fakeEmbedder{}
		calls := withVisualEmbedderFactory(t, client, "local", nil)
		s := newVisualEmbeddingSession(mocks.NewDatabase().Repository())

		_, err := s.open(ctx)
		assert.ErrorContains(t, err, "not installed")
		assert.Equal(t, 1, client.closed, "an unusable worker is stopped")

		// Later tasks reuse the result instead of starting the worker again.
		s.embed(ctx, 1, "a.png", false)
		assert.Equal(t, 1, *calls)
		assert.Equal(t, 0, client.embeds)
	})

	t.Run("remote model not installed", func(t *testing.T) {
		withVisualEmbedderFactory(t, &fakeEmbedder{}, "remote", nil)
		_, err := newVisualEmbeddingSession(mocks.NewDatabase().Repository()).open(ctx)
		assert.ErrorContains(t, err, "remote visual embedding worker")
	})

	t.Run("worker unavailable (slim image)", func(t *testing.T) {
		withVisualEmbedderFactory(t, &fakeEmbedder{statusErr: errors.New("needs numpy and onnxruntime")}, "local", nil)
		_, err := newVisualEmbeddingSession(mocks.NewDatabase().Repository()).open(ctx)
		assert.ErrorContains(t, err, "numpy and onnxruntime")
	})

	t.Run("factory error", func(t *testing.T) {
		withVisualEmbedderFactory(t, nil, "remote", errors.New("bad URL"))
		_, err := newVisualEmbeddingSession(mocks.NewDatabase().Repository()).open(ctx)
		assert.ErrorContains(t, err, "bad URL")
	})

	t.Run("ready", func(t *testing.T) {
		client := &fakeEmbedder{status: visualembedding.ModelStatus{Installed: true}}
		withVisualEmbedderFactory(t, client, "local", nil)
		s := newVisualEmbeddingSession(mocks.NewDatabase().Repository())
		got, err := s.open(ctx)
		assert.NoError(t, err)
		assert.Same(t, client, got)

		s.close(ctx)
		s.close(ctx)
		assert.Equal(t, 1, client.closed)
	})
}

func TestGenerateJobQueuesImageVisualEmbedding(t *testing.T) {
	config.InitializeEmpty()

	image := &models.Image{
		ID: 7,
		Files: models.NewRelatedFiles([]models.File{
			&models.ImageFile{BaseFile: &models.BaseFile{ID: 2, Path: "/library/a.png"}},
			&models.ImageFile{BaseFile: &models.BaseFile{ID: 3, Path: "/library/copy/a.png"}},
		}),
	}

	db := mocks.NewDatabase()
	session := newVisualEmbeddingSession(db.Repository())

	// Unavailable worker: nothing is queued.
	j := &GenerateJob{repository: db.Repository(), input: GenerateMetadataInput{ImageVisualEmbeddings: true}, overwrite: true}
	queue := make(chan Task, 10)
	j.queueImageJob(context.Background(), nil, image, queue)
	assert.Len(t, queue, 0)

	// One task per Image, for its primary file.
	j.visualEmbeddings = session
	j.queueImageJob(context.Background(), nil, image, queue)
	assert.Equal(t, totalsGenerate{imageVisualEmbeddings: 1, tasks: 1}, j.totals)
	assert.Len(t, queue, 1)
	task := (<-queue).(*GenerateImageVisualEmbeddingTask)
	assert.Equal(t, 7, task.ImageID)
	assert.Equal(t, "/library/a.png", task.Path)
	assert.True(t, task.Overwrite)
}

func TestMakeGenerateOptionsImageVisualEmbeddings(t *testing.T) {
	config.InitializeEmpty()
	previousManager := instance
	instance = &Manager{Config: config.GetInstance()}
	t.Cleanup(func() { instance = previousManager })

	off := makeGenerateOptions(ScanMetadataInput{})
	assert.Nil(t, off.GenerateImageVisualEmbeddings)

	on := makeGenerateOptions(ScanMetadataInput{ScanMetadataOptions: config.ScanMetadataOptions{ScanGenerateImageVisualEmbeddings: true}})
	assert.NotNil(t, on.GenerateImageVisualEmbeddings)
}
