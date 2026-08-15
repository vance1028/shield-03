package seed_test

import (
	"testing"

	"shield/internal/model"
	"shield/internal/seed"
	"shield/internal/store"
)

func TestLoadIsRepeatableOnAFreshStore(t *testing.T) {
	for round := 0; round < 3; round++ {
		st := store.New()
		if err := seed.Load(st); err != nil {
			t.Fatalf("round %d: Load returned %v", round, err)
		}
		if got := len(st.Rings("")); got != 36 {
			t.Fatalf("round %d loaded %d ring(s), want 36", round, got)
		}
	}
}

func TestLoadRefusesAStoreThatAlreadyHandedOutIdentifiers(t *testing.T) {
	st := store.New()
	st.NextDriveID()

	if err := seed.Load(st); err == nil {
		t.Fatal("the demo data set loaded onto a store that already handed out an identifier")
	}
}

func TestMachinesOfTheDataSet(t *testing.T) {
	machines := seed.Machines()
	if len(machines) != 4 {
		t.Fatalf("%d machine(s), want 4", len(machines))
	}

	idle, worn := 0, 0
	for _, machine := range machines {
		if machine.ID == "" || machine.Name == "" {
			t.Errorf("a machine came without an identifier or a name: %+v", machine)
		}
		if machine.DiameterMM <= 0 {
			t.Errorf("%s bores %d mm", machine.ID, machine.DiameterMM)
		}
		if len(machine.Grounds) == 0 {
			t.Errorf("%s is fitted for nothing", machine.ID)
		}
		for _, ground := range machine.Grounds {
			if !model.KnownGround(ground) {
				t.Errorf("%s is fitted for the unknown ground %q", machine.ID, ground)
			}
		}
		if machine.Idle {
			idle++
			if machine.ID != seed.IdleMachineID {
				t.Errorf("%s is out of service", machine.ID)
			}
		}
		if machine.CutterWorn() {
			worn++
			if machine.ID != seed.WornMachineID {
				t.Errorf("the cutter head of %s is past its life", machine.ID)
			}
		}
	}
	if idle != 1 {
		t.Errorf("%d machine(s) are out of service, want 1", idle)
	}
	if worn != 1 {
		t.Errorf("%d cutter head(s) are past their life, want 1", worn)
	}
}

func TestSegmentsOfTheDataSet(t *testing.T) {
	segments := seed.Segments()
	if len(segments) != 4 {
		t.Fatalf("%d segment(s), want 4", len(segments))
	}
	total := 0
	for _, segment := range segments {
		if segment.Code == "" || segment.Name == "" {
			t.Errorf("a segment came without a code or a name: %+v", segment)
		}
		if segment.PerRing <= 0 {
			t.Errorf("%s makes %d piece(s) per ring", segment.Code, segment.PerRing)
		}
		if segment.TonsPerPiece <= 0 {
			t.Errorf("%s weighs %d ton(s) per piece", segment.Code, segment.TonsPerPiece)
		}
		total += segment.Pieces
	}
	if total != 556 {
		t.Errorf("the yard starts with %d piece(s), want 556", total)
	}
}

func TestReachesOfTheDataSet(t *testing.T) {
	reaches := seed.Reaches()
	if len(reaches) != 5 {
		t.Fatalf("%d stretch(es), want 5", len(reaches))
	}
	rings, restricted := 0, 0
	for _, reach := range reaches {
		if reach.ID == "" || reach.Name == "" {
			t.Errorf("a stretch came without an identifier or a name: %+v", reach)
		}
		if !model.KnownGround(reach.Ground) {
			t.Errorf("%s runs through the unknown ground %q", reach.ID, reach.Ground)
		}
		if reach.Rings <= 0 {
			t.Errorf("%s is %d ring(s) long", reach.ID, reach.Rings)
		}
		if !reach.SafeCover() {
			t.Errorf("%s keeps only %d metre(s) of cover", reach.ID, reach.CoverM)
		}
		rings += reach.Rings
		if reach.Restricted {
			restricted++
		}
	}
	if rings != 124 {
		t.Errorf("the alignment is %d ring(s) long, want 124", rings)
	}
	if restricted != 2 {
		t.Errorf("%d stretch(es) are restricted, want 2", restricted)
	}
}

func TestShiftsOfTheDataSet(t *testing.T) {
	shifts := seed.Shifts()
	if len(shifts) != 3 {
		t.Fatalf("%d shift(s), want 3", len(shifts))
	}
	crew, hours := 0, 0
	for _, shift := range shifts {
		crew += shift.Crew
		hours += shift.Hours
	}
	if crew != 45 {
		t.Errorf("the roster carries %d people, want 45", crew)
	}
	if hours != 24 {
		t.Errorf("the shifts cover %d hour(s), want 24", hours)
	}

	// Every hour of the day is covered by exactly one shift.
	for hour := 0; hour < 24; hour++ {
		on := 0
		for _, shift := range shifts {
			if shift.Covers(hour) {
				on++
			}
		}
		if on != 1 {
			t.Errorf("%d shift(s) are on duty at %02d:00, want 1", on, hour)
		}
	}
}

func TestLoadedDrivesAndRings(t *testing.T) {
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("Load returned %v", err)
	}

	cases := []struct {
		id      string
		state   model.DriveState
		rings   int
		reachID string
	}{
		{seed.OpenDriveID, model.DriveOpen, 13, "RC-02"},
		{seed.ClosedDriveID, model.DriveClosed, 18, "RC-04"},
		{seed.PausedDriveID, model.DrivePaused, 5, "RC-01"},
	}
	for _, tc := range cases {
		one, err := st.Drive(tc.id)
		if err != nil {
			t.Fatalf("Drive(%s) returned %v", tc.id, err)
		}
		if one.State != tc.state || one.RingsDone != tc.rings || one.ReachID != tc.reachID {
			t.Errorf("%s = %+v", tc.id, one)
		}
		if got := len(st.Rings(tc.id)); got != tc.rings {
			t.Errorf("%s holds %d ring(s), want %d", tc.id, got, tc.rings)
		}
		for _, ring := range st.Rings(tc.id) {
			if !ring.Closed() {
				t.Errorf("%s ring %d stopped at %q", tc.id, ring.Number, ring.Stage)
			}
			if ring.GroutLitres <= 0 || ring.Minutes <= 0 || ring.Pieces <= 0 {
				t.Errorf("%s ring %d = %+v", tc.id, ring.Number, ring)
			}
		}
	}
}

func TestLoadedRingsSwingAcrossTheDesignLine(t *testing.T) {
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("Load returned %v", err)
	}

	for _, driveID := range []string{seed.OpenDriveID, seed.ClosedDriveID, seed.PausedDriveID} {
		left, right := 0, 0
		for _, ring := range st.Rings(driveID) {
			if ring.DeviationMM < 0 {
				left++
			}
			if ring.DeviationMM > 0 {
				right++
			}
		}
		if left == 0 || right == 0 {
			t.Errorf("%s has %d ring(s) left of the line and %d right of it", driveID, left, right)
		}
	}
}

func TestLoadedYardWasDrawnDown(t *testing.T) {
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("Load returned %v", err)
	}

	cases := map[string]int{
		"SG-64A": 132,
		"SG-64B": 60,
		"SG-86A": 96,
		"SG-86B": 16,
	}
	for code, want := range cases {
		segment, err := st.Segment(code)
		if err != nil {
			t.Fatalf("Segment(%s) returned %v", code, err)
		}
		if segment.Pieces != want {
			t.Errorf("the yard holds %d piece(s) of %s, want %d", segment.Pieces, code, want)
		}
	}
}
