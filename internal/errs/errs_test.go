package errs_test

import (
	"errors"
	"fmt"
	"testing"

	"shield/internal/errs"
)

func TestCodesAreAllKnown(t *testing.T) {
	codes := errs.Codes()
	if len(codes) != 16 {
		t.Fatalf("the drive reports %d code(s), want 16", len(codes))
	}
	seen := map[errs.Code]bool{}
	for _, code := range codes {
		if seen[code] {
			t.Errorf("the code %s is listed twice", code)
		}
		seen[code] = true
		if !errs.Known(code) {
			t.Errorf("the code %s is not known", code)
		}
	}
	if errs.Known("NOT_A_CODE") {
		t.Error("an invented code counts as known")
	}
	if errs.Known("") {
		t.Error("the empty code counts as known")
	}
}

func TestNewCarriesTheCodeAndDetail(t *testing.T) {
	err := errs.New(errs.CodeRingNotFound, "drive %s has no ring %d", "DR-0001", 44)
	if err.Code != errs.CodeRingNotFound {
		t.Errorf("Code = %q", err.Code)
	}
	if err.Detail != "drive DR-0001 has no ring 44" {
		t.Errorf("Detail = %q", err.Detail)
	}
	if got := err.Error(); got != "RING_NOT_FOUND: drive DR-0001 has no ring 44" {
		t.Errorf("Error = %q", got)
	}
	if err.Unwrap() != nil {
		t.Error("a failure without a cause unwraps to something")
	}
}

func TestWrapKeepsTheCause(t *testing.T) {
	inner := errs.New(errs.CodeSegmentShort, "only 2 piece(s) left")
	outer := errs.Wrap(errs.CodeBadRequest, inner, "close ring %d", 7)

	if outer.Unwrap() != error(inner) {
		t.Error("the wrapper does not unwrap to its cause")
	}
	if got := outer.Error(); got != "BAD_REQUEST: close ring 7: SEGMENT_SHORT: only 2 piece(s) left" {
		t.Errorf("Error = %q", got)
	}
	if !errors.Is(outer, errs.BadRequest) {
		t.Error("the wrapper is not its own code")
	}
	if !errors.Is(outer, errs.SegmentShort) {
		t.Error("the wrapper does not carry its cause's code")
	}
}

func TestIsMatchesByCode(t *testing.T) {
	for _, code := range errs.Codes() {
		err := errs.New(code, "raised")
		matched := 0
		for _, other := range errs.Codes() {
			if errors.Is(err, errs.New(other, "asked")) {
				matched++
				if other != code {
					t.Errorf("a %s failure matches %s", code, other)
				}
			}
		}
		if matched != 1 {
			t.Errorf("a %s failure matched %d code(s), want 1", code, matched)
		}
	}
}

func TestIsAgainstSomethingElse(t *testing.T) {
	err := errs.New(errs.CodeBusy, "no crew")
	if errors.Is(err, errors.New("no crew")) {
		t.Error("a coded failure matches a plain failure")
	}
	var nilCoded *errs.Coded
	if nilCoded.Is(errs.Busy) {
		t.Error("a nil failure matches something")
	}
	if got := nilCoded.Error(); got != "<nil>" {
		t.Errorf("the nil failure renders as %q", got)
	}
	if nilCoded.Unwrap() != nil {
		t.Error("a nil failure unwraps to something")
	}
}

func TestCodeOfAndDetailOf(t *testing.T) {
	deep := errs.Wrap(errs.CodeGroundUnsafe,
		errs.Wrap(errs.CodeCutterWorn, errs.New(errs.CodeBusy, "innermost"), "middle"),
		"outermost")

	if got := errs.CodeOf(deep); got != errs.CodeGroundUnsafe {
		t.Errorf("CodeOf = %q, want the outermost code", got)
	}
	if got := errs.DetailOf(deep); got != "outermost" {
		t.Errorf("DetailOf = %q", got)
	}
	if got := errs.CodeOf(nil); got != "" {
		t.Errorf("CodeOf(nil) = %q", got)
	}
	if got := errs.CodeOf(errors.New("plain")); got != "" {
		t.Errorf("CodeOf of a plain failure = %q", got)
	}
	if got := errs.DetailOf(errors.New("plain")); got != "" {
		t.Errorf("DetailOf of a plain failure = %q", got)
	}
}

func TestCodeOfThroughAForeignWrapper(t *testing.T) {
	err := fmt.Errorf("read the log: %w", errs.New(errs.CodeRingOutOfTurn, "ring 41"))
	if got := errs.CodeOf(err); got != errs.CodeRingOutOfTurn {
		t.Errorf("CodeOf = %q", got)
	}
	if !errors.Is(err, errs.RingOutOfTurn) {
		t.Error("the failure does not carry its code through a foreign wrapper")
	}
}

func TestRetryable(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{nil, false},
		{errs.New(errs.CodeBusy, "no crew"), true},
		{errs.New(errs.CodeGroutShort, "grout plant down"), true},
		{errs.New(errs.CodeRingNotFound, "no ring"), false},
		{errs.Wrap(errs.CodeBadRequest, errs.New(errs.CodeBusy, "no crew"), "outer"), true},
		{errors.New("plain"), false},
	}
	for _, tc := range cases {
		if got := errs.Retryable(tc.err); got != tc.want {
			t.Errorf("Retryable(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}

func TestNotFound(t *testing.T) {
	missing := []errs.Code{
		errs.CodeMachineNotFound, errs.CodeDriveNotFound,
		errs.CodeRingNotFound, errs.CodeSegmentNotFound,
	}
	for _, code := range missing {
		if !errs.NotFound(errs.New(code, "gone")) {
			t.Errorf("a %s failure does not count as missing", code)
		}
	}
	for _, code := range []errs.Code{errs.CodeBusy, errs.CodeBadRequest, errs.CodeCutterWorn} {
		if errs.NotFound(errs.New(code, "raised")) {
			t.Errorf("a %s failure counts as missing", code)
		}
	}
	if errs.NotFound(nil) {
		t.Error("nil counts as missing")
	}
}

func TestAsReachesTheCodedFailure(t *testing.T) {
	err := fmt.Errorf("outer: %w", errs.Wrap(errs.CodeDriveClosed,
		errs.New(errs.CodeBusy, "inner"), "middle"))

	var coded *errs.Coded
	if !errors.As(err, &coded) {
		t.Fatal("As did not reach the coded failure")
	}
	if coded.Code != errs.CodeDriveClosed {
		t.Errorf("As reached %q, want the outermost coded failure", coded.Code)
	}
}
