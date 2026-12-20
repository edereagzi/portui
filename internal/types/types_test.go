package types

import "testing"

func TestProcessInfoZeroValue(t *testing.T) {
	pi := ProcessInfo{}
	if pi.PID != 0 || pi.Name != "" || pi.MemoryRSS != 0 {
		t.Errorf("ProcessInfo zero value not valid: %+v", pi)
	}
}

func TestProcessInfoInitialization(t *testing.T) {
	pi := ProcessInfo{
		PID:        5678,
		Name:       "testproc",
		Cmdline:    "/usr/bin/testproc --flag",
		User:       "user",
		MemoryRSS:  1024000,
		CreateTime: 1234567890,
		ParentPID:  1,
	}
	if pi.PID != 5678 || pi.Name != "testproc" || pi.MemoryRSS != 1024000 {
		t.Errorf("ProcessInfo initialization failed: %+v", pi)
	}
}
