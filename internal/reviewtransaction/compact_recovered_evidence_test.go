package reviewtransaction

import (
	"reflect"
	"testing"
)

func TestCompactRecoveredEvidenceOwnsOnlyAccountingReferences(t *testing.T) {
	typeOfEvidence := reflect.TypeOf(CompactRecoveredEvidence{})
	for _, field := range []string{
		"SourceCorrectionAttempt",
		"TargetedValidationRequest",
		"ReviewEvidenceHash",
		"SuccessorTargetIdentity",
	} {
		if _, found := typeOfEvidence.FieldByName(field); found {
			t.Fatalf("recovered evidence still owns forbidden copied field %q", field)
		}
	}
	for _, field := range []string{"PredecessorTargetIdentity", "AdmittedRoleReferences"} {
		if _, found := typeOfEvidence.FieldByName(field); !found {
			t.Fatalf("recovered evidence is missing accounting field %q", field)
		}
	}
	typeOfReference := reflect.TypeOf(CompactRecoveredEvidenceReference{})
	for _, field := range []string{"Role", "Lens", "SelectedOrder", "TargetIdentity", "CapturePhaseRevision", "RequestHash", "ArtifactDigest"} {
		if _, found := typeOfReference.FieldByName(field); !found {
			t.Fatalf("recovered evidence reference is missing binding field %q", field)
		}
	}
	for _, field := range []string{"Value", "Path", "Digest", "ResultHash"} {
		if _, found := typeOfReference.FieldByName(field); found {
			t.Fatalf("recovered evidence reference owns forbidden payload or duplicate digest field %q", field)
		}
	}
}

func TestCompactRecoveredEvidenceReferencesRejectNonCanonicalBindings(t *testing.T) {
	predecessor, evidence, request := accountingRecoveryReferenceFixture(t)
	if err := validateCompactRecoveredEvidenceReferences(predecessor, evidence); err != nil {
		t.Fatalf("valid accounting references: %v", err)
	}
	rebuilt, err := rebuildCompactRecoveredTargetedValidationRequest(predecessor, evidence)
	if err != nil {
		t.Fatalf("rebuild targeted validation request: %v", err)
	}
	if !reflect.DeepEqual(rebuilt, request) || rebuilt.ExpectedRevision != predecessor.CapturePhaseRevision {
		t.Fatalf("recovered request = %#v, want frozen Pn-bound request %#v", rebuilt, request)
	}
	liveRevision, err := CompactRevisionForState(predecessor)
	if err != nil || rebuilt.ExpectedRevision == liveRevision {
		t.Fatalf("recovered request bound live Rn %q instead of frozen Pn %q: %v", liveRevision, predecessor.CapturePhaseRevision, err)
	}

	cases := map[string]func(*CompactRecoveredEvidence){
		"duplicate": func(value *CompactRecoveredEvidence) {
			value.AdmittedRoleReferences = append(value.AdmittedRoleReferences, value.AdmittedRoleReferences[0])
		},
		"unordered": func(value *CompactRecoveredEvidence) {
			value.AdmittedRoleReferences[0], value.AdmittedRoleReferences[1] = value.AdmittedRoleReferences[1], value.AdmittedRoleReferences[0]
		},
		"unknown digest": func(value *CompactRecoveredEvidence) {
			value.AdmittedRoleReferences[0].ArtifactDigest = hash("a")
		},
		"stale predecessor target": func(value *CompactRecoveredEvidence) {
			value.PredecessorTargetIdentity = hash("b")
		},
		"stale target": func(value *CompactRecoveredEvidence) {
			value.AdmittedRoleReferences[0].TargetIdentity = hash("b")
		},
		"stale phase": func(value *CompactRecoveredEvidence) {
			value.AdmittedRoleReferences[0].CapturePhaseRevision = hash("c")
		},
		"stale validator phase": func(value *CompactRecoveredEvidence) {
			value.AdmittedRoleReferences[len(value.AdmittedRoleReferences)-1].CapturePhaseRevision = hash("c")
		},
		"missing admitted entry": func(value *CompactRecoveredEvidence) {
			value.AdmittedRoleReferences = value.AdmittedRoleReferences[:len(value.AdmittedRoleReferences)-1]
		},
		"stale validator request": func(value *CompactRecoveredEvidence) {
			value.AdmittedRoleReferences[len(value.AdmittedRoleReferences)-1].RequestHash = hash("d")
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			changed := cloneCompactRecoveredEvidence(evidence)
			mutate(&changed)
			if err := validateCompactRecoveredEvidenceReferences(predecessor, changed); err == nil {
				t.Fatalf("accepted %s accounting references: %#v", name, changed)
			}
			if _, err := rebuildCompactRecoveredTargetedValidationRequest(predecessor, changed); err == nil {
				t.Fatalf("rebuilt targeted request from %s accounting references", name)
			}
		})
	}
}

func TestCompactRecoveredEvidenceReferencesAreNotActiveCaptureSlots(t *testing.T) {
	predecessor, evidence, _ := accountingRecoveryReferenceFixture(t)
	successor := newCompactTestState(t, initSnapshotRepo(t), "accounting-reference-classification")
	successor.Recovery = &CompactRecoveryProvenance{Evidence: &evidence}
	for _, admitted := range predecessor.AdmittedRoleResults {
		if !compactAdmittedRoleResultIsAccountingOnly(successor, admitted) {
			t.Fatalf("accounting reference did not classify admitted role result: %#v", admitted)
		}
		if compactAdmittedRoleResultCanSatisfyActiveCapture(successor, admitted) {
			t.Fatalf("accounting reference satisfied an active capture slot: %#v", admitted)
		}
	}
	fresh := predecessor.AdmittedRoleResults[0]
	fresh.ArtifactDigest = hash("e")
	if compactAdmittedRoleResultIsAccountingOnly(successor, fresh) || !compactAdmittedRoleResultCanSatisfyActiveCapture(successor, fresh) {
		t.Fatalf("unreferenced role result classification = accounting=%v active=%v", compactAdmittedRoleResultIsAccountingOnly(successor, fresh), compactAdmittedRoleResultCanSatisfyActiveCapture(successor, fresh))
	}
}
