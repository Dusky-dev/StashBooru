package mediaconvert

import (
	"context"
	"crypto/md5" //nolint:gosec // Stash content identifier.
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/stashapp/stash/pkg/hash/oshash"
	"github.com/stashapp/stash/pkg/models"
)

// Repository.Swap must compare the current file with before and update only the
// file record, atomically. Media relationships and user metadata are untouched.
type Repository interface {
	Get(context.Context, models.FileID) (models.File, error)
	Swap(context.Context, models.File, models.File) error
}

type Snapshot struct {
	Image *models.ImageFile `json:"image,omitempty"`
	Video *models.VideoFile `json:"video,omitempty"`
}

const maxFilenameComponentBytes = 255

func truncateFilenameBytes(value string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(value) <= maxBytes {
		return value
	}
	end := maxBytes
	for end > 0 && !utf8.RuneStart(value[end]) {
		end--
	}
	return value[:end]
}

var convertedTag = regexp.MustCompile(`\.converted-[0-9a-f]{8}$`)

func convertedDestinationPath(sourcePath, recordID, extension string) string {
	id := recordID
	if len(id) > 8 {
		id = id[:8]
	}
	suffix := ".converted-" + id + "." + extension
	stem := strings.TrimSuffix(filepath.Base(sourcePath), filepath.Ext(sourcePath))
	// Converting again replaces the earlier tag rather than stacking another.
	stem = convertedTag.ReplaceAllString(stem, "")
	stem = truncateFilenameBytes(stem, maxFilenameComponentBytes-len(suffix))
	if stem == "" {
		stem = "media"
	}
	return filepath.Join(filepath.Dir(sourcePath), stem+suffix)
}

func snapshot(f models.File) Snapshot {
	clone := f.Clone()
	clone.Base().Fingerprints = append(models.Fingerprints(nil), f.Base().Fingerprints...)
	switch v := clone.(type) {
	case *models.ImageFile:
		return Snapshot{Image: v}
	case *models.VideoFile:
		return Snapshot{Video: v}
	default:
		return Snapshot{}
	}
}

func (s Snapshot) File() models.File {
	var f models.File
	switch {
	case s.Video != nil:
		f = s.Video
	case s.Image != nil:
		f = s.Image
	default:
		return nil
	}
	// UseNumber on journal reads avoids rounding 64-bit perceptual hashes.
	for i, fp := range f.Base().Fingerprints {
		if n, ok := fp.Fingerprint.(json.Number); ok {
			if v, err := n.Int64(); err == nil {
				f.Base().Fingerprints[i].Fingerprint = v
			}
		}
	}
	return f
}

type Record struct {
	ID        string    `json:"id"`
	Batch     string    `json:"batch"`
	CreatedAt time.Time `json:"createdAt"`
	Status    string    `json:"status"`
	Error     string    `json:"error,omitempty"`
	Before    Snapshot  `json:"before"`
	After     Snapshot  `json:"after"`
	Options   Options   `json:"options"`
	Backend   string    `json:"backend"`
	Result    Result    `json:"result"`
	Cached    bool      `json:"cached"`
	// ReconstructJPEG marks a lossless JPEG to JPEG XL conversion whose
	// original is rebuilt from the JXL file instead of kept in the cache.
	ReconstructJPEG bool               `json:"reconstructJpeg,omitempty"`
	Staging         string             `json:"staging,omitempty"`
	Savings         *SavingsThresholds `json:"savings,omitempty"`
}

type Config struct {
	CacheLimitBytes    int64                       `json:"cacheLimitBytes"`
	FormatDefaults     map[string]string           `json:"formatDefaults"`
	FormatRulesEnabled map[string]bool             `json:"formatRulesEnabled,omitempty"`
	EncodingDefaults   map[string]EncodingDefaults `json:"encodingDefaults"`
	Backend            string                      `json:"backend"`
	Savings            SavingsThresholds           `json:"savings"`
}

type Stats struct {
	Files             int     `json:"files"`
	Converted         int     `json:"converted"`
	OriginalBytes     int64   `json:"originalBytes"`
	ConvertedBytes    int64   `json:"convertedBytes"`
	SavedBytes        int64   `json:"savedBytes"`
	AverageSavedBytes int64   `json:"averageSavedBytes"`
	SavedPercent      float64 `json:"savedPercent"`
	CacheBytes        int64   `json:"cacheBytes"`
	NetSavedBytes     int64   `json:"netSavedBytes"`
	LargerFiles       int     `json:"largerFiles"`
	Skipped           int     `json:"skipped"`
	Failed            int     `json:"failed"`
}

func Summarize(records []*Record) Stats {
	var ret Stats
	type total struct {
		original, saved int64
		first           time.Time
	}
	files := map[models.FileID]total{}
	for _, r := range records {
		if r.Status == "skipped" {
			ret.Skipped++
		}
		if r.Status == "failed" {
			ret.Failed++
		}
		if r.Cached && r.Before.File() != nil && !r.reconstructOnly() {
			ret.CacheBytes += r.Before.File().Base().Size
		}
		if r.Status != "complete" {
			continue
		}
		ret.Converted++
		before, after := r.Before.File().Base().Size, r.After.File().Base().Size
		id := r.Before.File().Base().ID
		v, exists := files[id]
		if !exists || r.CreatedAt.Before(v.first) {
			v.original, v.first = before, r.CreatedAt
		}
		v.saved += before - after
		files[id] = v
		if after > before {
			ret.LargerFiles++
		}
	}
	for _, v := range files {
		ret.OriginalBytes += v.original
		ret.SavedBytes += v.saved
	}
	ret.Files = len(files)
	ret.ConvertedBytes = ret.OriginalBytes - ret.SavedBytes
	ret.NetSavedBytes = ret.SavedBytes - ret.CacheBytes
	if ret.Files > 0 {
		ret.AverageSavedBytes = ret.SavedBytes / int64(ret.Files)
	}
	if ret.OriginalBytes > 0 {
		ret.SavedPercent = 100 * float64(ret.SavedBytes) / float64(ret.OriginalBytes)
	}
	return ret
}

type Store struct {
	Root       string
	Repository Repository
	Limits     EffectiveLimits
}

func NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

func validID(id string) bool {
	b, err := hex.DecodeString(id)
	return err == nil && len(b) == 16
}

func (s Store) backup(id string) string { return filepath.Join(s.Root, id+".original") }

func atomicJSON(path string, value interface{}) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".conversion-json-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(value); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	syncDir(filepath.Dir(path))
	return nil
}

func syncDir(path string) {
	if f, err := os.Open(path); err == nil {
		_ = f.Sync()
		f.Close()
	}
}

func readJSON(path string, value interface{}) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	d := json.NewDecoder(f)
	d.UseNumber()
	return d.Decode(value)
}

// EffectiveLimits, when set and active, replaces the stored cache limits at
// the places they are enforced (never in Config, so settings screens and
// Configure keep the owner's own values).
type EffectiveLimits func() (restore int64, active bool)

// enforcedConfig is Config with the unified cache budget applied.
func (s Store) enforcedConfig() (Config, error) {
	c, err := s.Config()
	if err != nil || s.Limits == nil {
		return c, err
	}
	if restore, active := s.Limits(); active {
		c.CacheLimitBytes = restore
	}
	return c, nil
}

// RestoreCacheBytes is the space the retained originals and converted
// versions take now.
func (s Store) RestoreCacheBytes() (int64, error) {
	records, err := s.History()
	if err != nil {
		return 0, err
	}
	var used int64
	for _, r := range records {
		if r.Cached {
			if info, err := os.Stat(s.backup(r.ID)); err == nil {
				used += info.Size()
			}
		}
		if s.ConvertedCached(r) {
			if info, err := os.Stat(s.convertedBackup(r.ID)); err == nil {
				used += info.Size()
			}
		}
	}
	return used, nil
}

func (s Store) Config() (Config, error) {
	// 5 GiB per restore cache when the shared cache size is turned off.
	c := Config{CacheLimitBytes: 5 * 1024 * 1024 * 1024}
	err := readJSON(filepath.Join(s.Root, "config.json"), &c)
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if c.FormatDefaults == nil {
		c.FormatDefaults = DefaultFormatDefaults()
	}
	NormalizeFormatDefaults(c.FormatDefaults)
	if c.Backend == "" {
		c.Backend = "auto"
	}
	if c.EncodingDefaults == nil {
		c.EncodingDefaults = map[string]EncodingDefaults{}
	}
	if c.CacheLimitBytes < 0 {
		return c, fmt.Errorf("invalid negative restore cache limit")
	}
	if err := c.ValidateReview(); err != nil {
		return c, err
	}
	return c, err
}

func (s Store) Configure(c Config) error {
	if err := c.ValidateReview(); err != nil {
		return err
	}
	if err := ValidateEncodingDefaults(c.EncodingDefaults, c.Backend); err != nil {
		return err
	}
	if c.CacheLimitBytes < 0 {
		return fmt.Errorf("cache size cannot be negative")
	}
	if c.FormatDefaults == nil {
		c.FormatDefaults = DefaultFormatDefaults()
	}
	NormalizeFormatDefaults(c.FormatDefaults)
	if err := ValidateFormatDefaults(c.FormatDefaults); err != nil {
		return err
	}
	if err := ValidateFormatRulesEnabled(c.FormatRulesEnabled, c.FormatDefaults); err != nil {
		return err
	}
	return atomicJSON(filepath.Join(s.Root, "config.json"), c)
}

func (s Store) save(r *Record) error { return atomicJSON(filepath.Join(s.Root, r.ID+".json"), r) }

func (s Store) Record(id string) (*Record, error) {
	if !validID(id) {
		return nil, fmt.Errorf("invalid conversion ID")
	}
	var r Record
	if err := readJSON(filepath.Join(s.Root, id+".json"), &r); err != nil {
		return nil, err
	}
	before := r.Before.File()
	if r.ID != id || before == nil || before.Base().ID <= 0 || before.Base().Path == "" {
		return nil, fmt.Errorf("invalid conversion journal %s", id)
	}
	if r.Staging != "" && r.Staging != filepath.Join(filepath.Dir(before.Base().Path), ".stash-convert-"+id) {
		return nil, fmt.Errorf("invalid staging path in conversion journal %s", id)
	}
	switch r.Status {
	case "encoding", "failed", "skipped":
	case "prepared", "committed", "complete", "restoring", "restored", StatusSuperseded:
		after := r.After.File()
		if after == nil || after.Base().ID != before.Base().ID || after.Base().Path == before.Base().Path || filepath.Dir(after.Base().Path) != filepath.Dir(before.Base().Path) {
			return nil, fmt.Errorf("invalid output identity in conversion journal %s", id)
		}
	default:
		return nil, fmt.Errorf("invalid status in conversion journal %s", id)
	}
	return &r, nil
}

// RenameRestorablePaths rewrites both identities in a completed or restored
// conversion journal after a verified, same-directory native media rename. The caller
// must serialize against conversion/restore operations and arrange rollback
// with the native file and receipt mutations. Cached bytes are ID-based.
func (s Store) RenameRestorablePaths(id, oldOriginal, newOriginal, oldOutput, newOutput string) error {
	r, err := s.Record(id)
	if err != nil {
		return err
	}
	before, after := r.Before.File(), r.After.File()
	if (r.Status != "complete" && r.Status != "restored") || before == nil || after == nil ||
		filepath.Clean(before.Base().Path) != filepath.Clean(oldOriginal) ||
		filepath.Clean(after.Base().Path) != filepath.Clean(oldOutput) ||
		filepath.Dir(oldOriginal) != filepath.Dir(newOriginal) ||
		filepath.Dir(oldOutput) != filepath.Dir(newOutput) ||
		filepath.Dir(newOriginal) != filepath.Dir(newOutput) ||
		filepath.Ext(oldOriginal) != filepath.Ext(newOriginal) ||
		filepath.Ext(oldOutput) != filepath.Ext(newOutput) ||
		newOriginal == newOutput || oldOriginal == newOriginal || oldOutput == newOutput {
		return fmt.Errorf("conversion journal paths cannot be safely migrated")
	}
	before.Base().Path, before.Base().Basename = newOriginal, filepath.Base(newOriginal)
	after.Base().Path, after.Base().Basename = newOutput, filepath.Base(newOutput)
	return s.save(r)
}

func (s Store) History() ([]*Record, error) {
	paths, err := filepath.Glob(filepath.Join(s.Root, "*.json"))
	if err != nil {
		return nil, err
	}
	ret := []*Record{}
	for _, p := range paths {
		id := strings.TrimSuffix(filepath.Base(p), ".json")
		if !validID(id) {
			continue
		}
		r, err := s.Record(id)
		if err != nil {
			return nil, err
		}
		ret = append(ret, r)
	}
	sort.Slice(ret, func(i, j int) bool { return ret[i].CreatedAt.Before(ret[j].CreatedAt) })
	return ret, nil
}

func MD5(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := md5.New() //nolint:gosec // Stash uses MD5 for media content identity.
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func copyExclusive(source, destination string, mode os.FileMode) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		out.Close()
		if !ok {
			os.Remove(destination)
		}
	}()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	if err := out.Sync(); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	ok = true
	syncDir(filepath.Dir(destination))
	return nil
}

func matches(path, checksum string) bool {
	stat, err := os.Lstat(path)
	if err != nil || !stat.Mode().IsRegular() {
		return false
	}
	actual, err := MD5(path)
	return err == nil && checksum != "" && actual == checksum
}

var errFileChanged = errors.New("file changed; refusing to remove")

func removeMatching(path, checksum string) error {
	stat, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENAMETOOLONG) {
		// Old conversion journals can reference output names that exceeded the
		// filesystem limit before generated basenames were shortened. Such a
		// path cannot name an entry; treating it as absent lets recovery finish.
		return nil
	}
	if err != nil {
		return err
	}
	if !stat.Mode().IsRegular() {
		return fmt.Errorf("%w: %s", errFileChanged, path)
	}
	actual, err := MD5(path)
	if err != nil {
		return err
	}
	if checksum == "" || actual != checksum {
		return fmt.Errorf("%w: %s", errFileChanged, path)
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	syncDir(filepath.Dir(path))
	return nil
}

// removeMatchingOrWarn preserves an externally changed copy while allowing a
// conversion or restore that already activated its other representation to
// finish. Callers persist the warning in the conversion history.
func removeMatchingOrWarn(path, checksum string) (string, error) {
	err := removeMatching(path, checksum)
	if errors.Is(err, errFileChanged) {
		return err.Error() + " (file kept)", nil
	}
	return "", err
}

func appendRecordWarning(r *Record, warning string) {
	if warning == "" {
		return
	}
	if r.Error == "" {
		r.Error = warning
		return
	}
	r.Error += "; " + warning
}

func SameFile(a, b models.File) bool {
	return a != nil && b != nil && a.Base().ID == b.Base().ID && a.Base().Path == b.Base().Path &&
		a.Base().Size == b.Base().Size && a.Base().Fingerprints.Equals(b.Base().Fingerprints)
}

func convertedFile(before models.File, path string, result Result, hash string) (models.File, error) {
	b := *before.Base()
	b.Path, b.Basename, b.Size = path, filepath.Base(path), result.Size
	b.FrameCount = int(result.Frames)
	stat, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	b.ModTime, b.UpdatedAt = stat.ModTime(), time.Now()
	b.Fingerprints = append(models.Fingerprints(nil), b.Fingerprints...)
	for _, fp := range before.Base().Fingerprints {
		if !strings.HasPrefix(fp.Type, "source_") && b.Fingerprints.For("source_"+fp.Type) == nil {
			b.SetFingerprint(models.Fingerprint{Type: "source_" + fp.Type, Fingerprint: fp.Value()})
		}
	}
	b.Fingerprints = b.Fingerprints.Remove(models.FingerprintTypePhash).Remove(models.FingerprintTypeOshash)
	b.SetFingerprint(models.Fingerprint{Type: models.FingerprintTypeMD5, Fingerprint: hash})
	if v, err := oshash.FromFilePath(path); err == nil {
		b.SetFingerprint(models.Fingerprint{Type: models.FingerprintTypeOshash, Fingerprint: v})
	}
	// Older remote workers can return FFprobe's nominal rate. For animated
	// images, derive the average from the verified complete presentation span.
	animationRate := 0.0
	if result.Frames > 1 && result.Duration > 0 {
		animationRate = float64(result.Frames) / result.Duration
	}
	if result.VideoCodec == "gif" && animationRate > 0 {
		result.FrameRate = animationRate
	}
	video := result.Format == "mp4" || result.Format == "mkv" || result.Format == "webm" || result.Format == "mov"
	if video || result.VideoCodec == "gif" {
		return &models.VideoFile{BaseFile: &b, Format: result.Format, Width: result.Width, Height: result.Height,
			Duration: result.Duration, VideoCodec: result.VideoCodec, AudioCodec: result.AudioCodec,
			FrameRate: result.FrameRate, BitRate: result.BitRate}, nil
	}
	return &models.ImageFile{BaseFile: &b, Format: result.VideoCodec, Width: result.Width, Height: result.Height, FrameRate: animationRate}, nil
}

func (s Store) conversionSource(ctx context.Context, fileID models.FileID) (models.File, os.FileInfo, error) {
	before, err := s.Repository.Get(ctx, fileID)
	if err != nil {
		return nil, nil, err
	}
	if before == nil || snapshot(before).File() == nil {
		return nil, nil, fmt.Errorf("media file not found")
	}
	base := before.Base()
	if base.ZipFileID != nil {
		return nil, nil, fmt.Errorf("extract archived media before converting")
	}
	stat, err := os.Lstat(base.Path)
	if err != nil {
		return nil, nil, err
	}
	if !stat.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("only regular files can be converted")
	}
	if v, ok := before.(*models.VideoFile); ok && v.Interactive {
		return nil, nil, fmt.Errorf("interactive video requires preserving its sidecars; conversion is unavailable")
	}
	if stat.Size() <= 0 {
		return nil, nil, fmt.Errorf("zero-byte input cannot be converted")
	}
	checksum, err := MD5(base.Path)
	if err != nil {
		return nil, nil, err
	}
	if old := base.Fingerprints.GetString(models.FingerprintTypeMD5); old != "" && old != checksum {
		return nil, nil, fmt.Errorf("source changed; rescan before converting")
	}
	if base.Size != stat.Size() {
		return nil, nil, fmt.Errorf("source size changed; rescan before converting")
	}
	// Do not alter the repository snapshot used by the compare-and-swap.
	before = before.Clone()
	before.Base().Fingerprints = append(models.Fingerprints(nil), base.Fingerprints...)
	return before, stat, nil
}

func (s Store) Convert(ctx context.Context, fileID models.FileID, batch string, client Client, options Options, format Format) (*Record, error) {
	return s.convert(ctx, fileID, batch, client, options, format, nil)
}

// ConvertWithSavings enforces compression policy independently of encoder options.
// Upscaling and older callers retain their explicit AllowLarger semantics in Convert.
func (s Store) ConvertWithSavings(ctx context.Context, fileID models.FileID, batch string, client Client, options Options, format Format, savings SavingsThresholds) (*Record, error) {
	if err := savings.Validate(); err != nil {
		return nil, err
	}
	return s.convert(ctx, fileID, batch, client, options, format, &savings)
}

func (s Store) convert(ctx context.Context, fileID models.FileID, batch string, client Client, options Options, format Format, savings *SavingsThresholds) (record *Record, retErr error) {
	before, stat, err := s.conversionSource(ctx, fileID)
	if err != nil {
		return nil, err
	}
	base := before.Base()
	checksum, err := MD5(base.Path)
	if err != nil {
		return nil, err
	}

	record = &Record{ID: NewID(), Batch: batch, CreatedAt: time.Now(), Status: "encoding", Before: snapshot(before), Options: options, Backend: "local"}
	record.Before.File().Base().SetFingerprint(models.Fingerprint{Type: "md5", Fingerprint: checksum})
	if client.URL != "" {
		record.Backend = "remote"
	}
	r := record
	r.Savings = savings
	stageDir := filepath.Join(filepath.Dir(base.Path), ".stash-convert-"+r.ID)
	r.Staging = stageDir
	if err := s.save(r); err != nil {
		return r, err
	}
	defer func() {
		os.RemoveAll(stageDir)
		if retErr != nil && r.Status == "encoding" {
			r.Status, r.Error = "failed", retErr.Error()
			_ = s.save(r)
		}
	}()
	if err := os.Mkdir(stageDir, 0700); err != nil {
		return r, err
	}
	staged := filepath.Join(stageDir, "output."+format.Extension)
	result, err := client.Convert(ctx, base.Path, staged, options)
	if err != nil {
		return r, err
	}
	r.Result = result
	outputStat, err := os.Stat(staged)
	if err != nil {
		return r, err
	}
	if result.Size <= 0 || result.Size != outputStat.Size() || result.Format != format.Extension || result.Width <= 0 || result.Height <= 0 || result.Frames <= 0 || result.Frames > 2147483647 {
		return r, fmt.Errorf("encoder returned invalid output metadata")
	}
	if err := ctx.Err(); err != nil {
		return r, err
	}
	if reason := conversionSkipReason(base.Size, result.Size, options, savings); reason != "" {
		r.Status = "skipped"
		r.Error = reason
		return r, s.save(r)
	}
	outputHash, err := MD5(staged)
	if err != nil {
		return r, err
	}
	r.ReconstructJPEG = canReconstructOriginal(ctx, before, staged, stageDir, checksum)
	return s.activate(ctx, r, before, staged, outputHash, stat)
}

func (s Store) activate(ctx context.Context, r *Record, before models.File, staged, outputHash string, stat os.FileInfo) (*Record, error) {
	base := before.Base()
	checksum := r.Before.File().Base().Fingerprints.GetString("md5")
	result, format := r.Result, r.Result.Format

	if !matches(base.Path, checksum) {
		return r, fmt.Errorf("source changed during encoding; source kept")
	}
	if err := copyExclusive(base.Path, s.backup(r.ID), stat.Mode().Perm()); err != nil {
		return r, err
	}
	if !matches(s.backup(r.ID), checksum) {
		_ = os.Remove(s.backup(r.ID))
		return r, fmt.Errorf("backup verification failed")
	}
	r.Cached = true
	// Always use a fresh basename. Never overwrite a sibling or mutate an open input.
	destination := convertedDestinationPath(base.Path, r.ID, format)
	after, err := convertedFile(before, staged, result, outputHash)
	if err != nil {
		return r, err
	}
	if after.Base().Fingerprints.GetString("source_md5") == "" {
		after.Base().SetFingerprint(models.Fingerprint{Type: "source_md5", Fingerprint: checksum})
	}
	after.Base().Path, after.Base().Basename = destination, filepath.Base(destination)
	r.After = snapshot(after)
	// Record the actual input MD5 even if scanning had only calculated OSHash.
	r.Before.File().Base().SetFingerprint(models.Fingerprint{Type: "md5", Fingerprint: checksum})
	r.Status = "prepared"
	if err := s.save(r); err != nil {
		return r, err
	}
	if err := copyExclusive(staged, destination, stat.Mode().Perm()); err != nil {
		return r, err
	}
	if !matches(destination, outputHash) {
		return r, fmt.Errorf("published output verification failed; source retained")
	}
	if published, err := os.Stat(destination); err == nil {
		after.Base().ModTime = published.ModTime()
	} else {
		return r, err
	}
	r.After = snapshot(after)
	if err := s.save(r); err != nil {
		return r, err
	}
	// Commit remains recoverable after cancellation or a process crash.
	if err := s.Repository.Swap(context.WithoutCancel(ctx), before, after); err != nil {
		return r, err
	}
	r.Status = "committed"
	if err := s.save(r); err != nil {
		return r, err
	}
	warning, err := removeMatchingOrWarn(base.Path, checksum)
	if err != nil {
		return r, err
	}
	r.Status = "complete"
	appendRecordWarning(r, warning)
	if err := s.save(r); err != nil {
		return r, err
	}
	if err := s.dropRebuildableOriginal(r); err != nil {
		return r, err
	}
	return r, s.Trim()
}

// Recover is run in the job queue before any conversion, restore or eviction.
// Ambiguous external edits stop recovery, retaining both files for review.
func (s Store) Recover(ctx context.Context) error {
	records, err := s.History()
	if err != nil {
		return err
	}
	for _, r := range records {
		if r.Status == "encoding" {
			r.Status, r.Error = "failed", "conversion interrupted before activation"
			if _, err := os.Stat(s.backup(r.ID)); err == nil {
				// A crash may have happened during the backup copy, before Cached was persisted.
				if !matches(r.Before.File().Base().Path, r.Before.File().Base().Fingerprints.GetString("md5")) {
					return fmt.Errorf("conversion %s needs recovery: original path changed; cache retained", r.ID)
				}
				if err := os.Remove(s.backup(r.ID)); err != nil {
					return err
				}
				r.Cached = false
			}
			if r.Staging != "" {
				_ = os.RemoveAll(r.Staging)
			}
			if err := s.save(r); err != nil {
				return err
			}
			continue
		}
		if r.Status != "prepared" && r.Status != "committed" && r.Status != "restoring" {
			continue
		}
		before, after := r.Before.File(), r.After.File()
		current, err := s.Repository.Get(ctx, before.Base().ID)
		if err != nil {
			return err
		}
		if current == nil {
			return fmt.Errorf("conversion %s needs recovery: media entry was removed", r.ID)
		}
		isAfter := current.Base().Path == after.Base().Path && current.Base().Fingerprints.GetString("md5") == after.Base().Fingerprints.GetString("md5")
		isBefore := current.Base().Path == before.Base().Path
		switch {
		case r.Status == "restoring":
			switch {
			case isBefore && matches(before.Base().Path, before.Base().Fingerprints.GetString("md5")):
				warning, err := removeMatchingOrWarn(after.Base().Path, after.Base().Fingerprints.GetString("md5"))
				if err != nil {
					return err
				}
				appendRecordWarning(r, warning)
				r.Status = "restored"
			case isAfter:
				warning, err := removeMatchingOrWarn(before.Base().Path, before.Base().Fingerprints.GetString("md5"))
				if err != nil {
					return err
				}
				appendRecordWarning(r, warning)
				r.Status = "complete"
			default:
				return fmt.Errorf("conversion %s needs manual recovery; files changed", r.ID)
			}
		case isAfter && matches(after.Base().Path, after.Base().Fingerprints.GetString("md5")):
			warning, err := removeMatchingOrWarn(before.Base().Path, before.Base().Fingerprints.GetString("md5"))
			if err != nil {
				return err
			}
			appendRecordWarning(r, warning)
			r.Status = "complete"
		case isBefore && matches(before.Base().Path, before.Base().Fingerprints.GetString("md5")):
			warning, err := removeMatchingOrWarn(after.Base().Path, after.Base().Fingerprints.GetString("md5"))
			if err != nil {
				return err
			}
			r.Status, r.Error = "failed", "activation interrupted; source retained"
			appendRecordWarning(r, warning)
		default:
			return fmt.Errorf("conversion %s needs manual recovery; files changed", r.ID)
		}
		if r.Status == "failed" || r.Status == "restored" {
			if err := os.Remove(s.backup(r.ID)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			r.Cached = false
		}
		if r.Staging != "" {
			_ = os.RemoveAll(r.Staging)
		}
		if err := s.save(r); err != nil {
			return err
		}
	}
	return s.removeLegacyTrials()
}

func (s Store) Trim() error {
	c, err := s.enforcedConfig()
	if err != nil {
		return err
	}
	records, err := s.History()
	if err != nil {
		return err
	}
	used := Summarize(records).CacheBytes
	for _, r := range records {
		if r.Cached && r.reconstructOnly() {
			// Nothing to evict; clear a copy left by an interrupted restore.
			if err := s.dropRebuildableOriginal(r); err != nil {
				return err
			}
			continue
		}
		if !r.Cached || (r.Status != "complete" && r.Status != "restored" && r.Status != "failed") {
			continue
		}
		if used <= c.CacheLimitBytes && r.Status == "complete" {
			continue
		}
		if err := os.Remove(s.backup(r.ID)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		r.Cached = false
		if err := s.save(r); err != nil {
			return err
		}
		used -= r.Before.File().Base().Size
	}
	return nil
}

func (s Store) Restore(ctx context.Context, id string) error {
	return s.ToggleRestore(ctx, id)
}

// latestActive returns the newest completed conversion whose output is the
// file's current version.
func latestActive(history []*Record, current models.File) *Record {
	for i := len(history) - 1; i >= 0; i-- {
		r := history[i]
		if r.Status != "complete" {
			continue
		}
		after := r.After.File()
		if after != nil && after.Base().ID == current.Base().ID && after.Base().Path == current.Base().Path {
			return r
		}
	}
	return nil
}

// RestoreCachedOriginal reverts a converted file through every conversion
// whose original is still cached, so converting again starts from the oldest
// available version. It stops at the first conversion without a cached
// original and reports how many steps were reverted.
func (s Store) RestoreCachedOriginal(ctx context.Context, fileID models.FileID) (int, error) {
	steps := 0
	for {
		current, err := s.Repository.Get(ctx, fileID)
		if err != nil {
			return steps, err
		}
		if current == nil {
			return steps, fmt.Errorf("media file not found")
		}
		history, err := s.History()
		if err != nil {
			return steps, err
		}
		r := latestActive(history, current)
		if r == nil || !r.Cached {
			return steps, nil
		}
		if err := s.Restore(ctx, r.ID); err != nil {
			return steps, err
		}
		steps++
	}
}
