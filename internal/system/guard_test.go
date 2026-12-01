package system

import (
	"errors"
	"strings"
	"testing"
)

func TestIsSupportedOSAcceptsOnlyDarwin(t *testing.T) {
	if !IsSupportedOS("darwin") {
		t.Fatalf("darwin must be supported")
	}
	for _, goos := range []string{"linux", "windows", "freebsd", ""} {
		if IsSupportedOS(goos) {
			t.Fatalf("%q must not be supported", goos)
		}
	}
}

func TestEnsureSupportedOSAllowsMacOS(t *testing.T) {
	if err := EnsureSupportedOS("darwin"); err != nil {
		t.Fatalf("expected no error for macOS, got %v", err)
	}
}

func TestEnsureSupportedOSRejectsNonMacOS(t *testing.T) {
	for _, goos := range []string{"linux", "windows", "freebsd"} {
		err := EnsureSupportedOS(goos)
		if err == nil {
			t.Fatalf("expected error for %s", goos)
		}
		if !errors.Is(err, ErrUnsupportedOS) {
			t.Fatalf("expected ErrUnsupportedOS, got %v", err)
		}
		want := "unsupported operating system: only macOS is supported (detected " + goos + ")"
		if err.Error() != want {
			t.Fatalf("message = %q, want %q", err.Error(), want)
		}
	}
}

func TestDarwinPlatformProfileUnchanged(t *testing.T) {
	got := resolvePlatformProfile("darwin", map[string]ToolStatus{"go": {Installed: true}})
	want := PlatformProfile{OS: "darwin", GoAvailable: true, Supported: true}
	if got != want {
		t.Fatalf("darwin profile = %+v, want %+v", got, want)
	}
	if err := EnsureSupportedPlatform(got); err != nil {
		t.Fatalf("darwin profile must be supported: %v", err)
	}
	if !strings.Contains(EnsureSupportedPlatform(PlatformProfile{OS: "linux"}).Error(), "only macOS") {
		t.Fatalf("linux profile must be refused with the macOS-only message")
	}
}
