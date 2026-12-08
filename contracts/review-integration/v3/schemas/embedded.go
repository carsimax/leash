// Package reviewschemasv3 embeds schema set v3 of the review-integration
// documents. The set is versioned on its own: it describes wire contract
// lsh.review-integration/v2.
package reviewschemasv3

import (
	"embed"
	"sort"
	"strings"
)

// IDBase prefixes the $id of every document in the set. The .invalid domain
// is reserved, so the identifiers never point at a real host.
const IDBase = "https://leash.invalid/schemas/review/v3/"

const documentSuffix = ".schema.json"

//go:embed *.schema.json
var documents embed.FS

// Document returns the text of the named document, given without the
// .schema.json suffix, and whether it exists.
func Document(name string) (string, bool) {
	if name == "" || strings.ContainsAny(name, "/\\") {
		return "", false
	}
	payload, err := documents.ReadFile(name + documentSuffix)
	if err != nil {
		return "", false
	}
	return string(payload), true
}

// Names lists every document in the set, sorted, without the .schema.json
// suffix.
func Names() []string {
	entries, err := documents.ReadDir(".")
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if name, ok := strings.CutSuffix(entry.Name(), documentSuffix); ok && !entry.IsDir() {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}
