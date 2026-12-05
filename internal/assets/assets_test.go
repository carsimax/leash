package assets

import (
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestODDOnlyEmbeddedInventory guards every shipped runtime, not just one
// install layout. Mixed orchestrators are retained and rewritten separately.
func TestODDOnlyEmbeddedInventory(t *testing.T) {
	var forbidden []string
	err := fs.WalkDir(FS, ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		for _, part := range strings.Split(path, "/") {
			if strings.HasPrefix(part, "sdd-") || strings.HasPrefix(part, "gentle-sdd-") || part == "sdd" || part == "openspec-convention.md" {
				forbidden = append(forbidden, path)
				break
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(forbidden) != 0 {
		t.Errorf("embedded inventory still ships SDD-only assets: %s", strings.Join(forbidden, ", "))
	}
}

// The orchestrator prompt is authored one file per installed artifact: two
// rules and nine skills, each skill with frontmatter that carries its own name.
func TestClaudeOrchestratorAssetLayout(t *testing.T) {
	rules, err := fs.Glob(FS, "claude/orchestrator/rules/*.md")
	if err != nil || !slices.Equal(rules, []string{"claude/orchestrator/rules/lsh-odd.md", "claude/orchestrator/rules/lsh-orchestrator.md"}) {
		t.Fatalf("orchestrator rule assets = %v, %v", rules, err)
	}
	skills, err := fs.Glob(FS, "claude/orchestrator/skills/*.md")
	if err != nil || len(skills) != 9 {
		t.Fatalf("orchestrator skill assets = %v, %v; want 9", skills, err)
	}
	for _, path := range skills {
		name := strings.TrimSuffix(strings.TrimPrefix(path, "claude/orchestrator/skills/"), ".md")
		if content := MustRead(path); !strings.HasPrefix(content, "---\nname: "+name+"\ndescription: \"") {
			t.Errorf("%s does not open with frontmatter naming %s", path, name)
		}
	}
	entries, err := FS.ReadDir("claude/orchestrator")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		// workspace/ is transitional: it goes away with the byte-identity golden.
		if name := entry.Name(); name != "rules" && name != "skills" && name != "workspace" {
			t.Errorf("unexpected entry claude/orchestrator/%s", name)
		}
	}
}

// TestSharedReferencesDoNotAdvertiseSDD checks the content installed under
// skills/_shared, not only the skill names in the embedded inventory.
func TestSharedReferencesDoNotAdvertiseSDD(t *testing.T) {
	entries, err := fs.ReadDir(FS, "skills/_shared")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("no shared references embedded")
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		path := "skills/_shared/" + entry.Name()
		t.Run(entry.Name(), func(t *testing.T) {
			for lineNumber, line := range strings.Split(MustRead(path), "\n") {
				if sharedReferenceInvitesSDD(line) {
					t.Errorf("%s:%d advertises retired workflow: %s", path, lineNumber+1, line)
				}
			}
		})
	}
}

func sharedReferenceInvitesSDD(line string) bool {
	lower := strings.ToLower(line)
	// Historical negative controls are evidence, not instructions.
	if strings.Contains(lower, "historical negative control:") {
		return false
	}
	return regexp.MustCompile(`\bsdd\b|sdd[-/]|openspec|spec-driven`).MatchString(lower)
}

func TestSharedReferenceNegativeControls(t *testing.T) {
	for _, tc := range []struct {
		line string
		want bool
	}{
		{"Historical negative control: do not run sdd-apply or create OpenSpec files.", false},
		{"<!-- lsh-orchestrator-section:Language Domain Contract:start -->", false},
		{"<!-- sdd-orchestrator-section:Language Domain Contract:start -->", true},
		{"Run sdd-apply and persist in openspec/.", true},
		{"Use spec-driven development for this task.", true},
	} {
		if got := sharedReferenceInvitesSDD(tc.line); got != tc.want {
			t.Errorf("sharedReferenceInvitesSDD(%q) = %v, want %v", tc.line, got, tc.want)
		}
	}
}

// retiredWorkRunCeremonyTokens enumerates the managed-WorkRun control-plane
// vocabulary that organic routing retires. Prompt assets are the one place this
// ceremony can outlive its Go source, because nothing compiles them — so every
// token is checked against every orchestrator instead of a sample.
var retiredWorkRunCeremonyTokens = []string{
	"work-capabilities",
	"work-start",
	"work-advance",
	"work-route",
	"work-status",
	"work-transition",
	"work-reconcile",
	"work-verification-decide",
	"WorkRun",
	"authorizedTransition",
	"Capability stop rule",
	"connectorSessionRef",
	"LSH_PRODUCTIVE_RUNTIME",
	"{{LSH_RUNTIME_AGENT_ID}}",
	"--contract lsh.work-",
}

// lsh#6067 (Gentle Shell parity): parallel writer units launch together
// in one turn, or a parent launches one per turn and they run one after
// another. "Background mode" is a Gentle Shell setting the hand-maintained
// assets' runtimes do not define, so only Pi's routing render names it.
func TestShippedAssetsLaunchParallelUnitsInOneTurn(t *testing.T) {
	const launch = "launched together"
	const backgroundMode = "in background when background mode is on"
	err := fs.WalkDir(FS, ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		content := MustRead(path)
		for rest := content; ; {
			i := strings.Index(rest, launch)
			if i < 0 {
				break
			}
			rest = rest[i+len(launch):]
			if !strings.HasPrefix(rest, " in one turn") {
				t.Errorf("%s says %q without \"in one turn\"", path, launch)
			}
		}
		if strings.Contains(content, backgroundMode) {
			t.Errorf("%s names %q, a setting its runtime does not define", path, backgroundMode)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestAllEmbeddedAssetsAreReadable checks every shipped asset through the
// public reader and pins the ODD routing and review payloads that must survive.
func TestAllEmbeddedAssetsAreReadable(t *testing.T) {
	for _, path := range []string{
		"claude/orchestrator/rules/lsh-orchestrator.md",
		"claude/orchestrator/rules/lsh-odd.md",
		"skills/_shared/review-ledger-contract.md",
		"claude/agents/lsh-work.md",
		"skills/go-testing/SKILL.md",
	} {
		if _, err := fs.Stat(FS, path); err != nil {
			t.Errorf("retained ODD/review payload %s is missing: %v", path, err)
		}
	}
	count := 0
	err := fs.WalkDir(FS, ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		count++
		t.Run(path, func(t *testing.T) {
			content, err := Read(path)
			if err != nil {
				t.Fatalf("Read(%q) error = %v", path, err)
			}
			if len(strings.TrimSpace(content)) == 0 || len(content) < 50 {
				t.Fatalf("Read(%q) returned empty or suspiciously short content (%d bytes)", path, len(content))
			}
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count == 0 {
		t.Fatal("embedded asset inventory is empty")
	}
}

func TestClaudeEmbeddedAssetLayout(t *testing.T) {
	entries, err := FS.ReadDir("claude")
	if err != nil {
		t.Fatalf("ReadDir(claude) error = %v", err)
	}

	seen := map[string]bool{}
	for _, entry := range entries {
		seen[entry.Name()] = true
	}

	for _, name := range []string{"agents", "persona-neutral-residual.md", "orchestrator"} {
		if !seen[name] {
			t.Fatalf("claude embedded assets missing %q", name)
		}
	}
	// engram-protocol.md moved to the canonical engram/protocol.md asset
	// (design.md Decision 3) — it MUST NOT ship a stale duplicate under claude/.
	if seen["engram-protocol.md"] {
		t.Fatal("claude embedded assets must not ship a stale engram-protocol.md — content now lives in engram/protocol.md")
	}

	if seen["commands"] {
		t.Fatal("claude embedded assets still ship retired SDD commands")
	}

	agentEntries, err := FS.ReadDir("claude/agents")
	if err != nil {
		t.Fatalf("ReadDir(claude/agents) error = %v", err)
	}
	for _, entry := range agentEntries {
		if strings.HasPrefix(entry.Name(), "review-") {
			t.Fatalf("claude embedded agents still ship retired review agent %q", entry.Name())
		}
	}
	if len(agentEntries) != 6 {
		t.Fatalf("claude agents count = %d, want 6 retained Judgment Day and ODD agents", len(agentEntries))
	}
}

// TestEngramEmbeddedAssetLayout verifies the canonical protocol asset
// directory introduced by the consolidation (design.md Decision 3).
func TestEngramEmbeddedAssetLayout(t *testing.T) {
	entries, err := FS.ReadDir("engram")
	if err != nil {
		t.Fatalf("ReadDir(engram) error = %v", err)
	}

	seen := map[string]bool{}
	for _, entry := range entries {
		seen[entry.Name()] = true
	}

	if !seen["protocol.md"] {
		t.Fatal("engram embedded assets missing \"protocol.md\"")
	}
}

func TestRetiredSDDLedgerGuidanceAbsentFromDistributedAssets(t *testing.T) {
	paths := []string{"skills/work-unit-commits/SKILL.md"}
	for _, path := range paths {
		content := strings.ToLower(MustRead(path))
		for _, retired := range []string{"sdd-tasks", "sdd relationship", "review ledger contract", "openspec/changes/", "sdd/{change-name}/review-ledger"} {
			if strings.Contains(content, retired) {
				t.Errorf("%s retains retired guidance %q", path, retired)
			}
		}
	}
	skill := MustRead("skills/work-unit-commits/SKILL.md")
	for _, retained := range []string{"## PR Relationship", "## ODD Relationship", "400", "Budget is not code-golf"} {
		if !strings.Contains(skill, retained) {
			t.Errorf("work-unit skill lost %q", retained)
		}
	}
}

func TestClaudeManagedOutputStylesAnchorReplyLanguageToLatestUserRequest(t *testing.T) {
	tests := []struct {
		path              string
		artifactContracts []string
	}{
		{
			path: "claude/output-style-neutral.md",
			artifactContracts: []string{
				"This output style governs direct replies to the user only.",
				"Generated technical artifacts default to English",
			},
		},
	}

	languageGuardrails := []string{
		"Determine the reply language from the latest actual user request",
		"not from Engram or memory context, repository/project language, tool output, previous assistant turns",
		"For mixed-language prompts, use the dominant language of the user's direct request.",
		"Quoted text, filenames, project names, isolated borrowed words",
		`phrases like "the Spanish part" do not switch the reply language by themselves.`,
		"If the selected reply language is English, every part of the direct reply must be English: greetings, interjections, acknowledgements, transition phrases, and the first sentence.",
		"Do not use Hola, dale, listo, Spanish punctuation, or other Spanish fragments.",
		"Prompts starting with or dominated by hi, hello, hey, or similar English greetings are English prompts unless the user explicitly asks for another language.",
	}

	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			content := MustRead(tc.path)

			for _, required := range languageGuardrails {
				if !strings.Contains(content, required) {
					t.Fatalf("%s missing language-drift guardrail %q", tc.path, required)
				}
			}

			for _, required := range tc.artifactContracts {
				if !strings.Contains(content, required) {
					t.Fatalf("%s lost artifact-language contract %q", tc.path, required)
				}
			}
		})
	}
}

// TestPersonasContainContextualSkillLoadingDirective verifies that every
// persona asset injected into a host's system prompt carries the mandatory
// "Contextual Skill Loading" directive (design Decisions 1 and 2 of the
// contextual-skill-loading change). The hardcoded "Skills (Auto-load based
// on context)" table MUST be removed at the same time.
//
// Claude variant references the native `Skill` tool by name. Non-Claude
// variants instruct the model to read the matching SKILL.md using their
// agent's read mechanism, since they have no Skill tool.
func TestPersonasContainContextualSkillLoadingDirective(t *testing.T) {
	tests := []struct {
		path      string
		isClaude  bool
		invokeMsg string // wording specific to the agent family
	}{
		{path: "generic/persona-neutral.md", isClaude: false, invokeMsg: "read the matching SKILL.md"},
	}

	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			content := MustRead(tc.path)

			// The competing hardcoded table MUST be gone.
			if strings.Contains(content, "## Skills (Auto-load based on context)") {
				t.Errorf("%s still contains the hardcoded `## Skills (Auto-load based on context)` table — must be replaced by the contextual directive", tc.path)
			}
			if strings.Contains(content, "| Context | Read this file |") {
				t.Errorf("%s still contains the hardcoded skill trigger table header — must be replaced by the contextual directive", tc.path)
			}

			// The new directive MUST be present.
			for _, required := range []string{
				"## Contextual Skill Loading",
				"<available_skills>",
				"Before each response, check whether a listed skill matches",
				"before you act",
			} {
				if !strings.Contains(content, required) {
					t.Errorf("%s missing required directive substring %q", tc.path, required)
				}
			}

			// The directive is a plain instruction: no MANDATORY heading, no
			// "blocks the reply" or "discipline failure" pressure wording.
			for _, banned := range []string{"MANDATORY", "blocking requirement", "discipline failure", "BEFORE every response"} {
				if strings.Contains(content, banned) {
					t.Errorf("%s keeps emphasis wording %q in the skill-loading directive", tc.path, banned)
				}
			}

			// Claude variant references the Skill tool; non-Claude variants
			// instruct the model to read SKILL.md directly.
			if !strings.Contains(content, tc.invokeMsg) {
				t.Errorf("%s missing agent-specific invocation phrasing %q", tc.path, tc.invokeMsg)
			}
			if tc.isClaude {
				if !strings.Contains(content, "`Skill` tool") {
					t.Errorf("claude variant must name the `Skill` tool: %s", tc.path)
				}
			} else {
				// Non-Claude personas must NOT reference the Skill tool — that
				// would mislead users on agents that lack it.
				if strings.Contains(content, "`Skill` tool") {
					t.Errorf("non-Claude variant must not reference the `Skill` tool: %s", tc.path)
				}
			}
		})
	}
}

// TestMustReadPanicsOnMissingFile verifies that MustRead panics for a
// nonexistent file, confirming the safety mechanism works.
func TestMustReadPanicsOnMissingFile(t *testing.T) {
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("MustRead() did not panic for missing file")
		}
	}()

	MustRead("nonexistent/file.md")
}

// TestEmbeddedAssetCount verifies we have the expected number of embedded files.
// This catches accidental deletions of asset files.
func TestEmbeddedAssetCount(t *testing.T) {
	// Count skill files.
	entries, err := FS.ReadDir("skills")
	if err != nil {
		t.Fatalf("ReadDir(skills) error = %v", err)
	}

	skillDirs := 0
	for _, entry := range entries {
		if entry.IsDir() {
			skillDirs++
		}
	}

	// Only retained skills with embedded files count; deleted SDD directories
	// contain no embedded assets.
	if skillDirs != 14 {
		t.Fatalf("expected 14 retained skill directories, got %d", skillDirs)
	}

	// Verify each skill directory has a SKILL.md.
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if entry.Name() == "_shared" {
			for _, sharedFile := range []string{"README.md", "persistence-contract.md", "engram-convention.md", "review-ledger-contract.md", "research-lifecycle.md", "skill-resolver.md"} {
				sharedPath := "skills/_shared/" + sharedFile
				if _, err := Read(sharedPath); err != nil {
					t.Fatalf("shared directory missing %q: %v", sharedFile, err)
				}
			}
			continue
		}
		skillPath := "skills/" + entry.Name() + "/SKILL.md"
		if _, err := Read(skillPath); err != nil {
			t.Fatalf("skill directory %q missing SKILL.md: %v", entry.Name(), err)
		}
	}
}

// #1731 parity: the Hermes delegation skill and the shared persistence contract
// delegate for a named reason, never for file count, and forward the routing
// block's test-first policy instead of a strict TDD mode.
func TestDelegationSkillsDelegateForReasonAndForwardTestDiscipline(t *testing.T) {
	t.Parallel()

	tests := []struct {
		path     string
		required []string
		retired  []string
	}{
		{
			path: "skills/_shared/persistence-contract.md",
			required: []string{
				"the applicable test-first policy and runner from `## Implementation Routing`",
				// lsh#6067 (GS-03, GS-10): plain read-back, file as source, never replay, mirror cadence.
				// Break: dropping the plain-readback rule or inviting reconciliation scripts.
				"Read each write back with the normal read tool, because the two writes are not atomic. Comparison or reconciliation scripts and gates add nothing the readback does not give, so do not author them.",
				// Break: replaying an applied write after a partial sync.
				"After a partial or failed sync, check which writes already applied and continue from that state. Replaying an applied write duplicates it.",
				// Break: treating a differing mirror as a blocker.
				"The document is the source of truth. A mirror that differs from the document you just wrote is refreshed from it; it never blocks work.",
				// Break: refreshing the mirror on every note instead of per transition.
				"Refresh the mirror once per task transition (a task starts, finishes, is blocked, reopened or dropped), on a material plan change, and at close. Notes and evidence added in between go to the document only and reach the mirror at the next refresh.",
				"If Engram is unavailable, keep the local document, mark the mirror pending and carry on with any independent safe work.",
				"On resume, fetch the full observation (search results are truncated), read the document, and reconcile the two before changing either.",
			},
			retired: []string{"TDD mode", "strict TDD"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			t.Parallel()

			body := MustRead(tt.path)
			for _, want := range tt.required {
				if !strings.Contains(body, want) {
					t.Errorf("%s is missing %q", tt.path, want)
				}
			}
			for _, retired := range tt.retired {
				if strings.Contains(body, retired) {
					t.Errorf("%s keeps retired %q", tt.path, retired)
				}
			}
		})
	}
}

func TestRetiredCollaborationSkillAssetsAbsent(t *testing.T) {
	for _, name := range []string{"branch-pr", "issue-creation", "comment-writer", "systemic-issue-triage"} {
		if _, err := fs.ReadDir(FS, "skills/"+name); err == nil {
			t.Errorf("embedded skills/%s still present", name)
		}
	}
}

// Break: dropping paths-invalid (or any other value) from the resolver's
// skill_resolution list, which leaves a delegator without a defined reaction
// to an unreadable injected path.
func TestSkillResolverListsEverySkillResolutionValue(t *testing.T) {
	t.Parallel()

	body := MustRead("skills/_shared/skill-resolver.md")
	for _, want := range []string{
		"## Skills to load before work",
		"| `paths-injected` |",
		"| `paths-invalid` | an injected path could not be read; the child stopped before repository work |",
		"| `fallback-registry` |",
		"| `fallback-path` |",
		"| `none` |",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("skill-resolver.md is missing %q", want)
		}
	}
}
