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
