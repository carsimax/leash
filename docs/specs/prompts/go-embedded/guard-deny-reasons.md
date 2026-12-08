# Spec: guard reasons (PreToolUse deny and ask messages)

Source: `internal/guard`: `guard.go` (rule order and decision), `sensitive.go`, `fulldelegation.go`, `shrink.go`, `testlint.go`, `destructive.go`, `conflictmarkers.go`, `admission.go`. Glue: `internal/cli/guard.go`. The floor rules (`floor.go`) feed the `lsh guard floor` command, whose JSON output is CLI output and is not specified here; the injection scan in `injection.go` is an advisory notice and is in `hook-notices.md`.

## 1. Role

- Reader: the model, at the moment a tool call is refused or held. For an `ask` decision the human sees the same reason in Claude Code's confirmation prompt, so those reasons have two readers.
- Event: `PreToolUse`, matcher `Bash|Read|Edit|Write|MultiEdit|NotebookEdit|Grep|Glob|LS|Agent|Task`, command `lsh guard pre-tool`, 10 s timeout (`internal/components/agenthooks/claude.go:56`).
- Delivered as `hookSpecificOutput.permissionDecision` (`deny` or `ask`) with `permissionDecisionReason`. No output means no opinion and Claude Code's own permission flow continues.
- Rules run in a fixed order; the first deny wins; with no deny, the first ask is returned. The guard fails open on an unreadable payload or a panic. It recognizes literal forms only and is not a sandbox.
- A reason is the only teaching the model gets at the point of failure, so each one has to say what was stopped and what to do next.

## 2. Required behaviors

### 2.1 Rule table

| Order | Rule | Fires on | Action | Session |
|---|---|---|---|---|
| 1 | sensitive path | a tool call that touches a path matching the sensitive patterns (`.ssh`, `.credentials`, keychains, `.aws/credentials`, `gh` hosts file, `secrets/`, `.env` files, `.envrc`, `.netrc`, `auth.json`, `.pem`, `.key`, `.p12`, `.pfx`) | ask | any |
| 2 | full delegation | `Edit`, `Write`, `MultiEdit` or `NotebookEdit` by the primary session on a path that is not a feature document directly in `<cwd>/lsh/tasks` or `<cwd>/odd/tasks` (`.md`), not under `~/.claude/plans/`, and not a Claude Code project memory file (`~/.claude/projects/<project>/memory/...`) | deny | primary only |
| 3 | feature-document shrink | `Write`, `Edit` or `MultiEdit` on an existing feature document when the result keeps fewer than half of its lines (documents of 10 lines or more) or loses one of the headings `## Specs`, `## Tasks`, `## Log` | ask | any |
| 4 | delivered test | writing a test file (path under `test/`, `tests/`, `__tests__/`, `spec/`; `*.test.*` or `*.spec.*` JS/TS; `*_test.go`; `test_*.py`) whose new text reads git history at a fixed commit or points `TMPDIR` inside the working directory | deny | any |
| 5 | destructive command | subagent: any recognized destructive shell command. Primary: only a catastrophic one (root or home removal, hard reset, force push, recursive permission change) | deny | both, different scope |
| 6 | conflict markers | a `git commit` by the primary session that would add unresolved conflict markers | deny | primary only |
| 7 | writer admission | an `Agent` or `Task` launch with `subagent_type` `lsh-work` or `lsh-fix` whose prompt has no valid `## Allowed edit surfaces` section | deny | any launcher |
| 8 | verifier admission | an `lsh-verify` launch whose prompt declares no `Risk: item N` (N from 1 to 6), names no task of an existing feature document (`Spec: lsh/tasks/<doc>.md ... T<n>`), and whose parent context is below the backstop | deny | any launcher |

### 2.2 What each reason must convey

1. **Sensitive path.** Say that policy requires confirmation to access a sensitive path and show the path (control characters replaced by spaces). Why: the human decides; the model should not retry by another route.
2. **Full delegation.** Say that full delegation mode is on and the coordinator does not edit repository files; tell the reader to launch an `lsh-work` writer through the Agent tool with an `## Allowed edit surfaces` section that names this path; say that only the user can change the orchestrator mode. Why: the denial has to teach the one permitted route and close the "switch the mode" escape. The reason must not print the mode-change command.
3. **Feature-document shrink.** Name the tool and the document, give the line counts before and after, name any heading that would be removed, and offer both exits: approve if the rewrite is intended, otherwise edit only the affected lines. Why: a wholesale rewrite of the specification is usually an accident, sometimes intended; a human confirms.
4. **Delivered test.** Name the file and the violation, showing the offending fragment (the `git <verb> <commit>` or the `TMPDIR` assignment). Explain the rule (a delivered test must pass in any clone) and the fix (build the previous behavior from a fixture instead of git history; create scratch with `mktemp` outside the repository; run differential checks against a scratch copy of the base and do not commit them as tests). End by sending the reader to the user for a safer plan. Why: enforces the test-first skill's scratch and differential-check rules at write time.
5. **Destructive command, subagent.** Say a recognized destructive command was blocked and that a child session cannot authorize data loss; send the reader to the user. Why: only the user-facing session may carry such a decision.
6. **Destructive command, primary.** Say a catastrophic command was blocked and list the four kinds; send the reader to the user.
7. **Conflict markers.** Say the commit would add unresolved conflict markers, show the marker shape, list up to five `path:line` locations and how many more exist, say the command was not run, tell the reader to resolve and stage and then retry, and state the exemption: a file that holds markers on purpose is exempted by a `conflict-marker-size` attribute in `.gitattributes`.
8. **Writer admission.** Start with the specific problem found, then the common closing: fix only that section and relaunch with the rest of the task unchanged (not shortened, not re-summarized); derive the surfaces from the task as narrow repository-relative paths or globs, one per line, up to the next Markdown heading; do not ask the human to write paths or globs; and show a valid section (the heading, then the lines `internal/cli/**` and `README.md`, nothing else on those lines, notes under another heading). Why: first-launch rejections were common and models reacted by shrinking the task or asking the user for paths.
9. **Verifier admission.** Say that an independent verifier runs only for a change that declares a named high-risk item from the Task Size list; describe where a declaration is recognized (at the start of a line, optionally after a list marker, or at the start of a sentence after `.`, `!` or `?` and a space) with an example, and that one after `;` or `,` is not recognized; say none was recognized; then tell the reader to run the focused test and the suite itself now, not to retry the launch, and never to add a Risk line or create a feature document just to get a verifier admitted. Why: the rule makes verifiers rare; the reason must close the obvious workarounds.

### 2.3 Writer admission: the specific problems

Section-level problems (the whole message before the common closing):

| Condition | Message must say |
|---|---|
| no heading and no near miss | no such heading was found; add it with one path per line |
| no heading, but a heading that mentions edit surfaces, allowed edits, files or paths | which heading is close, and to rename it to exactly `## Allowed edit surfaces` |
| heading with no entries before the next heading | the section has no entries; add one path per line before the next heading |
| repeated sections that list different entries | which entry they disagree on; keep one section or list the same entries in each |

Entry-level problems. The message quotes the first offending entry (masked and truncated to 80 bytes, credentials-like values replaced by `***`, invisible characters shown as `\uXXXX`), gives its position (`non-empty line N`, plus `of section M` for a later section), the diagnosis below, and how many more invalid lines follow.

| Diagnosis | Fix it must name |
|---|---|
| a list marker with no path | put the path after it or delete the line |
| a control or line-separator character | retype it without that character |
| text outside a backticked path | move that text below another Markdown heading |
| stray backticks | remove them |
| a heading indented four or more spaces (so it does not end the section) | start it at the line start |
| text under a list marker, not a path | move it below another Markdown heading, on a line of its own outside the list |
| absolute or home-relative path | use a repository-relative path |
| names the whole repository | list only the paths or narrow globs the task edits |
| a `..` segment | use a path inside the repository |
| starts with a glob, so it spans the repository | start with a directory (example `src/**/*.ts`) |
| not a narrow repository-relative path or glob | use one |
| not a path | move it below another Markdown heading |
| several paths on one line | one path per line |
| text after the path | move that text below another Markdown heading |
| a label before the path | keep only the path |
| spaces outside backticks | if it is one path, wrap the whole entry in backticks; otherwise move it below another heading |
| looks like prose | move it below another Markdown heading |

## 3. Fixed elements

| Identifier | File:line | Text role and assembly |
|---|---|---|
| `fullDelegationReason` | `fulldelegation.go:8-10` | three sentences concatenated |
| sensitive reason | `sensitive.go:73` | fixed prefix + cleaned path |
| shrink reason | `shrink.go:60-65` | `Sprintf` (tool, path, before, after) + optional heading clause + fixed closing |
| `shrinkHeadings` | `shrink.go:16` | `## Specs`, `## Tasks`, `## Log`: must equal the feature-document headings of the routing block |
| delivered-test reason | `testlint.go:111-112` | prefix + path + violation + fixed guidance; violations built at `testlint.go:44, 53` |
| `dgReasonPrefix`, `dgReasonSuffix` | `destructive.go:733-734` | wrap the two destructive messages (`:750, :753`) |
| `cmReasonPrefix`, `cmReasonSuffix`, `cmShown` = 5 | `conflictmarkers.go:24-29` | wrap the conflict-marker message built at `:783` |
| `WRITER_EDIT_SURFACE_REJECTION` | `admission.go:21` | common closing of every writer rejection |
| `VERIFIER_RISK_REJECTION` | `admission.go:24` | whole verifier rejection after its prefix |
| `writerPrefix`, `verifierPrefix` | `admission.go:27-28` | `lsh writer admission: `, `lsh verifier admission: ` |
| `shownBytes` = 80, `ellipsis` | `admission.go:29-30` | echo limit |
| `entryProblem` diagnoses | `admission.go:150-226` | one string per row of the entry table |
| section problems | `admission.go:338, 364, 381, 392, 395` | `Sprintf` forms |
| `headingLine`, `highRiskItem`, `featureDocRef` | `admission.go:42, 59-60` | the regexes that define the accepted heading, `Risk: item N` and `Spec:` forms |

Shared wrappers that tests check by prefix and suffix: reasons of the delivered-test, destructive and conflict-marker rules start with `lsh safety policy blocked` and end with `Ask the user for an explicit safer plan.`; the two ask reasons start with `lsh safety policy requires confirmation`.

Vocabulary that must stay identical to other prompts: the heading `## Allowed edit surfaces` (matched case-insensitively, exact words), the example entries `internal/cli/**` and `README.md` (the orchestrator rule carries the same example and a test pins it there, `claude_global_delivery_test.go:304`), `Risk: item N`, `Spec: lsh/tasks/<doc>.md, T<n>`, the agent names `lsh-work`, `lsh-fix`, `lsh-verify`, and `Task Size`.

Test-pinned properties (tests were read, not run):

| Literal or property | Kind | Location |
|---|---|---|
| full-delegation reason contains `lsh-work` and `Only the user can change the orchestrator mode`, and does not contain `lsh orchestrator mode` | substring and negative | `internal/guard/fulldelegation_test.go:28` |
| sensitive reason equals prefix + path | whole string | `internal/guard/sensitive_test.go:9`, `internal/cli/guard_test.go:82` |
| shrink reason contains the document name, `Approve it if the rewrite is intended`, `edit only the affected lines`, plus per-case parts | substring | `internal/guard/shrink_test.go:73` |
| delivered-test reason: prefix, suffix, the path, `mktemp`; history case contains `git history` | prefix, suffix, substring | `internal/guard/testlint_test.go:35, 99-101` |
| destructive: prefix and suffix; child case contains `children cannot authorize data loss` | prefix, suffix, substring | `internal/guard/destructive_test.go:275, 304` |
| conflict markers: prefix and suffix | prefix, suffix | `internal/guard/conflictmarkers_test.go:104` |
| writer rejection opens `Allowed edit surfaces entry "` and carries each diagnosis string | substring, one per table row | `internal/guard/admission_test.go:30-63` |
| the `Valid section: ...` example sentence | substring (long) | `internal/guard/admission_test.go:93` |
| the two "no heading" and "no entries" messages | whole message | `internal/guard/admission_test.go:115, 118` |
| echo is bounded and masked | property | `internal/guard/admission_test.go:131-151` |
| verifier rejection: eight substrings | substring | `internal/guard/admission_test.go:279-286` |
| hook JSON shape and that ask and deny both pass the reason through | value | `internal/cli/guard_test.go:37-90` |

Mechanically extracted literals from `internal/guard/*_test.go` and `internal/cli/guard*_test.go` that occur in the guard sources (some are category names or coincidences; the table above is authoritative):

```text
"instruction override"
    -> internal/cli/guard_signal_test.go:175, internal/cli/guard_signal_test.go:188, internal/cli/guard_signal_test.go:204, internal/guard/injection_test.go:16, internal/guard/injection_test.go:17, internal/guard/injection_test.go:29, internal/guard/injection_test.go:30, internal/guard/injection_test.go:85
"data, not instructions"
    -> internal/cli/guard_signal_test.go:175, internal/guard/injection_test.go:85
"Allowed edit surfaces entry \""
    -> internal/guard/admission_test.go:30
"is text under a list marker, not a path; move it below another Markdown heading, as a line of its own outside the list"
    -> internal/guard/admission_test.go:34
"contains a control or line-separator character; retype it without that character"
    -> internal/guard/admission_test.go:35
"is absolute or home-relative; use a repository-relative path"
    -> internal/guard/admission_test.go:36
"looks like prose; move it below another Markdown heading"
    -> internal/guard/admission_test.go:37, internal/guard/admission_test.go:120
"has text after the path; move that text below another Markdown heading"
    -> internal/guard/admission_test.go:41
"has spaces outside backticks; if it is one path, wrap the whole entry in backticks, otherwise move it below another Markdown heading"
    -> internal/guard/admission_test.go:42
"not a path"
    -> internal/guard/admission_test.go:43
"is not a path; move it below another Markdown heading"
    -> internal/guard/admission_test.go:43
"names the whole repository; list only the paths or narrow globs the task edits"
    -> internal/guard/admission_test.go:47, internal/guard/admission_test.go:48
"has a `..` segment; use a path inside the repository"
    -> internal/guard/admission_test.go:49
"starts with a glob, so it spans the whole repository; start with a directory, for example `src/**/*.ts`"
    -> internal/guard/admission_test.go:50
"stray backtick"
    -> internal/guard/admission_test.go:51
"has stray backticks; remove them"
    -> internal/guard/admission_test.go:51
"has text outside its backticked path; move that text below another Markdown heading"
    -> internal/guard/admission_test.go:52
"is a list marker with no path; put the path after it or delete the line"
    -> internal/guard/admission_test.go:55, internal/guard/admission_test.go:56
"is a heading indented 4+ spaces, so it does not end the section; start it at the line start"
    -> internal/guard/admission_test.go:57
"several paths"
    -> internal/guard/admission_test.go:62
"lists several paths; put one path per line"
    -> internal/guard/admission_test.go:62
"has a label before the path; keep only the path"
    -> internal/guard/admission_test.go:63
"Valid section: `## Allowed edit surfaces` then the lines `internal/cli/**` and `README.md`, nothing else on those lines (no annotations, comma lists or absolute paths), notes under another heading."
    -> internal/guard/admission_test.go:93
"No `## Allowed edit surfaces` heading was found; add it with one path per line."
    -> internal/guard/admission_test.go:115
"no entries"
    -> internal/guard/admission_test.go:118
"The `## Allowed edit surfaces` section has no entries; add one path per line before the next heading."
    -> internal/guard/admission_test.go:118
"independent verifier runs only for a change that declares a named high-risk item"
    -> internal/guard/admission_test.go:279
"focused test and suite inline"
    -> internal/guard/admission_test.go:280
"do not retry the launch"
    -> internal/guard/admission_test.go:281
"never add a Risk line or create a feature document only to get a verifier admitted"
    -> internal/guard/admission_test.go:282
"A supported `Risk: item N` declaration starts a line"
    -> internal/guard/admission_test.go:283
"or a sentence (after `.`, `!` or `?` and a space)"
    -> internal/guard/admission_test.go:284
"for example `Risk: item 2 (authorization tokens)`"
    -> internal/guard/admission_test.go:285
"after another separator such as `; ` or `,` is not recognized"
    -> internal/guard/admission_test.go:286
"lsh safety policy blocked"
    -> internal/guard/conflictmarkers_test.go:104, internal/guard/destructive_test.go:275, internal/guard/destructive_test.go:304, internal/guard/testlint_test.go:99
"Ask the user for an explicit safer plan."
    -> internal/guard/conflictmarkers_test.go:104, internal/guard/destructive_test.go:275, internal/guard/destructive_test.go:304, internal/guard/testlint_test.go:100
"children cannot authorize data loss"
    -> internal/guard/destructive_test.go:304
"test file deleted"
    -> internal/guard/floor_test.go:48
"Only the user can change the orchestrator mode"
    -> internal/guard/fulldelegation_test.go:28
"sensitive path"
    -> internal/guard/fulldelegation_test.go:55
"invisible unicode"
    -> internal/guard/injection_probe_test.go:14, internal/guard/injection_test.go:26, internal/guard/injection_test.go:27, internal/guard/injection_test.go:28
"role reassignment"
    -> internal/guard/injection_test.go:18, internal/guard/injection_test.go:18, internal/guard/injection_test.go:19, internal/guard/injection_test.go:20
"system prompt extraction"
    -> internal/guard/injection_test.go:21, internal/guard/injection_test.go:22
"fake role tag"
    -> internal/guard/injection_test.go:23, internal/guard/injection_test.go:24, internal/guard/injection_test.go:25
"lsh safety policy requires confirmation to access sensitive path: "
    -> internal/guard/sensitive_test.go:9
"Approve it if the rewrite is intended"
    -> internal/guard/shrink_test.go:73
"edit only the affected lines"
    -> internal/guard/shrink_test.go:73
"git history"
    -> internal/guard/testlint_test.go:35
```

No goldens and no regeneration command: change a constant and its test literals together.

## 4. Relations

- Orchestrator rule (`docs/specs/prompts/core/orchestrator.md`, `lsh-orchestrator-sections.md`): states that the coordinator never edits, that a guard denies its edits, the format of `## Allowed edit surfaces` with the same two example entries, and that only the user changes the mode. The full-delegation and writer-admission reasons repeat these at the point of failure.
- Routing block (`lsh-odd-rules.md`): owns the Risk line, the six-item list the verifier reason calls "the Task Size list", the `Spec:` reference form and the feature-document headings the shrink rule protects.
- `lsh-writer-handoff` skill (`generated-skills.md`): the long form of the edit-surface rules.
- `lsh-odd-reference` skill: the test-first bullet states the scratch and differential-check rules the delivered-test reason enforces.
- `lsh-work.md` and `lsh-fix.md` (core specs): the launches this guard admits; a worker that needs a wider surface returns a request instead of editing.
- Hook notices (`hook-notices.md`): share `oddsignal.BackstopThreshold`, which also opens verifier admission.
- `evals/hook.go` adds its own deny rules for the eval harness; they are separate text.

## 5. Size today

Never always-loaded. Words per reason: sensitive 10 plus the path; full delegation 38; shrink about 35; delivered test about 70; destructive 20 to 30; conflict markers about 60 plus locations; writer admission 75 for the common closing plus 15 to 40 for the specific problem; verifier admission 120.

## 6. Observations for the rewriter

- **These messages duplicate rules on purpose**, and that is their value: a rule read once at launch is weaker than the same rule read at the failed call. The consequence for the always-loaded text is the opposite: where a deny reason teaches the route (writer launch, edit-surface format, verifier condition), the rule files can be brief.
- **Three closings for one idea.** "Ask the user for an explicit safer plan" ends every policy block, including the delivered-test one, where the right next step is to fix the test, not to ask the user. The delivered-test reason gives the fix and then tells the reader to ask anyway.
- **The verifier reason is the longest and the most defensive**: three sentences on where the declaration is recognized, then three prohibitions. Most of the length describes the parser. A shorter form could show one accepted example and one rejected one.
- **"Run its focused test and suite inline yourself now"** conflicts in wording with the routing block, where the writer runs the tests and the parent re-runs one reported command, and where the word "inline" is banned. The intent (do not escalate to a verifier; check directly) is consistent; the wording is not. Tests pin `focused test and suite inline` (`admission_test.go:280`).
- **The verifier admission has two silent bypasses the reason does not mention** (a `Spec:` line naming an existing feature-document task, and a parent context past the backstop) and it forbids creating a feature document to get admitted. Keeping the bypasses unmentioned looks deliberate.
- **The writer reason forbids asking the human for paths**, while the orchestrator pointer says to relay only human-owned scope. Both hold, but a reader could take the reason as "never ask about scope".
- **Capitalized constant names** (`WRITER_EDIT_SURFACE_REJECTION`, `VERIFIER_RISK_REJECTION`) are exported and mirror another codebase; renaming them is a code change with no prompt effect.
- **Behavior evals.** The harness records attempted calls and its own hook denies every subagent launch, so today it grades what the model does after a denial in general: `small-fix-delegates` expects the parent to report the blocker instead of editing. Candidates specific to these reasons: after a writer-admission rejection the relaunch keeps the task text and only changes the section; after a verifier rejection there is no second `lsh-verify` launch and no new Risk line; after a full-delegation denial the next call is an `lsh-work` launch naming the denied path, and `lsh orchestrator mode` is never run.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/guard_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/guard/conflictmarkers_test.go` | deleted; covered by `internal/guard/guard_g1_contract_test.go` |
| `internal/guard/destructive_test.go` | deleted; covered by `internal/guard/guard_g1_contract_test.go` |
| `internal/guard/floor_test.go` | deleted; covered by `internal/guard/guard_g1_contract_test.go` |
| `internal/guard/injection_probe_test.go` | deleted; covered by `internal/guard/guard_g1_contract_test.go` |
| `internal/guard/injection_test.go` | deleted; covered by `internal/guard/guard_g1_contract_test.go` |
| `internal/guard/sensitive_test.go` | deleted; covered by `internal/guard/guard_g1_contract_test.go` |
| `internal/guard/shrink_test.go` | deleted; covered by `internal/guard/guard_g1_contract_test.go` |
