package sqlite

import (
	"context"
	"fmt"

	"github.com/doug-martin/goqu/v9"
	"github.com/doug-martin/goqu/v9/exp"
	"github.com/jmoiron/sqlx"

	"github.com/stashapp/stash/pkg/models"
)

// List cards also show each record's related ids, URLs and stash ids. These
// methods load them for a whole page in one statement. Each returns values
// in ids order, ordered within a record like the single-record getter.

// relatedValues runs q, whose rows scan to a record id and a value, and
// groups the values per record, in ids order.
func relatedValues[T any](ctx context.Context, ids []int, q *goqu.SelectDataset, scan func(rows *sqlx.Rows) (int, T, error)) ([][]T, error) {
	ret := make([][]T, len(ids))
	if len(ids) == 0 {
		return ret, nil
	}
	byID := make(map[int][]T, len(ids))
	const single = false
	if err := queryFunc(ctx, q, single, func(rows *sqlx.Rows) error {
		id, v, err := scan(rows)
		if err != nil {
			return err
		}
		byID[id] = append(byID[id], v)
		return nil
	}); err != nil {
		return nil, err
	}
	for i, id := range ids {
		ret[i] = byID[id]
	}
	return ret, nil
}

func scanIDValue[T any](rows *sqlx.Rows) (int, T, error) {
	var id int
	var v T
	err := rows.Scan(&id, &v)
	return id, v, err
}

// getManyIDs is getIDs for many records.
func (r *joinRepository) getManyIDs(ctx context.Context, ids []int) ([][]int, error) {
	var joinStr string
	if r.foreignTable != "" {
		joinStr = fmt.Sprintf(" INNER JOIN %s ON %[1]s.id = %s.%s", r.foreignTable, r.tableName, r.fkColumn)
	}
	query := fmt.Sprintf("SELECT %[2]s.%[3]s AS media_id, %[2]s.%[1]s AS id FROM %[2]s%[4]s WHERE %[2]s.%[3]s IN %%s",
		r.fkColumn, r.tableName, r.idColumn, joinStr)
	if r.orderBy != "" {
		query += " ORDER BY media_id, " + r.orderBy
	}
	return relatedIDs(ctx, ids, query)
}

// getMany is get for many records.
func (t *joinTable) getMany(ctx context.Context, ids []int) ([][]int, error) {
	q := dialect.Select(t.idColumn, t.fkColumn).From(t.table.table).Where(t.idColumn.In(ids))
	if t.orderBy != nil {
		if t.foreignTable != nil {
			q = q.InnerJoin(t.foreignTable.table, goqu.On(t.foreignTable.idColumn.Eq(t.fkColumn)))
		}
		q = q.Order(t.idColumn.Asc(), t.orderBy)
	}
	return relatedValues(ctx, ids, q, scanIDValue[int])
}

// getMany is get for many records.
func (t *orderedValueTable[T]) getMany(ctx context.Context, ids []int) ([][]T, error) {
	q := dialect.Select(t.idColumn, t.valueColumn).From(t.table.table).Where(t.idColumn.In(ids)).
		Order(t.idColumn.Asc(), t.positionColumn().Asc())
	return relatedValues(ctx, ids, q, scanIDValue[T])
}

// getMany is get for many records.
func (t *stringTable) getMany(ctx context.Context, ids []int) ([][]string, error) {
	q := dialect.Select(t.idColumn, t.stringColumn).From(t.table.table).Where(t.idColumn.In(ids))
	return relatedValues(ctx, ids, q, scanIDValue[string])
}

func stashIDsByIDs(ctx context.Context, table exp.IdentifierExpression, idColumn exp.IdentifierExpression, ids []int) ([][]models.StashID, error) {
	q := dialect.Select(idColumn.As("media_id"), goqu.C("stash_id"), goqu.C("endpoint"), goqu.C("updated_at")).
		From(table).Where(idColumn.In(ids))
	return relatedValues(ctx, ids, q, func(rows *sqlx.Rows) (int, models.StashID, error) {
		var v struct {
			MediaID int `db:"media_id"`
			stashIDRow
		}
		err := rows.StructScan(&v)
		return v.MediaID, v.resolve(), err
	})
}

// getMany is get for many records.
func (t *stashIDTable) getMany(ctx context.Context, ids []int) ([][]models.StashID, error) {
	return stashIDsByIDs(ctx, t.table.table, t.idColumn, ids)
}

// getMany is get for many records.
func (r *stashIDRepository) getMany(ctx context.Context, ids []int) ([][]models.StashID, error) {
	table := goqu.T(r.tableName)
	return stashIDsByIDs(ctx, table, table.Col(r.idColumn), ids)
}

// GetManyTagIDs is GetTagIDs for many Videos.
func (qb *SceneStore) GetManyTagIDs(ctx context.Context, ids []int) ([][]int, error) {
	return sceneRepository.tags.getManyIDs(ctx, ids)
}

// GetManyPerformerIDs is GetPerformerIDs for many Videos.
func (qb *SceneStore) GetManyPerformerIDs(ctx context.Context, ids []int) ([][]int, error) {
	return sceneRepository.performers.getManyIDs(ctx, ids)
}

// GetManyGalleryIDs is GetGalleryIDs for many Videos.
func (qb *SceneStore) GetManyGalleryIDs(ctx context.Context, ids []int) ([][]int, error) {
	return sceneRepository.galleries.getManyIDs(ctx, ids)
}

// GetManyURLs is GetURLs for many Videos.
func (qb *SceneStore) GetManyURLs(ctx context.Context, ids []int) ([][]string, error) {
	return scenesURLsTableMgr.getMany(ctx, ids)
}

// GetManyStashIDs is GetStashIDs for many Videos.
func (qb *SceneStore) GetManyStashIDs(ctx context.Context, ids []int) ([][]models.StashID, error) {
	return sceneRepository.stashIDs.getMany(ctx, ids)
}

// GetManyTagIDs is GetTagIDs for many Images.
func (qb *ImageStore) GetManyTagIDs(ctx context.Context, ids []int) ([][]int, error) {
	return imageRepository.tags.getManyIDs(ctx, ids)
}

// GetManyPerformerIDs is GetPerformerIDs for many Images.
func (qb *ImageStore) GetManyPerformerIDs(ctx context.Context, ids []int) ([][]int, error) {
	return imageRepository.performers.getManyIDs(ctx, ids)
}

// GetManyGalleryIDs is GetGalleryIDs for many Images.
func (qb *ImageStore) GetManyGalleryIDs(ctx context.Context, ids []int) ([][]int, error) {
	return imageRepository.galleries.getManyIDs(ctx, ids)
}

// GetManyURLs is GetURLs for many Images.
func (qb *ImageStore) GetManyURLs(ctx context.Context, ids []int) ([][]string, error) {
	return imagesURLsTableMgr.getMany(ctx, ids)
}

// CountByGalleryIDs is CountByGalleryID for many Galleries.
func (qb *ImageStore) CountByGalleryIDs(ctx context.Context, ids []int) ([]int, error) {
	if len(ids) == 0 {
		return []int{}, nil
	}
	return selectIDCounts(ctx, ids, "SELECT gallery_id AS id, COUNT(*) AS count FROM "+galleriesImagesTable+
		" WHERE gallery_id IN "+getInBinding(len(ids))+" GROUP BY gallery_id", intArgs(ids)...)
}

// GetManyTagIDs is GetTagIDs for many Galleries.
func (qb *GalleryStore) GetManyTagIDs(ctx context.Context, ids []int) ([][]int, error) {
	return galleryRepository.tags.getManyIDs(ctx, ids)
}

// GetManyPerformerIDs is GetPerformerIDs for many Galleries.
func (qb *GalleryStore) GetManyPerformerIDs(ctx context.Context, ids []int) ([][]int, error) {
	return galleryRepository.performers.getManyIDs(ctx, ids)
}

// GetManySceneIDs is GetSceneIDs for many Galleries.
func (qb *GalleryStore) GetManySceneIDs(ctx context.Context, ids []int) ([][]int, error) {
	return galleryRepository.scenes.getManyIDs(ctx, ids)
}

// GetManyURLs is GetURLs for many Galleries.
func (qb *GalleryStore) GetManyURLs(ctx context.Context, ids []int) ([][]string, error) {
	return galleriesURLsTableMgr.getMany(ctx, ids)
}

// GetManyTagIDs is GetTagIDs for many Artists.
func (qb *StudioStore) GetManyTagIDs(ctx context.Context, ids []int) ([][]int, error) {
	return studiosTagsTableMgr.getMany(ctx, ids)
}

// GetManyURLs is GetURLs for many Artists.
func (qb *StudioStore) GetManyURLs(ctx context.Context, ids []int) ([][]string, error) {
	return studiosURLsTableMgr.getMany(ctx, ids)
}

// GetManyAliases is GetAliases for many Artists.
func (qb *StudioStore) GetManyAliases(ctx context.Context, ids []int) ([][]string, error) {
	return studiosAliasesTableMgr.getMany(ctx, ids)
}

// GetManyStashIDs is GetStashIDs for many Artists.
func (qb *StudioStore) GetManyStashIDs(ctx context.Context, ids []int) ([][]models.StashID, error) {
	return studiosStashIDsTableMgr.getMany(ctx, ids)
}

// ChildIDsByIDs returns each Artist's child Artist ids in FindChildren
// order.
func (qb *StudioStore) ChildIDsByIDs(ctx context.Context, ids []int) ([][]int, error) {
	return relatedIDs(ctx, ids, "SELECT parent_id AS media_id, id FROM "+studioTable+" WHERE parent_id IN %s")
}

// HasImageByIDs is HasImage for many Characters, as 1 or 0.
func (qb *PerformerStore) HasImageByIDs(ctx context.Context, ids []int) ([]int, error) {
	return qb.blobJoinQueryBuilder.hasImageByIDs(ctx, ids, performerImageBlobColumn)
}

// StackIDsBySceneIDs returns each Video's stack id, if it is in one.
func (s *VisualStackStore) StackIDsBySceneIDs(ctx context.Context, sceneIDs []int) ([][]int, error) {
	return relatedIDs(ctx, sceneIDs, "SELECT scene_id AS media_id, stack_id AS id FROM visual_stack_members WHERE scene_id IN %s")
}

// CopyrightIDsBySceneIDs returns each Video's Copyright ids in FindBySceneID
// order.
func (s *CopyrightStore) CopyrightIDsBySceneIDs(ctx context.Context, sceneIDs []int) ([][]int, error) {
	return relatedIDs(ctx, sceneIDs, `SELECT j.scene_id AS media_id, c.id FROM copyrights c
INNER JOIN `+scenesCopyrightsTable+` j ON j.copyright_id = c.id WHERE j.scene_id IN %s
ORDER BY j.scene_id, COALESCE(NULLIF(c.sort_name, ''), c.name) COLLATE NOCASE, c.id ASC`)
}

func intArgs(ids []int) []interface{} {
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return args
}

// FindBySceneIDs is FindBySceneID for many Videos.
func (qb *SceneMarkerStore) FindBySceneIDs(ctx context.Context, sceneIDs []int) ([][]*models.SceneMarker, error) {
	ret := make([][]*models.SceneMarker, len(sceneIDs))
	if len(sceneIDs) == 0 {
		return ret, nil
	}
	markers, err := qb.querySceneMarkers(ctx, `SELECT scene_markers.* FROM scene_markers
WHERE scene_markers.scene_id IN `+getInBinding(len(sceneIDs))+`
GROUP BY scene_markers.id
ORDER BY scene_markers.scene_id, scene_markers.seconds ASC`, intArgs(sceneIDs))
	if err != nil {
		return nil, err
	}
	byScene := make(map[int][]*models.SceneMarker, len(sceneIDs))
	for _, m := range markers {
		byScene[m.SceneID] = append(byScene[m.SceneID], m)
	}
	for i, id := range sceneIDs {
		ret[i] = byScene[id]
	}
	return ret, nil
}

// FindByGalleryIDs is FindByGalleryID for many Galleries.
func (qb *GalleryChapterStore) FindByGalleryIDs(ctx context.Context, galleryIDs []int) ([][]*models.GalleryChapter, error) {
	ret := make([][]*models.GalleryChapter, len(galleryIDs))
	if len(galleryIDs) == 0 {
		return ret, nil
	}
	chapters, err := qb.queryGalleryChapters(ctx, `SELECT galleries_chapters.* FROM galleries_chapters
WHERE galleries_chapters.gallery_id IN `+getInBinding(len(galleryIDs))+`
GROUP BY galleries_chapters.id
ORDER BY galleries_chapters.gallery_id, galleries_chapters.image_index ASC`, intArgs(galleryIDs))
	if err != nil {
		return nil, err
	}
	byGallery := make(map[int][]*models.GalleryChapter, len(galleryIDs))
	for _, c := range chapters {
		byGallery[c.GalleryID] = append(byGallery[c.GalleryID], c)
	}
	for i, id := range galleryIDs {
		ret[i] = byGallery[id]
	}
	return ret, nil
}

// GetManyGroups is GetGroups for many Videos.
func (qb *SceneStore) GetManyGroups(ctx context.Context, ids []int) ([][]models.GroupsScenes, error) {
	table := goqu.T(groupsScenesTable)
	q := dialect.Select(table.All()).From(table).Where(table.Col(sceneIDColumn).In(ids))
	ret, err := relatedValues(ctx, ids, q, func(rows *sqlx.Rows) (int, models.GroupsScenes, error) {
		var row groupsScenesRow
		err := rows.StructScan(&row)
		return int(row.SceneID.Int64), row.resolve(int(row.SceneID.Int64)), err
	})
	if err != nil {
		return nil, err
	}
	for i := range ret {
		if ret[i] == nil {
			ret[i] = []models.GroupsScenes{}
		}
	}
	return ret, nil
}
