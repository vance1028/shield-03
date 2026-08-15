// Package tally adds the closed rings up.
//
// Every report below groups the rings it walks into rows that are discovered as
// it goes, so the row slice grows with append while the walk is still running and
// an earlier row is written to again and again. A row therefore has to be reached
// through the slice by its index: append may move the backing array, and a
// pointer taken before the move would go on writing into the array that was left
// behind, so everything booked through it afterwards would be lost.
package tally

import (
	"fmt"
	"sort"

	"shield/internal/errs"
	"shield/internal/model"
	"shield/internal/store"
)

// Service adds the rings up.
type Service struct {
	store *store.Store
}

// New builds a tally service.
func New(st *store.Store) *Service {
	return &Service{store: st}
}

// DevRow is one band of deviation from the design line.
type DevRow struct {
	// FromMM is the smallest deviation of the band, as an absolute value.
	FromMM int `json:"from_mm"`
	// ToMM is the largest deviation of the band, as an absolute value.
	ToMM int `json:"to_mm"`
	// Label is the span the log prints.
	Label string `json:"label"`
	// Rings is how many rings fall into the band.
	Rings int `json:"rings"`
	// GroutLitres is how much grout went in behind them.
	GroutLitres int `json:"grout_litres"`
	// Pieces is how many segment pieces went into them.
	Pieces int `json:"pieces"`
	// Minutes is how long they took in total.
	Minutes int `json:"minutes"`
	// OverTolerance is how many of them sit outside tolerance.
	OverTolerance int `json:"over_tolerance"`
	// WorstDeviationMM is the signed deviation of the worst ring of the band.
	WorstDeviationMM int `json:"worst_deviation_mm"`
}

// AverageMinutes returns how long a ring of the band took on average.
func (d DevRow) AverageMinutes() int {
	if d.Rings == 0 {
		return 0
	}
	return d.Minutes / d.Rings
}

// DefaultWidth is how wide one deviation band is when the caller does not say.
const DefaultWidth = 10

// ByDeviation groups the rings of a drive into bands of width millimetres of
// deviation each, the closest to the design line first.
//
// The rings come in the order they were closed and the drive swings from one side
// of the line to the other as it advances, so a band that turned up early is
// written to again long after later bands were appended.
func (s *Service) ByDeviation(driveID string, width int) ([]DevRow, error) {
	if width <= 0 {
		width = DefaultWidth
	}
	rows := make([]DevRow, 0)
	index := map[int]int{}

	for _, ring := range s.store.Rings(driveID) {
		if ring.Number <= 0 {
			return nil, errs.New(errs.CodeBadRequest,
				"ring %d of drive %s: number must be positive", ring.Number, ring.DriveID)
		}
		band := absInt(ring.DeviationMM) / width
		at, ok := index[band]
		if !ok {
			from := band * width
			to := (band+1)*width - 1
			rows = append(rows, DevRow{
				FromMM: from,
				ToMM:   to,
				Label:  fmt.Sprintf("%d-%d mm", from, to),
			})
			at = len(rows) - 1
			index[band] = at
		}
		// The row is reached through the slice, because append above may have
		// moved the backing array since this band first turned up.
		rows[at].Rings++
		rows[at].GroutLitres += ring.GroutLitres
		rows[at].Pieces += ring.Pieces
		rows[at].Minutes += ring.Minutes
		if !ring.WithinTolerance() {
			rows[at].OverTolerance++
		}
		if absInt(ring.DeviationMM) > absInt(rows[at].WorstDeviationMM) {
			rows[at].WorstDeviationMM = ring.DeviationMM
		}
	}

	sort.Slice(rows, func(i, j int) bool { return rows[i].FromMM < rows[j].FromMM })
	return rows, nil
}

// GroundRow is one ground class's share of the drive record.
type GroundRow struct {
	Ground model.Ground `json:"ground"`
	// GroundLabel is the label the log prints.
	GroundLabel string `json:"ground_label"`
	// Drives is how many drives bored through this ground.
	Drives int `json:"drives"`
	// Rings is how many rings were closed in it.
	Rings int `json:"rings"`
	// GroutLitres is how much grout went in.
	GroutLitres int `json:"grout_litres"`
	// Minutes is how long those rings took.
	Minutes int `json:"minutes"`
	// OverTolerance is how many of them sit outside tolerance.
	OverTolerance int `json:"over_tolerance"`
}

// AverageMinutes returns how long a ring of this ground took on average.
func (g GroundRow) AverageMinutes() int {
	if g.Rings == 0 {
		return 0
	}
	return g.Minutes / g.Rings
}

// ByGround groups every closed ring by the ground class of the stretch it was
// bored in, softest ground first.
//
// The drives are walked in identifier order and two drives far apart in that
// order may well share a ground class, so here too a row that turned up early is
// written to again after later rows were appended.
func (s *Service) ByGround() []GroundRow {
	rows := make([]GroundRow, 0)
	index := map[model.Ground]int{}
	seen := map[model.Ground]map[string]struct{}{}

	for _, drive := range s.store.ListDrives(store.DriveFilter{}) {
		reach, err := s.store.Reach(drive.ReachID)
		if err != nil {
			continue
		}
		at, ok := index[reach.Ground]
		if !ok {
			rows = append(rows, GroundRow{
				Ground:      reach.Ground,
				GroundLabel: model.GroundLabel(reach.Ground),
			})
			at = len(rows) - 1
			index[reach.Ground] = at
			seen[reach.Ground] = map[string]struct{}{}
		}
		if _, held := seen[reach.Ground][drive.ID]; !held {
			seen[reach.Ground][drive.ID] = struct{}{}
			rows[at].Drives++
		}
		for _, ring := range s.store.Rings(drive.ID) {
			rows[at].Rings++
			rows[at].GroutLitres += ring.GroutLitres
			rows[at].Minutes += ring.Minutes
			if !ring.WithinTolerance() {
				rows[at].OverTolerance++
			}
		}
	}

	order := map[model.Ground]int{}
	for i, ground := range model.Grounds() {
		order[ground] = i
	}
	sort.Slice(rows, func(i, j int) bool { return order[rows[i].Ground] < order[rows[j].Ground] })
	return rows
}

// Totals is what a drive record adds up to.
type Totals struct {
	// Rings is how many rings are closed.
	Rings int `json:"rings"`
	// GroutLitres is how much grout went in.
	GroutLitres int `json:"grout_litres"`
	// Pieces is how many segment pieces went in.
	Pieces int `json:"pieces"`
	// Minutes is how long the rings took.
	Minutes int `json:"minutes"`
	// OverTolerance is how many rings sit outside tolerance.
	OverTolerance int `json:"over_tolerance"`
	// Bands is how many deviation bands the rings fall into.
	Bands int `json:"bands"`
}

// Sum adds a drive record up out of its deviation bands.
func (s *Service) Sum(driveID string, width int) (Totals, error) {
	bands, err := s.ByDeviation(driveID, width)
	if err != nil {
		return Totals{}, err
	}
	totals := Totals{Bands: len(bands)}
	for _, band := range bands {
		totals.Rings += band.Rings
		totals.GroutLitres += band.GroutLitres
		totals.Pieces += band.Pieces
		totals.Minutes += band.Minutes
		totals.OverTolerance += band.OverTolerance
	}
	return totals, nil
}

// Worst returns the ring of a drive that sits furthest off the design line.
func (s *Service) Worst(driveID string) (model.Ring, error) {
	rings := s.store.Rings(driveID)
	if len(rings) == 0 {
		return model.Ring{}, errs.New(errs.CodeRingNotFound,
			"drive %s has not closed a ring yet", driveID)
	}
	worst := rings[0]
	for _, ring := range rings[1:] {
		if absInt(ring.DeviationMM) > absInt(worst.DeviationMM) {
			worst = ring
		}
	}
	return worst, nil
}

// absInt returns the absolute value of an int.
func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
