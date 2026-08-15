// Package drive walks the drives ring by ring.
package drive

import (
	"sort"

	"shield/internal/errs"
	"shield/internal/model"
	"shield/internal/store"
)

// Service walks the drives.
type Service struct {
	store *store.Store
}

// New builds a drive service.
func New(st *store.Store) *Service {
	return &Service{store: st}
}

// Open starts a drive of one machine on one stretch.
func (s *Service) Open(machineID, reachID string) (*model.Drive, error) {
	machine, err := s.store.Machine(machineID)
	if err != nil {
		return nil, err
	}
	if machine.Idle {
		return nil, errs.New(errs.CodeMachineIdle,
			"machine %s is out of service", machine.ID)
	}
	if machine.CutterWorn() {
		return nil, errs.New(errs.CodeCutterWorn,
			"machine %s has run %d hour(s) on its cutter head", machine.ID, machine.CutterHours)
	}
	reach, err := s.store.Reach(reachID)
	if err != nil {
		return nil, err
	}
	if !machine.Fits(reach.Ground) {
		return nil, errs.New(errs.CodeGroundUnsafe,
			"machine %s is not fitted for %s ground", machine.ID, reach.Ground)
	}
	if !reach.SafeCover() {
		return nil, errs.New(errs.CodeGroundUnsafe,
			"reach %s keeps only %d metre(s) of cover", reach.ID, reach.CoverM)
	}
	for _, open := range s.store.ListDrives(store.DriveFilter{MachineID: machineID}) {
		if open.Open() {
			return nil, errs.New(errs.CodeDriveOpen,
				"machine %s is already on the open drive %s", machineID, open.ID)
		}
	}

	segment, err := s.segmentFor(machine.DiameterMM)
	if err != nil {
		return nil, err
	}
	drive := &model.Drive{
		ID:          s.store.NextDriveID(),
		MachineID:   machine.ID,
		ReachID:     reach.ID,
		State:       model.DriveOpen,
		SegmentCode: segment.Code,
	}
	if err := s.store.PutDrive(drive); err != nil {
		return nil, err
	}
	return drive.Clone(), nil
}

// segmentFor picks the lining segment that matches a boring diameter.
func (s *Service) segmentFor(diameterMM int) (model.Segment, error) {
	for _, segment := range s.store.ListSegments() {
		if segment.DiameterMM != diameterMM {
			continue
		}
		if segment.RingsLeft() <= 0 {
			continue
		}
		return segment, nil
	}
	return model.Segment{}, errs.New(errs.CodeSegmentMismatch,
		"no segment in the yard fits a %d mm bore", diameterMM)
}

// GroutFor returns how much grout one ring of a stretch needs, in litres.
func GroutFor(ground model.Ground, diameterMM int) int {
	base := diameterMM / 10
	switch ground {
	case model.GroundSoft:
		return base * 5
	case model.GroundMixed:
		return base * 4
	case model.GroundRock:
		return base * 3
	default:
		return 0
	}
}

// MinutesFor returns how long one ring of a stretch takes.
func MinutesFor(ground model.Ground, restricted bool) int {
	base := 0
	switch ground {
	case model.GroundSoft:
		base = 90
	case model.GroundMixed:
		base = 120
	case model.GroundRock:
		base = 170
	default:
		return 0
	}
	if restricted {
		base += 40
	}
	return base
}

// deviationFor works out how far a ring lands off the design line.
//
// Deviation grows with the ground and swings from one side of the line to the
// other as the drive advances, so the record has rings on both sides.
func deviationFor(ground model.Ground, number int) int {
	step := 0
	switch ground {
	case model.GroundSoft:
		step = 6
	case model.GroundMixed:
		step = 11
	case model.GroundRock:
		step = 17
	}
	magnitude := step + (number%4)*step/2
	if number%2 == 0 {
		return -magnitude
	}
	return magnitude
}

// Next returns the ring number the drive has to close next.
func (s *Service) Next(driveID string) (int, error) {
	drive, err := s.store.Drive(driveID)
	if err != nil {
		return 0, err
	}
	if !drive.Open() {
		return 0, errs.New(errs.CodeDriveClosed, "drive %s is %s", drive.ID, drive.State)
	}
	reach, err := s.store.Reach(drive.ReachID)
	if err != nil {
		return 0, err
	}
	if drive.RingsDone >= reach.Rings {
		return 0, errs.New(errs.CodeRingOutOfTurn,
			"drive %s has closed every one of the %d ring(s) of reach %s",
			drive.ID, reach.Rings, reach.ID)
	}
	return drive.RingsDone + 1, nil
}

// CloseRing bores, erects, grouts and measures one ring.
func (s *Service) CloseRing(driveID string) (model.Ring, error) {
	number, err := s.Next(driveID)
	if err != nil {
		return model.Ring{}, err
	}
	drive, err := s.store.Drive(driveID)
	if err != nil {
		return model.Ring{}, err
	}
	reach, err := s.store.Reach(drive.ReachID)
	if err != nil {
		return model.Ring{}, err
	}
	machine, err := s.store.Machine(drive.MachineID)
	if err != nil {
		return model.Ring{}, err
	}
	segment, err := s.store.Segment(drive.SegmentCode)
	if err != nil {
		return model.Ring{}, err
	}
	if machine.CutterWorn() {
		return model.Ring{}, errs.New(errs.CodeCutterWorn,
			"machine %s has run %d hour(s) on its cutter head", machine.ID, machine.CutterHours)
	}
	if err := s.store.TakePieces(segment.Code, segment.PerRing); err != nil {
		return model.Ring{}, err
	}

	minutes := MinutesFor(reach.Ground, reach.Restricted)
	ring := model.Ring{
		Number:      number,
		DriveID:     drive.ID,
		Stage:       model.StageMeasure,
		Pieces:      segment.PerRing,
		GroutLitres: GroutFor(reach.Ground, machine.DiameterMM),
		DeviationMM: deviationFor(reach.Ground, number),
		Minutes:     minutes,
	}
	s.store.AppendRing(ring)

	if err := s.store.AddCutterHours(machine.ID, minutes/60); err != nil {
		return model.Ring{}, err
	}
	drive.RingsDone = number
	if drive.RingsDone >= reach.Rings {
		drive.State = model.DriveClosed
	}
	if err := s.store.PutDrive(drive); err != nil {
		return model.Ring{}, err
	}
	return ring, nil
}

// Pause puts a drive on hold.
func (s *Service) Pause(driveID string) (*model.Drive, error) {
	drive, err := s.store.Drive(driveID)
	if err != nil {
		return nil, err
	}
	if !drive.Open() {
		return nil, errs.New(errs.CodeDriveClosed, "drive %s is %s", drive.ID, drive.State)
	}
	drive.State = model.DrivePaused
	if err := s.store.PutDrive(drive); err != nil {
		return nil, err
	}
	return drive.Clone(), nil
}

// Resume takes a drive off hold.
func (s *Service) Resume(driveID string) (*model.Drive, error) {
	drive, err := s.store.Drive(driveID)
	if err != nil {
		return nil, err
	}
	if drive.State != model.DrivePaused {
		return nil, errs.New(errs.CodeBadRequest, "drive %s is %s", drive.ID, drive.State)
	}
	drive.State = model.DriveOpen
	if err := s.store.PutDrive(drive); err != nil {
		return nil, err
	}
	return drive.Clone(), nil
}

// Queue returns the open drives in the order the site works them, the one that
// has the most rings left first.
func (s *Service) Queue() []*model.Drive {
	drives := s.store.ListDrives(store.DriveFilter{State: model.DriveOpen})
	left := func(drive *model.Drive) int {
		reach, err := s.store.Reach(drive.ReachID)
		if err != nil {
			return 0
		}
		if remaining := reach.Rings - drive.RingsDone; remaining > 0 {
			return remaining
		}
		return 0
	}
	sort.SliceStable(drives, func(i, j int) bool { return left(drives[i]) > left(drives[j]) })
	return drives
}
