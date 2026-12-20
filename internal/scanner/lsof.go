//go:build darwin

package scanner

import (
	"context"
	"os/exec"

	"github.com/edereagzi/portui/internal/listener"
	"github.com/edereagzi/portui/internal/types"
)

func init() {
	newLsofScanner = func() types.PortScanner {
		return &LsofScanner{}
	}
}

type LsofScanner struct{}

func (s *LsofScanner) Scan(ctx context.Context) ([]listener.Listener, error) {
	cmd := exec.CommandContext(ctx, "lsof", "+c", "0", "-nP", "-iTCP", "-sTCP:LISTEN")
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	entries := parseLsofOutput(output)
	if entries == nil {
		return []listener.Listener{}, nil
	}
	return entries, nil
}
