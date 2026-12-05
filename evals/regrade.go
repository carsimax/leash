package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// LoadResults reads the results.json of an out dir.
func LoadResults(dir string) (*Results, error) {
	data, err := os.ReadFile(filepath.Join(dir, "results.json"))
	if err != nil {
		return nil, err
	}
	var res Results
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, fmt.Errorf("results.json: %w", err)
	}
	return &res, nil
}

// Regrade re-parses the transcripts of an existing out dir with the current
// scenario predicates and writes results-regraded.json and results-regraded.md
// next to the originals, which stay untouched. It calls no model and builds
// nothing. A run without a readable transcript keeps its stored result, so the
// table never silently drops a session.
func Regrade(dir string) (*Results, error) {
	res, err := Reclassify(dir)
	if err != nil {
		return nil, err
	}
	out, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "results-regraded.json"), append(out, '\n'), 0o644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "results-regraded.md"), []byte(RenderReport(res)), 0o644); err != nil {
		return nil, err
	}
	return res, nil
}

// Reclassify loads the results of an out dir and grades every stored
// transcript again with the current rules, the invalid-session rule included.
// It writes nothing; --regrade and --resume both start from it.
func Reclassify(dir string) (*Results, error) {
	loaded, err := LoadResults(dir)
	if err != nil {
		return nil, fmt.Errorf("regrade: %w", err)
	}
	res := *loaded
	byID := map[string]Scenario{}
	for _, sc := range Scenarios() {
		byID[sc.ID] = sc
	}
	for i := range res.Scenarios {
		sr := &res.Scenarios[i]
		sc, ok := byID[sr.ID]
		if !ok {
			return nil, fmt.Errorf("regrade: results.json names scenario %q, which the corpus no longer has", sr.ID)
		}
		// Corpus metadata follows the current corpus, like the predicates.
		sr.Family, sr.MaxTurns = sc.Family, sc.MaxTurns
		for side, runs := range sr.Sides {
			for j := range runs {
				rr := &runs[j]
				if rr.Transcript == "" {
					continue
				}
				f, err := os.Open(filepath.Join(dir, rr.Transcript))
				if err != nil {
					continue
				}
				// Each side's stream has its own parser: gentle-shell's is Pi JSONL.
				parse := ParseTranscript
				if side == sideGentleShell {
					parse = ParsePiTranscript
				}
				tr, perr := parse(f)
				f.Close()
				if perr != nil {
					return nil, fmt.Errorf("regrade: %s / %s / run %d: %w", sr.ID, side, rr.Run, perr)
				}
				// Same rule as a live run: a session the API ended is invalid.
				rr.apply(sc, side, tr)
			}
		}
	}
	res.Summarize()
	return &res, nil
}
