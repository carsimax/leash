package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Regrade re-parses the transcripts of an existing out dir with the current
// scenario predicates and writes results-regraded.json and results-regraded.md
// next to the originals, which stay untouched. It calls no model and builds
// nothing. A run without a readable transcript keeps its stored result, so the
// table never silently drops a session.
func Regrade(dir string) (*Results, error) {
	data, err := os.ReadFile(filepath.Join(dir, "results.json"))
	if err != nil {
		return nil, fmt.Errorf("regrade: %w", err)
	}
	var res Results
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, fmt.Errorf("regrade: results.json: %w", err)
	}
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
				rr.Tools = tr.Sequence()
				rr.FinalText = truncate(tr.FinalText, 600)
				rr.NumTurns, rr.CostUSD = tr.NumTurns, tr.CostUSD
				g := Grade(sc.ForSide(side), tr)
				rr.Results, rr.Passed = g.Results, g.Passed()
			}
		}
	}
	out, err := json.MarshalIndent(&res, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "results-regraded.json"), append(out, '\n'), 0o644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "results-regraded.md"), []byte(RenderReport(&res)), 0o644); err != nil {
		return nil, err
	}
	return &res, nil
}
