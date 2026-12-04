# Critique

Read this when the `critique` command runs. Score from the captured PNGs, not from the code.

## Score

Rate ten heuristics from 0 (absent) to 4 (excellent), for a total out of 40:

1. Clear hierarchy
2. Each fact shown once
3. Density suited to the task
4. Consistent color roles
5. Familiar IDE vocabulary
6. State visibility (focus, selection, loading, error)
7. Keyboard path discoverable
8. Behavior at 80x24 and at the 140 breakpoint
9. Readable text (contrast, wrapping, alignment)
10. Calm at rest (no noise when nothing needs attention)

| Total | Band |
|---|---|
| 36-40 | Ship |
| 28-35 | Good, minor fixes |
| 20-27 | Needs a focused round |
| 12-19 | Needs rework |
| below 12 | Redesign |

## Cognitive-load check

Count the distinct things a reader must track on the screen and what they must remember between screens. More than a handful without grouping is a finding.

## Personas

Review as three people:

- a developer glancing at the screen mid-task;
- a first-time user who has never seen it;
- a keyboard-only power user.

## Severity

| Level | Meaning |
|---|---|
| P0 | Blocks use or hides data |
| P1 | Causes wrong decisions or confusion; use the tie-breaker below |
| P2 | Hurts clarity or consistency |
| P3 | Taste or polish |

Tie-breaker between P1 and P2: would a user report it? If yes, P1.

## Report

Write eight parts, in order:

1. Target and captures
2. Total score and band
3. Heuristic table
4. Cognitive-load findings
5. Persona notes
6. Issues
7. What works, to keep
8. Next command

Write each issue as `[P?] what / why it matters / fix / command`, for example `[P1] status bar repeats the branch name / the reader scans the same fact twice / drop it from the right segment / distill`.
