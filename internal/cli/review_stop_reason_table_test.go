package cli

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
)

// reviewStopTransitionCallRegexp finds stop transitions built with a literal
// reason code; group 1 is the code. A code passed through a variable stays
// invisible on purpose.
var reviewStopTransitionCallRegexp = regexp.MustCompile(`reviewStopTransition\("([a-z_]+)"\)`)

// reviewLedgerContractAsset is the embedded ledger contract an orchestrator
// reads (internal/assets/skills/_shared/review-ledger-contract.md on disk).
const reviewLedgerContractAsset = "skills/_shared/review-ledger-contract.md"

const reviewStopReasonDocsHeading = "### Continue after a stop reason code"

var (
	reviewStopReasonNextHeading = regexp.MustCompile(`(?m)^#{1,6} `)
	reviewStopReasonTableRow    = regexp.MustCompile(`(?m)^\| ((?:\x60[a-z_]+\x60(?:, )?)+) \| (.+) \|$`)
	reviewStopReasonTableCode   = regexp.MustCompile(`\x60([a-z_]+)\x60`)
)

// reviewStopReasonDocsSection returns the text between the stop-reason heading
// and the next heading of any level.
func reviewStopReasonDocsSection(t *testing.T, docs string) string {
	t.Helper()
	start := strings.Index(docs, reviewStopReasonDocsHeading)
	if start < 0 {
		t.Fatalf("document is missing the %q heading", reviewStopReasonDocsHeading)
	}
	section := docs[start+len(reviewStopReasonDocsHeading):]
	if loc := reviewStopReasonNextHeading.FindStringIndex(section); loc != nil {
		section = section[:loc[0]]
	}
	return section
}

// reviewStopReasonDocsContinuations maps every code of the stop-reason table to
// its continuation cell.
func reviewStopReasonDocsContinuations(t *testing.T, section string) map[string]string {
	t.Helper()
	continuations := map[string]string{}
	for _, row := range reviewStopReasonTableRow.FindAllStringSubmatch(section, -1) {
		codes := reviewStopReasonTableCode.FindAllStringSubmatch(row[1], -1)
		if len(codes) == 0 {
			t.Fatalf("stop-reason table entry names no code: %q", row[0])
		}
		for _, code := range codes {
			if _, seen := continuations[code[1]]; seen {
				t.Fatalf("stop-reason table names code %q more than once", code[1])
			}
			continuations[code[1]] = row[2]
		}
	}
	return continuations
}

// reviewStopReasonSourceCodes returns the literal codes review_next_transition.go
// passes to reviewStopTransition.
func reviewStopReasonSourceCodes(t *testing.T) map[string]bool {
	t.Helper()
	source, err := os.ReadFile("review_next_transition.go")
	if err != nil {
		t.Fatal(err)
	}
	matches := reviewStopTransitionCallRegexp.FindAllStringSubmatch(string(source), -1)
	if len(matches) == 0 {
		t.Fatal("found no reviewStopTransition(\"...\") call sites in review_next_transition.go; the extraction regexp is stale")
	}
	codes := map[string]bool{}
	for _, match := range matches {
		codes[match[1]] = true
	}
	return codes
}

// reviewStopReasonCompleteDocuments returns both documents that print review
// commands, keyed by a label for failure messages.
func reviewStopReasonCompleteDocuments(t *testing.T) map[string]string {
	t.Helper()
	docs, err := os.ReadFile("../../docs/review-integration.md")
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"shipped asset (" + reviewLedgerContractAsset + ")": assets.MustRead(reviewLedgerContractAsset),
		"docs/review-integration.md":                        string(docs),
	}
}

func sortedReviewStopReasonLabels(documents map[string]string) []string {
	labels := make([]string, 0, len(documents))
	for label := range documents {
		labels = append(labels, label)
	}
	sort.Strings(labels)
	return labels
}

func sortedStopReasonCodes[V any](set map[string]V) []string {
	codes := make([]string, 0, len(set))
	for code := range set {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes
}

func TestEveryReviewStopReasonCodeHasADocsContinuation(t *testing.T) {
	codes := reviewStopReasonSourceCodes(t)
	docs, err := os.ReadFile("../../docs/review-integration.md")
	if err != nil {
		t.Fatal(err)
	}
	table := reviewStopReasonDocsContinuations(t, reviewStopReasonDocsSection(t, string(docs)))
	if len(table) == 0 {
		t.Fatal("found no codes in the \"Continue after a stop reason code\" table in docs/review-integration.md; the table heading or row shape moved")
	}
	for _, code := range sortedStopReasonCodes(codes) {
		if _, ok := table[code]; !ok {
			t.Errorf("reason code %q is emitted by review_next_transition.go but has no entry in the docs/review-integration.md stop-reason-code table", code)
		}
	}
	for _, code := range sortedStopReasonCodes(table) {
		if !codes[code] {
			t.Errorf("docs/review-integration.md documents reason code %q, which review_next_transition.go no longer emits", code)
		}
	}
}

func TestEveryReviewStopReasonCodeHasAShippedContinuation(t *testing.T) {
	asset := reviewLedgerContractAsset
	codes := reviewStopReasonSourceCodes(t)
	section := reviewStopReasonDocsSection(t, assets.MustRead(asset))
	table := reviewStopReasonDocsContinuations(t, section)
	if len(table) == 0 {
		t.Fatalf("found no codes in the %q table in the shipped %s asset; the contract never embeds the stop-reason continuation table an orchestrator can read", reviewStopReasonDocsHeading, asset)
	}
	for _, code := range sortedStopReasonCodes(codes) {
		if _, ok := table[code]; !ok {
			t.Errorf("reason code %q is emitted by review_next_transition.go but has no entry in the shipped %s stop-reason table", code, asset)
		}
	}
	for _, code := range sortedStopReasonCodes(table) {
		if !codes[code] {
			t.Errorf("shipped %s documents reason code %q, which review_next_transition.go no longer emits", asset, code)
		}
	}

	aliases := []struct{ alias, definition string }{
		{alias: "D", definition: "`D` means `lsh review mode disable --scope clone --cwd <B>`"},
		{alias: "S", definition: "`S` means re-query the exact captured target-root STATUS command with lineage and target."},
	}
	for _, alias := range aliases {
		if !strings.Contains(section, alias.definition) {
			t.Fatalf("shipped %s does not define grouped %s as its exact continuation", asset, alias.alias)
		}
	}

	runnable := regexp.MustCompile(`\x60lsh [a-z][a-z-]*|\x60--[a-z][a-z-]*`)
	for _, code := range sortedStopReasonCodes(table) {
		continuation := table[code]
		if strings.Contains(continuation, "`D`") || strings.Contains(continuation, "`S`") || runnable.MatchString(continuation) {
			continue
		}
		t.Errorf("shipped %s entry for %q names no runnable `lsh` command, no `--flag` to pass on the same invocation, and no D/S continuation alias, so this stop reads as a dead end", asset, code)
	}

	if continuation := table["review_disabled"]; !strings.Contains(continuation, "`lsh review mode enable --scope global`") {
		t.Errorf("shipped %s entry for review_disabled does not name the command that enables (`lsh review mode enable --scope global`): %q", asset, continuation)
	}
}

func TestReviewStopReasonDocsSectionStopsAtTheNextHeadingOfAnyLevel(t *testing.T) {
	document := "### Continue after a stop reason code\n" +
		"\n" +
		"section body\n" +
		"\n" +
		"| `real_code` | continuation |\n" +
		"\n" +
		"#### A deeper heading no exact \"## \" or \"### \" substring check ever matches\n" +
		"\n" +
		"| `leaked_code` | this row must never be captured |\n" +
		"\n" +
		"## A later top-level heading\n" +
		"\n" +
		"| `also_leaked_code` | this row must never be captured either |\n"
	section := reviewStopReasonDocsSection(t, document)
	if !strings.Contains(section, "real_code") {
		t.Fatalf("section lost its own real row: %q", section)
	}
	for _, leaked := range []string{"leaked_code", "also_leaked_code"} {
		if strings.Contains(section, leaked) {
			t.Fatalf("section swallowed content past the next heading (%q leaked): %q", leaked, section)
		}
	}
}

func TestNamedReviewStatusNextTransitionIsAlwaysComplete(t *testing.T) {
	invocations := regexp.MustCompile(`\x60lsh review status[^\x60]*--next-transition\x60`)
	boundAgent := regexp.MustCompile(`--agent [^ \x60]+`)
	documents := reviewStopReasonCompleteDocuments(t)
	for _, label := range sortedReviewStopReasonLabels(documents) {
		for _, invocation := range invocations.FindAllString(documents[label], -1) {
			if strings.Contains(invocation, "--contract lsh.review-integration/v2") && boundAgent.MatchString(invocation) {
				continue
			}
			t.Errorf("%s: %s is incomplete -- the real CLI refuses --next-transition without --contract lsh.review-integration/v2 and a bound --agent (verified by execution)", label, invocation)
		}
	}
}

func TestNamedReviewReopenResultsIsAlwaysComplete(t *testing.T) {
	invocations := regexp.MustCompile(`\x60lsh review reopen-results[^\x60]*\x60`)
	required := []string{"--cwd", "--lineage", "--expected-revision", "--target", "--reason", "--actor"}
	documents := reviewStopReasonCompleteDocuments(t)
	for _, label := range sortedReviewStopReasonLabels(documents) {
		for _, invocation := range invocations.FindAllString(documents[label], -1) {
			if invocation == "`lsh review reopen-results`" {
				continue
			}
			for _, flag := range required {
				if !strings.Contains(invocation, flag) {
					t.Errorf("%s: %s is missing required %s -- the real CLI refuses reopen-results without it (verified by execution)", label, invocation, flag)
				}
			}
		}
	}
}

func TestNamedReviewModeDisableIsAlwaysCloneScoped(t *testing.T) {
	invocations := regexp.MustCompile(`\x60lsh review mode disable[^\x60]*\x60`).FindAllString(assets.MustRead(reviewLedgerContractAsset), -1)
	if len(invocations) == 0 {
		t.Fatal("found no `lsh review mode disable` invocations in the shipped asset; the extraction is stale")
	}
	for _, invocation := range invocations {
		if strings.Contains(invocation, "--scope clone") && strings.Contains(invocation, "--cwd <B>") {
			continue
		}
		t.Errorf("shipped asset: %s defaults to global scope if run as printed (verified by execution: omitting --scope writes ~/.lsh/state.json machine-wide) -- name --scope clone --cwd <B> instead", invocation)
	}
}

func TestAuthorityFirstProcedureRowsMatchLineageAndStopBehavior(t *testing.T) {
	contract := assets.MustRead(reviewLedgerContractAsset)
	start := strings.Index(contract, "<!-- authority-first-terminal-procedure:start -->")
	end := strings.Index(contract, "<!-- authority-first-terminal-procedure:end -->")
	if start < 0 || end < start {
		t.Fatal("authority-first-terminal-procedure markers moved")
	}
	rows := map[string]string{}
	for _, line := range strings.Split(contract[start:end], "\n") {
		switch {
		case strings.HasPrefix(line, "| 02 |"):
			rows["02"] = line
		case strings.HasPrefix(line, "| 06 |"):
			rows["06"] = line
		}
	}
	row02, ok02 := rows["02"]
	row06, ok06 := rows["06"]
	if !ok02 || !ok06 {
		t.Fatalf("rows 02 and 06 not found: %v", rows)
	}
	if strings.Contains(row02, "One lineage per target") || !strings.Contains(row02, "lineage selection") {
		t.Fatalf("row 02 must not claim one lineage per target and must name the lineage selection: %s", row02)
	}
	if strings.Contains(row06, "no executable transition.") || !strings.Contains(row06, "continuation") {
		t.Fatalf("row 06 must not claim a stop has no continuation: %s", row06)
	}
}
