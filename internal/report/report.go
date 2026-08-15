// Package report joins the machines, the drives and the yard into the views the
// site office looks at.
package report

import (
	"sort"

	"shield/internal/brief"
	"shield/internal/drive"
	"shield/internal/model"
	"shield/internal/store"
	"shield/internal/tally"
)

// Service builds the reports.
type Service struct {
	store *store.Store
	tally *tally.Service
	drive *drive.Service
	brief *brief.Service
}

// New builds a report service.
func New(st *store.Store, tallies *tally.Service, drives *drive.Service, briefs *brief.Service) *Service {
	return &Service{store: st, tally: tallies, drive: drives, brief: briefs}
}

// Overview is the front page of the site office dashboard.
type Overview struct {
	// Machines counts the shield machines on the site.
	Machines int `json:"machines"`
	// IdleMachines counts the ones out of service.
	IdleMachines int `json:"idle_machines"`
	// WornCutters counts the machines whose cutter head is past its life.
	WornCutters int `json:"worn_cutters"`
	// Drives counts the tunnelling drives.
	Drives int `json:"drives"`
	// OpenDrives counts the ones that still take work.
	OpenDrives int `json:"open_drives"`
	// PausedDrives counts the ones on hold.
	PausedDrives int `json:"paused_drives"`
	// ClosedDrives counts the finished ones.
	ClosedDrives int `json:"closed_drives"`
	// Rings counts the rings the whole site has closed.
	Rings int `json:"rings"`
	// PlannedRings counts the rings the alignment is long.
	PlannedRings int `json:"planned_rings"`
	// OverTolerance counts the rings that sit off the design line.
	OverTolerance int `json:"over_tolerance"`
	// GroutLitres counts the grout that went in.
	GroutLitres int `json:"grout_litres"`
	// Reaches counts the stretches of the alignment.
	Reaches int `json:"reaches"`
	// RestrictedReaches counts the ones under something that must not be disturbed.
	RestrictedReaches int `json:"restricted_reaches"`
	// Segments counts the kinds of lining segment in the yard.
	Segments int `json:"segments"`
	// PiecesLeft counts the segment pieces still in the yard.
	PiecesLeft int `json:"pieces_left"`
	// Crew counts the people on the roster.
	Crew int `json:"crew"`
}

// Progress returns how far the site has come along its alignment, in whole
// percent of the rings the alignment is long.
func (o Overview) Progress() int {
	if o.PlannedRings <= 0 {
		return 0
	}
	if o.Rings >= o.PlannedRings {
		return 100
	}
	return o.Rings * 100 / o.PlannedRings
}

// Overview computes the front page of the dashboard.
func (s *Service) Overview() Overview {
	overview := Overview{}

	machines := s.store.ListMachines()
	overview.Machines = len(machines)
	for _, machine := range machines {
		if machine.Idle {
			overview.IdleMachines++
		}
		if machine.CutterWorn() {
			overview.WornCutters++
		}
	}

	drives := s.store.ListDrives(store.DriveFilter{})
	overview.Drives = len(drives)
	for _, one := range drives {
		switch one.State {
		case model.DriveOpen:
			overview.OpenDrives++
		case model.DrivePaused:
			overview.PausedDrives++
		case model.DriveClosed:
			overview.ClosedDrives++
		}
	}

	for _, ring := range s.store.Rings("") {
		overview.Rings++
		overview.GroutLitres += ring.GroutLitres
		if !ring.WithinTolerance() {
			overview.OverTolerance++
		}
	}

	reaches := s.store.ListReaches(store.ReachFilter{})
	overview.Reaches = len(reaches)
	for _, reach := range reaches {
		overview.PlannedRings += reach.Rings
		if reach.Restricted {
			overview.RestrictedReaches++
		}
	}

	segments := s.store.ListSegments()
	overview.Segments = len(segments)
	for _, segment := range segments {
		overview.PiecesLeft += segment.Pieces
	}

	for _, shift := range s.store.ListShifts() {
		overview.Crew += shift.Crew
	}
	return overview
}

// MachineRow is one machine's standing.
type MachineRow struct {
	MachineID string `json:"machine_id"`
	Name      string `json:"name"`
	// DiameterMM is the boring diameter.
	DiameterMM int `json:"diameter_mm"`
	// Grounds lists the ground classes the machine is fitted for.
	Grounds []model.Ground `json:"grounds"`
	// CutterHours is how long the cutter head has run.
	CutterHours int `json:"cutter_hours"`
	// CutterLeft is how many hours it still has.
	CutterLeft int `json:"cutter_left"`
	// Worn reports whether the cutter head is past its life.
	Worn bool `json:"worn"`
	// Idle reports whether the machine is out of service.
	Idle bool `json:"idle"`
	// DriveID is the open drive of the machine, empty when it has none.
	DriveID string `json:"drive_id,omitempty"`
	// Rings is how many rings the machine has closed.
	Rings int `json:"rings"`
}

// Machines breaks the site down by machine, sorted by identifier.
func (s *Service) Machines() []MachineRow {
	machines := s.store.ListMachines()
	out := make([]MachineRow, 0, len(machines))
	for _, machine := range machines {
		row := MachineRow{
			MachineID:   machine.ID,
			Name:        machine.Name,
			DiameterMM:  machine.DiameterMM,
			Grounds:     machine.Grounds,
			CutterHours: machine.CutterHours,
			CutterLeft:  machine.CutterLeft(),
			Worn:        machine.CutterWorn(),
			Idle:        machine.Idle,
		}
		for _, one := range s.store.ListDrives(store.DriveFilter{MachineID: machine.ID}) {
			if one.Open() {
				row.DriveID = one.ID
			}
			row.Rings += len(s.store.Rings(one.ID))
		}
		out = append(out, row)
	}
	return out
}

// YardRow is one line of the segment yard report.
type YardRow struct {
	SegmentCode string `json:"segment_code"`
	Name        string `json:"name"`
	// DiameterMM is the ring diameter the segment belongs to.
	DiameterMM int `json:"diameter_mm"`
	// PerRing is how many pieces make up one ring.
	PerRing int `json:"per_ring"`
	// Pieces is how many pieces are left.
	Pieces int `json:"pieces"`
	// RingsLeft is how many whole rings the yard can still erect.
	RingsLeft int `json:"rings_left"`
	// Tons is the weight of what is left.
	Tons int `json:"tons"`
	// Low reports whether the yard is down to its last rings.
	Low bool `json:"low"`
}

// LowWater is how few whole rings count as running low.
const LowWater = 3

// Yard reports what is left in the segment yard, by segment code.
func (s *Service) Yard() []YardRow {
	segments := s.store.ListSegments()
	out := make([]YardRow, 0, len(segments))
	for _, segment := range segments {
		out = append(out, YardRow{
			SegmentCode: segment.Code,
			Name:        segment.Name,
			DiameterMM:  segment.DiameterMM,
			PerRing:     segment.PerRing,
			Pieces:      segment.Pieces,
			RingsLeft:   segment.RingsLeft(),
			Tons:        segment.Pieces * segment.TonsPerPiece,
			Low:         segment.RingsLeft() <= LowWater,
		})
	}
	return out
}

// ShiftRow is one line of the roster report.
type ShiftRow struct {
	ShiftID string `json:"shift_id"`
	Name    string `json:"name"`
	// Label is the span the roster prints.
	Label string `json:"label"`
	// Crew is how many people are on the shift.
	Crew int `json:"crew"`
	// Hours is how long the shift runs.
	Hours int `json:"hours"`
}

// Shifts breaks the roster down, by start hour.
func (s *Service) Shifts() []ShiftRow {
	shifts := s.store.ListShifts()
	out := make([]ShiftRow, 0, len(shifts))
	for _, shift := range shifts {
		out = append(out, ShiftRow{
			ShiftID: shift.ID,
			Name:    shift.Name,
			Label:   shift.Label(),
			Crew:    shift.Crew,
			Hours:   shift.Hours,
		})
	}
	return out
}

// OnDuty returns the shifts on duty at an hour of the day.
func (s *Service) OnDuty(hour int) []ShiftRow {
	out := make([]ShiftRow, 0, 1)
	for _, row := range s.Shifts() {
		for _, shift := range s.store.ListShifts() {
			if shift.ID == row.ShiftID && shift.Covers(hour) {
				out = append(out, row)
			}
		}
	}
	return out
}

// Grounds exposes the per ground tally.
func (s *Service) Grounds() []tally.GroundRow {
	return s.tally.ByGround()
}

// Deviations exposes the per deviation band tally of one drive.
func (s *Service) Deviations(driveID string, width int) ([]tally.DevRow, error) {
	return s.tally.ByDeviation(driveID, width)
}

// Totals exposes what one drive record adds up to.
func (s *Service) Totals(driveID string, width int) (tally.Totals, error) {
	return s.tally.Sum(driveID, width)
}

// Queue exposes the open drives in working order.
func (s *Service) Queue() []*model.Drive {
	return s.drive.Queue()
}

// Briefs exposes the shift briefings.
func (s *Service) Briefs() []brief.Brief {
	return s.brief.All()
}

// ReachRow is one stretch of the alignment with how far it has been bored.
type ReachRow struct {
	ReachID string `json:"reach_id"`
	Name    string `json:"name"`
	// Ground is the soil class of the stretch.
	Ground model.Ground `json:"ground"`
	// GroundLabel is the label the log prints.
	GroundLabel string `json:"ground_label"`
	// Rings is how many rings the stretch is long.
	Rings int `json:"rings"`
	// RingsDone is how many of them are closed.
	RingsDone int `json:"rings_done"`
	// CoverM is the depth of cover over the crown.
	CoverM int `json:"cover_m"`
	// SafeCover reports whether the stretch keeps enough cover.
	SafeCover bool `json:"safe_cover"`
	// Restricted reports whether the stretch is under something sensitive.
	Restricted bool `json:"restricted"`
}

// Reaches breaks the alignment down, the restricted stretches first.
func (s *Service) Reaches() []ReachRow {
	reaches := s.store.ListReaches(store.ReachFilter{})
	out := make([]ReachRow, 0, len(reaches))
	for _, reach := range reaches {
		row := ReachRow{
			ReachID:     reach.ID,
			Name:        reach.Name,
			Ground:      reach.Ground,
			GroundLabel: model.GroundLabel(reach.Ground),
			Rings:       reach.Rings,
			CoverM:      reach.CoverM,
			SafeCover:   reach.SafeCover(),
			Restricted:  reach.Restricted,
		}
		for _, one := range s.store.ListDrives(store.DriveFilter{ReachID: reach.ID}) {
			row.RingsDone += one.RingsDone
		}
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Restricted != out[j].Restricted {
			return out[i].Restricted
		}
		return out[i].ReachID < out[j].ReachID
	})
	return out
}
