// Package sweep walks the closed rings of a drive and reports the ones that need
// a second look.
//
// The rings are handed from a producer to a collector over a channel. The channel
// has exactly one owner, the producer, and the producer closes it exactly once on
// its way out: a channel that is closed twice panics, which takes the whole
// process down, and the empty input path is the one that is easiest to close
// twice by accident.
package sweep

import (
	"sort"
	"sync"

	"shield/internal/errs"
	"shield/internal/model"
	"shield/internal/store"
)

// Service sweeps the drive record.
type Service struct {
	store *store.Store
	// workers is how many rings are looked at at a time.
	workers int
}

// DefaultWorkers is how many rings are looked at at a time.
const DefaultWorkers = 3

// New builds a sweep service.
func New(st *store.Store, workers int) *Service {
	if workers <= 0 {
		workers = DefaultWorkers
	}
	return &Service{store: st, workers: workers}
}

// Flag is one ring that needs a second look.
type Flag struct {
	// Number is the ring number.
	Number  int    `json:"number"`
	DriveID string `json:"drive_id"`
	// Reason says why the ring was flagged.
	Reason string `json:"reason"`
	// DeviationMM is how far the ring sits off the design line.
	DeviationMM int `json:"deviation_mm"`
	// GroutLitres is how much grout went in behind it.
	GroutLitres int `json:"grout_litres"`
}

// Report is what one sweep produced.
type Report struct {
	DriveID string `json:"drive_id"`
	// Walked is how many rings the sweep looked at.
	Walked int `json:"walked"`
	// Flags lists the rings that need a second look, by ring number.
	Flags []Flag `json:"flags"`
	// Workers is how many rings were looked at at a time.
	Workers int `json:"workers"`
}

// Clean reports whether the sweep found nothing to look at again.
func (r Report) Clean() bool {
	return len(r.Flags) == 0
}

// MinGrout is the least grout a ring of any size may have taken.
const MinGrout = 900

// reasonFor says why a ring needs a second look, or returns an empty string when
// it does not.
func reasonFor(ring model.Ring) string {
	switch {
	case !ring.WithinTolerance():
		return "偏离设计轴线"
	case ring.GroutLitres < MinGrout:
		return "注浆量偏低"
	case !ring.Closed():
		return "工序未走完"
	default:
		return ""
	}
}

// produce sends every ring of a drive down a channel and closes it once.
//
// The producer owns the channel, so the close is deferred here and nowhere else;
// that holds for the empty input path too, which returns early without sending
// anything.
func (s *Service) produce(driveID string) <-chan model.Ring {
	out := make(chan model.Ring)
	rings := s.store.Rings(driveID)

	go func() {
		defer close(out)
		if len(rings) == 0 {
			return
		}
		for _, ring := range rings {
			out <- ring
		}
	}()
	return out
}

// Run sweeps the closed rings of one drive.
func (s *Service) Run(driveID string) (Report, error) {
	if driveID == "" {
		return Report{}, errs.New(errs.CodeBadRequest, "sweep: no drive")
	}
	if _, err := s.store.Drive(driveID); err != nil {
		return Report{}, err
	}

	rings := s.produce(driveID)
	report := Report{DriveID: driveID, Flags: make([]Flag, 0, 4), Workers: s.workers}

	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < s.workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ring := range rings {
				reason := reasonFor(ring)
				mu.Lock()
				report.Walked++
				if reason != "" {
					report.Flags = append(report.Flags, Flag{
						Number:      ring.Number,
						DriveID:     ring.DriveID,
						Reason:      reason,
						DeviationMM: ring.DeviationMM,
						GroutLitres: ring.GroutLitres,
					})
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	sort.Slice(report.Flags, func(i, j int) bool {
		return report.Flags[i].Number < report.Flags[j].Number
	})
	return report, nil
}

// RunAll sweeps every drive on the books, by drive identifier.
func (s *Service) RunAll() ([]Report, error) {
	drives := s.store.ListDrives(store.DriveFilter{})
	out := make([]Report, 0, len(drives))
	for _, drive := range drives {
		report, err := s.Run(drive.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, report)
	}
	return out, nil
}
