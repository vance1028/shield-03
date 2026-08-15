package tally_test

import (
	"testing"

	"shield/internal/model"
	"shield/internal/seed"
	"shield/internal/store"
	"shield/internal/tally"
)

// Both reports below discover their rows while they walk, so the row slice grows
// with append in the middle of the walk. A row that turned up early is written to
// again after later rows were appended, and every one of those later writes has to
// land on the row the report finally hands out.

// newTally builds a tally service on the demo data set.
func newTally(t *testing.T) (*tally.Service, *store.Store) {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	return tally.New(st), st
}

// bandOf finds the deviation band that starts at from.
func bandOf(t *testing.T, rows []tally.DevRow, from int) tally.DevRow {
	t.Helper()
	for _, row := range rows {
		if row.FromMM == from {
			return row
		}
	}
	t.Fatalf("no band starts at %d mm: %+v", from, rows)
	return tally.DevRow{}
}

// groundOf finds the row of one ground class.
func groundOf(t *testing.T, rows []tally.GroundRow, ground model.Ground) tally.GroundRow {
	t.Helper()
	for _, row := range rows {
		if row.Ground == ground {
			return row
		}
	}
	t.Fatalf("no row for %s: %+v", ground, rows)
	return tally.GroundRow{}
}

func TestRowTotalsOfTheFirstDeviationBand(t *testing.T) {
	service, _ := newTally(t)

	rows, err := service.ByDeviation(seed.OpenDriveID, 10)
	if err != nil {
		t.Fatalf("ByDeviation returned %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("the open drive has %d band(s), want 2: %+v", len(rows), rows)
	}

	// The 0-9 mm band is entered by ring 1, left again by ring 2 and re-entered by
	// rings 4, 5, 8, 9, 12 and 13.
	first := bandOf(t, rows, 0)
	if first.Rings != 7 {
		t.Errorf("the 0-9 mm band holds %d ring(s), want 7: the band is written to again after the next band turned up", first.Rings)
	}
	if first.GroutLitres != 22400 {
		t.Errorf("the 0-9 mm band took %d litre(s) of grout, want 22400", first.GroutLitres)
	}
	if first.Pieces != 42 {
		t.Errorf("the 0-9 mm band took %d piece(s), want 42", first.Pieces)
	}
	if first.Minutes != 910 {
		t.Errorf("the 0-9 mm band took %d minute(s), want 910", first.Minutes)
	}
	if first.WorstDeviationMM != 9 {
		t.Errorf("the worst ring of the 0-9 mm band sits %d mm off, want 9", first.WorstDeviationMM)
	}
}

func TestRowTotalsOfEveryDeviationBand(t *testing.T) {
	service, _ := newTally(t)

	rows, err := service.ByDeviation(seed.OpenDriveID, 10)
	if err != nil {
		t.Fatalf("ByDeviation returned %v", err)
	}
	want := map[int]int{0: 7, 10: 6}
	for from, rings := range want {
		if got := bandOf(t, rows, from).Rings; got != rings {
			t.Errorf("the %d mm band holds %d ring(s), want %d", from, got, rings)
		}
	}
}

func TestRowTotalsOfTheFinishedDrive(t *testing.T) {
	service, _ := newTally(t)

	rows, err := service.ByDeviation(seed.ClosedDriveID, 10)
	if err != nil {
		t.Fatalf("ByDeviation returned %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("the finished drive has %d band(s), want 4: %+v", len(rows), rows)
	}

	// Every one of these four bands is left and re-entered as the drive advances.
	want := []struct {
		from   int
		rings  int
		over   int
		worst  int
		grout  int
		pieces int
	}{
		{10, 4, 0, -17, 10320, 32},
		{20, 5, 0, 25, 12900, 40},
		{30, 5, 5, -34, 12900, 40},
		{40, 4, 4, 42, 10320, 32},
	}
	for _, tc := range want {
		row := bandOf(t, rows, tc.from)
		if row.Rings != tc.rings {
			t.Errorf("the %d mm band holds %d ring(s), want %d", tc.from, row.Rings, tc.rings)
		}
		if row.OverTolerance != tc.over {
			t.Errorf("the %d mm band has %d ring(s) outside tolerance, want %d",
				tc.from, row.OverTolerance, tc.over)
		}
		if row.WorstDeviationMM != tc.worst {
			t.Errorf("the worst ring of the %d mm band sits %d mm off, want %d",
				tc.from, row.WorstDeviationMM, tc.worst)
		}
		if row.GroutLitres != tc.grout {
			t.Errorf("the %d mm band took %d litre(s) of grout, want %d",
				tc.from, row.GroutLitres, tc.grout)
		}
		if row.Pieces != tc.pieces {
			t.Errorf("the %d mm band took %d piece(s), want %d", tc.from, row.Pieces, tc.pieces)
		}
	}
}

func TestRowTotalsAddUpToTheRecord(t *testing.T) {
	service, _ := newTally(t)

	cases := []struct {
		driveID string
		rings   int
		grout   int
		pieces  int
		minutes int
		over    int
		bands   int
	}{
		{seed.OpenDriveID, 13, 41600, 78, 1690, 0, 2},
		{seed.ClosedDriveID, 18, 46440, 144, 3060, 9, 4},
		{seed.PausedDriveID, 5, 16000, 30, 450, 0, 2},
	}
	for _, tc := range cases {
		totals, err := service.Sum(tc.driveID, 10)
		if err != nil {
			t.Fatalf("Sum(%s) returned %v", tc.driveID, err)
		}
		if totals.Rings != tc.rings {
			t.Errorf("%s: the bands add up to %d ring(s), want %d: no ring may go missing between the bands",
				tc.driveID, totals.Rings, tc.rings)
		}
		if totals.GroutLitres != tc.grout {
			t.Errorf("%s: the bands add up to %d litre(s) of grout, want %d",
				tc.driveID, totals.GroutLitres, tc.grout)
		}
		if totals.Pieces != tc.pieces {
			t.Errorf("%s: the bands add up to %d piece(s), want %d",
				tc.driveID, totals.Pieces, tc.pieces)
		}
		if totals.Minutes != tc.minutes {
			t.Errorf("%s: the bands add up to %d minute(s), want %d",
				tc.driveID, totals.Minutes, tc.minutes)
		}
		if totals.OverTolerance != tc.over {
			t.Errorf("%s: the bands add up to %d ring(s) outside tolerance, want %d",
				tc.driveID, totals.OverTolerance, tc.over)
		}
		if totals.Bands != tc.bands {
			t.Errorf("%s: %d band(s), want %d", tc.driveID, totals.Bands, tc.bands)
		}
	}
}

func TestRowTotalsAgreeWithTheRingsThemselves(t *testing.T) {
	service, st := newTally(t)

	for _, driveID := range []string{seed.OpenDriveID, seed.ClosedDriveID, seed.PausedDriveID} {
		rings := st.Rings(driveID)
		totals, err := service.Sum(driveID, 10)
		if err != nil {
			t.Fatalf("Sum(%s) returned %v", driveID, err)
		}
		if totals.Rings != len(rings) {
			t.Errorf("%s: the bands hold %d ring(s) but the record has %d",
				driveID, totals.Rings, len(rings))
		}

		grout, minutes := 0, 0
		for _, ring := range rings {
			grout += ring.GroutLitres
			minutes += ring.Minutes
		}
		if totals.GroutLitres != grout {
			t.Errorf("%s: the bands hold %d litre(s) but the record has %d",
				driveID, totals.GroutLitres, grout)
		}
		if totals.Minutes != minutes {
			t.Errorf("%s: the bands hold %d minute(s) but the record has %d",
				driveID, totals.Minutes, minutes)
		}
	}
}

func TestRowTotalsOverTheWholeSite(t *testing.T) {
	service, st := newTally(t)

	totals, err := service.Sum("", 10)
	if err != nil {
		t.Fatalf("Sum over the whole site returned %v", err)
	}
	if got := len(st.Rings("")); totals.Rings != got {
		t.Errorf("the bands of the whole site hold %d ring(s), want %d", totals.Rings, got)
	}
	if totals.Rings != 36 {
		t.Errorf("the whole site holds %d ring(s), want 36", totals.Rings)
	}
	if totals.GroutLitres != 104040 {
		t.Errorf("the whole site took %d litre(s) of grout, want 104040", totals.GroutLitres)
	}
	if totals.OverTolerance != 9 {
		t.Errorf("the whole site has %d ring(s) outside tolerance, want 9", totals.OverTolerance)
	}
}

func TestRowTotalsOfTheGroundClasses(t *testing.T) {
	service, _ := newTally(t)

	rows := service.ByGround()
	if len(rows) != 2 {
		t.Fatalf("the record covers %d ground class(es), want 2: %+v", len(rows), rows)
	}

	// The soft ground row turns up with the first drive and is written to again by
	// the third, after the rock row was appended in between.
	soft := groundOf(t, rows, model.GroundSoft)
	if soft.Drives != 2 {
		t.Errorf("soft ground was bored by %d drive(s), want 2: the row is written to again after the rock row turned up", soft.Drives)
	}
	if soft.Rings != 18 {
		t.Errorf("soft ground holds %d ring(s), want 18", soft.Rings)
	}
	if soft.GroutLitres != 57600 {
		t.Errorf("soft ground took %d litre(s) of grout, want 57600", soft.GroutLitres)
	}
	if soft.Minutes != 2140 {
		t.Errorf("soft ground took %d minute(s), want 2140", soft.Minutes)
	}
	if soft.OverTolerance != 0 {
		t.Errorf("soft ground has %d ring(s) outside tolerance, want 0", soft.OverTolerance)
	}
	if got := soft.AverageMinutes(); got != 118 {
		t.Errorf("a soft ground ring took %d minute(s) on average, want 118", got)
	}

	rock := groundOf(t, rows, model.GroundRock)
	if rock.Drives != 1 || rock.Rings != 18 || rock.GroutLitres != 46440 ||
		rock.Minutes != 3060 || rock.OverTolerance != 9 {
		t.Errorf("the rock row = %+v", rock)
	}
}

func TestRowTotalsOfTheGroundClassesAddUp(t *testing.T) {
	service, st := newTally(t)

	rings, grout, minutes, over := 0, 0, 0, 0
	for _, row := range service.ByGround() {
		rings += row.Rings
		grout += row.GroutLitres
		minutes += row.Minutes
		over += row.OverTolerance
	}
	if want := len(st.Rings("")); rings != want {
		t.Errorf("the ground rows hold %d ring(s), want %d", rings, want)
	}
	if grout != 104040 {
		t.Errorf("the ground rows took %d litre(s) of grout, want 104040", grout)
	}
	if minutes != 5200 {
		t.Errorf("the ground rows took %d minute(s), want 5200", minutes)
	}
	if over != 9 {
		t.Errorf("the ground rows hold %d ring(s) outside tolerance, want 9", over)
	}
}

func TestRowTotalsHoldAfterMoreRingsTurnUp(t *testing.T) {
	service, st := newTally(t)

	// Two more soft ground rings on the paused drive have to land on the soft row
	// even though it turned up long before the rock row.
	for _, number := range []int{6, 7} {
		st.AppendRing(model.Ring{
			Number: number, DriveID: seed.PausedDriveID, Stage: model.StageMeasure,
			Pieces: 6, GroutLitres: 3200, DeviationMM: 4, Minutes: 90,
		})
	}

	soft := groundOf(t, service.ByGround(), model.GroundSoft)
	if soft.Rings != 20 {
		t.Errorf("soft ground holds %d ring(s), want 20", soft.Rings)
	}
	if soft.GroutLitres != 64000 {
		t.Errorf("soft ground took %d litre(s) of grout, want 64000", soft.GroutLitres)
	}

	rows, err := service.ByDeviation(seed.PausedDriveID, 10)
	if err != nil {
		t.Fatalf("ByDeviation returned %v", err)
	}
	if got := bandOf(t, rows, 0).Rings; got != 5 {
		t.Errorf("the 0-9 mm band of the paused drive holds %d ring(s), want 5", got)
	}
}

func TestRowTotalsAreStableAcrossRepeatedCalls(t *testing.T) {
	service, _ := newTally(t)

	first, err := service.ByDeviation(seed.ClosedDriveID, 10)
	if err != nil {
		t.Fatalf("ByDeviation returned %v", err)
	}
	for round := 0; round < 3; round++ {
		again, err := service.ByDeviation(seed.ClosedDriveID, 10)
		if err != nil {
			t.Fatalf("ByDeviation returned %v", err)
		}
		if len(again) != len(first) {
			t.Fatalf("round %d handed back %d band(s), want %d", round, len(again), len(first))
		}
		for i := range first {
			if again[i] != first[i] {
				t.Errorf("round %d band %d = %+v, want %+v", round, i, again[i], first[i])
			}
		}
	}
}
