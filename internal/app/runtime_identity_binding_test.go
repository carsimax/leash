package app_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
)

// rawAgentBinding counts every --agent binding in a text, whether or not it
// sits inside an extractable lsh invocation.
var rawAgentBinding = regexp.MustCompile(`--agent[= ]+[A-Za-z0-9._{}-]+`)

// agentFlagValues returns the value of each --agent flag in a command line.
// A trailing bare --agent yields an empty value.
func agentFlagValues(command string) []string {
	fields := strings.Fields(command)
	var values []string
	for i := 0; i < len(fields); i++ {
		field := fields[i]
		switch {
		case field == "--agent":
			if i+1 < len(fields) {
				values = append(values, fields[i+1])
				i++
			} else {
				values = append(values, "")
			}
		case strings.HasPrefix(field, "--agent="):
			values = append(values, strings.TrimPrefix(field, "--agent="))
		}
	}
	return values
}

// goldenOwners derives the runtimes a golden file belongs to from the slugs in
// its file name.
func goldenOwners(name string, slugs map[string]model.AgentID) []model.AgentID {
	base := strings.TrimSuffix(name, ".golden")
	tokens := strings.FieldsFunc(base, func(r rune) bool { return r == '-' || r == '.' })
	seen := map[model.AgentID]bool{}
	var owners []model.AgentID
	for _, token := range tokens {
		id, ok := slugs[token]
		if !ok || seen[id] {
			continue
		}
		seen[id] = true
		owners = append(owners, id)
	}
	return owners
}

func TestRenderedSurfaceNamesOnlyItsOwnRuntime(t *testing.T) {
	agents := catalog.AllAgents()

	slugs := map[string]model.AgentID{}
	for _, agent := range agents {
		slug, _, _ := strings.Cut(string(agent.ID), "-")
		if other, dup := slugs[slug]; dup {
			t.Fatalf("agents %s and %s project the same filename slug %q; the derivation is ambiguous and must be repaired before this rule can decide ownership", other, agent.ID, slug)
		}
		slugs[slug] = agent.ID
	}

	verified := 0

	goldenDir := filepath.Join("..", "..", "testdata", "golden")
	entries, err := os.ReadDir(goldenDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".golden") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(goldenDir, name))
		if err != nil {
			t.Fatal(err)
		}
		content := string(data)
		owners := goldenOwners(name, slugs)
		found := 0
		for _, inv := range extractInvocations("golden:"+name, content) {
			for _, value := range agentFlagValues(inv.command) {
				found++
				switch {
				case value == "":
					t.Errorf("%s documents a bare --agent with no value\n  command: %s", inv.source, inv.command)
				case len(owners) != 1:
					t.Errorf("%s binds --agent %s but its filename derives %d owning runtimes instead of exactly one; provenance cannot be decided", inv.source, value, len(owners))
				case value != string(owners[0]):
					expected := owners[0]
					t.Errorf("%s binds --agent %s inside %s's rendered surface; a runtime's surface must name its own identity\n  command: %s", inv.source, value, expected, inv.command)
				default:
					verified++
				}
			}
		}
		if raw := len(rawAgentBinding.FindAllString(content, -1)); raw != found {
			t.Errorf("golden:%s carries %d --agent bindings but only %d sit inside extractable lsh invocations; the difference is invisible to this rule and must be moved into a documented invocation or removed", name, raw, found)
		}
	}

	for _, agent := range agents {
		id := agent.ID
		if !reviewerprovider.RegisteredRuntime(id) {
			continue
		}
		t.Run(string(id), func(t *testing.T) {
			content, err := reviewassets.ReviewExecutionContractFor(id)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(content, "{{LSH_RUNTIME_AGENT_ID}}") {
				t.Fatal("rendered review contract has an unbound runtime identity")
			}
			found := 0
			for _, inv := range extractInvocations("review-contract:"+string(id), content) {
				for _, value := range agentFlagValues(inv.command) {
					found++
					if value != string(id) {
						t.Errorf("%s binds --agent %q instead of %q: %s", inv.source, value, id, inv.command)
					}
				}
			}
			if raw := len(rawAgentBinding.FindAllString(content, -1)); raw != found {
				t.Errorf("review contract carries %d --agent bindings but only %d are extractable invocations", raw, found)
			}
			if found == 0 {
				t.Fatal("rendered review contract contains no bound --agent invocation")
			}
			verified += found
		})
	}

	if verified == 0 {
		t.Fatal("verified no runtime identity binding in current review contracts or rendered goldens")
	}
}
