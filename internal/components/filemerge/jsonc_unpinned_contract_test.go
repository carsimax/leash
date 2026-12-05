package filemerge_test

import (
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
)

// TestMergeJSONCObjectsInsertsNewKeysInSortedOrder pins the deterministic
// choice among the outcomes the golden accepts for several absent keys.
func TestMergeJSONCObjectsInsertsNewKeysInSortedOrder(t *testing.T) {
	base := []byte("{\n  // note\n  \"model\": \"x\"\n}\n")
	overlay := []byte(`{"zeta":1,"alpha":2,"mid":{"k":true}}`)
	want := "{\n  // note\n  \"model\": \"x\",\n  \"alpha\": 2,\n  \"mid\": {\n    \"k\": true\n  },\n  \"zeta\": 1\n}\n"
	for i := 0; i < 50; i++ {
		got, err := filemerge.MergeJSONCObjects(base, overlay)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}

// TestMergeJSONCObjectsReportsFirstSortedOffendingKey pins which refusal is
// reported when several overlay keys are refused.
func TestMergeJSONCObjectsReportsFirstSortedOffendingKey(t *testing.T) {
	base := []byte("{\n  \"zeta\": [ /* z */ 1 ],\n  \"alpha\": { // a\n  }\n}\n")
	want := `refuse to rewrite JSONC "alpha" with nested comments; move comments outside this value before retrying`
	for i := 0; i < 50; i++ {
		got, err := filemerge.MergeJSONCObjects(base, []byte(`{"zeta":[2],"alpha":{"k":1}}`))
		if err == nil || err.Error() != want {
			t.Fatalf("err = %v, want %s", err, want)
		}
		if string(got) != string(base) {
			t.Fatalf("refusal changed the document: %q", got)
		}
	}
}

// TestMergeJSONCObjectsCommaAvoidsStackedLineComments checks that the comma
// separating a new member lands after the last member, not inside an earlier
// "//" comment, when the object ends in several comment lines.
func TestMergeJSONCObjectsCommaAvoidsStackedLineComments(t *testing.T) {
	base := []byte("{\n  \"model\": \"x\"\n  // one\n  // two\n}\n")
	got, err := filemerge.MergeJSONCObjects(base, []byte(`{"theme":"dark"}`))
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"model\": \"x\",\n  // one\n  // two\n  \"theme\": \"dark\"\n}\n"
	if string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	decoded, err := filemerge.UnmarshalJSONObject(got)
	if err != nil || decoded["model"] != "x" || decoded["theme"] != "dark" {
		t.Fatalf("merged document does not read back: %v, %v", decoded, err)
	}
}

// TestRemoveJSONCMembersLastMemberBeforeClosingComment pins that an only
// member followed by a comment line is removed with its line.
func TestRemoveJSONCMembersLastMemberBeforeClosingComment(t *testing.T) {
	raw := []byte("{\n  \"hooks\": {\n    \"c\": 3\n    // closing note\n  }\n}\n")
	got, kept, err := filemerge.RemoveJSONCMembers(raw, []string{"hooks"}, []string{"c"}, false)
	if err != nil || len(kept) != 0 {
		t.Fatalf("kept %q, err %v", kept, err)
	}
	if want := "{\n  \"hooks\": {\n    // closing note\n  }\n}\n"; string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
