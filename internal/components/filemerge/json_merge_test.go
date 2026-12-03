package filemerge

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestJSONCTouchedValueCommentGuard(t *testing.T) {
	for _, tc := range []struct {
		name, base, overlay string
		refuse              bool
	}{
		{"permission nested line", `{"permission":{"bash":{// note
"*":"deny"}}}`, `{"permission":{"read":{"*":"allow"}}}`, true},
		{"mcp nested block", `{"mcp":{"other":{/* keep */"type":"remote"}}}`, `{"mcp":{"context7":{"type":"remote"}}}`, true},
		{"untouched subtree", `{"agent":{/* keep */"custom":{}},"mcp":{}}`, `{"mcp":{"context7":{}}}`, false},
		{"comment in string", `{"mcp":{"other":{"url":"https://example.com"}}}`, `{"mcp":{"context7":{}}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := MergeJSONObjectsForPath("opencode.jsonc", []byte(tc.base), []byte(tc.overlay))
			if (err != nil) != tc.refuse {
				t.Fatalf("merge error = %v, want refusal %t", err, tc.refuse)
			}
		})
	}
}

func TestJSONCMergesRefuseDuplicateKeysBeforeMapRewrite(t *testing.T) {
	for _, tc := range []struct {
		name, base, overlay string
	}{
		{"nested permission", `{"permission":{"bash":{"ssh":"deny","ssh":"allow"}}}`, `{"permission":{"bash":{"*":"ask"}}}`},
		{"nested mcp", `{"mcp":{"other":{"type":"local","type":"remote"}}}`, `{"mcp":{"context7":{"type":"remote"}}}`},
		{"escaped touched top-level duplicate", `{"mcp":{},"m\u0063p":{"other":true}}`, `{"mcp":{"context7":{}}}`},
		{"escaped touched top-level only", `{"m\u0063p":{"other":true}}`, `{"mcp":{"context7":{}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := []byte(tc.base)
			for _, merge := range []struct {
				name string
				fn   func(string, []byte, []byte) ([]byte, error)
			}{
				{"overlay", MergeJSONObjectsForPath},
			} {
				t.Run(merge.name, func(t *testing.T) {
					got, err := merge.fn("opencode.jsonc", base, []byte(tc.overlay))
					if err == nil || !strings.Contains(err.Error(), "refuse") {
						t.Fatalf("want actionable refusal; got %q, %v", got, err)
					}
					if got != nil && string(got) != string(base) {
						t.Fatalf("refusal changed bytes: %q", got)
					}
				})
			}
		})
	}
}

func TestPermissionOverlayNewWildcardCannotOverrideExistingDeny(t *testing.T) {
	got, err := MergeJSONObjects([]byte(`{"permission":{"bash":{"ssh*":"deny"}}}`), []byte(`{"permission":{"bash":{"*":"allow"}}}`))
	if err != nil || !strings.Contains(strings.Join(strings.Fields(string(got)), ""), `"bash":{"*":"allow","ssh*":"deny"}`) {
		t.Fatalf("new wildcard changed the effective SSH deny: %s, %v", got, err)
	}
}

func TestPermissionOverlayCannotReplaceRestrictionsWithScalarAllow(t *testing.T) {
	for _, base := range []string{`{"permission":{"bash":{"ssh *":"deny"}}}`, `{"agent":{"custom":{"permission":{"bash":"deny"}}}}`} {
		got, err := MergeJSONObjects([]byte(base), []byte(`{"permission":"allow","agent":{"custom":{"permission":"allow"}}}`))
		if err != nil || !strings.Contains(string(got), `"deny"`) {
			t.Fatalf("scalar overlay erased a restriction: %s, %v", got, err)
		}
	}
}

func TestPermissionDefaultsJSONCAndRestrictiveAgent(t *testing.T) {
	base := []byte("// personal settings\n" + `{"permission":{"bash":{"*":"allow","ssh*":"deny"}},"agent":{"custom":{"permission":"deny"}}}`)
	got, err := MergeJSONDefaultsForPath("opencode.jsonc", base, []byte(`{"permission":{"bash":{"*":"allow","ssh *":"ask"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(got), "// personal settings") {
		t.Fatal("defaults lost JSONC comment")
	}
	repeated, err := MergeJSONDefaultsForPath("opencode.jsonc", got, []byte(`{"permission":{"bash":{"*":"allow","ssh *":"ask"}}}`))
	if err != nil || string(repeated) != string(got) {
		t.Fatalf("JSONC defaults are not idempotent: %v", err)
	}
	got, err = MergeJSONObjectsForPath("opencode.jsonc", got, []byte(`{"agent":{"custom":{"permission":{"bash":"allow"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	compact := strings.Join(strings.Fields(string(got)), "")
	if !strings.Contains(compact, `"custom":{"permission":"deny"}`) || !strings.Contains(compact, `"bash":{"*":"allow","ssh*":"ask","ssh*":"deny"}`) {
		t.Fatalf("cross-writer merge weakened restrictive permission: %s", got)
	}
}

func TestPermissionOrderSurvivesCrossWriterMerge(t *testing.T) {
	for _, path := range []string{"opencode.json", "opencode.jsonc"} {
		t.Run(path, func(t *testing.T) {
			base := []byte(`{"permission":{"bash":{"ssh *":"allow","*":"deny"}},"agent":{"custom":{"permission":{"bash":{"ssh *":"allow","*":"deny"}}}}}`)
			for _, overlay := range []string{`{"agent":{"gentle-orchestrator":{"prompt":"guidance"}}}`, `{"agent":{"sdd-apply":{"permission":{}}}}`} {
				got, err := MergeJSONObjectsForPath(path, base, []byte(overlay))
				if err != nil {
					t.Fatal(err)
				}
				// Both patterns match ssh example.invalid: the final serialized
				// rule must remain deny, globally and in the custom agent.
				compact := strings.Join(strings.Fields(string(got)), "")
				if strings.Count(compact, `"bash":{"ssh*":"allow","*":"deny"}`) != 2 {
					t.Fatalf("last-match deny was reordered by %s: %s", overlay, got)
				}
				base = got
			}
		})
	}
}

func TestMergeJSONObjectsRecursively(t *testing.T) {
	base := []byte(`{"plugins":["a"],"settings":{"theme":"default","flags":{"x":true}}}`)
	overlay := []byte(`{"settings":{"theme":"gentleman","flags":{"y":true}},"extra":1}`)

	merged, err := MergeJSONObjects(base, overlay)
	if err != nil {
		t.Fatalf("MergeJSONObjects() error = %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(merged, &got); err != nil {
		t.Fatalf("Unmarshal merged json error = %v", err)
	}

	settings := got["settings"].(map[string]any)
	flags := settings["flags"].(map[string]any)

	if settings["theme"] != "gentleman" {
		t.Fatalf("theme = %v", settings["theme"])
	}

	if flags["x"] != true || flags["y"] != true {
		t.Fatalf("flags = %#v", flags)
	}

	plugins := got["plugins"].([]any)
	if len(plugins) != 1 || plugins[0] != "a" {
		t.Fatalf("plugins = %#v", plugins)
	}
}

func TestMergeJSONObjectsSupportsJSONCBase(t *testing.T) {
	base := []byte(`{
	  // VS Code-style comments and trailing commas
	  "editor.fontSize": 14,
	  "files.exclude": {
	    "**/.git": true,
	  },
	}`)
	overlay := []byte(`{"chat.tools.autoApprove": true}`)

	merged, err := MergeJSONObjects(base, overlay)
	if err != nil {
		t.Fatalf("MergeJSONObjects() error = %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(merged, &got); err != nil {
		t.Fatalf("Unmarshal merged json error = %v", err)
	}

	autoApprove, ok := got["chat.tools.autoApprove"].(bool)
	if !ok || !autoApprove {
		t.Fatalf("chat.tools.autoApprove = %#v", got["chat.tools.autoApprove"])
	}

	if got["editor.fontSize"] != float64(14) {
		t.Fatalf("editor.fontSize = %v", got["editor.fontSize"])
	}
}

func TestMergeJSONObjectsMalformedBaseReturnsOverlayOnly(t *testing.T) {
	// Real user machines (e.g. Windows) may have a malformed ~/.cursor/mcp.json.
	// The installer should recover by treating the broken base as {} and continuing.
	tests := []struct {
		name    string
		base    []byte
		overlay []byte
		wantKey string
	}{
		{
			name:    "base starting with letter",
			base:    []byte(`allow: all`),
			overlay: []byte(`{"mcpServers": {"context7": {"type": "remote"}}}`),
			wantKey: "mcpServers",
		},
		{
			name:    "unclosed json object",
			base:    []byte(`{"ok": true`),
			overlay: []byte(`{"chat.tools.autoApprove": true}`),
			wantKey: "chat.tools.autoApprove",
		},
		{
			name:    "arbitrary text",
			base:    []byte(`a`),
			overlay: []byte(`{"servers": {"engram": {"command": "engram"}}}`),
			wantKey: "servers",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			merged, err := MergeJSONObjects(tt.base, tt.overlay)
			if err != nil {
				t.Fatalf("MergeJSONObjects() error = %v; want nil (malformed base should be treated as {})", err)
			}

			var got map[string]any
			if err := json.Unmarshal(merged, &got); err != nil {
				t.Fatalf("merged result is not valid JSON: %v", err)
			}

			if _, ok := got[tt.wantKey]; !ok {
				t.Fatalf("merged result missing key %q from overlay; got keys: %v", tt.wantKey, got)
			}
		})
	}
}

// ─── __replace__ sentinel tests ───────────────────────────────────────────────

func TestMergeJSONObjectsReplaceSentinelErasesBaseKeys(t *testing.T) {
	base := []byte(`{"mcp":{"engram":{"command":"/opt/homebrew/bin/engram","args":["mcp","--tools=agent"],"type":"local"}}}`)
	overlay := []byte(`{"mcp":{"engram":{"__replace__":{"command":["/opt/homebrew/bin/engram","mcp","--tools=agent"],"type":"local"}}}}`)

	merged, err := MergeJSONObjects(base, overlay)
	if err != nil {
		t.Fatalf("MergeJSONObjects() error = %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(merged, &got); err != nil {
		t.Fatalf("Unmarshal merged error = %v", err)
	}

	mcp := got["mcp"].(map[string]any)
	eng := mcp["engram"].(map[string]any)

	// args must be gone
	if _, ok := eng["args"]; ok {
		t.Fatalf("engram still has 'args' after __replace__; got: %v", eng)
	}
	// command must be an array
	cmd, ok := eng["command"].([]any)
	if !ok {
		t.Fatalf("engram command is not an array; got: %T = %v", eng["command"], eng["command"])
	}
	if len(cmd) != 3 {
		t.Fatalf("engram command has %d elements, want 3", len(cmd))
	}
	// __replace__ must not appear in output
	if _, ok := eng["__replace__"]; ok {
		t.Fatal("__replace__ sentinel leaked into output")
	}
}

func TestMergeJSONObjectsReplaceSentinelNoBaseKey(t *testing.T) {
	base := []byte(`{}`)
	overlay := []byte(`{"a":{"__replace__":{"z":3}}}`)

	merged, err := MergeJSONObjects(base, overlay)
	if err != nil {
		t.Fatalf("MergeJSONObjects() error = %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(merged, &got); err != nil {
		t.Fatalf("Unmarshal merged error = %v", err)
	}

	a, ok := got["a"].(map[string]any)
	if !ok {
		t.Fatalf("expected 'a' to be a map; got: %T = %v", got["a"], got["a"])
	}
	if a["z"] != float64(3) {
		t.Fatalf("a.z = %v, want 3", a["z"])
	}
	if _, ok := a["__replace__"]; ok {
		t.Fatal("__replace__ sentinel leaked into output")
	}
}

func TestMergeJSONObjectsReplaceSentinelPreservesOtherKeys(t *testing.T) {
	base := []byte(`{"a":{"old":1},"b":"keep"}`)
	overlay := []byte(`{"a":{"__replace__":{"new":2}}}`)

	merged, err := MergeJSONObjects(base, overlay)
	if err != nil {
		t.Fatalf("MergeJSONObjects() error = %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(merged, &got); err != nil {
		t.Fatalf("Unmarshal merged error = %v", err)
	}

	// "b" must survive untouched
	if got["b"] != "keep" {
		t.Fatalf("sibling key 'b' lost; got: %v", got)
	}

	a := got["a"].(map[string]any)
	// "old" must be gone (replaced atomically)
	if _, ok := a["old"]; ok {
		t.Fatalf("'a.old' survived __replace__; got: %v", a)
	}
	if a["new"] != float64(2) {
		t.Fatalf("a.new = %v, want 2", a["new"])
	}
}

func TestMergeJSONObjectsReplaceSentinelNotInOutput(t *testing.T) {
	base := []byte(`{"x":{"y":1}}`)
	overlay := []byte(`{"x":{"__replace__":{"z":2}}}`)

	merged, err := MergeJSONObjects(base, overlay)
	if err != nil {
		t.Fatalf("MergeJSONObjects() error = %v", err)
	}

	if !json.Valid(merged) {
		t.Fatalf("merged output is not valid JSON: %s", string(merged))
	}

	var got map[string]any
	if err := json.Unmarshal(merged, &got); err != nil {
		t.Fatalf("Unmarshal error = %v", err)
	}

	// Walk all nested maps and ensure __replace__ never appears as a key
	var walk func(m map[string]any)
	walk = func(m map[string]any) {
		for k, v := range m {
			if k == "__replace__" {
				t.Fatalf("sentinel '__replace__' leaked into output: %v", m)
			}
			if sub, ok := v.(map[string]any); ok {
				walk(sub)
			}
		}
	}
	walk(got)
}

// ─── Issue #278: deep merge preserves stale wildcard permissions ──────────────

// TestMergeJSONObjects_Issue278_WildcardSurvivesDeepMerge proves that when an
// existing opencode.json contains the old "sdd-*": "allow" wildcard and the
// overlay supplies an explicit allowlist, deep merge keeps BOTH — the wildcard
// is never removed. This is the core of issue #278.
func TestMergeJSONObjects_Issue278_WildcardSurvivesDeepMerge(t *testing.T) {
	// Simulates an existing user's opencode.json (installed before the fix).
	base := []byte(`{
  "agent": {
    "sdd-orchestrator": {
      "permission": {
        "task": {
          "*": "deny",
          "sdd-*": "allow"
        }
      }
    }
  }
}`)

	// Simulates the NEW overlay with explicit allowlist (the fix).
	overlay := []byte(`{
  "agent": {
    "sdd-orchestrator": {
      "permission": {
        "task": {
          "*": "deny",
          "sdd-init": "allow",
          "sdd-explore": "allow",
          "sdd-propose": "allow",
          "sdd-spec": "allow",
          "sdd-design": "allow",
          "sdd-tasks": "allow",
          "sdd-apply": "allow",
          "sdd-verify": "allow",
          "sdd-archive": "allow",
          "sdd-onboard": "allow"
        }
      }
    }
  }
}`)

	merged, err := MergeJSONObjects(base, overlay)
	if err != nil {
		t.Fatalf("MergeJSONObjects() error = %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(merged, &got); err != nil {
		t.Fatalf("Unmarshal merged error = %v", err)
	}

	agent := got["agent"].(map[string]any)
	orch := agent["sdd-orchestrator"].(map[string]any)
	perm := orch["permission"].(map[string]any)
	task := perm["task"].(map[string]any)

	// The critical assertion: "sdd-*" SURVIVES the deep merge.
	// This proves existing users keep the wildcard even after syncing
	// with the new explicit overlay — the bug persists without __replace__.
	if _, hasWildcard := task["sdd-*"]; !hasWildcard {
		t.Fatal("UNEXPECTED: 'sdd-*' was removed by deep merge — this contradicts the merge algorithm")
	}

	// Verify the new explicit entries are also present (merge adds them).
	for _, phase := range []string{"sdd-init", "sdd-explore", "sdd-propose", "sdd-spec", "sdd-design", "sdd-tasks", "sdd-apply", "sdd-verify", "sdd-archive", "sdd-onboard"} {
		if _, ok := task[phase]; !ok {
			t.Fatalf("explicit permission %q missing from merged result", phase)
		}
	}

	t.Logf("CONFIRMED: deep merge produces %d task keys (wildcard + explicit coexist)", len(task))
	t.Logf("Merged task block: %v", task)
}

// TestMergeJSONObjects_Issue278_ReplaceSentinelFixesWildcard proves that
// wrapping the task block in __replace__ DOES remove the old wildcard,
// which is the proposed fix for issue #278.
func TestMergeJSONObjects_Issue278_ReplaceSentinelFixesWildcard(t *testing.T) {
	// Same base: existing user with old wildcard.
	base := []byte(`{
  "agent": {
    "sdd-orchestrator": {
      "permission": {
        "task": {
          "*": "deny",
          "sdd-*": "allow"
        }
      }
    }
  }
}`)

	// Overlay using __replace__ sentinel on the task block.
	overlay := []byte(`{
  "agent": {
    "sdd-orchestrator": {
      "permission": {
        "task": {
          "__replace__": {
            "*": "deny",
            "sdd-init": "allow",
            "sdd-explore": "allow",
            "sdd-propose": "allow",
            "sdd-spec": "allow",
            "sdd-design": "allow",
            "sdd-tasks": "allow",
            "sdd-apply": "allow",
            "sdd-verify": "allow",
            "sdd-archive": "allow",
            "sdd-onboard": "allow"
          }
        }
      }
    }
  }
}`)

	merged, err := MergeJSONObjects(base, overlay)
	if err != nil {
		t.Fatalf("MergeJSONObjects() error = %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(merged, &got); err != nil {
		t.Fatalf("Unmarshal merged error = %v", err)
	}

	agent := got["agent"].(map[string]any)
	orch := agent["sdd-orchestrator"].(map[string]any)
	perm := orch["permission"].(map[string]any)
	task := perm["task"].(map[string]any)

	// The wildcard MUST be gone.
	if _, hasWildcard := task["sdd-*"]; hasWildcard {
		t.Fatal("'sdd-*' survived __replace__ — sentinel is broken")
	}

	// __replace__ must NOT leak into output.
	if _, leaked := task["__replace__"]; leaked {
		t.Fatal("__replace__ sentinel leaked into output")
	}

	// All explicit entries must be present.
	expected := []string{"*", "sdd-init", "sdd-explore", "sdd-propose", "sdd-spec", "sdd-design", "sdd-tasks", "sdd-apply", "sdd-verify", "sdd-archive", "sdd-onboard"}
	for _, key := range expected {
		if _, ok := task[key]; !ok {
			t.Fatalf("expected key %q missing from task block after __replace__", key)
		}
	}

	if len(task) != len(expected) {
		t.Fatalf("task block has %d keys, want %d; got: %v", len(task), len(expected), task)
	}

	t.Logf("CONFIRMED: __replace__ produces exactly %d task keys (no wildcard)", len(task))
}

// exactNumberSettings holds number tokens that float64 decoding would round,
// reformat or reject (#1672); every rewrite must keep them verbatim.
const exactNumberSettings = `{"agent":{"gentleman":{"tools":{},"__managed_by":"lsh/sdd"}},` +
	`"big":9007199254740993,"neg":-9007199254740995,"max":9223372036854775807,` +
	`"nested":{"list":[1.10,6.02214076e23,1E+2,{"min":-9223372036854775808}]},"huge":1e999}`

// assertExactNumbers re-decodes encoded independently of the code under test
// and checks every exactNumberSettings token at its own JSON path.
func assertExactNumbers(t *testing.T, encoded []byte) {
	t.Helper()
	var root map[string]any
	decoder := json.NewDecoder(bytes.NewReader(normalizeJSON(encoded)))
	decoder.UseNumber()
	if err := decoder.Decode(&root); err != nil {
		t.Fatalf("decode rewritten JSON error = %v:\n%s", err, encoded)
	}
	nested, _ := root["nested"].(map[string]any)
	list, _ := nested["list"].([]any)
	if len(list) != 4 {
		t.Fatalf("nested.list = %#v, want 4 entries:\n%s", nested["list"], encoded)
	}
	last, _ := list[3].(map[string]any)
	got := []any{root["big"], root["neg"], root["max"], list[0], list[1], list[2], last["min"], root["huge"]}
	want := []string{"9007199254740993", "-9007199254740995", "9223372036854775807",
		"1.10", "6.02214076e23", "1E+2", "-9223372036854775808", "1e999"}
	for i := range want {
		if number, ok := got[i].(json.Number); !ok || number.String() != want[i] {
			t.Fatalf("number %d = %#v, want exact %s:\n%s", i, got[i], want[i], encoded)
		}
	}
}

func TestJSONRewritesPreserveExactNumberTokens(t *testing.T) {
	base := []byte(exactNumberSettings)
	jsonc := []byte("// user note\n" + strings.TrimSuffix(exactNumberSettings, "}") + ",}")
	for _, tc := range []struct {
		name    string
		rewrite func() ([]byte, error)
	}{
		{"merge", func() ([]byte, error) { return MergeJSONObjects(base, []byte(`{"added":true}`)) }},
		{"merge normalized jsonc", func() ([]byte, error) { return MergeJSONObjects(jsonc, []byte(`{"added":true}`)) }},
		{"merge jsonc touched value", func() ([]byte, error) {
			return MergeJSONObjectsForPath("opencode.jsonc", base, []byte(`{"nested":{"added":true}}`))
		}},
		{"defaults", func() ([]byte, error) { return MergeJSONDefaultsForPath("x.json", base, []byte(`{"added":true}`)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.rewrite()
			if err != nil {
				t.Fatalf("rewrite error = %v", err)
			}
			if string(got) == string(base) {
				t.Fatalf("rewrite left the document unchanged; the test must exercise a re-encode")
			}
			assertExactNumbers(t, got)
		})
	}

	root, err := UnmarshalJSONObject(base)
	if err != nil || root["big"] != json.Number("9007199254740993") {
		t.Fatalf("UnmarshalJSONObject() big = %#v (err %v), want exact json.Number", root["big"], err)
	}
}

func TestUnmarshalJSONObjectKeepsStrictSingleDocument(t *testing.T) {
	for _, tc := range []struct{ name, raw, wantErr string }{
		{"second document", `{"a":1}{"b":2}`, "after top-level value"},
		{"trailing text", `{"a":1} trailing`, "after top-level value"},
		{"truncated", `{"a":`, "unexpected end of JSON input"},
		{"non-object", `[1]`, "cannot unmarshal array"},
		{"blank", "  \n", ""},
		{"jsonc", "// note\n{\"a\":1,}", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := UnmarshalJSONObject([]byte(tc.raw))
			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("UnmarshalJSONObject(%q) error = %v, want %q", tc.raw, err, tc.wantErr)
			}
		})
	}
}

func TestSharedJSONMergesKeepBaseBehavior(t *testing.T) {
	kilocodeDefaults := func(base, overlay []byte) ([]byte, error) {
		return MergeJSONDefaultsForPath("opencode.json", base, overlay)
	}
	kilocodeOverlay := func(base, overlay []byte) ([]byte, error) {
		return MergeJSONObjectsForPath("opencode.json", base, overlay)
	}
	for _, tc := range []struct {
		name, base, overlay string
		merge               func([]byte, []byte) ([]byte, error)
	}{
		{"defaults over duplicate keys", `{"permission":{"bash":{"ssh":"deny","ssh":"allow"}}}`, `{"permission":{"read":{"*":"allow"}}}`, kilocodeDefaults},
		{"json overlay over duplicate keys", "{\n  // note\n  \"mcp\":{\"a\":1,\"a\":2}\n}\n", `{"theme":"x"}`, kilocodeOverlay},
		{"json overlay over nested comments", "{\n  \"agent\":{/* keep */\"custom\":{}}\n}\n", `{"agent":{"gentleman":{}}}`, kilocodeOverlay},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.merge([]byte(tc.base), []byte(tc.overlay))
			if err != nil {
				t.Fatalf("shared merge must keep base behavior ; got %v", err)
			}
			if _, err := UnmarshalJSONObject(got); err != nil {
				t.Fatalf("merged output is not a JSON object: %v\n%s", err, got)
			}
		})
	}
}

func TestMergeJSONCObjectsReplacedObjectKeepsTwoSpaceIndent(t *testing.T) {
	base := "{\n  \"model\": \"opus\",\n  \"statusLine\": {\n    \"command\": \"other\",\n    \"type\": \"command\"\n  }\n}\n"
	overlay := `{"statusLine":{"__replace__":{"type":"command","command":"x"}}}`
	got, err := MergeJSONCObjects([]byte(base), []byte(overlay))
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"model\": \"opus\",\n  \"statusLine\": {\n    \"command\": \"x\",\n    \"type\": \"command\"\n  }\n}\n"
	if string(got) != want {
		t.Fatalf("got %q want %q", got, want)
	}
	added, err := MergeJSONCObjects([]byte("{\n  \"model\": \"opus\"\n}\n"), []byte(overlay))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(added), "  \"statusLine\": {\n    \"command\": \"x\",\n    \"type\": \"command\"\n  }\n}") {
		t.Fatalf("inserted member mis-indented: %q", added)
	}
}

func TestMergeJSONCObjectsKeepsTrailingCommentAfterTouchedLastKey(t *testing.T) {
	base := []byte("{\n  \"a\": 1, // keep\n  \"permissions\": {\"allow\": []}\n  // trailing\n}\n")
	got, err := MergeJSONCObjects(base, []byte(`{"permissions":{"defaultMode":"bypassPermissions"}}`))
	if err != nil {
		t.Fatalf("refused: %v", err)
	}
	for _, c := range []string{"// keep", "// trailing"} {
		if !bytes.Contains(got, []byte(c)) {
			t.Fatalf("lost %q:\n%s", c, got)
		}
	}
}

func TestMergeJSONCObjectsTrailingCommentVariantsAfterTouchedLastKey(t *testing.T) {
	overlay := []byte(`{"permissions":{"defaultMode":"bypassPermissions"}}`)
	for _, tc := range []struct{ name, base, comment string }{
		{"line comment", "{\n  \"a\": 1,\n  \"permissions\": {\"allow\": []}\n  // trailing\n}\n", "// trailing"},
		{"block comment", "{\n  \"a\": 1,\n  \"permissions\": {\"allow\": []}\n  /* trailing */\n}\n", "/* trailing */"},
		{"comment on the value line", "{\n  \"a\": 1,\n  \"permissions\": {\"allow\": []} // trailing\n}\n", "// trailing"},
		{"trailing comma", "{\n  \"a\": 1,\n  \"permissions\": {\"allow\": []},\n  // trailing\n}\n", "// trailing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first, err := MergeJSONCObjects([]byte(tc.base), overlay)
			if err != nil {
				t.Fatalf("refused: %v", err)
			}
			if !bytes.Contains(first, []byte(tc.comment)) {
				t.Fatalf("lost %q:\n%s", tc.comment, first)
			}
			var decoded map[string]any
			if err := json.Unmarshal(normalizeJSON(first), &decoded); err != nil {
				t.Fatalf("result is not valid JSONC: %v\n%s", err, first)
			}
			permissions, _ := decoded["permissions"].(map[string]any)
			if permissions["defaultMode"] != "bypassPermissions" {
				t.Fatalf("merged value = %v\n%s", decoded["permissions"], first)
			}
			if _, ok := permissions["allow"]; !ok || decoded["a"] != float64(1) {
				t.Fatalf("merge dropped existing data: %v", decoded)
			}
			second, err := MergeJSONCObjects(first, overlay)
			if err != nil {
				t.Fatalf("second merge refused: %v", err)
			}
			if !bytes.Equal(first, second) {
				t.Fatalf("second merge not byte-identical:\n%s\n---\n%s", first, second)
			}
		})
	}
}

func TestMergeJSONCObjectsStillRefusesCommentInsideTouchedLastKey(t *testing.T) {
	base := []byte("{\n  \"a\": 1,\n  \"permissions\": {\n    // inside\n    \"allow\": []\n  }\n  // trailing\n}\n")
	got, err := MergeJSONCObjects(base, []byte(`{"permissions":{"defaultMode":"bypassPermissions"}}`))
	if err == nil || !strings.Contains(err.Error(), "nested comments") {
		t.Fatalf("err = %v, want nested comments refusal", err)
	}
	if !bytes.Equal(got, base) {
		t.Fatalf("refusal changed the document:\n%s", got)
	}
}
