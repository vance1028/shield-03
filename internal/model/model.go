// Package model holds the entities of a shield tunnelling drive.
//
// A shield machine bores a tunnel one ring at a time. Every ring is excavated,
// its segments are erected into a closed circle, and the gap behind them is
// filled with grout. The drive keeps the record of every ring it has closed.
package model

import (
	"fmt"
	"strings"
)

// Ground names the class of soil the machine is boring through.
type Ground string

// The ground classes the site logs.
const (
	GroundSoft  Ground = "soft"
	GroundMixed Ground = "mixed"
	GroundRock  Ground = "rock"
)

// Grounds returns every ground class, from softest to hardest.
func Grounds() []Ground {
	return []Ground{GroundSoft, GroundMixed, GroundRock}
}

// KnownGround reports whether value names a ground class the site logs.
func KnownGround(value Ground) bool {
	for _, ground := range Grounds() {
		if ground == value {
			return true
		}
	}
	return false
}

// GroundLabel renders the ground class the way the log prints it.
func GroundLabel(ground Ground) string {
	switch ground {
	case GroundSoft:
		return "软土"
	case GroundMixed:
		return "复合"
	case GroundRock:
		return "岩层"
	default:
		return string(ground)
	}
}

// Stage names one step of boring a single ring.
type Stage string

// The stages of one ring, in the order they have to be walked.
const (
	StageSurvey  Stage = "survey"
	StageExcav   Stage = "excavate"
	StageErect   Stage = "erect"
	StageGrout   Stage = "grout"
	StageMeasure Stage = "measure"
)

// Stages returns the run of stages in the order they have to be walked.
func Stages() []Stage {
	return []Stage{StageSurvey, StageExcav, StageErect, StageGrout, StageMeasure}
}

// KnownStage reports whether value names a stage of the run.
func KnownStage(value Stage) bool {
	for _, stage := range Stages() {
		if stage == value {
			return true
		}
	}
	return false
}

// StageIndex returns the position of a stage in the run, or -1.
func StageIndex(stage Stage) int {
	for i, known := range Stages() {
		if known == stage {
			return i
		}
	}
	return -1
}

// StageLabel renders the stage the way the log prints it.
func StageLabel(stage Stage) string {
	switch stage {
	case StageSurvey:
		return "测量放样"
	case StageExcav:
		return "掘进"
	case StageErect:
		return "拼装"
	case StageGrout:
		return "注浆"
	case StageMeasure:
		return "复测"
	default:
		return string(stage)
	}
}

// DriveState names where a drive stands.
type DriveState string

// The states a drive can be in.
const (
	DriveOpen   DriveState = "open"
	DrivePaused DriveState = "paused"
	DriveClosed DriveState = "closed"
)

// Machine is one shield machine on the site.
type Machine struct {
	ID string `json:"id"`
	// Name is what the crew calls it.
	Name string `json:"name"`
	// DiameterMM is the boring diameter in millimetres.
	DiameterMM int `json:"diameter_mm"`
	// Grounds lists the ground classes the machine is fitted for.
	Grounds []Ground `json:"grounds"`
	// CutterHours is how long the cutter head has run since it was changed.
	CutterHours int `json:"cutter_hours"`
	// Idle reports whether the machine is out of service.
	Idle bool `json:"idle"`
}

// CutterLife is how many hours a cutter head is good for.
const CutterLife = 600

// Fits reports whether the machine is fitted for a ground class.
func (m Machine) Fits(ground Ground) bool {
	for _, fitted := range m.Grounds {
		if fitted == ground {
			return true
		}
	}
	return false
}

// CutterWorn reports whether the cutter head is past its life.
func (m Machine) CutterWorn() bool {
	return m.CutterHours >= CutterLife
}

// CutterLeft returns how many hours the cutter head still has.
func (m Machine) CutterLeft() int {
	if left := CutterLife - m.CutterHours; left > 0 {
		return left
	}
	return 0
}

// Segment is one kind of lining segment in the yard.
type Segment struct {
	Code string `json:"code"`
	// Name is what the yard calls it.
	Name string `json:"name"`
	// DiameterMM is the ring diameter the segment belongs to.
	DiameterMM int `json:"diameter_mm"`
	// PerRing is how many pieces make up one closed ring.
	PerRing int `json:"per_ring"`
	// Pieces is how many pieces are left in the yard.
	Pieces int `json:"pieces"`
	// TonsPerPiece is the weight of one piece.
	TonsPerPiece int `json:"tons_per_piece"`
}

// RingsLeft returns how many whole rings the yard can still erect.
func (s Segment) RingsLeft() int {
	if s.PerRing <= 0 {
		return 0
	}
	return s.Pieces / s.PerRing
}

// Reach is one stretch of the alignment the drive has to bore through.
type Reach struct {
	ID string `json:"id"`
	// Name is what the drawing calls it.
	Name string `json:"name"`
	// Ground is the soil class of the stretch.
	Ground Ground `json:"ground"`
	// Rings is how many rings the stretch is long.
	Rings int `json:"rings"`
	// CoverM is the depth of cover over the crown, in metres.
	CoverM int `json:"cover_m"`
	// Restricted reports whether the stretch runs under something that must not
	// be disturbed, so it may only be bored with the extra checks in place.
	Restricted bool `json:"restricted"`
}

// MinCoverM is the least cover a stretch has to keep.
const MinCoverM = 6

// SafeCover reports whether the stretch keeps enough cover.
func (r Reach) SafeCover() bool {
	return r.CoverM >= MinCoverM
}

// Ring is one closed ring of the tunnel.
type Ring struct {
	// Number is the ring number, counted from the launch shaft.
	Number int `json:"number"`
	// DriveID is the drive the ring belongs to.
	DriveID string `json:"drive_id"`
	// Stage is the stage the ring has reached.
	Stage Stage `json:"stage"`
	// Pieces is how many segment pieces went into the ring.
	Pieces int `json:"pieces"`
	// GroutLitres is how much grout went in behind it.
	GroutLitres int `json:"grout_litres"`
	// DeviationMM is how far the ring sits off the design line.
	DeviationMM int `json:"deviation_mm"`
	// Minutes is how long the ring took.
	Minutes int `json:"minutes"`
}

// Tolerance is the largest deviation a ring may have and still pass.
const Tolerance = 30

// WithinTolerance reports whether the ring sits close enough to the design line.
func (r Ring) WithinTolerance() bool {
	return abs(r.DeviationMM) <= Tolerance
}

// Closed reports whether the ring has walked the whole run of stages.
func (r Ring) Closed() bool {
	return r.Stage == StageMeasure
}

// abs returns the absolute value of an int.
func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// Drive is one tunnelling drive: one machine boring one reach.
type Drive struct {
	ID string `json:"id"`
	// MachineID is the machine on the drive.
	MachineID string `json:"machine_id"`
	// ReachID is the stretch being bored.
	ReachID string `json:"reach_id"`
	// State is where the drive stands.
	State DriveState `json:"state"`
	// SegmentCode is the lining segment the drive erects.
	SegmentCode string `json:"segment_code"`
	// RingsDone is how many rings the drive has closed.
	RingsDone int `json:"rings_done"`
	// Note is whatever the shift leader wrote down.
	Note string `json:"note,omitempty"`
	// Tags are the free form labels the site puts on a drive, comma separated in
	// the log and split apart for the API.
	Tags string `json:"tags,omitempty"`
}

// Open reports whether the drive still takes work.
func (d *Drive) Open() bool {
	return d != nil && d.State == DriveOpen
}

// Clone returns a deep copy of the drive.
func (d *Drive) Clone() *Drive {
	if d == nil {
		return nil
	}
	copied := *d
	return &copied
}

// Progress returns how far the drive has come through its reach, in whole
// percent, given how many rings the reach is long.
func (d *Drive) Progress(rings int) int {
	if d == nil || rings <= 0 {
		return 0
	}
	if d.RingsDone >= rings {
		return 100
	}
	return d.RingsDone * 100 / rings
}

// Shift is one work shift of the site.
type Shift struct {
	ID string `json:"id"`
	// Name is what the roster calls it.
	Name string `json:"name"`
	// StartHour is the hour of the day the shift starts.
	StartHour int `json:"start_hour"`
	// Hours is how long the shift runs.
	Hours int `json:"hours"`
	// Crew is how many people are on it.
	Crew int `json:"crew"`
}

// Covers reports whether the shift is on duty at an hour of the day.
func (s Shift) Covers(hour int) bool {
	if s.Hours <= 0 {
		return false
	}
	for i := 0; i < s.Hours; i++ {
		if (s.StartHour+i)%24 == hour {
			return true
		}
	}
	return false
}

// Label renders the shift the way the roster prints it.
func (s Shift) Label() string {
	return fmt.Sprintf("%s %02d:00-%02d:00", s.Name, s.StartHour%24, (s.StartHour+s.Hours)%24)
}

// SplitTags splits a comma separated label field into its labels.
//
// An empty field carries no labels at all, so it has to come back as an empty
// list. Splitting an empty string on a separator yields a single empty piece,
// which would show up as one nameless label.
func SplitTags(tags string) []string {
	trimmed := strings.TrimSpace(tags)
	if trimmed == "" {
		return []string{}
	}
	parts := strings.Split(trimmed, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		out = append(out, part)
	}
	return out
}
