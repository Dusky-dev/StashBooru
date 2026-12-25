package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// TrashValue is one column value of a snapshot row, kept in its SQLite
// storage class so it is written back byte for byte (dates stay text, IDs stay
// integers after a JSON round trip).
type TrashValue struct {
	Int    *int64   `json:"i,omitempty"`
	Float  *float64 `json:"f,omitempty"`
	Text   *string  `json:"s,omitempty"`
	Blob   []byte   `json:"b,omitempty"`
	IsNull bool     `json:"null,omitempty"`
}

// TrashRow is one database row without its Image ID column.
type TrashRow map[string]TrashValue

// TrashSnapshot holds everything a media row and its link tables said about
// one Image or Video, so a restored file can get it back. Image is the media
// row (the JSON key predates Videos).
type TrashSnapshot struct {
	Image TrashRow              `json:"image"`
	Links map[string][]TrashRow `json:"links"`
	// Markers are a Video's markers, each with its Tags.
	Markers []TrashMarker `json:"markers,omitempty"`
}

// ImageTrashSnapshot is the snapshot of an Image.
type ImageTrashSnapshot = TrashSnapshot

// TrashMarker is one Video marker without its IDs, and its Tag links.
type TrashMarker struct {
	Marker TrashRow   `json:"marker"`
	Tags   []TrashRow `json:"tags,omitempty"`
}

// trashKind describes how one media type is snapshotted and restored.
type trashKind struct {
	table    string
	idColumn string
	// links are restored in this order; visual stack membership is
	// handled apart.
	links []string
	// recomputed tables are rebuilt by scanning the restored file.
	recomputed []string
	// restored are the media row columns written back; the ID, hashes and
	// file links come from the restored file's scan.
	restored []string
}

// imageTrashLinkTables are restored in this order (primary Copyrights need
// their Copyright link first). Visual stack membership is handled apart.
var imageTrashLinkTables = []string{
	"image_urls",
	"images_tags",
	"performers_images",
	"images_artists",
	"images_copyrights",
	"image_primary_copyrights",
	"galleries_images",
	"image_custom_fields",
	"visual_stack_members",
}

// imageTrashRecomputed tables are rebuilt by scanning the restored file.
var imageTrashRecomputed = []string{"images_files"}

var imageTrashKind = trashKind{
	table: "images", idColumn: "image_id", links: imageTrashLinkTables,
	recomputed: imageTrashRecomputed, restored: imageTrashRestoredColumns,
}

// sceneTrashKind: markers (scene_markers, scene_markers_tags) are handled
// apart; the cover is saved as a file in the entry, since its blob is
// removed with the Video.
var sceneTrashKind = trashKind{
	table: "scenes", idColumn: "scene_id",
	links: []string{
		"scene_urls",
		"scenes_tags",
		"performers_scenes",
		"scenes_artists",
		"scenes_copyrights",
		"scene_primary_copyrights",
		"scenes_galleries",
		"groups_scenes",
		"scene_stash_ids",
		"scenes_o_dates",
		"scenes_view_dates",
		"scene_custom_fields",
		"scene_locked_fields",
		"visual_stack_members",
	},
	recomputed: []string{"scenes_files", "scene_embedding_vectors", "scene_markers"},
	restored: []string{
		"title", "details", "date", "rating", "studio_id", "organized",
		"created_at", "updated_at", "code", "director", "resume_time",
		"play_duration", "date_precision", "production_date",
		"production_date_precision",
	},
}

// imageTrashReferences says which table a column must still exist in for a
// snapshot row to be restored.
var imageTrashReferences = map[string]string{
	"tag_id":         "tags",
	"performer_id":   "performers",
	"studio_id":      "studios",
	"copyright_id":   "copyrights",
	"gallery_id":     "galleries",
	"stack_id":       "visual_stacks",
	"group_id":       "groups",
	"primary_tag_id": "tags",
	"image_id":       "images",
	"scene_id":       "scenes",
}

// imageTrashRestoredColumns are the Image row columns written back; the ID,
// checksum and file links come from the restored file's scan.
var imageTrashRestoredColumns = []string{
	"title", "rating", "studio_id", "o_counter", "organized", "created_at",
	"updated_at", "date", "code", "photographer", "details", "date_precision",
}

// readTrashRows reads every row of table matching where. Each column is read
// as "+column" so the driver sees no declared type and returns the stored
// value unconverted (no time.Time parsing).
func readTrashRows(ctx context.Context, table string, where string, args ...any) ([]TrashRow, error) {
	var columns []string
	if err := dbWrapper.Select(ctx, &columns, "SELECT name FROM pragma_table_info(?) ORDER BY cid", table); err != nil {
		return nil, err
	}
	if len(columns) == 0 {
		return nil, fmt.Errorf("table %s not found", table)
	}
	selects := make([]string, len(columns))
	for i, column := range columns {
		selects[i] = fmt.Sprintf("+%q AS %q", column, column)
	}
	query := "SELECT " + strings.Join(selects, ", ") + " FROM " + table + " WHERE " + where
	rows, err := dbWrapper.Queryx(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ret []TrashRow
	for rows.Next() {
		values := map[string]any{}
		if err := rows.MapScan(values); err != nil {
			return nil, err
		}
		row := TrashRow{}
		for column, value := range values {
			switch v := value.(type) {
			case nil:
				row[column] = TrashValue{IsNull: true}
			case int64:
				row[column] = TrashValue{Int: &v}
			case float64:
				row[column] = TrashValue{Float: &v}
			case string:
				row[column] = TrashValue{Text: &v}
			case []byte:
				row[column] = TrashValue{Blob: append([]byte{}, v...)}
			case bool:
				i := int64(0)
				if v {
					i = 1
				}
				row[column] = TrashValue{Int: &i}
			default:
				return nil, fmt.Errorf("column %s: unsupported value %T", column, value)
			}
		}
		ret = append(ret, row)
	}
	return ret, rows.Err()
}

func (v TrashValue) arg() any {
	switch {
	case v.Int != nil:
		return *v.Int
	case v.Float != nil:
		return *v.Float
	case v.Text != nil:
		return *v.Text
	case v.Blob != nil:
		return v.Blob
	default:
		return nil
	}
}

// SnapshotImageForTrash reads the Image row and every classified link table
// for one Image. Call it inside the delete transaction, before the Image is
// destroyed.
func SnapshotImageForTrash(ctx context.Context, imageID int) (*ImageTrashSnapshot, error) {
	return snapshotForTrash(ctx, imageTrashKind, imageID)
}

// SnapshotSceneForTrash reads a Video's row, link tables and markers. Call it
// inside the delete transaction, before the Video or its markers are
// destroyed.
func SnapshotSceneForTrash(ctx context.Context, sceneID int) (*TrashSnapshot, error) {
	snapshot, err := snapshotForTrash(ctx, sceneTrashKind, sceneID)
	if err != nil {
		return nil, err
	}
	markers, err := readTrashRows(ctx, "scene_markers", "scene_id = ? ORDER BY seconds, id", sceneID)
	if err != nil {
		return nil, fmt.Errorf("reading markers: %w", err)
	}
	for _, row := range markers {
		id := row["id"].arg()
		tags, err := readTrashRows(ctx, "scene_markers_tags", "scene_marker_id = ?", id)
		if err != nil {
			return nil, fmt.Errorf("reading marker tags: %w", err)
		}
		for _, tag := range tags {
			delete(tag, "scene_marker_id")
		}
		delete(row, "id")
		delete(row, "scene_id")
		snapshot.Markers = append(snapshot.Markers, TrashMarker{Marker: row, Tags: tags})
	}
	return snapshot, nil
}

func snapshotForTrash(ctx context.Context, k trashKind, id int) (*TrashSnapshot, error) {
	rows, err := readTrashRows(ctx, k.table, "id = ?", id)
	if err != nil {
		return nil, fmt.Errorf("reading %s %d: %w", k.table, id, err)
	}
	if len(rows) != 1 {
		return nil, fmt.Errorf("%s %d not found", k.table, id)
	}
	snapshot := &TrashSnapshot{Image: rows[0], Links: map[string][]TrashRow{}}
	delete(snapshot.Image, "id")
	for _, table := range k.links {
		rows, err := readTrashRows(ctx, table, k.idColumn+" = ?", id)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", table, err)
		}
		for _, row := range rows {
			delete(row, k.idColumn)
			if table == "visual_stack_members" {
				delete(row, "image_id")
				delete(row, "scene_id")
				var created string
				if err := dbWrapper.Get(ctx, &created, "SELECT CAST(created_at AS TEXT) FROM visual_stacks WHERE id = ?", row["stack_id"].arg()); err == nil {
					row[trashStackCreatedKey] = TrashValue{Text: &created}
				}
			}
		}
		if len(rows) > 0 {
			snapshot.Links[table] = rows
		}
	}
	return snapshot, nil
}

func trashReferenceExists(ctx context.Context, column string, value TrashValue) (bool, error) {
	table, ok := imageTrashReferences[column]
	if !ok || value.IsNull {
		return true, nil
	}
	var count int
	if err := dbWrapper.Get(ctx, &count, "SELECT COUNT(*) FROM "+table+" WHERE id = ?", value.arg()); err != nil {
		return false, err
	}
	return count > 0, nil
}

// RestoreImageFromTrash replaces a freshly scanned Image's fields and links
// with a snapshot. Links to Tags, Characters, Artists, Copyrights, Galleries
// or stacks that no longer exist are skipped and named in the result.
func RestoreImageFromTrash(ctx context.Context, imageID int, snapshot *ImageTrashSnapshot) ([]string, error) {
	return restoreFromTrash(ctx, imageTrashKind, imageID, snapshot)
}

// RestoreSceneFromTrash replaces a freshly scanned Video's fields, links and
// markers with a snapshot, skipping links to things that no longer exist.
func RestoreSceneFromTrash(ctx context.Context, sceneID int, snapshot *TrashSnapshot) ([]string, error) {
	skipped, err := restoreFromTrash(ctx, sceneTrashKind, sceneID, snapshot)
	if err != nil {
		return nil, err
	}
	if _, err := dbWrapper.Exec(ctx, "DELETE FROM scene_markers WHERE scene_id = ?", sceneID); err != nil {
		return nil, fmt.Errorf("clearing markers: %w", err)
	}
	more, err := insertTrashMarkers(ctx, sceneID, snapshot.Markers)
	return append(skipped, more...), err
}

// insertTrashMarkers adds markers to a Video, skipping those whose Tag is gone.
func insertTrashMarkers(ctx context.Context, sceneID int, markers []TrashMarker) ([]string, error) {
	var skipped []string
	for _, m := range markers {
		if ok, err := trashReferenceExists(ctx, "primary_tag_id", m.Marker["primary_tag_id"]); err != nil {
			return nil, err
		} else if !ok {
			skipped = append(skipped, fmt.Sprintf("marker %q (its Tag is gone)", m.Marker["title"].arg()))
			continue
		}
		res, err := insertTrashRow(ctx, "INSERT INTO", "scene_markers", "scene_id", sceneID, m.Marker)
		if err != nil {
			return nil, fmt.Errorf("restoring marker: %w", err)
		}
		markerID, err := res.LastInsertId()
		if err != nil {
			return nil, err
		}
		for _, tag := range m.Tags {
			if ok, err := trashReferenceExists(ctx, "tag_id", tag["tag_id"]); err != nil {
				return nil, err
			} else if !ok {
				skipped = append(skipped, fmt.Sprintf("tag %v", tag["tag_id"].arg()))
				continue
			}
			if _, err := insertTrashRow(ctx, "INSERT OR IGNORE INTO", "scene_markers_tags", "scene_marker_id", markerID, tag); err != nil {
				return nil, fmt.Errorf("restoring marker tags: %w", err)
			}
		}
	}
	return skipped, nil
}

// insertTrashRow inserts row with its owner column set to ownerID.
func insertTrashRow(ctx context.Context, verb, table, ownerColumn string, ownerID any, row TrashRow) (sql.Result, error) {
	columns := []string{ownerColumn}
	values := []any{ownerID}
	keys := make([]string, 0, len(row))
	for column := range row {
		keys = append(keys, column)
	}
	sort.Strings(keys)
	for _, column := range keys {
		columns = append(columns, column)
		values = append(values, row[column].arg())
	}
	query := verb + " " + table + " (" + strings.Join(columns, ", ") + ") VALUES (" +
		strings.TrimSuffix(strings.Repeat("?, ", len(columns)), ", ") + ")"
	return dbWrapper.Exec(ctx, query, values...)
}

func restoreFromTrash(ctx context.Context, k trashKind, mediaID int, snapshot *TrashSnapshot) ([]string, error) {
	var skipped []string
	var sets []string
	var args []any
	for _, column := range k.restored {
		value, ok := snapshot.Image[column]
		if !ok {
			continue
		}
		exists, err := trashReferenceExists(ctx, column, value)
		if err != nil {
			return nil, err
		}
		if !exists {
			skipped = append(skipped, fmt.Sprintf("Artist %v", value.arg()))
			continue
		}
		sets = append(sets, column+" = ?")
		args = append(args, value.arg())
	}
	if len(sets) > 0 {
		args = append(args, mediaID)
		if _, err := dbWrapper.Exec(ctx, "UPDATE "+k.table+" SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
			return nil, fmt.Errorf("restoring %s fields: %w", k.table, err)
		}
	}

	// Replace, not merge: the scan may have added its own defaults.
	for i := len(k.links) - 1; i >= 0; i-- {
		table := k.links[i]
		if table == "visual_stack_members" {
			continue
		}
		if _, err := dbWrapper.Exec(ctx, "DELETE FROM "+table+" WHERE "+k.idColumn+" = ?", mediaID); err != nil {
			return nil, fmt.Errorf("clearing %s: %w", table, err)
		}
	}
	for _, table := range k.links {
		for _, row := range snapshot.Links[table] {
			missing := ""
			for column, value := range row {
				exists, err := trashReferenceExists(ctx, column, value)
				if err != nil {
					return nil, err
				}
				if !exists {
					missing = fmt.Sprintf("%s %v", strings.TrimSuffix(column, "_id"), value.arg())
					break
				}
			}
			if missing != "" {
				skipped = append(skipped, missing)
				continue
			}
			if table == "visual_stack_members" {
				if err := restoreTrashStackMember(ctx, k.idColumn, mediaID, row); errors.Is(err, errTrashStackReplaced) {
					skipped = append(skipped, fmt.Sprintf("stack %v", row["stack_id"].arg()))
				} else if err != nil {
					return nil, err
				}
				continue
			}
			res, err := insertTrashRow(ctx, "INSERT OR IGNORE INTO", table, k.idColumn, mediaID, row)
			if err != nil {
				return nil, fmt.Errorf("restoring %s: %w", table, err)
			}
			n, err := res.RowsAffected()
			if err != nil {
				return nil, err
			}
			if n == 0 && table == "galleries_images" && row["cover"].arg() != nil {
				// The Gallery has another cover now; keep that one.
				if _, err := dbWrapper.Exec(ctx, "INSERT OR IGNORE INTO galleries_images (image_id, gallery_id, cover) VALUES (?, ?, 0)",
					mediaID, row["gallery_id"].arg()); err != nil {
					return nil, fmt.Errorf("restoring galleries_images: %w", err)
				}
				skipped = append(skipped, fmt.Sprintf("cover of gallery %v", row["gallery_id"].arg()))
				continue
			}
			if n == 0 {
				skipped = append(skipped, fmt.Sprintf("%s (already present)", table))
			}
		}
	}
	return skipped, nil
}

// trashStackCreatedKey holds the stack's creation time in a snapshot row, so
// a deleted stack whose ID was reused is not mistaken for the original.
const trashStackCreatedKey = "_stack_created_at"

var errTrashStackReplaced = errors.New("stack replaced")

// restoreTrashStackMember appends the media to the end of its old stack, not
// as its cover, and bumps the stack's version so open editors reload.
func restoreTrashStackMember(ctx context.Context, idColumn string, mediaID int, row TrashRow) error {
	stackID := row["stack_id"].arg()
	if want, ok := row[trashStackCreatedKey]; ok {
		var created string
		if err := dbWrapper.Get(ctx, &created, "SELECT CAST(created_at AS TEXT) FROM visual_stacks WHERE id = ?", stackID); err != nil || created != want.arg() {
			return errTrashStackReplaced
		}
	}
	var already int
	if err := dbWrapper.Get(ctx, &already, "SELECT COUNT(*) FROM visual_stack_members WHERE "+idColumn+" = ?", mediaID); err != nil {
		return err
	}
	if already > 0 {
		return nil
	}
	var position int
	if err := dbWrapper.Get(ctx, &position, "SELECT COALESCE(MAX(position), 0) + 1 FROM visual_stack_members WHERE stack_id = ?", stackID); err != nil {
		return err
	}
	if _, err := dbWrapper.Exec(ctx, "INSERT INTO visual_stack_members (stack_id, "+idColumn+", position, label, representative) VALUES (?, ?, ?, ?, 0)",
		stackID, mediaID, position, row["label"].arg()); err != nil {
		return fmt.Errorf("restoring stack membership: %w", err)
	}
	if _, err := dbWrapper.Exec(ctx, "UPDATE visual_stacks SET version = version + 1, updated_at = ? WHERE id = ?", time.Now(), stackID); err != nil {
		return fmt.Errorf("updating stack version: %w", err)
	}
	return nil
}

// UnclassifiedImageTrashTables lists tables with an image_id column that the
// trash neither snapshots nor rebuilds. It must stay empty.
func UnclassifiedImageTrashTables(ctx context.Context) ([]string, error) {
	return unclassifiedTrashTables(ctx, imageTrashKind, nil)
}

// UnclassifiedSceneTrashTables is the same check for scene_id and marker
// links.
func UnclassifiedSceneTrashTables(ctx context.Context) ([]string, error) {
	return unclassifiedTrashTables(ctx, sceneTrashKind, map[string]string{"scene_marker_id": "scene_markers_tags"})
}

func unclassifiedTrashTables(ctx context.Context, k trashKind, extra map[string]string) ([]string, error) {
	known := map[string]bool{}
	for _, table := range append(append([]string{}, k.links...), k.recomputed...) {
		known[table] = true
	}
	columns := []string{k.idColumn}
	for column, table := range extra {
		columns = append(columns, column)
		known[table] = true
	}
	var ret []string
	for _, column := range columns {
		var tables []string
		if err := dbWrapper.Select(ctx, &tables, `SELECT m.name FROM sqlite_master m
WHERE m.type = 'table' AND EXISTS (SELECT 1 FROM pragma_table_info(m.name) c WHERE c.name = ?)
ORDER BY m.name`, column); err != nil {
			return nil, err
		}
		for _, table := range tables {
			if !known[table] {
				ret = append(ret, table)
			}
		}
	}
	return ret, nil
}
