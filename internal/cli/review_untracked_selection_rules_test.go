package cli

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

func TestIntendedUntrackedSelectionSubmissionRejectsForeignSelector(t *testing.T) {
	schema := compileWholeNativeStatusSchema(t, "status-v9.schema.json#/$defs/intended_untracked_submission")
	tree := strings.Repeat("a", 40)
	for _, row := range []struct {
		name     string
		selector []string
		valid    bool
	}{
		{"workspace", []string{"--projection=workspace"}, true},
		{"committed-only base diff", []string{"--base-ref=" + tree, "--committed-only=true"}, true},
		{"workspace overlay", []string{"--base-ref=" + tree, "--workspace-overlay=true"}, true},
		{"bound workspace", []string{"--lineage=bound", "--projection=workspace"}, true},
		{"bound committed range", []string{"--lineage=bound", "--base-ref=" + tree, "--committed-only=true"}, true},
		{"bound workspace overlay", []string{"--lineage=bound", "--base-ref=" + tree, "--workspace-overlay=true"}, true},
		{"empty lineage", []string{"--lineage=", "--projection=workspace"}, false},
		{"invalid lineage", []string{"--lineage=not--canonical", "--projection=workspace"}, false},
		{"lineage too long", []string{"--lineage=" + strings.Repeat("a", 129), "--projection=workspace"}, false},
		{"duplicate lineage", []string{"--lineage=bound", "--lineage=foreign", "--projection=workspace"}, false},
		{"misplaced lineage", []string{"--projection=workspace", "--lineage=bound"}, false},
		{"foreign cwd", []string{"--lineage=bound", "--cwd=/foreign", "--projection=workspace"}, false},
		{"extra token", []string{"--lineage=bound", "--base-ref=" + tree, "--committed-only=true", "--recovery-successor=foreign"}, false},
		{"staged projection", []string{"--projection=staged"}, false},
		{"symbolic base ref", []string{"--base-ref=HEAD", "--committed-only=true"}, false},
		{"base ref without scope", []string{"--base-ref=" + tree, "--projection=workspace"}, false},
		{"scope without base ref", []string{"--projection=workspace", "--committed-only=true"}, false},
		{"no selector", nil, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			tokens := []string{"--contract=" + ReviewIntegrationContractV2, "--next-transition=true", "--agent=claude-code"}
			tokens = append(tokens, row.selector...)
			tokens = append(tokens, "--intended-untracked-selection={{value}}")
			submission := ReviewTransitionSubmission{
				OperationToken: "status",
				ArgumentTokens: tokens,
				Value: &ReviewTransitionSubmissionValue{
					Slot:                 "intended_untracked_selection",
					Domain:               "schema_bound_json",
					Schema:               "lsh.review-intended-untracked-selection/v1",
					SubstitutionLocation: len(tokens) - 1,
				},
			}
			if err := submission.Validate(); (err == nil) != row.valid {
				t.Errorf("Validate() = %v, want valid=%v", err, row.valid)
			}
			payload, err := json.Marshal(submission)
			if err != nil {
				t.Fatalf("marshal submission: %v", err)
			}
			var instance any
			decodeStrictReviewJSON(t, payload, &instance)
			if err := schema.Validate(instance); (err == nil) != row.valid {
				t.Errorf("schema.Validate() = %v, want valid=%v", err, row.valid)
			}
		})
	}
}

func TestConsentFollowUpPrintedPathFlagsRoundTripWindowsNativePaths(t *testing.T) {
	for _, row := range []struct {
		name, cwd, policy, trace string
	}{
		{"cwd", `C:\Users\reviewer\gentle ai`, "", ""},
		{"policy", "/repo", `C:\Users\reviewer\policy files\review policy.json`, ""},
		{"trace", "/repo", "", `C:\Users\reviewer\traces\operation trace.json`},
	} {
		t.Run(row.name, func(t *testing.T) {
			command := reviewConsentFollowUpBase(row.cwd, "sha256:target", "", reviewtransaction.ProjectionWorkspace,
				"windows-path-roundtrip", "", row.policy, "reliability", row.trace, false, false,
				ReviewIntegrationContractV2, "", "", reviewIntendedUntrackedScope{})
			words, err := SplitPrintedCommandWords(command)
			if err != nil {
				t.Fatalf("split %q: %v", command, err)
			}
			want := []string{"lsh", "review", "start", "--contract", ReviewIntegrationContractV2, "--cwd", row.cwd,
				"--target", "sha256:target", "--projection", "workspace", "--lineage", "windows-path-roundtrip"}
			if row.policy != "" {
				want = append(want, "--policy", row.policy)
			}
			if row.trace != "" {
				want = append(want, "--trace", row.trace)
			}
			if !reflect.DeepEqual(words, want) {
				t.Fatalf("words = %q\nwant  %q\ncommand: %s", words, want, command)
			}
		})
	}
}
