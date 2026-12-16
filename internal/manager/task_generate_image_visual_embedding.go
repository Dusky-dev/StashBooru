package manager

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"

	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sqlite"
	"github.com/stashapp/stash/pkg/txn"
	"github.com/stashapp/stash/pkg/visualembedding"
)

// VisualEmbedderFactory opens the visual embedding worker the user set up:
// the local EVA02 worker or a remote one. It returns the backend name
// ("local" or "remote") for messages. The api package sets it, because the
// remote worker settings live there.
var VisualEmbedderFactory func() (visualembedding.Embedder, string, error)

// ErrVisualEmbeddingStore marks a failure to save an embedding, as opposed
// to the worker failing on one file.
var ErrVisualEmbeddingStore = errors.New("storing visual embedding")

// ImageVisualEmbeddingSourceKey identifies the file contents an embedding
// was made from, so unchanged files are not embedded again.
func ImageVisualEmbeddingSourceKey(path string) (string, error) {
	stat, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s:%d:%d", path, stat.Size(), stat.ModTime().UnixNano()), nil
}

// imageVisualEmbeddingCurrent reports whether the Image already has an
// embedding of the file at path as it is now. ctx must hold a transaction.
func imageVisualEmbeddingCurrent(ctx context.Context, imageID int, path string) (bool, error) {
	sourceKey, err := ImageVisualEmbeddingSourceKey(path)
	if err != nil {
		return false, err
	}
	return sqlite.VisualEmbeddings.HasCurrentImage(ctx, imageID, sourceKey)
}

// EmbedImageVisual embeds the file at path with client and stores it as the
// Image's visual embedding, unless the stored one is already current and
// overwrite is false. It reports whether it ran the model. A failure to save
// wraps ErrVisualEmbeddingStore.
func EmbedImageVisual(ctx context.Context, r models.TxnManager, client visualembedding.Embedder, imageID int, path string, overwrite bool) (bool, error) {
	sourceKey, err := ImageVisualEmbeddingSourceKey(path)
	if err != nil {
		return false, err
	}

	if !overwrite {
		var current bool
		if err := txn.WithReadTxn(ctx, r, func(ctx context.Context) error {
			var checkErr error
			current, checkErr = sqlite.VisualEmbeddings.HasCurrentImage(ctx, imageID, sourceKey)
			return checkErr
		}); err != nil {
			return false, fmt.Errorf("%w for image %d: %v", ErrVisualEmbeddingStore, imageID, err)
		}
		if current {
			return false, nil
		}
	}

	embedding, err := client.Embed(ctx, path)
	if err != nil {
		return false, err
	}
	if err := txn.WithTxn(ctx, r, func(ctx context.Context) error {
		return sqlite.VisualEmbeddings.UpsertImage(ctx, imageID, embedding, sourceKey)
	}); err != nil {
		return false, fmt.Errorf("%w for image %d: %v", ErrVisualEmbeddingStore, imageID, err)
	}
	return true, nil
}

// CompactImageVisualEmbeddings gives back the space that re-embedded items
// leave in the vector tables, once enough has piled up.
func CompactImageVisualEmbeddings(ctx context.Context, r models.TxnManager) {
	if err := txn.WithTxn(ctx, r, func(ctx context.Context) error {
		compacted, err := sqlite.VisualEmbeddings.CompactVisualEmbeddings(ctx)
		if compacted > 0 {
			logger.Infof("visual similarity: compacted %d embedding table(s)", compacted)
		}
		return err
	}); err != nil {
		logger.Warnf("visual similarity: compacting embeddings: %v", err)
	}
}

// visualEmbeddingSession shares one worker between all the embedding tasks
// of a scan or generate job. The worker is opened on first use. When it
// can't be used (no model, slim Docker image, remote worker down) the job
// logs why once and skips embeddings; the rest of the job carries on.
type visualEmbeddingSession struct {
	repository models.Repository

	openOnce sync.Once
	client   visualembedding.Embedder
	backend  string
	err      error

	embedded  atomic.Int64
	closeOnce sync.Once
}

func newVisualEmbeddingSession(repository models.Repository) *visualEmbeddingSession {
	return &visualEmbeddingSession{repository: repository}
}

func (s *visualEmbeddingSession) open(ctx context.Context) (visualembedding.Embedder, error) {
	s.openOnce.Do(func() {
		s.client, s.backend, s.err = openVisualEmbedder(ctx)
		if s.err != nil {
			logger.Warnf("Skipping visual embeddings: %v", s.err)
		}
	})
	return s.client, s.err
}

func openVisualEmbedder(ctx context.Context) (visualembedding.Embedder, string, error) {
	if VisualEmbedderFactory == nil {
		return nil, "local", errors.New("visual embeddings are not available in this build")
	}
	client, backend, err := VisualEmbedderFactory()
	if err != nil {
		return nil, backend, fmt.Errorf("opening %s visual embedding worker: %w", backend, err)
	}
	status, err := client.Status(ctx)
	if err != nil {
		_ = client.Close()
		return nil, backend, fmt.Errorf("checking %s visual embedding worker: %w", backend, err)
	}
	if !status.Installed {
		_ = client.Close()
		if backend == "remote" {
			return nil, backend, errors.New("the remote visual embedding worker does not have the embedding model installed")
		}
		return nil, backend, errors.New("the visual similarity model is not installed; download it from Settings > Processing > Similarity and AI tagging first")
	}
	return client, backend, nil
}

func (s *visualEmbeddingSession) embed(ctx context.Context, imageID int, path string, overwrite bool) {
	client, err := s.open(ctx)
	if err != nil {
		return
	}
	embedded, err := EmbedImageVisual(ctx, s.repository.TxnManager, client, imageID, path, overwrite)
	if err != nil {
		if ctx.Err() == nil {
			logger.Warnf("visual similarity: %s embedding image %d (%s): %v", s.backend, imageID, path, err)
		}
		return
	}
	if embedded {
		s.embedded.Add(1)
	}
}

// close stops the worker, which frees the model's memory, and compacts the
// vector tables if anything was embedded.
func (s *visualEmbeddingSession) close(ctx context.Context) {
	s.closeOnce.Do(func() {
		if s.client == nil {
			return
		}
		if s.embedded.Load() > 0 {
			CompactImageVisualEmbeddings(ctx, s.repository.TxnManager)
		}
		if err := s.client.Close(); err != nil {
			logger.Warnf("visual similarity: closing %s worker: %v", s.backend, err)
		}
	})
}

// GenerateImageVisualEmbeddingTask embeds an Image's primary file for Find
// similar and related content.
type GenerateImageVisualEmbeddingTask struct {
	session   *visualEmbeddingSession
	ImageID   int
	Path      string
	Overwrite bool
}

func (t *GenerateImageVisualEmbeddingTask) GetDescription() string {
	return fmt.Sprintf("Generating visual embedding for %s", t.Path)
}

func (t *GenerateImageVisualEmbeddingTask) Start(ctx context.Context) {
	t.session.embed(ctx, t.ImageID, t.Path, t.Overwrite)
}

// required reports whether the embedding is missing or out of date. ctx must
// hold a read transaction.
func (t *GenerateImageVisualEmbeddingTask) required(ctx context.Context) bool {
	if t.Overwrite {
		return true
	}
	current, err := imageVisualEmbeddingCurrent(ctx, t.ImageID, t.Path)
	if err != nil {
		// Let the task run and report the problem.
		return true
	}
	return !current
}
