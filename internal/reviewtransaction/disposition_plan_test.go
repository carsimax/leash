package reviewtransaction

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Standard maintainer identity used by most disposition tests.
const (
	dispositionTestActor  = "maintainer@example.com"
	dispositionTestReason = "quarantine forged recovery authorization"
)

// deriveDispositionPlan derives an unauthorized disposition plan from the live
// graph of repo and fails the test when derivation refuses.
func deriveDispositionPlan(t *testing.T, repo, actor, reason string) AuthorityDispositionPlan {
	t.Helper()
	plan, err := deriveAuthorityDispositionPlanAtRepo(context.Background(), repo, actor, reason)
	if err != nil {
		t.Fatalf("derive disposition plan for %s: %v", repo, err)
	}
	return plan
}

func contentMismatchClasses() []string {
	return []string{compactContentMismatchedRecoveryAuthorizationClass}
}

func TestAuthorityDispositionClosureMultiChainAssumption(t *testing.T) {
	report := CompactRecoveryInspectionReport{
		Complete: true,
		Valid:    false,
		Edges: []CompactRecoveryEdgeInspection{
			{PredecessorLineageID: "seed", SuccessorLineageID: "child", Valid: false, AnomalyClasses: contentMismatchClasses()},
			{PredecessorLineageID: "child", SuccessorLineageID: "grandchild", Valid: true},
			{PredecessorLineageID: "unrelated-root", SuccessorLineageID: "unrelated-leaf", Valid: true},
		},
	}
	closure := authorityDispositionClosure(report, "seed")
	if len(closure) != 3 {
		t.Fatalf("closure = %v, want exactly three members", closure)
	}
	allowed := map[string]bool{"seed": true, "child": true, "grandchild": true}
	for _, member := range closure {
		if !allowed[member] {
			t.Fatalf("closure %v contains %q from outside the seed's chain", closure, member)
		}
	}
	if !slices.Contains(closure, "grandchild") {
		t.Fatalf("closure %v misses the two-hop descendant", closure)
	}
}

func TestAuthorityDispositionClosureDescendantFirstSeedLastOrdering(t *testing.T) {
	cases := []struct {
		name  string
		edges []CompactRecoveryEdgeInspection
		want  []string
	}{
		{
			name: "N=1 identity of the old sort",
			edges: []CompactRecoveryEdgeInspection{
				{PredecessorLineageID: "unrelated-root", SuccessorLineageID: "unrelated-leaf", Valid: true},
			},
			want: []string{"seed"},
		},
		{
			name: "N>=2 multi-chain is descendant-first, seed-last",
			edges: []CompactRecoveryEdgeInspection{
				{PredecessorLineageID: "seed", SuccessorLineageID: "child", Valid: false, AnomalyClasses: contentMismatchClasses()},
				{PredecessorLineageID: "child", SuccessorLineageID: "grandchild", Valid: true},
			},
			want: []string{"grandchild", "child", "seed"},
		},
		{
			name: "same-depth ties break lexicographically",
			edges: []CompactRecoveryEdgeInspection{
				{PredecessorLineageID: "seed", SuccessorLineageID: "zebra", Valid: false, AnomalyClasses: contentMismatchClasses()},
				{PredecessorLineageID: "seed", SuccessorLineageID: "alpha", Valid: false, AnomalyClasses: contentMismatchClasses()},
			},
			want: []string{"alpha", "zebra", "seed"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report := CompactRecoveryInspectionReport{Complete: true, Valid: false, Edges: tc.edges}
			got := authorityDispositionClosure(report, "seed")
			if !slices.Equal(got, tc.want) {
				t.Fatalf("closure = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAuthorityDispositionPlanDigestN1ByteStability(t *testing.T) {
	plan := AuthorityDispositionPlan{
		Schema:                     AuthorityDispositionPlanSchema,
		RepositoryBinding:          "repository-binding",
		AuthorityInventoryRevision: "sha256:inventory-revision",
		AnomalyClass:               compactContentMismatchedRecoveryAuthorizationClass,
		SeedSet:                    []string{"leaf-seed"},
		Closure:                    []string{"leaf-seed"},
		ExpectedRevisions:          map[string]string{"leaf-seed": "sha256:leaf-revision"},
		Actor:                      "maintainer@example.com",
		Reason:                     "quarantine forged recovery authorization",
	}
	digest, err := authorityDispositionPlanDigest(plan)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	const want = "sha256:60938257f4442055768386efaf010e1533688c5114a755c09a3fe4f003d020fe"
	if digest != want {
		t.Fatalf("N=1 plan digest = %s, want pinned %s", digest, want)
	}
}

func TestAuthorityDispositionPlanFieldSet(t *testing.T) {
	repo := initSnapshotRepo(t)
	_, successor, _ := forgedRecoveryPair(t, repo, "field-set", "field set target\n")
	plan := deriveDispositionPlan(t, repo, dispositionTestActor, dispositionTestReason)

	nonEmpty := map[string]bool{
		"Schema":                     plan.Schema != "",
		"RepositoryBinding":          plan.RepositoryBinding != "",
		"AuthorityInventoryRevision": plan.AuthorityInventoryRevision != "",
		"AnomalyClass":               plan.AnomalyClass != "",
		"SeedSet":                    len(plan.SeedSet) > 0,
		"Closure":                    len(plan.Closure) > 0,
		"ExpectedRevisions":          len(plan.ExpectedRevisions) > 0,
		"PlanDigest":                 plan.PlanDigest != "",
		"Actor":                      plan.Actor != "",
		"Reason":                     plan.Reason != "",
	}
	for field, ok := range nonEmpty {
		if !ok {
			t.Errorf("derived plan has empty %s", field)
		}
	}
	if plan.Authorization != "" {
		t.Errorf("derived plan Authorization = %q, want empty before authorization", plan.Authorization)
	}
	if want := []string{successor.State.LineageID}; !slices.Equal(plan.SeedSet, want) {
		t.Errorf("SeedSet = %v, want %v", plan.SeedSet, want)
	}
	if plan.AnomalyClass != compactContentMismatchedRecoveryAuthorizationClass {
		t.Errorf("AnomalyClass = %q, want %q", plan.AnomalyClass, compactContentMismatchedRecoveryAuthorizationClass)
	}
}

func TestAuthorityDispositionPlanDeterministicClosureDerivation(t *testing.T) {
	repo := initSnapshotRepo(t)
	forgedRecoveryPair(t, repo, "determinism", "determinism target\n")
	first := deriveDispositionPlan(t, repo, dispositionTestActor, dispositionTestReason)
	second := deriveDispositionPlan(t, repo, dispositionTestActor, dispositionTestReason)
	if !reflect.DeepEqual(first.SeedSet, second.SeedSet) {
		t.Fatalf("SeedSet differs across derivations: %v vs %v", first.SeedSet, second.SeedSet)
	}
	if !reflect.DeepEqual(first.Closure, second.Closure) {
		t.Fatalf("Closure differs across derivations: %v vs %v", first.Closure, second.Closure)
	}
}

func TestAuthorityDispositionPlanRequiresClosedClassification(t *testing.T) {
	t.Run("empty graph has no eligible edge", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		report, records, err := loadCompactRecoveryRecords(context.Background(), repo)
		if err != nil {
			t.Fatalf("load recovery records: %v", err)
		}
		_, err = deriveAuthorityDispositionPlan(report, records, "binding", dispositionTestActor, "no eligible edge")
		if !errors.Is(err, errAuthorityDispositionPlanNotDerivable) {
			t.Fatalf("derive on empty graph: err = %v, want not-derivable", err)
		}
	})
	t.Run("unclassifiable multi-lineage shape (#1656) has no anomaly class", func(t *testing.T) {
		report := CompactRecoveryInspectionReport{
			Complete: true,
			Valid:    false,
			Edges: []CompactRecoveryEdgeInspection{
				{PredecessorLineageID: "missing", SuccessorLineageID: "dangling", Valid: false, Problems: []string{"missing predecessor"}},
			},
		}
		_, err := deriveAuthorityDispositionPlan(report, map[string]CompactRecord{}, "binding", dispositionTestActor, "unclassifiable")
		if !errors.Is(err, errAuthorityDispositionPlanNotDerivable) {
			t.Fatalf("derive on unclassified edge: err = %v, want not-derivable", err)
		}
	})
	t.Run("incomplete inspection refuses regardless of edges", func(t *testing.T) {
		report := CompactRecoveryInspectionReport{
			Complete: false,
			EntryDiagnostics: []CompactRecoveryEntryDiagnostic{
				{LineageID: "broken-entry", Problem: compactInspectionEntryMalformed},
			},
		}
		_, err := deriveAuthorityDispositionPlan(report, map[string]CompactRecord{}, "binding", dispositionTestActor, "incomplete")
		if !errors.Is(err, errAuthorityDispositionPlanNotDerivable) {
			t.Fatalf("derive on incomplete inspection: err = %v, want not-derivable", err)
		}
	})
}

func TestHistoricalAuthorityDispositionPlanRejectsAnyAdditionalDiagnostic(t *testing.T) {
	const lineage = "released-historical-authority"
	report := CompactRecoveryInspectionReport{
		EntryDiagnostics: []CompactRecoveryEntryDiagnostic{
			{LineageID: lineage, Problem: compactInspectionEntryOutdated},
		},
		historical: map[string]historicalCompactForensicRecord{
			lineage: {RawDigest: "sha256:" + strings.Repeat("a", 64)},
		},
	}
	if _, err := deriveAuthorityDispositionPlan(report, map[string]CompactRecord{}, "binding", "", ""); err != nil {
		t.Fatalf("a sole historical diagnostic must derive its quarantine plan: %v", err)
	}

	for _, problem := range []string{
		compactInspectionEntryMalformed,
		compactInspectionEntryUnreadable,
		compactInspectionEntryMissing,
	} {
		t.Run(problem, func(t *testing.T) {
			widened := report
			widened.EntryDiagnostics = append([]CompactRecoveryEntryDiagnostic{}, report.EntryDiagnostics...)
			widened.EntryDiagnostics = append(widened.EntryDiagnostics, CompactRecoveryEntryDiagnostic{
				LineageID: "unrelated-authority",
				Problem:   problem,
			})
			_, err := deriveAuthorityDispositionPlan(widened, map[string]CompactRecord{}, "binding", "", "")
			if !errors.Is(err, errAuthorityDispositionPlanNotDerivable) {
				t.Fatalf("extra %s diagnostic: err = %v, want not-derivable", problem, err)
			}
		})
	}
}

func TestHistoricalDispositionPlanForSelectorRefusesRetainedEdgeReference(t *testing.T) {
	const (
		historicalLineage = "edge-referenced-historical-authority"
		counterpart       = "retained-edge-counterpart"
	)
	digest := "sha256:" + strings.Repeat("b", 64)
	base := CompactRecoveryInspectionReport{
		EntryDiagnostics: []CompactRecoveryEntryDiagnostic{
			{LineageID: historicalLineage, Problem: compactInspectionEntryOutdated},
		},
		historical: map[string]historicalCompactForensicRecord{
			historicalLineage: {RawDigest: digest},
		},
	}
	selector := AuthorityDispositionSelector{
		SuccessorLineageID:        historicalLineage,
		SuccessorExpectedRevision: digest,
	}
	derive := func(edge CompactRecoveryEdgeInspection) error {
		report := base
		report.Edges = []CompactRecoveryEdgeInspection{edge}
		_, err := deriveAuthorityDispositionPlan(report, map[string]CompactRecord{}, "binding",
			dispositionTestActor, "edge-detached forensic quarantine", selector)
		return err
	}
	requireRefusalNamingBoth := func(t *testing.T, err error) {
		t.Helper()
		if !errors.Is(err, errAuthorityDispositionPlanNotDerivable) {
			t.Fatalf("err = %v, want not-derivable", err)
		}
		for _, name := range []string{historicalLineage, counterpart} {
			if !strings.Contains(err.Error(), name) {
				t.Fatalf("refusal %q does not name %s", err, name)
			}
		}
	}

	t.Run("entry referenced as an edge successor refuses", func(t *testing.T) {
		requireRefusalNamingBoth(t, derive(CompactRecoveryEdgeInspection{
			PredecessorLineageID: counterpart, SuccessorLineageID: historicalLineage, Valid: false,
		}))
	})
	t.Run("entry referenced as an edge predecessor refuses", func(t *testing.T) {
		requireRefusalNamingBoth(t, derive(CompactRecoveryEdgeInspection{
			PredecessorLineageID: historicalLineage, SuccessorLineageID: counterpart, Valid: false,
		}))
	})
	t.Run("a retained edge naming no selected entry leaves derivation intact", func(t *testing.T) {
		err := derive(CompactRecoveryEdgeInspection{
			PredecessorLineageID: counterpart, SuccessorLineageID: "unrelated-successor", Valid: false,
		})
		if err != nil {
			t.Fatalf("an edge away from the selected entry must not block derivation: %v", err)
		}
	})
}

func TestHistoricalDispositionPlanSelectorlessRefusesEdgeReferencedEntry(t *testing.T) {
	const (
		historicalLineage = "edge-referenced-historical-authority"
		successorLineage  = "loaded-edge-successor"
	)
	digest := "sha256:" + strings.Repeat("b", 64)
	report := CompactRecoveryInspectionReport{
		EntryDiagnostics: []CompactRecoveryEntryDiagnostic{
			{LineageID: historicalLineage, Problem: compactInspectionEntryOutdated},
		},
		historical: map[string]historicalCompactForensicRecord{
			historicalLineage: {RawDigest: digest},
		},
		Edges: []CompactRecoveryEdgeInspection{
			{
				PredecessorLineageID: historicalLineage,
				SuccessorLineageID:   successorLineage,
				Valid:                false,
				Problems:             []string{"missing predecessor"},
			},
		},
	}
	records := map[string]CompactRecord{
		successorLineage: {
			Revision: "sha256:" + strings.Repeat("c", 64),
			State: CompactState{
				LineageID: successorLineage,
				Recovery: &CompactRecoveryProvenance{
					PredecessorLineageID: historicalLineage,
					PredecessorRevision:  digest,
				},
			},
		},
	}
	_, err := deriveAuthorityDispositionPlan(report, records, "binding", "", "")
	if !errors.Is(err, errAuthorityDispositionPlanNotDerivable) {
		t.Fatalf("selectorless derivation over an edge-referenced historical entry: err = %v, want not-derivable", err)
	}
}

func TestAuthorityDispositionPlanScopesEntryDiagnosticsToClosure(t *testing.T) {
	repo := initSnapshotRepo(t)
	predecessor, successor, _ := forgedRecoveryPair(t, repo, "diagnostic-scope", "diagnostic scope target\n")
	report, records, err := loadCompactRecoveryRecords(context.Background(), repo)
	if err != nil {
		t.Fatalf("load recovery records: %v", err)
	}
	predecessorLineage := predecessor.State.LineageID
	successorLineage := successor.State.LineageID
	selector := AuthorityDispositionSelector{
		PredecessorLineageID:        predecessorLineage,
		PredecessorExpectedRevision: records[predecessorLineage].Revision,
		SuccessorLineageID:          successorLineage,
		SuccessorExpectedRevision:   records[successorLineage].Revision,
	}
	deriveWith := func(diagnostic CompactRecoveryEntryDiagnostic) (AuthorityDispositionPlan, error) {
		scoped := report
		scoped.Complete = false
		scoped.EntryDiagnostics = []CompactRecoveryEntryDiagnostic{diagnostic}
		return deriveAuthorityDispositionPlan(scoped, records, "binding", dispositionTestActor, "diagnostic scope", selector)
	}

	t.Run("foreign entry diagnostic does not block the selected closure", func(t *testing.T) {
		plan, err := deriveWith(CompactRecoveryEntryDiagnostic{LineageID: "unrelated-entry", Problem: compactInspectionEntryMalformed})
		if err != nil {
			t.Fatalf("foreign diagnostic blocked derivation: %v", err)
		}
		if want := []string{successorLineage}; !slices.Equal(plan.Closure, want) {
			t.Fatalf("Closure = %v, want %v", plan.Closure, want)
		}
	})
	t.Run("closure-member entry diagnostic still fails closed", func(t *testing.T) {
		_, err := deriveWith(CompactRecoveryEntryDiagnostic{LineageID: successorLineage, Problem: compactInspectionEntryMalformed})
		if !errors.Is(err, errAuthorityDispositionPlanNotDerivable) {
			t.Fatalf("closure-member diagnostic: err = %v, want not-derivable", err)
		}
	})
}

func TestAuthorityDispositionPlanDigestDeterminism(t *testing.T) {
	repo := initSnapshotRepo(t)
	forgedRecoveryPair(t, repo, "digest", "digest target\n")
	plan := deriveDispositionPlan(t, repo, dispositionTestActor, dispositionTestReason)
	again := deriveDispositionPlan(t, repo, dispositionTestActor, dispositionTestReason)
	if plan.PlanDigest != again.PlanDigest {
		t.Fatalf("PlanDigest differs across derivations: %s vs %s", plan.PlanDigest, again.PlanDigest)
	}

	digestOf := func(variant AuthorityDispositionPlan) string {
		t.Helper()
		digest, err := authorityDispositionPlanDigest(variant)
		if err != nil {
			t.Fatalf("digest: %v", err)
		}
		return digest
	}

	widened := plan
	widened.Closure = append(slices.Clone(plan.Closure), "extra-lineage")
	if digestOf(widened) == plan.PlanDigest {
		t.Error("digest ignores a widened closure")
	}

	drifted := plan
	drifted.ExpectedRevisions = make(map[string]string, len(plan.ExpectedRevisions))
	for lineage, revision := range plan.ExpectedRevisions {
		drifted.ExpectedRevisions[lineage] = revision + "-changed"
	}
	if digestOf(drifted) == plan.PlanDigest {
		t.Error("digest ignores changed expected revisions")
	}

	reclassified := plan
	reclassified.AnomalyClass = "different_class"
	if digestOf(reclassified) == plan.PlanDigest {
		t.Error("digest ignores the anomaly class")
	}

	stamped := plan
	stamped.Authorization = "sha256:forged-authorization-does-not-belong-in-the-preimage"
	if digestOf(stamped) != plan.PlanDigest {
		t.Error("digest must not cover the authorization")
	}
}

func TestAuthorityDispositionPlanDigestExcludesActorAndReason(t *testing.T) {
	repo := initSnapshotRepo(t)
	forgedRecoveryPair(t, repo, "digest-actor-reason", "digest actor reason target\n")
	preflight := deriveDispositionPlan(t, repo, "", "")
	executed := deriveDispositionPlan(t, repo, dispositionTestActor, dispositionTestReason)
	if preflight.PlanDigest != executed.PlanDigest {
		t.Fatalf("preflight digest %s differs from executed digest %s", preflight.PlanDigest, executed.PlanDigest)
	}

	otherActor := executed
	otherActor.Actor = "someone-else@example.com"
	otherReason := executed
	otherReason.Reason = "a completely different reason"
	for name, variant := range map[string]AuthorityDispositionPlan{"actor": otherActor, "reason": otherReason} {
		digest, err := authorityDispositionPlanDigest(variant)
		if err != nil {
			t.Fatalf("digest with changed %s: %v", name, err)
		}
		if digest != executed.PlanDigest {
			t.Errorf("changing the %s changed the digest: %s vs %s", name, digest, executed.PlanDigest)
		}
	}
}

func TestAuthorityDispositionPlanAuthorizationBindsWithNoExpiry(t *testing.T) {
	repo := initSnapshotRepo(t)
	forgedRecoveryPair(t, repo, "authz", "authz target\n")
	plan := deriveDispositionPlan(t, repo, dispositionTestActor, dispositionTestReason)
	plan.Authorization = authorityDispositionAuthorizationBinding(plan)

	for attempt := 1; attempt <= 2; attempt++ {
		if err := validateAuthorityDispositionAuthorization(plan, plan.AuthorityInventoryRevision); err != nil {
			t.Fatalf("validation %d against the bound revision: %v", attempt, err)
		}
	}
	if err := validateAuthorityDispositionAuthorization(plan, "sha256:drifted-inventory-revision"); !errors.Is(err, ErrConcurrentUpdate) {
		t.Fatalf("drifted inventory revision: err = %v, want ErrConcurrentUpdate", err)
	}
	forged := plan
	forged.Authorization = "sha256:not-a-real-binding"
	if err := validateAuthorityDispositionAuthorization(forged, plan.AuthorityInventoryRevision); err == nil {
		t.Fatal("a forged authorization validated")
	}
}

func TestAuthorityDispositionPlanCardinalityIsExecutorPolicyNotShapeConstraint(t *testing.T) {
	single := AuthorityDispositionPlan{
		Schema:                     AuthorityDispositionPlanSchema,
		RepositoryBinding:          "binding",
		AuthorityInventoryRevision: "rev",
		AnomalyClass:               compactContentMismatchedRecoveryAuthorizationClass,
		SeedSet:                    []string{"seed"},
		Closure:                    []string{"seed"},
		ExpectedRevisions:          map[string]string{"seed": "rev-seed"},
		Actor:                      "a",
		Reason:                     "r",
	}
	multi := single
	multi.Closure = []string{"seed", "descendant-one", "descendant-two"}
	multi.ExpectedRevisions = map[string]string{"seed": "rev-seed", "descendant-one": "rev-one", "descendant-two": "rev-two"}

	if reflect.TypeOf(single) != reflect.TypeOf(multi) {
		t.Fatal("single- and multi-node plans have different types")
	}
	singleDigest, err := authorityDispositionPlanDigest(single)
	if err != nil {
		t.Fatalf("single digest: %v", err)
	}
	multiDigest, err := authorityDispositionPlanDigest(multi)
	if err != nil {
		t.Fatalf("multi digest: %v", err)
	}
	if singleDigest == multiDigest {
		t.Fatal("single- and multi-node plans share a digest")
	}
}

func TestAuthorityDispositionPlanNoNewPublicRepairVerb(t *testing.T) {
	cliDir := filepath.Join("..", "cli")
	entries, err := os.ReadDir(cliDir)
	if err != nil {
		t.Fatalf("read %s: %v", cliDir, err)
	}
	forbidden := []string{
		"review dispose-authority",
		"review disposition-plan",
		"review authority-disposition",
		"RunReviewDisposeAuthority",
		"RunReviewDispositionPlan",
		"RunReviewAuthorityDisposition",
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		path := filepath.Join(cliDir, entry.Name())
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		for _, word := range forbidden {
			if strings.Contains(string(content), word) {
				t.Errorf("%s introduces public repair verb %q", path, word)
			}
		}
	}
}

func TestAuthorityDispositionPlanPR2111SupersessionProbe(t *testing.T) {
	repo := initSnapshotRepo(t)
	_, successor, _ := forgedRecoveryPair(t, repo, "pr2111", "pr2111 target\n")
	report, records, err := loadCompactRecoveryRecords(context.Background(), repo)
	if err != nil {
		t.Fatalf("load recovery records: %v", err)
	}
	successorLineage := successor.State.LineageID

	var probe *CompactRecoveryEdgeInspection
	for i := range report.Edges {
		if report.Edges[i].SuccessorLineageID == successorLineage {
			probe = &report.Edges[i]
			break
		}
	}
	if probe == nil {
		t.Fatal("no recovery edge to probe")
	}
	classification := classifyCompactRecoveryEdgeAnomalies(records[probe.PredecessorLineageID], records[successorLineage])
	if classification.DispositionClass == "" {
		t.Fatal("the #2111-shaped edge re-derives no disposition class")
	}
	for _, edge := range report.Edges {
		if edge.PredecessorLineageID == successorLineage {
			t.Fatalf("successor %s is not a leaf: it precedes %s", successorLineage, edge.SuccessorLineageID)
		}
	}
}
