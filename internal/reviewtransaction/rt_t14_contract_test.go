package reviewtransaction

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Characterization tests for unit T14 (docs/specs/go/reviewtransaction-t14.md):
// rar_path_safety.go, rar_path_safety_unix.go, rar_path_safety_fuse_other.go,
// rar_authority_repository.go, rar_unsupported_filesystem.go, rdd_mode.go.

const contractT14UnsafeMessage = "unsafe RAR authority path; restore trusted ownership of the reported " +
	"path (chown on POSIX; takeown or icacls /setowner on Windows) or " +
	"remove the symlink/reparse point, then rerun the command"

// contractT14Dir returns a fresh temporary directory with every symlinked
// ancestor resolved: the no-follow walk refuses /var -> /private/var.
func contractT14Dir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func contractT14Env(t *testing.T) {
	t.Helper()
	home := contractT14Dir(t)
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
}

// contractT14Repo creates an empty Git repository and returns its root; its
// Git common directory is <root>/.git.
func contractT14Repo(t *testing.T) string {
	t.Helper()
	contractT14Env(t)
	root := contractT14Dir(t)
	command := exec.Command("git", "init", "-q", root)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	return root
}

func contractT14Mode(t *testing.T, path string) fs.FileMode {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func contractT14Write(t *testing.T, path string, payload []byte, mode fs.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, payload, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func contractT14Mkdir(t *testing.T, path string, mode fs.FileMode) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func contractT14ErrText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func contractT14Same(t *testing.T, label, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got: %s\nwant: %s", label, got, want)
	}
}

func TestContractT14Constants(t *testing.T) {
	got := []string{
		RDDModeStatusSchema, rddModeOverrideSchema, rddModeDigestDomain, rddModeDirectory, rddModeLockName,
		rddModeGenerationPrefix, rddModeGenerationSuffix, rddModeOverrideInherit, rddConsentSchema, rddConsentName,
		rddModeSwitchDirectory,
		string(RDDModeUnset), string(RDDModeOn), string(RDDModeOff),
		string(RDDModeSourceDefault), string(RDDModeSourceGlobal), string(RDDModeSourceCloneLocal),
		string(RDDOperationStart), string(RDDOperationMutate), string(RDDOperationAbandon), string(RDDOperationRead),
		string(RDDDeliveryReceiptGoverned), string(RDDDeliveryDisabledUnmanaged), string(RDDDeliveryUnmanaged),
		string(RDDDeliveryCandidateDeclinedUnmanaged),
		RARVerificationAuthoritySchema, RARNativeReceiptSchema, rarAuthorityIndexSchema, rarAuthorityDigestDomain,
		rarAuthorityDirectory, rarAuthorityVersion,
		UnsupportedAuthorityFilesystemContinuation,
		string(rddConsentPayload),
	}
	want := []string{
		"lsh.review-mode-status/v1", "lsh.review-mode-override/v1", "lsh.review-mode-override-digest/v1", "rdd-mode", "LOCK",
		"gen-", ".json", "inherit", "lsh.review-consent-asked/v1", "asked.json",
		"review-mode",
		"", "on", "off",
		"default", "global", "clone_local",
		"start", "mutate", "abandon", "read",
		"receipt_governed", "disabled/unmanaged", "unmanaged",
		"candidate_declined/unmanaged",
		"lsh.rar-verification-authority/v1", "lsh.rar-native-review-receipt/v1", "lsh.rar-authority-index/v1", "lsh.rar-verification-authority-digest/v1",
		"rar-authority", "v1",
		"run `lsh review mode disable --scope global` to turn receipt-driven development off on this machine, or move the repository to a local NTFS or ReFS volume, then rerun the original command",
		"{\"schema\":\"lsh.review-consent-asked/v1\"}\n",
	}
	if !reflect.DeepEqual(got, want) {
		for index := range want {
			if index < len(got) && got[index] != want[index] {
				t.Errorf("constant %d = %q, want %q", index, got[index], want[index])
			}
		}
	}
	if rddModeGenerationDigits != 10 || rddModeMaxGeneration != 999_999_999 || rarAuthorityMaxBytes != 4<<20 {
		t.Errorf("limits = %d %d %d", rddModeGenerationDigits, rddModeMaxGeneration, rarAuthorityMaxBytes)
	}
	sentinels := map[error]string{
		ErrRDDDisabled:               "receipt-driven development is disabled",
		ErrRDDModeUnknown:            "unknown review mode value",
		ErrRDDModeCorrupt:            "clone-local review mode override is corrupt",
		ErrRDDModeRevisionMismatch:   "clone-local review mode revision mismatch",
		ErrRDDModeRepositoryForcedOn: "clone-local review mode override may only disable",
		ErrRDDConsentCorrupt:         "clone-local review consent latch is corrupt",
		ErrRARAuthorityConflict:      "RAR authority slot conflicts with an existing publication",
		ErrRARAuthorityCorrupt:       "RAR authority repository is corrupt",
		ErrRARAuthorityStale:         "RAR authority no longer matches native review authority",
		errUnsafeRARAuthorityPath:    contractT14UnsafeMessage,
		errRARAuthorityPathReplaced:  "RAR authority path changed during access",
	}
	for err, message := range sentinels {
		contractT14Same(t, "sentinel", err.Error(), message)
	}
}

func TestContractT14ErrorTypes(t *testing.T) {
	file := &UnsafeRARPathError{Path: "/a/b", Cause: errUnsafeRARAuthorityPath}
	contractT14Same(t, "unsafe file", file.Error(), `unsafe private RAR file "/a/b": `+contractT14UnsafeMessage)
	directory := unsafeRARPathError("/a/\"q\"", true)
	contractT14Same(t, "unsafe dir", directory.Error(), `unsafe private RAR directory "/a/\"q\"": `+contractT14UnsafeMessage)
	if !errors.Is(directory, errUnsafeRARAuthorityPath) {
		t.Error("unsafe path error does not unwrap to the sentinel")
	}

	ineffective := &PrivateModeIneffectiveError{Path: "/m", Directory: true, Cause: directory}
	contractT14Same(t, "private mode", ineffective.Error(),
		`the filesystem hosting the private RAR directory "/m" cannot represent private POSIX modes: `+
			"permissions stay world-accessible even after a successful chmod, so no chmod can repair it; "+
			"remount the volume with POSIX metadata enabled (WSL DrvFS: add the metadata mount option), "+
			"or move the repository to a filesystem that persists per-file permission modes")
	contractT14Same(t, "private mode file", (&PrivateModeIneffectiveError{Path: "/f"}).Error()[:52],
		`the filesystem hosting the private RAR file "/f" can`)
	var unsafe *UnsafeRARPathError
	if !errors.As(ineffective, &unsafe) || !errors.Is(ineffective, errUnsafeRARAuthorityPath) {
		t.Error("private mode error does not unwrap to its cause")
	}

	conflict := &RARAuthorityConflictError{Slot: "/slot"}
	contractT14Same(t, "conflict", conflict.Error(), "RAR authority slot conflicts with an existing publication: /slot")
	if !errors.Is(conflict, ErrRARAuthorityConflict) {
		t.Error("conflict does not unwrap")
	}

	suffix := ", so review authority cannot be kept private there; " + UnsupportedAuthorityFilesystemContinuation
	cases := []struct {
		err  UnsupportedAuthorityFilesystemError
		want string
	}{
		{UnsupportedAuthorityFilesystemError{Path: `C:\r`, Remote: true, Filesystem: "ntfs", Reason: "why"},
			`the review authority path "C:\r" is on a remote filesystem (an SMB/UNC share or mapped network drive) (why)` + suffix},
		{UnsupportedAuthorityFilesystemError{Path: "/x", Filesystem: "exfat"},
			`the review authority path "/x" is on filesystem "exfat", which does not support persistent Windows ownership semantics` + suffix},
		{UnsupportedAuthorityFilesystemError{Path: `/"y"`},
			`the review authority path "/\"y\"" is on a filesystem whose ownership semantics cannot be proven` + suffix},
		{UnsupportedAuthorityFilesystemError{Path: "/z", Reason: "probe failed"},
			`the review authority path "/z" is on a filesystem whose ownership semantics cannot be proven (probe failed)` + suffix},
	}
	for _, tc := range cases {
		err := tc.err
		contractT14Same(t, "unsupported filesystem", err.Error(), tc.want)
		if !errors.Is(&err, errUnsafeRARAuthorityPath) {
			t.Error("unsupported filesystem does not unwrap to the sentinel")
		}
	}

	fuse := errFUSEProjectedRAROwnershipType{path: "/p", innerErr: errUnsafeRARAuthorityPath}
	contractT14Same(t, "fuse", fuse.Error(),
		`RAR authority parent "/p" is on a filesystem that projects a fixed owner for every path `+
			"(a FUSE mount, such as ntfs-3g given a fixed user_id=), so its reported ownership cannot "+
			"be repaired by changing it: remount without a fixed user_id=/uid= owner projection, or "+
			"move the repository to a filesystem that persists real per-file ownership")
	if !errors.Is(fuse, errFUSEProjectedRAROwnership) || !errors.Is(fuse, errUnsafeRARAuthorityPath) {
		t.Error("fuse refusal does not match its sentinels")
	}
	if errors.Is(errFUSEProjectedRAROwnershipType{innerErr: errors.New("x")}, errFUSEProjectedRAROwnership) {
		t.Error("fuse Is ignores the inner error")
	}
	if fuseProjected, err := posixFUSEProjectedOwnership("/"); fuseProjected || err != nil {
		t.Errorf("non-Linux FUSE probe = %v, %v", fuseProjected, err)
	}

	disabled := []struct {
		operation RDDOperation
		source    RDDModeSource
		want      string
	}{
		{RDDOperationStart, RDDModeSourceGlobal, "receipt-driven development is disabled: start is rejected because the global mode source keeps it off; turn reviews on with lsh review mode enable --scope=global"},
		{RDDOperationStart, RDDModeSourceCloneLocal, "receipt-driven development is disabled: start is rejected because the clone_local mode source keeps it off; turn reviews on with lsh review mode enable --scope=global then lsh review mode enable --scope=clone"},
		{RDDOperationMutate, RDDModeSourceGlobal, "receipt-driven development is disabled: advancing an existing review is rejected because the global mode source keeps it off; the review is frozen, not discarded; turn reviews on with lsh review mode enable --scope=global to continue it from where it stopped"},
		{RDDOperationMutate, RDDModeSourceCloneLocal, "receipt-driven development is disabled: advancing an existing review is rejected because the clone_local mode source keeps it off; the review is frozen, not discarded; turn reviews on with lsh review mode enable --scope=global then lsh review mode enable --scope=clone to continue it from where it stopped"},
		{RDDOperationAbandon, RDDModeSourceDefault, "receipt-driven development is disabled: abandon is rejected because the default mode source keeps it off; turn reviews on with lsh review mode enable --scope=global"},
	}
	for _, tc := range disabled {
		err := &RDDDisabledError{Operation: tc.operation, Source: tc.source}
		contractT14Same(t, "disabled", err.Error(), tc.want)
		if !errors.Is(err, ErrRDDDisabled) {
			t.Error("disabled error does not unwrap")
		}
	}
}

func TestContractT14StrictJSON(t *testing.T) {
	type target struct {
		A string `json:"a"`
	}
	cases := []struct {
		payload string
		want    string
	}{
		{``, "RAR authority payload size is invalid"},
		{`{"a":"x"}`, "<nil>"},
		{"{\"a\":\"x\"}\n \t", "<nil>"},
		{`{"a":"x","b":1}`, `json: unknown field "b"`},
		{`{"a":"x"}{}`, "RAR authority payload contains multiple JSON values"},
		{`{"a":"x"} x`, "RAR authority payload contains multiple JSON values"},
		{`{"a":1}`, "json: cannot unmarshal number into Go struct field target.a of type string"},
		{`[`, "unexpected EOF"},
	}
	for _, tc := range cases {
		var value target
		contractT14Same(t, "decode "+tc.payload, contractT14ErrText(decodeStrictRARJSON([]byte(tc.payload), &value)), tc.want)
	}
	big := append([]byte(`"`), bytes.Repeat([]byte("a"), rarAuthorityMaxBytes)...)
	var text string
	contractT14Same(t, "oversized", contractT14ErrText(decodeStrictRARJSON(big, &text)), "RAR authority payload size is invalid")
}

func contractT14Record(t *testing.T, generation int, previous, mode, recordedAt string) (rddModeOverrideRecord, []byte) {
	t.Helper()
	record := rddModeOverrideRecord{Schema: rddModeOverrideSchema, Generation: generation, PreviousRevision: previous, Mode: mode, RecordedAt: recordedAt}
	revision, err := rddModeOverrideDigest(record)
	if err != nil {
		t.Fatal(err)
	}
	record.Revision = revision
	payload, err := canonicalRDDModeOverridePayload(record)
	if err != nil {
		t.Fatal(err)
	}
	return record, payload
}

func TestContractT14OverrideRecordFormat(t *testing.T) {
	record, payload := contractT14Record(t, 1, "", "off", "2026-01-02T03:04:05.123456789Z")
	const revision1 = "sha256:5d5a5ba8902db0d8a8f7a7867a6ec5c67e74dc2a361a4c440627969605ad690e"
	contractT14Same(t, "payload", string(payload),
		`{"schema":"lsh.review-mode-override/v1","generation":1,"mode":"off","recorded_at":"2026-01-02T03:04:05.123456789Z","revision":"`+record.Revision+`"}`+"\n")
	preimage := `{"schema":"lsh.review-mode-override/v1","generation":1,"mode":"off","recorded_at":"2026-01-02T03:04:05.123456789Z","revision":""}`
	sum := sha256.Sum256([]byte("lsh.review-mode-override-digest/v1\x00" + preimage))
	contractT14Same(t, "digest construction", record.Revision, "sha256:"+hex.EncodeToString(sum[:]))
	contractT14Same(t, "digest literal", record.Revision, revision1)

	second, secondPayload := contractT14Record(t, 2, record.Revision, "inherit", "2026-01-02T03:04:06Z")
	contractT14Same(t, "second payload", string(secondPayload),
		`{"schema":"lsh.review-mode-override/v1","generation":2,"previous_revision":"`+revision1+`","mode":"inherit","recorded_at":"2026-01-02T03:04:06Z","revision":"`+second.Revision+`"}`+"\n")
	contractT14Same(t, "second digest", second.Revision, "sha256:6cd7223debeaad4376a3e8d55fb0cda9aad38c5d1d3c67e636e79042890e0b6c")

	parsed, err := parseRDDModeOverride(payload)
	if err != nil || parsed != record {
		t.Fatalf("parse = %+v, %v", parsed, err)
	}
	invalid := func(mutate func(*rddModeOverrideRecord)) error {
		copyRecord := record
		mutate(&copyRecord)
		return copyRecord.validate()
	}
	validation := []struct {
		err  error
		want string
	}{
		{invalid(func(r *rddModeOverrideRecord) { r.Schema = "x" }), "invalid clone-local review mode schema"},
		{invalid(func(r *rddModeOverrideRecord) { r.Generation = 0 }), "invalid clone-local review mode generation"},
		{invalid(func(r *rddModeOverrideRecord) { r.Generation = 1_000_000_000 }), "invalid clone-local review mode generation"},
		{invalid(func(r *rddModeOverrideRecord) { r.Mode = "on" }), `unknown review mode value: "on"`},
		{invalid(func(r *rddModeOverrideRecord) { r.RecordedAt = "yesterday" }), `invalid clone-local review mode timestamp: parsing time "yesterday" as "2006-01-02T15:04:05.999999999Z07:00": cannot parse "yesterday" as "2006"`},
		{invalid(func(r *rddModeOverrideRecord) { r.Revision = "sha256:ABC" }), "invalid clone-local review mode revision"},
		{invalid(func(r *rddModeOverrideRecord) { r.PreviousRevision = "nope" }), "invalid clone-local review mode predecessor revision"},
		{invalid(func(r *rddModeOverrideRecord) { r.Revision = "sha256:" + strings.Repeat("0", 64) }), "clone-local review mode revision does not match its content"},
		{invalid(func(r *rddModeOverrideRecord) { r.RecordedAt = "2026-01-02T03:04:05+01:00" }), "clone-local review mode revision does not match its content"},
	}
	for _, tc := range validation {
		contractT14Same(t, "validate", contractT14ErrText(tc.err), tc.want)
	}
	if !errors.Is(invalid(func(r *rddModeOverrideRecord) { r.Mode = "on" }), ErrRDDModeUnknown) {
		t.Error("unknown mode does not wrap ErrRDDModeUnknown")
	}
	trimmed := bytes.TrimSuffix(payload, []byte("\n"))
	indented := bytes.Replace(payload, []byte(`"generation":1`), []byte(`"generation": 1`), 1)
	unknown := bytes.Replace(payload, []byte(`{"schema"`), []byte(`{"x":1,"schema"`), 1)
	parseCases := []struct {
		payload []byte
		want    string
	}{
		{trimmed, "clone-local review mode record is not canonical"},
		{indented, "clone-local review mode record is not canonical"},
		{append(append([]byte(nil), payload...), '\n'), "clone-local review mode record is not canonical"},
		{unknown, `json: unknown field "x"`},
		{[]byte(`{"schema":"lsh.review-mode-override/v1"}`), "invalid clone-local review mode generation"},
		{nil, "RAR authority payload size is invalid"},
	}
	for _, tc := range parseCases {
		_, err := parseRDDModeOverride(tc.payload)
		contractT14Same(t, "parse", contractT14ErrText(err), tc.want)
	}

	names := map[int]string{1: "gen-0000000001.json", 42: "gen-0000000042.json", 999_999_999: "gen-0999999999.json"}
	for generation, name := range names {
		contractT14Same(t, "generation name", rddModeGenerationName(generation), name)
	}
	parses := []struct {
		name       string
		generation int
		ok         bool
	}{
		{"gen-0000000001.json", 1, true},
		{"gen-0999999999.json", 999_999_999, true},
		{"gen-1000000000.json", 0, false},
		{"gen-0000000000.json", 0, false},
		{"gen-000000001.json", 0, false},
		{"gen-0000000001.JSON", 0, false},
		{"asked.json", 0, false},
		{"LOCK", 0, false},
		{"gen-+000000005.json", 5, true},
		{"gen--000000005.json", 0, false},
		{"gen-00000000x1.json", 0, false},
	}
	for _, tc := range parses {
		generation, ok := rddModeGenerationOf(tc.name)
		if generation != tc.generation || ok != tc.ok {
			t.Errorf("rddModeGenerationOf(%q) = %d, %v", tc.name, generation, ok)
		}
	}
}

func TestContractT14ModeResolutionTables(t *testing.T) {
	normalize := []struct {
		value string
		mode  RDDMode
		err   string
	}{
		{"", RDDModeUnset, "<nil>"}, {"  ", RDDModeUnset, "<nil>"}, {" on\n", RDDModeOn, "<nil>"},
		{"off", RDDModeOff, "<nil>"}, {"ON", RDDModeOff, `unknown review mode value: "ON"`},
		{" maybe ", RDDModeOff, `unknown review mode value: " maybe "`},
	}
	for _, tc := range normalize {
		mode, err := normalizeRDDMode(tc.value)
		if mode != tc.mode || contractT14ErrText(err) != tc.err {
			t.Errorf("normalizeRDDMode(%q) = %q, %v", tc.value, mode, err)
		}
		if RDDModeValueUnintelligible(tc.value) != (tc.err != "<nil>") {
			t.Errorf("RDDModeValueUnintelligible(%q)", tc.value)
		}
	}
	override := []struct {
		mode  RDDMode
		value string
		err   string
	}{
		{RDDModeOff, "off", "<nil>"}, {RDDModeUnset, "inherit", "<nil>"},
		{RDDModeOn, "", "clone-local review mode override may only disable: a repository may disable receipt-driven development but never require it"},
		{"weird", "", `unknown review mode value: "weird"`},
	}
	for _, tc := range override {
		value, err := cloneLocalRDDOverrideValue(tc.mode)
		if value != tc.value || contractT14ErrText(err) != tc.err {
			t.Errorf("cloneLocalRDDOverrideValue(%q) = %q, %v", tc.mode, value, err)
		}
	}

	type row struct {
		global  RDDMode
		mode    string
		present bool
		want    RDDModeStatus
	}
	off := rddModeOverrideRecord{Mode: "off", Revision: "sha256:r"}
	inherit := rddModeOverrideRecord{Mode: "inherit", Revision: "sha256:i"}
	rows := []row{
		{RDDModeUnset, "", false, RDDModeStatus{RDDModeStatusSchema, "", "", "on", "default", ""}},
		{RDDModeOn, "", false, RDDModeStatus{RDDModeStatusSchema, "on", "", "on", "global", ""}},
		{RDDModeOff, "", false, RDDModeStatus{RDDModeStatusSchema, "off", "", "off", "global", ""}},
		{RDDModeUnset, "off", true, RDDModeStatus{RDDModeStatusSchema, "", "off", "off", "clone_local", "sha256:r"}},
		{RDDModeOn, "off", true, RDDModeStatus{RDDModeStatusSchema, "on", "off", "off", "clone_local", "sha256:r"}},
		{RDDModeOff, "off", true, RDDModeStatus{RDDModeStatusSchema, "off", "off", "off", "clone_local", "sha256:r"}},
		{RDDModeUnset, "inherit", true, RDDModeStatus{RDDModeStatusSchema, "", "", "on", "default", "sha256:i"}},
		{RDDModeOn, "inherit", true, RDDModeStatus{RDDModeStatusSchema, "on", "", "on", "global", "sha256:i"}},
		{RDDModeOff, "inherit", true, RDDModeStatus{RDDModeStatusSchema, "off", "", "off", "global", "sha256:i"}},
		{RDDModeUnset, "off", false, RDDModeStatus{RDDModeStatusSchema, "", "", "on", "default", ""}},
	}
	for _, tc := range rows {
		record := inherit
		if tc.mode == "off" {
			record = off
		}
		got := rddModeStatus(tc.global, record, tc.present)
		if got != tc.want || got.Enabled() != (tc.want.Effective == RDDModeOn) {
			t.Errorf("rddModeStatus(%q, %q, %v) = %+v", tc.global, tc.mode, tc.present, got)
		}
	}
	closed := failedClosedRDDModeStatus(RDDModeSourceGlobal)
	if closed != (RDDModeStatus{RDDModeStatusSchema, "", "", "off", "global", ""}) || closed.Enabled() {
		t.Errorf("failed closed = %+v", closed)
	}
	payload, _ := json.Marshal(rddModeStatus(RDDModeOn, off, true))
	contractT14Same(t, "status JSON", string(payload), `{"schema":"lsh.review-mode-status/v1","global":"on","clone_local":"off","effective":"off","source":"clone_local","revision":"sha256:r"}`)
	payload, _ = json.Marshal(rddModeStatus(RDDModeUnset, rddModeOverrideRecord{}, false))
	contractT14Same(t, "status JSON default", string(payload), `{"schema":"lsh.review-mode-status/v1","global":"","clone_local":"","effective":"on","source":"default"}`)

	if err := AuthorizeRDDCandidate(RDDModeStatus{Effective: RDDModeOn}); err != nil {
		t.Errorf("candidate on = %v", err)
	}
	var disabled *RDDDisabledError
	if err := AuthorizeRDDCandidate(RDDModeStatus{Effective: RDDModeOff, Source: RDDModeSourceCloneLocal}); !errors.As(err, &disabled) ||
		*disabled != (RDDDisabledError{Operation: RDDOperationStart, Source: RDDModeSourceCloneLocal}) {
		t.Errorf("candidate off = %v", err)
	}
	if err := AuthorizeRDDCandidate(RDDModeStatus{}); !errors.As(err, &disabled) || disabled.Source != "" {
		t.Errorf("candidate zero = %v", err)
	}
}

func TestContractT14AuthorizeOperation(t *testing.T) {
	repo := contractT14Repo(t)
	ctx := context.Background()
	operations := []RDDOperation{RDDOperationRead, RDDOperationAbandon, RDDOperationStart, RDDOperationMutate}
	for _, global := range []string{"", "on", "off"} {
		for _, operation := range operations {
			status, err := AuthorizeRDDOperation(ctx, repo, RDDGlobalMode{Value: global}, operation)
			refused := global == "off" && (operation == RDDOperationStart || operation == RDDOperationMutate)
			var disabled *RDDDisabledError
			if refused != errors.As(err, &disabled) || (!refused && err != nil) {
				t.Errorf("authorize %q %q = %v", global, operation, err)
			}
			if refused && (disabled.Operation != operation || disabled.Source != RDDModeSourceGlobal) {
				t.Errorf("refusal = %+v", disabled)
			}
			if status.Global != RDDMode(global) || status.Effective != map[bool]RDDMode{true: "off", false: "on"}[global == "off"] {
				t.Errorf("status %q %q = %+v", global, operation, status)
			}
		}
	}
	status, err := AuthorizeRDDOperation(ctx, repo, RDDGlobalMode{Value: "on"}, "delete")
	contractT14Same(t, "unknown operation", contractT14ErrText(err), `unknown receipt-driven development operation "delete"`)
	if status != failedClosedRDDModeStatus(RDDModeSourceGlobal) {
		t.Errorf("unknown operation status = %+v", status)
	}
	status, err = AuthorizeRDDOperation(ctx, repo, RDDGlobalMode{Value: "bogus"}, RDDOperationRead)
	if !errors.Is(err, ErrRDDModeUnknown) || status != failedClosedRDDModeStatus(RDDModeSourceGlobal) {
		t.Errorf("bogus global = %+v, %v", status, err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	status, err = ResolveRDDMode(cancelled, repo, RDDGlobalMode{Value: "off"})
	if !errors.Is(err, context.Canceled) || status != failedClosedRDDModeStatus(RDDModeSourceDefault) {
		t.Errorf("cancelled = %+v, %v", status, err)
	}
	notRepo := contractT14Dir(t)
	_, err = ResolveRDDMode(ctx, notRepo, RDDGlobalMode{})
	if err == nil || !strings.HasPrefix(err.Error(), "resolve review mode repository identity: ") {
		t.Errorf("non-repository = %v", err)
	}
	if status, err := ResolveRDDMode(ctx, notRepo, RDDGlobalMode{Value: "off"}); err != nil ||
		status != (RDDModeStatus{RDDModeStatusSchema, "off", "", "off", "global", ""}) {
		t.Errorf("non-repository with global off = %+v, %v", status, err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".git", "lsh")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("reads created state: %v", err)
	}
}

func contractT14ModeDir(repo string) string {
	return filepath.Join(repo, ".git", "lsh", "review-mode", "rar-authority", "v1", "rdd-mode")
}

func TestContractT14CloneLocalOverrideLifecycle(t *testing.T) {
	repo := contractT14Repo(t)
	ctx := context.Background()
	unset := RDDGlobalMode{}
	before := time.Now().UTC()

	if path, err := CloneLocalRDDModeRecordPath(ctx, repo); path != "" || err != nil {
		t.Fatalf("record path before = %q, %v", path, err)
	}
	status, err := SetCloneLocalRDDMode(ctx, repo, RDDModeOff, "", unset)
	if err != nil {
		t.Fatal(err)
	}
	dir := contractT14ModeDir(repo)
	first := filepath.Join(dir, "gen-0000000001.json")
	payload, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	record, err := parseRDDModeOverride(payload)
	if err != nil {
		t.Fatal(err)
	}
	recordedAt, _ := time.Parse(time.RFC3339Nano, record.RecordedAt)
	if record.Generation != 1 || record.Mode != "off" || record.PreviousRevision != "" || recordedAt.Before(before.Add(-time.Second)) ||
		!strings.HasSuffix(record.RecordedAt, "Z") {
		t.Errorf("first record = %+v", record)
	}
	if status != (RDDModeStatus{RDDModeStatusSchema, "", "off", "off", "clone_local", record.Revision}) {
		t.Errorf("status = %+v", status)
	}
	modes := map[string]fs.FileMode{
		filepath.Join(repo, ".git", "lsh"):                                       0o700,
		filepath.Join(repo, ".git", "lsh", "review-mode"):                        0o700,
		filepath.Join(repo, ".git", "lsh", "review-mode", "rar-authority"):       0o700,
		filepath.Join(repo, ".git", "lsh", "review-mode", "rar-authority", "v1"): 0o700,
		dir:                        0o700,
		first:                      0o600,
		filepath.Join(dir, "LOCK"): 0o600,
	}
	for path, mode := range modes {
		if got := contractT14Mode(t, path); got != mode {
			t.Errorf("mode %s = %o, want %o", path, got, mode)
		}
	}
	entries, _ := os.ReadDir(dir)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if !reflect.DeepEqual(names, []string{"LOCK", "gen-0000000001.json"}) {
		t.Errorf("entries = %q", names)
	}
	if lockPayload, _ := os.ReadFile(filepath.Join(dir, "LOCK")); len(lockPayload) != 0 {
		t.Errorf("released lock payload = %q", lockPayload)
	}
	if path, err := CloneLocalRDDModeRecordPath(ctx, repo); path != first || err != nil {
		t.Errorf("record path = %q, %v", path, err)
	}
	resolved, err := ResolveRDDMode(ctx, repo, RDDGlobalMode{Value: "on"})
	if err != nil || resolved != (RDDModeStatus{RDDModeStatusSchema, "on", "off", "off", "clone_local", record.Revision}) {
		t.Errorf("resolve = %+v, %v", resolved, err)
	}

	// Same mode again publishes nothing.
	again, err := SetCloneLocalRDDMode(ctx, repo, RDDModeOff, " "+record.Revision+"\n", unset)
	if err != nil || again != status {
		t.Errorf("idempotent = %+v, %v", again, err)
	}
	stale, err := SetCloneLocalRDDMode(ctx, repo, RDDModeUnset, "sha256:stale", unset)
	contractT14Same(t, "mismatch", contractT14ErrText(err), `clone-local review mode revision mismatch: expected "sha256:stale" but the clone-local head is "`+record.Revision+`"`)
	if !errors.Is(err, ErrRDDModeRevisionMismatch) || stale != failedClosedRDDModeStatus(RDDModeSourceCloneLocal) {
		t.Errorf("mismatch status = %+v", stale)
	}
	forced, err := SetCloneLocalRDDMode(ctx, repo, RDDModeOn, record.Revision, unset)
	if !errors.Is(err, ErrRDDModeRepositoryForcedOn) || forced != failedClosedRDDModeStatus(RDDModeSourceCloneLocal) {
		t.Errorf("forced on = %+v, %v", forced, err)
	}
	unknown, err := SetCloneLocalRDDMode(ctx, repo, RDDModeOff, record.Revision, RDDGlobalMode{Value: "x"})
	if !errors.Is(err, ErrRDDModeUnknown) || unknown != failedClosedRDDModeStatus(RDDModeSourceGlobal) {
		t.Errorf("unknown global = %+v, %v", unknown, err)
	}
	blocked, err := SetCloneLocalRDDMode(ctx, repo, RDDModeUnset, record.Revision, RDDGlobalMode{Value: "off"})
	var disabled *RDDDisabledError
	if !errors.As(err, &disabled) || *disabled != (RDDDisabledError{RDDOperationStart, RDDModeSourceGlobal}) ||
		blocked != (RDDModeStatus{RDDModeStatusSchema, "off", "off", "off", "clone_local", record.Revision}) {
		t.Errorf("clear under global off = %+v, %v", blocked, err)
	}

	cleared, err := SetCloneLocalRDDMode(ctx, repo, RDDModeUnset, record.Revision, unset)
	if err != nil {
		t.Fatal(err)
	}
	second := filepath.Join(dir, "gen-0000000002.json")
	payload, err = os.ReadFile(second)
	if err != nil {
		t.Fatal(err)
	}
	secondRecord, err := parseRDDModeOverride(payload)
	if err != nil || secondRecord.Mode != "inherit" || secondRecord.PreviousRevision != record.Revision || secondRecord.Generation != 2 {
		t.Errorf("second record = %+v, %v", secondRecord, err)
	}
	if cleared != (RDDModeStatus{RDDModeStatusSchema, "", "", "on", "default", secondRecord.Revision}) {
		t.Errorf("cleared = %+v", cleared)
	}
	// Clearing again is a no-op, even under a global OFF it is refused first.
	if noop, err := SetCloneLocalRDDMode(ctx, repo, RDDModeUnset, secondRecord.Revision, unset); err != nil || noop != cleared {
		t.Errorf("clear again = %+v, %v", noop, err)
	}
	if _, err := SetCloneLocalRDDMode(ctx, repo, RDDModeUnset, secondRecord.Revision, RDDGlobalMode{Value: "off"}); !errors.As(err, &disabled) {
		t.Errorf("clear again under global off = %v", err)
	}
	if path, _ := CloneLocalRDDModeRecordPath(ctx, repo); path != second {
		t.Errorf("record path after clear = %q", path)
	}
}

func TestContractT14CloneLocalOverrideDamage(t *testing.T) {
	repo := contractT14Repo(t)
	ctx := context.Background()
	first, err := SetCloneLocalRDDMode(ctx, repo, RDDModeOff, "", RDDGlobalMode{})
	if err != nil {
		t.Fatal(err)
	}
	dir := contractT14ModeDir(repo)

	// A corrupt head fails closed unless the global mode is off, and the
	// clone-scope write repairs it from an empty expected revision.
	corrupt := filepath.Join(dir, "gen-0000000003.json")
	contractT14Write(t, corrupt, []byte("garbage"), 0o600)
	status, err := ResolveRDDMode(ctx, repo, RDDGlobalMode{Value: "on"})
	contractT14Same(t, "corrupt", contractT14ErrText(err), "clone-local review mode override is corrupt: invalid character 'g' looking for beginning of value")
	if status != failedClosedRDDModeStatus(RDDModeSourceCloneLocal) {
		t.Errorf("corrupt status = %+v", status)
	}
	if status, err := ResolveRDDMode(ctx, repo, RDDGlobalMode{Value: " off "}); err != nil ||
		status != (RDDModeStatus{RDDModeStatusSchema, "off", "", "off", "global", ""}) {
		t.Errorf("corrupt under global off = %+v, %v", status, err)
	}
	if path, err := CloneLocalRDDModeRecordPath(ctx, repo); path != corrupt || err != nil {
		t.Errorf("record path names the unreadable head: %q, %v", path, err)
	}
	if _, err := SetCloneLocalRDDMode(ctx, repo, RDDModeOff, first.Revision, RDDGlobalMode{}); !errors.Is(err, ErrRDDModeRevisionMismatch) {
		t.Errorf("repair with the old revision = %v", err)
	}
	repaired, err := SetCloneLocalRDDMode(ctx, repo, RDDModeOff, "", RDDGlobalMode{})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := os.ReadFile(filepath.Join(dir, "gen-0000000004.json"))
	record, err := parseRDDModeOverride(payload)
	if err != nil || record.PreviousRevision != "" || record.Generation != 4 || repaired.Revision != record.Revision {
		t.Errorf("repair record = %+v, %v", record, err)
	}
	if garbage, _ := os.ReadFile(corrupt); string(garbage) != "garbage" {
		t.Error("repair rewrote the unreadable generation")
	}

	// A generation whose stored number differs from its file name.
	_, wrong := contractT14Record(t, 7, "", "off", "2026-01-01T00:00:00Z")
	contractT14Write(t, filepath.Join(dir, "gen-0000000005.json"), wrong, 0o600)
	_, err = ResolveRDDMode(ctx, repo, RDDGlobalMode{})
	contractT14Same(t, "generation mismatch", contractT14ErrText(err), "clone-local review mode override is corrupt: generation 7 is stored as 5")

	// An unsafe head is reported as the unsafe path, not as corruption, and
	// blocks the repair write.
	unsafePath := filepath.Join(dir, "gen-0000000006.json")
	contractT14Write(t, unsafePath, []byte("x"), 0o644)
	_, err = ResolveRDDMode(ctx, repo, RDDGlobalMode{})
	var unsafe *UnsafeRARPathError
	if !errors.As(err, &unsafe) || errors.Is(err, ErrRDDModeCorrupt) || unsafe.Path != unsafePath || unsafe.Directory {
		t.Errorf("unsafe head = %v", err)
	}
	if _, err := SetCloneLocalRDDMode(ctx, repo, RDDModeOff, "", RDDGlobalMode{}); !errors.As(err, &unsafe) {
		t.Errorf("repair over an unsafe head = %v", err)
	}
	if err := os.Remove(unsafePath); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "gen-0000000005.json")); err != nil {
		t.Fatal(err)
	}

	// A name the scan counts but the reader cannot find (pinned as-is).
	contractT14Write(t, filepath.Join(dir, "gen-+000000009.json"), []byte("x"), 0o600)
	_, err = ResolveRDDMode(ctx, repo, RDDGlobalMode{})
	contractT14Same(t, "signed name", contractT14ErrText(err),
		"clone-local review mode override is corrupt: read generation 9: lstat "+filepath.Join(dir, "gen-0000000009.json")+": no such file or directory")
	if err := os.Remove(filepath.Join(dir, "gen-+000000009.json")); err != nil {
		t.Fatal(err)
	}

	// The generation space ends at 999999999.
	last, lastPayload := contractT14Record(t, 999_999_999, "", "off", "2026-01-01T00:00:00Z")
	contractT14Write(t, filepath.Join(dir, "gen-0999999999.json"), lastPayload, 0o600)
	status, err = SetCloneLocalRDDMode(ctx, repo, RDDModeUnset, last.Revision, RDDGlobalMode{})
	contractT14Same(t, "exhausted", contractT14ErrText(err), "clone-local review mode generation space is exhausted")
	if status != failedClosedRDDModeStatus(RDDModeSourceCloneLocal) {
		t.Errorf("exhausted status = %+v", status)
	}
}

func TestContractT14ConsentLatch(t *testing.T) {
	repo := contractT14Repo(t)
	ctx := context.Background()
	if asked, err := RDDConsentAsked(ctx, repo); asked || err != nil {
		t.Fatalf("asked before = %v, %v", asked, err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".git", "lsh")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("read created state: %v", err)
	}
	if err := RecordRDDConsentAsked(ctx, repo); err != nil {
		t.Fatal(err)
	}
	if err := RecordRDDConsentAsked(ctx, repo); err != nil {
		t.Fatalf("second record = %v", err)
	}
	latch := filepath.Join(contractT14ModeDir(repo), "asked.json")
	payload, _ := os.ReadFile(latch)
	contractT14Same(t, "latch", string(payload), "{\"schema\":\"lsh.review-consent-asked/v1\"}\n")
	if contractT14Mode(t, latch) != 0o600 {
		t.Errorf("latch mode = %o", contractT14Mode(t, latch))
	}
	if asked, err := RDDConsentAsked(ctx, repo); !asked || err != nil {
		t.Errorf("asked after = %v, %v", asked, err)
	}
	if status, err := ResolveRDDMode(ctx, repo, RDDGlobalMode{}); err != nil || status.Revision != "" || status.Effective != RDDModeOn {
		t.Errorf("latch is not an override: %+v, %v", status, err)
	}
	contractT14Write(t, latch, []byte("{}\n"), 0o600)
	_, err := RDDConsentAsked(ctx, repo)
	contractT14Same(t, "wrong latch", contractT14ErrText(err), "clone-local review consent latch is corrupt: unexpected latch content")
	if err := RecordRDDConsentAsked(ctx, repo); !errors.Is(err, ErrRARAuthorityConflict) {
		t.Errorf("record over a different latch = %v", err)
	}
	contractT14Write(t, latch, rddConsentPayload, 0o644)
	_, err = RDDConsentAsked(ctx, repo)
	contractT14Same(t, "unsafe latch", contractT14ErrText(err), `clone-local review consent latch is corrupt: unsafe private RAR file "`+latch+`": `+contractT14UnsafeMessage)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := RDDConsentAsked(cancelled, repo); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled read = %v", err)
	}
	if err := RecordRDDConsentAsked(cancelled, repo); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled record = %v", err)
	}
}

func TestContractT14PrivatePathChecks(t *testing.T) {
	dir := contractT14Dir(t)
	private := filepath.Join(dir, "private")
	contractT14Write(t, private, []byte("payload"), 0o600)
	if err := validatePrivateRARFile(private); err != nil {
		t.Errorf("private file = %v", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := validatePrivateRARDirectory(dir); err != nil {
		t.Errorf("private directory = %v", err)
	}
	shared := filepath.Join(dir, "shared")
	contractT14Write(t, shared, []byte("payload"), 0o640)
	link := filepath.Join(dir, "link")
	if err := os.Symlink(private, link); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "sub")
	contractT14Mkdir(t, sub, 0o700)
	loose := filepath.Join(dir, "loose")
	contractT14Mkdir(t, loose, 0o701)
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(dir, "empty")
	contractT14Write(t, empty, nil, 0o600)
	big := filepath.Join(dir, "big")
	contractT14Write(t, big, bytes.Repeat([]byte("a"), rarAuthorityMaxBytes+1), 0o600)
	exact := filepath.Join(dir, "exact")
	contractT14Write(t, exact, bytes.Repeat([]byte("a"), rarAuthorityMaxBytes), 0o600)

	unsafeAt := func(err error, path string, directory bool) bool {
		var unsafe *UnsafeRARPathError
		return errors.As(err, &unsafe) && unsafe.Path == path && unsafe.Directory == directory && errors.Is(err, errUnsafeRARAuthorityPath)
	}
	checks := []struct {
		label string
		ok    bool
	}{
		{"group-readable file", unsafeAt(validatePrivateRARFile(shared), shared, false)},
		{"symlinked file", unsafeAt(validatePrivateRARFile(link), link, false)},
		{"directory as file", unsafeAt(validatePrivateRARFile(sub), sub, false)},
		{"file as directory", unsafeAt(validatePrivateRARDirectory(private), private, true)},
		{"other-executable directory", unsafeAt(validatePrivateRARDirectory(loose), loose, true)},
		{"missing", errors.Is(validatePrivateRARFile(filepath.Join(dir, "missing")), fs.ErrNotExist)},
		{"read symlink", unsafeAt(func() error { _, err := readPrivateRARFile(link); return err }(), link, false)},
		{"read fifo", unsafeAt(func() error { _, err := readPrivateRARFile(fifo); return err }(), fifo, false)},
		{"read directory", unsafeAt(func() error { _, err := readPrivateRARFile(sub); return err }(), sub, false)},
		{"read shared", unsafeAt(func() error { _, err := readPrivateRARFile(shared); return err }(), shared, false)},
	}
	for _, check := range checks {
		if !check.ok {
			t.Errorf("%s was not refused as an unsafe path", check.label)
		}
	}
	_, err := readPrivateRARFile(empty)
	contractT14Same(t, "empty", contractT14ErrText(err), "RAR authority file size is invalid")
	_, err = readPrivateRARFile(big)
	contractT14Same(t, "big", contractT14ErrText(err), "RAR authority file size is invalid")
	if payload, err := readPrivateRARFile(exact); err != nil || len(payload) != rarAuthorityMaxBytes {
		t.Errorf("exact limit = %d, %v", len(payload), err)
	}
	if payload, err := readPrivateRARFile(private); err != nil || string(payload) != "payload" {
		t.Errorf("read = %q, %v", payload, err)
	}
	if !rarPathUnsafe("", nil) || privateRARPathSafe("", nil) || rarRepositoryDirectorySafe("", nil) {
		t.Error("nil info is trusted")
	}
	info, _ := os.Lstat(private)
	if rarRepositoryDirectorySafe(private, info) || !privateRARPathSafe(private, info) || rarPathUnsafe(private, info) {
		t.Error("file classification changed")
	}
	if !rarRepositoryDirectorySafe(dir, func() fs.FileInfo { info, _ := os.Lstat(loose); return info }()) {
		t.Error("an owned directory with any mode is a repository parent")
	}
	if posixPrivateModeIneffective(dir) || posixPrivateModeIneffective(filepath.Join(dir, "missing")) {
		t.Error("probe reports an ineffective mode on a POSIX filesystem")
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".lsh-private-mode-probe-") {
			t.Errorf("probe left %s", entry.Name())
		}
	}
}

func TestContractT14PublishImmutable(t *testing.T) {
	dir := contractT14Dir(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	slot := filepath.Join(dir, "slot.json")
	if err := publishPrivateRARImmutable(slot, nil); contractT14ErrText(err) != "RAR immutable payload size is invalid" {
		t.Errorf("empty payload = %v", err)
	}
	if err := publishPrivateRARImmutable(slot, make([]byte, rarAuthorityMaxBytes+1)); contractT14ErrText(err) != "RAR immutable payload size is invalid" {
		t.Errorf("oversized payload = %v", err)
	}
	if err := publishPrivateRARImmutable(slot, []byte("one")); err != nil {
		t.Fatal(err)
	}
	if err := publishPrivateRARImmutable(slot, []byte("one")); err != nil {
		t.Errorf("identical republish = %v", err)
	}
	err := publishPrivateRARImmutable(slot, []byte("two"))
	var conflict *RARAuthorityConflictError
	if !errors.As(err, &conflict) || conflict.Slot != slot {
		t.Errorf("conflict = %v", err)
	}
	if payload, _ := os.ReadFile(slot); string(payload) != "one" || contractT14Mode(t, slot) != 0o600 {
		t.Errorf("slot = %q %o", payload, contractT14Mode(t, slot))
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("temporary residue: %d entries", len(entries))
	}
	contractT14Write(t, slot, []byte("one"), 0o644)
	var unsafe *UnsafeRARPathError
	if err := publishPrivateRARImmutable(slot, []byte("one")); !errors.As(err, &unsafe) || unsafe.Path != slot {
		t.Errorf("republish over an unsafe slot = %v", err)
	}
	shared := filepath.Join(dir, "shared")
	contractT14Mkdir(t, shared, 0o750)
	if err := publishPrivateRARImmutable(filepath.Join(shared, "x"), []byte("x")); !errors.As(err, &unsafe) || unsafe.Path != shared || !unsafe.Directory {
		t.Errorf("publish into a shared directory = %v", err)
	}
	temp, err := createPrivateRARTempFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer temp.Close()
	if !regexp.MustCompile(`^\.rar-[0-9a-f]{32}$`).MatchString(filepath.Base(temp.Name())) || contractT14Mode(t, temp.Name()) != 0o600 {
		t.Errorf("temporary file = %s %o", temp.Name(), contractT14Mode(t, temp.Name()))
	}
	if _, err := createPrivateRARFile(temp.Name()); !errors.Is(err, fs.ErrExist) {
		t.Errorf("exclusive create = %v", err)
	}
}

func TestContractT14DirectoryChain(t *testing.T) {
	common := contractT14Dir(t)
	base := filepath.Join(common, "lsh", "review-mode", "rar-authority", "v1")
	chain := []struct {
		root string
		want string
	}{
		{common, "RAR authority root escapes the Git common directory"},
		{filepath.Dir(common), "RAR authority root escapes the Git common directory"},
		{filepath.Join(common, "..", "x"), "RAR authority root escapes the Git common directory"},
		{filepath.Join(common, "lsh", "review-transactions", "rar-authority", "v1"), "RAR authority root is not the canonical Git-common-dir path"},
		{filepath.Join(common, "lsh", "review-mode"), "RAR authority root is not the canonical Git-common-dir path"},
	}
	for _, tc := range chain {
		contractT14Same(t, "chain "+tc.root, contractT14ErrText(ensureRARSwitchRoot(common, tc.root, true)), tc.want)
	}
	if err := ensureRARSwitchRoot(common, base, false); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("read of a missing switch root = %v", err)
	}
	if _, err := os.Lstat(filepath.Join(common, "lsh")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("read created a directory")
	}
	if err := ensureRARSwitchRoot(common, base+string(filepath.Separator), true); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(common, "lsh"), filepath.Join(common, "lsh", "review-mode"), filepath.Dir(base), base} {
		if contractT14Mode(t, path) != 0o700 {
			t.Errorf("created %s with %o", path, contractT14Mode(t, path))
		}
	}
	// Shared ancestors are owner-checked only; private components are
	// repaired while empty and refused once they hold anything.
	if err := os.Chmod(filepath.Join(common, "lsh"), 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(base, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ensureRARSwitchRoot(common, base, false); err != nil {
		t.Errorf("repair of an empty private directory = %v", err)
	}
	if contractT14Mode(t, filepath.Join(common, "lsh")) != 0o777 || contractT14Mode(t, base) != 0o700 {
		t.Errorf("modes after repair = %o %o", contractT14Mode(t, filepath.Join(common, "lsh")), contractT14Mode(t, base))
	}
	contractT14Write(t, filepath.Join(base, "held"), []byte("x"), 0o600)
	if err := os.Chmod(base, 0o750); err != nil {
		t.Fatal(err)
	}
	err := ensureRARSwitchRoot(common, base, false)
	contractT14Same(t, "populated weak directory", contractT14ErrText(err),
		fmt.Sprintf("validate private RAR directory %q: unsafe private RAR directory %q: %s", base, base, contractT14UnsafeMessage))
	if contractT14Mode(t, base) != 0o750 {
		t.Error("a populated directory was re-tightened")
	}
	restore := SetRARPrivateModeProbeForTest(func(path string) bool {
		if path != base {
			t.Errorf("probe ran on %s", path)
		}
		return true
	})
	err = ensureRARSwitchRoot(common, base, false)
	restore()
	var ineffective *PrivateModeIneffectiveError
	if !errors.As(err, &ineffective) || ineffective.Path != base || !ineffective.Directory || !errors.Is(err, errUnsafeRARAuthorityPath) ||
		!strings.HasPrefix(err.Error(), fmt.Sprintf("validate private RAR directory %q: the filesystem hosting the private RAR directory %q cannot represent", base, base)) {
		t.Errorf("ineffective mode = %v", err)
	}
	if err := os.Chmod(base, 0o700); err != nil {
		t.Fatal(err)
	}

	// A symlinked shared ancestor.
	other := contractT14Dir(t)
	if err := os.Rename(filepath.Join(common, "lsh"), filepath.Join(other, "lsh")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(other, "lsh"), filepath.Join(common, "lsh")); err != nil {
		t.Fatal(err)
	}
	err = ensureRARSwitchRoot(common, base, false)
	contractT14Same(t, "symlinked ancestor", contractT14ErrText(err),
		fmt.Sprintf("validate RAR repository parent %q: %s", filepath.Join(common, "lsh"), contractT14UnsafeMessage))
	if !errors.Is(err, errUnsafeRARAuthorityPath) {
		t.Error("symlinked ancestor does not match the sentinel")
	}
	symlinkedCommon := filepath.Join(contractT14Dir(t), "common")
	if err := os.Symlink(common, symlinkedCommon); err != nil {
		t.Fatal(err)
	}
	err = ensureRARSwitchRoot(symlinkedCommon, filepath.Join(symlinkedCommon, "lsh", "review-mode", "rar-authority", "v1"), false)
	contractT14Same(t, "symlinked common dir", contractT14ErrText(err),
		fmt.Sprintf("validate RAR Git common directory %q: %s", symlinkedCommon, contractT14UnsafeMessage))
}

func TestContractT14OwnershipRefusals(t *testing.T) {
	common := contractT14Dir(t)
	base := filepath.Join(common, "lsh", "review-mode", "rar-authority", "v1")
	euid := os.Geteuid()
	previousEUID, previousFUSE := rarCurrentEUID, rarPOSIXFUSEProjectedOwnership
	t.Cleanup(func() { rarCurrentEUID, rarPOSIXFUSEProjectedOwnership = previousEUID, previousFUSE })
	rarCurrentEUID = func() int { return euid + 1 }

	err := ensureRARSwitchRoot(common, base, true)
	contractT14Same(t, "foreign owner", contractT14ErrText(err),
		fmt.Sprintf("validate RAR Git common directory %q: RAR authority parent %q is owned by uid %d (current euid %d), which is neither the current user nor a trusted administrative authority: %s",
			common, common, euid, euid+1, contractT14UnsafeMessage))
	if !errors.Is(err, errUnsafeRARAuthorityPath) || errors.Is(err, errFUSEProjectedRAROwnership) {
		t.Error("foreign owner sentinel")
	}
	rarPOSIXFUSEProjectedOwnership = func(path string) (bool, error) { return true, nil }
	err = ensureRARSwitchRoot(common, base, true)
	if !errors.Is(err, errFUSEProjectedRAROwnership) || !errors.Is(err, errUnsafeRARAuthorityPath) ||
		err.Error() != fmt.Sprintf("validate RAR Git common directory %q: %s", common,
			errFUSEProjectedRAROwnershipType{path: common}.Error()) {
		t.Errorf("fuse projected owner = %v", err)
	}
	rarPOSIXFUSEProjectedOwnership = func(path string) (bool, error) { return true, errors.New("probe") }
	if err := ensureRARSwitchRoot(common, base, true); errors.Is(err, errFUSEProjectedRAROwnership) || !errors.Is(err, errUnsafeRARAuthorityPath) {
		t.Errorf("fuse probe error = %v", err)
	}
	if _, err := os.Lstat(filepath.Join(common, "lsh")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("an ownership refusal created state")
	}
	// rarCurrentEUID governs repository parents only; private paths compare
	// with the real euid (pinned as-is).
	private := filepath.Join(common, "p")
	contractT14Write(t, private, []byte("x"), 0o600)
	if err := validatePrivateRARFile(private); err != nil {
		t.Errorf("private file under a pinned euid = %v", err)
	}

	// The clone-local read skips validation entirely while the switch
	// location does not exist (#4670), and validates once it does.
	rarCurrentEUID, rarPOSIXFUSEProjectedOwnership = previousEUID, previousFUSE
	repo := contractT14Repo(t)
	rarCurrentEUID = func() int { return euid + 1 }
	if status, err := ResolveRDDMode(context.Background(), repo, RDDGlobalMode{Value: "on"}); err != nil || status.Effective != RDDModeOn {
		t.Errorf("absent override under a foreign owner = %+v, %v", status, err)
	}
	if path, err := CloneLocalRDDModeRecordPath(context.Background(), repo); path != "" || err != nil {
		t.Errorf("absent record path = %q, %v", path, err)
	}
	// The consent read has no such existence probe (pinned as-is).
	if _, err := RDDConsentAsked(context.Background(), repo); !errors.Is(err, errUnsafeRARAuthorityPath) {
		t.Errorf("absent consent under a foreign owner = %v", err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".git", "lsh", "review-mode", "rar-authority"), 0o700); err != nil {
		t.Fatal(err)
	}
	status, err := ResolveRDDMode(context.Background(), repo, RDDGlobalMode{Value: "on"})
	if !errors.Is(err, errUnsafeRARAuthorityPath) || status != failedClosedRDDModeStatus(RDDModeSourceCloneLocal) {
		t.Errorf("present override under a foreign owner = %+v, %v", status, err)
	}
	if status, err := ResolveRDDMode(context.Background(), repo, RDDGlobalMode{Value: "off"}); err != nil || status.Source != RDDModeSourceGlobal {
		t.Errorf("present override under a foreign owner with global off = %+v, %v", status, err)
	}
	if _, err := RDDConsentAsked(context.Background(), repo); !errors.Is(err, errUnsafeRARAuthorityPath) {
		t.Errorf("consent read under a foreign owner = %v", err)
	}
}

func TestContractT14PrivateDirectoryPrimitives(t *testing.T) {
	dir := contractT14Dir(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	// A filesystem that ignores mkdir's mode is repaired through the
	// descriptor chmod.
	restore := SetRARPrivateDirectoryPrimitivesForTest(func(path string, _ fs.FileMode) error {
		if err := os.Mkdir(path, 0o700); err != nil {
			return err
		}
		return os.Chmod(path, 0o777)
	}, nil)
	created, err := createPrivateRARDirectory(filepath.Join(dir, "a"))
	restore()
	if !created || err != nil || contractT14Mode(t, filepath.Join(dir, "a")) != 0o700 {
		t.Errorf("repaired create = %v, %v", created, err)
	}
	if created, err := createPrivateRARDirectory(filepath.Join(dir, "a")); created || err != nil {
		t.Errorf("existing private directory = %v, %v", created, err)
	}
	// A chmod that does nothing leaves the refused directory on disk.
	restore = SetRARPrivateDirectoryPrimitivesForTest(func(path string, _ fs.FileMode) error {
		if err := os.Mkdir(path, 0o700); err != nil {
			return err
		}
		return os.Chmod(path, 0o755)
	}, func(string, fs.FileMode) error { return nil })
	created, err = createPrivateRARDirectory(filepath.Join(dir, "b"))
	restore()
	var unsafe *UnsafeRARPathError
	if created || !errors.As(err, &unsafe) || unsafe.Path != filepath.Join(dir, "b") || !unsafe.Directory {
		t.Errorf("unrepairable create = %v, %v", created, err)
	}
	if contractT14Mode(t, filepath.Join(dir, "b")) != 0o755 {
		t.Error("the refused directory was removed")
	}
	// The no-follow repair refuses symlinks, populated directories and files.
	target := filepath.Join(dir, "target")
	contractT14Mkdir(t, target, 0o755)
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := repairPrivateRARDirectoryNoFollow(link, 0o700); err == nil || contractT14Mode(t, target) != 0o755 {
		t.Errorf("repair through a symlink = %v", err)
	}
	contractT14Write(t, filepath.Join(target, "x"), []byte("x"), 0o600)
	if err := repairPrivateRARDirectoryNoFollow(target, 0o700); !errors.As(err, &unsafe) || unsafe.Path != target {
		t.Errorf("repair of a populated directory = %v", err)
	}
	if err := repairPrivateRARDirectoryNoFollow(filepath.Join(target, "x"), 0o700); err == nil {
		t.Error("repair of a file succeeded")
	}
	if err := repairPrivateRARDirectoryNoFollow(filepath.Join(dir, "b"), 0o700); err != nil || contractT14Mode(t, filepath.Join(dir, "b")) != 0o700 {
		t.Errorf("repair of an empty weak directory = %v", err)
	}

	// The private tree below the switch root.
	nested := filepath.Join(dir, "x", "y")
	if err := ensurePrivateRARDirectoryTree(dir, nested, true); err != nil || contractT14Mode(t, nested) != 0o700 {
		t.Errorf("tree = %v", err)
	}
	if err := ensurePrivateRARDirectoryTree(dir, dir, false); err != nil {
		t.Errorf("tree at its base = %v", err)
	}
	contractT14Same(t, "tree escape", contractT14ErrText(ensurePrivateRARDirectoryTree(nested, dir, true)), "RAR private directory escapes repository root")
	contractT14Same(t, "tree shared base", contractT14ErrText(ensurePrivateRARDirectoryTree(target, filepath.Join(target, "z"), true)),
		fmt.Sprintf("validate RAR directory root %q: unsafe private RAR directory %q: %s", target, target, contractT14UnsafeMessage))
	if err := ensurePrivateRARDirectoryTree(dir, filepath.Join(dir, "link", "z"), true); !errors.As(err, &unsafe) || unsafe.Path != link ||
		err.Error() != fmt.Sprintf("unsafe private RAR directory %q: %s", link, contractT14UnsafeMessage) {
		t.Errorf("tree through a symlink = %v", err)
	}
	contractT14Write(t, filepath.Join(dir, "file"), []byte("x"), 0o600)
	if err := ensurePrivateRARDirectoryTree(dir, filepath.Join(dir, "file"), true); !errors.As(err, &unsafe) || !unsafe.Directory {
		t.Errorf("tree over a file = %v", err)
	}
	contractT14Mkdir(t, filepath.Join(dir, "weak"), 0o750)
	contractT14Write(t, filepath.Join(dir, "weak", "x"), []byte("x"), 0o600)
	contractT14Same(t, "tree weak", contractT14ErrText(ensurePrivateRARDirectoryTree(dir, filepath.Join(dir, "weak"), false)),
		fmt.Sprintf("validate nested private RAR directory %q: unsafe private RAR directory %q: %s", filepath.Join(dir, "weak"), filepath.Join(dir, "weak"), contractT14UnsafeMessage))
	if err := ensurePrivateRARDirectoryTree(dir, filepath.Join(dir, "none"), false); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("tree read of a missing directory = %v", err)
	}
}

func TestContractT14AuthorityLock(t *testing.T) {
	dir := contractT14Dir(t)
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "LOCK")
	lock, err := acquireRARAuthorityLock(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if contractT14Mode(t, path) != 0o600 || lock.owner.OwnerID == "" {
		t.Errorf("lock = %o %+v", contractT14Mode(t, path), lock.owner)
	}
	payload, _ := os.ReadFile(path)
	if !regexp.MustCompile(`^\{"schema":"lsh\.review-store-lock/v1","owner_id":"[0-9a-f]{32}","pid":[0-9]+,"host":"[^"]*","acquired_at":"[^"]+"\}\n$`).Match(payload) ||
		!bytes.Contains(payload, []byte(lock.owner.OwnerID)) {
		t.Errorf("lock payload = %q", payload)
	}
	previous := maintenanceLockTimeout
	maintenanceLockTimeout = 50 * time.Millisecond
	t.Cleanup(func() { maintenanceLockTimeout = previous })
	_, err = acquireRARAuthorityLock(context.Background(), path)
	var timeout *AuthorityLockTimeoutError
	if !errors.As(err, &timeout) || timeout.Timeout != 50*time.Millisecond {
		t.Errorf("held lock = %v", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = acquireRARAuthorityLock(cancelled, path)
	var stopped *AuthorityLockCancelledError
	if !errors.As(err, &stopped) || !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled lock = %v", err)
	}
	if err := lock.release(); err != nil {
		t.Fatal(err)
	}
	again, err := acquireRARAuthorityLock(context.Background(), path)
	if err != nil {
		t.Fatalf("reacquire = %v", err)
	}
	_ = again.release()
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	var unsafe *UnsafeRARPathError
	if _, err := acquireRARAuthorityLock(context.Background(), path); !errors.As(err, &unsafe) || unsafe.Path != path {
		t.Errorf("shared lock file = %v", err)
	}
	shared := filepath.Join(dir, "shared")
	contractT14Mkdir(t, shared, 0o755)
	if _, err := acquireRARAuthorityLock(context.Background(), filepath.Join(shared, "LOCK")); !errors.As(err, &unsafe) || unsafe.Path != shared {
		t.Errorf("lock in a shared directory = %v", err)
	}
}
