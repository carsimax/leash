# Visual loop

How to capture a screen and how many rounds to run. The three capture sizes are 180x50, 140 columns and 80x24 (see `terminal-craft.md`).

## Capture

- Use the project's capture harness when it has one: a script that serves the app through ttyd and screenshots it with headless Chrome, producing a PNG. Look for it in the project's scripts or docs.
- When the project has no harness, or it cannot run here, capture text with `tmux capture-pane -p` and attach the text. A text capture is the accepted substitute for a PNG in that case; say in the report which kind was used.
- Send only the scripted keystrokes, because extra input changes the state being judged.
- Keep scratch files in a temporary directory outside the worktree, so captures never end up in a commit.

## Loop

1. Capture at the three sizes.
2. Critique and list the issues, P0 to P3 (see `critique.md`).
3. Apply the fixes for one command.
4. Capture again and compare with the first captures.
5. Stop after three rounds, or sooner when no P0, P1 or P2 issue remains. Issues still open after round three go in the report as open items.

## Mockups

Optional. Make one only when it clarifies a choice the captures cannot show.
