// Package errs carries the failures of the drive in a machine readable form.
//
// Every failure the service reports is a *Coded: it carries a code the console
// and the API both understand, a human readable detail, and optionally the cause
// it grew out of.
//
// Callers must classify a failure with errors.Is against the package level
// failures below.
package errs

import (
	"errors"
	"fmt"
)

// Code names one kind of failure.
type Code string

// The codes the drive reports.
const (
	CodeMachineNotFound Code = "MACHINE_NOT_FOUND"
	CodeMachineIdle     Code = "MACHINE_IDLE"

	CodeDriveNotFound Code = "DRIVE_NOT_FOUND"
	CodeDriveClosed   Code = "DRIVE_CLOSED"
	CodeDriveOpen     Code = "DRIVE_OPEN"

	CodeRingNotFound  Code = "RING_NOT_FOUND"
	CodeRingOutOfTurn Code = "RING_OUT_OF_TURN"

	CodeSegmentNotFound Code = "SEGMENT_NOT_FOUND"
	CodeSegmentShort    Code = "SEGMENT_SHORT"
	CodeSegmentMismatch Code = "SEGMENT_MISMATCH"

	CodeGroutShort   Code = "GROUT_SHORT"
	CodeCutterWorn   Code = "CUTTER_WORN"
	CodeGroundUnsafe Code = "GROUND_UNSAFE"

	CodeBadRequest Code = "BAD_REQUEST"
	CodeCancelled  Code = "CANCELLED"
	CodeBusy       Code = "SITE_BUSY"
)

// Codes returns every code the drive reports, in declaration order.
func Codes() []Code {
	return []Code{
		CodeMachineNotFound, CodeMachineIdle,
		CodeDriveNotFound, CodeDriveClosed, CodeDriveOpen,
		CodeRingNotFound, CodeRingOutOfTurn,
		CodeSegmentNotFound, CodeSegmentShort, CodeSegmentMismatch,
		CodeGroutShort, CodeCutterWorn, CodeGroundUnsafe,
		CodeBadRequest, CodeCancelled, CodeBusy,
	}
}

// Known reports whether value names a code the drive reports.
func Known(value Code) bool {
	for _, code := range Codes() {
		if code == value {
			return true
		}
	}
	return false
}

// Coded is a failure of the drive.
type Coded struct {
	// Code says what kind of failure this is.
	Code Code
	// Detail is the human readable part of the message.
	Detail string
	// cause is the failure this one grew out of, if any.
	cause error
}

// New builds a failure without a cause.
func New(code Code, format string, args ...any) *Coded {
	return &Coded{Code: code, Detail: fmt.Sprintf(format, args...)}
}

// Wrap builds a failure that grew out of cause.
//
// The cause is kept so that errors.Is and errors.As can walk the whole chain.
func Wrap(code Code, cause error, format string, args ...any) *Coded {
	return &Coded{Code: code, Detail: fmt.Sprintf(format, args...), cause: cause}
}

// Error renders the failure.
func (c *Coded) Error() string {
	if c == nil {
		return "<nil>"
	}
	head := string(c.Code)
	if c.Detail != "" {
		head += ": " + c.Detail
	}
	if c.cause != nil {
		return head + ": " + c.cause.Error()
	}
	return head
}

// Unwrap returns the failure this one grew out of.
func (c *Coded) Unwrap() error {
	if c == nil {
		return nil
	}
	return c.cause
}

// Is reports whether target describes the same failure as c.
func (c *Coded) Is(target error) bool {
	if c == nil {
		return false
	}
	other, ok := target.(*Coded)
	if !ok {
		return false
	}
	return c.Code == other.Code
}

// The failures callers compare against with errors.Is.
var (
	MachineNotFound = &Coded{Code: CodeMachineNotFound}
	MachineIdle     = &Coded{Code: CodeMachineIdle}

	DriveNotFound = &Coded{Code: CodeDriveNotFound}
	DriveClosed   = &Coded{Code: CodeDriveClosed}
	DriveOpen     = &Coded{Code: CodeDriveOpen}

	RingNotFound  = &Coded{Code: CodeRingNotFound}
	RingOutOfTurn = &Coded{Code: CodeRingOutOfTurn}

	SegmentNotFound = &Coded{Code: CodeSegmentNotFound}
	SegmentShort    = &Coded{Code: CodeSegmentShort}
	SegmentMismatch = &Coded{Code: CodeSegmentMismatch}

	GroutShort   = &Coded{Code: CodeGroutShort}
	CutterWorn   = &Coded{Code: CodeCutterWorn}
	GroundUnsafe = &Coded{Code: CodeGroundUnsafe}

	BadRequest = &Coded{Code: CodeBadRequest}
	Cancelled  = &Coded{Code: CodeCancelled}
	Busy       = &Coded{Code: CodeBusy}
)

// CodeOf returns the code of the outermost coded failure in the chain of err,
// or an empty code when there is none.
func CodeOf(err error) Code {
	var coded *Coded
	if errors.As(err, &coded) && coded != nil {
		return coded.Code
	}
	return ""
}

// DetailOf returns the detail of the outermost coded failure in the chain.
func DetailOf(err error) string {
	var coded *Coded
	if errors.As(err, &coded) && coded != nil {
		return coded.Detail
	}
	return ""
}

// Retryable reports whether err is worth another attempt.
func Retryable(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, Busy) || errors.Is(err, GroutShort)
}

// NotFound reports whether err says that something does not exist.
func NotFound(err error) bool {
	if err == nil {
		return false
	}
	for _, missing := range []*Coded{
		MachineNotFound, DriveNotFound, RingNotFound, SegmentNotFound,
	} {
		if errors.Is(err, missing) {
			return true
		}
	}
	return false
}
