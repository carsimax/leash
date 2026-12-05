package filemerge_test

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
)

// updateFilemergeGolden regenerates testdata/merge_matrix.golden from the
// implementation under test:
//
//	go test ./internal/components/filemerge -run TestMergeMatrixGolden -update-filemerge-golden
var updateFilemergeGolden = flag.Bool("update-filemerge-golden", false, "rewrite testdata/merge_matrix.golden from the current implementation")

const mergeMatrixGoldenPath = "testdata/merge_matrix.golden"

// matrixSamples is how often each case runs while the golden is generated.
// Some merges visit overlay keys in map order, so a case can have more than
// one legitimate outcome; the golden records every outcome seen and the
// comparison accepts any of them.
const matrixSamples = 400

type matrixCase struct {
	id     string
	inputs string
	run    func() string
}

type matrixDoc struct{ name, text string }

const (
	mdOpen  = "<!-- lsh:sdd -->"
	mdClose = "<!-- /lsh:sdd -->"
	bom     = "\xEF\xBB\xBF"
)

func markdownDocs() []matrixDoc {
	o, c := mdOpen, mdClose
	return []matrixDoc{
		{"empty", ""},
		{"newline-only", "\n"},
		{"whitespace-only", "   \n\n"},
		{"title", "# Title\n"},
		{"title-no-eol", "# Title"},
		{"title-two-eol", "# Title\n\n"},
		{"crlf-doc", "# Title\r\n\r\nuser\r\n"},
		{"bom-doc", bom + "# Title\n"},
		{"block-only", o + "\nold\n" + c + "\n"},
		{"block-only-no-eol", o + "\nold\n" + c},
		{"block-empty-body", o + "\n" + c + "\n"},
		{"block-surrounded", "before\n\n" + o + "\nold\n" + c + "\n\nafter\n"},
		{"block-at-end-no-eol", "before\n" + o + "\nold\n" + c},
		{"block-inline", "before " + o + "old" + c + " after\n"},
		{"block-crlf", "top\r\n" + o + "\r\nold\r\n" + c + "\r\nbottom\r\n"},
		{"block-blank-padding", "top\n\n\n" + o + "\nold\n" + c + "\n\n\nbottom\n"},
		{"block-indented", "  " + o + "\n  old\n  " + c + "\n"},
		{"duplicate-two", "a\n" + o + "\none\n" + c + "\nmid\n" + o + "\ntwo\n" + c + "\nz\n"},
		{"duplicate-three-adjacent", o + "\n1\n" + c + "\n" + o + "\n2\n" + c + "\n" + o + "\n3\n" + c + "\n"},
		{"duplicate-then-open-only", o + "\n1\n" + c + "\nmid\n" + o + "\ntail\n"},
		{"orphan-open", "a\n" + o + "\nb\n"},
		{"orphan-close", "a\n" + c + "\nb\n"},
		{"orphan-open-twice", o + "\na\n" + o + "\nb\n"},
		{"reversed", c + "\nmid\n" + o + "\n"},
		{"reversed-then-valid", c + "\nx\n" + o + "\nold\n" + c + "\n"},
		{"two-closers-then-valid", c + c + "\n" + o + "\nold\n" + c + "\n"},
		{"nested", o + "\nouter\n" + o + "\ninner\n" + c + "\nrest\n" + c + "\n"},
		{"other-section", "<!-- lsh:persona -->\np\n<!-- /lsh:persona -->\n"},
		{"between-other-sections", "<!-- lsh:persona -->\np\n<!-- /lsh:persona -->\n\n" + o + "\nold\n" + c + "\n\n<!-- lsh:engram -->\ne\n<!-- /lsh:engram -->\n"},
		{"overlapping-other-section", o + "\nold\n<!-- lsh:persona -->\np\n" + c + "\n<!-- /lsh:persona -->\n"},
		{"longer-id", "<!-- lsh:sdd-extra -->\nx\n<!-- /lsh:sdd-extra -->\n"},
		{"tight-spacing", "<!--lsh:sdd-->\nx\n<!--/lsh:sdd-->\n"},
		{"upper-case", "<!-- LSH:SDD -->\nx\n<!-- /LSH:SDD -->\n"},
		{"code-fence-open", "```\n" + o + "\n```\n"},
	}
}

func markdownCases() []matrixCase {
	contents := []matrixDoc{
		{"remove", ""},
		{"eol", "new body\n"},
		{"no-eol", "new body"},
		{"crlf", "l1\r\nl2\r\n"},
		{"holds-close-marker", "x\n" + mdClose + "\ny\n"},
	}
	var cases []matrixCase
	for _, doc := range markdownDocs() {
		for _, content := range contents {
			doc, content := doc, content
			cases = append(cases, matrixCase{
				id:     "markdown-inject/" + doc.name + "/" + content.name,
				inputs: fmt.Sprintf("existing: %q\nsection: %q\ncontent: %q\n", doc.text, "sdd", content.text),
				run: func() string {
					return fmt.Sprintf("out: %q\n", filemerge.InjectMarkdownSection(doc.text, "sdd", content.text))
				},
			})
		}
	}
	for _, extra := range []struct{ name, existing, id, content string }{
		{"empty-id-append", "doc\n", "", "body\n"},
		{"empty-id-replace", "<!-- lsh: -->\nold\n<!-- /lsh: -->\n", "", "body\n"},
		{"id-with-space", "doc\n", "a b", "body\n"},
		{"id-with-path", "<!-- lsh:x/y -->\nold\n<!-- /lsh:x/y -->\n", "x/y", "body\n"},
		{"id-prefix-of-existing", "<!-- lsh:sdd-extra -->\nx\n<!-- /lsh:sdd-extra -->\n", "sdd", ""},
	} {
		extra := extra
		cases = append(cases, matrixCase{
			id:     "markdown-inject-id/" + extra.name,
			inputs: fmt.Sprintf("existing: %q\nsection: %q\ncontent: %q\n", extra.existing, extra.id, extra.content),
			run: func() string {
				return fmt.Sprintf("out: %q\n", filemerge.InjectMarkdownSection(extra.existing, extra.id, extra.content))
			},
		})
	}

	extractDocs := []matrixDoc{
		{"empty", ""},
		{"no-markers", "plain\n"},
		{"pair", "<!-- section:full -->\nfull body\n<!-- /section:full -->\n"},
		{"pair-leading-space", "x<!-- section:full --> \t\r\n\n  body  \n<!-- /section:full -->y"},
		{"two-sections", "<!-- section:full -->\nF\n<!-- /section:full -->\n<!-- section:slim -->\nS\n<!-- /section:slim -->\n"},
		{"open-only", "<!-- section:full -->\nbody\n"},
		{"close-only", "body\n<!-- /section:full -->\n"},
		{"reversed", "<!-- /section:full -->\nbody\n<!-- section:full -->\n"},
		{"duplicate-pairs", "<!-- section:full -->\n1\n<!-- /section:full -->\n<!-- section:full -->\n2\n<!-- /section:full -->\n"},
		{"empty-body", "<!-- section:full --><!-- /section:full -->"},
		{"close-then-pair", "<!-- /section:full -->\n<!-- section:full -->\nb\n<!-- /section:full -->\n"},
	}
	for _, doc := range extractDocs {
		for _, name := range []string{"full", "slim", ""} {
			doc, name := doc, name
			label := name
			if label == "" {
				label = "empty-name"
			}
			cases = append(cases, matrixCase{
				id:     "markdown-extract/" + doc.name + "/" + label,
				inputs: fmt.Sprintf("content: %q\nname: %q\n", doc.text, name),
				run: func() string {
					return fmt.Sprintf("out: %q\n", filemerge.ExtractHTMLCommentSection(doc.text, name))
				},
			})
		}
	}
	return cases
}

func jsonBases() []matrixDoc {
	return []matrixDoc{
		{"empty", ""},
		{"whitespace", "  \n"},
		{"bom-only", bom},
		{"empty-object", "{}"},
		{"empty-object-eol", "{}\n"},
		{"empty-object-spread", "{\n}\n"},
		{"compact", `{"model":"x"}`},
		{"pretty", "{\n  \"model\": \"x\",\n  \"theme\": \"dark\"\n}\n"},
		{"pretty-unsorted", "{\n  \"zeta\": 1,\n  \"model\": \"x\",\n  \"alpha\": [1, 2]\n}\n"},
		{"comments-trailing-comma", "{\n  // user note\n  \"model\": \"x\", // trailing\n  /* block */\n  \"theme\": \"dark\",\n}\n"},
		{"tabs-nested", "{\n\t\"model\": \"x\",\n\t\"mcp\": {\n\t\t\"a\": {\"command\": \"old\", \"keep\": true}\n\t}\n}\n"},
		{"crlf", "{\r\n  \"model\": \"x\",\r\n  \"mcp\": {\r\n    \"a\": {\"command\": \"old\"}\r\n  }\r\n}\r\n"},
		{"bom-pretty", bom + "{\n  \"model\": \"x\"\n}\n"},
		{"permission-rules", `{"permission":{"*":"allow","bash":{"rm *":"deny","*":"ask"},"edit":"deny","webfetch":"ask"},"zeta":1,"alpha":2}`},
		{"permission-rules-no-catch-all", "{\n  \"permission\": {\n    \"write\": \"ask\",\n    \"bash\": {\n      \"sudo *\": \"deny\"\n    }\n  }\n}\n"},
		{"permission-scalar-ask", "{\n  \"permission\": \"ask\"\n}\n"},
		{"permission-scalar-deny", "{\n  \"permission\": \"deny\",\n  \"model\": \"x\"\n}\n"},
		{"comment-inside-mcp", "{\n  \"mcp\": {\n    // keep me\n    \"a\": {\"command\": \"old\"}\n  }\n}\n"},
		{"comment-after-last-value", "{\n  \"model\": \"x\" // last\n}"},
		{"block-comment-before-close", "{\n  \"model\": \"x\" /* end */\n}\n"},
		{"numbers", `{"n":1.0,"big":12345678901234567890,"exp":1e3,"mcp":{"a":{"command":"old","args":[1,2.50]}}}`},
		{"key-lookalikes", "{\n  // \"mcp\": fake\n  \"note\": \"\\\"mcp\\\": {\",\n  \"list\": [\"mcp\", {\"mcp\": 1}]\n}\n"},
		{"html-characters", `{"a<b":"<&>","model":"x"}`},
		{"unicode", "{\n  \"mod\u00e8l\": \"\u00f1\",\n  \"model\": \"\\u00e9\"\n}\n"},
		{"escaped-key", `{"mod\u0065l":"x"}`},
		{"duplicate-key", `{"model":"a","model":"b"}`},
		{"duplicate-nested-key", `{"mcp":{"a":1,"a":2},"model":"x"}`},
		{"not-json", "not json"},
		{"truncated", `{"model":`},
		{"array-root", `[1,2]`},
		{"null-root", `null`},
		{"trailing-garbage", `{"model":"x"} trailing`},
		{"several-trailing-newlines", "{\n  \"model\": \"x\"\n}\n\n\n"},
	}
}

func renderBytes(label string, value []byte) string {
	if value == nil {
		return label + ": <nil>\n"
	}
	return fmt.Sprintf("%s: %q\n", label, value)
}

func renderErr(err error) string {
	if err == nil {
		return "err: <nil>\n"
	}
	return fmt.Sprintf("err: %q\n", err.Error())
}

func mergeCases() []matrixCase {
	overlays := []matrixDoc{
		{"scalar", `{"model":"y"}`},
		{"nested", `{"mcp":{"a":{"command":"new"}}}`},
		{"replace-sentinel", `{"mcp":{"a":{"__replace__":{"type":"local"}}}}`},
		{"permission-rules", `{"permission":{"bash":{"git *":"allow","*":"allow"},"edit":"allow","read":"allow"}}`},
		{"permission-scalar", `{"permission":"allow"}`},
		{"two-keys", `{"model":"y","mcp":{"b":{"command":"c"}}}`},
		{"array-and-number", `{"alpha":[3],"n":2.00}`},
		{"html-key", `{"a<b":1}`},
	}
	failing := []matrixDoc{
		{"empty-object", `{}`},
		{"empty", ``},
		{"not-json", `not json`},
		{"array", `[1]`},
		{"jsonc", "{\n  // c\n  \"model\": \"y\",\n}"},
		{"duplicate", `{"model":"y","model":"z"}`},
	}
	merges := []struct {
		name string
		fn   func(base, overlay []byte) ([]byte, error)
	}{
		{"json-merge", filemerge.MergeJSONObjects},
		{"jsonc-merge", filemerge.MergeJSONCObjects},
	}
	var cases []matrixCase
	for _, merge := range merges {
		add := func(base, overlay matrixDoc) {
			fn := merge.fn
			cases = append(cases, matrixCase{
				id:     merge.name + "/" + base.name + "/" + overlay.name,
				inputs: fmt.Sprintf("base: %q\noverlay: %q\n", base.text, overlay.text),
				run: func() string {
					out, err := fn([]byte(base.text), []byte(overlay.text))
					return renderBytes("out", out) + renderErr(err)
				},
			})
		}
		for _, base := range jsonBases() {
			for _, overlay := range overlays {
				add(base, overlay)
			}
		}
		for _, base := range jsonBases() {
			switch base.name {
			case "empty", "pretty", "comments-trailing-comma", "bom-pretty", "not-json":
				for _, overlay := range failing {
					add(base, overlay)
				}
			}
		}
	}

	defaults := []matrixDoc{
		{"scalar", `{"model":"default"}`},
		{"nested", `{"mcp":{"a":{"command":"default","extra":1}}}`},
		{"permission-rules", `{"permission":{"*":"ask","bash":{"rm *":"ask","ls *":"allow"},"read":"allow"}}`},
		{"empty-object", `{}`},
		{"not-json", `not json`},
	}
	for _, path := range []string{"settings.json", "settings.jsonc"} {
		for _, base := range jsonBases() {
			for _, def := range defaults {
				path, base, def := path, base, def
				cases = append(cases, matrixCase{
					id:     "json-defaults/" + path + "/" + base.name + "/" + def.name,
					inputs: fmt.Sprintf("path: %q\nbase: %q\ndefaults: %q\n", path, base.text, def.text),
					run: func() string {
						out, err := filemerge.MergeJSONDefaultsForPath(path, []byte(base.text), []byte(def.text))
						return renderBytes("out", out) + renderErr(err)
					},
				})
			}
		}
	}
	return cases
}

func inspectionCases() []matrixCase {
	var cases []matrixCase
	for _, base := range jsonBases() {
		base := base
		cases = append(cases,
			matrixCase{
				id:     "json-decode/" + base.name,
				inputs: fmt.Sprintf("raw: %q\n", base.text),
				run: func() string {
					strict, strictErr := filemerge.DecodeStrictJSONObject([]byte(base.text))
					lenient, lenientErr := filemerge.UnmarshalJSONObject([]byte(base.text))
					return fmt.Sprintf("strict: %s\nstrict-", renderValue(strict)) + renderErr(strictErr) +
						fmt.Sprintf("lenient: %s\nlenient-", renderValue(lenient)) + renderErr(lenientErr) +
						"duplicates-" + renderErr(filemerge.RejectDuplicateJSONKeys([]byte(base.text)))
				},
			},
			matrixCase{
				id:     "json-marshal/" + base.name,
				inputs: fmt.Sprintf("base: %q\nvalue: %s\n", base.text, renderValue(marshalValue())),
				run: func() string {
					out, err := filemerge.MarshalJSONPreservingPermissions([]byte(base.text), marshalValue())
					return renderBytes("out", out) + renderErr(err)
				},
			},
		)
		for _, key := range []string{"model", "mcp", "permission", "note"} {
			key := key
			cases = append(cases, matrixCase{
				id:     "jsonc-value-has-comments/" + base.name + "/" + key,
				inputs: fmt.Sprintf("raw: %q\nkey: %q\n", base.text, key),
				run: func() string {
					return fmt.Sprintf("out: %v\n", filemerge.JSONCTopLevelValueHasComments([]byte(base.text), key))
				},
			})
		}
	}
	for _, value := range []struct {
		name  string
		value any
	}{
		{"nil", nil},
		{"string", "a<b"},
		{"array", []any{map[string]any{"b": 1, "a": 2}, "x"}},
		{"empty-object", map[string]any{}},
		{"typed-map", map[string]string{"b": "1", "a": "2"}},
	} {
		value := value
		cases = append(cases, matrixCase{
			id:     "json-marshal-value/" + value.name,
			inputs: fmt.Sprintf("base: %q\nvalue: %#v\n", "", value.value),
			run: func() string {
				out, err := filemerge.MarshalJSONPreservingPermissions(nil, value.value)
				return renderBytes("out", out) + renderErr(err)
			},
		})
	}
	return cases
}

// marshalValue is a fixed document encoded against every base: it shares some
// keys with the permission bases and adds others, so both the "existing order"
// and the "new rule" placement rules show up.
func marshalValue() map[string]any {
	return map[string]any{
		"zeta":  1,
		"alpha": []any{"x", map[string]any{"k": "<v>"}},
		"model": "m",
		"permission": map[string]any{
			"webfetch": "ask",
			"new":      "allow",
			"*":        "allow",
			"edit":     "deny",
			"bash":     map[string]any{"added *": "ask", "*": "ask", "rm *": "deny"},
			"another":  map[string]any{"z": 1, "a": 2},
		},
	}
}

// renderValue prints a decoded JSON value with sorted keys and its Go number
// type, so json.Number is told apart from float64.
func renderValue(value any) string {
	switch typed := value.(type) {
	case nil:
		return "null"
	case map[string]any:
		if typed == nil {
			return "nil-map"
		}
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, key := range keys {
			parts = append(parts, fmt.Sprintf("%q:%s", key, renderValue(typed[key])))
		}
		return "{" + strings.Join(parts, ",") + "}"
	case []any:
		parts := make([]string, 0, len(typed))
		for _, item := range typed {
			parts = append(parts, renderValue(item))
		}
		return "[" + strings.Join(parts, ",") + "]"
	case string:
		return fmt.Sprintf("%q", typed)
	default:
		return fmt.Sprintf("%T(%v)", typed, typed)
	}
}

func removeCases() []matrixCase {
	docs := []matrixDoc{
		{"compact", `{"hooks":{"a":1,"b":2,"c":3},"x":1}`},
		{"pretty", "{\n  \"hooks\": {\n    \"a\": 1,\n    \"b\": 2,\n    \"c\": 3\n  },\n  \"x\": 1\n}\n"},
		{"pretty-hooks-last", "{\n  \"x\": 1,\n  \"hooks\": {\n    \"a\": 1,\n    \"b\": 2,\n    \"c\": 3\n  }\n}\n"},
		{"hooks-only", "{\n  \"hooks\": {\n    \"a\": 1,\n    \"b\": 2,\n    \"c\": 3\n  }\n}\n"},
		{"trailing-commas", "{\n  \"hooks\": {\n    \"a\": 1,\n    \"b\": 2,\n    \"c\": 3,\n  },\n  \"x\": 1,\n}\n"},
		{"same-line-comment-on-b", "{\n  \"hooks\": {\n    \"a\": 1,\n    \"b\": 2, // note\n    \"c\": 3\n  }\n}\n"},
		{"comment-above-b", "{\n  \"hooks\": {\n    \"a\": 1,\n    // note\n    \"b\": 2,\n    \"c\": 3\n  }\n}\n"},
		{"comment-before-close", "{\n  \"hooks\": {\n    \"a\": 1,\n    \"b\": 2,\n    \"c\": 3\n    // closing note\n  }\n}\n"},
		{"comment-after-c-same-line", "{\n  \"hooks\": {\n    \"a\": 1,\n    \"b\": 2,\n    \"c\": 3 // note\n  }\n}\n"},
		{"block-comment-after-comma", `{"hooks":{"a":1, /* c */ "b":2,"c":3}}`},
		{"comment-inside-a", "{\n  \"hooks\": {\n    \"a\": {\n      // inner\n      \"k\": 1\n    },\n    \"b\": 2,\n    \"c\": 3\n  }\n}\n"},
		{"structured-values", "{\n  \"hooks\": {\n    \"a\": {\"k\": [1, {\"z\": \"}\"}]},\n    \"b\": [\"x,y\", \"]\"],\n    \"c\": \"s // not a comment\"\n  },\n  \"x\": 1\n}\n"},
		{"single-member", "{\n  \"hooks\": {\n    \"a\": 1\n  },\n  \"x\": 1\n}\n"},
		{"single-member-compact", `{"hooks":{"a":1},"x":1}`},
		{"single-member-hooks-only", `{"hooks":{"a":1}}`},
		{"empty-hooks", `{"hooks":{},"x":1}`},
		{"escaped-member", `{"hooks":{"\u0061":1,"b":2,"c":3}}`},
		{"escaped-path", `{"h\u006foks":{"a":1,"b":2,"c":3}}`},
		{"crlf", "{\r\n  \"hooks\": {\r\n    \"a\": 1,\r\n    \"b\": 2,\r\n    \"c\": 3\r\n  },\r\n  \"x\": 1\r\n}\r\n"},
		{"tabs", "{\n\t\"hooks\": {\n\t\t\"a\": 1,\n\t\t\"b\": 2,\n\t\t\"c\": 3\n\t}\n}\n"},
		{"bom", bom + "{\n  \"hooks\": {\n    \"a\": 1,\n    \"b\": 2\n  }\n}\n"},
		{"one-line-spaced", `{ "hooks": { "a": 1, "b": 2, "c": 3 }, "x": 1 }`},
		{"hooks-comment-attached", "{\n  // about hooks\n  \"hooks\": {\n    \"a\": 1\n  },\n  \"x\": 1\n}\n"},
		{"duplicate-key", `{"hooks":{"a":1,"a":2}}`},
		{"not-json", `not json`},
		{"array-root", `[{"hooks":{"a":1}}]`},
		{"hooks-is-array", `{"hooks":[1]}`},
		{"no-hooks", `{"x":1}`},
		{"empty", ``},
	}
	requests := []struct {
		name      string
		path      []string
		names     []string
		dropEmpty bool
	}{
		{"a", []string{"hooks"}, []string{"a"}, false},
		{"b", []string{"hooks"}, []string{"b"}, false},
		{"c", []string{"hooks"}, []string{"c"}, false},
		{"a-drop", []string{"hooks"}, []string{"a"}, true},
		{"all", []string{"hooks"}, []string{"a", "b", "c"}, false},
		{"all-reversed-drop", []string{"hooks"}, []string{"c", "b", "a"}, true},
		{"missing-drop", []string{"hooks"}, []string{"zz"}, true},
	}
	var cases []matrixCase
	add := func(group, docName, text, reqName string, path, names []string, dropEmpty bool) {
		cases = append(cases, matrixCase{
			id:     group + "/" + docName + "/" + reqName,
			inputs: fmt.Sprintf("raw: %q\npath: %q\nnames: %q\ndropEmpty: %v\n", text, path, names, dropEmpty),
			run: func() string {
				out, kept, err := filemerge.RemoveJSONCMembers([]byte(text), path, names, dropEmpty)
				return renderBytes("out", out) + fmt.Sprintf("kept: %q\n", kept) + renderErr(err)
			},
		})
	}
	for _, doc := range docs {
		for _, request := range requests {
			add("jsonc-remove", doc.name, doc.text, request.name, request.path, request.names, request.dropEmpty)
		}
	}
	nested := "{\n  \"outer\": {\n    \"hooks\": {\n      \"a\": 1,\n      \"b\": 2\n    },\n    \"y\": 2\n  },\n  \"hooks\": {\n    \"a\": 9\n  }\n}\n"
	add("jsonc-remove-path", "nested", nested, "two-levels", []string{"outer", "hooks"}, []string{"a"}, false)
	add("jsonc-remove-path", "nested", nested, "two-levels-all-drop", []string{"outer", "hooks"}, []string{"a", "b"}, true)
	add("jsonc-remove-path", "nested", nested, "root-level-drop", []string{"hooks"}, []string{"a"}, true)
	add("jsonc-remove-path", "nested", nested, "missing-middle", []string{"nope", "hooks"}, []string{"a"}, true)
	add("jsonc-remove-path", "nested", nested, "scalar-middle", []string{"outer", "y", "hooks"}, []string{"a"}, true)
	add("jsonc-remove-path", "nested", nested, "empty-path", nil, []string{"a"}, true)
	add("jsonc-remove-path", "nested", nested, "empty-names", []string{"hooks"}, nil, true)
	add("jsonc-remove-path", "nested", nested, "repeated-name", []string{"hooks"}, []string{"a", "a"}, false)
	return cases
}

func allMatrixCases() []matrixCase {
	var cases []matrixCase
	cases = append(cases, markdownCases()...)
	cases = append(cases, mergeCases()...)
	cases = append(cases, inspectionCases()...)
	cases = append(cases, removeCases()...)
	return cases
}

type goldenBlock struct {
	inputs   string
	outcomes []string
}

const (
	goldenCaseMarker    = "### "
	goldenOutcomeMarker = "--- outcome\n"
)

func parseMergeGolden(t *testing.T, data string) map[string]goldenBlock {
	t.Helper()
	blocks := map[string]goldenBlock{}
	for _, chunk := range strings.Split("\n"+data, "\n"+goldenCaseMarker)[1:] {
		id, rest, ok := strings.Cut(chunk, "\n")
		if !ok {
			t.Fatalf("golden case %q has no body", id)
		}
		if !strings.HasSuffix(rest, "\n") {
			rest += "\n"
		}
		parts := strings.Split(rest, goldenOutcomeMarker)
		if len(parts) < 2 {
			t.Fatalf("golden case %q records no outcome", id)
		}
		if _, duplicate := blocks[id]; duplicate {
			t.Fatalf("golden case %q appears twice", id)
		}
		blocks[id] = goldenBlock{inputs: parts[0], outcomes: parts[1:]}
	}
	return blocks
}

// TestMergeMatrixGolden is a differential test: every merge format the package
// supports is run over a corpus of existing documents crossed with managed
// content and marker edge cases, and the exact output bytes or error text are
// compared with testdata/merge_matrix.golden.
func TestMergeMatrixGolden(t *testing.T) {
	cases := allMatrixCases()

	if *updateFilemergeGolden {
		var b strings.Builder
		b.WriteString("# Generated by: go test ./internal/components/filemerge -run TestMergeMatrixGolden -update-filemerge-golden\n")
		b.WriteString("# Every value is a Go-quoted string holding exact bytes. A case with several\n")
		b.WriteString("# outcome blocks is order-dependent today; any listed outcome is accepted.\n")
		for _, c := range cases {
			seen := map[string]bool{}
			for i := 0; i < matrixSamples; i++ {
				seen[c.run()] = true
			}
			outcomes := make([]string, 0, len(seen))
			for outcome := range seen {
				outcomes = append(outcomes, outcome)
			}
			sort.Strings(outcomes)
			b.WriteString(goldenCaseMarker + c.id + "\n" + c.inputs)
			for _, outcome := range outcomes {
				b.WriteString(goldenOutcomeMarker + outcome)
			}
		}
		if err := os.MkdirAll(filepath.Dir(mergeMatrixGoldenPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(mergeMatrixGoldenPath, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %d cases to %s", len(cases), mergeMatrixGoldenPath)
		return
	}

	data, err := os.ReadFile(mergeMatrixGoldenPath)
	if err != nil {
		t.Fatalf("read golden (regenerate with -update-filemerge-golden): %v", err)
	}
	golden := parseMergeGolden(t, string(data))
	if len(golden) != len(cases) {
		t.Errorf("golden holds %d cases, corpus has %d; regenerate with -update-filemerge-golden", len(golden), len(cases))
	}
	perFormat := map[string]int{}
	for _, c := range cases {
		format, _, _ := strings.Cut(c.id, "/")
		perFormat[format]++
		block, ok := golden[c.id]
		if !ok {
			t.Errorf("%s: missing from golden", c.id)
			continue
		}
		if block.inputs != c.inputs {
			t.Errorf("%s: inputs changed\n got: %s\nwant: %s", c.id, c.inputs, block.inputs)
			continue
		}
		got := c.run()
		matched := false
		for _, outcome := range block.outcomes {
			if outcome == got {
				matched = true
				break
			}
		}
		if !matched {
			t.Errorf("%s\n%s got:\n%swant one of:\n%s", c.id, c.inputs, got, strings.Join(block.outcomes, "or:\n"))
		}
	}
	for _, format := range []string{"markdown-inject", "json-merge", "jsonc-merge", "json-defaults", "jsonc-remove"} {
		if perFormat[format] < 60 {
			t.Errorf("format %s has %d cases, want at least 60", format, perFormat[format])
		}
	}
}

// TestMergeMatrixInputsAreNotMutated checks that no merge writes into the
// byte slices it is given.
func TestMergeMatrixInputsAreNotMutated(t *testing.T) {
	for _, base := range jsonBases() {
		overlay := `{"model":"y","mcp":{"a":{"command":"new"}}}`
		baseBytes, overlayBytes := []byte(base.text), []byte(overlay)
		_, _ = filemerge.MergeJSONObjects(baseBytes, overlayBytes)
		_, _ = filemerge.MergeJSONCObjects(baseBytes, overlayBytes)
		_, _ = filemerge.MergeJSONDefaultsForPath("s.jsonc", baseBytes, overlayBytes)
		_, _, _ = filemerge.RemoveJSONCMembers(baseBytes, []string{"mcp"}, []string{"a"}, true)
		_ = filemerge.RejectDuplicateJSONKeys(baseBytes)
		_, _ = filemerge.MarshalJSONPreservingPermissions(baseBytes, map[string]any{"a": 1})
		if string(baseBytes) != base.text || string(overlayBytes) != overlay {
			t.Errorf("%s: inputs were mutated", base.name)
		}
	}
}

// TestMergeJSONObjectsForPathSelectsByExtension pins the dispatch rule: only a
// path ending in ".jsonc" takes the comment-preserving merge.
func TestMergeJSONObjectsForPathSelectsByExtension(t *testing.T) {
	base := []byte("{\n  // note\n  \"model\": \"x\"\n}\n")
	overlay := []byte(`{"model":"y"}`)
	strict, err := filemerge.MergeJSONObjects(base, overlay)
	if err != nil {
		t.Fatal(err)
	}
	preserving, err := filemerge.MergeJSONCObjects(base, overlay)
	if err != nil {
		t.Fatal(err)
	}
	if string(strict) == string(preserving) {
		t.Fatal("fixture does not tell the two merges apart")
	}
	for path, want := range map[string][]byte{
		"settings.jsonc":       preserving,
		"/a/b/.jsonc":          preserving,
		"settings.json":        strict,
		"settings.JSONC":       strict,
		"settings.jsonc.bak":   strict,
		"":                     strict,
		"dir.jsonc/settings":   strict,
		"settings.jsonc ":      strict,
		"relative/opencode.md": strict,
	} {
		got, err := filemerge.MergeJSONObjectsForPath(path, base, overlay)
		if err != nil {
			t.Errorf("%q: %v", path, err)
			continue
		}
		if string(got) != string(want) {
			t.Errorf("%q: got %q, want %q", path, got, want)
		}
	}
}

// TestInjectMarkdownSectionConvergence checks that a second injection of the
// same content changes nothing for every corpus document, except the two
// removal shapes that are known to leave a lone marker behind on the first
// pass; those converge on the second pass.
func TestInjectMarkdownSectionConvergence(t *testing.T) {
	leavesLoneMarker := map[string]bool{"duplicate-then-open-only": true, "nested": true}
	for _, doc := range markdownDocs() {
		for _, content := range []string{"", "new body\n", "new body", "l1\r\nl2\r\n"} {
			once := filemerge.InjectMarkdownSection(doc.text, "sdd", content)
			twice := filemerge.InjectMarkdownSection(once, "sdd", content)
			thrice := filemerge.InjectMarkdownSection(twice, "sdd", content)
			if twice != thrice {
				t.Errorf("%s with %q: third injection changed the document\n twice: %q\nthrice: %q", doc.name, content, twice, thrice)
			}
			wantStable := !(content == "" && leavesLoneMarker[doc.name])
			if (once == twice) != wantStable {
				t.Errorf("%s with %q: stable after one pass = %v, want %v\n once: %q\ntwice: %q", doc.name, content, once == twice, wantStable, once, twice)
			}
		}
	}
}
