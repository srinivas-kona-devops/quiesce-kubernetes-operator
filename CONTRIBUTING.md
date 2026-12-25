# Contributing to Quiesce

Thank you for helping make node maintenance safer. This document explains how
to set up the project, what we expect from a change, and how decisions are made.

By participating, you agree to follow the [Code of Conduct](CODE_OF_CONDUCT.md).
All contributions are accepted under the [Apache License 2.0](LICENSE).

## Ways to contribute

- Report a bug or a documentation error.
- Request or design a feature in [GitHub Discussions](https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/discussions).
- Improve tests, especially failure and crash-recovery cases.
- Add an adopter story or a runbook for your environment.
- Review pull requests. Review is a contribution and is credited in release
  notes.

Good first issues carry the `good first issue` label. Issues tagged
`help wanted` are ready for an external contributor.

## Development environment

Prerequisites:

- Go 1.27 or newer
- Docker (for container builds)
- `kubectl` and a disposable cluster (kind, minikube, or similar) for
  end-to-end checks
- Helm 3.14+ (optional, for chart changes)

No global tool installation is required: code generators, Kustomize, and
`setup-envtest` are pinned as Go tool dependencies in `go.mod`.

```bash
git clone https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator.git
cd quiesce-kubernetes-operator
make help
```

Useful targets:

| Target | Purpose |
| --- | --- |
| `make build` | Build `bin/manager` with version metadata. |
| `make test` | Run `go vet` and unit tests with the race detector. |
| `make test-integration` | Run envtest against a real API server and the CRDs. |
| `make manifests` | Regenerate DeepCopy, CRDs, RBAC, and Helm CRDs. |
| `make fmt` / `make fmt-check` | Format or verify formatting. |
| `make lint` | Run golangci-lint (see `.golangci.yml`). |
| `make deploy IMG=...` | Install CRDs and the controller into the current cluster. |
| `make helm-lint` | Lint the chart. |

`make test-integration` downloads Kubernetes API server binaries on first use.
Set `KUBEBUILDER_ASSETS` yourself if you are offline or want to reuse a cached
download.

## Making a change

1. Open or find an issue that describes the problem. Small fixes can go
   straight to a pull request.
2. Fork the repository and create a topic branch.
3. Add tests. Bug fixes need a regression test; new behavior needs unit tests
   and, if it touches the API or admission, an envtest case.
4. Run `make fmt-check vet test` and, when relevant, `make test-integration`
   and `make manifests`.
5. Keep generated files in the same commit as the source change. CI fails if
   `make manifests` produces a diff.
6. Sign off your commits with the [Developer Certificate of Origin](https://developercertificate.org/):

   ```bash
   git commit -s -m "controller: release nodes when the window closes"
   ```

   The sign-off certifies that you wrote the change or have the right to
   submit it. Pseudonymous contributions are welcome as long as the sign-off
   is valid.

7. Open a pull request using the template. Describe the user-visible effect,
   the failure modes you considered, and how you tested it.

## Pull request review

- One maintainer approval is required for documentation, tests, and small
  fixes.
- Two approvals are required for API changes, state-machine changes, RBAC
  changes, and anything that can remove capacity from a cluster.
- Reviewers look for: safe defaults, bounded operations, idempotency,
  crash safety, observability, and tests that fail without the change.
- A maintainer merges with squash-and-merge. The pull request title becomes
  the commit subject; use a conventional prefix (`api:`, `controller:`,
  `docs:`, `chart:`, `ci:`, `test:`).

Open a pull request for maintainer changes as well as external contributions.
Ask someone other than the author to review the final diff. Record the review
using GitHub’s **Review changes** control. If a later commit changes behavior,
ask the reviewer to check the new diff before merging. Automated checks
supplement human approval.

We aim to triage new issues within five business days. If a pull request goes
stale, a maintainer may close it with a note; you are welcome to reopen it when
you have time.

## Changing the API

The CRDs are the project's public interface. API changes need extra care:

- Read [`docs/design.md`](docs/design.md) and the
  [Kubernetes API conventions](https://github.com/kubernetes/community/blob/master/contributors/devel/sig-architecture/api-conventions.md).
- Prefer additive changes. Removing or renaming a field requires a conversion
  strategy and a deprecation period.
- Add kubebuilder validation, defaults, and CEL rules for every invariant that
  can be checked at admission time. Never rely only on controller validation
  for a destructive operation.
- Add print columns for fields an operator needs during an incident.
- Update [`docs/api.md`](docs/api.md) in the same pull request.
- Add envtest coverage for defaults and rejection cases.

Substantial changes (new resources, parallel maintenance, approval workflows)
start as a design proposal in `docs/proposals/`. Copy the structure of an
existing design document, open a pull request, and discuss it before writing
the implementation.

## Testing guidance

- Unit tests use controller-runtime's fake client and `k8s.io/utils/clock/testing`.
  Advance fake time with `Step`, not `Advance`, so timers fire predictably.
- The fake drainer records calls; assert that failure paths release only the
  nodes Quiesce cordoned.
- Integration tests exercise the real CRD schemas, defaults, and CEL rules
  with envtest. They are built with the `integration` tag so `go test ./...`
  stays fast.
- Any test that could uncordon a node must assert the pre-cordoned-node rule:
  Quiesce drains it but never uncordons it.
- Avoid sleeps and wall-clock assertions. Inject a clock or poll with a
  short timeout.

## Documentation

- User-facing behavior belongs in `README.md`, `docs/operations.md`, or
  `docs/api.md`. Internal rationale belongs in `docs/design.md`.
- Use short sentences, active voice, and concrete commands.
- Every command in a document should be copy-pasteable.
- Add a note to `CHANGELOG.md` under `Unreleased` for user-visible changes.

## Security

Do not open a public issue for a vulnerability. Follow
[SECURITY.md](SECURITY.md). Security fixes are backported to the latest minor
release.

## Community

- [GitHub Discussions](https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/discussions) for
  questions, design ideas, and show-and-tell.
- [GitHub Issues](https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/issues) for bugs and
  actionable work.
- [Governance](GOVERNANCE.md) explains how maintainers are chosen and how
  decisions are made.
