package main

import (
	"flag"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

var t1UpdateJourneyManifest = flag.Bool("update-journey-manifest", false,
	"rewrite bench/testdata/journeys.manifest from the registered journey corpus")

const t1ManifestRegenerate = "go test . -run TestRegisteredJourneysMatchTheManifest -update-journey-manifest (run from inside bench/)"

func TestRegisteredJourneysMatchTheManifest(t *testing.T) {
	manifestPath := filepath.Join("testdata", "journeys.manifest")

	registered := map[string]bool{}
	var ids []string
	for _, journey := range Journeys() {
		if registered[journey.ID] {
			t.Errorf("journey ID %q is registered more than once", journey.ID)
			continue
		}
		registered[journey.ID] = true
		ids = append(ids, journey.ID)
	}
	sort.Strings(ids)

	if *t1UpdateJourneyManifest {
		var content strings.Builder
		for _, id := range ids {
			content.WriteString(id + "\n")
		}
		if err := os.WriteFile(manifestPath, []byte(content.String()), 0o644); err != nil {
			t.Fatalf("write %s: %v", manifestPath, err)
		}
		t.Logf("wrote %d journey IDs to %s", len(ids), manifestPath)
		return
	}

	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read %s: %v; regenerate it with %s", manifestPath, err, t1ManifestRegenerate)
	}
	var lines []string
	listed := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		lines = append(lines, line)
		listed[line] = true
	}

	differs := false
	for _, id := range ids {
		if !listed[id] {
			t.Errorf("registered journey %q is missing from %s", id, manifestPath)
			differs = true
		}
	}
	for _, line := range lines {
		if !registered[line] {
			t.Errorf("%s lists %q, which is no longer registered", manifestPath, line)
			differs = true
		}
	}
	if !differs && !sort.StringsAreSorted(lines) {
		t.Errorf("%s is not sorted; keeping it sorted is what makes concurrent additions merge cleanly", manifestPath)
		differs = true
	}
	if differs {
		t.Logf("regenerate the manifest with %s", t1ManifestRegenerate)
	}
}
