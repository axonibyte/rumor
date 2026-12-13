#!/bin/sh
# Has the tagged commit LANDED on main, and is it a bump commit? One answer, driven.
#
# WHY THIS IS A FILE AND NOT FOUR LINES OF YAML, the reason verify-tag-verdict.sh and
# signer-identity.sh are files: a workflow step is exercised only by running the
# workflow, and the landed check is part of a SECURITY gate -- it is what refuses a
# release built from a tag on a commit main does not carry (a branch, a rewrite).
# Its first form compared the tag's commit to origin/main with EQUALITY, written for
# the push trigger where a tag is the head seconds after its fast-forward; it refused
# every dispatch of an older landed tag (run 978, v0.1.61, 2026-12-13: eleven releases
# landed by one fast-forward, so none could equal the head). The ancestor form that
# replaced it had been seen PASSING (run 984) and never refusing, which rook named
# (coop main/1395): a check never seen refusing is the class tests/hygiene exists
# for. So the reading lives here, with a battery over a scratch repository that
# drives both sides.
#
# EXIT CODES, because "non-zero" is not an answer:
#   0  landed and a bump: "CLAUSE head" or "CLAUSE ancestor <n>", then the subject
#   1  REFUSED, a verdict: "CLAUSE not-on-main" (the commit is not an ancestor of
#      main's head) or "CLAUSE not-a-bump" (landed, but the subject is not
#      'release: vX.Y.Z')
#   2  usage, or git could not resolve a ref (named)
set -u

usage() {
    echo "usage: landed-verdict.sh <tag-or-commit> <main-ref>   (run inside the repository)" >&2
    echo "       landed-verdict.sh --self-test" >&2
}

# verdict <tag-or-commit> <main-ref> -- prints "CLAUSE <id>" then one line; returns
# 0 landed+bump, 1 refused, 2 unresolvable.
verdict() {
    ref=$1; main=$2
    tagged=$(git rev-parse --verify -q "${ref}^{commit}") || { echo "CLAUSE unresolvable"; echo "$ref does not resolve to a commit here"; return 2; }
    head=$(git rev-parse --verify -q "${main}^{commit}") || { echo "CLAUSE unresolvable"; echo "$main does not resolve to a commit here"; return 2; }
    if ! git merge-base --is-ancestor "$tagged" "$head"; then
        echo "CLAUSE not-on-main"
        echo "the tagged commit $tagged is not on $main (not an ancestor of its head $head), so this tag does not name a landed release. Publishing nothing."
        return 1
    fi
    subject=$(git log -1 --format=%s "$tagged")
    if ! printf '%s\n' "$subject" | grep -qE '^release: v[0-9]+\.[0-9]+\.[0-9]+$'; then
        echo "CLAUSE not-a-bump"
        echo "the tagged commit is on $main but is not a bump commit: its subject is '$subject', not 'release: vX.Y.Z'. Publishing nothing."
        return 1
    fi
    if [ "$tagged" = "$head" ]; then
        echo "CLAUSE head"
    else
        echo "CLAUSE ancestor $(git rev-list --count "$tagged".."$head")"
    fi
    echo "$subject"
    return 0
}

self_test() {
    d=$(mktemp -d /tmp/landed-verdict-test.XXXXXX) || return 2
    pass=0; fail=0
    # a scratch repository: main with two bumps and a content commit between, one
    # commit on a branch off main, and a rewrite of main's head that main does not carry
    g() { git -C "$d/r" -c user.name=t -c user.email=t@t -c commit.gpgsign=false "$@"; }
    mkdir "$d/r" && git -C "$d/r" init -q -b main >/dev/null 2>&1
    : > "$d/r/VERSION"; g add -A >/dev/null; g commit -q -m "release: v0.1.0"; g tag v0.1.0
    echo one > "$d/r/f"; g add -A >/dev/null; g commit -q -m "docs: a content commit, landed"; g tag landed-content
    echo two > "$d/r/f"; g add -A >/dev/null; g commit -q -m "release: v0.1.1"; g tag v0.1.1
    g checkout -q -b side; echo side > "$d/r/s"; g add -A >/dev/null; g commit -q -m "release: v0.1.2"; g tag v0.1.2-off-main
    g checkout -q main
    g checkout -q -b rewrite; g commit -q --amend -m "release: v0.1.1 rewritten" >/dev/null; g tag rewritten; g checkout -q main
    # case NAME WANT-RC WANT-CLAUSE-PREFIX REF
    t() {
        name=$1; wrc=$2; wclause=$3; ref=$4
        out=$(cd "$d/r" && verdict "$ref" main 2>&1); rc=$?
        clause=$(printf '%s\n' "$out" | sed -n '1s/^CLAUSE //p')
        case "$clause" in "$wclause"*) cok=1 ;; *) cok=0 ;; esac
        if [ "$rc" = "$wrc" ] && [ "$cok" = 1 ]; then
            pass=$((pass+1)); printf 'ok   %s -> %s, rc %s\n' "$name" "$clause" "$rc"
        else
            fail=$((fail+1)); printf 'FAIL %s: rc=%s/%s clause=%s/%s\n' "$name" "$rc" "$wrc" "$clause" "$wclause"
        fi
    }
    # the passing side, both shapes
    t head-bump 0 head v0.1.1
    t ancestor-bump 0 'ancestor 2' v0.1.0
    # the refusing side, which is what the check is FOR
    t off-main-branch 1 not-on-main v0.1.2-off-main
    t rewritten-head 1 not-on-main rewritten
    t landed-not-a-bump 1 not-a-bump landed-content
    t unknown-ref 2 unresolvable no-such-tag
    rm -rf "$d"
    printf '%d passed, %d failed\n' "$pass" "$fail"
    [ "$fail" -eq 0 ]
}

case ${1:-} in
    --self-test) self_test; exit $? ;;
    ""|-h|--help) usage; exit 2 ;;
    *) [ $# -eq 2 ] || { usage; exit 2; }; verdict "$1" "$2"; exit $? ;;
esac
