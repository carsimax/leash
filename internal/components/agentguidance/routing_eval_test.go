package agentguidance_test

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/skills"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// Deterministic skill-routing evaluation. It installs every skill leash puts
// under ~/.claude/skills (the embedded skills through the skills injector and
// the on-demand lsh-* skills through the user-global Claude delivery) into a
// temp home, reads each installed `description:`, and ranks realistic prompts
// against those descriptions with a lexical BM25 score. No model calls, no
// network.
//
// The design (positive prompts rank their skill in the top 3, negative prompts
// name their owner, near-duplicate descriptions are flagged, accuracy never
// falls) follows the Tier 2 routing evals of the MIT-licensed agent-skills
// project; the implementation here is written for leash.
//
// Regenerate the ratchet baseline (raises the floors, rewrites accepted pairs):
//
//	go test ./internal/components/agentguidance -run '^TestSkillRouting' -update

const (
	routingCasesDir     = "testdata/routing"
	routingBaselineFile = "testdata/routing/_baseline.json"
	routingTopK         = 3
	// similarityThreshold is the TF-IDF cosine at or above which two
	// descriptions are considered confusable and must be accepted in the baseline.
	similarityThreshold = 0.30
)

type routingCase struct {
	Skill    string            `json:"skill"`
	Positive []string          `json:"positive"`
	Negative []routingNegative `json:"negative"`
}

type routingNegative struct {
	Prompt string `json:"prompt"`
	Owner  string `json:"owner"`
}

type routingBaseline struct {
	PositiveAccuracy float64    `json:"positive_accuracy"`
	NegativeAccuracy float64    `json:"negative_accuracy"`
	AcceptedPairs    [][]string `json:"accepted_similar_pairs"`
}

// ---- lexical ranking ------------------------------------------------------

var routingStopwords = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`a an the and or but if of to in on at by for with from as is are was were be been
		it its this that these those i me my we our you your they them their he she not no do does did can could
		should would will just so than then there here when what which who how why into out up down over under
		about after before any all some each every more most other such only own same too very also via per
		use used using need needs want wants help please trigger`) {
		m[w] = true
	}
	return m
}()

// routingTokens lowercases, splits on non-alphanumerics, drops stopwords and
// one-character tokens, and applies a light plural/verb-suffix stem so that
// "commits" and "commit" or "failing" and "fails" meet.
func routingTokens(text string) []string {
	fields := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
	var out []string
	for _, f := range fields {
		if len(f) < 2 || routingStopwords[f] {
			continue
		}
		out = append(out, routingStem(f))
	}
	return out
}

func routingStem(w string) string {
	for _, suffix := range []string{"ing", "ed", "es", "s"} {
		if len(w) > len(suffix)+3 && strings.HasSuffix(w, suffix) {
			return strings.TrimSuffix(w, suffix)
		}
	}
	return w
}

type routingIndex struct {
	names  []string
	tokens map[string][]string
	df     map[string]int
	avgLen float64
}

func newRoutingIndex(descriptions map[string]string) *routingIndex {
	idx := &routingIndex{tokens: map[string][]string{}, df: map[string]int{}}
	total := 0
	for name, desc := range descriptions {
		idx.names = append(idx.names, name)
		toks := routingTokens(desc)
		idx.tokens[name] = toks
		total += len(toks)
		seen := map[string]bool{}
		for _, t := range toks {
			if !seen[t] {
				seen[t] = true
				idx.df[t]++
			}
		}
	}
	sort.Strings(idx.names)
	idx.avgLen = float64(total) / float64(len(idx.names))
	return idx
}

func (idx *routingIndex) idf(term string) float64 {
	n := float64(len(idx.names))
	df := float64(idx.df[term])
	return math.Log(1 + (n-df+0.5)/(df+0.5))
}

// rank returns skill names ordered by BM25 score (ties broken by name so the
// order is deterministic).
func (idx *routingIndex) rank(prompt string) []string {
	const k1, b = 1.5, 0.75
	query := routingTokens(prompt)
	scores := map[string]float64{}
	for _, name := range idx.names {
		toks := idx.tokens[name]
		tf := map[string]int{}
		for _, t := range toks {
			tf[t]++
		}
		for _, q := range query {
			f := float64(tf[q])
			if f == 0 {
				continue
			}
			scores[name] += idx.idf(q) * f * (k1 + 1) / (f + k1*(1-b+b*float64(len(toks))/idx.avgLen))
		}
	}
	ranked := append([]string(nil), idx.names...)
	sort.SliceStable(ranked, func(i, j int) bool {
		if scores[ranked[i]] != scores[ranked[j]] {
			return scores[ranked[i]] > scores[ranked[j]]
		}
		return ranked[i] < ranked[j]
	})
	return ranked
}

func indexOf(list []string, want string) int {
	for i, s := range list {
		if s == want {
			return i
		}
	}
	return -1
}

// similarPairs returns the "a|b" pairs (a < b) whose TF-IDF cosine similarity
// is at or above threshold.
func similarPairs(descriptions map[string]string, threshold float64) []string {
	idx := newRoutingIndex(descriptions)
	vec := map[string]map[string]float64{}
	norm := map[string]float64{}
	for _, name := range idx.names {
		v := map[string]float64{}
		for _, t := range idx.tokens[name] {
			v[t] += idx.idf(t)
		}
		vec[name] = v
		sum := 0.0
		for _, x := range v {
			sum += x * x
		}
		norm[name] = math.Sqrt(sum)
	}
	var pairs []string
	for i, a := range idx.names {
		for _, b := range idx.names[i+1:] {
			dot := 0.0
			for t, x := range vec[a] {
				dot += x * vec[b][t]
			}
			if norm[a] > 0 && norm[b] > 0 && dot/(norm[a]*norm[b]) >= threshold {
				pairs = append(pairs, a+"|"+b)
			}
		}
	}
	return pairs
}

// ---- installed skill enumeration ------------------------------------------

func installedSkillDescriptions(t *testing.T) map[string]string {
	t.Helper()
	home := t.TempDir()
	options := agentguidance.RoutingOptions{ClaudeGlobalModules: true, ReviewContract: reviewassets.ReviewContractFor}
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, options); err != nil {
		t.Fatal(err)
	}
	skillDir := filepath.Join(home, ".claude", "skills")
	if _, err := skills.InjectDirectoryWithCapability(skillDir, skills.AllSkillIDs(), ""); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(skillDir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(skillDir, e.Name(), "SKILL.md"))
		if err != nil {
			continue // shared reference directories carry no SKILL.md
		}
		out[e.Name()] = skillDescription(t, e.Name(), string(data))
	}
	for _, id := range skills.AllSkillIDs() {
		if _, ok := out[string(id)]; !ok {
			t.Errorf("selectable skill %q was not installed with a SKILL.md", id)
		}
	}
	for _, name := range agentguidance.ClaudeGlobalSkillNames() {
		if _, ok := out[name]; !ok {
			t.Errorf("generated skill %q was not installed", name)
		}
	}
	return out
}

func skillDescription(t *testing.T, name, content string) string {
	t.Helper()
	rest, ok := strings.CutPrefix(content, "---\n")
	if !ok {
		t.Fatalf("skill %q: no frontmatter", name)
	}
	front, _, ok := strings.Cut(rest, "\n---")
	if !ok {
		t.Fatalf("skill %q: unterminated frontmatter", name)
	}
	var meta struct {
		Description string `yaml:"description"`
	}
	if err := yaml.Unmarshal([]byte(front), &meta); err != nil {
		t.Fatalf("skill %q: frontmatter: %v", name, err)
	}
	if strings.TrimSpace(meta.Description) == "" {
		t.Fatalf("skill %q: empty description", name)
	}
	return meta.Description
}

// ---- cases ----------------------------------------------------------------

func loadRoutingCases(t *testing.T, descriptions map[string]string) map[string]routingCase {
	t.Helper()
	cases := map[string]routingCase{}
	var installed []string
	for name := range descriptions {
		installed = append(installed, name)
	}
	sort.Strings(installed)
	for _, name := range installed {
		path := filepath.Join(routingCasesDir, name+".json")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("installed skill %q has no routing case file %s: add >=2 positive prompts and >=1 negative prompt with an owner", name, path)
			continue
		}
		var c routingCase
		if err := json.Unmarshal(data, &c); err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		if c.Skill != name {
			t.Errorf("%s: skill = %q, want %q", path, c.Skill, name)
		}
		if len(c.Positive) < 2 {
			t.Errorf("%s: %d positive prompts, want at least 2", path, len(c.Positive))
		}
		if len(c.Negative) < 1 {
			t.Errorf("%s: no negative prompt, want at least 1", path)
		}
		for _, n := range c.Negative {
			if _, ok := descriptions[n.Owner]; !ok || n.Owner == name {
				t.Errorf("%s: negative %q owner %q must be another installed skill", path, n.Prompt, n.Owner)
			}
		}
		cases[name] = c
	}
	files, _ := filepath.Glob(filepath.Join(routingCasesDir, "*.json"))
	for _, f := range files {
		base := strings.TrimSuffix(filepath.Base(f), ".json")
		if base == "_baseline" {
			continue
		}
		if _, ok := descriptions[base]; !ok {
			t.Errorf("%s: case file for a skill that is not installed", f)
		}
	}
	return cases
}

// scoreRouting measures the cases and returns the accuracies plus one line per
// misrouted prompt.
func scoreRouting(idx *routingIndex, cases map[string]routingCase) (posAcc, negAcc float64, misroutes []string) {
	names := make([]string, 0, len(cases))
	for n := range cases {
		names = append(names, n)
	}
	sort.Strings(names)
	posPass, posTotal, negPass, negTotal := 0, 0, 0, 0
	for _, name := range names {
		c := cases[name]
		for _, p := range c.Positive {
			posTotal++
			ranked := idx.rank(p)
			if pos := indexOf(ranked, name); pos >= 0 && pos < routingTopK {
				posPass++
			} else {
				misroutes = append(misroutes, fmt.Sprintf("positive %s: %q ranked it %d, top 3 = %v", name, p, pos+1, ranked[:routingTopK]))
			}
		}
		for _, n := range c.Negative {
			negTotal++
			ranked := idx.rank(n.Prompt)
			ownerPos := indexOf(ranked, n.Owner)
			if ranked[0] != name && ownerPos >= 0 && ownerPos < routingTopK {
				negPass++
			} else {
				misroutes = append(misroutes, fmt.Sprintf("negative %s (owner %s): %q top 3 = %v", name, n.Owner, n.Prompt, ranked[:routingTopK]))
			}
		}
	}
	return float64(posPass) / float64(posTotal), float64(negPass) / float64(negTotal), misroutes
}

// floor4 rounds down to 4 decimals so a stored floor never exceeds the value
// it was measured from.
func floor4(x float64) float64 { return math.Floor(x*10000+1e-9) / 10000 }

// update raises the accuracy floors and rewrites the accepted pairs of the
// skill-routing eval baseline.
var update = flag.Bool("update", false, "rewrite the skill-routing eval baseline")

func TestSkillRouting(t *testing.T) {
	descriptions := installedSkillDescriptions(t)
	cases := loadRoutingCases(t, descriptions)
	if t.Failed() {
		return
	}
	idx := newRoutingIndex(descriptions)
	posAcc, negAcc, misroutes := scoreRouting(idx, cases)
	pairs := similarPairs(descriptions, similarityThreshold)
	for _, m := range misroutes {
		t.Logf("misroute: %s", m)
	}
	t.Logf("positive accuracy %.4f, negative accuracy %.4f, similar pairs %v", posAcc, negAcc, pairs)

	var base routingBaseline
	data, readErr := os.ReadFile(routingBaselineFile)
	if readErr == nil {
		if err := json.Unmarshal(data, &base); err != nil {
			t.Fatalf("%s: %v", routingBaselineFile, err)
		}
	} else if !*update {
		t.Fatalf("read %s: %v (run with -update to create it)", routingBaselineFile, readErr)
	}

	// The ratchet: accuracy may rise, never fall; -update never lowers a floor.
	if posAcc+1e-9 < base.PositiveAccuracy {
		t.Errorf("positive routing accuracy %.4f fell below the baseline %.4f", posAcc, base.PositiveAccuracy)
	}
	if negAcc+1e-9 < base.NegativeAccuracy {
		t.Errorf("negative routing accuracy %.4f fell below the baseline %.4f", negAcc, base.NegativeAccuracy)
	}
	accepted := map[string]bool{}
	for _, p := range base.AcceptedPairs {
		accepted[strings.Join(p, "|")] = true
	}
	var unaccepted []string
	for _, p := range pairs {
		if !accepted[p] {
			unaccepted = append(unaccepted, p)
		}
	}
	if *update {
		if t.Failed() {
			return
		}
		next := routingBaseline{
			PositiveAccuracy: math.Max(base.PositiveAccuracy, floor4(posAcc)),
			NegativeAccuracy: math.Max(base.NegativeAccuracy, floor4(negAcc)),
			AcceptedPairs:    [][]string{},
		}
		for _, p := range pairs {
			next.AcceptedPairs = append(next.AcceptedPairs, strings.Split(p, "|"))
		}
		encoded, err := json.MarshalIndent(next, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(routingBaselineFile, append(encoded, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	for _, p := range unaccepted {
		t.Errorf("descriptions %s are %.2f+ similar and not accepted in %s (reword one, or run -update to accept)", p, similarityThreshold, routingBaselineFile)
	}
}

// ---- unit tests of the helpers --------------------------------------------

// Break: dropping the stopword filter or the stem makes a prompt that shares
// only filler words (or only a plural) rank a skill, or miss one.
func TestRoutingTokensDropStopwordsAndStem(t *testing.T) {
	got := strings.Join(routingTokens("Trigger: The failing tests, and the commits!"), " ")
	if want := "fail test commit"; got != want {
		t.Fatalf("tokens = %q, want %q", got, want)
	}
}

// Break: a ranking that ignores term overlap, or one that does not rank the
// matching description first.
func TestRoutingRankPrefersOverlappingDescription(t *testing.T) {
	idx := newRoutingIndex(map[string]string{
		"alpha": "split oversized pull request into small review slices",
		"beta":  "terminal sidebar status bar layout polish",
		"gamma": "write unit tests for parsers",
	})
	got := idx.rank("my pull request is too big to review")
	if got[0] != "alpha" {
		t.Fatalf("rank = %v, want alpha first", got)
	}
	if got := idx.rank("polish the terminal sidebar"); got[0] != "beta" {
		t.Fatalf("rank = %v, want beta first", got)
	}
}

// Break: a similarity that is not symmetric in tokens, a threshold compare
// that is flipped, or a pair that is not reported for a planted near-duplicate.
func TestSimilarPairsFlagsPlantedNearDuplicate(t *testing.T) {
	descriptions := map[string]string{
		"dup-a": "audit and upgrade existing skill text for quality",
		"dup-b": "audit and upgrade existing skill text for quality and clarity",
		"other": "terminal sidebar status bar layout polish",
		"third": "commit splitting into reviewable work units",
	}
	got := similarPairs(descriptions, 0.5)
	if len(got) != 1 || got[0] != "dup-a|dup-b" {
		t.Fatalf("similar pairs = %v, want only dup-a|dup-b", got)
	}
	if got := similarPairs(descriptions, 0.999999); len(got) != 0 {
		t.Fatalf("pairs at near-1 threshold = %v, want none", got)
	}
}

// Break: scoring that counts a negative as passing when its own skill ranks
// first, or when the owner is outside the top 3.
func TestScoreRoutingNegativeRules(t *testing.T) {
	idx := newRoutingIndex(map[string]string{
		"self":  "split oversized pull request into small review slices",
		"owner": "write unit tests for parsers",
		"w":     "terminal sidebar layout",
		"x":     "commit splitting work units",
	})
	cases := map[string]routingCase{"self": {Skill: "self", Positive: []string{"pull request review slices"}, Negative: []routingNegative{
		{Prompt: "write unit tests for the parser", Owner: "owner"},
		{Prompt: "split this pull request", Owner: "owner"},
	}}}
	pos, neg, misroutes := scoreRouting(idx, cases)
	if pos != 1 || neg != 0.5 || len(misroutes) != 1 || !strings.Contains(misroutes[0], "split this pull request") {
		t.Fatalf("pos=%v neg=%v misroutes=%v, want 1, 0.5 and only the self-ranked negative", pos, neg, misroutes)
	}
}
