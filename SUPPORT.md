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

### Maintainer triage

Review the [triage queue](https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/issues?q=is%3Aissue+is%3Aopen+label%3Atriage+sort%3Acreated-asc)
oldest first. For each public report or feature request, reply within the
five-business-day target. Acknowledge the problem, ask for missing context
or explain the decision. Link duplicates to the original discussion. Remove
the triage label once a maintainer has replied and recorded a next step.
A label change or automated reply alone does not count as a response.

For a monthly review, include closed issues. Use GitHub Issues search with
`is:issue created:YYYY-MM-DD..YYYY-MM-DD`, substituting the dates 12 and
2 calendar months before the review, inclusive. Check the issue content
as well as labels so unlabelled requests are included. Count genuine bug
reports and enhancement requests separately. For each group, record the
number with a human maintainer reply, the total, and links to outstanding
issues. Follow up on missed requests. If there are no eligible issues,
record “no eligible reports” and leave the percentage undefined.

## Commercial support

If you need a supported distribution, contact a vendor that offers Kubernetes
platform support. Quiesce is designed to be embedded in a platform; the
maintainers do not endorse any specific vendor.
