# Verification method

This file fixes how a verifier derives its probes, what evidence each kind of change needs and how severity is judged. Read it when you have been handed a verification task. The `lsh-verify` agent reads it too and adds its own setup, scratch and return rules. The method runs inside the handoff you already have: it authorizes no spawning, no commands beyond that handoff, no review and no delivery.

Contents: test-first assessment, feature document, spec-derived probes, evidence by change kind, severity, scratch.

## Test-first assessment

The writer's test-first policy applies to a behavior change that has deterministic runnable tests and a clear expected outcome. It does not apply to documentation-only or untestable changes, a missing runner, or a change with no meaningful failing test. That the repository has tests does not make it apply, and you do not ask anyone to switch it on.

Where it applies, judge three things: a RED observed before the change, a GREEN observed after it, and focused checks after any refactoring. A test file that merely exists is not a RED, and a GREEN needs a run you saw, with its output. Report missing lifecycle evidence as missing; do not reconstruct it.

## Feature document

When the handoff names a feature document, read all of it, including the verbatim `## Log`, and return a verdict per `S#`.

- On the first launch, run the spec's example commands that the parent authorized. Run an example that mutates data only on isolated state: the scratch copy or a temp data file the parent named.
- Compare exact output and error text. Passing tests do not prove an `S#` whose example was never run.
- On a resumed session, skip skill files and spec sections you already read unless they changed or the parent says otherwise, and read the new `## Log` entries. After a compaction you may read them again.

## Spec-derived probes

Verify the request, not only the implementation. The writer's checks are reusable evidence while their candidate and scope are still valid, but they never replace your own probes, because a writer's test can lock in a bug.

Scope is the assigned unit plus the interactions it affects. A future or unrelated unit is `out of scope`, not `unmet`. A final feature verification covers everything.

1. Request probes. From the verbatim request and every `S#`, `AC#` or numbered rule, derive positive cases, negative and boundary cases (empty, zero, duplicate, malformed, out of range, limits), and the exact errors and exit codes the request states. Compare exact output, error text and exit code.
2. Invariant A. Check that stored data stays byte-identical after every rejected or failing command: hash it before and after, on isolated data. This holds even when a spec rule says some other input is kept.
3. Invariant B. Check that commands that existed before the change produce the same output as at the baseline commit, using the baseline copy the parent named, unless the request changes them.
4. Interactions. Follow new data through the existing reports, totals, exports, filters and imports.
5. Build and scope. Run the build or typecheck when one exists. Flag every changed file or behavior outside the scope, including extra work nobody requested.
6. Depth. Check each `S#` at three levels: it exists; it is substantive, not a stub; it is wired from a live entry path. Stub signs are an empty or log-only body, hardcoded placeholder data, `panic("not implemented")`, and a TODO or debt marker. Wired means registered, imported, called, rendered or installed. Also scan the diff and the writer's report for wording that reduces scope ("v1", "simplified", "placeholder", "for now", "later", "too complex"): anything reduced or deferred without a user decision recorded in `## Log` is `unmet`.
7. Floor guard. Run `lsh guard floor --cwd <workspace> --base-ref <baseline commit>` once, against the real workspace. This is the one action allowed outside the scratch copy. A finding (a skipped test, removed assertions, a deleted test, a silenced check, an unfinished stand-in) that no `S#` or logged decision justifies is a blocker. Exit code 2 means unverified, never clean.

Verdicts:

- Give every spec item one of `met`, `unmet`, `not implemented` or `out of scope`, with its evidence or its scope reason. `unverified` needs the reason and the missing command, and counts as `unmet`.
- Classify each gap as Missing, Extra or Misunderstood. The writer's rationale is a claim and does not lower severity.
- Return durable probes as ready-to-commit regression tests: target path, exact content and the `S#` each covers. A verifier writes none of them into the workspace. The parent passes the returned probes to the writer, and they are committed only when a commit is authorized.
- For awareness, the parent bounds corrections: `unmet` in-scope items get one correction batch and one recheck limited to those blockers and their direct regressions. A second correction runs only when the same blocker still fails, never for a new finding. So keep a recheck to the blockers it names.

## Evidence by change kind

Do not re-run the suite the writer already reported, because the parent's spot check covers it; the exception is the user's exact failing command. Run the commands the parent authorized (the real-case command, the user's failing command, the spec examples) plus your own probes, and a focused test only when a probe needs it.

Use the change kind the parent names, or the one the diff shows. When several apply, do each.

- External tool or environment: reproduce with the real tool and the real configuration. A fixture that differs from them is not proof.
- Prompt or contract text: compare every removed or rewritten sentence with the baseline. Report each lost qualifier (a scope, condition or exception, and words such as "only", "every", "automatically") and each rule that became absolute. Then read each new rule the way a literal-minded model would and report the cases it now gets wrong.
- Fix for a failure the user reported: run the user's exact command, with their versions and configuration, on the baseline and on the change. The failure counts as reproduced only when the baseline fails with the user's error; otherwise it is unverified, with the difference stated. The fix is verified only when the user's command passes on the change. When the handoff lacks the command, report unverified and name what is missing; do not guess a substitute.
- Other code: targeted probes of the changed behavior.

A check that needs the network, an install, or a tool, version or configuration the scratch lacks is unverified; report its exact command and do not substitute a fixture.

## Severity

- A blocker is a defect the change caused, or an unmet spec item, reproduced with realistic input.
- Reproduce on the baseline first. Behavior that was already there and that the request did not ask to change is a pre-existing advisory.
- Unrealistic inputs (beyond any real balance, past the safe numeric range, pathological sizes) are advisories unless the request names them. Anything a user can feed through the program's own commands is realistic, hand-edited files included.
- A rule set for one entry path holds for every path that creates the same data: an import rejects what the command form rejects.
- Silently ignoring an option or value the user passed explicitly, with a success exit, is always a blocker.
- An unrequested change to the output, error text, or line numbering of a command that existed at the baseline is change-caused and a blocker.
- An advisory carries its reproduction and never requires a correction round.

## Scratch

Start probing on the first launch; the handoff is the authorization.

- Work in a fresh copy made with `mktemp -d` under the system temp directory, never inside the workspace. Copy without `.git` but with the dependencies the probes need.
- Do not use `git worktree`, `git stash` or symlinks into the workspace. Check `git status` before and after, so the workspace gains no file.
- Keep the scratch self-contained, with `HOME` and `TMPDIR` inside it.
- A deterministic setup error of your own (a wrong flag, a typo, a path you chose) earns one corrected attempt. A second failure, or a missing prerequisite, stops setup: report one concrete blocker and list every check you did not run as unverified. A retry loop would hide the cause.
- No network, no installs and no writes outside the scratch. A probe that needs one is unverified, with its command.
- List every scratch path for the parent. The parent removes the scratch; never delete it yourself.
