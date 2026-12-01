package installcmd

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

func TestResolveGGAInstallDarwinUsesGitCloneAndInstallScript(t *testing.T) {
	profile := system.PlatformProfile{OS: "darwin", Supported: true}
	seq, err := NewResolver().ResolveComponentInstall(profile, model.ComponentGGA)
	if err != nil {
		t.Fatalf("ResolveComponentInstall(gga, darwin) error = %v", err)
	}
	var clone, script bool
	for _, c := range seq {
		if c[0] == "brew" {
			t.Fatalf("darwin gga sequence uses brew: %v", seq)
		}
		if c[0] == "git" && strings.Contains(strings.Join(c, " "), "gentleman-guardian-angel") {
			clone = true
		}
		if c[0] == "bash" && strings.HasSuffix(c[len(c)-1], "install.sh") {
			script = true
		}
	}
	if !clone || !script {
		t.Fatalf("darwin gga sequence = %v, want git fetch plus `bash install.sh`", seq)
	}
}

func TestResolveEngramInstallDarwinUsesReleaseDownload(t *testing.T) {
	profile := system.PlatformProfile{OS: "darwin", Supported: true}
	seq, err := NewResolver().ResolveComponentInstall(profile, model.ComponentEngram)
	if seq != nil || err == nil || !strings.Contains(err.Error(), "DownloadLatestBinary") {
		t.Fatalf("ResolveComponentInstall(engram, darwin) = (%v, %v), want the release-download routing error", seq, err)
	}
}

func TestResolveDependencyInstallNeverBrew(t *testing.T) {
	seq, err := NewResolver().ResolveDependencyInstall(system.PlatformProfile{OS: "darwin", PackageManager: "brew"}, "git")
	if seq != nil || err == nil {
		t.Fatalf("ResolveDependencyInstall(brew) = (%v, %v), want unsupported error", seq, err)
	}
}
