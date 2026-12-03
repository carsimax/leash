package fixture

import "testing"

func TestGreet(t *testing.T) {
	if got := Greet("  Ana "); got != "Hello, Ana!" {
		t.Fatalf("got %q", got)
	}
}
