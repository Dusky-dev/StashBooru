package sqlite

import (
	"context"
	"database/sql"
	"encoding/binary"
	"fmt"
	"math"

	"github.com/jmoiron/sqlx"
	"github.com/stashapp/stash/pkg/logger"
)

// Since schema 109, visual embeddings are stored as INT8[1024] instead of
// FLOAT[1024]: 1 KB per item instead of 4 KB. Each vector is scaled so its
// largest component is ±127 before rounding. Cosine distance ignores a
// vector's length, so the per-vector scale is lost on purpose; rounding moves
// each component by at most half a step.
const visualEmbeddingVectorDDL = "CREATE VIRTUAL TABLE %s USING vec0(embedding INT8[%d] DISTANCE_METRIC=cosine)"

var visualEmbeddingTables = []string{"image_embedding_vectors", "scene_embedding_vectors"}

// quantizeVisualEmbedding converts a normalized vector to int8 bytes.
func quantizeVisualEmbedding(normalized []float32) []byte {
	var maxAbs float64
	for _, value := range normalized {
		maxAbs = math.Max(maxAbs, math.Abs(float64(value)))
	}
	out := make([]byte, len(normalized))
	if maxAbs == 0 {
		return out
	}
	scale := 127 / maxAbs
	for i, value := range normalized {
		q := math.Round(float64(value) * scale)
		q = math.Max(-127, math.Min(127, q))
		out[i] = byte(int8(q))
	}
	return out
}

// serializeVisualEmbeddingInt8 validates, normalizes and quantizes a vector
// for INSERT ... VALUES (?, vec_int8(?)).
func serializeVisualEmbeddingInt8(embedding []float32) ([]byte, error) {
	normalized, err := normalizeVisualEmbedding(embedding)
	if err != nil {
		return nil, err
	}
	return quantizeVisualEmbedding(normalized), nil
}

// decodeVisualEmbedding reads a stored vector, int8 or (before schema 109)
// float32, as a unit-length float32 vector.
func decodeVisualEmbedding(blob []byte) ([]float32, error) {
	values := make([]float32, VisualEmbeddingDimensions)
	switch len(blob) {
	case VisualEmbeddingDimensions:
		for i := range values {
			values[i] = float32(int8(blob[i]))
		}
	case 4 * VisualEmbeddingDimensions:
		for i := range values {
			values[i] = math.Float32frombits(binary.LittleEndian.Uint32(blob[4*i:]))
		}
	default:
		return nil, fmt.Errorf("embedding has %d bytes, expected %d (int8) or %d (float32)", len(blob), VisualEmbeddingDimensions, 4*VisualEmbeddingDimensions)
	}
	return normalizeVisualEmbedding(values)
}

// toInt8Blob converts a stored vector of either format to int8 bytes.
func toInt8Blob(blob []byte) ([]byte, error) {
	if len(blob) == VisualEmbeddingDimensions {
		return blob, nil
	}
	values, err := decodeVisualEmbedding(blob)
	if err != nil {
		return nil, err
	}
	return quantizeVisualEmbedding(values), nil
}

// VisualEmbeddingDB is what a vector table rebuild needs: a migration's
// *sqlx.Tx, or the current transaction through dbWrapper.
type VisualEmbeddingDB interface {
	QueryxContext(ctx context.Context, query string, args ...interface{}) (*sqlx.Rows, error)
	ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
}

type txVisualEmbeddingDB struct{}

func (txVisualEmbeddingDB) QueryxContext(ctx context.Context, query string, args ...interface{}) (*sqlx.Rows, error) {
	return dbWrapper.Queryx(ctx, query, args...)
}

func (txVisualEmbeddingDB) ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error) {
	return dbWrapper.Exec(ctx, query, args...)
}

// RebuildVisualEmbeddingTable recreates a vec0 table as INT8[1024] with the
// same rows. sqlite-vec 0.1.6 never reuses the slot of a deleted row, so this
// is also how space left by re-embedding is given back.
func RebuildVisualEmbeddingTable(ctx context.Context, db VisualEmbeddingDB, table string) (int, error) {
	if !isVisualEmbeddingTable(table) {
		return 0, fmt.Errorf("unknown visual embedding table %q", table)
	}
	if _, err := db.ExecContext(ctx, "CREATE TEMP TABLE IF NOT EXISTS visual_embedding_rebuild (id INTEGER PRIMARY KEY, embedding BLOB NOT NULL)"); err != nil {
		return 0, err
	}
	defer func() {
		_, _ = db.ExecContext(context.WithoutCancel(ctx), "DROP TABLE IF EXISTS temp.visual_embedding_rebuild")
	}()
	if _, err := db.ExecContext(ctx, "DELETE FROM temp.visual_embedding_rebuild"); err != nil {
		return 0, err
	}

	// Read everything first: writing while a vec0 cursor is open on the same
	// connection is not something to rely on. int8 rows are 1 KB each.
	rows, err := readInt8EmbeddingRows(ctx, db, table)
	if err != nil {
		return 0, err
	}

	for _, r := range rows {
		if _, err := db.ExecContext(ctx, "INSERT INTO temp.visual_embedding_rebuild(id, embedding) VALUES (?, ?)", r.id, r.blob); err != nil {
			return 0, err
		}
	}
	if _, err := db.ExecContext(ctx, fmt.Sprintf("DROP TABLE %s", table)); err != nil {
		return 0, err
	}
	if _, err := db.ExecContext(ctx, fmt.Sprintf(visualEmbeddingVectorDDL, table, VisualEmbeddingDimensions)); err != nil {
		return 0, err
	}
	if _, err := db.ExecContext(ctx, fmt.Sprintf("INSERT INTO %s(rowid, embedding) SELECT id, vec_int8(embedding) FROM temp.visual_embedding_rebuild ORDER BY id", table)); err != nil {
		return 0, err
	}
	return len(rows), nil
}

type int8EmbeddingRow struct {
	id   int64
	blob []byte
}

func readInt8EmbeddingRows(ctx context.Context, db VisualEmbeddingDB, table string) ([]int8EmbeddingRow, error) {
	cursor, err := db.QueryxContext(ctx, fmt.Sprintf("SELECT rowid, embedding FROM %s", table))
	if err != nil {
		return nil, err
	}
	defer cursor.Close()
	var rows []int8EmbeddingRow
	for cursor.Next() {
		var id int64
		var blob []byte
		if err := cursor.Scan(&id, &blob); err != nil {
			return nil, err
		}
		converted, err := toInt8Blob(blob)
		if err != nil {
			// A broken vector would only fail every search; drop it so the
			// item is embedded again by the next index run.
			logger.Warnf("dropping %s row %d: %v", table, id, err)
			continue
		}
		rows = append(rows, int8EmbeddingRow{id: id, blob: converted})
	}
	return rows, cursor.Err()
}

func isVisualEmbeddingTable(table string) bool {
	for _, t := range visualEmbeddingTables {
		if t == table {
			return true
		}
	}
	return false
}

// visualEmbeddingWaste returns the allocated and live row counts of a vec0
// table, from its chunk shadow table.
func visualEmbeddingWaste(ctx context.Context, table string) (allocated, live int, err error) {
	if err = dbWrapper.Get(ctx, &allocated, fmt.Sprintf("SELECT COALESCE(SUM(size), 0) FROM %s_chunks", table)); err != nil {
		return 0, 0, err
	}
	if err = dbWrapper.Get(ctx, &live, fmt.Sprintf("SELECT COUNT(*) FROM %s", table)); err != nil {
		return 0, 0, err
	}
	return allocated, live, nil
}

// CompactVisualEmbeddings rebuilds a vector table when deleted or replaced
// rows hold more than a quarter of its slots (and at least two chunks), so
// re-embedding can no longer grow the database without bound. It must run
// in a write transaction.
func (s *VisualEmbeddingStore) CompactVisualEmbeddings(ctx context.Context) (int, error) {
	compacted := 0
	for _, table := range visualEmbeddingTables {
		allocated, live, err := visualEmbeddingWaste(ctx, table)
		if err != nil {
			return compacted, err
		}
		waste := allocated - live
		if waste <= 2048 || waste*4 <= allocated {
			continue
		}
		if _, err := RebuildVisualEmbeddingTable(ctx, txVisualEmbeddingDB{}, table); err != nil {
			return compacted, fmt.Errorf("compacting %s: %w", table, err)
		}
		compacted++
	}
	return compacted, nil
}
