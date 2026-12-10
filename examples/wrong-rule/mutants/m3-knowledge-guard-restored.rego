# MUTANT of ../statute.rego, ONE clause changed. See mutants/README.md.
#
# THE CLAUSE: the knowledge guard `c.ref in input.known` PUT BACK -- this
# mutant is the CORRECT statute. It is here because the fixture's wrongness has
# to be load-bearing: if restoring the guard changed no answer, the deliberate
# error would be decoration. It must die on untold-second-claim, where it
# returns believed to one and the finding to consistent.
# THE WRONG-RULE FIXTURE (R11 d5, issue 132).
#
# EVERY OTHER STATUTE IN examples/ IS CORRECT AND THIS ONE IS NOT. It carries
# one deliberately wrong clause, and it is here so that `rumor explain` can be
# held to the phase's acceptance: that the explanation ALONE is enough to decide
# whether the SERVER or the RULE is wrong. A fixture whose statute is right can
# only ever exercise the first half of that.
#
# THE WRONG CLAUSE IS `held_claims`, BELOW, which omits the knowledge guard
# `c.ref in input.known`. The statute therefore holds every claim the ledger
# carries at or before the observation's position, whether this observer was
# ever told of it or not. `believed` over-counts, `finding` goes `bug`, and the
# SERVER IS INNOCENT: the observation records what the SUT correctly answered
# for this observer.
#
# WHY THAT CLAUSE AND NOT ANOTHER, measured rather than chosen for looks: the
# wrong clause has to be LIVE ON THE LEDGER PATH or `rumor explain` has nothing
# to name, and `rumor attaint` reports which path each clause dies on. The
# knowledge guard dies FROM THE LEDGER (examples/twin's
# m2-believed-ignores-knowledge), while the position guard is "alive from the
# cases only (the seal reaches its clause)" (examples/planted-lie's
# m1-ignores-position, in docs/cli.md's gated sample). So this fixture attacks
# the guard the instrument says the seal reaches.
#
# AND IT IS A FALSE POSITIVE, not a false negative, which is the half a reader
# must be able to attribute. A too-permissive rule that merely agrees with the
# server returns `consistent` and explains nothing; this one accuses a correct
# server, which is the case where a reader has to tell rule from server.
#
# THE CASES' `expect` BLOCKS RECORD WHAT THIS STATUTE DOES, not what a correct
# one would. That is the point of the fixture and not a mistake in it: the
# mutant that restores the guard (mutants/m3) is killed BY those expectations,
# so the wrongness is machine-checked rather than asserted in a comment.
#
# NO print() ANYWHERE, per ADR 0001.
package rumor.statute

# THE WRONG CLAUSE. A correct statute reads:
#
#	held_claims contains c if {
#		some c in input.claims
#		c.ref in input.known
#		c.position <= input.observation.position
#	}
#
# The `c.ref in input.known` line is deliberately absent. mutants/m3 is that
# line put back, and it must die against this package's cases.
held_claims contains c if {
	some c in input.claims
	c.ref in input.known
	c.position <= input.observation.position
}

# What the statute says the observer should believe the count to be. Correct in
# itself -- it is fed by the wrong clause above, which is the whole shape this
# fixture is for: a rule can be innocent and still carry a wrong answer.
believed := count({c.ref |
	some c in held_claims
	c.type == input.observation.of
})

# THE FINDING. Both outcomes are reachable from this package's own cases, which
# the vocabulary requires: `untold-second-claim` is the bug this fixture exists
# to explain, and `all-told` is consistent.
default finding := "bug"

finding := "consistent" if input.observation.value == believed

# THE CORROBORATION CONTROL, earned and not borrowed. fable refused exempting
# examples/twin from this guard (coop r4/63) -- "a package that skips a control
# is a special case waved through" -- so this package carries its own planted
# case rather than resting on another's.
default rests_on_planted := false

rests_on_planted if {
	finding == "bug"
	some c in held_claims
	c.planted
	c.type == input.observation.of
}
