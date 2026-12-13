# Mutants for the wrong-rule statute

Each file is `../statute.rego` with ONE clause changed, and the harness
requires each to make at least one case in `../cases/` disagree. A file
identical to the statute is refused naming the cut.

## This package's mutants are not quite like the others'

Every other `examples/*/mutants/` directory weakens a CORRECT statute. This
statute is deliberately wrong in one clause (R11 d5, issue 132), so the
directory holds two kinds:

- `m1-finding-always-consistent` and `m2-control-always` weaken clauses that
  are correct here, exactly as elsewhere.
- `m3-knowledge-guard-restored` **repairs** the planted error instead of
  weakening anything. It is the correct statute, and it is here because a
  deliberate error has to be load-bearing to be worth anything: if putting the
  knowledge guard back changed no answer on any case, the fixture would be
  decoration and `rumor explain` would have nothing real to attribute. It dies
  on `untold-second-claim`, which is the case where the missing guard makes the
  statute accuse a correct server.

So the clause the fixture is ABOUT is covered by a mutant like any other, and
the coverage reported for `believed` is the repair's, not a weakening's.

## Rule coverage

`rules.json` names three rules and `rumor attaint` refuses a rule no mutant
moves on either path:

| rule | moved by |
|---|---|
| `believed` | `m3-knowledge-guard-restored` |
| `finding` | `m1-finding-always-consistent`, `m3-knowledge-guard-restored` |
| `rests_on_planted` | `m2-control-always` |
