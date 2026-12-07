package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const compatConsentReason = "Review can help detect execution issues in these changes."

func TestReviewConsentEnvelopeSerializedBytesUnchanged(t *testing.T) {
	rows := []struct {
		name string
		path string
	}{
		{name: "v2 consent", path: filepath.Join("..", "..", "contracts", "review-integration", "v2", "fixtures", "consent.fixture.json")},
		{name: "v2.1 consent-v3", path: filepath.Join("..", "..", "contracts", "review-integration", "v2", "fixtures", "consent-v3.fixture.json")},
		{name: "v2.1 consent-v3 with session choice", path: filepath.Join("testdata", "consent-v3-session.fixture.json")},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			raw, err := os.ReadFile(row.path)
			if err != nil {
				t.Fatalf("read %s: %v", row.path, err)
			}
			decoder := json.NewDecoder(bytes.NewReader(raw))
			decoder.DisallowUnknownFields()
			var result ReviewIntegrationConsentResult
			if err := decoder.Decode(&result); err != nil {
				t.Fatalf("strict decode %s: %v", row.path, err)
			}
			if err := result.Validate(); err != nil {
				t.Fatalf("consent Validate: %v", err)
			}
			if result.Reason != compatConsentReason {
				t.Fatalf("reason = %q, want %q", result.Reason, compatConsentReason)
			}
			if strings.Contains(result.Reason, "/") {
				t.Fatalf("reason contains a slash: %q", result.Reason)
			}
			encoded, err := json.MarshalIndent(result, "", "  ")
			if err != nil {
				t.Fatalf("re-encode consent: %v", err)
			}
			encoded = append(encoded, '\n')
			if !bytes.Equal(encoded, raw) {
				t.Fatalf("re-encoded consent differs from the released bytes\n--- got ---\n%s\n--- want ---\n%s", encoded, raw)
			}
		})
	}
}

func TestNegotiatedConsentEnvelopeBindsTheDeclaredRuntimeIdentity(t *testing.T) {
	for _, agent := range []string{"claude-code"} {
		t.Run(agent, func(t *testing.T) {
			reviewEnabledHome(t)
			repo := initReviewCLIRepo(t)
			stubReviewConsole(t, false, "")
			writeReviewStartCandidate(t, repo, "scripts/deploy.sh", "echo deploy\n", 0o644)

			output := runConsentRelayStart(t, boundNegotiatedStartArgs(t, []string{
				"start", "--contract", ReviewIntegrationContractV2,
				"--agent", agent,
				"--cwd", repo,
				"--lineage", "review-consent-runtime-" + agent,
				"--consent", "relay",
			}))
			question := decodeConsentQuestion(t, output.Bytes())
			if err := question.Validate(); err != nil {
				t.Fatalf("consent question Validate: %v", err)
			}
			if question.Schema != ReviewIntegrationConsentSchemaV3 {
				t.Fatalf("schema = %q, want %q", question.Schema, ReviewIntegrationConsentSchemaV3)
			}
			if question.Contract != ReviewIntegrationContractV2 {
				t.Fatalf("contract = %q, want %q", question.Contract, ReviewIntegrationContractV2)
			}
			if question.Agent != agent {
				t.Fatalf("agent = %q, want %q", question.Agent, agent)
			}
			for i, choice := range question.Choices {
				if !strings.Contains(choice.Invocation, "--agent "+agent) {
					t.Fatalf("choice %d invocation does not bind the agent: %q", i, choice.Invocation)
				}
			}
		})
	}
}

func compatReadConsentV3Fixture(t *testing.T) ReviewIntegrationConsentResult {
	t.Helper()
	var result ReviewIntegrationConsentResult
	if err := json.Unmarshal(compatReadContract(t, "v2", "fixtures", "consent-v3.fixture.json"), &result); err != nil {
		t.Fatalf("decode consent-v3 fixture: %v", err)
	}
	return result
}

func TestConsentValidateRejectsUnknownOrEmptyRuntimeIdentity(t *testing.T) {
	base := compatReadConsentV3Fixture(t)
	for _, tc := range []struct {
		name  string
		agent string
	}{
		{name: "unknown runtime", agent: "not-a-real-runtime"},
		{name: "empty runtime", agent: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate := base
			candidate.Agent = tc.agent
			if err := candidate.Validate(); err == nil {
				t.Fatalf("Validate accepted runtime %q", tc.agent)
			}
		})
	}
}

func TestConsentValidateAcceptsHistoricalShapes(t *testing.T) {
	for _, path := range []string{
		"../../contracts/review-integration/v2/fixtures/consent.fixture.json",
	} {
		t.Run(path, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.FromSlash(path))
			if err != nil {
				t.Fatalf("read %s: %v", path, err)
			}
			var result ReviewIntegrationConsentResult
			if err := json.Unmarshal(raw, &result); err != nil {
				t.Fatalf("decode %s: %v", path, err)
			}
			if err := result.Validate(); err != nil {
				t.Fatalf("historical consent Validate: %v", err)
			}
		})
	}
}
