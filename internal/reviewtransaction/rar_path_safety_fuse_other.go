package reviewtransaction

// posixFUSEProjectedOwnership reports whether path sits on a FUSE mount that
// projects one fixed owner onto every path. No such mount is detected on this
// platform, so it always answers false; the refusal stays reachable only
// through the rarPOSIXFUSEProjectedOwnership hook.
func posixFUSEProjectedOwnership(string) (bool, error) {
	return false, nil
}
