package sqlite

import (
	"context"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

func TestImageVisualStacks(t *testing.T) {
	db, err := sqlx.Open(sqlite3Driver, ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	_, err = db.Exec(`
CREATE TABLE visual_stacks (id INTEGER PRIMARY KEY, title TEXT NOT NULL DEFAULT '', version INTEGER NOT NULL DEFAULT 1);
CREATE TABLE visual_stack_members (stack_id INTEGER, image_id INTEGER, scene_id INTEGER);
INSERT INTO visual_stacks(id, title, version) VALUES (1, 'Pair', 3), (2, '', 1);
INSERT INTO visual_stack_members VALUES (1, 10, NULL), (1, 11, NULL), (2, NULL, 5), (2, 12, NULL);
`)
	require.NoError(t, err)
	ctx := context.WithValue(context.Background(), dbKey, db)

	ids := []int{10, 12, 99}
	for i := 0; i < imageVisualStacksBatch; i++ {
		ids = append(ids, 1000+i) // forces a second batch
	}
	ids = append(ids, 11)
	stacks, err := ImageVisualStacks(ctx, ids)
	require.NoError(t, err)
	require.Equal(t, map[int]ImageVisualStack{
		10: {ImageID: 10, StackID: 1, Title: "Pair", Version: 3, MemberCount: 2},
		11: {ImageID: 11, StackID: 1, Title: "Pair", Version: 3, MemberCount: 2},
		12: {ImageID: 12, StackID: 2, Title: "", Version: 1, MemberCount: 2},
	}, stacks)

	empty, err := ImageVisualStacks(ctx, nil)
	require.NoError(t, err)
	require.Empty(t, empty)
}
