#!/usr/bin/env bash
# Fast full test run: heavy packages are compiled once and executed as N parallel
# processes over a split of their top-level tests; the rest runs as one `go test`.
#
# Usage: scripts/test.sh [go test flags...]   e.g. -count=1, -race, -short, -tags x
# Env:   TEST_HEAVY_PKGS  heavy packages (default "./internal/cli ./internal/reviewtransaction")
#        TEST_SHARDS      shards per heavy package (default: CPU count)
#        TEST_TIMEOUT     per-process -test.timeout (default 30m)
#        TEST_ROOT        module root (default: repo root)
#        KEEP_TEST_LOGS=1 keep the temp dir with logs
# Limits: -run/-list/-json/-c/-o are not supported for heavy packages (the split
#         owns -test.run). Only -count, -short and -v are forwarded to the sharded
#         binaries; every flag is forwarded to compilation and to the rest run.
set -u
root=${TEST_ROOT:-$(cd "$(dirname "$0")/.." && pwd)}
cd "$root" || exit 2
heavy=${TEST_HEAVY_PKGS:-"./internal/cli ./internal/reviewtransaction"}
timeout=${TEST_TIMEOUT:-30m}
shards=${TEST_SHARDS:-$(getconf _NPROCESSORS_ONLN 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null || echo 4)}
chunk=150 # test names per -test.run regex, keeps argv far below ARG_MAX

binflags=()
for a in "$@"; do
  case "$a" in
    -count=*) binflags+=("-test.count=${a#-count=}") ;;
    -short) binflags+=("-test.short") ;;
    -v) binflags+=("-test.v") ;;
  esac
done

tmp=$(mktemp -d "${TMPDIR:-/tmp}/leash-test.XXXXXX") || exit 2
cleanup() { [ "${KEEP_TEST_LOGS:-}" = 1 ] && echo "logs kept in $tmp" || rm -rf "$tmp"; }
trap cleanup EXIT
trap 'exit 130' INT TERM

# run_shard <bin> <dir> <name> <tests-file>: run tests listed in file, in chunks.
run_shard() {
  local bin=$1 dir=$2 name=$3 list=$4 start=$SECONDS rc=0 re n=0 t
  cd "$dir" || exit 2 # go test runs with cwd = package dir
  while [ -s "$list" ]; do
    re=$(head -n "$chunk" "$list" | paste -sd'|' -)
    sed "1,${chunk}d" "$list" >"$list.next" && mv "$list.next" "$list"
    "$bin" -test.timeout "$timeout" -test.run "^($re)\$" ${binflags[@]+"${binflags[@]}"} >>"$tmp/$name.log" 2>&1 || rc=$?
  done
  echo $((SECONDS - start)) >"$tmp/$name.secs"
  echo "$rc" >"$tmp/$name.rc"
}

pids=()
names=()
heavy_paths=""
for pkg in $heavy; do
  ip=$(go list "$pkg") || exit 2
  dir=$(go list -f '{{.Dir}}' "$pkg") || exit 2
  heavy_paths="$heavy_paths $ip "
  base=$(echo "$ip" | tr '/.' '__')
  bin="$tmp/$base.test"
  go test -c -o "$bin" ${*+"$@"} "$pkg" >"$tmp/$base.build.log" 2>&1 || { echo "FAIL build $pkg"; cat "$tmp/$base.build.log"; exit 1; }
  (cd "$dir" && "$bin" -test.list '.*') | grep -E '^(Test|Example|Fuzz)' >"$tmp/$base.all"
  total=$(wc -l <"$tmp/$base.all" | tr -d ' ')
  n=$shards; [ "$total" -lt "$n" ] && n=$total
  i=0
  while [ "$i" -lt "$n" ]; do
    awk -v n="$n" -v i="$i" '(NR-1)%n==i' "$tmp/$base.all" >"$tmp/$base.s$i.tests"
    run_shard "$bin" "$dir" "$base.s$i" "$tmp/$base.s$i.tests" &
    pids+=($!); names+=("$base.s$i")
    i=$((i + 1))
  done
done

# Everything else: one go test over the remaining packages.
rest=()
for ip in $(go list ./...); do
  case "$heavy_paths" in *" $ip "*) ;; *) rest+=("$ip") ;; esac
done
if [ ${#rest[@]} -gt 0 ]; then
  ( start=$SECONDS; rc=0
    go test ${*+"$@"} "${rest[@]}" >"$tmp/rest.log" 2>&1 || rc=$?
    echo $((SECONDS - start)) >"$tmp/rest.secs"; echo "$rc" >"$tmp/rest.rc" ) &
  pids+=($!); names+=(rest)
fi

for p in ${pids[@]+"${pids[@]}"}; do wait "$p"; done

fail=0
for n in ${names[@]+"${names[@]}"}; do
  rc=$(cat "$tmp/$n.rc" 2>/dev/null || echo 1)
  if [ "$rc" = 0 ]; then
    echo "ok   $n $(cat "$tmp/$n.secs")s"
  else
    fail=1
    echo "FAIL $n (exit $rc) — log:"
    cat "$tmp/$n.log" 2>/dev/null
  fi
done
exit $fail
