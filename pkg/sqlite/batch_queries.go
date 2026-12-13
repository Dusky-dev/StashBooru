package sqlite

import (
	"context"
	"fmt"
	"strings"

	"github.com/stashapp/stash/internal/manager/config"
)

// List pages show counts and related records for every card. Counting one Tag or Character at a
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

// restricting returns base, or nil when it selects every record. Link rows
// always point at existing media, so an unrestricted base adds nothing, and
// "IN (all ids)" makes SQLite probe each id instead of using the link index.
func restricting(base *queryBuilder) *queryBuilder {
	if base == nil || (len(base.joins) == 0 && len(base.whereClauses) == 0 &&
		len(base.havingClauses) == 0 && len(base.withClauses) == 0) {
		return nil
	}
	return base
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
	links, err := loadProfileTagLinks(ctx)
	if err != nil {
		return nil, err
	}
	matches := effectiveMediaTagMatches(primaryTable, tagRootValues(ids), settings, links)
	query := "SELECT root_id AS id, COUNT(DISTINCT media_id) AS count FROM (" + matches + ")"
	var args []interface{}
	if base = restricting(base); base != nil {
		query += " WHERE media_id IN (" + base.toSQL(false) + ")"
		args = base.allArgs()
	}
	query += " GROUP BY root_id"
	return selectIDCounts(ctx, ids, query, args...)
}

// countPerformerMedia counts, per Character, the media linked to it or to any
// of its nested variants. With a base query, only media in it are counted.
func countPerformerMedia(ctx context.Context, joinTable, mediaFK string, base *queryBuilder, ids []int) ([]int, error) {
	if len(ids) == 0 {
		return []int{}, nil
	}
	query := performerRootsCTE(ids) + `SELECT d.root_id AS id, COUNT(DISTINCT j.` + mediaFK + `) AS count
FROM performer_descendants d INNER JOIN ` + joinTable + ` j ON j.performer_id = d.id`
	var args []interface{}
	if base = restricting(base); base != nil {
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

// relatedIDs runs query, which selects (media_id, id) pairs in the wanted
// order, for many media and groups the ids per media, in mediaIDs order.
func relatedIDs(ctx context.Context, mediaIDs []int, query string) ([][]int, error) {
	ret := make([][]int, len(mediaIDs))
	if len(mediaIDs) == 0 {
		return ret, nil
	}
	// A query may list the media ids more than once, as %[1]s.
	lists := max(strings.Count(query, "%[1]s"), 1)
	args := make([]interface{}, 0, len(mediaIDs)*lists)
	for range lists {
		for _, id := range mediaIDs {
			args = append(args, id)
		}
	}
	var rows []struct {
		MediaID int `db:"media_id"`
		ID      int `db:"id"`
	}
	if err := dbWrapper.Select(ctx, &rows, fmt.Sprintf(query, getInBinding(len(mediaIDs))), args...); err != nil {
		return nil, err
	}
	byMedia := make(map[int][]int, len(rows))
	for _, row := range rows {
		byMedia[row.MediaID] = append(byMedia[row.MediaID], row.ID)
	}
	for i, id := range mediaIDs {
		ret[i] = byMedia[id]
	}
	return ret, nil
}

// StackIDsByImageIDs returns each Image's stack id, if it is in one.
func (s *VisualStackStore) StackIDsByImageIDs(ctx context.Context, imageIDs []int) ([][]int, error) {
	return relatedIDs(ctx, imageIDs, "SELECT image_id AS media_id, stack_id AS id FROM visual_stack_members WHERE image_id IN %s")
}

// ArtistIDsByImageIDs returns each Image's Artist ids in FindByImageID order:
// linked Artists by position, then the native Studio, without repeats.
func (s *ImageArtistStore) ArtistIDsByImageIDs(ctx context.Context, imageIDs []int) ([][]int, error) {
	ret, err := relatedIDs(ctx, imageIDs, `SELECT media_id, id FROM (
  SELECT image_id AS media_id, studio_id AS id, 0 AS source, position, studio_id AS tie FROM images_artists WHERE image_id IN %[1]s
  UNION ALL
  SELECT id, studio_id, 1, 0, 0 FROM images WHERE studio_id IS NOT NULL AND id IN %[1]s
) ORDER BY media_id, source, position, tie`)
	if err != nil {
		return nil, err
	}
	for i, ids := range ret {
		ret[i] = uniqueArtistIDs(ids)
	}
	return ret, nil
}

// CopyrightIDsByImageIDs returns each Image's Copyright ids in FindByImageID
// order.
func (s *CopyrightStore) CopyrightIDsByImageIDs(ctx context.Context, imageIDs []int) ([][]int, error) {
	return relatedIDs(ctx, imageIDs, `SELECT j.image_id AS media_id, c.id FROM copyrights c
INNER JOIN images_copyrights j ON j.copyright_id = c.id WHERE j.image_id IN %s
ORDER BY j.image_id, COALESCE(NULLIF(c.sort_name, ''), c.name) COLLATE NOCASE, c.id ASC`)
}

// PrimaryCopyrightIDsByImageIDs returns each Image's primary Copyright id, if
// it has one.
func (s *CopyrightStore) PrimaryCopyrightIDsByImageIDs(ctx context.Context, imageIDs []int) ([][]int, error) {
	return relatedIDs(ctx, imageIDs, "SELECT image_id AS media_id, copyright_id AS id FROM image_primary_copyrights WHERE image_id IN %s")
}

// performerRootsCTE maps each requested Character to itself and every nested
// variant, like performerDescendantsCTE does for one.
func performerRootsCTE(ids []int) string {
	return `WITH RECURSIVE performer_descendants(root_id, id) AS (
SELECT column1, column1 FROM (` + performerRootValues(ids) + `)
UNION
SELECT parent.root_id, child.id FROM performer_descendants parent
INNER JOIN performers child ON child.parent_performer_id = parent.id
)
`
}

// OCountByPerformerIDs is OCountByPerformerID for many Characters.
func (qb *SceneStore) OCountByPerformerIDs(ctx context.Context, ids []int) ([]int, error) {
	if len(ids) == 0 {
		return []int{}, nil
	}
	return selectIDCounts(ctx, ids, performerRootsCTE(ids)+`SELECT m.root_id AS id, COUNT(*) AS count
FROM (SELECT DISTINCT d.root_id, j.scene_id FROM performer_descendants d
  INNER JOIN performers_scenes j ON j.performer_id = d.id) m
INNER JOIN scenes_o_dates o ON o.scene_id = m.scene_id GROUP BY m.root_id`)
}

// OCountByPerformerIDs is OCountByPerformerID for many Characters.
func (qb *ImageStore) OCountByPerformerIDs(ctx context.Context, ids []int) ([]int, error) {
	if len(ids) == 0 {
		return []int{}, nil
	}
	return selectIDCounts(ctx, ids, performerRootsCTE(ids)+`SELECT m.root_id AS id, COALESCE(SUM(i.o_counter), 0) AS count
FROM (SELECT DISTINCT d.root_id, j.image_id FROM performer_descendants d
  INNER JOIN performers_images j ON j.performer_id = d.id) m
INNER JOIN images i ON i.id = m.image_id GROUP BY m.root_id`)
}

// studioRootsCTE maps each requested Artist to itself and, when nested, to
// every descendant, like getHierarchicalValues does for one with depth -1.
func studioRootsCTE(ids []int, nested bool) string {
	query := `WITH RECURSIVE studio_descendants(root_id, id) AS (
SELECT column1, column1 FROM (` + performerRootValues(ids) + `)`
	if nested {
		query += `
UNION
SELECT parent.root_id, child.id FROM studio_descendants parent
INNER JOIN studios child ON child.parent_id = parent.id`
	}
	return query + "\n)\n"
}

// countStudioMedia counts, per Artist, the rows of table whose studio_id is
// the Artist or, when nested, any descendant, like a Studios INCLUDES
// filter. With a base query, only rows in it are counted.
func countStudioMedia(ctx context.Context, table string, base *queryBuilder, ids []int, nested bool) ([]int, error) {
	if len(ids) == 0 {
		return []int{}, nil
	}
	query := studioRootsCTE(ids, nested) + `SELECT d.root_id AS id, COUNT(DISTINCT m.id) AS count
FROM studio_descendants d INNER JOIN ` + table + ` m ON m.studio_id = d.id`
	var args []interface{}
	if base = restricting(base); base != nil {
		query += " WHERE m.id IN (" + base.toSQL(false) + ")"
		args = base.allArgs()
	}
	query += " GROUP BY d.root_id"
	return selectIDCounts(ctx, ids, query, args...)
}

// CountByStudioIDs is scene.CountByStudioID for many Artists, with depth 0
// or, when nested, -1.
func (qb *SceneStore) CountByStudioIDs(ctx context.Context, ids []int, nested bool) ([]int, error) {
	base, err := qb.makeQuery(ctx, nil, nil)
	if err != nil {
		return nil, err
	}
	return countStudioMedia(ctx, sceneTable, base, ids, nested)
}

// CountByStudioIDs is image.CountByStudioID for many Artists, with depth 0
// or, when nested, -1.
func (qb *ImageStore) CountByStudioIDs(ctx context.Context, ids []int, nested bool) ([]int, error) {
	base, err := qb.makeQuery(ctx, nil, nil)
	if err != nil {
		return nil, err
	}
	return countStudioMedia(ctx, imageTable, base, ids, nested)
}

// CountByStudioIDs is gallery.CountByStudioID for many Artists, with depth 0
// or, when nested, -1.
func (qb *GalleryStore) CountByStudioIDs(ctx context.Context, ids []int, nested bool) ([]int, error) {
	base, err := qb.makeQuery(ctx, nil, nil)
	if err != nil {
		return nil, err
	}
	return countStudioMedia(ctx, galleryTable, base, ids, nested)
}

// CountByStudioIDs is group.CountByStudioID for many Artists, with depth 0
// or, when nested, -1.
func (qb *GroupStore) CountByStudioIDs(ctx context.Context, ids []int, nested bool) ([]int, error) {
	base, err := qb.makeQuery(ctx, nil, nil)
	if err != nil {
		return nil, err
	}
	return countStudioMedia(ctx, groupTable, base, ids, nested)
}

// CountByStudioIDs is performer.CountByStudioID for many Artists, with depth
// 0 or, when nested, -1: Characters linked to a Video, Image or Gallery of
// the Artist.
func (qb *PerformerStore) CountByStudioIDs(ctx context.Context, ids []int, nested bool) ([]int, error) {
	if len(ids) == 0 {
		return []int{}, nil
	}
	base, err := qb.makeQuery(ctx, nil, nil)
	if err != nil {
		return nil, err
	}
	query := studioRootsCTE(ids, nested) + `SELECT root_id AS id, COUNT(DISTINCT performer_id) AS count FROM (
  SELECT d.root_id, j.performer_id FROM studio_descendants d
    INNER JOIN scenes m ON m.studio_id = d.id INNER JOIN performers_scenes j ON j.scene_id = m.id
  UNION ALL
  SELECT d.root_id, j.performer_id FROM studio_descendants d
    INNER JOIN images m ON m.studio_id = d.id INNER JOIN performers_images j ON j.image_id = m.id
  UNION ALL
  SELECT d.root_id, j.performer_id FROM studio_descendants d
    INNER JOIN galleries m ON m.studio_id = d.id INNER JOIN performers_galleries j ON j.gallery_id = m.id
)`
	var args []interface{}
	if base = restricting(base); base != nil {
		query += " WHERE performer_id IN (" + base.toSQL(false) + ")"
		args = base.allArgs()
	}
	query += " GROUP BY root_id"
	return selectIDCounts(ctx, ids, query, args...)
}

// CountByStudioIDs is scene.MarkerCountByStudioID for many Artists, with
// depth 0 or, when nested, -1: markers of the Artist's Videos.
func (qb *SceneMarkerStore) CountByStudioIDs(ctx context.Context, ids []int, nested bool) ([]int, error) {
	if len(ids) == 0 {
		return []int{}, nil
	}
	base, err := qb.makeQuery(ctx, nil, nil)
	if err != nil {
		return nil, err
	}
	query := studioRootsCTE(ids, nested) + `SELECT d.root_id AS id, COUNT(DISTINCT sm.id) AS count
FROM studio_descendants d INNER JOIN scenes m ON m.studio_id = d.id
INNER JOIN scene_markers sm ON sm.scene_id = m.id`
	var args []interface{}
	if base = restricting(base); base != nil {
		query += " WHERE sm.id IN (" + base.toSQL(false) + ")"
		args = base.allArgs()
	}
	query += " GROUP BY d.root_id"
	return selectIDCounts(ctx, ids, query, args...)
}

// OCountByStudioIDs is OCountByStudioID for many Artists, with depth 0 or,
// when nested, -1.
func (qb *SceneStore) OCountByStudioIDs(ctx context.Context, ids []int, nested bool) ([]int, error) {
	if len(ids) == 0 {
		return []int{}, nil
	}
	return selectIDCounts(ctx, ids, studioRootsCTE(ids, nested)+`SELECT d.root_id AS id, COUNT(*) AS count
FROM studio_descendants d INNER JOIN scenes m ON m.studio_id = d.id
INNER JOIN scenes_o_dates o ON o.scene_id = m.id GROUP BY d.root_id`)
}

// OCountByStudioIDs is OCountByStudioID for many Artists, with depth 0 or,
// when nested, -1.
func (qb *ImageStore) OCountByStudioIDs(ctx context.Context, ids []int, nested bool) ([]int, error) {
	if len(ids) == 0 {
		return []int{}, nil
	}
	return selectIDCounts(ctx, ids, studioRootsCTE(ids, nested)+`SELECT d.root_id AS id, COALESCE(SUM(m.o_counter), 0) AS count
FROM studio_descendants d INNER JOIN images m ON m.studio_id = d.id GROUP BY d.root_id`)
}

// hasImageByIDs reports, as 1 or 0, whether each record has an image in
// blobCol, like HasImage.
func (qb *blobJoinQueryBuilder) hasImageByIDs(ctx context.Context, ids []int, blobCol string) ([]int, error) {
	if len(ids) == 0 {
		return []int{}, nil
	}
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return selectIDCounts(ctx, ids, "SELECT id, 1 AS count FROM "+qb.joinTable+" WHERE "+blobCol+
		" IS NOT NULL AND id IN "+getInBinding(len(ids)), args...)
}

// HasImageByIDs is HasImage for many Artists, as 1 or 0.
func (qb *StudioStore) HasImageByIDs(ctx context.Context, ids []int) ([]int, error) {
	return qb.blobJoinQueryBuilder.hasImageByIDs(ctx, ids, studioImageBlobColumn)
}
