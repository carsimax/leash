package main

import (
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseConfigDefaults(t *testing.T) {
	c, err := ParseConfig(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if c.BaselineRev != "629c37ecf" || c.CandidateRev != "lsh-v1.0" || c.Runs != 3 || c.Model != "sonnet" || c.MaxTurns != 8 {
		t.Errorf("defaults = %+v", c)
	}
	if strings.Join(c.Sides, ",") != "baseline,candidate" {
		t.Errorf("Sides = %v", c.Sides)
	}
	if c.Timeout != 10*time.Minute || c.Only != "" {
		t.Errorf("Timeout=%v Only=%q", c.Timeout, c.Only)
	}
	if !strings.HasPrefix(c.Out, filepath.Clean(tmpDir())) {
		t.Errorf("default --out %q must live under the temp dir", c.Out)
	}
}

func TestParseConfigFlags(t *testing.T) {
	c, err := ParseConfig([]string{
		"--baseline-rev", "abc", "--candidate-rev", "HEAD", "--runs", "5", "--model", "haiku",
		"--max-turns", "2", "--only", "explain-readonly", "--out", "/x/out", "--sides", "candidate",
	}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if c.BaselineRev != "abc" || c.CandidateRev != "HEAD" || c.Runs != 5 || c.Model != "haiku" || c.MaxTurns != 2 ||
		c.Only != "explain-readonly" || c.Out != "/x/out" || strings.Join(c.Sides, ",") != "candidate" {
		t.Errorf("parsed = %+v", c)
	}
	if c.revFor("baseline") != "abc" || c.revFor("candidate") != "HEAD" {
		t.Errorf("revFor mismatch")
	}
}

func TestParseConfigRejectsUnknownFlagAndArgs(t *testing.T) {
	if _, err := ParseConfig([]string{"--nope"}, io.Discard); err == nil {
		t.Error("unknown flag accepted")
	}
	if _, err := ParseConfig([]string{"stray"}, io.Discard); err == nil {
		t.Error("positional argument accepted")
	}
}

func TestConfigValidate(t *testing.T) {
	repo := t.TempDir()
	ok := Config{Runs: 1, Model: "sonnet", MaxTurns: 8, Sides: []string{"baseline", "candidate"}, Out: filepath.Join(t.TempDir(), "out")}
	if err := ok.Validate(repo); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	tests := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"zero runs", func(c *Config) { c.Runs = 0 }, "--runs"},
		{"zero turns", func(c *Config) { c.MaxTurns = 0 }, "--max-turns"},
		{"blank model", func(c *Config) { c.Model = " " }, "--model"},
		{"no sides", func(c *Config) { c.Sides = nil }, "--sides"},
		{"unknown side", func(c *Config) { c.Sides = []string{"left"} }, "unknown side"},
		{"duplicate side", func(c *Config) { c.Sides = []string{"baseline", "baseline"} }, "duplicate"},
		{"unknown scenario", func(c *Config) { c.Only = "nope" }, "unknown scenario"},
		{"out is the repo", func(c *Config) { c.Out = repo }, "inside the repository"},
		{"out inside the repo", func(c *Config) { c.Out = filepath.Join(repo, "results", "run1") }, "inside the repository"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := ok
			tt.mutate(&c)
			err := c.Validate(repo)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
	sibling := ok
	sibling.Out = repo + "-results"
	if err := sibling.Validate(repo); err != nil {
		t.Errorf("a sibling directory with a shared prefix is outside the repo: %v", err)
	}
	only := ok
	only.Only = "explain-readonly"
	if err := only.Validate(repo); err != nil {
		t.Errorf("known --only rejected: %v", err)
	}
}

// Guards --only list parsing: a comma list selects several scenarios, blanks
// around entries are trimmed, and an empty entry or unknown id is rejected by
// Validate with the offending id named. Breaks if Validate still compares the
// whole string to one id, or if OnlyIDs stops splitting.
func TestOnlyAcceptsCommaList(t *testing.T) {
	repo := t.TempDir()
	base := Config{Runs: 1, Model: "sonnet", MaxTurns: 1, Sides: []string{"baseline"}, Out: t.TempDir()}
	cases := []struct {
		name    string
		only    string
		ids     []string
		wantErr string
	}{
		{"none", "", nil, ""},
		{"single", "explain-readonly", []string{"explain-readonly"}, ""},
		{"two", "explain-readonly,ambiguous-asks-open", []string{"explain-readonly", "ambiguous-asks-open"}, ""},
		{"spaces", " explain-readonly , ambiguous-asks ", []string{"explain-readonly", "ambiguous-asks"}, ""},
		{"unknown in list", "explain-readonly,nope", nil, `unknown scenario "nope"`},
		{"empty entry", "explain-readonly,,ambiguous-asks", nil, "empty scenario id"},
		{"trailing comma", "explain-readonly,", nil, "empty scenario id"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			c := base
			c.Only = tt.only
			err := c.Validate(repo)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(c.OnlyIDs(), "|"); got != strings.Join(tt.ids, "|") {
				t.Errorf("OnlyIDs = %q, want %q", got, strings.Join(tt.ids, "|"))
			}
		})
	}
}
