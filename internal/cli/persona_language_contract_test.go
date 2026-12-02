package cli

import "testing"

func TestNormalizePersonaAcceptsCanonicalPersonas(t *testing.T) {
	for _, value := range []string{"", "gentleman", "neutral", "custom"} {
		if _, err := normalizePersona(value); err != nil {
			t.Fatalf("normalizePersona(%q) error = %v", value, err)
		}
	}
}
