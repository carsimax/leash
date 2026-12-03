# Backup & Rollback Guide

> [!NOTE]
> These docs track `main`, which may include unreleased changes. For the latest release, see the [v4.0.0 docs](https://github.com/Gentleman-Programming/gentle-ai/tree/v4.0.0/docs).

The backup system automatically snapshots your configuration files before every install, sync, and upgrade. Backups are compressed, deduplicated, and automatically pruned to keep disk usage under control.

## How it works

Every time you run `lsh install`, `sync`, or `upgrade`, the system:

1. **Computes a checksum** of all files that will be backed up
2. **Skips the backup** if it would be identical to the most recent one (dedup)
3. **Creates a compressed snapshot** (`snapshot.tar.gz`) with all your config files
4. **Prunes old backups** — keeps the 5 most recent, deletes the rest

## Snapshot contents

- `manifest.json` — metadata (source, timestamp, file count, checksum, pin status)
- `snapshot.tar.gz` — compressed archive of all backed-up files
- For paths that did not exist before the operation, the manifest tracks `existed=false`

> **Backup scope**: pre-upgrade and pre-sync snapshots cover only the agents listed in `state.InstalledAgents` (`~/.lsh/state.json`). Config directories for agents you installed outside of lsh are not included in the snapshot.

Legacy (pre-v1.16) backups use a `files/` directory with plain copies instead of a tar.gz archive. Both formats are fully supported for restore.

## Retention policy

| Setting | Default | Behavior |
|---------|---------|----------|
| Keep count | 5 | The 5 most recent unpinned backups are kept |
| Pinned backups | Never deleted | Survive pruning regardless of count |
| Duplicates | Skipped | If config hasn't changed, no new backup is created |
| Compression | Always | New backups use tar.gz (~75% smaller) |

## Pinning backups

You can mark any backup as "pinned" in the TUI to protect it from automatic pruning:

1. Run `lsh` and navigate to the **Backups** screen
2. Use `j`/`k` to select a backup
3. Press **`p`** to toggle pin/unpin
4. Pinned backups show a `[pinned]` indicator

Pinned backups are never automatically deleted, even when the retention limit is exceeded.

## Managing backups (TUI)

| Key | Action |
|-----|--------|
| `j` / `k` | Navigate up/down |
| `Enter` | Restore selected backup |
| `p` | Pin/unpin (protect from pruning) |
| `r` | Rename (add a description) |
| `d` | Delete |
| `Esc` | Back |

## Restore behavior

### Restore from the CLI

```bash
lsh restore --list          # List available backups
lsh restore latest          # Restore after interactive confirmation
lsh restore <id> --yes      # Restore without prompting (-y also works)
```

Flags work before or after the backup target. `--list=true` and `--yes=true`
match the bare flags; `--list=false` disables listing, and `--yes=false` requires
confirmation. Repeated flags use the last value. With listing disabled, a target
(`latest` or `<id>`) is required; otherwise the command returns a usage error.
Invalid boolean values and unknown flags return an error without restoring.

`--` ends flag parsing: all following arguments are backup targets, not flags.
At most one target is accepted. For example, `restore -- latest` still requires
confirmation, while `restore latest -- --yes=true` returns a usage error without
restoring because it supplies two targets.

### Restored files

- If `existed=true`: restores the file from the snapshot to its original path
- If `existed=false`: removes the file (reverting files created during install)
- Each restored regular file is written atomically (temporary file, then rename), so its contents are never left half-written
- A restore as a whole is not atomic: if one entry fails, files restored before it stay restored and later ones are not
- Works with both compressed (tar.gz) and legacy (plain file) backups

### Automatic rollback during install and sync

When an install or sync step fails, `lsh` restores the snapshot it took before the run. That restore does not check what changed in between:

- an edit you make to a backed-up file while the command runs can be overwritten
- a file created during the run at a backed-up path that did not exist before can be removed

There is no locking or concurrency protection. Avoid editing agent configuration while install or sync runs.

In the installation TUI, completed rollback steps appear as `↶ <step> (rolled back)`,
not as pending steps. They count toward completed progress, so a finished pipeline
with a completed rollback reaches 100%. The original installation error remains
visible; press **Enter** to continue to the result screen.

## Claude Code orchestrator rules and skills

The user-global Claude Code install keeps no lsh guidance in `~/.claude/CLAUDE.md`. The orchestrator and the routing guidance (ODD protocol, task size, delegation triggers, remote operation authorization) are delivered as lsh-owned files:

- Always-on rules, loaded at launch like `CLAUDE.md`: `~/.claude/rules/lsh-orchestrator.md`, `~/.claude/rules/lsh-odd.md` and `~/.claude/rules/lsh-safety.md`.
- On-demand skills, invoked by Claude Code when their description matches: `~/.claude/skills/lsh-review-lifecycle`, `lsh-review-stop-codes`, `lsh-verification`, `lsh-writer-handoff`, `lsh-skill-discovery`, `lsh-maintenance-workflows`, `lsh-blocking-prompts`, `lsh-odd-reference` and `lsh-odd-feature-tracking`. Each rule keeps a one-line pointer to the skill that holds what moved out of it.

The text is moved, not rewritten: every line of the rendered orchestrator and routing guidance lives in exactly one rule or skill. Earlier releases split the orchestrator into a core in `CLAUDE.md` plus modules in `~/.claude/lsh/orchestrator/`, tracked by the ownership ledger `.lsh-orchestrator-module-ownership.json`; `lsh sync` migrates that layout. Workspace scope and other agents keep the managed blocks in their own prompt file.

| Operation | What happens |
|-----------|--------------|
| Install / sync, global scope | Install and sync write the rules and skills first. Then the `orchestrator` and `agent-routing` blocks (with the nested `remote-authorization` block) are removed from `CLAUDE.md`, leaving any text you wrote around them. Finally the old module files whose bytes match the ledger, and the ledger itself, are removed; a modified module stays. A second sync changes nothing. `CLAUDE.md` is never created when it does not exist. |
| Uninstall, complete Claude Code removal | The managed rules and skills are removed with the rest of the Claude Code assets. |
| Failed install or sync | The run restores every path it planned from its snapshot, including `CLAUDE.md`, the rules, the skills, the old module files and the ledger. |

### Snapshots and manual restore

Pre-upgrade Claude Code snapshots, and install, sync and complete-uninstall snapshots, record these paths whether or not they exist yet: `CLAUDE.md`, the old module files and ledger, the three rule files and the nine skill files. This is the snapshot scope, not a list of installed or owned files.

Restoring one of these snapshots with `lsh restore` or the **Backups** screen puts each path back as it was:

- **A path recorded as absent is deleted, even if you created or modified that file later and lsh never owned it.**
- Other files in the rules, skills and module directories are kept.
- Snapshots taken before this layout existed record `CLAUDE.md` and the old module paths only, so restoring one brings back the old core in `CLAUDE.md` but leaves the rules and skills; the next global sync migrates `CLAUDE.md` again.

## If verification fails

1. Review failed checks in verification report
2. Restore from latest snapshot via the TUI or `lsh restore latest`
3. Re-run install with `--dry-run` to validate plan
4. Re-run install after fixing external dependencies

### Recover a preserved native review agent

**Keeping the file is valid.** A “preserved, not updated” warning means lsh cannot verify ownership: the ledger entry is missing or the file differs from its recorded hash. It does not prove that you customized the file. Even bytes matching the current template do not prove continuing consent to management; a ledger-less matching file remains unmanaged.

To opt back into management for one warned file:

1. Back up the **exact path printed in the warning** outside the agent directory. Open the backup and compare its bytes with the original before proceeding; retain any customizations.
2. Remove **only that warned file**, after verifying the backup. Do not delete the agent directory, other agents, or the ownership ledger. Do not hand-write ledger entries or hashes.
3. Rerun your existing `lsh install` or `lsh sync` invocation with the same runtime, scope, and model choices. For an already configured runtime, sync restores persisted model assignments. Use an explicit scope; for workspace scope, run from the original project directory. Retain any other flags you previously used.

Examples for already configured runtimes in **global** scope (choose only the runtime that owns the warned path):

| Runtime | Recovery command |
|---------|------------------|
| Claude Code | `lsh sync --agent claude-code --scope global` |

For workspace installations, use `--scope workspace` instead, from the original project directory. If reinstalling rather than syncing, follow the [install examples](usage.md#install) and retain your original agent, component/preset, scope, and model choices; do not substitute a fresh preset blindly. Sync/install can refresh other managed assets in the selected runtime and scope, not just this file.

Afterward, confirm the file was regenerated and the warning for that path is gone on the next sync. A retired agent filename may no longer be generated; removing it does not bring back a retired template. Compare any customized backup with the new file before selectively reapplying changes. **Do not blindly overwrite the regenerated file with the backup**: modified bytes will again be preserved rather than updated. Keep the verified backup until recovery is confirmed.

## What rollback does NOT cover

- Packages you installed yourself (npm, Go, Node.js) are not uninstalled during rollback. The snapshot system handles configuration files only.
- If you need to undo a package install, use that tool directly (e.g., `npm uninstall -g`).
