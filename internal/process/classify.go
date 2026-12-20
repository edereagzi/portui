package process

import (
	"errors"
	"io/fs"
	"os"
	"syscall"

	gprocess "github.com/shirou/gopsutil/v4/process"
)

// ErrorClass is what an OS error from reading or signaling a process means
// for portui.
type ErrorClass uint8

const (
	// ClassOther is any error that doesn't mean the process is gone or that
	// access was refused.
	ClassOther ErrorClass = iota
	// ClassGone means the process no longer exists.
	ClassGone
	// ClassPermissionDenied means the OS refused portui access to the process.
	ClassPermissionDenied
)

func (c ErrorClass) String() string {
	switch c {
	case ClassGone:
		return "gone"
	case ClassPermissionDenied:
		return "permission denied"
	default:
		return "other"
	}
}

var (
	// ErrGone marks an error the process layer classified as ClassGone.
	ErrGone = errors.New("process is gone")
	// ErrPermissionDenied marks an error the process layer classified as
	// ClassPermissionDenied.
	ErrPermissionDenied = errors.New("permission denied")
)

// windowsErrorInvalidParameter is ERROR_INVALID_PARAMETER, which Windows
// returns when opening a PID that no longer exists. The syscall package only
// defines it unexported.
const windowsErrorInvalidParameter = syscall.Errno(87)

// Classify is the one place portui decides what an OS error about a process
// means. It matches errors by identity (errors.Is), never by message text, so
// a new OS wording can't change the result. err must be non-nil.
func Classify(err error) ErrorClass {
	switch {
	case isGone(err):
		return ClassGone
	case isPermissionDenied(err):
		return ClassPermissionDenied
	default:
		return ClassOther
	}
}

func isGone(err error) bool {
	if errors.Is(err, ErrGone) ||
		errors.Is(err, gprocess.ErrorProcessNotRunning) ||
		errors.Is(err, os.ErrProcessDone) ||
		errors.Is(err, syscall.ESRCH) ||
		errors.Is(err, fs.ErrNotExist) {
		return true
	}
	switch currentGOOS {
	case "darwin":
		// The kernel process table read comes back short for a vanished
		// PID, which the library reports as EIO.
		return errors.Is(err, syscall.EIO)
	case "windows":
		return errors.Is(err, windowsErrorInvalidParameter)
	}
	return false
}

func isPermissionDenied(err error) bool {
	// fs.ErrPermission covers EPERM, EACCES and Windows ERROR_ACCESS_DENIED.
	// The library's own ErrorNotPermitted is a separate sentinel.
	return errors.Is(err, ErrPermissionDenied) ||
		errors.Is(err, gprocess.ErrorNotPermitted) ||
		errors.Is(err, fs.ErrPermission)
}

// classified wraps err with the sentinel for its class, so callers can test
// the result with errors.Is or Classify and still see the OS error.
func classified(err error) error {
	switch Classify(err) {
	case ClassGone:
		return &classifiedError{sentinel: ErrGone, err: err}
	case ClassPermissionDenied:
		return &classifiedError{sentinel: ErrPermissionDenied, err: err}
	default:
		return err
	}
}

type classifiedError struct {
	sentinel error
	err      error
}

func (e *classifiedError) Error() string {
	return e.sentinel.Error() + ": " + e.err.Error()
}

func (e *classifiedError) Unwrap() []error {
	return []error{e.sentinel, e.err}
}
