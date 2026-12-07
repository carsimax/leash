package cli

import (
	"errors"
	"fmt"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// managedAssetProvenanceRefusal opens the refusal for managed reviewer assets
// written from a different set of embedded assets than this binary carries.
const managedAssetProvenanceRefusal = "managed reviewer assets are outdated; run `lsh sync`"

// managedAssetProvenance compares the managed-asset digest recorded at install
// or sync time with the digest of the assets embedded in this binary.
type managedAssetProvenance struct {
	installedDigest string
	expectedDigest  string
	diagnosed       bool
}

// managedAssetDigest is the digest of the embedded managed assets: their
// paths and bytes only, never build metadata.
func managedAssetDigest() (string, error) {
	digest, err := assets.ManagedDigest()
	if err != nil {
		return "", fmt.Errorf("derive managed asset digest: %w", err)
	}
	return digest, nil
}

// checkManagedReviewerAssets diagnoses the installed managed assets. Nothing
// is diagnosed when no home, no readable state or no recorded digest exists.
func checkManagedReviewerAssets() managedAssetProvenance {
	home, err := osUserHomeDir()
	if err != nil {
		return managedAssetProvenance{}
	}
	installed, err := state.Read(home)
	if err != nil || installed.ManagedAssetDigest == "" {
		return managedAssetProvenance{}
	}
	expected, err := managedAssetDigest()
	if err != nil {
		expected = ""
	}
	return managedAssetProvenance{installedDigest: installed.ManagedAssetDigest, expectedDigest: expected, diagnosed: true}
}

// stale reports a diagnosed digest that differs, byte for byte, from this
// binary's, or that cannot be compared because this binary's is underivable.
func (p managedAssetProvenance) stale() bool {
	return p.diagnosed && (p.expectedDigest == "" || p.installedDigest != p.expectedDigest)
}

// staleAssetIdentities names the installed digest when it is stale and known.
func (p managedAssetProvenance) staleAssetIdentities() []string {
	if !p.stale() || p.installedDigest == "" {
		return nil
	}
	return []string{p.installedDigest}
}

// refusal states both digests in the outdated-assets refusal.
func (p managedAssetProvenance) refusal() error {
	recorded := p.installedDigest
	if recorded == "" {
		recorded = "unknown"
	}
	expected := p.expectedDigest
	if expected == "" {
		expected = "an underivable digest"
	}
	return fmt.Errorf("%s (recorded digest %s, this binary embeds %s)", managedAssetProvenanceRefusal, recorded, expected)
}

// authorizeManagedReviewerAssets refuses authority-mutating review work while
// the installed managed assets are stale. It only reads.
func authorizeManagedReviewerAssets() error {
	provenance := checkManagedReviewerAssets()
	// guard:population managed-asset-provenance fail-closed: a recorded digest that differs from the embedded one, or one that cannot be compared, refuses
	if !provenance.stale() {
		return nil
	}
	return reviewPreflightRefusalWithContinuation(reviewPreflightManagedAssetsReason, provenance.refusal(), managedAssetsContinuation("", provenance.staleAssetIdentities()))
}

// withPlainReviewContinuation appends the runnable continuation command of a
// typed preflight refusal to err's text, keeping err unwrappable.
func withPlainReviewContinuation(err error) error {
	var preflight *reviewIntegrationPreflightError
	if err == nil || !errors.As(err, &preflight) || preflight.continuation == nil || preflight.continuation.Command == "" {
		return err
	}
	return fmt.Errorf("%w; continue with: %s", err, preflight.continuation.Command)
}
