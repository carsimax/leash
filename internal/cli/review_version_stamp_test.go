package cli

import (
	"strings"
	"testing"
)

// A tester once saw `lsh --version` report 2.2.0-rc.1 while doctor, on the
// same binary, named a +dirty pseudo-version. Doctor and the defect report
// must both name the stamped AppVersion.

func k24StampAppVersion(t *testing.T, version string) {
	t.Helper()
	saved := AppVersion
	AppVersion = version
	t.Cleanup(func() { AppVersion = saved })
}

func TestLshVersionMatchesTheStampedAppVersion(t *testing.T) {
	const stamped = "2.2.0-rc.1"
	k24StampAppVersion(t, stamped)

	if version, _ := reviewLshVersionAndCommit(); version != stamped {
		t.Fatalf("resolved version = %q, want the stamped %q", version, stamped)
	}
	if clause := doctorInvokedLshClause(""); clause != "" && !strings.Contains(clause, stamped) {
		t.Fatalf("doctor names a different version than --version: %s", clause)
	}
}

func TestLshVersionFallsBackWhenNotStamped(t *testing.T) {
	for _, unstamped := range []string{"", "dev"} {
		k24StampAppVersion(t, unstamped)
		if version, _ := reviewLshVersionAndCommit(); version == "" {
			t.Fatalf("AppVersion %q resolved to an empty version", unstamped)
		}
	}
}
