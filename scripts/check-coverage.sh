#!/usr/bin/env bash
# Fail unless every statement is covered. For each uncovered block, print a
# GitHub annotation on the line and list it in the job summary.
#
#   scripts/check-coverage.sh coverage.txt
set -euo pipefail

profile=${1:-coverage.txt}
module=$(go list -m)
total=$(go tool cover -func="$profile" | awk '/^total:/ {print $NF}')

# Profile lines look like "module/file.go:12.3,14.5 2 0" (block, statements, count)
uncovered=$(awk -v mod="$module/" 'NR > 1 && $3 == 0 {
  split($1, loc, ":"); split(loc[2], r, ","); split(r[1], s, "."); split(r[2], e, ".")
  f = loc[1]; sub("^" mod, "", f)
  print f "\t" s[1] "\t" e[1]
}' "$profile" | sort -u -t$'\t' -k1,1 -k2,2n)

summary=${GITHUB_STEP_SUMMARY:-/dev/null}
if [ -z "$uncovered" ]; then
  echo "Coverage: $total of statements"
  echo "Coverage: **$total** of statements ($(go env GOARCH))" >> "$summary"
  exit 0
fi

echo "Coverage: $total of statements; every statement must be covered."
{
  echo "### Coverage: $total ($(go env GOARCH)), uncovered lines"
  echo
  echo "| File | Lines |"
  echo "|---|---|"
} >> "$summary"
while IFS=$'\t' read -r file start end; do
  echo "::error file=$file,line=$start,endLine=$end::Not covered by tests"
  lines=$start; [ "$end" != "$start" ] && lines="$start-$end"
  echo "| \`$file\` | $lines |" >> "$summary"
  echo "  $file:$lines"
done <<< "$uncovered"
exit 1
