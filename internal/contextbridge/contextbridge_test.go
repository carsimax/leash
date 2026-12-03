package contextbridge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var t0 = time.Unix(1_800_000_000, 0)

func f(v float64) *float64 { return &v }

func bridgeFile(home, id string) string {
	return filepath.Join(home, ".lsh", "context", id+".json")
}

func TestBridgeRoundTrip(t *testing.T) {
	// Breaks if Write or Read drops or renames a field, or uses the wrong unit.
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := Write("s1", f(61.5), f(38.5), 200000, t0); err != nil {
		t.Fatal(err)
	}
	got, ok := Read("s1", t0.Add(5*time.Second))
	if !ok {
		t.Fatal("fresh reading must be present")
	}
	if got.UsedPercentage != 61.5 || got.RemainingPercentage != 38.5 || got.ContextWindowSize != 200000 || !got.Timestamp.Equal(t0) {
		t.Fatalf("unexpected reading: %+v", got)
	}
	data, _ := os.ReadFile(bridgeFile(home, "s1"))
	want := `{"session_id":"s1","used_percentage":61.5,"remaining_percentage":38.5,"context_window_size":200000,"timestamp":1800000000}`
	if strings.TrimSpace(string(data)) != want {
		t.Fatalf("file format changed: %s", data)
	}
}

func TestBridgeRemainingDerivedFromUsed(t *testing.T) {
	// Breaks if the 100-used fallback is dropped or computed wrongly.
	t.Setenv("HOME", t.TempDir())
	if err := Write("s1", f(70), nil, 1000000, t0); err != nil {
		t.Fatal(err)
	}
	got, ok := Read("s1", t0)
	if !ok || got.RemainingPercentage != 30 {
		t.Fatalf("want remaining 30, got %+v ok=%v", got, ok)
	}
}

func TestBridgeStalenessBoundary(t *testing.T) {
	// Breaks if the 60 s limit becomes >=, > 61 or is removed.
	t.Setenv("HOME", t.TempDir())
	if err := Write("s1", f(10), f(90), 200000, t0); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		age  time.Duration
		want bool
	}{{0, true}, {59 * time.Second, true}, {60 * time.Second, true}, {61 * time.Second, false}, {time.Hour, false}} {
		if _, ok := Read("s1", t0.Add(c.age)); ok != c.want {
			t.Fatalf("age %v: ok=%v want %v", c.age, ok, c.want)
		}
	}
}

func TestBridgeMissingAndCorruptAreAbsent(t *testing.T) {
	// Breaks if Read returns true for a missing or unparsable file.
	home := t.TempDir()
	t.Setenv("HOME", home)
	if _, ok := Read("nope", t0); ok {
		t.Fatal("missing file must be absent")
	}
	if err := os.MkdirAll(filepath.Dir(bridgeFile(home, "bad")), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"{not json", "", `{"session_id":"bad","timestamp":0}`} {
		if err := os.WriteFile(bridgeFile(home, "bad"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, ok := Read("bad", t0); ok {
			t.Fatalf("body %q must be absent", body)
		}
	}
}

func TestBridgeUnsafeSessionIDWritesNothing(t *testing.T) {
	// Breaks if the session-id check is removed (path traversal write).
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, id := range []string{"", "../evil", "a/b", "a.b", strings.Repeat("x", 129)} {
		if err := Write(id, f(10), f(90), 200000, t0); err == nil {
			t.Fatalf("id %q must be rejected", id)
		}
		if _, ok := Read(id, t0); ok {
			t.Fatalf("id %q must not read", id)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".lsh")); !os.IsNotExist(err) {
		t.Fatalf("nothing may be created for unsafe ids: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".lsh", "evil.json")); err == nil {
		t.Fatal("traversal write happened")
	}
}

func TestBridgeWritePrunesOldFiles(t *testing.T) {
	// Breaks if prune is dropped or its 7-day threshold changes.
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Dir(bridgeFile(home, "x"))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, age := range map[string]time.Duration{"old": 8 * 24 * time.Hour, "recent": 6 * 24 * time.Hour} {
		p := filepath.Join(dir, name+".json")
		if err := os.WriteFile(p, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, t0.Add(-age), t0.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	if err := Write("s1", f(10), f(90), 200000, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "old.json")); !os.IsNotExist(err) {
		t.Fatal("old file must be pruned")
	}
	if _, err := os.Stat(filepath.Join(dir, "recent.json")); err != nil {
		t.Fatal("recent file must stay")
	}
}
