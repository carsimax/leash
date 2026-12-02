package installcmd

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

func TestResolveEngramInstallDarwinUsesReleaseDownload(t *testing.T) {
	profile := system.PlatformProfile{OS: "darwin", Supported: true}
	seq, err := NewResolver().ResolveComponentInstall(profile, model.ComponentEngram)
	if seq != nil || err == nil || !strings.Contains(err.Error(), "DownloadLatestBinary") {
		t.Fatalf("ResolveComponentInstall(engram, darwin) = (%v, %v), want the release-download routing error", seq, err)
	}
}

func TestResolveDependencyInstallNeverBrew(t *testing.T) {
	seq, err := NewResolver().ResolveDependencyInstall(system.PlatformProfile{OS: "darwin"}, "git")
	if seq != nil || err == nil {
		t.Fatalf("ResolveDependencyInstall(brew) = (%v, %v), want unsupported error", seq, err)
	}
}
