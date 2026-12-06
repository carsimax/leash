package guard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const surfacesHeading = "## Allowed edit surfaces\n"

func launch(tool, kind, prompt, cwd string) Input {
	return Input{ToolName: tool, ToolInput: map[string]any{"subagent_type": kind, "prompt": prompt}, Cwd: cwd}
}

func writerReason(t *testing.T, prompt string) string {
	t.Helper()
	in := launch("Agent", "lsh-work", prompt, "")
	d := checkWriterAdmission(in)
	if d.Action != Deny {
		t.Fatalf("want deny for %q, got allow", prompt)
	}
	if e := Evaluate(in); e != d {
		t.Fatalf("Evaluate differs from check: %+v vs %+v", e, d)
	}
	return strings.TrimPrefix(d.Reason, writerPrefix)
}

func wEntry(shown, position, why string) string {
	return `Allowed edit surfaces entry "` + shown + `" (` + position + ") " + why + ". " + WRITER_EDIT_SURFACE_REJECTION
}

func TestWriterAdmissionRejectionMessages(t *testing.T) {
	const listText = "is text under a list marker, not a path; move it below another Markdown heading, as a line of its own outside the list"
	const control = "contains a control or line-separator character; retype it without that character"
	const abs = "is absolute or home-relative; use a repository-relative path"
	const prose = "looks like prose; move it below another Markdown heading"
	cases := []struct{ name, section, want string }{
		{"prose after blank line", "src/a.ts\n\nRequirements: one parent transaction.", wEntry("Requirements: one parent transaction.", "non-empty line 2", prose)},
		{"list-marked prose", "- src/a.ts\n- Then run the focused test file.", wEntry("- Then run the focused test file.", "non-empty line 2", prose)},
		{"trailing comment", "src/a.ts  # the model", wEntry("src/a.ts  # the model", "non-empty line 1", "has text after the path; move that text below another Markdown heading")},
		{"spaces no backticks", "- docs/with space.md", wEntry("- docs/with space.md", "non-empty line 1", "has spaces outside backticks; if it is one path, wrap the whole entry in backticks, otherwise move it below another Markdown heading")},
		{"not a path", "- ~ notes for later", wEntry("- ~ notes for later", "non-empty line 1", "is not a path; move it below another Markdown heading")},
		{"absolute", "- /etc/passwd", wEntry("- /etc/passwd", "non-empty line 1", abs)},
		{"home", "~/x.ts", wEntry("~/x.ts", "non-empty line 1", abs)},
		{"drive", `C:\x.ts`, wEntry(`C:\x.ts`, "non-empty line 1", abs)},
		{"root dot", "src/a.ts\n.", wEntry(".", "non-empty line 2", "names the whole repository; list only the paths or narrow globs the task edits")},
		{"dot slash", "./", wEntry("./", "non-empty line 1", "names the whole repository; list only the paths or narrow globs the task edits")},
		{"parent segment", "src/../../x.ts", wEntry("src/../../x.ts", "non-empty line 1", "has a `..` segment; use a path inside the repository")},
		{"root glob", "**/*.ts", wEntry("**/*.ts", "non-empty line 1", "starts with a glob, so it spans the whole repository; start with a directory, for example `src/**/*.ts`")},
		{"stray backtick", "src/`odd.ts", wEntry("src/`odd.ts", "non-empty line 1", "has stray backticks; remove them")},
		{"partial backticks", "`lib/a.ts` trailing", wEntry("`lib/a.ts` trailing", "non-empty line 1", "has text outside its backticked path; move that text below another Markdown heading")},
		{"control char", "src/a\u0007.ts", wEntry(`src/a\u0007.ts`, "non-empty line 1", control)},
		{"line separator", "`Dir\u2028x/a.md`", wEntry("`Dir\\u2028x/a.md`", "non-empty line 1", control)},
		{"marker only", "src/a.ts\n-", wEntry("-", "non-empty line 2", "is a list marker with no path; put the path after it or delete the line")},
		{"numbered marker only", "1.", wEntry("1.", "non-empty line 1", "is a list marker with no path; put the path after it or delete the line")},
		{"indented heading", "src/a.ts\n    ## Return", wEntry("## Return", "non-empty line 2", "is a heading indented 4+ spaces, so it does not end the section; start it at the line start")},
		{"dash heading text", "src/a.ts\n- # foo", wEntry("- # foo", "non-empty line 2", listText)},
		{"star heading text", "* ## notes", wEntry("* ## notes", "non-empty line 1", listText)},
		{"leading tab", "\tsrc/a.ts", wEntry(`\u0009src/a.ts`, "non-empty line 1", control)},
		{"trailing tab", "src/a.ts\t", wEntry(`src/a.ts\u0009`, "non-empty line 1", control)},
		{"several paths", "src/a.ts, src/b.ts", wEntry("src/a.ts, src/b.ts", "non-empty line 1", "lists several paths; put one path per line")},
		{"label before path", "Files: src/a.ts", wEntry("Files: src/a.ts", "non-empty line 1", "has a label before the path; keep only the path")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := writerReason(t, "Task.\n\n"+surfacesHeading+c.section+"\n\n## Return\nReport"); got != c.want {
				t.Fatalf("got  %q\nwant %q", got, c.want)
			}
		})
	}
	t.Run("several invalid", func(t *testing.T) {
		want := strings.Replace(wEntry("/abs", "non-empty line 2", abs), ". "+WRITER_EDIT_SURFACE_REJECTION, ". 2 more invalid lines follow. "+WRITER_EDIT_SURFACE_REJECTION, 1)
		if got := writerReason(t, surfacesHeading+"src/a.ts\n/abs\nnote one\n.."); got != want {
			t.Fatalf("got %q", got)
		}
		want = strings.Replace(wEntry("/abs", "non-empty line 1", abs), ". "+WRITER_EDIT_SURFACE_REJECTION, ". 1 more invalid line follows. "+WRITER_EDIT_SURFACE_REJECTION, 1)
		if got := writerReason(t, surfacesHeading+"/abs\n.."); got != want {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("later section", func(t *testing.T) {
		want := wEntry("/abs", "non-empty line 2 of section 2", abs)
		if got := writerReason(t, surfacesHeading+"src/a.ts\n\n"+surfacesHeading+"src/a.ts\n/abs"); got != want {
			t.Fatalf("got %q", got)
		}
	})
}

// Guards the eval first-launch shapes: each stays rejected (the message change
// must not loosen acceptance) and the reason now carries a format example.
func TestWriterAdmissionEvalShapesRejectedWithExample(t *testing.T) {
	const example = "Valid section: `## Allowed edit surfaces` then the lines `internal/cli/**` and `README.md`, nothing else on those lines (no annotations, comma lists or absolute paths), notes under another heading."
	for _, entry := range []string{
		"- README.md only",
		"- internal/cli/** (new)",
		"cmd/calc/*.go, calc/*.go, README.md",
		"/Users/x/repo/README.md",
	} {
		t.Run(entry, func(t *testing.T) {
			reason := writerReason(t, surfacesHeading+entry+"\n")
			if !strings.HasSuffix(reason, example) {
				t.Errorf("reason lacks the format example: %q", reason)
			}
			if !strings.Contains(reason, entry) {
				t.Errorf("reason does not echo the entry %q: %q", entry, reason)
			}
		})
	}
}

func TestWriterAdmissionSectionProblems(t *testing.T) {
	r := " " + WRITER_EDIT_SURFACE_REJECTION
	cases := []struct{ name, prompt, want string }{
		{"no heading", "Implement it.", "No `## Allowed edit surfaces` heading was found; add it with one path per line." + r},
		{"colon heading", "Implement it.\n\n## Allowed edit surfaces:\nsrc/a.ts", "No `## Allowed edit surfaces` heading was found; \"## Allowed edit surfaces:\" is close: rename it to exactly `## Allowed edit surfaces`." + r},
		{"wrong level", "### Edit surfaces\nsrc/a.ts", "No `## Allowed edit surfaces` heading was found; \"### Edit surfaces\" is close: rename it to exactly `## Allowed edit surfaces`." + r},
		{"no entries", surfacesHeading + "\n## Return\nReport", "The `## Allowed edit surfaces` section has no entries; add one path per line before the next heading." + r},
		{"disagree", surfacesHeading + "src/a.ts\n\n" + surfacesHeading + "src/b.ts", "Repeated `## Allowed edit surfaces` sections disagree on \"src/a.ts\"; keep one section or list the same entries in each." + r},
		{"heading with prose inside", "## Allowed edit surfaces\nsrc/a.ts\nplease do it", wEntry("please do it", "non-empty line 2", "looks like prose; move it below another Markdown heading")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := writerReason(t, c.prompt); got != c.want {
				t.Fatalf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestWriterAdmissionEchoBounded(t *testing.T) {
	long := "Then " + strings.Repeat("verify every requirement ", 8) + "carefully."
	got := writerReason(t, surfacesHeading+long)
	shown := got[strings.Index(got, `"`)+1 : strings.Index(got, `" (non-empty`)]
	if shown != long[:77]+"…" || len(shown) > 80 {
		t.Fatalf("shown %q (%d bytes)", shown, len(shown))
	}
	wide := writerReason(t, surfacesHeading+strings.Repeat("é", 30)+" notes here")
	w := wide[strings.Index(wide, `"`)+1 : strings.Index(wide, `" (non-empty`)]
	if len(w) > 80 || strings.Contains(w, "\ufffd") {
		t.Fatalf("wide %q", w)
	}
	secret := writerReason(t, surfacesHeading+"API_KEY = sk-live-abcdefghijklmnopqrstuvwxyz0123456789")
	if strings.Contains(secret, "sk-live") || !strings.HasPrefix(secret, `Allowed edit surfaces entry "API_KEY = ***" (non-empty line 1)`) {
		t.Fatalf("secret not masked: %q", secret)
	}
	token := writerReason(t, surfacesHeading+"- use ghp_0123456789abcdefghijABCDEFGHIJklmnop here")
	if strings.Contains(token, "ghp_0123") || !strings.Contains(token, `"- use *** here"`) {
		t.Fatalf("token not masked: %q", token)
	}
}

func TestWriterAdmissionAccepted(t *testing.T) {
	cases := []struct {
		section string
		paths   []string
	}{
		{"src/a.ts", []string{"src/a.ts"}},
		{"src/**/*.test.ts", []string{"src/**/*.test.ts"}},
		{"`docs/with space.md`", []string{"docs/with space.md"}},
		{"- src/a.ts\n* src/b.ts\n+ src/c.ts\n1. src/d.ts\n2) src/e.ts", []string{"src/a.ts", "src/b.ts", "src/c.ts", "src/d.ts", "src/e.ts"}},
		{"src/a.ts\n\n\nsrc/b.ts", []string{"src/a.ts", "src/b.ts"}},
		{"- `-`", []string{"-"}},
		{"./src/a.ts", []string{"./src/a.ts"}},
		{"#Return", []string{"#Return"}},
		{"   src/a.ts   ", []string{"src/a.ts"}},
		{"src/a.ts\r\nsrc/b.ts\r\n## Return", []string{"src/a.ts", "src/b.ts"}},
	}
	for _, c := range cases {
		prompt := "Task.\n" + surfacesHeading + c.section + "\n## Return\nReport"
		paths, problem := ParseAllowedEditSurfaces(prompt)
		if problem != "" || strings.Join(paths, "|") != strings.Join(c.paths, "|") {
			t.Errorf("%q: paths %v problem %q", c.section, paths, problem)
		}
		for _, kind := range []string{"lsh-work", "lsh-fix"} {
			if d := Evaluate(launch("Agent", kind, prompt, "")); d.Action == Deny {
				t.Errorf("%s %q denied: %s", kind, c.section, d.Reason)
			}
		}
	}
	// Repeated agreeing sections are accepted.
	if d := checkWriterAdmission(launch("Task", "lsh-work", surfacesHeading+"src/a.ts\n\n"+surfacesHeading+"- src/a.ts", "")); d.Action == Deny {
		t.Errorf("agreeing sections denied: %s", d.Reason)
	}
}

func TestWriterAdmissionRejectedStayRejected(t *testing.T) {
	for _, section := range []string{"", "Requirements: x.", "src/a.ts  # c", "/abs", ".", "..", "**/*.ts", "a b/c.md", "src/a\u0007.ts", "-", "`x", "    ## Return", "``"} {
		in := launch("Agent", "lsh-work", surfacesHeading+section, "")
		if d := Evaluate(in); d.Action != Deny || !strings.HasPrefix(d.Reason, writerPrefix) {
			t.Errorf("%q: %+v", section, d)
		}
	}
	// A heading line in the prompt's prose ends the section (and a heading at EOF does not hide earlier text).
	if d := checkWriterAdmission(launch("Agent", "lsh-fix", "no heading", "")); d.Action != Deny {
		t.Error("lsh-fix without section must be denied")
	}
}

func TestAdmissionIgnoresOtherLaunches(t *testing.T) {
	bad := "no surfaces, no risk"
	for _, in := range []Input{
		launch("Agent", "general-purpose", bad, ""),
		launch("Agent", "lsh-explore", bad, ""),
		launch("Agent", "lsh-judge-a", bad, ""),
		launch("Agent", "", bad, ""),
		launch("Bash", "lsh-work", bad, ""),
		launch("Edit", "lsh-verify", bad, ""),
		launch("Skill", "lsh-work", bad, ""),
		{ToolName: "Agent", ToolInput: map[string]any{"prompt": bad}},
		{ToolName: "Agent"},
	} {
		if d := Evaluate(in); d.Action == Deny {
			t.Errorf("%+v denied: %s", in, d.Reason)
		}
	}
	// The writer check ignores a verifier launch and vice versa.
	if d := checkWriterAdmission(launch("Agent", "lsh-verify", bad, "")); d.Action == Deny {
		t.Error("writer check must ignore lsh-verify")
	}
	if d := checkVerifierAdmission(launch("Agent", "lsh-work", bad, "")); d.Action == Deny {
		t.Error("verifier check must ignore lsh-work")
	}
}

func TestDeclaredHighRiskItem(t *testing.T) {
	ok := map[string]int{
		"Verify the change.\nRisk: item 3 (shared parser)\n":                        3,
		"Verify.\n- Risk: item 2, item 3 (auth and parser)":                         2,
		"Verify.\nRisk: item 6":                                                     6,
		"Verify.\n  Risk:item 1":                                                    1,
		"on top of commit ebf3f35. Risk: item 1 (schema migration of stored data).": 1,
		"Verify the parser change! Risk: item 3 (shared parser)":                    3,
		"Is the guard still sound? Risk: item 2":                                    2,
	}
	for text, want := range ok {
		if got, found := DeclaredHighRiskItem(text); !found || got != want {
			t.Errorf("%q: %d %v, want %d", text, got, found, want)
		}
	}
	for _, text := range []string{
		"Risk: none", "Risk: none (local rename)", "Risk: item 7", "Risk: item 0", "Risk: item 12",
		"Do not write Risk: item 3 here.", "Risk: none; item 3 does not apply", "Risk: items",
		"Verify it. Do not write Risk: item 3 here.", "Verify it.Risk: item 3",
		"read-only repository; Risk: item 2 (authorization tokens).", "x, Risk: item 2",
	} {
		if got, found := DeclaredHighRiskItem(text); found {
			t.Errorf("%q must not declare, got %d", text, got)
		}
	}
}

func verifierInput(prompt, cwd string) Input { return launch("Agent", "lsh-verify", prompt, cwd) }

func TestVerifierAdmissionRisk(t *testing.T) {
	for _, line := range []string{"Risk: item 3 (shared parser)", "- Risk: item 2, item 3 (auth and parser)", "Risk: item 6", "  Risk:item 1"} {
		in := verifierInput("Verify the change.\n"+line+"\n", t.TempDir())
		if d := Evaluate(in); d.Action == Deny {
			t.Errorf("%q denied: %s", line, d.Reason)
		}
	}
	for _, tool := range []string{"Agent", "Task"} {
		if d := Evaluate(launch(tool, "lsh-verify", "Verify.\nRisk: item 4", "")); d.Action == Deny {
			t.Errorf("%s: %s", tool, d.Reason)
		}
	}
	for _, prompt := range []string{
		"Verify the annual budget change.", "Verify it.\nRisk: none", "Verify it.\nRisk: none (local rename)",
		"Independent verification, read-only repository; Risk: item 2 (authorization tokens). Spec: odd/tasks/example.md, T2, S1-S3.",
		"Verify it.\nRisk: item 7",
	} {
		in := verifierInput(prompt, t.TempDir())
		d := Evaluate(in)
		if d.Action != Deny || d.Reason != verifierPrefix+VERIFIER_RISK_REJECTION {
			t.Errorf("%q: %+v", prompt, d)
		}
	}
	for _, want := range []string{
		"independent verifier runs only for a change that declares a named high-risk item",
		"(`Risk: item N` from the high-risk list)",
		"with a Spec line naming a task of an existing feature document (`Spec: lsh/tasks/<feature>.md, T2`)",
		"the writer's focused test and suite stand, and you re-run one reported command as the spot check",
		"do not retry the launch",
		"never add a Risk line or create a feature document only to get a verifier admitted",
		"A supported `Risk: item N` declaration starts a line",
		"or a sentence (after `.`, `!` or `?` and a space)",
		"for example `Risk: item 2 (authorization tokens)`",
		"after another separator such as `; ` or `,` is not recognized",
	} {
		if !strings.Contains(VERIFIER_RISK_REJECTION, want) {
			t.Errorf("rejection lacks %q", want)
		}
	}
}

func writeDoc(t *testing.T, root, rel string) {
	t.Helper()
	full := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("# Doc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestVerifierAdmissionFeatureDocument(t *testing.T) {
	for _, dir := range []string{"odd", "lsh"} {
		root := t.TempDir()
		writeDoc(t, root, dir+"/tasks/ledger.md")
		for _, prompt := range []string{
			"Spec: " + dir + "/tasks/ledger.md (read until \"## Log\"). Verify T2; S3.",
			"- Spec: `" + dir + "/tasks/ledger.md`, T1, S1",
			"Verify.\nSpec: " + dir + "/tasks/ledger.md T1 S1;",
		} {
			if d := Evaluate(verifierInput(prompt, root)); d.Action == Deny {
				t.Errorf("%q denied: %s", prompt, d.Reason)
			}
		}
		// Missing document, no task id, mention inside prose, and no cwd do not admit.
		for _, prompt := range []string{
			"Spec: " + dir + "/tasks/missing.md, T2",
			"Spec: " + dir + "/tasks/ledger.md, no task here",
			"We read Spec: " + dir + "/tasks/ledger.md, T2 once.",
		} {
			if d := Evaluate(verifierInput(prompt, root)); d.Action != Deny {
				t.Errorf("%q must be denied", prompt)
			}
		}
		if d := Evaluate(verifierInput("Spec: "+dir+"/tasks/ledger.md, T2", "")); d.Action != Deny {
			t.Error("empty cwd must not admit")
		}
	}
}

func TestVerifierAdmissionFeatureDocumentSymlinks(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	writeDoc(t, outside, "ledger.md")
	writeDoc(t, root, "lsh/tasks/real.md")
	if err := os.Symlink(filepath.Join(outside, "ledger.md"), filepath.Join(root, "lsh/tasks/linked.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "odd")); err != nil {
		t.Fatal(err)
	}
	writeDoc(t, outside, "tasks/escape.md")
	if err := os.Mkdir(filepath.Join(root, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, prompt := range []string{
		"Spec: lsh/tasks/linked.md, T1",     // document linked from outside the tasks dir
		"Spec: odd/tasks/escape.md, T1",     // tasks directory linked elsewhere
		"Spec: lsh/tasks/../tasks/x.md, T1", // missing file
	} {
		if d := Evaluate(verifierInput(prompt, root)); d.Action != Deny {
			t.Errorf("%q must be denied", prompt)
		}
	}
	if d := Evaluate(verifierInput("Spec: lsh/tasks/real.md, T1", root)); d.Action == Deny {
		t.Errorf("real document denied: %s", d.Reason)
	}
}

func TestVerifierBackstopHook(t *testing.T) {
	in := verifierInput("Verify the change.", t.TempDir())
	if d := checkVerifierAdmission(in); d.Action != Deny {
		t.Fatal("default backstop must not admit")
	}
	old := verifierBackstopReached
	t.Cleanup(func() { verifierBackstopReached = old })
	verifierBackstopReached = func(Input) bool { return true }
	if d := Evaluate(in); d.Action == Deny {
		t.Fatalf("backstop reached must admit: %s", d.Reason)
	}
}

func TestVerifierAdmittedAtMeasuredContextBackstop(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	line := `{"type":"assistant","message":{"role":"assistant","usage":{"input_tokens":1000,"cache_read_input_tokens":149500,"cache_creation_input_tokens":0}}}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	in := Input{ToolName: "Agent", ToolInput: map[string]any{"subagent_type": "lsh-verify", "prompt": "verify it"}, Cwd: t.TempDir(), TranscriptPath: path}
	if d := Evaluate(in); d.Action != Allow {
		t.Fatalf("verifier past the backstop must be admitted, got %+v", d)
	}
	in.TranscriptPath = ""
	if d := Evaluate(in); d.Action != Deny {
		t.Fatalf("verifier without risk or backstop must be denied, got %+v", d)
	}
}
