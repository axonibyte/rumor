#!/bin/sh
# rumor-tag.sh <vX.Y.Z> <sha> -- tag a landed rumor release and push the tag.
#
# The commit must be the release's bump commit (subject "release: vX.Y.Z",
# VERSION agreeing). Three landing states are handled, so one command fits
# every case:
#   - the sha IS origin/main's tip: tag it;
#   - the sha is BEHIND the tip (already landed, main moved on): tag it;
#   - the sha is AHEAD of the tip (not merged): refused, since main moves by
#     merged pull requests; RUMOR_TAG_FF=1 fast-forwards main to it instead;
#   - anything else (not landed, not fast-forwardable): refuse by name.
# The tag is annotated and signed, with the version's CHANGELOG section as
# its message (the epic's release step 5), and pushed; the tag pipeline then
# publishes the release. A tag that already exists, locally or on the forge,
# is refused. Set DRY_RUN=1 to print the push and tag commands instead of
# running them.
set -eu

refuse() { echo "rumor-tag: REFUSED: $*" >&2; exit 1; }
run() { if [ -n "${DRY_RUN:-}" ]; then echo "+ $*"; else "$@"; fi; }

[ $# -eq 2 ] || { echo "usage: rumor-tag.sh <vX.Y.Z> <sha>" >&2; exit 2; }
ver=$1; sha=$2
case $ver in
  v[0-9]*.[0-9]*.[0-9]*) ;;
  *) refuse "version must read vX.Y.Z, got '$ver'" ;;
esac

git fetch --quiet origin
git fetch --quiet --tags origin
full=$(git rev-parse --verify --quiet "$sha^{commit}") || refuse "'$sha' is not a commit this clone knows (after fetching origin)"

subject=$(git log -1 --format=%s "$full")
[ "$subject" = "release: $ver" ] || refuse "$full is not $ver's bump commit: its subject is '$subject', want 'release: $ver'"
infile=$(git show "$full:VERSION" | tr -d '[:space:]')
[ "v$infile" = "$ver" ] || refuse "VERSION at $full reads $infile, not ${ver#v}"

if git rev-parse --verify --quiet "refs/tags/$ver" >/dev/null; then
  at=$(git rev-parse "$ver^{commit}")
  refuse "tag $ver already exists locally at $at"
fi
if git ls-remote --exit-code --tags origin "refs/tags/$ver" >/dev/null 2>&1; then
  refuse "tag $ver already exists on the forge"
fi

tip=$(git rev-parse origin/main)
if [ "$tip" = "$full" ]; then
  echo "rumor-tag: $ver at $full is main's tip"
elif git merge-base --is-ancestor "$full" "$tip"; then
  echo "rumor-tag: $ver at $full is already on main ($(git rev-list --count "$full..$tip") commit(s) behind the tip); tagging in place"
elif git merge-base --is-ancestor "$tip" "$full"; then
  # main moves by merged pull requests under the one-PR rule (coop
  # main/1410); a head ahead of main has not been through the gate, so this
  # is refused unless you say so
  [ -n "${RUMOR_TAG_FF:-}" ] || refuse "$full is ahead of origin/main ($tip) and not merged; merge its PR first, or set RUMOR_TAG_FF=1 to fast-forward main to it here"
  echo "rumor-tag: fast-forwarding main $tip -> $full (RUMOR_TAG_FF set)"
  run git push origin "$full:refs/heads/main"
else
  refuse "$full is neither on main nor reachable from it by fast-forward (origin/main is $tip); land it first"
fi

# the CHANGELOG section headed with this version, from the bump commit itself
section=$(git show "$full:CHANGELOG.md" | awk -v v="${ver#v}" '
  /^## / { if (on) exit; on = ($2 == v) }
  on { print }')
[ -n "$section" ] || refuse "CHANGELOG.md at $full has no section headed '## ${ver#v}'"

run git tag -s "$ver" "$full" -m "$section"
run git push origin "refs/tags/$ver"

# keep a checkout that sits on main current, fast-forward only, never a merge
if [ "$(git rev-parse --abbrev-ref HEAD 2>/dev/null)" = "main" ] && git merge-base --is-ancestor HEAD "$full"; then
  run git merge --ff-only --quiet "$full"
fi
echo "rumor-tag: $ver tagged at $full and pushed; the tag pipeline publishes the release"
