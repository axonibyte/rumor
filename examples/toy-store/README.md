# examples/toy-store

The toy (examples/toy) with its one store-attributed observation,
`store_event_count`, read from the toy's own store instead of asked of its
adapter (R13 d2). The system, the statute, the cases, the ledger, the mutants
and seeds.lock are the toy's, byte for byte -- tests/run's
TestToyStoreIsTheToyByteForByteButForItsStore asserts it, beside the same arm
for examples/toy-http, and fires on one changed byte -- and only three files
differ:

- **bindings.toml** gives `store_event_count` an `[observation.query]`: the
  statement the engine runs against the store, with `{event}` bound as a
  parameter (docs/contract.md, the `[[observation.query]].sql` row).
- **platform.toml** declares `[store]` (sqlite, its file named by the
  `TOY_STORE` variable) and whitelists `TOY_STORE` for the adapter, so the toy
  the adapter starts keeps its store mirror.
- **this README.**

THE STORE IS THE TOY'S OWN MIRROR. Given `TOY_STORE`, cmd/toy keeps a sqlite
copy of its events and their attendees, rewritten from the world it has loaded
at start and after every save (cmd/toy/mirror.go). The JSON state file stays
the whole world, so rollback is unchanged, and a restore rebuilds the mirror
because toyrestart restarts the toy with the engine's environment.

TO RUN IT, set `TOY_STORE` to a writable path for the sqlite file; the engine
reads the store from that variable and the toy writes it. Without it,
`rumor run` refuses by name rather than reading no store.
