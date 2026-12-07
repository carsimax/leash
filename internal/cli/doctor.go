package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/engram"
	"github.com/gentleman-programming/gentle-ai/v5/internal/doctor"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/storage"
)

// Report vocabulary, shared with internal/doctor.
type (
	CheckStatus  = doctor.Status
	CheckResult  = doctor.Result
	DoctorReport = doctor.Report
)

const (
	CheckStatusPass = doctor.StatusPass
	CheckStatusWarn = doctor.StatusWarn
	CheckStatusFail = doctor.StatusFail
)

const (
	engramHealthEnvVar  = "ENGRAM_BASE_URL"
	engramHealthTimeout = 3 * time.Second

	diskWarnThreshold int64 = 100 << 20
	diskFailThreshold int64 = 10 << 20
	bytesPerMB              = 1 << 20
)

// Injection points of the doctor checks.
var (
	doctorReadStateFn   = state.Read
	lookPathFn          = exec.LookPath
	availableBytesFn    = storage.AvailableBytes
	osUserHomeDirDoctor = os.UserHomeDir
	pathDirsFn          = func() []string { return filepath.SplitList(os.Getenv("PATH")) }
	osExecutableDoctor  = os.Executable
	engramProbeStdioFn  = engram.ProbeStdio
	httpGetFn           = doctorHTTPGet
)

// doctorAgentBinaries maps an installed agent ID to the binary it needs.
var doctorAgentBinaries = map[model.AgentID]string{
	model.AgentClaudeCode: "claude",
}

// RunDoctor prints a read-only health report followed by the informational
// Claude status section. Failed checks do not make it return an error.
func RunDoctor(ctx context.Context, w io.Writer) error {
	homeDir, err := osUserHomeDirDoctor()
	if err != nil {
		return fmt.Errorf("resolve home directory: %w", err)
	}
	var installedAgents []string
	if installed, err := state.Read(homeDir); err == nil {
		installedAgents = installed.InstalledAgents
	}
	pathDirs := pathDirsFn()

	var checks []doctor.Check
	for _, tool := range requiredDoctorTools(installedAgents) {
		checks = append(checks, doctor.Check{
			ID:  doctor.ToolCheckID(tool),
			Run: func(ctx context.Context) CheckResult { return checkOneToolContext(ctx, tool, pathDirs) },
		})
	}
	checks = append(checks,
		doctor.Check{ID: doctor.CheckStateJSON, Run: func(context.Context) CheckResult { return checkStateJSON(homeDir) }},
		doctor.Check{ID: doctor.CheckInstalledAssetVersion, Run: func(context.Context) CheckResult { return checkInstalledAssetVersion(homeDir) }},
		doctor.Check{ID: doctor.CheckEngramReachable, Run: func(ctx context.Context) CheckResult {
			return checkEngramReachable(ctx, homeDir, installedAgents)
		}},
		doctor.Check{ID: doctor.CheckDiskSpace, Run: func(context.Context) CheckResult { return checkDiskSpace(homeDir) }},
	)

	renderDoctorReport(w, doctor.Runner{Checks: checks}.Run(ctx))
	return writeDoctorStatus(ctx, w, homeDir)
}

// requiredDoctorTools lists lsh, engram, then the binary of every installed
// agent that has one, each once.
func requiredDoctorTools(installedAgents []string) []string {
	tools := []string{"lsh", "engram"}
	for _, id := range installedAgents {
		binary, known := doctorAgentBinaries[model.AgentID(id)]
		if !known || slices.Contains(tools, binary) {
			continue
		}
		tools = append(tools, binary)
	}
	return tools
}

// ─── state:json ─────────────────────────────────────────────────────────────

func checkStateJSON(homeDir string) CheckResult {
	result := evaluateStateJSON(homeDir)
	result.Name = doctor.CheckStateJSON
	return result
}

func evaluateStateJSON(homeDir string) CheckResult {
	statePath := state.Path(homeDir)
	installed, err := doctorReadStateFn(homeDir)
	if err != nil {
		return stateReadFailure(statePath, err)
	}

	var agentIDs []string
	var adapters []agents.Adapter
	for _, id := range installed.InstalledAgents {
		adapter, err := agents.NewAdapter(model.AgentID(id))
		if err != nil {
			continue
		}
		agentIDs = append(agentIDs, id)
		adapters = append(adapters, adapter)
	}
	if len(agentIDs) == 0 {
		return CheckResult{
			Status: CheckStatusWarn,
			Detail: fmt.Sprintf("state file found at %s with no installed agents", statePath),
			Remedy: doctor.NewRemedy(doctor.RemedyInstall, "Run 'lsh install' to configure agents"),
		}
	}

	var missing, dangling []string
	for i, adapter := range adapters {
		if !adapter.SupportsSkills() && !adapter.SupportsSystemPrompt() && !adapter.SupportsMCP() {
			continue
		}
		finding := inspectManagedConfigPath(homeDir, adapter.GlobalConfigDir(homeDir))
		switch finding.kind {
		case configPathUninspectable:
			return CheckResult{Status: CheckStatusWarn, Detail: finding.text + "; inspect or repair it manually, then re-run 'lsh doctor'"}
		case configPathDangling:
			dangling = append(dangling, finding.text)
		case configPathMissing:
			missing = append(missing, agentIDs[i])
		}
	}
	if len(dangling) > 0 {
		detail := fmt.Sprintf("state lists %d agent(s) whose managed config paths are dangling symlinks: %s; inspect or repair these paths manually, then re-run 'lsh doctor'",
			len(dangling), strings.Join(dangling, ", "))
		if len(missing) > 0 {
			detail += "; genuinely absent config dirs: " + strings.Join(missing, ", ")
		}
		return CheckResult{Status: CheckStatusWarn, Detail: detail}
	}
	if len(missing) > 0 {
		return CheckResult{
			Status: CheckStatusWarn,
			Detail: fmt.Sprintf("state lists %d agent(s) whose config dirs are missing: %s", len(missing), strings.Join(missing, ", ")),
			Remedy: doctor.NewRemedy(doctor.RemedySync, "Run 'lsh sync' to restore missing config files"),
		}
	}
	return CheckResult{
		Status: CheckStatusPass,
		Detail: fmt.Sprintf("state file OK — %d agent(s) installed: %s", len(agentIDs), strings.Join(agentIDs, ", ")),
	}
}

func stateReadFailure(statePath string, err error) CheckResult {
	var pathErr *fs.PathError
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return CheckResult{
			Status: CheckStatusWarn,
			Detail: fmt.Sprintf("state file not found at %s (expected for first-time install)", statePath),
			Remedy: doctor.NewRemedy(doctor.RemedyInstall, "Run 'lsh install' to create initial state"),
		}
	case errors.Is(err, fs.ErrPermission):
		return CheckResult{
			Status: CheckStatusFail,
			Detail: fmt.Sprintf("failed to read %s: %v", statePath, err),
			Remedy: doctor.NewRemedy(doctor.RemedyInspectStateAccess, fmt.Sprintf(
				"Inspect permissions and ownership of %s and its parent directory, then re-run 'lsh doctor'; keep the existing state file", statePath)),
		}
	case errors.As(err, &pathErr):
		return CheckResult{
			Status: CheckStatusFail,
			Detail: fmt.Sprintf("failed to read %s: %v", statePath, err),
			Remedy: doctor.NewRemedy(doctor.RemedyInspectStateAccess, fmt.Sprintf(
				"Inspect the file and parent directory for access or filesystem problems at %s, then re-run 'lsh doctor'; keep the existing state file", statePath)),
		}
	default:
		return CheckResult{
			Status: CheckStatusFail,
			Detail: fmt.Sprintf("failed to parse %s: %v", statePath, err),
			Remedy: doctor.NewRemedy(doctor.RemedyRepairState, fmt.Sprintf(
				"Restore a valid backup or repair %s while preserving your installation settings, then re-run 'lsh doctor'", statePath)),
		}
	}
}

type configPathKind int

const (
	configPathPresent configPathKind = iota
	configPathMissing
	configPathDangling
	configPathUninspectable
)

// configPathFinding classifies one managed config path; text is the listed
// item for a dangling path and the detail for an uninspectable one.
type configPathFinding struct {
	kind configPathKind
	text string
}

// inspectManagedConfigPath classifies dir without changing anything.
func inspectManagedConfigPath(homeDir, dir string) configPathFinding {
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return inspectMissingConfigPath(homeDir, dir)
	}
	if err != nil {
		return uninspectableConfigPath(dir, err)
	}
	if info.Mode()&fs.ModeSymlink == 0 {
		return configPathFinding{kind: configPathPresent}
	}
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return configPathFinding{kind: configPathDangling, text: dir}
	} else if err != nil {
		return configPathFinding{kind: configPathUninspectable,
			text: fmt.Sprintf("managed config symlink target %s could not be inspected: %v", dir, err)}
	}
	return configPathFinding{kind: configPathPresent}
}

// inspectMissingConfigPath tells a genuinely absent dir from one below a
// dangling symlink, looking only at ancestors strictly below the home
// directory.
func inspectMissingConfigPath(homeDir, dir string) configPathFinding {
	for ancestor := filepath.Dir(dir); isStrictlyBelow(homeDir, ancestor); ancestor = filepath.Dir(ancestor) {
		info, err := os.Lstat(ancestor)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return uninspectableConfigPath(dir, err)
		}
		switch {
		case info.IsDir():
			return configPathFinding{kind: configPathMissing}
		case info.Mode()&fs.ModeSymlink != 0:
			if _, err := os.Stat(ancestor); errors.Is(err, fs.ErrNotExist) {
				return configPathFinding{kind: configPathDangling, text: fmt.Sprintf("%s (dangling ancestor symlink %s)", dir, ancestor)}
			} else if err != nil {
				return uninspectableConfigPath(dir, err)
			}
			return configPathFinding{kind: configPathMissing}
		default:
			// refusal:by-design world-action: a file sits where a config directory belongs and must be moved by hand
			return uninspectableConfigPath(dir, fmt.Errorf("ancestor %s is not a directory", ancestor))
		}
	}
	return configPathFinding{kind: configPathMissing}
}

func uninspectableConfigPath(dir string, cause error) configPathFinding {
	return configPathFinding{kind: configPathUninspectable,
		text: fmt.Sprintf("managed config path %s could not be inspected: %v", dir, cause)}
}

// isStrictlyBelow reports whether path lies strictly inside base, lexically.
func isStrictlyBelow(base, path string) bool {
	rel, err := filepath.Rel(base, path)
	return err == nil && rel != "." && rel != ".." && !filepath.IsAbs(rel) &&
		!strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// ─── installed:asset_version ────────────────────────────────────────────────

func checkInstalledAssetVersion(homeDir string) CheckResult {
	installed, err := state.Read(homeDir)
	if err != nil {
		return CheckResult{Status: CheckStatusPass, Detail: "no state file found — asset version check skipped"}
	}
	recorded := installed.InstalledBinaryVersion
	switch recorded {
	case "":
		return CheckResult{Status: CheckStatusPass, Detail: "no installed binary version recorded in state file — check skipped"}
	case AppVersion:
		return CheckResult{Status: CheckStatusPass, Detail: fmt.Sprintf("installed assets match running binary version (%s)", AppVersion)}
	}
	return CheckResult{
		Status: CheckStatusWarn,
		Detail: fmt.Sprintf("installed assets were configured by lsh %s, but running binary is %s — %s", recorded, AppVersion, assetVersionRemediation()),
	}
}

// assetVersionRemediation names the sync command of the running build.
func assetVersionRemediation() string {
	executable, err := osExecutableDoctor()
	if err != nil || !managedAssetsArgvZeroIdentity(executable) {
		return "cannot determine the absolute invoked executable path; run sync using the absolute path of this running build to update installed assets"
	}
	text := "run `" + managedAssetsExecutableToken(executable) + " sync` to update installed assets"
	if onPath, err := lookPathFn("lsh"); err == nil && !sameDoctorFile(onPath, executable) {
		text += "; lsh on PATH resolves to " + onPath + ", which differs from the running executable; use the invoked path above"
	}
	return text
}

// sameDoctorFile compares two paths after resolving symlinks; a path that
// cannot be resolved is compared cleaned.
func sameDoctorFile(a, b string) bool {
	return canonicalDoctorPath(a) == canonicalDoctorPath(b)
}

func canonicalDoctorPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return filepath.Clean(path)
}

// ─── engram:reachable ───────────────────────────────────────────────────────

func checkEngramReachable(ctx context.Context, homeDir string, installedAgents []string) CheckResult {
	var result CheckResult
	if base := strings.TrimSpace(os.Getenv(engramHealthEnvVar)); base != "" {
		result = checkEngramHTTP(strings.TrimRight(base, "/") + "/health")
	} else {
		result = checkEngramStdio(ctx, homeDir, installedAgents)
	}
	result.Name = doctor.CheckEngramReachable
	return result
}

func checkEngramHTTP(url string) CheckResult {
	code, err := httpGetFn(url, engramHealthTimeout)
	switch {
	case err != nil:
		return CheckResult{
			Status: CheckStatusFail,
			Detail: fmt.Sprintf("engram health endpoint unreachable at %s (from %s): %v", url, engramHealthEnvVar, err),
			Remedy: doctor.NewRemedy(doctor.RemedyStartEngram, "Start 'engram serve' or fix "+engramHealthEnvVar),
		}
	case code < 200 || code > 299:
		return CheckResult{
			Status: CheckStatusWarn,
			Detail: fmt.Sprintf("engram health endpoint %s returned HTTP %d", url, code),
			Remedy: doctor.NewRemedy(doctor.RemedyInspectEngram, "Check engram logs for errors"),
		}
	}
	return CheckResult{Status: CheckStatusPass, Detail: fmt.Sprintf("engram health endpoint OK at %s (HTTP %d)", url, code)}
}

func checkEngramStdio(ctx context.Context, homeDir string, installedAgents []string) CheckResult {
	commands, err := engram.ReadPersistedStdioCommands(homeDir, installedAgents)
	if err != nil {
		return CheckResult{
			Status: CheckStatusFail,
			Detail: fmt.Sprintf("engram MCP persisted configuration is invalid: %v", err),
			Remedy: doctor.NewRemedy(doctor.RemedyInspectEngram, "Repair the persisted Engram MCP configuration, then run 'lsh sync'"),
		}
	}
	if len(commands) == 0 {
		return CheckResult{
			Status: CheckStatusWarn,
			Detail: "engram MCP not probed: no persisted MCP configuration found for installed agents",
			Remedy: doctor.NewRemedy(doctor.RemedySync, "Run 'lsh sync' to restore the Engram MCP configuration"),
		}
	}
	sources := make([]string, 0, len(commands))
	for _, command := range commands {
		err := engramProbeStdioFn(ctx, command.Timeout, command.Command, command.Args...)
		switch {
		case err == nil:
			sources = append(sources, command.Source)
			continue
		case errors.Is(err, engram.ErrNotInstalled):
			return CheckResult{
				Status: CheckStatusWarn,
				Detail: fmt.Sprintf("engram MCP not probed: persisted command in %s is not found on PATH (see the tool:engram check)", command.Source),
			}
		case errors.Is(err, context.DeadlineExceeded):
			return CheckResult{
				Status: CheckStatusFail,
				Detail: fmt.Sprintf("engram MCP (stdio) did not answer within %s for persisted configuration %s", engram.StdioProbeDeadline(command.Timeout), command.Source),
				Remedy: doctor.NewRemedy(doctor.RemedyInspectEngram, fmt.Sprintf(
					"Raise the Engram MCP server's timeout in %s if the store is simply slow to start, or check whether the process is hanging", command.Source)),
			}
		default:
			return CheckResult{
				Status: CheckStatusFail,
				Detail: fmt.Sprintf("engram MCP (stdio) initialize handshake failed for persisted configuration %s: %v", command.Source, err),
				Remedy: doctor.NewRemedy(doctor.RemedyInspectEngram, "Check the Engram MCP command and arguments in "+command.Source),
			}
		}
	}
	return CheckResult{
		Status: CheckStatusPass,
		Detail: "engram MCP (stdio) answered the initialize handshake for persisted configuration: " + strings.Join(sources, ", "),
	}
}

// doctorHTTPGet is the default httpGetFn: one GET, body closed, status
// code returned.
func doctorHTTPGet(url string, timeout time.Duration) (int, error) {
	client := &http.Client{Timeout: timeout}
	response, err := client.Get(url)
	if err != nil {
		return 0, err
	}
	_ = response.Body.Close()
	return response.StatusCode, nil
}

// ─── disk:space ─────────────────────────────────────────────────────────────

func checkDiskSpace(homeDir string) CheckResult {
	result := evaluateDiskSpace(filepath.Join(homeDir, ".lsh"))
	result.Name = doctor.CheckDiskSpace
	return result
}

func evaluateDiskSpace(dir string) CheckResult {
	free, err := availableBytesFn(dir)
	if err != nil {
		return CheckResult{Status: CheckStatusWarn, Detail: fmt.Sprintf("could not determine free disk space for %s: %v", dir, err)}
	}
	mb := free / bytesPerMB
	switch {
	case free < diskFailThreshold:
		return CheckResult{
			Status: CheckStatusFail,
			Detail: fmt.Sprintf("critically low disk space: %d MB free on %s filesystem", mb, dir),
			Remedy: doctor.NewRemedy(doctor.RemedyFreeDiskSpace, "Free up disk space before running install or sync operations"),
		}
	case free < diskWarnThreshold:
		return CheckResult{
			Status: CheckStatusWarn,
			Detail: fmt.Sprintf("low disk space: %d MB free on %s filesystem", mb, dir),
			Remedy: doctor.NewRemedy(doctor.RemedyFreeDiskSpace, "Consider freeing disk space"),
		}
	}
	return CheckResult{Status: CheckStatusPass, Detail: fmt.Sprintf("%d MB free on %s filesystem", mb, dir)}
}

// ─── report ─────────────────────────────────────────────────────────────────

var doctorStatusIcons = map[CheckStatus]string{
	CheckStatusPass: "[ok]",
	CheckStatusWarn: "[!!]",
	CheckStatusFail: "[xx]",
}

func renderDoctorReport(w io.Writer, report DoctorReport) {
	fmt.Fprintln(w, "lsh doctor — system health check")
	fmt.Fprintln(w, strings.Repeat("=", 39))
	fmt.Fprintln(w)
	counts := map[CheckStatus]int{}
	for _, check := range report.Checks {
		counts[check.Status]++
		icon, known := doctorStatusIcons[check.Status]
		if !known {
			icon = "[??]"
		}
		fmt.Fprintf(w, "  %s  %-30s %s\n", icon, check.Name, check.Detail)
		if check.Remedy != nil {
			fmt.Fprintf(w, "       Remedy: %s\n", check.Remedy.Description)
		}
	}
	fmt.Fprintf(w, "\nSummary: %d passed, %d failed, %d warnings\n", counts[CheckStatusPass], counts[CheckStatusFail], counts[CheckStatusWarn])
	overall := "healthy"
	switch {
	case counts[CheckStatusFail] > 0:
		overall = "unhealthy"
	case counts[CheckStatusWarn] > 0:
		overall = "degraded"
	}
	fmt.Fprintf(w, "Status:  %s\n", overall)
}
