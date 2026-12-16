package migrations

import (
	"context"

	"github.com/jmoiron/sqlx"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/sqlite"
)

// post109 converts the visual embedding tables from FLOAT[1024] to
// INT8[1024] (4 KB to 1 KB per item) without re-embedding anything, and
// drops the slots that re-embedding left behind.
func post109(ctx context.Context, db *sqlx.DB) error {
	logger.Info("Running post-migration for schema version 109")
	m := migrator{db: db}
	return m.withTxn(ctx, func(tx *sqlx.Tx) error {
		return convertVisualEmbeddingsToInt8(ctx, tx)
	})
}

func convertVisualEmbeddingsToInt8(ctx context.Context, tx *sqlx.Tx) error {
	for _, table := range []string{"image_embedding_vectors", "scene_embedding_vectors"} {
		n, err := sqlite.RebuildVisualEmbeddingTable(ctx, tx, table)
		if err != nil {
			return err
		}
		if n > 0 {
			logger.Infof("Converted %d %s to int8", n, table)
		}
	}
	return nil
}

func init() {
	sqlite.RegisterPostMigration(109, post109)
}
