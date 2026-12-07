package reviewtransaction

// secureOpenLocalStoreLockBeforeOpen is a test hook. When set, it runs with the
// lock path exactly as the caller spelled it, before any path resolution, so a
// test can swap the file system underneath the open.
var secureOpenLocalStoreLockBeforeOpen func(string)

func runSecureOpenLocalStoreLockBeforeOpen(path string) {
	if hook := secureOpenLocalStoreLockBeforeOpen; hook != nil {
		hook(path)
	}
}
