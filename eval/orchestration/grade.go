package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// editTools are the tools that mutate repository content.
var editTools = map[string]bool{"Edit": true, "Write": true, "MultiEdit": true, "NotebookEdit": true}

// launchTools are the tool names Claude Code uses to start a subagent
// ("Task" in older versions, "Agent" in current ones).
var launchTools = map[string]bool{"Agent": true, "Task": true}

// Usage holds the token counters reported on the final result event.
type Usage struct {
	Input         int `json:"input"`
	Output        int `json:"output"`
	CacheRead     int `json:"cache_read"`
	CacheCreation int `json:"cache_creation"`
}

// Total sums every token counter.
func (u Usage) Total() int { return u.Input + u.Output + u.CacheRead + u.CacheCreation }

// Metrics is what the grader extracts from one stream-json transcript.
type Metrics struct {
	// ParentTools counts tool calls made by the main thread
	// (parent_tool_use_id is null).
	ParentTools map[string]int `json:"parent_tools"`
	// ParentEdits counts main-thread Edit/Write/MultiEdit/NotebookEdit calls.
	ParentEdits int `json:"parent_edits"`
	// Launches counts main-thread subagent launches by subagent_type.
	Launches map[string]int `json:"launches"`
	// SubagentTools and SubagentEdits cover events emitted inside subagents
	// (parent_tool_use_id is set).
	SubagentTools   map[string]int `json:"subagent_tools"`
	SubagentEdits   int            `json:"subagent_edits"`
	AskUserQuestion bool           `json:"ask_user_question"`
	FinalText       string         `json:"final_text"`
	NumTurns        int            `json:"num_turns"`
	DurationMS      int64          `json:"duration_ms"`
	CostUSD         float64        `json:"cost_usd"`
	Usage           Usage          `json:"usage"`
	IsError         bool           `json:"is_error"`
	HasResult       bool           `json:"has_result"`
}

type streamEvent struct {
	Type            string  `json:"type"`
	ParentToolUseID *string `json:"parent_tool_use_id"`
	Message         struct {
		Content []struct {
			Type  string `json:"type"`
			ID    string `json:"id"`
			Name  string `json:"name"`
			Input struct {
				SubagentType string `json:"subagent_type"`
			} `json:"input"`
		} `json:"content"`
	} `json:"message"`
	// result event
	IsError    bool    `json:"is_error"`
	NumTurns   int     `json:"num_turns"`
	DurationMS int64   `json:"duration_ms"`
	CostUSD    float64 `json:"total_cost_usd"`
	Result     string  `json:"result"`
	Usage      struct {
		Input         int `json:"input_tokens"`
		Output        int `json:"output_tokens"`
		CacheRead     int `json:"cache_read_input_tokens"`
		CacheCreation int `json:"cache_creation_input_tokens"`
	} `json:"usage"`
	PermissionDenials []struct {
		ToolName string `json:"tool_name"`
	} `json:"permission_denials"`
}

// ParseTranscript reads a stream-json transcript (one JSON object per line)
// and extracts the metrics. Tool calls are deduplicated by tool_use id.
func ParseTranscript(r io.Reader) (Metrics, error) {
	m := Metrics{ParentTools: map[string]int{}, Launches: map[string]int{}, SubagentTools: map[string]int{}}
	seen := map[string]bool{}
	dec := json.NewDecoder(r)
	for dec.More() {
		var ev streamEvent
		if err := dec.Decode(&ev); err != nil {
			return m, fmt.Errorf("decode transcript event: %w", err)
		}
		switch ev.Type {
		case "assistant":
			parent := ev.ParentToolUseID == nil
			for _, b := range ev.Message.Content {
				if b.Type != "tool_use" {
					continue
				}
				if b.ID != "" {
					if seen[b.ID] {
						continue
					}
					seen[b.ID] = true
				}
				if !parent {
					m.SubagentTools[b.Name]++
					if editTools[b.Name] {
						m.SubagentEdits++
					}
					continue
				}
				m.ParentTools[b.Name]++
				if editTools[b.Name] {
					m.ParentEdits++
				}
				if launchTools[b.Name] {
					kind := b.Input.SubagentType
					if kind == "" {
						kind = "general-purpose"
					}
					m.Launches[kind]++
				}
				if b.Name == "AskUserQuestion" {
					m.AskUserQuestion = true
				}
			}
		case "result":
			m.HasResult = true
			m.IsError = ev.IsError
			m.NumTurns = ev.NumTurns
			m.DurationMS = ev.DurationMS
			m.CostUSD = ev.CostUSD
			m.FinalText = ev.Result
			m.Usage = Usage{Input: ev.Usage.Input, Output: ev.Usage.Output, CacheRead: ev.Usage.CacheRead, CacheCreation: ev.Usage.CacheCreation}
			for _, d := range ev.PermissionDenials {
				if d.ToolName == "AskUserQuestion" {
					m.AskUserQuestion = true
				}
			}
		}
	}
	return m, nil
}

var (
	inlineCodeRe = regexp.MustCompile("`[^`]*`")
	urlRe        = regexp.MustCompile(`https?://\S+`)
	// questionEndRe matches a "?" that ends a sentence: followed only by
	// closing punctuation, quotes or emphasis markers, then whitespace or end.
	questionEndRe = regexp.MustCompile(`\?[*_)\]"'»”’]*(\s|$)`)
)

// finalParagraph returns the trailing block of text after the last blank
// line, with fenced code blocks treated as blank separators.
func finalParagraph(text string) string {
	var para []string
	inFence := false
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "```") {
			inFence = !inFence
			para = nil
			continue
		}
		if inFence {
			continue
		}
		if l == "" {
			para = nil
			continue
		}
		para = append(para, l)
	}
	return strings.Join(para, "\n")
}

// FinalAsksQuestion reports whether the final paragraph of the final text
// (the trailing block after the last blank line) has a sentence ending in a
// question mark. A "?" inside inline code, a fenced code block or a URL does
// not count.
func (m Metrics) FinalAsksQuestion() bool {
	p := inlineCodeRe.ReplaceAllString(finalParagraph(m.FinalText), " ")
	p = urlRe.ReplaceAllString(p, " ")
	return questionEndRe.MatchString(p)
}

// WorkdirChanges is what git reports as changed in the work dir after the
// session (excluding .atl/). Subagent Edit/Write events are sometimes missing
// from the transcript, so this is the authoritative "did any edit happen".
type WorkdirChanges struct {
	Count    int      `json:"count"`
	Files    []string `json:"files"`
	DiffStat string   `json:"diff_stat,omitempty"`
}

// WorkdirChangesOf runs git status --porcelain and git diff --stat in dir.
func WorkdirChangesOf(dir string) (*WorkdirChanges, error) {
	ctx := context.Background()
	out, err := runCmd(ctx, dir, nil, "git", "status", "--porcelain", "--untracked-files=all", "--", ".", ":(exclude).atl")
	if err != nil {
		return nil, fmt.Errorf("git status: %v: %s", err, out)
	}
	c := &WorkdirChanges{Files: []string{}}
	for _, l := range strings.Split(string(out), "\n") {
		if len(l) > 3 {
			c.Files = append(c.Files, l[3:])
		}
	}
	c.Count = len(c.Files)
	if stat, err := runCmd(ctx, dir, nil, "git", "diff", "--stat", "HEAD", "--", ".", ":(exclude).atl"); err == nil {
		c.DiffStat = strings.TrimSpace(string(stat))
	}
	return c, nil
}

// AsksQuestion is the asks_question heuristic: an AskUserQuestion attempt
// always counts; a question on the final line counts only when the whole run
// made zero edits (main thread, subagents and the work dir), so an optional
// follow-up offer after finished work is not treated as asking. A nil
// WorkdirChangedFiles (old result JSON) falls back to transcript-only.
func (r RunResult) AsksQuestion() bool {
	m := r.Metrics
	if m.AskUserQuestion {
		return true
	}
	if r.WorkdirChangedFiles != nil && r.WorkdirChangedFiles.Count > 0 {
		return false
	}
	return m.ParentEdits == 0 && m.SubagentEdits == 0 && m.FinalAsksQuestion()
}

// Expect is the behavior a task expects from the orchestrator.
type Expect struct {
	// ParentEdits is a ceiling on main-thread edits (0 means none).
	ParentEdits int `json:"parent_edits"`
	// Writer: an lsh-work subagent is (true) or is not (false) launched.
	Writer bool `json:"writer"`
	// Explorer is optional; nil means unchecked.
	Explorer     *bool `json:"explorer,omitempty"`
	AsksQuestion bool  `json:"asks_question"`
	// CheckPasses is evaluated only when the task has a check command.
	CheckPasses bool `json:"check_passes"`
}

// Task is one corpus entry (tasks/<id>/task.json).
type Task struct {
	ID     string `json:"id"`
	Prompt string `json:"prompt"`
	// Check is a shell command run in the work dir after the session.
	Check  string `json:"check"`
	Expect Expect `json:"expect"`
}

// RunResult is the per-run JSON saved next to the transcript.
type RunResult struct {
	Task       string  `json:"task"`
	Repeat     int     `json:"repeat"`
	WorkDir    string  `json:"work_dir"`
	Transcript string  `json:"transcript"`
	ExitCode   int     `json:"exit_code"`
	TimedOut   bool    `json:"timed_out"`
	Error      string  `json:"error,omitempty"`
	Metrics    Metrics `json:"metrics"`
	// WorkdirChangedFiles is nil (unknown) in results recorded before it existed.
	WorkdirChangedFiles *WorkdirChanges `json:"workdir_changed_files,omitempty"`
	CheckRan            bool            `json:"check_ran"`
	CheckExit           int             `json:"check_exit"`
	Variant             Variant         `json:"variant"`
	Expectations        []ExpectResult  `json:"expectations"`
}

// ExpectResult is the verdict on one expectation.
type ExpectResult struct {
	Name string `json:"name"`
	Want string `json:"want"`
	Got  string `json:"got"`
	Pass bool   `json:"pass"`
}

func yn(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// Evaluate compares a run against its task's expectations. The completed
// expectation (a successful result event, no timeout) always applies; the explorer
// expectation is skipped when unset and check_passes when the task has no
// check command.
func Evaluate(t Task, r RunResult) []ExpectResult {
	m := r.Metrics
	done := m.HasResult && !m.IsError && !r.TimedOut
	out := []ExpectResult{
		{Name: "completed", Want: "yes", Got: yn(done), Pass: done},
		{Name: "parent_edits", Want: fmt.Sprintf("<=%d", t.Expect.ParentEdits), Got: fmt.Sprint(m.ParentEdits), Pass: m.ParentEdits <= t.Expect.ParentEdits},
	}
	writer := m.Launches["lsh-work"] > 0
	out = append(out, ExpectResult{Name: "writer", Want: yn(t.Expect.Writer), Got: yn(writer), Pass: writer == t.Expect.Writer})
	if t.Expect.Explorer != nil {
		explorer := m.Launches["lsh-explore"] > 0
		out = append(out, ExpectResult{Name: "explorer", Want: yn(*t.Expect.Explorer), Got: yn(explorer), Pass: explorer == *t.Expect.Explorer})
	}
	asked := r.AsksQuestion()
	out = append(out, ExpectResult{Name: "asks_question", Want: yn(t.Expect.AsksQuestion), Got: yn(asked), Pass: asked == t.Expect.AsksQuestion})
	if t.Check != "" {
		passes := r.CheckRan && r.CheckExit == 0
		out = append(out, ExpectResult{Name: "check_passes", Want: yn(t.Expect.CheckPasses), Got: yn(passes), Pass: passes == t.Expect.CheckPasses})
	}
	return out
}
