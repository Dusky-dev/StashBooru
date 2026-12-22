package mediaconvert

import (
	"os"
	"testing"
	"time"

	"github.com/stashapp/stash/pkg/models"
)

func TestSupersedeRetiresDuplicateConversion(t *testing.T) {
	s := Store{Root: t.TempDir()}
	id, kept := NewID(), NewID()
	before := &models.ImageFile{BaseFile: &models.BaseFile{ID: 7, Path: "/library/a.png"}}
	after := &models.ImageFile{BaseFile: &models.BaseFile{ID: 7, Path: "/library/a.converted-12345678.jxl"}}
	r := &Record{ID: id, Status: "complete", Cached: true, CreatedAt: time.Now(), Before: Snapshot{Image: before}, After: Snapshot{Image: after}}
	if err := s.save(r); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.backup(id), []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Supersede(id, kept); err != nil {
		t.Fatal(err)
	}
	got, err := s.Record(id)
	if err != nil || got.Status != StatusSuperseded || got.Cached || got.Error == "" {
		t.Fatal(got, err)
	}
	if _, err := os.Stat(s.backup(id)); !os.IsNotExist(err) {
		t.Fatal("cached duplicate original kept", err)
	}
	if err := s.Supersede(id, kept); err == nil {
		t.Fatal("superseded twice")
	}
	if Summarize([]*Record{got}).Converted != 0 {
		t.Fatal("superseded conversion counted as savings")
	}
	if err := s.ToggleRestore(t.Context(), id); err == nil {
		t.Fatal("superseded conversion restorable")
	}
}
