package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

const (
	reviewIntendedUntrackedSelectionSchema     = "lsh.review-intended-untracked-selection/v1"
	reviewIntendedUntrackedSelectionSchemaName = "intended-untracked-selection"

	// reviewBoundSelectionContractEnv opts a host into lineage-bound
	// untracked selection submissions.
	reviewBoundSelectionContractEnv = "LSH_BOUND_SELECTION_CONTRACT"
	reviewBoundSelectionContract    = "lsh.review-bound-selection/v1"

	// reviewIntendedUntrackedInventoryCommand is the one runnable STATUS
	// form that prints the canonical untracked inventory and its digest.
	reviewIntendedUntrackedInventoryCommand = "lsh review status --cwd <repo> --contract " + ReviewIntegrationContractV2 + " --agent <runtime> --next-transition"
)

// reviewIntendedUntrackedScope is the resolved untracked declaration of one
// candidate: the live inventory, the paths to include and the digest bound.
type reviewIntendedUntrackedScope struct {
	Inventory      []string
	Intended       []string
	Digest         string
	NeedsSelection bool
	Declared       bool
}

// reviewIntendedUntrackedSelection is the JSON form of one declaration.
type reviewIntendedUntrackedSelection struct {
	Schema            string   `json:"schema"`
	UntrackedScope    string   `json:"untracked_scope"`
	ExpectedInventory string   `json:"expected_untracked_inventory"`
	Intended          []string `json:"intended_untracked"`
}

// reviewRepeatedPathFlag collects every value of a repeatable path flag.
type reviewRepeatedPathFlag []string

func (paths *reviewRepeatedPathFlag) Set(value string) error {
	*paths = append(*paths, value)
	return nil
}

func (paths *reviewRepeatedPathFlag) String() string {
	if paths == nil {
		return ""
	}
	return strings.Join(*paths, "\n")
}

// reviewSingleValueFlag accepts exactly one value and remembers whether it
// was given at all, so an explicit empty value still counts.
type reviewSingleValueFlag struct {
	value string
	set   bool
}

func (single *reviewSingleValueFlag) Set(value string) error {
	if single.set {
		return errors.New("untracked scope flags may only be specified once; rerun lsh review start with one declaration")
	}
	single.value = value
	single.set = true
	return nil
}

func (single *reviewSingleValueFlag) String() string {
	if single == nil {
		return ""
	}
	return single.value
}

func reviewIntendedUntrackedDeclared(mode reviewSingleValueFlag, selected reviewRepeatedPathFlag, digest reviewSingleValueFlag) bool {
	return mode.set || len(selected) > 0 || digest.set
}

func decodeReviewIntendedUntrackedSelection(raw string) (reviewSingleValueFlag, reviewRepeatedPathFlag, reviewSingleValueFlag, error) {
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	var selection reviewIntendedUntrackedSelection
	if err := decoder.Decode(&selection); err != nil || !r3DecoderExhausted(decoder) ||
		selection.Schema != reviewIntendedUntrackedSelectionSchema || selection.Intended == nil {
		// refusal:by-design operator-knowledge: only the operator knows which untracked paths the selection should name
		return reviewSingleValueFlag{}, nil, reviewSingleValueFlag{}, errors.New("--intended-untracked-selection must be exact lsh.review-intended-untracked-selection/v1 JSON")
	}
	var missing []string
	if selection.UntrackedScope == "" {
		missing = append(missing, "untracked_scope")
	}
	if selection.ExpectedInventory == "" {
		missing = append(missing, "expected_untracked_inventory")
	}
	if len(missing) > 0 {
		return reviewSingleValueFlag{}, nil, reviewSingleValueFlag{}, fmt.Errorf("--intended-untracked-selection requires non-empty JSON fields: %s; see 'lsh review schema intended-untracked-selection'", strings.Join(missing, ", "))
	}
	return reviewSingleValueFlag{value: selection.UntrackedScope, set: true},
		reviewRepeatedPathFlag(selection.Intended),
		reviewSingleValueFlag{value: selection.ExpectedInventory, set: true},
		nil
}

// r3DecoderExhausted reports whether only whitespace follows the value the
// decoder has already read.
func r3DecoderExhausted(decoder *json.Decoder) bool {
	var extra json.RawMessage
	return errors.Is(decoder.Decode(&extra), io.EOF)
}

func intendedUntrackedDeclarationShape(mode reviewSingleValueFlag, selected reviewRepeatedPathFlag, expectedDigest reviewSingleValueFlag, digest, inventoryCommand, selectionCommand string) error {
	if !mode.set || !expectedDigest.set {
		// refusal:by-design operator-knowledge: the inventory and selection commands are supplied by the caller and name the rerun
		return fmt.Errorf("untracked selection requires --untracked-scope and --expected-untracked-inventory; run `%s` to obtain the canonical inventory, then rerun `%s`", inventoryCommand, selectionCommand)
	}
	switch {
	case mode.value == "exclude" && len(selected) > 0:
		// refusal:by-design operator-knowledge: only the operator knows whether the listed paths belong in the candidate
		return fmt.Errorf("--untracked-scope=exclude does not accept --intended-untracked; run `%s` to refresh the canonical inventory, then rerun `%s --untracked-scope=select`", inventoryCommand, selectionCommand)
	case mode.value == "select" && len(selected) == 0:
		// refusal:by-design operator-knowledge: only the operator knows which untracked paths to include
		return fmt.Errorf("--untracked-scope=select requires at least one --intended-untracked; run `%s` to refresh the canonical inventory, then rerun `%s --untracked-scope=select --intended-untracked=<repo-relative-path> --expected-untracked-inventory=%s`", inventoryCommand, selectionCommand, digest)
	case mode.value != "exclude" && mode.value != "select":
		// refusal:by-design operator-knowledge: only the operator knows whether untracked files are excluded or selected
		return fmt.Errorf("--untracked-scope must be exclude or select, got %q; run `%s` to obtain the canonical inventory, then rerun `%s`", mode.value, inventoryCommand, selectionCommand)
	}
	return nil
}

func intendedUntrackedScopeForTarget(ctx context.Context, builder reviewtransaction.SnapshotBuilder, mode reviewSingleValueFlag, selected reviewRepeatedPathFlag, expectedDigest reviewSingleValueFlag, inventoryCommand, selectionCommand string) (reviewIntendedUntrackedScope, error) {
	inventory, liveDigest, err := builder.IntendedUntrackedInventory(ctx)
	if err != nil {
		return reviewIntendedUntrackedScope{}, err
	}
	scope := reviewIntendedUntrackedScope{
		Inventory: inventory,
		Intended:  []string{},
		Digest:    liveDigest,
		Declared:  reviewIntendedUntrackedDeclared(mode, selected, expectedDigest),
	}
	if !scope.Declared {
		scope.NeedsSelection = len(inventory) > 0
		return scope, nil
	}
	if err := intendedUntrackedDeclarationShape(mode, selected, expectedDigest, liveDigest, inventoryCommand, selectionCommand); err != nil {
		return reviewIntendedUntrackedScope{}, err
	}
	intended, err := builder.ValidateIntendedUntrackedSelection(ctx, expectedDigest.value, selected)
	if err != nil {
		return reviewIntendedUntrackedScope{}, err
	}
	scope.Digest = expectedDigest.value
	scope.Intended = intended
	return scope, nil
}

func reviewIntendedUntrackedScopeForTarget(ctx context.Context, builder reviewtransaction.SnapshotBuilder, mode reviewSingleValueFlag, selected reviewRepeatedPathFlag, expectedDigest reviewSingleValueFlag) (reviewIntendedUntrackedScope, error) {
	return intendedUntrackedScopeForTarget(ctx, builder, mode, selected, expectedDigest, reviewIntendedUntrackedInventoryCommand, "lsh review start")
}

func intendedUntrackedSelectionRequired(scope reviewIntendedUntrackedScope, inventoryCommand, selectionCommand string) error {
	// refusal:by-design operator-knowledge: only the operator knows which untracked files belong in the candidate; the caller supplies the commands
	return fmt.Errorf("untracked files require an explicit declaration; run `%s` to obtain the canonical inventory, then rerun `%s` with --untracked-scope=exclude --expected-untracked-inventory=%s or --untracked-scope=select --intended-untracked=<repo-relative-path> --expected-untracked-inventory=%s", inventoryCommand, selectionCommand, scope.Digest, scope.Digest)
}

func reviewIntendedUntrackedSelectionRequired(scope reviewIntendedUntrackedScope) error {
	return intendedUntrackedSelectionRequired(scope, reviewIntendedUntrackedInventoryCommand, "lsh review start")
}

func reviewIntendedUntrackedCollection(status ReviewTargetStatusResult, scope reviewIntendedUntrackedScope, agent model.AgentID, requestedLineage string) ReviewNextTransition {
	eligible, _ := json.Marshal(scope.Inventory)
	arguments := append(reviewTargetArguments(status),
		ReviewTransitionArgument{Name: "eligible_paths_json", Value: string(eligible)},
		ReviewTransitionArgument{Name: "expected_untracked_inventory", Value: scope.Digest},
	)
	input := ReviewTransitionInput{
		Name:             "intended_untracked_selection",
		Schema:           reviewIntendedUntrackedSelectionSchema,
		CaptureOperation: "external.select_intended_untracked",
		Arguments:        arguments,
	}
	if agent != "" {
		tokens := []string{
			"--contract=" + ReviewIntegrationContractV2,
			"--next-transition=true",
			"--agent=" + string(agent),
		}
		if r3BoundSelectionLineage(status, requestedLineage) {
			tokens = append(tokens, "--lineage="+requestedLineage)
		}
		tokens = append(tokens, reviewIntendedUntrackedSelectorTokens(status.Projection.Kind, status.Projection.BaseTree)...)
		tokens = append(tokens, "--intended-untracked-selection="+reviewSubmissionValuePlaceholder)
		input.Submission = &ReviewTransitionSubmission{
			OperationToken: "status",
			ArgumentTokens: tokens,
			Value: &ReviewTransitionSubmissionValue{
				Slot:                 "intended_untracked_selection",
				Domain:               "schema_bound_json",
				Schema:               reviewIntendedUntrackedSelectionSchema,
				SubstitutionLocation: len(tokens) - 1,
			},
		}
	}
	return reviewCollectTransition("intended_untracked_selection_required", input)
}

// r3BoundSelectionLineage reports whether the selection submission may carry
// the requested lineage: a v9 status, its own authority lineage, and a host
// that opted into the bound-selection contract.
func r3BoundSelectionLineage(status ReviewTargetStatusResult, requestedLineage string) bool {
	return status.Schema == ReviewIntegrationStatusSchemaV9 && requestedLineage != "" &&
		status.Authority != nil && status.Authority.LineageID == requestedLineage &&
		os.Getenv(reviewBoundSelectionContractEnv) == reviewBoundSelectionContract
}

func reviewIntendedUntrackedSelectorTokens(kind reviewtransaction.TargetKind, baseTree string) []string {
	switch kind {
	case reviewtransaction.TargetBaseDiff:
		return []string{"--base-ref=" + baseTree, "--committed-only=true"}
	case reviewtransaction.TargetBaseWorkspaceOverlay:
		return []string{"--base-ref=" + baseTree, "--workspace-overlay=true"}
	}
	return []string{"--projection=workspace"}
}

func reviewUntrackedInventoryContainsSelection(inventory, selected []string) bool {
	if len(selected) == 0 || len(selected) > len(inventory) {
		return false
	}
	known := make(map[string]bool, len(inventory))
	for _, path := range inventory {
		known[path] = true
	}
	for _, path := range selected {
		if !known[path] {
			return false
		}
	}
	return true
}

func reviewStartIntendedUntrackedArguments(scope reviewIntendedUntrackedScope) []ReviewTransitionArgument {
	if !scope.Declared {
		return nil
	}
	mode := "exclude"
	if len(scope.Intended) > 0 {
		mode = "select"
	}
	arguments := []ReviewTransitionArgument{
		{Name: "untracked-scope", Value: mode},
		{Name: "expected-untracked-inventory", Value: scope.Digest},
	}
	for _, path := range scope.Intended {
		arguments = append(arguments, ReviewTransitionArgument{Name: "intended-untracked", Value: path})
	}
	return arguments
}
