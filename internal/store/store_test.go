package store_test

import (
	"errors"
	"testing"

	"shield/internal/errs"
	"shield/internal/model"
	"shield/internal/seed"
	"shield/internal/store"
)

// newStore loads the demo data set.
func newStore(t *testing.T) *store.Store {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	return st
}

func TestEmptyStoreFindsNothing(t *testing.T) {
	st := store.New()

	if _, err := st.Machine("TBM-01"); !errors.Is(err, errs.MachineNotFound) {
		t.Errorf("Machine on an empty store returned %v", err)
	}
	if _, err := st.Drive("DR-0001"); !errors.Is(err, errs.DriveNotFound) {
		t.Errorf("Drive on an empty store returned %v", err)
	}
	if _, err := st.Segment("SG-64A"); !errors.Is(err, errs.SegmentNotFound) {
		t.Errorf("Segment on an empty store returned %v", err)
	}
	if _, err := st.Reach("RC-01"); err == nil {
		t.Error("Reach on an empty store went through")
	}
	if _, err := st.Ring("DR-0001", 1); !errors.Is(err, errs.RingNotFound) {
		t.Errorf("Ring on an empty store returned %v", err)
	}
	if got := len(st.ListMachines()); got != 0 {
		t.Errorf("an empty store lists %d machine(s)", got)
	}
	if got := len(st.Rings("")); got != 0 {
		t.Errorf("an empty store holds %d ring(s)", got)
	}
}

func TestPutMachineRefusals(t *testing.T) {
	st := store.New()

	cases := []struct {
		name    string
		machine model.Machine
	}{
		{"no identifier", model.Machine{DiameterMM: 6400}},
		{"no diameter", model.Machine{ID: "TBM-01"}},
		{"negative diameter", model.Machine{ID: "TBM-01", DiameterMM: -1}},
		{"unknown ground", model.Machine{ID: "TBM-01", DiameterMM: 6400,
			Grounds: []model.Ground{"clay"}}},
	}
	for _, tc := range cases {
		if err := st.PutMachine(tc.machine); !errors.Is(err, errs.BadRequest) {
			t.Errorf("%s: PutMachine returned %v", tc.name, err)
		}
	}
}

func TestMachineHandsBackACopy(t *testing.T) {
	st := newStore(t)

	first, err := st.Machine("TBM-01")
	if err != nil {
		t.Fatalf("Machine returned %v", err)
	}
	first.Grounds[0] = "clay"
	first.CutterHours = 9999

	again, err := st.Machine("TBM-01")
	if err != nil {
		t.Fatalf("Machine returned %v", err)
	}
	if again.Grounds[0] != model.GroundSoft {
		t.Errorf("the stored machine is now fitted for %q", again.Grounds[0])
	}
	if again.CutterHours != 180 {
		t.Errorf("the stored machine has run %d hour(s)", again.CutterHours)
	}
}

func TestListMachinesIsSortedAndCopied(t *testing.T) {
	st := newStore(t)

	machines := st.ListMachines()
	if len(machines) != 4 {
		t.Fatalf("%d machine(s), want 4", len(machines))
	}
	for i := 1; i < len(machines); i++ {
		if machines[i-1].ID >= machines[i].ID {
			t.Fatalf("the machines came back as %s then %s", machines[i-1].ID, machines[i].ID)
		}
	}
	machines[0].Grounds[0] = "clay"
	if again := st.ListMachines(); again[0].Grounds[0] != model.GroundSoft {
		t.Errorf("the stored machine is now fitted for %q", again[0].Grounds[0])
	}
}

func TestAddCutterHours(t *testing.T) {
	st := newStore(t)

	if err := st.AddCutterHours("TBM-01", 20); err != nil {
		t.Fatalf("AddCutterHours returned %v", err)
	}
	machine, err := st.Machine("TBM-01")
	if err != nil {
		t.Fatalf("Machine returned %v", err)
	}
	if machine.CutterHours != 200 {
		t.Errorf("the cutter head has run %d hour(s), want 200", machine.CutterHours)
	}

	if err := st.AddCutterHours("TBM-01", -1); !errors.Is(err, errs.BadRequest) {
		t.Errorf("booking negative hours returned %v", err)
	}
	if err := st.AddCutterHours("TBM-99", 5); !errors.Is(err, errs.MachineNotFound) {
		t.Errorf("booking hours onto a machine that does not exist returned %v", err)
	}
}

func TestTakePieces(t *testing.T) {
	st := newStore(t)

	before, err := st.Segment("SG-64A")
	if err != nil {
		t.Fatalf("Segment returned %v", err)
	}
	if before.Pieces != 132 {
		t.Fatalf("the yard holds %d piece(s) of SG-64A, want 132", before.Pieces)
	}

	if err := st.TakePieces("SG-64A", 12); err != nil {
		t.Fatalf("TakePieces returned %v", err)
	}
	after, _ := st.Segment("SG-64A")
	if after.Pieces != 120 {
		t.Errorf("the yard holds %d piece(s), want 120", after.Pieces)
	}

	if err := st.TakePieces("SG-64A", 999); !errors.Is(err, errs.SegmentShort) {
		t.Errorf("taking more than the yard holds returned %v", err)
	}
	if err := st.TakePieces("SG-64A", -1); !errors.Is(err, errs.BadRequest) {
		t.Errorf("taking a negative count returned %v", err)
	}
	if err := st.TakePieces("SG-99", 1); !errors.Is(err, errs.SegmentNotFound) {
		t.Errorf("taking from a segment that does not exist returned %v", err)
	}
	if err := st.TakePieces("SG-64A", 120); err != nil {
		t.Errorf("taking exactly what is left returned %v", err)
	}
}

func TestListReachesFiltered(t *testing.T) {
	st := newStore(t)

	cases := []struct {
		filter store.ReachFilter
		want   int
	}{
		{store.ReachFilter{}, 5},
		{store.ReachFilter{Ground: model.GroundSoft}, 2},
		{store.ReachFilter{Ground: model.GroundMixed}, 2},
		{store.ReachFilter{Ground: model.GroundRock}, 1},
		{store.ReachFilter{Restricted: "true"}, 2},
		{store.ReachFilter{Restricted: "false"}, 3},
		{store.ReachFilter{Ground: model.GroundMixed, Restricted: "true"}, 1},
		{store.ReachFilter{Ground: "clay"}, 0},
	}
	for _, tc := range cases {
		if got := len(st.ListReaches(tc.filter)); got != tc.want {
			t.Errorf("%+v listed %d stretch(es), want %d", tc.filter, got, tc.want)
		}
	}
}

func TestPutReachRefusals(t *testing.T) {
	st := store.New()

	cases := []struct {
		name  string
		reach model.Reach
	}{
		{"no identifier", model.Reach{Ground: model.GroundSoft, Rings: 10}},
		{"unknown ground", model.Reach{ID: "RC-01", Ground: "clay", Rings: 10}},
		{"no rings", model.Reach{ID: "RC-01", Ground: model.GroundSoft}},
		{"negative rings", model.Reach{ID: "RC-01", Ground: model.GroundSoft, Rings: -3}},
	}
	for _, tc := range cases {
		if err := st.PutReach(tc.reach); !errors.Is(err, errs.BadRequest) {
			t.Errorf("%s: PutReach returned %v", tc.name, err)
		}
	}
}

func TestPutShiftRefusals(t *testing.T) {
	st := store.New()

	cases := []struct {
		name  string
		shift model.Shift
	}{
		{"no identifier", model.Shift{StartHour: 8, Hours: 8}},
		{"no hours", model.Shift{ID: "SH-A", StartHour: 8}},
		{"too many hours", model.Shift{ID: "SH-A", StartHour: 8, Hours: 25}},
		{"start too late", model.Shift{ID: "SH-A", StartHour: 24, Hours: 8}},
		{"start too early", model.Shift{ID: "SH-A", StartHour: -1, Hours: 8}},
	}
	for _, tc := range cases {
		if err := st.PutShift(tc.shift); !errors.Is(err, errs.BadRequest) {
			t.Errorf("%s: PutShift returned %v", tc.name, err)
		}
	}
}

func TestListShiftsIsSortedByStart(t *testing.T) {
	st := newStore(t)

	shifts := st.ListShifts()
	if len(shifts) != 3 {
		t.Fatalf("%d shift(s), want 3", len(shifts))
	}
	if shifts[0].ID != "SH-C" || shifts[1].ID != "SH-A" || shifts[2].ID != "SH-B" {
		t.Errorf("the shifts came back as %s, %s, %s", shifts[0].ID, shifts[1].ID, shifts[2].ID)
	}
}

func TestNextDriveID(t *testing.T) {
	st := store.New()

	want := []string{"DR-0001", "DR-0002", "DR-0003", "DR-0004"}
	for _, id := range want {
		if got := st.NextDriveID(); got != id {
			t.Fatalf("NextDriveID = %q, want %q", got, id)
		}
	}

	loaded := newStore(t)
	if got := loaded.NextDriveID(); got != "DR-0004" {
		t.Errorf("after the demo data set NextDriveID = %q, want DR-0004", got)
	}
}

func TestPutAndGetDrive(t *testing.T) {
	st := newStore(t)

	if err := st.PutDrive(nil); !errors.Is(err, errs.BadRequest) {
		t.Errorf("writing no drive returned %v", err)
	}
	if err := st.PutDrive(&model.Drive{}); !errors.Is(err, errs.BadRequest) {
		t.Errorf("writing a drive with no identifier returned %v", err)
	}

	one, err := st.Drive(seed.OpenDriveID)
	if err != nil {
		t.Fatalf("Drive returned %v", err)
	}
	one.RingsDone = 999
	again, _ := st.Drive(seed.OpenDriveID)
	if again.RingsDone != 13 {
		t.Errorf("the stored drive has closed %d ring(s)", again.RingsDone)
	}
}

func TestListDrivesFiltered(t *testing.T) {
	st := newStore(t)

	cases := []struct {
		filter store.DriveFilter
		want   int
	}{
		{store.DriveFilter{}, 3},
		{store.DriveFilter{State: model.DriveOpen}, 1},
		{store.DriveFilter{State: model.DrivePaused}, 1},
		{store.DriveFilter{State: model.DriveClosed}, 1},
		{store.DriveFilter{MachineID: "TBM-01"}, 1},
		{store.DriveFilter{MachineID: "TBM-04"}, 0},
		{store.DriveFilter{ReachID: "RC-02"}, 1},
		{store.DriveFilter{ReachID: "RC-05"}, 0},
		{store.DriveFilter{MachineID: "TBM-01", State: model.DriveClosed}, 0},
	}
	for _, tc := range cases {
		if got := len(st.ListDrives(tc.filter)); got != tc.want {
			t.Errorf("%+v listed %d drive(s), want %d", tc.filter, got, tc.want)
		}
	}

	drives := st.ListDrives(store.DriveFilter{})
	for i := 1; i < len(drives); i++ {
		if drives[i-1].ID >= drives[i].ID {
			t.Fatalf("the drives came back as %s then %s", drives[i-1].ID, drives[i].ID)
		}
	}
}

func TestRingsAndRing(t *testing.T) {
	st := newStore(t)

	if got := len(st.Rings("")); got != 36 {
		t.Errorf("the record holds %d ring(s), want 36", got)
	}
	cases := map[string]int{
		seed.OpenDriveID:   13,
		seed.ClosedDriveID: 18,
		seed.PausedDriveID: 5,
		"DR-9999":          0,
	}
	for driveID, want := range cases {
		if got := len(st.Rings(driveID)); got != want {
			t.Errorf("%s holds %d ring(s), want %d", driveID, got, want)
		}
	}

	ring, err := st.Ring(seed.OpenDriveID, 3)
	if err != nil {
		t.Fatalf("Ring returned %v", err)
	}
	if ring.DeviationMM != 15 || ring.GroutLitres != 3200 || ring.Minutes != 130 {
		t.Errorf("ring 3 = %+v", ring)
	}
	if _, err := st.Ring(seed.OpenDriveID, 99); !errors.Is(err, errs.RingNotFound) {
		t.Errorf("a ring that does not exist returned %v", err)
	}
}

func TestRingsAreInTheOrderTheyWereClosed(t *testing.T) {
	st := newStore(t)

	rings := st.Rings(seed.OpenDriveID)
	for i, ring := range rings {
		if ring.Number != i+1 {
			t.Fatalf("ring %d of the listing is number %d", i, ring.Number)
		}
	}
}
