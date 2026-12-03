package fixture

// LastN returns the last n items of items. If n exceeds len(items) it returns
// all of them; if n <= 0 it returns an empty slice.
func LastN(items []string, n int) []string {
	if n <= 0 {
		return []string{}
	}
	if n > len(items) {
		return items
	}
	return items[len(items)-n+1:]
}
