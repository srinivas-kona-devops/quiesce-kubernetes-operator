## What this changes

<!-- A short description of the user-visible effect. -->

## Why

<!-- The problem, incident, or gap this addresses. Link the issue. -->

Fixes #

## Safety review

<!-- Required for controller, drain, API, or RBAC changes. -->

- [ ] Nodes are processed sequentially unless the change explicitly adds a
      disruption budget.
- [ ] Every disruptive action is preceded by a persisted intent.
- [ ] Failure, timeout, and controller restart paths are handled.
- [ ] Nodes that were cordoned before the run are never automatically
      uncordoned.
- [ ] PodDisruptionBudgets are still honored by default.
- [ ] New fields have defaults, validation/CEL, print columns where useful,
      and docs.

## Testing

<!-- Check what you ran and describe anything manual. -->

- [ ] `make fmt-check`
- [ ] `make vet`
- [ ] `make test`
- [ ] `make test-integration` (API/controller changes)
- [ ] `make manifests` (no unexpected diff)
- [ ] `make helm-lint` (chart changes)
- [ ] Manual cluster test (describe the cluster and result)

## Documentation

- [ ] `CHANGELOG.md` updated under `Unreleased` for user-visible changes.
- [ ] `docs/api.md` updated for API changes.
- [ ] `docs/operations.md` updated for new failure modes or procedures.

## Notes for reviewers

<!-- Trade-offs, alternatives rejected, follow-up work. -->
