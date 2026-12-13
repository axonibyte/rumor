#!/usr/bin/env python3
"""The release gate -- R0.3, issue 4.

Refuses a release run for each reason the epic's "Release gate" list names.
Nine bullets and one issue, thirteen arms: the version/subject bullet is a
disjunction with two arms, the changelog bullet has three failure modes (section
absent, present but empty, right version wrong date), and issue 159 adds the
successor arm, which no bullet names (a skipped number is greater than the
latest tag, so bullet 2 passes it).

WHY PYTHON AND LOCAL, not a `rumor` subcommand: the same reason
tools/check-workflows.py is. The runner could not compile anything until
2026-10-11, and a gate that cannot run where it is needed is not a gate. It
becomes a subcommand beside `docs --check` when that is worth a migration, and
until then it is driveable on any box with no toolchain at all -- which is what
let the twelve arms be measured before a single fixture branch was pushed.

THE GATE DOES NOT SHORT-CIRCUIT, and that is the load-bearing decision in this
file rather than any individual check. Issue 4's test is that each fixture
branch "shows the gate red with the refusal reason it names, AND NO OTHER
REASON". A gate that exits at its first finding cannot answer the second half:
a fixture tripping three arms looks identical to one tripping its own. So every
check runs, every finding prints with a stable id, and the exit status says only
whether the set is empty. The fixtures are then falsifiable against the set.

AND THE POSITIVE CONTROL IS WHY ARM 9 IS SPLIT FROM THE EXEMPTION. A gate that
refuses everything satisfies all twelve refusal arms; twelve reds prove the gate
is loud, not that it discriminates (plumb coop main/110, rook main/112 -- five
arms of theirs survived both an always-refuse and an always-pass subject). So
`docs-unchanged-no-trailer` and the `Docs-Unchanged` exemption are the same
bullet in opposite directions, and the control branch that must PASS is built
first.

EXIT STATUS, and 124 is not among them on purpose: this tool makes no external
call that can hang. 0 clean, 1 one or more findings, 2 the gate could not run
(bad invocation, missing file, git refused) -- which is NOT a refusal and must
never be read as one, because a gate that cannot run is not a gate that passed.
"""

from __future__ import annotations

import argparse
import datetime as _dt
import os
import re
import shutil
import subprocess
import sys
import typing
import tempfile
import time
from pathlib import Path

RC_CLEAN = 0
RC_FINDINGS = 1
RC_CANNOT_RUN = 2

# Stable ids. A fixture branch names one of these and the gate's output is
# checked against it, so renaming one is a breaking change to the fixtures.
ARMS = (
    "version-unchanged",
    "subject-mismatch",
    "commit-after-bump",
    "version-not-greater",
    "changelog-section-absent",
    "changelog-section-empty",
    "changelog-date-wrong",
    "docs-stale",
    "docs-unchanged-no-trailer",
    "revision-entry-missing",
    "doc-run-block-failed",
    "not-rebased",
    "version-not-successor",
)

_SUBJECT = re.compile(r"\Arelease: v(?P<ver>\d+\.\d+\.\d+)\Z")
_WS_VERSION = re.compile(r"^version\s*=\s*\"(?P<ver>[^\"]+)\"", re.M)
# THE TRAILER IS A GIT TRAILER AND FOLDS LIKE ONE. `re.M` makes `$` end of
# LINE, so a wrapped reason was captured only as far as the break -- ibis r0.3/13
# measured it on my own control: "the edit is a comment and changes no" where the
# sentence continues "command, flag or output", which REVERSES it. Continuation
# lines are folded as git folds them: a following line that begins with
# whitespace continues the reason.
#
# WHAT THE TRUNCATION REACHED, MEASURED RATHER THAN ASSUMED -- because my first
# version of this comment asserted a consequence I had not checked. The only
# consumer of this map in this file is arm 9's exemption lookup, which reads the
# KEYS; the gate never prints a reason, and nothing else in the repository reads
# the trailer at all. (The lookup is now keyed by (commit, doc) rather than by
# doc -- see arm 9 -- but it still reads only keys.) So the corrupted value had no consumer here, and no
# arm could have gone red for it -- which is exactly why twelve green arms said
# nothing about it. The epic's "the reasons are copied into the PR summary" and
# rook's sign-off on each reason are both hand steps, worked from the commit
# message, where the whole sentence is present.
#
# IT IS STILL A DEFECT, FOR A REASON THAT NEEDS NO CONSUMER: git does not treat a
# column-0 continuation as part of the value, so the trailer git sees and the
# sentence the author wrote are two different texts. Anything extracting trailers
# with git semantics -- `git interpret-trailers`, or a forge that renders them --
# gets the truncation. Folding makes those two texts the same when the
# continuation is indented; refusing makes the disagreement loud when it is not.
# Truncating silently is the one option that publishes a sentence nobody wrote.
#
# A LONE HYPHEN IS STILL NOT A SEPARATOR (ibis r0.3/8): accepting `-` beside `--`
# and the em dash widens the EXEMPTION, which is the one direction worth being
# strict in, and it is ambiguous against a hyphenated filename. NOTE this applies
# to the TRAILER ONLY -- changelog_section deliberately keeps `-`, because arm 4's
# fixture section is `## 0.1.1 -- 2026-10-12` and tightening both would break it.
_TRAILER_HEAD = re.compile(r"\ADocs-Unchanged:\s*(?P<doc>\S+)\s*(?:--|\u2014)\s*(?P<rest>.*)\Z")


class Trailers(typing.NamedTuple):
    """What a commit message's trailers grant, AND what they claimed in vain.

    `malformed` exists because arm 9's finding used to say "with no
    `Docs-Unchanged` trailer in the run for them", which is flatly FALSE when a
    trailer is present and unreadable -- ibis r0.3/22: an author whose reason
    wrapped reads that, sees the reason sitting in their own commit message, and
    concludes the gate is broken. Refusing the exemption is right; refusing it
    while describing the message incorrectly is a second defect, and the author
    is the person least able to tell them apart.
    """

    exempt: dict[str, str]
    malformed: list[str]


def docs_unchanged(message: str) -> Trailers:
    """{doc: reason} from a commit message, folding wrapped reasons as git does.

    A reason continues onto any following line that begins with whitespace, which
    is git's own trailer-continuation rule. A trailer whose reason folds to
    nothing is not an exemption and is dropped, so an empty `Docs-Unchanged:`
    cannot silently excuse a doc.

    A MESSAGE WHOSE TRAILER BLOCK IS BROKEN EXEMPTS NOTHING, not merely the
    broken trailer. Measured against `git interpret-trailers --parse` on my own
    two controls: for the column-0 wrap git emits NO trailers at all -- an
    unindented non-trailer line ends the block, it does not truncate one entry --
    while this reader had kept the OTHER, well-formed trailer in the same
    message. That made it WIDER than git on exactly the malformed input, and the
    exemption is the one direction worth being strict in (ibis r0.3/8). So the
    whole message is refused. The valid shape is pinned to git by a case in the
    battery that runs both parsers and asserts they agree, rather than to my
    reading of git's documentation.
    """
    out: dict[str, str] = {}
    malformed: list[str] = []
    doc = None
    parts: list[str] = []

    def flush():
        if doc is not None:
            reason = " ".join(p.strip() for p in parts if p.strip()).strip()
            if reason:
                out[doc] = reason

    lines = message.splitlines()
    for idx, line in enumerate(lines):
        found = _TRAILER_HEAD.match(line.strip()) if not line[:1].isspace() else None
        if found:
            flush()
            doc = found.group("doc")
            parts = [found.group("rest")]
            # A HARD-WRAPPED TRAILER BREAKS THE BLOCK, AND A BROKEN BLOCK
            # EXEMPTS NOTHING. git's continuation is an INDENTED line; a reason
            # wrapped to column 0 is not one, and `git interpret-trailers
            # --parse` on that message emits NO trailers whatever -- the
            # unindented line ends the trailer block rather than truncating one
            # entry. Measured on my own two controls. Dropping only the wrapped
            # trailer left this reader WIDER than git on malformed input, since
            # the other, well-formed trailer in the same message survived here
            # and not there; widening the exemption is the one direction worth
            # refusing. So the message is abandoned whole, which makes arm
            # docs-unchanged-no-trailer fire for every doc it claimed.
            nxt = lines[idx + 1] if idx + 1 < len(lines) else ""
            if nxt.strip() and not nxt[:1].isspace() and not _TRAILER_HEAD.match(nxt.strip()):
                print(
                    f"release-gate: the Docs-Unchanged trailer for {doc} is "
                    f"followed by an unindented line, which ends the trailer "
                    f"block -- `git interpret-trailers` reads NO trailers from "
                    f"this message. Nothing in it exempts. Put each reason on "
                    f"one line, or indent the continuation.",
                    file=sys.stderr,
                )
                # EVERY doc the broken message claimed is reported malformed,
                # not just the wrapped one: git discards the whole block, so the
                # well-formed sibling's author is equally entitled to be told why
                # their trailer did nothing.
                claimed = [doc]
                for other in lines[idx + 1 :]:
                    if other[:1].isspace():
                        continue
                    head = _TRAILER_HEAD.match(other.strip())
                    if head:
                        claimed.append(head.group("doc"))
                return Trailers({}, sorted(set(list(out) + claimed)))
            continue
        if doc is not None and line[:1].isspace() and line.strip():
            parts.append(line)
            continue
        if doc is not None:
            flush()
            doc, parts = None, []
    flush()
    return Trailers(out, malformed)


class CannotRun(Exception):
    """The gate could not reach a verdict. Never a refusal."""


def git(repo: Path, *args: str) -> str:
    """Run git and return stdout. A git failure is CannotRun, never a finding.

    Bounded: a gate that can hang is a gate that wedges a single-concurrency
    runner, which is the harm ci.yml's bounds exist to prevent.
    """
    try:
        done = subprocess.run(
            ["git", "-C", str(repo), *args],
            capture_output=True,
            text=True,
            timeout=120,
            check=False,
        )
    except subprocess.TimeoutExpired as exc:
        raise CannotRun(f"git {' '.join(args)} exceeded 120s") from exc
    except OSError as exc:
        raise CannotRun(f"git could not be run: {exc}") from exc
    if done.returncode != 0:
        raise CannotRun(
            f"git {' '.join(args)} exited {done.returncode}: {done.stderr.strip()}"
        )
    return done.stdout


def git_ok(repo: Path, *args: str) -> bool:
    """True when git exits 0. For questions whose answer IS the status."""
    try:
        done = subprocess.run(
            ["git", "-C", str(repo), *args],
            capture_output=True,
            text=True,
            timeout=120,
            check=False,
        )
    except (subprocess.TimeoutExpired, OSError) as exc:
        raise CannotRun(f"git {' '.join(args)} could not be run: {exc}") from exc
    return done.returncode == 0


def show(repo: Path, ref: str, path: str) -> str | None:
    """A file's content at a ref, or None when it is absent there."""
    try:
        return git(repo, "show", f"{ref}:{path}")
    except CannotRun:
        return None


_VERSION_LINE = re.compile(r"^(?P<ver>[0-9]+(?:\.[0-9]+)*)$")


def project_version(text: str | None) -> str | None:
    """The version from the VERSION file. None when it cannot be read.

    WHY A FILE AND NOT THE MANIFEST, now that the project is Go (G1, issue 32).
    go.mod has no version field -- a Go module takes its version from the tag --
    so the manifest cannot be the second source. Dropping to a two-way tag
    against changelog check was the other option and it WEAKENS the gate: the
    epic's bullet refuses a run where "the tag version, the manifest version and
    the changelog heading disagree", which is a three-way agreement, and two of
    three cannot express it. So the version lives in one committed file that
    nothing else writes.

    STRICT ON PURPOSE, and the strictness is the point rather than tidiness: a
    lenient reader turning "0.1.4 " or "v0.1.4" or two lines into a version
    would let a malformed bump agree with a tag by accident. Anything but a
    single line of dot-separated digits reads as unreadable, which trips the
    version-unchanged arm by name instead of passing quietly.
    """
    if not text:
        return None
    # NO .strip() ON EITHER LINE, and that is the fix rather than an oversight.
    # Both were there and the pair test found what they cost: the tag pipeline's
    # shell reader REFUSED "0.1.4 " while this one ACCEPTED it, so a release
    # could clear this gate and then fail at the tag -- late, and for a reason
    # the gate had already seen and swallowed. `if line` rather than
    # `if line.strip()` for the same reason: `grep -c .` on the other side
    # counts a whitespace-only line, so filtering it here would make the two
    # disagree about how many lines the file has.
    # split("\n"), NOT splitlines(): splitlines treats a lone \r as a line
    # terminator and would read "0.1.4\r\n" as clean, while the tag pipeline's
    # `head -1` keeps the \r and refuses it. A CRLF version file is malformed
    # on this project either way; the point is that both readers must say so,
    # and the pair test found this one too.
    lines = [line for line in text.split("\n") if line]
    if len(lines) != 1:
        return None
    found = _VERSION_LINE.match(lines[0])
    return found.group("ver") if found else None


def version_tuple(ver: str) -> tuple[int, ...]:
    return tuple(int(part) for part in ver.split("."))


def successors(latest: str) -> tuple[str, str, str]:
    """The three versions that may follow `latest`: patch, minor and major steps.

    A step resets every component below it to zero. Nothing else follows:
    0.1.72 after 0.1.70 is greater, and arm 4 is content with it, which is how
    v0.1.71 went unused on 2026-12-13 until a human read the tag list (rumor
    issue 159). The arm that uses this refuses by naming all three, so the
    message carries its own repair. `latest` is main's VERSION at the merge
    base, not a tag: see arm 13 for why.
    """
    major, minor, patch = version_tuple(latest)
    return (f"{major}.{minor}.{patch + 1}", f"{major}.{minor + 1}.0", f"{major + 1}.0.0")


def is_successor(latest: str, new: str) -> bool:
    return new in successors(latest)


def latest_tag_version(repo: Path, exclude: str | None = None) -> str | None:
    """The greatest v* tag by version order, not by date.

    Date order is wrong here: a tag pushed late for an earlier version would
    otherwise become "the latest" and a correct bump would read as going
    backwards.
    """
    out = git(repo, "tag", "--list", "v*")
    versions = []
    for line in out.splitlines():
        name = line.strip()
        if not name or name == exclude:
            continue
        if re.fullmatch(r"v\d+\.\d+\.\d+", name):
            versions.append(version_tuple(name[1:]))
    if not versions:
        return None
    return ".".join(str(part) for part in max(versions))


def changelog_section(text: str | None, ver: str) -> tuple[bool, str, str] | None:
    """(found, date_text, body) for the section headed with `ver`.

    None when no heading for that version exists at all. The three changelog
    arms are told apart here rather than by three separate scans, so a section
    that is both empty and wrongly dated reports both and the fixture that
    means to trip one is falsifiable.
    """
    if not text:
        return None
    pattern = re.compile(
        r"^##\s+" + re.escape(ver) + r"\s*(?:--|—|-)\s*(?P<date>\S+)?\s*$", re.M
    )
    found = pattern.search(text)
    if not found:
        bare = re.compile(r"^##\s+" + re.escape(ver) + r"\s*$", re.M).search(text)
        if not bare:
            return None
        start = bare.end()
        date = ""
    else:
        start = found.end()
        date = (found.group("date") or "").strip()
    rest = text[start:]
    nxt = re.search(r"^##\s+", rest, re.M)
    body = rest[: nxt.start()] if nxt else rest
    return (True, date, body.strip())


def mapped_docs(coverage: str | None, path: str) -> list[str]:
    """Docs mapped to a path by docs/coverage.toml.

    A deliberately small reader of the same file `rumor docs --check` parses:
    [[entry]] blocks with `path` and `docs`. `*` matches inside one segment,
    `**` matches whole segments. Parsing a subset of a format another tool owns
    is a hazard, so the gate's arm 9 states that bound in its finding text.
    """
    if not coverage:
        return []
    out: list[str] = []
    for block in coverage.split("[[entry]]")[1:]:
        pat = re.search(r"^path\s*=\s*\"([^\"]+)\"", block, re.M)
        docs = re.search(r"^docs\s*=\s*\[(.*?)\]", block, re.M | re.S)
        if not pat or not docs:
            continue
        glob = pat.group(1)
        rx = (
            "\\A"
            + glob.replace(".", "\\.")
            .replace("**/", "\x00")
            .replace("**", "\x01")
            .replace("*", "[^/]*")
            .replace("\x00", "(?:.*/)?")
            .replace("\x01", ".*")
            + "\\Z"
        )
        if re.match(rx, path):
            out.extend(re.findall(r"\"([^\"]+)\"", docs.group(1)))
    return out


# THE PER-BLOCK BUDGET IS DECLARED BY THE BLOCK, and 60 is only the default.
#
# WHY IT MOVED (ratchet rumor/1697, ibis /1702, fable's ruling /1699). The budget
# was a hard literal with no knob, and docs/cli.md's attaint sample had grown onto
# it: four timings on one box gave 69.1, 64.4, 73.5, 68.9s and ratchet's gave 62.9
# then 59.6, 59.6, 59.0 -- so the VERDICT ON A RELEASE turned on load, and PR 117's
# gate refused for a timing rather than for anything in the release.
#
# A BUDGET IS NOT A CHECK -- it exists to stop a HANG wedging a single-concurrency
# runner, which is the same reading fable gave ci.yml's step cap at /1673. So the
# block that knows what it measures declares what it needs, and the gate enforces
# the declaration rather than a number no author can see.
#
# AND THE MARGIN IS SIZED OFF THE RIGHT HALF: ibis measured the walk alone at
# 37.2s but a COLD `go build` at 24.2s against 0.2-1.0s warm, so roughly half of a
# first run is the Go build cache and not the corpus. A margin taken from the walk
# would still flap on a clean runner, which is why the declaration below is a
# multiple of the cold-start sum and not of the warm one.
DEFAULT_BLOCK_BUDGET_S = 60

# `budget_s=` is OPTIONAL, so every fence already in the tree keeps parsing and
# keeps the default -- the widening cannot silently drop a block from the arm.
# ONE LITERAL, NOT TWO ADJACENT ONES: tests/docs/docsrun_test.go asserts this
# pattern as a CONTIGUOUS substring of this file (gateFencePython), so splitting
# it across implicit concatenation makes that guard unable to see it even when
# the pattern is right. ibis found that at coop rumor/1710.
_RUN_FENCE = re.compile(
    r"^```(?:sh|bash|console)\s+run(?:\s+budget_s=(?P<budget>\d+))?\s*$(?P<body>.*?)^```\s*$",
    re.M | re.S,
)


def run_doc_blocks(repo: Path, ref: str) -> list[str]:
    """Doc fenced blocks marked `run`, executed. Returns the failures.

    Bounded per block. A block that cannot answer in 60s is a failure of this
    arm rather than a hang of the gate: the alternative is a gate that wedges
    the runner, which ci.yml's whole bound discipline exists to prevent.
    """
    failures: list[str] = []
    names = git(repo, "ls-tree", "-r", "--name-only", ref).splitlines()
    for name in names:
        if not name.startswith("docs/") or not name.endswith(".md"):
            continue
        text = show(repo, ref, name) or ""
        for ordinal, found in enumerate(_RUN_FENCE.finditer(text), 1):
            script = found.group("body")
            # WHICH BLOCK, WHICH LINE. The old refusal said only "docs/cli.md: a
            # `run` block exceeded 60s" and cli.md holds THREE -- ratchet
            # rumor/1697: "the message cannot say which". A reader then greps a
            # file for the slow one. The line number is the fence's own, counted
            # off the ref's text, so it points at the block in the file being
            # gated rather than at a working copy.
            where = f"{name} block {ordinal} (line {text.count(chr(10), 0, found.start()) + 1})"
            declared = found.group("budget")
            budget = int(declared) if declared else DEFAULT_BLOCK_BUDGET_S
            started = time.monotonic()
            try:
                done = subprocess.run(
                    ["sh", "-c", script],
                    cwd=str(repo),
                    capture_output=True,
                    text=True,
                    timeout=budget,
                    check=False,
                )
            except subprocess.TimeoutExpired:
                failures.append(
                    f"{where}: a `run` block exceeded its {budget}s budget "
                    f"({'declared in the fence' if declared else 'the default'}) "
                    f"after {time.monotonic() - started:.1f}s"
                )
                continue
            except OSError as exc:
                failures.append(f"{where}: a `run` block could not be started: {exc}")
                continue
            # WHAT THE BLOCK ACTUALLY SPENT, PRINTED ON SUCCESS TOO. The elapsed
            # was measured here from the first commit and reported only on the
            # FAILING path, so a block that passed left no figure and the
            # headroom under its budget was unmeasurable -- which is why
            # `budget_s` has sat on the road as "load-sensitive, unmeasured"
            # since rumor/1804 and why PR 117's refusal of v0.1.46 for a TIMING
            # could only be diagnosed after the fact.
            #
            # THE BUDGET AND ITS SOURCE TRAVEL WITH IT, because a reader deciding
            # whether 60s is thin needs to know whether anyone chose it: the
            # default is a figure nobody measured for this block, and a declared
            # one is a figure somebody did.
            spent = time.monotonic() - started
            print(
                f"PROOF {where} ran {spent:.1f}s of its {budget}s budget "
                f"({'declared in the fence' if declared else 'the default'}), "
                f"{budget - spent:.1f}s of headroom"
            )
            if done.returncode != 0:
                # BOTH STREAMS, EACH NAMED -- and this is the SIBLING of a defect
                # this file already fixed once, at the docs-stale arm below: "`go
                # run` appends its own 'exit status 1' after the binary's output,
                # so tail[-1] named go run's status and nothing about the tree".
                # The cure there was to report the line that ANSWERED rather than
                # the last line. The lesson did not travel the 500 lines to here.
                #
                # WHAT THIS ONE COST, measured by ibis (rumor/1589): `(done.stderr
                # or done.stdout)` takes stderr WHOLE whenever stderr is non-empty.
                # A doc block echoes its own diagnostic to STDOUT while the `rumor
                # run` inside it writes to STDERR -- so stderr is never empty, wins,
                # and three DISTINCT failures of cli.md's block (a drifted figure, a
                # reworded anchor, a run printing no fuzz line) all refused with one
                # identical line: a microsecond overlap timing, in a refusal about a
                # documentation sample.
                #
                # CONCATENATING IS NOT THE FIX, though the in-file form at the
                # docs arm starts that way: `(stdout + stderr)[-1]` is still
                # stderr's last line. For an ARBITRARY shell block there is no
                # verdict predicate to pick the answering line with -- which is
                # the docs arm's device and it does not generalise. So report the
                # tail of each stream and SAY which is which; the block's own
                # sentence then survives beside the noise instead of under it.
                so = (done.stdout or "").strip().splitlines()
                se = (done.stderr or "").strip().splitlines()
                shown = []
                if so:
                    shown.append(f"stdout: {so[-1]}")
                if se:
                    shown.append(f"stderr: {se[-1]}")
                failures.append(
                    f"{where}: a `run` block exited {done.returncode} after "
                    f"{time.monotonic() - started:.1f}s: "
                    + ("; ".join(shown) if shown else "no output")
                )
    return failures


# THE BASE A READING CITES MUST BE ONE NOBODY CAN MOVE UNDER IT, and this is the
# arm fable asked for at rumor/1642.2. The defect is mine, published twice in one
# evening: I gated with `--base main`, a LOCAL branch that no fetch updates, and
# reported findings that were artefacts of my own stale checkout.
#
# WHAT A STALE BASE ACTUALLY DOES, measured rather than reasoned about -- and the
# measurement corrected my own first draft of this paragraph, which named
# `not-rebased` as the symptom. Driven 2026-11-03 on /home/rook/rumor, whose local
# `main` sat at v0.1.31 while origin/main was v0.1.46, 232 commits apart, with the
# PREVIOUS version of this file:
#
#   --base main  ->  REFUSED [commit-after-bump] 1 commit(s) follow the bump
#                    commit 63ff22b5a4ca ...
#                    REFUSED [changelog-date-wrong] CHANGELOG.md's 0.1.46 section
#                    is dated 2026-11-02, not today (2026-11-03)
#
# Neither is about this run. The range went from 1 commit to 233, so the arms that
# SCAN the range found v0.1.46's released bump inside it and reported a released
# changelog section as misdated. `not-rebased` was SILENT, because a lagging local
# branch is still an ANCESTOR -- merge-base equals its tip and arm 12 has nothing
# to say. That arm fires in the other case, where the stale base has DIVERGED.
#
# So the general statement is about the RANGE and not about one arm: a wrong base
# changes which commits the run is held to be, and every range-reading arm is then
# answering a question nobody asked. Both inventions read exactly like real
# findings.
#
# THREE CLASSES OF REF, THREE ANSWERS, because the question "can this move under
# me" has three different answers:
#   * a LOCAL BRANCH (or HEAD, which resolves to one) -- REFUSED. Nothing in a
#     gate run updates it, it has no relationship to the remote except the one
#     the last `git pull` left, and the gate cannot tell a stale one from a
#     current one by looking.
#   * a REMOTE-TRACKING ref -- FETCHED first, then read. It is the right thing to
#     cite, and it is also stale by default: a branch-only fetch never refreshes
#     it, which is how a reading can be stale in a checkout that looks current.
#   * a TAG or a SHA -- taken as given, no fetch, no refusal. Those are the
#     immutable citations, and the interim discipline I have been working under
#     by hand since /1642 was exactly "cite one of these".
#
# WHY THIS IS NOT INSIDE evaluate(). evaluate() is the measurement and takes the
# ref it is handed; the POLICY is about the invocation. The self-test's fixture
# repos are built with no remote at all and their local `main` is the only truth
# in them, so a refusal inside evaluate() would either break every case or need
# an opt-out that the fixtures then exercise instead of production -- a fixture
# distinguishable from production only by the bypass it takes. The refusal sits
# in front of the work it prevents, where main() calls it.
def resolve_base(repo: Path, base: str) -> tuple[str, str]:
    """The ref to gate against, and the line saying why it is that one.

    Raises CannotRun -- NO VERDICT, never a finding: a base the gate cannot
    vouch for makes every arm's reading meaningless rather than wrong.
    """
    # --symbolic-full-name PRINTS NOTHING AND EXITS 0 FOR A SHA, so the status is
    # not the discriminator here and git_ok would answer the wrong question. The
    # emptiness is the signal.
    full = git(repo, "rev-parse", "--symbolic-full-name", base).strip()

    if full.startswith("refs/heads/"):
        branch = full[len("refs/heads/"):]
        raise CannotRun(
            f"--base {base!r} names the LOCAL branch {branch}, and nothing "
            f"updates a local branch: a fetch of another branch leaves it exactly "
            f"where the last pull did. A base that LAGS makes the commit RANGE "
            f"wrong, so every arm reading the range reports on commits that are "
            f"not in this run; a base that has DIVERGED adds `not-rebased` on top. "
            f"Cite something that cannot move under the run: a tag, a sha, or the "
            f"tracking ref origin/{branch}"
        )

    if full.startswith("refs/remotes/"):
        remote, _, branch = full[len("refs/remotes/"):].partition("/")
        if not remote or not branch:
            raise CannotRun(
                f"--base {base!r} resolves to {full}, which this gate cannot split "
                f"into a remote and a branch, so it cannot refresh it"
            )
        # AN EXPLICIT REFSPEC, NOT `git fetch <remote> <branch>`. The short form
        # updates FETCH_HEAD and only OPPORTUNISTICALLY the tracking ref; naming
        # the destination makes the refresh the thing that happened rather than a
        # side effect that a configuration could switch off.
        spec = f"+refs/heads/{branch}:refs/remotes/{remote}/{branch}"
        if not git_ok(repo, "fetch", "--quiet", remote, spec):
            raise CannotRun(
                f"--base {base!r} is a tracking ref and `git fetch {remote} {spec}` "
                f"failed, so the gate cannot tell whether it is current. This is NO "
                f"VERDICT and not a pass: either make the remote reachable, or pass "
                f"the immutable base you mean (a tag or a sha) and own that choice"
            )
        tip = git(repo, "rev-parse", f"{base}^{{commit}}").strip()
        return base, (f"base {base} refreshed from {remote} and now at "
                      f"{tip[:12]}")

    kind = "tag" if full.startswith("refs/tags/") else "sha"
    tip = git(repo, "rev-parse", f"{base}^{{commit}}").strip()
    return base, f"base {base} taken as given ({kind}, {tip[:12]})"


def evaluate(repo: Path, base: str, head: str, today: str | None = None) -> list[tuple[str, str]]:
    """Every arm, in id order. Returns [(arm, detail)] -- empty means clean."""
    findings: list[tuple[str, str]] = []

    def add(arm: str, detail: str) -> None:
        assert arm in ARMS, f"unknown arm {arm}"
        findings.append((arm, detail))

    # THE WORKTREE MUST BE ON THE REF BEING GATED, and this is a CANNOT RUN
    # rather than a finding: the gate cannot say anything true about a tree it is
    # not looking at, so it must not spend a verdict either way.
    #
    # WHY, MEASURED THREE TIMES IN ONE DAY (rook coop rumor/1612, ruled at /1614).
    # The doc `run` block arm reads each block's TEXT from the gated ref --
    # `show(repo, ref, name)` -- while the block EXECUTES with cwd = the WORKTREE
    # and whatever is on PATH. So gating a ref you have not checked out runs one
    # tree's blocks against another tree's files, and invents findings that belong
    # to neither. It cost me three: a `doc-run-block-failed` I localised to 110's
    # 1719e76 and reported as 110's when it was my own checkout (ibis r8/88 had
    # read it right), then two more on the gate's own re-cut.
    #
    # IN CI THE REF AND THE WORKTREE ALWAYS AGREE, which is exactly why this was
    # invisible there and only ever bit a local run -- the runs a human reads.
    # fable's ruling: a refusal, not a convention, because "convention is what
    # just cost three false findings".
    #
    # THE RESIDUAL, NAMED RATHER THAN COVERED: a worktree ON the ref but DIRTY
    # reads modified files into the same arms. That is the same hazard and it is
    # NOT refused here, because the ruling names ref identity and widening a
    # refusal past its ruling is not mine to do. It wants its own decision.
    worktree_sha = git(repo, "rev-parse", "HEAD^{commit}").strip()
    gated_sha = git(repo, "rev-parse", f"{head}^{{commit}}").strip()
    if worktree_sha != gated_sha:
        raise CannotRun(
            f"the worktree is on {worktree_sha[:12]} and the run's head {head} is "
            f"{gated_sha[:12]}. A doc `run` block's text comes from the ref and "
            f"its commands execute against the worktree, so gating a ref that is "
            f"not checked out invents findings. Check out {head}, then gate it"
        )

    # AND ON THE REF BUT DIRTY IS THE SAME HAZARD (fable rumor/1619.2, ruled into
    # this fix rather than its own decision after I named it as a residual at
    # /1615). A block's text still comes from the ref while its commands read
    # whatever is on disk, so an uncommitted edit is gated as though it were
    # committed -- the identical defect, one step smaller.
    #
    # THE SCOPE IS THE WHOLE WORKTREE AND NOT `docs/`, which is the narrowing I
    # nearly made. The ruling says "the paths the arms read", and a doc `run`
    # block is an arbitrary shell snippet: it can read any path, so the readable
    # set is unbounded and cannot be enumerated. Closing the class is the only
    # honest scope -- quill's lesson from the stage-override residue, where
    # thirteen pins would have been brittle and still incomplete.
    #
    # IT NAMES THE FILES, up to four and then a count, because "the tree is
    # dirty" sends a reader to `git status` while the gate already knows.
    # TRACKED CHANGES ONLY, and the narrowing's reason covers exactly what it
    # narrows: a modified tracked file means THE REF'S OWN CONTENT differs on
    # disk, which is the "gated as though committed" defect itself. An UNTRACKED
    # file is not the ref's content at all -- a block referencing one fails
    # honestly rather than silently agreeing -- and refusing on untracked would
    # stop the gate on any stray build artifact, which is a usability cost with
    # no defect behind it. Untracked is therefore NOT covered, said here rather
    # than discovered later.
    dirty = [ln[3:] for ln in git(repo, "status", "--porcelain").splitlines()
             if ln.strip() and not ln.startswith("??")]
    if dirty:
        shown = ", ".join(dirty[:4])
        more = f" and {len(dirty) - 4} more" if len(dirty) > 4 else ""
        raise CannotRun(
            f"the worktree is on {head} but has uncommitted changes: {shown}{more}. "
            f"A doc `run` block's commands read the worktree, so these would be "
            f"gated as though committed. Commit or stash them, then gate"
        )

    # PEEL BOTH REFS TO COMMITS. `rev-parse v0.1.1` on an ANNOTATED tag returns
    # the tag OBJECT's sha, not the commit's, so comparing it to a merge-base
    # made `not-rebased` fire on a perfectly rebased run -- which is how I found
    # it, gating main against v0.1.1. Every tag this project makes is annotated
    # and signed by rule, so the unpeeled form was wrong for every base a
    # release run would actually use.
    merge_base = git(repo, "merge-base", base, head).strip()
    base_sha = git(repo, "rev-parse", f"{base}^{{commit}}").strip()

    # --- arm 12: not rebased on main -------------------------------------
    # Asked first because every other arm's meaning depends on the run being
    # the tail of main. Not short-circuited, though: see the module docstring.
    if merge_base != base_sha:
        behind = git(repo, "rev-list", "--count", f"{merge_base}..{base}").strip()
        add(
            "not-rebased",
            f"the branch is not rebased on {base}: merge-base {merge_base[:12]} "
            f"is not {base}'s tip {base_sha[:12]}, so a fast-forward merge is "
            f"impossible -- {behind} commit(s) of {base} are missing from this run",
        )

    revs = [
        line
        for line in git(repo, "rev-list", "--reverse", f"{merge_base}..{head}")
        .strip()
        .splitlines()
        if line
    ]
    if not revs:
        raise CannotRun(
            f"no commits between {base} and {head}: there is no release run to gate"
        )

    # The bump commit is the one whose subject claims a release. The LAST such
    # commit is the candidate, so that "a commit follows the bump" is a finding
    # about position rather than an absence of a bump.
    subjects = {
        rev: git(repo, "log", "-1", "--format=%s", rev).strip() for rev in revs
    }
    bodies = {rev: git(repo, "log", "-1", "--format=%B", rev) for rev in revs}
    bump_idx = None
    for idx, rev in enumerate(revs):
        if _SUBJECT.match(subjects[rev]):
            bump_idx = idx
    head_rev = revs[-1]

    # --- arm 3: a commit follows the bump commit --------------------------
    if bump_idx is not None and bump_idx != len(revs) - 1:
        after = [subjects[rev] for rev in revs[bump_idx + 1 :]]
        add(
            "commit-after-bump",
            f"{len(after)} commit(s) follow the bump commit "
            f"{revs[bump_idx][:12]}: {'; '.join(after)}. The bump must be the "
            f"head of the run so that a fast-forward puts it at the head of {base}",
        )

    # ARMS 1 AND 2 ARE ABOUT THE BUMP COMMIT, NOT THE RUN'S HEAD. The epic says
    # "the branch's last commit", which is the same thing in a well-formed run.
    # It is NOT the same when a commit follows the bump, and keying 1 and 2 on
    # the head made arm 3's fixture trip subject-mismatch too -- two arms that
    # cannot fire independently, which issue 4's test forbids. Found by this
    # file's own self-test before a branch was cut.
    bump_rev = revs[bump_idx] if bump_idx is not None else head_rev
    head_version = project_version(show(repo, bump_rev, "VERSION"))
    base_version = project_version(show(repo, merge_base, "VERSION"))

    # --- arm 1: the bump does not change the workspace version ------------
    if head_version is None:
        add(
            "version-unchanged",
            "the project version could not be read from VERSION at the "
            "head of the run, so no bump can be shown",
        )
    elif head_version == base_version:
        add(
            "version-unchanged",
            f"the run's last commit leaves the workspace version at "
            f"{head_version}, unchanged from {base}: a release run must change it",
        )

    # --- arm 2: the subject is not `release: vX.Y.Z` matching the version --
    found = _SUBJECT.match(subjects[bump_rev])
    if not found:
        add(
            "subject-mismatch",
            f"the run's bump commit subject is {subjects[bump_rev]!r}, not "
            f"`release: vX.Y.Z`",
        )
    elif head_version is not None and found.group("ver") != head_version:
        add(
            "subject-mismatch",
            f"the subject says v{found.group('ver')} and VERSION says "
            f"{head_version}: the two must agree",
        )

    # --- arm 4: the new version is not greater than the latest tag --------
    # ARM 4 PRESUPPOSES A NEW VERSION, which is the ruling ibis asked for at
    # r0.3/1 point 1. Their objection is exact: a fixture that leaves the
    # version unchanged also leaves it EQUAL to the latest tag, so arm 1 and
    # arm 4 fire together by construction and neither can show "its own reason
    # and no other". Of the three ways out, this is the only one that weakens
    # nothing: NOT a short-circuit (that would destroy the "no other reason"
    # test for every arm), and NOT a re-reading of the epic's bullet. The
    # bullet says "the NEW version is not greater" -- when the version did not
    # change there IS no new version, so arm 4 has no subject and does not
    # apply. A fixture for arm 4 therefore CHANGES the version, downward or
    # sideways, which is the only shape that isolates it.
    version_changed = head_version is not None and head_version != base_version
    if version_changed:
        # EXCLUDE A TAG THAT POINTS AT THIS RUN'S OWN BUMP. The gate runs on a
        # PR, before the tag exists -- but re-run afterwards (which is how I
        # first drove it against the accepted v0.1.2 run) the tag for this very
        # version is "the latest" and a correct run reads as going backwards.
        # Found by gating the real 6c5583d..5e8a639, which cal had already
        # tagged; a self-test over synthetic repos could not have shown it.
        own = None
        for line in git(repo, "tag", "--points-at", bump_rev).splitlines():
            if re.fullmatch(r"v\d+\.\d+\.\d+", line.strip()):
                own = line.strip()
        latest = latest_tag_version(repo, exclude=own)
        if latest is not None and version_tuple(head_version) <= version_tuple(latest):
            add(
                "version-not-greater",
                f"the new version {head_version} is not greater than the latest "
                f"tag v{latest}. Versions are compared in version order, not by "
                f"tag date, so a late tag for an earlier version cannot move this",
            )
        # --- arm 13: the new version SKIPS a number ---------------------------
        # Issue 159. Arm 4 is bullet 2's words and stops at "not greater"; a
        # skip is greater, so arm 4 admits it, and the gap is found by whoever
        # next reads the tag list. MEASURED AGAINST MAIN'S VERSION, NOT THE
        # LATEST TAG: every PR to main ends in a bump, so the merge base's
        # VERSION is always the last release main carries, while the tags are
        # cut by hand in batches and can lag main by several releases (nine of
        # them on 2026-12-13). An arm that read the tag would refuse every
        # correct bump cut while a batch was pending. ONE LANDING, ONE NUMBER:
        # the step is from the merge base's VERSION to the head's, whatever the
        # range does in between. Two other readings were tried and both failed
        # the real shape: the bump commit's parent reads 0.1.72 -> 0.1.72 when
        # a release is spread over several commits at one version (PR 156
        # carried three "release: v0.1.72" commits), and walking the range back
        # to the last other version reads the branch's OWN earlier bump as the
        # start -- which is exactly the miss: PR 156's range bumped to 0.1.71
        # and then to 0.1.72 before landing, and the second number was the
        # skip. So a range that bumps twice is judged on its last version
        # against main's, and the two trailer fixtures below that carry an
        # earlier bump end on a minor step for that reason. Driven against the
        # real range 62f51b6..4949b29: 0.1.70 -> 0.1.72 refused naming 0.1.71.
        # The fixture base is 0.2.0, so the clean case's 0.2.1 passes.
        before_version = base_version
        if before_version is not None and not is_successor(before_version, head_version):
            allowed = ", ".join(successors(before_version))
            add(
                "version-not-successor",
                f"the new version {head_version} is not the step after "
                f"{before_version}, the version main carries at the merge base: "
                f"the next release is one of {allowed}. A number held by a head "
                f"that has not landed is not taken",
            )

    # --- arms 5, 6, 7: the changelog section ------------------------------
    # THESE ARMS PRESUPPOSE A NEW VERSION, exactly as arm 4 above does, and for
    # the same reason the file already gives there: "when the version did not
    # change there IS no new version, so arm 4 has no subject and does not
    # apply". The section these arms ask about is the section FOR THIS RUN's
    # version. On a content head there is no bump commit, `bump_rev` falls back
    # to the run's head, and `head_version` reads the LAST RELEASE's version --
    # so the arms went looking for that release's section and found it, correct
    # and frozen.
    #
    # WHAT THAT COST, measured (quill main/524, ibis rumor/1588, driven by me on
    # 110's heads): `changelog-date-wrong` refuses EVERY content head from the
    # day after a release onward, because 0.1.44's section is dated 2026-10-30
    # and "today" is later. CHANGELOG.md's own header says a section "is written
    # in the bump commit for its tag and is never edited once that tag exists",
    # and v0.1.44 IS tagged -- so the only way to satisfy the arm was to violate
    # the document. It is invisible on the release day itself (the dates match)
    # and appears at the UTC rollover, which is why it shipped.
    #
    # THIS NARROWS NOTHING A BUMP IS CHECKED FOR. A content head is ALREADY
    # refused by arms 1 and 2 -- version-unchanged and subject-mismatch -- which
    # is the gate correctly saying "this is not a release run"; ibis measured
    # exactly those two surviving at a real bump's clear. A run that changes the
    # version still meets all three changelog arms, which the self-test's own
    # changelog fixtures (VERSION 0.2.1 over a 0.1.0 base) drive. And a release
    # run whose bump went UNDETECTED cannot slip through here either, because
    # that run fails arm 2 on its subject.
    if version_changed:
        section = changelog_section(show(repo, bump_rev, "CHANGELOG.md"), head_version)
        if section is None:
            add(
                "changelog-section-absent",
                f"CHANGELOG.md has no section headed {head_version}",
            )
        else:
            _, date_text, body = section
            if not body:
                add(
                    "changelog-section-empty",
                    f"CHANGELOG.md's {head_version} section is present and empty: "
                    f"a heading with no body documents nothing",
                )
            # THE CLOCK IS THE BUMP COMMIT'S OWN DAY, NOT THE RUN'S. Measured
            # 2026-12-12 on #145 (run 891 attempt 2) and #151 (run 922 attempt
            # 2; rook main/1365, ratchet main/1366): a bump cut on the 9th and
            # gated on the 12th, as every head of a ten-deep queue merged by
            # hand over days is, was refused "not today" with nothing wrong in
            # it. CHANGELOG.md's own header says a section "is written in the
            # bump commit for its tag and is never edited once that tag exists",
            # so the day a section may truthfully carry is the day its bump was
            # written -- the author date of the commit that changed VERSION --
            # and the arm now asks for that. What this stops noticing, named: a
            # bump merged after its cut day. What it keeps: a section dated any
            # day but the day it was written. `--today` still overrides (tests);
            # with no bump commit in the range the run's UTC day is the fallback,
            # though version_changed is then false and this branch is not reached.
            # Cal's word for the change, 2026-12-13 00:0xZ.
            if today:
                stamp, clock = today, "today"
            elif bump_idx is not None:
                epoch = int(git(repo, "log", "-1", "--format=%at", bump_rev).strip())
                stamp = _dt.datetime.fromtimestamp(epoch, _dt.timezone.utc).strftime("%Y-%m-%d")
                clock = f"the bump commit {bump_rev[:12]}'s own UTC day"
            else:
                stamp = _dt.datetime.now(_dt.timezone.utc).strftime("%Y-%m-%d")
                clock = "today"
            if date_text != stamp:
                add(
                    "changelog-date-wrong",
                    f"CHANGELOG.md's {head_version} section is dated "
                    f"{date_text or '(no date)'}, not {clock} ({stamp})",
                )

    # --- arm 10: a contract/vocabulary constant with no revision entry ----
    changed = [
        line
        for line in git(repo, "diff", "--name-only", f"{merge_base}..{head_rev}")
        .strip()
        .splitlines()
        if line
    ]
    # THIS ARM WAS UNFIREABLE FOR THREE WEEKS AND ITS SELF-TEST WAS GREEN THE
    # WHOLE TIME (quill r4/5, ibis r4/7, rook r4/8; fable's ruling r4/30: fix,
    # not leave). It matched `CONTRACT_VERSION` in a path ending `.rs`, and the
    # Go port left no .rs file in the tree in any spelling -- while the fixture
    # below was ALSO Rust, so filter and fixture agreed with each other and with
    # nothing in the repository. A check derived from the structure it checks.
    #
    # IT READS THE DECLARED VALUE, NOT A MENTION, and that narrowing is measured
    # rather than preferred (quill r4/39): eight .go files name these constants
    # and only TWO declare them, so "any changed .go file containing
    # ContractVersion" would demand a Revisions entry for editing a test that
    # merely cites it -- a refusal about ordinary work, which is how a gate gets
    # worked around. Firing is identical where it should fire: the value moving,
    # the declaration appearing, or the declaration leaving.
    for which in ("contract", "vocabulary"):
        doc = f"docs/{which}.md"
        const = f"{which.capitalize()}Version"
        declaration = re.compile(rf"^const\s+{const}\s*=\s*(?P<value>.+?)\s*$", re.M)

        def declared_value(ref, pattern=declaration):
            """The constant's value per changed .go file at `ref`, where declared."""
            out = {}
            for path in changed:
                if not path.endswith(".go"):
                    continue
                found = pattern.search(show(repo, ref, path) or "")
                if found:
                    out[path] = found.group("value")
            return out

        was, now = declared_value(merge_base), declared_value(head_rev)
        moved = sorted(p for p in set(was) | set(now) if was.get(p) != now.get(p))
        if not moved:
            continue
        before = show(repo, merge_base, doc) or ""
        after = show(repo, head_rev, doc) or ""
        if _revisions(after) == _revisions(before):
            add(
                "revision-entry-missing",
                f"{const} changed in {moved[0]} "
                f"({was.get(moved[0], 'absent')} -> {now.get(moved[0], 'absent')}) "
                f"without a new entry under \"Revisions\" in {doc}",
            )

    # --- arm 9: a source path changed with no mapped doc, and no trailer ---
    coverage = show(repo, head_rev, "docs/coverage.toml")
    # A RUN'S TRAILERS ARE ITS OWN RUN'S, AND A WIDE BASE LENDS YOU ANOTHER'S.
    #
    # Keyed by doc and unioned over the WHOLE range, as this was until quill
    # measured it (thread:rumor/645), an exemption written for one release
    # answered for a later one: with 6a27f60 in range, rook's v0.1.12 bump
    # trailer for docs/release.md covered ibis's unexplained VERSION change at
    # 8feb0db, two releases on. Same head, only the base moved.
    #
    # THE COMMIT IS THE WRONG BOUNDARY AND THE MEASUREMENT SAYS SO. Requiring
    # the trailer's own commit to have touched the path refuses the project's
    # convention outright: three of four trailers in v0.1.10..main sit on a
    # BUMP that touched only CHANGELOG.md and VERSION, because a reason is
    # written about the RUN and the bump is the one commit that exists per run
    # and is written last, when the range is known. Driven against each
    # release's own tool as the control, that rule refused v0.1.12 (7 paths),
    # v0.1.13 (3) and the queued v0.1.14 (1) -- all three accepted or green
    # (rook /659 /663, fable's withdrawal at /683).
    #
    # SO THE BOUNDARY IS THE RELEASE. A bump from an EARLIER release is only in
    # range because the base was stale or the branch was cut from another
    # release's branch; it is not part of this run in any sense the convention
    # means. The union therefore starts after the last bump strictly before this
    # run's own, and the bump-for-the-run convention stands untouched. Driven
    # twice independently, rook /666 and quill /668, agreeing on every row:
    # v0.1.11..v0.1.14 admitted, 8feb0db's stale-base lending refused on four.
    prior_bump = None
    if bump_idx is not None:
        for idx, rev in enumerate(revs[:bump_idx]):
            if _SUBJECT.match(subjects[rev]):
                prior_bump = idx
    run_revs = revs if prior_bump is None else revs[prior_bump + 1 :]
    trailers: dict[str, str] = {}
    malformed_trailers: list[str] = []
    for rev in run_revs:
        read = docs_unchanged(bodies[rev])
        trailers.update(read.exempt)
        malformed_trailers.extend(read.malformed)
    # THE BUMP'S OWN MECHANICS ARE NOT A SOURCE CHANGE, and this narrowing is
    # exactly as wide as its reason. A bump commit must change the version file
    # (and under Cargo, the lock with it); if that counted as "a source path
    # changed", EVERY well-formed release run would need a `Docs-Unchanged`
    # trailer for whatever that file maps to, and the gate would refuse the
    # thing it exists to admit. Driving it against the accepted v0.1.2 run is
    # what showed this. The exemption is narrow in two ways: only these paths,
    # and only when the BUMP is the sole commit that touched them -- a run that
    # edits one of them in its body still answers for its mapped docs.
    #
    # VERSION IS THE ONLY ENTRY (G1 added it, G4 narrowed to it): it is the file
    # a bump must change, so it inherits the whole of the argument above and
    # nothing more. Cargo.toml and Cargo.lock were here while the Rust tree was,
    # and went out with it in the same commit -- an exemption for a file that
    # cannot change is an exemption nobody can audit, and a reader would have to
    # go to git to learn whether it still covered anything.
    MECHANICS = ("VERSION",)
    body_changed = set()
    if bump_idx is not None and bump_idx > 0:
        prior = revs[bump_idx - 1]
        body_changed = {
            line
            for line in git(repo, "diff", "--name-only", f"{merge_base}..{prior}")
            .strip()
            .splitlines()
            if line
        }
    for path in changed:
        if path.startswith("docs/") or path == "CHANGELOG.md":
            continue
        if path in MECHANICS and path not in body_changed:
            continue
        docs = mapped_docs(coverage, path)
        if not docs:
            continue
        unchanged = [doc for doc in docs if doc not in changed]
        if not unchanged:
            continue
        missing = [doc for doc in unchanged if doc not in trailers]
        if missing:
            # NAME THE MALFORMED TRAILER RATHER THAN DENYING IT EXISTS. "no
            # trailer in the run for them" is false when one is present and
            # unreadable, and the author -- who can see the reason in their own
            # message -- would read the finding as a bug in the gate.
            claimed = [doc for doc in missing if doc in malformed_trailers]
            if claimed:
                # a SENTENCE BREAK, not a comma: this clause is a second
                # statement about the run, and ", A trailer IS present" read as
                # a splice in the finding the author has to act on.
                why = (
                    ". "
                    f"A `Docs-Unchanged` trailer for {', '.join(claimed)} IS "
                    f"present in the run but was not readable: a reason wrapped "
                    f"to column 0 ends the trailer block, so `git "
                    f"interpret-trailers` reads no trailers from that message "
                    f"at all (exit 0, no output) and nothing in it exempts "
                    f"anything. Indent the continuation, or put the reason on "
                    f"one line. This is not a missing trailer"
                )
            else:
                why = (
                    ", with no `Docs-Unchanged: <doc> -- <reason>` trailer in "
                    "the run for them"
                )
            add(
                "docs-unchanged-no-trailer",
                f"{path} changed and its mapped doc(s) {', '.join(missing)} did "
                f"not{why}. The mapping is read from docs/coverage.toml, which "
                f"`rumor docs --check` owns; a mapping this reader misparses is a "
                f"defect in this arm rather than in the run",
            )

    # --- arm 8: generated docs out of date --------------------------------
    stale = _docs_check(repo, head_rev)
    if stale is not None:
        add("docs-stale", stale)

    # --- arm 11: a doc command block marked `run` fails -------------------
    for failure in run_doc_blocks(repo, head_rev):
        add("doc-run-block-failed", failure)

    order = {arm: idx for idx, arm in enumerate(ARMS)}
    findings.sort(key=lambda pair: order[pair[0]])
    return findings


def _revisions(doc: str) -> list[str]:
    """The lines under a "Revisions" heading, as the entry set."""
    found = re.search(r"^#{1,4}\s*Revisions\s*$(?P<body>.*?)(?=^#{1,4}\s|\Z)", doc, re.M | re.S)
    if not found:
        return []
    return [
        line.strip()
        for line in found.group("body").splitlines()
        if line.strip().startswith(("-", "*", "|"))
    ]


# THE CHECK'S OWN REFUSAL LANGUAGE, AND IT WAS WRONG UNTIL A FIXTURE RAN.
#
# This predicate was `not mapped|out of date|unmapped|stale`, and `rumor docs
# --check` emits NONE of those words. Its two refusals are:
#
#   "<path> matches no entry in docs/coverage.toml; add one naming the doc ..."
#   "coverage entry `<glob>` matches no path in the workspace; it is dead ..."
#
# so the arm could never fire on real output -- in the Rust tree either, since
# the message is the same there. It was invisible because docs-stale had never
# been measured: no toolchain on the runner, and the self-test's synthetic repos
# have no project to run. A filter that cannot match its own tool's words is the
# "always UNMEASURED" shape, which reads exactly like "always passes".
#
# The phrases below are DUPLICATED FROM THE BINARY DELIBERATELY rather than
# imported or derived: a predicate that read its vocabulary from the thing it
# judges would agree with it whatever either said. The duplication is the check,
# and the battery pins it against both real messages and against the
# broken-tool output it must NOT accept.
_DOCS_VERDICT = re.compile(
    r"matches no entry|matches no path|not mapped|unmapped|out of date|stale",
    re.I,
)


def _docs_check_reached_a_verdict(out: str) -> bool:
    """Did `docs --check` refuse, as opposed to failing to run?

    A non-zero status alone does not say: `go run` exits non-zero when the
    package is missing or the module is broken, and none of that is a finding
    about documentation.
    """
    return bool(_DOCS_VERDICT.search(out))


def _docs_check(repo: Path, ref: str) -> str | None:
    """`rumor docs --check` for the run at `ref`, or None when it cannot answer.

    CANNOT RUN IS NOT A FINDING. If no Go toolchain is present -- true of any
    box without one -- the arm reports nothing rather than refusing, and says so
    on stderr. A gate that refuses because its own tool is missing is the
    "always-refuse" mutant that makes every other arm meaningless.

    THE TOOLCHAIN IS RESOLVED, NOT NAMED (G1, issue 32). FreeBSD ports installs
    versioned binaries, so this jail has go126 and go125 and NO bare `go`, while
    forge-01_jail has the bare one. The candidate list is the same order ci.yml
    uses, and GOTOOLCHAIN=local goes with it for the reason recorded there: with
    the default `auto`, a go directive above the installed toolchain is
    satisfied by silently downloading another, so a gate could measure a tree
    with a compiler nobody chose.

    THIS ARM READS THE CHECKOUT, SO IT VERIFIES THE CHECKOUT IS `ref`. Every
    other arm asks git about the range and so is independent of what is checked
    out; this one has to build and run `rumor`, and there is no way to ask a
    compiled binary about a ref without putting that ref in a tree. `git
    worktree` is not available as a route: `docs --check` fails inside one, because `.git`
    is a file there (rumor issue 6, filed and not started). So the arm states
    its premise and measures it, rather than taking `ref` and quietly ignoring
    it -- which is what it did until now.

    That was a SILENT WRONG ANSWER, not a limitation. Run from another branch,
    the arm read THAT branch's tree and reported docs-stale clean for the
    fixture whose unmapped path exists only on the fixture branch. The fixture
    verification could not see it: it checked each branch out before gating, so
    the premise held by accident every time it was tested. Found by running the
    same fixture from a different checkout.

    One hazard remains and is the safe direction. `docs --check` walks the
    filesystem, so a gitignored stray (a `tools/__pycache__` from running this
    very file as a module) is named as unmapped even though it is in no commit,
    and the arm then REFUSES a clean run naming that path. A false refusal that
    prints the offending filename is recoverable in seconds; a false pass is
    not. The disagreement is rumor's -- `docs --check` and its own
    committed_tree_is_fully_mapped test read different sets -- and is filed
    rather than worked around here.
    """
    # go.mod, not Cargo.toml: this arm runs the real `rumor docs --check`, and
    # since G1 that binary is built from the Go module. A synthetic fixture with
    # neither is not a project and the arm reports UNMEASURED rather than
    # passing on it.
    if not (Path(repo) / "go.mod").exists():
        return None
    try:
        checked_out = git(repo, "rev-parse", "HEAD").strip()
        wanted = git(repo, "rev-parse", f"{ref}^{{commit}}").strip()
    except CannotRun as exc:
        print(
            f"release-gate: {exc}; arm docs-stale UNMEASURED, not passed",
            file=sys.stderr,
        )
        return None
    if checked_out != wanted:
        print(
            "release-gate: arm docs-stale reads the CHECKOUT, and the checkout "
            f"is {checked_out[:12]} while the run being gated ends at "
            f"{wanted[:12]}. `rumor docs --check` would answer about the wrong "
            "tree, so the arm is UNMEASURED, not passed. Check out the run (or "
            "let CI, which gates its own checkout) to measure it.",
            file=sys.stderr,
        )
        return None
    dirty = git(repo, "status", "--porcelain", "--untracked-files=no").strip()
    if dirty:
        print(
            "release-gate: arm docs-stale reads the checkout and the checkout "
            f"has uncommitted changes to tracked files ({len(dirty.splitlines())} "
            "path(s)), so `rumor docs --check` would answer about a tree that is "
            "in no commit. UNMEASURED, not passed.",
            file=sys.stderr,
        )
        return None
    go = None
    for candidate in ("go127", "go126", "go125", "go"):
        if shutil.which(candidate):
            go = candidate
            break
    if go is None:
        print(
            "release-gate: no go127, go126, go125 or go on PATH; arm docs-stale "
            "UNMEASURED, not passed",
            file=sys.stderr,
        )
        return None
    env = dict(os.environ, GOTOOLCHAIN="local")
    try:
        done = subprocess.run(
            [go, "run", "./cmd/rumor", "docs", "--check"],
            cwd=str(repo),
            capture_output=True,
            text=True,
            timeout=300,
            check=False,
            env=env,
        )
    except subprocess.TimeoutExpired:
        print(
            "release-gate: docs --check exceeded 300s; arm docs-stale UNMEASURED",
            file=sys.stderr,
        )
        return None
    except OSError:
        print(
            f"release-gate: {go} could not be executed; arm docs-stale "
            "UNMEASURED, not passed",
            file=sys.stderr,
        )
        return None
    if done.returncode == 0:
        return None
    out = (done.stdout or "") + (done.stderr or "")
    tail = out.strip().splitlines()
    # A NON-ZERO STATUS IS NOT YET A FINDING, and this is the arm where that
    # distinction is easiest to lose. `go run` exits non-zero when the package
    # does not exist, the module is broken, or the toolchain refuses -- none of
    # which is "a generated doc is out of date". The gate's own self-test found
    # this: a fixture repo with a manifest but no project made docs-stale fire on
    # EVERY case including the clean one, which would have made the other
    # eleven arms unmeasurable. So the arm fires only on the check's OWN
    # language, and anything else is UNMEASURED and says so.
    if not _docs_check_reached_a_verdict(out):
        print(
            "release-gate: docs --check exited "
            f"{done.returncode} without naming an unmapped or stale path, so it "
            "did not reach a verdict; arm docs-stale UNMEASURED, not passed",
            file=sys.stderr,
        )
        return None
    # THE LINE THAT ANSWERED, NOT THE LAST LINE. `go run` appends its own
    # "exit status 1" after the binary's output, so tail[-1] named go run's
    # status and nothing about the tree -- measured on the first fixture run:
    # "REFUSED [docs-stale] `rumor docs --check` exited 1: exit status 1", a
    # finding nobody can act on without re-running it by hand. Report the line
    # the verdict predicate matched, which is the one carrying the path.
    reason = next(
        (line.strip() for line in tail if _docs_check_reached_a_verdict(line)),
        tail[-1] if tail else "no output",
    )
    return f"`rumor docs --check` exited {done.returncode}: {reason}"


# --------------------------------------------------------------------------
# self-test: every arm driven, each asserted to fire ALONE
# --------------------------------------------------------------------------


def _mk(repo: Path, rel: str, text: str) -> None:
    path = repo / rel
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text)


def _commit(repo: Path, subject: str, body: str = "", date: str | None = None) -> None:
    git(repo, "add", "-A")
    message = subject if not body else f"{subject}\n\n{body}"
    # `date` sets the AUTHOR date (the clock arm 7 reads); the committer date
    # stays now, as it would after a rebase
    extra = ["--date", f"{date}T12:00:00+00:00"] if date else []
    git(repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", *extra, "-m", message)


def _world(tmp: Path, today: str) -> Path:
    """A minimal repo: tag v0.1.0, and main's version ABOVE it at 0.2.0.

    MAIN SITS ABOVE THE LATEST TAG ON PURPOSE. With main's version equal to the
    tag, a fixture that leaves the version unchanged ALSO fails
    `version-not-greater`, and the two arms can never be told apart -- which
    issue 4's "and no other reason" forbids. The gate's self-test found that
    before any branch was cut; the repair is in the fixture, not the arm.
    """
    repo = tmp / "r"
    repo.mkdir()
    git(repo, "init", "-q", "-b", "main")
    _mk(repo, "VERSION", '0.2.0\n')
    _mk(repo, "CHANGELOG.md", f"# Changelog\n\n## 0.2.0 -- {today}\n\nfirst.\n")
    _mk(repo, "docs/coverage.toml", '[[entry]]\npath = "src/**"\ndocs = ["docs/design.md"]\n')
    _mk(repo, "docs/design.md", "design\n")
    _mk(repo, "src/lib.rs", "// one\n")
    _commit(repo, "release: v0.1.0")
    git(repo, "tag", "v0.1.0")
    _mk(repo, "docs/design.md", "design, as shipped\n")
    _commit(repo, "docs: a second commit so main can move under a run")
    return repo


def _amend_trailer(repo: Path, trailer: str) -> None:
    """Put a trailer on the commit just made, without rewriting its subject.

    The fixtures need a reason ON THE BUMP, which is where this project writes
    them; _clean_run commits first, so the trailer is amended in rather than
    threaded through every caller.
    """
    # THE IDENTITY IS PASSED, AS _commit DOES, AND NOT INHERITED. A bare amend
    # takes the committer from configuration, so this passed in a clone that has
    # one and exited 128 on the runner -- "Committer identity unknown ... got
    # 'act_runner@ci.(none)'" -- which failed the gate's own self-test and so
    # refused a PR for a reason that was never about the PR (run 238, #57).
    msg = git(repo, "log", "-1", "--format=%B").rstrip("\n")
    git(repo, "-c", "user.name=t", "-c", "user.email=t@t",
        "commit", "-q", "--amend", "-m", msg + "\n\n" + trailer.rstrip("\n"))


def _clean_run(repo: Path, today: str, ver: str = "0.2.1", date: str | None = None) -> None:
    _mk(repo, "VERSION", f"{ver}\n")
    text = (repo / "CHANGELOG.md").read_text()
    _mk(repo, "CHANGELOG.md", text.replace("# Changelog\n", f"# Changelog\n\n## {ver} -- {today}\n\na line.\n", 1))
    _commit(repo, f"release: v{ver}", date=date)


# THE SELF-TEST ASSERTS ITS OWN SIZE, EXACTLY, IN BOTH DIRECTIONS.
#
# ibis r0.3/25: the summary line counted the REPO cases only, so a battery that
# silently stopped running still printed "14 of 14 cases ok, 0 failed" and
# satisfied the workflow's grep -- the uncounted-UNMEASURED hole from r0.3/22,
# relocated one level out. Driven by stubbing the battery to a no-op: rc 0, grep
# PASS.
#
# AN EXPECTED COUNT, NOT A FLOOR (rook r0.3/26, who runs EXPECT = 54 and
# EXPECT = 102 in his own suites). A floor catches a deletion but accepts any
# addition, which lets the constant go stale until it no longer describes
# anything -- and a count is a two-sided quantity, so `>=` is the wrong guard
# for it: too few means checks vanished, too many means checks were added
# without the declaration being updated, and each is its own failure with its
# own message. Any self-consistent `N of N` is satisfiable by shrinking N, which
# is why the number is absolute and lives here rather than being a shape the
# workflow's grep happens to match.
#
# Changing either number is a deliberate edit that has to say what it added or
# removed.
# 14 -> 16 with G1's two VERSION arms: version_file_is_malformed, which drives
# project_version's strictness, and a_mapped_version_file_is_still_exempt, which
# drives the MECHANICS exemption. Both were added because a mutant survived
# without them, so the count moves by exactly two and names them.
# THE DOCS-VERDICT BATTERY. Real strings, copied from `rumor docs --check` by
# hand, against the broken-tool output the predicate must refuse. This is the
# arm that would have caught the filter matching none of its tool's words.
DOCS_VERDICT_CASES = (
    ("stowaway.txt matches no entry in docs/coverage.toml; add one naming the "
     "doc that describes it", True),
    ("coverage entry `docs/*.tml` matches no path in the workspace; it is dead, "
     "and a dead entry hides a typo", True),
    ("docs --check: 42 path(s), every one mapped in docs/coverage.toml", False),
    ("no required module provides package ./cmd/rumor", False),
    ("go: cannot find main module", False),
    ("build failed", False),
    ("", False),
)


def _docs_verdict_battery() -> tuple[int, int]:
    """Drive _docs_check_reached_a_verdict over real strings. (failures, ran)"""
    failures = 0
    for out, want in DOCS_VERDICT_CASES:
        got = _docs_check_reached_a_verdict(out)
        if got is not want:
            failures += 1
            print(f"\n  FAIL docs-verdict: {out[:60]!r} read as "
                  f"{'a verdict' if got else 'not a verdict'}, wanted "
                  f"{'a verdict' if want else 'not a verdict'}")
    return failures, len(DOCS_VERDICT_CASES)


# 7, and it moves only with DOCS_VERDICT_CASES: two real refusals, the real
# success line, three broken-tool outputs and the empty string.
EXPECT_DOCS_VERDICT_CHECKS = 7

EXPECT_CASES = 23
EXPECT_TRAILER_CHECKS = 15

# 4, and it moves only with _worktree_battery: the ref-identity refusal and its
# pairing, then the DIRTY refusal and its pairing (fable rumor/1619.2). Each
# refusal has the cell that proves it is not firing always.
EXPECT_WORKTREE_CHECKS = 4


def _worktree_battery() -> tuple[int, int]:
    """Drive the worktree-is-on-the-ref refusal, both ways. (failures, ran)

    IT CANNOT BE A `cases` ENTRY. That runner gates `HEAD` literally and treats a
    CannotRun as a FAIL, so a check whose expected outcome IS CannotRun has no way
    to pass there -- the same reason the trailer and docs-verdict checks have their
    own batteries.

    BOTH SIDES, because a refusal that fires unconditionally would pass the first
    cell alone and make every other gate run impossible.
    """
    failures = 0
    today = "2026-01-01"
    with tempfile.TemporaryDirectory() as raw:
        repo = _world(Path(raw), today)
        git(repo, "checkout", "-q", "-b", "run")
        _mk(repo, "src/one.rs", "// a second commit so HEAD~1 exists\n")
        _commit(repo, "docs: a commit to step back from")
        tip = git(repo, "rev-parse", "HEAD").strip()

        # 1. THE WORKTREE STEPS OFF THE REF and the gate must refuse to gate it.
        git(repo, "checkout", "-q", "HEAD~1")
        try:
            evaluate(repo, "main", tip, today=today)
            print("\n  FAIL worktree: the gate gated a ref the worktree was not "
                  "on, which is how a doc block reads one tree and runs in another")
            failures += 1
        except CannotRun as exc:
            if tip[:12] not in str(exc):
                print(f"\n  FAIL worktree: refused without naming the gated head "
                      f"{tip[:12]}: {exc}")
                failures += 1

        # 2. THE PAIRING: back on the ref, the gate must RUN. Any findings are
        #    beside the point; what is asserted is that it reached a verdict.
        git(repo, "checkout", "-q", "run")
        try:
            evaluate(repo, "main", "run", today=today)
        except CannotRun as exc:
            print(f"\n  FAIL worktree: refused a ref the worktree IS on: {exc}")
            failures += 1

        # 3. ON THE REF BUT DIRTY (fable rumor/1619.2). A tracked file edited on
        #    disk is the ref's own content differing, so the gate must refuse AND
        #    name the file -- "the tree is dirty" would send a reader to git
        #    status for something the gate already knows.
        _mk(repo, "src/one.rs", "// edited on disk and not committed\n")
        try:
            evaluate(repo, "main", "run", today=today)
            print("\n  FAIL worktree: gated a DIRTY tree, so an uncommitted edit "
                  "would be gated as though it were committed")
            failures += 1
        except CannotRun as exc:
            if "src/one.rs" not in str(exc):
                print(f"\n  FAIL worktree: refused a dirty tree without naming the "
                      f"file: {exc}")
                failures += 1

        # 4. ITS PAIRING: the same tree, cleaned, must RUN again. Without this a
        #    refusal that never lifted would pass cell 3 and gate nothing ever.
        git(repo, "checkout", "-q", "--", "src/one.rs")
        try:
            evaluate(repo, "main", "run", today=today)
        except CannotRun as exc:
            print(f"\n  FAIL worktree: still refused after the tree was cleaned: {exc}")
            failures += 1
    return failures, EXPECT_WORKTREE_CHECKS


# 5, and it moves only with _changelog_date_battery: the content-head ABSENCE
# that kills the old guard, the bump on its own day, the bump judged on another
# day (under --today) so the absence has a presence partner, and the two cells
# of 2026-12-13 for the arm's clock: a bump cut on an earlier day and gated
# with no --today passes on its own author date, and the same bump with its
# section dated a day it was not written fires alone.
EXPECT_CHANGELOG_DATE_CHECKS = 5


def _changelog_date_battery() -> tuple[int, int]:
    """Drive the changelog arms' `version_changed` guard, both ways. (failures, ran)

    IT CANNOT BE A `cases` ENTRY, and ratchet measured why (rumor/1620): that
    runner expects either `ids == [arm]` or no findings at all, and a CONTENT
    head legitimately fires version-unchanged AND subject-mismatch. What this
    needs asserted is "those two, and every changelog arm ABSENT" -- a two-arm
    expectation no `cases` shape can express. So it gets a battery, like the
    trailer, docs-verdict and worktree checks before it.

    CELL 1 IS THE ONE THAT FAILS ON THE OLD CODE. The guard was `head_version is
    not None`, which is true of every commit in a repo that HAS a version file,
    so a content head was judged against the changelog's top section and refused
    for the date of a release it is not making. Reverting the guard kills cell 1
    and nothing else -- which is the measurement, and the reason this file is
    where the lesson lives rather than a note.
    """
    failures = 0
    today = "2026-01-01"
    other = "2026-02-02"
    with tempfile.TemporaryDirectory() as raw:
        repo = _world(Path(raw), today)

        def ids_of(head: str, day: str, cell: str) -> set[str] | None:
            """The findings' ids, or None having reported a CannotRun as a FAIL.

            BARE evaluate() WAS A DEFECT HERE (ratchet rumor/1629). Every other
            runner in this file wraps it, so a CannotRun raised under a mutant
            left THIS battery dying with an uncaught traceback and no counts
            line printed at all. rc was 1 either way, so nothing ever passed
            falsely -- what was lost is the DIAGNOSIS, and under mutation the
            reader is always one of us. Wrapped per CELL rather than round the
            whole battery, so one unrunnable cell does not silently take the
            other two with it while the declared count still claims three ran.
            """
            try:
                return {found[0] for found in evaluate(repo, "main", head, today=day)}
            except CannotRun as exc:
                print(f"\n  FAIL changelog-date ({cell}): the gate could not "
                      f"run: {exc}")
                return None

        # 1. A CONTENT HEAD, judged on a day that is NOT the changelog's. It
        #    moves no version, so no changelog arm has anything to say about it.
        git(repo, "checkout", "-q", "-b", "content")
        _mk(repo, "src/one.rs", "// a content change that bumps nothing\n")
        _mk(repo, "docs/design.md", "design, and its mapped doc moves with it\n")
        _commit(repo, "fix: a content head")
        ids = ids_of("content", other, "content head")
        stray = sorted(arm for arm in ids if arm.startswith("changelog-")) if ids is not None else []
        if ids is None:
            failures += 1
        elif stray:
            print(f"\n  FAIL changelog-date: {stray} fired on a head that changes "
                  f"no version, so the gate judged a release this run is not "
                  f"making. all findings: {sorted(ids)}")
            failures += 1

        # 2. A BUMP ON ITS OWN DAY must pass clean. Without this cell, cell 1's
        #    absence is equally satisfied by a gate that lost the arms entirely.
        git(repo, "checkout", "-q", "main")
        git(repo, "checkout", "-q", "-b", "bump")
        _clean_run(repo, today)
        ids = ids_of("bump", today, "clean bump on its own day")
        if ids is None:
            failures += 1
        elif ids:
            print(f"\n  FAIL changelog-date: a clean bump on its own day was "
                  f"refused: {sorted(ids)}")
            failures += 1

        # 3. THE SAME BUMP JUDGED ON ANOTHER DAY, and the arm must fire ALONE.
        #    This is cell 1's presence partner: between them the narrowing is
        #    shown to remove the arm where there is no new version and NOWHERE
        #    else, which is what "the reason covers exactly what it narrows"
        #    means when it is measured rather than argued.
        ids = ids_of("bump", other, "bump dated for another day")
        if ids is None:
            failures += 1
        elif ids != {"changelog-date-wrong"}:
            print(f"\n  FAIL changelog-date: a bump dated for another day gave "
                  f"{sorted(ids)}, wanted changelog-date-wrong ALONE")
            failures += 1

        # 4. THE ARM'S CLOCK IS THE BUMP'S OWN DAY (2026-12-13). A bump WRITTEN
        #    on `today`, its section dated `today`, gated with NO --today on a
        #    real day that is not `today`: it must pass. This is the cell the
        #    code before this change fails -- "not today (2026-12-13)" against a
        #    section truthfully dated the day it was written -- and it is why a
        #    queue of bumps merged by hand over days read red on every head.
        git(repo, "checkout", "-q", "main")
        git(repo, "checkout", "-q", "-b", "cut-earlier")
        _clean_run(repo, today, date=today)
        ids = ids_of("cut-earlier", None, "bump cut on an earlier day, gated later")
        if ids is None:
            failures += 1
        elif ids:
            print(f"\n  FAIL changelog-date: a bump dated the day it was written "
                  f"was refused when gated on a later day: {sorted(ids)}")
            failures += 1

        # 5. ITS PRESENCE PARTNER: the same bump with its section dated a day it
        #    was NOT written must still fire, ALONE, so the arm has not become
        #    "any date passes" -- the narrowing covers the merge day and nothing
        #    else.
        git(repo, "checkout", "-q", "main")
        git(repo, "checkout", "-q", "-b", "misdated")
        _clean_run(repo, other, date=today)
        ids = ids_of("misdated", None, "bump whose section names a day it was not written")
        if ids is None:
            failures += 1
        elif ids != {"changelog-date-wrong"}:
            print(f"\n  FAIL changelog-date: a bump whose section names a day it was "
                  f"not written gave {sorted(ids)}, wanted changelog-date-wrong ALONE")
            failures += 1
    return failures, EXPECT_CHANGELOG_DATE_CHECKS


# 4, and it moves only with STREAM_CASES: both streams, each one alone, neither.
EXPECT_STREAM_CHECKS = 4

# A FAILING `run` BLOCK, ONE PER STREAM COMBINATION. ibis rumor/1589 measured the
# defect these keep out: `(done.stderr or done.stdout)` takes stderr WHOLE
# whenever stderr is non-empty, so a block that echoes its own diagnostic to
# STDOUT while a tool inside it writes to STDERR had three DISTINCT failures all
# refuse with one identical stderr line -- a microsecond timing, in a refusal
# about a documentation sample.
#
# THE `both` CASE IS THE ONE THAT FAILS ON THE OLD CODE, and it carries the TAIL
# assertion with it: stdout has two lines and only the last may be shown, so a
# reader cannot mistake "the tail of each stream" for "each stream".
#
# EACH CASE ALSO ASSERTS WHAT MUST NOT APPEAR. A message naming both streams
# unconditionally would satisfy every `musts` here and say "stderr:" about a
# block that never wrote to it, which is the overclaim half of the same defect.
STREAM_CASES = (
    ("both streams, each named",
     "echo first-out; echo out-line; echo err-line >&2; exit 3",
     ("stdout: out-line", "stderr: err-line"), ("first-out",)),
    ("stdout alone", "echo only-out; exit 3",
     ("stdout: only-out",), ("stderr:",)),
    ("stderr alone", "echo only-err >&2; exit 3",
     ("stderr: only-err",), ("stdout:",)),
    ("neither stream", "exit 3",
     ("no output",), ("stdout:", "stderr:")),
)


def _stream_battery() -> tuple[int, int]:
    """Drive run_doc_blocks' failure message over each stream combination.

    IT CANNOT BE A `cases` ENTRY either, and for a different reason than the
    battery above: `cases` compares arm IDS, and what is wrong here is a
    message FORMAT. Every one of these trips doc-run-block-failed, so no
    id-based expectation can tell the fixed message from the broken one.
    """
    failures = 0
    today = "2026-01-01"
    for label, script, musts, must_nots in STREAM_CASES:
        with tempfile.TemporaryDirectory() as raw:
            # WRAPPED FOR THE REASON ids_of ABOVE IS (ratchet rumor/1629): every
            # other runner in this file turns a CannotRun into a named FAIL, and
            # these two batteries called straight through. Here the whole case is
            # the unit -- unlike battery A there is no second reading of one tree
            # to protect, since each case builds and drives its own.
            try:
                repo = _world(Path(raw), today)
                git(repo, "checkout", "-q", "-b", "run")
                _mk(repo, "docs/sample.md", "# sample\n\n```sh run\n" + script + "\n```\n")
                _commit(repo, "docs: a run block that fails")
                got = run_doc_blocks(repo, "run")
            except CannotRun as exc:
                print(f"\n  FAIL stream ({label}): the gate could not run: {exc}")
                failures += 1
                continue
            if len(got) != 1:
                print(f"\n  FAIL stream ({label}): {len(got)} failure(s) reported, "
                      f"wanted exactly 1 -- the fixture has stopped reaching the "
                      f"arm: {got}")
                failures += 1
                continue
            line = got[0]
            missing = [m for m in musts if m not in line]
            present = [m for m in must_nots if m in line]
            if missing or present:
                print(f"\n  FAIL stream ({label}): {line!r}"
                      + (f"; missing {missing}" if missing else "")
                      + (f"; must NOT contain {present}" if present else ""))
                failures += 1
    return failures, EXPECT_STREAM_CHECKS


# 5, and it moves only with _budget_battery: the declared budget refusing, the
# declared budget ALLOWING, an undeclared fence still parsing, TWO blocks over at
# once naming DIFFERENT ordinals (fable rumor/1707), and the DEFAULT's wording
# saying so rather than claiming a fence declared it (ratchet rumor/1714).
EXPECT_BUDGET_CHECKS = 5


def _budget_battery() -> tuple[int, int]:
    """Drive the per-block budget both ways, and the fence's optional group.

    WHAT THIS DOES NOT PROVE, narrowed once this battery grew cell 5: the LITERAL
    60. Cell 5 patches DEFAULT_BLOCK_BUDGET_S low and drives an undeclared block
    over it, so the default BRANCH and the message naming it are driven now; what
    still rests on reading rather than driving is only the constant's VALUE, which
    sleeping past 60s is the only way to observe and which costs a minute of wall
    clock in a unit battery for one integer.
    """
    failures = 0
    today = "2026-01-01"
    cases = (
        # label, fence suffix, body, expect_failure, musts
        ("a declared budget REFUSES the block that exceeds it",
         " budget_s=1", "sleep 3\n", True,
         ("block 1", "1s budget", "declared in the fence")),
        ("the same declaration ALLOWS a block inside it",
         " budget_s=9", "sleep 1\n", False, ()),
        ("an UNDECLARED fence still parses and is still gated",
         "", "exit 7\n", True, ("block 1", "exited 7")),
    )
    for label, suffix, body, want_fail, musts in cases:
        with tempfile.TemporaryDirectory() as raw:
            try:
                repo = _world(Path(raw), today)
                git(repo, "checkout", "-q", "-b", "run")
                _mk(repo, "docs/b.md",
                    "# b\n\n```sh run" + suffix + "\n" + body + "```\n")
                _commit(repo, "docs: a run block with a budget")
                got = run_doc_blocks(repo, "run")
            except CannotRun as exc:
                print(f"\n  FAIL budget ({label}): the gate could not run: {exc}")
                failures += 1
                continue
            if want_fail and len(got) != 1:
                print(f"\n  FAIL budget ({label}): {len(got)} failure(s), wanted 1: {got}")
                failures += 1
                continue
            if not want_fail:
                if got:
                    print(f"\n  FAIL budget ({label}): refused a block inside its "
                          f"own declared budget: {got}")
                    failures += 1
                continue
            missing = [m for m in musts if m not in got[0]]
            if missing:
                print(f"\n  FAIL budget ({label}): {got[0]!r} is missing {missing}")
                failures += 1

    # 4. TWO BLOCKS OVER AT ONCE, AND THE TWO LINES MUST NAME DIFFERENT ORDINALS.
    #    This is the cell for the thing that actually went wrong: ratchet got one
    #    gate run printing the refusal TWICE, both reading "docs/cli.md: a `run`
    #    block exceeded 60s", and could not reconcile it against their own
    #    per-block timings (rumor/1703) -- ibis worked out afterwards that it was
    #    two DISTINCT blocks (/1704). fable named this cell at /1707. Without it
    #    the ordinal could be a constant and every cell above would still pass.
    with tempfile.TemporaryDirectory() as raw:
        try:
            repo = _world(Path(raw), today)
            git(repo, "checkout", "-q", "-b", "run")
            _mk(repo, "docs/two.md",
                "# two\n\n```sh run budget_s=1\nsleep 3\n```\n\n"
                "```sh run budget_s=1\nsleep 3\n```\n")
            _commit(repo, "docs: two run blocks over one budget")
            got = run_doc_blocks(repo, "run")
        except CannotRun as exc:
            print(f"\n  FAIL budget (two blocks over): the gate could not run: {exc}")
            return failures + 1, EXPECT_BUDGET_CHECKS
        if len(got) != 2:
            print(f"\n  FAIL budget (two blocks over): {len(got)} failure(s), "
                  f"wanted 2: {got}")
            failures += 1
        elif not (any("block 1" in g for g in got) and any("block 2" in g for g in got)):
            print(f"\n  FAIL budget (two blocks over): the two refusals do not name "
                  f"different ordinals, which is ratchet /1703's unreconcilable "
                  f"count: {got}")
            failures += 1

    # 5. THE DEFAULT'S OWN WORDING, which this battery's docstring used to concede
    #    was undriven. ratchet asked for it at rumor/1714, and the reason is that
    #    those two phrases are the ONLY thing separating a fence's own number from
    #    the fallback -- and a reader acts differently on each: edit the fence, or
    #    edit the tool. A message that said "declared in the fence" unconditionally
    #    would satisfy every other cell in this battery, because cell 1 is the only
    #    one that reads the phrase and cell 1 DOES declare a budget.
    #
    #    THE CONSTANT IS PATCHED LOW RATHER THAN SLEPT THROUGH: driving the real 60
    #    costs a minute of wall clock for one integer, which is exactly why it went
    #    undriven. 1s costs three.
    #
    #    AND IT IS RESTORED IN A finally, THEN CHECKED. A patched production
    #    constant leaking into the cells after this one would make them pass for
    #    the wrong reason -- the subject supplying its own fixture, one module
    #    global over. The check is not tautological: the try block really does
    #    assign 1, so a restore that did not take is visible.
    global DEFAULT_BLOCK_BUDGET_S
    _saved_budget = DEFAULT_BLOCK_BUDGET_S
    try:
        DEFAULT_BLOCK_BUDGET_S = 1
        with tempfile.TemporaryDirectory() as raw:
            try:
                repo = _world(Path(raw), today)
                git(repo, "checkout", "-q", "-b", "run")
                _mk(repo, "docs/d.md", "# d\n\n```sh run\nsleep 3\n```\n")
                _commit(repo, "docs: an undeclared block over a patched default")
                got = run_doc_blocks(repo, "run")
            except CannotRun as exc:
                print(f"\n  FAIL budget (the default's wording): the gate could "
                      f"not run: {exc}")
                got = None
                failures += 1
            if got is not None:
                if len(got) != 1:
                    print(f"\n  FAIL budget (the default's wording): {len(got)} "
                          f"failure(s), wanted 1: {got}")
                    failures += 1
                else:
                    line = got[0]
                    missing = [m for m in ("block 1", "1s budget", "the default")
                               if m not in line]
                    wrong = "declared in the fence" in line
                    if missing or wrong:
                        print(f"\n  FAIL budget (the default's wording): {line!r}"
                              + (f"; missing {missing}" if missing else "")
                              + ("; claims a fence declared it when none did"
                                 if wrong else ""))
                        failures += 1
    finally:
        DEFAULT_BLOCK_BUDGET_S = _saved_budget
    if DEFAULT_BLOCK_BUDGET_S != _saved_budget:
        print(f"\n  FAIL budget (the default's wording): the patched constant was "
              f"NOT restored -- it reads {DEFAULT_BLOCK_BUDGET_S}, not "
              f"{_saved_budget}, so every later reading is against a fixture")
        failures += 1

    return failures, EXPECT_BUDGET_CHECKS


# 7, and it moves only with _base_battery: a local branch refused, HEAD refused
# (the same class spelled differently), a tracking ref actually REFRESHED, a tag
# and a sha taken as given, a tracking ref whose fetch FAILS refusing rather than
# reading a ref it cannot vouch for, and the explicit refspec being load-bearing
# where no fetch refspec is configured.
EXPECT_BASE_CHECKS = 7

# 7, and it moves only with _successor_battery: the three steps that follow a
# version (patch, minor, major), each driven as the ONE allowed shape beside
# its skipped neighbor, and the mixed step (minor up, patch not reset) refused.
EXPECT_SUCCESSOR_CHECKS = 7


def _successor_battery() -> tuple[int, int]:
    """Drive is_successor over both sides of each step from 0.1.70.

    A PURE-FUNCTION BATTERY, where the other batteries build repositories: the
    arm's one comparison is `is_successor`, and the repo cases below drive the
    arm firing alone and staying silent once each. What the repo cases cannot
    show cheaply is the shape of the allowed set -- that a minor step resets
    the patch and a major step resets both -- so those cells live here, named,
    and the count moves only with them.
    """
    cells = (
        ("patch step", "0.1.71", True),
        ("patch skip", "0.1.72", False),
        ("minor step resets patch", "0.2.0", True),
        ("minor step keeping patch", "0.2.1", False),
        ("major step resets both", "1.0.0", True),
        ("major step keeping patch", "1.0.1", False),
        ("major step keeping minor", "1.1.0", False),
    )
    failures = 0
    for label, new, want in cells:
        got = is_successor("0.1.70", new)
        if got == want:
            print(f"  ok   successor ({label}): 0.1.70 -> {new} {'allowed' if want else 'refused'}")
        else:
            print(f"\n  FAIL successor ({label}): 0.1.70 -> {new} read as "
                  f"{'allowed' if got else 'refused'}, want {'allowed' if want else 'refused'}")
            failures += 1
    return failures, len(cells)


def _base_battery() -> tuple[int, int]:
    """Drive resolve_base over the three classes of ref, both ways on each.

    IT CANNOT BE A `cases` ENTRY, and for the first of the three reasons ratchet
    named at rumor/1620: the local-branch, HEAD and unreachable-remote cells all
    expect a REFUSAL, and `cases` compares arm ids from a completed evaluate() --
    a CannotRun reads there as FAIL, so no id-based expectation can tell a
    correct refusal from a broken run. resolve_base also runs BEFORE evaluate(),
    so there is no arm id for it to fire in the first place.

    NO COUNT OF THE REFUSAL CELLS IS WRITTEN HERE ON PURPOSE. The first draft of
    this paragraph said "four of these six", which was wrong when written (three
    of six refuse) and would have rotted again at seven. A figure in prose that
    cannot be re-derived from its own file is the defect even while it is
    correct; the cells are named instead.

    THE FETCH IS MEASURED BY CONSTRUCTION, NOT ASSERTED ABOUT. Cell 3 advances
    the UPSTREAM after the clone, so the clone's origin/main is provably stale
    before resolve_base runs and provably current after. An assertion that
    merely re-read origin/main would agree with itself whether the fetch happened
    or not -- which is the shape of my own `measure-the-dependency-by-killing-it`
    note, and cell 6 is its other half: the remote is pointed at a path that does
    not exist, so the dependency is killed rather than argued about.
    """
    failures = 0
    today = "2026-01-01"

    def fail(label: str, why: str) -> None:
        nonlocal failures
        print(f"\n  FAIL base ({label}): {why}")
        failures += 1

    def refuses(label: str, repo: Path, base: str, musts: tuple[str, ...]) -> None:
        try:
            got = resolve_base(repo, base)
        except CannotRun as exc:
            missing = [m for m in musts if m not in str(exc)]
            if missing:
                fail(label, f"refused, but the reason is missing {missing}: {exc}")
            return
        fail(label, f"returned {got!r} instead of refusing -- a base nobody "
                    f"can vouch for was accepted")

    def accepts(label: str, repo: Path, base: str, want_tip: str,
                musts: tuple[str, ...]) -> None:
        try:
            ref, note = resolve_base(repo, base)
        except CannotRun as exc:
            fail(label, f"refused a base it should take: {exc}")
            return
        tip = git(repo, "rev-parse", f"{ref}^{{commit}}").strip()
        if tip != want_tip:
            fail(label, f"resolved {base} to {tip[:12]}, wanted {want_tip[:12]}")
            return
        missing = [m for m in musts if m not in note]
        if missing:
            fail(label, f"accepted, but the note is missing {missing}: {note!r}")

    # 1 and 2. A LOCAL BRANCH, AND HEAD, WHICH IS ONE SPELLED DIFFERENTLY.
    # Cell 2 exists because --symbolic-full-name is what collapses them, and a
    # check keyed on the STRING "main" would pass cell 1 and miss `--base HEAD`
    # entirely -- a mutable base under a different name.
    with tempfile.TemporaryDirectory() as raw:
        repo = _world(Path(raw), today)
        refuses("a local branch is refused", repo, "main",
                ("LOCAL branch main", "origin/main"))
        refuses("HEAD is refused as the branch it is on", repo, "HEAD",
                ("LOCAL branch main",))

    # 3. A TRACKING REF IS FETCHED BEFORE IT IS READ. The upstream moves AFTER
    # the clone, which is the exact situation a branch-only fetch leaves behind.
    with tempfile.TemporaryDirectory() as raw:
        tmp = Path(raw)
        up = _world(tmp, today)
        clone = tmp / "c"
        git(tmp, "clone", "-q", str(up), str(clone))
        stale = git(clone, "rev-parse", "origin/main^{commit}").strip()
        _mk(up, "src/lib.rs", "// moved upstream after the clone\n")
        _commit(up, "src: the upstream advances under the run")
        ahead = git(up, "rev-parse", "HEAD").strip()
        if stale == ahead:
            fail("a tracking ref is refreshed",
                 "the fixture did not move the upstream, so this cell could not "
                 "tell a fetch from no fetch")
        else:
            accepts("a tracking ref is refreshed", clone, "origin/main", ahead,
                    ("refreshed from origin", ahead[:12]))

    # 4 and 5. THE IMMUTABLE CITATIONS, TAKEN AS GIVEN. The tag is ANNOTATED,
    # because this project signs every tag it makes and `rev-parse` on an
    # annotated tag returns the TAG OBJECT -- the peel that broke arm 12 once
    # already, here in the resolver instead.
    with tempfile.TemporaryDirectory() as raw:
        repo = _world(Path(raw), today)
        git(repo, "-c", "user.name=t", "-c", "user.email=t@t",
            "tag", "-a", "-m", "annotated", "v0.1.9")
        want = git(repo, "rev-list", "-n", "1", "v0.1.9").strip()
        # THE NOTE'S SHA IS ASSERTED, not only the word "tag". Without it the
        # resolver could report the TAG OBJECT's sha -- `rev-parse v0.1.9` on an
        # annotated tag does exactly that, which is the peel that broke arm 12
        # once already -- and this cell would still pass, because `accepts` peels
        # the ref itself when it checks the tip. Measured: the unpeeled mutant
        # survived every cell until this must was added.
        accepts("an annotated tag is taken as given", repo, "v0.1.9", want,
                ("taken as given", "tag", want[:12]))
        sha = git(repo, "rev-parse", "HEAD~1").strip()
        accepts("a sha is taken as given", repo, sha, sha,
                ("taken as given", "sha"))

    # 6. AND A TRACKING REF THE GATE CANNOT REFRESH IS NO VERDICT. Without this
    # the fetch could fail silently and the gate would read the stale ref it was
    # built to stop reading -- the failure mode being fixed, reintroduced one
    # layer down.
    with tempfile.TemporaryDirectory() as raw:
        tmp = Path(raw)
        up = _world(tmp, today)
        clone = tmp / "c"
        git(tmp, "clone", "-q", str(up), str(clone))
        git(clone, "remote", "set-url", "origin", str(tmp / "no-such-upstream"))
        refuses("an unreachable remote is NO VERDICT", clone, "origin/main",
                ("failed", "NO VERDICT", "tag or a sha"))

    # 7. AND THE EXPLICIT REFSPEC IS LOAD-BEARING. This cell exists because the
    # mutant that swapped it for `git fetch <remote> <branch>` passed all six
    # cells above: with `remote.origin.fetch` configured, as a clone leaves it,
    # git updates the tracking ref opportunistically and the short form is
    # indistinguishable. So my reason for the explicit destination was a sentence
    # with no mechanism. Strip the configured refspec -- what a `git remote add`
    # without one leaves, and what a CI checkout narrowing its refspec can leave
    # -- and only naming the destination refreshes origin/main.
    with tempfile.TemporaryDirectory() as raw:
        tmp = Path(raw)
        up = _world(tmp, today)
        clone = tmp / "c"
        git(tmp, "clone", "-q", str(up), str(clone))
        git(clone, "config", "--unset-all", "remote.origin.fetch")
        _mk(up, "src/lib.rs", "// moved with no refspec configured\n")
        _commit(up, "src: the upstream advances with no refspec configured")
        ahead = git(up, "rev-parse", "HEAD").strip()
        accepts("a tracking ref refreshes with no configured refspec",
                clone, "origin/main", ahead, ("refreshed from origin", ahead[:12]))

    return failures, EXPECT_BASE_CHECKS


def _trailer_battery() -> tuple[int, int]:
    """Drive docs_unchanged() over every shape a trailer arrives in.

    This is a unit battery and not a repo case because the shapes are a property
    of one function and a repo case can only show one of them per run -- and
    because the defect ibis found at r0.3/13 was INVISIBLE at the arm level: a
    truncated reason still exempts the doc, and nothing in this file reads the
    reason's value at all, so no arm could have gone red for it. What a repo case
    CAN measure is the pair below: exempt and not-exempt on the same tree, which
    is the refusal of a column-0 trailer -- the half of the fix that does change
    a verdict.

    Both directions are here. A guard that refuses a wrapped trailer can also
    eat a legitimate one -- a trailer followed immediately by another trailer at
    column 0 is the case that would break -- so that is asserted too.
    """
    long_reason = "the edit is a comment and changes no command, flag or output"
    cases: list[tuple[str, str, dict[str, str]]] = [
        (
            "one line",
            f"release: v1\n\nDocs-Unchanged: docs/a.md -- {long_reason}\n",
            {"docs/a.md": long_reason},
        ),
        (
            "an em dash separates",
            "release: v1\n\nDocs-Unchanged: docs/a.md \u2014 a reason\n",
            {"docs/a.md": "a reason"},
        ),
        (
            "an INDENTED continuation folds, whole",
            "release: v1\n\nDocs-Unchanged: docs/a.md -- the edit is a comment and changes no\n"
            "  command, flag or output\n",
            {"docs/a.md": long_reason},
        ),
        (
            "a continuation at COLUMN 0 does not exempt",
            "release: v1\n\nDocs-Unchanged: docs/a.md -- the edit is a comment and changes no\n"
            "command, flag or output\n",
            {},
        ),
        (
            "an empty reason does not exempt",
            "release: v1\n\nDocs-Unchanged: docs/a.md --\n",
            {},
        ),
        (
            "a lone hyphen is not a separator",
            "release: v1\n\nDocs-Unchanged: docs/a.md - a reason\n",
            {},
        ),
        (
            "a BROKEN block exempts nothing, not even its well-formed sibling",
            "release: v1\n\nDocs-Unchanged: docs/a.md -- the edit is a comment and changes no\n"
            "command, flag or output\n"
            "Docs-Unchanged: docs/b.md -- a perfectly good reason\n",
            {},
        ),
        (
            "two trailers, adjacent, BOTH survive the wrap guard",
            "release: v1\n\nDocs-Unchanged: docs/a.md -- reason one\n"
            "Docs-Unchanged: docs/b.md -- reason two\n",
            {"docs/a.md": "reason one", "docs/b.md": "reason two"},
        ),
        (
            "a folded trailer followed by another trailer",
            "release: v1\n\nDocs-Unchanged: docs/a.md -- reason one\n"
            "  folded on\n"
            "Docs-Unchanged: docs/b.md -- reason two\n",
            {"docs/a.md": "reason one folded on", "docs/b.md": "reason two"},
        ),
        (
            "prose after the trailer block ends the reason",
            "release: v1\n\nDocs-Unchanged: docs/a.md -- a reason\n\nSome closing prose.\n",
            {"docs/a.md": "a reason"},
        ),
    ]
    failures = 0
    ran = 0
    print("  docs_unchanged() shapes:")
    for name, message, want in cases:
        got = docs_unchanged(message).exempt
        ran += 1
        if got == want:
            print(f"    ok   {name}")
        else:
            print(f"    FAIL {name}\n         want {want}\n         got  {got}")
            failures += 1

    # THE REFUSAL MUST ALSO BE EXPLAINED. Exempting nothing is correct and
    # insufficient: the author can see the reason in their own message, so the
    # finding has to say the trailer was present and unreadable (ibis r0.3/22).
    # Asserted on the DOCS NAMED, since that is what reaches the finding text.
    for name, message, want in (
        ("the wrapped doc is named malformed",
         "release: v1\n\nDocs-Unchanged: docs/a.md -- a reason that\nwrapped\n",
         ["docs/a.md"]),
        ("a well-formed SIBLING in a broken block is named too",
         "release: v1\n\nDocs-Unchanged: docs/a.md -- a reason that\nwrapped\n"
         "Docs-Unchanged: docs/b.md -- a good reason\n",
         ["docs/a.md", "docs/b.md"]),
        ("a well-formed message names nothing malformed",
         "release: v1\n\nDocs-Unchanged: docs/a.md -- a reason\n",
         []),
    ):
        got = docs_unchanged(message).malformed
        ran += 1
        if got == want:
            print(f"    ok   {name}")
        else:
            print(f"    FAIL {name}\n         want {want}\n         got  {got}")
            failures += 1

    # PINNED TO GIT, NOT TO MY READING OF GIT. The folding rule is a claim about
    # what another tool does, so it is asserted against that tool: both parsers
    # run on the same two messages and must agree on the set of exempted docs
    # AND on each reason, byte for byte. This is what caught the reader being
    # WIDER than git on the malformed shape -- reasoning from git's docs had
    # given me a rule that kept a trailer git discards.
    for name, message in (
        ("folded", "release: v1\n\nDocs-Unchanged: docs/a.md -- "
                   "the edit is a comment and changes no\n  command, flag or output\n"),
        # THE BROKEN MESSAGE CARRIES A WELL-FORMED SIBLING ON PURPOSE. With a
        # single trailer both the right rule and the WIDER one yield {}, so the
        # agreement check could not see the divergence that actually happened
        # here -- it was the sibling shape case that caught it. Measured by
        # restoring the wider rule and watching which case failed (ibis
        # r0.3/22's first vacuity question). The cross-check now covers the real
        # defect rather than a neighbouring one.
        ("broken, with a well-formed sibling",
         "release: v1\n\nDocs-Unchanged: docs/a.md -- "
         "the edit is a comment and changes no\ncommand, flag or output\n"
         "Docs-Unchanged: docs/b.md -- a perfectly good reason\n"),
    ):
        ran += 1
        try:
            done = subprocess.run(
                ["git", "interpret-trailers", "--parse"],
                input=message, capture_output=True, text=True, timeout=60, check=False,
            )
        except (OSError, subprocess.TimeoutExpired) as exc:
            # GIT ABSENT IS A FAILED SELF-TEST, NOT AN UNMEASURED ARM. Elsewhere
            # in this file "cannot run" is reported rather than counted, because
            # a missing toolchain must not refuse a release. Here the opposite holds:
            # every other arm asks git about the range, so a gate on a box
            # without git cannot reach any verdict at all. Letting this case
            # print UNMEASURED and pass would have let the workflow's
            # "0 failed" grep succeed with the agreement unchecked -- ibis
            # r0.3/22's second vacuity question, and it was a real hole.
            print(f"    FAIL git agreement, {name} shape: git could not be run: {exc}")
            failures += 1
            continue
        theirs = {}
        for line in done.stdout.splitlines():
            found = _TRAILER_HEAD.match(line.strip())
            if found:
                theirs[found.group("doc")] = found.group("rest").strip()
        mine = docs_unchanged(message).exempt
        if mine == theirs:
            print(f"    ok   git agreement, {name} shape: both read {sorted(mine) or '[]'}")
        else:
            print(f"    FAIL git agreement, {name} shape\n"
                  f"         git  {theirs}\n         mine {mine}")
            failures += 1

    return failures, ran


def self_test() -> int:
    today = "2026-01-01"
    cases: list[tuple[str | None, str, callable]] = []

    def case(arm: str | None, label: str | None = None):
        """Register a case. `label` names it when two cases share one arm.

        The trailer pair below is two cases on the same subject -- one that
        must fire and one that must NOT -- so the arm alone stopped being a
        usable name for a case.
        """

        def wrap(fn):
            cases.append((arm, label or arm or "clean", fn))
            return fn

        return wrap

    @case(None)
    def clean(repo):
        _clean_run(repo, today)

    @case("version-unchanged")
    def version_unchanged(repo):
        # a release subject and a changelog section, and the version left alone
        _mk(repo, "src/lib.rs", "// touched\n")
        _mk(repo, "docs/design.md", "design, touched\n")
        _commit(repo, "release: v0.2.0")

    # ADDED WITH G1's MOVE TO A VERSION FILE, and both exist because the
    # mutants SURVIVED without them. Making project_version accept any first
    # line, and dropping VERSION from MECHANICS, both left this suite at 14 of
    # 14 -- two paths written and justified in this file with nothing reaching
    # them. rook, go-port.
    @case("version-unchanged")
    def version_file_is_malformed(repo):
        # The strictness project_version's docstring claims. `v0.2.1` is the
        # shape that matters: it is what a tag looks like, so a lenient reader
        # would make the tag agree with the version file by accident -- the one
        # disagreement this gate exists to catch.
        _mk(repo, "VERSION", "v0.2.1\n")
        text = (repo / "CHANGELOG.md").read_text()
        _mk(repo, "CHANGELOG.md",
            text.replace("# Changelog\n", f"# Changelog\n\n## 0.2.1 -- {today}\n\na line.\n", 1))
        _commit(repo, "release: v0.2.1")

    @case(None)
    def a_mapped_version_file_is_still_exempt(repo):
        # The MECHANICS exemption, which the stock fixture cannot reach: its
        # coverage map names only src/**, so VERSION answers for no docs and the
        # arm has nothing to demand. Mapped, a bump touching VERSION would
        # otherwise need a Docs-Unchanged trailer for docs/release.md -- which is
        # the gate refusing the thing it exists to admit. Drop VERSION from
        # MECHANICS and this case goes red; that is the whole point of it.
        _mk(repo, "docs/coverage.toml",
            '[[entry]]\npath = "src/**"\ndocs = ["docs/design.md"]\n'
            '\n[[entry]]\npath = "VERSION"\ndocs = ["docs/release.md"]\n')
        _commit(repo, "docs: map the version file")
        _clean_run(repo, today)

    @case("subject-mismatch")
    def subject_mismatch(repo):
        _clean_run(repo, today)
        git(repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q",
            "--amend", "-m", "chore: bump the version")

    @case("commit-after-bump")
    def commit_after_bump(repo):
        _clean_run(repo, today)
        _mk(repo, "docs/design.md", "design, again\n")
        _commit(repo, "docs: a word")

    @case("version-not-greater")
    def version_not_greater(repo):
        git(repo, "tag", "v9.9.9")
        _clean_run(repo, today)

    # ISSUE 159, BOTH SIDES. The fixture base is 0.2.0 and the clean case's
    # 0.2.1 is its patch step. A bump straight to 0.2.2 skips 0.2.1 and fires
    # arm 13 alone (no tag exists, so arm 4 is silent; the section is for
    # 0.2.2, so arms 5-7 are silent). The minor step 0.3.0 is allowed and the
    # run must pass as the clean case does. The third case is the miss itself:
    # a range that bumps to 0.2.1 and then to 0.2.2 before landing claims two
    # numbers with one landing, and is refused on the second.
    @case("version-not-successor")
    def version_not_successor(repo):
        _clean_run(repo, today, ver="0.2.2")

    @case(None, "the minor step passes")
    def version_is_successor(repo):
        _clean_run(repo, today, ver="0.3.0")

    @case("version-not-successor", "two bumps in one range claim two numbers")
    def two_bumps_two_numbers(repo):
        _clean_run(repo, today, ver="0.2.1")
        _clean_run(repo, today, ver="0.2.2")

    @case("changelog-section-absent")
    def changelog_absent(repo):
        _mk(repo, "VERSION", '0.2.1\n')
        _commit(repo, "release: v0.2.1")

    @case("changelog-section-empty")
    def changelog_empty(repo):
        _mk(repo, "VERSION", '0.2.1\n')
        text = (repo / "CHANGELOG.md").read_text()
        _mk(repo, "CHANGELOG.md", text.replace("# Changelog\n", f"# Changelog\n\n## 0.2.1 -- {today}\n\n", 1))
        _commit(repo, "release: v0.2.1")

    @case("changelog-date-wrong")
    def changelog_date(repo):
        _mk(repo, "VERSION", '0.2.1\n')
        text = (repo / "CHANGELOG.md").read_text()
        _mk(repo, "CHANGELOG.md", text.replace("# Changelog\n", "# Changelog\n\n## 0.2.1 -- 1999-12-31\n\na line.\n", 1))
        _commit(repo, "release: v0.2.1")

    @case("docs-unchanged-no-trailer")
    def docs_no_trailer(repo):
        _mk(repo, "src/lib.rs", "// two\n")
        _clean_run(repo, today)

    @case("not-rebased")
    def not_rebased(repo):
        # main MOVES under the run. No reset: rewinding main needed a second
        # commit to exist and made the fixture depend on main's shape, where
        # what the arm is about is simply that main has advanced since.
        _clean_run(repo, today)
        run_head = git(repo, "rev-parse", "HEAD").strip()
        git(repo, "checkout", "-q", "main")
        _mk(repo, "docs/design.md", "main moved on\n")
        _commit(repo, "docs: main moved under the run")
        git(repo, "checkout", "-q", run_head)

    # Arms with no in-repo fixture, and why -- stated rather than skipped
    # silently, since an unmeasured arm counted as covered is the defect this
    # whole file is about:
    #   docs-stale            needs a Go toolchain AND a tree holding the
    #                         module, which a synthetic repo is not; UNMEASURED
    #                         here by construction, and _docs_check reports
    #                         UNMEASURED rather than passing
    #   doc-run-block-failed  measured below in its own case, since a `run`
    #                         block needs only sh
    #   revision-entry-missing measured below
    @case("doc-run-block-failed")
    def doc_run_fails(repo):
        _mk(repo, "docs/design.md", "design\n\n```sh run\nexit 3\n```\n")
        _clean_run(repo, today)
        # the doc changed too, so arm 9 cannot also fire
    @case("revision-entry-missing")
    def revision_missing(repo):
        # THE DOC AND ITS REVISIONS LIST MUST ALREADY BE ON MAIN. My first
        # version created both inside the run, so the gate saw an entry ADDED
        # (none existed before) and correctly did not fire -- the fixture was
        # testing the opposite of what it named. The arm is about a constant
        # moving with the list standing still.
        git(repo, "checkout", "-q", "main")
        _mk(repo, "docs/coverage.toml",
            '[[entry]]\npath = "src/**"\ndocs = ["docs/contract.md"]\n')
        _mk(repo, "docs/contract.md", "contract\n\n## Revisions\n\n- one\n")
        _commit(repo, "docs: the contract doc and its revisions list")
        git(repo, "checkout", "-q", "run")
        git(repo, "reset", "-q", "--hard", "main")
        # GO, NOT RUST, AND THAT IS THE WHOLE POINT OF THE REPAIR: this fixture
        # was `src/lib.rs` with CONTRACT_VERSION, which agreed with the old
        # filter and with nothing in the tree, so the arm's green meant only
        # that two wrong things matched each other.
        _mk(repo, "src/wire.go", 'package wire\n\nconst ContractVersion = "2"\n')
        # the mapped doc DOES change, so arm 9 cannot also fire; what is absent
        # is a new entry under Revisions
        _mk(repo, "docs/contract.md", "contract, edited\n\n## Revisions\n\n- one\n")
        _clean_run(repo, today)

    @case("revision-entry-missing", "the VOCABULARY half, which had no case at all")
    def revision_missing_vocabulary(repo):
        # THE TWENTIETH CASE, and the arm's other document. ibis found that this
        # half was dead too (coop r4/7): the loop has always run over
        # ("contract", "vocabulary") and no fixture ever drove the second, so
        # "19 of 19" covered an arm that was live for neither document and would
        # have covered one live for half. The constant now exists --
        # internal/vocabulary.VocabularyVersion, which docs/vocabulary.md's own
        # preamble assigned to R4's contract (quill r4/12) -- so the half is
        # fireable and this case proves it fires.
        git(repo, "checkout", "-q", "main")
        _mk(repo, "docs/coverage.toml",
            '[[entry]]\npath = "src/**"\ndocs = ["docs/vocabulary.md"]\n')
        _mk(repo, "docs/vocabulary.md", "vocabulary\n\n## Revisions\n\n- v1\n")
        _commit(repo, "docs: the vocabulary doc and its revisions list")
        git(repo, "checkout", "-q", "run")
        git(repo, "reset", "-q", "--hard", "main")
        _mk(repo, "src/vocabulary.go", 'package vocabulary\n\nconst VocabularyVersion = "v2"\n')
        _mk(repo, "docs/vocabulary.md", "vocabulary, edited\n\n## Revisions\n\n- v1\n")
        _clean_run(repo, today)

    # THE TRAILER PAIR. Same tree in both -- src/lib.rs changed, its mapped
    # docs/design.md not -- differing ONLY in the trailer's shape, which is
    # ibis r0.3/1 point 3 applied to the self-test rather than only to the
    # fixture branches. Without the first case the gate could refuse every
    # trailer and still show twelve green arms.
    @case(None, "a folded trailer EXEMPTS")
    def trailer_exempts(repo):
        _mk(repo, "src/lib.rs", "// three\n")
        _mk(repo, "VERSION", '0.2.1\n')
        text = (repo / "CHANGELOG.md").read_text()
        _mk(repo, "CHANGELOG.md",
            text.replace("# Changelog\n", f"# Changelog\n\n## 0.2.1 -- {today}\n\na line.\n", 1))
        _commit(repo, "release: v0.2.1",
                "Docs-Unchanged: docs/design.md -- the edit is a comment and changes no\n"
                "  command, flag or output\n")

    @case("docs-unchanged-no-trailer", "a trailer wrapped at column 0 does NOT exempt")
    def trailer_wrapped(repo):
        _mk(repo, "src/lib.rs", "// three\n")
        _mk(repo, "VERSION", '0.2.1\n')
        text = (repo / "CHANGELOG.md").read_text()
        _mk(repo, "CHANGELOG.md",
            text.replace("# Changelog\n", f"# Changelog\n\n## 0.2.1 -- {today}\n\na line.\n", 1))
        _commit(repo, "release: v0.2.1",
                "Docs-Unchanged: docs/design.md -- the edit is a comment and changes no\n"
                "command, flag or output\n")

        # THE PAIR THAT PINS THE RELEASE BOUNDARY, both arms on one shape: a range
    # holding an EARLIER release's bump, whose trailer is the only one offered
    # for the later run's unexplained path. It must not lend. The twin is the
    # same range with the trailer on THIS run's own bump, which must still
    # exempt -- the project's convention, and a rule that broke it would refuse
    # every release already accepted (fable /683, after rook's accepted-release
    # control refused v0.1.12, v0.1.13 and the queued v0.1.14).
    @case("docs-unchanged-no-trailer", "an earlier bump's trailer does NOT lend to a later run")
    def earlier_bump_does_not_lend(repo):
        # The earlier release's own change touches an UNMAPPED path on purpose:
        # a mapped one would be unexplained in this range too and the fixture
        # would trip its arm twice, which issue 4's rule forbids.
        _mk(repo, "notes/one.txt", "the earlier release's own change\n")
        _clean_run(repo, today, ver="0.2.1")          # bump 1, carries the reason
        _amend_trailer(repo, "Docs-Unchanged: docs/design.md -- the earlier run's reason\n")
        _mk(repo, "src/two.rs", "// the later release's change, unexplained\n")
        # the minor step, so arm 13 (one landing, one number) stays silent and
        # this fixture keeps tripping its own arm alone
        _clean_run(repo, today, ver="0.3.0")          # bump 2, no trailer

    @case(None, "this run's own bump trailer DOES exempt, with an earlier bump in range")
    def own_bump_trailer_exempts(repo):
        _mk(repo, "notes/one.txt", "the earlier release's own change\n")
        _clean_run(repo, today, ver="0.2.1")
        _amend_trailer(repo, "Docs-Unchanged: docs/design.md -- the earlier run's reason\n")
        _mk(repo, "src/two.rs", "// the later release's change\n")
        _clean_run(repo, today, ver="0.3.0")          # the minor step; see above
        _amend_trailer(repo, "Docs-Unchanged: docs/design.md -- THIS run's reason\n")

    # THE ACCEPTED-RELEASE CONTROL, which is the arm this project proved a
    # tightening needs (fable /683): the ordinary shape of every run in
    # v0.1.10..main -- a feature commit touching a source path, and the reason
    # on the BUMP, which touched only VERSION and CHANGELOG.md. A rule that
    # refuses this refuses the history, and two did before this one.
    @case(None, "the convention itself: a feature commit, the reason on the bump")
    def the_conventional_run(repo):
        _mk(repo, "src/two.rs", "// a change whose doc does not move\n")
        _clean_run(repo, today)
        _amend_trailer(repo, "Docs-Unchanged: docs/design.md -- the edit is a comment\n")

    battery_failures, trailer_checks = _trailer_battery()
    docs_failures, docs_checks = _docs_verdict_battery()
    worktree_failures, worktree_checks = _worktree_battery()
    date_failures, date_checks = _changelog_date_battery()
    stream_failures, stream_checks = _stream_battery()
    budget_failures, budget_checks = _budget_battery()
    base_failures, base_checks = _base_battery()
    successor_failures, successor_checks = _successor_battery()
    failures = 0
    ran = 0
    for arm, label, build in cases:
        with tempfile.TemporaryDirectory() as raw:
            tmp = Path(raw)
            repo = _world(tmp, today)
            git(repo, "checkout", "-q", "-b", "run")
            build(repo)
            try:
                got = evaluate(repo, "main", "HEAD", today=today)
            except CannotRun as exc:
                print(f"  FAIL {label}: the gate could not run: {exc}")
                failures += 1
                ran += 1
                continue
            ran += 1
            ids = [found[0] for found in got]
            if arm is None:
                if ids:
                    print(f"  FAIL {label}: a run that must pass was refused: {ids}")
                    failures += 1
                else:
                    print(f"  ok   {label} passes")
                continue
            if ids == [arm]:
                print(f"  ok   {label} fires ALONE")
            elif arm in ids:
                print(f"  FAIL {label}: fired with others -- {ids}. A fixture must trip its own arm and no other")
                failures += 1
            else:
                print(f"  FAIL {label}: did not fire. got {ids or '[]'}")
                failures += 1

    covered = {arm for arm, _, _ in cases if arm}
    unmeasured = [arm for arm in ARMS if arm not in covered]
    print(f"\n  arms: {len(ARMS)}  measured here: {len(covered)}  UNMEASURED: {unmeasured}")
    print("  UNMEASURED is not covered: docs-stale needs a Go toolchain AND a tree")
    print("  holding the module, which a synthetic fixture repo is not, so it is")
    print("  driven by the fixture branch. _docs_check reports UNMEASURED, not pass.")
    # THE SIZE ASSERTIONS, BEFORE THE SUMMARY, so a wrong count cannot be
    # reported as a clean run. Each direction gets its own sentence: a count
    # below the expectation means a case stopped running, above it means one was
    # added without updating the declaration that makes the number load-bearing.
    size_failures = 0
    for label, got, want in (("case", ran, EXPECT_CASES),
                             ("trailer check", trailer_checks, EXPECT_TRAILER_CHECKS),
                             ("docs-verdict check", docs_checks,
                              EXPECT_DOCS_VERDICT_CHECKS),
                             ("worktree check", worktree_checks,
                              EXPECT_WORKTREE_CHECKS),
                             ("changelog-date check", date_checks,
                              EXPECT_CHANGELOG_DATE_CHECKS),
                             ("stream check", stream_checks,
                              EXPECT_STREAM_CHECKS),
                             ("budget check", budget_checks,
                              EXPECT_BUDGET_CHECKS),
                             ("successor check", successor_checks,
                              EXPECT_SUCCESSOR_CHECKS)):
        if got == want:
            continue
        how = "FEWER than" if got < want else "MORE than"
        print(f"\n  FAIL {got} {label}(s) ran, {how} the declared "
              f"{want}. "
              + ("A case that stops running is invisible in a self-consistent "
                 "count, so the number is declared and asserted."
                 if got < want else
                 "Raise the declared count in the same change that adds the "
                 "case, or the number stops describing anything."))
        size_failures += 1

    # BOTH TALLIES ON ONE LINE AND KEPT SEPARATE. Folding battery failures into
    # the case counter made a failed shape check report "13 of 14 cases ok" when
    # all 14 cases passed -- a count that says something untrue, which is the
    # defect this whole round is about.
    total = (failures + battery_failures + docs_failures + worktree_failures
             + date_failures + stream_failures + budget_failures
             + base_failures + successor_failures + size_failures)
    print(f"\n  {ran - failures} of {ran} cases ok, "
          f"{trailer_checks - battery_failures} of {trailer_checks} trailer "
          f"checks ok, {docs_checks - docs_failures} of {docs_checks} "
          f"docs-verdict checks ok, "
          f"{worktree_checks - worktree_failures} of {worktree_checks} "
          f"worktree checks ok, "
          f"{date_checks - date_failures} of {date_checks} "
          f"changelog-date checks ok, "
          f"{stream_checks - stream_failures} of {stream_checks} "
          f"stream checks ok, "
          f"{budget_checks - budget_failures} of {budget_checks} "
          f"budget checks ok, "
          f"{base_checks - base_failures} of {base_checks} "
          f"base checks ok, "
          f"{successor_checks - successor_failures} of {successor_checks} "
          f"successor checks ok, {total} failed")
    return RC_FINDINGS if total else RC_CLEAN


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--repo", default=".", help="the checkout to gate")
    parser.add_argument("--base", default="origin/main", help="the ref to land on")
    parser.add_argument("--head", default="HEAD", help="the run's head")
    parser.add_argument("--today", default=None, help="override the date (tests)")
    parser.add_argument("--self-test", action="store_true")
    parser.add_argument(
        "--expect",
        default=None,
        help="exactly this arm must fire, and no other; for a fixture branch",
    )
    parser.add_argument(
        "--ids-to",
        default=None,
        metavar="PATH",
        help="write the finding ids, one per line, sorted and unique. ROOK r0.3/9: "
        "a second oracle that parses this tool's HUMAN log shares a corpus with "
        "it, and their display gate poisoned its own corpus exactly that way. "
        "The file boundary is the fix, not more parsing.",
    )
    args = parser.parse_args(argv)

    if args.self_test:
        return self_test()

    try:
        # BEFORE THE MEASUREMENT, so a base the gate cannot vouch for never
        # reaches an arm. The note is PRINTED on every run, not only on a
        # refusal: a reading whose base is named is one a reader can re-derive,
        # and "which build did you gate" is the question I have had to withdraw
        # figures over.
        base, base_note = resolve_base(Path(args.repo), args.base)
        print(f"release-gate: {base_note}")
        found = evaluate(Path(args.repo), base, args.head, today=args.today)
    except CannotRun as exc:
        print(f"release-gate: CANNOT RUN -- {exc}", file=sys.stderr)
        print(
            "release-gate: this is NOT a pass and NOT a refusal; the gate reached "
            "no verdict",
            file=sys.stderr,
        )
        return RC_CANNOT_RUN

    if args.ids_to:
        try:
            with open(args.ids_to, "w", encoding="utf-8") as fh:
                for arm in sorted({arm for arm, _ in found}):
                    fh.write(arm + "\n")
        except OSError as exc:
            print(f"release-gate: could not write {args.ids_to}: {exc}", file=sys.stderr)
            return RC_CANNOT_RUN

    for arm, detail in found:
        print(f"REFUSED [{arm}] {detail}")

    if args.expect is not None:
        if args.expect not in ARMS:
            print(f"release-gate: --expect {args.expect!r} is not an arm", file=sys.stderr)
            return RC_CANNOT_RUN
        ids = [arm for arm, _ in found]
        if ids == [args.expect]:
            print(f"PROOF the gate refused [{args.expect}] and nothing else")
            return RC_CLEAN
        print(
            f"EXPECTED exactly [{args.expect}] and got {ids or '[]'}: a fixture "
            f"branch must trip its own arm and no other",
            file=sys.stderr,
        )
        return RC_FINDINGS

    if not found:
        print("PROOF the release gate found nothing: every arm ran and none refused")
        return RC_CLEAN
    print(f"\n{len(found)} finding(s): {', '.join(arm for arm, _ in found)}")
    return RC_FINDINGS


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
