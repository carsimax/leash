package fixture

import "testing"

func TestReverse(t *testing.T) {
	if got := Reverse("abc"); got != "cba" {
		t.Fatalf("got %q", got)
	}
}

func TestAbs(t *testing.T) {
	if got := Abs(-3); got != 3 {
		t.Fatalf("got %d", got)
	}
}
