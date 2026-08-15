// Package seed loads the demo data set so the HTTP API and the console are usable
// without an external database.
package seed

import (
	"shield/internal/errs"
	"shield/internal/model"
	"shield/internal/store"
)

// Facts the whole service reports.
const (
	// OpenDriveID is the drive the data set leaves half bored.
	OpenDriveID = "DR-0001"
	// ClosedDriveID is the drive the data set leaves finished.
	ClosedDriveID = "DR-0002"
	// PausedDriveID is the drive the data set leaves on hold.
	PausedDriveID = "DR-0003"
	// IdleMachineID is the machine that is out of service.
	IdleMachineID = "TBM-04"
	// WornMachineID is the machine whose cutter head is past its life.
	WornMachineID = "TBM-03"
)

// Machines returns the shield machines on the site.
func Machines() []model.Machine {
	return []model.Machine{
		{ID: "TBM-01", Name: "开路先锋", DiameterMM: 6400,
			Grounds: []model.Ground{model.GroundSoft, model.GroundMixed}, CutterHours: 180},
		{ID: "TBM-02", Name: "穿江号", DiameterMM: 6400,
			Grounds: []model.Ground{model.GroundSoft}, CutterHours: 420},
		{ID: WornMachineID, Name: "破岩者", DiameterMM: 8600,
			Grounds: []model.Ground{model.GroundMixed, model.GroundRock}, CutterHours: 640},
		{ID: IdleMachineID, Name: "备用机", DiameterMM: 6400,
			Grounds:     []model.Ground{model.GroundSoft, model.GroundMixed, model.GroundRock},
			CutterHours: 60, Idle: true},
	}
}

// Segments returns the lining segments in the yard.
func Segments() []model.Segment {
	return []model.Segment{
		{Code: "SG-64A", Name: "六四标准环", DiameterMM: 6400, PerRing: 6, Pieces: 240, TonsPerPiece: 4},
		{Code: "SG-64B", Name: "六四加强环", DiameterMM: 6400, PerRing: 6, Pieces: 60, TonsPerPiece: 5},
		{Code: "SG-86A", Name: "八六标准环", DiameterMM: 8600, PerRing: 8, Pieces: 240, TonsPerPiece: 7},
		{Code: "SG-86B", Name: "八六加强环", DiameterMM: 8600, PerRing: 8, Pieces: 16, TonsPerPiece: 9},
	}
}

// Reaches returns the stretches of the alignment.
func Reaches() []model.Reach {
	return []model.Reach{
		{ID: "RC-01", Name: "始发段", Ground: model.GroundSoft, Rings: 24, CoverM: 11},
		{ID: "RC-02", Name: "过江段", Ground: model.GroundSoft, Rings: 40, CoverM: 18, Restricted: true},
		{ID: "RC-03", Name: "老城区段", Ground: model.GroundMixed, Rings: 30, CoverM: 8, Restricted: true},
		{ID: "RC-04", Name: "岩层段", Ground: model.GroundRock, Rings: 18, CoverM: 26},
		{ID: "RC-05", Name: "接收段", Ground: model.GroundMixed, Rings: 12, CoverM: 9},
	}
}

// Shifts returns the work shifts of the site.
func Shifts() []model.Shift {
	return []model.Shift{
		{ID: "SH-A", Name: "白班", StartHour: 8, Hours: 8, Crew: 18},
		{ID: "SH-B", Name: "小夜班", StartHour: 16, Hours: 8, Crew: 15},
		{ID: "SH-C", Name: "大夜班", StartHour: 0, Hours: 8, Crew: 12},
	}
}

// driveRow is one seeded drive.
type driveRow struct {
	id          string
	machineID   string
	reachID     string
	state       model.DriveState
	segmentCode string
	rings       int
	note        string
	tags        string
}

// driveRows returns the drives the site office already opened.
func driveRows() []driveRow {
	return []driveRow{
		{
			id: OpenDriveID, machineID: "TBM-01", reachID: "RC-02",
			state: model.DriveOpen, segmentCode: "SG-64A", rings: 13,
			note: "过江段推进中，土压稳定", tags: "过江,夜间限速,重点监测",
		},
		{
			id: ClosedDriveID, machineID: WornMachineID, reachID: "RC-04",
			state: model.DriveClosed, segmentCode: "SG-86A", rings: 18,
			note: "岩层段贯通", tags: "已贯通",
		},
		{
			id: PausedDriveID, machineID: "TBM-02", reachID: "RC-01",
			state: model.DrivePaused, segmentCode: "SG-64A", rings: 5,
			note: "等待管片到场", tags: "",
		},
	}
}

// ringRow is one seeded closed ring.
type ringRow struct {
	driveID   string
	number    int
	pieces    int
	grout     int
	deviation int
	minutes   int
	stage     model.Stage
}

// ringRows returns the rings the seeded drives already closed.
//
// The rings of a drive swing from one side of the design line to the other as it
// advances, so the deviation bands of a drive are entered, left and entered again
// as the record is walked.
func ringRows() []ringRow {
	rows := make([]ringRow, 0, 36)
	for i := 1; i <= 13; i++ {
		rows = append(rows, ringRow{
			driveID: OpenDriveID, number: i, pieces: 6,
			grout: 3200, deviation: deviation(6, i), minutes: 130,
			stage: model.StageMeasure,
		})
	}
	for i := 1; i <= 18; i++ {
		rows = append(rows, ringRow{
			driveID: ClosedDriveID, number: i, pieces: 8,
			grout: 2580, deviation: deviation(17, i), minutes: 170,
			stage: model.StageMeasure,
		})
	}
	for i := 1; i <= 5; i++ {
		rows = append(rows, ringRow{
			driveID: PausedDriveID, number: i, pieces: 6,
			grout: 3200, deviation: deviation(6, i), minutes: 90,
			stage: model.StageMeasure,
		})
	}
	return rows
}

// deviation lays the rings out on both sides of the design line.
func deviation(step, number int) int {
	magnitude := step + (number%4)*step/2
	if number%2 == 0 {
		return -magnitude
	}
	return magnitude
}

// Load writes the demo data set into the store.
func Load(st *store.Store) error {
	for _, machine := range Machines() {
		if err := st.PutMachine(machine); err != nil {
			return errs.Wrap(errs.CodeBadRequest, err, "seed machine %s", machine.ID)
		}
	}
	for _, segment := range Segments() {
		if err := st.PutSegment(segment); err != nil {
			return errs.Wrap(errs.CodeBadRequest, err, "seed segment %s", segment.Code)
		}
	}
	for _, reach := range Reaches() {
		if err := st.PutReach(reach); err != nil {
			return errs.Wrap(errs.CodeBadRequest, err, "seed reach %s", reach.ID)
		}
	}
	for _, shift := range Shifts() {
		if err := st.PutShift(shift); err != nil {
			return errs.Wrap(errs.CodeBadRequest, err, "seed shift %s", shift.ID)
		}
	}
	for _, row := range driveRows() {
		// Take the identifier off the store rather than trusting the row, so the
		// sequence moves along with the data set and a drive opened later can
		// never be handed an identifier the demo data set already uses.
		if id := st.NextDriveID(); id != row.id {
			return errs.New(errs.CodeBadRequest,
				"seed drive %s: the store handed out %s", row.id, id)
		}
		if err := st.PutDrive(&model.Drive{
			ID:          row.id,
			MachineID:   row.machineID,
			ReachID:     row.reachID,
			State:       row.state,
			SegmentCode: row.segmentCode,
			RingsDone:   row.rings,
			Note:        row.note,
			Tags:        row.tags,
		}); err != nil {
			return errs.Wrap(errs.CodeBadRequest, err, "seed drive %s", row.id)
		}
	}
	for _, row := range ringRows() {
		if err := st.TakePieces(segmentOf(row.driveID), row.pieces); err != nil {
			return errs.Wrap(errs.CodeBadRequest, err, "seed ring %d", row.number)
		}
		st.AppendRing(model.Ring{
			Number:      row.number,
			DriveID:     row.driveID,
			Stage:       row.stage,
			Pieces:      row.pieces,
			GroutLitres: row.grout,
			DeviationMM: row.deviation,
			Minutes:     row.minutes,
		})
	}
	return nil
}

// segmentOf returns the segment code a seeded drive erects.
func segmentOf(driveID string) string {
	for _, row := range driveRows() {
		if row.id == driveID {
			return row.segmentCode
		}
	}
	return ""
}
