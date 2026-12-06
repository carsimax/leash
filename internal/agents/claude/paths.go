// Package claude knows where Claude Code keeps its user configuration and
// how lsh writes into it.
//
// Every path is a pure function of the home directory argument: the package
// reads no environment variable, has no notion of scope, never expands "~",
// never resolves symbolic links and never makes a path absolute. Existing
// installations, backups and uninstall all assume these exact locations.
package claude

import "path/filepath"

// Fixed names under the home directory.
const (
	configRootName   = ".claude"
	userConfigName   = ".claude.json"
	rulesDirName     = "rules"
	skillsDirName    = "skills"
	commandsDirName  = "commands"
	subAgentsDirName = "agents"
	outputStylesName = "output-styles"
	mcpDirName       = "mcp"
	settingsFileName = "settings.json"
	promptFileName   = "CLAUDE.md"
	mcpFileSuffix    = ".json"
)

// File names of the lsh-owned rule files in the rules directory. Renaming one
// leaves the old file loaded by Claude Code.
const (
	RuleEngram       = "lsh-engram.md"
	RuleCodeGraph    = "lsh-codegraph.md"
	RuleCommits      = "lsh-commits.md"
	RuleOrchestrator = "lsh-orchestrator.md"
	RuleODD          = "lsh-odd.md"
	RuleSafety       = "lsh-safety.md"
)

// inConfigRoot is the single definition of the config root: it joins elements
// under <homeDir>/.claude. Elements are not validated, so the result is
// whatever filepath.Join makes of them.
func inConfigRoot(homeDir string, elements ...string) string {
	parts := make([]string, 0, len(elements)+2)
	parts = append(parts, homeDir, configRootName)
	parts = append(parts, elements...)
	return filepath.Join(parts...)
}

// ConfigPath returns the Claude config root, <homeDir>/.claude.
func ConfigPath(homeDir string) string {
	return inConfigRoot(homeDir)
}

// UserConfigPath returns <homeDir>/.claude.json, the user config file that
// sits beside the config root and also carries the login session.
func UserConfigPath(homeDir string) string {
	return filepath.Join(homeDir, userConfigName)
}

// RulesDir returns the directory of rule files, <homeDir>/.claude/rules.
func RulesDir(homeDir string) string {
	return inConfigRoot(homeDir, rulesDirName)
}

// RulePath returns the path of the rule file name in the rules directory.
func RulePath(homeDir, name string) string {
	return inConfigRoot(homeDir, rulesDirName, name)
}

// promptFilePath returns <homeDir>/.claude/CLAUDE.md.
func promptFilePath(homeDir string) string {
	return inConfigRoot(homeDir, promptFileName)
}
