package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	reviewschemasv3 "github.com/gentleman-programming/gentle-ai/v5/contracts/review-integration/v3/schemas"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// This file holds the schema set v3 test harness: the v3 compiler, the
// black-box oracle over the inherited v1/v2 documents, and the corpus check
// that pairs them. The oracle is the only code that reads inherited schema
// bytes, and it hands back verdicts, never text or error messages.

// sch1Verdict reports whether a compiled document accepts an instance.
type sch1Verdict func(instance any) bool

// sch1ContractRoot resolves contracts/review-integration from the package
// directory.
func sch1ContractRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "contracts", "review-integration"))
	if err != nil {
		t.Fatalf("resolve contract root: %v", err)
	}
	return root
}

// sch1ConformanceRoot is the directory that holds one corpus per v3 document.
func sch1ConformanceRoot(t *testing.T) string {
	t.Helper()
	return filepath.Join(sch1ContractRoot(t), "v3", "conformance")
}

// sch1SplitFragment separates "file.schema.json#/pointer" into the file and
// the fragment, which keeps its leading '#' when present.
func sch1SplitFragment(location string) (string, string) {
	if file, pointer, found := strings.Cut(location, "#"); found {
		return file, "#" + pointer
	}
	return location, ""
}

// sch1DecodeJSON decodes payload keeping number precision, as the validator
// expects.
func sch1DecodeJSON(t *testing.T, what string, payload []byte) any {
	t.Helper()
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("decode %s: %v", what, err)
	}
	return value
}

// sch1DocumentID returns the string $id of a decoded document.
func sch1DocumentID(document any) (string, bool) {
	object, ok := document.(map[string]any)
	if !ok {
		return "", false
	}
	id, ok := object["$id"].(string)
	return id, ok
}

// sch1CompileLegacy compiles one inherited document, optionally with a JSON
// pointer fragment, with every v1 and v2 sibling registered by its $id. It
// returns only a verdict function. Failures never print the inherited text or
// a validator message, so nothing of the old wording reaches the writer.
func sch1CompileLegacy(t *testing.T, version, file string) sch1Verdict {
	t.Helper()
	name, fragment := sch1SplitFragment(file)
	root := sch1ContractRoot(t)
	compiler := jsonschema.NewCompiler()
	compiler.UseRegexpEngine(reviewSchemaRegexpEngine)
	target := ""
	for _, v := range []string{"v1", "v2"} {
		paths, err := filepath.Glob(filepath.Join(root, v, "schemas", "*.schema.json"))
		if err != nil {
			t.Fatalf("list legacy %s documents: %v", v, err)
		}
		for _, path := range paths {
			payload, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read legacy %s/%s", v, filepath.Base(path))
			}
			document, err := jsonschema.UnmarshalJSON(bytes.NewReader(payload))
			if err != nil {
				t.Fatalf("decode legacy %s/%s", v, filepath.Base(path))
			}
			id, ok := sch1DocumentID(document)
			if !ok {
				t.Fatalf("legacy %s/%s has no string $id", v, filepath.Base(path))
			}
			if err := compiler.AddResource(id, document); err != nil {
				t.Fatalf("register legacy %s/%s", v, filepath.Base(path))
			}
			if v == version && filepath.Base(path) == name {
				target = id
			}
		}
	}
	if target == "" {
		t.Fatalf("legacy document %s/%s does not exist", version, name)
	}
	schema, err := compiler.Compile(target + fragment)
	if err != nil {
		t.Fatalf("legacy document %s/%s does not compile", version, file)
	}
	return func(instance any) bool { return schema.Validate(instance) == nil }
}

// sch1CompileV3 compiles one v3 document, optionally with a JSON pointer
// fragment, with every embedded v3 document registered by its $id. The v3
// patterns are plain RE2 and ECMA-262, so the default engine compiles them.
func sch1CompileV3(t *testing.T, file string) *jsonschema.Schema {
	t.Helper()
	compiler := jsonschema.NewCompiler()
	for _, name := range reviewschemasv3.Names() {
		text, _ := reviewschemasv3.Document(name)
		document := sch1DecodeJSON(t, "v3 "+name, []byte(text))
		id, ok := sch1DocumentID(document)
		if !ok {
			t.Fatalf("v3 %s has no string $id", name)
		}
		if err := compiler.AddResource(id, document); err != nil {
			t.Fatalf("register v3 %s: %v", name, err)
		}
	}
	schema, err := compiler.Compile(reviewschemasv3.IDBase + file)
	if err != nil {
		t.Fatalf("compile v3 %s: %v", file, err)
	}
	return schema
}

// sch1CorpusInstance is one conformance file with the verdict its folder
// demands.
type sch1CorpusInstance struct {
	name   string
	accept bool
	value  any
}

// sch1LoadCorpus reads <dir>/accept/*.json and <dir>/reject/*.json, sorted.
// dir is a v3 document name under the conformance root, or an absolute path.
// Both folders must hold at least one instance, so an empty corpus cannot
// pass by having nothing to check.
func sch1LoadCorpus(t *testing.T, dir string) []sch1CorpusInstance {
	t.Helper()
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(sch1ConformanceRoot(t), dir)
	}
	var corpus []sch1CorpusInstance
	for _, folder := range []string{"accept", "reject"} {
		paths, err := filepath.Glob(filepath.Join(dir, folder, "*.json"))
		if err != nil {
			t.Fatalf("list %s/%s: %v", dir, folder, err)
		}
		if len(paths) == 0 {
			t.Fatalf("corpus %s has no %s instances", dir, folder)
		}
		sort.Strings(paths)
		for _, path := range paths {
			payload, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read %s: %v", path, err)
			}
			name := folder + "/" + filepath.Base(path)
			corpus = append(corpus, sch1CorpusInstance{
				name:   name,
				accept: folder == "accept",
				value:  sch1DecodeJSON(t, name, payload),
			})
		}
	}
	return corpus
}

// sch1VerdictWord names a verdict in failure messages.
func sch1VerdictWord(accept bool) string {
	if accept {
		return "accepts"
	}
	return "rejects"
}

// sch1AssertEquivalent implements the equivalence oracle: for every corpus
// instance the live legacy document and the v3 document give the same
// verdict, and that verdict is the one the instance's folder demands.
func sch1AssertEquivalent(t *testing.T, legacyVersion, legacyFile, v3File, corpusDir string) {
	t.Helper()
	legacy := sch1CompileLegacy(t, legacyVersion, legacyFile)
	current := sch1CompileV3(t, v3File)
	for _, instance := range sch1LoadCorpus(t, corpusDir) {
		if got := legacy(instance.value); got != instance.accept {
			t.Errorf("%s: legacy %s/%s %s it; the folder expects the other verdict",
				instance.name, legacyVersion, legacyFile, sch1VerdictWord(got))
		}
		err := current.Validate(instance.value)
		if got := err == nil; got != instance.accept {
			t.Errorf("%s: v3 %s %s it; the folder expects the other verdict (validator: %v)",
				instance.name, v3File, sch1VerdictWord(got), err)
		}
	}
}
