package sqlite

import (
	"context"
	"fmt"
	"strings"

	"github.com/stashapp/stash/internal/manager/config"
)

// List pages show counts for every card. Counting one Tag or Character at a
// time compiles and runs a hierarchy query per card and field, so these
// methods count a whole page in one statement. Each returns counts in ids
// order and matches the single-id count for the same id.

type idCount struct {
	ID    int `db:"id"`
	Count int `db:"count"`
}

func selectIDCounts(ctx context.Context, ids []int, query string, args ...interface{}) ([]int, error) {
	ret := make([]int, len(ids))
	if len(ids) == 0 {
		return ret, nil
	}
	var rows []idCount
	if err := dbWrapper.Select(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	counts := make(map[int]int, len(rows))
	for _, row := range rows {
		counts[row.ID] = row.Count
	}
	for i, id := range ids {
		ret[i] = counts[id]
	}
	return ret, nil
}

// tagRootValues is the VALUES clause getHierarchicalValues builds for a Tag
// criterion without depth: each Tag is its own root.
func tagRootValues(ids []int) string {
	rows := make([]string, len(ids))
	for i, id := range ids {
		rows[i] = fmt.Sprintf("(%d,%d)", id, id)
	}
	return "VALUES" + strings.Join(rows, ",")
}

func performerRootValues(ids []int) string {
	rows := make([]string, len(ids))
	for i, id := range ids {
		rows[i] = fmt.Sprintf("(%d)", id)
	}
	return "VALUES" + strings.Join(rows, ",")
}

// countEffectiveTagMedia counts, per Tag, the media in base that carry the
// Tag directly or through inheritance, like a Tags INCLUDES filter.
func countEffectiveTagMedia(ctx context.Context, primaryTable string, base *queryBuilder, ids []int) ([]int, error) {
	if len(ids) == 0 {
		return []int{}, nil
	}
	settings := config.GetInstance().GetAssociationInheritanceSettings()
	matches := effectiveMediaTagMatches(primaryTable, tagRootValues(ids), settings)
	query := "SELECT root_id AS id, COUNT(DISTINCT media_id) AS count FROM (" + matches + ") WHERE media_id IN (" +
		base.toSQL(false) + ") GROUP BY root_id"
	return selectIDCounts(ctx, ids, query, base.allArgs()...)
}

// countPerformerMedia counts, per Character, the media linked to it or to any
// of its nested variants. With a base query, only media in it are counted.
func countPerformerMedia(ctx context.Context, joinTable, mediaFK string, base *queryBuilder, ids []int) ([]int, error) {
	if len(ids) == 0 {
		return []int{}, nil
	}
	query := `WITH RECURSIVE performer_descendants(root_id, id) AS (
SELECT column1, column1 FROM (` + performerRootValues(ids) + `)
UNION
SELECT parent.root_id, child.id FROM performer_descendants parent
INNER JOIN performers child ON child.parent_performer_id = parent.id
)
SELECT d.root_id AS id, COUNT(DISTINCT j.` + mediaFK + `) AS count
FROM performer_descendants d INNER JOIN ` + joinTable + ` j ON j.performer_id = d.id`
	var args []interface{}
	if base != nil {
		query += " WHERE j." + mediaFK + " IN (" + base.toSQL(false) + ")"
		args = base.allArgs()
	}
	query += " GROUP BY d.root_id"
	return selectIDCounts(ctx, ids, query, args...)
}

// CountByTagIDs is CountByTagID without depth for many Tags.
func (qb *ImageStore) CountByTagIDs(ctx context.Context, ids []int) ([]int, error) {
	base, err := qb.makeQuery(ctx, nil, nil)
	if err != nil {
		return nil, err
	}
	return countEffectiveTagMedia(ctx, imageTable, base, ids)
}

// CountByTagIDs is CountByTagID without depth for many Tags.
func (qb *SceneStore) CountByTagIDs(ctx context.Context, ids []int) ([]int, error) {
	base, err := qb.makeQuery(ctx, nil, nil)
	if err != nil {
		return nil, err
	}
	return countEffectiveTagMedia(ctx, sceneTable, base, ids)
}

// CountByPerformerIDs is CountByPerformerID for many Characters.
func (qb *SceneStore) CountByPerformerIDs(ctx context.Context, ids []int) ([]int, error) {
	return countPerformerMedia(ctx, performersScenesTable, sceneIDColumn, nil, ids)
}

// CountByPerformerIDs counts like image.CountByPerformerID for many Characters.
func (qb *ImageStore) CountByPerformerIDs(ctx context.Context, ids []int) ([]int, error) {
	base, err := qb.makeQuery(ctx, nil, nil)
	if err != nil {
		return nil, err
	}
	return countPerformerMedia(ctx, performersImagesTable, imageIDColumn, base, ids)
}

// CountByPerformerIDs counts like gallery.CountByPerformerID for many Characters.
func (qb *GalleryStore) CountByPerformerIDs(ctx context.Context, ids []int) ([]int, error) {
	base, err := qb.makeQuery(ctx, nil, nil)
	if err != nil {
		return nil, err
	}
	return countPerformerMedia(ctx, performersGalleriesTable, galleryIDColumn, base, ids)
}
