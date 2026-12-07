package reviewtransaction

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

const compactTerminalConsumptionSchema = "lsh.review-terminal-consumption/v1"

// cbTerminalConsumptionMaxBytes is the largest fact file the reader accepts.
const cbTerminalConsumptionMaxBytes = 4096

// compactTerminalConsumption is the inert per-target tombstone written before
// an approved authority is burned. It holds no token, revision or receipt.
type compactTerminalConsumption struct {
	Schema     string `json:"schema"`
	Repository string `json:"repository"`
	Target     string `json:"target"`
	Lineage    string `json:"lineage"`
}

// compactTerminalRepository is the plain digest of the worktree root path.
func compactTerminalRepository(root string) string {
	sum := sha256.Sum256([]byte(root))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// compactTerminalConsumptionPath names the fact file for one repository and
// target under the authority root.
func compactTerminalConsumptionPath(base, root, target string) string {
	key := sha256.Sum256([]byte(compactTerminalRepository(root) + "\n" + target))
	return filepath.Join(base, "terminal-consumption", "v1", hex.EncodeToString(key[:])+".json")
}

// prepareCompactTerminalConsumption publishes the fact for the record's
// current target. The file has no trailing newline.
func prepareCompactTerminalConsumption(base, root string, record CompactRecord) error {
	fact := compactTerminalConsumption{
		Schema:     compactTerminalConsumptionSchema,
		Repository: compactTerminalRepository(root),
		Target:     record.State.CurrentSnapshot.Identity,
		Lineage:    record.State.LineageID,
	}
	payload, err := json.Marshal(fact)
	if err != nil {
		return err
	}
	path := compactTerminalConsumptionPath(base, root, fact.Target)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeAtomic(path, payload, 0o644)
}

// CompactTargetConsumed reports whether the target was acknowledged and its
// authority burned in this repository.
func CompactTargetConsumed(ctx context.Context, repo, target string) (bool, error) {
	defer StartStatusPhase(ctx, StatusPhasePredecessorConsumptionAncestry)()
	if !validSHA256(target) {
		return false, errors.New("terminal consumption requires a canonical target identity") // refusal:by-design world-action: the caller must pass the canonical identity of a frozen target
	}
	base, root, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		return false, err
	}
	return compactTargetConsumedAtRoot(base, root, target)
}

// compactTargetConsumedAtRoot reads the fact for the target. A fact is inert
// while its lineage directory still exists.
func compactTargetConsumedAtRoot(base, root, target string) (bool, error) {
	path := compactTerminalConsumptionPath(base, root, target)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Size() > cbTerminalConsumptionMaxBytes {
		return false, errors.New("invalid terminal consumption evidence") // refusal:by-design human-authority: a tampered tombstone needs a maintainer to decide what it should say
	}
	payload, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	var fact compactTerminalConsumption
	if json.Unmarshal(payload, &fact) != nil || fact.Schema != compactTerminalConsumptionSchema ||
		fact.Repository != compactTerminalRepository(root) || fact.Target != target || validateLineageID(fact.Lineage) != nil {
		return false, errors.New("terminal consumption evidence does not bind this repository and target") // refusal:by-design human-authority: a foreign tombstone needs a maintainer to decide whether it belongs here
	}
	if _, err := os.Lstat(filepath.Join(base, "v2", fact.Lineage)); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return true, nil
		}
		return false, err
	}
	return false, nil
}
