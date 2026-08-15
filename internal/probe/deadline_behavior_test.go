package probe_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"shield/internal/errs"
	"shield/internal/model"
	"shield/internal/probe"
	"shield/internal/seed"
	"shield/internal/store"
)

// The context of a round belongs to the caller of that round. A runner that kept
// a context of its own would answer every later round under whatever the runner
// was built with, and the caller's deadline and the caller's cancellation would
// have no effect at all.

// newSite loads the demo data set.
func newSite(t *testing.T) *store.Store {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	return st
}

// countingCheck hands back a check that counts how often it ran.
func countingCheck(calls *int) probe.Check {
	return func(ctx context.Context, _ model.Reach, _ int) (int, error) {
		if err := ctx.Err(); err != nil {
			return 0, errs.Wrap(errs.CodeCancelled, err, "check")
		}
		*calls++
		return 1, nil
	}
}

// slowCheck hands back a check that waits for the context or for a delay.
func slowCheck(delay time.Duration, calls *int) probe.Check {
	return func(ctx context.Context, _ model.Reach, _ int) (int, error) {
		*calls++
		select {
		case <-ctx.Done():
			return 0, errs.Wrap(errs.CodeCancelled, ctx.Err(), "check")
		case <-time.After(delay):
			return 1, nil
		}
	}
}

func TestRoundDeadlineRefusesACallerThatIsAlreadyGone(t *testing.T) {
	st := newSite(t)
	calls := 0
	runner := probe.NewRunner(st, countingCheck(&calls), probe.Config{})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	result, err := runner.Round(ctx, seed.OpenDriveID, 3)
	if err == nil {
		t.Fatal("a round for a caller that is already gone went through")
	}
	if !errors.Is(err, errs.Cancelled) {
		t.Errorf("the failure = %v, want a cancelled failure", err)
	}
	if calls != 0 {
		t.Errorf("the check ran %d time(s) for a caller that is already gone, want 0", calls)
	}
	if result.Checked != 0 {
		t.Errorf("the round checked %d ring(s), want 0", result.Checked)
	}
}

func TestRoundDeadlineStopsWhenTheCallerGivesUp(t *testing.T) {
	st := newSite(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// The caller gives up while the round is still walking the rings.
	calls := 0
	check := func(_ context.Context, _ model.Reach, _ int) (int, error) {
		calls++
		if calls == 2 {
			cancel()
		}
		return 1, nil
	}
	runner := probe.NewRunner(st, check, probe.Config{})

	result, err := runner.Round(ctx, seed.OpenDriveID, 8)
	if err != nil {
		t.Fatalf("Round returned %v", err)
	}
	if result.Code != errs.CodeCancelled {
		t.Errorf("the round stopped with %q, want %q", result.Code, errs.CodeCancelled)
	}
	if result.Checked != 2 {
		t.Errorf("the round checked %d ring(s), want 2: it has to stop once the caller is gone",
			result.Checked)
	}
	if calls != 2 {
		t.Errorf("the check ran %d time(s), want 2", calls)
	}
}

func TestRoundDeadlineBoundsTheWholeRound(t *testing.T) {
	st := newSite(t)
	calls := 0
	// Every ring takes far longer than the caller is willing to wait.
	runner := probe.NewRunner(st, slowCheck(2*time.Second, &calls), probe.Config{})

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()

	started := time.Now()
	result, err := runner.Round(ctx, seed.OpenDriveID, 6)
	if err != nil && !errors.Is(err, errs.Cancelled) {
		t.Fatalf("Round returned %v", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("the round ran for %v even though the caller allowed 40ms", elapsed)
	}
	if result.Checked >= 6 {
		t.Errorf("the round checked %d ring(s) inside its 40ms budget", result.Checked)
	}
	if result.Code == "" {
		t.Error("the round reported no failure even though the caller's deadline passed")
	}
}

func TestRoundDeadlineReachesTheCheckItself(t *testing.T) {
	st := newSite(t)
	calls := 0
	runner := probe.NewRunner(st, slowCheck(2*time.Second, &calls), probe.Config{})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	result, _ := runner.Round(ctx, seed.OpenDriveID, 2)
	if calls == 0 {
		t.Fatal("the check never ran")
	}
	// The check is given a slice of the caller's context, so it comes back as soon
	// as the caller's deadline passes instead of sitting out its own delay.
	if result.Checked != 0 {
		t.Errorf("the round checked %d ring(s), want 0: the check has to see the caller's deadline",
			result.Checked)
	}
	if len(result.Rings) == 0 {
		t.Fatal("the round reported nothing about the ring it tried")
	}
	if last := result.Rings[len(result.Rings)-1]; last.Checked() {
		t.Errorf("the last ring came back as checked: %+v", last)
	}
}

func TestRoundDeadlineOfAFreshCallerIsNotSpent(t *testing.T) {
	st := newSite(t)
	calls := 0
	runner := probe.NewRunner(st, countingCheck(&calls), probe.Config{})

	// One caller gives up. That must not touch the next caller's round.
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := runner.Round(gone, seed.OpenDriveID, 3); err == nil {
		t.Fatal("a round for a caller that is already gone went through")
	}

	result, err := runner.Round(context.Background(), seed.OpenDriveID, 3)
	if err != nil {
		t.Fatalf("the next round returned %v", err)
	}
	if result.Checked != 3 {
		t.Errorf("the next round checked %d ring(s), want 3", result.Checked)
	}
	if result.Code != "" {
		t.Errorf("the next round stopped with %q", result.Code)
	}
}

func TestRoundDeadlineGoesThroughForAPatientCaller(t *testing.T) {
	st := newSite(t)
	calls := 0
	runner := probe.NewRunner(st, countingCheck(&calls), probe.Config{})

	result, err := runner.Round(context.Background(), seed.OpenDriveID, 4)
	if err != nil {
		t.Fatalf("Round returned %v", err)
	}
	if result.Checked != 4 || result.Findings != 4 {
		t.Fatalf("the round = %+v", result)
	}
	if calls != 4 {
		t.Errorf("the check ran %d time(s), want 4", calls)
	}
	for _, ring := range result.Rings {
		if !ring.Checked() {
			t.Errorf("ring %d came back as not checked: %+v", ring.Number, ring)
		}
	}
}

func TestRoundDeadlineRefusesABadCount(t *testing.T) {
	st := newSite(t)
	calls := 0
	runner := probe.NewRunner(st, countingCheck(&calls), probe.Config{})

	for _, count := range []int{0, -1, -9} {
		if _, err := runner.Round(context.Background(), seed.OpenDriveID, count); err == nil {
			t.Errorf("a round of %d ring(s) went through", count)
		} else if !errors.Is(err, errs.BadRequest) {
			t.Errorf("a round of %d ring(s) reported %v", count, err)
		}
	}
	if calls != 0 {
		t.Errorf("the check ran %d time(s) for a bad count, want 0", calls)
	}
}

func TestRoundDeadlineRefusesAMissingDrive(t *testing.T) {
	st := newSite(t)
	calls := 0
	runner := probe.NewRunner(st, countingCheck(&calls), probe.Config{})

	if _, err := runner.Round(context.Background(), "DR-9999", 2); !errors.Is(err, errs.DriveNotFound) {
		t.Errorf("a round on a drive that does not exist reported %v", err)
	}
}
