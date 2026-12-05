package system_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// contractStandIn writes an executable shell script named name into dir.
func contractStandIn(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// contractToolchain puts stand-ins for the probed tools on an otherwise empty
// PATH. Each stand-in answers only its documented version arguments.
func contractToolchain(t *testing.T, scripts map[string]string) string {
	t.Helper()
	bin := t.TempDir()
	for name, body := range scripts {
		contractStandIn(t, bin, name, body)
	}
	t.Setenv("PATH", bin)
	t.Setenv(system.EngramBinEnv, "")
	return bin
}

func contractHealthyScripts() map[string]string {
	return map[string]string{
		"git":  `[ "$#" = 1 ] && [ "$1" = "--version" ] || exit 9; echo "git version 2.43.0"`,
		"curl": `[ "$#" = 1 ] && [ "$1" = "--version" ] || exit 9; echo "curl 8.4.0 (x86_64-apple-darwin23.0) libcurl/8.4.0"`,
		"node": `[ "$#" = 1 ] && [ "$1" = "--version" ] || exit 9; echo "v20.11.1"`,
		"npm":  `if [ "$1" = "config" ]; then echo "$HOME/.npm-global"; exit 0; fi; [ "$1" = "--version" ] || exit 9; echo "10.2.4"`,
		"go":   `[ "$#" = 1 ] && [ "$1" = "version" ] || exit 9; echo "go version go1.22.5 darwin/arm64"`,
	}
}

func contractDeleteWorkingDir(t *testing.T) {
	t.Helper()
	gone := filepath.Join(t.TempDir(), "gone")
	if err := os.Mkdir(gone, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(gone)
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
}

func TestContractEngramBinEnvName(t *testing.T) {
	if system.EngramBinEnv != "LSH_ENGRAM_BIN" {
		t.Fatalf("EngramBinEnv = %q, want LSH_ENGRAM_BIN", system.EngramBinEnv)
	}
}

func TestContractScanConfigs(t *testing.T) {
	t.Run("absent", func(t *testing.T) {
		home := t.TempDir()
		want := []system.ConfigState{{Agent: "claude-code", Path: filepath.Join(home, ".claude")}}
		if got := system.ScanConfigs(home); !reflect.DeepEqual(got, want) {
			t.Fatalf("ScanConfigs() = %+v, want %+v", got, want)
		}
	})

	t.Run("regular file exists but is not a directory", func(t *testing.T) {
		home := t.TempDir()
		path := filepath.Join(home, ".claude")
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		want := []system.ConfigState{{Agent: "claude-code", Path: path, Exists: true}}
		if got := system.ScanConfigs(home); !reflect.DeepEqual(got, want) {
			t.Fatalf("ScanConfigs() = %+v, want %+v", got, want)
		}
	})

	t.Run("symlink to a directory is followed", func(t *testing.T) {
		home := t.TempDir()
		target := t.TempDir()
		path := filepath.Join(home, ".claude")
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
		want := []system.ConfigState{{Agent: "claude-code", Path: path, Exists: true, IsDirectory: true}}
		if got := system.ScanConfigs(home); !reflect.DeepEqual(got, want) {
			t.Fatalf("ScanConfigs() = %+v, want %+v (Path stays the unresolved link)", got, want)
		}
	})

	t.Run("dangling symlink counts as absent", func(t *testing.T) {
		home := t.TempDir()
		path := filepath.Join(home, ".claude")
		if err := os.Symlink(filepath.Join(home, "nowhere"), path); err != nil {
			t.Fatal(err)
		}
		want := []system.ConfigState{{Agent: "claude-code", Path: path}}
		if got := system.ScanConfigs(home); !reflect.DeepEqual(got, want) {
			t.Fatalf("ScanConfigs() = %+v, want %+v", got, want)
		}
	})

	t.Run("empty home yields a relative path", func(t *testing.T) {
		t.Chdir(t.TempDir())
		want := []system.ConfigState{{Agent: "claude-code", Path: ".claude"}}
		if got := system.ScanConfigs(""); !reflect.DeepEqual(got, want) {
			t.Fatalf("ScanConfigs(\"\") = %+v, want %+v", got, want)
		}
	})

	t.Run("home path is cleaned and each call returns a fresh slice", func(t *testing.T) {
		home := t.TempDir()
		first := system.ScanConfigs(home + "/sub/..")
		if first[0].Path != filepath.Join(home, ".claude") {
			t.Fatalf("Path = %q, want the cleaned join", first[0].Path)
		}
		first[0].Agent = "mutated"
		if again := system.ScanConfigs(home); again[0].Agent != "claude-code" {
			t.Fatalf("second call saw the caller's mutation: %+v", again)
		}
	})
}

func TestContractDetectTools(t *testing.T) {
	bin := t.TempDir()
	present := contractStandIn(t, bin, "present-tool", "exit 0")
	if err := os.WriteFile(filepath.Join(bin, "plain-file"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	got := system.DetectTools(cancelled, []string{"present-tool", "absent-tool", "plain-file", "present-tool"})
	want := map[string]system.ToolStatus{
		"present-tool": {Name: "present-tool", Installed: true, Path: present},
		"absent-tool":  {Name: "absent-tool"},
		"plain-file":   {Name: "plain-file"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DetectTools() = %+v, want %+v", got, want)
	}

	for _, names := range [][]string{nil, {}} {
		empty := system.DetectTools(context.Background(), names)
		if empty == nil || len(empty) != 0 {
			t.Fatalf("DetectTools(%v) = %#v, want a non-nil empty map", names, empty)
		}
	}
}

func TestContractDetectDependenciesHealthyToolchain(t *testing.T) {
	contractToolchain(t, contractHealthyScripts())

	got := system.DetectDependencies(context.Background(), system.PlatformProfile{})
	want := system.DependencyReport{
		Dependencies: []system.Dependency{
			{Name: "git", Required: true, DetectCmd: []string{"git", "--version"}, Installed: true, Version: "2.43.0", InstallHint: "xcode-select --install"},
			{Name: "curl", Required: true, DetectCmd: []string{"curl", "--version"}, Installed: true, Version: "8.4.0", InstallHint: "curl ships with macOS; no install needed"},
			{Name: "node", Required: true, MinVersion: "18.0.0", DetectCmd: []string{"node", "--version"}, Installed: true, Version: "20.11.1", InstallHint: "install node from https://nodejs.org/ or with nvm"},
			{Name: "npm", Required: true, DetectCmd: []string{"npm", "--version"}, Installed: true, Version: "10.2.4", InstallHint: "npm is included with node — install node first"},
			{Name: "go", Required: false, DetectCmd: []string{"go", "version"}, Installed: true, Version: "1.22.5", InstallHint: "install go from https://go.dev/dl/"},
		},
		AllPresent: true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DetectDependencies() =\n%+v\nwant\n%+v", got, want)
	}
	if got.MissingRequired != nil || got.MissingOptional != nil {
		t.Fatalf("missing lists must be nil when nothing is missing: %#v %#v", got.MissingRequired, got.MissingOptional)
	}
}

func TestContractDetectDependenciesNothingOnPath(t *testing.T) {
	contractToolchain(t, nil)

	got := system.DetectDependencies(context.Background(), system.PlatformProfile{OS: "darwin", Supported: true})
	if got.AllPresent {
		t.Fatal("AllPresent = true with no tool on PATH")
	}
	if want := []string{"git", "curl", "node", "npm"}; !reflect.DeepEqual(got.MissingRequired, want) {
		t.Fatalf("MissingRequired = %v, want %v", got.MissingRequired, want)
	}
	if want := []string{"go"}; !reflect.DeepEqual(got.MissingOptional, want) {
		t.Fatalf("MissingOptional = %v, want %v", got.MissingOptional, want)
	}
	if len(got.Dependencies) != 5 {
		t.Fatalf("Dependencies = %+v, want five entries", got.Dependencies)
	}
	for _, dep := range got.Dependencies {
		if dep.Installed || dep.Version != "" {
			t.Errorf("%s: Installed=%v Version=%q, want absent with no version", dep.Name, dep.Installed, dep.Version)
		}
	}
}

func TestContractDetectDependenciesVersionParsing(t *testing.T) {
	tests := []struct {
		name          string
		tool          string
		script        string
		wantInstalled bool
		wantVersion   string
	}{
		{"node below minimum is not installed but keeps its version", "node", `echo v16.20.2`, false, "16.20.2"},
		{"node just below minimum", "node", `echo v17.99.99`, false, "17.99.99"},
		{"node exactly at minimum", "node", `echo v18.0.0`, true, "18.0.0"},
		{"node two-part version compares with zero patch", "node", `echo v18.0`, true, "18.0"},
		{"node two-part version below minimum", "node", `echo 17.9`, false, "17.9"},
		{"node output without a version stays installed", "node", `echo v18`, true, ""},
		{"node empty output stays installed", "node", `exit 0`, true, ""},
		{"node failing version command stays installed", "node", `echo v16.0.0; exit 3`, true, ""},
		{"node version on stderr is not read", "node", `echo v16.0.0 >&2`, true, ""},
		{"first version in the output wins", "git", `echo "tool 1.2.3 built with 9.9.9"`, true, "1.2.3"},
		{"a fourth version component is dropped", "git", `echo 1.2.3.4`, true, "1.2.3"},
		{"version on a later line is found", "curl", `echo banner; echo "release 7.88.1"`, true, "7.88.1"},
		{"surrounding whitespace is ignored", "npm", `printf '\n\n  9.8.7  \n\n'`, true, "9.8.7"},
		{"git has no minimum", "git", `echo 0.0.1`, true, "0.0.1"},
		{"go prefers the go-prefixed number", "go", `echo "go version go1.21.0 built with 9.9.9"`, true, "1.21.0"},
		{"go prefers the go-prefixed number even when not first", "go", `echo "toolchain 3.4.5 go1.20"`, true, "1.20"},
		{"go falls back to the first plain version", "go", `echo "version 1.19.3"`, true, "1.19.3"},
		{"go without any version", "go", `echo devel`, true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scripts := contractHealthyScripts()
			scripts[tt.tool] = tt.script
			contractToolchain(t, scripts)

			report := system.DetectDependencies(context.Background(), system.PlatformProfile{})
			var found bool
			for _, dep := range report.Dependencies {
				if dep.Name != tt.tool {
					if !dep.Installed {
						t.Errorf("unrelated dependency %s became missing", dep.Name)
					}
					continue
				}
				found = true
				if dep.Installed != tt.wantInstalled || dep.Version != tt.wantVersion {
					t.Errorf("%s: Installed=%v Version=%q, want Installed=%v Version=%q", tt.tool, dep.Installed, dep.Version, tt.wantInstalled, tt.wantVersion)
				}
			}
			if !found {
				t.Fatalf("no %s entry in %+v", tt.tool, report.Dependencies)
			}
			if report.AllPresent != tt.wantInstalled {
				t.Errorf("AllPresent = %v, want %v", report.AllPresent, tt.wantInstalled)
			}
			wantMissing := []string(nil)
			if !tt.wantInstalled {
				wantMissing = []string{tt.tool}
			}
			if !reflect.DeepEqual(report.MissingRequired, wantMissing) {
				t.Errorf("MissingRequired = %v, want %v", report.MissingRequired, wantMissing)
			}
		})
	}
}

func TestContractDetectDependenciesCancelledContext(t *testing.T) {
	contractToolchain(t, contractHealthyScripts())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	report := system.DetectDependencies(ctx, system.PlatformProfile{})
	if !report.AllPresent || len(report.Dependencies) != 5 {
		t.Fatalf("report = %+v, want every tool still reported present", report)
	}
	for _, dep := range report.Dependencies {
		if !dep.Installed || dep.Version != "" {
			t.Errorf("%s: Installed=%v Version=%q, want installed without a version", dep.Name, dep.Installed, dep.Version)
		}
	}
}

func TestContractDetectDependenciesSkippedWithCallerEngram(t *testing.T) {
	contractToolchain(t, nil)
	t.Setenv(system.EngramBinEnv, "x")

	got := system.DetectDependencies(context.Background(), system.PlatformProfile{})
	if !reflect.DeepEqual(got, system.DependencyReport{AllPresent: true}) {
		t.Fatalf("DetectDependencies() = %#v, want only AllPresent set", got)
	}
}

func TestContractDetect(t *testing.T) {
	t.Run("assembles system, tools, configs and dependencies", func(t *testing.T) {
		bin := contractToolchain(t, contractHealthyScripts())
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("SHELL", "/bin/contract-shell")
		if err := os.Mkdir(filepath.Join(home, ".claude"), 0o755); err != nil {
			t.Fatal(err)
		}

		got, err := system.Detect(context.Background())
		if err != nil {
			t.Fatalf("Detect() error = %v", err)
		}
		wantProfile := system.PlatformProfile{OS: runtime.GOOS, NpmWritable: true, GoAvailable: true, Supported: true}
		wantSystem := system.SystemInfo{OS: runtime.GOOS, Arch: runtime.GOARCH, Shell: "/bin/contract-shell", Supported: true, Profile: wantProfile}
		if got.System != wantSystem {
			t.Errorf("System = %+v, want %+v", got.System, wantSystem)
		}
		wantTools := map[string]system.ToolStatus{
			"git":  {Name: "git", Installed: true, Path: filepath.Join(bin, "git")},
			"curl": {Name: "curl", Installed: true, Path: filepath.Join(bin, "curl")},
			"node": {Name: "node", Installed: true, Path: filepath.Join(bin, "node")},
			"go":   {Name: "go", Installed: true, Path: filepath.Join(bin, "go")},
		}
		if !reflect.DeepEqual(got.Tools, wantTools) {
			t.Errorf("Tools = %+v, want %+v", got.Tools, wantTools)
		}
		wantConfigs := []system.ConfigState{{Agent: "claude-code", Path: filepath.Join(home, ".claude"), Exists: true, IsDirectory: true}}
		if !reflect.DeepEqual(got.Configs, wantConfigs) {
			t.Errorf("Configs = %+v, want %+v", got.Configs, wantConfigs)
		}
		if !got.Dependencies.AllPresent || len(got.Dependencies.Dependencies) != 5 {
			t.Errorf("Dependencies = %+v, want five present dependencies", got.Dependencies)
		}
	})

	t.Run("empty toolchain", func(t *testing.T) {
		contractToolchain(t, nil)
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("SHELL", "")

		got, err := system.Detect(context.Background())
		if err != nil {
			t.Fatalf("Detect() error = %v", err)
		}
		wantProfile := system.PlatformProfile{OS: runtime.GOOS, Supported: true}
		wantSystem := system.SystemInfo{OS: runtime.GOOS, Arch: runtime.GOARCH, Shell: "unknown", Supported: true, Profile: wantProfile}
		if got.System != wantSystem {
			t.Errorf("System = %+v, want %+v", got.System, wantSystem)
		}
		wantTools := map[string]system.ToolStatus{
			"git": {Name: "git"}, "curl": {Name: "curl"}, "node": {Name: "node"}, "go": {Name: "go"},
		}
		if !reflect.DeepEqual(got.Tools, wantTools) {
			t.Errorf("Tools = %+v, want %+v", got.Tools, wantTools)
		}
		if got.Dependencies.AllPresent || len(got.Dependencies.MissingRequired) != 4 {
			t.Errorf("Dependencies = %+v, want four missing required", got.Dependencies)
		}
	})

	npmCases := []struct {
		name   string
		script string
		engram string
		want   bool
	}{
		{"prefix under home", `echo "$HOME/.nvm/versions/node/v20"`, "", true},
		{"prefix equal to home", `echo "$HOME"`, "", true},
		{"prefix padded with whitespace", `printf '  %s/x  \n\n' "$HOME"`, "", true},
		{"prefix elsewhere", `echo /usr/local`, "", false},
		{"prefix probe fails", `echo "$HOME/x"; exit 1`, "", false},
		{"prefix under home but caller supplies engram", `echo "$HOME/x"`, "/some/engram", false},
	}
	for _, tt := range npmCases {
		t.Run("npm writable: "+tt.name, func(t *testing.T) {
			scripts := contractHealthyScripts()
			scripts["npm"] = `if [ "$1" = "config" ] && [ "$2" = "get" ] && [ "$3" = "prefix" ] && [ "$#" = 3 ]; then ` + tt.script + `; exit $?; fi; echo 10.2.4`
			contractToolchain(t, scripts)
			t.Setenv("HOME", t.TempDir())
			t.Setenv(system.EngramBinEnv, tt.engram)

			got, err := system.Detect(context.Background())
			if err != nil {
				t.Fatalf("Detect() error = %v", err)
			}
			if got.System.Profile.NpmWritable != tt.want {
				t.Fatalf("NpmWritable = %v, want %v", got.System.Profile.NpmWritable, tt.want)
			}
		})
	}

	t.Run("no home directory is an error with a zero result", func(t *testing.T) {
		contractToolchain(t, contractHealthyScripts())
		t.Setenv("HOME", "")

		got, err := system.Detect(context.Background())
		if err == nil {
			t.Fatal("Detect() error = nil, want the home directory error")
		}
		if !reflect.DeepEqual(got, system.DetectionResult{}) {
			t.Fatalf("Detect() result = %+v, want the zero value", got)
		}
	})
}

func TestContractOSGuards(t *testing.T) {
	if got := system.ErrUnsupportedOS.Error(); got != "unsupported operating system" {
		t.Errorf("ErrUnsupportedOS = %q", got)
	}
	if err := system.EnsureCurrentOSSupported(); (err == nil) != (runtime.GOOS == "darwin") {
		t.Errorf("EnsureCurrentOSSupported() = %v on %s", err, runtime.GOOS)
	}
	for _, goos := range []string{"", "Darwin", "DARWIN", " darwin", "macos", "ios"} {
		if system.IsSupportedOS(goos) {
			t.Errorf("IsSupportedOS(%q) = true", goos)
		}
		err := system.EnsureSupportedOS(goos)
		want := "unsupported operating system: only macOS is supported (detected " + goos + ")"
		if err == nil || err.Error() != want || !errors.Is(err, system.ErrUnsupportedOS) {
			t.Errorf("EnsureSupportedOS(%q) = %v, want %q wrapping ErrUnsupportedOS", goos, err, want)
		}
	}

	// Only the OS field decides; the Supported flag is not consulted.
	if err := system.EnsureSupportedPlatform(system.PlatformProfile{OS: "darwin", Supported: false}); err != nil {
		t.Errorf("darwin profile with Supported=false = %v, want nil", err)
	}
	err := system.EnsureSupportedPlatform(system.PlatformProfile{OS: "linux", Supported: true})
	if !errors.Is(err, system.ErrUnsupportedOS) || err.Error() != "unsupported operating system: only macOS is supported (detected linux)" {
		t.Errorf("linux profile with Supported=true = %v", err)
	}
	if err := system.EnsureSupportedPlatform(system.PlatformProfile{}); !errors.Is(err, system.ErrUnsupportedOS) {
		t.Errorf("zero profile = %v, want ErrUnsupportedOS", err)
	}
}

func TestContractHomebrewManagedWarningExactText(t *testing.T) {
	tests := []struct {
		tools []string
		want  string
	}{
		{[]string{"engram"}, "engram is managed by Homebrew; lsh will not install over it or run brew. To move to the managed install, run `brew uninstall engram` yourself, then rerun `lsh install`."},
		{[]string{"engram", "gga"}, "engram gga is managed by Homebrew; lsh will not install over it or run brew. To move to the managed install, run `brew uninstall engram gga` yourself, then rerun `lsh install`."},
		{nil, " is managed by Homebrew; lsh will not install over it or run brew. To move to the managed install, run `brew uninstall ` yourself, then rerun `lsh install`."},
	}
	for _, tt := range tests {
		if got := system.HomebrewManagedWarning(tt.tools...); got != tt.want {
			t.Errorf("HomebrewManagedWarning(%v) =\n%q\nwant\n%q", tt.tools, got, tt.want)
		}
	}
}

func TestContractIsHomebrewManagedPathEdges(t *testing.T) {
	root := t.TempDir()
	plainDir := filepath.Join(root, "plain")
	cellarDir := filepath.Join(root, "Cellar", "tool")
	for _, dir := range []string{plainDir, cellarDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	plainFile := filepath.Join(plainDir, "tool")
	if err := os.WriteFile(plainFile, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	cellarLinkToPlain := filepath.Join(cellarDir, "tool")
	if err := os.Symlink(plainFile, cellarLinkToPlain); err != nil {
		t.Fatal(err)
	}
	dangling := filepath.Join(cellarDir, "dangling")
	if err := os.Symlink(filepath.Join(root, "nowhere"), dangling); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		path string
		want bool
	}{
		{"whitespace only", "  \t\n", false},
		{"prefix root itself", "/opt/homebrew", false},
		{"prefix root with trailing slash", "/opt/homebrew/", false},
		{"sibling of the prefix", "/opt/homebrew-other/bin/x", false},
		{"prefix is case-sensitive", "/opt/Homebrew/bin/x", false},
		{"legacy prefix is case-sensitive", "/usr/local/homebrew/bin/x", false},
		{"legacy prefix root itself", "/usr/local/Homebrew", false},
		{"dot-dot leaves the prefix", "/opt/homebrew/../other/x", false},
		{"dot-dot enters the prefix", "/opt/other/../homebrew/bin/x", true},
		{"doubled separators are cleaned", "/opt//homebrew//bin/x", true},
		{"cellar anywhere in an absolute path", "/custom/prefix/Cellar/x/1.0/bin/x", true},
		{"cellar inside a relative path", "prefix/Cellar/x", true},
		{"relative path starting with Cellar", "Cellar/x/bin/x", false},
		{"cellar as the last element", "/usr/local/Cellar", false},
		{"cellar is case-sensitive", "/usr/local/cellar/x/bin/x", false},
		{"cellar must be a whole element", "/usr/local/MyCellar/x", false},
		{"cellar symlink that resolves outside is not managed", cellarLinkToPlain, false},
		{"dangling cellar symlink is judged by its own path", dangling, true},
	}
	for _, tt := range tests {
		if got := system.IsHomebrewManagedPath(tt.path); got != tt.want {
			t.Errorf("%s: IsHomebrewManagedPath(%q) = %v, want %v", tt.name, tt.path, got, tt.want)
		}
	}
}

func TestContractInstallHintIgnoresProfile(t *testing.T) {
	profiles := []system.PlatformProfile{
		{},
		{OS: "linux"},
		{OS: "darwin", NpmWritable: true, GoAvailable: true, Supported: true},
	}
	for _, name := range []string{"git", "curl", "node", "npm", "go"} {
		base := system.InstallHintForDep(name, profiles[0])
		if base == "" {
			t.Errorf("InstallHintForDep(%q) is empty", name)
		}
		for _, profile := range profiles[1:] {
			if got := system.InstallHintForDep(name, profile); got != base {
				t.Errorf("InstallHintForDep(%q, %+v) = %q, want %q", name, profile, got, base)
			}
		}
	}
	for _, name := range []string{"", "Git", "GO", " node", "brew", "engram"} {
		if got := system.InstallHintForDep(name, profiles[2]); got != "" {
			t.Errorf("InstallHintForDep(%q) = %q, want empty", name, got)
		}
	}
}

func TestContractFormatMissingDepsMessageExactText(t *testing.T) {
	tests := []struct {
		name   string
		report system.DependencyReport
		want   string
	}{
		{
			name:   "all present wins over any listed data",
			report: system.DependencyReport{AllPresent: true, MissingRequired: []string{"node"}, Dependencies: []system.Dependency{{Name: "node", Required: true}}},
			want:   "All required dependencies are present.",
		},
		{
			name: "missing required list hints for required and absent entries only",
			report: system.DependencyReport{
				Dependencies: []system.Dependency{
					{Name: "git", Required: true, Installed: true, InstallHint: "git hint"},
					{Name: "node", Required: true, InstallHint: "node hint"},
					{Name: "npm", Required: true},
					{Name: "go", InstallHint: "go hint"},
				},
				MissingRequired: []string{"node", "npm"},
				MissingOptional: []string{"go"},
			},
			want: "Missing 2 required dependency(ies): node, npm\n\nInstall hints:\n  node: node hint\n  npm: \n",
		},
		{
			name:   "one missing",
			report: system.DependencyReport{MissingRequired: []string{"git"}},
			want:   "Missing 1 required dependency(ies): git\n\nInstall hints:\n",
		},
		{
			name:   "zero value report",
			report: system.DependencyReport{},
			want:   "Missing 0 required dependency(ies): none\n\nInstall hints:\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := system.FormatMissingDepsMessage(tt.report); got != tt.want {
				t.Errorf("FormatMissingDepsMessage() =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func TestContractRenderDependencyReportExactText(t *testing.T) {
	tests := []struct {
		name   string
		report system.DependencyReport
		want   string
	}{
		{name: "zero value report", want: "Dependencies:"},
		{
			name: "every row shape",
			report: system.DependencyReport{
				Dependencies: []system.Dependency{
					{Name: "git", Required: true, Installed: true, Version: "2.43.0"},
					{Name: "curl", Required: true, Installed: true},
					{Name: "node", Required: true, Version: "16.0.0"},
					{Name: "go", Installed: true, Version: "1.22.5"},
					{Name: "extra", Installed: true},
					{Name: "other"},
				},
				MissingRequired: []string{"node"},
				MissingOptional: []string{"other"},
			},
			want: "Dependencies:\n" +
				"  git: v 2.43.0\n" +
				"  curl: v found\n" +
				"  node: x NOT FOUND (required)\n" +
				"  go: v 1.22.5 (optional)\n" +
				"  extra: v found (optional)\n" +
				"  other: x NOT FOUND (optional)\n" +
				"Missing required: node\n" +
				"Missing optional: other",
		},
		{
			name: "summary lines come from the report lists, not from the rows",
			report: system.DependencyReport{
				Dependencies:    []system.Dependency{{Name: "git", Required: true}},
				MissingOptional: []string{"a", "b"},
			},
			want: "Dependencies:\n  git: x NOT FOUND (required)\nMissing optional: a, b",
		},
		{
			name:   "lists without rows",
			report: system.DependencyReport{AllPresent: true, MissingRequired: []string{"a", "b"}},
			want:   "Dependencies:\nMissing required: a, b",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := system.RenderDependencyReport(tt.report); got != tt.want {
				t.Errorf("RenderDependencyReport() =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func TestContractAddToUserPath(t *testing.T) {
	sep := string(os.PathListSeparator)
	tests := []struct {
		name      string
		path      string
		dir       string
		wantAdded bool
		wantPath  string
	}{
		{"prepends a new directory", "/a" + sep + "/b", "/new/bin", true, "/new/bin" + sep + "/a" + sep + "/b"},
		{"empty PATH becomes just the directory", "", "/new/bin", true, "/new/bin"},
		{"present directory leaves PATH untouched", "/a" + sep + "/new/bin" + sep + "/b", "/new/bin", false, "/a" + sep + "/new/bin" + sep + "/b"},
		{"match ignores letter case", "/a" + sep + "/NEW/Bin", "/new/bin", false, "/a" + sep + "/NEW/Bin"},
		{"match ignores a trailing slash on the entry", "/new/bin/" + sep + "/a", "/new/bin", false, "/new/bin/" + sep + "/a"},
		{"match ignores a trailing slash on the argument", "/new/bin" + sep + "/a", "/new/bin/", false, "/new/bin" + sep + "/a"},
		{"the argument is prepended verbatim, not cleaned", "/a", "/new//bin/", true, "/new//bin/" + sep + "/a"},
		{"a longer entry is not a match", "/new/bin/sub", "/new/bin", true, "/new/bin" + sep + "/new/bin/sub"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PATH", tt.path)
			addition, err := system.AddToUserPathWithResult(tt.dir)
			if err != nil {
				t.Fatalf("AddToUserPathWithResult() error = %v", err)
			}
			if want := (system.UserPathAddition{ProcessAdded: tt.wantAdded}); addition != want {
				t.Errorf("addition = %+v, want %+v", addition, want)
			}
			if got := os.Getenv("PATH"); got != tt.wantPath {
				t.Errorf("PATH = %q, want %q", got, tt.wantPath)
			}

			t.Setenv("PATH", tt.path)
			if err := system.AddToUserPath(tt.dir); err != nil {
				t.Fatalf("AddToUserPath() error = %v", err)
			}
			if got := os.Getenv("PATH"); got != tt.wantPath {
				t.Errorf("AddToUserPath: PATH = %q, want %q", got, tt.wantPath)
			}
		})
	}
}

func TestContractAddToUserPathReportsEnvironmentFailure(t *testing.T) {
	start := "/a" + string(os.PathListSeparator) + "/b"
	t.Setenv("PATH", start)
	if _, err := system.AddToUserPathWithResult("/bad\x00dir"); err == nil {
		t.Fatal("AddToUserPathWithResult() error = nil for a directory the environment cannot hold")
	}
	if err := system.AddToUserPath("/bad\x00dir"); err == nil {
		t.Fatal("AddToUserPath() error = nil for a directory the environment cannot hold")
	}
	if got := os.Getenv("PATH"); got != start {
		t.Fatalf("PATH = %q, want %q after the failed additions", got, start)
	}
}

func TestContractRemoveFromUserPath(t *testing.T) {
	sep := string(os.PathListSeparator)
	tests := []struct {
		name     string
		path     string
		dir      string
		wantPath string
	}{
		{"absent directory leaves PATH untouched", "/a" + sep + "/b", "/c", "/a" + sep + "/b"},
		{"removes the only entry", "/a", "/a", ""},
		{"removes the first entry", "/a" + sep + "/b" + sep + "/c", "/a", "/b" + sep + "/c"},
		{"removes the last entry", "/a" + sep + "/b" + sep + "/c", "/c", "/a" + sep + "/b"},
		{"removes only the first match", "/a" + sep + "/b" + sep + "/a", "/a", "/b" + sep + "/a"},
		{"match ignores letter case", "/x" + sep + "/A/Bin", "/a/bin", "/x"},
		{"match ignores a trailing slash", "/x" + sep + "/a/", "/a", "/x"},
		{"match ignores quotes and spaces around the entry", "/x" + sep + ` "/a" ` + sep + "/y", "/a", "/x" + sep + "/y"},
		{"match ignores quotes and spaces around the argument", "/x" + sep + "/a", ` "/a" `, "/x"},
		{"empty PATH stays empty", "", "/a", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PATH", tt.path)
			if err := system.RemoveFromUserPath(tt.dir); err != nil {
				t.Fatalf("RemoveFromUserPath() error = %v", err)
			}
			if got := os.Getenv("PATH"); got != tt.wantPath {
				t.Errorf("PATH = %q, want %q", got, tt.wantPath)
			}
		})
	}
}

func TestContractRollbackUserPathAddition(t *testing.T) {
	sep := string(os.PathListSeparator)
	start := "/a" + sep + "/b"

	t.Run("undoes an addition this call made", func(t *testing.T) {
		t.Setenv("PATH", start)
		addition, err := system.AddToUserPathWithResult("/new/bin")
		if err != nil {
			t.Fatal(err)
		}
		if err := system.RollbackUserPathAddition("/new/bin", addition); err != nil {
			t.Fatalf("RollbackUserPathAddition() error = %v", err)
		}
		if got := os.Getenv("PATH"); got != start {
			t.Fatalf("PATH = %q, want %q", got, start)
		}
	})

	t.Run("leaves an entry that was already present", func(t *testing.T) {
		t.Setenv("PATH", start)
		addition, err := system.AddToUserPathWithResult("/b")
		if err != nil {
			t.Fatal(err)
		}
		if err := system.RollbackUserPathAddition("/b", addition); err != nil {
			t.Fatalf("RollbackUserPathAddition() error = %v", err)
		}
		if got := os.Getenv("PATH"); got != start {
			t.Fatalf("PATH = %q, want %q", got, start)
		}
	})

	t.Run("the persistent flag alone removes nothing", func(t *testing.T) {
		t.Setenv("PATH", start)
		if err := system.RollbackUserPathAddition("/b", system.UserPathAddition{PersistentAdded: true}); err != nil {
			t.Fatalf("RollbackUserPathAddition() error = %v", err)
		}
		if got := os.Getenv("PATH"); got != start {
			t.Fatalf("PATH = %q, want %q", got, start)
		}
	})
}

func TestContractEnsureCommandDirFallbackOrder(t *testing.T) {
	t.Run("temporary directory when home is unusable", func(t *testing.T) {
		tmp := t.TempDir()
		homeFile := filepath.Join(t.TempDir(), "home-is-a-file")
		if err := os.WriteFile(homeFile, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("TMPDIR", tmp)
		for _, home := range []string{homeFile, filepath.Join(tmp, "missing-home"), ""} {
			t.Setenv("HOME", home)
			contractDeleteWorkingDir(t)
			cmd := exec.Command("contract-never-run")
			system.EnsureCommandDir(cmd)
			if cmd.Dir != os.TempDir() || cmd.Dir != tmp {
				t.Errorf("HOME=%q: cmd.Dir = %q, want the temporary directory %q", home, cmd.Dir, tmp)
			}
		}
	})

	t.Run("left empty when neither home nor the temporary directory exists", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing")
		t.Setenv("HOME", missing)
		t.Setenv("TMPDIR", missing)
		contractDeleteWorkingDir(t)
		cmd := exec.Command("contract-never-run")
		system.EnsureCommandDir(cmd)
		if cmd.Dir != "" {
			t.Fatalf("cmd.Dir = %q, want empty", cmd.Dir)
		}
	})

	t.Run("healthy working directory is kept even when home is unusable", func(t *testing.T) {
		t.Setenv("HOME", filepath.Join(t.TempDir(), "missing"))
		t.Chdir(t.TempDir())
		cmd := exec.Command("contract-never-run")
		system.EnsureCommandDir(cmd)
		if cmd.Dir != "" {
			t.Fatalf("cmd.Dir = %q, want empty", cmd.Dir)
		}
	})

	t.Run("only the Dir field is touched", func(t *testing.T) {
		contractDeleteWorkingDir(t)
		cmd := exec.Command("contract-never-run", "arg")
		cmd.Env = []string{"A=B"}
		system.EnsureCommandDir(cmd)
		if !strings.HasSuffix(cmd.Args[0], "contract-never-run") || len(cmd.Args) != 2 || !reflect.DeepEqual(cmd.Env, []string{"A=B"}) {
			t.Fatalf("command changed beyond Dir: args=%v env=%v", cmd.Args, cmd.Env)
		}
		if cmd.Dir == "" {
			t.Fatal("cmd.Dir still empty after the working directory was deleted")
		}
	})
}
