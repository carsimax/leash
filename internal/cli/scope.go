package cli

import (
	"fmt"
	"os"
	"strings"
)

// InstallScope says where install and sync write: the user's home (global)
// or the current working directory (workspace).
type InstallScope string

const (
	ScopeGlobal    InstallScope = "global"
	ScopeWorkspace InstallScope = "workspace"
	scopeEnvVar                 = "LSH_INSTALL_SCOPE"
)

// ResolveInstallScope returns the scope named by the flag, else by the
// LSH_INSTALL_SCOPE environment variable, else the global scope.
func ResolveInstallScope(flagValue string) (InstallScope, error) {
	value := strings.TrimSpace(flagValue)
	if value == "" {
		value = strings.TrimSpace(os.Getenv(scopeEnvVar))
	}
	if value == "" {
		return ScopeGlobal, nil
	}
	return parseInstallScope(value)
}

// parseInstallScope accepts exactly "global" or "workspace" (case-sensitive).
func parseInstallScope(value string) (InstallScope, error) {
	switch scope := InstallScope(value); scope {
	case ScopeGlobal, ScopeWorkspace:
		return scope, nil
	default:
		return "", fmt.Errorf("unsupported scope %q (valid: global, workspace)", value)
	}
}

// ResolveAgentConfigDir returns the directory agent files go under: the
// workspace for the workspace scope (when one is known), else the home.
func ResolveAgentConfigDir(scope InstallScope, homeDir, workspaceDir string) string {
	if scope == ScopeWorkspace && strings.TrimSpace(workspaceDir) != "" {
		return workspaceDir
	}
	return homeDir
}
