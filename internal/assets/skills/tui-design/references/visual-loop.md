# Visual loop

Read this when you capture a screen. The loop turns a code change into evidence you can look at.

## Capture

- Use the repository's capture harness: it serves the app through ttyd and screenshots it with headless Chrome.
- When the harness is not available, fall back to `tmux capture-pane -p` and attach the text.
- Send no keystrokes into the app being captured beyond the scripted ones; extra input changes the state you are judging.
- Keep scratch files outside the worktree, in a temporary directory.

## Loop

1. Capture the current screen at 180x50, 140 columns and 80x24.
2. Critique it and list issues as P0 to P3.
3. Apply the fixes for one command.
4. Capture again and compare with the first captures.
5. Stop after three rounds, or earlier when no P0, P1 or P2 issue remains.

Mockups are optional; make one only when it clarifies a choice the captures cannot show.
