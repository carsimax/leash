package catalog

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func readRepoDoc(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(data)
}

var agentTableSeparatorCell = regexp.MustCompile(`^:?-{3,}:?$`)

// documentedAgentIDs reads the ID column of the first `| Agent | ID |` table.
func documentedAgentIDs(t *testing.T, content string) []string {
	t.Helper()
	var ids []string
	inTable := false
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(raw)
		if !inTable {
			if strings.HasPrefix(line, "| Agent | ID |") {
				inTable = true
			}
			continue
		}
		if !strings.HasPrefix(line, "|") {
			break
		}
		cells := strings.Split(line, "|")
		if len(cells) < 3 || agentTableSeparatorCell.MatchString(strings.TrimSpace(cells[1])) {
			continue
		}
		ids = append(ids, strings.Trim(strings.TrimSpace(cells[2]), "`"))
	}
	if len(ids) == 0 {
		t.Fatal("docs/agents.md: agent table with header `| Agent | ID |` not found or empty")
	}
	return ids
}

func TestAgentsDocMatchesCatalog(t *testing.T) {
	documented := map[string]bool{}
	for _, id := range documentedAgentIDs(t, readRepoDoc(t, "docs/agents.md")) {
		if documented[id] {
			t.Errorf("docs/agents.md lists agent %q more than once", id)
		}
		documented[id] = true
	}

	var missing []string
	for _, agent := range AllAgents() {
		id := string(agent.ID)
		if !documented[id] {
			missing = append(missing, id)
		}
		delete(documented, id)
	}
	extra := make([]string, 0, len(documented))
	for id := range documented {
		extra = append(extra, id)
	}
	sort.Strings(extra)

	if len(missing) > 0 || len(extra) > 0 {
		t.Errorf("docs/agents.md agent table drifted from catalog allAgents\nmissing from docs: %v\nnot in catalog: %v", missing, extra)
	}
}

func TestDocumentedAgentIDsParsesOnlyTheAgentTable(t *testing.T) {
	content := strings.Join([]string{
		"intro | not a table",
		"",
		"| Agent | ID | Integration notes |",
		"| :--- | :---: | --- |",
		"| <a id=\"pi\"></a>Pi | `pi` | Notes with `code` |",
		"| Codex | `codex` | Notes |",
		"",
		"| Other | ID |",
		"| x | `ghost` |",
	}, "\n") + "\n"

	if got := strings.Join(documentedAgentIDs(t, content), ","); got != "pi,codex" {
		t.Fatalf("documentedAgentIDs = %q, want %q", got, "pi,codex")
	}
}
