# examples/toy-http

The toy (examples/toy) bound through `rumor drive http` instead of its own
adapter (R13 d1, rumor#176). The system, the statute, the cases, the ledger, the
mutants and seeds.lock are the toy's, byte for byte -- tests/run's
TestToyHTTPIsTheToyByteForByteButForItsBinding asserts it, and fires on one
changed byte -- and only three files differ:

- **bindings.toml** carries an `[http]` table and an `http` form on each api
  action and each api or direct observation: the toy adapter's own routes,
  written as declarations (docs/contract.md, "The http forms").
- **platform.toml** names `["rumor", "drive", "http"]` as the adapter.
- **this README.**

R13's done-when is read against the pair: every named api-only row of
seeds.lock finds the same set through this project as through examples/toy
(TestTheNamedSeedsFindTheSameThroughTheHTTPDriver), 66/settling finding nothing
on both. The phase's plant -- an empty attendee list dropped from
list_attendees' 200 answer -- is caught here, by the declared shape
`"body.attendees" = "array"`, and missed by the toy's own adapter path, under
the `shaping` profile (TestR13sPlantIsCaughtByShapeAndMissedByTheAdapterPath).

WHAT IT CANNOT DO: the browser stage. A browser observation's page and element
come from an adapter's describe, and this driver describes none, so toy-http
runs api-stage profiles only.
