package tally_test

import (
	"errors"
	"testing"

	"shield/internal/errs"
	"shield/internal/model"
	"shield/internal/seed"
	"shield/internal/store"
	"shield/internal/tally"
)

func TestByDeviationOfAnEmptyRecord(t *testing.T) {
	service := tally.New(store.New())

	rows, err := service.ByDeviation("DR-0001", 10)
	if err != nil {
		t.Fatalf("ByDeviation returned %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("an empty record has %d band(s)", len(rows))
	}
	if rows == nil {
		t.Error("an empty record has no list of bands")
	}
}

func TestByDeviationFallsBackToTheDefaultWidth(t *testing.T) {
	service, _ := newTally(t)

	wide, err := service.ByDeviation(seed.ClosedDriveID, tally.DefaultWidth)
	if err != nil {
		t.Fatalf("ByDeviation returned %v", err)
	}
	for _, width := range []int{0, -1, -20} {
		rows, err := service.ByDeviation(seed.ClosedDriveID, width)
		if err != nil {
			t.Fatalf("a width of %d returned %v", width, err)
		}
		if len(rows) != len(wide) {
			t.Errorf("a width of %d gave %d band(s), want %d", width, len(rows), len(wide))
		}
	}
}

func TestByDeviationIsSortedByBand(t *testing.T) {
	service, _ := newTally(t)

	rows, err := service.ByDeviation(seed.ClosedDriveID, 10)
	if err != nil {
		t.Fatalf("ByDeviation returned %v", err)
	}
	for i := 1; i < len(rows); i++ {
		if rows[i-1].FromMM >= rows[i].FromMM {
			t.Fatalf("the bands came back as %d then %d", rows[i-1].FromMM, rows[i].FromMM)
		}
	}
	for _, row := range rows {
		if row.ToMM != row.FromMM+9 {
			t.Errorf("the %d mm band runs to %d mm", row.FromMM, row.ToMM)
		}
	}
}

func TestByDeviationRefusesARingWithoutANumber(t *testing.T) {
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	st.AppendRing(model.Ring{Number: 0, DriveID: seed.OpenDriveID, GroutLitres: 100})

	service := tally.New(st)
	if _, err := service.ByDeviation(seed.OpenDriveID, 10); !errors.Is(err, errs.BadRequest) {
		t.Errorf("a ring without a number reported %v", err)
	}
	if _, err := service.Sum(seed.OpenDriveID, 10); !errors.Is(err, errs.BadRequest) {
		t.Errorf("Sum over a ring without a number reported %v", err)
	}
}

func TestAverageMinutes(t *testing.T) {
	cases := []struct {
		rings   int
		minutes int
		want    int
	}{
		{0, 0, 0},
		{0, 500, 0},
		{7, 910, 130},
		{18, 3060, 170},
		{18, 2140, 118},
	}
	for _, tc := range cases {
		band := tally.DevRow{Rings: tc.rings, Minutes: tc.minutes}
		if got := band.AverageMinutes(); got != tc.want {
			t.Errorf("%d ring(s) in %d minute(s): AverageMinutes = %d, want %d",
				tc.rings, tc.minutes, got, tc.want)
		}
		ground := tally.GroundRow{Rings: tc.rings, Minutes: tc.minutes}
		if got := ground.AverageMinutes(); got != tc.want {
			t.Errorf("the ground row of %d ring(s) in %d minute(s) averages %d, want %d",
				tc.rings, tc.minutes, got, tc.want)
		}
	}
}

func TestByGroundOfAnEmptyRecord(t *testing.T) {
	service := tally.New(store.New())

	rows := service.ByGround()
	if len(rows) != 0 {
		t.Errorf("an empty record covers %d ground class(es)", len(rows))
	}
	if rows == nil {
		t.Error("an empty record has no list of ground classes")
	}
}

func TestByGroundIsSortedSoftestFirst(t *testing.T) {
	service, st := newTally(t)

	// Put a drive on the mixed stretch so that all three classes turn up.
	if err := st.PutDrive(&model.Drive{
		ID: "DR-0100", MachineID: "TBM-01", ReachID: "RC-03",
		State: model.DriveOpen, SegmentCode: "SG-64A", RingsDone: 1,
	}); err != nil {
		t.Fatalf("write the drive: %v", err)
	}
	st.AppendRing(model.Ring{
		Number: 1, DriveID: "DR-0100", Stage: model.StageMeasure,
		Pieces: 6, GroutLitres: 2560, DeviationMM: 5, Minutes: 160,
	})

	rows := service.ByGround()
	if len(rows) != 3 {
		t.Fatalf("%d ground class(es), want 3: %+v", len(rows), rows)
	}
	want := []model.Ground{model.GroundSoft, model.GroundMixed, model.GroundRock}
	for i := range want {
		if rows[i].Ground != want[i] {
			t.Errorf("class %d = %q, want %q", i, rows[i].Ground, want[i])
		}
		if rows[i].GroundLabel != model.GroundLabel(want[i]) {
			t.Errorf("the label of class %d = %q", i, rows[i].GroundLabel)
		}
	}
	if rows[1].Rings != 1 || rows[1].Drives != 1 || rows[1].GroutLitres != 2560 {
		t.Errorf("the mixed row = %+v", rows[1])
	}
}

func TestByGroundSkipsADriveWithoutAStretch(t *testing.T) {
	service, st := newTally(t)

	if err := st.PutDrive(&model.Drive{
		ID: "DR-0101", MachineID: "TBM-01", ReachID: "RC-99",
		State: model.DriveOpen, SegmentCode: "SG-64A",
	}); err != nil {
		t.Fatalf("write the drive: %v", err)
	}
	rows := service.ByGround()
	if len(rows) != 2 {
		t.Fatalf("%d ground class(es), want 2", len(rows))
	}
	total := 0
	for _, row := range rows {
		total += row.Drives
	}
	if total != 3 {
		t.Errorf("the ground rows cover %d drive(s), want 3", total)
	}
}

func TestSumOfAnEmptyRecord(t *testing.T) {
	service := tally.New(store.New())

	totals, err := service.Sum("DR-0001", 10)
	if err != nil {
		t.Fatalf("Sum returned %v", err)
	}
	if totals != (tally.Totals{}) {
		t.Errorf("the totals of an empty record = %+v", totals)
	}
}

func TestWorst(t *testing.T) {
	service, _ := newTally(t)

	cases := map[string]struct {
		number    int
		deviation int
	}{
		seed.OpenDriveID:   {3, 15},
		seed.ClosedDriveID: {3, 42},
		seed.PausedDriveID: {3, 15},
	}
	for driveID, want := range cases {
		ring, err := service.Worst(driveID)
		if err != nil {
			t.Fatalf("Worst(%s) returned %v", driveID, err)
		}
		if ring.Number != want.number || ring.DeviationMM != want.deviation {
			t.Errorf("the worst ring of %s = number %d at %d mm, want number %d at %d mm",
				driveID, ring.Number, ring.DeviationMM, want.number, want.deviation)
		}
	}

	if _, err := service.Worst("DR-9999"); !errors.Is(err, errs.RingNotFound) {
		t.Errorf("the worst ring of a drive with no rings reported %v", err)
	}
}

func TestWorstOverTheWholeSite(t *testing.T) {
	service, _ := newTally(t)

	ring, err := service.Worst("")
	if err != nil {
		t.Fatalf("Worst returned %v", err)
	}
	if ring.DriveID != seed.ClosedDriveID || ring.DeviationMM != 42 {
		t.Errorf("the worst ring of the site = %+v", ring)
	}
}
