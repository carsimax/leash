package state_test

import (
	"slices"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// legacyComponentIDs are kept on read for historical restore but are not in the catalog.
var legacyComponentIDs = []model.ComponentID{model.ComponentSDD, model.ComponentGGA, model.ComponentContext7}

func TestKnownComponentIDsMatchCatalogPlusLegacy(t *testing.T) {
	assertParity(t, state.KnownComponentIDs())
}

// The check must catch a known set missing a catalog ID or holding a stray one.
func TestKnownComponentParityCheckDetectsDrift(t *testing.T) {
	full := state.KnownComponentIDs()
	missing := slices.DeleteFunc(slices.Clone(full), func(c model.ComponentID) bool { return c == model.ComponentSkills })
	if got := parityErrors(missing); len(got) == 0 {
		t.Error("parity check accepted a set missing a catalog ID")
	}
	if got := parityErrors(append(slices.Clone(full), "opencode-gentle-logo")); len(got) == 0 {
		t.Error("parity check accepted a stray non-catalog ID")
	}
}

func assertParity(t *testing.T, known []model.ComponentID) {
	t.Helper()
	for _, e := range parityErrors(known) {
		t.Error(e)
	}
}

func parityErrors(known []model.ComponentID) []string {
	var errs []string
	cat := map[model.ComponentID]bool{}
	for _, c := range catalog.MVPComponents() {
		cat[c.ID] = true
		if !slices.Contains(known, c.ID) {
			errs = append(errs, "catalog component "+string(c.ID)+" missing from state known set (would be dropped on read)")
		}
	}
	for _, k := range known {
		if !cat[k] && !slices.Contains(legacyComponentIDs, k) {
			errs = append(errs, "state known set holds "+string(k)+", neither catalog nor documented legacy")
		}
	}
	return errs
}
