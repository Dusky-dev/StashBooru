package mediaconvert

import (
	"errors"
	"fmt"
	"os"
)

// StatusSuperseded marks a completed conversion whose output was removed as a
// duplicate of another conversion of the same original. It is kept as an
// audit entry; restore, recovery, cache trimming and savings ignore it.
const StatusSuperseded = "superseded"

// Supersede retires a completed conversion after its output image was removed
// as a duplicate of keptID. Its cached original is an identical copy of the
// kept conversion's original, so it is deleted rather than kept.
func (s Store) Supersede(id, keptID string) error {
	if !validID(id) || !validID(keptID) || id == keptID {
		return fmt.Errorf("invalid conversion")
	}
	r, err := s.Record(id)
	if err != nil {
		return err
	}
	if r.Status != "complete" {
		return fmt.Errorf("conversion is not complete")
	}
	if err := os.Remove(s.backup(r.ID)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	r.Cached = false
	r.Status = StatusSuperseded
	appendRecordWarning(r, "duplicate download removed; kept conversion "+keptID)
	return s.save(r)
}
