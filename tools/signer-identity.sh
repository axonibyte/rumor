#!/bin/sh
# The identity a release signature should be verified under, read from the key that
# will sign it.
#
# WHY THIS IS A FILE AND NOT ONE LINE OF YAML, the same reason verify-tag-verdict.sh
# and govulncheck-verdict.sh exist: the value lived inline in tag-pipeline.yml, as
#
#     IDENTITY=anvil@forge-01.corp.axonibyte.com
#
# which was true for as long as exactly one jail on one host held the release key, and
# silently false the moment it did not. CI now runs on a fleet of pots in OKC and each
# image carries its OWN machine key, generated in the image by act_runner and never
# copied off it (coop main/1378-1380). Measured in ci-runner 1.4 before this tool
# existed: a signature that image had just made verifies under its own identity --
#
#     Good "file" signature for anvil@okc-ci.corp.axonibyte.com with ED25519 key
#     SHA256:c8o/zh7Cq3V9MWwlGmAoPwihslXtLDCi9KKhXYnzIcU
#
# -- and under the hardcoded forge-01 identity answers "Could not verify signature",
# exit 255. A constant in the workflow turned every correctly provisioned runner but
# one into a refusal, and a workflow step is only exercised by pushing a tag, so the
# value goes somewhere a battery can reach it.
#
# WHAT IT DOES NOT WEAKEN, since reading a name out of a file the signer controls
# invites the question: verification still requires the (identity, key) pair to be in
# the committed principal list. An attacker who swaps both the key and the comment it
# carries still has to get that pair into allowed_signers, which ships inside the
# image. The identity is a LOOKUP KEY into the trust store, never the trust itself.
#
# EXIT CODES, because "non-zero" is not an answer:
#   0  the identity is on stdout
#   1  PROVISIONING: the public half is missing, empty, or carries no identity.
#      Not a verdict on the tag, and not a pass either.
#   2  usage
set -u

usage() {
    echo "usage: signer-identity.sh <path-to-key.pub>" >&2
    echo "       signer-identity.sh --self-test" >&2
}

# identity <pubkeyfile> -- prints "CLAUSE <id>" then either the identity or a human
# line; returns 0 on an identity, 1 on a provisioning gap.
identity() {
    pub=$1
    if [ ! -f "$pub" ]; then
        echo "CLAUSE no-pubkey"
        echo "the release key's public half $pub does not exist, so this run cannot name the identity to verify its own signature under. PROVISIONING finding, publishing nothing."
        return 1
    fi
    if [ ! -r "$pub" ]; then
        echo "CLAUSE unreadable-pubkey"
        echo "$pub exists and is not readable by this runner's user. PROVISIONING finding, publishing nothing."
        return 1
    fi
    if [ ! -s "$pub" ]; then
        echo "CLAUSE empty-pubkey"
        echo "$pub is empty. PROVISIONING finding, publishing nothing."
        return 1
    fi
    # An OpenSSH public key is "type base64 [comment]". The comment is the identity,
    # and a key written without one has two fields, not three -- which is a store that
    # cannot be looked up rather than an identity of "AAAAC3Nza...".
    # tr -d '\r' because a store edited on Windows, or a key file that travelled
    # through one, carries CR into the comment -- and a principal with a stray CR looks
    # exactly like a malformed identity while being a correct one.
    set -- $(head -n 1 "$pub" | tr -d '\r')
    if [ $# -lt 3 ]; then
        echo "CLAUSE no-comment"
        echo "$pub carries no comment, so it names no identity: a release key must be generated with -C <identity>. PROVISIONING finding, publishing nothing."
        return 1
    fi
    shift 2
    id=$*
    case $id in
        *[!-A-Za-z0-9._@+]*|'')
            echo "CLAUSE odd-identity"
            echo "the comment in $pub is '$id', which is not usable as an allowed-signers principal. PROVISIONING finding, publishing nothing."
            return 1 ;;
        *@*) ;;
        *)
            echo "CLAUSE not-an-identity"
            echo "the comment in $pub is '$id', which carries no @ and so is not the signer's name. PROVISIONING finding, publishing nothing."
            return 1 ;;
    esac
    echo "CLAUSE identity"
    echo "$id"
    return 0
}

self_test() {
    d=$(mktemp -d /tmp/signer-identity-test.XXXXXX) || return 2
    pass=0; fail=0
    # case NAME WANT-RC WANT-CLAUSE WANT-STDOUT-TAIL FILE-CONTENTS...
    t() {
        name=$1; wrc=$2; wclause=$3; wtail=$4; shift 4
        f=$d/$name.pub
        # no argument at all means the file is ABSENT; an empty argument means the file
        # exists and is zero bytes. Those are different provisioning gaps.
        if [ "$#" -eq 0 ]; then rm -f "$f"; elif [ -z "$1" ]; then : > "$f"; else printf '%s\n' "$1" > "$f"; fi
        out=$(identity "$f" 2>&1); rc=$?
        clause=$(printf '%s\n' "$out" | sed -n '1s/^CLAUSE //p')
        tail=$(printf '%s\n' "$out" | sed -n '2p')
        if [ "$rc" = "$wrc" ] && [ "$clause" = "$wclause" ] && { [ -z "$wtail" ] || [ "$tail" = "$wtail" ]; }; then
            pass=$((pass+1)); printf 'ok   %s\n' "$name"
        else
            fail=$((fail+1)); printf 'FAIL %s: rc=%s/%s clause=%s/%s tail=%s/%s\n' "$name" "$rc" "$wrc" "$clause" "$wclause" "$tail" "$wtail"
        fi
    }
    # the two real keys this project has had, and the reason this tool exists: each
    # must yield ITS OWN name, so no constant can satisfy both
    t forge01 0 identity anvil@forge-01.corp.axonibyte.com \
      'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKphPMob5P1O3SEv+jAKEqI6ExX/W7VvDr2WG1vbUjT2 anvil@forge-01.corp.axonibyte.com'
    t okc 0 identity anvil@okc-ci.corp.axonibyte.com \
      'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDvWsmj8qph7skQRqt0drXpuGMP/dEZaPpb/MQCnJwqT anvil@okc-ci.corp.axonibyte.com'
    # provisioning gaps, each named rather than collapsed into "non-zero"
    t missing 1 no-pubkey ''
    t empty 1 empty-pubkey '' ''
    t nocomment 1 no-comment '' 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDvWsmj8qph7skQRqt0drXpuGMP/dEZaPpb/MQCnJwqT'
    t hostonly 1 not-an-identity '' 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDvWsmj8qph7skQRqt0drXpuGMP/dEZaPpb/MQCnJwqT forge-01'
    t spaces 1 odd-identity '' 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDvWsmj8qph7skQRqt0drXpuGMP/dEZaPpb/MQCnJwqT anvil@okc; rm -rf /'
    # a trailing newline and CRLF must not become part of the principal
    printf 'ssh-ed25519 AAAAB anvil@crlf.example\r\n' > "$d/crlf.pub"
    out=$(identity "$d/crlf.pub"); rc=$?
    got=$(printf '%s\n' "$out" | sed -n 2p)
    if [ "$rc" -eq 0 ] && [ "$got" = "anvil@crlf.example" ]; then
        pass=$((pass+1)); echo "ok   crlf-stripped"
    else
        fail=$((fail+1)); printf 'FAIL crlf-stripped: rc=%s identity=%s\n' "$rc" "$got"
    fi
    rm -rf "$d"
    printf '%d passed, %d failed\n' "$pass" "$fail"
    [ "$fail" -eq 0 ]
}

case ${1:-} in
    --self-test) self_test; exit $? ;;
    '') usage; exit 2 ;;
    *) identity "$1"; exit $? ;;
esac
