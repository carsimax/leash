package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	rt "github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// fullReviewLenses is the four-lens selection of a high-risk candidate, in order.
var fullReviewLenses = []string{rt.LensRisk, rt.LensResilience, rt.LensReadability, rt.LensReliability}

// consolidatedReviewLenses is the single-lens selection of a medium-risk candidate.
var consolidatedReviewLenses = []string{rt.LensReliability}

// assertNoReviewAuthority requires that repo holds no compact review store.
func assertNoReviewAuthority(t *testing.T, repo string) {
	t.Helper()
	stores, err := rt.DiscoverCompactStores(context.Background(), repo)
	if err != nil {
		t.Fatalf("discover review authority: %v", err)
	}
	if len(stores) != 0 {
		t.Fatalf("review authority exists: %d stores", len(stores))
	}
}

// assertReviewLineageAbsent requires that lineage has no persisted record.
func assertReviewLineageAbsent(t *testing.T, repo, lineage string) {
	t.Helper()
	store, err := rt.CompactAuthoritativeStore(context.Background(), repo, lineage)
	if err != nil {
		return
	}
	if _, err := store.Load(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lineage %s load error = %v, want not-exist", lineage, err)
	}
}

// loadReviewLineage returns the store and the record of lineage.
func loadReviewLineage(t *testing.T, repo, lineage string) (rt.CompactStore, rt.CompactRecord) {
	t.Helper()
	store, err := rt.CompactAuthoritativeStore(context.Background(), repo, lineage)
	if err != nil {
		t.Fatalf("open lineage %s: %v", lineage, err)
	}
	record, err := store.Load()
	if err != nil {
		t.Fatalf("load lineage %s: %v", lineage, err)
	}
	return store, record
}

// readReviewStateBytes returns the persisted state bytes of lineage.
func readReviewStateBytes(t *testing.T, repo, lineage string) []byte {
	t.Helper()
	store, _ := loadReviewLineage(t, repo, lineage)
	payload, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestNegotiatedReviewStartRiskReasonsUseOnlyImmutableSnapshotEvidence(t *testing.T) {
	reviewEnabledHome(t)

	t.Run("mode-only executable transition", func(t *testing.T) {
		repo := initReviewCLIRepo(t)
		if err := os.Chmod(filepath.Join(repo, "tracked.txt"), 0o755); err != nil {
			t.Fatal(err)
		}
		result := runNegotiatedReviewStart(t, repo, "review-start-mode")
		if result.RiskLevel != rt.RiskHigh || result.ChangedLines != 0 {
			t.Fatalf("risk %q with %d lines, want high with 0", result.RiskLevel, result.ChangedLines)
		}
		want := []rt.RiskReason{{Code: rt.RiskReasonExecutableMode, Signal: rt.SignalPermissions, Path: "tracked.txt", OldMode: "100644", NewMode: "100755"}}
		if !reflect.DeepEqual(result.RiskReasons, want) {
			t.Fatalf("reasons = %+v, want %+v", result.RiskReasons, want)
		}
	})

	t.Run("canonical stable sorting", func(t *testing.T) {
		repo := initReviewCLIRepo(t)
		if err := os.Chmod(filepath.Join(repo, "tracked.txt"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeReviewStartCandidate(t, repo, "scripts/deploy.sh", "echo deploy\n", 0o644)
		writeReviewStartCandidate(t, repo, "security/check.go", "package security\n", 0o644)
		result := runNegotiatedReviewStart(t, repo, "review-start-sorted")
		want := []rt.RiskReason{
			{Code: rt.RiskReasonExecutableMode, Signal: rt.SignalPermissions, Path: "tracked.txt", OldMode: "100644", NewMode: "100755"},
			{Code: rt.RiskReasonHotPath, Signal: rt.SignalSecurity, Path: "security/check.go"},
			{Code: rt.RiskReasonShellSource, Signal: rt.SignalShellProcess, Path: "scripts/deploy.sh"},
		}
		if !reflect.DeepEqual(result.RiskReasons, want) {
			t.Fatalf("reasons = %+v, want %+v", result.RiskReasons, want)
		}
	})

	t.Run("semantic filename near misses", func(t *testing.T) {
		repo := initReviewCLIRepo(t)
		writeReviewStartCandidate(t, repo, "internal/model-provider-profile-data-exposure-data-loss.go", "package internal\n", 0o644)
		writeReviewStartCandidate(t, repo, "scripts/deploy.sh.txt", "not shell source\n", 0o644)
		writeReviewStartCandidate(t, repo, "tokens/service-tokenizer.go", "package tokens\n", 0o644)
		result := runNegotiatedReviewStart(t, repo, "review-start-near-miss")
		if result.RiskLevel != rt.RiskMedium || !reflect.DeepEqual(result.SelectedLenses, consolidatedReviewLenses) {
			t.Fatalf("risk %q lenses %q, want medium with %q", result.RiskLevel, result.SelectedLenses, consolidatedReviewLenses)
		}
		for _, reason := range result.RiskReasons {
			switch {
			case reason.Signal == rt.SignalDataExposure, reason.Signal == rt.SignalDataLoss:
				t.Fatalf("filename near miss raised signal %q: %+v", reason.Signal, reason)
			case reason.Code == rt.RiskReasonShellSource, reason.Code == rt.RiskReasonServiceToken:
				t.Fatalf("filename near miss raised code %q: %+v", reason.Code, reason)
			}
		}
		payload, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		var decoded any
		if err := json.Unmarshal(payload, &decoded); err != nil {
			t.Fatal(err)
		}
		forbidden := map[string]struct{}{"model": {}, "provider": {}, "profile": {}}
		if field := findCapabilityForbiddenField(decoded, forbidden); field != "" {
			t.Fatalf("START result carries forbidden field %q", field)
		}
	})
}

func TestNegotiatedReviewStartAcceptsDangerousSinkReason(t *testing.T) {
	reviewEnabledHome(t)
	want := []rt.RiskReason{{Code: rt.RiskReasonDangerousSink, Signal: rt.SignalDangerousSink, Path: "internal/client/tls.go"}}
	rows := []struct {
		contract      string
		schemaVersion string
		schema        string
	}{
		{ReviewIntegrationContractV2, "v2", "start-v4.schema.json"},
	}
	for _, row := range rows {
		t.Run(row.contract, func(t *testing.T) {
			repo := initReviewCLIRepo(t)
			writeReviewStartCandidate(t, repo, "internal/client/tls.go", "package client\n\nvar config = tls.Config{InsecureSkipVerify: true}\n", 0o644)
			var out bytes.Buffer
			args := boundNegotiatedStartArgs(t, []string{"start", "--contract", row.contract, "--cwd", repo, "--lineage", "review-start-dangerous-sink"})
			if err := RunReview(args, &out); err != nil {
				t.Fatal(negotiatedReviewStartFailure(err, out.String()))
			}
			result := decodeNegotiatedReviewStart(t, out.Bytes())
			if err := result.Validate(); err != nil {
				t.Fatalf("START envelope invalid: %v", err)
			}
			if result.RiskLevel != rt.RiskHigh || !reflect.DeepEqual(result.RiskReasons, want) || !reflect.DeepEqual(result.SelectedLenses, fullReviewLenses) {
				t.Fatalf("risk %q reasons %+v lenses %q", result.RiskLevel, result.RiskReasons, result.SelectedLenses)
			}
			validatePublishedReviewSchema(t, compileWholePublishedReviewSchema(t, row.schemaVersion, row.schema), out.Bytes())
		})
	}

	reason, err := json.Marshal(want[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []struct{ version, name string }{
		{"v1", "start-v2.schema.json#/$defs/risk_reason"},
		{"v2", "start.schema.json#/$defs/risk_reason"},
		{"v2", "start-v4.schema.json#/$defs/risk_reason"},
	} {
		validatePublishedReviewSchema(t, compileWholePublishedReviewSchema(t, ref.version, ref.name), reason)
	}
}

func TestNegotiatedReviewStartRoutesLargeCandidatesByEvidence(t *testing.T) {
	// Not parallel: reviewEnabledHome uses t.Setenv.
	reviewEnabledHome(t)
	rows := []struct {
		name   string
		path   string
		lines  int
		prefix string
		focus  string
		risk   rt.RiskLevel
		lenses []string
	}{
		{"400 pure doc lines remain low", "docs/guide.md", 400, "", "", rt.RiskLow, []string{}},
		{"401 pure doc lines remain low", "docs/guide.md", 401, "", "risk", rt.RiskLow, []string{}},
		{"401 static MDX lines remain low", "book/chapter.mdx", 401, "", "", rt.RiskLow, []string{}},
		{"active MDX content escalates out of tier 0", "book/chapter.mdx", 400, "import Widget from './widget'\n", "", rt.RiskMedium, consolidatedReviewLenses},
		{"SVG is one consolidated review", "docs/diagram.svg", 401, "", "", rt.RiskMedium, consolidatedReviewLenses},
		{"semantic doc path keeps high routing", "docs/security/guide.md", 401, "", "", rt.RiskHigh, fullReviewLenses},
		{"prompt markdown is one consolidated review", "prompts/system.md", 401, "", "", rt.RiskMedium, consolidatedReviewLenses},
		{"compound prompt filename is one consolidated review", "docs/system-prompt.md", 401, "", "", rt.RiskMedium, consolidatedReviewLenses},
		{"agent rules are one consolidated review", "AGENTS.md", 401, "", "", rt.RiskMedium, consolidatedReviewLenses},
		{"workflow markdown is one consolidated review", ".github/workflows/release.md", 401, "", "", rt.RiskMedium, consolidatedReviewLenses},
		{"runtime docs are one consolidated review", "runtime/README.md", 401, "", "", rt.RiskMedium, consolidatedReviewLenses},
		{"configuration is one consolidated review", "config/settings.yaml", 401, "", "", rt.RiskMedium, consolidatedReviewLenses},
		{"code is one consolidated review", "internal/app.go", 401, "", "", rt.RiskMedium, consolidatedReviewLenses},
	}
	for index, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			repo := initReviewCLIRepo(t)
			writeReviewStartCandidate(t, repo, row.path, row.prefix+strings.Repeat("line\n", row.lines), 0o644)
			args := []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", fmt.Sprintf("large-doc-routing-%d", index)}
			if row.focus != "" {
				args = append(args, "--focus", row.focus)
			}
			var out bytes.Buffer
			if err := RunReview(boundNegotiatedStartArgs(t, args), &out); err != nil {
				t.Fatal(negotiatedReviewStartFailure(err, out.String()))
			}
			result := decodeNegotiatedReviewStart(t, out.Bytes())
			wantLines := row.lines + strings.Count(row.prefix, "\n")
			if result.RiskLevel != row.risk || result.ChangedLines != wantLines {
				t.Fatalf("risk %q lines %d, want %q and %d", result.RiskLevel, result.ChangedLines, row.risk, wantLines)
			}
			if !reflect.DeepEqual(result.SelectedLenses, row.lenses) {
				t.Fatalf("lenses = %#v, want %#v", result.SelectedLenses, row.lenses)
			}
		})
	}

	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "internal/app.go", strings.Repeat("line\n", 401), 0o644)
	err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "large-doc-invalid-focus", "--focus", "unknown"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "unsupported review focus") {
		t.Fatalf("unknown focus error = %v, want unsupported review focus", err)
	}
}

// prepareWorkspaceOverlayRepo commits committed.txt on top of the base commit
// and leaves an unstaged edit of tracked.txt. It returns the repo and base commit.
func prepareWorkspaceOverlayRepo(t *testing.T) (string, string) {
	t.Helper()
	repo := initReviewCLIRepo(t)
	base := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
	if err := os.WriteFile(filepath.Join(repo, "committed.txt"), []byte("committed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runReviewCLIGit(t, repo, "add", "committed.txt")
	runReviewCLIGit(t, repo, "commit", "-qm", "branch")
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("overlay\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo, base
}

func TestNegotiatedReviewStartAndStatusExposeWorkspaceOverlay(t *testing.T) {
	reviewEnabledHome(t)
	repo, base := prepareWorkspaceOverlayRepo(t)

	for _, args := range [][]string{
		{"--cwd", repo, "--workspace-overlay"},
		{"--cwd", repo, "--base-ref", base, "--workspace-overlay", "--committed-only"},
		{"--cwd", repo, "--base-ref", base, "--workspace-overlay", "--projection", "staged"},
	} {
		if err := RunReviewFacadeStart(args, io.Discard); err == nil {
			t.Fatalf("START accepted invalid overlay request %q", args)
		}
	}

	args := []string{"--contract", ReviewIntegrationContractV2, "--cwd", repo, "--base-ref", base, "--workspace-overlay", "--lineage", "review-overlay"}
	var startOut bytes.Buffer
	if err := RunReviewFacadeStart(boundNegotiatedStartArgs(t, args), &startOut); err != nil {
		t.Fatal(negotiatedReviewStartFailure(err, startOut.String()))
	}
	start := decodeNegotiatedReviewStart(t, startOut.Bytes())

	var statusOut bytes.Buffer
	if err := RunReviewStatus(args, &statusOut); err != nil {
		t.Fatalf("overlay STATUS: %v\n%s", err, statusOut.String())
	}
	var status ReviewTargetStatusResult
	if err := json.Unmarshal(statusOut.Bytes(), &status); err != nil {
		t.Fatal(err)
	}

	if start.TargetMode != rt.TargetBaseWorkspaceOverlay || status.Projection.Kind != rt.TargetBaseWorkspaceOverlay {
		t.Fatalf("START mode %q STATUS kind %q, want overlay", start.TargetMode, status.Projection.Kind)
	}
	if start.TargetIdentity != status.TargetIdentity {
		t.Fatalf("START identity %q != STATUS identity %q", start.TargetIdentity, status.TargetIdentity)
	}
	if start.BaseTree != status.Projection.BaseTree || start.CandidateTree != status.Projection.CurrentCandidateTree {
		t.Fatalf("START trees %s/%s, STATUS trees %s/%s", start.BaseTree, start.CandidateTree, status.Projection.BaseTree, status.Projection.CurrentCandidateTree)
	}

	v2 := ReviewIntegrationContractV2
	for _, selector := range [][]string{
		{"--contract", v2, "--cwd", repo, "--workspace-overlay"},
		{"--contract", v2, "--cwd", repo, "--base-ref", base, "--base-tree", start.BaseTree, "--workspace-overlay"},
		{"--contract", v2, "--cwd", repo, "--base-tree", start.BaseTree},
		{"--contract", v2, "--cwd", repo, "--base-tree", base, "--workspace-overlay"},
		{"--contract", v2, "--cwd", repo, "--base-tree", "HEAD", "--workspace-overlay"},
		{"--cwd", repo, "--base-ref", base, "--workspace-overlay"},
	} {
		if err := RunReviewStatus(selector, io.Discard); err == nil {
			t.Fatalf("STATUS accepted invalid overlay selector %q", selector)
		}
	}
}

func TestNegotiatedOverlayStatusUsesResolvedStartBaseAfterSymbolicRefAdvances(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	baseCommit := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
	runReviewCLIGit(t, repo, "branch", "review-base", baseCommit)
	if err := os.WriteFile(filepath.Join(repo, "committed.txt"), []byte("committed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runReviewCLIGit(t, repo, "add", "committed.txt")
	runReviewCLIGit(t, repo, "commit", "-qm", "branch")
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("overlay\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	const lineage = "review-overlay-resolved-base"

	var startOut bytes.Buffer
	startArgs := []string{"--contract", ReviewIntegrationContractV2, "--cwd", repo, "--base-ref", "review-base", "--workspace-overlay", "--lineage", lineage}
	if err := RunReviewFacadeStart(boundNegotiatedStartArgs(t, startArgs), &startOut); err != nil {
		t.Fatal(negotiatedReviewStartFailure(err, startOut.String()))
	}
	start := decodeNegotiatedReviewStart(t, startOut.Bytes())

	runReviewCLIGit(t, repo, "update-ref", "refs/heads/review-base", "HEAD")

	var pinnedOut bytes.Buffer
	if err := RunReviewStatus([]string{"--contract", ReviewIntegrationContractV2, "--cwd", repo, "--base-tree", start.BaseTree, "--workspace-overlay", "--lineage", lineage}, &pinnedOut); err != nil {
		t.Fatalf("STATUS by base tree: %v\n%s", err, pinnedOut.String())
	}
	var pinned ReviewTargetStatusResult
	decodeStrictReviewJSON(t, pinnedOut.Bytes(), &pinned)
	if pinned.Applicability != rt.TargetApplicabilityCurrent {
		t.Fatalf("applicability by base tree = %q, want current_target", pinned.Applicability)
	}
	if pinned.TargetIdentity != start.TargetIdentity || pinned.Projection.BaseTree != start.BaseTree || pinned.Projection.CurrentCandidateTree != start.CandidateTree {
		t.Fatalf("STATUS by base tree does not match START: %+v vs %+v", pinned.Projection, start)
	}

	var movedOut bytes.Buffer
	if err := RunReviewStatus([]string{"--contract", ReviewIntegrationContractV2, "--cwd", repo, "--base-ref", "review-base", "--workspace-overlay", "--lineage", lineage}, &movedOut); err != nil {
		t.Fatalf("STATUS by advanced ref: %v\n%s", err, movedOut.String())
	}
	var moved ReviewTargetStatusResult
	decodeStrictReviewJSON(t, movedOut.Bytes(), &moved)
	if moved.Applicability == rt.TargetApplicabilityCurrent {
		t.Fatal("STATUS by an advanced symbolic base still reports current_target")
	}
}

// scopeDriftStartRoutes are the two START routes the scope-drift tests cover.
var scopeDriftStartRoutes = []struct {
	name       string
	negotiated bool
}{
	{"direct facade", false},
	{"negotiated contract", true},
}

// runScopeDriftStart runs START for lineage, negotiated or direct, and returns its output.
func runScopeDriftStart(t *testing.T, repo, lineage string, negotiated bool) []byte {
	t.Helper()
	args := []string{"start", "--cwd", repo, "--lineage", lineage}
	if negotiated {
		args = boundNegotiatedStartArgs(t, []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", lineage})
	}
	var out bytes.Buffer
	if err := RunReview(args, &out); err != nil {
		t.Fatalf("START %s: %v\n%s", lineage, err, out.String())
	}
	return out.Bytes()
}

// startOutputFields decodes START output into its raw top-level fields.
func startOutputFields(t *testing.T, payload []byte) map[string]json.RawMessage {
	t.Helper()
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(payload, &fields); err != nil {
		t.Fatalf("decode START fields: %v\n%s", err, payload)
	}
	return fields
}

// startOutputString returns the string field name, Fatal when it is missing.
func startOutputString(t *testing.T, fields map[string]json.RawMessage, name string) string {
	t.Helper()
	raw, ok := fields[name]
	if !ok {
		t.Fatalf("START omitted %q", name)
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("START field %q is not a string: %v", name, err)
	}
	return value
}

// startOutputTargetIdentity reads the target identity from either START shape.
func startOutputTargetIdentity(t *testing.T, fields map[string]json.RawMessage) string {
	t.Helper()
	if _, ok := fields["target_identity"]; ok {
		return startOutputString(t, fields, "target_identity")
	}
	raw, ok := fields["repository_context"]
	if !ok {
		t.Fatal("START names no target identity")
	}
	var reference ReviewRepositoryContextReference
	if err := json.Unmarshal(raw, &reference); err != nil {
		t.Fatal(err)
	}
	return reference.TargetIdentity
}

// assertStartBurnedNothing requires that a fresh START neither burned nor
// pointed at the stale lineage.
func assertStartBurnedNothing(t *testing.T, freshOut, staleOut []byte, freshLineage, staleLineage string) {
	t.Helper()
	fresh := startOutputFields(t, freshOut)
	for _, key := range []string{"burned_stale_lineage", "hint"} {
		if _, ok := fresh[key]; ok {
			t.Fatalf("fresh START carries %q", key)
		}
	}
	if lineage := startOutputString(t, fresh, "lineage_id"); lineage != freshLineage || lineage == staleLineage {
		t.Fatalf("fresh lineage = %q, want %q", lineage, freshLineage)
	}
	if action := startOutputString(t, fresh, "action"); action != "created" {
		t.Fatalf("fresh action = %q, want created", action)
	}
	if state := startOutputString(t, fresh, "state"); state != string(rt.StateReviewing) {
		t.Fatalf("fresh state = %q, want reviewing", state)
	}
	freshIdentity := startOutputTargetIdentity(t, fresh)
	staleIdentity := startOutputTargetIdentity(t, startOutputFields(t, staleOut))
	if freshIdentity == "" || freshIdentity == staleIdentity {
		t.Fatalf("fresh identity %q, stale identity %q", freshIdentity, staleIdentity)
	}
	for _, key := range []string{"receipt_path", "review_gate"} {
		if _, ok := fresh[key]; ok {
			t.Fatalf("fresh START carries %q", key)
		}
	}
}

func TestReviewStartContractLeavesScopeDriftAuthoritiesIndependent(t *testing.T) {
	const (
		staleLineage = "scope-drift-stale"
		freshLineage = "scope-drift-fresh"
	)
	for _, route := range scopeDriftStartRoutes {
		t.Run(route.name, func(t *testing.T) {
			reviewEnabledHome(t)
			repo := initReviewCLIRepo(t)
			writeReviewStartCandidate(t, repo, "tracked.txt", "reviewing candidate\n", 0o644)
			staleOut := runScopeDriftStart(t, repo, staleLineage, route.negotiated)
			writeReviewStartCandidate(t, repo, "added.txt", "current candidate scope\n", 0o644)
			freshOut := runScopeDriftStart(t, repo, freshLineage, route.negotiated)
			assertStartBurnedNothing(t, freshOut, staleOut, freshLineage, staleLineage)
			for _, lineage := range []string{staleLineage, freshLineage} {
				if _, record := loadReviewLineage(t, repo, lineage); record.State.State != rt.StateReviewing {
					t.Fatalf("lineage %s state = %q, want reviewing", lineage, record.State.State)
				}
			}
		})
	}
}

func TestReviewStartContractReplaysOnlyItsExactLineage(t *testing.T) {
	const lineage = "scope-drift-resume"
	for _, route := range scopeDriftStartRoutes {
		t.Run(route.name, func(t *testing.T) {
			reviewEnabledHome(t)
			repo := initReviewCLIRepo(t)
			writeReviewStartCandidate(t, repo, "tracked.txt", "same candidate\n", 0o644)
			runScopeDriftStart(t, repo, lineage, route.negotiated)
			second := startOutputFields(t, runScopeDriftStart(t, repo, lineage, route.negotiated))
			for _, key := range []string{"burned_stale_lineage", "hint"} {
				if _, ok := second[key]; ok {
					t.Fatalf("replayed START carries %q", key)
				}
			}
			if action := startOutputString(t, second, "action"); action != "replayed" {
				t.Fatalf("second action = %q, want replayed", action)
			}
			if got := startOutputString(t, second, "lineage_id"); got != lineage {
				t.Fatalf("second lineage = %q, want %q", got, lineage)
			}
		})
	}
}

func TestNegotiatedReviewStartRejectsInvalidContractsBeforeAuthorityMutation(t *testing.T) {
	for _, contract := range []string{"", "lsh.review-integration/v3", " " + ReviewIntegrationContractV2} {
		t.Run(strings.ReplaceAll(contract, "/", "_"), func(t *testing.T) {
			repo := initReviewCLIRepo(t)
			if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("candidate\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			err := RunReview([]string{"start", "--contract=" + contract, "--cwd", repo, "--lineage", "review-invalid-contract"}, &out)
			if err == nil {
				t.Fatalf("START accepted contract %q", contract)
			}
			if failure := decodeReviewIntegrationFailure(t, out.Bytes()); failure.MutationOutcome != ReviewMutationNotStarted {
				t.Fatalf("mutation outcome = %q, want not_started", failure.MutationOutcome)
			}
			assertNoReviewAuthority(t, repo)
		})
	}
}

func TestExplicitReviewStartRetriesAcrossSharedCommonDirWithoutReconstruction(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	linked := filepath.Join(t.TempDir(), "linked")
	runReviewCLIGit(t, repo, "worktree", "add", "--detach", linked, "HEAD")
	for _, root := range []string{repo, linked} {
		writeReviewStartCandidate(t, root, "tracked.txt", "same candidate\n", 0o644)
	}
	const lineage = "review-common-dir-conflict"

	created := runNegotiatedReviewStart(t, repo, lineage)
	if created.Action != "created" || created.LineageID != lineage {
		t.Fatalf("first START = %q %q, want created %q", created.Action, created.LineageID, lineage)
	}
	before := readReviewStateBytes(t, repo, lineage)
	brokenDir := filepath.Join(reviewCLIAuthorityRoot(t, repo), "v2", "unrelated-broken")
	if err := os.MkdirAll(brokenDir, 0o755); err != nil {
		t.Fatal(err)
	}
	brokenPath := filepath.Join(brokenDir, "review-state.json")
	if err := os.WriteFile(brokenPath, []byte("{\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	beforeBroken, err := os.ReadFile(brokenPath)
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	args := boundNegotiatedStartArgs(t, []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", linked, "--lineage", lineage})
	if err := RunReview(args, &out); err == nil {
		t.Fatalf("linked worktree START of a foreign lineage succeeded:\n%s", out.String())
	}
	failure := decodeReviewIntegrationFailure(t, out.Bytes())
	validatePublishedReviewSchema(t, compileWholePublishedReviewSchema(t, "v2", "failure.schema.json"), out.Bytes())
	if failure.Code != "atomic_start_conflict" || failure.Phase != "pre_native" || failure.MutationOutcome != ReviewMutationNotStarted ||
		failure.AuthorityApplicability != string(rt.TargetApplicabilityCurrent) || !failure.RetrySafe ||
		failure.Replayability != rt.ReplayabilityNotReplayable || failure.NextAction != "correct_request" || failure.LineageID != lineage {
		t.Fatalf("unexpected conflict failure: %+v", failure)
	}
	if !strings.Contains(failure.Cause, "worktree_identity") {
		t.Fatalf("cause %q does not name worktree_identity", failure.Cause)
	}
	if after := readReviewStateBytes(t, repo, lineage); !bytes.Equal(after, before) {
		t.Fatal("refused START rewrote the existing authority")
	}
	if after, err := os.ReadFile(brokenPath); err != nil || !bytes.Equal(after, beforeBroken) {
		t.Fatalf("refused START touched an unrelated broken store: %v", err)
	}

	first := atomicStartV2(t, repo, "")
	second := atomicStartV2(t, linked, "")
	if first.Action != "created" || second.Action != "created" {
		t.Fatalf("derived START actions = %q, %q, want created", first.Action, second.Action)
	}
	if first.LineageID == second.LineageID || first.LineageID == lineage || second.LineageID == lineage {
		t.Fatalf("derived lineages collide: %q, %q, explicit %q", first.LineageID, second.LineageID, lineage)
	}
	if first.TargetIdentity != second.TargetIdentity {
		t.Fatalf("derived identities differ: %q vs %q", first.TargetIdentity, second.TargetIdentity)
	}

	_, firstRecord := loadReviewLineage(t, repo, first.LineageID)
	_, secondRecord := loadReviewLineage(t, linked, second.LineageID)
	firstBinding, secondBinding := firstRecord.State.InitialAtomicStart, secondRecord.State.InitialAtomicStart
	if firstBinding == nil || secondBinding == nil {
		t.Fatal("derived START recorded no atomic start binding")
	}
	if firstBinding.LineageID != first.LineageID || secondBinding.LineageID != second.LineageID {
		t.Fatalf("binding lineages %q, %q", firstBinding.LineageID, secondBinding.LineageID)
	}
	if firstBinding.TargetIdentity != secondBinding.TargetIdentity || !reflect.DeepEqual(firstBinding.Selector, secondBinding.Selector) {
		t.Fatalf("bindings disagree on target: %+v vs %+v", firstBinding, secondBinding)
	}
	if firstBinding.WorktreeIdentity == secondBinding.WorktreeIdentity {
		t.Fatalf("both worktrees share identity %q", firstBinding.WorktreeIdentity)
	}
}
