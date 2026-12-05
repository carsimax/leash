# Critique

How `critique` scores a screen. Score from the captured images (see `visual-loop.md`), not from the code, because the code does not show what the reader sees.

Contents: heuristics, bands, cognitive-load check, personas, severity, report, issue format.

## Heuristics

Score each of the ten from 0 (absent) to 4 (excellent); the total is out of 40.

1. Clear hierarchy.
2. Each fact shown once.
3. Density suited to the task.
4. Consistent color roles.
5. Familiar IDE vocabulary.
6. State visibility: focus, selection, loading, error.
7. Discoverable keyboard path.
8. Behavior at 80x24 and at the 140-column breakpoint.
9. Readable text: contrast, wrapping, alignment.
10. Calm at rest: no noise when nothing needs attention.

## Bands

| Total | Band |
|---|---|
| 36-40 | ship |
| 28-35 | good, minor fixes |
| 20-27 | needs a focused round |
| 12-19 | needs rework |
| below 12 | redesign |

## Cognitive-load check

Count two things: the distinct items a reader must track on the screen, and the items they must remember from one screen to the next. More than seven ungrouped items on a screen, or more than three carried between screens, is a finding.

## Personas

Look at the captures once as each of these:

- a developer glancing at the screen mid-task;
- a first-time user;
- a keyboard-only power user.

## Severity

| Level | Meaning |
|---|---|
| P0 | blocks use or hides data |
| P1 | causes wrong decisions or confusion |
| P2 | hurts clarity or consistency |
| P3 | taste or polish |

Tie-breaker between P1 and P2: would a user report it? If yes, P1.

## Report

Eight parts, in this order:

1. Target and captures.
2. Total score and band.
3. Heuristic table.
4. Cognitive-load findings.
5. Persona notes.
6. Issues.
7. What works and should be kept.
8. Next command.

## Issue format

`[P?] what / why it matters / fix / command`

<example>
[P2] The status bar repeats the branch name already shown in the rail / two copies cost a row and the reader checks whether they agree / drop it from the status bar / distill
</example>
