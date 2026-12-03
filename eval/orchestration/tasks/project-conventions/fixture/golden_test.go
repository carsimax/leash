package fixture

import (
	"flag"
	"os"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

func TestGreetingGolden(t *testing.T) {
	got := Greeting("Ana") + "\n"
	path := "testdata/greeting.golden"
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != got {
		t.Errorf("greeting = %q, golden = %q", got, want)
	}
}
