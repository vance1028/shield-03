package model_test

import (
	"testing"

	"shield/internal/model"
)

func TestGrounds(t *testing.T) {
	grounds := model.Grounds()
	if len(grounds) != 3 {
		t.Fatalf("%d ground class(es), want 3", len(grounds))
	}
	if grounds[0] != model.GroundSoft || grounds[2] != model.GroundRock {
		t.Fatalf("the classes came back as %v", grounds)
	}
	for _, ground := range grounds {
		if !model.KnownGround(ground) {
			t.Errorf("%s is not known", ground)
		}
		if got := model.GroundLabel(ground); got == "" || got == string(ground) {
			t.Errorf("GroundLabel(%s) = %q", ground, got)
		}
	}
	if model.KnownGround("clay") {
		t.Error("an invented ground class counts as known")
	}
	if got := model.GroundLabel("clay"); got != "clay" {
		t.Errorf("GroundLabel of an invented class = %q", got)
	}
}

func TestStages(t *testing.T) {
	stages := model.Stages()
	want := []model.Stage{
		model.StageSurvey, model.StageExcav, model.StageErect,
		model.StageGrout, model.StageMeasure,
	}
	if len(stages) != len(want) {
		t.Fatalf("%d stage(s), want %d", len(stages), len(want))
	}
	for i := range want {
		if stages[i] != want[i] {
			t.Errorf("stage %d = %q, want %q", i, stages[i], want[i])
		}
		if got := model.StageIndex(want[i]); got != i {
			t.Errorf("StageIndex(%q) = %d, want %d", want[i], got, i)
		}
		if !model.KnownStage(want[i]) {
			t.Errorf("%q is not known", want[i])
		}
		if label := model.StageLabel(want[i]); label == "" || label == string(want[i]) {
			t.Errorf("StageLabel(%q) = %q", want[i], label)
		}
	}
	if model.KnownStage("weld") {
		t.Error("an invented stage counts as known")
	}
	if got := model.StageIndex("weld"); got != -1 {
		t.Errorf("StageIndex of an invented stage = %d, want -1", got)
	}
	if got := model.StageLabel("weld"); got != "weld" {
		t.Errorf("StageLabel of an invented stage = %q", got)
	}
}

func TestMachineFits(t *testing.T) {
	machine := model.Machine{
		ID: "TBM-01", DiameterMM: 6400,
		Grounds: []model.Ground{model.GroundSoft, model.GroundMixed},
	}
	if !machine.Fits(model.GroundSoft) || !machine.Fits(model.GroundMixed) {
		t.Error("the machine does not fit what it is fitted for")
	}
	if machine.Fits(model.GroundRock) {
		t.Error("the machine fits rock it is not fitted for")
	}
	if (model.Machine{}).Fits(model.GroundSoft) {
		t.Error("a machine fitted for nothing fits soft ground")
	}
}

func TestMachineCutter(t *testing.T) {
	cases := []struct {
		hours int
		worn  bool
		left  int
	}{
		{0, false, 600},
		{180, false, 420},
		{599, false, 1},
		{600, true, 0},
		{640, true, 0},
		{1200, true, 0},
	}
	for _, tc := range cases {
		machine := model.Machine{CutterHours: tc.hours}
		if got := machine.CutterWorn(); got != tc.worn {
			t.Errorf("%d hour(s): CutterWorn = %v, want %v", tc.hours, got, tc.worn)
		}
		if got := machine.CutterLeft(); got != tc.left {
			t.Errorf("%d hour(s): CutterLeft = %d, want %d", tc.hours, got, tc.left)
		}
	}
}

func TestSegmentRingsLeft(t *testing.T) {
	cases := []struct {
		pieces  int
		perRing int
		want    int
	}{
		{240, 6, 40},
		{132, 6, 22},
		{16, 8, 2},
		{7, 8, 0},
		{0, 6, 0},
		{10, 0, 0},
	}
	for _, tc := range cases {
		segment := model.Segment{Pieces: tc.pieces, PerRing: tc.perRing}
		if got := segment.RingsLeft(); got != tc.want {
			t.Errorf("%d piece(s) of %d per ring: RingsLeft = %d, want %d",
				tc.pieces, tc.perRing, got, tc.want)
		}
	}
}

func TestReachSafeCover(t *testing.T) {
	for _, cover := range []int{0, 1, 5} {
		if (model.Reach{CoverM: cover}).SafeCover() {
			t.Errorf("%d metre(s) of cover counts as safe", cover)
		}
	}
	for _, cover := range []int{6, 8, 26} {
		if !(model.Reach{CoverM: cover}).SafeCover() {
			t.Errorf("%d metre(s) of cover does not count as safe", cover)
		}
	}
}

func TestRingTolerance(t *testing.T) {
	cases := []struct {
		deviation int
		within    bool
	}{
		{0, true}, {9, true}, {-12, true}, {30, true}, {-30, true},
		{31, false}, {-34, false}, {42, false},
	}
	for _, tc := range cases {
		if got := (model.Ring{DeviationMM: tc.deviation}).WithinTolerance(); got != tc.within {
			t.Errorf("%d mm: WithinTolerance = %v, want %v", tc.deviation, got, tc.within)
		}
	}
}

func TestRingClosed(t *testing.T) {
	if !(model.Ring{Stage: model.StageMeasure}).Closed() {
		t.Error("a measured ring does not count as closed")
	}
	for _, stage := range []model.Stage{
		model.StageSurvey, model.StageExcav, model.StageErect, model.StageGrout,
	} {
		if (model.Ring{Stage: stage}).Closed() {
			t.Errorf("a ring at %q counts as closed", stage)
		}
	}
}

func TestDriveOpenAndClone(t *testing.T) {
	one := &model.Drive{ID: "DR-0001", State: model.DriveOpen, RingsDone: 3}
	if !one.Open() {
		t.Error("an open drive does not count as open")
	}
	for _, state := range []model.DriveState{model.DrivePaused, model.DriveClosed} {
		if (&model.Drive{State: state}).Open() {
			t.Errorf("a %s drive counts as open", state)
		}
	}
	var missing *model.Drive
	if missing.Open() {
		t.Error("no drive at all counts as open")
	}
	if missing.Clone() != nil {
		t.Error("cloning no drive gave something")
	}

	clone := one.Clone()
	clone.RingsDone = 99
	if one.RingsDone != 3 {
		t.Errorf("changing the clone moved the original to %d", one.RingsDone)
	}
}

func TestDriveProgress(t *testing.T) {
	cases := []struct {
		done  int
		rings int
		want  int
	}{
		{0, 40, 0},
		{13, 40, 32},
		{5, 24, 20},
		{18, 18, 100},
		{20, 18, 100},
		{3, 0, 0},
		{3, -1, 0},
	}
	for _, tc := range cases {
		one := &model.Drive{RingsDone: tc.done}
		if got := one.Progress(tc.rings); got != tc.want {
			t.Errorf("%d/%d: Progress = %d, want %d", tc.done, tc.rings, got, tc.want)
		}
	}
	var missing *model.Drive
	if got := missing.Progress(10); got != 0 {
		t.Errorf("the progress of no drive = %d", got)
	}
}

func TestShiftCoversAndLabel(t *testing.T) {
	day := model.Shift{ID: "SH-A", Name: "白班", StartHour: 8, Hours: 8, Crew: 18}
	for hour := 8; hour < 16; hour++ {
		if !day.Covers(hour) {
			t.Errorf("the day shift is not on duty at %02d:00", hour)
		}
	}
	for _, hour := range []int{0, 7, 16, 23} {
		if day.Covers(hour) {
			t.Errorf("the day shift is on duty at %02d:00", hour)
		}
	}
	if got := day.Label(); got != "白班 08:00-16:00" {
		t.Errorf("Label = %q", got)
	}

	night := model.Shift{ID: "SH-B", Name: "小夜班", StartHour: 16, Hours: 8}
	if !night.Covers(23) || !night.Covers(16) {
		t.Error("the late shift is not on duty in its own hours")
	}
	if night.Covers(0) {
		t.Error("the late shift is on duty at midnight")
	}
	if got := night.Label(); got != "小夜班 16:00-00:00" {
		t.Errorf("Label = %q", got)
	}

	if (model.Shift{Hours: 0}).Covers(8) {
		t.Error("a shift of no hours is on duty")
	}
}
