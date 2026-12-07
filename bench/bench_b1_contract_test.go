package main

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// The tests in this file pin the B1 unit contract (classifier, metrics,
// record, analyze and the file lock) as stated in docs/specs/go/bench-b1.md.
// They cover only what the older tests around the unit leave open.

func contractB1Int(value int) *int { return &value }

func contractB1Captured(o Observation) Observation {
	o.StdoutCaptured = true
	o.StderrCaptured = true
	return o
}

// contractB1CaptureStdout runs fn with os.Stdout redirected to a pipe and
// returns everything written to it.
func contractB1CaptureStdout(t *testing.T, fn func()) string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stdout
	os.Stdout = writer
	done := make(chan []byte)
	go func() {
		content, _ := io.ReadAll(reader)
		done <- content
	}()
	defer func() { os.Stdout = saved }()
	fn()
	_ = writer.Close()
	os.Stdout = saved
	return string(<-done)
}

// contractB1Streams swaps os.Stdout and os.Stderr for pipes while fn runs and
// returns what each received.
func contractB1Streams(t *testing.T, fn func()) (string, string) {
	t.Helper()
	outReader, outWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	errReader, errWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	savedOut, savedErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = outWriter, errWriter
	var wait sync.WaitGroup
	var stdout, stderr []byte
	wait.Add(2)
	go func() { defer wait.Done(); stdout, _ = io.ReadAll(outReader) }()
	go func() { defer wait.Done(); stderr, _ = io.ReadAll(errReader) }()
	defer func() { os.Stdout, os.Stderr = savedOut, savedErr }()
	fn()
	_ = outWriter.Close()
	_ = errWriter.Close()
	wait.Wait()
	return string(stdout), string(stderr)
}

func contractB1ReadLog(t *testing.T, path string) []map[string]any {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	records := []map[string]any{}
	for _, line := range strings.Split(strings.TrimSuffix(string(content), "\n"), "\n") {
		if line == "" {
			continue
		}
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		records = append(records, record)
	}
	return records
}

func TestContractB1ConstantsAndRatchetSourceShape(t *testing.T) {
	pairs := map[string]string{
		BlockSelfRecovered: "self_recovered", BlockInBand: "in_band", BlockOutOfBand: "out_of_band",
		BlockByDesign: "by_design", BlockDeadEnd: "dead_end",
		ByDesignOperatorKnowledge: "operator-knowledge", ByDesignWorldAction: "world-action",
		ByDesignHumanAuthority: "human-authority",
		DerivedMeasured:        "measured", DerivedProxy: "proxy", DerivedUnobservable: "unobservable",
		StatusCompleted: "completed", StatusUnsupported: "unsupported", StatusFailed: "failed",
		ModeDriven: "driven", ModeObserved: "observed", ResultsSchema: "lsh-bench.results/v1",
		productName: "lsh", deliveryDisabledUnmanaged: "disabled/unmanaged",
	}
	for got, want := range pairs {
		if got != want {
			t.Errorf("constant = %q, want %q", got, want)
		}
	}
	if NotABlock != "" {
		t.Errorf("NotABlock = %q, want empty", NotABlock)
	}

	wantShapes := []struct{ Name, Meaning string }{
		{"operator-knowledge", "the product cannot know a value only the operator has"},
		{"world-action", "the exit is an action in the world, not a command"},
		{"human-authority", "the block is a human decision by design"},
	}
	if len(byDesignShapes) != len(wantShapes) {
		t.Fatalf("byDesignShapes has %d entries, want 3", len(byDesignShapes))
	}
	for index, shape := range byDesignShapes {
		if shape.Name != wantShapes[index].Name || shape.Meaning != wantShapes[index].Meaning {
			t.Errorf("byDesignShapes[%d] = %+v, want %+v", index, shape, wantShapes[index])
		}
	}

	// The root ratchet test parses this file and collects every const spec
	// with exactly one name starting with ByDesign and one string literal
	// value. The same extraction must find exactly the three shapes.
	source, err := os.ReadFile("classify.go")
	if err != nil {
		t.Fatal(err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), "classify.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	ast.Inspect(file, func(node ast.Node) bool {
		decl, ok := node.(*ast.GenDecl)
		if !ok || decl.Tok != token.CONST {
			return true
		}
		for _, spec := range decl.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok || len(value.Names) != 1 || len(value.Values) != 1 || !strings.HasPrefix(value.Names[0].Name, "ByDesign") {
				continue
			}
			literal, ok := value.Values[0].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				continue
			}
			text, err := strconv.Unquote(literal.Value)
			if err == nil {
				found[value.Names[0].Name] = text
			}
		}
		return false
	})
	want := map[string]string{
		"ByDesignOperatorKnowledge": "operator-knowledge",
		"ByDesignWorldAction":       "world-action",
		"ByDesignHumanAuthority":    "human-authority",
	}
	if !reflect.DeepEqual(found, want) {
		t.Fatalf("ratchet extraction from classify.go = %v, want %v", found, want)
	}
}

func TestContractB1ByDesignValidateMessages(t *testing.T) {
	var nilDeclaration *ByDesignDeclaration
	if err := nilDeclaration.Validate(); err != nil {
		t.Fatalf("nil declaration Validate = %v, want nil", err)
	}
	if nilDeclaration.verified("anything") {
		t.Fatal("a nil declaration is never verified")
	}
	err := (&ByDesignDeclaration{Shape: "Operator-Knowledge", NextAction: "x"}).Validate()
	if err == nil || err.Error() != `by_design shape "Operator-Knowledge" is not one of operator-knowledge, world-action, human-authority` {
		t.Fatalf("unknown shape error = %v", err)
	}
	err = (&ByDesignDeclaration{Shape: ByDesignWorldAction, NextAction: " \t\n"}).Validate()
	if err == nil || err.Error() != "by_design declares no next-action text to verify: quote the exact words the product prints, or the block is out_of_band" {
		t.Fatalf("blank next action error = %v", err)
	}
	// The quote is matched untrimmed against stdout + "\n" + stderr.
	declaration := &ByDesignDeclaration{Shape: ByDesignWorldAction, NextAction: "tail\nhead"}
	if !declaration.verified("out tail\nhead err") {
		t.Fatal("a quote spanning the joined streams must verify")
	}
	padded := &ByDesignDeclaration{Shape: ByDesignWorldAction, NextAction: " edit the code "}
	if padded.verified("edit the code") {
		t.Fatal("the quote is not trimmed before matching")
	}
}

func TestContractB1DeclarationOutcomeReasons(t *testing.T) {
	declared := Observation{DeclaredDeadEnd: true, DeclaredByDesign: &ByDesignDeclaration{Shape: ByDesignWorldAction, NextAction: "free disk"}}
	deadEnd := map[string]DeadEndOutcome{
		BlockDeadEnd:       {Applied: true},
		NotABlock:          {Reason: "the invocation did not block, so there was no dead end to declare"},
		BlockInBand:        {Reason: "the product named a runnable continuation, so the declaration is stale and should be removed"},
		BlockSelfRecovered: {Reason: "the flow continued with no extra command"},
		BlockOutOfBand:     {Reason: "the block was classified out_of_band"},
		BlockByDesign:      {Reason: "the block was classified by_design"},
		"weird":            {Reason: "the block was classified weird"},
	}
	for class, want := range deadEnd {
		got := deadEndOutcome(declared, class)
		if got == nil || *got != want {
			t.Errorf("deadEndOutcome(%q) = %+v, want %+v", class, got, want)
		}
	}
	byDesign := map[string]ByDesignOutcome{
		BlockByDesign:      {Applied: true},
		NotABlock:          {Reason: "the invocation did not block, so there was nothing to exempt"},
		BlockInBand:        {Reason: "the product named a runnable continuation, and mechanical evidence outranks the declaration"},
		BlockSelfRecovered: {Reason: "the flow continued with no extra command"},
		BlockOutOfBand:     {Reason: "the declared next action is not in the emitted output, so the quote is not a quote"},
		BlockDeadEnd:       {Reason: "the declared next action is not in the emitted output, so the quote is not a quote"},
	}
	for class, want := range byDesign {
		want.Shape, want.NextAction = ByDesignWorldAction, "free disk"
		got := byDesignOutcome(declared, class)
		if got == nil || *got != want {
			t.Errorf("byDesignOutcome(%q) = %+v, want %+v", class, got, want)
		}
	}
	invalid := Observation{DeclaredByDesign: &ByDesignDeclaration{Shape: "nope", NextAction: "x"}}
	got := byDesignOutcome(invalid, BlockOutOfBand)
	if got == nil || got.Applied || got.Shape != "nope" || got.NextAction != "x" ||
		got.Reason != `by_design shape "nope" is not one of operator-knowledge, world-action, human-authority` {
		t.Fatalf("invalid declaration outcome = %+v", got)
	}
	// The class checks come before the validity check.
	if got := byDesignOutcome(invalid, BlockInBand); got.Reason != "the product named a runnable continuation, and mechanical evidence outranks the declaration" {
		t.Fatalf("in_band outcome of an invalid declaration = %+v", got)
	}
	if byDesignOutcome(Observation{}, BlockOutOfBand) != nil || deadEndOutcome(Observation{}, BlockDeadEnd) != nil {
		t.Fatal("undeclared observations carry no outcome")
	}
}

func TestContractB1RunnableCommandGrammar(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"lsh review", true},
		{"(lsh review)", true},
		{"[lsh review]", true},
		{"'lsh review'", true},
		{"`lsh review`", true},
		{"lsh review\r", true},
		{"\tlsh sync", true},
		{"lsh", false},
		{"lsh   ", false},
		{"/usr/local/bin/lsh review", false},
		{"lsh-bench run --binary x", false},
		{"see lsh.", false},
		{"xlsh review", false},
		{"LSH review", false},
		{"`lsh`", false},
		{"lsh 'review' start", false},
		{"lsh review --gate <>", false},
		{"lsh review <gate>`", false},
		{"lsh review`<gate>`", true},
		{"lsh <gate>) review", false},
		{"lsh review) <gate>", true},
		{"use lsh <x> or lsh status", true},
		{"use lsh status\nlsh <x>", true},
		{"use lsh <x>\nlsh", false},
		{"lsh review --lineage <a b>", true},
	}
	for _, testCase := range cases {
		if got := HasRunnableCommand(testCase.text); got != testCase.want {
			t.Errorf("HasRunnableCommand(%q) = %v, want %v", testCase.text, got, testCase.want)
		}
	}
}

func TestContractB1EnvelopeContinuationEdges(t *testing.T) {
	cases := []struct {
		stdout string
		want   bool
	}{
		{"  \n{\"next_action\":\"review.repair\"}\n ", true},
		{`[{"capture_operation":"review.capture-result"}]`, true},
		{`{"a":[{"b":{"recovery_operation":"x"}}]}`, true},
		{`{"next_action":" STOP "}`, false},
		{`{"next_action":"None"}`, false},
		{`{"next_action":"N/A"}`, false},
		{`{"next_action":"explicit-maintainer-action"}`, true},
		{`{"next_action":{"recovery_operation":"review.recover"}}`, true},
		{`{"next_action":7}`, false},
		{`{"execute":"lsh review status"}`, false},
		{`{"execute":{"next_action":"review.status"}}`, false},
		{`{"execute":{"operation":"review.status","command":"lsh review status --cwd ."}}`, true},
		{`{"execute":{"operation":"none","command":"lsh review status"}}`, false},
		{`{"execute":{"operation":"review.status","command":7}}`, false},
		{`"next_action"`, false},
		{``, false},
		{`{"next_action":"review.repair"} trailing`, false},
	}
	for _, testCase := range cases {
		if got := HasEnvelopeContinuation(testCase.stdout); got != testCase.want {
			t.Errorf("HasEnvelopeContinuation(%q) = %v, want %v", testCase.stdout, got, testCase.want)
		}
	}
}

func TestContractB1DeadExecuteTransitions(t *testing.T) {
	if got := DeadExecuteTransitions("not json"); got != nil {
		t.Fatalf("non-JSON = %#v, want nil", got)
	}
	if got := DeadExecuteTransitions(`{"execute":{"operation":"review.status","command":"lsh review status --cwd ."}}`); got != nil {
		t.Fatalf("runnable transition = %#v, want nil", got)
	}
	cases := map[string][]string{
		`{"execute":{"operation":"review.recover"}}`:                                 {`execute transition "review.recover" carries no runnable command (command: "")`},
		`{"execute":{"operation":"review.recover","command":7}}`:                     {`execute transition "review.recover" carries no runnable command (command: "")`},
		`[{"x":{"execute":{"operation":"review.validate","command":"lsh <gate>"}}}]`: {`execute transition "review.validate" carries no runnable command (command: "lsh <gate>")`},
		`{"execute":{"operation":"stop"}}`:                                           nil,
		`{"execute":{"command":"lsh"}}`:                                              nil,
		`{"execute":{"operation":"outer","inner":{"execute":{"operation":"inner"}}}}`: {
			`execute transition "inner" carries no runnable command (command: "")`,
			`execute transition "outer" carries no runnable command (command: "")`,
		},
	}
	for stdout, want := range cases {
		got := DeadExecuteTransitions(stdout)
		sort.Strings(got)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("DeadExecuteTransitions(%s) = %#v, want %#v", stdout, got, want)
		}
	}
}

func TestContractB1BlockAndUnsupportedRules(t *testing.T) {
	blocks := []struct {
		o    Observation
		want bool
	}{
		{Observation{Stdout: `{"delivery":" Disabled/Unmanaged ","allowed":false,"result":"invalidated"}`}, false},
		{Observation{ExitCode: 1, Stdout: `{"delivery":"disabled/unmanaged"}`}, true},
		{Observation{Stdout: `{"delivery":"unmanaged","allowed":false}`}, true},
		{Observation{Stdout: `{"allowed":true,"result":"deny"}`}, true},
		{Observation{Stdout: `{"allowed":"false"}`}, false},
		{Observation{Stdout: `{"action":" STOP "}`}, true},
		{Observation{Stdout: `{"result":"allow"}`}, false},
		{Observation{Stdout: `[{"allowed":false}]`}, false},
		{Observation{Stdout: `{"nested":{"allowed":false}}`}, false},
		{Observation{ExitCode: -1}, true},
	}
	for _, result := range []string{"invalidated", "scope-changed", "deny", "denied", "stop", "blocked", " CORRUPTED "} {
		blocks = append(blocks, struct {
			o    Observation
			want bool
		}{Observation{Stdout: `{"result":"` + result + `"}`}, true})
	}
	for _, testCase := range blocks {
		if got := IsBlock(testCase.o); got != testCase.want {
			t.Errorf("IsBlock(%+v) = %v, want %v", testCase.o, got, testCase.want)
		}
	}

	unsupported := []struct {
		stdout, stderr string
		want           bool
	}{
		{"", `Error: unknown review command "frobnicate"`, true},
		{"", "flag provided but not defined: -x", true},
		{"", "Unknown Shorthand Flag: 'q'", true},
		{"", "unknown option --x", true},
		{"", `unknown review operation "x"`, true},
		{"", "unrecognized argument", true},
		{"", `unexpected positional argument "x"`, true},
		{"", `unknown flag-name "--x"`, true},
		{"Error: unknown command \"x\"", "", true},
		{"", "Error: unknown command \"x\" for lsh", false},
		{"ok\nError: unknown command", "", false},
		{"the docs mention an unknown option here", "", true},
		{"", "unknown command", false},
	}
	for _, testCase := range unsupported {
		o := Observation{Stdout: testCase.stdout, Stderr: testCase.stderr}
		if got := IsUnsupported(o); got != testCase.want {
			t.Errorf("IsUnsupported(stdout=%q, stderr=%q) = %v, want %v", testCase.stdout, testCase.stderr, got, testCase.want)
		}
	}
	// Unsupported text wins over a non-zero exit and over a denial.
	if IsBlock(Observation{ExitCode: 2, Stderr: "flag provided but not defined: -x"}) {
		t.Fatal("unsupported output is never a block")
	}
}

func TestContractB1ClassifyOrder(t *testing.T) {
	valid := &ByDesignDeclaration{Shape: ByDesignHumanAuthority, NextAction: "ask a maintainer"}
	cases := []struct {
		name string
		o    Observation
		want string
	}{
		{"by_design outranks a dead_end declaration", Observation{ExitCode: 1, Stderr: "Error: ask a maintainer", DeclaredDeadEnd: true, DeclaredByDesign: valid}, BlockByDesign},
		{"unverified by_design falls to dead_end", Observation{ExitCode: 1, Stderr: "Error: no", DeclaredDeadEnd: true, DeclaredByDesign: valid}, BlockDeadEnd},
		{"quote found on stdout", Observation{ExitCode: 1, Stdout: "ask a maintainer", DeclaredByDesign: valid}, BlockByDesign},
		{"envelope continuation outranks by_design", Observation{ExitCode: 1, Stdout: `{"next_action":"review.repair","hint":"ask a maintainer"}`, DeclaredByDesign: valid}, BlockInBand},
		{"runnable command on stdout", Observation{ExitCode: 1, Stdout: "try lsh review status"}, BlockInBand},
		{"self recovered outranks by_design", Observation{ExitCode: 1, SelfRecovered: true, DeclaredByDesign: valid, Stderr: "ask a maintainer"}, BlockSelfRecovered},
		{"self recovered needs a block", Observation{SelfRecovered: true}, NotABlock},
		{"zero exit denial with nothing named", Observation{Stdout: `{"allowed":false}`}, BlockOutOfBand},
	}
	for _, testCase := range cases {
		if got := Classify(contractB1Captured(testCase.o)); got != testCase.want {
			t.Errorf("%s: Classify = %q, want %q", testCase.name, got, testCase.want)
		}
	}
}

func TestContractB1ArgvHelpers(t *testing.T) {
	manual := []struct {
		args []string
		want bool
	}{
		{[]string{"maintainer-authorization", "token"}, true},
		{[]string{"maintainer-authorization=token"}, true},
		{[]string{"---maintainer-authorization", "token"}, false},
		{[]string{"--maintainer-authorization=", "--maintainer-authorization", "token"}, false},
		{[]string{"--maintainer-authorization", " ", "--maintainer-authorization", "token"}, false},
		{[]string{"--maintainer-authorization", "--lineage"}, true},
		{[]string{"--maintainer-authorization=  "}, false},
		{nil, false},
	}
	for _, testCase := range manual {
		if got := hasManualAuthorization(testCase.args); got != testCase.want {
			t.Errorf("hasManualAuthorization(%q) = %v, want %v", testCase.args, got, testCase.want)
		}
	}
	capture := []struct {
		args []string
		want bool
	}{
		{[]string{"review", "capture-result"}, true},
		{[]string{"review", "capture-result", "--preflight=true"}, false},
		{[]string{"review", "capture-result", "-preflight"}, true},
		{[]string{"review", "capture-result", "--preflight=false"}, true},
		{[]string{"review"}, false},
		{[]string{"--cwd", "x", "review", "capture-result"}, false},
	}
	for _, testCase := range capture {
		if got := isCaptureResult(testCase.args); got != testCase.want {
			t.Errorf("isCaptureResult(%q) = %v, want %v", testCase.args, got, testCase.want)
		}
	}
	notices := strings.Join([]string{
		"without asking, because this session has no terminal to answer on",
		"could not read an answer, so it reviewed this change",
		"did not recognize that answer, so it reviewed this change",
		"without asking, because this session has no terminal to answer on",
	}, "\n")
	if got := countConsentNotices(notices); got != 4 {
		t.Fatalf("countConsentNotices = %d, want 4", got)
	}
	if got := joinArgs([]string{"review", "", "a b"}); got != "review  a b" {
		t.Fatalf("joinArgs = %q", got)
	}
}

func TestContractB1BlockMessage(t *testing.T) {
	long := strings.Repeat("x", 300)
	cases := []struct {
		name string
		o    Observation
		want string
	}{
		{"stderr first non-empty line, trimmed", Observation{Stderr: "\n \t\n  Error: boom \r\nmore", Stdout: `{"result":"deny"}`}, "Error: boom"},
		{"stderr brace falls through to the envelope", Observation{Stderr: "{\n\"x\":1\n}", Stdout: `{"result":"deny","reason":"why"}`}, "deny: why"},
		{"result only", Observation{Stdout: `{"result":"deny"}`}, "deny"},
		{"reason only", Observation{Stdout: `{"reason":"why"}`}, "why"},
		{"empty result string still counts", Observation{Stdout: `{"result":"","reason":"why"}`}, ": why"},
		{"empty result alone", Observation{Stdout: `{"result":""}`, StdoutCaptured: true, StderrCaptured: true}, ""},
		{"non-string result falls to stdout line", Observation{Stdout: `{"result":7}`}, `{"result":7}`},
		{"pretty JSON without result prints its brace", Observation{Stdout: "{\n  \"ok\": true\n}"}, "{"},
		{"stdout prose", Observation{Stdout: "\n\nplain words\n"}, "plain words"},
		{"truncated to 240 bytes", Observation{Stderr: long}, long[:240]},
		{"not captured", Observation{StdoutCaptured: true}, "(output not captured: the stream was a character device and was passed through untouched)"},
		{"nothing at all", Observation{StdoutCaptured: true, StderrCaptured: true}, "(no message emitted)"},
		{"invalid UTF-8 becomes the replacement rune", Observation{Stderr: "a\xffb"}, "a�b"},
	}
	for _, testCase := range cases {
		if got := blockMessage(testCase.o); got != testCase.want {
			t.Errorf("%s: blockMessage = %q, want %q", testCase.name, got, testCase.want)
		}
	}
	if got := firstLine("", " \n", "second\nthird"); got != "second" {
		t.Fatalf("firstLine across candidates = %q", got)
	}
	if got := firstLine(); got != "" {
		t.Fatalf("firstLine() = %q", got)
	}
	if got := firstLine("  x "); got != " x" {
		t.Fatalf("firstLine trims only space, tab and CR, got %q", got)
	}
	multibyte := strings.Repeat("é", 130)
	if got := firstLine(multibyte); got != multibyte[:240] || len(got) != 240 {
		t.Fatalf("firstLine cuts at 240 bytes even inside a rune, got %d bytes", len(got))
	}
}

func TestContractB1ObserveRecordsAndRecovery(t *testing.T) {
	accumulator := newAccumulator()
	git := 4
	first := accumulator.observe("s1", Observation{
		Args: []string{"review", "start"}, Stdout: "12345", Stderr: "hidden",
		StdoutCaptured: false, StderrCaptured: false,
	}, &git, true)
	if first.Sequence != 1 || first.Step != "s1" || first.StdoutBytes != 5 || first.StderrBytes != 0 ||
		first.GitCalls != &git || !first.ModelRun || first.Block != NotABlock || first.Message != "" || first.Prompts != 0 {
		t.Fatalf("first record = %+v", first)
	}
	if len(accumulator.records) != 0 {
		t.Fatal("observe must not append to the record list; the caller does")
	}

	// A block, an unsupported step, a self-recovered block, a second block,
	// then the flow resumes: recovery counts every command after the first
	// pending block up to and including the resuming one.
	block := accumulator.observe("s2", contractB1Captured(Observation{ExitCode: 1, Stderr: "Error: stuck\n"}), nil, false)
	if block.Block != BlockOutOfBand || block.Message != "Error: stuck" {
		t.Fatalf("block record = %+v", block)
	}
	unsupported := accumulator.observe("s3", contractB1Captured(Observation{
		ExitCode: 2, Stderr: "flag provided but not defined: -x",
		DeclaredDeadEnd:  true,
		DeclaredByDesign: &ByDesignDeclaration{Shape: ByDesignWorldAction, NextAction: "y"},
	}), nil, false)
	unsupportedReason := "this build lacks that CLI surface, so the step recorded `unsupported` rather than a block"
	if !unsupported.Unsupported || unsupported.Block != "" || unsupported.Message != "flag provided but not defined: -x" ||
		unsupported.ByDesign == nil || unsupported.ByDesign.Applied || unsupported.ByDesign.Reason != unsupportedReason ||
		unsupported.ByDesign.Shape != ByDesignWorldAction || unsupported.ByDesign.NextAction != "y" ||
		unsupported.DeadEnd == nil || unsupported.DeadEnd.Applied || unsupported.DeadEnd.Reason != unsupportedReason {
		t.Fatalf("unsupported record = %+v (by_design %+v, dead_end %+v)", unsupported, unsupported.ByDesign, unsupported.DeadEnd)
	}
	self := accumulator.observe("s4", contractB1Captured(Observation{ExitCode: 1, SelfRecovered: true}), nil, false)
	if self.Block != BlockSelfRecovered || self.Message != "(no message emitted)" {
		t.Fatalf("self-recovered record = %+v", self)
	}
	accumulator.observe("s5", contractB1Captured(Observation{ExitCode: 1, Stderr: "again"}), nil, false)
	resumed := accumulator.observe("s6", contractB1Captured(Observation{
		Stdout: `{"x":{"execute":{"operation":"review.recover","command":""}}}`,
		Stderr: "lsh reviewed this change without asking, because this session has no terminal to answer on.",
	}), nil, false)
	if resumed.Block != NotABlock || resumed.Prompts != 1 {
		t.Fatalf("resumed record = %+v", resumed)
	}
	if accumulator.recoveryRoundTrips != 4 {
		t.Fatalf("recovery round trips = %d, want 4 (commands 3..6 after the block at 2)", accumulator.recoveryRoundTrips)
	}
	want := []string{`s6: execute transition "review.recover" carries no runnable command (command: "")`}
	if !reflect.DeepEqual(accumulator.deadTransitions, want) {
		t.Fatalf("dead transitions = %#v, want %#v", accumulator.deadTransitions, want)
	}

	set := accumulator.metrics("")
	wantBlocks := BlockCounts{SelfRecovered: 1, OutOfBand: 2}
	if set.Blocks != wantBlocks {
		t.Fatalf("blocks = %+v, want %+v", set.Blocks, wantBlocks)
	}
	if set.HumanSurfaceBytes.Value != nil || set.HumanSurfaceBytes.Note != "stderr was a terminal for at least one invocation and was passed through untouched rather than teed" {
		t.Fatalf("human surface = %+v", set.HumanSurfaceBytes)
	}
	if *set.GitSubprocesses.Value != 4 || *set.ModelRuns.Value != 1 || *set.CommandsToCompletion.Value != 6 || *set.HumanPrompts.Value != 1 {
		t.Fatalf("metrics = %+v", set)
	}

	// A self-recovered block does not open a recovery window.
	quiet := newAccumulator()
	quiet.observe("a", contractB1Captured(Observation{ExitCode: 1, SelfRecovered: true}), nil, false)
	quiet.observe("b", contractB1Captured(Observation{}), nil, false)
	if quiet.recoveryRoundTrips != 0 {
		t.Fatalf("self-recovered block opened a recovery window: %d", quiet.recoveryRoundTrips)
	}
}

func TestContractB1MetricsLabels(t *testing.T) {
	empty := newAccumulator().metrics("")
	encoded, err := json.Marshal(empty)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"human_prompts":{"value":0,"derivation":"measured","note":"non-TTY run: counts the consent-skipped stderr notice, i.e. times the flow WOULD have asked a human"},` +
		`"manual_tokens":{"value":0,"derivation":"measured","note":"invocations carrying a hand-assembled --maintainer-authorization value"},` +
		`"commands_to_completion":{"value":0,"derivation":"measured"},` +
		`"blocks":{"self_recovered":0,"in_band":0,"out_of_band":0,"by_design":0,"dead_end":0},"blocks_derivation":"measured",` +
		`"recovery_round_trips":{"value":0,"derivation":"measured"},` +
		`"model_runs":{"value":0,"derivation":"measured"},` +
		`"human_surface_bytes":{"value":0,"derivation":"measured"},` +
		`"git_subprocesses":{"value":null,"derivation":"unobservable","note":"GIT_TRACE was not under this mode's control"}}`
	if string(encoded) != want {
		t.Fatalf("empty metrics =\n%s\nwant\n%s", encoded, want)
	}
	observed := newAccumulator()
	observed.observe("x", contractB1Captured(Observation{}), contractB1Int(0), false)
	set := observed.metrics("a proxy note")
	if set.ModelRuns.Derivation != DerivedProxy || set.ModelRuns.Note != "a proxy note" {
		t.Fatalf("model runs = %+v", set.ModelRuns)
	}
	if set.GitSubprocesses.Note != "informational, not one of the seven dimensions: GIT_TRACE built-in lines; a lower bound if the build ever uses an in-process git" ||
		set.GitSubprocesses.Derivation != DerivedMeasured || *set.GitSubprocesses.Value != 0 {
		t.Fatalf("git = %+v", set.GitSubprocesses)
	}
	if got := (BlockCounts{1, 2, 3, 4, 5}).Total(); got != 15 {
		t.Fatalf("Total = %d", got)
	}
}

func TestContractB1AggregateDetails(t *testing.T) {
	full := func(status string, value int) JourneyResult {
		return JourneyResult{Status: status, Metrics: MetricSet{
			HumanPrompts: measured(value), ManualTokens: measured(value), CommandsToCompletion: measured(value),
			Blocks: BlockCounts{SelfRecovered: value}, RecoveryRoundTrips: measured(value),
			ModelRuns: measured(value), HumanSurfaceBytes: measured(value), GitSubprocesses: measured(value),
		}}
	}
	sparse := JourneyResult{Status: "", Metrics: MetricSet{HumanSurfaceBytes: measured(1), GitSubprocesses: measured(1)}}
	totals, counted, unsupported, failed := aggregate([]JourneyResult{full(StatusCompleted, 2), sparse, full("weird", 3)})
	if counted != 3 || unsupported != 0 || failed != 0 {
		t.Fatalf("any status other than unsupported or failed is counted: %d/%d/%d", counted, unsupported, failed)
	}
	if *totals.HumanPrompts.Value != 5 || *totals.HumanSurfaceBytes.Value != 6 || totals.Blocks.SelfRecovered != 5 {
		t.Fatalf("a null non-poisoning dimension is skipped: %+v", totals)
	}
	encoded, _ := json.Marshal(totals.HumanPrompts)
	if string(encoded) != `{"value":5,"derivation":"measured"}` || totals.BlocksDerivation != DerivedMeasured {
		t.Fatalf("totals carry no notes: %s", encoded)
	}

	poisoned := full(StatusCompleted, 1)
	poisoned.Metrics.HumanSurfaceBytes = unobservable("x")
	poisoned.Metrics.GitSubprocesses = unobservable("y")
	totals, _, _, _ = aggregate([]JourneyResult{poisoned, full(StatusCompleted, 1)})
	if totals.HumanSurfaceBytes.Value != nil || totals.HumanSurfaceBytes.Note != "at least one journey could not capture stderr" ||
		totals.HumanSurfaceBytes.Derivation != DerivedUnobservable {
		t.Fatalf("surface = %+v", totals.HumanSurfaceBytes)
	}
	if totals.GitSubprocesses.Value != nil || totals.GitSubprocesses.Note != "at least one journey could not observe git invocations" {
		t.Fatalf("git = %+v", totals.GitSubprocesses)
	}

	first, second, blank := full(StatusCompleted, 1), full(StatusCompleted, 1), full(StatusCompleted, 1)
	first.Metrics.ModelRuns = proxy(1, "first")
	second.Metrics.ModelRuns = proxy(1, "second")
	blank.Metrics.ModelRuns = proxy(1, "")
	totals, _, _, _ = aggregate([]JourneyResult{first, second})
	if totals.ModelRuns.Derivation != DerivedProxy || totals.ModelRuns.Note != "second" || *totals.ModelRuns.Value != 2 {
		t.Fatalf("the last proxy note wins: %+v", totals.ModelRuns)
	}
	totals, _, _, _ = aggregate([]JourneyResult{first, blank})
	if totals.ModelRuns.Derivation != DerivedMeasured || totals.ModelRuns.Note != "" {
		t.Fatalf("a trailing proxy with an empty note erases the label: %+v", totals.ModelRuns)
	}
	totals, counted, _, _ = aggregate(nil)
	if counted != 0 || *totals.CommandsToCompletion.Value != 0 || *totals.GitSubprocesses.Value != 0 {
		t.Fatalf("empty aggregate = %+v", totals)
	}
}

func TestContractB1SortJourneys(t *testing.T) {
	journeys := []JourneyResult{
		{ID: "b", Axis: "zeta"}, {ID: "z"}, {ID: "a", Axis: "alpha"},
		{ID: "a", Title: "first"}, {ID: "a", Axis: "zeta"}, {ID: "a", Title: "second"},
	}
	sortJourneys(journeys)
	got := []string{}
	for _, journey := range journeys {
		got = append(got, journey.Axis+"/"+journey.ID+"/"+journey.Title)
	}
	want := []string{"/a/first", "/a/second", "/z/", "alpha/a/", "zeta/a/", "zeta/b/"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sorted = %v, want %v", got, want)
	}
}

func TestContractB1ResultsJSONLayout(t *testing.T) {
	minimal, err := json.MarshalIndent(Results{}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	dimension := `{
      "value": null,
      "derivation": ""
    }`
	want := `{
  "schema": "",
  "mode": "",
  "binary": "",
  "binary_version": "",
  "journeys": null,
  "totals": {
    "human_prompts": ` + dimension + `,
    "manual_tokens": ` + dimension + `,
    "commands_to_completion": ` + dimension + `,
    "blocks": {
      "self_recovered": 0,
      "in_band": 0,
      "out_of_band": 0,
      "by_design": 0,
      "dead_end": 0
    },
    "blocks_derivation": "",
    "recovery_round_trips": ` + dimension + `,
    "model_runs": ` + dimension + `,
    "human_surface_bytes": ` + dimension + `,
    "git_subprocesses": ` + dimension + `
  },
  "journeys_counted": 0,
  "journeys_unsupported": 0,
  "journeys_failed": 0
}`
	if string(minimal) != want {
		t.Fatalf("zero Results =\n%s\nwant\n%s", minimal, want)
	}

	empty := []string{}
	full := Results{
		Schema: "s", Mode: "m", Binary: "b", BinaryVersion: "v",
		RequestedSelectors: []string{"j1"}, ResolvedIDs: &empty, RunStatus: "failed", FailureReason: "r",
		Journeys: []JourneyResult{{
			ID: "i", Title: "t", Axis: "a", Source: "src", Status: "st", UnsupportedSteps: []string{"u"}, FailureReason: "f",
			Commands: []CommandRecord{{
				Sequence: 1, Step: "p", Args: []string{"<x>"}, ExitCode: 2, StderrBytes: 3, StdoutBytes: 4, Block: "b",
				ByDesign: &ByDesignOutcome{Shape: "s", NextAction: "n", Applied: true, Reason: "r"},
				DeadEnd:  &DeadEndOutcome{Applied: false, Reason: "d"}, Unsupported: true, ModelRun: true,
				ManualToken: true, Prompts: 5, GitCalls: contractB1Int(0), Message: "m",
			}},
		}},
		CoreJourneys: 7,
		Axes:         []AxisRecord{{Name: "n", Title: "t", BlackBox: true, Properties: []string{"p"}, JourneyIDs: []string{"j"}}},
		Notes:        []string{"note"},
	}
	encoded, err := json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	wantFull := `{"schema":"s","mode":"m","binary":"b","binary_version":"v","requested_selectors":["j1"],"resolved_ids":[],"run_status":"failed","failure_reason":"r",` +
		`"journeys":[{"id":"i","title":"t","axis":"a","source":"src","status":"st","unsupported_steps":["u"],"failure_reason":"f","metrics":`
	if !strings.HasPrefix(string(encoded), wantFull) {
		t.Fatalf("results prefix =\n%s", encoded)
	}
	wantCommand := `"commands":[{"sequence":1,"step":"p","args":["` + "\\u003cx\\u003e" + `"],"exit_code":2,"stderr_bytes":3,"stdout_bytes":4,"block":"b",` +
		`"by_design":{"shape":"s","next_action":"n","applied":true,"reason":"r"},"dead_end":{"applied":false,"reason":"d"},` +
		`"unsupported":true,"model_run":true,"manual_token":true,"prompts":5,"git_calls":0,"message":"m"}]}]`
	if !strings.Contains(string(encoded), wantCommand) {
		t.Fatalf("command layout missing from\n%s", encoded)
	}
	wantTail := `"journeys_counted":0,"journeys_unsupported":0,"journeys_failed":0,"core_journeys":7,` +
		`"axes":[{"name":"n","title":"t","black_box":true,"properties":["p"],"journey_ids":["j"]}],"notes":["note"]}`
	if !strings.HasSuffix(string(encoded), wantTail) {
		t.Fatalf("results suffix =\n%s", encoded)
	}
	bare, _ := json.Marshal(CommandRecord{})
	if string(bare) != `{"sequence":0,"args":null,"exit_code":0,"stderr_bytes":0,"stdout_bytes":0}` {
		t.Fatalf("bare command = %s", bare)
	}
	bareJourney, _ := json.Marshal(JourneyResult{})
	if !strings.HasPrefix(string(bareJourney), `{"id":"","title":"","status":"","metrics":{`) || !strings.HasSuffix(string(bareJourney), `,"commands":null}`) {
		t.Fatalf("bare journey = %s", bareJourney)
	}

	// The checked-in driven results file is exactly what this layout writes.
	content, err := os.ReadFile("results.json")
	if err != nil {
		t.Fatal(err)
	}
	var results Results
	if err := json.Unmarshal(content, &results); err != nil {
		t.Fatal(err)
	}
	again, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(append(again, '\n'), content) {
		t.Fatal("results.json does not round-trip byte for byte through Results")
	}
}

func TestContractB1SessionRecordFormat(t *testing.T) {
	encoded, err := json.Marshal(SessionRecord{
		Sequence: 0, TimestampNanos: 42, Argv: []string{"review", "<x>&"}, Cwd: "/w", ExitCode: 1,
		Stdout: "o", Stderr: "e", StdoutCaptured: true, StderrCaptured: false, Envelope: "json", GitCalls: contractB1Int(3),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"sequence":0,"timestamp_nanos":42,"argv":["review","` + "\\u003cx\\u003e\\u0026" + `"],"cwd":"/w","exit_code":1,"stdout":"o","stderr":"e","stdout_captured":true,"stderr_captured":false,"envelope":"json","git_calls":3}`
	if string(encoded) != want {
		t.Fatalf("session record =\n%s\nwant\n%s", encoded, want)
	}
	bare, _ := json.Marshal(SessionRecord{})
	if string(bare) != `{"sequence":0,"timestamp_nanos":0,"argv":null,"cwd":"","exit_code":0,"stdout":"","stderr":"","stdout_captured":false,"stderr_captured":false,"envelope":""}` {
		t.Fatalf("bare session record = %s", bare)
	}

	envelopes := map[string]string{
		`{"schema":"lsh.review-mode/v1"}`:           "lsh.review-mode/v1",
		` {"schema":"other/v9","operation":"x"} `:   "other/v9",
		`{"schema":5,"operation":"review/abandon"}`: "review/abandon",
		`{"operation":"review/abandon"}`:            "review/abandon",
		`{"state":"approved"}`:                      "json",
		`[1,2]`:                                     "",
		`plain text`:                                "",
		``:                                          "",
		`{"schema":"lsh.review-gate-result/v1"} extra`: "",
	}
	for stdout, want := range envelopes {
		if got := envelopeName(stdout); got != want {
			t.Errorf("envelopeName(%q) = %q, want %q", stdout, got, want)
		}
	}
	wantKnown := []string{
		"lsh.review-gate-result/v1", "lsh.review-integration.status/v2", "lsh.review-capture-preflight/v1",
		"lsh.review-result-artifact/v2", "lsh.review-verification-evidence/v2", "lsh.review-mode/v1", "lsh.review-mode-status/v1",
	}
	if !reflect.DeepEqual(knownEnvelopes, wantKnown) {
		t.Fatalf("knownEnvelopes = %v", knownEnvelopes)
	}
	if got := shellQuote("it's a /path"); got != `'it'\''s a /path'` {
		t.Fatalf("shellQuote = %s", got)
	}
}

func TestContractB1ReadSession(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "s.jsonl")
	content := `{"sequence":9,"timestamp_nanos":30,"argv":["c"],"unknown":true}` + "\n" +
		"   \n" +
		`{"timestamp_nanos":10,"argv":["a"]}` + "\r\n" +
		`{"timestamp_nanos":30,"argv":["d"]}` + "\n\n" +
		`  {"timestamp_nanos":20,"argv":["b"]}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	records, err := readSession(path)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, record := range records {
		got = append(got, record.Argv[0]+strconv.Itoa(record.Sequence))
	}
	if !reflect.DeepEqual(got, []string{"a1", "b2", "c3", "d4"}) {
		t.Fatalf("order = %v", got)
	}

	if err := os.WriteFile(path, []byte("\n{\"argv\":[]}\n\nnot json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = readSession(path)
	if err == nil || !strings.HasPrefix(err.Error(), "session line 2: invalid character 'o' in literal null") {
		t.Fatalf("bad line error = %v", err)
	}
	if err := os.WriteFile(path, []byte(" \n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readSession(path); err == nil || err.Error() != "session contains no recorded invocations" {
		t.Fatalf("empty session error = %v", err)
	}
	if _, err := readSession(filepath.Join(dir, "missing")); !os.IsNotExist(err) {
		t.Fatalf("missing session error = %v", err)
	}
}

func TestContractB1AnalyzeSession(t *testing.T) {
	result := analyzeSession([]SessionRecord{
		{Argv: []string{"review", "status"}, Stdout: `{"execute":{"operation":"review.recover"}}`, StdoutCaptured: true, StderrCaptured: true, GitCalls: contractB1Int(2)},
		{Argv: []string{"review", "x", "--bogus"}, ExitCode: 2, Stderr: "flag provided but not defined: -bogus", StdoutCaptured: true, StderrCaptured: true, GitCalls: contractB1Int(1)},
	})
	if result.ID != "observed-session" || result.Title != "Observed agent session" ||
		result.Source != "recorded through the lsh-bench shim" || result.Status != StatusCompleted || result.FailureReason != "" {
		t.Fatalf("identity = %+v", result)
	}
	if !reflect.DeepEqual(result.UnsupportedSteps, []string{"review x --bogus"}) {
		t.Fatalf("unsupported steps = %v", result.UnsupportedSteps)
	}
	if len(result.Commands) != 2 || result.Commands[0].Step != "review status" || result.Commands[1].Sequence != 2 || !result.Commands[1].Unsupported {
		t.Fatalf("commands = %+v", result.Commands)
	}
	if result.Metrics.ModelRuns.Derivation != DerivedProxy || result.Metrics.ModelRuns.Note !=
		"NOT a measurement: the agent's model calls never cross the process boundary. This counts `review capture-result` invocations (one per lens run, plus recaptures) as a stand-in." {
		t.Fatalf("model runs = %+v", result.Metrics.ModelRuns)
	}
	if *result.Metrics.GitSubprocesses.Value != 3 {
		t.Fatalf("git = %+v", result.Metrics.GitSubprocesses)
	}
	empty := analyzeSession(nil)
	if empty.Commands != nil || empty.UnsupportedSteps != nil || *empty.Metrics.CommandsToCompletion.Value != 0 {
		t.Fatalf("empty analysis = %+v", empty)
	}
}

func TestContractB1SetupRecording(t *testing.T) {
	dir := t.TempDir()
	realBinary := filepath.Join(dir, "real lsh")
	if err := os.WriteFile(realBinary, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "session.jsonl")
	if err := os.WriteFile(out, []byte("old content\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var setupErr error
	printed := contractB1CaptureStdout(t, func() { setupErr = setupRecording(realBinary, out) })
	if setupErr != nil {
		t.Fatal(setupErr)
	}
	shimDir := out + ".shim"
	script, err := os.ReadFile(filepath.Join(shimDir, "lsh"))
	if err != nil {
		t.Fatal(err)
	}
	wantScript := "#!/bin/sh\nexec " + shellQuote(self) + " __shim --real " + shellQuote(realBinary) + " --log " + shellQuote(out) + " -- \"$@\"\n"
	if string(script) != wantScript {
		t.Fatalf("shim =\n%s\nwant\n%s", script, wantScript)
	}
	if info, _ := os.Stat(filepath.Join(shimDir, "lsh")); info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("shim mode = %v", info.Mode())
	}
	if content, _ := os.ReadFile(out); len(content) != 0 {
		t.Fatalf("session log must be truncated, got %q", content)
	}
	if info, err := os.Stat(out + ".gittrace"); err != nil || !info.IsDir() {
		t.Fatalf("trace dir: %v", err)
	}
	wantPrinted := "Recording shim ready.\n\n" +
		"1. Put the shim first on PATH in the shell your agent runs in:\n\n" +
		"   export PATH=" + shimDir + ":$PATH\n\n" +
		"   (fish: set -gx PATH " + shimDir + " $PATH)\n\n" +
		"2. Run your agent through the testing guide as usual. Every lsh\n" +
		"   invocation is appended to:\n\n   " + out + "\n\n" +
		"3. When the session is over, compute the friction dimensions:\n\n" +
		"   " + self + " analyze --session " + out + " --out results-observed.json\n\n" +
		"The shim delegates to " + realBinary + " and preserves argv, stdin, stdout, stderr and\n" +
		"the exit code exactly. Terminal streams are passed through untouched\n" +
		"rather than teed, so the product's own interactivity detection is\n" +
		"unchanged; the affected dimension is reported as null, never guessed.\n"
	if printed != wantPrinted {
		t.Fatalf("printed =\n%s\nwant\n%s", printed, wantPrinted)
	}

	var missingErr error
	printed = contractB1CaptureStdout(t, func() { missingErr = setupRecording(filepath.Join(dir, "absent"), out) })
	if missingErr == nil || !strings.HasPrefix(missingErr.Error(), "real binary: ") || !os.IsNotExist(contractB1Unwrap(missingErr)) || printed != "" {
		t.Fatalf("missing binary: err=%v printed=%q", missingErr, printed)
	}
}

func contractB1Unwrap(err error) error {
	for {
		unwrapper, ok := err.(interface{ Unwrap() error })
		if !ok || unwrapper.Unwrap() == nil {
			return err
		}
		err = unwrapper.Unwrap()
	}
}

func TestContractB1RunShim(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	script := "#!/bin/sh\n" +
		"printf 'out:%s|' \"$@\"\n" +
		"printf 'err\\n' >&2\n" +
		"if [ -n \"$GIT_TRACE\" ] && [ \"$GIT_TRACE\" != keep ]; then\n" +
		"  printf 'trace: built-in: git status\\ntrace: exec: git x\\ntrace: run_command: git y\\n' >> \"$GIT_TRACE\"\n" +
		"fi\n" +
		"exit 3\n"
	if err := os.WriteFile(real, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "session.jsonl")
	if err := os.MkdirAll(logPath+".gittrace", 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_TRACE", "")

	var code int
	stdout, stderr := contractB1Streams(t, func() { code = runShim(real, logPath, []string{"a b", "{\"schema\":1}"}) })
	if code != 3 || stdout != "out:a b|out:{\"schema\":1}|" || stderr != "err\n" {
		t.Fatalf("shim passthrough: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	records := contractB1ReadLog(t, logPath)
	if len(records) != 1 {
		t.Fatalf("records = %v", records)
	}
	record := records[0]
	cwd, _ := os.Getwd()
	if record["sequence"] != float64(0) || record["exit_code"] != float64(3) || record["stdout"] != stdout ||
		record["stderr"] != "err\n" || record["stdout_captured"] != true || record["stderr_captured"] != true ||
		record["cwd"] != cwd || record["envelope"] != "" || record["git_calls"] != float64(2) {
		t.Fatalf("record = %v", record)
	}
	if !reflect.DeepEqual(record["argv"], []any{"a b", "{\"schema\":1}"}) {
		t.Fatalf("argv = %v", record["argv"])
	}
	if timestamp, ok := record["timestamp_nanos"].(float64); !ok || timestamp <= 0 {
		t.Fatalf("timestamp = %v", record["timestamp_nanos"])
	}
	if entries, _ := os.ReadDir(logPath + ".gittrace"); len(entries) != 0 {
		t.Fatalf("trace files left behind: %v", entries)
	}

	// A caller-provided GIT_TRACE is left alone and nothing is counted.
	t.Setenv("GIT_TRACE", "keep")
	contractB1Streams(t, func() { runShim(real, logPath, nil) })
	records = contractB1ReadLog(t, logPath)
	if _, present := records[1]["git_calls"]; present || records[1]["argv"] != nil {
		t.Fatalf("second record = %v", records[1])
	}

	// A terminal stream is passed through and not captured.
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer devNull.Close()
	_, stderr = contractB1Streams(t, func() {
		os.Stdout = devNull
		runShim(real, logPath, []string{"x"})
	})
	records = contractB1ReadLog(t, logPath)
	if records[2]["stdout_captured"] != false || records[2]["stdout"] != "" || records[2]["stderr_captured"] != true || stderr != "err\n" {
		t.Fatalf("char device record = %v", records[2])
	}

	// A binary that cannot run at all exits 126 and still records.
	t.Setenv("GIT_TRACE", "")
	_, stderr = contractB1Streams(t, func() { code = runShim(filepath.Join(dir, "absent"), logPath, []string{"y"}) })
	records = contractB1ReadLog(t, logPath)
	last := records[3]
	if code != 126 || !strings.HasPrefix(stderr, "lsh-bench shim: ") || last["exit_code"] != float64(126) || last["stderr"] != "" {
		t.Fatalf("unrunnable binary: code=%d stderr=%q record=%v", code, stderr, last)
	}
	if _, present := last["git_calls"]; present {
		t.Fatalf("a trace file that was never written counts nothing: %v", last)
	}
	if got := countTrace(filepath.Join(dir, "absent")); got != nil {
		t.Fatalf("countTrace(missing) = %v", *got)
	}
}

func TestContractB1AppendAndLock(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "nested-missing", "log")
	appendSessionRecord(logPath, SessionRecord{})
	if _, err := os.Stat(logPath); !os.IsNotExist(err) {
		t.Fatalf("an unopenable log is skipped silently, stat err = %v", err)
	}
	logPath = filepath.Join(dir, "log")
	var wait sync.WaitGroup
	for index := 0; index < 20; index++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			appendSessionRecord(logPath, SessionRecord{TimestampNanos: int64(index), Stdout: strings.Repeat("y", 8192)})
		}(index)
	}
	wait.Wait()
	content, _ := os.ReadFile(logPath)
	if !strings.HasSuffix(string(content), "}\n") || len(contractB1ReadLog(t, logPath)) != 20 {
		t.Fatal("concurrent appends must each land as one whole line")
	}
	if info, _ := os.Stat(logPath); info.Mode().Perm() != 0o644&^contractB1Umask(t) {
		t.Fatalf("log mode = %v", info.Mode().Perm())
	}

	file, err := os.Open(logPath)
	if err != nil {
		t.Fatal(err)
	}
	unlock := lockFile(file)
	unlock()
	_ = file.Close()
	lockFile(file)() // a closed file cannot be locked; the unlock is a no-op
}

func contractB1Umask(t *testing.T) os.FileMode {
	t.Helper()
	probe := filepath.Join(t.TempDir(), "probe")
	if err := os.WriteFile(probe, nil, 0o777); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(probe)
	if err != nil {
		t.Fatal(err)
	}
	return 0o777 &^ info.Mode().Perm()
}
