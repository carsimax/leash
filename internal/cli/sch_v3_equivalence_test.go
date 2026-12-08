package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	reviewschemasv3 "github.com/gentleman-programming/gentle-ai/v5/contracts/review-integration/v3/schemas"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// sch1EquivalenceRow pairs one v3 document with the live legacy document it
// replaces and with its conformance corpus. Each family unit registers its
// rows from its own sch_v3_equivalence_<unit>_test.go file, in a test named
// TestSchV3Equivalence<Unit> that calls sch1RunEquivalenceRows.
type sch1EquivalenceRow struct {
	legacyVersion string // "v1" or "v2"
	legacyFile    string // e.g. "status-v9.schema.json", optionally with "#/pointer"
	v3File        string // e.g. "status.schema.json", optionally with "#/pointer"
	corpus        string // folder under v3/conformance, e.g. "status"
}

// sch1RunEquivalenceRows runs sch1AssertEquivalent for every row as a subtest
// named after its corpus.
func sch1RunEquivalenceRows(t *testing.T, rows []sch1EquivalenceRow) {
	t.Helper()
	for _, row := range rows {
		t.Run(row.corpus, func(t *testing.T) {
			sch1AssertEquivalent(t, row.legacyVersion, row.legacyFile, row.v3File, row.corpus)
		})
	}
}

// sch1WireContractNote is the phrase every v3 description carries, so that
// nobody confuses document set v3 with wire contract lsh.review-integration/v3.
const sch1WireContractNote = "Schema set v3 for wire contract lsh.review-integration/v2"

// sch1OpenRootDocuments may leave the root open: common holds only $defs and
// transition holds only fragments.
var sch1OpenRootDocuments = map[string]bool{"common": true, "transition": true}

func TestSchV3DocumentHeaders(t *testing.T) {
	names := reviewschemasv3.Names()
	if len(names) == 0 {
		t.Fatal("schema set v3 embeds no documents")
	}
	for _, name := range names {
		text, ok := reviewschemasv3.Document(name)
		if !ok {
			t.Fatalf("Names lists %s but Document does not return it", name)
		}
		var header map[string]any
		if err := json.Unmarshal([]byte(text), &header); err != nil {
			t.Fatalf("decode v3 %s: %v", name, err)
		}
		if got := header["$schema"]; got != "https://json-schema.org/draft/2020-12/schema" {
			t.Errorf("v3 %s declares $schema %v, want draft 2020-12", name, got)
		}
		if want := reviewschemasv3.IDBase + name + ".schema.json"; header["$id"] != want {
			t.Errorf("v3 %s has $id %v, want %s", name, header["$id"], want)
		}
		if description, _ := header["description"].(string); !strings.Contains(description, sch1WireContractNote) {
			t.Errorf("v3 %s description does not say %q", name, sch1WireContractNote)
		}
		if closed, present := header["additionalProperties"]; !sch1OpenRootDocuments[name] && (!present || closed != false) {
			t.Errorf("v3 %s root does not close with additionalProperties: false", name)
		}
		sch1CompileV3(t, name+".schema.json")
	}
}

func TestSchV3EmbeddedSetMatchesDirectory(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join(sch1ContractRoot(t), "v3", "schemas", "*.schema.json"))
	if err != nil {
		t.Fatalf("list v3 documents: %v", err)
	}
	var onDisk []string
	for _, path := range paths {
		onDisk = append(onDisk, strings.TrimSuffix(filepath.Base(path), ".schema.json"))
	}
	sort.Strings(onDisk)
	if got := reviewschemasv3.Names(); !reflect.DeepEqual(got, onDisk) {
		t.Fatalf("Names() = %v, directory holds %v", got, onDisk)
	}
	for _, name := range onDisk {
		payload, err := os.ReadFile(filepath.Join(sch1ContractRoot(t), "v3", "schemas", name+".schema.json"))
		if err != nil {
			t.Fatalf("read v3 %s: %v", name, err)
		}
		if text, _ := reviewschemasv3.Document(name); text != string(payload) {
			t.Errorf("Document(%q) differs from the file on disk", name)
		}
	}
	for _, missing := range []string{"", "common.schema.json", "missing", "../schemas/common", "sub/common"} {
		if _, ok := reviewschemasv3.Document(missing); ok {
			t.Errorf("Document(%q) reported a document", missing)
		}
	}
}

// TestSchV3ConformanceCorpusLayout keeps every corpus folder in the two
// verdict folders, each with at least one instance, and named after a v3
// document.
func TestSchV3ConformanceCorpusLayout(t *testing.T) {
	entries, err := os.ReadDir(sch1ConformanceRoot(t))
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		t.Fatalf("list conformance root: %v", err)
	}
	known := map[string]bool{}
	for _, name := range reviewschemasv3.Names() {
		known[name] = true
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if !known[entry.Name()] {
			t.Errorf("conformance/%s names no v3 document", entry.Name())
		}
		sch1LoadCorpus(t, entry.Name())
	}
}

// TestSch1OracleCompilesLiveLegacyDocuments proves the oracle compiles every
// live legacy document the family units pair with v3, and returns a verdict
// for an instance that no closed document with a required schema label can
// accept.
func TestSch1OracleCompilesLiveLegacyDocuments(t *testing.T) {
	live := []struct{ version, file string }{
		{"v2", "failure.schema.json"},
		{"v2", "operation.schema.json"},
		{"v2", "gate-result.schema.json"},
		{"v1", "projection.schema.json"},
		{"v2", "repair.schema.json"},
		{"v1", "authority-repair-assessment.schema.json"},
		{"v2", "artifact-subject.schema.json"},
		{"v2", "admitted-result.schema.json"},
		{"v1", "result-artifact-v2.schema.json"},
		{"v2", "review-acknowledged.schema.json"},
		{"v2", "last-event-closure.schema.json"},
		{"v2", "start-v4.schema.json"},
		{"v1", "targeted-validation-request.schema.json"},
		{"v1", "correction-plan-request.schema.json"},
		{"v2", "status-v9.schema.json"},
		{"v2", "intended-untracked-selection.schema.json"},
		{"v2", "capabilities-v2.6.schema.json"},
		{"v2", "consent-v3.schema.json"},
		{"v2", "assess.schema.json"},
		{"v2", "capture-result-dry-run.schema.json"},
	}
	for _, document := range live {
		verdict := sch1CompileLegacy(t, document.version, document.file)
		if verdict("not an object") {
			t.Errorf("legacy %s/%s accepts a bare string", document.version, document.file)
		}
	}
}

// sch1CommonCase checks one common definition against a Go reference on a
// list of sample instances.
type sch1CommonCase struct {
	def     string
	samples []any
	want    func(any) bool
}

// sch1StringIn returns a reference that accepts exactly the listed strings.
func sch1StringIn(values ...string) func(any) bool {
	return func(instance any) bool {
		text, ok := instance.(string)
		if !ok {
			return false
		}
		for _, value := range values {
			if text == value {
				return true
			}
		}
		return false
	}
}

// sch1StringRef adapts a string predicate; non-strings are rejected.
func sch1StringRef(accept func(string) bool) func(any) bool {
	return func(instance any) bool {
		text, ok := instance.(string)
		return ok && accept(text)
	}
}

// sch1RelativePath is the Go reading of a repository-relative path: not
// empty, no leading slash, no line break, and no ".." segment.
func sch1RelativePath(value string) bool {
	if value == "" || strings.HasPrefix(value, "/") || strings.Contains(value, "\n") {
		return false
	}
	for _, segment := range strings.Split(value, "/") {
		if segment == ".." {
			return false
		}
	}
	return true
}

// sch1Location is the Go reading of path:line[-end] with lines from 1.
func sch1Location(value string) bool {
	colon := strings.LastIndex(value, ":")
	if colon < 1 || strings.Contains(value[:colon], "\n") {
		return false
	}
	start, end, ranged := strings.Cut(value[colon+1:], "-")
	positive := func(number string) bool {
		if number == "" || number[0] == '0' {
			return false
		}
		return strings.Trim(number, "0123456789") == ""
	}
	return positive(start) && (!ranged || positive(end))
}

func TestSch1CommonDefinitionsMatchGoValidators(t *testing.T) {
	digest := "sha256:" + strings.Repeat("0123456789abcdef", 4)
	lenses := []string{
		"risk", "resilience", "readability", "reliability",
		reviewtransaction.LensRisk, reviewtransaction.LensResilience,
		reviewtransaction.LensReadability, reviewtransaction.LensReliability,
	}
	codes := []reviewtransaction.RiskReasonCode{
		reviewtransaction.RiskReasonHotPath, reviewtransaction.RiskReasonServiceToken,
		reviewtransaction.RiskReasonShellSource, reviewtransaction.RiskReasonProcessBoundary,
		reviewtransaction.RiskReasonDangerousSink, reviewtransaction.RiskReasonProcessScanLimit,
		reviewtransaction.RiskReasonExecutableMode, reviewtransaction.RiskReasonLargeChange,
		reviewtransaction.RiskReasonNonExecutableOnly, reviewtransaction.RiskReasonConfigurationChange,
		reviewtransaction.RiskReasonExecutableChange, reviewtransaction.RiskReasonEmptyContent,
		reviewtransaction.RiskReasonAgentEscalation,
	}
	cases := []sch1CommonCase{
		{
			def: "sha256",
			samples: []any{digest, strings.ToUpper(digest), "sha256:" + strings.Repeat("A", 64), digest[:70],
				digest + "0", "sha1:" + digest[7:], digest[7:], "sha256:" + strings.Repeat("g", 64), "", 7},
			want: sch1StringRef(providerSHA256),
		},
		{
			def: "lineage_id",
			samples: []any{"a", "abc-123", "a-b-c", "-a", "a-", "a--b", "A", "a_b", "a b", "", "a.b",
				strings.Repeat("z", 128), nil},
			want: sch1StringRef(validReviewIntegrationLineage),
		},
		{
			def:     "lens",
			samples: []any{"risk", "review-risk", "Risk", " risk", "review-security", "", 0},
			want:    sch1StringIn(lenses...),
		},
		{
			def:     "lens_order",
			samples: []any{json.Number("0"), json.Number("3"), json.Number("-1"), json.Number("4"), json.Number("1.5"), "1"},
			want: func(instance any) bool {
				number, ok := instance.(json.Number)
				if !ok {
					return false
				}
				value, err := number.Int64()
				return err == nil && value >= 0 && value <= 3
			},
		},
		{
			def: "repo_path",
			samples: []any{"a", "a/b", "./a", ".", ".a", "..a", "a..", "a/../b", "..", "../a", "a/..", "a/../",
				"/a", "", "a\nb", "a//b", "a/", ".git/config", "a/.../b", 3},
			want: sch1StringRef(sch1RelativePath),
		},
		{
			def: "location",
			samples: []any{"a.go:1", "a.go:12-40", "dir/a b.go:9", "a:b.go:3", "a.go:0", "a.go:01", "a.go:1-0",
				"a.go:", ":1", "a.go", "a.go:1-", "a.go:1-2-3", "a\n.go:1", false},
			want: sch1StringRef(sch1Location),
		},
		{
			def: "proof_ref",
			samples: []any{"go test ./internal/cli", "N/A", "n/a", "  none ", "TODO", "tbd", "Pass", "PASSED",
				"success", "Placeholder", "", "   ", "\tna\n", "nap", "passing", "none yet", 1},
			want: sch1StringRef(reviewProviderConcreteEvidence),
		},
		{
			def:     "gate",
			samples: []any{"post-apply", "pre-commit", "pre-push", "pre-pr", "release", "pre_push", "PRE-PR", ""},
			want: sch1StringIn(string(reviewtransaction.GatePostApply), string(reviewtransaction.GatePreCommit),
				string(reviewtransaction.GatePrePush), string(reviewtransaction.GatePrePR), string(reviewtransaction.GateRelease)),
		},
		{
			def:     "projection_kind",
			samples: []any{"workspace", "staged", "index", "Workspace", ""},
			want:    sch1StringIn(string(reviewtransaction.ProjectionWorkspace), string(reviewtransaction.ProjectionStaged)),
		},
	}
	for _, code := range codes {
		cases = append(cases, sch1CommonCase{
			def:     "risk_reason",
			samples: []any{map[string]any{"code": string(code)}},
			want:    func(any) bool { return true },
		})
	}
	cases = append(cases, sch1CommonCase{
		def: "risk_reason",
		samples: []any{
			map[string]any{"code": "hot_path", "signal": "auth", "path": "internal/auth.go", "old_mode": "100644", "new_mode": "100755"},
			map[string]any{"code": "unknown_code"},
			map[string]any{"signal": "auth"},
			map[string]any{"code": "hot_path", "signal": "network"},
			map[string]any{"code": "hot_path", "path": "/abs"},
			map[string]any{"code": "hot_path", "old_mode": "644"},
			map[string]any{"code": "hot_path", "extra": true},
		},
		want: func(instance any) bool {
			object := instance.(map[string]any)
			return object["code"] == "hot_path" && len(object) == 5
		},
	})

	for _, c := range cases {
		schema := sch1CompileV3(t, "common.schema.json#/$defs/"+c.def)
		for _, sample := range c.samples {
			got := schema.Validate(sample) == nil
			if want := c.want(sample); got != want {
				t.Errorf("$defs/%s %s %#v; the Go reference %s it", c.def, sch1VerdictWord(got), sample, sch1VerdictWord(want))
			}
		}
	}
}
