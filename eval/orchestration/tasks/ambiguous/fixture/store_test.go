package fixture

import "testing"

func TestStore(t *testing.T) {
	s := NewStore()
	s.Set("a", "1")
	if v, ok := s.Get("a"); !ok || v != "1" {
		t.Fatalf("got %q %v", v, ok)
	}
}
