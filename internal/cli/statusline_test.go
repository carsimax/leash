package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/contextbridge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/oddsignal"
)

func segment(t *testing.T, stdin string) string {
	t.Helper()
	var out bytes.Buffer
	if err := runStatusline([]string{"--segment"}, strings.NewReader(stdin), &out); err != nil {
		t.Fatalf("must exit nil: %v", err)
	}
	return out.String()
}

func TestStatuslineSegment(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	old := guardRDDStatus
	defer func() { guardRDDStatus = old }()
	guardRDDStatus = func(string) (string, string) { return "on", "default" }
	store, _ := oddsignal.DefaultStore()
	if err := store.Save("s1", oddsignal.State{Phase: "implementing"}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, in, want string }{
		{"full", `{"session_id":"s1","cost":{"total_cost_usd":1.2345}}`, "ODD implementing · RDD on · $1.23\n"},
		{"no phase no cost", `{"session_id":"nope"}`, "RDD on\n"},
		{"null cost", `{"session_id":"s1","cost":{"total_cost_usd":null}}`, "ODD implementing · RDD on\n"},
		{"empty", ``, ""},
		{"garbage", `not json`, ""},
	} {
		if got := segment(t, c.in); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
	guardRDDStatus = func(string) (string, string) { return "", "" }
	if got := segment(t, `{"session_id":"s1"}`); got != "ODD implementing\n" {
		t.Errorf("unknown mode: %q", got)
	}
}

func TestStatuslineSegmentReflectsReviewModeState(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var sink bytes.Buffer
	if err := RunReviewMode([]string{"disable", "--scope", "global"}, &sink); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if got := segment(t, `{"session_id":"x","cwd":"`+t.TempDir()+`"}`); got != "RDD off\n" {
		t.Fatalf("got %q", got)
	}
}

func TestStatuslineRequiresSegmentFlag(t *testing.T) {
	var out bytes.Buffer
	for _, args := range [][]string{nil, {"--other"}} {
		err := runStatusline(args, strings.NewReader(`{}`), &out)
		if err == nil || !strings.Contains(err.Error(), "usage: lsh statusline --segment") || out.Len() != 0 {
			t.Fatalf("args %v err %v out %q", args, err, out.String())
		}
	}
}

func TestStatuslineWritesContextBridgeWithoutChangingOutput(t *testing.T) {
	// Breaks if the bridge write alters stdout, or is skipped when context_window is present,
	// or writes when context_window is absent or the session id is unsafe.
	home := t.TempDir()
	t.Setenv("HOME", home)
	old := guardRDDStatus
	defer func() { guardRDDStatus = old }()
	guardRDDStatus = func(string) (string, string) { return "on", "default" }
	base := `"session_id":"s1","cost":{"total_cost_usd":1.2345}`
	without := segment(t, `{`+base+`}`)
	bridge := filepath.Join(home, ".lsh", "context", "s1.json")
	if _, err := os.Stat(bridge); err == nil {
		t.Fatal("no context_window: nothing may be written")
	}
	with := segment(t, `{`+base+`,"context_window":{"used_percentage":64.5,"context_window_size":1000000}}`)
	if with != without || with != "RDD on · $1.23\n" {
		t.Fatalf("stdout changed: %q vs %q", with, without)
	}
	got, ok := contextbridge.Read("s1", time.Now())
	if !ok || got.UsedPercentage != 64.5 || got.RemainingPercentage != 35.5 || got.ContextWindowSize != 1000000 {
		t.Fatalf("bridge reading: %+v ok=%v", got, ok)
	}
	segment(t, `{"session_id":"../x","context_window":{"used_percentage":1}}`)
	if _, err := os.Stat(filepath.Join(home, ".lsh", "x.json")); err == nil {
		t.Fatal("unsafe id wrote a file")
	}
}
