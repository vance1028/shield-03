package brief_test

import (
	"errors"
	"testing"

	"shield/internal/brief"
	"shield/internal/errs"
	"shield/internal/model"
	"shield/internal/seed"
	"shield/internal/store"
)

// A briefing embeds the machine and the stretch it talks about, so the promoted
// methods of both read straight off it. An embedded pointer that was left nil
// still satisfies the struct and still compiles, but the first promoted method
// call through it brings the process down. A briefing is therefore only ever
// handed out once both parts were really found; a drive that points at something
// that is not there has to come back as a failure.

// newBrief builds a briefing service on the demo data set.
func newBrief(t *testing.T) (*brief.Service, *store.Store) {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	return brief.New(st), st
}

// danglingDrive writes a drive whose machine or stretch is not on the books.
func danglingDrive(t *testing.T, st *store.Store, id, machineID, reachID string) {
	t.Helper()
	if err := st.PutDrive(&model.Drive{
		ID:          id,
		MachineID:   machineID,
		ReachID:     reachID,
		State:       model.DriveOpen,
		SegmentCode: "SG-64A",
		RingsDone:   2,
	}); err != nil {
		t.Fatalf("write the drive %s: %v", id, err)
	}
}

func TestBriefPartsRefuseAMissingMachine(t *testing.T) {
	service, st := newBrief(t)
	danglingDrive(t, st, "DR-9001", "TBM-99", "RC-01")

	one, err := service.Of("DR-9001")
	if err == nil {
		t.Fatalf("a briefing was handed out for a drive whose machine is missing: %+v", one)
	}
	if !errors.Is(err, errs.MachineNotFound) {
		t.Errorf("the failure = %v, want a missing machine", err)
	}
	if one.Machine != nil {
		t.Error("the refused briefing still carries a machine")
	}
	if one.Reach != nil {
		t.Error("the refused briefing still carries a stretch")
	}
}

func TestBriefPartsRefuseAMissingReach(t *testing.T) {
	service, st := newBrief(t)
	danglingDrive(t, st, "DR-9002", "TBM-01", "RC-99")

	one, err := service.Of("DR-9002")
	if err == nil {
		t.Fatalf("a briefing was handed out for a drive whose stretch is missing: %+v", one)
	}
	if errs.CodeOf(err) == "" {
		t.Errorf("the failure %v carries no code", err)
	}
	if one.Reach != nil {
		t.Error("the refused briefing still carries a stretch")
	}
}

func TestBriefPartsRefuseAMissingDrive(t *testing.T) {
	service, _ := newBrief(t)

	if _, err := service.Of("DR-9999"); !errors.Is(err, errs.DriveNotFound) {
		t.Errorf("the briefing of a drive that does not exist reported %v", err)
	}
}

func TestBriefPartsAreBothThereWhenOneIsHandedOut(t *testing.T) {
	service, _ := newBrief(t)

	for _, driveID := range []string{seed.OpenDriveID, seed.ClosedDriveID, seed.PausedDriveID} {
		one, err := service.Of(driveID)
		if err != nil {
			t.Fatalf("the briefing of %s returned %v", driveID, err)
		}
		if one.Machine == nil {
			t.Fatalf("the briefing of %s carries no machine", driveID)
		}
		if one.Reach == nil {
			t.Fatalf("the briefing of %s carries no stretch", driveID)
		}
	}
}

func TestBriefPartsCanBeReadThroughThePromotedMethods(t *testing.T) {
	service, _ := newBrief(t)

	one, err := service.Of(seed.OpenDriveID)
	if err != nil {
		t.Fatalf("the briefing returned %v", err)
	}
	// Every one of these reads a promoted method of one of the two embedded parts.
	if got := one.MachineName(); got != "开路先锋" {
		t.Errorf("MachineName = %q", got)
	}
	if got := one.ReachName(); got != "过江段" {
		t.Errorf("ReachName = %q", got)
	}
	if got := one.GroundLabel(); got != "软土" {
		t.Errorf("GroundLabel = %q", got)
	}
	if got := one.CutterLeft(); got != 420 {
		t.Errorf("CutterLeft = %d, want 420", got)
	}
	if one.CutterWorn() {
		t.Error("the machine of the open drive counts as worn")
	}
	if !one.SafeCover() {
		t.Error("the stretch of the open drive counts as short of cover")
	}
	if !one.Fits(model.GroundSoft) {
		t.Error("the machine of the open drive does not count as fitted for soft ground")
	}
	if got := one.Percent(); got != 32 {
		t.Errorf("Percent = %d, want 32", got)
	}
	if got := one.RingsLeft; got != 27 {
		t.Errorf("RingsLeft = %d, want 27", got)
	}
}

func TestBriefPartsCarryTheWarnings(t *testing.T) {
	service, _ := newBrief(t)

	cases := []struct {
		driveID string
		want    []string
	}{
		{seed.OpenDriveID, []string{"穿越受限区段"}},
		{seed.ClosedDriveID, []string{"刀盘已超寿命 40 小时"}},
		{seed.PausedDriveID, []string{}},
	}
	for _, tc := range cases {
		one, err := service.Of(tc.driveID)
		if err != nil {
			t.Fatalf("the briefing of %s returned %v", tc.driveID, err)
		}
		got := one.Warnings()
		if len(got) != len(tc.want) {
			t.Errorf("%s has %d warning(s) %q, want %d %q",
				tc.driveID, len(got), got, len(tc.want), tc.want)
			continue
		}
		for i := range tc.want {
			if got[i] != tc.want[i] {
				t.Errorf("%s warning %d = %q, want %q", tc.driveID, i, got[i], tc.want[i])
			}
		}
	}
}

func TestBriefPartsRenderTheText(t *testing.T) {
	service, _ := newBrief(t)

	one, err := service.Of(seed.OpenDriveID)
	if err != nil {
		t.Fatalf("the briefing returned %v", err)
	}
	text := one.Text()
	for _, want := range []string{
		"DR-0001", "开路先锋", "过江段", "软土",
		"环 13/40", "进度 32%", "SG-64A", "刀盘剩余 420 小时",
		"穿越受限区段", "过江/夜间限速/重点监测",
	} {
		if !contains(text, want) {
			t.Errorf("the briefing text does not carry %q:\n%s", want, text)
		}
	}
}

func TestBriefPartsOfEveryDriveOnTheBooks(t *testing.T) {
	service, st := newBrief(t)

	all := service.All()
	if len(all) != 3 {
		t.Fatalf("%d briefing(s) were handed out, want 3", len(all))
	}
	for _, one := range all {
		if one.Machine == nil || one.Reach == nil {
			t.Fatalf("the briefing of %s carries a missing part", one.DriveID)
		}
		// Reading through the promoted methods must not bring the process down.
		_ = one.Warnings()
		_ = one.Text()
	}

	// A drive that points at something that is not there is left out rather than
	// briefed with a missing part.
	danglingDrive(t, st, "DR-9003", "TBM-99", "RC-99")
	again := service.All()
	if len(again) != 3 {
		t.Fatalf("%d briefing(s) were handed out after a dangling drive was added, want 3", len(again))
	}
	for _, one := range again {
		if one.DriveID == "DR-9003" {
			t.Error("the dangling drive was briefed")
		}
		_ = one.Warnings()
	}
}

func TestBriefPartsSurviveEveryReaderOfADanglingDrive(t *testing.T) {
	service, st := newBrief(t)

	cases := []struct{ id, machineID, reachID string }{
		{"DR-9004", "TBM-99", "RC-01"},
		{"DR-9005", "TBM-01", "RC-99"},
		{"DR-9006", "TBM-99", "RC-99"},
		{"DR-9007", "", ""},
	}
	for _, tc := range cases {
		danglingDrive(t, st, tc.id, tc.machineID, tc.reachID)
		one, err := service.Of(tc.id)
		if err == nil {
			t.Errorf("%s was briefed with machine %q and reach %q", tc.id, tc.machineID, tc.reachID)
			continue
		}
		if one.Machine != nil && one.Reach != nil {
			t.Errorf("%s came back with both parts even though it was refused", tc.id)
		}
	}

	// The whole listing still has to be readable end to end.
	for _, one := range service.All() {
		_ = one.Warnings()
		_ = one.Text()
		_ = one.MachineName()
		_ = one.ReachName()
	}
}

// contains reports whether text holds want.
func contains(text, want string) bool {
	return len(want) == 0 || indexOf(text, want) >= 0
}

// indexOf returns the position of want in text, or -1.
func indexOf(text, want string) int {
	for i := 0; i+len(want) <= len(text); i++ {
		if text[i:i+len(want)] == want {
			return i
		}
	}
	return -1
}
