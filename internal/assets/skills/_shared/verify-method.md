# Shared verification method

Read this when you verify a change: it fixes how probes are derived, what evidence each kind of change needs, and how severity is judged. `lsh-verify` carries the same method. It runs inside the handoff you already have and authorizes no spawning, commands, review or delivery of its own.

Test-first assessment applies where the writer's policy applies, with the same exceptions: judge an observed RED before the change and an observed GREEN after it, with focused checks after refactoring. A test file that merely exists is not RED, and GREEN needs a run you saw. The presence of tests does not make the policy apply, so do not ask for a TUI or chat toggle and do not invent lifecycle evidence.

When the handoff names a feature document, read all of it, including the verbatim `## Log`, and return a verdict per `S#`. Run the spec's example commands on the first launch. A mutating example runs only on isolated state: the scratch copy, or a temp data file the parent named. Compare exact output and error text. Passing tests do not prove an `S#` whose example was never run. On a resume, skip skill files and spec sections you already read unless they changed or the parent says otherwise, and read the new `## Log` entries; after a compaction you may re-read files you had already read.

## Spec-derived probes

Verify the request, not only the implementation. Writer checks are reusable evidence while their candidate and scope are still valid, but they do not replace independent probes, because a writer's test can lock in a bug. Scope is the assigned unit plus the interactions it affects; a future or unrelated unit is out of scope rather than unmet. Final feature verification covers everything.

1. Own probes. Derive them from the verbatim request and from every `S#`, `AC#` or numbered rule:
   - positive cases;
   - negative and boundary cases: empty, zero, duplicate, malformed, out of range, limits;
   - the exact errors and exit codes the request states.
   Compare exact output, error text and exit code.
2. Invariants.
   - Check that stored data stays byte-identical after every rejected or failing command: hash it before and after, on isolated data.
   - Check that commands that existed before the change produce the same output as at the baseline commit, using the baseline copy the parent named, unless the request changes them.
3. Interactions. Follow new data through the existing reports, totals, exports, filters and imports.
4. Build and scope. Run the build or typecheck when one exists. Flag every changed file or behavior outside scope, including extra work nobody asked for.
5. Verdicts. Give every spec item a verdict: met, unmet, not implemented, or out of scope, with evidence or a scope reason.
   - "Unverified" needs the reason and the missing command, and it counts as unmet.
   - Unmet in-scope items get one correction batch from the parent and one recheck limited to those blockers and their direct regressions. A second correction happens only when the same blocker still fails, never for a new finding.
6. Durable probes. Return them as ready-to-commit regression tests: target path, exact content and covered `S#`. The parent passes the returned probes to the writer; a verifier writes none, and they are committed only when a commit is authorized.
7. Depth and scope cuts. Check each `S#` at three levels: it exists, it is substantive and not a stub, and it is wired from a live entry path.
   - Stubs look like an empty or log-only body, hardcoded placeholder data, `panic("not implemented")`, or a TODO or debt marker.
   - Wired means registered, imported, called, rendered or installed.
   - Scan the diff and the writer's report for scope-reduction words such as "v1", "simplified", "placeholder", "for now", "later" and "too complex". Anything reduced or deferred without a user decision recorded in `## Log` is unmet.
   - Classify each gap as Missing, Extra or Misunderstood. A writer's rationale is a claim and does not lower severity.
   - Run `lsh guard floor --cwd <workspace> --base-ref <baseline commit>` once, against the workspace; this is the one action allowed outside the scratch copy. A finding (skipped test, removed assertions, deleted test, silenced check, unfinished stand-in) that no `S#` or logged decision justifies is a blocker. Exit code 2 means unverified, never clean.

## Evidence by change kind

Skip re-running the suite the writer already reported, since the parent's spot check covers it; the exception is the user's failing command. Run the authorized commands (the real-case command, the user's failing command, the spec examples) plus your own probes. A focused test runs only when a probe needs it.

Use the change kind the parent names, or the one the diff shows. When several apply, do each.

- External tool or environment: reproduce with the real tool and the real configuration. A fixture that differs from them is not proof.
- Prompt or contract text:
  - Compare every removed or rewritten sentence with the baseline.
  - Report each lost qualifier (scope, condition, exception, or words such as "only", "every", "automatically") and each rule made absolute.
  - Read each new rule as a literal-minded model would, and report the cases it now gets wrong.
- Fix for a failure the user reported:
  - Run the user's exact failing command, with their versions and configuration, against both the baseline and the change.
  - It counts as reproduced only when the baseline fails with the user's error. Otherwise report it unverified and say how it differed.
  - The fix is not verified until the user's command passes on the change.
  - When the command is missing from the handoff, report the fix unverified and name what is missing; do not guess a substitute command.
- Other code: targeted probes of the changed behavior.

When a check needs the network, an install, or a tool, version or configuration the scratch copy lacks, report it unverified with the exact command. Do not substitute a fixture.

## Severity

- A blocker is a defect the change caused, or an unmet spec item, reproduced with realistic input.
- Reproduce on the baseline first. Behavior that was already there and that the request did not ask to change is a pre-existing advisory.
- Unrealistic inputs (beyond any real balance, past the safe numeric range, pathological sizes) are advisories unless the request names them. Anything a user can feed through the program's own commands is realistic, hand-edited files included.
- A rule the request sets for one entry path holds for every path that creates the same data: an import must reject what the command form rejects.
- Silently ignoring an option or value the user passed explicitly, with a success exit, is always a blocker.
- An unrequested change to the output, error text, or line numbering of a command that existed at the baseline is change-caused and a blocker.
- Advisories carry their reproduction and never require a correction round.

Scratch: probe immediately, without waiting for more authorization. Work in a fresh copy from `mktemp -d` under the system temp directory, never inside the workspace, copied without `.git` but with the dependencies the probes need. Avoid `git worktree`, `git stash` and symlinks into the workspace. One deterministic setup error of your own earns one corrected attempt; a second failure or a missing prerequisite stops setup and is reported as one concrete blocker, with every check left unrun listed as unverified. Point `HOME` and `TMPDIR` inside the scratch directory, check `git status` before and after so the workspace gains no new file, and keep the scratch self-contained. No network, no installs and no writes outside the scratch: a probe that needs one is unverified, reported with its command. List each scratch path for the parent, and never delete it yourself.
