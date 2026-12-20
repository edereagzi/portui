package process

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
	"testing"

	gprocess "github.com/shirou/gopsutil/v4/process"
)

func TestClassify(t *testing.T) {
	// ERROR_INVALID_PARAMETER is what Windows reports for a PID that no
	// longer exists.
	windowsInvalidParameter := syscall.Errno(87)

	tests := []struct {
		name string
		goos string
		err  error
		want ErrorClass
	}{
		{"library process does not exist", "linux", gprocess.ErrorProcessNotRunning, ClassGone},
		{"wrapped library process does not exist", "windows", fmt.Errorf("open: %w", gprocess.ErrorProcessNotRunning), ClassGone},
		{"process already finished", "linux", os.ErrProcessDone, ClassGone},
		{"no such process", "darwin", syscall.ESRCH, ClassGone},
		{"proc entry missing", "linux", &fs.PathError{Op: "open", Path: "/proc/1/stat", Err: syscall.ENOENT}, ClassGone},
		{"macOS vanished PID is an I/O error", "darwin", syscall.EIO, ClassGone},
		{"I/O error is not gone off macOS", "linux", syscall.EIO, ClassOther},
		{"Windows vanished PID is an invalid parameter", "windows", fmt.Errorf("could not get CreationDate: %w", windowsInvalidParameter), ClassGone},
		{"invalid parameter is not gone off Windows", "linux", windowsInvalidParameter, ClassOther},
		{"library not permitted", "darwin", gprocess.ErrorNotPermitted, ClassPermissionDenied},
		{"EPERM", "linux", syscall.EPERM, ClassPermissionDenied},
		{"EACCES", "linux", &fs.PathError{Op: "open", Path: "/proc/1/stat", Err: syscall.EACCES}, ClassPermissionDenied},
		{"os permission", "windows", os.ErrPermission, ClassPermissionDenied},
		{"already classified gone", "linux", fmt.Errorf("read process 1: %w", ErrGone), ClassGone},
		{"already classified permission denied", "linux", fmt.Errorf("read process 1: %w", ErrPermissionDenied), ClassPermissionDenied},
		{"unexpected error", "linux", errors.New("boom"), ClassOther},
		{"message text alone is not classified", "linux", errors.New("no such process"), ClassOther},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setGOOS(t, tt.goos)
			if got := Classify(tt.err); got != tt.want {
				t.Fatalf("Classify(%v) on %s = %v, want %v", tt.err, tt.goos, got, tt.want)
			}
		})
	}
}

func setGOOS(t *testing.T, goos string) {
	t.Helper()
	orig := currentGOOS
	currentGOOS = goos
	t.Cleanup(func() { currentGOOS = orig })
}
