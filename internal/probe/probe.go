// Package probe runs the ground checks a drive has to pass before it may bore on.
//
// A check can take a while, so every call takes the caller's context and hands it
// down to the check. The context belongs to the call, not to the service: a
// service that kept a context of its own would answer every later call under the
// deadline and the cancellation of whoever built it, and the caller's own
// deadline would have no effect at all.
package probe

import (
	"context"
	"time"

	"shield/internal/errs"
	"shield/internal/model"
	"shield/internal/store"
)

// Check runs one ground check of one ring and reports how many findings it
// turned up.
type Check func(ctx context.Context, reach model.Reach, number int) (int, error)

// Config tunes a runner.
type Config struct {
	// PerRing is how long one ring's check may take.
	PerRing time.Duration
}

// DefaultPerRing is how long one ring's check may take when the caller does not
// say.
const DefaultPerRing = 2 * time.Second

// Runner runs the ground checks.
//
// The runner holds no context of its own; every method takes the caller's.
type Runner struct {
	store  *store.Store
	check  Check
	config Config
}

// NewRunner builds a runner.
func NewRunner(st *store.Store, check Check, config Config) *Runner {
	if config.PerRing <= 0 {
		config.PerRing = DefaultPerRing
	}
	return &Runner{store: st, check: check, config: config}
}

// Finding is what the check turned up for one ring.
type Finding struct {
	// Number is the ring number that was checked.
	Number int `json:"number"`
	// Findings is how many things the check turned up.
	Findings int `json:"findings"`
	// Code is the code of the failure that stopped the check, empty when it ran.
	Code errs.Code `json:"code,omitempty"`
	// Detail is the human readable part of that failure.
	Detail string `json:"detail,omitempty"`
}

// Checked reports whether the ring was really checked.
func (f Finding) Checked() bool {
	return f.Code == ""
}

// Result is what one round of checks produced.
type Result struct {
	DriveID string `json:"drive_id"`
	// Asked is how many rings the caller asked to have checked.
	Asked int `json:"asked"`
	// Checked is how many rings were really checked.
	Checked int `json:"checked"`
	// Findings is how many things the round turned up in total.
	Findings int `json:"findings"`
	// Rings lists what came of every ring the round touched.
	Rings []Finding `json:"rings"`
	// Code is the code of the failure that stopped the round, empty when it went
	// through.
	Code errs.Code `json:"code,omitempty"`
	// Detail is the human readable part of that failure.
	Detail string `json:"detail,omitempty"`
}

// Round runs the ground check over the next count rings of a drive.
//
// The context is the caller's: its deadline bounds the whole round and each
// ring's check is given a slice of it, and a cancelled caller stops the round
// between rings.
func (r *Runner) Round(ctx context.Context, driveID string, count int) (Result, error) {
	result := Result{DriveID: driveID, Asked: count, Rings: make([]Finding, 0)}
	if count <= 0 {
		return result, errs.New(errs.CodeBadRequest, "round: count must be positive")
	}
	if r.check == nil {
		return result, errs.New(errs.CodeBadRequest, "round: no check was fitted")
	}
	if err := ctx.Err(); err != nil {
		return result, errs.Wrap(errs.CodeCancelled, err, "round: the caller is gone")
	}

	drive, err := r.store.Drive(driveID)
	if err != nil {
		return result, err
	}
	reach, err := r.store.Reach(drive.ReachID)
	if err != nil {
		return result, err
	}

	for i := 0; i < count; i++ {
		// The caller may give up at any point, so the round asks between rings.
		if err := ctx.Err(); err != nil {
			result.Code = errs.CodeCancelled
			result.Detail = err.Error()
			break
		}

		number := drive.RingsDone - count + 1 + i
		if number <= 0 {
			continue
		}

		findings, err := r.one(ctx, reach, number)
		if err != nil {
			result.Rings = append(result.Rings, Finding{
				Number: number,
				Code:   codeOf(err),
				Detail: err.Error(),
			})
			result.Code = codeOf(err)
			result.Detail = err.Error()
			break
		}
		result.Rings = append(result.Rings, Finding{Number: number, Findings: findings})
		result.Checked++
		result.Findings += findings
	}
	return result, nil
}

// one runs the check of a single ring under a slice of the caller's context.
//
// The per ring deadline hangs off the context that was handed in, so a caller
// who gives up cuts the ring's check short as well.
func (r *Runner) one(ctx context.Context, reach model.Reach, number int) (int, error) {
	ringCtx, cancel := context.WithTimeout(ctx, r.config.PerRing)
	defer cancel()
	return r.check(ringCtx, reach, number)
}

// codeOf names the failure of a check.
func codeOf(err error) errs.Code {
	if code := errs.CodeOf(err); code != "" {
		return code
	}
	return errs.CodeCancelled
}
