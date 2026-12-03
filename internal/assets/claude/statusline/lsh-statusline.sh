#!/bin/bash
# One-line status line: model/effort | context | 5h | 7d | repo branch | +/-
# Managed by lsh; colors use 24-bit mid tones readable on light and dark terminals.
command -v jq >/dev/null || { echo "statusline: jq is required"; exit 0; }

input=$(cat)
# Hand the same JSON to lsh in the background (context bridge); never waits, never prints.
if command -v lsh >/dev/null 2>&1; then
  printf '%s' "$input" | lsh statusline --segment >/dev/null 2>&1 &
fi

IFS=$'\x1f' read -r model effort ctx cwd repo five five_r week week_r < <(
  printf '%s' "$input" | jq -r '[.model.display_name // "?", (.effort | if type == "object" then .level else . end // ""), (.context_window.used_percentage // "" | tostring),
    .workspace.current_dir // .cwd // "", (.workspace.repo.name // ""),
    (.rate_limits.five_hour.used_percentage // "" | tostring), (.rate_limits.five_hour.resets_at // "" | tostring),
    (.rate_limits.seven_day.used_percentage // "" | tostring), (.rate_limits.seven_day.resets_at // "" | tostring)
  ] | join("\u001f")')

R=$'\e[0m'; D=$'\e[38;2;138;134;123m'
col() { # pct -> color by level
  local p=${1%.*}; if [ "$p" -ge 80 ]; then printf '\e[38;2;200;85;61m'; elif [ "$p" -ge 50 ]; then printf '\e[38;2;200;147;42m'; else printf '\e[38;2;110;154;82m'; fi; }
bar() { # pct marker_pct width
  local p=${1%.*} m=$2 n=$3 i f c out="" mc=-1
  f=$(( (p * n + 50) / 100 )); [ "$f" -gt "$n" ] && f=$n; c=$(col "$p")
  [ -n "$m" ] && mc=$(( m * n / 100 )); [ "$mc" -ge "$n" ] && mc=$((n-1))
  for ((i=0;i<n;i++)); do
    if [ $i -lt $f ]; then out+="${c}█"
    elif [ $i -eq $mc ]; then out+=$'\e[38;2;200;85;61m▒'
    else out+="${D}░"; fi
  done; printf '%s%s' "$out" "$R"; }
rst() { # epoch [day]
  [ -z "$1" ] && return
  if [ "$2" = day ]; then printf '%s %s' "$(date -r "${1%.*}" +%a)" "$(date -r "${1%.*}" '+%d/%m %H:%M')"
  else date -r "${1%.*}" +%H:%M; fi; }

# Segments: text before the bar, pct (-1 = no bar), marker, text after
PRE=(); PCT=(); MRK=(); POST=(); SHORT=()
seg() { PRE+=("$1"); PCT+=("$2"); MRK+=("$3"); POST+=("$4"); SHORT+=("${5-$4}"); } # $5: compact POST

# model/effort
s="\e[1;38;2;193;95;60m${model}${R}"
[ -n "$effort" ] && s+=" ${D}·${R} \e[38;2;217;119;87m${effort}${R}"
seg "$s" -1 "" ""

# context + autocompact marker (env or settings.json; 95 by default)
ac=${CLAUDE_AUTOCOMPACT_PCT_OVERRIDE:-$(jq -r '.env.CLAUDE_AUTOCOMPACT_PCT_OVERRIDE // empty' ~/.claude/settings.json 2>/dev/null)}
ac=${ac:-95}
if [ -n "$ctx" ]; then seg "${D}ctx${R} " "$ctx" "$ac" " $(col "$ctx")${ctx%.*}%${R}"
else seg "${D}ctx${R} " 0 "$ac" " ${D}0%${R}"; fi

# limits (only when present)
[ -n "$five" ] && seg "${D}5h${R} " "$five" "" " $(col "$five")${five%.*}%${R} ${D}↻ $(rst "$five_r")${R}" " $(col "$five")${five%.*}%${R}"
[ -n "$week" ] && seg "${D}7d${R} " "$week" "" " $(col "$week")${week%.*}%${R} ${D}↻ $(rst "$week_r" day)${R}" " $(col "$week")${week%.*}%${R}"

# repo + branch + ahead/behind + diff
[ -z "$repo" ] && repo=$(basename "$cwd")
s="\e[38;2;94;134;168m${repo}${R}"
if br=$(git -C "$cwd" --no-optional-locks branch --show-current 2>/dev/null) && [ -n "$br" ]; then
  s+=" \e[38;2;142;124;184m⎇ ${br}${R}"
  # ahead/behind vs upstream (as of the last fetch; no network)
  if read -r bh ah < <(git -C "$cwd" --no-optional-locks rev-list --left-right --count '@{u}...HEAD' 2>/dev/null); then
    [ "${ah:-0}" -gt 0 ] && s+=" \e[38;2;200;147;42m↑${ah}${R}"
    [ "${bh:-0}" -gt 0 ] && s+=" \e[38;2;200;85;61m↓${bh}${R}"
  fi
  read -r a d < <(git -C "$cwd" --no-optional-locks diff HEAD --numstat 2>/dev/null | awk '{a+=$1;d+=$2} END{print a+0, d+0}')
  s+=" \e[38;2;110;154;82m+${a:-0}${R}\e[38;2;200;85;61m -${d:-0}${R}"
fi
seg "$s" -1 "" ""

# Layout: stretch the bars and spread the leftover across separators.
# Claude Code passes the terminal width in COLUMNS; leave room for its padding.
vlen() { printf '%b' "$1" | sed $'s/\x1b\\[[0-9;]*m//g' | LC_ALL=en_US.UTF-8 wc -m | tr -d ' '; }
W=$(( ${COLUMNS:-120} - 4 ))
n=${#PRE[@]}
measure() { fixed=0; nb=0; for ((k=0;k<n;k++)); do
  fixed=$(( fixed + $(vlen "${PRE[$k]}${POST[$k]}") )); [ "${PCT[$k]}" -ge 0 ] && nb=$((nb+1)); done
  w=10; [ "$nb" -gt 0 ] && w=$(( (W - fixed - (n-1)*3) / nb )); }
measure
# No room: hide the reset times and measure again
[ "$w" -lt 5 ] && { POST=("${SHORT[@]}"); measure; }
[ "$w" -lt 3 ] && w=3; [ "$w" -gt 25 ] && w=25
extra=$(( W - fixed - nb*w )); gaps=$((n-1)); line=""
for ((k=0;k<n;k++)); do
  if [ "$k" -gt 0 ]; then
    g=$(( extra / gaps )); [ "$k" -le $(( extra % gaps )) ] && g=$((g+1)); [ "$g" -lt 3 ] && g=3
    l=$(( (g-1)/2 )); line+="$(printf "%${l}s")${D}│${R}$(printf "%$((g-1-l))s")"
  fi
  line+="${PRE[$k]}"; [ "${PCT[$k]}" -ge 0 ] && line+="$(bar "${PCT[$k]}" "${MRK[$k]}" "$w")"; line+="${POST[$k]}"
done
printf '%b\n' "$line"
