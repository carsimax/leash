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
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

// Characterization tests for unit T12 (docs/specs/go/reviewtransaction-t12.md):
// repository_locator.go, repository_bootstrap.go,
// repository_context_open_other.go, store.go, process_liveness_unix.go,
// publish_immutable_darwin.go.

func contractT12Same(t *testing.T, label, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got: %s\nwant: %s", label, got, want)
	}
}

func contractT12Err(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func contractT12JSON(t *testing.T, value any) string {
	t.Helper()
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(payload)
}

func contractT12Hex(payload string) string {
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

func contractT12Binding() ReviewRepositoryContextBinding {
	return ReviewRepositoryContextBinding{LineageID: "contract-t12", TargetIdentity: hash("1"), Revision: hash("2")}
}

// contractT12Home points HOME at a fresh canonical directory.
func contractT12Home(t *testing.T) string {
	t.Helper()
	home := canonicalTempDir(t)
	t.Setenv("HOME", home)
	return home
}

// contractT12IdentityJSON is the hand-written repository identity preimage.
func contractT12IdentityJSON(root, common, gitDir string) string {
	return `{"repository_root":"` + root + `","git_common_dir":"` + common + `","git_dir":"` + gitDir + `"}`
}

// contractT12V2Handle recomputes an rctx2 handle from a hand-written preimage.
func contractT12V2Handle(identity RepositoryIdentity, binding ReviewRepositoryContextBinding) string {
	preimage := `{"schema":"lsh.review-repository-context/v2","repository_root":"` + identity.RepositoryRoot +
		`","git_common_dir":"` + identity.GitCommonDir + `","git_dir":"` + identity.GitDir +
		`","repository_ref":"` + identity.RepositoryRef + `","lineage_id":"` + binding.LineageID +
		`","target_identity":"` + binding.TargetIdentity + `","capture_phase_revision":"` + binding.Revision + `"}`
	return "rctx2_" + contractT12Hex(preimage)
}

// contractT12WriteLocator replaces a locator file with payload at mode 0600.
func contractT12WriteLocator(t *testing.T, path string, payload []byte) {
	t.Helper()
	_ = os.Remove(path)
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
}

// contractT12V1Locator writes an archived rctx1 locator for repo the way the
// retired writer did and returns its handle, path and record.
func contractT12V1Locator(t *testing.T, repo string, binding ReviewRepositoryContextBinding) (string, string, reviewRepositoryContextFile) {
	t.Helper()
	identity, err := reviewRepositoryIdentity(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	return contractT12V1LocatorFor(t, identity, binding)
}

func contractT12V1LocatorFor(t *testing.T, identity reviewRepositoryIdentityRecord, binding ReviewRepositoryContextBinding) (string, string, reviewRepositoryContextFile) {
	t.Helper()
	handle := reviewRepositoryContextHandle(binding, identity)
	path, err := reviewRepositoryContextPath(handle)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	record := reviewRepositoryContextFile{
		Schema: ReviewRepositoryContextSchema, Handle: handle, LineageID: binding.LineageID,
		TargetIdentity: binding.TargetIdentity, Revision: binding.Revision,
		RepositoryIdentity: identity.RepositoryIdentity, RepositoryRoot: identity.RepositoryRoot,
		GitCommonDir: identity.GitCommonDir, GitDir: identity.GitDir,
	}
	contractT12WriteLocator(t, path, append([]byte(contractT12JSON(t, record)), '\n'))
	return handle, path, record
}

func TestContractT12Constants(t *testing.T) {
	contractT12Same(t, "capability", ReviewRepositoryContextCapability, "review.opaque_repository_context")
	contractT12Same(t, "v1 schema", ReviewRepositoryContextSchema, "lsh.review-repository-context/v1")
	contractT12Same(t, "v2 schema", reviewRepositoryContextV2Schema, "lsh.review-repository-context/v2")
	contractT12Same(t, "v1 prefix", reviewRepositoryContextHandlePrefix, "rctx1_")
	contractT12Same(t, "v2 prefix", reviewRepositoryContextV2HandlePrefix, "rctx2_")
	if reviewRepositoryLocatorMaxBytes != 65536 || reviewRepositoryContextV2MaxDecodedBytes != 65536 ||
		reviewRepositoryContextV2DigestBytes != 64 || reviewRepositoryContextV2MaxEncodedBytes != 70 {
		t.Errorf("bounds = %d %d %d %d", reviewRepositoryLocatorMaxBytes, reviewRepositoryContextV2MaxDecodedBytes,
			reviewRepositoryContextV2DigestBytes, reviewRepositoryContextV2MaxEncodedBytes)
	}
	contractT12Same(t, "identity changed", ErrRepositoryIdentityChanged.Error(), "repository identity changed")
	contractT12Same(t, "binding unusable", ErrReviewRepositoryContextV2BindingUnusable.Error(), "invalid rctx2 repository context")
	if errInvalidReviewRepositoryContextV2 != ErrReviewRepositoryContextV2BindingUnusable {
		t.Error("errInvalidReviewRepositoryContextV2 is not the exported sentinel")
	}
	contractT12Same(t, "concurrent", ErrConcurrentUpdate.Error(), "review transaction changed concurrently")
	contractT12Same(t, "successor", ErrInvalidSuccessor.Error(), "review transaction successor is invalid")
	contractT12Same(t, "lineage pattern", lineageIDPattern.String(), `^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	if resolveReviewRepositoryContextLoadedHook == nil {
		t.Error("loaded hook is nil")
	}
	resolveReviewRepositoryContextLoadedHook()
}

func TestContractT12JSONShapes(t *testing.T) {
	binding := contractT12Binding()
	contractT12Same(t, "binding", contractT12JSON(t, binding),
		`{"lineage_id":"contract-t12","target_identity":"`+hash("1")+`","revision":"`+hash("2")+`"}`)
	contractT12Same(t, "identity record", contractT12JSON(t, reviewRepositoryIdentityRecord{RepositoryRoot: "/r", GitCommonDir: "/c", GitDir: "/g", RepositoryIdentity: "x"}),
		`{"repository_root":"/r","git_common_dir":"/c","git_dir":"/g","repository_identity":"x"}`)
	file := reviewRepositoryContextFile{Schema: "s", Handle: "h", LineageID: "l", TargetIdentity: "t", Revision: "r", RepositoryIdentity: "i", RepositoryRoot: "/r", GitCommonDir: "/c", GitDir: "/g"}
	contractT12Same(t, "locator", contractT12JSON(t, file),
		`{"schema":"s","handle":"h","lineage_id":"l","target_identity":"t","revision":"r","repository_identity":"i","repository_root":"/r","git_common_dir":"/c","git_dir":"/g"}`)
	file.TargetedValidation = &reviewTargetedValidationContext{RequestHash: "q", CorrectionCandidateTree: "c"}
	contractT12Same(t, "locator targeted", contractT12JSON(t, file),
		`{"schema":"s","handle":"h","lineage_id":"l","target_identity":"t","revision":"r","repository_identity":"i","repository_root":"/r","git_common_dir":"/c","git_dir":"/g","targeted_validation":{"request_hash":"q","correction_candidate_tree":"c"}}`)
	token := reviewRepositoryContextV2Token{Schema: "s", RepositoryRoot: "/r", GitCommonDir: "/c", GitDir: "/g", RepositoryRef: "f", LineageID: "l", TargetIdentity: "t", CapturePhaseRevision: "p"}
	contractT12Same(t, "v2 token", contractT12JSON(t, token),
		`{"schema":"s","repository_root":"/r","git_common_dir":"/c","git_dir":"/g","repository_ref":"f","lineage_id":"l","target_identity":"t","capture_phase_revision":"p"}`)
	if typ := reflect.TypeOf(RepositoryIdentity{}); typ.NumField() != 4 {
		t.Errorf("RepositoryIdentity fields = %d", typ.NumField())
	}
}

func TestContractT12IdentityAndHandleFormulas(t *testing.T) {
	identity := reviewRepositoryIdentityRecord{RepositoryRoot: "/r", GitCommonDir: "/r/.git", GitDir: "/r/.git"}
	const ref = "sha256:c8ba2ba269692ac77ece06dc97696606f0b7f1d247d5a29368dce67a79276579"
	contractT12Same(t, "identity hash literal", reviewRepositoryIdentityHash(identity), ref)
	contractT12Same(t, "identity hash formula", reviewRepositoryIdentityHash(identity), "sha256:"+contractT12Hex(contractT12IdentityJSON("/r", "/r/.git", "/r/.git")))
	// Paths are cleaned and the stored identity field is ignored.
	contractT12Same(t, "identity hash cleans", reviewRepositoryIdentityHash(reviewRepositoryIdentityRecord{RepositoryRoot: "/r/", GitCommonDir: "/r/x/../.git", GitDir: "/r/./.git", RepositoryIdentity: "ignored"}), ref)
	// HTML-significant bytes are escaped by encoding/json.
	contractT12Same(t, "identity hash escapes", reviewRepositoryIdentityHash(reviewRepositoryIdentityRecord{RepositoryRoot: "/a&b", GitCommonDir: "/c", GitDir: "/g"}),
		"sha256:"+contractT12Hex(contractT12IdentityJSON(`/a\u0026b`, "/c", "/g")))

	binding := contractT12Binding()
	identity.RepositoryIdentity = ref
	v1 := reviewRepositoryContextHandle(binding, identity)
	contractT12Same(t, "v1 handle literal", v1, "rctx1_31a3228bcf1221c9ef03f1b75588dbdefe3762ccfef226c222330088b1dfcf61")
	contractT12Same(t, "v1 handle formula", v1, "rctx1_"+contractT12Hex(`{"schema":"lsh.review-repository-context/v1","lineage_id":"contract-t12","target_identity":"`+hash("1")+`","revision":"`+hash("2")+`","repository_identity":"`+ref+`"}`))

	token := reviewRepositoryContextV2Token{
		Schema: reviewRepositoryContextV2Schema, RepositoryRoot: "/r", GitCommonDir: "/r/.git", GitDir: "/r/.git", RepositoryRef: ref,
		LineageID: binding.LineageID, TargetIdentity: binding.TargetIdentity, CapturePhaseRevision: binding.Revision,
	}
	v2, err := encodeReviewRepositoryContextV2Token(token)
	if err != nil {
		t.Fatal(err)
	}
	contractT12Same(t, "v2 handle literal", v2, "rctx2_84ffa1773b39646addbb3f71f62bbb6c02343e8ab751b84f7552e237ea298c09")
	contractT12Same(t, "v2 handle formula", v2, contractT12V2Handle(RepositoryIdentity{RepositoryRoot: "/r", GitCommonDir: "/r/.git", GitDir: "/r/.git", RepositoryRef: ref}, binding))

	for name, mutate := range map[string]func(*reviewRepositoryContextV2Token){
		"schema":        func(v *reviewRepositoryContextV2Token) { v.Schema = ReviewRepositoryContextSchema },
		"relative root": func(v *reviewRepositoryContextV2Token) { v.RepositoryRoot = "r" },
		"unclean root":  func(v *reviewRepositoryContextV2Token) { v.RepositoryRoot = "/r/" },
		"empty common":  func(v *reviewRepositoryContextV2Token) { v.GitCommonDir = "" },
		"NUL git dir":   func(v *reviewRepositoryContextV2Token) { v.GitDir = "/r/\x00" },
		"bad ref":       func(v *reviewRepositoryContextV2Token) { v.RepositoryRef = strings.ToUpper(ref) },
		"foreign ref":   func(v *reviewRepositoryContextV2Token) { v.RepositoryRef = hash("9") },
		"bad lineage":   func(v *reviewRepositoryContextV2Token) { v.LineageID = "Bad" },
		"bad target":    func(v *reviewRepositoryContextV2Token) { v.TargetIdentity = "x" },
		"bad revision":  func(v *reviewRepositoryContextV2Token) { v.CapturePhaseRevision = "" },
	} {
		candidate := token
		mutate(&candidate)
		if got, err := encodeReviewRepositoryContextV2Token(candidate); got != "" || err != ErrReviewRepositoryContextV2BindingUnusable {
			t.Errorf("%s: encode = %q, %v", name, got, err)
		}
	}
}

func TestContractT12HandleShapes(t *testing.T) {
	digest := strings.Repeat("a", 64)
	for _, tt := range []struct {
		handle string
		v1, v2 bool
	}{
		{"rctx1_" + digest, true, false},
		{"rctx2_" + digest, false, true},
		{"rctx1_" + strings.Repeat("0", 64), true, false},
		{"rctx1_" + strings.Repeat("A", 64), false, false},
		{"rctx2_" + strings.Repeat("g", 64), false, false},
		{"rctx2_" + digest[:63], false, false},
		{"rctx2_" + digest + "a", false, false},
		{"rctx3_" + digest, false, false},
		{"RCTX2_" + digest, false, false},
		{"", false, false},
	} {
		if got := validReviewRepositoryContextHandle(tt.handle); got != tt.v1 {
			t.Errorf("v1 shape %q = %v", tt.handle, got)
		}
		if got := validReviewRepositoryContextV2Handle(tt.handle); got != tt.v2 {
			t.Errorf("v2 shape %q = %v", tt.handle, got)
		}
		err := ValidateReviewRepositoryContextHandle(tt.handle)
		want := "<nil>"
		if !tt.v1 && !tt.v2 {
			want = "invalid review repository context handle"
		}
		contractT12Same(t, "validate "+tt.handle, contractT12Err(err), want)
	}

	home := contractT12Home(t)
	path, err := reviewRepositoryContextPath("rctx1_" + digest)
	contractT12Same(t, "locator path", path, filepath.Join(home, ".lsh", "review-contexts", "v1", "rctx1_"+digest+".json"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = reviewRepositoryContextPath("rctx2_" + digest)
	contractT12Same(t, "locator path v2", contractT12Err(err), "invalid historical review repository context handle")
}

func TestContractT12BindingAndLineageValidation(t *testing.T) {
	const lineageError = "lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes"
	for _, tt := range []struct {
		lineage string
		valid   bool
	}{
		{"a", true}, {"a1-b2-c3", true}, {"0", true}, {strings.Repeat("a", 128), true},
		{"", false}, {strings.Repeat("a", 129), false}, {"A", false}, {"a--b", false}, {"-a", false},
		{"a-", false}, {"a_b", false}, {"a b", false}, {"á", false},
	} {
		want := lineageError
		if tt.valid {
			want = "<nil>"
		}
		contractT12Same(t, "lineage "+tt.lineage, contractT12Err(validateLineageID(tt.lineage)), want)
	}
	valid := contractT12Binding()
	contractT12Same(t, "valid binding", contractT12Err(validateReviewRepositoryContextBinding(valid)), "<nil>")
	for name, binding := range map[string]ReviewRepositoryContextBinding{
		"lineage":         {LineageID: "Bad", TargetIdentity: valid.TargetIdentity, Revision: valid.Revision},
		"target":          {LineageID: valid.LineageID, TargetIdentity: strings.ToUpper(valid.TargetIdentity), Revision: valid.Revision},
		"revision prefix": {LineageID: valid.LineageID, TargetIdentity: valid.TargetIdentity, Revision: strings.Repeat("2", 64)},
		"empty":           {},
	} {
		contractT12Same(t, "binding "+name, contractT12Err(validateReviewRepositoryContextBinding(binding)), "invalid review repository context binding")
	}
}

func TestContractT12ResolverDispatchAndErrorTypes(t *testing.T) {
	ctx := t.Context()
	valid := contractT12Binding()
	invalid := ReviewRepositoryContextBinding{LineageID: "Bad"}
	v1 := "rctx1_" + strings.Repeat("a", 64)
	v2 := "rctx2_" + strings.Repeat("a", 64)

	_, err := ResolveReviewRepositoryContext(ctx, "/nonexistent", v2, invalid)
	if err != ErrReviewRepositoryContextV2BindingUnusable {
		t.Errorf("invalid binding with rctx2 prefix = %v", err)
	}
	_, err = ResolveReviewRepositoryContext(ctx, "/nonexistent", "rctx2_short", invalid)
	if err != ErrReviewRepositoryContextV2BindingUnusable {
		t.Errorf("invalid binding with malformed rctx2 = %v", err)
	}
	for _, handle := range []string{v1, "junk", ""} {
		_, err = ResolveReviewRepositoryContext(ctx, "/nonexistent", handle, invalid)
		contractT12Same(t, "invalid binding "+handle, contractT12Err(err), "invalid review repository context binding")
	}
	for _, handle := range []string{v1, "junk"} {
		if root, err := ResolveReviewRepositoryContext(ctx, "/nonexistent", handle, valid); root != "" || err != ErrReviewRepositoryContextV2BindingUnusable {
			t.Errorf("non-rctx2 handle %q = %q, %v", handle, root, err)
		}
		if root, binding, err := ResolveReviewRepositoryContextBinding(ctx, "/nonexistent", handle, valid); root != "" || binding != (ReviewRepositoryContextBinding{}) || err != ErrReviewRepositoryContextV2BindingUnusable {
			t.Errorf("binding resolver %q = %q, %#v, %v", handle, root, binding, err)
		}
	}
	if _, _, _, err := resolveTargetedValidationReviewRepositoryContext(ctx, "/nonexistent", v1, valid); err != ErrReviewRepositoryContextV2BindingUnusable {
		t.Errorf("targeted resolver with rctx1 = %v", err)
	}
	for _, handle := range []string{v2, "junk"} {
		if root, binding, err := ResolveHistoricalReviewRepositoryContextBinding(ctx, handle); root != "" || binding != (ReviewRepositoryContextBinding{}) || err != ErrReviewRepositoryContextV2BindingUnusable {
			t.Errorf("historical resolver %q = %q, %#v, %v", handle, root, binding, err)
		}
	}

	if invalidReviewRepositoryContextV2Resolution(nil) != ErrReviewRepositoryContextV2BindingUnusable {
		t.Error("nil cause is not the sentinel")
	}
	cause := errors.New("cause")
	wrapped := invalidReviewRepositoryContextV2Resolution(cause)
	var resolution *ReviewRepositoryContextV2ResolutionError
	if !errors.As(wrapped, &resolution) || !errors.Is(wrapped, cause) || errors.Is(wrapped, ErrReviewRepositoryContextV2BindingUnusable) {
		t.Errorf("resolution error chain = %#v", wrapped)
	}
	contractT12Same(t, "resolution text", wrapped.Error(), "invalid rctx2 repository context")
	contractT12Same(t, "zero resolution text", (&ReviewRepositoryContextV2ResolutionError{}).Error(), "invalid rctx2 repository context")
	if (&ReviewRepositoryContextV2ResolutionError{}).Unwrap() != nil {
		t.Error("zero resolution error unwraps to a cause")
	}

	identityErr := &reviewRepositoryContextIdentityError{cause: cause}
	contractT12Same(t, "identity error", identityErr.Error(), "review repository context identity changed")
	if !errors.Is(identityErr, cause) {
		t.Error("identity error hides its cause")
	}
	targetedErr := &reviewRepositoryContextTargetedValidationError{cause: cause}
	contractT12Same(t, "targeted error", targetedErr.Error(), "review repository context is stale or has no live matching authority")
	if !errors.Is(targetedErr, cause) {
		t.Error("targeted error hides its cause")
	}
}

func TestContractT12V2DeriveAndResolveOnRepositoryWithoutAuthority(t *testing.T) {
	requireSnapshotGit(t)
	ctx := t.Context()
	repo := initSnapshotRepo(t)
	nested := filepath.Join(repo, "nested")
	if err := os.Mkdir(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	home := contractT12Home(t)
	binding := contractT12Binding()

	handle, err := deriveReviewRepositoryContextV2Token(ctx, repo, binding)
	if err != nil {
		t.Fatal(err)
	}
	lease, err := OpenRepositoryIdentityLease(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	contractT12Same(t, "derived handle formula", handle, contractT12V2Handle(lease.Identity(), binding))
	if public, err := DeriveReviewRepositoryContextHandle(ctx, nested, binding); public != handle || err != nil {
		t.Errorf("public derive from nested = %q, %v", public, err)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	for name, call := range map[string]func() (string, error){
		"nil context": func() (string, error) { return deriveReviewRepositoryContextV2Token(nil, repo, binding) }, //nolint:staticcheck
		"cancelled":   func() (string, error) { return deriveReviewRepositoryContextV2Token(cancelled, repo, binding) },
		"invalid binding": func() (string, error) {
			return deriveReviewRepositoryContextV2Token(ctx, repo, ReviewRepositoryContextBinding{})
		},
		"not a repository": func() (string, error) {
			return deriveReviewRepositoryContextV2Token(ctx, canonicalTempDir(t), binding)
		},
	} {
		if got, err := call(); got != "" || err != ErrReviewRepositoryContextV2BindingUnusable {
			t.Errorf("%s: derive = %q, %v", name, got, err)
		}
	}

	resolvers := map[string]func(string, string, ReviewRepositoryContextBinding) (string, ReviewRepositoryContextBinding, error){
		"lifecycle": func(r, h string, b ReviewRepositoryContextBinding) (string, ReviewRepositoryContextBinding, error) {
			return resolveReviewRepositoryContextV2Token(ctx, r, h, b)
		},
		"corrected inspection": func(r, h string, b ReviewRepositoryContextBinding) (string, ReviewRepositoryContextBinding, error) {
			return resolveReviewRepositoryContextV2TokenForCorrectedInspection(ctx, r, h, b)
		},
		"public": func(r, h string, b ReviewRepositoryContextBinding) (string, ReviewRepositoryContextBinding, error) {
			root, err := ResolveReviewRepositoryContext(ctx, r, h, b)
			return root, ReviewRepositoryContextBinding{}, err
		},
	}
	other := ReviewRepositoryContextBinding{LineageID: "contract-t12-other", TargetIdentity: binding.TargetIdentity, Revision: binding.Revision}
	for name, resolve := range resolvers {
		// A matching handle reaches the authority store, which is absent.
		root, resolved, err := resolve(repo, handle, binding)
		var resolution *ReviewRepositoryContextV2ResolutionError
		if root != "" || resolved != (ReviewRepositoryContextBinding{}) || !errors.As(err, &resolution) || errors.Is(err, ErrReviewRepositoryContextV2BindingUnusable) {
			t.Errorf("%s: missing authority = %q, %#v, %v", name, root, resolved, err)
		}
		contractT12Same(t, name+" missing authority text", contractT12Err(err), "invalid rctx2 repository context")
		// A handle derived for another binding is the bare sentinel.
		if _, _, err := resolve(repo, handle, other); err != ErrReviewRepositoryContextV2BindingUnusable {
			t.Errorf("%s: mismatched binding = %v", name, err)
		}
		// A directory that is no repository fails the lease with a typed cause.
		if _, _, err := resolve(canonicalTempDir(t), handle, binding); !errors.As(err, &resolution) {
			t.Errorf("%s: not a repository = %v", name, err)
		}
	}
	for _, path := range []string{filepath.Join(repo, ".git", "lsh"), filepath.Join(home, ".lsh")} {
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("resolution created %s: %v", path, err)
		}
	}
}

func TestContractT12HistoricalLocatorResolution(t *testing.T) {
	requireSnapshotGit(t)
	ctx := t.Context()
	repo := initSnapshotRepo(t)
	home := contractT12Home(t)
	binding := contractT12Binding()
	handle, path, record := contractT12V1Locator(t, repo, binding)
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	root, resolved, err := ResolveHistoricalReviewRepositoryContextBinding(ctx, handle)
	if err != nil || root != repo || resolved != binding {
		t.Fatalf("historical resolution = %q, %#v, %v", root, resolved, err)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(after, original) {
		t.Error("historical resolution changed the locator")
	}
	if _, _, err := resolveOpaqueReviewRepositoryContext(ctx, handle); err != nil {
		t.Errorf("opaque resolution = %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, err := ResolveHistoricalReviewRepositoryContextBinding(cancelled, handle); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled = %v", err)
	}

	// Exactly the size bound is accepted (trailing white space is allowed).
	padded := append(bytes.TrimSuffix(original, []byte("\n")), bytes.Repeat([]byte(" "), reviewRepositoryLocatorMaxBytes-len(original)+1)...)
	if len(padded) != reviewRepositoryLocatorMaxBytes {
		t.Fatalf("padded length = %d", len(padded))
	}
	contractT12WriteLocator(t, path, padded)
	if _, _, err := ResolveHistoricalReviewRepositoryContextBinding(ctx, handle); err != nil {
		t.Errorf("payload at the bound = %v", err)
	}

	targeted := record
	targeted.TargetedValidation = &reviewTargetedValidationContext{RequestHash: hash("4"), CorrectionCandidateTree: strings.Repeat("a", 40)}
	contractT12WriteLocator(t, path, []byte(contractT12JSON(t, targeted)))
	if _, _, err := ResolveHistoricalReviewRepositoryContextBinding(ctx, handle); err != nil {
		t.Errorf("valid targeted validation = %v", err)
	}

	encode := func(mutate func(*reviewRepositoryContextFile)) []byte {
		candidate := record
		mutate(&candidate)
		return []byte(contractT12JSON(t, candidate))
	}
	locatorDir := filepath.Dir(path)
	contextsDir := filepath.Dir(locatorDir)
	storageRoot := filepath.Dir(contextsDir)
	for _, tt := range []struct {
		name    string
		setup   func(t *testing.T)
		want    string
		wantErr error
	}{
		{name: "missing locator", setup: func(t *testing.T) { _ = os.Remove(path) }, wantErr: fs.ErrNotExist},
		{name: "missing storage root", setup: func(t *testing.T) {
			if err := os.Rename(storageRoot, storageRoot+".moved"); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Rename(storageRoot+".moved", storageRoot) })
		}, want: "review repository context storage root is unavailable"},
		{name: "storage root symlink", setup: func(t *testing.T) {
			if err := os.Rename(storageRoot, storageRoot+".real"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(storageRoot+".real", storageRoot); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Remove(storageRoot); _ = os.Rename(storageRoot+".real", storageRoot) })
		}, want: "review repository context storage root is unavailable"},
		{name: "group-readable contexts dir", setup: func(t *testing.T) {
			if err := os.Chmod(contextsDir, 0o750); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(contextsDir, 0o700) })
		}, want: "review repository context directory is unsafe"},
		{name: "world-executable v1 dir", setup: func(t *testing.T) {
			if err := os.Chmod(locatorDir, 0o701); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(locatorDir, 0o700) })
		}, want: "review repository context directory is unsafe"},
		{name: "file mode 0644", setup: func(t *testing.T) {
			if err := os.Chmod(path, 0o644); err != nil {
				t.Fatal(err)
			}
		}, want: "review repository context is not a private regular file"},
		{name: "file mode 0400", setup: func(t *testing.T) {
			if err := os.Chmod(path, 0o400); err != nil {
				t.Fatal(err)
			}
		}, want: "review repository context is not a private regular file"},
		{name: "file symlink", setup: func(t *testing.T) {
			target := filepath.Join(home, "target.json")
			contractT12WriteLocator(t, target, original)
			_ = os.Remove(path)
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
		}, want: "review repository context is not a private regular file"},
		{name: "oversized", setup: func(t *testing.T) {
			contractT12WriteLocator(t, path, append(bytes.TrimSuffix(original, []byte("\n")), bytes.Repeat([]byte(" "), reviewRepositoryLocatorMaxBytes-len(original)+2)...))
		}, want: "review repository context is oversized"},
		{name: "unknown field", setup: func(t *testing.T) {
			contractT12WriteLocator(t, path, append(bytes.TrimSuffix(bytes.TrimSuffix(original, []byte("\n")), []byte("}")), []byte(`,"extra":1}`)...))
		}, want: `json: unknown field "extra"`},
		{name: "second value", setup: func(t *testing.T) { contractT12WriteLocator(t, path, append(original, []byte("{}")...)) }, wantErr: fs.ErrInvalid},
		{name: "schema v2", setup: func(t *testing.T) {
			contractT12WriteLocator(t, path, encode(func(r *reviewRepositoryContextFile) { r.Schema = reviewRepositoryContextV2Schema }))
		}, wantErr: fs.ErrInvalid},
		{name: "relative git dir", setup: func(t *testing.T) {
			contractT12WriteLocator(t, path, encode(func(r *reviewRepositoryContextFile) { r.GitDir = ".git" }))
		}, wantErr: fs.ErrInvalid},
		{name: "invalid targeted tree", setup: func(t *testing.T) {
			contractT12WriteLocator(t, path, encode(func(r *reviewRepositoryContextFile) {
				r.TargetedValidation = &reviewTargetedValidationContext{RequestHash: hash("4"), CorrectionCandidateTree: strings.Repeat("0", 40)}
			}))
		}, wantErr: fs.ErrInvalid},
		{name: "foreign handle field", setup: func(t *testing.T) {
			contractT12WriteLocator(t, path, encode(func(r *reviewRepositoryContextFile) { r.Handle = "rctx1_" + strings.Repeat("b", 64) }))
		}, want: "review repository context binding is invalid"},
		{name: "identity digest", setup: func(t *testing.T) {
			contractT12WriteLocator(t, path, encode(func(r *reviewRepositoryContextFile) { r.RepositoryIdentity = hash("3") }))
		}, want: "review repository context identity is invalid"},
		{name: "substituted lineage", setup: func(t *testing.T) {
			contractT12WriteLocator(t, path, encode(func(r *reviewRepositoryContextFile) { r.LineageID = "contract-t12-other" }))
		}, want: "review repository context identity is invalid"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			contractT12WriteLocator(t, path, original)
			// Registered first so it runs after the setup's own cleanup.
			t.Cleanup(func() {
				_ = os.Remove(path)
				contractT12WriteLocator(t, path, original)
			})
			tt.setup(t)
			root, resolved, err := ResolveHistoricalReviewRepositoryContextBinding(ctx, handle)
			if root != "" || resolved != (ReviewRepositoryContextBinding{}) || err == nil {
				t.Fatalf("resolved %q, %#v, %v", root, resolved, err)
			}
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			contractT12Same(t, "error", err.Error(), tt.want)
		})
	}

	// A record naming a subdirectory re-derives its own handle but no longer
	// names the live worktree root.
	sub := filepath.Join(repo, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	live, err := reviewRepositoryIdentity(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	moved := reviewRepositoryIdentityRecord{RepositoryRoot: sub, GitCommonDir: live.GitCommonDir, GitDir: live.GitDir}
	moved.RepositoryIdentity = reviewRepositoryIdentityHash(moved)
	subHandle, _, _ := contractT12V1LocatorFor(t, moved, binding)
	_, _, err = ResolveHistoricalReviewRepositoryContextBinding(ctx, subHandle)
	var identityErr *reviewRepositoryContextIdentityError
	contractT12Same(t, "subdirectory root", contractT12Err(err), "review repository context identity changed")
	if errors.As(err, &identityErr) {
		t.Error("subdirectory root used the typed identity error")
	}

	// Replacing .git in place under the same path still resolves: the stored
	// paths are compared with the live ones at the same moment.
	if err := os.Rename(filepath.Join(repo, ".git"), filepath.Join(repo, ".git-before")); err != nil {
		t.Fatal(err)
	}
	if err := runSnapshotGit(repo, "init"); err != nil {
		t.Fatal(err)
	}
	if root, _, err := ResolveHistoricalReviewRepositoryContextBinding(ctx, handle); root != repo || err != nil {
		t.Errorf("in-place .git replacement = %q, %v", root, err)
	}

	// A vanished repository keeps its cause behind the fixed message.
	if err := os.Rename(repo, repo+"-gone"); err != nil {
		t.Fatal(err)
	}
	_, _, err = ResolveHistoricalReviewRepositoryContextBinding(ctx, handle)
	contractT12Same(t, "vanished repository", contractT12Err(err), "review repository context identity changed")
	if !errors.As(err, &identityErr) || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("vanished repository chain = %#v", err)
	}
}

func TestContractT12PrivateLocatorHelpers(t *testing.T) {
	base := canonicalTempDir(t)
	private := filepath.Join(base, "a", "b")
	if err := os.MkdirAll(private, 0o700); err != nil {
		t.Fatal(err)
	}
	contractT12Same(t, "same", contractT12Err(validatePrivateLocatorDirectory(base, base)), "<nil>")
	contractT12Same(t, "private chain", contractT12Err(validatePrivateLocatorDirectory(base, private)), "<nil>")
	contractT12Same(t, "escape", contractT12Err(validatePrivateLocatorDirectory(private, base)), "review repository context directory escapes its private root")
	contractT12Same(t, "missing component", contractT12Err(validatePrivateLocatorDirectory(base, filepath.Join(base, "missing"))), "review repository context directory is unsafe")
	link := filepath.Join(canonicalTempDir(t), "link")
	if err := os.Symlink(base, link); err != nil {
		t.Fatal(err)
	}
	contractT12Same(t, "symlinked base", contractT12Err(validatePrivateLocatorDirectory(link, filepath.Join(link, "a"))), "review repository context private root is unsafe")
	if err := os.Chmod(base, 0o755); err != nil {
		t.Fatal(err)
	}
	contractT12Same(t, "base mode ignored", contractT12Err(validatePrivateLocatorDirectory(base, private)), "<nil>")
	if err := os.Chmod(filepath.Join(base, "a"), 0o710); err != nil {
		t.Fatal(err)
	}
	contractT12Same(t, "group bit", contractT12Err(validatePrivateLocatorDirectory(base, private)), "review repository context directory is unsafe")
	_ = os.Chmod(filepath.Join(base, "a"), 0o700)

	for mode, want := range map[fs.FileMode]bool{0o700: true, 0o500: true, 0o000: true, 0o710: false, 0o701: false, 0o755: false} {
		if got := privateLocatorDirectoryModeSafe(mode | fs.ModeDir); got != want {
			t.Errorf("directory mode %o = %v", mode, got)
		}
	}
	for mode, want := range map[fs.FileMode]bool{0o600: true, 0o400: false, 0o700: false, 0o640: false, 0o600 | fs.ModeSetuid: true} {
		if got := privateLocatorFileModeSafe(mode); got != want {
			t.Errorf("file mode %v = %v", mode, got)
		}
	}
	for _, tt := range []struct {
		base, candidate string
		within, strict  bool
	}{
		{"/a", "/a", true, false}, {"/a", "/a/b", true, true}, {"/a/", "/a/b/../c", true, true},
		{"/a", "/ab", false, false}, {"/a", "/", false, false}, {"/a/b", "/a", false, false},
		{"/a", "/a/..b", true, true}, {"/a", "a", false, false},
	} {
		if got := locatorPathWithin(tt.base, tt.candidate); got != tt.within {
			t.Errorf("within(%q, %q) = %v", tt.base, tt.candidate, got)
		}
		if got := locatorPathStrictlyWithin(tt.base, tt.candidate); got != tt.strict {
			t.Errorf("strictly within(%q, %q) = %v", tt.base, tt.candidate, got)
		}
	}

	if got, err := canonicalLocatorDirectory("  " + link + "\n"); got != base || err != nil {
		t.Errorf("canonical locator directory = %q, %v", got, err)
	}
	file := filepath.Join(base, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := canonicalLocatorDirectory(file)
	contractT12Same(t, "file directory", contractT12Err(err), "review repository identity path is not a directory")
	if _, err := canonicalLocatorDirectory(filepath.Join(base, "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing directory = %v", err)
	}
	if !sameLocatorDirectory(link, base) || sameLocatorDirectory(base, private) || sameLocatorDirectory(file, file) || sameLocatorDirectory(base, filepath.Join(base, "missing")) {
		t.Error("sameLocatorDirectory disagrees")
	}

	home := canonicalTempDir(t)
	_, err = ensureReviewRepositoryContextStorageRoot(home)
	contractT12Same(t, "storage root missing", contractT12Err(err), "review repository context storage root is unavailable")
	if err := os.WriteFile(filepath.Join(home, ".lsh"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = ensureReviewRepositoryContextStorageRoot(home)
	contractT12Same(t, "storage root file", contractT12Err(err), "review repository context storage root is unavailable")
	_ = os.Remove(filepath.Join(home, ".lsh"))
	if err := os.Mkdir(filepath.Join(home, ".lsh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if root, err := ensureReviewRepositoryContextStorageRoot(home); root != filepath.Join(home, ".lsh") || err != nil {
		t.Errorf("storage root = %q, %v", root, err)
	}
	t.Setenv("HOME", link)
	if got, err := reviewRepositoryContextHome(); got != base || err != nil {
		t.Errorf("home = %q, %v", got, err)
	}
	if file, err := openReviewRepositoryContext(file); err != nil {
		t.Errorf("open = %v", err)
	} else {
		_ = file.Close()
	}
}

func TestContractT12LeaseRules(t *testing.T) {
	requireSnapshotGit(t)
	ctx := t.Context()
	var nilLease *RepositoryIdentityLease
	if nilLease.Identity() != (RepositoryIdentity{}) || nilLease.StorageKey() != "" {
		t.Error("nil lease accessors are not empty")
	}
	contractT12Same(t, "nil validate", contractT12Err(nilLease.Validate(ctx)), "repository identity lease is not initialized")
	contractT12Same(t, "zero validate", contractT12Err((&RepositoryIdentityLease{}).Validate(ctx)), "repository identity lease is not initialized")
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := nilLease.Validate(cancelled); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled nil validate = %v", err)
	}
	if lease, err := OpenRepositoryIdentityLease(cancelled, canonicalTempDir(t)); lease != nil || !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled open = %v, %v", lease, err)
	}
	if lease, err := openRepositoryIdentityLeaseAtRoot(cancelled, canonicalTempDir(t)); lease != nil || !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled open at root = %v, %v", lease, err)
	}
	var commandErr *GitCommandError
	if _, err := OpenRepositoryIdentityLease(ctx, canonicalTempDir(t)); !errors.As(err, &commandErr) || commandErr.ExitCode != 128 {
		t.Errorf("open outside a repository = %v", err)
	}

	if repositoryIdentityChanged(nil) != ErrRepositoryIdentityChanged {
		t.Error("nil cause is not the sentinel")
	}
	cause := errors.New("x")
	changed := repositoryIdentityChanged(cause)
	contractT12Same(t, "changed text", changed.Error(), "repository identity changed: x")
	if !errors.Is(changed, ErrRepositoryIdentityChanged) || errors.Is(changed, cause) {
		t.Errorf("changed chain = %#v", changed)
	}

	repo := initSnapshotRepo(t)
	lease, err := OpenRepositoryIdentityLease(ctx, filepath.Join(repo, "."))
	if err != nil {
		t.Fatal(err)
	}
	identity := lease.Identity()
	gitDir := filepath.Join(repo, ".git")
	if identity.RepositoryRoot != repo || identity.GitCommonDir != gitDir || identity.GitDir != gitDir {
		t.Errorf("identity = %#v", identity)
	}
	contractT12Same(t, "ref", identity.RepositoryRef, "sha256:"+contractT12Hex(contractT12IdentityJSON(repo, gitDir, gitDir)))
	contractT12Same(t, "storage key", lease.StorageKey(), strings.TrimPrefix(identity.RepositoryRef, "sha256:"))
	if lease.commonControl != nil || lease.gitControl.hasPayload || lease.gitControl.path != gitDir {
		t.Errorf("plain repository controls = %#v, %#v", lease.gitControl, lease.commonControl)
	}
	if record := reviewRepositoryIdentityRecordFromLease(lease); record.RepositoryIdentity != identity.RepositoryRef || record.RepositoryRoot != repo {
		t.Errorf("record from lease = %#v", record)
	}
	if atRoot, err := reviewRepositoryIdentityAtRoot(ctx, repo); err != nil || atRoot.RepositoryIdentity != identity.RepositoryRef {
		t.Errorf("identity at root = %#v, %v", atRoot, err)
	}
	for name, mutate := range map[string]func(*RepositoryIdentityLease){
		"upper key":     func(l *RepositoryIdentityLease) { l.storageKey = strings.ToUpper(l.storageKey) },
		"short key":     func(l *RepositoryIdentityLease) { l.storageKey = l.storageKey[1:] },
		"relative root": func(l *RepositoryIdentityLease) { l.identity.RepositoryRoot = "repo" },
		"ref mismatch":  func(l *RepositoryIdentityLease) { l.identity.RepositoryRef = hash("f") },
	} {
		copied := *lease
		mutate(&copied)
		contractT12Same(t, "lease "+name, contractT12Err(copied.Validate(ctx)), "repository identity lease is not initialized")
	}

	if err := os.Rename(gitDir, gitDir+"-before"); err != nil {
		t.Fatal(err)
	}
	if err := runSnapshotGit(repo, "init"); err != nil {
		t.Fatal(err)
	}
	contractT12Same(t, "replaced git dir", contractT12Err(lease.Validate(ctx)), "repository identity changed: repository directory identity changed")
}

func TestContractT12LinkedWorktreeLease(t *testing.T) {
	ctx := t.Context()
	primary, linked := initRepositoryIdentityLeaseWorktree(t)
	canonicalLinked, err := filepath.EvalSymlinks(linked)
	if err != nil {
		t.Fatal(err)
	}
	lease, err := OpenRepositoryIdentityLease(ctx, linked)
	if err != nil {
		t.Fatal(err)
	}
	identity := lease.Identity()
	if identity.RepositoryRoot != canonicalLinked || identity.GitCommonDir != filepath.Join(primary, ".git") ||
		identity.GitDir != filepath.Join(primary, ".git", "worktrees", "linked") {
		t.Errorf("linked identity = %#v", identity)
	}
	if !lease.gitControl.hasPayload || !bytes.HasPrefix(lease.gitControl.payload, []byte("gitdir: ")) ||
		lease.commonControl == nil || lease.commonControl.path != filepath.Join(identity.GitDir, "commondir") {
		t.Errorf("linked controls = %#v, %#v", lease.gitControl, lease.commonControl)
	}
	directories, err := resolveReviewRepositoryDirectories(ctx, canonicalLinked)
	if err != nil || len(directories) != 3 || directories[0].path != canonicalLinked ||
		directories[1].path != identity.GitCommonDir || directories[2].path != identity.GitDir {
		t.Errorf("directories = %#v, %v", directories, err)
	}
	if directory, err := resolveReviewRepositoryDirectory(ctx, canonicalLinked, "--git-dir"); err != nil || directory.path != identity.GitDir {
		t.Errorf("single directory = %#v, %v", directory, err)
	}
	if authority, root, err := reviewAuthorityRoot(ctx, linked); err != nil || root != canonicalLinked ||
		authority != filepath.Join(primary, ".git", "lsh", "review-transactions") {
		t.Errorf("linked authority root = %q, %q, %v", authority, root, err)
	}

	control := filepath.Join(canonicalLinked, ".git")
	if err := os.WriteFile(control, append(append([]byte(nil), lease.gitControl.payload...), '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	contractT12Same(t, "payload edit", contractT12Err(lease.Validate(ctx)), "repository identity changed: repository Git control entry payload changed")
}

func TestContractT12ControlCapture(t *testing.T) {
	dir := canonicalTempDir(t)
	regular := filepath.Join(dir, "regular")
	if err := os.WriteFile(regular, []byte("gitdir: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink("target/path", link); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	const unsupported = "repository Git control entry has an unsupported type"
	for _, tt := range []struct {
		name                 string
		path                 string
		allowDir, allowLink  bool
		want, payload        string
		payloadPresent, okay bool
	}{
		{name: "regular", path: regular, okay: true, payload: "gitdir: x\n", payloadPresent: true},
		{name: "directory allowed", path: dir, allowDir: true, okay: true},
		{name: "directory refused", path: dir, want: unsupported},
		{name: "symlink allowed", path: link, allowLink: true, okay: true, payload: "target/path", payloadPresent: true},
		{name: "symlink refused", path: link, allowDir: true, want: unsupported},
		{name: "fifo", path: fifo, allowDir: true, allowLink: true, want: unsupported},
	} {
		control, err := captureReviewRepositoryControl(tt.path, tt.allowDir, tt.allowLink)
		if !tt.okay {
			contractT12Same(t, tt.name, contractT12Err(err), tt.want)
			continue
		}
		if err != nil || control.path != tt.path || control.hasPayload != tt.payloadPresent || string(control.payload) != tt.payload {
			t.Errorf("%s: control = %#v, %v", tt.name, control, err)
		}
	}
	if _, err := captureReviewRepositoryControl(filepath.Join(dir, "missing"), true, true); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing control = %v", err)
	}
	if control, err := captureReviewRepositoryControl(regular+string(filepath.Separator)+".", true, true); err == nil {
		t.Errorf("control through a file = %#v", control)
	}

	bound := filepath.Join(dir, "bound")
	if err := os.WriteFile(bound, bytes.Repeat([]byte("x"), reviewRepositoryLocatorMaxBytes), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := captureReviewRepositoryControl(bound, false, false); err != nil {
		t.Errorf("control at the bound = %v", err)
	}
	if err := os.WriteFile(bound, bytes.Repeat([]byte("x"), reviewRepositoryLocatorMaxBytes+1), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := captureReviewRepositoryControl(bound, false, false)
	contractT12Same(t, "oversized control", contractT12Err(err), "repository Git control file is unreadable or oversized")

	control, err := captureReviewRepositoryControl(regular, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(regular, []byte("gitdir: y\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	contractT12Same(t, "payload changed", contractT12Err(validateReviewRepositoryControl(control)), "repository Git control entry payload changed")
	if err := os.Remove(regular); err != nil {
		t.Fatal(err)
	}
	contractT12Same(t, "removed", contractT12Err(validateReviewRepositoryControl(control)), "repository Git control entry identity changed")
	_, err = readReviewRepositoryControlPayload(dir, mustContractT12Lstat(t, dir))
	contractT12Same(t, "directory payload", contractT12Err(err), "repository Git control entry has no bounded payload")
}

func mustContractT12Lstat(t *testing.T, path string) fs.FileInfo {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestContractT12CommonDirectoryControl(t *testing.T) {
	base := canonicalTempDir(t)
	common := filepath.Join(base, "common")
	gitDir := filepath.Join(common, "worktrees", "w")
	other := filepath.Join(base, "other")
	for _, dir := range []string{gitDir, other} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	capture := func(path string) reviewRepositoryDirectoryIdentity {
		identity, err := captureReviewRepositoryDirectory(path)
		if err != nil {
			t.Fatal(err)
		}
		return identity
	}
	gitIdentity, commonIdentity := capture(gitDir), capture(common)
	if control, err := captureReviewGitCommonDirectoryControl(commonIdentity, commonIdentity); control != nil || err != nil {
		t.Errorf("same directory = %#v, %v", control, err)
	}
	const invalid = "Git common directory relationship is invalid"
	commondir := filepath.Join(gitDir, "commondir")
	_, err := captureReviewGitCommonDirectoryControl(gitIdentity, commonIdentity)
	contractT12Same(t, "missing commondir", contractT12Err(err), invalid)
	for payload, ok := range map[string]bool{
		"../..\n":         true,
		"../..":           true,
		common + "\r\n":   true,
		"../../\n":        true,
		"":                false,
		"\n":              false,
		"   \n":           false,
		"--../..\n":       false,
		"../..\n\n":       false,
		"../..\r\r\n":     false,
		"../../x\x00\n":   false,
		other + "\n":      false,
		"../../missing\n": false,
	} {
		if err := os.WriteFile(commondir, []byte(payload), 0o644); err != nil {
			t.Fatal(err)
		}
		control, err := captureReviewGitCommonDirectoryControl(gitIdentity, commonIdentity)
		if ok {
			if err != nil || control == nil || string(control.payload) != payload || control.path != commondir {
				t.Errorf("payload %q = %#v, %v", payload, control, err)
			}
			continue
		}
		contractT12Same(t, fmt.Sprintf("payload %q", payload), contractT12Err(err), invalid)
	}
	_, err = captureReviewRepositoryDirectory(commondir)
	contractT12Same(t, "file as directory", contractT12Err(err), "review repository identity path is not a directory")
}

func TestContractT12NoRepositoryClassification(t *testing.T) {
	for _, tt := range []struct {
		name            string
		err             error
		toplevel, probe bool
	}{
		{"toplevel 128", &GitCommandError{Args: []string{"rev-parse", "--show-toplevel"}, ExitCode: 128}, true, false},
		{"wrapped toplevel", fmt.Errorf("x: %w", &GitCommandError{Args: []string{"rev-parse", "--show-toplevel"}, ExitCode: 128}), true, false},
		{"probe 128", &GitCommandError{Args: []string{"rev-parse", "--is-inside-work-tree"}, ExitCode: 128}, false, true},
		{"exit 1", &GitCommandError{Args: []string{"rev-parse", "--show-toplevel"}, ExitCode: 1}, false, false},
		{"extra arg", &GitCommandError{Args: []string{"rev-parse", "--show-toplevel", "x"}, ExitCode: 128}, false, false},
		{"plain", errors.New("rev-parse --show-toplevel"), false, false},
		{"nil", nil, false, false},
	} {
		if got := ReviewRootResolutionReportsNoRepository(tt.err); got != tt.toplevel {
			t.Errorf("%s: toplevel = %v", tt.name, got)
		}
		if got := reviewIsolatedProbeReportsNoRepository(tt.err); got != tt.probe {
			t.Errorf("%s: probe = %v", tt.name, got)
		}
	}
	if !reviewGitCommandExited128(&GitCommandError{ExitCode: 128}) {
		t.Error("empty argument list did not match")
	}

	requireSnapshotGit(t)
	outside := canonicalTempDir(t)
	_, err := (SnapshotBuilder{Repo: outside}).ResolveRepositoryRoot(t.Context())
	if !ReviewRootResolutionReportsNoRepository(err) {
		t.Errorf("real no-repository error not classified: %v", err)
	}

	base := canonicalTempDir(t)
	child := filepath.Join(base, "a", "b")
	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}
	if present, err := reviewWorkspaceHasGitMetadata(child); present || err != nil {
		t.Errorf("no metadata = %v, %v", present, err)
	}
	if err := os.Symlink(filepath.Join(base, "missing"), filepath.Join(base, ".git")); err != nil {
		t.Fatal(err)
	}
	if present, err := reviewWorkspaceHasGitMetadata(child); !present || err != nil {
		t.Errorf("dangling parent .git = %v, %v", present, err)
	}
}

func TestContractT12PrepareReviewRepositoryRoot(t *testing.T) {
	requireSnapshotGit(t)
	ctx := t.Context()

	base := canonicalTempDir(t)
	workspace := filepath.Join(base, "a", "b")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "f.txt"), []byte("f\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	root, err := PrepareReviewRepositoryRoot(ctx, workspace)
	if err != nil || root != workspace {
		t.Fatalf("prepare = %q, %v", root, err)
	}
	entries, _ := os.ReadDir(workspace)
	if len(entries) != 2 || entries[0].Name() != ".git" || !entries[0].IsDir() {
		t.Errorf("workspace entries = %v", entries)
	}
	if _, err := os.Lstat(filepath.Join(base, "a", ".git")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("parent initialized: %v", err)
	}
	if head, err := os.ReadFile(filepath.Join(workspace, ".git", "HEAD")); err != nil || !bytes.HasPrefix(head, []byte("ref: refs/heads/")) {
		t.Errorf("HEAD = %q, %v", head, err)
	}
	if again, err := PrepareReviewRepositoryRoot(ctx, workspace); again != workspace || err != nil {
		t.Errorf("second prepare = %q, %v", again, err)
	}

	unusable := canonicalTempDir(t)
	if err := os.WriteFile(filepath.Join(unusable, ".git"), []byte("not a gitfile\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(unusable, "child")
	if err := os.Mkdir(child, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = PrepareReviewRepositoryRoot(ctx, child)
	var commandErr *GitCommandError
	if !errors.As(err, &commandErr) || commandErr.ExitCode != 128 || strings.Join(commandErr.Args, " ") != "rev-parse --show-toplevel" {
		t.Errorf("unusable parent metadata = %v", err)
	}
	if _, statErr := os.Lstat(filepath.Join(child, ".git")); !errors.Is(statErr, fs.ErrNotExist) {
		t.Errorf("child initialized under unusable metadata: %v", statErr)
	}

	missing := filepath.Join(canonicalTempDir(t), "missing")
	if _, err := PrepareReviewRepositoryRoot(ctx, missing); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing workspace = %v", err)
	}
	if _, err := os.Lstat(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing workspace created: %v", err)
	}

	cancelledDir := canonicalTempDir(t)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := PrepareReviewRepositoryRoot(cancelled, cancelledDir); err == nil {
		t.Error("cancelled prepare succeeded")
	}
	if entries, _ := os.ReadDir(cancelledDir); len(entries) != 0 {
		t.Errorf("cancelled prepare left %v", entries)
	}
}

func TestContractT12AuthorityRootAndLegacyStore(t *testing.T) {
	contractT12Same(t, "root in", reviewAuthorityRootIn("/c"), "/c/lsh/review-transactions")
	requireSnapshotGit(t)
	ctx := t.Context()
	repo := initSnapshotRepo(t)
	legacy := filepath.Join(repo, ".git", "gentle-ai")
	if err := os.MkdirAll(filepath.Join(legacy, "review-transactions"), 0o755); err != nil {
		t.Fatal(err)
	}
	authority, root, err := reviewAuthorityRoot(ctx, repo)
	if err != nil || root != repo || authority != filepath.Join(repo, ".git", "lsh", "review-transactions") {
		t.Errorf("authority root = %q, %q, %v", authority, root, err)
	}
	if _, err := os.Lstat(legacy); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("legacy store kept: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(repo, ".git", "lsh")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("authority root created storage: %v", err)
	}
	sub := filepath.Join(repo, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	_, _, err = reviewAuthorityRoot(ctx, sub)
	if !strings.HasPrefix(contractT12Err(err), "resolve authoritative review repository: snapshot repo "+sub+" is not the repository root ") {
		t.Errorf("subdirectory = %v", err)
	}
	_, _, err = reviewAuthorityRoot(ctx, canonicalTempDir(t))
	var commandErr *GitCommandError
	if !strings.HasPrefix(contractT12Err(err), "resolve authoritative review repository: ") || !errors.As(err, &commandErr) {
		t.Errorf("outside a repository = %v", err)
	}

	// A legacy symlink is removed without following it.
	common := canonicalTempDir(t)
	target := canonicalTempDir(t)
	if err := os.WriteFile(filepath.Join(target, "kept"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(common, "gentle-ai")); err != nil {
		t.Fatal(err)
	}
	removeLegacyReviewStore(common)
	if _, err := os.Lstat(filepath.Join(common, "gentle-ai")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("legacy symlink kept: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "kept")); err != nil {
		t.Errorf("legacy symlink target touched: %v", err)
	}

	stuck := filepath.Join(common, "gentle-ai", "review-transactions")
	if err := os.MkdirAll(stuck, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stuck, "state.json"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stuck, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(stuck, 0o755) })
	var warnings strings.Builder
	previous := legacyStoreWarnings
	legacyStoreWarnings = &warnings
	t.Cleanup(func() { legacyStoreWarnings = previous })
	removeLegacyReviewStore(common)
	text := warnings.String()
	prefix := fmt.Sprintf("lsh: could not remove the legacy gentle-ai review store %q (", filepath.Join(common, "gentle-ai"))
	if !strings.HasPrefix(text, prefix) || !strings.HasSuffix(text, "); delete it by hand\n") || strings.Count(text, "\n") != 1 {
		t.Errorf("warning = %q", text)
	}
}

func contractT12RecordSyncs(t *testing.T, fail error) *[]string {
	t.Helper()
	original := syncReviewDirectory
	var synced []string
	syncReviewDirectory = func(path string) error {
		synced = append(synced, path)
		return fail
	}
	t.Cleanup(func() { syncReviewDirectory = original })
	return &synced
}

func TestContractT12DirectorySync(t *testing.T) {
	for name, err := range map[string]error{
		"EINVAL":         syscall.EINVAL,
		"unsupported":    errors.ErrUnsupported,
		"wrapped EINVAL": &os.PathError{Op: "sync", Path: "/x", Err: syscall.EINVAL},
		"fmt wrapped":    fmt.Errorf("x: %w", errors.ErrUnsupported),
	} {
		contractT12RecordSyncs(t, err)
		if got := SyncReviewDirectory("/x"); got != nil {
			t.Errorf("%s tolerated = %v", name, got)
		}
	}
	other := errors.New("disk")
	contractT12RecordSyncs(t, other)
	if got := SyncReviewDirectory("/x"); got != other {
		t.Errorf("other error = %v", got)
	}
	syncErr := &directorySyncError{path: "/a/b.json", cause: other}
	contractT12Same(t, "sync error", syncErr.Error(), `sync parent directory for "/a/b.json": disk`)
	if !errors.Is(syncErr, other) {
		t.Error("sync error hides its cause")
	}
}

func TestContractT12RealDirectorySync(t *testing.T) {
	if err := syncReviewDirectory(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing directory sync = %v", err)
	}
	if err := SyncReviewDirectory(t.TempDir()); err != nil {
		t.Errorf("real directory sync = %v", err)
	}
}

func TestContractT12WriteAtomic(t *testing.T) {
	root := t.TempDir()
	synced := contractT12RecordSyncs(t, nil)
	path := filepath.Join(root, "a", "b", "f.json")
	if err := writeAtomic(path, []byte("one\n"), 0o604); err != nil {
		t.Fatal(err)
	}
	if want := []string{root, filepath.Join(root, "a"), filepath.Join(root, "a", "b")}; !reflect.DeepEqual(*synced, want) {
		t.Errorf("sync order = %v, want %v", *synced, want)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o604 {
		t.Errorf("mode = %v, %v", info, err)
	}
	for _, dir := range []string{filepath.Join(root, "a"), filepath.Join(root, "a", "b")} {
		if info, err := os.Stat(dir); err != nil || info.Mode().Perm()&^0o755 != 0 {
			t.Errorf("directory %s mode = %v, %v", dir, info, err)
		}
	}
	*synced = nil
	if err := writeAtomic(path, []byte("two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	replaced, _ := os.Stat(path)
	if payload, _ := os.ReadFile(path); string(payload) != "two\n" || replaced.Mode().Perm() != 0o600 || os.SameFile(info, replaced) {
		t.Errorf("replacement = %q, %v", payload, replaced.Mode())
	}
	if want := []string{filepath.Join(root, "a", "b")}; !reflect.DeepEqual(*synced, want) {
		t.Errorf("existing directory sync = %v", *synced)
	}

	// A failed final sync still leaves the new file published.
	failure := errors.New("disk sync failed")
	contractT12RecordSyncs(t, failure)
	err = writeAtomic(path, []byte("three\n"), 0o600)
	var syncErr *directorySyncError
	if !errors.As(err, &syncErr) || !errors.Is(err, failure) {
		t.Errorf("final sync failure = %v", err)
	}
	contractT12Same(t, "final sync text", contractT12Err(err), fmt.Sprintf("sync parent directory for %q: disk sync failed", path))
	if payload, _ := os.ReadFile(path); string(payload) != "three\n" {
		t.Errorf("published payload = %q", payload)
	}
	// A failed directory creation sync returns the raw error and stops before
	// the file is written; the created directory stays.
	fresh := filepath.Join(root, "c", "f.json")
	if err := writeAtomic(fresh, []byte("x"), 0o600); err != failure {
		t.Errorf("mkdir sync failure = %v", err)
	}
	if _, err := os.Stat(filepath.Dir(fresh)); err != nil {
		t.Errorf("created directory removed: %v", err)
	}
	if entries, _ := os.ReadDir(filepath.Dir(fresh)); len(entries) != 0 {
		t.Errorf("mkdir sync failure left %v", entries)
	}

	contractT12RecordSyncs(t, nil)
	blocked := filepath.Join(root, "dir")
	if err := os.MkdirAll(filepath.Join(blocked, "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeAtomic(blocked, []byte("x"), 0o600); err == nil {
		t.Error("write over a non-empty directory succeeded")
	}
	entries, _ := os.ReadDir(root)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".atomic-") {
			t.Errorf("temporary file left: %s", entry.Name())
		}
	}
}

func TestContractT12MkdirAllSync(t *testing.T) {
	root := t.TempDir()
	synced := contractT12RecordSyncs(t, nil)
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	err := mkdirAllSync(filepath.Join(file, "child"), 0o755)
	contractT12Same(t, "file component", contractT12Err(err), "mkdir "+file+": not a directory")
	if !errors.Is(err, syscall.ENOTDIR) {
		t.Errorf("file component = %#v", err)
	}
	target := filepath.Join(root, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	*synced = nil
	if err := mkdirAllSync(link, 0o755); err != nil || len(*synced) != 0 {
		t.Errorf("symlinked directory = %v, %v", err, *synced)
	}
	if err := mkdirAllSync(filepath.Join(link, "new")+string(filepath.Separator), 0o700); err != nil {
		t.Fatal(err)
	}
	if want := []string{link}; !reflect.DeepEqual(*synced, want) {
		t.Errorf("sync through link = %v", *synced)
	}
	if info, err := os.Stat(filepath.Join(target, "new")); err != nil || info.Mode().Perm()&^0o700 != 0 {
		t.Errorf("created mode = %v, %v", info, err)
	}
	if err := mkdirAllSync(string(filepath.Separator), 0o755); err != nil {
		t.Errorf("root = %v", err)
	}
}

func TestContractT12SnapshotEquality(t *testing.T) {
	base := Snapshot{
		Kind: TargetKind("k"), Projection: Projection("p"), GeneratedPathInterpretation: "g", BaseTree: "b", CandidateTree: "c",
		PathsDigest: "d", IntendedUntracked: []string{"u"}, IntendedUntrackedProof: "q", LedgerIDs: []string{"l"}, Paths: []string{"x"}, Identity: "i",
	}
	if !snapshotsEqual(base, base) || !SnapshotsEqualExact(base, base) {
		t.Fatal("snapshot is not equal to itself")
	}
	for name, mutate := range map[string]func(*Snapshot){
		"kind": func(s *Snapshot) { s.Kind = "" }, "projection": func(s *Snapshot) { s.Projection = "" },
		"interpretation": func(s *Snapshot) { s.GeneratedPathInterpretation = "" }, "base": func(s *Snapshot) { s.BaseTree = "" },
		"candidate": func(s *Snapshot) { s.CandidateTree = "" }, "digest": func(s *Snapshot) { s.PathsDigest = "" },
		"untracked": func(s *Snapshot) { s.IntendedUntracked = nil }, "proof": func(s *Snapshot) { s.IntendedUntrackedProof = "" },
		"ledger": func(s *Snapshot) { s.LedgerIDs = []string{"m"} }, "paths": func(s *Snapshot) { s.Paths = []string{"x", "y"} },
		"identity": func(s *Snapshot) { s.Identity = "" },
	} {
		changed := base
		mutate(&changed)
		if snapshotsEqual(base, changed) || SnapshotsEqualExact(base, changed) {
			t.Errorf("%s change not detected", name)
		}
	}
	unborn := base
	unborn.UnbornHead = true
	if !snapshotsEqual(base, unborn) || SnapshotsEqualExact(base, unborn) {
		t.Error("unborn head handling changed")
	}
	empty, nilSlices := Snapshot{IntendedUntracked: []string{}, LedgerIDs: []string{}, Paths: []string{}}, Snapshot{}
	if !snapshotsEqual(empty, nilSlices) || !SnapshotsEqualExact(empty, nilSlices) {
		t.Error("nil and empty slices differ")
	}
}

func TestContractT12PublishNoReplace(t *testing.T) {
	dir := t.TempDir()
	var calls []string
	original := renameNoReplace
	renameNoReplace = func(fromFD int, from string, toFD int, to string, flags uint32) error {
		calls = append(calls, fmt.Sprintf("%d %s %d %s %d", fromFD, from, toFD, to, flags))
		return original(fromFD, from, toFD, to, flags)
	}
	t.Cleanup(func() { renameNoReplace = original })
	source, destination := filepath.Join(dir, "s"), filepath.Join(dir, "d")
	if err := os.WriteFile(source, []byte("x"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := publishNoReplace(source, destination); err != nil {
		t.Fatal(err)
	}
	if want := []string{fmt.Sprintf("%d %s %d %s %d", unix.AT_FDCWD, source, unix.AT_FDCWD, destination, unix.RENAME_EXCL)}; !reflect.DeepEqual(calls, want) {
		t.Errorf("rename calls = %v, want %v", calls, want)
	}
	if err := os.WriteFile(source, []byte("y"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := publishNoReplace(source, destination); !errors.Is(err, os.ErrExist) {
		t.Errorf("existing destination = %v", err)
	}

	renameNoReplace = func(int, string, int, string, uint32) error { return unix.ENOTSUP }
	if err := publishNoReplace(filepath.Join(dir, "missing"), filepath.Join(dir, "never")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("fallback missing source = %v", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "never")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("fallback created a destination: %v", err)
	}
	if err := publishNoReplace(source, filepath.Join(dir, "no-dir", "d")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("fallback missing directory = %v", err)
	}
	if payload, err := os.ReadFile(source); err != nil || string(payload) != "y" {
		t.Errorf("fallback failure touched the source: %q, %v", payload, err)
	}
	if err := replaceFileAtomic(source, destination); err != nil {
		t.Errorf("replace = %v", err)
	}
	if payload, _ := os.ReadFile(destination); string(payload) != "y" {
		t.Errorf("replace payload = %q", payload)
	}
}

func TestContractT12RecordValidation(t *testing.T) {
	ctx := t.Context()
	binding := contractT12Binding()
	lines := 3
	state := func(phase State, mutate func(*CompactState)) CompactRecord {
		s := CompactState{LineageID: binding.LineageID, CapturePhaseRevision: binding.Revision, State: phase}
		s.InitialSnapshot.Identity = hash("8")
		s.CurrentSnapshot.Identity = hash("9")
		if mutate != nil {
			mutate(&s)
		}
		return CompactRecord{State: s}
	}
	const stale = "review repository context is stale or has no live matching authority"
	reviewing := ReviewRepositoryContextBinding{LineageID: binding.LineageID, TargetIdentity: hash("8"), Revision: binding.Revision}
	current := ReviewRepositoryContextBinding{LineageID: binding.LineageID, TargetIdentity: hash("9"), Revision: binding.Revision}
	for _, tt := range []struct {
		name    string
		binding ReviewRepositoryContextBinding
		record  CompactRecord
		want    string
	}{
		{"reviewing initial", reviewing, state(StateReviewing, nil), "<nil>"},
		{"reviewing current", current, state(StateReviewing, nil), stale},
		{"validating current", current, state(StateValidating, nil), "<nil>"},
		{"validating initial", reviewing, state(StateValidating, nil), stale},
		{"correction without forecast", current, state(StateCorrectionRequired, nil), "<nil>"},
		{"correction initial", reviewing, state(StateCorrectionRequired, nil), stale},
		{"escalated", current, state(StateEscalated, nil), stale},
		{"approved", current, state(StateApproved, nil), stale},
		{"lineage", current, state(StateValidating, func(s *CompactState) { s.LineageID = "other" }), stale},
		{"revision", current, state(StateValidating, func(s *CompactState) { s.CapturePhaseRevision = hash("7") }), stale},
	} {
		contractT12Same(t, tt.name, contractT12Err(validateReviewRepositoryContextRecord(ctx, t.TempDir(), tt.binding, tt.record)), tt.want)
	}
	err := validateReviewRepositoryContextRecord(ctx, t.TempDir(), current, state(StateCorrectionRequired, func(s *CompactState) { s.ProposedCorrectionLines = &lines }))
	var targeted *reviewRepositoryContextTargetedValidationError
	if !errors.As(err, &targeted) || errors.Unwrap(err) == nil {
		t.Errorf("targeted derivation failure = %#v", err)
	}
	contractT12Same(t, "targeted derivation text", contractT12Err(err), stale)

	open := state(StateCorrectionRequired, func(s *CompactState) { s.ProposedCorrectionLines = &lines })
	if !correctedInspectionAuthorityOpen(binding, open) {
		t.Error("open correction not recognized")
	}
	for name, record := range map[string]CompactRecord{
		"no forecast": state(StateCorrectionRequired, nil),
		"validating":  state(StateValidating, func(s *CompactState) { s.ProposedCorrectionLines = &lines }),
		"lineage":     state(StateCorrectionRequired, func(s *CompactState) { s.ProposedCorrectionLines = &lines; s.LineageID = "other" }),
		"revision":    state(StateCorrectionRequired, func(s *CompactState) { s.ProposedCorrectionLines = &lines; s.CapturePhaseRevision = hash("7") }),
		"attempted": state(StateCorrectionRequired, func(s *CompactState) {
			s.ProposedCorrectionLines = &lines
			s.CorrectionAttempts = []CompactCorrectionAttempt{{}}
		}),
		"recovered": state(StateCorrectionRequired, func(s *CompactState) {
			s.ProposedCorrectionLines = &lines
			s.Recovery = &CompactRecoveryProvenance{ConsumedCorrectionAttempts: 1}
		}),
	} {
		if correctedInspectionAuthorityOpen(binding, record) {
			t.Errorf("%s counted as open", name)
		}
	}
}
