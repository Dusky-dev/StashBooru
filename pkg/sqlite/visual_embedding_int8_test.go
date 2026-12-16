package sqlite

import (
	"context"
	"math"
	"math/rand"
	"sort"
	"testing"

	sqlite_vec "github.com/asg017/sqlite-vec-go-bindings/cgo"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

func cosine(a, b []float32) float64 {
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	return dot / math.Sqrt(na*nb)
}

// clusteredEmbeddings imitates an image library: groups of near-duplicates
// and variations around shared directions, plus unrelated noise.
func clusteredEmbeddings(r *rand.Rand, n int) [][]float32 {
	const clusters = 40
	centers := make([][]float32, clusters)
	for c := range centers {
		centers[c] = make([]float32, VisualEmbeddingDimensions)
		for i := range centers[c] {
			centers[c][i] = float32(r.NormFloat64())
		}
	}
	out := make([][]float32, n)
	for k := range out {
		c := centers[r.Intn(clusters)]
		spread := 0.3 + r.Float64()*1.2
		v := make([]float32, VisualEmbeddingDimensions)
		for i := range v {
			v[i] = c[i] + float32(r.NormFloat64()*spread)
		}
		out[k], _ = normalizeVisualEmbedding(v)
	}
	return out
}

func topK(vectors [][]float32, ref, k int) []int {
	type scored struct {
		id  int
		sim float64
	}
	all := make([]scored, 0, len(vectors))
	for id, v := range vectors {
		if id != ref {
			all = append(all, scored{id, cosine(vectors[ref], v)})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].sim > all[j].sim })
	out := make([]int, k)
	for i := range out {
		out[i] = all[i].id
	}
	return out
}

func TestInt8EmbeddingsKeepNeighbours(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	vectors := clusteredEmbeddings(r, 3000)
	dequantized := make([][]float32, len(vectors))
	worst := 1.0
	for i, v := range vectors {
		var err error
		dequantized[i], err = decodeVisualEmbedding(quantizeVisualEmbedding(v))
		require.NoError(t, err)
		worst = math.Min(worst, cosine(v, dequantized[i]))
	}
	require.Greater(t, worst, 0.999, "a single vector barely moves")

	overlap, total := 0, 0
	for ref := 0; ref < 300; ref++ {
		want := map[int]bool{}
		for _, id := range topK(vectors, ref, 10) {
			want[id] = true
		}
		for _, id := range topK(dequantized, ref, 10) {
			if want[id] {
				overlap++
			}
		}
		total += 10
	}
	ratio := float64(overlap) / float64(total)
	t.Logf("top-10 overlap float32 vs int8: %.4f, worst single-vector cosine %.6f", ratio, worst)
	require.GreaterOrEqual(t, ratio, 0.95)
}

func openVecTestDB(t *testing.T) (*sqlx.DB, context.Context) {
	db, err := sqlx.Open(sqlite3Driver, ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return db, context.WithValue(context.Background(), dbKey, db)
}

func allocatedSlots(t *testing.T, db *sqlx.DB, table string) (allocated, live int) {
	require.NoError(t, db.Get(&allocated, "SELECT COALESCE(SUM(size),0) FROM "+table+"_chunks"))
	require.NoError(t, db.Get(&live, "SELECT COUNT(*) FROM "+table))
	return
}

func TestRebuildConvertsFloatTableToInt8(t *testing.T) {
	db, ctx := openVecTestDB(t)
	for _, table := range visualEmbeddingTables {
		_, err := db.Exec("CREATE VIRTUAL TABLE " + table + " USING vec0(embedding FLOAT[1024] DISTANCE_METRIC=cosine)")
		require.NoError(t, err)
	}
	r := rand.New(rand.NewSource(3))
	vectors := clusteredEmbeddings(r, 200)
	for id, v := range vectors {
		blob, err := sqlite_vec.SerializeFloat32(v)
		require.NoError(t, err)
		_, err = db.Exec("INSERT INTO image_embedding_vectors(rowid, embedding) VALUES (?, ?)", id+1, blob)
		require.NoError(t, err)
	}
	_, err := db.Exec("INSERT INTO image_embedding_vectors(rowid, embedding) VALUES (999, ?)", make([]byte, 4*VisualEmbeddingDimensions))
	require.NoError(t, err, "a zero vector is dropped by the rebuild")

	tx, err := db.Beginx()
	require.NoError(t, err)
	for _, table := range visualEmbeddingTables {
		_, err := RebuildVisualEmbeddingTable(ctx, tx, table)
		require.NoError(t, err)
	}
	require.NoError(t, tx.Commit())

	var typ string
	require.NoError(t, db.Get(&typ, "SELECT vec_type(embedding) FROM image_embedding_vectors WHERE rowid = 1"))
	require.Equal(t, "int8", typ)
	var count int
	require.NoError(t, db.Get(&count, "SELECT COUNT(*) FROM image_embedding_vectors"))
	require.Equal(t, 200, count)

	matches, err := VisualEmbeddings.FindSimilarImages(ctx, 1, 5)
	require.NoError(t, err)
	got := map[int]bool{}
	for _, m := range matches {
		got[m.ID-1] = true
	}
	hits := 0
	for _, id := range topK(vectors, 0, 5) {
		if got[id] {
			hits++
		}
	}
	require.GreaterOrEqual(t, hits, 4, "KNN on the converted table matches float32 neighbours")

	// The exact scan used for limits above sqlite-vec's k cap also works.
	all, err := VisualEmbeddings.FindSimilarImages(ctx, 1, sqliteVecKNNMaxK)
	require.NoError(t, err)
	require.Len(t, all, 199)
	require.Equal(t, matches[0].ID, all[0].ID)
}

func TestReembedLeakIsCompacted(t *testing.T) {
	db, _ := openVecTestDB(t)
	for _, table := range visualEmbeddingTables {
		_, err := db.Exec("CREATE VIRTUAL TABLE " + table + " USING vec0(embedding INT8[1024] DISTANCE_METRIC=cosine)")
		require.NoError(t, err)
	}
	_, err := db.Exec("CREATE TABLE visual_embedding_sources (entity_type TEXT, entity_id INTEGER, model TEXT, source_key TEXT, updated_at DATETIME, PRIMARY KEY (entity_type, entity_id))")
	require.NoError(t, err)
	r := rand.New(rand.NewSource(5))
	upsertAll := func() {
		tx, err := db.Beginx()
		require.NoError(t, err)
		txCtx := context.WithValue(context.Background(), txnKey, tx)
		for id, v := range clusteredEmbeddings(r, 1500) {
			require.NoError(t, VisualEmbeddings.UpsertImage(txCtx, id+1, v, "k"))
		}
		require.NoError(t, tx.Commit())
	}
	upsertAll()
	before, live := allocatedSlots(t, db, "image_embedding_vectors")
	require.Equal(t, 1500, live)
	upsertAll()
	upsertAll()
	leaked, live := allocatedSlots(t, db, "image_embedding_vectors")
	require.Equal(t, 1500, live)
	require.Greater(t, leaked, 2*before, "sqlite-vec leaves the old slots behind")

	tx, err := db.Beginx()
	require.NoError(t, err)
	txCtx := context.WithValue(context.Background(), txnKey, tx)
	n, err := VisualEmbeddings.CompactVisualEmbeddings(txCtx)
	require.NoError(t, err)
	require.NoError(t, tx.Commit())
	require.Equal(t, 1, n)
	after, live := allocatedSlots(t, db, "image_embedding_vectors")
	require.Equal(t, 1500, live)
	require.Equal(t, before, after)
	t.Logf("slots: fresh %d, after 2 re-embeds %d, compacted %d", before, leaked, after)

	tx, err = db.Beginx()
	require.NoError(t, err)
	n, err = VisualEmbeddings.CompactVisualEmbeddings(context.WithValue(context.Background(), txnKey, tx))
	require.NoError(t, err)
	require.NoError(t, tx.Commit())
	require.Equal(t, 0, n, "nothing to do on a compact table")
}
