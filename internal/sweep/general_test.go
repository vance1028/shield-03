package sweep_test

import (
	"testing"

	"shield/internal/model"
	"shield/internal/seed"
	"shield/internal/store"
	"shield/internal/sweep"
)

func TestDefaultWorkers(t *testing.T) {
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}

	for _, workers := range []int{0, -1, -8} {
		report, err := sweep.New(st, workers).Run(seed.OpenDriveID)
		if err != nil {
			t.Fatalf("%d worker(s) returned %v", workers, err)
		}
		if report.Workers != sweep.DefaultWorkers {
			t.Errorf("%d worker(s) fell back to %d, want %d",
				workers, report.Workers, sweep.DefaultWorkers)
		}
	}
	report, err := sweep.New(st, 7).Run(seed.OpenDriveID)
	if err != nil {
		t.Fatalf("Run returned %v", err)
	}
	if report.Workers != 7 {
		t.Errorf("the report says %d worker(s), want 7", report.Workers)
	}
}

func TestRunLooksAtEveryRingWhateverTheWorkerCount(t *testing.T) {
	service, st := newSweep(t)
	_ = service

	for _, workers := range []int{1, 2, 3, 5, 9, 20} {
		report, err := sweep.New(st, workers).Run(seed.ClosedDriveID)
		if err != nil {
			t.Fatalf("%d worker(s) returned %v", workers, err)
		}
		if report.Walked != 18 {
			t.Errorf("%d worker(s) looked at %d ring(s), want 18", workers, report.Walked)
		}
		if len(report.Flags) != 9 {
			t.Errorf("%d worker(s) flagged %d ring(s), want 9", workers, len(report.Flags))
		}
		for i := 1; i < len(report.Flags); i++ {
			if report.Flags[i-1].Number >= report.Flags[i].Number {
				t.Fatalf("%d worker(s): the flags came back as %d then %d",
					workers, report.Flags[i-1].Number, report.Flags[i].Number)
			}
		}
	}
}

func TestRunFlagsLowGrout(t *testing.T) {
	service, st := newSweep(t)

	st.AppendRing(model.Ring{
		Number: 14, DriveID: seed.OpenDriveID, Stage: model.StageMeasure,
		Pieces: 6, GroutLitres: 400, DeviationMM: 5, Minutes: 130,
	})
	report, err := service.Run(seed.OpenDriveID)
	if err != nil {
		t.Fatalf("Run returned %v", err)
	}
	if len(report.Flags) != 1 {
		t.Fatalf("%d ring(s) were flagged, want 1: %+v", len(report.Flags), report.Flags)
	}
	if report.Flags[0].Number != 14 || report.Flags[0].Reason != "注浆量偏低" {
		t.Errorf("the flag = %+v", report.Flags[0])
	}
	if report.Flags[0].GroutLitres != 400 {
		t.Errorf("the flag reports %d litre(s)", report.Flags[0].GroutLitres)
	}
}

func TestRunFlagsAnUnfinishedRing(t *testing.T) {
	service, st := newSweep(t)

	st.AppendRing(model.Ring{
		Number: 15, DriveID: seed.OpenDriveID, Stage: model.StageGrout,
		Pieces: 6, GroutLitres: 3200, DeviationMM: 4, Minutes: 100,
	})
	report, err := service.Run(seed.OpenDriveID)
	if err != nil {
		t.Fatalf("Run returned %v", err)
	}
	if len(report.Flags) != 1 {
		t.Fatalf("%d ring(s) were flagged, want 1: %+v", len(report.Flags), report.Flags)
	}
	if report.Flags[0].Reason != "工序未走完" {
		t.Errorf("the flag = %+v", report.Flags[0])
	}
}

func TestRunPrefersTheWorstReason(t *testing.T) {
	service, st := newSweep(t)

	// A ring that is off the line and short of grout is reported for the line.
	st.AppendRing(model.Ring{
		Number: 16, DriveID: seed.OpenDriveID, Stage: model.StageErect,
		Pieces: 6, GroutLitres: 100, DeviationMM: 55, Minutes: 100,
	})
	report, err := service.Run(seed.OpenDriveID)
	if err != nil {
		t.Fatalf("Run returned %v", err)
	}
	if len(report.Flags) != 1 || report.Flags[0].Reason != "偏离设计轴线" {
		t.Errorf("the flags = %+v", report.Flags)
	}
}

func TestRunAllCoversEveryDrive(t *testing.T) {
	service, _ := newSweep(t)

	reports, err := service.RunAll()
	if err != nil {
		t.Fatalf("RunAll returned %v", err)
	}
	if len(reports) != 3 {
		t.Fatalf("%d report(s), want 3", len(reports))
	}
	for i := 1; i < len(reports); i++ {
		if reports[i-1].DriveID >= reports[i].DriveID {
			t.Fatalf("the reports came back as %s then %s", reports[i-1].DriveID, reports[i].DriveID)
		}
	}
	walked, flagged := 0, 0
	for _, report := range reports {
		walked += report.Walked
		flagged += len(report.Flags)
	}
	if walked != 36 || flagged != 9 {
		t.Errorf("the sweeps looked at %d ring(s) and flagged %d", walked, flagged)
	}
}

func TestRunAllOnAnEmptySite(t *testing.T) {
	service := sweep.New(store.New(), 0)

	reports, err := service.RunAll()
	if err != nil {
		t.Fatalf("RunAll returned %v", err)
	}
	if len(reports) != 0 {
		t.Errorf("an empty site gave %d report(s)", len(reports))
	}
	if reports == nil {
		t.Error("an empty site gave no list of reports")
	}
}

func TestMinGroutIsWhatTheReportUses(t *testing.T) {
	service, st := newSweep(t)

	st.AppendRing(model.Ring{
		Number: 17, DriveID: seed.OpenDriveID, Stage: model.StageMeasure,
		Pieces: 6, GroutLitres: sweep.MinGrout, DeviationMM: 3, Minutes: 130,
	})
	report, err := service.Run(seed.OpenDriveID)
	if err != nil {
		t.Fatalf("Run returned %v", err)
	}
	if !report.Clean() {
		t.Errorf("a ring at exactly the least grout was flagged: %+v", report.Flags)
	}

	st.AppendRing(model.Ring{
		Number: 18, DriveID: seed.OpenDriveID, Stage: model.StageMeasure,
		Pieces: 6, GroutLitres: sweep.MinGrout - 1, DeviationMM: 3, Minutes: 130,
	})
	again, err := service.Run(seed.OpenDriveID)
	if err != nil {
		t.Fatalf("Run returned %v", err)
	}
	if len(again.Flags) != 1 || again.Flags[0].Number != 18 {
		t.Errorf("a ring one litre short was not flagged: %+v", again.Flags)
	}
}
