package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// reviewCapabilitySHA256Pattern is the published $defs/sha256 shape.
var reviewCapabilitySHA256Pattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// assertNoUntrackedSelectionAuthority fails when repo holds any compact store.
func assertNoUntrackedSelectionAuthority(t *testing.T, repo string) {
	t.Helper()
	stores, err := reviewtransaction.DiscoverCompactStores(context.Background(), repo)
	if err != nil || len(stores) != 0 {
		t.Fatalf("incomplete untracked intent created authority: stores=%d err=%v", len(stores), err)
	}
}

// intendedUntrackedSelectArgs declares a select scope bound to digest with
// each path as one intended untracked flag.
func intendedUntrackedSelectArgs(digest string, paths ...string) []string {
	args := []string{"--untracked-scope=select", "--expected-untracked-inventory=" + digest}
	for _, path := range paths {
		args = append(args, "--intended-untracked="+path)
	}
	return args
}

// executePrintedReview runs a printed "lsh review start ..." command from
// inside repo and returns its output.
func executePrintedReview(t *testing.T, repo, command string) []byte {
	t.Helper()
	words, err := SplitPrintedCommandWords(command)
	if err == nil && (len(words) < 3 || words[0] != "lsh" || words[1] != "review" || words[2] != "start") {
		err = errors.New("not an lsh review start command")
	}
	if err != nil {
		t.Fatalf("printed START = %s: %v", command, err)
	}
	t.Chdir(repo)
	var out bytes.Buffer
	if err := RunReview(words[2:], &out); err != nil {
		t.Fatalf("execute printed START: %v\n%s", err, out.String())
	}
	return out.Bytes()
}

// k14ReplaySubmission builds the replay tokens of submission for repo, with
// every value placeholder replaced by answer.
func k14ReplaySubmission(submission *ReviewTransitionSubmission, repo string, answer []byte) []string {
	tokens := append([]string{submission.OperationToken, "--cwd", repo}, submission.ArgumentTokens...)
	for i, token := range tokens {
		tokens[i] = strings.ReplaceAll(token, reviewSubmissionValuePlaceholder, string(answer))
	}
	return tokens
}

// k14MarshalJSON marshals value or fails the test.
func k14MarshalJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal %T: %v", value, err)
	}
	return data
}

// k14WriteSelectionWorkspace lays out two chosen docs with commas, the
// unrelated credential file, an ignored file and a tracked doc.
func k14WriteSelectionWorkspace(t *testing.T, repo string) {
	t.Helper()
	writeUndeclaredWorkspaceFile(t, repo, "docs/chosen, file.md", "# Chosen\n", 0o644)
	writeUndeclaredWorkspaceFile(t, repo, "docs/second file,with comma.md", "# Second\n", 0o644)
	writeUndeclaredWorkspaceFile(t, repo, unrelatedCredentialPath, unrelatedCredentialContents, 0o600)
	writeUndeclaredWorkspaceFile(t, repo, "ignored.txt", "ignored\n", 0o644)
	writeUndeclaredWorkspaceFile(t, repo, ".gitignore", "ignored.txt\n", 0o644)
	writeReviewStartCandidate(t, repo, "docs/tracked.md", "# Tracked\n", 0o644)
}

// k14CandidateDigest writes untracked candidate.txt and returns the
// published inventory digest.
func k14CandidateDigest(t *testing.T, repo string) string {
	t.Helper()
	writeUndeclaredWorkspaceFile(t, repo, "candidate.txt", "candidate\n", 0o644)
	digest, _ := intendedUntrackedSelection(t, intendedUntrackedStatus(t, repo))
	return digest
}

func TestIntendedUntrackedPreflightRequiresExplicitIntentBeforeAuthority(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeUndeclaredWorkspaceFile(t, repo, "candidate, with space.txt", "candidate\n", 0o644)
	writeUndeclaredWorkspaceFile(t, repo, unrelatedCredentialPath, unrelatedCredentialContents, 0o600)

	digest, inventory := intendedUntrackedSelection(t, intendedUntrackedStatus(t, repo))
	if !containsString(inventory, "candidate, with space.txt") || !containsString(inventory, "unrelated-credentials.env") {
		t.Fatalf("inventory = %q", inventory)
	}
	if strings.Contains(strings.Join(inventory, "\n"), "synthetic-placeholder-value-0000") {
		t.Fatalf("inventory leaked file bytes: %q", inventory)
	}

	var out bytes.Buffer
	err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "missing-intent"}, &out)
	if err == nil || !strings.Contains(err.Error(), "--untracked-scope=exclude") || !strings.Contains(err.Error(), digest) {
		t.Fatalf("START without intent = %v\n%s", err, out.String())
	}
	assertNoUntrackedSelectionAuthority(t, repo)

	out.Reset()
	err = RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "exclude-untracked-only", "--untracked-scope=exclude", "--expected-untracked-inventory=" + digest}, &out)
	if err == nil || !strings.Contains(err.Error(), reviewStartEmptyCandidateHint) {
		t.Fatalf("START excluding the only candidate = %v\n%s", err, out.String())
	}
	assertNoUntrackedSelectionAuthority(t, repo)
}

func TestNegotiatedStatusUnbornUntrackedRequiresSelectionBeforeSnapshot(t *testing.T) {
	reviewModeHome(t)
	repo := initUnbornReviewCLIRepo(t)
	var mode bytes.Buffer
	if err := RunReviewMode([]string{"enable", "--cwd", repo, "--scope", "global"}, &mode); err != nil {
		t.Fatalf("enable review mode: %v\n%s", err, mode.String())
	}
	writeUndeclaredWorkspaceFile(t, repo, "scripts/unborn-candidate.sh", "#!/bin/sh\necho candidate\n", 0o755)

	var out bytes.Buffer
	if err := RunReview([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--agent", "claude-code", "--next-transition"}, &out); err != nil {
		t.Fatalf("unborn STATUS: %v\n%s", err, out.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	digest, inventory := intendedUntrackedSelection(t, status)
	if digest == "" || !reflect.DeepEqual(inventory, []string{"scripts/unborn-candidate.sh"}) {
		t.Fatalf("unborn selection = %q %q", digest, inventory)
	}
	if status.Authority != nil {
		t.Fatalf("unborn STATUS reported authority %#v", status.Authority)
	}
	assertNoUntrackedSelectionAuthority(t, repo)
}

func TestIntendedUntrackedSelectionSubmissionNamesMissingFields(t *testing.T) {
	reviewEnabledHome(t)
	binary := buildReviewProbeBinary(t)
	repo := initReviewCLIRepo(t)
	writeUndeclaredWorkspaceFile(t, repo, "docs/chosen, file.md", "# Chosen\n", 0o644)
	writeReviewStartCandidate(t, repo, "docs/tracked.md", "# Tracked\n", 0o644)
	path := "docs/chosen, file.md"

	t.Run("schema", func(t *testing.T) {
		stdout, stderr, exit := invokeReviewProbe(t, binary, repo, "schema", "intended-untracked-selection")
		if exit != 0 || stderr != "" {
			t.Fatalf("schema probe exit=%d stderr=%q", exit, stderr)
		}
		var got map[string]any
		decodeStrictReviewJSON(t, stdout, &got)
		want := readReviewV2SchemaDocument(t, reviewV2SchemaDirectory(t), "intended-untracked-selection.schema.json")
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("printed schema differs from the published one\n%s", stdout)
		}
	})

	preflight := []string{"status", "--contract=" + ReviewIntegrationContractV2, "--next-transition=true", "--agent=claude-code"}
	before, stderr, exit := invokeReviewProbe(t, binary, repo, preflight...)
	if exit != 0 || stderr != "" {
		t.Fatalf("preflight exit=%d stderr=%q", exit, stderr)
	}
	var offer ReviewTargetStatusResult
	decodeStrictReviewJSON(t, before, &offer)
	digest, eligible := intendedUntrackedSelection(t, offer)
	if offer.Action != reviewtransaction.TargetStatusActionStart ||
		offer.NextTransition.ReasonCode != "intended_untracked_selection_required" ||
		offer.Authority != nil ||
		!reflect.DeepEqual(eligible, []string{path}) {
		t.Fatalf("preflight offer = %#v eligible=%q", offer, eligible)
	}
	submission := offer.NextTransition.Collect.Inputs[0].Submission
	if submission == nil || submission.Value == nil || submission.OperationToken != "status" {
		t.Fatalf("preflight submission = %#v", submission)
	}

	replay := func(t *testing.T, answer []byte) []string {
		t.Helper()
		args := append([]string{submission.OperationToken}, submission.ArgumentTokens...)
		index := 1 + submission.Value.SubstitutionLocation
		if index >= len(args) || args[index] != "--intended-untracked-selection={{value}}" {
			t.Fatalf("invalid substitution: %#v", submission)
		}
		args[index] = strings.Replace(args[index], reviewSubmissionValuePlaceholder, string(answer), 1)
		return args
	}
	refused := func(t *testing.T, cause string, args ...string) {
		t.Helper()
		stdout, stderr, exit := invokeReviewProbe(t, binary, repo, args...)
		var failure ReviewIntegrationFailure
		decodeStrictReviewJSON(t, stdout, &failure)
		if exit != 1 ||
			stderr != "Error: The negotiated review request is invalid. [invalid_request]\n" ||
			failure.Code != "invalid_request" ||
			failure.Phase != "preflight" ||
			failure.MutationOutcome != ReviewMutationNotStarted ||
			failure.Cause != cause {
			t.Errorf("refusal exit=%d stderr=%q failure=%#v; want cause %q", exit, stderr, failure, cause)
		}
	}
	preflightUnchanged := func(t *testing.T) {
		t.Helper()
		again, stderr, exit := invokeReviewProbe(t, binary, repo, preflight...)
		if exit != 0 || stderr != "" || !bytes.Equal(again, before) {
			t.Errorf("preflight changed: exit=%d stderr=%q\nbefore:\n%s\nafter:\n%s", exit, stderr, before, again)
		}
	}
	const missing = "--intended-untracked-selection requires non-empty JSON fields: "
	const hint = "; see 'lsh review schema intended-untracked-selection'"

	for _, row := range []struct {
		name, scope, inventory, field string
	}{
		{"empty-scope", "", digest, "untracked_scope"},
		{"empty-inventory", "exclude", "", "expected_untracked_inventory"},
	} {
		t.Run(row.name, func(t *testing.T) {
			answer := k14MarshalJSON(t, reviewIntendedUntrackedSelection{
				Schema: submission.Value.Schema, UntrackedScope: row.scope, ExpectedInventory: row.inventory, Intended: []string{},
			})
			refused(t, missing+row.field+hint, replay(t, answer)...)
			preflightUnchanged(t)
		})
	}

	for _, paths := range [][]string{{}, {path}} {
		mode := "select"
		if len(paths) == 0 {
			mode = "exclude"
		}
		t.Run(mode, func(t *testing.T) {
			raw := k14MarshalJSON(t, map[string]any{"schema": submission.Value.Schema, "intended_untracked": paths})
			pathsOnly := replay(t, raw)
			refused(t, missing+"untracked_scope, expected_untracked_inventory"+hint, pathsOnly...)
			refused(t, "--intended-untracked-selection is mutually exclusive with legacy untracked selection flags",
				append(append([]string{}, pathsOnly...), "--untracked-scope="+mode)...)

			full := k14MarshalJSON(t, reviewIntendedUntrackedSelection{
				Schema: submission.Value.Schema, UntrackedScope: mode, ExpectedInventory: digest, Intended: paths,
			})
			stdout, stderr, exit := invokeReviewProbe(t, binary, repo, replay(t, full)...)
			if exit != 0 || stderr != "" {
				t.Fatalf("full %s answer exit=%d stderr=%q\n%s", mode, exit, stderr, stdout)
			}
			var resolved ReviewTargetStatusResult
			decodeStrictReviewJSON(t, stdout, &resolved)
			if resolved.Authority != nil ||
				!reflect.DeepEqual(resolved.Projection.IntendedUntracked, paths) ||
				resolved.NextTransition == nil ||
				resolved.NextTransition.Kind != reviewNextTransitionExecute ||
				resolved.NextTransition.ReasonCode != "fresh_target_ready" ||
				resolved.NextTransition.Execute == nil ||
				resolved.NextTransition.Execute.Operation != "review.start" {
				t.Fatalf("resolved %s STATUS = %s", mode, stdout)
			}
			t.Logf("%s answer resolved to %s with intended %q", mode, resolved.NextTransition.ReasonCode, resolved.Projection.IntendedUntracked)

			if mode == "select" {
				stale := []byte(strings.Replace(string(full), digest, "sha256:"+strings.Repeat("0", 64), 1))
				cause := "untracked inventory changed; rerun `" + reviewIntendedUntrackedInventoryCommand + "` before selecting paths"
				refused(t, cause, replay(t, stale)...)
			}
			preflightUnchanged(t)
		})
	}
}

func TestIntendedUntrackedSelectionSubmissionExecutesSelectedStatusThenPrintedStart(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	k14WriteSelectionWorkspace(t, repo)

	status := intendedUntrackedStatus(t, repo, "--agent", "claude-code")
	next := status.NextTransition
	if next == nil || next.Kind != reviewNextTransitionCollect || next.Collect == nil || len(next.Collect.Inputs) != 1 {
		t.Fatalf("initial transition = %#v", next)
	}
	input := next.Collect.Inputs[0]
	if input.Name != "intended_untracked_selection" ||
		input.Schema != "lsh.review-intended-untracked-selection/v1" ||
		input.CaptureOperation != "external.select_intended_untracked" {
		t.Fatalf("initial input = %#v", input)
	}
	submission := input.Submission
	if submission == nil {
		t.Fatal("initial intended-untracked selection lacks its provider-owned selected-STATUS submission")
	}
	if submission.OperationToken != "status" || submission.Value == nil ||
		submission.Value.Schema != "lsh.review-intended-untracked-selection/v1" ||
		submission.Value.SubstitutionLocation != 4 ||
		len(submission.ArgumentTokens) < 3 || submission.ArgumentTokens[2] != "--agent=claude-code" {
		t.Fatalf("submission = %#v", submission)
	}
	arguments, err := reviewTransitionArgumentMap(input.Arguments)
	if err != nil {
		t.Fatalf("input arguments: %v", err)
	}

	answer := k14MarshalJSON(t, reviewIntendedUntrackedSelection{
		Schema:            "lsh.review-intended-untracked-selection/v1",
		UntrackedScope:    "select",
		ExpectedInventory: arguments["expected_untracked_inventory"],
		Intended:          []string{"docs/chosen, file.md"},
	})
	var out bytes.Buffer
	if err := RunReview(k14ReplaySubmission(submission, repo, answer), &out); err != nil {
		t.Fatalf("selected STATUS: %v\n%s", err, out.String())
	}
	var selected ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &selected)
	if selected.Schema != ReviewIntegrationStatusSchemaV9 || selected.NextTransition == nil ||
		selected.NextTransition.Execute == nil || selected.NextTransition.Execute.Operation != "review.start" {
		t.Fatalf("selected STATUS = %s", out.String())
	}

	started := decodeNegotiatedReviewStart(t, executePrintedReview(t, repo, selected.NextTransition.Execute.Command))
	if started.State != reviewtransaction.StateApproved || started.Action != "closed" {
		t.Fatalf("printed START = %#v", started)
	}
}

func TestIntendedUntrackedSelectionSubmissionKeepsBaseRefTarget(t *testing.T) {
	for _, row := range []struct {
		name, flag, token string
	}{
		{"committed-only base diff", "--committed-only", "--committed-only=true"},
		{"workspace overlay", "--workspace-overlay", "--workspace-overlay=true"},
	} {
		t.Run(row.name, func(t *testing.T) {
			reviewEnabledHome(t)
			repo := initReviewCLIRepo(t)
			baseRef := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
			writeReviewStartCandidate(t, repo, "docs/committed.md", "# Committed\n", 0o644)
			runReviewCLIGit(t, repo, "commit", "-qm", "add committed doc")
			writeUndeclaredWorkspaceFile(t, repo, "docs/chosen.md", "# Chosen\n", 0o644)

			target := []string{"--agent", "claude-code", "--base-ref", baseRef, row.flag}
			status := intendedUntrackedStatus(t, repo, target...)
			digest, inventory := intendedUntrackedSelection(t, status)
			if !reflect.DeepEqual(inventory, []string{"docs/chosen.md"}) {
				t.Fatalf("inventory = %q", inventory)
			}

			submission := status.NextTransition.Collect.Inputs[0].Submission
			if submission == nil {
				t.Fatal("base-ref selection has no submission")
			}
			tokens := submission.ArgumentTokens
			if len(tokens) < 4 {
				t.Fatalf("submission tokens = %q", tokens)
			}
			wantSelector := []string{"--base-ref=" + status.Projection.BaseTree, row.token}
			if got := tokens[3 : len(tokens)-1]; !reflect.DeepEqual(got, wantSelector) {
				t.Fatalf("submission selector = %q, want %q", got, wantSelector)
			}
			if err := submission.Validate(); err != nil {
				t.Fatalf("submission invalid: %v", err)
			}

			answer := k14MarshalJSON(t, reviewIntendedUntrackedSelection{
				Schema: reviewIntendedUntrackedSelectionSchema, UntrackedScope: "select", ExpectedInventory: digest, Intended: []string{"docs/chosen.md"},
			})
			var out bytes.Buffer
			if err := RunReview(k14ReplaySubmission(submission, repo, answer), &out); err != nil {
				t.Fatalf("submitted STATUS: %v\n%s", err, out.String())
			}
			var submitted ReviewTargetStatusResult
			decodeStrictReviewJSON(t, out.Bytes(), &submitted)

			direct := intendedUntrackedStatus(t, repo, append(append([]string{}, target...), intendedUntrackedSelectArgs(digest, "docs/chosen.md")...)...)
			if submitted.TargetIdentity != direct.TargetIdentity ||
				submitted.Projection.PathsDigest != direct.Projection.PathsDigest ||
				submitted.Projection.BaseTree != direct.Projection.BaseTree {
				t.Fatalf("submitted target differs from direct target:\nsubmitted=%#v\ndirect=%#v", submitted.Projection, direct.Projection)
			}
			if want := []string{"docs/chosen.md", "docs/committed.md"}; !reflect.DeepEqual(submitted.Projection.Paths, want) {
				t.Fatalf("submitted paths = %q, want %q", submitted.Projection.Paths, want)
			}
		})
	}
}

func TestIntendedUntrackedSelectionUsesCanonicalPathsAndPrintedStart(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	k14WriteSelectionWorkspace(t, repo)

	digest, inventory := intendedUntrackedSelection(t, intendedUntrackedStatus(t, repo))
	if containsString(inventory, "ignored.txt") || !containsString(inventory, "unrelated-credentials.env") {
		t.Fatalf("inventory = %q", inventory)
	}

	sensitive := intendedUntrackedStatus(t, repo, intendedUntrackedSelectArgs(digest, "unrelated-credentials.env")...)
	if !containsString(sensitive.Projection.Paths, "unrelated-credentials.env") ||
		!containsString(sensitive.Projection.IntendedUntracked, "unrelated-credentials.env") {
		t.Fatalf("sensitive selection projection = %#v", sensitive.Projection)
	}

	selected := intendedUntrackedStatus(t, repo, intendedUntrackedSelectArgs(digest, "docs/chosen, file.md", "docs/second file,with comma.md")...)
	wantPaths := []string{"docs/chosen, file.md", "docs/second file,with comma.md", "docs/tracked.md"}
	if !reflect.DeepEqual(selected.Projection.Paths, wantPaths) {
		t.Fatalf("selected paths = %q, want %q", selected.Projection.Paths, wantPaths)
	}
	next := selected.NextTransition
	if next == nil || next.Kind != reviewNextTransitionExecute || next.Execute == nil || next.Execute.Operation != "review.start" {
		t.Fatalf("selected transition = %#v", next)
	}
	if count := strings.Count(next.Execute.Command, "--intended-untracked="); count != 2 {
		t.Fatalf("printed START names %d intended paths: %s", count, next.Execute.Command)
	}

	started := decodeNegotiatedReviewStart(t, executePrintedReview(t, repo, next.Execute.Command))
	if started.State != reviewtransaction.StateApproved || started.Action != "closed" {
		t.Fatalf("printed START = %#v", started)
	}
}

func TestIntendedUntrackedInventoryChangesFailClosedBeforeAuthority(t *testing.T) {
	reviewEnabledHome(t)
	for _, row := range []struct {
		name   string
		remove bool
	}{
		{"addition", false},
		{"removal", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			repo := initReviewCLIRepo(t)
			digest := k14CandidateDigest(t, repo)
			if row.remove {
				if err := os.Remove(filepath.Join(repo, "candidate.txt")); err != nil {
					t.Fatalf("remove candidate: %v", err)
				}
			} else {
				writeUndeclaredWorkspaceFile(t, repo, "added-after-status.txt", "added\n", 0o644)
			}
			args := append([]string{"--cwd", repo, "--lineage", "stale-inventory-" + row.name}, intendedUntrackedSelectArgs(digest, "candidate.txt")...)
			var out bytes.Buffer
			err := RunReviewFacadeStart(args, &out)
			if err == nil || !strings.Contains(err.Error(), "untracked inventory changed") {
				t.Fatalf("START over a changed inventory = %v\n%s", err, out.String())
			}
			assertNoUntrackedSelectionAuthority(t, repo)
		})
	}
}

func TestIntendedUntrackedInvalidIntentNeverCreatesAuthority(t *testing.T) {
	reviewEnabledHome(t)
	for _, row := range []struct {
		name  string
		flags []string
	}{
		{"missing mode", []string{"--expected-untracked-inventory=<digest>"}},
		{"missing digest", []string{"--untracked-scope=exclude"}},
		{"exclude with selection", []string{"--untracked-scope=exclude", "--expected-untracked-inventory=<digest>", "--intended-untracked=candidate.txt"}},
		{"select without selection", []string{"--untracked-scope=select", "--expected-untracked-inventory=<digest>"}},
		{"duplicate selected path", []string{"--untracked-scope=select", "--expected-untracked-inventory=<digest>", "--intended-untracked=candidate.txt", "--intended-untracked=candidate.txt"}},
		{"nonmember path", []string{"--untracked-scope=select", "--expected-untracked-inventory=<digest>", "--intended-untracked=missing.txt"}},
		{"duplicate mode", []string{"--untracked-scope=exclude", "--untracked-scope=exclude", "--expected-untracked-inventory=<digest>"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			repo := initReviewCLIRepo(t)
			digest := k14CandidateDigest(t, repo)
			args := []string{"--cwd", repo, "--lineage", "invalid-intent"}
			for _, flag := range row.flags {
				args = append(args, strings.ReplaceAll(flag, "<digest>", digest))
			}
			var out bytes.Buffer
			if err := RunReviewFacadeStart(args, &out); err == nil {
				t.Fatalf("invalid intent started review\n%s", out.String())
			}
			assertNoUntrackedSelectionAuthority(t, repo)
		})
	}
}

func TestIntendedUntrackedSelectWithoutPathsNamesSelectedPathContinuation(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	digest := k14CandidateDigest(t, repo)

	var out bytes.Buffer
	err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "select-without-path", "--untracked-scope=select", "--expected-untracked-inventory=" + digest}, &out)
	if err == nil {
		t.Fatalf("select without paths started review\n%s", out.String())
	}
	message := err.Error()
	for _, want := range []string{"--untracked-scope=select", "--intended-untracked=<repo-relative-path>", "--expected-untracked-inventory=" + digest} {
		if !strings.Contains(message, want) {
			t.Fatalf("refusal lacks %q: %s", want, message)
		}
	}
	if strings.Contains(message, "--untracked-scope=exclude") {
		t.Fatalf("select refusal names the exclude continuation: %s", message)
	}
	assertNoUntrackedSelectionAuthority(t, repo)
}

func TestIntendedUntrackedConsentFollowUpPreservesSelectedScope(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeUndeclaredWorkspaceFile(t, repo, "scripts/deploy candidate.sh", "#!/bin/sh\necho deploy\n", 0o755)

	digest, _ := intendedUntrackedSelection(t, intendedUntrackedStatus(t, repo))
	status := intendedUntrackedStatus(t, repo, intendedUntrackedSelectArgs(digest, "scripts/deploy candidate.sh")...)
	if status.NextTransition == nil || status.NextTransition.Execute == nil {
		t.Fatalf("selected STATUS offers no START: %#v", status.NextTransition)
	}

	var question ReviewIntegrationConsentResult
	decodeStrictReviewJSON(t, executePrintedReview(t, repo, status.NextTransition.Execute.Command), &question)
	invocation := ""
	for _, choice := range question.Choices {
		if strings.Contains(choice.Invocation, "--consent granted") {
			invocation = choice.Invocation
			break
		}
	}
	if invocation == "" || !strings.Contains(invocation, "--intended-untracked") || !strings.Contains(invocation, "deploy candidate.sh") {
		t.Fatalf("granted invocation = %q", invocation)
	}

	started := decodeNegotiatedReviewStart(t, executePrintedReview(t, repo, invocation))
	if got := negotiatedStartTarget(started); got != status.TargetIdentity {
		t.Fatalf("granted START target = %q, want %q", got, status.TargetIdentity)
	}
}

func TestIntendedUntrackedRefusalsNameARunnableStatusInvocation(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	digest := k14CandidateDigest(t, repo)

	var out bytes.Buffer
	undeclared := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "runnable-inventory-undeclared"}, &out)
	writeUndeclaredWorkspaceFile(t, repo, "added-after-status.txt", "added\n", 0o644)
	out.Reset()
	stale := RunReviewFacadeStart(append([]string{"--cwd", repo, "--lineage", "runnable-inventory-stale"}, intendedUntrackedSelectArgs(digest, "candidate.txt")...), &out)

	recoveredDigests := map[string]string{}
	for name, err := range map[string]error{"undeclared selection": undeclared, "stale inventory": stale} {
		if err == nil || !strings.Contains(err.Error(), "--contract lsh.review-integration/v2") {
			t.Fatalf("%s refusal = %v", name, err)
		}
		message := err.Error()
		start := strings.Index(message, "`lsh review status")
		if start < 0 {
			t.Fatalf("%s refusal names no STATUS command: %s", name, message)
		}
		rest := message[start+1:]
		end := strings.Index(rest, "`")
		if end < 0 {
			t.Fatalf("%s refusal leaves its STATUS command open: %s", name, message)
		}
		words := strings.Fields(rest[:end])
		if len(words) < 3 {
			t.Fatalf("%s refusal STATUS command too short: %q", name, rest[:end])
		}
		tokens := words[2:]
		for i, token := range tokens {
			token = strings.ReplaceAll(token, "<repo>", repo)
			tokens[i] = strings.ReplaceAll(token, "<runtime>", "claude-code")
		}
		var status bytes.Buffer
		if err := RunReview(tokens, &status); err != nil {
			t.Fatalf("%s refusal names %q, which the parser refuses: %v\n%s", name, tokens, err, status.String())
		}
		var recovered ReviewTargetStatusResult
		decodeStrictReviewJSON(t, status.Bytes(), &recovered)
		if !reviewCapabilitySHA256Pattern.MatchString(recovered.EligibleUntrackedInventory) {
			t.Fatalf("%s recovered inventory = %q", name, recovered.EligibleUntrackedInventory)
		}
		recoveredDigests[name] = recovered.EligibleUntrackedInventory
	}
	assertNoUntrackedSelectionAuthority(t, repo)

	for name, recovered := range recoveredDigests {
		lineage := "runnable-inventory-" + strings.ReplaceAll(name, " ", "-") + "-retry"
		var retry bytes.Buffer
		if err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", lineage, "--untracked-scope=select", "--intended-untracked=candidate.txt", "--expected-untracked-inventory=" + recovered}, &retry); err != nil {
			t.Fatalf("%s retry: %v\n%s", name, err, retry.String())
		}
	}
}

func TestEligibleUntrackedInventoryPublishedUnconditionally(t *testing.T) {
	for _, row := range []struct {
		name   string
		status func(t *testing.T) (string, ReviewTargetStatusResult)
	}{
		{"undeclared", func(t *testing.T) (string, ReviewTargetStatusResult) {
			reviewEnabledHome(t)
			repo := initReviewCLIRepo(t)
			writeUndeclaredWorkspaceFile(t, repo, "candidate.txt", "candidate\n", 0o644)
			return repo, intendedUntrackedStatus(t, repo)
		}},
		{"declared_select", func(t *testing.T) (string, ReviewTargetStatusResult) {
			reviewEnabledHome(t)
			repo := initReviewCLIRepo(t)
			digest := k14CandidateDigest(t, repo)
			return repo, intendedUntrackedStatus(t, repo, intendedUntrackedSelectArgs(digest, "candidate.txt")...)
		}},
		{"declared_exclude", func(t *testing.T) (string, ReviewTargetStatusResult) {
			reviewEnabledHome(t)
			repo := initReviewCLIRepo(t)
			digest := k14CandidateDigest(t, repo)
			return repo, intendedUntrackedStatus(t, repo, "--untracked-scope=exclude", "--expected-untracked-inventory="+digest)
		}},
		{"review_disabled", func(t *testing.T) (string, ReviewTargetStatusResult) {
			reviewModeHome(t)
			repo := initReviewCLIRepo(t)
			_ = RunReviewMode([]string{"disable", "--cwd", repo}, &bytes.Buffer{})
			if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("changed\n"), 0o644); err != nil {
				t.Fatalf("write tracked.txt: %v", err)
			}
			writeUndeclaredWorkspaceFile(t, repo, "candidate.txt", "candidate\n", 0o644)
			status := intendedUntrackedStatus(t, repo)
			if status.NextTransition == nil || status.NextTransition.Kind != reviewNextTransitionStop || status.NextTransition.ReasonCode != "review_disabled" {
				t.Fatalf("disabled STATUS transition = %#v", status.NextTransition)
			}
			return repo, status
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			repo, status := row.status(t)
			_, want, err := reviewtransaction.SnapshotBuilder{Repo: repo}.IntendedUntrackedInventory(context.Background())
			if err != nil {
				t.Fatalf("independent inventory: %v", err)
			}
			if want == "" || status.EligibleUntrackedInventory != want {
				t.Fatalf("eligible_untracked_inventory = %q, want %q", status.EligibleUntrackedInventory, want)
			}
		})
	}
}

func TestStagedProjectionOmitsEligibleUntrackedInventoryKey(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc staged() {}\n", 0o644)
	runReviewCLIGit(t, repo, "add", "candidate.go")

	var out bytes.Buffer
	if err := RunReview([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition", "--projection", "staged"}, &out); err != nil {
		t.Fatalf("staged STATUS: %v\n%s", err, out.String())
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(out.Bytes(), &raw); err != nil {
		t.Fatalf("decode staged STATUS: %v\n%s", err, out.String())
	}
	if _, present := raw["eligible_untracked_inventory"]; present {
		t.Fatalf("staged STATUS publishes eligible_untracked_inventory:\n%s", out.String())
	}
}

func TestIntendedUntrackedSelectionPublishedSchemaMatchesDecoderRepresentation(t *testing.T) {
	inventory := "sha256:" + strings.Repeat("a", 64)
	envelope := func(entries string) []byte {
		return []byte(`{"schema":"lsh.review-intended-untracked-selection/v1","untracked_scope":"select","expected_untracked_inventory":"` +
			inventory + `","intended_untracked":` + entries + `}`)
	}
	objectEnvelope := envelope(`[{"path":"docs/chosen.md","status":"A","old_mode":"000000","new_mode":"100644","deleted":false,"type_changed":false,"mode_only":false,"intended_untracked":true}]`)
	schema := compileWholeNativeStatusSchema(t, "intended-untracked-selection.schema.json")

	t.Run("published schema accepts the decoder's string entries", func(t *testing.T) {
		validatePublishedReviewSchema(t, schema, envelope(`["docs/chosen.md"]`))
	})
	t.Run("published schema rejects the retired object entries", func(t *testing.T) {
		var instance any
		if err := json.Unmarshal(objectEnvelope, &instance); err != nil {
			t.Fatalf("decode object envelope: %v", err)
		}
		if err := schema.Validate(instance); err == nil {
			t.Fatal("published schema accepted object entries")
		}
	})
	t.Run("published schema rejects empty path entries", func(t *testing.T) {
		var instance any
		if err := json.Unmarshal(envelope(`[""]`), &instance); err != nil {
			t.Fatalf("decode empty-path envelope: %v", err)
		}
		if err := schema.Validate(instance); err == nil {
			t.Fatal("published schema accepted an empty path entry")
		}
	})
	t.Run("object representation is refused at preflight", func(t *testing.T) {
		reviewEnabledHome(t)
		repo := initReviewCLIRepo(t)
		writeUndeclaredWorkspaceFile(t, repo, "docs/chosen.md", "# Chosen\n", 0o644)
		writeReviewStartCandidate(t, repo, "docs/tracked.md", "# Tracked\n", 0o644)

		status := intendedUntrackedStatus(t, repo, "--agent", "claude-code")
		if status.NextTransition == nil || status.NextTransition.Collect == nil || len(status.NextTransition.Collect.Inputs) == 0 {
			t.Fatalf("STATUS offers no selection: %#v", status.NextTransition)
		}
		submission := status.NextTransition.Collect.Inputs[0].Submission
		if submission == nil || submission.Value == nil || submission.Value.Schema != reviewIntendedUntrackedSelectionSchema {
			t.Fatalf("selection submission = %#v", submission)
		}

		var out bytes.Buffer
		err := RunReview(k14ReplaySubmission(submission, repo, objectEnvelope), &out)
		if err == nil {
			t.Fatalf("object entries were accepted\n%s", out.String())
		}
		var typed *ReviewIntegrationFailureError
		if !errors.As(err, &typed) {
			t.Fatalf("refusal is %T, want *ReviewIntegrationFailureError: %v", err, err)
		}
		var failure ReviewIntegrationFailure
		decodeStrictReviewJSON(t, out.Bytes(), &failure)
		for _, got := range []ReviewIntegrationFailure{failure, typed.Failure} {
			if got.Schema != ReviewIntegrationFailureSchemaV2 ||
				got.Contract != ReviewIntegrationContractV2 ||
				got.Phase != "preflight" ||
				got.Code != "invalid_request" ||
				got.MutationOutcome != ReviewMutationNotStarted {
				t.Fatalf("object refusal = %#v", got)
			}
		}
		assertNoUntrackedSelectionAuthority(t, repo)
	})
}
