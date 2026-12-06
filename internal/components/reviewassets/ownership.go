package reviewassets

import (
	"encoding/json"

	"github.com/gentleman-programming/gentle-ai/v5/internal/managedownership"
)

// OwnershipLedgerFilename is the ledger's name inside the agents directory.
const OwnershipLedgerFilename = ".lsh-native-agent-ownership.json"

// ownershipLedger maps each agent file lsh wrote to the SHA-256 of the bytes
// it wrote. It is declared here, and not aliased, so JSON decode errors name
// this package's type.
type ownershipLedger struct {
	Version int               `json:"version"`
	Files   map[string]string `json:"files"`
}

// owns reports whether data is the unmodified copy lsh recorded under name.
// Matching bytes without an entry are a user's file, never adopted.
func (l ownershipLedger) owns(name string, data []byte) bool {
	recorded, ok := l.Files[name]
	return ok && recorded == managedownership.Hash(data)
}

// encode returns the ledger file: indented JSON with sorted names and one
// trailing newline.
func (l ownershipLedger) encode() ([]byte, error) {
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
