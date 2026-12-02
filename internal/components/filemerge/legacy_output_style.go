package filemerge

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
)

// legacyGentlemanStyleDigests are the SHA-256 digests of every gentleman.md
// output style gentle-ai ever shipped (git history of
// internal/assets/claude/output-style-gentleman.md).
var legacyGentlemanStyleDigests = map[string]bool{
	"bb8e334a38f6a8981b10904ccf0c73b7705bcb98f60f7358db34102e1a7cb4ba": true,
	"18fe2612ef301ae57c7224d65ea49ff04827861798659adfaca6b6128fc108cf": true,
	"1cbda48ec9bb866a226f66c77dc94d25af563da6c75b95f39d096f346e3823f5": true,
	"2a219f4e5cc0f37721f9917fded03eaa21eb49e222cae798a5d125fbf1ea3958": true,
	"4cbaf2dd5996a758b4e6224c2908966fe337d1df936a429f976bb0e6b9f5fdf7": true,
	"5479d6093b46dd102bed86a62522f8ba8ae1b67bd394a9020ac82298eaa1ba32": true,
	"588783d9c15d902338a4f11b0f7914cb41ea6789e3ded6a74b5386a07acea6bf": true,
	"69e0a457cf67425ee5af6a6526dd895697f7892b77a312bb40371baeeafa633b": true,
	"6b18eacf4cdccc03550674af8110c005cf1fedecc2236a02c9b307d77c7b0135": true,
	"89c1518559b5ad338dba700444250f7677f7f29e8ef44e0514f5c7ca8db3e3a8": true,
	"9b0a9ba10cdba5b4c109b6adb1b45fcf132dbfd33e9b8ca0ab5c0969415503d1": true,
	"cb7c68777762f8a95920587b2596e02384aaba5cfb5139bb4a81dec2d8608be1": true,
}

// IsLegacyGentlemanStyle reports whether path holds a formerly managed
// gentleman.md; missing or user-edited files report false.
func IsLegacyGentlemanStyle(path string) (bool, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	sum := sha256.Sum256(raw)
	return legacyGentlemanStyleDigests[hex.EncodeToString(sum[:])], nil
}
