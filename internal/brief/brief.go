// Package brief puts together the shift briefing of one drive.
//
// A briefing embeds the machine and the stretch it talks about, so the promoted
// methods of both can be read straight off it. An embedded pointer that is nil
// still satisfies the struct, but calling a promoted method through it panics,
// so a briefing is only ever handed out once both parts were really found.
package brief

import (
	"fmt"
	"strings"

	"shield/internal/errs"
	"shield/internal/model"
	"shield/internal/store"
)

// Service builds the briefings.
type Service struct {
	store *store.Store
}

// New builds a briefing service.
func New(st *store.Store) *Service {
	return &Service{store: st}
}

// Brief is the shift briefing of one drive.
//
// The machine and the stretch are embedded, so Fits, CutterWorn, CutterLeft and
// SafeCover read straight off the briefing.
type Brief struct {
	*model.Machine
	*model.Reach

	// DriveID is the drive the briefing is about.
	DriveID string `json:"drive_id"`
	// State is where the drive stands.
	State model.DriveState `json:"state"`
	// RingsDone is how many rings the drive has closed.
	RingsDone int `json:"rings_done"`
	// RingsLeft is how many rings of the stretch are still to go.
	RingsLeft int `json:"rings_left"`
	// SegmentCode is the lining segment the drive erects.
	SegmentCode string `json:"segment_code"`
	// Tags are the labels the site put on the drive.
	Tags []string `json:"tags"`
}

// MachineName returns the name of the machine the briefing is about.
func (b Brief) MachineName() string {
	return b.Machine.Name
}

// ReachName returns the name of the stretch the briefing is about.
func (b Brief) ReachName() string {
	return b.Reach.Name
}

// GroundLabel returns the label of the ground class of the stretch.
func (b Brief) GroundLabel() string {
	return model.GroundLabel(b.Reach.Ground)
}

// Warnings lists what the shift has to watch out for.
//
// Every check below reads a promoted method of one of the two embedded parts.
func (b Brief) Warnings() []string {
	out := make([]string, 0, 4)
	if b.CutterWorn() {
		out = append(out, fmt.Sprintf("刀盘已超寿命 %d 小时", b.CutterHours-model.CutterLife))
	} else if b.CutterLeft() <= 100 {
		out = append(out, fmt.Sprintf("刀盘剩余 %d 小时", b.CutterLeft()))
	}
	if !b.SafeCover() {
		out = append(out, fmt.Sprintf("覆土仅 %d 米", b.Reach.CoverM))
	}
	if b.Restricted {
		out = append(out, "穿越受限区段")
	}
	if !b.Fits(b.Reach.Ground) {
		out = append(out, fmt.Sprintf("机型不适配%s", b.GroundLabel()))
	}
	return out
}

// Text renders the briefing the way the shift reads it.
func (b Brief) Text() string {
	lines := []string{
		fmt.Sprintf("# %s  %s  %s  %s", b.DriveID, b.MachineName(), b.ReachName(), b.GroundLabel()),
		fmt.Sprintf("环 %d/%d  进度 %d%%  管片 %s  刀盘剩余 %d 小时",
			b.RingsDone, b.Reach.Rings, b.Percent(), b.SegmentCode, b.CutterLeft()),
	}
	if warnings := b.Warnings(); len(warnings) > 0 {
		lines = append(lines, "注意："+strings.Join(warnings, "；"))
	}
	if len(b.Tags) > 0 {
		lines = append(lines, "标签："+strings.Join(b.Tags, "/"))
	}
	return strings.Join(lines, "\n") + "\n"
}

// Percent returns how far the drive has come through its stretch.
func (b Brief) Percent() int {
	if b.Reach.Rings <= 0 {
		return 0
	}
	if b.RingsDone >= b.Reach.Rings {
		return 100
	}
	return b.RingsDone * 100 / b.Reach.Rings
}

// Of builds the briefing of one drive.
//
// Both embedded parts are looked up before the briefing is built and a failed
// lookup is handed back to the caller, so the briefing never carries a nil part
// whose promoted methods would panic when the shift reads them.
func (s *Service) Of(driveID string) (Brief, error) {
	drive, err := s.store.Drive(driveID)
	if err != nil {
		return Brief{}, err
	}

	machine, err := s.store.Machine(drive.MachineID)
	if err != nil {
		return Brief{}, errs.Wrap(errs.CodeMachineNotFound, err,
			"brief %s: machine %s", driveID, drive.MachineID)
	}
	reach, err := s.store.Reach(drive.ReachID)
	if err != nil {
		return Brief{}, errs.Wrap(errs.CodeBadRequest, err,
			"brief %s: reach %s", driveID, drive.ReachID)
	}

	left := reach.Rings - drive.RingsDone
	if left < 0 {
		left = 0
	}
	return Brief{
		Machine:     &machine,
		Reach:       &reach,
		DriveID:     drive.ID,
		State:       drive.State,
		RingsDone:   drive.RingsDone,
		RingsLeft:   left,
		SegmentCode: drive.SegmentCode,
		Tags:        model.SplitTags(drive.Tags),
	}, nil
}

// All builds the briefing of every drive, sorted by drive identifier.
//
// A drive whose machine or stretch cannot be found is left out rather than
// briefed with a missing part.
func (s *Service) All() []Brief {
	drives := s.store.ListDrives(store.DriveFilter{})
	out := make([]Brief, 0, len(drives))
	for _, drive := range drives {
		one, err := s.Of(drive.ID)
		if err != nil {
			continue
		}
		out = append(out, one)
	}
	return out
}
