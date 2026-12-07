package reviewtransaction

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompatCommittedLegacyRepairRecordsStayOpaqueHistory(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	base, _, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		t.Fatalf("reviewAuthorityRoot: %v", err)
	}
	const entryName = "legacy-alias-old-20260101T000000Z"
	quarantineRoot := filepath.Join(base, "quarantine")
	quarantine := filepath.Join(quarantineRoot, entryName)
	if err := os.MkdirAll(filepath.Join(quarantine, "residue"), 0o755); err != nil {
		t.Fatalf("create quarantine residue: %v", err)
	}

	malformedFreeze := `{"lineage_id":"legacy-old","operation":"review/freeze-findings"}`
	aliasRepair := `{"lineage_id":"legacy-old","head_revision":"sha256:` + strings.Repeat("a", 64) +
		`","disposition":"quarantine-approved-historical-alias","operations":["review/validate-fix"]}`
	fixScopeQuarantine := `{"lineage_id":"legacy-old","anomalies":[{"code":"complete_fix_scope_expansion"}]}`
	payload := []byte(`{"schema":"lsh.review-reclaim-record/v1","status":"committed","lineage_id":"legacy-old",` +
		`"reason":"retire","actor":"maintainer@example.com","reclaimed_at":"2026-01-01T00:00:00Z",` +
		`"source_path":"/gone","quarantine_path":"` + filepath.ToSlash(quarantine) + `","residue":["HEAD"],` +
		`"malformed_legacy_freeze":` + malformedFreeze + `,` +
		`"legacy_alias_repair":` + aliasRepair + `,` +
		`"legacy_fix_scope_quarantine":` + fixScopeQuarantine + `}` + "\n")
	recordPath := filepath.Join(quarantine, "reclaim-record.json")
	if err := os.WriteFile(recordPath, payload, 0o644); err != nil {
		t.Fatalf("write reclaim record: %v", err)
	}

	var record CompactReclaimRecord
	if err := json.Unmarshal(payload, &record); err != nil {
		t.Fatalf("decode reclaim record: %v", err)
	}
	if record.Status != CompactReclaimCommitted {
		t.Fatalf("Status = %q, want %q", record.Status, CompactReclaimCommitted)
	}
	if record.LineageID != "legacy-old" {
		t.Fatalf("LineageID = %q, want legacy-old", record.LineageID)
	}
	if len(record.LegacyAliasRepair) == 0 || len(record.MalformedLegacyFreeze) == 0 || len(record.LegacyFixScopeQuarantine) == 0 {
		t.Fatalf("raw history fields lost: alias=%q freeze=%q fix-scope=%q",
			record.LegacyAliasRepair, record.MalformedLegacyFreeze, record.LegacyFixScopeQuarantine)
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		t.Fatalf("encode reclaim record: %v", err)
	}
	for _, raw := range []string{aliasRepair, malformedFreeze, fixScopeQuarantine} {
		if !bytes.Contains(encoded, []byte(raw)) {
			t.Fatalf("re-encoded record lost proof bytes %s:\n%s", raw, encoded)
		}
	}
	if !quarantineDirectoryLineageMatches(quarantineRoot, entryName, "legacy-old") {
		t.Fatalf("quarantine directory %s does not match lineage legacy-old", entryName)
	}

	approvedCompactFixture(t, repo, "legacy-history-live")
	abandonRecord, _ := pristineReviewingFixture(t, repo, "legacy-history-abandon")
	if _, err := abandonAuthorized(t, ctx, repo, abandonFixtureRequest(abandonRecord)); err != nil {
		t.Fatalf("abandon beside legacy history: %v", err)
	}
	report, err := InventoryAuthority(ctx, repo)
	if err != nil {
		t.Fatalf("InventoryAuthority: %v", err)
	}
	if !report.Complete || !report.Authoritative {
		t.Fatalf("inventory complete=%t authoritative=%t, want both true", report.Complete, report.Authoritative)
	}
	after, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatalf("re-read reclaim record: %v", err)
	}
	if !bytes.Equal(after, payload) {
		t.Fatalf("reclaim record changed on disk:\nbefore %s\nafter  %s", payload, after)
	}
}

func TestCompatReclaimRecordPreservesClassifiedRepairAudit(t *testing.T) {
	cases := []struct {
		name  string
		field string
	}{
		{
			name: "well-formed",
			field: `{"schema":"lsh.review-classified-authority-repair-audit/v1","route":"classified_authority_repair",` +
				`"assessment":{"schema":"lsh.review-authority-repair-assessment/v1","status":"eligible","counts":{"lineages":1}},` +
				`"assessment_digest":"sha256:dd","request_digest":"sha256:ee"}`,
		},
		{name: "malformed", field: `"not-an-object"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payload := []byte(`{"schema":"lsh.review-reclaim-record/v1","status":"committed","lineage_id":"old",` +
				`"classified_authority_repair":` + tc.field + `}`)
			var record CompactReclaimRecord
			if err := json.Unmarshal(payload, &record); err != nil {
				t.Fatalf("%s: decode: %v", tc.name, err)
			}
			if string(record.ClassifiedAuthorityRepair) != tc.field {
				t.Fatalf("%s: ClassifiedAuthorityRepair = %s, want %s", tc.name, record.ClassifiedAuthorityRepair, tc.field)
			}
			encoded, err := json.Marshal(record)
			if err != nil {
				t.Fatalf("%s: encode: %v", tc.name, err)
			}
			if !bytes.Contains(encoded, []byte(`"classified_authority_repair":`+tc.field)) {
				t.Fatalf("%s: re-encoded record lost the audit bytes:\n%s", tc.name, encoded)
			}
		})
	}
}
