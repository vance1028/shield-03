// Package store keeps the drive record in memory.
//
// Everything the service knows lives here behind one mutex. Readers get copies,
// so a caller can never reach in and change what the store holds.
package store

import (
	"sort"
	"sync"

	"shield/internal/errs"
	"shield/internal/model"
)

// Store is the in-memory record of the site.
type Store struct {
	mu sync.RWMutex

	machines map[string]model.Machine
	segments map[string]model.Segment
	reaches  map[string]model.Reach
	shifts   map[string]model.Shift
	drives   map[string]*model.Drive
	rings    []model.Ring

	// nextDrive is the number the next drive identifier is built from.
	nextDrive int
}

// New builds an empty store.
func New() *Store {
	return &Store{
		machines: map[string]model.Machine{},
		segments: map[string]model.Segment{},
		reaches:  map[string]model.Reach{},
		shifts:   map[string]model.Shift{},
		drives:   map[string]*model.Drive{},
		rings:    make([]model.Ring, 0, 64),
	}
}

// PutMachine writes one machine.
func (s *Store) PutMachine(machine model.Machine) error {
	if machine.ID == "" {
		return errs.New(errs.CodeBadRequest, "machine: no identifier")
	}
	if machine.DiameterMM <= 0 {
		return errs.New(errs.CodeBadRequest, "machine %s: diameter must be positive", machine.ID)
	}
	for _, ground := range machine.Grounds {
		if !model.KnownGround(ground) {
			return errs.New(errs.CodeBadRequest, "machine %s: unknown ground %q", machine.ID, ground)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	grounds := make([]model.Ground, len(machine.Grounds))
	copy(grounds, machine.Grounds)
	machine.Grounds = grounds
	s.machines[machine.ID] = machine
	return nil
}

// Machine returns one machine.
func (s *Store) Machine(id string) (model.Machine, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	machine, ok := s.machines[id]
	if !ok {
		return model.Machine{}, errs.New(errs.CodeMachineNotFound, "machine %s is not on the site", id)
	}
	grounds := make([]model.Ground, len(machine.Grounds))
	copy(grounds, machine.Grounds)
	machine.Grounds = grounds
	return machine, nil
}

// ListMachines returns every machine, sorted by identifier.
func (s *Store) ListMachines() []model.Machine {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Machine, 0, len(s.machines))
	for _, machine := range s.machines {
		grounds := make([]model.Ground, len(machine.Grounds))
		copy(grounds, machine.Grounds)
		machine.Grounds = grounds
		out = append(out, machine)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// AddCutterHours books hours onto a machine's cutter head.
func (s *Store) AddCutterHours(id string, hours int) error {
	if hours < 0 {
		return errs.New(errs.CodeBadRequest, "cutter hours must not be negative")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	machine, ok := s.machines[id]
	if !ok {
		return errs.New(errs.CodeMachineNotFound, "machine %s is not on the site", id)
	}
	machine.CutterHours += hours
	s.machines[id] = machine
	return nil
}

// PutSegment writes one kind of lining segment.
func (s *Store) PutSegment(segment model.Segment) error {
	if segment.Code == "" {
		return errs.New(errs.CodeBadRequest, "segment: no code")
	}
	if segment.PerRing <= 0 {
		return errs.New(errs.CodeBadRequest, "segment %s: per ring must be positive", segment.Code)
	}
	if segment.Pieces < 0 {
		return errs.New(errs.CodeBadRequest, "segment %s: pieces must not be negative", segment.Code)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.segments[segment.Code] = segment
	return nil
}

// Segment returns one kind of lining segment.
func (s *Store) Segment(code string) (model.Segment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	segment, ok := s.segments[code]
	if !ok {
		return model.Segment{}, errs.New(errs.CodeSegmentNotFound, "segment %s is not in the yard", code)
	}
	return segment, nil
}

// ListSegments returns every kind of lining segment, sorted by code.
func (s *Store) ListSegments() []model.Segment {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Segment, 0, len(s.segments))
	for _, segment := range s.segments {
		out = append(out, segment)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// TakePieces books segment pieces out of the yard.
func (s *Store) TakePieces(code string, pieces int) error {
	if pieces < 0 {
		return errs.New(errs.CodeBadRequest, "pieces must not be negative")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	segment, ok := s.segments[code]
	if !ok {
		return errs.New(errs.CodeSegmentNotFound, "segment %s is not in the yard", code)
	}
	if segment.Pieces < pieces {
		return errs.New(errs.CodeSegmentShort,
			"segment %s has %d piece(s) left but %d were asked for", code, segment.Pieces, pieces)
	}
	segment.Pieces -= pieces
	s.segments[code] = segment
	return nil
}

// PutReach writes one stretch of the alignment.
func (s *Store) PutReach(reach model.Reach) error {
	if reach.ID == "" {
		return errs.New(errs.CodeBadRequest, "reach: no identifier")
	}
	if !model.KnownGround(reach.Ground) {
		return errs.New(errs.CodeBadRequest, "reach %s: unknown ground %q", reach.ID, reach.Ground)
	}
	if reach.Rings <= 0 {
		return errs.New(errs.CodeBadRequest, "reach %s: rings must be positive", reach.ID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reaches[reach.ID] = reach
	return nil
}

// Reach returns one stretch of the alignment.
func (s *Store) Reach(id string) (model.Reach, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	reach, ok := s.reaches[id]
	if !ok {
		return model.Reach{}, errs.New(errs.CodeBadRequest, "reach %s is not on the drawing", id)
	}
	return reach, nil
}

// ReachFilter narrows a listing of stretches.
type ReachFilter struct {
	Ground     model.Ground
	Restricted string
}

// ListReaches returns the stretches that match a filter, sorted by identifier.
func (s *Store) ListReaches(filter ReachFilter) []model.Reach {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Reach, 0, len(s.reaches))
	for _, reach := range s.reaches {
		if filter.Ground != "" && reach.Ground != filter.Ground {
			continue
		}
		switch filter.Restricted {
		case "true":
			if !reach.Restricted {
				continue
			}
		case "false":
			if reach.Restricted {
				continue
			}
		}
		out = append(out, reach)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// PutShift writes one work shift.
func (s *Store) PutShift(shift model.Shift) error {
	if shift.ID == "" {
		return errs.New(errs.CodeBadRequest, "shift: no identifier")
	}
	if shift.Hours <= 0 || shift.Hours > 24 {
		return errs.New(errs.CodeBadRequest, "shift %s: hours out of range", shift.ID)
	}
	if shift.StartHour < 0 || shift.StartHour > 23 {
		return errs.New(errs.CodeBadRequest, "shift %s: start hour out of range", shift.ID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shifts[shift.ID] = shift
	return nil
}

// ListShifts returns every work shift, sorted by start hour.
func (s *Store) ListShifts() []model.Shift {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Shift, 0, len(s.shifts))
	for _, shift := range s.shifts {
		out = append(out, shift)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartHour != out[j].StartHour {
			return out[i].StartHour < out[j].StartHour
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// NextDriveID hands out the next drive identifier.
func (s *Store) NextDriveID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextDrive++
	return driveID(s.nextDrive)
}

// driveID renders a drive identifier.
func driveID(n int) string {
	const digits = "0123456789"
	out := []byte("DR-0000")
	for i := len(out) - 1; i >= 3 && n > 0; i-- {
		out[i] = digits[n%10]
		n /= 10
	}
	return string(out)
}

// PutDrive writes one drive.
func (s *Store) PutDrive(drive *model.Drive) error {
	if drive == nil || drive.ID == "" {
		return errs.New(errs.CodeBadRequest, "drive: no identifier")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.drives[drive.ID] = drive.Clone()
	return nil
}

// Drive returns one drive.
func (s *Store) Drive(id string) (*model.Drive, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	drive, ok := s.drives[id]
	if !ok {
		return nil, errs.New(errs.CodeDriveNotFound, "drive %s is not on the books", id)
	}
	return drive.Clone(), nil
}

// DriveFilter narrows a listing of drives.
type DriveFilter struct {
	MachineID string
	ReachID   string
	State     model.DriveState
}

// ListDrives returns the drives that match a filter, sorted by identifier.
func (s *Store) ListDrives(filter DriveFilter) []*model.Drive {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*model.Drive, 0, len(s.drives))
	for _, drive := range s.drives {
		if filter.MachineID != "" && drive.MachineID != filter.MachineID {
			continue
		}
		if filter.ReachID != "" && drive.ReachID != filter.ReachID {
			continue
		}
		if filter.State != "" && drive.State != filter.State {
			continue
		}
		out = append(out, drive.Clone())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// AppendRing books one closed ring.
func (s *Store) AppendRing(ring model.Ring) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rings = append(s.rings, ring)
}

// Rings returns the rings of one drive in the order they were closed, or every
// ring when driveID is empty.
func (s *Store) Rings(driveID string) []model.Ring {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Ring, 0, len(s.rings))
	for _, ring := range s.rings {
		if driveID != "" && ring.DriveID != driveID {
			continue
		}
		out = append(out, ring)
	}
	return out
}

// Ring returns one ring of one drive.
func (s *Store) Ring(driveID string, number int) (model.Ring, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, ring := range s.rings {
		if ring.DriveID == driveID && ring.Number == number {
			return ring, nil
		}
	}
	return model.Ring{}, errs.New(errs.CodeRingNotFound,
		"drive %s has no ring %d", driveID, number)
}
