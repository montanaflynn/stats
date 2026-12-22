#!/usr/bin/env bash
#
# Benchmark two checkouts of this package on the same machine and compare
# them with benchstat.
#
#   scripts/bench-compare.sh BASE_DIR HEAD_DIR OUT_DIR
#
# Each round runs every benchmark once for base and once for head, back to
# back, alternating which goes first, so slow drift on the machine hits both
# sides alike. Writes OUT_DIR/base.txt, head.txt, benchstat.txt and
# regressions.txt (one line per benchmark more than BENCH_THRESHOLD percent
# slower with p < 0.05). When GITHUB_ACTIONS is set it also writes the job
# summary and a warning annotation per regression.
#
# It never fails because of a slowdown: CI timing is too noisy to block on.
#
# Settings (environment):
#   BENCH_COUNT      rounds per side (default 6)
#   BENCH_TIME       -test.benchtime per run (default 100ms)
#   BENCH_THRESHOLD  percent slower that gets a warning (default 35)
#   BENCH_FILTER     regexp of top-level benchmarks to run (default all)
#   BENCHSTAT        benchstat command (default benchstat)

set -euo pipefail

if [ $# -ne 3 ]; then
	echo "usage: $0 BASE_DIR HEAD_DIR OUT_DIR" >&2
	exit 2
fi

base_dir=$(cd "$1" && pwd)
head_dir=$(cd "$2" && pwd)
mkdir -p "$3"
out=$(cd "$3" && pwd)

count=${BENCH_COUNT:-6}
benchtime=${BENCH_TIME:-100ms}
threshold=${BENCH_THRESHOLD:-35}
filter=${BENCH_FILTER:-.}
benchstat=${BENCHSTAT:-benchstat}

summary() {
	if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
		cat >>"$GITHUB_STEP_SUMMARY"
	else
		cat >/dev/null
	fi
}

build() {
	if ! (cd "$1" && go test -c -o "$out/$2.test" .) >"$out/$2-build.log" 2>&1; then
		echo "Could not build the $2 benchmarks:" >&2
		cat "$out/$2-build.log" >&2
		printf '## Benchmarks\n\nSkipped: the %s benchmarks did not build.\n' "$2" | summary
		exit 0
	fi
}
build "$base_dir" base
build "$head_dir" head

# Top-level benchmark names from both sides, so new and removed benchmarks
# are still run on the side that has them.
list() {
	(cd "$1" && "$out/$2.test" -test.list '^Benchmark') | grep '^Benchmark' | grep -E -- "$filter" || true
}
list "$base_dir" base >"$out/base.list"
list "$head_dir" head >"$out/head.list"
benchmarks=$(sort -u "$out/base.list" "$out/head.list")

run() { # side benchmark
	local dir=$base_dir
	[ "$1" = head ] && dir=$head_dir
	grep -qx -- "$2" "$out/$1.list" || return 0
	# Run from the package directory, as go test does.
	(cd "$dir" && "$out/$1.test" -test.run '^$' -test.bench "^$2\$" \
		-test.benchtime "$benchtime" -test.count 1 -test.benchmem) >>"$out/$1.txt" ||
		echo "$2 failed on $1" >&2
}

: >"$out/base.txt"
: >"$out/head.txt"
start=$SECONDS
for round in $(seq "$count"); do
	for b in $benchmarks; do
		if [ $((round % 2)) -eq 1 ]; then
			run base "$b"
			run head "$b"
		else
			run head "$b"
			run base "$b"
		fi
	done
	echo "round $round/$count done after $((SECONDS - start))s" >&2
done

"$benchstat" base="$out/base.txt" head="$out/head.txt" >"$out/benchstat.txt" 2>/dev/null
"$benchstat" -format csv base="$out/base.txt" head="$out/head.txt" >"$out/benchstat.csv" 2>/dev/null

# In the sec/op table, benchstat prints "~" when p >= 0.05 and the median
# change, such as "+14.23%", otherwise.
awk -F, -v t="$threshold" '
	/^,/ { secop = ($2 == "sec/op"); next }
	!secop || $1 == "geomean" || $6 !~ /^\+/ { next }
	{ d = $6; sub(/^\+/, "", d); sub(/%$/, "", d) }
	d + 0 > t { printf "%s +%s%% (%s)\n", $1, d, $7 }
' "$out/benchstat.csv" >"$out/regressions.txt"

regressions=$(wc -l <"$out/regressions.txt" | tr -d ' ')
echo "$regressions benchmarks more than $threshold% slower with p < 0.05" >&2
cat "$out/regressions.txt" >&2

arch=$(go env GOARCH)
if [ -n "${GITHUB_ACTIONS:-}" ]; then
	# Workflow commands need % escaped as %25
	while IFS= read -r line; do
		echo "::warning title=Benchmark more than $threshold%25 slower on $arch::${line//%/%25}"
	done <"$out/regressions.txt"
fi

{
	echo "## Benchmarks on $arch: base vs head"
	echo
	if [ "$regressions" -gt 0 ]; then
		echo "**Slower by more than $threshold% (p < 0.05):**"
		echo
		sed 's/^/- /' "$out/regressions.txt"
	else
		echo "No benchmark is more than $threshold% slower with p < 0.05."
	fi
	echo
	echo "CI timing is noisy, so this is a hint to check locally, never a failure:"
	echo "\`scripts/bench-compare.sh BASE_DIR HEAD_DIR OUT_DIR\` runs the same comparison."
	echo "Settings: $count rounds, benchtime $benchtime, $(echo "$benchmarks" | wc -l | tr -d ' ') benchmarks, $((SECONDS - start))s."
	echo
	echo "<details><summary>benchstat output</summary>"
	echo
	echo '```'
	cat "$out/benchstat.txt"
	echo '```'
	echo
	echo "</details>"
} | summary
