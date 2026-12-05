package managedownership_test

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/managedownership"
)

const emptyInputHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// callerLedger stands in for an installer's own ledger type.
type callerLedger struct {
	Version int               `json:"version"`
	Files   map[string]string `json:"files"`
}

// ledgerWith renders a version 1 ledger holding one entry.
func ledgerWith(name, hash string) string {
	return fmt.Sprintf(`{"version":1,"files":{%q:%q}}`, name, hash)
}

func TestHashShape(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{
		{"nil", nil, emptyInputHash},
		{"empty", []byte{}, emptyInputHash},
		{"binary", []byte{0x00, 0xff, 0x80}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := managedownership.Hash(tc.data)
			if tc.want != "" && got != tc.want {
				t.Fatalf("Hash = %s, want %s", got, tc.want)
			}
			if len(got) != 64 || strings.ToLower(got) != got {
				t.Fatalf("Hash = %q, want 64 lowercase characters", got)
			}
			if _, err := hex.DecodeString(got); err != nil {
				t.Fatalf("Hash = %q is not hexadecimal: %v", got, err)
			}
		})
	}
}

func TestReadTreatsEmptyPathAsAbsent(t *testing.T) {
	ledger, exists, err := managedownership.Read[managedownership.Ledger]("", []string{"a.md"})
	if err != nil || exists || !reflect.DeepEqual(ledger, emptyLedger()) {
		t.Fatalf("Read(\"\") = %+v, %v, %v", ledger, exists, err)
	}
}

func TestReadWrapsInspectionAndReadFailures(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores file permissions")
	}
	regular := writeLedger(t, `{"version":1,"files":{}}`)
	belowFile := filepath.Join(regular, "ledger.json")
	unreadable := writeLedger(t, `{"version":1,"files":{}}`)
	if err := os.Chmod(unreadable, 0o000); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, path, want string
		wraps            error
	}{
		{"path below a regular file", belowFile, "stat ownership ledger: lstat " + belowFile + ": not a directory", syscall.ENOTDIR},
		{"unreadable file", unreadable, "read ownership ledger: open " + unreadable + ": permission denied", os.ErrPermission},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ledger, exists, err := managedownership.Read[managedownership.Ledger](tc.path, nil)
			if err == nil || err.Error() != tc.want || exists || !reflect.DeepEqual(ledger, emptyLedger()) {
				t.Fatalf("Read = %+v, %v, %v; want error %q", ledger, exists, err, tc.want)
			}
			var pathErr *os.PathError
			if !errors.Is(err, tc.wraps) || !errors.As(err, &pathErr) {
				t.Fatalf("error %v does not wrap %v as a path error", err, tc.wraps)
			}
		})
	}
}

func TestReadRejectsMoreInvalidLedgers(t *testing.T) {
	const missing = "unsupported ownership ledger version or missing files"
	const badEntry = `invalid ownership ledger entry "a.md"`
	for _, tc := range []struct{ name, body, want string }{
		{"empty file", "", "decode ownership ledger: unexpected end of JSON input"},
		{"top-level null", "null", missing},
		{"null files", `{"version":1,"files":null}`, missing},
		{"version zero", `{"files":{}}`, missing},
		{"trailing data", `{"version":1,"files":{}} x`, "decode ownership ledger: invalid character 'x' after top-level value"},
		{"duplicate version, last wins", `{"version":1,"version":2,"files":{}}`, missing},
		{"duplicate files, last wins", `{"version":1,"files":{},"files":null}`, missing},
		{"short hash", ledgerWith("a.md", abcHash[:63]), badEntry},
		{"long hash", ledgerWith("a.md", abcHash+"0"), badEntry},
		{"empty hash", ledgerWith("a.md", ""), badEntry},
		{"single uppercase digit", ledgerWith("a.md", "B"+abcHash[1:]), badEntry},
		{"uppercase outranks an earlier non-hex byte", ledgerWith("a.md", "z"+abcHash[1:63]+"A"), badEntry},
		{"uppercase non-hex letter", ledgerWith("a.md", abcHash[:63]+"Z"), badEntry},
		{"length is counted in bytes, not runes", ledgerWith("a.md", abcHash[:63]+"é"), badEntry},
		{"non-hex punctuation", ledgerWith("a.md", abcHash[:63]+"!"), `invalid ownership hash for "a.md": encoding/hex: invalid byte: U+0021 '!'`},
		{"first non-hex byte is named", ledgerWith("a.md", abcHash[:10]+"g"+abcHash[11:63]+"z"), `invalid ownership hash for "a.md": encoding/hex: invalid byte: U+0067 'g'`},
		{"multi-byte rune that fits the length", ledgerWith("a.md", abcHash[:62]+"é"), `invalid ownership hash for "a.md": encoding/hex: invalid byte: U+00C3 'Ã'`},
		{"name needing escapes", ledgerWith("a\nb", abcHash), `invalid ownership ledger entry "a\nb"`},
		{"allowed name is case-sensitive", ledgerWith("A.md", abcHash), `invalid ownership ledger entry "A.md"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ledger, exists, err := managedownership.Read[managedownership.Ledger](writeLedger(t, tc.body), []string{"a.md"})
			if err == nil || err.Error() != tc.want || exists || !reflect.DeepEqual(ledger, emptyLedger()) {
				t.Fatalf("Read = %+v, %v, %v; want error %q", ledger, exists, err, tc.want)
			}
		})
	}
}

func TestReadHexErrorIsWrapped(t *testing.T) {
	_, _, err := managedownership.Read[managedownership.Ledger](writeLedger(t, ledgerWith("a.md", strings.Repeat("z", 64))), []string{"a.md"})
	var invalid hex.InvalidByteError
	if !errors.As(err, &invalid) || invalid != 'z' {
		t.Fatalf("error %v does not wrap hex.InvalidByteError('z')", err)
	}
}

func TestReadReportsTheSmallestInvalidName(t *testing.T) {
	names := []string{"a.md", "b.md", "c.md", "d.md"}
	body := `{"version":1,"files":{` +
		`"d.md":"short",` +
		`"b.md":"` + strings.Repeat("z", 64) + `",` +
		`"a.md":"` + abcHash + `",` +
		`"c.md":"` + strings.ToUpper(abcHash) + `"}}`
	path := writeLedger(t, body)
	const want = `invalid ownership hash for "b.md": encoding/hex: invalid byte: U+007A 'z'`
	// Map iteration order varies between calls; the reported entry must not.
	for i := 0; i < 50; i++ {
		_, _, err := managedownership.Read[managedownership.Ledger](path, names)
		if err == nil || err.Error() != want {
			t.Fatalf("attempt %d: error = %v, want %q", i, err, want)
		}
	}
}

func TestReadNilNamesAllowsNoEntry(t *testing.T) {
	path := writeLedger(t, ledgerWith("a.md", abcHash))
	for _, names := range [][]string{nil, {}} {
		_, exists, err := managedownership.Read[managedownership.Ledger](path, names)
		if err == nil || err.Error() != `invalid ownership ledger entry "a.md"` || exists {
			t.Fatalf("Read(names=%v) = %v, %v", names, exists, err)
		}
	}
}

func TestReadAcceptsValidLedgers(t *testing.T) {
	many := make([]string, 40)
	manyFiles := make(map[string]string, len(many))
	for i := range many {
		many[i] = fmt.Sprintf("file-%02d.md", i)
		manyFiles[many[i]] = managedownership.Hash([]byte(many[i]))
	}
	manyBody, err := json.Marshal(managedownership.Ledger{Version: 1, Files: manyFiles})
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name  string
		body  string
		names []string
		want  map[string]string
	}{
		{"empty files, nil names", `{"version":1,"files":{}}`, nil, map[string]string{}},
		{"empty files, empty names", `{"version":1,"files":{}}`, []string{}, map[string]string{}},
		{"case-insensitive keys", `{"Version":1,"FILES":{}}`, nil, map[string]string{}},
		{"duplicate keys, last wins", `{"version":2,"version":1,"files":null,"files":{}}`, nil, map[string]string{}},
		{"surrounding whitespace", " \n{ \"version\" : 1 , \"files\" : { } }\n ", nil, map[string]string{}},
		{"duplicate names", ledgerWith("a.md", abcHash), []string{"a.md", "a.md"}, map[string]string{"a.md": abcHash}},
		{
			"several entries",
			`{"version":1,"files":{"a.md":"` + abcHash + `","b.md":"` + emptyInputHash + `"}}`,
			[]string{"b.md", "unused.md", "a.md"},
			map[string]string{"a.md": abcHash, "b.md": emptyInputHash},
		},
		{"allowlist large enough to be indexed", string(manyBody), many, manyFiles},
	} {
		t.Run(tc.name, func(t *testing.T) {
			names := append([]string(nil), tc.names...)
			ledger, exists, err := managedownership.Read[managedownership.Ledger](writeLedger(t, tc.body), tc.names)
			want := managedownership.Ledger{Version: 1, Files: tc.want}
			if err != nil || !exists || ledger.Files == nil || !reflect.DeepEqual(ledger, want) {
				t.Fatalf("Read = %+v, %v, %v; want %+v", ledger, exists, err, want)
			}
			if !reflect.DeepEqual(names, append([]string(nil), tc.names...)) {
				t.Fatalf("Read modified names: %v", tc.names)
			}
		})
	}
}

func TestReadRejectsUnlistedNameInLargeAllowlist(t *testing.T) {
	names := make([]string, 40)
	for i := range names {
		names[i] = fmt.Sprintf("file-%02d.md", i)
	}
	_, exists, err := managedownership.Read[managedownership.Ledger](writeLedger(t, ledgerWith("other.md", abcHash)), names)
	if err == nil || err.Error() != `invalid ownership ledger entry "other.md"` || exists {
		t.Fatalf("Read = %v, %v", exists, err)
	}
}

func TestReadDecodesIntoTheCallerType(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		ledger, exists, err := managedownership.Read[callerLedger](writeLedger(t, ledgerWith("a.md", abcHash)), []string{"a.md"})
		want := callerLedger{Version: 1, Files: map[string]string{"a.md": abcHash}}
		if err != nil || !exists || !reflect.DeepEqual(ledger, want) {
			t.Fatalf("Read = %+v, %v, %v", ledger, exists, err)
		}
	})
	t.Run("missing", func(t *testing.T) {
		ledger, exists, err := managedownership.Read[callerLedger](filepath.Join(t.TempDir(), "absent.json"), nil)
		want := callerLedger{Version: 1, Files: map[string]string{}}
		if err != nil || exists || !reflect.DeepEqual(ledger, want) {
			t.Fatalf("Read = %+v, %v, %v", ledger, exists, err)
		}
	})
	for _, tc := range []struct {
		name, body, want, wantValue, wantField string
		wantOffset                             int64
	}{
		{
			name:       "field type error",
			body:       `{"version":"1","files":{}}`,
			want:       "decode ownership ledger: json: cannot unmarshal string into Go struct field callerLedger.version of type int",
			wantValue:  "string",
			wantField:  "version",
			wantOffset: 14,
		},
		{
			name:       "root type error",
			body:       `[]`,
			want:       "decode ownership ledger: json: cannot unmarshal array into Go value of type managedownership_test.callerLedger",
			wantValue:  "array",
			wantOffset: 1,
		},
		{
			name:       "files type error",
			body:       `{"version":1,"files":"x"}`,
			want:       "decode ownership ledger: json: cannot unmarshal string into Go struct field callerLedger.files of type map[string]string",
			wantValue:  "string",
			wantField:  "files",
			wantOffset: 24,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ledger, exists, err := managedownership.Read[callerLedger](writeLedger(t, tc.body), []string{"a.md"})
			if err == nil || err.Error() != tc.want || exists || !reflect.DeepEqual(ledger, callerLedger{Version: 1, Files: map[string]string{}}) {
				t.Fatalf("Read = %+v, %v, %v; want error %q", ledger, exists, err, tc.want)
			}
			var typeErr *json.UnmarshalTypeError
			if !errors.As(err, &typeErr) {
				t.Fatalf("error %v does not wrap *json.UnmarshalTypeError", err)
			}
			if typeErr.Value != tc.wantValue || typeErr.Field != tc.wantField || typeErr.Offset != tc.wantOffset {
				t.Fatalf("type error = value %q, field %q, offset %d; want %q, %q, %d",
					typeErr.Value, typeErr.Field, typeErr.Offset, tc.wantValue, tc.wantField, tc.wantOffset)
			}
		})
	}
}

func TestReadReturnsAFreshEmptyLedgerEachCall(t *testing.T) {
	absent := filepath.Join(t.TempDir(), "absent.json")
	invalid := writeLedger(t, "{")
	for _, path := range []string{absent, invalid} {
		first, _, _ := managedownership.Read[managedownership.Ledger](path, nil)
		first.Files["leak.md"] = abcHash
		first.Version = 9
		second, _, _ := managedownership.Read[managedownership.Ledger](path, nil)
		if !reflect.DeepEqual(second, emptyLedger()) {
			t.Fatalf("Read(%s) after mutating an earlier result = %+v", path, second)
		}
	}
}
