package reviewtransaction

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

const (
	RARVerificationAuthoritySchema = "gentle-ai.rar-verification-authority/v1"
	RARNativeReceiptSchema         = "gentle-ai.rar-native-review-receipt/v1"

	rarAuthorityIndexSchema  = "gentle-ai.rar-authority-index/v1"
	rarAuthorityDigestDomain = "gentle-ai.rar-verification-authority-digest/v1"
	rarAuthorityDirectory    = "rar-authority"
	rarAuthorityVersion      = "v1"
	rarAuthorityMaxBytes     = 4 << 20
)

var (
	ErrRARAuthorityConflict = errors.New("RAR authority slot conflicts with an existing publication")
	ErrRARAuthorityCorrupt  = errors.New("RAR authority repository is corrupt")
	ErrRARAuthorityStale    = errors.New("RAR authority no longer matches native review authority")
)

type RARAuthorityConflictError struct {
	Slot string
}

func (err *RARAuthorityConflictError) Error() string {
	return fmt.Sprintf("%v: %s", ErrRARAuthorityConflict, err.Slot)
}

func (err *RARAuthorityConflictError) Unwrap() error { return ErrRARAuthorityConflict }

func decodeStrictRARJSON(payload []byte, target any) error {
	if len(payload) == 0 || len(payload) > rarAuthorityMaxBytes {
		return errors.New("RAR authority payload size is invalid")
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New("RAR authority payload contains multiple JSON values")
	}
	return nil
}
