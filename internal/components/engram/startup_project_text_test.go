package engram

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var fullStartupContract = []invariant{
	{"resolve-before-initial-reads", "Make `mem_current_project` the first memory call: call it and wait for its result, and do not run it in parallel with `mem_context`, `mem_search` or `mem_review`"},
	{"cwd-only-when-schema-supports", "as `cwd` (or `directory`) only when the tool schema has that parameter; otherwise call it with no arguments"},
	{"first-match-stops", "take the first branch below that matches and stop there"},
	{"workspace-check-terminal", "the workspace directory is unknown, the returned `cwd` is missing or differs from it, or the call fails. skip the initial project-scoped reads, trust neither `project` nor `available_projects` from that result"},
	{"ambiguity-before-placeholder", "`available_projects` is non-empty or `project_source` is `ambiguous`, whether `project` is empty or not. do not guess and do not read memory yet"},
	{"ambiguous-exact-choice-not-key", "ask the user to choose exactly one value from `available_projects`. that value names a workspace alternative, not a project key, so it is never passed as `project`"},
	{"ambiguous-reresolve-or-unresolved", "accept only a unique result whose `cwd` matches it. otherwise the project stays unresolved: skip the initial reads"},
	{"unique-only-after-verified", "the workspace check passed, nothing is ambiguous, and `project` is non-empty"},
	{"unique-exact-key", "pass that exact returned value as `project`, unchanged"},
	{"no-project-skips", "`project` is empty and `available_projects` is empty. skip the initial reads"},
	{"no-invented-or-broad-fallback", "do not invent a name, drop `project` as a workaround, or search `all_projects`"},
	{"explicit-cross-project-recall-only", "**cross-project recall exception** (it applies whatever step 1 returned): search outside the resolved project, or when none resolved, only when the user explicitly asks to recall memory across projects or from a named other project. the requested scope does not become the current project, and a request to work on another project is not a request to recall from it"},
	{"searches-use-resolved-project", "searches in this section use the project resolved at session start"},
}

var slimStartupContract = []invariant{
	{"resolve-before-initial-reads", "before the first `mem_context`, `mem_search`, or `mem_review`, call `mem_current_project` and wait for it"},
	{"cwd-only-when-schema-supports", "pass the runtime workspace as `cwd` only if the tool schema accepts it"},
	{"workspace-guard-terminal", "apply the first matching rule and stop: (1) runtime workspace unknown, returned `cwd` missing or different, or the call fails: skip those initial reads"},
	{"ambiguity-exact-choice-not-key", "(2) `available_projects` non-empty or `project_source` `ambiguous`: ask the user to choose exactly one value, do not pass it as `project`"},
	{"ambiguous-reresolve-or-skip", "re-resolve only via `cwd` with that repository's directory, else skip those reads"},
	{"empty-project-skips", "(3) empty `project`: skip those reads"},
	{"unique-after-guards", "(4) otherwise pass the exact returned `project` as `project`"},
	{"no-invented-or-broad-fallback", "do not invent a name, and do not fall back to all projects unless the user explicitly asks to recall across projects or from a named other project"},
}

// missingStartup compares normalized phrases against normalized content and
// returns the names of the absent ones.
func missingStartup(content string, contract []invariant) []string {
	normalized := normalizeForSemanticMatch(content)
	missing := []string{}
	for _, inv := range contract {
		if !strings.Contains(normalized, normalizeForSemanticMatch(inv.phrase)) {
			missing = append(missing, inv.name)
		}
	}
	return missing
}

func assertInOrder(t *testing.T, surface, content string, phrases ...string) {
	t.Helper()
	normalized := normalizeForSemanticMatch(content)
	last := -1
	for _, phrase := range phrases {
		idx := strings.Index(normalized, normalizeForSemanticMatch(phrase))
		if idx <= last {
			t.Errorf("surface %q: %q missing or out of order (index %d, previous %d)", surface, phrase, idx, last)
			return
		}
		last = idx
	}
}

func injectedPrompt(t *testing.T, path string, inject func(home string) error) string {
	t.Helper()
	home := t.TempDir()
	if err := inject(home); err != nil {
		t.Fatalf("inject error = %v", err)
	}
	data, err := os.ReadFile(filepath.Join(home, path))
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", path, err)
	}
	return string(data)
}

func injectClaudeWithVersion(version string) func(home string) error {
	return func(home string) error {
		_, err := InjectWithOptions(home, claudeAdapter(), InjectOptions{Version: version})
		return err
	}
}

func TestStartupProjectResolution_RenderedAndInjectedSurfaces(t *testing.T) {
	const rulePath = ".claude/rules/lsh-engram.md"
	surfaces := []struct {
		name     string
		content  string
		contract []invariant
	}{
		{"full", protocolFull(), fullStartupContract},
		{"slim", protocolSlim(), slimStartupContract},
		{"injected claude slim", injectedPrompt(t, rulePath, injectClaudeWithVersion("1.18.0")), slimStartupContract},
		{"injected claude below floor", injectedPrompt(t, rulePath, injectClaudeWithVersion("")), fullStartupContract},
	}
	for _, s := range surfaces {
		for _, name := range missingStartup(s.content, s.contract) {
			t.Errorf("surface %q violates startup project-resolution invariant %q", s.name, name)
		}
	}
}

func TestStartupProjectResolution_OrderingAndSessionAuthority(t *testing.T) {
	full := protocolFull()
	assertInOrder(t, "full", full,
		"1. **Resolve the project before reading memory.**",
		"**Workspace check (terminal)**",
		"**Ambiguous**",
		"**Unique**",
		"**No project**",
		"2. **Use the runtime's session identity.**",
		"3. **Persist state.**",
		"**Cross-project recall exception** (it applies whatever step 1 returned)",
		"### When to search memory",
		"Searches in this section use the project resolved at session start",
	)
	assertInOrder(t, "slim", protocolSlim(),
		"call `mem_current_project` and wait for it",
		"(1) runtime workspace unknown",
		"(2) `available_projects` non-empty",
		"(3) empty `project`",
		"(4) otherwise pass the exact returned `project`",
	)

	normalized := normalizeForSemanticMatch(full)
	start := strings.Index(normalized, normalizeForSemanticMatch("1. **Resolve the project before reading memory.**"))
	end := strings.Index(normalized, normalizeForSemanticMatch("2. **Use the runtime's session identity.**"))
	if start < 0 || end < start {
		t.Fatal("full protocol missing bounded startup resolution step")
	}
	step := normalized[start:end]
	if strings.Contains(step, "mem_session_start") || strings.Contains(step, "session_id") {
		t.Error("startup project resolution must not touch session registration or identity")
	}

	if !strings.Contains(normalized, "do not call `mem_session_start` to create one") {
		t.Error("full protocol lost the top-level runtime session authority rule")
	}
}

func TestStartupProjectResolution_DetectorRejectsWeakenedBranches(t *testing.T) {
	cases := []struct {
		name     string
		content  string
		positive string
		weakened string
		contract []invariant
	}{
		{
			name:     "full ambiguous guess",
			content:  protocolFull(),
			positive: "ask the user to choose exactly one value from `available_projects`. that value names a workspace alternative, not a project key, so it is never passed as `project`",
			weakened: "pick the most likely value from `available_projects` and pass it as `project`",
			contract: fullStartupContract,
		},
		{
			name:     "full broad fallback",
			content:  protocolFull(),
			positive: "or search `all_projects`",
			weakened: "or fall back to an `all_projects` search",
			contract: fullStartupContract,
		},
		{
			name:     "full workspace mismatch accepted",
			content:  protocolFull(),
			positive: "skip the initial project-scoped reads, trust neither `project` nor `available_projects` from that result",
			weakened: "continue with the returned `project`",
			contract: fullStartupContract,
		},
		{
			name:     "full work request as recall consent",
			content:  protocolFull(),
			positive: "asks to recall memory across projects or from a named other project",
			weakened: "asks for another project",
			contract: fullStartupContract,
		},
		{
			name:     "slim ambiguous guess",
			content:  protocolSlim(),
			positive: "ask the user to choose exactly one value, do not pass it as `project`",
			weakened: "pick the most likely value and pass it as `project`",
			contract: slimStartupContract,
		},
		{
			name:     "slim workspace mismatch falls through",
			content:  protocolSlim(),
			positive: "or the call fails: skip those initial reads",
			weakened: "or the call fails: continue to the next rule",
			contract: slimStartupContract,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			normalized := normalizeForSemanticMatch(tc.content)
			mutated := strings.Replace(normalized,
				normalizeForSemanticMatch(tc.positive),
				normalizeForSemanticMatch(tc.weakened), 1)
			if mutated == normalized {
				t.Fatalf("positive branch %q not found", tc.positive)
			}
			if len(missingStartup(mutated, tc.contract)) == 0 {
				t.Fatal("weakened startup branch was incorrectly accepted")
			}
		})
	}
}
