package sweep_test

import (
	"errors"
	"testing"

	"shield/internal/drive"
	"shield/internal/errs"
	"shield/internal/model"
	"shield/internal/seed"
	"shield/internal/store"
	"shield/internal/sweep"
)

// The rings are handed from a producer to a collector over a channel with exactly
// one owner. That owner closes it exactly once on its way out, on every path it
// can leave by. A channel that is closed a second time takes the whole process
// down, and the path that carries no rings at all is the one that is easiest to
// close twice by accident: a drive that has not closed a ring yet is swept just
// like any other and simply comes back clean.

// newSweep builds a sweep service on the demo data set.
func newSweep(t *testing.T) (*sweep.Service, *store.Store) {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	return sweep.New(st, 0), st
}

// freshDrive opens a drive that has not closed a ring yet.
func freshDrive(t *testing.T, st *store.Store) string {
	t.Helper()
	one, err := drive.New(st).Open("TBM-02", "RC-01")
	if err != nil {
		t.Fatalf("open a fresh drive: %v", err)
	}
	if one.RingsDone != 0 {
		t.Fatalf("the fresh drive already closed %d ring(s)", one.RingsDone)
	}
	return one.ID
}

func TestSweepEmptyDriveComesBackClean(t *testing.T) {
	service, st := newSweep(t)
	id := freshDrive(t, st)

	report, err := service.Run(id)
	if err != nil {
		t.Fatalf("sweeping a drive with no rings returned %v", err)
	}
	if report.DriveID != id {
		t.Errorf("the report is about %s, want %s", report.DriveID, id)
	}
	if report.Walked != 0 {
		t.Errorf("the sweep looked at %d ring(s), want 0", report.Walked)
	}
	if !report.Clean() {
		t.Errorf("the sweep of a drive with no rings flagged %d ring(s)", len(report.Flags))
	}
	if report.Flags == nil {
		t.Error("the report carries no list of flags")
	}
}

func TestSweepEmptyDriveOverAndOverAgain(t *testing.T) {
	service, st := newSweep(t)
	id := freshDrive(t, st)

	// Sweeping the same empty drive again and again has to keep working: the
	// channel is built and closed once per sweep.
	for round := 0; round < 12; round++ {
		report, err := service.Run(id)
		if err != nil {
			t.Fatalf("round %d returned %v", round, err)
		}
		if report.Walked != 0 || !report.Clean() {
			t.Fatalf("round %d = %+v", round, report)
		}
	}
}

func TestSweepEmptyDriveAmongTheOthers(t *testing.T) {
	service, st := newSweep(t)
	id := freshDrive(t, st)

	reports, err := service.RunAll()
	if err != nil {
		t.Fatalf("sweeping every drive returned %v", err)
	}
	if len(reports) != 4 {
		t.Fatalf("%d report(s) came back, want 4", len(reports))
	}

	byDrive := map[string]sweep.Report{}
	for _, report := range reports {
		byDrive[report.DriveID] = report
	}
	fresh, ok := byDrive[id]
	if !ok {
		t.Fatalf("the fresh drive %s was not swept", id)
	}
	if fresh.Walked != 0 || !fresh.Clean() {
		t.Errorf("the fresh drive = %+v", fresh)
	}
	if got := byDrive[seed.OpenDriveID]; got.Walked != 13 || !got.Clean() {
		t.Errorf("the open drive = %+v", got)
	}
	if got := byDrive[seed.ClosedDriveID]; got.Walked != 18 || len(got.Flags) != 9 {
		t.Errorf("the finished drive = %+v", got)
	}
	if got := byDrive[seed.PausedDriveID]; got.Walked != 5 || !got.Clean() {
		t.Errorf("the paused drive = %+v", got)
	}
}

func TestSweepEmptyDriveThenItsFirstRing(t *testing.T) {
	service, st := newSweep(t)
	id := freshDrive(t, st)

	if report, err := service.Run(id); err != nil || report.Walked != 0 {
		t.Fatalf("the first sweep = %+v, %v", report, err)
	}

	// One ring turns up and the same drive is swept again.
	st.AppendRing(model.Ring{
		Number: 1, DriveID: id, Stage: model.StageMeasure,
		Pieces: 6, GroutLitres: 3200, DeviationMM: 8, Minutes: 160,
	})
	report, err := service.Run(id)
	if err != nil {
		t.Fatalf("the second sweep returned %v", err)
	}
	if report.Walked != 1 {
		t.Errorf("the second sweep looked at %d ring(s), want 1", report.Walked)
	}
	if !report.Clean() {
		t.Errorf("the second sweep flagged %+v", report.Flags)
	}
}

func TestSweepEmptyDriveWithEveryWorkerCount(t *testing.T) {
	_, st := newSweep(t)
	id := freshDrive(t, st)

	for _, workers := range []int{0, 1, 2, 3, 5, 8} {
		service := sweep.New(st, workers)
		report, err := service.Run(id)
		if err != nil {
			t.Fatalf("%d worker(s) returned %v", workers, err)
		}
		if report.Walked != 0 || !report.Clean() {
			t.Errorf("%d worker(s) = %+v", workers, report)
		}
	}
}

func TestSweepEmptyDriveRefusals(t *testing.T) {
	service, _ := newSweep(t)

	if _, err := service.Run(""); !errors.Is(err, errs.BadRequest) {
		t.Errorf("sweeping no drive at all reported %v", err)
	}
	if _, err := service.Run("DR-9999"); !errors.Is(err, errs.DriveNotFound) {
		t.Errorf("sweeping a drive that does not exist reported %v", err)
	}
}

func TestSweepEmptyDriveDoesNotDisturbTheRecord(t *testing.T) {
	service, st := newSweep(t)
	before := len(st.Rings(""))
	id := freshDrive(t, st)

	for round := 0; round < 4; round++ {
		if _, err := service.Run(id); err != nil {
			t.Fatalf("round %d returned %v", round, err)
		}
		if _, err := service.RunAll(); err != nil {
			t.Fatalf("round %d over every drive returned %v", round, err)
		}
	}
	if after := len(st.Rings("")); after != before {
		t.Errorf("the record holds %d ring(s) after the sweeps, want %d", after, before)
	}
}

func TestSweepEmptyDriveFlagsTheFinishedDrive(t *testing.T) {
	service, st := newSweep(t)
	freshDrive(t, st)

	report, err := service.Run(seed.ClosedDriveID)
	if err != nil {
		t.Fatalf("sweeping the finished drive returned %v", err)
	}
	if report.Walked != 18 {
		t.Fatalf("the sweep looked at %d ring(s), want 18", report.Walked)
	}
	want := []int{2, 3, 6, 7, 10, 11, 14, 15, 18}
	if len(report.Flags) != len(want) {
		t.Fatalf("%d ring(s) were flagged, want %d: %+v", len(report.Flags), len(want), report.Flags)
	}
	for i, number := range want {
		if report.Flags[i].Number != number {
			t.Errorf("flag %d is ring %d, want %d", i, report.Flags[i].Number, number)
		}
		if report.Flags[i].Reason != "偏离设计轴线" {
			t.Errorf("ring %d was flagged for %q", report.Flags[i].Number, report.Flags[i].Reason)
		}
	}
}
