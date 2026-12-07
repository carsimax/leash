package main

import (
	"fmt"
	"strings"
)

// compatibilityRuntimeIdentityJourneys holds cw04: the recovery printed by
// an unbound direct refusal must run as printed, with no guessed agent.
func compatibilityRuntimeIdentityJourneys() []Journey {
	return []Journey{
		{
			ID:     "cw04-unbound-recovery-executes-without-agent-guess",
			Title:  "An unbound direct-route refusal emits and executes a negotiated recovery without an agent guess",
			Source: "https://github.com/Gentleman-Programming/gentle-ai/issues/2885",
			Review: reviewOptedIn,
			Steps: []Step{
				{Name: "fixture: base commit, feature branch, committed candidate", Fixture: compatBaseDiffCandidate},
				{
					Name:      "extract and execute the exact unbound recovery without transport admission",
					Requires:  startCapability,
					Composite: compatExecuteUnboundRecovery,
				},
			},
		},
	}
}

// compatExecuteUnboundRecovery provokes the direct refusal, lifts the
// backtick-quoted `lsh review start` command out of it and runs exactly that.
func compatExecuteUnboundRecovery(r *journeyRun) error {
	refusal := r.run(compatDirectBaseDiffStartArgs(r.sandbox), false)
	if err := compatAssertNamedRefusal(refusal, "unbound direct base-diff start"); err != nil {
		return err
	}
	combined := refusal.Stdout + "\n" + refusal.Stderr
	opening := strings.Index(combined, "`lsh review start")
	if opening < 0 {
		return fmt.Errorf("direct refusal named no backtick-delimited review start command: %q", combined)
	}
	rest := combined[opening+1:]
	closing := strings.Index(rest, "`")
	if closing < 0 {
		return fmt.Errorf("direct refusal did not close its recovery command: %q", combined)
	}
	command := rest[:closing]
	if strings.Contains(command, "--agent") || strings.Contains(command, "<your-runtime-identity>") {
		return fmt.Errorf("unbound recovery guessed a runtime identity: %q", command)
	}
	args, err := printedCommandArguments(command)
	if err != nil {
		return err
	}
	recovery := r.run(args, false)
	if recovery.ExitCode != 0 {
		return fmt.Errorf("exact printed recovery command failed: exit=%d stdout=%q stderr=%q", recovery.ExitCode, recovery.Stdout, recovery.Stderr)
	}
	if strings.Contains(recovery.Stdout+recovery.Stderr, "review_transport_capability_unsupported") {
		return fmt.Errorf("unbound recovery reached transport admission: stdout=%q stderr=%q", recovery.Stdout, recovery.Stderr)
	}
	return nil
}
