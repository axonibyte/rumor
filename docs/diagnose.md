# Diagnose

> Stub from R0.1. The headings below are the ones this document owes; the
> content arrives with the phase that owns the subject. `docs/coverage.toml`
> names this file, and `rumor docs --check` fails if a source path it should
> describe is not mapped.


## Reading a visual diagnosis report

Not yet written.

## The reproduction check

Not yet written.

## Redaction

**What a report must never show is declared by the project, once, in its
bindings.** `bindings.toml`'s `[redaction]` table carries `sensitive`, an array
of CSS selectors naming the page elements whose contents are sensitive -- a card
number, a secret the toy plants, anything a screenshot or a DOM snapshot of the
page must mask (`docs/contract.md`, Bindings schema and its Revisions, R12 d7a).
Password fields are masked by their type without being named; the table is for
what a type cannot say. It is declared for the project and not per action
because what is sensitive is a property of the pages, not of one action that
reaches them.

```toml
[redaction]
sensitive = ["#card-number", ".ssn", "[data-secret]"]
```

**The shape is refused at the parse, by name and at the key's own path:** a
scalar where the array was wanted, a non-string element at its index, an empty
or whitespace-only selector (it matches nothing and masks nothing, so the
project meant something else). The carried selector is the trimmed one, so
no question about a driver's handling of edge whitespace ever reaches the
capture. A selector declared twice is not a fault: a
selector is not a lookup key, and masking twice is masking once. A bare
`[redaction]` declares nothing to mask and is not a fault. The empty-selector
refusal is deliberately not mirrored on `[deadline].instants`, where an empty
name is only inert; a mask that masks nothing is a hole in a report, and one
test holds both sides of that difference so neither can be harmonized away. `rumor validate`
refuses a malformed table as it refuses any malformed bindings and validates a
well-formed one with every arm accounted; no arm judges whether a selector
MATCHES anything, because that is a fact about a live page.

**What this section does not yet say, by design:** how the mask is applied.
The capture that reads these selectors is d1's (capture per UI action, with
masking), which lands after the field so that it masks real declarations
rather than one that does not exist. Two things are already fixed for it: a
declared selector is masked in BOTH the screenshot and the DOM snapshot of
every frame, and the token check `internal/browser.Capture` applies today
stands whatever this table says -- a declaration here can only narrow what a
report shows, never widen it. The fixture that proves a planted secret
reaches no report artifact is d7b's, in `attaint`.
