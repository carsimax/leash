# Recipes

Set `T=<path to the .jsonl>`. Every recipe is bounded; keep the `head`. `input_line_number` is the transcript line, the evidence to cite.

Resolve the file:

```sh
S=$(pwd | sed 's|[^A-Za-z0-9]|-|g'); D=~/.claude/projects/$S
T=$D/$(command ls -t "$D" | grep '\.jsonl$' | head -1); wc -l "$T"
```

## 1. Context per turn, biggest jumps

One assistant message can span several lines; count each `message.id` once.

```sh
jq -r 'select(.type=="assistant" and .message.usage!=null)|[input_line_number,.message.id,(.message.usage|.input_tokens+.cache_creation_input_tokens+.cache_read_input_tokens)]|@tsv' "$T" \
| awk -F'\t' '!s[$2]++{n++; printf "turn=%d line=%d ctx=%d delta=%d\n",n,$1,$3,$3-p; p=$3}' \
| sort -t= -k5 -n -r | head -5
```

Turn 1 is the baseline. For a jump, read what the turn before it returned: `sed -n '<line>p' "$T" | cut -c1-400`.

## 2. Failed results and hook blocks

```sh
jq -c 'select(.type=="user")|.message.content|arrays|.[]|select(.type=="tool_result" and .is_error==true)|{line:input_line_number,id:.tool_use_id,err:(.content|tostring|.[0:100])}' "$T" | head
jq -c 'select(.type=="attachment" and .attachment.type=="hook_blocking_error")|{line:input_line_number,ev:.attachment.hookEvent,err:(.attachment.blockingError|tostring|.[0:120])}' "$T" | head
```

A `PreToolUse:<tool> hook error` in the first query is a hook deny. Ask decisions appear as `permissionDecision "ask"` in hook output: `grep -n 'permissionDecision' "$T" | cut -c1-120 | head`.

## 3. Same tool call repeated

```sh
jq -r 'select(.type=="assistant")|.message.content[]?|select(.type=="tool_use")|[.name,(.input|tojson|.[0:80])]|@tsv' "$T" | sort | uniq -c | sort -rn | head -5
```

A count of 3 or more on `Read`, `Grep` or `Bash` is a loop; an `Edit` on one file is usually legitimate.

## 4. Same error repeated

```sh
jq -r 'select(.type=="user")|.message.content|arrays|.[]|select(.type=="tool_result" and .is_error==true)|.content|tostring|.[0:80]' "$T" | sort | uniq -c | sort -rn | head -5
```

## 5. Writer relaunched with the same prompt

```sh
jq -c 'select(.type=="assistant")|.message.content[]?|select(.type=="tool_use" and .name=="Agent")|[(.input.subagent_type//"-"),.input.prompt]' "$T" \
| while IFS= read -r l; do printf '%s' "$l" | shasum | cut -c1-12; done | sort | uniq -c | sort -rn | head -3
```

A count above 1 is a relaunch with an identical prompt. Near-identical prompts hash differently: compare the lengths with `.input.prompt|length`.

## 6. Compactions and leash notices

```sh
jq -c 'select(.subtype=="compact_boundary")|{line:input_line_number,pre:.compactMetadata.preTokens,trigger:.compactMetadata.trigger}' "$T" | head
jq -c 'select(.type=="attachment")|.attachment|select((.stdout//""|tostring)|test("Context (backstop|WARNING|CRITICAL)"))|{ev:.hookEvent,m:(.stdout|capture("(?<k>Context (backstop|WARNING|CRITICAL))").k)}' "$T" | sort | uniq -c
```

Add `input_line_number` to the second query's object to locate each notice. `~/.lsh/context/<session-id>.json` holds the latest `used_percentage`.
