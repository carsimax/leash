package oddsignal

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// Hooks do not receive the context window size (only the status line does),
// so callers pass 0 and the 150k absolute cap applies.
const (
	backstopTokens   = 150_000
	backstopFraction = 0.15
	tailBytes        = 1 << 20
)

// BackstopThreshold is min(cap, 15% of the window); an unknown window keeps the cap. Never 0.
func BackstopThreshold(window int) int {
	if window <= 0 {
		return backstopTokens
	}
	return min(backstopTokens, max(1, int(backstopFraction*float64(window))))
}

// TranscriptTokens measures the parent context from the last primary assistant
// usage in the transcript tail. Unknown (false) never counts as reached.
func TranscriptTokens(path string) (int, bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > tailBytes {
		if _, err := f.Seek(-tailBytes, io.SeekEnd); err != nil {
			return 0, false
		}
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return 0, false
	}
	tokens, found := 0, false
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, tailBytes)
	for sc.Scan() { // the first line of a seeked tail may be partial: it fails to parse and is skipped
		var e struct {
			Type        string `json:"type"`
			IsSidechain bool   `json:"isSidechain"`
			Message     struct {
				Usage *struct {
					In     int `json:"input_tokens"`
					Create int `json:"cache_creation_input_tokens"`
					Read   int `json:"cache_read_input_tokens"`
				} `json:"usage"`
			} `json:"message"`
		}
		line := sc.Bytes()
		if !bytes.Contains(line, []byte(`"usage"`)) || json.Unmarshal(line, &e) != nil || e.Type != "assistant" || e.IsSidechain || e.Message.Usage == nil {
			continue
		}
		tokens, found = e.Message.Usage.In+e.Message.Usage.Create+e.Message.Usage.Read, true
	}
	return tokens, found
}

func backstop(in Input, st *State, d Deps) string {
	if in.TranscriptPath == "" {
		return ""
	}
	measure := d.Tokens
	if measure == nil {
		measure = TranscriptTokens
	}
	tokens, ok := measure(in.TranscriptPath)
	if !ok {
		return ""
	}
	threshold := BackstopThreshold(0)
	if tokens < threshold {
		st.BackstopNotified = false
		return ""
	}
	if st.BackstopNotified {
		return ""
	}
	st.BackstopNotified = true
	return fmt.Sprintf("Context backstop: the parent context measures %s tokens, at or past the %s-token backstop. Past this point the parent session keeps its remaining context for orchestration: delegate the next multi-step unit (its reads, edits and checks) to `lsh-work` with a short handoff; state checks stay with you. This is runtime context, not a new user request.", commas(tokens), commas(threshold))
}
