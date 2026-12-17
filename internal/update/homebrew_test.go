package update

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

type countingTransport struct {
	requests atomic.Int32
}

func (c *countingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	c.requests.Add(1)
	return nil, errors.New("network disabled in test")
}

func stubNetwork(t *testing.T) *countingTransport {
	t.Helper()
	transport := &countingTransport{}
	original := httpClient
	httpClient = &http.Client{Transport: transport}
	t.Cleanup(func() { httpClient = original })
	return transport
}

func stubExecutablePath(t *testing.T, path string) {
	t.Helper()
	original := executablePath
	executablePath = func() (string, error) { return path, nil }
	t.Cleanup(func() { executablePath = original })
}

func TestRunRefusesHomebrewCellarInstallWithoutNetwork(t *testing.T) {
	network := stubNetwork(t)
	stubExecutablePath(t, "/opt/homebrew/Cellar/portui/1.2.3/bin/portui")

	_, updated, err := Run("v1.0.0")

	if !errors.Is(err, ErrManagedByHomebrew) {
		t.Fatalf("expected ErrManagedByHomebrew, got %v", err)
	}
	if updated {
		t.Fatal("expected no update for a Homebrew install")
	}
	if n := network.requests.Load(); n != 0 {
		t.Fatalf("expected no HTTP requests, got %d", n)
	}
}

func TestRunRefusesHomebrewCaskroomInstallWithoutNetwork(t *testing.T) {
	network := stubNetwork(t)
	stubExecutablePath(t, "/usr/local/Caskroom/portui/1.2.3/portui")

	_, _, err := Run("v1.0.0")

	if !errors.Is(err, ErrManagedByHomebrew) {
		t.Fatalf("expected ErrManagedByHomebrew, got %v", err)
	}
	if n := network.requests.Load(); n != 0 {
		t.Fatalf("expected no HTTP requests, got %d", n)
	}
}

func TestRunRefusesSymlinkIntoHomebrewCellar(t *testing.T) {
	root := t.TempDir()
	cellarBinary := filepath.Join(root, "Cellar", "portui", "1.2.3", "bin", "portui")
	if err := os.MkdirAll(filepath.Dir(cellarBinary), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cellarBinary, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "bin", "portui")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(cellarBinary, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	network := stubNetwork(t)
	stubExecutablePath(t, link)

	_, _, err := Run("v1.0.0")

	if !errors.Is(err, ErrManagedByHomebrew) {
		t.Fatalf("expected ErrManagedByHomebrew, got %v", err)
	}
	if n := network.requests.Load(); n != 0 {
		t.Fatalf("expected no HTTP requests, got %d", n)
	}
	if got, _ := os.ReadFile(cellarBinary); string(got) != "binary" {
		t.Fatalf("expected Homebrew binary untouched, got %q", got)
	}
}

func TestRunContinuesToNormalFlowOutsideHomebrew(t *testing.T) {
	network := stubNetwork(t)
	stubExecutablePath(t, "/usr/local/bin/portui")

	_, updated, err := Run("v1.0.0")

	if errors.Is(err, ErrManagedByHomebrew) {
		t.Fatal("did not expect ErrManagedByHomebrew outside Homebrew")
	}
	if err == nil || updated {
		t.Fatalf("expected the disabled network to fail the update, got updated=%v err=%v", updated, err)
	}
	if n := network.requests.Load(); n == 0 {
		t.Fatal("expected the normal flow to make an HTTP request")
	}
}

func TestRunContinuesToNormalFlowWhenExecutablePathIsUnknown(t *testing.T) {
	network := stubNetwork(t)
	original := executablePath
	executablePath = func() (string, error) { return "", errors.New("executable path unavailable") }
	t.Cleanup(func() { executablePath = original })

	_, updated, err := Run("v1.0.0")

	if errors.Is(err, ErrManagedByHomebrew) {
		t.Fatal("an unknown executable path must not be treated as Homebrew-managed")
	}
	if err == nil || updated {
		t.Fatalf("expected the disabled network to fail the update, got updated=%v err=%v", updated, err)
	}
	if n := network.requests.Load(); n == 0 {
		t.Fatalf("expected the normal flow to make an HTTP request, got err=%v", err)
	}
}
