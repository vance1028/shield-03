package drive_test

import (
	"errors"
	"testing"

	"shield/internal/drive"
	"shield/internal/errs"
	"shield/internal/model"
	"shield/internal/seed"
	"shield/internal/store"
)

// newDrive builds a drive service on the demo data set.
func newDrive(t *testing.T) (*drive.Service, *store.Store) {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	return drive.New(st), st
}

func TestOpenADrive(t *testing.T) {
	service, st := newDrive(t)

	one, err := service.Open("TBM-02", "RC-01")
	if err != nil {
		t.Fatalf("Open returned %v", err)
	}
	if one.ID != "DR-0004" {
		t.Errorf("the new drive is %s, want DR-0004", one.ID)
	}
	if one.State != model.DriveOpen || one.RingsDone != 0 {
		t.Errorf("the new drive = %+v", one)
	}
	if one.SegmentCode != "SG-64A" {
		t.Errorf("the new drive erects %q, want SG-64A", one.SegmentCode)
	}
	if _, err := st.Drive(one.ID); err != nil {
		t.Errorf("the new drive was not written: %v", err)
	}
}

func TestOpenRefusals(t *testing.T) {
	service, _ := newDrive(t)

	cases := []struct {
		name      string
		machineID string
		reachID   string
		code      errs.Code
	}{
		{"a machine that does not exist", "TBM-99", "RC-01", errs.CodeMachineNotFound},
		{"a machine out of service", seed.IdleMachineID, "RC-01", errs.CodeMachineIdle},
		{"a machine with a worn cutter head", seed.WornMachineID, "RC-04", errs.CodeCutterWorn},
		{"a stretch that does not exist", "TBM-02", "RC-99", errs.CodeBadRequest},
		{"ground the machine is not fitted for", "TBM-02", "RC-04", errs.CodeGroundUnsafe},
		{"a machine that is already boring", "TBM-01", "RC-01", errs.CodeDriveOpen},
	}
	for _, tc := range cases {
		_, err := service.Open(tc.machineID, tc.reachID)
		if err == nil {
			t.Errorf("%s went through", tc.name)
			continue
		}
		if got := errs.CodeOf(err); got != tc.code {
			t.Errorf("%s reported %q, want %q", tc.name, got, tc.code)
		}
	}
}

func TestOpenRefusesAStretchWithTooLittleCover(t *testing.T) {
	service, st := newDrive(t)

	if err := st.PutReach(model.Reach{
		ID: "RC-90", Name: "浅埋段", Ground: model.GroundSoft, Rings: 8, CoverM: 3,
	}); err != nil {
		t.Fatalf("write the stretch: %v", err)
	}
	if _, err := service.Open("TBM-02", "RC-90"); !errors.Is(err, errs.GroundUnsafe) {
		t.Errorf("boring a stretch with three metres of cover reported %v", err)
	}
}

func TestGroutFor(t *testing.T) {
	cases := []struct {
		ground   model.Ground
		diameter int
		want     int
	}{
		{model.GroundSoft, 6400, 3200},
		{model.GroundMixed, 6400, 2560},
		{model.GroundRock, 6400, 1920},
		{model.GroundRock, 8600, 2580},
		{"clay", 6400, 0},
	}
	for _, tc := range cases {
		if got := drive.GroutFor(tc.ground, tc.diameter); got != tc.want {
			t.Errorf("GroutFor(%s, %d) = %d, want %d", tc.ground, tc.diameter, got, tc.want)
		}
	}
}

func TestMinutesFor(t *testing.T) {
	cases := []struct {
		ground     model.Ground
		restricted bool
		want       int
	}{
		{model.GroundSoft, false, 90},
		{model.GroundSoft, true, 130},
		{model.GroundMixed, false, 120},
		{model.GroundMixed, true, 160},
		{model.GroundRock, false, 170},
		{model.GroundRock, true, 210},
		{"clay", false, 0},
		{"clay", true, 0},
	}
	for _, tc := range cases {
		if got := drive.MinutesFor(tc.ground, tc.restricted); got != tc.want {
			t.Errorf("MinutesFor(%s, %v) = %d, want %d", tc.ground, tc.restricted, got, tc.want)
		}
	}
}

func TestNext(t *testing.T) {
	service, _ := newDrive(t)

	number, err := service.Next(seed.OpenDriveID)
	if err != nil {
		t.Fatalf("Next returned %v", err)
	}
	if number != 14 {
		t.Errorf("the next ring is %d, want 14", number)
	}

	if _, err := service.Next(seed.PausedDriveID); !errors.Is(err, errs.DriveClosed) {
		t.Errorf("the next ring of a paused drive reported %v", err)
	}
	if _, err := service.Next(seed.ClosedDriveID); !errors.Is(err, errs.DriveClosed) {
		t.Errorf("the next ring of a finished drive reported %v", err)
	}
	if _, err := service.Next("DR-9999"); !errors.Is(err, errs.DriveNotFound) {
		t.Errorf("the next ring of a drive that does not exist reported %v", err)
	}
}

func TestCloseRing(t *testing.T) {
	service, st := newDrive(t)

	ring, err := service.CloseRing(seed.OpenDriveID)
	if err != nil {
		t.Fatalf("CloseRing returned %v", err)
	}
	if ring.Number != 14 {
		t.Errorf("the ring is number %d, want 14", ring.Number)
	}
	if ring.Stage != model.StageMeasure || !ring.Closed() {
		t.Errorf("the ring stopped at %q", ring.Stage)
	}
	if ring.Pieces != 6 {
		t.Errorf("the ring took %d piece(s), want 6", ring.Pieces)
	}
	if ring.GroutLitres != 3200 {
		t.Errorf("the ring took %d litre(s) of grout, want 3200", ring.GroutLitres)
	}
	if ring.Minutes != 130 {
		t.Errorf("the ring took %d minute(s), want 130", ring.Minutes)
	}

	one, err := st.Drive(seed.OpenDriveID)
	if err != nil {
		t.Fatalf("Drive returned %v", err)
	}
	if one.RingsDone != 14 {
		t.Errorf("the drive has closed %d ring(s), want 14", one.RingsDone)
	}
	if one.State != model.DriveOpen {
		t.Errorf("the drive is %s", one.State)
	}

	machine, _ := st.Machine("TBM-01")
	if machine.CutterHours != 182 {
		t.Errorf("the cutter head has run %d hour(s), want 182", machine.CutterHours)
	}
	segment, _ := st.Segment("SG-64A")
	if segment.Pieces != 126 {
		t.Errorf("the yard holds %d piece(s), want 126", segment.Pieces)
	}
}

func TestCloseRingClosesTheDriveAtTheEnd(t *testing.T) {
	service, st := newDrive(t)

	one, err := service.Open("TBM-02", "RC-05")
	if err == nil {
		t.Fatalf("TBM-02 was put on a mixed stretch: %+v", one)
	}

	// Put a short soft stretch on the drawing and bore all of it.
	if err := st.PutReach(model.Reach{
		ID: "RC-91", Name: "短段", Ground: model.GroundSoft, Rings: 2, CoverM: 10,
	}); err != nil {
		t.Fatalf("write the stretch: %v", err)
	}
	short, err := service.Open("TBM-02", "RC-91")
	if err != nil {
		t.Fatalf("Open returned %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := service.CloseRing(short.ID); err != nil {
			t.Fatalf("closing ring %d returned %v", i+1, err)
		}
	}
	done, _ := st.Drive(short.ID)
	if done.State != model.DriveClosed {
		t.Errorf("the drive is %s after its last ring", done.State)
	}
	if _, err := service.CloseRing(short.ID); !errors.Is(err, errs.DriveClosed) {
		t.Errorf("closing one more ring reported %v", err)
	}
}

func TestCloseRingRefusals(t *testing.T) {
	service, st := newDrive(t)

	if _, err := service.CloseRing(seed.PausedDriveID); !errors.Is(err, errs.DriveClosed) {
		t.Errorf("closing a ring on a paused drive reported %v", err)
	}
	if _, err := service.CloseRing("DR-9999"); !errors.Is(err, errs.DriveNotFound) {
		t.Errorf("closing a ring on a drive that does not exist reported %v", err)
	}

	// A yard that has run out stops the drive.
	if err := st.TakePieces("SG-64A", 132); err != nil {
		t.Fatalf("emptying the yard returned %v", err)
	}
	if _, err := service.CloseRing(seed.OpenDriveID); !errors.Is(err, errs.SegmentShort) {
		t.Errorf("closing a ring with an empty yard reported %v", err)
	}
}

func TestCloseRingRefusesAWornCutterHead(t *testing.T) {
	service, st := newDrive(t)

	if err := st.AddCutterHours("TBM-01", 500); err != nil {
		t.Fatalf("AddCutterHours returned %v", err)
	}
	if _, err := service.CloseRing(seed.OpenDriveID); !errors.Is(err, errs.CutterWorn) {
		t.Errorf("closing a ring with a worn cutter head reported %v", err)
	}
}

func TestPauseAndResume(t *testing.T) {
	service, _ := newDrive(t)

	paused, err := service.Pause(seed.OpenDriveID)
	if err != nil {
		t.Fatalf("Pause returned %v", err)
	}
	if paused.State != model.DrivePaused {
		t.Fatalf("the drive is %s after the pause", paused.State)
	}
	if _, err := service.CloseRing(seed.OpenDriveID); !errors.Is(err, errs.DriveClosed) {
		t.Errorf("closing a ring on a paused drive reported %v", err)
	}

	resumed, err := service.Resume(seed.OpenDriveID)
	if err != nil {
		t.Fatalf("Resume returned %v", err)
	}
	if resumed.State != model.DriveOpen {
		t.Fatalf("the drive is %s after the resume", resumed.State)
	}
	if _, err := service.Resume(seed.OpenDriveID); !errors.Is(err, errs.BadRequest) {
		t.Errorf("resuming a drive that is not paused reported %v", err)
	}
	if _, err := service.Pause(seed.ClosedDriveID); !errors.Is(err, errs.DriveClosed) {
		t.Errorf("pausing a finished drive reported %v", err)
	}
	if _, err := service.Pause("DR-9999"); !errors.Is(err, errs.DriveNotFound) {
		t.Errorf("pausing a drive that does not exist reported %v", err)
	}
}

func TestQueue(t *testing.T) {
	service, _ := newDrive(t)

	queue := service.Queue()
	if len(queue) != 1 {
		t.Fatalf("the queue holds %d drive(s), want 1", len(queue))
	}
	if queue[0].ID != seed.OpenDriveID {
		t.Errorf("the head of the queue is %s", queue[0].ID)
	}

	// A second open drive with more rings left goes to the front.
	if _, err := service.Resume(seed.PausedDriveID); err != nil {
		t.Fatalf("Resume returned %v", err)
	}
	again := service.Queue()
	if len(again) != 2 {
		t.Fatalf("the queue holds %d drive(s), want 2", len(again))
	}
	// The open drive has 27 rings left, the resumed one 19.
	if again[0].ID != seed.OpenDriveID || again[1].ID != seed.PausedDriveID {
		t.Errorf("the queue came back as %s then %s", again[0].ID, again[1].ID)
	}
}
