// This file holds the shapes the HTTP layer hands out.
package api

import (
	"shield/internal/brief"
	"shield/internal/model"
	"shield/internal/sweep"
)

// DriveView is the shape the API hands out for one drive.
type DriveView struct {
	ID        string `json:"id"`
	MachineID string `json:"machine_id"`
	ReachID   string `json:"reach_id"`
	// MachineName is what the crew calls the machine.
	MachineName string           `json:"machine_name"`
	ReachName   string           `json:"reach_name"`
	State       model.DriveState `json:"state"`
	// SegmentCode is the lining segment the drive erects.
	SegmentCode string `json:"segment_code"`
	// RingsDone is how many rings the drive has closed.
	RingsDone int `json:"rings_done"`
	// Rings is how many rings the stretch is long.
	Rings int `json:"rings"`
	// Progress is how far the drive has come, in whole percent.
	Progress int `json:"progress"`
	// NextRing is the ring number the drive closes next, zero when it is through.
	NextRing int `json:"next_ring,omitempty"`
	// Tags are the labels the site put on the drive.
	Tags []string `json:"tags"`
	Note string   `json:"note,omitempty"`
}

// driveView builds the view of one drive.
func (s *Server) driveView(one *model.Drive) DriveView {
	view := DriveView{
		ID:          one.ID,
		MachineID:   one.MachineID,
		ReachID:     one.ReachID,
		State:       one.State,
		SegmentCode: one.SegmentCode,
		RingsDone:   one.RingsDone,
		Tags:        model.SplitTags(one.Tags),
		Note:        one.Note,
	}
	if machine, err := s.deps.Store.Machine(one.MachineID); err == nil {
		view.MachineName = machine.Name
	}
	if reach, err := s.deps.Store.Reach(one.ReachID); err == nil {
		view.ReachName = reach.Name
		view.Rings = reach.Rings
		view.Progress = one.Progress(reach.Rings)
		if one.Open() && one.RingsDone < reach.Rings {
			view.NextRing = one.RingsDone + 1
		}
	}
	return view
}

// BriefView is the shape the API hands out for one shift briefing.
type BriefView struct {
	DriveID string `json:"drive_id"`
	// MachineID is the machine the briefing is about.
	MachineID string `json:"machine_id"`
	// MachineName is what the crew calls it.
	MachineName string `json:"machine_name"`
	// ReachID is the stretch the briefing is about.
	ReachID string `json:"reach_id"`
	// ReachName is what the drawing calls it.
	ReachName string `json:"reach_name"`
	// GroundLabel is the label of the ground class of the stretch.
	GroundLabel     string           `json:"ground_label"`
	State           model.DriveState `json:"state"`
	RingsDone       int              `json:"rings_done"`
	RingsLeft       int              `json:"rings_left"`
	Percent         int              `json:"percent"`
	SegmentCode     string           `json:"segment_code"`
	CutterLeftHours int              `json:"cutter_left_hours"`
	CoverM          int              `json:"cover_m"`
	Restricted      bool             `json:"restricted"`
	// Warnings lists what the shift has to watch out for.
	Warnings []string `json:"warnings"`
	// Tags are the labels the site put on the drive.
	Tags []string `json:"tags"`
}

// briefView builds the view of one shift briefing.
func briefView(one brief.Brief) BriefView {
	tags := make([]string, 0, len(one.Tags))
	tags = append(tags, one.Tags...)
	return BriefView{
		DriveID:         one.DriveID,
		MachineID:       one.Machine.ID,
		MachineName:     one.MachineName(),
		ReachID:         one.Reach.ID,
		ReachName:       one.ReachName(),
		GroundLabel:     one.GroundLabel(),
		State:           one.State,
		RingsDone:       one.RingsDone,
		RingsLeft:       one.RingsLeft,
		Percent:         one.Percent(),
		SegmentCode:     one.SegmentCode,
		CutterLeftHours: one.CutterLeft(),
		CoverM:          one.Reach.CoverM,
		Restricted:      one.Restricted,
		Warnings:        one.Warnings(),
		Tags:            tags,
	}
}

// SweepView is the shape the API hands out for one sweep.
type SweepView struct {
	DriveID string `json:"drive_id"`
	// Walked is how many rings the sweep looked at.
	Walked int `json:"walked"`
	// Clean reports whether the sweep found nothing to look at again.
	Clean bool `json:"clean"`
	// Workers is how many rings were looked at at a time.
	Workers int `json:"workers"`
	// Flags lists the rings that need a second look, by ring number.
	Flags []sweep.Flag `json:"flags"`
}

// sweepView builds the view of one sweep.
func sweepView(one sweep.Report) SweepView {
	flags := make([]sweep.Flag, 0, len(one.Flags))
	flags = append(flags, one.Flags...)
	return SweepView{
		DriveID: one.DriveID,
		Walked:  one.Walked,
		Clean:   one.Clean(),
		Workers: one.Workers,
		Flags:   flags,
	}
}
