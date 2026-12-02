# Visual Loop (eyes)

## Capture

Capture the real terminal UI at the sizes that matter (wide 180x50, breakpoint, narrow 80x24) and read the images with the image-capable read tool. Use whatever harness the repository provides (for example a script that launches the app under ttyd and headless Chrome); if none exists, use `tmux capture-pane -p` for a text snapshot and compare it by eye.

- Never type prompts into the captured app: it inherits the user's permission mode.
- Capture into a scratch directory outside the worktree and remove it when done.

## Loop

1. Capture "before" at the sizes that matter; name files by size and step.
2. Write the critique or brief before editing.
3. Edit, re-capture, read both captures, and compare against the brief point by point.
4. Stop after 3 rounds or when no P0-P2 remains; report what is left.
5. Pair visual checks with the repo's focused render tests (render counts, overflow, breakpoints).

## Mockups first (optional)

For redesigns, draw directions before code when a design tool is available. Constrain mockups to the terminal: a fixed monospace grid in `ch` units at the real column count, theme colors only, no font sizes or radii, glyphs from the DESIGN.md family. Then match the implementation capture to the chosen mockup.
