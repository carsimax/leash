package storage

import "strconv"

const (
	kib = 1 << 10
	mib = 1 << 20
	gib = 1 << 30
)

// FormatBytes renders a byte count in 1024-based units with one decimal,
// matching the Engram CLI. GiB is the largest unit; counts below 1 KiB,
// negative ones included, are printed as whole bytes.
func FormatBytes(n int64) string {
	var unit float64
	var suffix string
	switch {
	case n >= gib:
		unit, suffix = gib, " GiB"
	case n >= mib:
		unit, suffix = mib, " MiB"
	case n >= kib:
		unit, suffix = kib, " KiB"
	default:
		return strconv.FormatInt(n, 10) + " B"
	}
	// Large enough for the widest value (MaxInt64 is "8589934592.0 GiB"), so
	// the returned string is the only allocation.
	buf := make([]byte, 0, 24)
	buf = strconv.AppendFloat(buf, float64(n)/unit, 'f', 1, 64)
	return string(append(buf, suffix...))
}
