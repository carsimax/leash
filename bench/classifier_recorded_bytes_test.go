package main

// These tests replay bytes that a real lsh build once emitted, stored in
// testdata/observations.json. They guard the classifier against real output;
// they do not guard the product. When the product fixes a refusal, record the
// new bytes as a new named record instead of editing an old one, so the old
// shape stays covered.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// t1RecordedObservation is one record of testdata/observations.json.
type t1RecordedObservation struct {
	Name string `json:"name"`
	Observation
}

// t1LoadRecorded reads the recorded observations and indexes them by name.
func t1LoadRecorded(t *testing.T) map[string]Observation {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "observations.json"))
	if err != nil {
		t.Fatalf("read recorded observations: %v", err)
	}
	var records []t1RecordedObservation
	if err := json.Unmarshal(raw, &records); err != nil {
		t.Fatalf("parse recorded observations: %v", err)
	}
	if len(records) == 0 {
		t.Fatal("testdata/observations.json holds no records")
	}
	byName := make(map[string]Observation, len(records))
	for _, record := range records {
		byName[record.Name] = record.Observation
	}
	return byName
}

// t1Recorded returns one named record or fails the test.
func t1Recorded(t *testing.T, records map[string]Observation, name string) Observation {
	t.Helper()
	observation, ok := records[name]
	if !ok {
		t.Fatalf("testdata/observations.json has no record named %q", name)
	}
	return observation
}

// t1OperatorKnowledge is the by-design declaration the recorded and synthetic
// cases share.
func t1OperatorKnowledge() *ByDesignDeclaration {
	return &ByDesignDeclaration{Shape: ByDesignOperatorKnowledge, NextAction: "run the same command again from a checkout"}
}

func TestClassifyRecordedObservations(t *testing.T) {
	records := t1LoadRecorded(t)
	cases := []struct {
		name  string
		class string
		why   string
	}{
		{"low_risk_start", NotABlock, "exit 0, no denial"},
		{"low_risk_finalize", NotABlock, "exit 0, no denial"},
		{"gate_allow", NotABlock, "allowed: true"},
		{"status_collect", NotABlock, "read-only status, exit 0"},
		{"mode_disable", NotABlock, "turning the switch off is not a block"},
		{"high_risk_start", NotABlock, "the consent-skipped notice is a prompt, not a block"},
		{"gate_disabled_unmanaged", NotABlock, "delivery disabled/unmanaged hands off to repository policy"},
		{"gate_unmanaged_switch_on", BlockInBand, "exit 1, stderr names lsh review start"},
		{"finalize_without_evidence", BlockInBand, "stderr names lsh review capture-evidence and the follow-up"},
		{"invalid_flag_combination", BlockInBand, "stderr names both escapes"},
		{"gate_without_receipt", BlockOutOfBand, "nothing runnable named"},
		{"finalize_without_results", BlockOutOfBand, "names the requirement, no command"},
		{"rejected_capture", BlockOutOfBand, "no recapture command"},
		{"start_while_disabled", BlockOutOfBand, "does not name lsh review mode enable"},
		{"abandon_without_token", BlockOutOfBand, "lists flags, no command that makes the token"},
		{"bare_repository_start", BlockOutOfBand, "names an action but no command; any exemption comes from the corpus, not the bytes"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Classify(t1Recorded(t, records, c.name)); got != c.class {
				t.Errorf("%s: Classify = %q, want %q (%s)", c.name, got, c.class, c.why)
			}
		})
	}
}

func TestRecordedUnsupportedIsNeitherPassNorBlock(t *testing.T) {
	records := t1LoadRecorded(t)
	for _, name := range []string{"undefined_flag", "unknown_verb"} {
		observation := t1Recorded(t, records, name)
		if !IsUnsupported(observation) {
			t.Errorf("%s: IsUnsupported = false, want true", name)
		}
		if IsBlock(observation) {
			t.Errorf("%s: IsBlock = true, want false", name)
		}
		if got := Classify(observation); got != NotABlock {
			t.Errorf("%s: Classify = %q, want NotABlock", name, got)
		}
	}
}

func TestByDesignNeedsItsQuoteInTheRecordedBytes(t *testing.T) {
	t.Run("synthetic bytes without the quote", func(t *testing.T) {
		observation := Observation{
			ExitCode:         1,
			Stderr:           "Error: no.",
			StdoutCaptured:   true,
			StderrCaptured:   true,
			DeclaredByDesign: t1OperatorKnowledge(),
		}
		class := Classify(observation)
		if class != BlockOutOfBand {
			t.Fatalf("Classify = %q, want %q", class, BlockOutOfBand)
		}
		outcome := byDesignOutcome(observation, class)
		if outcome == nil {
			t.Fatal("byDesignOutcome = nil, want an unapplied outcome")
		}
		if outcome.Applied {
			t.Error("outcome applied, want not applied")
		}
		if outcome.Reason == "" {
			t.Error("outcome reason is empty")
		}
	})
	t.Run("recorded bare repository start", func(t *testing.T) {
		observation := t1Recorded(t, t1LoadRecorded(t), "bare_repository_start")
		observation.DeclaredByDesign = t1OperatorKnowledge()
		class := Classify(observation)
		if class != BlockByDesign {
			t.Fatalf("Classify = %q, want %q", class, BlockByDesign)
		}
		outcome := byDesignOutcome(observation, class)
		if outcome == nil || !outcome.Applied {
			t.Fatalf("byDesignOutcome = %+v, want applied", outcome)
		}
		if outcome.Shape != ByDesignOperatorKnowledge {
			t.Errorf("outcome shape = %q, want %q", outcome.Shape, ByDesignOperatorKnowledge)
		}
	})
}

func TestConsentNoticeCountedFromRecordedStderr(t *testing.T) {
	records := t1LoadRecorded(t)
	for name, want := range map[string]int{"high_risk_start": 1, "low_risk_start": 0} {
		if got := countConsentNotices(t1Recorded(t, records, name).Stderr); got != want {
			t.Errorf("%s: countConsentNotices = %d, want %d", name, got, want)
		}
	}
}
