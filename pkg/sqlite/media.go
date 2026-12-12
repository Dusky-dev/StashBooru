package sqlite

import (
	"context"
	"fmt"
	"math/rand"
	"strconv"
	"strings"

	"github.com/stashapp/stash/pkg/models"
)

type MediaStore struct{ stores *storeRepository }

// mediaSortOptions are the sorts that mean the same thing for Images and Videos.
var mediaSortOptions = map[string]bool{
	"created_at": true, "updated_at": true, "date": true, "title": true, "rating": true,
	"filesize": true, "path": true, "file_mod_time": true, "resolution": true, "file_count": true,
	"tag_count": true, "performer_count": true, "o_counter": true, "random": true,
}

func (s *MediaStore) Query(ctx context.Context, filter *models.MediaFilterType, find *models.FindFilterType) (*models.MediaQueryResult, error) {
	if filter == nil {
		filter = &models.MediaFilterType{}
	}
	if find == nil {
		find = &models.FindFilterType{}
	}
	if find.IsGetAll() || find.GetPageSize() < 1 || find.GetPageSize() > 500 {
		return nil, fmt.Errorf("media page size must be between 1 and 500")
	}
	page, size := find.GetPage(), find.GetPageSize()
	if page > int(^uint(0)>>1)/size {
		return nil, fmt.Errorf("media page is too large")
	}
	includeImage, includeVideo := len(filter.MediaTypes) == 0, len(filter.MediaTypes) == 0
	for _, k := range filter.MediaTypes {
		switch k {
		case models.MediaKindImage:
			includeImage = true
		case models.MediaKindVideo:
			includeVideo = true
		default:
			return nil, fmt.Errorf("invalid media kind: %s", k)
		}
	}
	if filter.Duration != nil {
		includeImage = false
	}

	imageFilter := &models.ImageFilterType{Title: filter.Title, Details: filter.Details, Path: filter.Path,
		Rating100: filter.Rating100, Date: filter.Date, CreatedAt: filter.CreatedAt, UpdatedAt: filter.UpdatedAt,
		Organized: filter.Organized, PerformerFavorite: filter.PerformerFavorite, Tags: filter.Tags,
		Performers: filter.Performers, Studios: filter.Studios, Copyrights: filter.Copyrights,
		Code: filter.Code, URL: filter.URL, Checksum: filter.Checksum, OCounter: filter.OCounter,
		Resolution: filter.Resolution, Orientation: filter.Orientation, FileCount: filter.FileCount,
		TagCount: filter.TagCount, PerformerCount: filter.PerformerCount, PerformerAge: filter.PerformerAge,
		PerformerTags: filter.PerformerTags, Galleries: filter.Galleries}
	sceneFilter := &models.SceneFilterType{Title: filter.Title, Details: filter.Details, Path: filter.Path,
		Rating100: filter.Rating100, Date: filter.Date, CreatedAt: filter.CreatedAt, UpdatedAt: filter.UpdatedAt,
		Organized: filter.Organized, PerformerFavorite: filter.PerformerFavorite, Tags: filter.Tags,
		Performers: filter.Performers, Studios: filter.Studios, Copyrights: filter.Copyrights, Duration: filter.Duration,
		Code: filter.Code, URL: filter.URL, Checksum: filter.Checksum, OCounter: filter.OCounter,
		Resolution: filter.Resolution, Orientation: filter.Orientation, FileCount: filter.FileCount,
		TagCount: filter.TagCount, PerformerCount: filter.PerformerCount, PerformerAge: filter.PerformerAge,
		PerformerTags: filter.PerformerTags, Galleries: filter.Galleries}
	// Native filters execute inside the same read transaction. They select IDs
	// without pagination; one UNION applies the global ordering and page boundary.
	search := &models.FindFilterType{Q: find.Q}
	iq, err := s.stores.Image.makeQuery(ctx, imageFilter, search)
	if err != nil {
		return nil, err
	}
	sq, err := s.stores.Scene.makeQuery(ctx, sceneFilter, search)
	if err != nil {
		return nil, err
	}
	if !includeImage {
		iq.addWhere("0")
	}
	if !includeVideo {
		sq.addWhere("0")
	}
	args := append(iq.allArgs(), sq.allArgs()...)
	sort := find.GetSort("created_at")
	var randomSeed uint64
	if sort == "random" || strings.HasPrefix(sort, randomSeedPrefix) {
		randomSeed = rand.Uint64()
		if strings.HasPrefix(sort, randomSeedPrefix) {
			if seed, err := strconv.ParseUint(sort[len(randomSeedPrefix):], 10, 64); err == nil {
				randomSeed = seed
			}
		}
		randomSeed %= 1e8
		sort = "random"
	}
	if !mediaSortOptions[sort] {
		return nil, fmt.Errorf("unsupported media sort: %s", sort)
	}
	if find.Direction != nil && !find.Direction.IsValid() {
		return nil, fmt.Errorf("invalid sort direction")
	}
	projection := func(table, kind, extra string) string {
		return fmt.Sprintf(`SELECT '%s' AS kind, m.id%s FROM %s m WHERE m.id IN (SELECT id FROM matched_%s)`, kind, extra, table, table)
	}
	type mediaSortSource struct {
		links, fk, fileDetails, tags, performers string
		oCount                                   string
		kindOffset                               int
	}
	imageSource := mediaSortSource{links: imagesFilesTable, fk: imageIDColumn, fileDetails: imageFileTable,
		tags: imagesTagsTable, performers: performersImagesTable, oCount: "m.o_counter", kindOffset: 0}
	sceneSource := mediaSortSource{links: scenesFilesTable, fk: sceneIDColumn, fileDetails: videoFileTable,
		tags: scenesTagsTable, performers: performersScenesTable,
		oCount: fmt.Sprintf("(SELECT COUNT(*) FROM %s o WHERE o.%s=m.id)", scenesODatesTable, sceneIDColumn), kindOffset: 1}
	sortExpression := func(src mediaSortSource) string {
		switch sort {
		case "filesize":
			return fmt.Sprintf(`(SELECT f.size FROM %s l JOIN files f ON f.id=l.file_id WHERE l.%s=m.id AND l."primary"=1)`, src.links, src.fk)
		case "path":
			return fmt.Sprintf(`(SELECT d.path || '/' || f.basename FROM %s l JOIN files f ON f.id=l.file_id
				LEFT JOIN folders d ON d.id=f.parent_folder_id WHERE l.%s=m.id AND l."primary"=1)`, src.links, src.fk)
		case "file_mod_time":
			return fmt.Sprintf(`(SELECT f.mod_time FROM %s l JOIN files f ON f.id=l.file_id WHERE l.%s=m.id AND l."primary"=1)`, src.links, src.fk)
		case "resolution":
			// The shorter side, so portrait and landscape files of the same class rank together.
			return fmt.Sprintf(`(SELECT MIN(x.width, x.height) FROM %s l JOIN %s x ON x.file_id=l.file_id WHERE l.%s=m.id AND l."primary"=1)`, src.links, src.fileDetails, src.fk)
		case "file_count":
			return fmt.Sprintf("(SELECT COUNT(*) FROM %s c WHERE c.%s=m.id)", src.links, src.fk)
		case "tag_count":
			return fmt.Sprintf("(SELECT COUNT(*) FROM %s c WHERE c.%s=m.id)", src.tags, src.fk)
		case "performer_count":
			return fmt.Sprintf("(SELECT COUNT(*) FROM %s c WHERE c.%s=m.id)", src.performers, src.fk)
		case "o_counter":
			return src.oCount
		case "random":
			// A seeded hash like getRandomSort's, over an id that keeps an Image and a
			// Video with equal ids apart. Reducing modulo p after each product keeps the
			// arithmetic inside 64-bit integers.
			n := fmt.Sprintf("((m.id*2+%d+%d)%%2147483647)", src.kindOffset, randomSeed)
			return fmt.Sprintf("((%[1]s*%[1]s%%2147483647*52959209%%2147483647+%[1]s*1047483763%%2147483647)%%2147483647)", n)
		case "title", "date":
			return fmt.Sprintf("NULLIF(m.%s, '')", sort)
		default:
			return "m." + sort
		}
	}
	matched := "WITH matched_images AS (" + iq.toSQL(false) + "), matched_scenes AS (" + sq.toSQL(false) + "), media AS ("
	// Count only identities. SQLite evaluates unused UNION projections too, so
	// file/path lookups must not run for every item just to count the library.
	countWith := matched + projection(imageTable, string(models.MediaKindImage), "") + " UNION ALL " +
		projection(sceneTable, string(models.MediaKindVideo), "") + ") "
	pageWith := matched + projection(imageTable, string(models.MediaKindImage), ", "+sortExpression(imageSource)+" AS sort_value") + " UNION ALL " +
		projection(sceneTable, string(models.MediaKindVideo), ", "+sortExpression(sceneSource)+" AS sort_value") + ") "
	collation := ""
	if sort == "title" || sort == "path" {
		collation = " COLLATE NATURAL_CI"
	}
	order := fmt.Sprintf(" ORDER BY sort_value IS NULL ASC, sort_value%s %s, kind ASC, id ASC", collation, find.GetDirection())
	result := &models.MediaQueryResult{Items: []models.MediaReference{}}
	countSQL := countWith + `SELECT COUNT(*) AS matched_count, COUNT(*) AS count,
  COALESCE(SUM(kind='IMAGE'),0) AS image_count, COALESCE(SUM(kind='VIDEO'),0) AS video_count FROM media`
	pageSQL := pageWith + "SELECT kind,id,1 AS stack_match_count FROM media" + order + " LIMIT ? OFFSET ?"
	collapse := filter.CollapseStacks != nil && *filter.CollapseStacks
	if collapse {
		// With no stack members the grouped query returns the same rows at
		// several times the cost, so use the plain one.
		if collapse, err = visualStackMembersExist(ctx, ""); err != nil {
			return nil, fmt.Errorf("checking for stacked media: %w", err)
		}
	}
	if collapse {
		grouped := func(with string) string {
			return strings.TrimSpace(with) + `, grouped AS (SELECT media.*,
    CASE WHEN sm.stack_id IS NULL THEN media.kind || ':' || media.id ELSE 'stack:' || sm.stack_id END AS group_key,
    CASE WHEN rep.scene_id IS NOT NULL THEN 'VIDEO' WHEN rep.image_id IS NOT NULL THEN 'IMAGE' ELSE media.kind END AS display_kind,
    COALESCE(rep.image_id,rep.scene_id,media.id) AS display_id
    FROM media LEFT JOIN visual_stack_members sm ON
      (media.kind='IMAGE' AND sm.image_id=media.id) OR (media.kind='VIDEO' AND sm.scene_id=media.id)
    LEFT JOIN visual_stack_members rep ON rep.stack_id=sm.stack_id AND rep.representative=1) `
		}
		countSQL = grouped(countWith) + `, cards AS (SELECT group_key,MAX(display_kind) AS kind FROM grouped GROUP BY group_key)
   SELECT (SELECT COUNT(*) FROM media) AS matched_count,COUNT(*) AS count,
   COALESCE(SUM(kind='IMAGE'),0) AS image_count,COALESCE(SUM(kind='VIDEO'),0) AS video_count FROM cards`
		rankOrder := fmt.Sprintf("sort_value IS NULL ASC,sort_value%s %s,kind ASC,id ASC", collation, find.GetDirection())
		// Items outside any stack are their own card, so only stack members go
		// through the grouping window; the rest skip the join and the ranking.
		member := func(t string) string {
			return fmt.Sprintf(`(CASE %[1]s.kind WHEN 'IMAGE' THEN EXISTS(SELECT 1 FROM visual_stack_members WHERE image_id=%[1]s.id)
      ELSE EXISTS(SELECT 1 FROM visual_stack_members WHERE scene_id=%[1]s.id) END)`, t)
		}
		pageSQL = strings.TrimSpace(pageWith) + `, loose AS (SELECT kind,id,sort_value,1 AS stack_match_count,kind AS member_kind,id AS member_id
    FROM media WHERE NOT ` + member("media") + `),
  stacked AS (SELECT * FROM media WHERE ` + member("media") + `),
  grouped AS (SELECT stacked.*, sm.stack_id AS group_key,
    CASE WHEN rep.scene_id IS NOT NULL THEN 'VIDEO' WHEN rep.image_id IS NOT NULL THEN 'IMAGE' ELSE stacked.kind END AS display_kind,
    COALESCE(rep.image_id,rep.scene_id,stacked.id) AS display_id
    FROM stacked JOIN visual_stack_members sm ON sm.rowid = CASE stacked.kind
      WHEN 'IMAGE' THEN (SELECT rowid FROM visual_stack_members WHERE image_id=stacked.id)
      ELSE (SELECT rowid FROM visual_stack_members WHERE scene_id=stacked.id) END
    LEFT JOIN visual_stack_members rep ON rep.stack_id=sm.stack_id AND rep.representative=1),
  ranked AS (SELECT display_kind,display_id,sort_value,kind,id,
   COUNT(*) OVER(PARTITION BY group_key) AS stack_match_count,
   ROW_NUMBER() OVER(PARTITION BY group_key ORDER BY ` + rankOrder + `) AS group_rank FROM grouped),
  cards AS (SELECT kind,id,sort_value,stack_match_count,member_kind,member_id FROM loose
   UNION ALL SELECT display_kind,display_id,sort_value,stack_match_count,kind,id FROM ranked WHERE group_rank=1)
   SELECT kind,id,stack_match_count FROM cards ORDER BY ` + strings.ReplaceAll(strings.ReplaceAll(rankOrder, "kind ASC", "member_kind ASC"), "id ASC", "member_id ASC") + " LIMIT ? OFFSET ?"
	}
	if err := dbWrapper.Get(ctx, result, countSQL, args...); err != nil {
		return nil, err
	}
	args = append(args, size, (page-1)*size)
	if err := dbWrapper.Select(ctx, &result.Items, pageSQL, args...); err != nil {
		return nil, err
	}
	return result, nil
}
