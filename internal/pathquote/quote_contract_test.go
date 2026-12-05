package pathquote

import (
	"strings"
	"testing"
)

func TestQuoteLeavesEveryOtherByteUntouched(t *testing.T) {
	for _, tc := range []struct{ name, path, want string }{
		{"dollar", "/a/$HOME/b", `"/a/$HOME/b"`},
		{"backtick", "/a/`id`/b", "\"/a/`id`/b\""},
		{"tab", "a\tb", "\"a\tb\""},
		{"newline", "a\nb", "\"a\nb\""},
		{"non-ascii", "日本", `"日本"`},
		{"invalid utf-8", "a\xffb", "\"a\xffb\""},
		{"several quotes", `"a"b"`, `"\"a\"b\""`},
		{"only a quote", `"`, `"\""`},
		{"backslash before quote", `a\"b`, `"a\\"b"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Quote(tc.path); got != tc.want {
				t.Fatalf("Quote(%q) = %q, want %q", tc.path, got, tc.want)
			}
		})
	}
}

func TestQuoteKeepsThePathAsASubstring(t *testing.T) {
	for _, path := range []string{"", "/home/dev/repo", `C:\Users\dev name\repo`, "a\tb\nc", "$(x)`y`", "日本/é", "a\xffb"} {
		got := Quote(path)
		if !strings.Contains(got, path) || len(got) != len(path)+2 {
			t.Errorf("Quote(%q) = %q: want the path verbatim plus two quote bytes", path, got)
		}
	}
}

func TestShellWordAllowlist(t *testing.T) {
	const alphanumerics = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	const punctuation = "-_=./:,+@"
	for _, safe := range []string{alphanumerics, punctuation, alphanumerics + punctuation} {
		if got := ShellWord(safe); got != safe {
			t.Errorf("ShellWord(%q) = %q, want it unchanged", safe, got)
		}
	}
	for _, c := range alphanumerics + punctuation {
		if got := ShellWord(string(c)); got != string(c) {
			t.Errorf("ShellWord(%q) = %q, want it unchanged", string(c), got)
		}
	}
	// Every other single byte must be quoted, so the allowlist is exact.
	for c := 0; c < 256; c++ {
		value := string([]byte{byte(c)})
		if strings.Contains(alphanumerics+punctuation, value) {
			continue
		}
		want := "'" + value + "'"
		if c == '\'' {
			want = `''\'''`
		}
		if got := ShellWord(value); got != want {
			t.Errorf("ShellWord(%q) = %q, want %q", value, got, want)
		}
	}
}

func TestShellWordQuotesEverythingOutsideTheAllowlist(t *testing.T) {
	for _, tc := range []struct{ name, value, want string }{
		{"non-ascii letter", "é", "'é'"},
		{"non-ascii letter inside a safe word", "caf\u00e9", "'café'"},
		{"non-ascii digit", "\u0663", "'\u0663'"},
		{"tilde", "~", "'~'"},
		{"percent", "%", "'%'"},
		{"star", "*", "'*'"},
		{"backslash", `a\b`, `'a\b'`},
		{"double quote", `a"b`, `'a"b'`},
		{"tab", "a\tb", "'a\tb'"},
		{"newline", "a\nb", "'a\nb'"},
		{"only a single quote", "'", `''\'''`},
		{"several single quotes", "a'b'c", `'a'\''b'\''c'`},
		{"adjacent single quotes", "''", `''\'''\'''`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ShellWord(tc.value); got != tc.want {
				t.Fatalf("ShellWord(%q) = %q, want %q", tc.value, got, tc.want)
			}
		})
	}
}
