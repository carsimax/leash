package reviewtransaction

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Vocabulary of the private review authority ("RAR") tree kept under the Git
// common directory.
const (
	RARVerificationAuthoritySchema = "lsh.rar-verification-authority/v1"
	RARNativeReceiptSchema         = "lsh.rar-native-review-receipt/v1"

	rarAuthorityIndexSchema  = "lsh.rar-authority-index/v1"
	rarAuthorityDigestDomain = "lsh.rar-verification-authority-digest/v1"
	rarAuthorityDirectory    = "rar-authority"
	rarAuthorityVersion      = "v1"
	rarAuthorityMaxBytes     = 4 << 20
)

var (
	ErrRARAuthorityConflict = errors.New("RAR authority slot conflicts with an existing publication")
	ErrRARAuthorityCorrupt  = errors.New("RAR authority repository is corrupt")
	ErrRARAuthorityStale    = errors.New("RAR authority no longer matches native review authority")
)

// RARAuthorityConflictError reports an immutable slot that already holds
// different bytes.
type RARAuthorityConflictError struct {
	Slot string
}

func (err *RARAuthorityConflictError) Error() string {
	return fmt.Sprintf("%v: %s", ErrRARAuthorityConflict, err.Slot)
}

func (err *RARAuthorityConflictError) Unwrap() error { return ErrRARAuthorityConflict }

// decodeStrictRARJSON decodes exactly one JSON value of bounded size into
// target, refusing unknown fields and any trailing value.
func decodeStrictRARJSON(payload []byte, target any) error {
	if len(payload) == 0 || len(payload) > rarAuthorityMaxBytes {
		return errors.New("RAR authority payload size is invalid")
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		return errors.New("RAR authority payload contains multiple JSON values")
	}
	return nil
}
