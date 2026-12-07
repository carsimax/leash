package reviewtransaction

import "golang.org/x/sys/unix"

// darwinOSearch is the Darwin O_SEARCH open mode: the O_EXEC bit (0x40000000)
// combined with O_DIRECTORY. golang.org/x/sys/unix has no Darwin name for it,
// so it is spelled out numerically here.
const darwinOSearch = 0x40000000 | unix.O_DIRECTORY

// secureDirectoryOpenFlags returns the flags used to open every directory of
// the lock walk: search-only, directory-only and close-on-exec. Since macOS 13
// such an open needs execute permission only, so a 0111 ancestor is usable.
func secureDirectoryOpenFlags() int {
	// guard:population darwin-search-ancestor too-tight: a directory the caller may only search, not read, is still a legitimate ancestor of a lock file, so the walk opens it for search alone
	return darwinOSearch | unix.O_CLOEXEC
}
