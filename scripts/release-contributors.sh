#!/usr/bin/env bash
# Print a "Contributors" section for a release: the authors of the pull
# requests merged since the previous tag, leaving out the repo owner and
# bots. With --apply, append it to the GitHub release notes instead (once).
#
#   scripts/release-contributors.sh v0.16.0          # print
#   scripts/release-contributors.sh v0.16.0 --apply  # edit the release
set -euo pipefail

tag=${1:?usage: release-contributors.sh TAG [--apply]}
apply=${2:-}
repo=$(gh repo view --json nameWithOwner --jq .nameWithOwner)
owner=${repo%%/*}
prev=$(git describe --tags --abbrev=0 "${tag}^" 2>/dev/null || true)
range=${prev:+${prev}..}${tag}

# PR numbers from squash-merge subjects such as "fix: ... (#166)"
prs=$(git log --format=%s "$range" | sed -n 's/.*(#\([0-9][0-9]*\))$/\1/p' | sort -n -u)

lines=$(
  for pr in $prs; do
    gh api "repos/$repo/pulls/$pr" --jq '[.user.login, .user.type] | @tsv' 2>/dev/null |
      awk -v pr="$pr" -F'\t' '{print $1 "\t" $2 "\t" pr}'
  done |
    awk -F'\t' -v owner="$owner" '$2 != "Bot" && $1 != owner {
      prs[$1] = prs[$1] (prs[$1] ? ", " : "") "#" $3
      if (!($1 in seen)) { seen[$1] = 1; order[++n] = $1 }
    }
    END { for (i = 1; i <= n; i++) print "- @" order[i] " (" prs[order[i]] ")" }'
)

[ -n "$lines" ] || { echo "No outside contributors in $range" >&2; exit 0; }
section=$(printf '## Contributors\n\nThanks to everyone who contributed to this release:\n\n%s\n' "$lines")

if [ "$apply" != "--apply" ]; then
  printf '%s\n' "$section"
  exit 0
fi

body=$(gh release view "$tag" --json body --jq .body)
case "$body" in
  *"## Contributors"*) echo "Release $tag already has a Contributors section" >&2; exit 0 ;;
esac
notes=$(mktemp)
printf '%s\n\n%s\n' "$body" "$section" > "$notes"
gh release edit "$tag" --notes-file "$notes" >/dev/null
rm -f "$notes"
echo "Added Contributors section to $tag"
