# Proposal NNNN: Title

- **Status:** Proposed
- **Author(s):** Name (@handle)
- **Created:** YYYY-MM-DD
- **Supersedes:** N/A
- **Superseded by:** N/A

## Summary

One paragraph a busy maintainer can read on its own.

## Motivation

What problem does this solve? Who has it? What happens today? Include concrete
failure stories, not only hypotheticals. Link issues and discussions.

## Goals

- ...

## Non-goals

- ...

## Proposal

### API changes

Show the Go types, CRD fields, defaults, validation, and print columns. Explain
what is immutable and what can change mid-run.

### Behavior

Describe the reconciliation flow, state transitions, and concurrency. Include
what happens on:

- failure at each step;
- timeout and window expiry;
- controller restart or leader failover;
- deletion of the object;
- two runs targeting the same node.

### Observability

New metrics, events, conditions, and log fields. What will an on-call engineer
see during an incident?

### Security

New permissions, trust boundaries, or abuse cases. What can a user with
`create` on the affected resource do?

## Risks and mitigations

| Risk | Likelihood | Impact | Mitigation |
| --- | --- | --- | --- |
| ... | ... | ... | ... |

## Alternatives considered

Why not a smaller change, an existing project, or the status quo?

## Compatibility and migration

Does this break the alpha API? Is a conversion, feature gate, or deprecation
period needed? What is the upgrade and rollback procedure?

## Test plan

- Unit tests:
- Envtest / integration:
- Manual cluster tests:
- Failure injection:

## Open questions

- ...

## References

- ...
