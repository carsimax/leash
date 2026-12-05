# Transcript recipes

Contents: setup, then recipes 1 to 6 (context growth, failures, repeated calls, repeated errors, writer relaunches, compaction and notices). The numbers match the symptom table in `SKILL.md`.

Run the commands as written: the field paths are exact and every command is bounded. A recipe that prints nothing found no data, which is not proof that the event never happened.

## Setup

```bash
S=$(pwd | sed 's|[^A-Za-z0-9]|-|g')
F=$(command ls -t ~/.claude/projects/$S/*.jsonl | head -1)
wc -l "$F"
```

Set `F` by hand for a named session: `F=~/.claude/projects/$S/<session-id>.jsonl`.

## 1. Context growth

The context of a turn is `input_tokens + cache_creation_input_tokens + cache_read_input_tokens` from `.message.usage`. One message id appears on several lines, so count each `.message.id` once.

```bash
jq -r 'select(.type=="assistant" and .message.usage!=null)
  | [input_line_number, .message.id,
     (.message.usage | (.input_tokens // 0) + (.cache_creation_input_tokens // 0) + (.cache_read_input_tokens // 0))]
  | @tsv' "$F" \
  | awk -F'\t' '!seen[$2]++ { n++; printf "%d\t%d\t%d\t%d\n", n, $1, $3, $3-prev; prev=$3 }' \
  | sort -t"$(printf '\t')" -k4,4nr | head -5
```

Columns: turn, line, context size, growth since the previous turn. The five largest jumps come first.

## 2. Failures

(a) Tool results that carry an error:

```bash
jq -r 'select(.type=="user" and (.message.content|type)=="array")
  | input_line_number as $n | .message.content[]
  | select(.type=="tool_result" and .is_error==true)
  | "\($n)\t\(.content|tostring|.[0:200])"' "$F" | head -20
```

(b) Hook denials. A `PreToolUse:<tool> hook error` means a hook denied the call.

```bash
jq -r 'select(.attachment.type? == "hook_blocking_error")
  | "\(input_line_number)\t\(.attachment.hookEvent)\t\(.attachment.blockingError|tostring|.[0:200])"' "$F" | head -20
```

Permission prompts:

```bash
grep -n '"permissionDecision":"ask"' "$F" | cut -c1-200 | head -20
```

## 3. Repeated calls

```bash
jq -r 'select(.type=="assistant") | .message.content[]?
  | select(.type=="tool_use")
  | "\(.name)\t\(.input|tostring|.[0:80])"' "$F" | sort | uniq -c | sort -rn | head -10
```

Three or more identical Read, Grep or Bash calls indicate a loop. Repeated Edit calls are normally fine.

## 4. Repeated errors

```bash
jq -r 'select(.type=="user" and (.message.content|type)=="array")
  | .message.content[]
  | select(.type=="tool_result" and .is_error==true)
  | .content|tostring|.[0:120]' "$F" | sort | uniq -c | sort -rn | head -5
```

## 5. Writer relaunches

Each Agent call is reduced to a hash of its agent type and prompt. A count above 1 is a relaunch with the same prompt.

```bash
jq -c 'select(.type=="assistant") | .message.content[]?
  | select(.type=="tool_use" and .name=="Agent")
  | [.input.subagent_type, .input.prompt]' "$F" \
  | while IFS= read -r row; do printf '%s' "$row" | shasum | cut -c1-12; done \
  | sort | uniq -c | sort -rn | head -10
```

To compare the size of the prompts across launches:

```bash
jq -r 'select(.type=="assistant") | input_line_number as $n | .message.content[]?
  | select(.type=="tool_use" and .name=="Agent")
  | "\($n)\t\(.input.subagent_type)\t\(.input.prompt|tostring|length)"' "$F" | head -40
```

## 6. Compaction and notices

Compaction events, with the token count before compaction and what triggered it:

```bash
jq -r 'select(.subtype=="compact_boundary")
  | "\(input_line_number)\t\(.compactMetadata.preTokens)\t\(.compactMetadata.trigger)"' "$F" | head -20
```

Context notices emitted by the leash hooks:

```bash
jq -r 'select((.attachment.stdout? // "") | tostring | test("Context (backstop|WARNING|CRITICAL)"))
  | "\(input_line_number)\t\(.attachment.stdout|tostring|.[0:200])"' "$F" | head -20
```
