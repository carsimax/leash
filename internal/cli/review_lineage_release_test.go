package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

const (
	k19AbandonLineage = "abandon-accidental"
	k19AbandonActor   = "maintainer@example.com"
	k19AbandonReason  = "operator_disposition"
	// k19AbandonBindingLines is how many trailing refusal lines form the
	// authorization template.
	k19AbandonBindingLines = 8
)

// k19PristineInvalidatedLineage persists an invalidated, never-reviewed
// lineage over an accidental file that is gone again afterwards.
func k19PristineInvalidatedLineage(t *testing.T, repo string) (revision, snapshotIdentity string) {
	t.Helper()
	ctx := context.Background()
	accidental := filepath.Join(repo, "docs", "accidental.md")
	if err := os.MkdirAll(filepath.Dir(accidental), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(accidental, []byte("accidental\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	builder := reviewtransaction.SnapshotBuilder{Repo: repo}
	snapshot, err := builder.Build(ctx, reviewtransaction.Target{
		Kind:              reviewtransaction.TargetCurrentChanges,
		IntendedUntracked: []string{"docs/accidental.md"},
	})
	if err != nil {
		t.Fatal(err)
	}
	risk, lines, err := builder.ClassifySnapshotRisk(ctx, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	compact, err := reviewtransaction.NewCompactState(reviewtransaction.Start{
		LineageID:            k19AbandonLineage,
		Mode:                 reviewtransaction.ModeOrdinaryBounded,
		Generation:           1,
		Snapshot:             snapshot,
		PolicyHash:           "sha256:" + strings.Repeat("ab", 32),
		RiskLevel:            risk,
		SelectedLenses:       []string{},
		OriginalChangedLines: &lines,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := compact.Invalidate("accidental empty lineage"); err != nil {
		t.Fatal(err)
	}
	revision = writeReconcileCLIRecord(t, repo, compact)
	if err := os.Remove(accidental); err != nil {
		t.Fatal(err)
	}
	return revision, compact.InitialSnapshot.Identity
}

func k19AbandonArgs(repo, revision, authorization string) []string {
	return []string{
		"abandon", "--cwd", repo,
		"--lineage", k19AbandonLineage,
		"--expected-revision", revision,
		"--reason", k19AbandonReason,
		"--actor", k19AbandonActor,
		"--maintainer-authorization", authorization,
	}
}

func k19AbandonBinding(t *testing.T, repo, revision, snapshotIdentity string) string {
	t.Helper()
	return abandonBindingFromInventory(t, repo, k19AbandonLineage, revision, snapshotIdentity, k19AbandonActor, k19AbandonReason)
}

func TestReviewAbandonQuarantinesTerminalInvalidatedLineageOnlyWithBinding(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	revision, identity := k19PristineInvalidatedLineage(t, repo)
	statePath := filepath.Join(reviewCLIAuthorityRoot(t, repo), "v2", k19AbandonLineage, "review-state.json")
	payload := readReviewOperationFile(t, statePath)

	var refused bytes.Buffer
	err := RunReview(k19AbandonArgs(repo, revision, k19AbandonBinding(t, repo, identity, revision)), &refused)
	if err == nil || !strings.Contains(err.Error(), "exact maintainer authorization binding") || refused.Len() != 0 {
		t.Fatalf("review abandon with a wrong binding = %v, stdout %s", err, refused.String())
	}
	if current := readReviewOperationFile(t, statePath); !bytes.Equal(current, payload) {
		t.Fatalf("refused abandon mutated authority: %s", current)
	}

	var out bytes.Buffer
	if err := RunReview(k19AbandonArgs(repo, revision, k19AbandonBinding(t, repo, revision, identity)), &out); err != nil {
		t.Fatalf("review abandon terminal invalidated with the exact binding: %v", err)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(out.Bytes(), &keys); err != nil {
		t.Fatal(err)
	}
	_, hasOperation := keys["operation"]
	_, hasRecord := keys["record"]
	if len(keys) != 2 || !hasOperation || !hasRecord {
		t.Fatalf("abandon JSON keys = %v, want exactly operation and record", keys)
	}
	if _, err := os.Stat(statePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("abandoned entry still present: %v", err)
	}
}

func TestReviewAbandonRequiresFlagsAndExactBinding(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	revision, identity := pristineReviewingCLIFixture(t, repo)
	statePath := filepath.Join(reviewCLIAuthorityRoot(t, repo), "v2", "abandon-stale-reviewing", "review-state.json")
	payload := readReviewOperationFile(t, statePath)

	var out bytes.Buffer
	err := RunReview([]string{"abandon", "--cwd", repo, "--lineage", "abandon-stale-reviewing"}, &out)
	if err == nil || !strings.Contains(err.Error(), "requires") {
		t.Fatalf("incomplete abandon flags error = %v", err)
	}
	out.Reset()
	err = RunReview(staleReviewingAbandonArgs(repo, revision, staleReviewingAbandonBinding(t, repo, identity, revision)), &out)
	if err == nil || !strings.Contains(err.Error(), "exact maintainer authorization binding") {
		t.Fatalf("inexact abandon binding error = %v", err)
	}
	if current := readReviewOperationFile(t, statePath); !bytes.Equal(current, payload) {
		t.Fatalf("refused abandon mutated the entry: %s", current)
	}
}

func TestReviewHelpListsAbandon(t *testing.T) {
	var out bytes.Buffer
	if err := RunReview([]string{"abandon", "--help"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Accepts every state") || !strings.Contains(out.String(), "authorization binding") {
		t.Fatalf("review abandon help does not describe the widened coverage and the binding: %s", out.String())
	}
}

func TestReviewAbandonSimpleLineageRecordMatchesBaselineKeys(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	revision, identity := k19PristineInvalidatedLineage(t, repo)

	var out bytes.Buffer
	if err := RunReview(k19AbandonArgs(repo, revision, k19AbandonBinding(t, repo, revision, identity)), &out); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Record struct {
			Abandonment map[string]json.RawMessage
		}
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	baseline := map[string]bool{"schema": true, "lineage_id": true, "revision": true, "snapshot_identity": true, "discarded_work": true}
	for key := range result.Record.Abandonment {
		if !baseline[key] {
			t.Fatalf("simple-lineage abandonment record gained key %s: %s", key, out.String())
		}
	}
}

// k19LookupStringPath follows a dotted field path through decoded JSON and
// returns the string found there.
func k19LookupStringPath(entry map[string]any, path string) (string, bool) {
	var current any = entry
	for _, field := range strings.Split(path, ".") {
		object, ok := current.(map[string]any)
		if !ok {
			return "", false
		}
		current, ok = object[field]
		if !ok {
			return "", false
		}
	}
	value, ok := current.(string)
	return value, ok
}

func TestReviewAbandonRefusalTerminatesInASuccessfulAbandon(t *testing.T) {
	reviewEnabledHome(t)
	repo, _, _, expectedCaptured, _ := partiallyCapturedReview(t)
	const actor, reason = "maintainer", "operator_disposition"

	var refusalOut bytes.Buffer
	refusal := RunReview([]string{"abandon", "--cwd", repo}, &refusalOut)
	if refusal == nil {
		t.Fatalf("review abandon without inputs succeeded: %s", refusalOut.String())
	}
	message := refusal.Error()
	lines := strings.Split(message, "\n")

	// 1. The refusal names exactly one runnable command; run it as printed.
	var named []string
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "lsh review ") {
			named = append(named, strings.TrimSpace(line))
		}
	}
	if len(named) != 1 {
		t.Fatalf("refusal names %d runnable commands, want exactly one:\n%s", len(named), message)
	}
	var lookup bytes.Buffer
	if err := RunReview(strings.Fields(named[0])[2:], &lookup); err != nil {
		t.Fatalf("the command the refusal named does not run as printed (%s): %v", named[0], err)
	}
	var document map[string]any
	if err := json.Unmarshal(lookup.Bytes(), &document); err != nil {
		t.Fatalf("the command the refusal named emitted no JSON object: %v\n%s", err, lookup.String())
	}

	// 2. Every value comes from the named command's JSON.
	entries, _ := document["entries"].([]any)
	if len(entries) != 1 {
		t.Fatalf("named command reported %d authority entries, want exactly one", len(entries))
	}
	entry, _ := entries[0].(map[string]any)
	values := map[string]string{}
	for field, value := range entry {
		if text, ok := value.(string); ok {
			values["entries[]."+field] = text
		}
	}
	discarded, _ := entry["discarded_work"].(map[string]any)
	captured, _ := discarded["captured_lens_results"].([]any)
	if len(captured) == 0 {
		t.Fatal("refusal fixture did not expose captured lens results")
	}
	capturedNames := make([]string, 0, len(captured))
	for _, item := range captured {
		capturedNames = append(capturedNames, fmt.Sprint(item))
	}
	joined := strings.Join(capturedNames, ",")
	expected := make([]string, 0, len(expectedCaptured))
	for i, lens := range expectedCaptured {
		expected = append(expected, fmt.Sprintf("%02d-%s", i, lens))
	}
	if want := strings.Join(expected, ","); joined != want {
		t.Fatalf("discarded captured_lens_results = %s, want %s", joined, want)
	}
	if present, ok := discarded["findings_present"].(bool); !ok || present {
		t.Fatalf("discarded findings_present = %v, want false", discarded["findings_present"])
	}
	values[`entries[].discarded_work.captured_lens_results comma-joined with "," in listed order`] = joined
	values["entries[].discarded_work.findings_present"] = "false"

	for _, line := range lines {
		flag, path, found := strings.Cut(strings.TrimSpace(line), " = entries[].")
		if !found || !strings.HasPrefix(flag, "--") {
			continue
		}
		value, ok := k19LookupStringPath(entry, path)
		if !ok || value == "" {
			t.Fatalf("refusal points %s at entries[].%s, which the named command does not publish", flag, path)
		}
		values[flag] = value
	}
	for _, flag := range []string{"--lineage", "--expected-revision"} {
		if _, ok := values[flag]; !ok {
			t.Fatalf("refusal never says where to read %s:\n%s", flag, message)
		}
	}

	// 3. The operator's own inputs.
	values["--actor"] = actor
	values["--reason"] = reason

	// 4. The authorization is the message's trailing template, filled in.
	trimmed := strings.Split(strings.TrimRight(message, "\n"), "\n")
	if len(trimmed) < k19AbandonBindingLines {
		t.Fatalf("refusal is shorter than the binding it demands:\n%s", message)
	}
	template := trimmed[len(trimmed)-k19AbandonBindingLines:]
	filled := make([]string, 0, len(template))
	for _, line := range template {
		var built strings.Builder
		rest := line
		for {
			open := strings.IndexByte(rest, '<')
			if open < 0 {
				built.WriteString(rest)
				break
			}
			end := strings.IndexByte(rest[open:], '>')
			if end < 0 {
				t.Fatalf("binding template line %s carries an unterminated placeholder", line)
			}
			token := rest[open+1 : open+end]
			value, ok := values[token]
			if !ok {
				t.Fatalf("binding template placeholder %s is never sourced by the message:\n%s", token, message)
			}
			built.WriteString(rest[:open])
			built.WriteString(value)
			rest = rest[open+end+1:]
		}
		filled = append(filled, built.String())
	}
	authorization := strings.Join(filled, "\n")

	// 5. Following the recipe commits the abandon.
	var out bytes.Buffer
	if err := RunReview([]string{
		"abandon", "--cwd", repo,
		"--lineage", values["--lineage"],
		"--expected-revision", values["--expected-revision"],
		"--reason", reason, "--actor", actor,
		"--maintainer-authorization", authorization,
	}, &out); err != nil {
		t.Fatalf("the refusal's own recipe does not abandon: %v", err)
	}
	var result ReviewAbandonResult
	decodeStrictReviewJSON(t, out.Bytes(), &result)
	if result.Record.Status != "committed" {
		t.Fatalf("abandon record status = %s, want committed", result.Record.Status)
	}
	if result.Record.LineageID != values["--lineage"] {
		t.Fatalf("abandon record lineage = %s, want %s", result.Record.LineageID, values["--lineage"])
	}
}
