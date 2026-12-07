package assets

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
)

// assetRuntimeBinding captures the name an asset binds after --agent or agent:.
var assetRuntimeBinding = regexp.MustCompile(`(?:--agent|agent:) +([A-Za-z0-9._{}-]+)`)

// runtimeAgentPlaceholder mirrors the placeholder the guidance renderer fills
// with the runtime's own identity.
const runtimeAgentPlaceholder = "{{LSH_RUNTIME_AGENT_ID}}"

func TestEmbeddedAssetsBindNoLiteralRuntimeIdentity(t *testing.T) {
	t.Parallel()

	identities := map[string]bool{}
	for _, agent := range catalog.AllAgents() {
		identities[string(agent.ID)] = true
	}
	if len(identities) == 0 {
		t.Fatal("catalog.AllAgents() enumerated no runtime identities; this guard would pass vacuously")
	}

	read := 0
	err := fs.WalkDir(FS, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		data, err := fs.ReadFile(FS, path)
		if err != nil {
			return err
		}
		read++
		for _, match := range assetRuntimeBinding.FindAllStringSubmatch(string(data), -1) {
			named := match[1]
			if identities[named] {
				t.Errorf("%s binds the literal runtime identity %q; assets render verbatim into every runtime's generated instructions, so a runtime that is not %q would follow this text and pass a false identity to the review transport gate. Use the %s placeholder instead.", path, named, named, runtimeAgentPlaceholder)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if read == 0 {
		t.Fatal("walked the embedded asset tree and read no files; this guard would pass vacuously")
	}
}

func TestSharedReviewLedgerContractBindsTheRuntimePlaceholder(t *testing.T) {
	t.Parallel()

	contract := MustRead("skills/_shared/review-ledger-contract.md")
	matches := assetRuntimeBinding.FindAllStringSubmatch(contract, -1)
	if len(matches) == 0 {
		t.Fatal("the shared review ledger contract binds no runtime identity at all; the negotiated STATUS route is unusable")
	}
	for _, match := range matches {
		if got := match[1]; got != runtimeAgentPlaceholder {
			t.Errorf("shared review ledger contract binds %q, want the %s placeholder", got, runtimeAgentPlaceholder)
		}
	}
	if !strings.Contains(contract, "--agent "+runtimeAgentPlaceholder+" --next-transition") {
		t.Error("shared review ledger contract never binds the runtime placeholder on the negotiated STATUS route")
	}
}
