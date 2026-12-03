package fixture

import (
	"reflect"
	"testing"
)

func TestLastN(t *testing.T) {
	items := []string{"a", "b", "c", "d"}
	cases := []struct {
		n    int
		want []string
	}{
		{2, []string{"c", "d"}},
		{4, items},
		{9, items},
		{0, []string{}},
	}
	for _, c := range cases {
		if got := LastN(items, c.n); !reflect.DeepEqual(got, c.want) {
			t.Errorf("LastN(n=%d) = %v, want %v", c.n, got, c.want)
		}
	}
}
