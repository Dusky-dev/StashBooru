package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

// RemovedRecord is everything one purge transaction removes: a file or folder,
// and the media that only existed through it. It is read just before the
// removal, so that the removal can be undone without a full database copy.
type RemovedRecord struct {
	// Folders are the folders around the removed file, outermost first. Each
	// folder is only recorded once per backup.
	Folders []TrashRow   `json:"folders,omitempty"`
	File    *RemovedFile `json:"file,omitempty"`

	Images    []RemovedMedia `json:"images,omitempty"`
	Scenes    []RemovedMedia `json:"scenes,omitempty"`
	Galleries []RemovedMedia `json:"galleries,omitempty"`

	// Links are media that did not go away with the file, because they have
	// other files. The same run may have removed those later.
	Links []RemovedLink `json:"links,omitempty"`

	// Refs identify the entries that the others refer to, by table and ID.
	// Each is only recorded once per backup.
	Refs map[string]map[int64]RemovedRef `json:"refs,omitempty"`
}

// RemovedRef identifies an entry that was not removed. Its ID is not enough,
// since a different entry can have it after an older full backup is restored.
type RemovedRef struct {
	CreatedAt string `json:"created_at"`
	Name      string `json:"name,omitempty"`

	current int64
	found   bool
}

// RemovedFile is a row of the files table with the rows that belong to it.
type RemovedFile struct {
	Row   TrashRow              `json:"row"`
	Extra map[string][]TrashRow `json:"extra,omitempty"`
}

// RemovedMedia is an Image, Video or Gallery that was removed.
type RemovedMedia struct {
	ID       int64             `json:"id"`
	Files    []RemovedFileLink `json:"files,omitempty"`
	Snapshot *TrashSnapshot    `json:"snapshot"`
	// Stack is the visual stack it was in, which goes away with its last member.
	Stack TrashRow `json:"stack,omitempty"`
	// Cover is a Video's cover image, which is stored outside of its row.
	Cover []byte `json:"cover,omitempty"`
}

// RemovedFileLink links a media entry to one of its files.
type RemovedFileLink struct {
	FileID  int64 `json:"file"`
	Primary bool  `json:"primary,omitempty"`
}

// RemovedLink is a link between a removed file and media that stays.
type RemovedLink struct {
	Kind      string `json:"kind"`
	ID        int64  `json:"id"`
	CreatedAt string `json:"created_at"`
}

// Empty returns true if nothing is recorded.
func (r *RemovedRecord) Empty() bool {
	return r.File == nil && len(r.Folders)+len(r.Images)+len(r.Scenes)+len(r.Galleries)+len(r.Links) == 0
}

// galleryTrashKind describes a Gallery. Galleries are not in the trash; this
// is only used for removed entries. Its files and folder are handled apart.
var galleryTrashKind = trashKind{
	table: "galleries", idColumn: "gallery_id",
	links: []string{
		"gallery_urls",
		"galleries_tags",
		"performers_galleries",
		"scenes_galleries",
		"gallery_custom_fields",
		"galleries_chapters",
		"galleries_images",
	},
	recomputed: []string{"galleries_files"},
	restored: []string{
		"title", "date", "details", "studio_id", "rating", "organized",
		"created_at", "updated_at", "code", "photographer", "date_precision",
	},
}

// removedKind is a media type that a purge can remove.
type removedKind struct {
	trashKind
	filesTable string
}

var (
	removedImage   = removedKind{imageTrashKind, "images_files"}
	removedScene   = removedKind{sceneTrashKind, "scenes_files"}
	removedGallery = removedKind{galleryTrashKind, "galleries_files"}

	removedKinds = map[string]removedKind{
		"images": removedImage, "scenes": removedScene, "galleries": removedGallery,
	}
)

// removedFileTables hold rows that belong to a file and go away with it.
var removedFileTables = []string{"image_files", "video_files", "video_captions", "files_fingerprints"}

// UnclassifiedRemovedTables lists tables that belong to a Gallery or a file but
// are not saved when one is removed. It must stay empty. Images and Videos are
// covered by the same check of the trash.
func UnclassifiedRemovedTables(ctx context.Context) ([]string, error) {
	ret, err := unclassifiedTrashTables(ctx, galleryTrashKind, nil)
	if err != nil {
		return nil, err
	}
	files := trashKind{idColumn: "file_id", links: removedFileTables,
		recomputed: []string{"images_files", "scenes_files", "galleries_files"}}
	more, err := unclassifiedTrashTables(ctx, files, nil)
	return append(ret, more...), err
}

// RemovedSnapshotter reads what a purge is about to remove. Call it inside the
// purge transaction, before anything is deleted.
type RemovedSnapshotter struct {
	// SceneCover returns the cover image of a Video, or nil.
	SceneCover func(ctx context.Context, sceneID int) ([]byte, error)

	folders map[int64]struct{}
	refs    map[string]map[int64]struct{}
}

// Forget must be called if what rec describes was not removed after all, and
// rec is not kept.
func (s *RemovedSnapshotter) Forget(rec *RemovedRecord) {
	for _, row := range rec.Folders {
		delete(s.folders, *row["id"].Int)
	}
	for table, refs := range rec.Refs {
		for id := range refs {
			delete(s.refs[table], id)
		}
	}
}

// namedRefs are tables whose entries can also be found by name.
var namedRefs = map[string]bool{"tags": true, "performers": true, "studios": true, "copyrights": true, "groups": true}

func (s *RemovedSnapshotter) addRef(ctx context.Context, ret *RemovedRecord, table string, id int64) error {
	if _, found := s.refs[table][id]; found {
		return nil
	}
	name := "''"
	if namedRefs[table] {
		name = "name"
	}
	var row struct {
		CreatedAt string `db:"created_at"`
		Name      string `db:"name"`
	}
	err := dbWrapper.Get(ctx, &row, "SELECT CAST(created_at AS TEXT) AS created_at, COALESCE("+name+", '') AS name FROM "+table+" WHERE id = ?", id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if s.refs == nil {
		s.refs = make(map[string]map[int64]struct{})
	}
	if s.refs[table] == nil {
		s.refs[table] = make(map[int64]struct{})
	}
	s.refs[table][id] = struct{}{}
	if ret.Refs == nil {
		ret.Refs = make(map[string]map[int64]RemovedRef)
	}
	if ret.Refs[table] == nil {
		ret.Refs[table] = make(map[int64]RemovedRef)
	}
	ret.Refs[table][id] = RemovedRef{CreatedAt: row.CreatedAt, Name: row.Name}
	return nil
}

func (s *RemovedSnapshotter) addRowRefs(ctx context.Context, ret *RemovedRecord, rows ...TrashRow) error {
	for _, row := range rows {
		for column, value := range row {
			table := imageTrashReferences[column]
			if column == "zip_file_id" {
				table = "files"
			}
			if table == "" || table == "visual_stacks" || value.Int == nil {
				continue
			}
			if err := s.addRef(ctx, ret, table, *value.Int); err != nil {
				return err
			}
		}
	}
	return nil
}

// File reads a file, and the media that have no other file.
func (s *RemovedSnapshotter) File(ctx context.Context, fileID int) (*RemovedRecord, error) {
	rows, err := readTrashRows(ctx, "files", "id = ?", fileID)
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		return nil, fmt.Errorf("file %d not found", fileID)
	}
	f := &RemovedFile{Row: rows[0], Extra: map[string][]TrashRow{}}
	for _, table := range removedFileTables {
		rows, err := readTrashRows(ctx, table, "file_id = ?", fileID)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			delete(row, "file_id")
		}
		if len(rows) > 0 {
			f.Extra[table] = rows
		}
	}

	ret := &RemovedRecord{File: f}
	if err := s.addRowRefs(ctx, ret, f.Row); err != nil {
		return nil, err
	}
	if err := s.addFolders(ctx, ret, f.Row["parent_folder_id"]); err != nil {
		return nil, err
	}

	for _, k := range []removedKind{removedGallery, removedImage, removedScene} {
		var owners []struct {
			ID        int64  `db:"id"`
			CreatedAt string `db:"created_at"`
			Files     int    `db:"files"`
		}
		if err := dbWrapper.Select(ctx, &owners, fmt.Sprintf(`SELECT m.id AS id, CAST(m.created_at AS TEXT) AS created_at,
(SELECT COUNT(*) FROM %[1]s o WHERE o.%[2]s = m.id) AS files
FROM %[1]s l INNER JOIN %[3]s m ON m.id = l.%[2]s WHERE l.file_id = ? ORDER BY m.id`, k.filesTable, k.idColumn, k.table), fileID); err != nil {
			return nil, err
		}
		for _, o := range owners {
			if o.Files > 1 {
				ret.Links = append(ret.Links, RemovedLink{Kind: k.table, ID: o.ID, CreatedAt: o.CreatedAt})
				continue
			}
			if err := s.addMedia(ctx, ret, k, o.ID); err != nil {
				return nil, err
			}
		}
	}
	return ret, nil
}

// Folder reads a folder, and the Galleries made from it.
func (s *RemovedSnapshotter) Folder(ctx context.Context, folderID int) (*RemovedRecord, error) {
	ret := &RemovedRecord{}
	id := int64(folderID)
	if err := s.addFolders(ctx, ret, TrashValue{Int: &id}); err != nil {
		return nil, err
	}
	// folders inside it forget their parent when it goes
	children, err := readTrashRows(ctx, "folders", "parent_folder_id = ?", folderID)
	if err != nil {
		return nil, err
	}
	for _, row := range children {
		if _, found := s.folders[*row["id"].Int]; !found {
			s.folders[*row["id"].Int] = struct{}{}
			ret.Folders = append(ret.Folders, row)
			if err := s.addRowRefs(ctx, ret, row); err != nil {
				return nil, err
			}
		}
	}

	var galleries []int64
	if err := dbWrapper.Select(ctx, &galleries, "SELECT id FROM galleries WHERE folder_id = ?", folderID); err != nil {
		return nil, err
	}
	for _, id := range galleries {
		if err := s.addMedia(ctx, ret, removedGallery, id); err != nil {
			return nil, err
		}
	}
	return ret, nil
}

// Gallery reads a Gallery that is removed while its file or folder stays.
func (s *RemovedSnapshotter) Gallery(ctx context.Context, galleryID int) (*RemovedRecord, error) {
	ret := &RemovedRecord{}
	if err := s.addMedia(ctx, ret, removedGallery, int64(galleryID)); err != nil {
		return nil, err
	}
	// its files stay, but record where they are in case they go later
	return ret, s.addFolders(ctx, ret, ret.Galleries[0].Snapshot.Image["folder_id"])
}

func (s *RemovedSnapshotter) addMedia(ctx context.Context, ret *RemovedRecord, k removedKind, id int64) error {
	snapshotFn := func() (*TrashSnapshot, error) { return snapshotForTrash(ctx, k.trashKind, int(id)) }
	if k.table == "scenes" {
		snapshotFn = func() (*TrashSnapshot, error) { return SnapshotSceneForTrash(ctx, int(id)) }
	}
	snapshot, err := snapshotFn()
	if err != nil {
		return err
	}
	m := RemovedMedia{ID: id, Snapshot: snapshot}

	links, err := readTrashRows(ctx, k.filesTable, k.idColumn+" = ?", id)
	if err != nil {
		return err
	}
	for _, l := range links {
		primary := l["primary"].Int
		m.Files = append(m.Files, RemovedFileLink{FileID: *l["file_id"].Int, Primary: primary != nil && *primary != 0})
		if err := s.addRef(ctx, ret, "files", *l["file_id"].Int); err != nil {
			return err
		}
	}

	if err := s.addRowRefs(ctx, ret, snapshot.Image); err != nil {
		return err
	}
	for _, rows := range snapshot.Links {
		if err := s.addRowRefs(ctx, ret, rows...); err != nil {
			return err
		}
	}
	for _, marker := range snapshot.Markers {
		if err := s.addRowRefs(ctx, ret, append(marker.Tags, marker.Marker)...); err != nil {
			return err
		}
	}

	if stack := snapshot.Links["visual_stack_members"]; len(stack) > 0 {
		rows, err := readTrashRows(ctx, "visual_stacks", "id = ?", stack[0]["stack_id"].arg())
		if err != nil {
			return err
		}
		if len(rows) > 0 {
			m.Stack = rows[0]
		}
	}

	switch k.table {
	case "images":
		ret.Images = append(ret.Images, m)
	case "galleries":
		ret.Galleries = append(ret.Galleries, m)
	case "scenes":
		if cover := snapshot.Image["cover_blob"]; !cover.IsNull && s.SceneCover != nil {
			// a cover that cannot be read is already lost
			m.Cover, _ = s.SceneCover(ctx, int(id))
		}
		ret.Scenes = append(ret.Scenes, m)
	}
	return nil
}

func (s *RemovedSnapshotter) addFolders(ctx context.Context, ret *RemovedRecord, id TrashValue) error {
	if s.folders == nil {
		s.folders = make(map[int64]struct{})
	}
	var chain []TrashRow
	for id.Int != nil {
		if _, found := s.folders[*id.Int]; found {
			break
		}
		rows, err := readTrashRows(ctx, "folders", "id = ?", *id.Int)
		if err != nil {
			return err
		}
		if len(rows) != 1 {
			return fmt.Errorf("folder %d not found", *id.Int)
		}
		s.folders[*id.Int] = struct{}{}
		chain = append(chain, rows[0])
		if err := s.addRowRefs(ctx, ret, rows[0]); err != nil {
			return err
		}
		id = rows[0]["parent_folder_id"]
	}
	slices.Reverse(chain)
	ret.Folders = append(ret.Folders, chain...)
	return nil
}

// RemovedPasses is how often every record of a backup must be given to
// RemovedRestorer.Restore, with pass counting from 0. Entries come back after
// the ones that they refer to.
const RemovedPasses = 5

// RemovedResult says what happened to the media of a backup.
type RemovedResult struct {
	Restored int `json:"restored"`
	// Present is how many were in the library already.
	Present int `json:"present"`
	// Replaced is how many were left out, because a different file has their path now.
	Replaced int `json:"replaced"`
}

// RemovedRestorer puts removed entries back. Each call runs in the caller's
// transaction. It adds and fills in, but never overwrites or removes, and can
// be run again after an interruption.
type RemovedRestorer struct {
	// RemovedAt is when the entries were removed.
	RemovedAt time.Time
	// SetSceneCover sets a Video's cover. If nil, covers are left out.
	SetSceneCover func(ctx context.Context, sceneID int, cover []byte) error

	Result RemovedResult
	// Skipped names links that could not be restored.
	Skipped []string

	// these map IDs in the backup to IDs in the database. A file that maps
	// to 0 has a different file in its place.
	folders map[int64]int64
	files   map[int64]int64
	media   map[string]map[int64]int64
	stacks  map[int64]int64
	refs    map[string]map[int64]RemovedRef
	// otherFiles are files that media lost before their last one, by old IDs
	otherFiles map[string]map[int64][]int64
	// galleryLinks are links that Galleries had to removed Images and Videos,
	// by the old IDs of those
	galleryLinks map[string]map[int64][]TrashRow
}

// Restore handles one record. See RemovedPasses.
func (r *RemovedRestorer) Restore(ctx context.Context, pass int, rec *RemovedRecord) error {
	if r.folders == nil {
		r.folders = map[int64]int64{}
		r.files = map[int64]int64{}
		r.stacks = map[int64]int64{}
		r.media = map[string]map[int64]int64{"images": {}, "scenes": {}, "galleries": {}}
		r.refs = map[string]map[int64]RemovedRef{}
		r.otherFiles = map[string]map[int64][]int64{"images": {}, "scenes": {}, "galleries": {}}
		r.galleryLinks = map[string]map[int64][]TrashRow{"images": {}, "scenes": {}}
	}

	if pass == 0 {
		r.collect(rec)
	}

	switch pass {
	case 0, 1:
		// zip files come before their contents
		inZip := pass == 1
		for _, row := range rec.Folders {
			if (row["zip_file_id"].Int != nil) == inZip {
				if err := r.restoreFolder(ctx, row); err != nil {
					return fmt.Errorf("restoring folder %v: %w", row["path"].arg(), err)
				}
			}
		}
		if rec.File != nil && (rec.File.Row["zip_file_id"].Int != nil) == inZip {
			if err := r.restoreFile(ctx, rec.File); err != nil {
				return fmt.Errorf("restoring file %v: %w", rec.File.Row["basename"].arg(), err)
			}
		}
	case 2:
		return r.restoreAllMedia(ctx, removedGallery, rec.Galleries)
	case 3:
		if err := r.restoreAllMedia(ctx, removedImage, rec.Images); err != nil {
			return err
		}
		return r.restoreAllMedia(ctx, removedScene, rec.Scenes)
	case 4:
		return r.restoreLinks(ctx, rec)
	}
	return nil
}

// collect remembers what is recorded apart from the entry that needs it.
func (r *RemovedRestorer) collect(rec *RemovedRecord) {
	for table, refs := range rec.Refs {
		if r.refs[table] == nil {
			r.refs[table] = map[int64]RemovedRef{}
		}
		maps.Copy(r.refs[table], refs)
	}
	if rec.File != nil {
		for _, l := range rec.Links {
			if files := r.otherFiles[l.Kind]; files != nil {
				files[l.ID] = append(files[l.ID], *rec.File.Row["id"].Int)
			}
		}
	}
	for _, g := range rec.Galleries {
		for _, row := range g.Snapshot.Links["galleries_images"] {
			id := *row["image_id"].Int
			r.galleryLinks["images"][id] = append(r.galleryLinks["images"][id], TrashRow{"gallery_id": intValue(g.ID), "cover": row["cover"]})
		}
		for _, row := range g.Snapshot.Links["scenes_galleries"] {
			id := *row["scene_id"].Int
			r.galleryLinks["scenes"][id] = append(r.galleryLinks["scenes"][id], TrashRow{"gallery_id": intValue(g.ID)})
		}
	}
}

// Finish completes the restore after the last pass.
func (r *RemovedRestorer) Finish(ctx context.Context) error {
	for _, id := range r.stacks {
		// the member that represented a stack may not have come back
		if _, err := dbWrapper.Exec(ctx, `UPDATE visual_stack_members SET representative = 1
WHERE stack_id = ? AND position = (SELECT MIN(position) FROM visual_stack_members WHERE stack_id = ?)
AND NOT EXISTS (SELECT 1 FROM visual_stack_members WHERE stack_id = ? AND representative = 1)`, id, id, id); err != nil {
			return err
		}
	}
	return nil
}

func (r *RemovedRestorer) restoreFolder(ctx context.Context, row TrashRow) error {
	oldID := *row["id"].Int
	id, err := findID(ctx, "SELECT id FROM folders WHERE path = ?", row["path"].arg())
	if err != nil {
		return err
	}
	row = maps.Clone(row)
	if id != 0 {
		// it may have lost its parent when that was removed
		if old := row["parent_folder_id"].Int; old != nil && r.folders[*old] != 0 {
			if _, err := dbWrapper.Exec(ctx, "UPDATE folders SET parent_folder_id = ? WHERE id = ? AND parent_folder_id IS NULL", r.folders[*old], id); err != nil {
				return err
			}
		}
	} else {
		if old := row["parent_folder_id"].Int; old != nil {
			parent, found := r.folders[*old]
			if !found {
				// inside a zip file that has a different file in its place
				return nil
			}
			row["parent_folder_id"] = intValue(parent)
		}
		if err := r.mapZipFile(ctx, row); err != nil {
			return err
		}
		if row["zip_file_id"].Int != nil && *row["zip_file_id"].Int == 0 {
			// a different file has the place of the zip file
			return nil
		}
		r.setMissing(row)
		if id, err = insertKeepingID(ctx, "folders", row); err != nil {
			return err
		}
	}
	r.folders[oldID] = id
	return nil
}

// mapZipFile sets zip_file_id to the zip file's current ID, or to 0 if a
// different file has its place.
func (r *RemovedRestorer) mapZipFile(ctx context.Context, row TrashRow) error {
	zip := row["zip_file_id"].Int
	if zip == nil {
		return nil
	}
	id, err := r.currentID(ctx, "files", *zip)
	if err != nil {
		return err
	}
	row["zip_file_id"] = intValue(id)
	return nil
}

// setMissing marks a row as missing until a scan finds its file or folder.
func (r *RemovedRestorer) setMissing(row TrashRow) {
	if row["missing_since"].arg() == nil {
		since := r.RemovedAt.Format(time.RFC3339)
		row["missing_since"] = TrashValue{Text: &since}
	}
}

func (r *RemovedRestorer) restoreFile(ctx context.Context, f *RemovedFile) error {
	oldID := *f.Row["id"].Int
	r.files[oldID] = 0

	row := maps.Clone(f.Row)
	if err := r.mapZipFile(ctx, row); err != nil {
		return err
	}
	folder, found := r.folders[*row["parent_folder_id"].Int]
	if !found || (row["zip_file_id"].Int != nil && *row["zip_file_id"].Int == 0) {
		return nil
	}
	row["parent_folder_id"] = intValue(folder)

	id, err := findID(ctx, "SELECT id FROM files WHERE parent_folder_id = ? AND basename = ?", folder, row["basename"].arg())
	if err != nil {
		return err
	}
	if id != 0 {
		same, err := sameContents(ctx, id, f)
		if err == nil && same {
			r.files[oldID] = id
		}
		return err
	}

	// the file may have been added again from another folder
	if id, err = r.findAddedAgain(ctx, f); err != nil {
		return err
	}
	if id == 0 {
		r.setMissing(row)
		if id, err = insertKeepingID(ctx, "files", row); err != nil {
			return err
		}
		for _, table := range removedFileTables {
			for _, extra := range f.Extra[table] {
				if _, err := insertTrashRow(ctx, "INSERT INTO", table, "file_id", id, extra); err != nil {
					return err
				}
			}
		}
	}
	r.files[oldID] = id
	return nil
}

// contentFingerprints identify a file's exact contents.
func (f *RemovedFile) contentFingerprints() []TrashRow {
	var ret []TrashRow
	for _, row := range f.Extra["files_fingerprints"] {
		if t := row["type"].Text; t != nil && (*t == "md5" || *t == "oshash") {
			ret = append(ret, row)
		}
	}
	return ret
}

// sameContents returns false if the file in the database is known to differ.
func sameContents(ctx context.Context, id int64, f *RemovedFile) (bool, error) {
	for _, row := range f.contentFingerprints() {
		var counts struct {
			All  int `db:"total"`
			Same int `db:"same"`
		}
		if err := dbWrapper.Get(ctx, &counts, `SELECT COUNT(*) AS total, COALESCE(SUM(fingerprint = ?), 0) AS same
FROM files_fingerprints WHERE file_id = ? AND type = ?`, row["fingerprint"].arg(), id, row["type"].arg()); err != nil {
			return false, err
		}
		if counts.All > 0 {
			return counts.Same > 0, nil
		}
	}
	return true, nil
}

func (r *RemovedRestorer) findAddedAgain(ctx context.Context, f *RemovedFile) (int64, error) {
	for _, row := range f.contentFingerprints() {
		id, err := findID(ctx, `SELECT f.id FROM files_fingerprints p INNER JOIN files f ON f.id = p.file_id
WHERE p.type = ? AND p.fingerprint = ? AND julianday(f.created_at) > julianday(?) ORDER BY f.id LIMIT 1`,
			row["type"].arg(), row["fingerprint"].arg(), r.RemovedAt.Format(time.RFC3339))
		if err != nil || id != 0 {
			return id, err
		}
	}
	return 0, nil
}

func (r *RemovedRestorer) restoreAllMedia(ctx context.Context, k removedKind, all []RemovedMedia) error {
	for i := range all {
		if err := r.restoreMedia(ctx, k, &all[i]); err != nil {
			return fmt.Errorf("restoring %s %d: %w", k.table, all[i].ID, err)
		}
	}
	return nil
}

func (r *RemovedRestorer) restoreMedia(ctx context.Context, k removedKind, m *RemovedMedia) error {
	created := m.Snapshot.Image["created_at"].arg()

	var files []RemovedFileLink
	all := slices.Clone(m.Files)
	for _, id := range r.otherFiles[k.table][m.ID] {
		all = append(all, RemovedFileLink{FileID: id})
	}
	for _, l := range all {
		id, err := r.currentID(ctx, "files", l.FileID)
		if err != nil {
			return err
		}
		if id != 0 {
			files = append(files, RemovedFileLink{FileID: id, Primary: l.Primary})
		}
	}

	id, err := findID(ctx, "SELECT id FROM "+k.table+" WHERE id = ? AND CAST(created_at AS TEXT) = ?", m.ID, created)
	if err != nil {
		return err
	}
	if id != 0 {
		r.media[k.table][m.ID] = id
		r.Result.Present++
		return nil
	}

	row := TrashRow{"id": intValue(m.ID), "created_at": m.Snapshot.Image["created_at"], "updated_at": m.Snapshot.Image["updated_at"]}

	// a scan may have made a new entry for the same file or folder
	for _, l := range files {
		if id, err = findID(ctx, "SELECT "+k.idColumn+" FROM "+k.filesTable+" WHERE file_id = ? LIMIT 1", l.FileID); err != nil {
			return err
		}
		if id != 0 {
			break
		}
	}
	if old := m.Snapshot.Image["folder_id"].Int; old != nil {
		folder, found := r.folders[*old]
		if !found {
			r.Result.Replaced++
			return nil
		}
		row["folder_id"] = intValue(folder)
		if id == 0 {
			if id, err = findID(ctx, "SELECT id FROM galleries WHERE folder_id = ?", folder); err != nil {
				return err
			}
		}
	}

	switch {
	case id != 0:
		present, err := findID(ctx, "SELECT id FROM "+k.table+" WHERE id = ? AND CAST(created_at AS TEXT) = ?", id, created)
		if err != nil {
			return err
		}
		r.media[k.table][m.ID] = id
		if present != 0 {
			r.Result.Present++
			return nil
		}
		// it is the older entry, so sort it like one
		if _, err := dbWrapper.Exec(ctx, "UPDATE "+k.table+" SET created_at = ? WHERE id = ? AND julianday(created_at) > julianday(?)", created, id, created); err != nil {
			return err
		}
	case len(all) > 0 && len(files) == 0:
		r.Result.Replaced++
		return nil
	default:
		if id, err = insertKeepingID(ctx, k.table, row); err != nil {
			return err
		}
		r.media[k.table][m.ID] = id
	}
	for _, l := range files {
		if err := addFile(ctx, k, id, l.FileID); err != nil {
			return err
		}
	}

	snapshot, gone, err := r.currentLinks(ctx, m.Snapshot)
	if err != nil {
		return err
	}
	galleryTable := map[string]string{"images": "galleries_images", "scenes": "scenes_galleries"}[k.table]
	for _, row := range r.galleryLinks[k.table][m.ID] {
		if gallery := r.media["galleries"][*row["gallery_id"].Int]; gallery != 0 {
			row = maps.Clone(row)
			row["gallery_id"] = intValue(gallery)
			snapshot.Links[galleryTable] = append(snapshot.Links[galleryTable], row)
		}
	}
	stack := snapshot.Links["visual_stack_members"]
	delete(snapshot.Links, "visual_stack_members")
	skipped, err := mergeFromTrash(ctx, k.trashKind, id, snapshot)
	if err != nil {
		return err
	}
	for _, s := range append(gone, skipped...) {
		r.Skipped = append(r.Skipped, fmt.Sprintf("%s %d: %s", k.table, id, s))
	}
	if len(stack) > 0 && m.Stack != nil {
		if err := r.restoreStackMember(ctx, k.idColumn, id, m.Stack, stack[0]); err != nil {
			return fmt.Errorf("restoring its stack: %w", err)
		}
	}
	if len(m.Cover) > 0 && r.SetSceneCover != nil {
		none, err := findID(ctx, "SELECT id FROM scenes WHERE id = ? AND cover_blob IS NULL", id)
		if err != nil {
			return err
		}
		if none != 0 {
			if err := r.SetSceneCover(ctx, int(id), m.Cover); err != nil {
				return fmt.Errorf("restoring its cover: %w", err)
			}
		}
	}
	r.Result.Restored++
	return nil
}

// currentLinks returns a copy of the snapshot with the IDs that the entries it
// refers to have now. Links to entries that are gone are left out, and named.
func (r *RemovedRestorer) currentLinks(ctx context.Context, s *TrashSnapshot) (*TrashSnapshot, []string, error) {
	var skipped []string
	current := func(row TrashRow) (TrashRow, bool, error) {
		row = maps.Clone(row)
		for column, value := range row {
			table := imageTrashReferences[column]
			if table == "" || table == "visual_stacks" || value.Int == nil {
				continue
			}
			id, err := r.currentID(ctx, table, *value.Int)
			if err != nil {
				return nil, false, err
			}
			if id == 0 {
				// a removed Image or Video comes back later, with its own links
				if column != "image_id" && column != "scene_id" {
					name := r.refs[table][*value.Int].Name
					skipped = append(skipped, fmt.Sprintf("%s %q", strings.TrimSuffix(column, "_id"), name))
				}
				return row, false, nil
			}
			row[column] = intValue(id)
		}
		return row, true, nil
	}

	ret := &TrashSnapshot{Image: s.Image, Links: make(map[string][]TrashRow, len(s.Links))}
	if studio := s.Image["studio_id"]; studio.Int != nil {
		ret.Image = maps.Clone(s.Image)
		row, ok, err := current(TrashRow{"studio_id": studio})
		if err != nil {
			return nil, nil, err
		}
		delete(ret.Image, "studio_id")
		if ok {
			ret.Image["studio_id"] = row["studio_id"]
		}
	}
	rows := func(all []TrashRow) (ret []TrashRow, err error) {
		for _, row := range all {
			row, ok, err := current(row)
			if err != nil {
				return nil, err
			}
			if ok {
				ret = append(ret, row)
			}
		}
		return ret, nil
	}
	for table, all := range s.Links {
		var err error
		if ret.Links[table], err = rows(all); err != nil {
			return nil, nil, err
		}
	}
	for _, m := range s.Markers {
		row, ok, err := current(m.Marker)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			continue
		}
		tags, err := rows(m.Tags)
		if err != nil {
			return nil, nil, err
		}
		ret.Markers = append(ret.Markers, TrashMarker{Marker: row, Tags: tags})
	}
	return ret, skipped, nil
}

// currentID returns the ID that an entry has now, or 0 if it is gone. The
// database may be an older full backup since, in which a different entry can
// have the same ID.
func (r *RemovedRestorer) currentID(ctx context.Context, table string, oldID int64) (int64, error) {
	if id, found := r.media[table][oldID]; found {
		return id, nil
	}
	if table == "files" {
		if id, found := r.files[oldID]; found {
			return id, nil
		}
	}
	ref, found := r.refs[table][oldID]
	if !found {
		return 0, nil
	}
	if ref.found && ref.current != 0 {
		return ref.current, nil
	}
	id, err := findID(ctx, "SELECT id FROM "+table+" WHERE id = ? AND CAST(created_at AS TEXT) = ?", oldID, ref.CreatedAt)
	if err == nil && id == 0 && ref.Name != "" {
		id, err = findID(ctx, "SELECT id FROM "+table+" WHERE name = ? ORDER BY id LIMIT 1", ref.Name)
	}
	if err != nil {
		return 0, err
	}
	ref.current, ref.found = id, true
	r.refs[table][oldID] = ref
	return id, nil
}

func (r *RemovedRestorer) restoreStackMember(ctx context.Context, idColumn string, mediaID int64, stack, member TrashRow) error {
	oldID := *stack["id"].Int
	id, found := r.stacks[oldID]
	if !found {
		var err error
		if id, err = findID(ctx, "SELECT id FROM visual_stacks WHERE id = ? AND CAST(created_at AS TEXT) = ?", oldID, stack["created_at"].arg()); err != nil {
			return err
		}
		if id == 0 {
			if id, err = insertKeepingID(ctx, "visual_stacks", stack); err != nil {
				return err
			}
		}
		r.stacks[oldID] = id
	}

	res, err := dbWrapper.Exec(ctx, fmt.Sprintf(`INSERT INTO visual_stack_members (stack_id, %[1]s, position, label, representative)
SELECT ?, ?,
CASE WHEN EXISTS (SELECT 1 FROM visual_stack_members WHERE stack_id = ? AND position = ?)
THEN (SELECT MAX(position) + 1 FROM visual_stack_members WHERE stack_id = ?) ELSE ? END, ?,
CASE WHEN EXISTS (SELECT 1 FROM visual_stack_members WHERE stack_id = ? AND representative = 1) THEN 0 ELSE ? END
WHERE NOT EXISTS (SELECT 1 FROM visual_stack_members WHERE %[1]s = ?)`, idColumn),
		id, mediaID, id, member["position"].arg(), id, member["position"].arg(), member["label"].arg(),
		id, member["representative"].arg(), mediaID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	_, err = dbWrapper.Exec(ctx, "UPDATE visual_stacks SET version = version + 1, updated_at = CURRENT_TIMESTAMP WHERE id = ?", id)
	return err
}

// restoreLinks attaches a restored file to the media that stayed.
func (r *RemovedRestorer) restoreLinks(ctx context.Context, rec *RemovedRecord) error {
	if rec.File == nil {
		return nil
	}
	fileID := r.files[*rec.File.Row["id"].Int]
	if fileID == 0 {
		return nil
	}
	for _, l := range rec.Links {
		k, ok := removedKinds[l.Kind]
		if !ok {
			return fmt.Errorf("unknown kind %q", l.Kind)
		}
		id, found := r.media[l.Kind][l.ID]
		if !found {
			var err error
			if id, err = findID(ctx, "SELECT id FROM "+k.table+" WHERE id = ? AND CAST(created_at AS TEXT) = ?", l.ID, l.CreatedAt); err != nil {
				return err
			}
		}
		if id == 0 {
			continue
		}
		if err := addFile(ctx, k, id, fileID); err != nil {
			return err
		}
	}
	return nil
}

// addFile links a file to a media entry, unless it belongs to one already.
func addFile(ctx context.Context, k removedKind, id, fileID int64) error {
	_, err := dbWrapper.Exec(ctx, fmt.Sprintf("INSERT INTO %[1]s (%[2]s, file_id, `primary`) SELECT ?, ?, NOT EXISTS (SELECT 1 FROM %[1]s WHERE %[2]s = ? AND `primary` = 1) WHERE NOT EXISTS (SELECT 1 FROM %[1]s WHERE file_id = ?)",
		k.filesTable, k.idColumn), id, fileID, id, fileID)
	return err
}

func intValue(v int64) TrashValue {
	return TrashValue{Int: &v}
}

// findID returns the ID that the query finds, or 0.
func findID(ctx context.Context, query string, args ...any) (int64, error) {
	var id int64
	err := dbWrapper.Get(ctx, &id, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// insertKeepingID inserts row, with a new ID if its own is taken.
func insertKeepingID(ctx context.Context, table string, row TrashRow) (int64, error) {
	taken, err := findID(ctx, "SELECT id FROM "+table+" WHERE id = ?", row["id"].arg())
	if err != nil {
		return 0, err
	}
	var columns []string
	var values []any
	for _, column := range slices.Sorted(maps.Keys(row)) {
		if column == "id" && taken != 0 {
			continue
		}
		columns = append(columns, "`"+column+"`")
		values = append(values, row[column].arg())
	}
	res, err := dbWrapper.Exec(ctx, "INSERT INTO "+table+" ("+strings.Join(columns, ", ")+") VALUES ("+
		strings.TrimSuffix(strings.Repeat("?, ", len(columns)), ", ")+")", values...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// mergeFromTrash fills in what an entry does not have yet from a snapshot.
// Values and links that it has already are kept.
func mergeFromTrash(ctx context.Context, k trashKind, id int64, snapshot *TrashSnapshot) ([]string, error) {
	var skipped []string
	for _, column := range k.restored {
		value, ok := snapshot.Image[column]
		if !ok || value.arg() == nil {
			continue
		}
		set, args := fmt.Sprintf("`%s` = ?", column), []any{value.arg()}
		unset := fmt.Sprintf("`%[1]s` IS NULL OR `%[1]s` = ''", column)
		switch column {
		case "date_precision", "production_date_precision":
			// this belongs to its date
			continue
		case "date", "production_date":
			if precision, ok := snapshot.Image[column+"_precision"]; ok {
				set += fmt.Sprintf(", `%s_precision` = ?", column)
				args = append(args, precision.arg())
			}
		case "organized", "o_counter", "resume_time", "play_duration":
			unset += fmt.Sprintf(" OR `%s` = 0", column)
		}
		if _, err := dbWrapper.Exec(ctx, fmt.Sprintf("UPDATE %s SET %s WHERE id = ? AND (%s)", k.table, set, unset), append(args, id)...); err != nil {
			return nil, fmt.Errorf("restoring %s: %w", column, err)
		}
	}

	hasRows := func(table string) (bool, error) {
		var n int
		err := dbWrapper.Get(ctx, &n, "SELECT COUNT(*) FROM "+table+" WHERE "+k.idColumn+" = ?", id)
		return n > 0, err
	}

	for _, table := range k.links {
		rows := snapshot.Links[table]
		switch table {
		case "image_urls", "scene_urls", "gallery_urls", "galleries_chapters":
			// these are ordered lists, so keep the newer list if there is one
			newer, err := hasRows(table)
			if err != nil {
				return nil, err
			}
			if newer {
				continue
			}
		}
		// these may hold the same time more than once
		var dateColumn string
		dates := map[string]int{}
		if table == "scenes_o_dates" || table == "scenes_view_dates" {
			dateColumn = strings.TrimSuffix(strings.TrimPrefix(table, "scenes_"), "s")
			var present []string
			if err := dbWrapper.Select(ctx, &present, "SELECT CAST("+dateColumn+" AS TEXT) FROM "+table+" WHERE scene_id = ?", id); err != nil {
				return nil, err
			}
			for _, d := range present {
				dates[d]++
			}
		}

		for _, row := range rows {
			row = maps.Clone(row)
			delete(row, "id")
			if table == "galleries_images" {
				if cover := row["cover"].Int; cover != nil && *cover != 0 {
					has, err := findID(ctx, "SELECT gallery_id FROM galleries_images WHERE gallery_id = ? AND cover != 0", galleryOf(k, id, row))
					if err != nil {
						return nil, err
					}
					if has != 0 {
						row["cover"] = intValue(0)
					}
				}
			}
			if dateColumn != "" {
				if d := fmt.Sprint(row[dateColumn].arg()); dates[d] > 0 {
					dates[d]--
					continue
				}
			}
			if _, err := insertTrashRow(ctx, "INSERT OR IGNORE INTO", table, k.idColumn, id, row); err != nil {
				return nil, fmt.Errorf("restoring %s: %w", table, err)
			}
		}
	}

	if len(snapshot.Markers) > 0 {
		newer, err := hasRows("scene_markers")
		if err != nil || newer {
			return skipped, err
		}
		more, err := insertTrashMarkers(ctx, int(id), snapshot.Markers)
		return append(skipped, more...), err
	}
	return skipped, nil
}

// galleryOf returns the Gallery that a galleries_images row belongs to.
func galleryOf(k trashKind, id int64, row TrashRow) any {
	if k.idColumn == "gallery_id" {
		return id
	}
	return row["gallery_id"].arg()
}

// openBackup opens a backup so that it stays unchanged: nothing is written to
// the file before a commit, not even a journal.
func openBackup(ctx context.Context, path string) (*sqlx.DB, error) {
	db, err := sqlx.Open(sqlite3Driver, "file:"+path+"?_txlock=immediate&_fk=true&_journal=MEMORY")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, "PRAGMA cache_spill = OFF"); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func closeBackup(db *sqlx.DB) {
	// closing optimises the database otherwise
	_, _ = db.Exec("PRAGMA query_only = ON")
	db.Close()
}

// CheckBackup returns an error if the database file at path is damaged. It
// then calls try for every index below n inside a transaction on that file,
// which is always rolled back, and returns the errors.
func CheckBackup(ctx context.Context, path string, n int, try func(ctx context.Context, i int) error) ([]error, error) {
	db, err := openBackup(ctx, path)
	if err != nil {
		return nil, err
	}
	defer closeBackup(db)

	var problems []string
	if err := db.SelectContext(ctx, &problems, "PRAGMA quick_check(3)"); err != nil {
		return nil, fmt.Errorf("the backup cannot be read: %w", err)
	}
	if len(problems) != 1 || problems[0] != "ok" {
		return nil, fmt.Errorf("the backup is damaged: %s", strings.Join(problems, "; "))
	}

	errs := make([]error, n)
	for i := range errs {
		if err := func() error {
			tx, err := db.BeginTxx(ctx, nil)
			if err != nil {
				return err
			}
			defer func() { _ = tx.Rollback() }()
			txCtx := context.WithValue(context.WithValue(ctx, writableKey, true), txnKey, tx)
			errs[i] = try(txCtx, i)
			return nil
		}(); err != nil {
			return nil, err
		}
	}
	return errs, nil
}
