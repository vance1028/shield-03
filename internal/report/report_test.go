package report_test

import (
	"testing"

	"shield/internal/brief"
	"shield/internal/drive"
	"shield/internal/model"
	"shield/internal/report"
	"shield/internal/seed"
	"shield/internal/store"
	"shield/internal/tally"
)

// newReport builds a report service on the demo data set.
func newReport(t *testing.T) (*report.Service, *store.Store) {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	tallies := tally.New(st)
	drives := drive.New(st)
	briefs := brief.New(st)
	return report.New(st, tallies, drives, briefs), st
}

func TestOverviewOfTheDemoDataSet(t *testing.T) {
	service, _ := newReport(t)

	overview := service.Overview()
	want := map[string][2]int{
		"machines":           {overview.Machines, 4},
		"idle_machines":      {overview.IdleMachines, 1},
		"worn_cutters":       {overview.WornCutters, 1},
		"drives":             {overview.Drives, 3},
		"open_drives":        {overview.OpenDrives, 1},
		"paused_drives":      {overview.PausedDrives, 1},
		"closed_drives":      {overview.ClosedDrives, 1},
		"rings":              {overview.Rings, 36},
		"planned_rings":      {overview.PlannedRings, 124},
		"over_tolerance":     {overview.OverTolerance, 9},
		"grout_litres":       {overview.GroutLitres, 104040},
		"reaches":            {overview.Reaches, 5},
		"restricted_reaches": {overview.RestrictedReaches, 2},
		"segments":           {overview.Segments, 4},
		"pieces_left":        {overview.PiecesLeft, 304},
		"crew":               {overview.Crew, 45},
		"progress":           {overview.Progress(), 29},
	}
	for name, pair := range want {
		if pair[0] != pair[1] {
			t.Errorf("%s = %d, want %d", name, pair[0], pair[1])
		}
	}
}

func TestOverviewOfAnEmptyStore(t *testing.T) {
	st := store.New()
	tallies := tally.New(st)
	service := report.New(st, tallies, drive.New(st), brief.New(st))

	overview := service.Overview()
	if overview != (report.Overview{}) {
		t.Fatalf("the overview of an empty store = %+v", overview)
	}
	if got := overview.Progress(); got != 0 {
		t.Errorf("the progress of an empty store = %d", got)
	}
}

func TestOverviewProgressIsCapped(t *testing.T) {
	cases := []struct {
		rings   int
		planned int
		want    int
	}{
		{0, 100, 0},
		{36, 124, 29},
		{124, 124, 100},
		{200, 124, 100},
		{5, 0, 0},
		{5, -3, 0},
	}
	for _, tc := range cases {
		overview := report.Overview{Rings: tc.rings, PlannedRings: tc.planned}
		if got := overview.Progress(); got != tc.want {
			t.Errorf("%d/%d: Progress = %d, want %d", tc.rings, tc.planned, got, tc.want)
		}
	}
}

func TestMachinesReport(t *testing.T) {
	service, _ := newReport(t)

	rows := service.Machines()
	if len(rows) != 4 {
		t.Fatalf("%d machine row(s), want 4", len(rows))
	}
	byID := map[string]int{}
	for i, row := range rows {
		byID[row.MachineID] = i
	}

	first := rows[byID["TBM-01"]]
	if first.CutterHours != 180 || first.CutterLeft != 420 || first.Worn || first.Idle {
		t.Errorf("the TBM-01 row = %+v", first)
	}
	if first.DriveID != seed.OpenDriveID {
		t.Errorf("TBM-01 is on drive %q, want %s", first.DriveID, seed.OpenDriveID)
	}
	if first.Rings != 13 {
		t.Errorf("TBM-01 has closed %d ring(s), want 13", first.Rings)
	}

	worn := rows[byID[seed.WornMachineID]]
	if !worn.Worn || worn.CutterLeft != 0 || worn.Rings != 18 {
		t.Errorf("the worn row = %+v", worn)
	}
	if worn.DriveID != "" {
		t.Errorf("the worn machine is on drive %q even though its drive is finished", worn.DriveID)
	}

	idle := rows[byID[seed.IdleMachineID]]
	if !idle.Idle || idle.Rings != 0 || idle.DriveID != "" {
		t.Errorf("the idle row = %+v", idle)
	}

	paused := rows[byID["TBM-02"]]
	if paused.Rings != 5 {
		t.Errorf("TBM-02 has closed %d ring(s), want 5", paused.Rings)
	}
	if paused.DriveID != "" {
		t.Errorf("TBM-02 is on drive %q even though its drive is paused", paused.DriveID)
	}
}

func TestYardReport(t *testing.T) {
	service, _ := newReport(t)

	rows := service.Yard()
	if len(rows) != 4 {
		t.Fatalf("%d yard row(s), want 4", len(rows))
	}
	want := map[string]struct {
		pieces int
		rings  int
		tons   int
		low    bool
	}{
		"SG-64A": {132, 22, 528, false},
		"SG-64B": {60, 10, 300, false},
		"SG-86A": {96, 12, 672, false},
		"SG-86B": {16, 2, 144, true},
	}
	for _, row := range rows {
		expected, ok := want[row.SegmentCode]
		if !ok {
			t.Errorf("an unexpected segment %s turned up", row.SegmentCode)
			continue
		}
		if row.Pieces != expected.pieces || row.RingsLeft != expected.rings ||
			row.Tons != expected.tons || row.Low != expected.low {
			t.Errorf("the %s row = %+v, want %+v", row.SegmentCode, row, expected)
		}
	}
}

func TestShiftsReport(t *testing.T) {
	service, _ := newReport(t)

	rows := service.Shifts()
	if len(rows) != 3 {
		t.Fatalf("%d shift row(s), want 3", len(rows))
	}
	if rows[0].ShiftID != "SH-C" || rows[0].Label != "大夜班 00:00-08:00" {
		t.Errorf("the first shift row = %+v", rows[0])
	}
	if rows[1].ShiftID != "SH-A" || rows[1].Crew != 18 {
		t.Errorf("the second shift row = %+v", rows[1])
	}
}

func TestOnDuty(t *testing.T) {
	service, _ := newReport(t)

	cases := map[int]string{
		0:  "SH-C",
		7:  "SH-C",
		8:  "SH-A",
		15: "SH-A",
		16: "SH-B",
		23: "SH-B",
	}
	for hour, want := range cases {
		rows := service.OnDuty(hour)
		if len(rows) != 1 {
			t.Errorf("%d shift(s) on duty at %02d:00, want 1", len(rows), hour)
			continue
		}
		if rows[0].ShiftID != want {
			t.Errorf("at %02d:00 the shift is %s, want %s", hour, rows[0].ShiftID, want)
		}
	}
}

func TestReachesReport(t *testing.T) {
	service, _ := newReport(t)

	rows := service.Reaches()
	if len(rows) != 5 {
		t.Fatalf("%d stretch row(s), want 5", len(rows))
	}
	// The restricted stretches come first, by identifier.
	if rows[0].ReachID != "RC-02" || !rows[0].Restricted {
		t.Errorf("the first row = %+v", rows[0])
	}
	if rows[1].ReachID != "RC-03" || !rows[1].Restricted {
		t.Errorf("the second row = %+v", rows[1])
	}
	for _, row := range rows[2:] {
		if row.Restricted {
			t.Errorf("%s is restricted but came after the unrestricted ones", row.ReachID)
		}
	}

	byID := map[string]report.ReachRow{}
	for _, row := range rows {
		byID[row.ReachID] = row
	}
	if got := byID["RC-02"]; got.Rings != 40 || got.RingsDone != 13 || !got.SafeCover {
		t.Errorf("the RC-02 row = %+v", got)
	}
	if got := byID["RC-03"]; got.RingsDone != 0 || got.CoverM != 8 {
		t.Errorf("the RC-03 row = %+v", got)
	}
	if got := byID["RC-04"]; got.RingsDone != 18 || got.Ground != model.GroundRock {
		t.Errorf("the RC-04 row = %+v", got)
	}
	// Every stretch on the drawing keeps at least the least cover, so none of them
	// is flagged for cover.
	for _, row := range rows {
		if !row.SafeCover {
			t.Errorf("%s keeps %d metre(s) of cover and counts as short", row.ReachID, row.CoverM)
		}
	}
}

func TestGroundsAndDeviationsAndTotals(t *testing.T) {
	service, _ := newReport(t)

	grounds := service.Grounds()
	if len(grounds) != 2 {
		t.Fatalf("%d ground row(s), want 2", len(grounds))
	}

	bands, err := service.Deviations(seed.ClosedDriveID, 10)
	if err != nil {
		t.Fatalf("Deviations returned %v", err)
	}
	if len(bands) != 4 {
		t.Fatalf("%d deviation band(s), want 4", len(bands))
	}

	totals, err := service.Totals(seed.ClosedDriveID, 10)
	if err != nil {
		t.Fatalf("Totals returned %v", err)
	}
	if totals.Rings != 18 || totals.OverTolerance != 9 {
		t.Errorf("the totals = %+v", totals)
	}
}

func TestQueueAndBriefs(t *testing.T) {
	service, _ := newReport(t)

	queue := service.Queue()
	if len(queue) != 1 || queue[0].ID != seed.OpenDriveID {
		t.Errorf("the queue = %+v", queue)
	}

	briefs := service.Briefs()
	if len(briefs) != 3 {
		t.Fatalf("%d briefing(s), want 3", len(briefs))
	}
	for _, one := range briefs {
		if one.Machine == nil || one.Reach == nil {
			t.Fatalf("the briefing of %s carries a missing part", one.DriveID)
		}
	}
}
