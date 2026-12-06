package contextbridge_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/contextbridge"
)

var contractNow = time.Unix(1_900_000_000, 0)

func contractPct(v float64) *float64 { return &v }

func contractHome(t *testing.T) (home, dir string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	return home, filepath.Join(home, ".lsh", "context")
}

func contractSeed(t *testing.T, dir, name, body string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestContractMaxReadAge(t *testing.T) {
	if contextbridge.MaxReadAge != 60*time.Second {
		t.Fatalf("MaxReadAge = %v, want 60s", contextbridge.MaxReadAge)
	}
}

func TestContractWriteFileFormatAndModes(t *testing.T) {
	home, dir := contractHome(t)
	if err := contextbridge.Write("sess_A-1", contractPct(42.5), contractPct(57.5), 200000, contractNow); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "sess_A-1.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"session_id":"sess_A-1","used_percentage":42.5,"remaining_percentage":57.5,"context_window_size":200000,"timestamp":1900000000}`
	if string(data) != want {
		t.Fatalf("file = %q, want %q", data, want)
	}
	if st, err := os.Stat(filepath.Join(dir, "sess_A-1.json")); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("file mode = %v, %v; want 0600", st.Mode().Perm(), err)
	}
	if st, err := os.Stat(dir); err != nil || st.Mode().Perm() != 0o700 {
		t.Fatalf("context dir mode = %v, %v; want 0700", st.Mode().Perm(), err)
	}
	if st, err := os.Stat(filepath.Join(home, ".lsh")); err != nil || st.Mode().Perm() != 0o700 {
		t.Fatalf(".lsh dir mode = %v, %v; want 0700", st.Mode().Perm(), err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("context dir holds %d entries, want only the reading", len(entries))
	}
}

func TestContractWriteDerivesRemainingOnlyWhenNil(t *testing.T) {
	_, dir := contractHome(t)
	if err := contextbridge.Write("derived", contractPct(30), nil, 0, contractNow); err != nil {
		t.Fatal(err)
	}
	got, ok := contextbridge.Read("derived", contractNow)
	if !ok || got.UsedPercentage != 30 || got.RemainingPercentage != 70 || got.ContextWindowSize != 0 {
		t.Fatalf("Read(derived) = %+v, %v", got, ok)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "derived.json"))
	if !strings.Contains(string(data), `"remaining_percentage":70,"context_window_size":0,`) {
		t.Fatalf("derived file = %s", data)
	}

	// An explicit remaining is stored as given, even when it disagrees with used.
	if err := contextbridge.Write("explicit", contractPct(30), contractPct(5), 1, contractNow); err != nil {
		t.Fatal(err)
	}
	got, ok = contextbridge.Read("explicit", contractNow)
	if !ok || got.UsedPercentage != 30 || got.RemainingPercentage != 5 || got.ContextWindowSize != 1 {
		t.Fatalf("Read(explicit) = %+v, %v", got, ok)
	}

	// Values are not clamped.
	if err := contextbridge.Write("over", contractPct(130), nil, -4, contractNow); err != nil {
		t.Fatal(err)
	}
	got, ok = contextbridge.Read("over", contractNow)
	if !ok || got.UsedPercentage != 130 || got.RemainingPercentage != -30 || got.ContextWindowSize != -4 {
		t.Fatalf("Read(over) = %+v, %v", got, ok)
	}
}

func TestContractWriteOverwritesPreviousReading(t *testing.T) {
	_, dir := contractHome(t)
	for i, used := range []float64{10, 20} {
		if err := contextbridge.Write("s", contractPct(used), nil, 100, contractNow.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	got, ok := contextbridge.Read("s", contractNow.Add(time.Second))
	if !ok || got.UsedPercentage != 20 || !got.Timestamp.Equal(contractNow.Add(time.Second)) {
		t.Fatalf("Read = %+v, %v", got, ok)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("context dir holds %d entries after overwrite, want 1", len(entries))
	}
}

func TestContractSessionIDRule(t *testing.T) {
	long128 := strings.Repeat("a", 128)
	for _, id := range []string{"a", "A_b-9", "-", "_", long128} {
		t.Run("accept/"+id[:1], func(t *testing.T) {
			contractHome(t)
			if err := contextbridge.Write(id, contractPct(1), nil, 1, contractNow); err != nil {
				t.Fatalf("Write(%q) = %v", id, err)
			}
			if _, ok := contextbridge.Read(id, contractNow); !ok {
				t.Fatalf("Read(%q) absent", id)
			}
		})
	}
	for name, id := range map[string]string{
		"empty": "", "slash": "a/b", "dot": "a.b", "dotdot": "..", "space": "a b",
		"newline": "a\n", "unicode": "sesión", "too long": long128 + "a",
	} {
		t.Run("reject/"+name, func(t *testing.T) {
			home, _ := contractHome(t)
			err := contextbridge.Write(id, contractPct(1), nil, 1, contractNow)
			if err == nil || err.Error() != "contextbridge: invalid session id" {
				t.Fatalf("Write(%q) = %v", id, err)
			}
			if _, statErr := os.Stat(filepath.Join(home, ".lsh")); !os.IsNotExist(statErr) {
				t.Fatalf("rejected id created state: %v", statErr)
			}
			if got, ok := contextbridge.Read(id, contractNow); ok || got != (contextbridge.Reading{}) {
				t.Fatalf("Read(%q) = %+v, %v", id, got, ok)
			}
		})
	}
}

func TestContractWriteMissingUsed(t *testing.T) {
	home, _ := contractHome(t)
	err := contextbridge.Write("ok", nil, contractPct(50), 1, contractNow)
	if err == nil || err.Error() != "contextbridge: missing used percentage" {
		t.Fatalf("Write(nil used) = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(home, ".lsh")); !os.IsNotExist(statErr) {
		t.Fatalf("rejected write created state: %v", statErr)
	}
	// The session id is checked first.
	err = contextbridge.Write("bad/id", nil, nil, 1, contractNow)
	if err == nil || err.Error() != "contextbridge: invalid session id" {
		t.Fatalf("Write(bad id, nil used) = %v", err)
	}
}

func TestContractWriteFailureLeavesExistingStateAlone(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	blocker := filepath.Join(home, ".lsh")
	if err := os.WriteFile(blocker, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := contextbridge.Write("s", contractPct(1), nil, 1, contractNow); err == nil {
		t.Fatal("Write succeeded below a regular file")
	}
	if data, err := os.ReadFile(blocker); err != nil || string(data) != "not a directory" {
		t.Fatalf("blocker changed: %q, %v", data, err)
	}
	if _, ok := contextbridge.Read("s", contractNow); ok {
		t.Fatal("Read reported a reading after a failed write")
	}
}

func TestContractHomeUnresolvable(t *testing.T) {
	t.Setenv("HOME", "")
	if err := contextbridge.Write("s", contractPct(1), nil, 1, contractNow); err == nil {
		t.Fatal("Write succeeded without a home directory")
	}
	if got, ok := contextbridge.Read("s", contractNow); ok || got != (contextbridge.Reading{}) {
		t.Fatalf("Read without home = %+v, %v", got, ok)
	}
}

func TestContractReadAgeWindow(t *testing.T) {
	contractHome(t)
	if err := contextbridge.Write("s", contractPct(12.25), nil, 1_000_000, contractNow.Add(999*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		at   time.Time
		ok   bool
	}{
		{"same instant", contractNow, true},
		{"exactly 60s", contractNow.Add(60 * time.Second), true},
		{"60s plus a nanosecond", contractNow.Add(60*time.Second + time.Nanosecond), false},
		{"61s", contractNow.Add(61 * time.Second), false},
		{"reader clock behind the writer", contractNow.Add(-time.Hour), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := contextbridge.Read("s", tc.at)
			if ok != tc.ok {
				t.Fatalf("Read ok = %v, want %v", ok, tc.ok)
			}
			if !ok {
				if got != (contextbridge.Reading{}) {
					t.Fatalf("absent reading is not zero: %+v", got)
				}
				return
			}
			// The stored timestamp is whole Unix seconds: the write's sub-second part is dropped.
			if !got.Timestamp.Equal(contractNow) || got.Timestamp.Nanosecond() != 0 {
				t.Fatalf("Timestamp = %v, want %v", got.Timestamp, contractNow)
			}
			if got.UsedPercentage != 12.25 || got.RemainingPercentage != 87.75 || got.ContextWindowSize != 1_000_000 {
				t.Fatalf("Reading = %+v", got)
			}
		})
	}
}

func TestContractReadRejectsUnusableFiles(t *testing.T) {
	_, dir := contractHome(t)
	if _, ok := contextbridge.Read("missing", contractNow); ok {
		t.Fatal("missing file read as present")
	}
	for name, body := range map[string]string{
		"empty":     "",
		"notjson":   "{not json",
		"array":     "[]",
		"zerots":    `{"session_id":"zerots","used_percentage":1,"remaining_percentage":99,"context_window_size":1,"timestamp":0}`,
		"negts":     `{"used_percentage":1,"timestamp":-5}`,
		"nots":      `{"used_percentage":1}`,
		"stringts":  `{"used_percentage":1,"timestamp":"1900000000"}`,
		"floatsize": `{"used_percentage":1,"context_window_size":1.5,"timestamp":1900000000}`,
	} {
		contractSeed(t, dir, name+".json", body)
		if got, ok := contextbridge.Read(name, contractNow); ok || got != (contextbridge.Reading{}) {
			t.Errorf("Read(%s) = %+v, %v; want absent", name, got, ok)
		}
	}
	// A directory in the reading's place is absent too.
	if err := os.Mkdir(filepath.Join(dir, "adir.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, ok := contextbridge.Read("adir", contractNow); ok {
		t.Fatal("directory read as a reading")
	}
}

func TestContractReadIgnoresStoredSessionIDAndExtraMembers(t *testing.T) {
	_, dir := contractHome(t)
	contractSeed(t, dir, "mine.json", `{"session_id":"someone-else","used_percentage":7,"remaining_percentage":3,"context_window_size":9,"timestamp":1900000000,"extra":true}`)
	got, ok := contextbridge.Read("mine", contractNow)
	if !ok || got.UsedPercentage != 7 || got.RemainingPercentage != 3 || got.ContextWindowSize != 9 || !got.Timestamp.Equal(contractNow) {
		t.Fatalf("Read = %+v, %v", got, ok)
	}
	// Missing numeric members read as zero.
	contractSeed(t, dir, "sparse.json", `{"timestamp":1900000000}`)
	got, ok = contextbridge.Read("sparse", contractNow)
	if !ok || got.UsedPercentage != 0 || got.RemainingPercentage != 0 || got.ContextWindowSize != 0 {
		t.Fatalf("Read(sparse) = %+v, %v", got, ok)
	}
}

func TestContractWritePrunesByModTimeAgainstNow(t *testing.T) {
	_, dir := contractHome(t)
	week := 7 * 24 * time.Hour
	age := func(path string, d time.Duration) {
		t.Helper()
		at := contractNow.Add(-d)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	boundary := contractSeed(t, dir, "boundary.json", "{}")
	age(boundary, week)
	older := contractSeed(t, dir, "older.json", "not even json")
	age(older, week+time.Second)
	foreign := contractSeed(t, dir, "notes.txt", "any regular file counts")
	age(foreign, 30*24*time.Hour)
	fresh := contractSeed(t, dir, "fresh.json", "{}")
	age(fresh, time.Hour)
	self := contractSeed(t, dir, "self.json", "{}")
	age(self, 30*24*time.Hour)
	subdir := filepath.Join(dir, "olddir")
	if err := os.Mkdir(subdir, 0o700); err != nil {
		t.Fatal(err)
	}
	age(subdir, 30*24*time.Hour)

	if err := contextbridge.Write("self", contractPct(1), nil, 1, contractNow); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{older, foreign} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("%s survived the prune: %v", filepath.Base(gone), err)
		}
	}
	for _, kept := range []string{boundary, fresh, self, subdir} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("%s was pruned: %v", filepath.Base(kept), err)
		}
	}
	if _, ok := contextbridge.Read("self", contractNow); !ok {
		t.Fatal("the reading just written is absent")
	}
}

func TestContractFailedWritesDoNotPrune(t *testing.T) {
	_, dir := contractHome(t)
	old := contractSeed(t, dir, "old.json", "{}")
	at := contractNow.Add(-30 * 24 * time.Hour)
	if err := os.Chtimes(old, at, at); err != nil {
		t.Fatal(err)
	}
	_ = contextbridge.Write("bad id", contractPct(1), nil, 1, contractNow)
	_ = contextbridge.Write("ok", nil, nil, 1, contractNow)
	_, _ = contextbridge.Read("ok", contractNow)
	if _, err := os.Stat(old); err != nil {
		t.Fatalf("a rejected write or a read pruned files: %v", err)
	}
}
