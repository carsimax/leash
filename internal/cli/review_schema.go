package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	reviewschemas "github.com/gentleman-programming/gentle-ai/v5/contracts/review-integration/v2/schemas"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// reviewResultDryRunResponseSchema is the published
// capture-result-dry-run.schema.json document.
const reviewResultDryRunResponseSchema = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://lsh.dev/contracts/review-integration/v2/schemas/capture-result-dry-run.schema.json",
  "title": "lsh capture-result admission dry run",
  "type": "object",
  "additionalProperties": false,
  "required": ["schema", "operation", "validation", "lineage_id", "lens", "selected_order", "subject_hash"],
  "properties": {
    "schema": {"const": "lsh.review-capture-result-dry-run/v1"},
    "operation": {"const": "review/capture-result"},
    "validation": {"const": "accepted"},
    "lineage_id": {"type": "string", "pattern": "^[a-z0-9]+(?:-[a-z0-9]+)*$"},
    "lens": {"enum": ["risk", "resilience", "readability", "reliability", "review-risk", "review-resilience", "review-readability", "review-reliability"]},
    "selected_order": {"type": "integer", "minimum": 0, "maximum": 3},
    "subject_hash": {"$ref": "#/$defs/sha256"},
    "admission_decision": {"const": "completed"}
  },
  "$defs": {
    "sha256": {"type": "string", "pattern": "^sha256:[0-9a-f]{64}$"}
  }
}`

// reviewInputSchemas maps every name `lsh review schema` serves to its
// document.
func reviewInputSchemas() map[string]string {
	return map[string]string{
		"reviewer":               reviewtransaction.ReviewerResultSchema,
		"capture-result-dry-run": reviewResultDryRunResponseSchema,
		reviewIntendedUntrackedSelectionSchemaName: reviewschemas.IntendedUntrackedSelection(),
		"refuter":   reviewerprovider.RefuterResultSchema,
		"validator": reviewerprovider.TargetedValidatorResultSchema,
	}
}

// reviewSchemaNames lists the served names, sorted and comma-joined.
func reviewSchemaNames(schemas map[string]string) string {
	names := make([]string, 0, len(schemas))
	for name := range schemas {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// RunReviewSchema prints one input JSON schema.
func RunReviewSchema(args []string, stdout io.Writer) error {
	schemas := reviewInputSchemas()
	names := reviewSchemaNames(schemas)
	if len(args) != 1 {
		return fmt.Errorf("review schema requires exactly one of: %s", names)
	}
	name := args[0]
	if name == "--help" || name == "-h" {
		_, err := fmt.Fprintf(stdout, "Usage: lsh review schema <name>\n\nEmit one input schema, with a working example where the schema carries one.\n\nAccepted names: %s\n", names)
		return err
	}
	document, ok := schemas[name]
	if !ok {
		return fmt.Errorf("unknown review schema %q; accepted names are: %s", name, names)
	}
	var value any
	if err := json.Unmarshal([]byte(document), &value); err != nil {
		return err
	}
	return encodeReviewJSON(stdout, value)
}
