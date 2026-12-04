# Diagnosis recipes

Read this when `lsh-diagnose` picks a recipe. These are run as shell commands, and the jq field paths are exact. Every command is bounded.

Set the transcript first:

```sh
S=$(pwd | sed 's|[^A-Za-z0-9]|-|g')
F=$(command ls -t ~/.claude/projects/$S/*.jsonl | head -1)
wc -l "$F"
```

## 1. Context growth

Context per turn is `input_tokens + cache_creation_input_tokens + cache_read_input_tokens`, counted once per `message.id`. This prints turn, line, context and the change since the previous turn, and shows the five largest jumps.

```sh
jq -r 'select(.message.usage != null) | [input_line_number, .message.id, ((.message.usage.input_tokens // 0) + (.message.usage.cache_creation_input_tokens // 0) + (.message.usage.cache_read_input_tokens // 0))] | @tsv' "$F" \
| awk -F'\t' '!seen[$2]++ { turn++; print turn "\t" $1 "\t" $3 "\t" ($3 - prev); prev = $3 }' \
| sort -t"$(printf '\t')" -k4,4nr | head -5
```

## 2. Failures

Tool results that report an error:

```sh
jq -r 'select(.type=="user") | (.message.content? // empty) | arrays | .[] | select(.type=="tool_result" and .is_error==true) | (.content|tostring)[0:200]' "$F" | head -20
```

Hook denials, with `hookEvent` and `blockingError`:

```sh
jq -r 'select((.attachment.type? // "")=="hook_blocking_error") | [.attachment.hookEvent, ((.attachment.blockingError // "")|tostring)[0:200]] | @tsv' "$F" | head -20
```

- `PreToolUse:<tool> hook error` means a hook denied the call.
- A `permissionDecision` of `"ask"` shows up with: `grep -n '"permissionDecision":"ask"' "$F" | cut -c1-200 | head`

## 3. Repeated calls

Tool name plus the first 80 characters of the input, counted:

```sh
jq -r 'select(.type=="assistant") | .message.content[]? | select(.type=="tool_use") | [.name, (.input|tostring|.[0:80])] | @tsv' "$F" | sort | uniq -c | sort -rn | head -10
```

Three or more identical calls to Read, Grep or Bash is a loop. Repeated Edit calls are usually legitimate.

## 4. Repeated errors

The same error text, counted:

```sh
jq -r 'select(.type=="user") | (.message.content? // empty) | arrays | .[] | select(.type=="tool_result" and .is_error==true) | (.content|tostring)[0:120]' "$F" | sort | uniq -c | sort -rn | head -5
```

## 5. Writer relaunches

Hash each Agent call's `[subagent_type, prompt]`; a count above 1 is a relaunch.

```sh
jq -c 'select(.type=="assistant") | .message.content[]? | select(.type=="tool_use" and .name=="Agent") | [.input.subagent_type, .input.prompt]' "$F" \
| while IFS= read -r line; do printf '%s' "$line" | shasum | cut -c1-12; done | sort | uniq -c | sort -rn | head -5
```

Compare prompt sizes of the relaunches:

```sh
jq -r 'select(.type=="assistant") | .message.content[]? | select(.type=="tool_use" and .name=="Agent") | [.input.subagent_type, (.input.prompt|length)] | @tsv' "$F" | head -20
```

## 6. Compaction and notices

Compaction events, with `compactMetadata.preTokens` and `compactMetadata.trigger`:

```sh
jq -r 'select(.subtype=="compact_boundary") | [.compactMetadata.preTokens, .compactMetadata.trigger] | @tsv' "$F" | head -20
```

Context notices in attachment output:

```sh
jq -r 'select(((.attachment.stdout? // "") | tostring) | test("Context (backstop|WARNING|CRITICAL)")) | [input_line_number, ((.attachment.stdout|tostring)[0:200])] | @tsv' "$F" | head -20
```
