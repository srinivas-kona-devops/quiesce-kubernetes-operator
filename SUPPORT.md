# Support

Quiesce is an alpha project maintained by volunteers. There is no commercial
support offering at this time.

## Where to get help

| Need | Where |
| --- | --- |
| How do I...? / design questions | [GitHub Discussions](https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/discussions) |
| Bug report | [GitHub Issues](https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/issues/new/choose) |
| Feature request | [GitHub Issues](https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/issues/new/choose) |
| Documentation error | Open a pull request or an issue with the `docs` label |
| Security vulnerability | [SECURITY.md](SECURITY.md) — never a public issue |
| Code of Conduct incident | [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) |

Before asking, check:

- [`README.md`](README.md) for the quick start and safety model.
- [`docs/operations.md`](docs/operations.md) for troubleshooting and runbooks.
- [`docs/faq.md`](docs/faq.md) for common design questions.
- Existing issues and discussions.

## What to include in a bug report

- Quiesce version (`manager --version` or the image tag).
- Kubernetes version and distribution (`kubectl version`).
- The `MaintenanceWindow` and `MaintenanceRun` YAML, with sensitive values
  removed.
- `kubectl describe` output for the run and the affected nodes.
- Relevant controller logs (`kubectl -n quiesce-system logs deploy/quiesce`)
  and events.
- Whether the node was already cordoned before the run.

## Response expectations

We aim to triage issues within five business days. This is a best-effort
community project; response times may be longer during holidays. Security
reports follow the timelines in [SECURITY.md](SECURITY.md).

## Commercial support

If you need a supported distribution, contact a vendor that offers Kubernetes
platform support. Quiesce is designed to be embedded in a platform; the
maintainers do not endorse any specific vendor.
