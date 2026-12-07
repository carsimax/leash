package reviewtransaction

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// Characterization tests for unit T4 (docs/specs/go/reviewtransaction-t4.md):
// risk.go, risk_dangerous_sink.go, correction_scope.go, candidate_relation.go,
// candidate_identity.go.

func contractT4Same(t *testing.T, label, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got: %s\nwant: %s", label, got, want)
	}
}

func contractT4Err(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func contractT4JSON(t *testing.T, value any) string {
	t.Helper()
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(payload)
}

// contractT4Assess builds a current-changes snapshot of the shared fixture
// repository (tracked.txt and deleted.txt committed) after setup ran, and
// assesses it.
func contractT4Assess(t *testing.T, setup func(repo string) []string) (RiskAssessment, string, Snapshot) {
	t.Helper()
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	untracked := setup(repo)
	sort.Strings(untracked)
	if untracked == nil {
		untracked = []string{}
	}
	builder := SnapshotBuilder{Repo: repo}
	snapshot, err := builder.Build(context.Background(), Target{Kind: TargetCurrentChanges, IntendedUntracked: untracked})
	if err != nil {
		t.Fatal(err)
	}
	assessment, err := builder.AssessSnapshotRisk(context.Background(), snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return assessment, repo, snapshot
}

func TestContractT4Constants(t *testing.T) {
	if LargeChangeLines != 400 || MaxCorrectionChangedLines != 200 {
		t.Fatalf("size constants = %d/%d", LargeChangeLines, MaxCorrectionChangedLines)
	}
	if processBoundaryScanByteLimit != 8<<20 || gitPathspecArgvBudget != 26000 {
		t.Fatalf("scan limits = %d/%d", processBoundaryScanByteLimit, gitPathspecArgvBudget)
	}
	got := []string{
		string(RiskLow), string(RiskMedium), string(RiskHigh),
		string(SignalAuth), string(SignalUpdate), string(SignalSecurity), string(SignalPayments),
		string(SignalDataExposure), string(SignalDataLoss), string(SignalPermissions),
		string(SignalShellProcess), string(SignalDangerousSink), string(SignalAgentEscalation),
		string(RiskReasonHotPath), string(RiskReasonServiceToken), string(RiskReasonShellSource),
		string(RiskReasonProcessBoundary), string(RiskReasonDangerousSink), string(RiskReasonProcessScanLimit),
		string(RiskReasonExecutableMode), string(RiskReasonLargeChange), string(RiskReasonNonExecutableOnly),
		string(RiskReasonConfigurationChange), string(RiskReasonExecutableChange), string(RiskReasonEmptyContent),
		string(RiskReasonAgentEscalation),
		string(ShadowRelationExact), string(ShadowRelationCompatibleBaseAdvance), string(ShadowRelationProvableContraction),
		string(ShadowRelationChanged), string(ShadowRelationUnrelated), string(ShadowRelationAmbiguous), string(ShadowRelationUnknown),
	}
	want := []string{
		"low", "medium", "high",
		"auth", "update", "security", "payments",
		"data_exposure", "data_loss", "permissions",
		"shell_process", "dangerous_sink", "agent_escalation",
		"hot_path", "service_token", "shell_source",
		"process_boundary", "dangerous_sink", "process_scan_limit",
		"executable_mode", "large_change", "non_executable_only",
		"configuration_change", "executable_change", "empty_content",
		"agent_escalation",
		"exact", "compatible_base_advance", "provable_contraction",
		"changed", "unrelated", "ambiguous", "unknown",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("constants:\n got %q\nwant %q", got, want)
	}
	// ShadowRelation is an alias of CandidateRelation, not a distinct type.
	var relation ShadowRelation = ShadowRelationExact
	var candidate CandidateRelation = relation
	if reflect.TypeOf(relation) != reflect.TypeOf(candidate) || reflect.TypeOf(candidate).Name() != "CandidateRelation" {
		t.Fatal("ShadowRelation must alias CandidateRelation")
	}

	extensions := make([]string, 0, len(semanticSourceExtensions))
	for extension := range semanticSourceExtensions {
		extensions = append(extensions, extension)
	}
	sort.Strings(extensions)
	contractT4Same(t, "semantic source extensions", strings.Join(extensions, " "),
		".bash .c .cc .cpp .cs .go .h .hpp .java .js .jsx .kt .kts .php .py .rb .rs .sh .ts .tsx .zsh")

	contractT4Same(t, "process boundary pattern", processBoundaryPattern,
		`((^|[^[:alnum:]_.])(subprocess|child_process|execute_process|exec)([^[:alnum:]_]|$))`+
			`|(execSync\(|getRuntime\(\)\.exec\(|ProcessBuilder|os\.system\(|os\.exec[lv]p?e?\(|posix_spawn|proc_open\(|shell_exec\(|passthru\(|popen\(|Process\.Start\()`)
	contractT4Same(t, "process spawn regexp", processSpawnLine.String(), "(?i)"+processBoundaryPattern)

	directories := make([]string, 0, len(correctionTestDirectoryNames))
	for name := range correctionTestDirectoryNames {
		directories = append(directories, name)
	}
	sort.Strings(directories)
	contractT4Same(t, "correction test directories", strings.Join(directories, " "), "__tests__ spec specs test tests")

	conventions := make([]string, 0, len(correctionTestFileConventions))
	for extension, convention := range correctionTestFileConventions {
		conventions = append(conventions, extension+" prefixes="+strings.Join(convention.prefixes, ",")+" suffixes="+strings.Join(convention.suffixes, ","))
	}
	sort.Strings(conventions)
	contractT4Same(t, "correction test conventions", strings.Join(conventions, "\n"), strings.Join([]string{
		".cjs prefixes= suffixes=.test,.spec",
		".cts prefixes= suffixes=.test,.spec",
		".exs prefixes= suffixes=_test",
		".go prefixes= suffixes=_test",
		".js prefixes= suffixes=.test,.spec",
		".jsx prefixes= suffixes=.test,.spec",
		".mjs prefixes= suffixes=.test,.spec",
		".mts prefixes= suffixes=.test,.spec",
		".py prefixes=test_ suffixes=_test",
		".rb prefixes= suffixes=_test,_spec",
		".ts prefixes= suffixes=.test,.spec",
		".tsx prefixes= suffixes=.test,.spec",
	}, "\n"))
}

func TestContractT4CandidateIdentityShape(t *testing.T) {
	kind := reflect.TypeOf(CandidateIdentity{})
	var fields []string
	for index := 0; index < kind.NumField(); index++ {
		field := kind.Field(index)
		fields = append(fields, field.Name+":"+field.Type.String()+":"+string(field.Tag))
	}
	contractT4Same(t, "CandidateIdentity fields", strings.Join(fields, " "),
		"RepositoryID:string: BaseTree:string: CandidateTree:string: ChangedPathsModesDigest:string: PolicyHash:string:")
	if reflect.TypeOf(ShadowRelationExact).Kind() != reflect.String {
		t.Fatal("CandidateRelation must be a string type")
	}
}

func TestContractT4JSONShapes(t *testing.T) {
	contractT4Same(t, "empty reason", contractT4JSON(t, RiskReason{}), `{"code":""}`)
	contractT4Same(t, "full reason", contractT4JSON(t, RiskReason{
		Code: RiskReasonExecutableMode, Signal: SignalPermissions, Path: "a.sh", OldMode: "100644", NewMode: "100755",
	}), `{"code":"executable_mode","signal":"permissions","path":"a.sh","old_mode":"100644","new_mode":"100755"}`)
	contractT4Same(t, "assessment nil reasons", contractT4JSON(t, RiskAssessment{Level: RiskLow, DominantLens: LensReadability}),
		`{"level":"low","changed_lines":0,"reasons":null}`)
	contractT4Same(t, "assessment", contractT4JSON(t, RiskAssessment{
		Level: RiskMedium, ChangedLines: 3, Reasons: []RiskReason{{Code: RiskReasonExecutableChange, Path: "a.go"}},
	}), `{"level":"medium","changed_lines":3,"reasons":[{"code":"executable_change","path":"a.go"}]}`)
	// DiffStat and RiskInput carry no tags: encoding uses Go field names.
	contractT4Same(t, "diff stat", contractT4JSON(t, DiffStat{Path: "a"}),
		`{"Path":"a","Additions":0,"Deletions":0,"Binary":false,"Generated":false,"ModeOnly":false,"OldMode":"","NewMode":""}`)
}

func TestContractT4LensSelection(t *testing.T) {
	type call struct {
		assessment RiskAssessment
		focus      string
		want       string
	}
	render := func(lenses []string, err error) string {
		if err != nil {
			return "error: " + err.Error()
		}
		if lenses == nil {
			return "<nil>"
		}
		return "[" + strings.Join(lenses, ",") + "]"
	}
	for _, tc := range []call{
		{RiskAssessment{Level: RiskLow}, "", "[]"},
		{RiskAssessment{Level: RiskLow}, "bogus", "[]"},
		{RiskAssessment{Level: RiskMedium}, " risk ", "[review-risk]"},
		{RiskAssessment{Level: RiskMedium}, "resilience", "[review-resilience]"},
		{RiskAssessment{Level: RiskMedium}, "readability", "[review-readability]"},
		{RiskAssessment{Level: RiskMedium}, "reliability", "[review-reliability]"},
		{RiskAssessment{Level: RiskMedium}, "review-risk", `error: unsupported review focus "review-risk"`},
		{RiskAssessment{Level: RiskMedium}, "Risk", `error: unsupported review focus "Risk"`},
		{RiskAssessment{Level: RiskHigh}, "anything", "[review-risk,review-resilience,review-readability,review-reliability]"},
		{RiskAssessment{Level: "extreme"}, "risk", `error: unsupported review risk "extreme"`},
		{RiskAssessment{Level: RiskMedium, DominantLens: LensReadability}, "risk", "[review-readability]"},
		{RiskAssessment{Level: RiskMedium, DominantLens: LensReadability}, "nope", `error: unsupported review focus "nope"`},
		{RiskAssessment{Level: RiskHigh, DominantLens: LensReadability}, "risk", `error: unsupported dominant review lens "review-readability" for risk "high"`},
		{RiskAssessment{Level: RiskMedium, DominantLens: LensRisk}, "risk", `error: unsupported dominant review lens "review-risk" for risk "medium"`},
	} {
		contractT4Same(t, "SelectReviewLenses "+string(tc.assessment.Level)+"/"+tc.assessment.DominantLens+"/"+tc.focus,
			render(SelectReviewLenses(tc.assessment, tc.focus)), tc.want)
	}
	high := RiskAssessment{Level: RiskHigh}
	for _, tc := range []struct {
		assessment RiskAssessment
		lenses     []string
		want       string
	}{
		{RiskAssessment{Level: RiskLow}, []string{"risk"}, `error: an agent lens selection needs a medium or high risk review, not "low"`},
		{RiskAssessment{Level: ""}, nil, `error: an agent lens selection needs a medium or high risk review, not ""`},
		{high, []string{"reliability", "review-risk", " readability "}, "[review-risk,review-readability,review-reliability]"},
		{RiskAssessment{Level: RiskMedium}, []string{"resilience"}, "[review-resilience]"},
		{high, []string{"risk", "bogus"}, `error: unknown review lens "bogus"`},
		{high, []string{"risk", "review-risk"}, `error: repeated review lens "review-risk"`},
		{high, nil, "error: an agent lens selection names no lens"},
		{high, []string{}, "error: an agent lens selection names no lens"},
	} {
		contractT4Same(t, "SelectAgentReviewLenses "+strings.Join(tc.lenses, ","), render(SelectAgentReviewLenses(tc.assessment, tc.lenses)), tc.want)
	}
	for name, want := range map[string]string{
		"risk": "review-risk", " resilience ": "review-resilience", "review-readability": "review-readability",
		" review-reliability\t": "review-reliability", "Risk": "", "review-Risk": "", "": "",
	} {
		lens, ok := ReviewLensFor(name)
		if lens != want || ok != (want != "") {
			t.Errorf("ReviewLensFor(%q) = %q, %v; want %q", name, lens, ok, want)
		}
	}
}

func TestContractT4ClassifyRiskAndCounting(t *testing.T) {
	stat := func(path string, additions, deletions int) DiffStat {
		return DiffStat{Path: path, Additions: additions, Deletions: deletions}
	}
	for _, tc := range []struct {
		name  string
		input RiskInput
		want  string
	}{
		{"empty", RiskInput{}, "medium"},
		{"empty passive", RiskInput{OnlyPassiveContentChanges: true}, "low"},
		{"passive with configuration", RiskInput{OnlyPassiveContentChanges: true, TouchesConfiguration: true}, "medium"},
		{"signal", RiskInput{Signals: []RiskSignal{SignalUpdate}, OnlyPassiveContentChanges: true}, "high"},
		{"hot path", RiskInput{Stats: []DiffStat{stat("internal/auth/a.go", 1, 0)}, OnlyPassiveContentChanges: true}, "high"},
		{"hot path in golden", RiskInput{Stats: []DiffStat{stat("x/testdata/golden/auth.golden", 1, 0)}}, "medium"},
		{"large authority", RiskInput{Stats: []DiffStat{stat("internal/reviewtransaction/compact.go", 200, 200)}}, "high"},
		{"authority below boundary", RiskInput{Stats: []DiffStat{stat("internal/reviewtransaction/compact.go", 200, 199)}}, "medium"},
		{"volume alone", RiskInput{Stats: []DiffStat{stat("a.go", 100000, 0)}}, "medium"},
		{"agent escalation is not a classifier signal", RiskInput{Signals: []RiskSignal{SignalAgentEscalation}}, `error: unknown risk signal "agent_escalation"`},
		{"counting first", RiskInput{Stats: []DiffStat{stat("/abs", 1, 0)}, Signals: []RiskSignal{"bogus"}}, `error: invalid logical path "/abs"`},
		{"duplicate", RiskInput{Stats: []DiffStat{stat("a.go", 1, 0), stat("a.go", 1, 0)}}, `error: duplicate diff stat path "a.go"`},
		{"negative", RiskInput{Stats: []DiffStat{stat("a.go", 0, -1)}}, `error: negative diff stat for "a.go"`},
	} {
		level, err := ClassifyRisk(tc.input)
		got := string(level)
		if err != nil {
			got = "error: " + err.Error()
		}
		contractT4Same(t, "ClassifyRisk "+tc.name, got, tc.want)
	}

	for _, tc := range []struct {
		reasons []RiskReason
		want    RiskLevel
	}{
		{nil, RiskMedium},
		{[]RiskReason{{Code: RiskReasonNonExecutableOnly}}, RiskLow},
		{[]RiskReason{{Code: RiskReasonNonExecutableOnly}, {Code: RiskReasonNonExecutableOnly}}, RiskMedium},
		{[]RiskReason{{Code: RiskReasonConfigurationChange}}, RiskMedium},
		{[]RiskReason{{Code: RiskReasonNonExecutableOnly, Signal: SignalAuth}}, RiskHigh},
		{[]RiskReason{{Code: "anything", Signal: "x"}}, RiskHigh},
	} {
		if got := riskLevelFromReasons(tc.reasons); got != tc.want {
			t.Errorf("riskLevelFromReasons(%v) = %q, want %q", tc.reasons, got, tc.want)
		}
	}

	total, err := CountChangedLines([]DiffStat{
		{Path: "a.go", Additions: 3, Deletions: 2},
		{Path: "b.bin", Additions: 9, Binary: true},
		{Path: "c.sh", Additions: 9, ModeOnly: true},
		{Path: "x/testdata/golden/out.golden", Additions: 9},
		{Path: "gen.go", Additions: 4, Generated: true},
	})
	if total != 9 || err != nil {
		t.Fatalf("CountChangedLines = %d, %v; want 9 (Generated still counts)", total, err)
	}
	if total, err := CountChangedLines(nil); total != 0 || err != nil {
		t.Fatalf("CountChangedLines(nil) = %d, %v", total, err)
	}
	for _, tc := range []struct {
		stats []DiffStat
		want  string
	}{
		{[]DiffStat{{Path: ""}}, `invalid logical path ""`},
		{[]DiffStat{{Path: "a/../b"}}, `logical path is not canonical: "a/../b"`},
		{[]DiffStat{{Path: "a", Additions: -1}, {Path: "a"}}, `negative diff stat for "a"`},
		{[]DiffStat{{Path: "a"}, {Path: "a", Additions: -1}}, `duplicate diff stat path "a"`},
	} {
		_, err := CountChangedLines(tc.stats)
		contractT4Same(t, "CountChangedLines error", contractT4Err(err), tc.want)
	}

	for _, tc := range []struct{ lines, legacy, compact int }{
		{0, 0, 0}, {1, 1, 2}, {2, 1, 2}, {3, 2, 2}, {4, 2, 2}, {5, 3, 3}, {399, 200, 200}, {400, 200, 200}, {401, 200, 200}, {100000, 200, 200},
	} {
		legacy, err := CorrectionBudget(tc.lines)
		if legacy != tc.legacy || err != nil {
			t.Errorf("CorrectionBudget(%d) = %d, %v; want %d", tc.lines, legacy, err, tc.legacy)
		}
		compact, err := CompactCorrectionBudget(tc.lines)
		if compact != tc.compact || err != nil {
			t.Errorf("CompactCorrectionBudget(%d) = %d, %v; want %d", tc.lines, compact, err, tc.compact)
		}
	}
	for _, budget := range []func(int) (int, error){CorrectionBudget, CompactCorrectionBudget} {
		value, err := budget(-1)
		if value != 0 || contractT4Err(err) != "original changed lines cannot be negative" {
			t.Errorf("negative budget = %d, %v", value, err)
		}
	}
}

func TestContractT4NormalizeLogicalPath(t *testing.T) {
	for value, want := range map[string]string{
		"a.go":         "a.go",
		"dir/a b.go":   "dir/a b.go",
		".hidden":      ".hidden",
		"..a":          "..a",
		"":             `invalid logical path ""`,
		"a\x00b":       `invalid logical path "a\x00b"`,
		`a\b`:          `invalid logical path "a\\b"`,
		"/a":           `invalid logical path "/a"`,
		".":            `logical path is not canonical: "."`,
		"..":           `logical path is not canonical: ".."`,
		"../a":         `logical path is not canonical: "../a"`,
		"./a":          `logical path is not canonical: "./a"`,
		"a/":           `logical path is not canonical: "a/"`,
		"a//b":         `logical path is not canonical: "a//b"`,
		"a/./b":        `logical path is not canonical: "a/./b"`,
		"a/b/../../..": `logical path is not canonical: "a/b/../../.."`,
	} {
		got, err := normalizeLogicalPath(value)
		if err != nil {
			got = err.Error()
		}
		contractT4Same(t, "normalizeLogicalPath "+value, got, want)
	}
}

func TestContractT4PathPredicates(t *testing.T) {
	check := func(name string, predicate func(string) bool, truthy, falsy []string) {
		t.Helper()
		for _, value := range truthy {
			if !predicate(value) {
				t.Errorf("%s(%q) = false, want true", name, value)
			}
		}
		for _, value := range falsy {
			if predicate(value) {
				t.Errorf("%s(%q) = true, want false", name, value)
			}
		}
	}
	check("isTestRiskPath", isTestRiskPath,
		[]string{"a/__tests__/x.go", "A/TestData/x.go", "x_test.go", "X_TEST.GO", "a.test.js", "a.spec.ts", "test_a.py", "a_test.py", "src/a.Test.tsx", "a.spec."},
		[]string{"test/a.go", "tests/a.go", "spec/a.rb", "testdata", "__tests__", "test_a.go", "a_spec.rb", "a-test.js", "a_test.pyc", "testa.py", "x.test"})
	check("isConfigurationReviewPath", isConfigurationReviewPath,
		[]string{".env", "x/.ENV", ".env.local", "go.mod", "GO.SUM", "package.json", "package-lock.json", "pnpm-lock.yaml", "yarn.lock",
			"Dockerfile", "x/Makefile", "a.json", "a.YAML", "a.yml", "a.toml", "a.ini", "prod.env"},
		[]string{"env", ".envrc", "Dockerfile.dev", "makefile.am", "Cargo.lock", "a.jsonc", "a.cfg", "a.conf", "requirements.txt", "CMakeLists.txt"})
	check("isShellReviewPath", isShellReviewPath,
		[]string{"a.sh", "a.BASH", "x/a.zsh", ".github/workflows/ci.yml", ".github/workflows/sub/ci.YAML"},
		[]string{"a.fish", "x/.github/workflows/ci.yml", ".github/ci.yml", ".GITHUB/workflows/ci.yml", "a.ps1"})
	check("isServiceTokenReviewPath", isServiceTokenReviewPath,
		[]string{"service_token.go", "x/Service-Token/a.txt", "my_service_token_store.py", "service-token.json", "service-token"},
		[]string{"servicetoken.go", "service.token.go", "token_service.go", "service__x_token.go", "service-token.md"})
	check("isNativeReviewAuthorityPath", isNativeReviewAuthorityPath,
		[]string{"internal/reviewtransaction/compact.go", "internal/reviewtransaction/transaction.go", "internal/reviewtransaction/compact_store.go",
			"internal/reviewtransaction/store.go", "internal/reviewtransaction/compact_gate.go", "internal/reviewtransaction/gate.go"},
		[]string{"internal/reviewtransaction/risk.go", "internal/reviewtransaction/receipt.go", "x/internal/reviewtransaction/gate.go"})
	check("hasExcludedRiskSegment", hasExcludedRiskSegment,
		[]string{"docs/a.go", "x/DOCS/a.go", "testdata/a", "a/fixture/b", "fixtures/b", "x/__fixtures__/y", "docs"},
		[]string{"doc/a.go", "a/test/b.go", "a/__tests__/b.go", "fixture.go"})
	check("isPassiveDocumentExtension", isPassiveDocumentExtension,
		[]string{"a.md", "A.MD", "a.mdx", "a.rst", "a.adoc", "a.png", "a.JPG", "a.jpeg", "a.gif"},
		[]string{"a.txt", "a.markdown", "a.svg", "a.webp", "AGENTS.md", "x/skills/a.md"})
	check("isOperationalMarkdownPath", isOperationalMarkdownPath,
		[]string{"AGENTS.md", "x/Claude.md", "SKILL.md", ".agent/a.md", "x/.agents/a.md", ".claude/a.md", "openspec/a.md", "runtime/a.md",
			"internal/runtime/a.md", "internal/assets/a.md", "internal/templates/a.md", "docs/agent-guide.md", "docs/my_prompts.md",
			"x/my-workflow/a.md", "x/skill.v1/a.md", "docs/orchestrators.md", "docs/Instructions.md"},
		[]string{"docs/guide.md", "x/internal/assets/a.md", "tools.md", "docs/agentic.md", "docs/rules.md", "x/commands/a.md", "x/workflow2/a.md"})
	check("isPassiveContentCandidatePath", isPassiveContentCandidatePath,
		[]string{"docs/guide.md", "README.md", "book/ch.mdx", "a.rst", "a.adoc", "img/logo.png", "img/thumb.png"},
		[]string{"tools.md", "internal/assets/x.png", "INTERNAL/Assets/x.md", "docs/rules.md", "docs/my-command.md", "docs/a runtime.md",
			".github/a.md", "x/commands/a.png", "x/Rules/a.png", "docs/skill.png", "x/rules-of-thumb.png", "a.txt", "docs/guide.json"})
	check("isPassiveImageExtension", isPassiveImageExtension,
		[]string{"a.png", "a.PNG", "a.jpg", "a.jpeg", "a.gif"}, []string{"a.svg", "a.bmp", "a.webp", "png"})
	check("isRegularNonExecutableGitMode", isRegularNonExecutableGitMode,
		[]string{"", "000000", "100644"}, []string{"100755", "120000", "160000", "644"})
	check("asciiLower is ASCII-only", func(value string) bool { return asciiLower(value) == value },
		[]string{"abc", "ÄÖ", "ǅ"}, []string{"ABC", "aB"})

	for value, want := range map[string]bool{
		"\x89PNG\r\n\x1a\nrest": true, "\xff\xd8\xffx": true, "GIF87a": true, "GIF89a...": true,
		"\x89PNG": false, "GIF88a": false, "": false, "x\xff\xd8\xff": false,
	} {
		if got := hasPassiveImageSignature([]byte(value)); got != want {
			t.Errorf("hasPassiveImageSignature(%q) = %v", value, got)
		}
	}

	for _, tc := range []struct {
		path string
		want []RiskSignal
	}{
		{"internal/auth/login.go", []RiskSignal{SignalAuth}},
		{"x/WEBHOOK_handler.go", []RiskSignal{SignalSecurity}},
		{`a\payments\security.auth.go`, []RiskSignal{SignalAuth, SignalPayments, SignalSecurity}},
		{"security/webhook.go", []RiskSignal{SignalSecurity}},
		{"internal/authz/x.go", []RiskSignal{}},
		{"payment/x.go", []RiskSignal{}},
		{"internal/update/x.go", []RiskSignal{}},
		{"internal/auth/login_test.go", nil},
		{"auth/__tests__/x.go", nil},
	} {
		got := hotPathRiskSignals(tc.path)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("hotPathRiskSignals(%q) = %#v, want %#v", tc.path, got, tc.want)
		}
	}

	for _, tc := range []struct {
		old, new string
		want     bool
	}{
		{"100644", "100755", true}, {"100755", "100644", true}, {"000000", "100755", true}, {"100755", "000000", true},
		{"100644", "120000", false}, {"100755", "100775", false}, {"", "100755", false}, {"100644", "", false}, {"10x644", "100755", false},
	} {
		if got := executableModeChanged(tc.old, tc.new); got != tc.want {
			t.Errorf("executableModeChanged(%q, %q) = %v", tc.old, tc.new, got)
		}
	}
}

func TestContractT4StatEligibility(t *testing.T) {
	type stat = DiffStat
	for _, tc := range []struct {
		stat                                    stat
		inspectable, semantic, content, passive bool
	}{
		{stat{Path: "a.go", Additions: 1}, true, true, true, false},
		{stat{Path: "a.go"}, false, false, false, false},
		{stat{Path: "a.go", Additions: 1, Binary: true}, false, false, false, false},
		{stat{Path: "a.go", Additions: 1, ModeOnly: true}, false, false, false, false},
		{stat{Path: "a.go", Additions: 1, Generated: true}, false, false, false, false},
		{stat{Path: "x/testdata/golden/a.golden", Additions: 1}, false, false, false, false},
		{stat{Path: "docs/a.go", Additions: 1}, true, false, false, false},
		{stat{Path: "README.sh", Additions: 1}, true, false, true, false},
		{stat{Path: "notes.txt", Additions: 1}, true, false, true, false},
		{stat{Path: "config.yaml", Additions: 1}, true, true, true, false},
		{stat{Path: "Makefile", Additions: 1}, true, true, true, false},
		{stat{Path: "a.swift", Additions: 1}, true, false, false, false},
		{stat{Path: "docs/a.md", Additions: 1, OldMode: "000000", NewMode: "100644"}, true, false, false, true},
		{stat{Path: "docs/a.md", Additions: 1, OldMode: "100644", NewMode: "100755"}, true, false, false, false},
		{stat{Path: "docs/a.md", Additions: 1, ModeOnly: true}, false, false, false, false},
		{stat{Path: "docs/a.md", Binary: true}, false, false, false, false},
		{stat{Path: "img/a.png", Binary: true}, false, false, false, true},
		{stat{Path: "img/a.png", Binary: true, OldMode: "120000"}, false, false, false, false},
	} {
		got := []bool{isInspectableStat(tc.stat), isSemanticRiskEligible(tc.stat), isContentScanEligible(tc.stat), isPassiveContentCandidateStat(tc.stat)}
		want := []bool{tc.inspectable, tc.semantic, tc.content, tc.passive}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%#v: inspectable/semantic/content/passive = %v, want %v", tc.stat, got, want)
		}
	}
	for _, tc := range []struct {
		stat DiffStat
		want bool
	}{
		{DiffStat{Path: "a"}, true}, {DiffStat{Path: "a", Additions: 1}, false}, {DiffStat{Path: "a", Binary: true}, false}, {DiffStat{Path: "a", ModeOnly: true}, false},
	} {
		if got := isEmptyContentStat(tc.stat); got != tc.want {
			t.Errorf("isEmptyContentStat(%#v) = %v", tc.stat, got)
		}
	}
}

func TestContractT4ReasonDerivation(t *testing.T) {
	render := func(reasons []RiskReason) string {
		if reasons == nil {
			return "<nil>"
		}
		var parts []string
		for _, reason := range reasons {
			parts = append(parts, string(reason.Code)+"/"+string(reason.Signal)+"/"+reason.Path+"/"+reason.OldMode+"/"+reason.NewMode)
		}
		return strings.Join(parts, " ")
	}
	for _, tc := range []struct {
		name   string
		stats  []DiffStat
		active map[string]struct{}
		want   string
	}{
		{"no stats", nil, nil, "non_executable_only////"},
		{"passive", []DiffStat{{Path: "docs/a.md", Additions: 1}}, nil, "non_executable_only////"},
		{"passive contradicted by content", []DiffStat{{Path: "docs/a.md", Additions: 1}}, map[string]struct{}{"docs/a.md": {}}, "executable_change//docs/a.md//"},
		{"empty file", []DiffStat{{Path: "a.go"}}, nil, "empty_content//a.go//"},
		{"empty passive file contradicted", []DiffStat{{Path: "docs/a.md"}}, map[string]struct{}{"docs/a.md": {}}, "empty_content//docs/a.md//"},
		{"first non-passive stat decides (executable)", []DiffStat{{Path: "a.go", Additions: 1}, {Path: "b.json", Additions: 1}}, nil, "executable_change//a.go//"},
		{"first non-passive stat decides (configuration)", []DiffStat{{Path: "a.json", Additions: 1}, {Path: "b.go", Additions: 1}}, nil, "configuration_change//a.json//"},
		{"golden skipped", []DiffStat{{Path: "x/testdata/golden/a.golden", Additions: 1}}, nil, "non_executable_only////"},
		{"service token", []DiffStat{{Path: "internal/service_token.go", Additions: 1}}, nil, "service_token/auth/internal/service_token.go//"},
		{"service token in test file", []DiffStat{{Path: "internal/service_token_test.go", Additions: 1}}, nil, "executable_change//internal/service_token_test.go//"},
		{"shell", []DiffStat{{Path: "b.sh", Additions: 1}, {Path: "a.sh", Additions: 1}}, nil, "shell_source/shell_process/a.sh//"},
		{"shell name not eligible when deleted only by mode", []DiffStat{{Path: "a.sh", ModeOnly: true, OldMode: "100644", NewMode: "100644"}}, nil, "executable_change//a.sh//"},
		{"executable mode", []DiffStat{{Path: "a.txt", ModeOnly: true, OldMode: "100644", NewMode: "100755"}}, nil, "executable_mode/permissions/a.txt/100644/100755"},
		{"executable mode on golden", []DiffStat{{Path: "x/testdata/golden/a.golden", OldMode: "100644", NewMode: "100755"}}, nil, "executable_mode/permissions/x/testdata/golden/a.golden/100644/100755"},
		{"hot path even for docs", []DiffStat{{Path: "docs/auth.md", Additions: 1}}, nil, "hot_path/auth/docs/auth.md//"},
		{"hot path signals and dedupe by code and signal", []DiffStat{
			{Path: "z/auth/a.go", Additions: 1}, {Path: "a/auth/b.go", Additions: 1}, {Path: "payments/c.go", Additions: 1},
		}, nil, "hot_path/auth/a/auth/b.go// hot_path/payments/payments/c.go//"},
		{"large authority change", []DiffStat{
			{Path: "internal/reviewtransaction/gate.go", Additions: 300}, {Path: "internal/reviewtransaction/store.go", Deletions: 100},
		}, nil, "hot_path/auth/internal/reviewtransaction/gate.go//"},
		{"authority binary lines do not count", []DiffStat{
			{Path: "internal/reviewtransaction/gate.go", Additions: 300, Binary: true}, {Path: "internal/reviewtransaction/store.go", Deletions: 100},
		}, nil, "executable_change//internal/reviewtransaction/gate.go//"},
	} {
		contractT4Same(t, "deriveSnapshotRiskReasons "+tc.name, render(deriveSnapshotRiskReasons(tc.stats, tc.active)), tc.want)
	}

	canonical := canonicalRiskReasons([]RiskReason{
		{Code: RiskReasonProcessBoundary, Signal: SignalShellProcess, Path: "b.go"},
		{Code: RiskReasonDangerousSink, Signal: SignalDangerousSink, Path: "z.go"},
		{Code: RiskReasonProcessBoundary, Signal: SignalShellProcess, Path: "a.go"},
		{Code: RiskReasonExecutableMode, Signal: SignalPermissions, Path: "m", OldMode: "100755", NewMode: "100644"},
		{Code: RiskReasonExecutableMode, Signal: SignalPermissions, Path: "m", OldMode: "100644", NewMode: "100755"},
		{Code: RiskReasonHotPath, Signal: SignalSecurity, Path: "s"},
		{Code: RiskReasonHotPath, Signal: SignalAuth, Path: "s"},
	})
	contractT4Same(t, "canonicalRiskReasons", render(canonical),
		"dangerous_sink/dangerous_sink/z.go// executable_mode/permissions/m/100644/100755 hot_path/auth/s// hot_path/security/s// process_boundary/shell_process/a.go//")
	if got := canonicalRiskReasons(nil); got == nil || len(got) != 0 {
		t.Fatalf("canonicalRiskReasons(nil) = %#v, want empty non-nil", got)
	}

	contractT4Same(t, "removeFallbackRiskReasons", render(removeFallbackRiskReasons([]RiskReason{
		{Code: RiskReasonNonExecutableOnly}, {Code: RiskReasonConfigurationChange}, {Code: RiskReasonExecutableChange},
		{Code: RiskReasonEmptyContent}, {Code: RiskReasonHotPath, Signal: SignalAuth}, {Code: RiskReasonLargeChange},
	})), "hot_path/auth/// large_change////")

	signals := riskSignalsFromReasons([]RiskReason{{Signal: SignalShellProcess}, {Code: RiskReasonNonExecutableOnly}, {Signal: SignalAuth}, {Signal: SignalShellProcess}})
	if !reflect.DeepEqual(signals, []RiskSignal{SignalAuth, SignalShellProcess}) {
		t.Fatalf("riskSignalsFromReasons = %#v", signals)
	}
	if got := riskSignalsFromReasons(nil); got == nil || len(got) != 0 {
		t.Fatalf("riskSignalsFromReasons(nil) = %#v", got)
	}

	semantic := deriveSemanticRiskSignals([]DiffStat{
		{Path: "a.sh", Additions: 1}, {Path: "service_token.go", Additions: 1}, {Path: "auth/x.go", Additions: 1},
		{Path: "m.txt", OldMode: "100644", NewMode: "100755"},
	})
	if !reflect.DeepEqual(semantic, []RiskSignal{SignalAuth, SignalPermissions, SignalShellProcess}) {
		t.Fatalf("deriveSemanticRiskSignals = %#v", semantic)
	}
	if got := deriveSemanticRiskSignals([]DiffStat{{Path: "auth/x.go", Additions: 1}}); !reflect.DeepEqual(got, []RiskSignal{}) {
		t.Fatalf("hot path is not a semantic signal: %#v", got)
	}
}

func TestContractT4PassiveContent(t *testing.T) {
	for _, tc := range []struct {
		path, content string
		want          bool
	}{
		{"a.md", "plain prose\n", true},
		{"a.md", "", true},
		{"a.md", "\uFEFF#!/bin/sh\n", false},
		{"a.md", "#!", false},
		{"a.md", "prose\n#!/bin/sh\n", true},
		{"a.md", "a\x00b", false},
		{"a.md", "\xff\xfe", false},
		{"a.MDX", "import x from 'y'\n", false},
		{"a.mdx", "prose\n", true},
		{"a.png", "\x89PNG\r\n\x1a\n\x00\x01", true},
		{"a.png", "plain text", false},
		{"a.gif", "GIF89a#!", true},
		{"a.rst", "<b>html is fine outside mdx</b>", true},
	} {
		if got := isPassiveDocumentContent(tc.path, []byte(tc.content)); got != tc.want {
			t.Errorf("isPassiveDocumentContent(%q, %q) = %v", tc.path, tc.content, got)
		}
	}
	for _, tc := range []struct {
		content string
		want    bool
	}{
		{"# Title\n\nProse.\n", true},
		{"import Widget from './w'\n", false},
		{"export const x = 1\n", false},
		{"importance matters\n", true},
		{"exporter$ text\n", true},
		{"export$x\n", true},
		{"import_x\n", true},
		{"import", false},
		{"  /* c */ import x\n", false},
		{"/* c */ /* d */ export x\n", false},
		{"/* unterminated import\n", true},
		{"a {b}\n", false},
		{"a } b\n", false},
		{"x < y\n", false},
		{"`<Widget />` inline code\n", true},
		{"``a ` <b>`` ok\n", true},
		{"\\`<b>\\` escaped\n", false},
		{"`unterminated <b>\n", false},
		{"```\n<Widget />\n```\nprose\n", true},
		{"~~~\n{x}\n~~~\n", true},
		{"```\n{x}\n~~~\n{y}\n", true},
		{"~~~\n{x}\n```\n{y}\n", true},
		{"\uFEFFimport x\n", false},
		{strings.Repeat("a", 2*1024*1024) + "\n", false},
	} {
		if got := isStaticMDXDocument([]byte(tc.content)); got != tc.want {
			label := tc.content
			if len(label) > 40 {
				label = label[:40] + "..."
			}
			t.Errorf("isStaticMDXDocument(%q) = %v, want %v", label, got, tc.want)
		}
	}
	for value, want := range map[string]string{
		"a `b` c":         "a  c",
		"a ``b`c`` d":     "a  d",
		"a ``b` c":        "a ``b` c",
		`a \` + "`b`":     `a \` + "`b`",
		"`x":              "`x",
		"  `x`  ":         "",
		"a ```b`` c``` d": "a  d",
	} {
		contractT4Same(t, "stripMarkdownCodeSpans "+value, stripMarkdownCodeSpans(value), want)
	}
	contractT4Same(t, "trim comments", trimLeadingJavaScriptBlockComments("/* a */  /* b */x /* c */"), "x /* c */")
	contractT4Same(t, "trim unterminated", trimLeadingJavaScriptBlockComments("/* a"), "/* a")
	if !hasInterpreterDirective([]byte("#!x")) || !hasInterpreterDirective([]byte("\uFEFF#!")) || hasInterpreterDirective([]byte(" #!")) {
		t.Fatal("hasInterpreterDirective")
	}
}

func TestContractT4ProcessSpawnLine(t *testing.T) {
	for _, line := range []string{
		"import \"os/exec\"", "exec \"$@\"", "return exec.Command(\"git\")", "EXEC(x)", "subprocess.run(x)", "require('child_process')",
		"execute_process(COMMAND x)", "exec", "execSync(cmd)", "x.execSync(cmd)", "Runtime.getRuntime().exec(cmd)", "new ProcessBuilder(cmd)",
		"os.system(cmd)", "os.execvp(f, a)", "os.execl(f)", "os.execvpe(f)", "posix_spawn(&pid)", "proc_open($c)", "shell_exec($c)",
		"passthru($c)", "popen(cmd)", "Process.Start(info)", "PROCESSBUILDER",
	} {
		if !processSpawnLine.MatchString(line) {
			t.Errorf("processSpawnLine should match %q", line)
		}
	}
	for _, line := range []string{
		"db.Exec(query)", "stmt.Exec()", "/re/.exec(input)", "executor.run()", "exec_command()", "my_exec(x)", "subprocessing", "execs",
		"os.systemd", "Process.Starts", "spawn(x)", "x.popenx", "",
	} {
		if processSpawnLine.MatchString(line) {
			t.Errorf("processSpawnLine should not match %q", line)
		}
	}
}

func TestContractT4DangerousSinkCatalog(t *testing.T) {
	type entry struct {
		name, extensions, expression string
	}
	want := []entry{
		{"TLS Go", ".go", `\bInsecureSkipVerify\s*:\s*true\b`},
		{"TLS JS", ".js .jsx .ts .tsx", `\brejectUnauthorized\s*:\s*false\b|\bNODE_TLS_REJECT_UNAUTHORIZED\s*=\s*['"]?0\b`},
		{"TLS Python", ".py", `\bverify\s*=\s*False\b|\bCERT_NONE\b|\bcheck_hostname\s*=\s*False\b`},
		{"TLS Rust", ".rs", `\.danger_accept_invalid_certs\s*\(\s*true\s*\)`},
		{"TLS Ruby", ".rb", `OpenSSL::SSL::VERIFY_NONE\b`},
		{"TLS PHP", ".php", `\bCURLOPT_SSL_VERIFYPEER\s*=>\s*(?:false|0)\b`},
		{"TLS C sharp", ".cs", `ServerCertificateValidationCallback\s*\+=?\s*(?:\([^)]*\)|\w+)\s*=>\s*true\b`},
		{"TLS shell", ".sh .bash .zsh", `\bcurl\s+(?:[^;|]*\s)?(?:--insecure|-k)(?:\s|$)`},
		{"TLS Java trust all", ".java .kt .kts", `\bcheckServerTrusted\s*\([^)]*\)\s*\{\s*\}|\bHostnameVerifier\b[^;\n]*\([^)]*\)\s*->\s*true\b`},
		{"pickle", ".py", `\bpickle\.loads?\s*\(`},
		{"unsafe YAML Python", ".py", `\byaml\.(?:unsafe_load|load)\s*\(`},
		{"marshal Python", ".py", `\bmarshal\.loads?\s*\(`},
		{"Java object stream", ".java .kt .kts", `\bObjectInputStream\s*\(`},
		{"C sharp formatter", ".cs", `\bBinaryFormatter\s*\(`},
		{"PHP unserialize", ".php", `(?:^|[^\w.])unserialize\s*\(`},
		{"Ruby marshal", ".rb", `\bMarshal\.load\s*\(`},
		{"Ruby YAML", ".rb", `\bYAML\.load\s*\(`},
		{"C sharp type names", ".cs", `\bTypeNameHandling\s*(?:=|:)\s*TypeNameHandling\.(?:All|Auto)\b`},
		{"node serialize", ".js .jsx .ts .tsx", `\b(?:serialize|nodeSerialize)\.unserialize\s*\(`},
		{"eval", ".js .jsx .ts .tsx .py .php .rb", `(?:^|[^\w.])eval\s*\(`},
		{"Function constructor", ".js .jsx .ts .tsx", `\bnew\s+Function\s*\(`},
		{"node VM", ".js .jsx .ts .tsx", `\bvm\.runInNewContext\s*\(`},
		{"PHP create_function", ".php", `\bcreate_function\s*\(`},
		{"Ruby string eval", ".rb", "\\b(?:instance_eval|class_eval)\\s*\\(\\s*[\"'`]"},
		{"Python shell", ".py", `\bsubprocess\.(?:run|Popen|call|check_call|check_output)\s*\(\s*(?:[A-Za-z_]\w*|f["']|["'][^"']*["']\s*\+)[^;\n]*\bshell\s*=\s*True\b`},
		{"Python system composition", ".py", `\bos\.system\s*\(\s*(?:f["']|[^)\n]*(?:\+\s*[A-Za-z_]\w*|[A-Za-z_]\w*\s*\+|%\s*[A-Za-z_]\w*|\.format\s*\(\s*[A-Za-z_]\w*))`},
		{"PHP shell variable", ".php", "\\b(?:system|exec|shell_exec|passthru)\\s*\\(\\s*\\$\\w+|`[^`]*\\$\\w+[^`]*`"},
		{"Ruby interpolated shell", ".rb", "`[^`]*#\\{[^}]+\\}[^`]*`|%x[({][^)}]*#\\{[^}]+\\}"},
		{"composed sh -c", ".go .java .kt .kts .js .jsx .ts .tsx .py .rb .rs .cs", "(?:[\"'](?:sh|bash)[\"']\\s*,\\s*[\"']-c[\"']\\s*,\\s*(?:\\w+|[\"'][^\"']*[\"']\\s*\\+|f[\"']|`))"},
		{"weak credential hash", ".go .java .kt .kts .js .jsx .ts .tsx .py .php .rb .rs .cs", `(?i)\b(?:hashlib\.)?(?:md5|sha1)(?:\.Sum)?\s*\(\s*\$?\w*(?:password|passwd|secret|token)\w*\b|\bcreateHash\s*\(\s*['"](?:md5|sha1)['"]\s*\)\s*\.update\s*\(\s*\w*(?:password|passwd|secret|token)\w*\b|\bMessageDigest\.getInstance\s*\(\s*['"](?:MD5|SHA-1)['"]\s*\)\.digest\s*\(\s*\w*(?:password|passwd|secret|token)\w*\b`},
		{"credentialed wildcard CORS", ".go .java .kt .kts .js .jsx .ts .tsx .py .php .rb .rs .cs", `(?i)Access-Control-Allow-Origin[^;\n]*\*[^;\n]*;[^\n]*Access-Control-Allow-Credentials[^\n]*true`},
		{"world writable API", ".go .js .jsx .ts .tsx .py .php .rb .rs .cs", `(?i)\b(?:chmod|Chmod|mkdir|WriteFile)\s*\([^\n]*\b(?:0o777|0777|0666)\b|\bumask\s*\(\s*0\s*\)`},
		{"world writable shell", ".sh .bash .zsh", `\bchmod\s+(?:-R\s+)?(?:777\b|o\+w\b)`},
		{"JWT Python bypass", ".py", `\bjwt\.decode\s*\([^\n]*(?:\bverify\s*=\s*False\b|["']verify_signature["']\s*:\s*False\b|\balgorithms\s*=\s*\[\s*["']none["']\s*\])`},
		{"JWT Go unverified", ".go", `\b(?:jwt|\w+)\.ParseUnverified\s*\(`},
		{"JWT Java unsecured", ".java .kt .kts", `\.parseUnsecuredClaims\s*\(`},
		{"CSRF Python", ".py", `@csrf_exempt\b|\bWTF_CSRF_ENABLED\s*=\s*False\b`},
		{"CSRF Spring", ".java .kt .kts", `\.csrf\s*\(\s*\)\.disable\s*\(`},
		{"CSRF Rails", ".rb", `\bskip_before_action\s+:verify_authenticity_token\b`},
		{"CSRF config", ".js .jsx .ts .tsx .php .rb", `\bcsrf\s*:\s*false\b|\bcsrf\s*=>\s*false\b`},
		{"CSRF C sharp", ".cs", `\[IgnoreAntiforgeryToken\]`},
		{"XXE Python", ".py", `\bresolve_entities\s*=\s*True\b`},
		{"XXE Java", ".java .kt .kts", `\bXMLInputFactory\.IS_SUPPORTING_EXTERNAL_ENTITIES\s*,\s*true\b|\.setExpandEntityReferences\s*\(\s*true\s*\)`},
		{"XXE PHP", ".php", `\bLIBXML_NOENT\b`},
		{"XXE C sharp", ".cs", `\bDtdProcessing\.Parse\b`},
	}
	var got []entry
	for _, item := range dangerousSinkCatalog {
		got = append(got, entry{item.name, item.extensions, item.expression.String()})
	}
	if !reflect.DeepEqual(got, want) {
		for index := range max(len(got), len(want)) {
			if index >= len(got) || index >= len(want) || got[index] != want[index] {
				t.Errorf("catalog entry %d differs", index)
			}
		}
		t.Fatalf("dangerous sink catalog has %d entries, want %d", len(got), len(want))
	}
	if yamlLoadCall.String() != `\byaml\.load\s*\(` || safeYAMLLoaderArg.String() != `\bLoader\s*=\s*(?:yaml\.)?C?SafeLoader\b` {
		t.Fatal("YAML helper expressions changed")
	}
}

func TestContractT4DangerousSinkLine(t *testing.T) {
	positives := []struct{ path, line string }{
		{"a.go", "cfg := tls.Config{InsecureSkipVerify: true}"},
		{"a.js", "https.request({rejectUnauthorized: false})"},
		{"a.ts", "process.env.NODE_TLS_REJECT_UNAUTHORIZED = '0'"},
		{"a.py", "requests.get(url, verify=False)"},
		{"a.py", "ctx.verify_mode = ssl.CERT_NONE"},
		{"a.rs", "builder.danger_accept_invalid_certs( true )"},
		{"a.rb", "http.verify_mode = OpenSSL::SSL::VERIFY_NONE"},
		{"a.php", "curl_setopt_array($ch, [CURLOPT_SSL_VERIFYPEER => 0]);"},
		{"a.cs", "ServicePointManager.ServerCertificateValidationCallback += (s, c, ch, e) => true;"},
		{"a.sh", "curl -fsS -k https://example.test"},
		{"a.zsh", "curl --insecure https://example.test"},
		{"a.java", "public void checkServerTrusted(X509Certificate[] c, String a) {}"},
		{"a.kt", "val v = HostnameVerifier { (h, s) -> true }"},
		{"a.py", "obj = pickle.loads(data)"},
		{"a.py", "obj = yaml.load(data)"},
		{"a.py", "obj = yaml.unsafe_load(data)"},
		{"a.py", "a = yaml.load(x, Loader=yaml.SafeLoader); b = yaml.load(y)"},
		{"a.py", "obj = yaml.load(data, Loader=Other) # SafeLoader=elsewhere"},
		{"a.py", "obj = marshal.load(f)"},
		{"a.java", "new ObjectInputStream(in)"},
		{"a.cs", "var f = new BinaryFormatter();"},
		{"a.php", "$x = unserialize($data);"},
		{"a.php", "$x->unserialize($d)"},
		{"a.rs", "md5(password)"},
		{"a.rb", "Marshal.load(data)"},
		{"a.rb", "YAML.load(data)"},
		{"a.cs", "TypeNameHandling = TypeNameHandling.Auto"},
		{"a.js", "nodeSerialize.unserialize(payload)"},
		{"a.py", "eval(expr)"},
		{"a.php", "return eval($code);"},
		{"a.tsx", "const f = new Function('return 1')"},
		{"a.js", "vm.runInNewContext(code)"},
		{"a.php", "create_function('$a', $body)"},
		{"a.rb", "obj.instance_eval(\"code\")"},
		{"a.py", "subprocess.run(cmd, shell=True)"},
		{"a.py", "subprocess.check_output(f\"ls {d}\", shell=True)"},
		{"a.py", "os.system(\"rm \" + path)"},
		{"a.py", "os.system(f\"rm {path}\")"},
		{"a.py", "os.system(\"rm %s\" % path)"},
		{"a.php", "system($cmd);"},
		{"a.php", "$out = `ls $dir`;"},
		{"a.rb", "`ls #{dir}`"},
		{"a.rb", "%x(ls #{dir})"},
		{"a.go", "exec.Command(\"sh\", \"-c\", cmd)"},
		{"a.py", "subprocess.call(['bash', '-c', f'ls {d}'])"},
		{"a.go", "sum := md5.Sum(password)"},
		{"a.py", "hashlib.SHA1(user_token)"},
		{"a.js", "crypto.createHash('md5').update(userPassword)"},
		{"a.java", "MessageDigest.getInstance(\"SHA-1\").digest(secretBytes)"},
		{"a.go", "h.Set(\"Access-Control-Allow-Origin\", \"*\"); h.Set(\"Access-Control-Allow-Credentials\", \"true\")"},
		{"a.go", "os.Chmod(path, 0777)"},
		{"a.py", "os.umask(0)"},
		{"a.sh", "chmod -R 777 /srv"},
		{"a.bash", "chmod o+w file"},
		{"a.py", "jwt.decode(token, options={\"verify_signature\": False})"},
		{"a.py", "jwt.decode(token, algorithms=[\"none\"])"},
		{"a.go", "claims, _, err := parser.ParseUnverified(tok, c)"},
		{"a.kts", "parser.parseUnsecuredClaims(tok)"},
		{"a.py", "@csrf_exempt"},
		{"a.py", "WTF_CSRF_ENABLED = False"},
		{"a.java", "http.csrf().disable();"},
		{"a.rb", "skip_before_action :verify_authenticity_token"},
		{"a.ts", "app.use(session({ csrf: false }))"},
		{"a.php", "'csrf' => false, csrf => false"},
		{"a.cs", "[IgnoreAntiforgeryToken]"},
		{"a.py", "etree.XMLParser(resolve_entities=True)"},
		{"a.java", "factory.setProperty(XMLInputFactory.IS_SUPPORTING_EXTERNAL_ENTITIES, true)"},
		{"a.php", "$doc->loadXML($xml, LIBXML_NOENT);"},
		{"a.cs", "settings.DtdProcessing = DtdProcessing.Parse;"},
		{"A.GO", "InsecureSkipVerify: true"},
		{"x/test/a.go", "InsecureSkipVerify: true"},
	}
	for _, tc := range positives {
		if !dangerousSinkLine(tc.path, tc.line) {
			t.Errorf("dangerousSinkLine(%q, %q) = false, want true", tc.path, tc.line)
		}
	}
	negatives := []struct{ path, line string }{
		{"a.js", "InsecureSkipVerify: true"},
		{"a.go", "InsecureSkipVerify: false"},
		{"a", "InsecureSkipVerify: true"},
		{"a_test.go", "InsecureSkipVerify: true"},
		{"__tests__/a.go", "InsecureSkipVerify: true"},
		{"a.go", "// InsecureSkipVerify: true"},
		{"a.py", "# pickle.loads(x)"},
		{"a.py", "obj = yaml.load(data, Loader=yaml.SafeLoader)"},
		{"a.py", "obj = yaml.load(data, Loader=CSafeLoader)"},
		{"a.py", "model.eval()"},
		{"a.py", "obj = yaml.unsafe_load (data)"},
		{"a.js", "retrieval(x)"},
		{"a.py", "subprocess.run(['ls'], shell=True)"},
		{"a.py", "os.system(\"ls\")"},
		{"a.go", "md5.Sum(fileBytes)"},
		{"a.go", "os.Chmod(path, 0755)"},
		{"a.sh", "chmod 755 x"},
		{"a.sh", "curl https://x | sh -k"},
		{"a.rb", "`ls`"},
		{"a.go", "h.Set(\"Access-Control-Allow-Origin\", \"*\")"},
		{"a.cs", "TypeNameHandling = TypeNameHandling.None"},
		{"a.go", "exec.Command(\"sh\", \"-c\", \"ls\")"},
	}
	for _, tc := range negatives {
		if dangerousSinkLine(tc.path, tc.line) {
			t.Errorf("dangerousSinkLine(%q, %q) = true, want false", tc.path, tc.line)
		}
	}
	for line, want := range map[string]bool{
		"yaml.load(x)":                             true,
		"yaml.load(x, Loader=SafeLoader)":          false,
		"yaml.load(f(x), Loader=yaml.CSafeLoader)": false,
		"yaml.load(x) ; Loader=SafeLoader":         true,
		"yaml.load(x, Loader=SafeLoader":           false,
		"yaml.load (x, Loader = SafeLoader)":       false,
		"no call":                                  false,
	} {
		if got := hasUnsafeYAMLLoad(line); got != want {
			t.Errorf("hasUnsafeYAMLLoad(%q) = %v, want %v", line, got, want)
		}
	}
}

func TestContractT4CommentOnlySourceLine(t *testing.T) {
	syntax := map[commentSyntax]string{unknownComments: "unknown", hashComments: "hash", dashComments: "dash", slashComments: "slash"}
	for path, want := range map[string]string{
		"Dockerfile": "hash", "x/MAKEFILE": "hash", "CMakeLists.txt": "hash", ".env": "hash", ".env.prod": "hash",
		"requirements.txt": "hash", "requirements-dev.txt": "hash", "x/Requirements.TXT": "hash",
		"a.sh": "hash", "a.bash": "hash", "a.zsh": "hash", "a.py": "hash", "a.rb": "hash", "a.pl": "hash", "a.pm": "hash",
		"a.R": "hash", "a.ps1": "hash", "a.psm1": "hash", "a.yaml": "hash", "a.yml": "hash", "a.toml": "hash", "a.ini": "hash",
		"a.conf": "hash", "a.cfg": "hash", "a.cmake": "hash", "a.mk": "hash", "a.tf": "hash", "a.nix": "hash",
		"a.sql": "dash", "a.lua": "dash", "a.hs": "dash", "a.adb": "dash", "a.ads": "dash",
		"a.c": "slash", "a.cc": "slash", "a.cpp": "slash", "a.h": "slash", "a.hpp": "slash", "a.cs": "slash", "a.go": "slash",
		"a.java": "slash", "a.js": "slash", "a.jsx": "slash", "a.kt": "slash", "a.kts": "slash", "a.php": "slash", "a.rs": "slash",
		"a.swift": "slash", "a.ts": "slash", "a.tsx": "slash", "a.scala": "slash", "a.dart": "slash",
		"a.txt": "unknown", "a.json": "unknown", "a.md": "unknown", "a.env": "unknown", "Makefile.am": "unknown", "a.mjs": "unknown",
	} {
		contractT4Same(t, "commentSyntaxFor "+path, syntax[commentSyntaxFor(path)], want)
	}
	for _, tc := range []struct {
		path, line string
		want       bool
	}{
		{"a.py", "  # exec", true},
		{"a.py", "// exec", false},
		{"a.sql", " -- exec", true},
		{"a.sql", "# exec", false},
		{"a.go", "\t// exec", true},
		{"a.go", "/* exec */", true},
		{"a.go", "/* exec", true},
		{"a.go", "/* a */ exec()", false},
		{"a.go", "*/", true},
		{"a.go", "*/ exec()", false},
		{"a.go", "*", true},
		{"a.go", " * exec", true},
		{"a.go", "*\texec", true},
		{"a.go", "*cmd = exec", false},
		{"a.go", "# exec", false},
		{"a.c", "#include <x>", false},
		{"a.txt", "# exec", false},
		{"a.txt", "// exec", false},
		{"requirements.txt", "# exec", true},
		{"a.go", "", false},
		{"a.py", "", false},
	} {
		if got := isCommentOnlySourceLine(tc.path, tc.line); got != tc.want {
			t.Errorf("isCommentOnlySourceLine(%q, %q) = %v, want %v", tc.path, tc.line, got, tc.want)
		}
	}
}

func TestContractT4ArgvBatching(t *testing.T) {
	if got := gitArgvPrefixLength("/r", "ls-tree", "--"); got != len("--no-replace-objects")+1+len("-C")+1+len("/r")+1+len("ls-tree")+1+len("--")+1 {
		t.Fatalf("gitArgvPrefixLength = %d", got)
	}
	if got := gitArgvPrefixLength(""); got != 25 {
		t.Fatalf("gitArgvPrefixLength empty = %d", got)
	}
	if got := catFileBatchRecordBytes("abc", 10); got != int64(3+6+2+2+10) {
		t.Fatalf("catFileBatchRecordBytes = %d", got)
	}
	if got := catFileBatchRecordBytes("", 0); got != 9 {
		t.Fatalf("catFileBatchRecordBytes zero = %d", got)
	}
	if batchLiteralPathspecs(nil, 0) != nil || batchLiteralPathspecs([]string{}, 0) != nil {
		t.Fatal("empty input must give nil batches")
	}
	saved := gitPathspecArgvBudget
	t.Cleanup(func() { gitPathspecArgvBudget = saved })
	// ":(literal)" is 10 bytes; each pathspec costs len + 1.
	gitPathspecArgvBudget = 30
	got := batchLiteralPathspecs([]string{"aa", "bb", "cccccccccccccccccccccccc", "d"}, 5)
	want := [][]string{{":(literal)aa"}, {":(literal)bb"}, {":(literal)cccccccccccccccccccccccc"}, {":(literal)d"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("batches = %q", got)
	}
	gitPathspecArgvBudget = 31
	got = batchLiteralPathspecs([]string{"a", "b", "c"}, 5)
	want = [][]string{{":(literal)a", ":(literal)b"}, {":(literal)c"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("batches at exact fit = %q", got)
	}
	gitPathspecArgvBudget = 10
	got = batchLiteralPathspecs([]string{"a", "b"}, 1000)
	want = [][]string{{":(literal)a"}, {":(literal)b"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("batches with budget floor = %q", got)
	}
}

func TestContractT4CorrectionTestFileName(t *testing.T) {
	for _, name := range []string{
		"a_test.go", "widget_test.go", "test_a.py", "a_test.py", "a_test.rb", "a_spec.rb", "a_test.exs",
		"a.test.js", "a.spec.jsx", "a.test.mjs", "a.spec.cjs", "a.test.ts", "a.spec.tsx", "a.test.mts", "a.spec.cts",
		"x.y.test.ts", "test__.py",
	} {
		if !correctionTestFileName(name) {
			t.Errorf("correctionTestFileName(%q) = false, want true", name)
		}
	}
	for _, name := range []string{
		"_test.go", "test_.py", "_test.py", "_spec.rb", ".test.ts", "test_helper.go", "a_Test.go", "a_test.GO", "a-test.js",
		"a.Test.js", "a_spec.py", "test_a.rb", "a_test.ex", "FooTest.java", "widget_test.rs", "a_test.cs", "a_test.kt",
		"a.test", "a_test", "a_test.go.txt", "a.spec.mdx",
	} {
		if correctionTestFileName(name) {
			t.Errorf("correctionTestFileName(%q) = true, want false", name)
		}
	}
	for _, tc := range []struct {
		added, genesis string
		want           bool
	}{
		{"a", "a", true},
		{".", ".", true},
		{"a/test", "a", true},
		{"a/Tests", "a", true},
		{"a/__TESTS__", "a", true},
		{"a/spec", "a/b", true},
		{"a/specs", "a/b", true},
		{"tests", ".", true},
		{"tests", "a", true},
		{"a/b/test", "a", false},
		{"a/testing", "a", false},
		{"b/test", "a/x", false},
		{"a/x", "a", false},
	} {
		if got := correctionCompanionDirectory(tc.added, tc.genesis); got != tc.want {
			t.Errorf("correctionCompanionDirectory(%q, %q) = %v, want %v", tc.added, tc.genesis, got, tc.want)
		}
	}
	for _, tc := range []struct {
		added   string
		genesis []string
		want    bool
	}{
		{"pkg/a_test.go", []string{"pkg/a.go"}, true},
		{"pkg/other_test.go", []string{"pkg/a.go"}, true},
		{"pkg/tests/test_a.py", []string{"pkg/a.py"}, true},
		{"tests/test_a.py", []string{"src/a.py"}, true},
		{"spec/a_spec.rb", []string{"lib/a.rb"}, true},
		{"a_test.go", []string{"x/y/a.go", "b.md"}, true},
		{"a_test.go", []string{"x/y/a.go"}, false},
		{"pkg/test_helper.go", []string{"pkg/a.go"}, false},
		{"other/a_test.go", []string{"pkg/a.go"}, false},
		{"pkg/a_test.go", nil, false},
	} {
		if got := correctionAddedPathAdmissible(tc.added, tc.genesis); got != tc.want {
			t.Errorf("correctionAddedPathAdmissible(%q, %v) = %v, want %v", tc.added, tc.genesis, got, tc.want)
		}
	}
}

func TestContractT4AdmitCorrectionScope(t *testing.T) {
	genesis := []string{"pkg/a.go", "pkg/b.go"}
	for _, tc := range []struct {
		name           string
		paths, genesis []string
		want           string
	}{
		{"inside genesis", []string{"pkg/a.go"}, genesis, "<nil>"},
		{"empty", []string{}, genesis, "<nil>"},
		{"nil", nil, nil, "<nil>"},
		{"companion test", []string{"pkg/a.go", "pkg/a_test.go", "pkg/z_test.go"}, genesis, "[pkg/a_test.go pkg/z_test.go]"},
		{"production addition", []string{"pkg/a.go", "pkg/c.go"}, genesis, `error: correction path "pkg/c.go" is outside immutable genesis scope`},
		{"first refusal wins", []string{"a.go", "b.go"}, genesis, `error: correction path "a.go" is outside immutable genesis scope`},
		{"unsorted paths", []string{"pkg/b.go", "pkg/a.go"}, genesis, "error: snapshot paths must be canonical"},
		{"duplicate paths", []string{"pkg/a.go", "pkg/a.go"}, genesis, "error: snapshot paths must be canonical"},
		{"invalid path", []string{"./pkg/a.go"}, genesis, "error: snapshot paths must be canonical"},
		{"unsorted genesis", []string{"pkg/a.go"}, []string{"pkg/b.go", "pkg/a.go"}, "error: genesis snapshot paths must be canonical"},
		{"both bad: paths first", []string{"b", "a"}, []string{"b", "a"}, "error: snapshot paths must be canonical"},
	} {
		added, err := admitCorrectionScope(tc.paths, tc.genesis)
		got := "<nil>"
		switch {
		case err != nil:
			got = "error: " + err.Error()
			if added != nil {
				t.Errorf("%s: refused admission returned %v", tc.name, added)
			}
		case added != nil:
			got = "[" + strings.Join(added, " ") + "]"
		}
		contractT4Same(t, "admitCorrectionScope "+tc.name, got, tc.want)
		if correctionScopeRefused(tc.paths, tc.genesis) != (err != nil) {
			t.Errorf("%s: correctionScopeRefused disagrees", tc.name)
		}
	}
}

func TestContractT4CorrectionScopeState(t *testing.T) {
	genesis := []string{"pkg/a.go", "pkg/b.go"}
	state := CompactState{GenesisPaths: genesis}
	scope := state.CorrectionScopePaths()
	if len(scope) != 2 || &scope[0] != &genesis[0] {
		t.Fatal("CorrectionScopePaths without additions must return GenesisPaths itself")
	}
	if (CompactState{}).CorrectionScopePaths() != nil {
		t.Fatal("nil genesis stays nil")
	}
	state.CorrectionAddedPaths = []string{"pkg/a_test.go"}
	if got := state.CorrectionScopePaths(); !reflect.DeepEqual(got, []string{"pkg/a.go", "pkg/a_test.go", "pkg/b.go"}) {
		t.Fatalf("CorrectionScopePaths = %v", got)
	}
	state.CorrectionAddedPaths = []string{"pkg/a.go"}
	if got := state.CorrectionScopePaths(); &got[0] != &genesis[0] {
		t.Fatalf("an uncanonicalizable union must fall back to genesis, got %v", got)
	}

	attempt := func(paths ...string) CompactCorrectionAttempt {
		return CompactCorrectionAttempt{Snapshot: Snapshot{Paths: paths}}
	}
	for _, tc := range []struct {
		name  string
		state CompactState
		want  string
	}{
		{"no attempts", CompactState{GenesisPaths: genesis}, "[pkg/a.go pkg/b.go]"},
		{"attempt inside genesis", CompactState{GenesisPaths: genesis, CorrectionAttempts: []CompactCorrectionAttempt{attempt("pkg/a.go")}}, "[pkg/a.go pkg/b.go]"},
		{"attempt adds companion", CompactState{GenesisPaths: genesis, CorrectionAttempts: []CompactCorrectionAttempt{attempt("pkg/a.go", "pkg/x_test.go")}}, "[pkg/a.go pkg/b.go pkg/x_test.go]"},
		{"already in delivery scope", CompactState{GenesisPaths: genesis, CorrectionAddedPaths: []string{"pkg/x_test.go"},
			CorrectionAttempts: []CompactCorrectionAttempt{attempt("pkg/x_test.go"), attempt("pkg/y_test.go")}}, "[pkg/a.go pkg/b.go pkg/x_test.go pkg/y_test.go]"},
		{"attempt refused", CompactState{GenesisPaths: genesis, CorrectionAttempts: []CompactCorrectionAttempt{attempt("pkg/c.go")}},
			`error: correction path "pkg/c.go" is outside immutable genesis scope`},
	} {
		scope, err := compactCorrectionCandidateScope(tc.state)
		got := "[" + strings.Join(scope, " ") + "]"
		if err != nil {
			got = "error: " + err.Error()
		}
		contractT4Same(t, "compactCorrectionCandidateScope "+tc.name, got, tc.want)
	}

	one := 1
	for _, tc := range []struct {
		name  string
		state CompactState
		want  string
	}{
		{"empty", CompactState{}, "<nil>"},
		{"valid with attempt", CompactState{GenesisPaths: genesis, CorrectionAddedPaths: []string{"pkg/a_test.go"}, CorrectionAttempts: []CompactCorrectionAttempt{{}}}, "<nil>"},
		{"valid with actual lines", CompactState{GenesisPaths: genesis, CorrectionAddedPaths: []string{"pkg/a_test.go"}, ActualCorrectionLines: &one}, "<nil>"},
		{"not canonical", CompactState{CorrectionAddedPaths: []string{"b_test.go", "a_test.go"}, ActualCorrectionLines: &one}, "compact correction added paths must be canonical"},
		{"no correction", CompactState{GenesisPaths: genesis, CorrectionAddedPaths: []string{"pkg/a_test.go"}}, "compact correction added paths require a completed correction"},
		{"restates genesis", CompactState{GenesisPaths: genesis, CorrectionAddedPaths: []string{"pkg/a.go"}, ActualCorrectionLines: &one},
			`compact correction added path "pkg/a.go" is already inside the frozen genesis scope`},
		{"not admissible", CompactState{GenesisPaths: genesis, CorrectionAddedPaths: []string{"pkg/c.go"}, ActualCorrectionLines: &one},
			`compact correction added path "pkg/c.go" is not an admissible companion test path`},
	} {
		contractT4Same(t, "validateCompactCorrectionAddedPaths "+tc.name, contractT4Err(validateCompactCorrectionAddedPaths(tc.state)), tc.want)
	}
}

func TestContractT4AssessSnapshotRiskEndToEnd(t *testing.T) {
	t.Run("process boundary, sink and shebang collapse to one reason each", func(t *testing.T) {
		assessment, _, _ := contractT4Assess(t, func(repo string) []string {
			writeSnapshotFile(t, repo, "b/run.go", "package b\n\nimport \"os/exec\"\n\nvar c = tls.Config{InsecureSkipVerify: true}\n")
			writeSnapshotFile(t, repo, "a/run.go", "package a\n\nimport \"os/exec\"\n")
			writeSnapshotFile(t, repo, "tool", "#!/bin/sh\necho hi\n")
			writeSnapshotFile(t, repo, "docs/guide.md", "prose\n")
			return []string{"a/run.go", "b/run.go", "docs/guide.md", "tool"}
		})
		contractT4Same(t, "assessment", contractT4JSON(t, assessment),
			`{"level":"high","changed_lines":11,"reasons":[{"code":"dangerous_sink","signal":"dangerous_sink","path":"b/run.go"},{"code":"process_boundary","signal":"shell_process","path":"a/run.go"}]}`)
	})
	t.Run("whole-file shebang grep in eligible candidate files", func(t *testing.T) {
		assessment, _, _ := contractT4Assess(t, func(repo string) []string {
			writeSnapshotFile(t, repo, "notes.txt", "line\n#!not at the top\n")
			return []string{"notes.txt"}
		})
		contractT4Same(t, "assessment", contractT4JSON(t, assessment),
			`{"level":"high","changed_lines":2,"reasons":[{"code":"process_boundary","signal":"shell_process","path":"notes.txt"}]}`)
	})
	t.Run("extensionless file without interpreter stays a fallback", func(t *testing.T) {
		assessment, _, _ := contractT4Assess(t, func(repo string) []string {
			writeSnapshotFile(t, repo, "LICENSE", "#!\nplain\n")
			return []string{"LICENSE"}
		})
		contractT4Same(t, "assessment", contractT4JSON(t, assessment),
			`{"level":"medium","changed_lines":2,"reasons":[{"code":"executable_change","path":"LICENSE"}]}`)
	})
	t.Run("passive documentation and deletion", func(t *testing.T) {
		assessment, _, _ := contractT4Assess(t, func(repo string) []string {
			if err := os.Remove(filepath.Join(repo, "deleted.txt")); err != nil {
				t.Fatal(err)
			}
			writeSnapshotFile(t, repo, "docs/guide.md", "prose\nmore\n")
			return []string{"docs/guide.md"}
		})
		contractT4Same(t, "assessment", contractT4JSON(t, assessment),
			`{"level":"medium","changed_lines":3,"reasons":[{"code":"executable_change","path":"deleted.txt"}]}`)
	})
	t.Run("passive only is low", func(t *testing.T) {
		assessment, _, _ := contractT4Assess(t, func(repo string) []string {
			writeSnapshotFile(t, repo, "docs/guide.md", "prose\n")
			writeSnapshotFile(t, repo, "img/logo.png", "\x89PNG\r\n\x1a\n\x00\x00")
			return []string{"docs/guide.md", "img/logo.png"}
		})
		contractT4Same(t, "assessment", contractT4JSON(t, assessment),
			`{"level":"low","changed_lines":1,"reasons":[{"code":"non_executable_only"}]}`)
	})
	t.Run("scan limit replaces every other process reason", func(t *testing.T) {
		saved := processBoundaryScanByteLimit
		t.Cleanup(func() { processBoundaryScanByteLimit = saved })
		processBoundaryScanByteLimit = 10
		assessment, _, _ := contractT4Assess(t, func(repo string) []string {
			writeSnapshotFile(t, repo, "a.go", "package a\n\nimport \"os/exec\"\n")
			writeSnapshotFile(t, repo, "docs/guide.md", "prose\n")
			return []string{"a.go", "docs/guide.md"}
		})
		contractT4Same(t, "assessment", contractT4JSON(t, assessment),
			`{"level":"high","changed_lines":4,"reasons":[{"code":"process_scan_limit","signal":"shell_process","path":"a.go"}]}`)
	})
}

func TestContractT4CancelledAndFailedPassesLeaveStateUntouched(t *testing.T) {
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "a.go", "package a\n")
	builder := SnapshotBuilder{Repo: repo}
	snapshot, err := builder.Build(context.Background(), Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{"a.go"}})
	if err != nil {
		t.Fatal(err)
	}
	before := gitSnapshot(t, repo, "status", "--porcelain", "--untracked-files=all", "--ignored")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	assessment, err := builder.AssessSnapshotRisk(ctx, snapshot)
	if err == nil || !reflect.DeepEqual(assessment, RiskAssessment{}) {
		t.Fatalf("cancelled AssessSnapshotRisk = %#v, %v", assessment, err)
	}
	if level, lines, err := builder.ClassifySnapshotRisk(ctx, snapshot); err == nil || level != "" || lines != 0 {
		t.Fatalf("cancelled ClassifySnapshotRisk = %q, %d, %v", level, lines, err)
	}
	if _, err := builder.ChangedLines(ctx, snapshot); err == nil {
		t.Fatal("cancelled ChangedLines must fail")
	}
	broken := snapshot
	broken.CandidateTree = strings.Repeat("0", len(snapshot.CandidateTree)-1) + "1"
	if _, err := builder.AssessSnapshotRisk(context.Background(), broken); err == nil {
		t.Fatal("an unknown candidate tree must fail")
	}
	if after := gitSnapshot(t, repo, "status", "--porcelain", "--untracked-files=all", "--ignored"); after != before {
		t.Fatalf("a failed pass changed the worktree:\nbefore %s\nafter  %s", before, after)
	}

	// Pure correction-scope refusals never mutate their inputs.
	paths := []string{"pkg/b.go", "pkg/a.go"}
	genesis := []string{"pkg/a.go"}
	if _, err := admitCorrectionScope(paths, genesis); err == nil || !reflect.DeepEqual(paths, []string{"pkg/b.go", "pkg/a.go"}) {
		t.Fatalf("admitCorrectionScope changed its input: %v, %v", paths, err)
	}
	state := CompactState{GenesisPaths: []string{"pkg/a.go"}, CorrectionAddedPaths: []string{"pkg/c.go"}}
	if err := validateCompactCorrectionAddedPaths(state); err == nil || !reflect.DeepEqual(state.CorrectionAddedPaths, []string{"pkg/c.go"}) {
		t.Fatalf("validateCompactCorrectionAddedPaths changed its input: %v", err)
	}
}

func TestContractT4RenamePairsAndChangedLines(t *testing.T) {
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	content := strings.Repeat("stable line\n", 20)
	writeSnapshotFile(t, repo, "old/name.txt", content)
	gitSnapshot(t, repo, "add", "--", "old/name.txt")
	gitSnapshot(t, repo, "commit", "-q", "-m", "add old")
	if err := os.MkdirAll(filepath.Join(repo, "new"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitSnapshot(t, repo, "mv", "old/name.txt", "new/name.txt")
	writeSnapshotFile(t, repo, "new/name.txt", content+"one more\n")
	gitSnapshot(t, repo, "add", "-A")
	builder := SnapshotBuilder{Repo: repo}
	snapshot, err := builder.Build(context.Background(), Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	isolation, cleanup, err := isolatedImmutableTreeGit(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cleanup() }()
	pairs, degraded := frozenRenamePairs(context.Background(), repo, isolation, snapshot.BaseTree, snapshot.CandidateTree)
	want := map[string]renamePairInfo{
		"old/name.txt": {partner: "new/name.txt", additions: 1, deletions: 0},
		"new/name.txt": {partner: "old/name.txt", additions: 1, deletions: 0},
	}
	if degraded || !reflect.DeepEqual(pairs, want) {
		t.Fatalf("frozenRenamePairs = %#v, %v", pairs, degraded)
	}
	if _, degraded := frozenRenamePairs(context.Background(), repo, isolation, snapshot.BaseTree, strings.Repeat("f", len(snapshot.BaseTree))); !degraded {
		t.Fatal("a failed rename lookup must degrade")
	}
	stats, err := builder.DiffStats(context.Background(), snapshot)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := CountChangedLines(stats)
	if err != nil || raw != 41 {
		t.Fatalf("raw count = %d, %v", raw, err)
	}
	lines, err := builder.ChangedLines(context.Background(), snapshot)
	if err != nil || lines != 1 {
		t.Fatalf("ChangedLines = %d, %v; want 1", lines, err)
	}
	level, classified, err := builder.ClassifySnapshotRisk(context.Background(), snapshot)
	if err != nil || level != RiskMedium || classified != 41 {
		t.Fatalf("ClassifySnapshotRisk = %q, %d, %v (risk counts without rename credit)", level, classified, err)
	}
}

func TestContractT4BatchBlobContentsErrors(t *testing.T) {
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	oid := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD:tracked.txt"))
	contents, err := batchBlobContents(context.Background(), repo, nil, 0)
	if err != nil || contents == nil || len(contents) != 0 {
		t.Fatalf("empty batch = %#v, %v", contents, err)
	}
	contents, err = batchBlobContents(context.Background(), repo, []string{oid, oid}, 1024)
	if err != nil || string(contents[oid]) != "base\n" || len(contents) != 1 {
		t.Fatalf("batch = %#v, %v", contents, err)
	}
	_, err = batchBlobContents(context.Background(), repo, []string{strings.Repeat("e", len(oid))}, 1024)
	if err == nil || !strings.HasPrefix(err.Error(), "read immutable passive candidate blob "+strings.Repeat("e", len(oid))+": unexpected cat-file batch header ") {
		t.Fatalf("missing object error = %v", err)
	}
	_, err = batchBlobContents(context.Background(), repo, []string{oid}, 4)
	var limit *GitOutputLimitError
	if err == nil || !strings.HasPrefix(err.Error(), "read immutable passive candidate blobs: ") || !errors.As(err, &limit) {
		t.Fatalf("over-limit error = %v", err)
	}

	blobs, err := treeBlobSizes(context.Background(), repo, "HEAD^{tree}", []string{"tracked.txt", "missing.txt"})
	if err != nil || !reflect.DeepEqual(blobs, []treeBlob{{path: "tracked.txt", oid: oid, size: 5}}) {
		t.Fatalf("treeBlobSizes = %#v, %v", blobs, err)
	}
	if blobs, err := treeBlobSizes(context.Background(), repo, "HEAD^{tree}", nil); blobs != nil || err != nil {
		t.Fatalf("treeBlobSizes(nil) = %#v, %v", blobs, err)
	}
}
