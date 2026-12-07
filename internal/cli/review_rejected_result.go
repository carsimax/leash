package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

const (
	reviewRejectedResultSchema  = "lsh.review-rejected-result/v1"
	reviewRejectedResultDirName = "rejected-results"
)

// reviewRejectedResultMeta names one refused reviewer payload.
type reviewRejectedResultMeta struct {
	LineageID string
	Lens      string
	Attempt   int
	Reason    string
}

// reviewRejectedResultEnvelope is the one-line file a refused payload is
// preserved in, outside the authority store.
type reviewRejectedResultEnvelope struct {
	Schema     string `json:"schema"`
	LineageID  string `json:"lineage_id"`
	Lens       string `json:"lens"`
	Attempt    int    `json:"attempt"`
	Reason     string `json:"reason"`
	RawSHA256  string `json:"raw_sha256"`
	CapturedAt string `json:"captured_at"`
	Raw        string `json:"raw"`
}

// writeReviewRejectedResult preserves raw under the Git common directory of
// root and returns the file path.
func writeReviewRejectedResult(ctx context.Context, root string, meta reviewRejectedResultMeta, raw []byte) (string, error) {
	lease, err := reviewtransaction.OpenRepositoryIdentityLease(ctx, root)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(raw)
	rawHex := hex.EncodeToString(digest[:])
	dir := filepath.Join(lease.Identity().GitCommonDir, "lsh", reviewRejectedResultDirName, reviewRejectedResultPathComponent(meta.LineageID))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	envelope := reviewRejectedResultEnvelope{
		Schema: reviewRejectedResultSchema, LineageID: meta.LineageID, Lens: meta.Lens, Attempt: meta.Attempt,
		Reason: meta.Reason, RawSHA256: rawHex, CapturedAt: time.Now().UTC().Format(time.RFC3339), Raw: string(raw),
	}
	payload, err := json.Marshal(envelope)
	if err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s-%d-%s.json", reviewRejectedResultPathComponent(meta.Lens), meta.Attempt, rawHex[:12])
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, append(payload, '\n'), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// reviewRejectedResultClause names the preserved payload for a refusal, or is
// empty when nothing could be preserved.
func reviewRejectedResultClause(ctx context.Context, root string, meta reviewRejectedResultMeta, raw []byte) string {
	path, err := writeReviewRejectedResult(ctx, root, meta, raw)
	if err != nil {
		return ""
	}
	return "; the rejected reviewer payload was preserved at " + path
}

// r6RejectedResultPreserver is the preserve callback of the corrective retry:
// it writes each refused payload of lens under root and returns its clause.
func r6RejectedResultPreserver(root, lineage, lens string) func(context.Context, int, error, []byte) string {
	return func(ctx context.Context, attempt int, admission error, raw []byte) string {
		return reviewRejectedResultClause(ctx, root, reviewRejectedResultMeta{
			LineageID: lineage, Lens: lens, Attempt: attempt, Reason: admission.Error(),
		}, raw)
	}
}

// reviewRejectedResultPathComponent keeps [A-Za-z0-9._-] and replaces every
// other rune with an underscore; an empty value is "unknown".
func reviewRejectedResultPathComponent(value string) string {
	if value == "" {
		return "unknown"
	}
	var component strings.Builder
	for _, char := range value {
		if r6PathComponentRune(char) {
			component.WriteRune(char)
		} else {
			component.WriteByte('_')
		}
	}
	return component.String()
}

func r6PathComponentRune(char rune) bool {
	return char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' ||
		char == '.' || char == '_' || char == '-'
}
