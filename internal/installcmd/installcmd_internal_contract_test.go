package installcmd

// Internal characterization of the Go toolchain preflight. No exported
// function reaches it, so its exact messages and parsing edge cases can only
// be pinned from inside the package, through the three override seams.

import (
	"errors"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

func TestContractGoPreflightExactMessagesAndVersionParsing(t *testing.T) {
	const (
		missingGo = "Go 1.24+ is required to install Engram but was not found in PATH.\n" +
			"Please install Go from https://go.dev/dl/ and restart your terminal."
		unverifiable = "Go 1.24+ is required but could not verify the installed version.\n" +
			"Please ensure Go is properly installed: https://go.dev/dl/"
		modulesOff = "Go modules are disabled (GO111MODULE=off).\nRun: export GO111MODULE=on  # then retry"
	)
	tooOld := func(version string) string {
		return "Go 1.24+ is required to install Engram, but found go" + version + ".\nPlease update Go: https://go.dev/dl/"
	}

	tests := []struct {
		name       string
		goMissing  bool
		version    string
		versionErr error
		modules    string
		want       string // "" means success
	}{
		{name: "go not in PATH", goMissing: true, version: "go version go1.25.0 darwin/arm64", want: missingGo},
		{name: "go not in PATH wins over modules off", goMissing: true, modules: "off", want: missingGo},
		{name: "version command fails", versionErr: errors.New("exit 1"), want: unverifiable},
		{name: "version command fails with output", version: "go version go1.25.0 darwin/arm64", versionErr: errors.New("exit 1"), want: unverifiable},
		{name: "1.23.5 is too old", version: "go version go1.23.5 darwin/arm64", want: tooOld("1.23.5")},
		{name: "1.9 is too old", version: "go version go1.9 darwin/amd64", want: tooOld("1.9")},
		{name: "0.99 is too old", version: "go version go0.99.1 darwin/arm64", want: tooOld("0.99.1")},
		{name: "old version wins over modules off", version: "go version go1.20 darwin/arm64", modules: "off", want: tooOld("1.20")},
		{name: "1.24 exactly", version: "go version go1.24 darwin/arm64"},
		{name: "1.24.0 with trailing newline", version: "go version go1.24.0 darwin/arm64\n"},
		{name: "1.100", version: "go version go1.100.2 darwin/arm64"},
		{name: "2.0", version: "go version go2.0 darwin/arm64"},
		{name: "release candidate minor parses as zero", version: "go version go1.24rc1 darwin/arm64", want: tooOld("1.24rc1")},
		{name: "development build has no dotted third word and is accepted", version: "go version devel go1.26-abc darwin/arm64"},
		{name: "no minor component is accepted", version: "go version go1 darwin/arm64"},
		{name: "fewer than three words is accepted", version: "go version"},
		{name: "empty output is accepted", version: ""},
		{name: "modules off", version: "go version go1.24.0 darwin/arm64", modules: "off", want: modulesOff},
		{name: "modules OFF in capitals is accepted", version: "go version go1.24.0 darwin/arm64", modules: "OFF"},
		{name: "modules auto is accepted", version: "go version go1.24.0 darwin/arm64", modules: "auto"},
		{name: "unparsable output still checks modules", version: "", modules: "off", want: modulesOff},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var lookups, envKeys []string
			restoreLook := OverrideLookPath(func(name string) (string, error) {
				lookups = append(lookups, name)
				if tt.goMissing {
					return "", errors.New("not found")
				}
				return "/usr/local/go/bin/go", nil
			})
			restoreVersion := OverrideGoVersion(func() ([]byte, error) { return []byte(tt.version), tt.versionErr })
			restoreEnv := OverrideGetenv(func(key string) string {
				envKeys = append(envKeys, key)
				return tt.modules
			})
			t.Cleanup(func() { restoreEnv(); restoreVersion(); restoreLook() })

			err := validateGoForModuleInstall(system.PlatformProfile{OS: "darwin"})
			switch {
			case tt.want == "" && err != nil:
				t.Fatalf("validateGoForModuleInstall() = %q, want nil", err)
			case tt.want != "" && (err == nil || err.Error() != tt.want):
				t.Fatalf("validateGoForModuleInstall() = %v, want %q", err, tt.want)
			}
			if len(lookups) != 1 || lookups[0] != "go" {
				t.Fatalf("lookups = %v, want exactly [go]", lookups)
			}
			for _, key := range envKeys {
				if key != "GO111MODULE" {
					t.Fatalf("read environment variable %q, want only GO111MODULE", key)
				}
			}
		})
	}
}
