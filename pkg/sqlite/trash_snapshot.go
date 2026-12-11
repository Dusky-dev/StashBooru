package sqlite

import (
	"context"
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

// ImageTrashSnapshot holds everything an Image row and its link tables said
// about one Image, so a restored file can get it back.
type ImageTrashSnapshot struct {
	Image TrashRow              `json:"image"`
	Links map[string][]TrashRow `json:"links"`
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

// imageTrashReferences says which table a column must still exist in for a
// snapshot row to be restored.
var imageTrashReferences = map[string]string{
	"tag_id":       "tags",
	"performer_id": "performers",
	"studio_id":    "studios",
	"copyright_id": "copyrights",
	"gallery_id":   "galleries",
	"stack_id":     "visual_stacks",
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
	images, err := readTrashRows(ctx, "images", "id = ?", imageID)
	if err != nil {
		return nil, fmt.Errorf("reading Image %d: %w", imageID, err)
	}
	if len(images) != 1 {
		return nil, fmt.Errorf("image %d not found", imageID)
	}
	snapshot := &ImageTrashSnapshot{Image: images[0], Links: map[string][]TrashRow{}}
	delete(snapshot.Image, "id")
	for _, table := range imageTrashLinkTables {
		rows, err := readTrashRows(ctx, table, "image_id = ?", imageID)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", table, err)
		}
		for _, row := range rows {
			delete(row, "image_id")
			if table == "visual_stack_members" {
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
	var skipped []string
	var sets []string
	var args []any
	for _, column := range imageTrashRestoredColumns {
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
		args = append(args, imageID)
		if _, err := dbWrapper.Exec(ctx, "UPDATE images SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
			return nil, fmt.Errorf("restoring Image fields: %w", err)
		}
	}

	// Replace, not merge: the scan may have added its own defaults.
	for i := len(imageTrashLinkTables) - 1; i >= 0; i-- {
		table := imageTrashLinkTables[i]
		if table == "visual_stack_members" {
			continue
		}
		if _, err := dbWrapper.Exec(ctx, "DELETE FROM "+table+" WHERE image_id = ?", imageID); err != nil {
			return nil, fmt.Errorf("clearing %s: %w", table, err)
		}
	}
	for _, table := range imageTrashLinkTables {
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
				if err := restoreTrashStackMember(ctx, imageID, row); errors.Is(err, errTrashStackReplaced) {
					skipped = append(skipped, fmt.Sprintf("stack %v", row["stack_id"].arg()))
				} else if err != nil {
					return nil, err
				}
				continue
			}
			columns := []string{"image_id"}
			values := []any{imageID}
			keys := make([]string, 0, len(row))
			for column := range row {
				keys = append(keys, column)
			}
			sort.Strings(keys)
			for _, column := range keys {
				columns = append(columns, column)
				values = append(values, row[column].arg())
			}
			query := "INSERT OR IGNORE INTO " + table + " (" + strings.Join(columns, ", ") + ") VALUES (" +
				strings.TrimSuffix(strings.Repeat("?, ", len(columns)), ", ") + ")"
			res, err := dbWrapper.Exec(ctx, query, values...)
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
					imageID, row["gallery_id"].arg()); err != nil {
					return nil, fmt.Errorf("restoring galleries_images: %w", err)
				}
				skipped = append(skipped, fmt.Sprintf("cover of gallery %v", row["gallery_id"].arg()))
				continue
			}
			if n == 0 {
				skipped = append(skipped, fmt.Sprintf("%s %v (already present)", table, values[1:]))
			}
		}
	}
	return skipped, nil
}

// trashStackCreatedKey holds the stack's creation time in a snapshot row, so
// a deleted stack whose ID was reused is not mistaken for the original.
const trashStackCreatedKey = "_stack_created_at"

var errTrashStackReplaced = errors.New("stack replaced")

// restoreTrashStackMember appends the Image to the end of its old stack, not
// as its cover, and bumps the stack's version so open editors reload.
func restoreTrashStackMember(ctx context.Context, imageID int, row TrashRow) error {
	stackID := row["stack_id"].arg()
	if want, ok := row[trashStackCreatedKey]; ok {
		var created string
		if err := dbWrapper.Get(ctx, &created, "SELECT CAST(created_at AS TEXT) FROM visual_stacks WHERE id = ?", stackID); err != nil || created != want.arg() {
			return errTrashStackReplaced
		}
	}
	var already int
	if err := dbWrapper.Get(ctx, &already, "SELECT COUNT(*) FROM visual_stack_members WHERE image_id = ?", imageID); err != nil {
		return err
	}
	if already > 0 {
		return nil
	}
	var position int
	if err := dbWrapper.Get(ctx, &position, "SELECT COALESCE(MAX(position), 0) + 1 FROM visual_stack_members WHERE stack_id = ?", stackID); err != nil {
		return err
	}
	if _, err := dbWrapper.Exec(ctx, "INSERT INTO visual_stack_members (stack_id, image_id, position, label, representative) VALUES (?, ?, ?, ?, 0)",
		stackID, imageID, position, row["label"].arg()); err != nil {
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
	var tables []string
	if err := dbWrapper.Select(ctx, &tables, `SELECT m.name FROM sqlite_master m
WHERE m.type = 'table' AND EXISTS (SELECT 1 FROM pragma_table_info(m.name) c WHERE c.name = 'image_id')
ORDER BY m.name`); err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, table := range append(append([]string{}, imageTrashLinkTables...), imageTrashRecomputed...) {
		known[table] = true
	}
	var ret []string
	for _, table := range tables {
		if !known[table] {
			ret = append(ret, table)
		}
	}
	return ret, nil
}
