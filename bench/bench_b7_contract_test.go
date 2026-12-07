package main

// Contract tests for bench unit B7 (spec: docs/specs/go/bench-b7.md): the
// store-record helpers (the ordered-JSON codec, the SHA-256 revision of
// review-state.json, the store paths, the disposition and abandon bindings)
// and the issue 1800, 2879 and 2995 journeys with their embedded released
// records. Product invocations run against a scripted shell stand-in, so no
// lsh binary is needed; git runs for real in a fresh sandbox.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Scripted product stand-in
// ---------------------------------------------------------------------------

type contractB7Reply struct {
	stdout, stderr string
	code           int
	// action is a shell snippet the stand-in runs before it answers, so a
	// test can model the product changing the filesystem.
	action string
}

type contractB7Harness struct {
	run *journeyRun
	bin string
}

// contractB7NewHarness builds a journeyRun over a real sandbox (resolved root,
// laid out by B2's newSandbox) whose binary is a shell script that answers the
// n-th process start (counted or not) with replies[n-1] and records its argv
// NUL-separated. An unscripted start exits 97. With repo set, the sandbox
// repository is a real git repository.
func contractB7NewHarness(t *testing.T, repo bool, replies ...contractB7Reply) *contractB7Harness {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nd='" + bin + "'\n" +
		"n=$(( $(cat \"$d/count\" 2>/dev/null || echo 0) + 1 ))\necho \"$n\" > \"$d/count\"\n" +
		"for a in \"$@\"; do printf '%s\\0' \"$a\"; done > \"$d/argv-$n\"\n" +
		"[ -f \"$d/act-$n\" ] && sh \"$d/act-$n\"\n" +
		"[ -f \"$d/code-$n\" ] || { echo unscripted >&2; exit 97; }\n" +
		"cat \"$d/out-$n\"\ncat \"$d/err-$n\" >&2\n" +
		"exit $(cat \"$d/code-$n\")\n"
	if err := os.WriteFile(filepath.Join(bin, "lsh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	for index, reply := range replies {
		n := strconv.Itoa(index + 1)
		files := map[string]string{"out-" + n: reply.stdout, "err-" + n: reply.stderr, "code-" + n: strconv.Itoa(reply.code)}
		if reply.action != "" {
			files["act-"+n] = reply.action
		}
		for name, content := range files {
			if err := os.WriteFile(filepath.Join(bin, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	sandbox, err := newSandbox(filepath.Join(bin, "lsh"), root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(sandbox.Repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if repo {
		if err := sandbox.initRepo(sandbox.Repo); err != nil {
			t.Fatal(err)
		}
	}
	return &contractB7Harness{run: &journeyRun{sandbox: sandbox, accumulator: newAccumulator()}, bin: bin}
}

// calls returns the argv of every counted invocation, in order.
func (h *contractB7Harness) calls() [][]string {
	out := [][]string{}
	for _, record := range h.run.accumulator.records {
		if record.ModelRun {
			out = append(out, append([]string{"MODEL"}, record.Args...))
			continue
		}
		out = append(out, record.Args)
	}
	return out
}

// starts returns the argv of every process start, counted or not.
func (h *contractB7Harness) starts(t *testing.T) [][]string {
	t.Helper()
	out := [][]string{}
	for n := 1; ; n++ {
		raw, err := os.ReadFile(filepath.Join(h.bin, "argv-"+strconv.Itoa(n)))
		if errors.Is(err, os.ErrNotExist) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		argv := strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")
		out = append(out, argv)
	}
}

func contractB7Argv(parts ...string) []string { return parts }

func contractB7EqualArgv(t *testing.T, label string, got [][]string, want ...[]string) {
	t.Helper()
	if len(want) == 0 {
		want = [][]string{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s:\n got %q\nwant %q", label, got, want)
	}
}

func contractB7ErrText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func contractB7WantErr(t *testing.T, err error, want string) {
	t.Helper()
	if got := contractB7ErrText(err); got != want {
		t.Fatalf("error:\n got %q\nwant %q", got, want)
	}
}

func contractB7WantErrPrefix(t *testing.T, err error, prefix string) {
	t.Helper()
	if got := contractB7ErrText(err); !strings.HasPrefix(got, prefix) {
		t.Fatalf("error:\n got %q\nwant prefix %q", got, prefix)
	}
}

func contractB7Read(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func contractB7Write(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

func contractB7Absent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("%s exists (stat error %v)", path, err)
	}
}

func contractB7SHA(payload []byte) string {
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// contractB7Common is the resolved git common directory of the sandbox repo.
func contractB7Common(h *contractB7Harness) string {
	return filepath.Join(h.run.sandbox.Repo, ".git")
}

func contractB7StatePath(h *contractB7Harness, lineage string) string {
	return filepath.Join(contractB7Common(h), "lsh", "review-transactions", "v2", lineage, "review-state.json")
}

func contractB7Quarantine(h *contractB7Harness) string {
	return filepath.Join(contractB7Common(h), "lsh", "review-transactions", "quarantine")
}

func contractB7Journey(t *testing.T, journeys []Journey, id string) Journey {
	t.Helper()
	for _, journey := range journeys {
		if journey.ID == id {
			return journey
		}
	}
	t.Fatalf("journey %s not found", id)
	return Journey{}
}

// contractB7Swap replaces an embedded record for one test.
func contractB7Swap(t *testing.T, target *[]byte, replacement []byte) {
	t.Helper()
	saved := *target
	*target = replacement
	t.Cleanup(func() { *target = saved })
}

// contractB7Pre2879 rebuilds the released v2.2.4 bytes as they were before
// the rename rewrote three lines of the fixture; issue2879Digest pins them.
func contractB7Pre2879() []byte {
	text := string(issue2879ReleasedRecord)
	text = strings.Replace(text, `"schema": "lsh.review-state-record/v2"`, `"schema": "gentle-ai.review-state-record/v2"`, 1)
	text = strings.Replace(text, `"schema": "lsh.review-state/v2"`, `"schema": "gentle-ai.review-state/v2"`, 1)
	text = strings.Replace(text, "d86e2f1d426979a9a2a04507ae0398d42b36db7a2f62f4640e1a78ea0e794eba", "a3a11e21759e3c36b32f17ccb1d15995029226661e38b2ca9ba9bf79e676ceab", 1)
	return []byte(text)
}

// contractB7Renamed2995 is the text the issue2995 digest constants pin: the
// fixture with every "gentle-ai" replaced by "lsh", never written to disk.
func contractB7Renamed2995(payload []byte) []byte {
	return bytes.ReplaceAll(payload, []byte("gentle-ai"), []byte("lsh"))
}

// contractB7Shape renders a type's fields with their JSON tags, depth first.
func contractB7Shape(t reflect.Type, prefix string, out *[]string) {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct || (prefix != "" && t.Name() != "" && t.Name() != "authorityDiscardedWork") {
		return
	}
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		*out = append(*out, fmt.Sprintf("%s%s %s `%s`", prefix, field.Name, field.Type.Kind(), field.Tag.Get("json")))
		contractB7Shape(field.Type, prefix+field.Name+".", out)
	}
}

func contractB7ShapeOf(value any) []string {
	out := []string{}
	contractB7Shape(reflect.TypeOf(value), "", &out)
	return out
}

// ---------------------------------------------------------------------------
// Constants, capabilities, embedded records
// ---------------------------------------------------------------------------

func TestContractB7Constants(t *testing.T) {
	cases := map[string][2]string{
		"storeStatePrefix":                            {storeStatePrefix, "lsh.review-state/v2\x00"},
		"authorityDispositionPlanSchema":              {authorityDispositionPlanSchema, "lsh.review-authority-disposition-plan/v1"},
		"authorityDispositionAuthorizationSchema":     {authorityDispositionAuthorizationSchema, "lsh.review-disposition-authorization/v1"},
		"contentMismatchedRecoveryAuthorizationClass": {contentMismatchedRecoveryAuthorizationClass, "content_mismatched_recovery_authorization"},
		"dispositionRepositoryBindingDomain":          {dispositionRepositoryBindingDomain, "lsh.review-repository-binding/v1\n"},
		"scratchDispositionPlanDigest":                {scratchDispositionPlanDigest, "damaged-store/disposition-plan-digest"},
		"scratchDispositionInventoryRevision":         {scratchDispositionInventoryRevision, "damaged-store/disposition-inventory-revision"},
		"scratchDispositionSelector":                  {scratchDispositionSelector, "damaged-store/disposition-selector"},
		"scratchDispositionRemainingSelector":         {scratchDispositionRemainingSelector, "damaged-store/disposition-remaining-selector"},
		"issue1800Lineage":                            {issue1800Lineage, "issue-1800-pre-plan-abandon"},
		"issue2879Lineage":                            {issue2879Lineage, "review-f8708016a901b4ff"},
		"issue2879Digest":                             {issue2879Digest, "sha256:7adf81305d031f928d9898c03be98d5e942132bfc98d209ee99f6fe3dd008259"},
		"issue2879Class":                              {issue2879Class, "retired_compact_snapshot_identity"},
		"issue2995ApprovedLineage":                    {issue2995ApprovedLineage, "review-a39b858db5f00bbb"},
		"issue2995EscalatedLineage":                   {issue2995EscalatedLineage, "review-a3118da0f4a4c425"},
		"issue2995ApprovedDigest":                     {issue2995ApprovedDigest, "sha256:4aea6869248009c585d31c93647ab9feb1873e611beff4b5da26e89681c4edc1"},
		"issue2995EscalatedDigest":                    {issue2995EscalatedDigest, "sha256:2c24d72820ddcae29676278db30fc5399e0a066db879f24bf0b57c246b5a9a5a"},
		"issue2995Class":                              {issue2995Class, "retired_compact_snapshot_identity"},
	}
	for name, c := range cases {
		if c[0] != c[1] {
			t.Errorf("%s = %q, want %q", name, c[0], c[1])
		}
	}
}

func TestContractB7Capabilities(t *testing.T) {
	cases := []struct {
		name string
		got  *Capability
		verb string
		flag []string
	}{
		{"inspectAuthorityCapability", inspectAuthorityCapability, "review inspect-authority", []string{"--cwd"}},
		{"repairPreflightCapability", repairPreflightCapability, "review repair", []string{"--cwd", "--preflight"}},
		{"repairDispositionExecuteCapability", repairDispositionExecuteCapability, "review repair", []string{"--cwd", "--plan-digest", "--inventory-revision", "--actor", "--reason", "--authorization"}},
		{"issue2995RepairPreflightSelectorCapability", issue2995RepairPreflightSelectorCapability, "review repair", []string{"--cwd", "--preflight", "--successor-lineage", "--successor-revision"}},
		{"issue2995RepairDispositionSelectorExecuteCapability", issue2995RepairDispositionSelectorExecuteCapability, "review repair", []string{"--cwd", "--plan-digest", "--inventory-revision", "--actor", "--reason", "--authorization", "--successor-lineage", "--successor-revision"}},
	}
	for _, c := range cases {
		if c.got == nil || strings.Join(c.got.Verb, " ") != c.verb || !reflect.DeepEqual(c.got.Flags, c.flag) || c.got.Probe != nil {
			t.Errorf("%s = %+v, want verb %q flags %q and no probe", c.name, c.got, c.verb, c.flag)
		}
	}
}

// TestContractB7EmbeddedRecords pins the three go:embed records byte for
// byte, and that every digest constant pins bytes that are not the file.
func TestContractB7EmbeddedRecords(t *testing.T) {
	for _, c := range []struct {
		path     string
		embedded []byte
		size     int
		sha      string
	}{
		{"testdata/issue2879/released-v2.2.4-review-state.json", issue2879ReleasedRecord, 1997, "sha256:1341b9112b8f0a4b605c0adf6e5acfaf2926dca5d6ca3e5c88b4b464f79f174f"},
		{"testdata/issue2995/released-v2.2.0-approved-review-state.json", issue2995ApprovedRecord, 2458, "sha256:bdc0db81f30867ba11eb6179f68d8a76651d77c4b0af668dabd855c23961ccbb"},
		{"testdata/issue2995/released-v2.2.0-escalated-review-state.json", issue2995EscalatedRecord, 3322, "sha256:3d9a686b5a9f43abcb8b474e44986f8b72e57631cf851619096eefaeba854b12"},
	} {
		if !bytes.Equal(c.embedded, contractB7Read(t, c.path)) {
			t.Errorf("%s: embedded bytes differ from the file", c.path)
		}
		if len(c.embedded) != c.size || contractB7SHA(c.embedded) != c.sha {
			t.Errorf("%s: %d bytes %s, want %d %s", c.path, len(c.embedded), contractB7SHA(c.embedded), c.size, c.sha)
		}
	}
	// The constants drifted in the rename: none is the embedded file's digest.
	if contractB7SHA(issue2879ReleasedRecord) == issue2879Digest || contractB7SHA(contractB7Pre2879()) != issue2879Digest {
		t.Error("issue2879Digest no longer pins the pre-rename v2.2.4 bytes")
	}
	if contractB7SHA(issue2995ApprovedRecord) == issue2995ApprovedDigest || contractB7SHA(contractB7Renamed2995(issue2995ApprovedRecord)) != issue2995ApprovedDigest ||
		contractB7SHA(issue2995EscalatedRecord) == issue2995EscalatedDigest || contractB7SHA(contractB7Renamed2995(issue2995EscalatedRecord)) != issue2995EscalatedDigest {
		t.Error("issue2995 digests no longer pin the renamed (never written) fixture text")
	}
}

// ---------------------------------------------------------------------------
// Ordered-JSON codec
// ---------------------------------------------------------------------------

func contractB7Encode(t *testing.T, value any) string {
	t.Helper()
	var buffer bytes.Buffer
	if err := encodeOrderedJSON(value, &buffer); err != nil {
		t.Fatal(err)
	}
	return buffer.String()
}

func TestContractB7DecodeOrderedJSON(t *testing.T) {
	value, err := decodeOrderedJSON([]byte(" {\"z\": 1.50, \"a\": [true, null, \"x\", {}, []], \"z\": -0, \"e\": 1E+3, \"s\": \"\\u00e9<\"}\n "))
	if err != nil {
		t.Fatal(err)
	}
	want := jsonObject{
		{Key: "z", Value: json.Number("1.50")},
		{Key: "a", Value: jsonArray{true, nil, "x", jsonObject{}, jsonArray{}}},
		{Key: "z", Value: json.Number("-0")},
		{Key: "e", Value: json.Number("1E+3")},
		{Key: "s", Value: "é<"},
	}
	if !reflect.DeepEqual(value, want) {
		t.Fatalf("decoded = %#v", value)
	}
	for _, c := range []struct{ in, want string }{
		{`"x"`, ""},
		{`12`, ""},
		{`{"a":1} {}`, "more than one JSON value in the record"},
		{`{"a":1} x`, "more than one JSON value in the record"},
		{``, "EOF"},
		{`{"a":`, "EOF"},
		{`}`, "invalid character '}' looking for beginning of value"},
		{`{"a" 1}`, "invalid character '1' after object key"},
	} {
		_, err := decodeOrderedJSON([]byte(c.in))
		if c.want == "" {
			if err != nil {
				t.Errorf("decode %q: %v", c.in, err)
			}
			continue
		}
		if contractB7ErrText(err) != c.want {
			t.Errorf("decode %q error = %q, want %q", c.in, contractB7ErrText(err), c.want)
		}
	}
	if scalar, _ := decodeOrderedJSON([]byte(`12`)); scalar != json.Number("12") {
		t.Errorf("a top-level number decodes to %#v", scalar)
	}
}

func TestContractB7EncodeOrderedJSON(t *testing.T) {
	value := jsonObject{
		{Key: "b", Value: json.Number("1.50")},
		{Key: "a<&>", Value: jsonArray{true, false, nil, "\u2028\n\"\\", json.Number("1E+3"), jsonObject{}, jsonArray{}}},
		{Key: "b", Value: "dup"},
		{Key: "m", Value: map[string]any{"y": 1, "x": "2"}},
		{Key: "bad", Value: "\xff"},
	}
	want := `{"b":1.50,"a\u003c\u0026\u003e":[true,false,null,"\u2028\n\"\\",1E+3,{},[]],"b":"dup","m":{"x":"2","y":1},"bad":"` + "\ufffd" + `"}`
	if got := contractB7Encode(t, value); got != want {
		t.Fatalf("encode:\n got %s\nwant %s", got, want)
	}
	if got := contractB7Encode(t, jsonObject(nil)) + contractB7Encode(t, jsonArray(nil)) + contractB7Encode(t, nil) + contractB7Encode(t, 7); got != "{}[]null7" {
		t.Fatalf("nil object, nil array, nil, int = %s", got)
	}
	var buffer bytes.Buffer
	err := encodeOrderedJSON(jsonObject{{Key: "f", Value: func() {}}}, &buffer)
	if contractB7ErrText(err) != "json: unsupported type: func()" || buffer.String() != `{"f":` {
		t.Fatalf("unsupported value = %v, partial %q", err, buffer.String())
	}
}

func TestContractB7OrderedMembers(t *testing.T) {
	object := jsonObject{{Key: "k", Value: "first"}, {Key: "n", Value: json.Number("1")}, {Key: "k", Value: "second"}}
	var root any = object
	if value, ok := orderedMember(root, "k"); !ok || value != "first" {
		t.Fatalf("orderedMember takes the first duplicate: %v %v", value, ok)
	}
	if _, ok := orderedMember(root, "missing"); ok {
		t.Fatal("a missing key is found")
	}
	if _, ok := orderedMember(jsonArray{"k"}, "k"); ok {
		t.Fatal("a non-object has members")
	}
	if text, ok := orderedString(root, "n"); ok || text != "" {
		t.Fatal("orderedString accepts a number")
	}
	if text, ok := orderedString(root, "k"); !ok || text != "first" {
		t.Fatal("orderedString misses a string")
	}
	if !setOrderedMember(root, "k", "edited") || object[0].Value != "edited" || object[2].Value != "second" {
		t.Fatalf("setOrderedMember edits the first duplicate in place: %#v", object)
	}
	if setOrderedMember(root, "added", 1) || len(object) != 3 {
		t.Fatal("setOrderedMember never adds a member")
	}
	if setOrderedMember("text", "k", 1) {
		t.Fatal("setOrderedMember on a non-object")
	}
}

// TestContractB7FixtureRoundTrip pins that decode then encode reproduces each
// released record's compact form, and that indenting it with two spaces plus a
// final newline reproduces the file.
func TestContractB7FixtureRoundTrip(t *testing.T) {
	for name, payload := range map[string][]byte{"2879": issue2879ReleasedRecord, "2995 approved": issue2995ApprovedRecord, "2995 escalated": issue2995EscalatedRecord} {
		root, err := decodeOrderedJSON(payload)
		if err != nil {
			t.Fatal(err)
		}
		compact := contractB7Encode(t, root)
		var want bytes.Buffer
		if err := json.Compact(&want, payload); err != nil {
			t.Fatal(err)
		}
		if compact != want.String() {
			t.Errorf("%s: compact form differs", name)
		}
		var indented bytes.Buffer
		if err := json.Indent(&indented, []byte(compact), "", "  "); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(append(indented.Bytes(), '\n'), payload) {
			t.Errorf("%s: indented form differs from the file", name)
		}
	}
}

// ---------------------------------------------------------------------------
// Store record: load, revision, save
// ---------------------------------------------------------------------------

func contractB7Revision(prefix, compactState string) string {
	return contractB7SHA([]byte(prefix + compactState))
}

func TestContractB7LoadStoreRecord(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "r.json")
	good := `{"revision":"` + contractB7Revision("lsh.review-state/v2\x00", `{"b":1.0,"a":["x"]}`) + `","state":{"b":1.0,"a":["x"]}}`
	contractB7Write(t, path, []byte(good))
	record, err := loadStoreRecord(path)
	if err != nil {
		t.Fatal(err)
	}
	if record.path != path || contractB7Encode(t, record.root) != good || contractB7Encode(t, record.state) != `{"b":1.0,"a":["x"]}` {
		t.Fatalf("record = %+v", record)
	}
	derived, err := record.deriveRevision()
	if err != nil || derived != contractB7Revision("lsh.review-state/v2\x00", `{"b":1.0,"a":["x"]}`) {
		t.Fatalf("deriveRevision = %s %v", derived, err)
	}

	for _, c := range []struct{ body, want string }{
		{`nope`, "decode r.json: invalid character 'o' in literal null (expecting 'u')"},
		{`{"state":{}} {}`, "decode r.json: more than one JSON value in the record"},
		{`[1]`, "r.json carries no state object"},
		{`{"revision":"x"}`, "r.json carries no state object"},
		{`{"state":{}}`, "r.json carries no revision"},
		{`{"state":{},"revision":5}`, "r.json carries no revision"},
		{`{"state":{},"revision":"sha256:old"}`, "this axis can no longer reproduce the product's canonical state bytes: r.json records revision sha256:old and re-derives as " +
			contractB7Revision("lsh.review-state/v2\x00", "{}") + ". The persisted compact-v2 marshalling has moved, so every fixture in the damaged-store axis is writing bytes the product would refuse. " +
			"Fix the reproduction in axis_damaged_store.go, or delete the axis; do not let it report numbers"},
	} {
		contractB7Write(t, path, []byte(c.body))
		_, err := loadStoreRecord(path)
		contractB7WantErr(t, err, c.want)
	}
	// A state that is not an object still hashes.
	contractB7Write(t, path, []byte(`{"state":"s","revision":"`+contractB7Revision("lsh.review-state/v2\x00", `"s"`)+`"}`))
	if _, err := loadStoreRecord(path); err != nil {
		t.Fatal(err)
	}
	_, err = loadStoreRecord(filepath.Join(dir, "missing.json"))
	contractB7WantErr(t, err, "open "+filepath.Join(dir, "missing.json")+": no such file or directory")
}

func TestContractB7SaveStoreRecord(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "review-state.json")
	contractB7Write(t, path, []byte(`{"schema":"s","revision":"`+contractB7Revision("lsh.review-state/v2\x00", `{"n":1}`)+`","state":{"n":1},"tail":"<&>"}`))
	record, err := loadStoreRecord(path)
	if err != nil {
		t.Fatal(err)
	}
	if !setOrderedMember(record.state, "n", json.Number("2")) {
		t.Fatal("edit state")
	}
	revision, err := record.save()
	if err != nil {
		t.Fatal(err)
	}
	wantRevision := contractB7Revision("lsh.review-state/v2\x00", `{"n":2}`)
	want := "{\n  \"schema\": \"s\",\n  \"revision\": \"" + wantRevision + "\",\n  \"state\": {\n    \"n\": 2\n  },\n  \"tail\": \"\\u003c\\u0026\\u003e\"\n}\n"
	if revision != wantRevision || string(contractB7Read(t, path)) != want {
		t.Fatalf("save = %s\n%s", revision, contractB7Read(t, path))
	}
	if _, err := loadStoreRecord(path); err != nil {
		t.Fatalf("a saved record reloads: %v", err)
	}

	fresh := filepath.Join(dir, "fresh.json")
	state := jsonObject{}
	record = &storeRecord{path: fresh, root: jsonObject{{Key: "revision", Value: "old"}, {Key: "state", Value: state}}, state: state}
	if _, err := record.save(); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(fresh); err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("a new record's mode = %v %v", info, err)
	}

	record = &storeRecord{path: filepath.Join(dir, "none.json"), root: jsonObject{{Key: "state", Value: state}}, state: state}
	_, err = record.save()
	contractB7WantErr(t, err, "record carries no revision to replace")
	contractB7Absent(t, filepath.Join(dir, "none.json"))

	record = &storeRecord{path: filepath.Join(dir, "bad.json"), root: jsonObject{{Key: "revision", Value: "r"}}, state: func() {}}
	_, err = record.save()
	contractB7WantErr(t, err, "json: unsupported type: func()")
}

// TestContractB7ReleasedRecordsRevision pins the revision formula against the
// released records: the 2879 record (rewritten by the rename) re-derives under
// the lsh prefix and saves back byte-identical; the 2995 records still carry
// revisions derived under the gentle-ai prefix, so loadStoreRecord refuses them.
func TestContractB7ReleasedRecordsRevision(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "review-state.json")
	contractB7Write(t, path, issue2879ReleasedRecord)
	record, err := loadStoreRecord(path)
	if err != nil {
		t.Fatal(err)
	}
	revision, err := record.save()
	if err != nil || revision != "sha256:d86e2f1d426979a9a2a04507ae0398d42b36db7a2f62f4640e1a78ea0e794eba" || !bytes.Equal(contractB7Read(t, path), issue2879ReleasedRecord) {
		t.Fatalf("unchanged 2879 save = %s %v, bytes equal %v", revision, err, bytes.Equal(contractB7Read(t, path), issue2879ReleasedRecord))
	}

	for _, c := range []struct {
		name               string
		payload            []byte
		recorded, rederive string
	}{
		{"released-v2.2.0-approved-review-state.json", issue2995ApprovedRecord, "sha256:63295f005ab32d0ab0ddcd8c234f92cda7765f2377315d6ccbee0b6aec0344d8", "sha256:d315ce79dc53a4b9b3c4b699957b2222dae48e6989a3071cfdd95640a0fd8f5c"},
		{"released-v2.2.0-escalated-review-state.json", issue2995EscalatedRecord, "sha256:70ca8946a21ae651926e2a91cf2431e52973d5050ebd96644f4c4b2efa79c719", "sha256:4a930c5af40586a94ff1adebc9cc35dab33c64871d7c961c93708f42532e23d3"},
	} {
		target := filepath.Join(dir, c.name)
		contractB7Write(t, target, c.payload)
		_, err := loadStoreRecord(target)
		contractB7WantErrPrefix(t, err, "this axis can no longer reproduce the product's canonical state bytes: "+c.name+" records revision "+c.recorded+" and re-derives as "+c.rederive+". ")
		root, _ := decodeOrderedJSON(c.payload)
		state, _ := orderedMember(root, "state")
		if got := contractB7Revision("gentle-ai.review-state/v2\x00", contractB7Encode(t, state)); got != c.recorded {
			t.Errorf("%s re-derives under the gentle-ai prefix as %s", c.name, got)
		}
	}
}

// ---------------------------------------------------------------------------
// Store paths and repository binding
// ---------------------------------------------------------------------------

func TestContractB7StorePaths(t *testing.T) {
	h := contractB7NewHarness(t, true)
	sandbox := h.run.sandbox
	common := contractB7Common(h)
	path, err := storeStatePath(sandbox, "L")
	if err != nil || path != filepath.Join(common, "lsh", "review-transactions", "v2", "L", "review-state.json") {
		t.Fatalf("storeStatePath = %s %v", path, err)
	}
	if dir, err := storeLineageDir(sandbox, "L"); err != nil || dir != filepath.Dir(path) {
		t.Fatalf("storeLineageDir = %s %v", dir, err)
	}
	if base, err := reviewTransactionsBase(sandbox); err != nil || base != filepath.Join(common, "lsh", "review-transactions") {
		t.Fatalf("reviewTransactionsBase = %s %v", base, err)
	}
	binding, err := dispositionRepositoryBinding(sandbox)
	if err != nil || binding != contractB7SHA([]byte("lsh.review-repository-binding/v1\n"+common)) {
		t.Fatalf("dispositionRepositoryBinding = %s %v", binding, err)
	}

	// A linked worktree resolves to the main repository's common directory.
	if err := sandbox.write(filepath.Join(sandbox.Repo, "f"), "x\n"); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-qm", "c"}, {"worktree", "add", "-q", filepath.Join(sandbox.Root, "wt")}} {
		if err := sandbox.git(sandbox.Repo, args...); err != nil {
			t.Fatal(err)
		}
	}
	linked := *sandbox
	linked.Repo = filepath.Join(sandbox.Root, "wt")
	if got, err := storeStatePath(&linked, "L"); err != nil || got != path {
		t.Fatalf("linked storeStatePath = %s %v", got, err)
	}
	if got, err := dispositionRepositoryBinding(&linked); err != nil || got != binding {
		t.Fatalf("linked binding = %s %v", got, err)
	}

	outside := contractB7NewHarness(t, false)
	if err := os.MkdirAll(outside.run.sandbox.Repo, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() (string, error){
		"storeStatePath":               func() (string, error) { return storeStatePath(outside.run.sandbox, "L") },
		"reviewTransactionsBase":       func() (string, error) { return reviewTransactionsBase(outside.run.sandbox) },
		"dispositionRepositoryBinding": func() (string, error) { return dispositionRepositoryBinding(outside.run.sandbox) },
	} {
		got, err := call()
		if got != "" {
			t.Errorf("%s outside a repository = %q", name, got)
		}
		contractB7WantErrPrefix(t, err, "git rev-parse --path-format=absolute --git-common-dir: exit status 128: ")
	}
}

func TestContractB7ScratchValue(t *testing.T) {
	sandbox := &Sandbox{Scratch: map[string]string{"blank": " \n\t", "v": " value "}}
	if value, err := scratchValue(sandbox, "v"); err != nil || value != " value " {
		t.Fatalf("scratchValue = %q %v", value, err)
	}
	for _, key := range []string{"blank", "missing"} {
		_, err := scratchValue(sandbox, key)
		contractB7WantErr(t, err, fmt.Sprintf("the fixture published no %q, so this step has nothing to act on", key))
	}
}

// ---------------------------------------------------------------------------
// JSON shapes and bindings
// ---------------------------------------------------------------------------

func TestContractB7JSONShapes(t *testing.T) {
	cases := []struct {
		name  string
		value any
		want  []string
	}{
		{"storeInspection", storeInspection{}, []string{
			"Complete bool `complete`", "Valid bool `valid`", "Totals struct `totals`",
			"Totals.CompactEntries int `compact_entries`", "Totals.LoadedEntries int `loaded_entries`", "Totals.Edges int `edges`",
			"Totals.ValidEdges int `valid_edges`", "Totals.InvalidEdges int `invalid_edges`", "Totals.EntryDiagnostics int `entry_diagnostics`",
			"Edges slice `edges`", "Edges.PredecessorLineageID string `predecessor_lineage_id`", "Edges.SuccessorLineageID string `successor_lineage_id`",
			"Edges.SuccessorRevision string `successor_revision`", "Edges.Valid bool `valid`", "Edges.AnomalyClasses slice `anomaly_classes`",
			"Edges.Problems slice `problems`", "EntryDiagnostics slice `entry_diagnostics`", "EntryDiagnostics.LineageID string `lineage_id`",
			"EntryDiagnostics.Problem string `problem`", "SanctionedExits slice `sanctioned_exits`",
			"SanctionedExits.LineageID string `successor_lineage_id`", "SanctionedExits.Operation string `operation`",
		}},
		{"storeStatus", storeStatus{}, []string{
			"Complete bool `complete`", "Authoritative bool `authoritative`", "Status string `status`", "Entries slice `entries`",
			"Entries.LineageID string `lineage_id`", "Entries.State string `state`", "Entries.Status string `status`",
			"Entries.Revision string `revision`", "Entries.SnapshotIdentity string `snapshot_identity`",
			"Entries.DiscardedWork struct `discarded_work`", "Entries.DiscardedWork.CapturedLensResults slice `captured_lens_results`",
			"Entries.DiscardedWork.FindingsPresent bool `findings_present`", "Entries.DiscardedWork.EvidenceRecordsPresent bool `evidence_records_present`",
			"Entries.Problems slice `problems`",
		}},
		{"dispositionRepairResult", dispositionRepairResult{}, []string{
			"DispositionProviderInputs ptr `disposition_provider_inputs`",
			"DispositionProviderInputs.PlanDigest string `plan_digest`", "DispositionProviderInputs.AuthorityInventoryRevision string `authority_inventory_revision`",
			"DispositionExecution ptr `disposition_execution`", "DispositionExecution.Status string `status`", "DispositionExecution.LineageID string `lineage_id`",
			"DispositionExecution.PlanDigest string `plan_digest`", "DispositionExecution.AuthorityInventoryRevision string `authority_inventory_revision`",
			"DispositionSelectors slice `disposition_selectors`", "DispositionSelectors.PredecessorLineageID string `predecessor_lineage_id`",
			"DispositionSelectors.PredecessorExpectedRevision string `predecessor_expected_revision`",
			"DispositionSelectors.SuccessorLineageID string `successor_lineage_id`", "DispositionSelectors.SuccessorExpectedRevision string `successor_expected_revision`",
		}},
		{"issue1800Authority", issue1800Authority{}, []string{
			"CorrectionBudget int `correction_budget`", "ProposedCorrectionLines ptr `proposed_correction_lines`",
			"InitialSnapshot struct `initial_snapshot`", "InitialSnapshot.Identity string `identity`",
		}},
	}
	for _, c := range cases {
		if got := contractB7ShapeOf(c.value); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s shape:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
	if got := fmt.Sprintf("%+v", storeInspection{}); got != "{Complete:false Valid:false Totals:{CompactEntries:0 LoadedEntries:0 Edges:0 ValidEdges:0 InvalidEdges:0 EntryDiagnostics:0} Edges:[] EntryDiagnostics:[] SanctionedExits:[]}" {
		t.Fatalf("zero storeInspection prints %s", got)
	}
}

func TestContractB7DispositionAuthorization(t *testing.T) {
	want := "lsh.review-disposition-authorization/v1\nschema=lsh.review-authority-disposition-plan/v1\nrepository=B\nclass=%s\nplan_digest=P\ninventory_revision=I\nactor=A\nreason=R"
	if got := dispositionAuthorization("B", "P", "I", "A", "R"); got != fmt.Sprintf(want, "content_mismatched_recovery_authorization") {
		t.Fatalf("default class = %q", got)
	}
	if got := dispositionAuthorization("B", "P", "I", "A", "R", "retired_compact_snapshot_identity"); got != fmt.Sprintf(want, "retired_compact_snapshot_identity") {
		t.Fatalf("one class = %q", got)
	}
	if got := dispositionAuthorization("B", "P", "I", "A", "R", "x", "y"); got != fmt.Sprintf(want, "content_mismatched_recovery_authorization") {
		t.Fatalf("two classes = %q", got)
	}
	if got := dispositionAuthorization("", "", "", "", ""); got != "lsh.review-disposition-authorization/v1\nschema=lsh.review-authority-disposition-plan/v1\nrepository=\nclass=content_mismatched_recovery_authorization\nplan_digest=\ninventory_revision=\nactor=\nreason=" {
		t.Fatalf("empty = %q", got)
	}
}

func TestContractB7ValidDispositionSHA256(t *testing.T) {
	for value, want := range map[string]bool{
		"sha256:" + strings.Repeat("a", 64): true,
		"sha256:" + strings.Repeat("z", 64): true,
		"sha256:" + strings.Repeat("é", 32): true,
		"sha256:" + strings.Repeat("a", 63): false,
		"sha256:" + strings.Repeat("a", 65): false,
		"SHA256:" + strings.Repeat("a", 64): false,
		strings.Repeat("a", 71):             false,
		"":                                  false,
	} {
		if validDispositionSHA256(value) != want {
			t.Errorf("validDispositionSHA256(%q) = %v", value, !want)
		}
	}
}

func TestContractB7InspectionAssertion(t *testing.T) {
	seen := storeInspection{}
	hook := inspectionAssertion("named", func(report storeInspection) error {
		seen = report
		if !report.Valid {
			return errors.New("not valid")
		}
		return nil
	})
	payload := ` {"valid":true,"totals":{"edges":2},"edges":[{"successor_revision":"R","anomaly_classes":["a"]}],"entry_diagnostics":[{"lineage_id":"L","problem":"p"}],"sanctioned_exits":[{"successor_lineage_id":"S","operation":"review repair","lineage_id":"ignored"}],"extra":1}` + "\n"
	if err := hook(nil, Observation{Stdout: payload}); err != nil {
		t.Fatal(err)
	}
	if !seen.Valid || seen.Totals.Edges != 2 || seen.Edges[0].SuccessorRevision != "R" || seen.EntryDiagnostics[0].Problem != "p" ||
		seen.SanctionedExits[0].LineageID != "S" || seen.SanctionedExits[0].Operation != "review repair" {
		t.Fatalf("decoded inspection = %+v", seen)
	}
	contractB7WantErr(t, hook(nil, Observation{Stdout: `{"valid":false}`}), "named: not valid")
	contractB7WantErr(t, hook(nil, Observation{Stdout: "oops", Stderr: "\n\nfirst\nsecond"}), "parse inspect-authority: invalid character 'o' looking for beginning of value (stderr: first)")
}

func TestContractB7RequireDispositionPlanEligible(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	inventory := "sha256:" + strings.Repeat("b", 64)
	sandbox := &Sandbox{Scratch: map[string]string{}}
	ok := Observation{Stdout: `{"disposition_provider_inputs":{"plan_digest":"` + digest + `","authority_inventory_revision":"` + inventory + `"}}`}
	if err := requireDispositionPlanEligible(sandbox, ok); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sandbox.Scratch, map[string]string{scratchDispositionPlanDigest: digest, scratchDispositionInventoryRevision: inventory}) {
		t.Fatalf("scratch = %q", sandbox.Scratch)
	}
	sandbox = &Sandbox{Scratch: map[string]string{}}
	contractB7WantErr(t, requireDispositionPlanEligible(sandbox, Observation{ExitCode: 2, Stderr: "boom\nmore"}), "review repair --preflight disposition plan exited 2: boom")
	contractB7WantErr(t, requireDispositionPlanEligible(sandbox, Observation{Stdout: "x"}), "parse review repair --preflight disposition plan: invalid character 'x' looking for beginning of value (stderr: )")
	contractB7WantErr(t, requireDispositionPlanEligible(sandbox, Observation{Stdout: `{}`}), "review repair --preflight did not surface an eligible leaf authority disposition plan: {DispositionProviderInputs:<nil> DispositionExecution:<nil> DispositionSelectors:[]}")
	for _, bad := range []string{
		`{"disposition_provider_inputs":{"plan_digest":"sha256:short","authority_inventory_revision":"` + inventory + `"}}`,
		`{"disposition_provider_inputs":{"plan_digest":"` + digest + `"}}`,
	} {
		contractB7WantErrPrefix(t, requireDispositionPlanEligible(sandbox, Observation{Stdout: bad}), "review repair --preflight did not surface an eligible leaf authority disposition plan: {DispositionProviderInputs:0x")
	}
	if len(sandbox.Scratch) != 0 {
		t.Fatalf("a refused plan wrote scratch %q", sandbox.Scratch)
	}
}

// ---------------------------------------------------------------------------
// Status reads and the abandon argv
// ---------------------------------------------------------------------------

const contractB7StatusEntries = `{"complete":true,"authoritative":true,"status":"blocked","entries":[{"lineage_id":"other","revision":"X"},` +
	`{"lineage_id":"L","state":"correction_required","status":"s","revision":"V","snapshot_identity":"S","problems":["p"],` +
	`"discarded_work":{"captured_lens_results":["risk","tests"],"findings_present":true,"evidence_records_present":false}}]}`

func TestContractB7ProveStoreStatus(t *testing.T) {
	h := contractB7NewHarness(t, false, contractB7Reply{stdout: " " + contractB7StatusEntries + "\n", code: 3})
	status, err := proveStoreStatus(h.run.sandbox)
	if err != nil {
		t.Fatal(err)
	}
	entry := status.Entries[1]
	if !status.Complete || !status.Authoritative || status.Status != "blocked" || len(status.Entries) != 2 || entry.LineageID != "L" ||
		entry.State != "correction_required" || entry.Status != "s" || entry.Revision != "V" || entry.SnapshotIdentity != "S" ||
		!reflect.DeepEqual(entry.Problems, []string{"p"}) || !reflect.DeepEqual(entry.DiscardedWork.CapturedLensResults, []string{"risk", "tests"}) || !entry.DiscardedWork.FindingsPresent {
		t.Fatalf("status = %+v", status)
	}
	repo := h.run.sandbox.Repo
	contractB7EqualArgv(t, "starts", h.starts(t), contractB7Argv("review", "status", "--cwd", repo))
	contractB7EqualArgv(t, "counted", h.calls())

	h = contractB7NewHarness(t, false, contractB7Reply{stdout: "no", stderr: "first\nsecond"})
	_, err = proveStoreStatus(h.run.sandbox)
	contractB7WantErr(t, err, "review status --cwd "+h.run.sandbox.Repo+": invalid character 'o' in literal null (expecting 'u') (stderr: first)")
}

func TestContractB7AbandonArgs(t *testing.T) {
	scratch := map[string]string{"lk": "L", "rk": "V", "sk": "S"}
	h := contractB7NewHarness(t, false, contractB7Reply{stdout: contractB7StatusEntries})
	h.run.sandbox.Scratch = scratch
	args, err := abandonArgs("lk", "rk", "sk", "ignored")(h.run.sandbox)
	if err != nil {
		t.Fatal(err)
	}
	repo := h.run.sandbox.Repo
	authorization := "lsh.review-abandon-authorization/v2\nlineage=L\nrevision=V\nsnapshot_identity=S\nreason=operator_disposition\ncaptured_lens_results=risk,tests\nfindings_present=true\nevidence_records_present=false\nactor=bench"
	if want := contractB7Argv("review", "abandon", "--cwd", repo, "--lineage", "L", "--expected-revision", "V", "--reason", "operator_disposition", "--actor", "bench", "--maintainer-authorization", authorization); !reflect.DeepEqual(args, want) {
		t.Fatalf("abandon argv:\n got %q\nwant %q", args, want)
	}
	contractB7EqualArgv(t, "starts", h.starts(t), contractB7Argv("review", "status", "--cwd", repo))
	contractB7EqualArgv(t, "counted", h.calls())

	for _, c := range []struct {
		scratch map[string]string
		want    string
	}{
		{map[string]string{"rk": "V", "sk": "S"}, `the fixture published no "lk", so this step has nothing to act on`},
		{map[string]string{"lk": "L", "rk": " ", "sk": "S"}, `the fixture published no "rk", so this step has nothing to act on`},
		{map[string]string{"lk": "L", "rk": "V"}, `the fixture published no "sk", so this step has nothing to act on`},
	} {
		h = contractB7NewHarness(t, false)
		h.run.sandbox.Scratch = c.scratch
		_, err := abandonArgs("lk", "rk", "sk", "")(h.run.sandbox)
		contractB7WantErr(t, err, c.want)
		if len(h.starts(t)) != 0 {
			t.Fatal("a missing scratch value starts the product")
		}
	}
	for _, c := range []struct{ status, want string }{
		{`{"entries":[{"lineage_id":"L","revision":"V2","snapshot_identity":"S"}]}`, `review status changed "L" from "V"/"S" to "V2"/"S" before abandonment`},
		{`{"entries":[{"lineage_id":"L","revision":"V","snapshot_identity":"S2"}]}`, `review status changed "L" from "V"/"S" to "V"/"S2" before abandonment`},
		{`{"entries":[{"lineage_id":"L","revision":"X","snapshot_identity":"S"},{"lineage_id":"L","revision":"V","snapshot_identity":"S"}]}`, `review status changed "L" from "V"/"S" to "X"/"S" before abandonment`},
		{`{"entries":[{"lineage_id":"other"}]}`, `review status no longer lists "L" for abandonment`},
		{`{}`, `review status no longer lists "L" for abandonment`},
	} {
		h = contractB7NewHarness(t, false, contractB7Reply{stdout: c.status})
		h.run.sandbox.Scratch = scratch
		_, err := abandonArgs("lk", "rk", "sk", "")(h.run.sandbox)
		contractB7WantErr(t, err, c.want)
	}
	h = contractB7NewHarness(t, false, contractB7Reply{stdout: "", stderr: "down"})
	h.run.sandbox.Scratch = scratch
	_, err = abandonArgs("lk", "rk", "sk", "")(h.run.sandbox)
	contractB7WantErr(t, err, "review status --cwd "+h.run.sandbox.Repo+": unexpected end of JSON input (stderr: down)")
}

// ---------------------------------------------------------------------------
// Journey declarations
// ---------------------------------------------------------------------------

func TestContractB7JourneyDeclarations(t *testing.T) {
	cases := []struct {
		journeys          []Journey
		id, title, source string
		steps             []string
		live              bool
	}{
		{issue1800Journeys(), "j91-audited-abandon-preplan-over-budget-correction",
			"#3587: an exact active-lineage pre-plan correction abandons audibly and requires a fresh review",
			"issue #1800 D1800 under #3587: exact audited abandon is the supported pre-plan exit for an active lineage",
			[]string{
				"fixture: repository | - | - | fixture=baseRepo",
				"clear any clone-local review override (a clone may only ever assert off) | review mode [--cwd --json] | review mode enable --scope clone --json --cwd /R |",
				"fixture: stage candidate | - | - | fixture=stageWaveCandidate",
				"start product-created compact review with an exact active lineage | review start [--cwd --lineage] | review start --lineage issue-1800-pre-plan-abandon --cwd /R |",
				"capture candidate finding and the full selected lens set for the exact active lineage | review capture-result [--lineage --target --expected-revision --lens --order --input] | - | composite=closure",
				"freeze the pre-plan correction authority | review status [--next-transition --contract --cwd] | - | composite=prepareIssue1800Authority",
				"fixture: edit the frozen path to budget plus one | - | - | fixture=applyIssue1800PrePlanEdit",
				"STATUS remains correction-plan-required | review status [--next-transition --contract --cwd] | - | composite=proveIssue1800PrePlanStatus",
				"forged and stale bindings refuse without mutation | review abandon [--lineage --expected-revision --reason --actor --maintainer-authorization] | - | composite=rejectIssue1800AbandonDecoys",
				"exact native abandon preserves audited provenance | review abandon [--lineage --expected-revision --reason --actor --maintainer-authorization] | - | composite=abandonIssue1800Authority",
				"fresh selectorless review is required while delivery returns unmanaged ordinary policy | review validate [--cwd --gate] | - | composite=proveIssue1800FreshReviewRequired",
			}, false},
		{issue2879Journeys(), "j92-released-compact-history-quarantines-without-compatibility",
			"Released compact history is quarantined through the bound repair plan", "issue #2879 D-2879",
			[]string{
				"fixture: repository | - | - | fixture=baseRepo",
				"clear any clone-local review override (a clone may only ever assert off) | review mode [--cwd --json] | review mode enable --scope clone --json --cwd /R |",
				"fixture: stage unrelated current target | - | - | fixture=closure",
				"fixture: replay exact released v2.2.4 authority bytes | - | - | fixture=issue2879HistoricalFixture",
				"unrelated malformed entry blocks historical preflight | review repair [--cwd --preflight] | - | composite=issue2879Plan",
				"inspect historical authority offers repair | review inspect-authority [--cwd] | review inspect-authority --cwd /R | after=closure",
				"preflight binds historical repair | review repair [--cwd --preflight] | review repair --preflight --cwd /R | after=requireDispositionPlanEligible",
				"forged and stale repair bindings refuse unchanged | review repair [--cwd --plan-digest --inventory-revision --actor --reason --authorization] | - | composite=issue2879Refuse",
				"authorized repair quarantines exactly once | review repair [--cwd --plan-digest --inventory-revision --actor --reason --authorization] | - | composite=issue2879Execute",
				"unrelated current target remains routable | review start [--cwd --lineage] | review start --lineage issue2879-current --cwd /R |",
				"decoy impossible identity remains ineligible | review repair [--cwd --preflight] | - | composite=issue2879Decoy",
			}, true},
		{issue2995Journeys(), "j2995-selector-scoped-historical-disposition-quarantine",
			"Two historical authority entries expose per-entry selector-scoped repair exits", "issue #2995",
			[]string{
				"fixture: repository | - | - | fixture=baseRepo",
				"clear any clone-local review override (a clone may only ever assert off) | review mode [--cwd --json] | review mode enable --scope clone --json --cwd /R |",
				"fixture: stage unrelated current target | - | - | fixture=closure",
				"fixture: replay exact released v2.2.0 authority bytes | - | - | fixture=issue2995HistoricalFixtures",
				"inspect-authority offers one per-entry exit per historical entry | review inspect-authority [--cwd] | review inspect-authority --cwd /R | after=closure",
				"selectorless preflight mints no plan but surfaces both selectors | review repair [--cwd --preflight] | review repair --preflight --cwd /R | after=requireIssue2995SelectorsSurfaced",
				"selector-scoped preflight mints exactly one entry's plan | review repair [--cwd --preflight --successor-lineage --successor-revision] | - | composite=issue2995SelectorPreflight",
				"authorized selector-scoped repair quarantines exactly once | review repair [--cwd --plan-digest --inventory-revision --actor --reason --authorization --successor-lineage --successor-revision] | - | composite=issue2995Execute",
				"sibling historical entry remains inspectable after the scoped repair | review inspect-authority [--cwd] | review inspect-authority --cwd /R | after=closure",
			}, true},
	}
	live := map[string]bool{}
	for _, journey := range Journeys() {
		live[journey.ID] = true
	}
	for _, c := range cases {
		if len(c.journeys) != 1 {
			t.Fatalf("%s: constructor returns %d journeys", c.id, len(c.journeys))
		}
		journey := c.journeys[0]
		if journey.ID != c.id || journey.Title != c.title || journey.Source != c.source || journey.Review != reviewOptedIn {
			t.Errorf("%s header = %q %q %q %q", c.id, journey.ID, journey.Title, journey.Source, journey.Review)
		}
		if got := contractB7DescribeSteps(journey); !reflect.DeepEqual(got, c.steps) {
			t.Errorf("%s steps:\n got %q\nwant %q", c.id, got, c.steps)
		}
		if live[c.id] != c.live {
			t.Errorf("%s live = %v, want %v", c.id, live[c.id], c.live)
		}
	}
	if retiredAtomicJourneyReplacements["j91-audited-abandon-preplan-over-budget-correction"] != "j111-approved-transaction-burns-and-shipped-gates-are-unmanaged" {
		t.Error("j91 is no longer retired in favor of j111")
	}
}

// TestContractB7StageAndCaptureClosures runs the inline fixture and the
// capture closure: the stage fixtures write their own docs page, and the
// capture step drives B5's selected-slot capture for issue1800Lineage.
func TestContractB7StageAndCaptureClosures(t *testing.T) {
	for _, c := range []struct {
		journeys []Journey
		name     string
	}{{issue2879Journeys(), "issue2879-current"}, {issue2995Journeys(), "issue2995-current"}} {
		h := contractB7NewHarness(t, true)
		if err := c.journeys[0].Steps[2].Fixture(h.run.sandbox); err != nil {
			t.Fatal(err)
		}
		page := filepath.Join(h.run.sandbox.Repo, "docs", c.name+".md")
		if string(contractB7Read(t, page)) != "# "+c.name+"\n\nplain prose, no executable content.\n" {
			t.Fatalf("%s page = %q", c.name, contractB7Read(t, page))
		}
		out, err := gitOut(h.run.sandbox, h.run.sandbox.Repo, "diff", "--cached", "--name-only")
		if err != nil || out != ".gitignore\ndocs/"+c.name+".md" {
			t.Fatalf("%s staged = %q %v", c.name, out, err)
		}
	}
	h := contractB7NewHarness(t, false, contractB7Reply{stdout: "{}"})
	err := issue1800Journeys()[0].Steps[4].Composite(h.run)
	contractB7WantErrPrefix(t, err, "exact active STATUS = authority=")
	if starts := h.starts(t); len(starts) != 1 || !strings.Contains(strings.Join(starts[0], " "), "--lineage issue-1800-pre-plan-abandon") {
		t.Fatalf("capture closure starts = %q", starts)
	}
}

// ---------------------------------------------------------------------------
// Issue 1800
// ---------------------------------------------------------------------------

const contractB7PrePlanState = `{"schema":"x","state":{"correction_budget":3,"proposed_correction_lines":null,"initial_snapshot":{"identity":"S"}}}`

func contractB7PrePlanStatus(state string) string {
	return `{"authority":{"lineage_id":"issue-1800-pre-plan-abandon","state":"` + state + `","revision":"V"},` +
		`"next_transition":{"kind":"collect","reason_code":"correction_plan_required"},"projection":{"paths":["candidate.go"]}}`
}

const contractB7Issue1800Entry = `{"entries":[{"lineage_id":"issue-1800-pre-plan-abandon","state":"correction_required","revision":"V","snapshot_identity":"S",` +
	`"discarded_work":{"captured_lens_results":["a"],"findings_present":true,"evidence_records_present":true}}]}`

func TestContractB7Issue1800StateAndEntry(t *testing.T) {
	h := contractB7NewHarness(t, true, contractB7Reply{stdout: contractB7Issue1800Entry}, contractB7Reply{stdout: `{"entries":[]}`})
	path := contractB7StatePath(h, issue1800Lineage)
	contractB7Write(t, path, []byte(contractB7PrePlanState))
	raw, state, err := issue1800State(h.run)
	if err != nil || string(raw) != contractB7PrePlanState || state.CorrectionBudget != 3 || state.ProposedCorrectionLines != nil || state.InitialSnapshot.Identity != "S" {
		t.Fatalf("issue1800State = %q %+v %v", raw, state, err)
	}
	entry, err := issue1800Entry(h.run)
	want := authorityEntry{LineageID: issue1800Lineage, State: "correction_required", Revision: "V", SnapshotIdentity: "S",
		DiscardedWork: authorityDiscardedWork{CapturedLensResults: []string{"a"}, FindingsPresent: true, EvidenceRecordsPresent: true}}
	if err != nil || !reflect.DeepEqual(entry, want) {
		t.Fatalf("issue1800Entry = %+v %v", entry, err)
	}
	_, err = issue1800Entry(h.run)
	contractB7WantErr(t, err, `native inventory omits "issue-1800-pre-plan-abandon"`)
	contractB7EqualArgv(t, "counted", h.calls())

	contractB7Write(t, path, []byte(`{"state":{"correction_budget":"x"}}`))
	raw, _, err = issue1800State(h.run)
	if string(raw) != `{"state":{"correction_budget":"x"}}` || err == nil {
		t.Fatalf("undecodable state = %q %v", raw, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	raw, _, err = issue1800State(h.run)
	contractB7WantErr(t, err, "open "+path+": no such file or directory")
	if raw != nil {
		t.Fatal("a missing state returns bytes")
	}
}

func TestContractB7PrepareIssue1800Authority(t *testing.T) {
	h := contractB7NewHarness(t, true, contractB7Reply{stdout: contractB7PrePlanStatus("correction_required")}, contractB7Reply{stdout: contractB7Issue1800Entry})
	contractB7Write(t, contractB7StatePath(h, issue1800Lineage), []byte(contractB7PrePlanState))
	if err := prepareIssue1800Authority(h.run); err != nil {
		t.Fatal(err)
	}
	repo := h.run.sandbox.Repo
	contractB7EqualArgv(t, "counted", h.calls(), contractB7Argv("review", "status", "--contract", "lsh.review-integration/v2", "--next-transition", "--lineage", issue1800Lineage, "--cwd", repo))
	want := map[string]string{"issue1800-budget": "3", "issue1800-state": contractB7PrePlanState, "issue1800-lineage": issue1800Lineage, "issue1800-revision": "V", "issue1800-snapshot": "S"}
	if !reflect.DeepEqual(h.run.sandbox.Scratch, want) {
		t.Fatalf("scratch = %q", h.run.sandbox.Scratch)
	}

	for name, c := range map[string]struct{ status, state, entry string }{
		"state":          {contractB7PrePlanStatus("reviewing"), contractB7PrePlanState, contractB7Issue1800Entry},
		"proposed lines": {contractB7PrePlanStatus("correction_required"), strings.Replace(contractB7PrePlanState, "null", "0", 1), contractB7Issue1800Entry},
		"zero budget":    {contractB7PrePlanStatus("correction_required"), strings.Replace(contractB7PrePlanState, ":3", ":0", 1), contractB7Issue1800Entry},
		"snapshot":       {contractB7PrePlanStatus("correction_required"), strings.Replace(contractB7PrePlanState, `"S"`, `"T"`, 1), contractB7Issue1800Entry},
		"revision":       {strings.Replace(contractB7PrePlanStatus("correction_required"), `"V"`, `"W"`, 1), contractB7PrePlanState, contractB7Issue1800Entry},
		"paths":          {strings.Replace(contractB7PrePlanStatus("correction_required"), `["candidate.go"]`, `["candidate.go","x"]`, 1), contractB7PrePlanState, contractB7Issue1800Entry},
		"entry":          {contractB7PrePlanStatus("correction_required"), contractB7PrePlanState, `{"entries":[]}`},
	} {
		h := contractB7NewHarness(t, true, contractB7Reply{stdout: c.status}, contractB7Reply{stdout: c.entry})
		contractB7Write(t, contractB7StatePath(h, issue1800Lineage), []byte(c.state))
		err := prepareIssue1800Authority(h.run)
		if !strings.HasPrefix(contractB7ErrText(err), "pre-plan authority = status:{") || len(h.run.sandbox.Scratch) != 0 {
			t.Errorf("%s: error %v, scratch %q", name, err, h.run.sandbox.Scratch)
		}
	}

	// A carried correction-plan STATUS replaces the counted status read.
	h = contractB7NewHarness(t, true, contractB7Reply{stdout: contractB7Issue1800Entry})
	h.run.sandbox.Scratch["last-event-correction-plan-status:"+issue1800Lineage] = contractB7PrePlanStatus("correction_required")
	contractB7Write(t, contractB7StatePath(h, issue1800Lineage), []byte(contractB7PrePlanState))
	if err := prepareIssue1800Authority(h.run); err != nil || len(h.calls()) != 0 || len(h.starts(t)) != 1 {
		t.Fatalf("carried status: %v, counted %q", err, h.calls())
	}
}

func TestContractB7ApplyIssue1800PrePlanEdit(t *testing.T) {
	for _, budget := range []int{1, 3} {
		h := contractB7NewHarness(t, true)
		sandbox := h.run.sandbox
		if err := stageWaveCandidate(sandbox); err != nil {
			t.Fatal(err)
		}
		sandbox.Scratch["issue1800-budget"] = strconv.Itoa(budget)
		if err := applyIssue1800PrePlanEdit(sandbox); err != nil {
			t.Fatal(err)
		}
		want := "package candidate\n\n" + strings.Repeat("// pre-plan correction detail\n", budget-1) + "func value() int { return 2 }\n"
		if got := string(contractB7Read(t, filepath.Join(sandbox.Repo, "candidate.go"))); got != want {
			t.Fatalf("budget %d candidate = %q", budget, got)
		}
	}
	h := contractB7NewHarness(t, true)
	sandbox := h.run.sandbox
	for value, want := range map[string]string{"0": `correction budget = "0", <nil>`, "x": `correction budget = "x", strconv.Atoi: parsing "x": invalid syntax`, "": `correction budget = "", strconv.Atoi: parsing "": invalid syntax`} {
		sandbox.Scratch["issue1800-budget"] = value
		contractB7WantErr(t, applyIssue1800PrePlanEdit(sandbox), want)
	}
	contractB7Absent(t, filepath.Join(sandbox.Repo, "candidate.go"))

	// Untracked candidate: numstat is empty.
	sandbox.Scratch["issue1800-budget"] = "3"
	contractB7WantErr(t, applyIssue1800PrePlanEdit(sandbox), `pre-plan correction numstat = "", <nil>`)
	// Staged with the edited last line already: only the detail lines count.
	if err := sandbox.write(filepath.Join(sandbox.Repo, "candidate.go"), "package candidate\n\nfunc value() int { return 2 }\n"); err != nil {
		t.Fatal(err)
	}
	if err := sandbox.git(sandbox.Repo, "add", "candidate.go"); err != nil {
		t.Fatal(err)
	}
	contractB7WantErr(t, applyIssue1800PrePlanEdit(sandbox), "pre-plan correction lines = 2+0, want 4: <nil>/<nil>")
	// A second changed file makes numstat two lines.
	if err := sandbox.write(filepath.Join(sandbox.Repo, ".gitignore"), "changed\n"); err != nil {
		t.Fatal(err)
	}
	if err := sandbox.git(sandbox.Repo, "add", ".gitignore"); err != nil {
		t.Fatal(err)
	}
	if err := sandbox.write(filepath.Join(sandbox.Repo, ".gitignore"), "changed again\n"); err != nil {
		t.Fatal(err)
	}
	contractB7WantErr(t, applyIssue1800PrePlanEdit(sandbox), "pre-plan correction numstat = \"1\\t1\\t.gitignore\\n2\\t0\\tcandidate.go\", <nil>")
}

// contractB7Frozen prepares a sandbox whose scratch already holds the frozen
// pre-plan authority, inventory and candidate.
func contractB7Frozen(t *testing.T, replies ...contractB7Reply) *contractB7Harness {
	t.Helper()
	h := contractB7NewHarness(t, true, replies...)
	contractB7Write(t, contractB7StatePath(h, issue1800Lineage), []byte(contractB7PrePlanState))
	contractB7Write(t, filepath.Join(h.run.sandbox.Repo, "candidate.go"), []byte("package candidate\n"))
	store, _, err := frozenAuthorityInventory(h.run)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{
		"issue1800-state": contractB7PrePlanState, "issue1800-store": string(store), "issue1800-candidate": "package candidate\n",
		"issue1800-lineage": issue1800Lineage, "issue1800-revision": "V", "issue1800-snapshot": "S",
	} {
		h.run.sandbox.Scratch[key] = value
	}
	return h
}

func TestContractB7ProveIssue1800PrePlanStatus(t *testing.T) {
	h := contractB7NewHarness(t, true, contractB7Reply{stdout: `{"code":"operation_failed"}`, code: 1}, contractB7Reply{stdout: contractB7Issue1800Entry})
	contractB7Write(t, contractB7StatePath(h, issue1800Lineage), []byte(contractB7PrePlanState))
	contractB7Write(t, filepath.Join(h.run.sandbox.Repo, "candidate.go"), []byte("edited\n"))
	h.run.sandbox.Scratch["issue1800-state"] = contractB7PrePlanState
	h.run.sandbox.Scratch["issue1800-revision"] = "V"
	if err := proveIssue1800PrePlanStatus(h.run); err != nil {
		t.Fatal(err)
	}
	repo := h.run.sandbox.Repo
	contractB7EqualArgv(t, "counted", h.calls(), contractB7Argv("review", "status", "--contract", "lsh.review-integration/v2", "--next-transition", "--lineage", issue1800Lineage, "--cwd", repo))
	wantStore := issue1800Lineage + "/review-state.json\n" + strconv.Itoa(len(contractB7PrePlanState)) + "\n" + contractB7PrePlanState
	if h.run.sandbox.Scratch["issue1800-store"] != wantStore || h.run.sandbox.Scratch["issue1800-candidate"] != "edited\n" {
		t.Fatalf("scratch = %q", h.run.sandbox.Scratch)
	}

	for name, replies := range map[string][]contractB7Reply{
		"exit 0":           {{stdout: `operation_failed`}, {stdout: contractB7Issue1800Entry}},
		"no failure code":  {{stdout: `{}`, code: 1}, {stdout: contractB7Issue1800Entry}},
		"revision changed": {{stdout: `operation_failed`, code: 1}, {stdout: strings.Replace(contractB7Issue1800Entry, `"V"`, `"W"`, 1)}},
	} {
		h := contractB7NewHarness(t, true, replies...)
		contractB7Write(t, contractB7StatePath(h, issue1800Lineage), []byte(contractB7PrePlanState))
		contractB7Write(t, filepath.Join(h.run.sandbox.Repo, "candidate.go"), []byte("edited\n"))
		h.run.sandbox.Scratch["issue1800-state"] = contractB7PrePlanState
		h.run.sandbox.Scratch["issue1800-revision"] = "V"
		err := proveIssue1800PrePlanStatus(h.run)
		if !strings.HasPrefix(contractB7ErrText(err), "pre-plan drift response = exit=") || h.run.sandbox.Scratch["issue1800-store"] != "" {
			t.Errorf("%s: %v", name, err)
		}
	}
	h = contractB7NewHarness(t, true, contractB7Reply{stdout: "operation_failed", code: 1}, contractB7Reply{stdout: contractB7Issue1800Entry})
	contractB7Write(t, contractB7StatePath(h, issue1800Lineage), []byte(contractB7PrePlanState))
	contractB7Write(t, filepath.Join(h.run.sandbox.Repo, "candidate.go"), []byte("edited\n"))
	h.run.sandbox.Scratch["issue1800-state"] = "other"
	h.run.sandbox.Scratch["issue1800-revision"] = "V"
	contractB7WantErr(t, proveIssue1800PrePlanStatus(h.run), `pre-plan drift response = exit=1 stdout="operation_failed" state={CorrectionBudget:3 ProposedCorrectionLines:<nil> InitialSnapshot:{Identity:S}} errors=<nil>/<nil>/<nil>/<nil>`)
}

func TestContractB7Issue1800Unchanged(t *testing.T) {
	h := contractB7Frozen(t)
	if err := issue1800Unchanged(h.run); err != nil {
		t.Fatal(err)
	}
	contractB7Write(t, filepath.Join(h.run.sandbox.Repo, "candidate.go"), []byte("changed\n"))
	contractB7WantErr(t, issue1800Unchanged(h.run), "candidate source changed after abandoned authorization: <nil>")
	contractB7Write(t, filepath.Join(contractB7Common(h), "lsh", "review-transactions", "v2", "z", "LOCK"), []byte("ignored"))
	contractB7Write(t, filepath.Join(h.run.sandbox.Repo, "candidate.go"), []byte("package candidate\n"))
	if err := issue1800Unchanged(h.run); err != nil {
		t.Fatalf("a LOCK file is not part of the inventory: %v", err)
	}
	contractB7Write(t, filepath.Join(contractB7Common(h), "lsh", "review-transactions", "v2", "z", "extra"), []byte("x"))
	contractB7WantErr(t, issue1800Unchanged(h.run), "active authority inventory changed after abandoned authorization: <nil>")
	path := contractB7StatePath(h, issue1800Lineage)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	contractB7WantErr(t, issue1800Unchanged(h.run), "authority changed after abandoned authorization: open "+path+": no such file or directory")
}

func TestContractB7RejectIssue1800AbandonDecoys(t *testing.T) {
	refuse := contractB7Reply{stdout: `{"error":"refused"}`, code: 1}
	h := contractB7Frozen(t, contractB7Reply{stdout: contractB7Issue1800Entry}, contractB7Reply{stdout: contractB7Issue1800Entry}, refuse, refuse)
	if err := rejectIssue1800AbandonDecoys(h.run); err != nil {
		t.Fatal(err)
	}
	repo := h.run.sandbox.Repo
	base := func(revision, actor string) []string {
		return contractB7Argv("review", "abandon", "--cwd", repo, "--lineage", issue1800Lineage, "--expected-revision", revision, "--reason", "operator_disposition", "--actor", "bench",
			"--maintainer-authorization", "lsh.review-abandon-authorization/v2\nlineage="+issue1800Lineage+"\nrevision="+revision+"\nsnapshot_identity=S\nreason=operator_disposition\ncaptured_lens_results=a\nfindings_present=true\nevidence_records_present=true\nactor="+actor)
	}
	status := contractB7Argv("review", "status", "--cwd", repo)
	contractB7EqualArgv(t, "starts", h.starts(t), status, status, base("V", "forged"), base("0", "bench"))
	contractB7EqualArgv(t, "counted", h.calls(), base("V", "forged"), base("0", "bench"))

	// A revision ending in 0 goes stale by ending in 1.
	entry0 := strings.Replace(contractB7Issue1800Entry, `"V"`, `"sha256:a0"`, 1)
	h = contractB7Frozen(t, contractB7Reply{stdout: entry0}, contractB7Reply{stdout: entry0}, refuse, refuse)
	h.run.sandbox.Scratch["issue1800-revision"] = "sha256:a0"
	if err := rejectIssue1800AbandonDecoys(h.run); err != nil {
		t.Fatal(err)
	}
	if got := h.calls()[1][7]; got != "sha256:a1" {
		t.Fatalf("stale revision = %q", got)
	}

	h = contractB7Frozen(t, contractB7Reply{stdout: contractB7Issue1800Entry}, contractB7Reply{stdout: contractB7Issue1800Entry}, contractB7Reply{stdout: `{}`})
	contractB7WantErr(t, rejectIssue1800AbandonDecoys(h.run), "forged abandon authorization succeeded")
	h = contractB7Frozen(t, contractB7Reply{stdout: contractB7Issue1800Entry}, contractB7Reply{stdout: contractB7Issue1800Entry}, refuse, contractB7Reply{stdout: `{"quarantine_path":""}`, code: 1})
	contractB7WantErr(t, rejectIssue1800AbandonDecoys(h.run), "stale abandon authorization succeeded")
	h = contractB7Frozen(t, contractB7Reply{stdout: contractB7Issue1800Entry}, contractB7Reply{stdout: contractB7Issue1800Entry}, refuse)
	if err := os.WriteFile(filepath.Join(h.bin, "act-3"), []byte("echo changed > '"+filepath.Join(h.run.sandbox.Repo, "candidate.go")+"'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	contractB7WantErr(t, rejectIssue1800AbandonDecoys(h.run), "forged decoy: candidate source changed after abandoned authorization: <nil>")

	h = contractB7Frozen(t, contractB7Reply{stdout: `{"entries":[]}`}, contractB7Reply{stdout: contractB7Issue1800Entry})
	contractB7WantErr(t, rejectIssue1800AbandonDecoys(h.run), `assemble native abandon authorization: native inventory omits "issue-1800-pre-plan-abandon" <nil>`)
	if len(h.calls()) != 0 {
		t.Fatal("an unassembled abandon runs a decoy")
	}
}

func contractB7AbandonResult(quarantine string) string {
	raw, _ := json.Marshal(map[string]any{
		"operation": "review/abandon",
		"record": map[string]any{
			"lineage_id": issue1800Lineage, "reason": "operator_disposition", "actor": "bench", "quarantine_path": quarantine,
			"abandonment": map[string]any{
				"schema": "lsh.review-abandon-authorization/v2", "lineage_id": issue1800Lineage, "revision": "V", "snapshot_identity": "S",
				"discarded_work": map[string]any{"captured_lens_results": []string{"a"}, "findings_present": true, "evidence_records_present": true},
			},
		},
	})
	return string(raw)
}

func TestContractB7AbandonIssue1800Authority(t *testing.T) {
	entry := contractB7Reply{stdout: contractB7Issue1800Entry}
	setup := func(t *testing.T, result string, after string) *contractB7Harness {
		quarantine := filepath.Join(t.TempDir(), "q")
		contractB7Write(t, filepath.Join(quarantine, "residue", "review-state.json"), []byte(contractB7PrePlanState))
		return contractB7Frozen(t, entry, entry, contractB7Reply{stdout: strings.ReplaceAll(result, "QUARANTINE", quarantine)}, contractB7Reply{stdout: after})
	}
	h := setup(t, contractB7AbandonResult("QUARANTINE"), `{"entries":[{"lineage_id":"other"}]}`)
	if err := abandonIssue1800Authority(h.run); err != nil {
		t.Fatal(err)
	}
	repo := h.run.sandbox.Repo
	status := contractB7Argv("review", "status", "--cwd", repo)
	if starts := h.starts(t); len(starts) != 4 || !reflect.DeepEqual(starts[0], status) || !reflect.DeepEqual(starts[1], status) || !reflect.DeepEqual(starts[3], status) ||
		len(h.calls()) != 1 || h.calls()[0][1] != "abandon" || h.calls()[0][13] != "lsh.review-abandon-authorization/v2\nlineage="+issue1800Lineage+"\nrevision=V\nsnapshot_identity=S\nreason=operator_disposition\ncaptured_lens_results=a\nfindings_present=true\nevidence_records_present=true\nactor=bench" {
		t.Fatalf("starts %q counted %q", h.starts(t), h.calls())
	}

	for from, to := range map[string]string{
		`"operation":"review/abandon"`:                     `"operation":"review/other"`,
		`"reason":"operator_disposition"`:                  `"reason":"other"`,
		`"actor":"bench"`:                                  `"actor":"other"`,
		`"schema":"lsh.review-abandon-authorization/v2"`:   `"schema":"other"`,
		`"captured_lens_results":["a"]`:                    `"captured_lens_results":["b"]`,
		`"findings_present":true`:                          `"findings_present":false`,
		`"evidence_records_present":true`:                  `"evidence_records_present":false`,
		`"quarantine_path":"QUARANTINE"`:                   `"quarantine_path":""`,
		`"revision":"V"`:                                   `"revision":"W"`,
		`"snapshot_identity":"S"`:                          `"snapshot_identity":"T"`,
		`"lineage_id":"issue-1800-pre-plan-abandon","quar`: `"lineage_id":"other","quar`,
	} {
		result := contractB7AbandonResult("QUARANTINE")
		if !strings.Contains(result, from) {
			t.Fatalf("abandon result fixture lacks %s: %s", from, result)
		}
		h := setup(t, strings.Replace(result, from, to, 1), `{}`)
		contractB7WantErrPrefix(t, abandonIssue1800Authority(h.run), "exact abandon result = exit 0 record={")
	}
	h = setup(t, contractB7AbandonResult("QUARANTINE"), `{}`)
	if err := os.WriteFile(filepath.Join(h.bin, "code-3"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	contractB7WantErrPrefix(t, abandonIssue1800Authority(h.run), "exact abandon result = exit 1 record={")
	h = setup(t, contractB7AbandonResult("/nonexistent-quarantine"), `{}`)
	contractB7WantErr(t, abandonIssue1800Authority(h.run), "abandon did not preserve quarantined authority or candidate bytes: open /nonexistent-quarantine/residue/review-state.json: no such file or directory/<nil>")
	h = setup(t, contractB7AbandonResult("QUARANTINE"), contractB7Issue1800Entry)
	contractB7WantErr(t, abandonIssue1800Authority(h.run), "abandoned authority remains active")
	h = setup(t, contractB7AbandonResult("QUARANTINE"), "")
	contractB7WantErr(t, abandonIssue1800Authority(h.run), "review status --cwd "+h.run.sandbox.Repo+": unexpected end of JSON input (stderr: )")
	h = contractB7Frozen(t, entry, contractB7Reply{stdout: `{}`})
	contractB7WantErr(t, abandonIssue1800Authority(h.run), `assemble exact abandon authorization: <nil> review status no longer lists "issue-1800-pre-plan-abandon" for abandonment`)
}

func TestContractB7ProveIssue1800FreshReviewRequired(t *testing.T) {
	fresh := `{"receipt":{"status":"not_applicable"},"next_transition":{"kind":"execute","execute":{"operation":"review.start"}}}`
	gate := `{"result":"invalidated","allowed":false,"delivery":"unmanaged","context":{"gate":"post-apply"}}`
	h := contractB7NewHarness(t, false, contractB7Reply{stdout: fresh}, contractB7Reply{stdout: gate})
	if err := proveIssue1800FreshReviewRequired(h.run); err != nil {
		t.Fatal(err)
	}
	repo := h.run.sandbox.Repo
	contractB7EqualArgv(t, "counted", h.calls(),
		contractB7Argv("review", "status", "--contract", "lsh.review-integration/v2", "--next-transition", "--cwd", repo),
		contractB7Argv("review", "validate", "--cwd", repo, "--gate", "post-apply"))

	for _, status := range []string{
		strings.Replace(fresh, "not_applicable", "approved", 1),
		strings.Replace(fresh, "review.start", "review.finalize", 1),
		strings.Replace(fresh, `"kind":"execute"`, `"kind":"collect"`, 1),
		`{"receipt":{"status":"not_applicable"},"authority":{"lineage_id":"L"},"next_transition":{"kind":"execute","execute":{"operation":"review.start"}}}`,
	} {
		h := contractB7NewHarness(t, false, contractB7Reply{stdout: status}, contractB7Reply{stdout: gate})
		contractB7WantErrPrefix(t, proveIssue1800FreshReviewRequired(h.run), "post-abandon fresh selectorless status={")
		if len(h.calls()) != 2 {
			t.Fatal("the gate runs before the status is judged")
		}
	}
	h = contractB7NewHarness(t, false, contractB7Reply{stdout: fresh}, contractB7Reply{stdout: strings.Replace(gate, "unmanaged", "managed", 1)})
	contractB7WantErrPrefix(t, proveIssue1800FreshReviewRequired(h.run), "post-abandon ordinary delivery: shipped gate = exit 0 payload=")
}

// ---------------------------------------------------------------------------
// Issue 2879
// ---------------------------------------------------------------------------

func TestContractB7Issue2879HistoricalFixture(t *testing.T) {
	h := contractB7NewHarness(t, true)
	contractB7WantErr(t, issue2879HistoricalFixture(h.run.sandbox), "released fixture digest drifted")
	contractB7Absent(t, filepath.Join(contractB7Common(h), "lsh"))

	contractB7Swap(t, &issue2879ReleasedRecord, contractB7Pre2879())
	if err := issue2879HistoricalFixture(h.run.sandbox); err != nil {
		t.Fatal(err)
	}
	path := contractB7StatePath(h, issue2879Lineage)
	if !bytes.Equal(contractB7Read(t, path), contractB7Pre2879()) {
		t.Fatal("the historical fixture wrote other bytes")
	}
	if info, _ := os.Stat(filepath.Dir(path)); info.Mode().Perm() != 0o755 {
		t.Fatalf("lineage directory mode = %v", info.Mode())
	}
}

func TestContractB7Issue2879Plan(t *testing.T) {
	blocked := `{"entry_diagnostics":[{"lineage_id":"review-f8708016a901b4ff","problem":"outdated_compact_state"},{"lineage_id":"z-unrelated","problem":"malformed_compact_state"}]}`
	setup := func(t *testing.T, replies ...contractB7Reply) *contractB7Harness {
		h := contractB7NewHarness(t, true, replies...)
		contractB7Write(t, contractB7StatePath(h, issue2879Lineage), issue2879ReleasedRecord)
		return h
	}
	h := setup(t, contractB7Reply{stdout: blocked}, contractB7Reply{stdout: `{"disposition_selectors":[]}`})
	unrelated := contractB7StatePath(h, "z-unrelated")
	if err := os.WriteFile(filepath.Join(h.bin, "act-1"), []byte("cp '"+unrelated+"' '"+filepath.Join(h.bin, "seen")+"'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := issue2879Plan(h.run); err != nil {
		t.Fatal(err)
	}
	repo := h.run.sandbox.Repo
	contractB7EqualArgv(t, "counted", h.calls(), contractB7Argv("review", "inspect-authority", "--cwd", repo), contractB7Argv("review", "repair", "--preflight", "--cwd", repo))
	if string(contractB7Read(t, filepath.Join(h.bin, "seen"))) != "{\n" {
		t.Fatal("the unrelated malformed record is not {\\n")
	}
	contractB7Absent(t, filepath.Dir(unrelated))

	for name, replies := range map[string][]contractB7Reply{
		"plan minted":      {{stdout: blocked}, {stdout: `{"disposition_provider_inputs":{}}`}},
		"one diagnostic":   {{stdout: `{"entry_diagnostics":[{"lineage_id":"review-f8708016a901b4ff","problem":"outdated_compact_state"}]}`}, {stdout: `{}`}},
		"inspect exit":     {{stdout: blocked, code: 1}, {stdout: `{}`}},
		"preflight exit":   {{stdout: blocked}, {stdout: `{}`, code: 1}},
		"preflight output": {{stdout: blocked}, {stdout: `nope`}},
	} {
		h := setup(t, replies...)
		contractB7WantErr(t, issue2879Plan(h.run), "unrelated malformed authority produced a historical disposition plan")
		if !bytes.Equal(contractB7Read(t, contractB7StatePath(h, "z-unrelated")), []byte("{\n")) {
			t.Errorf("%s: the unrelated record is not left behind", name)
		}
	}
	h = setup(t, contractB7Reply{stdout: blocked}, contractB7Reply{stdout: `{}`})
	contractB7Write(t, contractB7StatePath(h, issue2879Lineage), []byte("changed"))
	contractB7WantErr(t, issue2879Plan(h.run), "unrelated malformed authority produced a historical disposition plan")

	h = contractB7NewHarness(t, false)
	if err := os.MkdirAll(h.run.sandbox.Repo, 0o755); err != nil {
		t.Fatal(err)
	}
	contractB7WantErr(t, issue2879Plan(h.run), "prepare unrelated malformed authority")
	if len(h.starts(t)) != 0 {
		t.Fatal("an unprepared plan starts the product")
	}
}

func TestContractB7Issue2879Inspection(t *testing.T) {
	good := storeInspection{}
	if err := json.Unmarshal([]byte(`{"entry_diagnostics":[{"lineage_id":"review-f8708016a901b4ff","problem":"outdated_compact_state"}],"sanctioned_exits":[{"successor_lineage_id":"review-f8708016a901b4ff","operation":"review repair"}]}`), &good); err != nil {
		t.Fatal(err)
	}
	if err := requireIssue2879HistoricalInspection(good); err != nil {
		t.Fatal(err)
	}
	contractB7WantErr(t, requireIssue2879HistoricalInspection(storeInspection{}), "historical inspection = {Complete:false Valid:false Totals:{CompactEntries:0 LoadedEntries:0 Edges:0 ValidEdges:0 InvalidEdges:0 EntryDiagnostics:0} Edges:[] EntryDiagnostics:[] SanctionedExits:[]}")
	bad := good
	bad.SanctionedExits = append(bad.SanctionedExits[:0:0], bad.SanctionedExits...)
	bad.SanctionedExits[0].Operation = "review abandon"
	if requireIssue2879HistoricalInspection(bad) == nil {
		t.Fatal("a non-repair exit passes")
	}
	// The step's After wraps the check under its name.
	after := contractB7Journey(t, issue2879Journeys(), "j92-released-compact-history-quarantines-without-compatibility").Steps[5].After
	contractB7WantErrPrefix(t, after(nil, Observation{Stdout: "{}"}), "historical inspection: historical inspection = {")
	contractB7WantErrPrefix(t, after(nil, Observation{Stdout: "x"}), "parse inspect-authority: ")
	raw, _ := json.Marshal(good)
	if err := after(nil, Observation{Stdout: string(raw)}); err != nil {
		t.Fatal(err)
	}
}

func TestContractB7Issue2879Args(t *testing.T) {
	sandbox := &Sandbox{Repo: "/R"}
	if got := issue2879Args(sandbox, "P", "I", "why", "A"); !reflect.DeepEqual(got, contractB7Argv("review", "repair", "--cwd", "/R", "--plan-digest", "P", "--inventory-revision", "I", "--actor", "bench", "--reason", "why", "--authorization", "A")) {
		t.Fatalf("issue2879Args = %q", got)
	}
}

func TestContractB7Issue2879Refuse(t *testing.T) {
	refuse := contractB7Reply{stdout: "{}", code: 1}
	setup := func(t *testing.T, replies ...contractB7Reply) *contractB7Harness {
		h := contractB7NewHarness(t, true, replies...)
		contractB7Write(t, contractB7StatePath(h, issue2879Lineage), issue2879ReleasedRecord)
		h.run.sandbox.Scratch[scratchDispositionPlanDigest] = "P"
		h.run.sandbox.Scratch[scratchDispositionInventoryRevision] = "I"
		return h
	}
	h := setup(t, refuse, refuse, refuse)
	if err := issue2879Refuse(h.run); err != nil {
		t.Fatal(err)
	}
	repo := h.run.sandbox.Repo
	binding := contractB7SHA([]byte("lsh.review-repository-binding/v1\n" + contractB7Common(h)))
	auth := func(inventory, reason string) string {
		return "lsh.review-disposition-authorization/v1\nschema=lsh.review-authority-disposition-plan/v1\nrepository=" + binding +
			"\nclass=retired_compact_snapshot_identity\nplan_digest=P\ninventory_revision=" + inventory + "\nactor=bench\nreason=" + reason
	}
	argv := func(inventory, authorization string) []string {
		return contractB7Argv("review", "repair", "--cwd", repo, "--plan-digest", "P", "--inventory-revision", inventory, "--actor", "bench", "--reason", "quarantine released historical record", "--authorization", authorization)
	}
	contractB7EqualArgv(t, "counted", h.calls(),
		argv("I", auth("I", "forged authorization")),
		argv("I0", auth("I0", "quarantine released historical record")),
		argv("I", auth("I", "stale authorization")))

	h = setup(t, refuse, contractB7Reply{stdout: "{}"})
	contractB7WantErr(t, issue2879Refuse(h.run), `refused repair "quarantine released historical record" changed active authority`)
	h = setup(t, contractB7Reply{stdout: "{}", code: 1, action: "true"})
	if err := os.WriteFile(filepath.Join(h.bin, "act-1"), []byte("echo x >> '"+contractB7StatePath(h, issue2879Lineage)+"'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	contractB7WantErr(t, issue2879Refuse(h.run), `refused repair "forged authorization" changed active authority`)
	h = setup(t, refuse)
	if err := os.WriteFile(filepath.Join(h.bin, "act-1"), []byte("mkdir '"+contractB7Quarantine(h)+"'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	contractB7WantErr(t, issue2879Refuse(h.run), `refused repair "forged authorization" created quarantine residue`)

	h = contractB7NewHarness(t, true)
	contractB7WantErr(t, issue2879Refuse(h.run), "prepare repair refusals")
	if len(h.starts(t)) != 0 {
		t.Fatal("an unprepared refusal starts the product")
	}
}

func TestContractB7Issue2879Execute(t *testing.T) {
	committed := contractB7Reply{stdout: `{"disposition_execution":{"status":"committed"}}`}
	setup := func(t *testing.T, residue []byte, replies ...contractB7Reply) *contractB7Harness {
		h := contractB7NewHarness(t, true, replies...)
		contractB7Write(t, filepath.Join(contractB7Quarantine(h), "q1", "residue", "review-state.json"), residue)
		h.run.sandbox.Scratch[scratchDispositionPlanDigest] = "P"
		h.run.sandbox.Scratch[scratchDispositionInventoryRevision] = "I"
		return h
	}
	h := setup(t, issue2879ReleasedRecord, committed, committed, contractB7Reply{stdout: "{}"})
	if err := issue2879Execute(h.run); err != nil {
		t.Fatal(err)
	}
	repo := h.run.sandbox.Repo
	authorization := dispositionAuthorization(contractB7SHA([]byte("lsh.review-repository-binding/v1\n"+contractB7Common(h))), "P", "I", "bench", "quarantine released historical record", "retired_compact_snapshot_identity")
	repair := issue2879Args(h.run.sandbox, "P", "I", "quarantine released historical record", authorization)
	contractB7EqualArgv(t, "counted", h.calls(), repair, repair, contractB7Argv("review", "status", "--cwd", repo))

	h = setup(t, issue2879ReleasedRecord, committed, contractB7Reply{stdout: `{"disposition_execution":{"status":"pending"}}`})
	contractB7WantErr(t, issue2879Execute(h.run), `historical repair replay 1 = {"disposition_execution":{"status":"pending"}}`)
	h = setup(t, issue2879ReleasedRecord, contractB7Reply{stdout: `{}`})
	contractB7WantErr(t, issue2879Execute(h.run), `historical repair replay 0 = {}`)
	h = setup(t, issue2879ReleasedRecord, contractB7Reply{stdout: committed.stdout, code: 1})
	contractB7WantErrPrefix(t, issue2879Execute(h.run), "historical repair replay 0 = ")

	h = setup(t, issue2879ReleasedRecord, committed, committed)
	contractB7Write(t, contractB7StatePath(h, issue2879Lineage), []byte("{}"))
	contractB7WantErr(t, issue2879Execute(h.run), "historical authority remains active")
	h = setup(t, issue2879ReleasedRecord, committed, committed)
	contractB7Write(t, filepath.Join(contractB7Quarantine(h), "q2", "x"), []byte("x"))
	contractB7WantErr(t, issue2879Execute(h.run), "historical quarantine missing")
	h = setup(t, []byte("other"), committed, committed)
	contractB7WantErr(t, issue2879Execute(h.run), "historical quarantine did not preserve original bytes")
	h = setup(t, issue2879ReleasedRecord, committed, committed)
	contractB7Write(t, filepath.Join(contractB7Quarantine(h), "q1", "residue", "review-receipt.json"), []byte("{}"))
	contractB7WantErr(t, issue2879Execute(h.run), "historical repair created a receipt")
	h = setup(t, issue2879ReleasedRecord, committed, committed, contractB7Reply{stdout: `{"entries":[{"lineage_id":"review-f8708016a901b4ff"}]}`})
	contractB7WantErr(t, issue2879Execute(h.run), `status after historical repair = {"entries":[{"lineage_id":"review-f8708016a901b4ff"}]}`)
	h = setup(t, issue2879ReleasedRecord, committed, committed, contractB7Reply{stdout: "x", code: 1})
	contractB7WantErr(t, issue2879Execute(h.run), "status after historical repair = x")
}

func TestContractB7Issue2879Decoy(t *testing.T) {
	malformed := `{"entry_diagnostics":[{"lineage_id":"review-f8708016a901b4ff","problem":"malformed_compact_state"}]}`
	h := contractB7NewHarness(t, true, contractB7Reply{stdout: malformed}, contractB7Reply{stdout: `{}`})
	if err := issue2879Decoy(h.run); err != nil {
		t.Fatal(err)
	}
	repo := h.run.sandbox.Repo
	contractB7EqualArgv(t, "counted", h.calls(), contractB7Argv("review", "inspect-authority", "--cwd", repo), contractB7Argv("review", "repair", "--preflight", "--cwd", repo))
	written := contractB7Read(t, contractB7StatePath(h, issue2879Lineage))
	if contractB7SHA(written) != "sha256:854ff47fa14081b7bc4630a212a6a3c04021e29cbeaa07fcf6da61df5d4082b8" || len(written) != 1997 ||
		!strings.Contains(string(written), `"revision": "sha256:47d96a3666a088f09d570d15c2bc44647a310cb7d74f7f5a13283d27c3ea0e9e"`) ||
		strings.Count(string(written), `"identity": "sha256:`+strings.Repeat("0", 64)+`"`) != 2 {
		t.Fatalf("decoy record = %s", written)
	}
	if _, err := loadStoreRecord(contractB7StatePath(h, issue2879Lineage)); err != nil {
		t.Fatalf("the decoy is checksum-valid: %v", err)
	}

	for _, replies := range [][]contractB7Reply{
		{{stdout: `{"entry_diagnostics":[{"lineage_id":"review-f8708016a901b4ff","problem":"outdated_compact_state"}]}`}, {stdout: `{}`}},
		{{stdout: strings.Replace(malformed, "]}", `],"sanctioned_exits":[{"operation":"review repair"}]}`, 1)}, {stdout: `{}`}},
		{{stdout: malformed}, {stdout: `{"disposition_provider_inputs":{}}`}},
		{{stdout: malformed, code: 1}, {stdout: `{}`}},
		{{stdout: malformed}, {stdout: `{}`, code: 1}},
	} {
		h := contractB7NewHarness(t, true, replies...)
		contractB7WantErr(t, issue2879Decoy(h.run), "checksum-valid impossible identity received historical treatment")
	}

	// The truly released bytes carry a gentle-ai revision and cannot be forged.
	contractB7Swap(t, &issue2879ReleasedRecord, contractB7Pre2879())
	h = contractB7NewHarness(t, true)
	contractB7WantErrPrefix(t, issue2879Decoy(h.run), "this axis can no longer reproduce the product's canonical state bytes: review-state.json records revision sha256:a3a11e21759e3c36b32f17ccb1d15995029226661e38b2ca9ba9bf79e676ceab and re-derives as ")
	if len(h.starts(t)) != 0 {
		t.Fatal("an unloadable decoy starts the product")
	}
}

// ---------------------------------------------------------------------------
// Issue 2995
// ---------------------------------------------------------------------------

func TestContractB7Issue2995HistoricalFixtures(t *testing.T) {
	h := contractB7NewHarness(t, true)
	contractB7WantErr(t, issue2995HistoricalFixtures(h.run.sandbox), "released fixture for review-a39b858db5f00bbb digest drifted from its PROVENANCE pin")
	contractB7Absent(t, filepath.Join(contractB7Common(h), "lsh"))

	contractB7Swap(t, &issue2995ApprovedRecord, contractB7Renamed2995(issue2995ApprovedRecord))
	contractB7WantErr(t, issue2995HistoricalFixtures(h.run.sandbox), "released fixture for review-a3118da0f4a4c425 digest drifted from its PROVENANCE pin")
	if !bytes.Equal(contractB7Read(t, contractB7StatePath(h, issue2995ApprovedLineage)), issue2995ApprovedRecord) {
		t.Fatal("the approved record is written before the escalated digest is checked")
	}
	contractB7Swap(t, &issue2995EscalatedRecord, contractB7Renamed2995(issue2995EscalatedRecord))
	if err := issue2995HistoricalFixtures(h.run.sandbox); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(contractB7Read(t, contractB7StatePath(h, issue2995EscalatedLineage)), issue2995EscalatedRecord) {
		t.Fatal("the escalated record differs")
	}
}

func contractB7Diag(pairs ...string) string {
	diagnostics, exits := []string{}, []string{}
	for _, lineage := range pairs {
		diagnostics = append(diagnostics, `{"lineage_id":"`+lineage+`","problem":"outdated_compact_state"}`)
		exits = append(exits, `{"successor_lineage_id":"`+lineage+`","operation":"review repair"}`)
	}
	return `{"entry_diagnostics":[` + strings.Join(diagnostics, ",") + `],"sanctioned_exits":[` + strings.Join(exits, ",") + `]}`
}

func contractB7Inspection(t *testing.T, payload string) storeInspection {
	t.Helper()
	var report storeInspection
	if err := json.Unmarshal([]byte(payload), &report); err != nil {
		t.Fatal(err)
	}
	return report
}

func TestContractB7Issue2995Inspections(t *testing.T) {
	both := contractB7Inspection(t, contractB7Diag(issue2995EscalatedLineage, issue2995ApprovedLineage))
	if err := requireIssue2995Inspection(both); err != nil {
		t.Fatal(err)
	}
	reversed := contractB7Inspection(t, contractB7Diag(issue2995ApprovedLineage, issue2995EscalatedLineage))
	contractB7WantErr(t, requireIssue2995Inspection(reversed), "two-historical inspection diagnostics = [{LineageID:review-a39b858db5f00bbb Problem:outdated_compact_state} {LineageID:review-a3118da0f4a4c425 Problem:outdated_compact_state}]")
	noExits := both
	noExits.SanctionedExits = nil
	contractB7WantErr(t, requireIssue2995Inspection(noExits), "two-historical inspection sanctioned exits = []")

	sibling := contractB7Inspection(t, contractB7Diag(issue2995ApprovedLineage))
	if err := requireIssue2995SiblingInspection(sibling); err != nil {
		t.Fatal(err)
	}
	contractB7WantErr(t, requireIssue2995SiblingInspection(both), "post-repair inspection diagnostics = [{LineageID:review-a3118da0f4a4c425 Problem:outdated_compact_state} {LineageID:review-a39b858db5f00bbb Problem:outdated_compact_state}]")
	wrongExit := contractB7Inspection(t, strings.Replace(contractB7Diag(issue2995ApprovedLineage), `"operation":"review repair"`, `"operation":"review abandon"`, 1))
	contractB7WantErr(t, requireIssue2995SiblingInspection(wrongExit), "post-repair inspection sanctioned exits = [{LineageID:review-a39b858db5f00bbb Operation:review abandon}]")

	steps := contractB7Journey(t, issue2995Journeys(), "j2995-selector-scoped-historical-disposition-quarantine").Steps
	contractB7WantErrPrefix(t, steps[4].After(nil, Observation{Stdout: "{}"}), "two-historical inspection: two-historical inspection diagnostics = []")
	contractB7WantErrPrefix(t, steps[8].After(nil, Observation{Stdout: "{}"}), "post-repair inspection: post-repair inspection diagnostics = []")
}

func contractB7Selectors(entries ...[4]string) string {
	parts := []string{}
	for _, entry := range entries {
		parts = append(parts, `{"predecessor_lineage_id":"`+entry[0]+`","predecessor_expected_revision":"`+entry[1]+`","successor_lineage_id":"`+entry[2]+`","successor_expected_revision":"`+entry[3]+`"}`)
	}
	return `{"disposition_selectors":[` + strings.Join(parts, ",") + `]}`
}

func TestContractB7Issue2995SelectorsSurfaced(t *testing.T) {
	escalated := [4]string{"", "", issue2995EscalatedLineage, issue2995EscalatedDigest}
	approved := [4]string{"", "", issue2995ApprovedLineage, issue2995ApprovedDigest}
	sandbox := &Sandbox{Scratch: map[string]string{}}
	if err := requireIssue2995SelectorsSurfaced(sandbox, Observation{Stdout: contractB7Selectors(escalated, approved)}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sandbox.Scratch, map[string]string{
		scratchDispositionSelector:          "\n\n" + issue2995EscalatedLineage + "\n" + issue2995EscalatedDigest,
		scratchDispositionRemainingSelector: "\n\n" + issue2995ApprovedLineage + "\n" + issue2995ApprovedDigest,
	}) {
		t.Fatalf("scratch = %q", sandbox.Scratch)
	}

	sandbox = &Sandbox{Scratch: map[string]string{}}
	contractB7WantErr(t, requireIssue2995SelectorsSurfaced(sandbox, Observation{ExitCode: 1, Stderr: "no"}), "review repair --preflight two-historical shape exited 1: no")
	contractB7WantErr(t, requireIssue2995SelectorsSurfaced(sandbox, Observation{Stdout: contractB7Selectors(escalated)}),
		"review repair --preflight did not surface two per-entry historical selectors: {DispositionProviderInputs:<nil> DispositionExecution:<nil> DispositionSelectors:[{PredecessorLineageID: PredecessorExpectedRevision: SuccessorLineageID:review-a3118da0f4a4c425 SuccessorExpectedRevision:sha256:2c24d72820ddcae29676278db30fc5399e0a066db879f24bf0b57c246b5a9a5a}]}")
	contractB7WantErrPrefix(t, requireIssue2995SelectorsSurfaced(sandbox, Observation{Stdout: strings.Replace(contractB7Selectors(escalated, approved), "{", `{"disposition_provider_inputs":{},`, 1)}),
		"review repair --preflight did not surface two per-entry historical selectors: {DispositionProviderInputs:0x")
	contractB7WantErr(t, requireIssue2995SelectorsSurfaced(sandbox, Observation{Stdout: contractB7Selectors(approved, [4]string{"P", "", issue2995EscalatedLineage, issue2995EscalatedDigest})}),
		"historical selector 0 = {PredecessorLineageID: PredecessorExpectedRevision: SuccessorLineageID:review-a39b858db5f00bbb SuccessorExpectedRevision:sha256:4aea6869248009c585d31c93647ab9feb1873e611beff4b5da26e89681c4edc1}, want review-a3118da0f4a4c425 bound to sha256:2c24d72820ddcae29676278db30fc5399e0a066db879f24bf0b57c246b5a9a5a")
	contractB7WantErr(t, requireIssue2995SelectorsSurfaced(sandbox, Observation{Stdout: contractB7Selectors(escalated, [4]string{"", "R", issue2995ApprovedLineage, issue2995ApprovedDigest})}),
		"historical selector 1 carries predecessor identity: {PredecessorLineageID: PredecessorExpectedRevision:R SuccessorLineageID:review-a39b858db5f00bbb SuccessorExpectedRevision:sha256:4aea6869248009c585d31c93647ab9feb1873e611beff4b5da26e89681c4edc1}")
	if len(sandbox.Scratch) != 0 {
		t.Fatalf("a refused shape wrote scratch %q", sandbox.Scratch)
	}
}

func TestContractB7Issue2995SelectedSelector(t *testing.T) {
	sandbox := &Sandbox{Scratch: map[string]string{scratchDispositionSelector: "\n\nL\nR"}}
	if fields, err := issue2995SelectedSelector(sandbox); err != nil || !reflect.DeepEqual(fields, []string{"", "", "L", "R"}) {
		t.Fatalf("fields = %q %v", fields, err)
	}
	for _, value := range []string{"P\n\nL\nR", "\nP\nL\nR", "\n\n\nR", "\n\nL\n", "\n\nL\nR\n", "\n\nL"} {
		sandbox.Scratch[scratchDispositionSelector] = value
		_, err := issue2995SelectedSelector(sandbox)
		contractB7WantErr(t, err, "j2995 retained an incomplete historical selector")
	}
	delete(sandbox.Scratch, scratchDispositionSelector)
	_, err := issue2995SelectedSelector(sandbox)
	contractB7WantErr(t, err, `the fixture published no "damaged-store/disposition-selector", so this step has nothing to act on`)
}

func TestContractB7Issue2995SelectorPreflight(t *testing.T) {
	scoped := contractB7Reply{stdout: `{"disposition_provider_inputs":{"plan_digest":"P","authority_inventory_revision":"I"}}`}
	stale := contractB7Reply{stderr: "expected revision no longer matches", code: 1}
	setup := func(t *testing.T, replies ...contractB7Reply) *contractB7Harness {
		h := contractB7NewHarness(t, false, replies...)
		h.run.sandbox.Scratch[scratchDispositionSelector] = "\n\nL\nR"
		return h
	}
	h := setup(t, scoped, stale)
	if err := issue2995SelectorPreflight(h.run); err != nil {
		t.Fatal(err)
	}
	repo := h.run.sandbox.Repo
	contractB7EqualArgv(t, "counted", h.calls(),
		contractB7Argv("review", "repair", "--preflight", "--successor-lineage", "L", "--successor-revision", "R", "--cwd", repo),
		contractB7Argv("review", "repair", "--preflight", "--successor-lineage", "L", "--successor-revision", strings.Repeat("0", 64), "--cwd", repo))
	if h.run.sandbox.Scratch[scratchDispositionPlanDigest] != "P" || h.run.sandbox.Scratch[scratchDispositionInventoryRevision] != "I" {
		t.Fatalf("scratch = %q", h.run.sandbox.Scratch)
	}

	h = setup(t, contractB7Reply{stdout: `{"disposition_provider_inputs":{},"disposition_selectors":[{}]}`, stderr: "e"})
	contractB7WantErr(t, issue2995SelectorPreflight(h.run), `selector-scoped preflight did not mint exactly one entry's plan: 0 / {"disposition_provider_inputs":{},"disposition_selectors":[{}]} / e`)
	h = setup(t, contractB7Reply{stdout: `{}`})
	contractB7WantErr(t, issue2995SelectorPreflight(h.run), "selector-scoped preflight did not mint exactly one entry's plan: 0 / {} / ")
	h = setup(t, scoped, contractB7Reply{stderr: "refused", code: 2})
	contractB7WantErr(t, issue2995SelectorPreflight(h.run), "stale historical selector = 2 / refused")
	h = setup(t, scoped, contractB7Reply{stderr: "no longer matches"})
	contractB7WantErr(t, issue2995SelectorPreflight(h.run), "stale historical selector = 0 / no longer matches")
	if h.run.sandbox.Scratch[scratchDispositionPlanDigest] != "P" {
		t.Fatal("the plan is remembered before the stale check")
	}
	h = contractB7NewHarness(t, false)
	contractB7WantErr(t, issue2995SelectorPreflight(h.run), `the fixture published no "damaged-store/disposition-selector", so this step has nothing to act on`)
}

func TestContractB7Issue2995Execute(t *testing.T) {
	committed := contractB7Reply{stdout: `{"disposition_execution":{"status":"committed","lineage_id":"review-a3118da0f4a4c425"}}`}
	setup := func(t *testing.T, residue, sibling []byte, replies ...contractB7Reply) *contractB7Harness {
		h := contractB7NewHarness(t, true, replies...)
		contractB7Write(t, filepath.Join(contractB7Quarantine(h), "q1", "residue", "review-state.json"), residue)
		if sibling != nil {
			contractB7Write(t, contractB7StatePath(h, issue2995ApprovedLineage), sibling)
		}
		h.run.sandbox.Scratch[scratchDispositionSelector] = "\n\n" + issue2995EscalatedLineage + "\nSR"
		h.run.sandbox.Scratch[scratchDispositionRemainingSelector] = "\n\n" + issue2995ApprovedLineage + "\nAR"
		h.run.sandbox.Scratch[scratchDispositionPlanDigest] = "P"
		h.run.sandbox.Scratch[scratchDispositionInventoryRevision] = "I"
		return h
	}
	h := setup(t, issue2995EscalatedRecord, issue2995ApprovedRecord, committed, committed)
	if err := issue2995Execute(h.run); err != nil {
		t.Fatal(err)
	}
	repo := h.run.sandbox.Repo
	authorization := "lsh.review-disposition-authorization/v1\nschema=lsh.review-authority-disposition-plan/v1\nrepository=" + contractB7SHA([]byte("lsh.review-repository-binding/v1\n"+contractB7Common(h))) +
		"\nclass=retired_compact_snapshot_identity\nplan_digest=P\ninventory_revision=I\nactor=bench\nreason=quarantine released historical entry"
	repair := contractB7Argv("review", "repair", "--cwd", repo, "--plan-digest", "P", "--inventory-revision", "I", "--actor", "bench", "--reason", "quarantine released historical entry",
		"--authorization", authorization, "--successor-lineage", issue2995EscalatedLineage, "--successor-revision", "SR")
	contractB7EqualArgv(t, "counted", h.calls(), repair, repair)

	h = setup(t, issue2995EscalatedRecord, issue2995ApprovedRecord, committed, contractB7Reply{stdout: `{"disposition_execution":{"status":"committed","lineage_id":"other"}}`, stderr: "w"})
	contractB7WantErr(t, issue2995Execute(h.run), `selector-scoped historical repair attempt 1 = 0 / {"disposition_execution":{"status":"committed","lineage_id":"other"}} / w`)
	h = setup(t, issue2995EscalatedRecord, issue2995ApprovedRecord, contractB7Reply{stdout: committed.stdout, code: 3})
	contractB7WantErrPrefix(t, issue2995Execute(h.run), "selector-scoped historical repair attempt 0 = 3 / ")
	h = setup(t, issue2995EscalatedRecord, issue2995ApprovedRecord, committed, committed)
	contractB7Write(t, contractB7StatePath(h, issue2995EscalatedLineage), []byte("{}"))
	contractB7WantErr(t, issue2995Execute(h.run), "selected historical entry remains active: <nil>")
	h = setup(t, issue2995EscalatedRecord, []byte("changed"), committed, committed)
	contractB7WantErr(t, issue2995Execute(h.run), "selector-scoped repair changed the sibling historical entry")
	h = setup(t, issue2995EscalatedRecord, nil, committed, committed)
	contractB7WantErr(t, issue2995Execute(h.run), "selector-scoped repair changed the sibling historical entry")
	h = setup(t, issue2995EscalatedRecord, issue2995ApprovedRecord, committed, committed)
	contractB7Write(t, filepath.Join(contractB7Quarantine(h), "q2"), []byte("x"))
	contractB7WantErrPrefix(t, issue2995Execute(h.run), "selector-scoped repair quarantine inventory = [")
	h = setup(t, issue2995ApprovedRecord, issue2995ApprovedRecord, committed, committed)
	contractB7WantErr(t, issue2995Execute(h.run), "quarantine did not preserve the selected entry's exact released bytes")

	// The sibling is read from the remaining selector without validation.
	h = setup(t, issue2995EscalatedRecord, issue2995ApprovedRecord, committed, committed)
	delete(h.run.sandbox.Scratch, scratchDispositionRemainingSelector)
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("a missing remaining selector does not panic")
			}
		}()
		_ = issue2995Execute(h.run)
	}()
	h = contractB7NewHarness(t, true)
	contractB7WantErr(t, issue2995Execute(h.run), `the fixture published no "damaged-store/disposition-selector", so this step has nothing to act on`)
}

// contractB7DescribeSteps renders each step as
// "name | requires verb [flags] | argv | markers", evaluating Args for Repo
// /R. Markers name the top-level function a Fixture, Composite or After
// references ("closure" when it is built inline or by a factory).
func contractB7DescribeSteps(journey Journey) []string {
	sandbox := &Sandbox{Repo: "/R", Scratch: map[string]string{}}
	out := []string{}
	for _, step := range journey.Steps {
		requires := "-"
		if step.Requires != nil {
			requires = strings.Join(step.Requires.Verb, " ") + " [" + strings.Join(step.Requires.Flags, " ") + "]"
		}
		args := "-"
		if step.Args != nil {
			if argv, err := step.Args(sandbox); err != nil {
				args = "ERR:" + err.Error()
			} else {
				args = strings.Join(argv, " ")
			}
		}
		markers := ""
		if step.Fixture != nil {
			markers += " fixture=" + contractB7FuncName(step.Fixture)
		}
		if step.Composite != nil {
			markers += " composite=" + contractB7FuncName(step.Composite)
		}
		if step.After != nil {
			markers += " after=" + contractB7FuncName(step.After)
		}
		if step.AbortOnBlock || step.ByDesign != nil || step.Stdin != "" || step.Skip != nil || step.DeadEnd || step.ModelRun {
			markers += " OTHER"
		}
		out = append(out, fmt.Sprintf("%s | %s | %s |%s", step.Name, requires, args, markers))
	}
	return out
}

// contractB7FuncName names a top-level function value, or "closure".
func contractB7FuncName(f any) string {
	name := runtime.FuncForPC(reflect.ValueOf(f).Pointer()).Name()
	name = name[strings.LastIndex(name, "/")+1:]
	name = name[strings.Index(name, ".")+1:]
	if strings.Contains(name, ".func") {
		return "closure"
	}
	return name
}
