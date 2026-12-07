package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	componentuninstall "github.com/gentleman-programming/gentle-ai/v5/internal/components/uninstall"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// UninstallFlags is the parsed form of `lsh uninstall` arguments.
type UninstallFlags struct {
	Agents     []string
	Components []string
	All        bool
	Yes        bool
}

// ParseUninstallFlags parses and validates `lsh uninstall` arguments. On error
// it returns the zero flags.
func ParseUninstallFlags(args []string) (UninstallFlags, error) {
	var flags UninstallFlags
	fs := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	registerListFlag(fs, "agent", &flags.Agents)
	registerListFlag(fs, "agents", &flags.Agents)
	registerListFlag(fs, "component", &flags.Components)
	registerListFlag(fs, "components", &flags.Components)
	fs.BoolVar(&flags.All, "all", false, "remove managed configuration for all supported agents")
	fs.BoolVar(&flags.Yes, "yes", false, "skip confirmation prompt")
	fs.BoolVar(&flags.Yes, "y", false, "skip confirmation prompt")

	if err := parseCommandFlags(fs, args); err != nil {
		return UninstallFlags{}, err
	}
	if fs.NArg() > 0 {
		return UninstallFlags{}, fmt.Errorf("unexpected uninstall argument %q", fs.Arg(0))
	}
	if flags.All && (len(flags.Agents) > 0 || len(flags.Components) > 0) {
		return UninstallFlags{}, errors.New("--all cannot be combined with --agent/--agents or --component/--components")
	}
	if !flags.All && len(flags.Agents) == 0 {
		return UninstallFlags{}, errors.New("partial uninstall requires at least one --agent/--agents or use --all")
	}
	return flags, nil
}

// RunUninstall runs `lsh uninstall`: it confirms unless --yes was given and
// calls the uninstall service. The caller renders the report.
func RunUninstall(args []string, stdout io.Writer) (componentuninstall.Result, error) {
	flags, err := ParseUninstallFlags(args)
	if err != nil {
		return componentuninstall.Result{}, writeHelpRequest(err, stdout)
	}
	home, err := osUserHomeDir()
	if err != nil {
		return componentuninstall.Result{}, fmt.Errorf("resolve home directory: %w", err)
	}
	workspace, err := os.Getwd()
	if err != nil {
		return componentuninstall.Result{}, fmt.Errorf("resolve workspace directory: %w", err)
	}
	if !flags.Yes {
		confirmed, err := confirmUninstall(stdout, os.Stdin, flags)
		if err != nil {
			return componentuninstall.Result{}, err
		}
		if !confirmed {
			_, _ = fmt.Fprintln(stdout, "uninstall cancelled")
			return componentuninstall.Result{}, nil
		}
	}
	if flags.All {
		return componentuninstall.CompleteUninstall(home, workspace, AppVersion)
	}
	return componentuninstall.PartialUninstall(home, workspace, AppVersion, flags.Agents, flags.Components)
}

func confirmUninstall(stdout io.Writer, stdin io.Reader, flags UninstallFlags) (bool, error) {
	target := "This will remove lsh managed configuration from all supported agents."
	if !flags.All {
		names := make([]string, 0, len(flags.Agents))
		for _, id := range flags.Agents {
			names = append(names, agentDisplayName(model.AgentID(id)))
		}
		target = "This will remove lsh managed configuration from: " + strings.Join(names, ", ")
	}
	components := "all managed uninstallable components"
	if len(flags.Components) > 0 {
		components = strings.Join(flags.Components, ", ")
	}
	_, _ = fmt.Fprintf(stdout, "%s\nComponents: %s\nA backup snapshot will be created before any file is modified.\nType 'yes' to confirm: ", target, components)

	answer, provided, err := readConfirmationLine(stdin)
	if err != nil {
		return false, fmt.Errorf("read uninstall confirmation: %w", err)
	}
	if !provided {
		return false, errors.New("no confirmation provided (use --yes to skip prompt)")
	}
	return isConfirmation(answer), nil
}

// RunUninstallWithSelection removes the selected components for the selected
// agents without prompting.
func RunUninstallWithSelection(homeDir, workspaceDir string, agentIDs []model.AgentID, componentIDs []model.ComponentID) (componentuninstall.Result, error) {
	return componentuninstall.PartialUninstall(homeDir, workspaceDir, AppVersion, agentIDStrings(agentIDs), componentIDStrings(componentIDs))
}

// RunUninstallWithSelectionAndEngramScope is RunUninstallWithSelection with an
// explicit Engram uninstall scope.
func RunUninstallWithSelectionAndEngramScope(homeDir, workspaceDir string, agentIDs []model.AgentID, componentIDs []model.ComponentID, engramScope model.EngramUninstallScope) (componentuninstall.Result, error) {
	return componentuninstall.PartialUninstallWithEngramScopeSelection(homeDir, workspaceDir, AppVersion, agentIDStrings(agentIDs), componentIDStrings(componentIDs), engramScope)
}

func agentIDStrings(ids []model.AgentID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, string(id))
	}
	return out
}

func componentIDStrings(ids []model.ComponentID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, string(id))
	}
	return out
}

// agentDisplayName is the catalog name of an agent, or the ID when unknown.
func agentDisplayName(id model.AgentID) string {
	for _, agent := range catalog.AllAgents() {
		if agent.ID == id {
			return agent.Name
		}
	}
	return string(id)
}

func agentDisplayNames(ids []model.AgentID) string {
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		names = append(names, agentDisplayName(id))
	}
	return strings.Join(names, ", ")
}

// RenderUninstallReport renders the result of an uninstall, without a trailing
// newline.
func RenderUninstallReport(result componentuninstall.Result) string {
	var lines []string
	if len(result.FailedAgents) > 0 {
		lines = append(lines, "Managed uninstall partially complete: "+agentDisplayNames(result.FailedAgents)+" failed")
	} else {
		lines = append(lines, "Managed uninstall complete")
	}
	if result.Manifest.ID != "" {
		lines = append(lines,
			fmt.Sprintf("Backup: %s (%s)", result.Manifest.ID, result.Manifest.DisplayLabel()),
			"Backup path: "+result.BackupPath)
	}
	lines = append(lines,
		fmt.Sprintf("Changed files: %d", len(result.ChangedFiles)),
		fmt.Sprintf("Removed files: %d", len(result.RemovedFiles)),
		fmt.Sprintf("Removed directories: %d", len(result.RemovedDirectories)))
	if len(result.AgentsRemovedFromState) > 0 {
		lines = append(lines, "Updated state.json: removed "+agentDisplayNames(result.AgentsRemovedFromState))
	}

	workdir, _ := os.Getwd()
	for _, section := range []struct {
		title string
		items []string
	}{
		{"Rewritten files:", result.ChangedFiles},
		{"Deleted files:", result.RemovedFiles},
		{"Deleted directories:", result.RemovedDirectories},
		{"Manual cleanup required:", result.ManualActions},
	} {
		if len(section.items) == 0 {
			continue
		}
		lines = append(lines, "", section.title)
		items := append([]string(nil), section.items...)
		sort.Strings(items)
		for _, item := range items {
			lines = append(lines, "  - "+reportPath(item, workdir))
		}
	}
	return strings.Join(lines, "\n")
}

// reportPath prints a path inside workdir relative to it and anything else as
// given.
func reportPath(item, workdir string) string {
	if workdir == "" || !filepath.IsAbs(item) {
		return item
	}
	rel, err := filepath.Rel(workdir, item)
	if err != nil || strings.HasPrefix(rel, "..") {
		return item
	}
	return rel
}
