# CNCF Sandbox application (draft)

> **DRAFT — not submitted.** This document is a public working draft prepared
> by the Quiesce maintainers. It is not an application filed with the CNCF, it
> has no TOC sponsor, and Quiesce is not a CNCF project. Names, dates, and
> sponsor fields are intentionally left open until the project has met the
> prerequisites below. Feedback is welcome in
> [GitHub Discussions](https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/discussions).

## Before applying

The maintainers will submit an application only when these are true:

- [ ] The API has been exercised by at least three independent users in
      non-production or production environments.
- [ ] At least two maintainers from different organizations.
- [ ] One release with signed checksums and a documented upgrade path.
- [ ] A security self-assessment and a published threat model
      ([SECURITY.md](../SECURITY.md) is the start).
- [ ] OpenSSF Best Practices badge at "passing" or better.
- [ ] A TOC sponsor has agreed to champion the application.
- [ ] The name and trademark search is complete.

## Application answers

### Project name

Quiesce (pronounced *kwē-ES*).

### Short description

Declarative, PodDisruptionBudget-aware maintenance windows for Kubernetes
nodes. Quiesce schedules a bounded run that cordons, drains, holds, and
releases nodes one at a time, with an auditable status record.

### Problem statement

> **Kubernetes has safe primitives for node maintenance (`cordon`, `drain`,
> `Eviction API`, `PodDisruptionBudgets`) but no declarative, durable controller
> that composes them into a scheduled, bounded, auditable operation.** Platform
> teams still maintain runbooks or CronJobs calling `kubectl drain`, where a
> forgotten `uncordon` removes capacity, `--force` destroys bare pods, a stuck
> PDB loops indefinitely or overruns the change window, a restart strands a
> cordoned node, and overlapping runs take multiple nodes out at once with no
> machine-readable audit record.
>
> Neighboring projects address adjacent needs without closing this gap:
> `kubectl drain` is imperative; Kured is a sentinel-triggered reboot daemon;
> Cluster API manages machine replacement; Argo CD/Flux apply objects but do
> not execute multi-step drains; medik8s/node-maintenance-operator manages a
> taint-based `NodeMaintenance` resource without cron windows, a hold phase, or
> run history. See [cncf-gap-analysis.md](cncf-gap-analysis.md) for the full
> landscape survey.

### Project description

Quiesce fills that gap with a small, focused API that turns the runbook into a
declarative object:

- `MaintenanceWindow` — cron + IANA time zone + duration + node selection +
  drain policy + hold period + failure policy.
- `MaintenanceRun` — one bounded execution with per-node phases, timestamps,
  conditions, and metrics. Created by a window or directly for a one-off.

The controller drains sequentially through the Eviction API, persists intent
before every disruptive action, holds each node empty for an external patch or
reboot system, enforces a deadline, and releases nodes safely. It never
uncordons a node that was already cordoned by an administrator, and it uses an
advisory node lease to prevent two runs from draining the same node.

Quiesce does **not** reboot, patch, upgrade, provision, or replace nodes. It is
the orchestration layer between GitOps and the node, designed to compose with
Kured, Cluster API, and OS update systems.

### Website

No dedicated website yet. The repository is the canonical source:
<https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator>.

### Code repository

<https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator>

### License

Apache License 2.0 ([LICENSE](../LICENSE)). All dependencies are Apache-2.0,
BSD, MIT, or compatible; a dependency license review is part of the release
checklist.

### Language

Go. Kubernetes APIs and controller-runtime are the implementation stack.

### Project maintainers

The current maintainers are listed in [MAINTAINERS.md](../MAINTAINERS.md). The
project is in a bootstrap phase; maintainer membership will be expanded from
contributors before submission, with at least two organizations represented.

- Maintainer team: `@srinivas-kona-devops`
- Security reports: GitHub private vulnerability reporting
- Conduct reports: CNCF Code of Conduct Committee and the maintainers

### Similar projects and differentiation

See [cncf-gap-analysis.md](cncf-gap-analysis.md) for the full survey and a
capability matrix. Summary:

| Project | Scope | Relationship |
| --- | --- | --- |
| Kured (CNCF Sandbox) | Reboot agent triggered by a node sentinel. | Complementary. Quiesce can hold a node while Kured reboots it. |
| Cluster API (CNCF) | Machine provisioning and replacement. | Complementary. Quiesce prepares a node; CAPI can replace it. |
| Argo Rollouts / Flagger | Workload progressive delivery. | Different layer; Quiesce handles nodes. |
| Chaos Mesh / LitmusChaos | Planned chaos experiments. | Different intent: unplanned fault injection vs planned maintenance. |
| `kubectl drain` | Imperative primitive. | Quiesce uses the same drain library and adds durable orchestration. |
| Managed node upgrade features | Provider-specific upgrade workflows. | Not portable; Quiesce is vendor-neutral. |

No CNCF project was found with the specific combination of a declarative
maintenance-window API, PDB-aware drains, a per-node hold, dry-run planning,
and per-run audit status. This is a desk analysis; the application will include
adopter evidence.

### Value to the CNCF

- Fills a scheduling/orchestration gap that is adjacent to several CNCF
  projects without duplicating them.
- Provides a neutral API that reboot, machine-lifecycle, and GitOps projects
  can consume.
- Brings a security-sensitive controller (node drain) into CNCF's public
  threat-modeling, disclosure, and supply-chain norms.
- Has a small, understandable codebase suitable for new contributors and for
  cross-project integration work.

### Project maturity

- **Stage:** alpha (`v0.1.x`).
- **API stability:** `v1alpha1`; breaking changes are possible before `v1.0`.
- **Users:** no production adopters registered yet
  ([ADOPTERS.md](../ADOPTERS.md) is intentionally honest).
- **Tests:** unit tests for scheduling and the run state machine; envtest
  coverage for CRD defaults and CEL validation; race detector in CI.
- **CI:** build, vet, unit tests, integration tests, lint, Helm/Kustomize
  render, CodeQL, govulncheck, and OpenSSF Scorecard.
- **Release:** semantic versioning, checksums, multi-arch image, changelog.
- **Documentation:** README, design, API reference, operations runbooks, FAQ,
  and a local kind walkthrough.

### Governance

[GOVERNANCE.md](../GOVERNANCE.md) defines contributor, reviewer, approver, and
maintainer roles; lazy consensus; a public design-proposal process; maintainer
nomination and removal; and release management. The project commits to adopting
CNCF governance requirements if accepted.

### Code of Conduct

The project follows the [CNCF Community Code of Conduct](../CODE_OF_CONDUCT.md)
and has a confidential reporting path.

### Security

[SECURITY.md](../SECURITY.md) documents supported versions, private reporting,
response targets, the threat model, and a hardening checklist. The controller
runs as non-root with no host access and a read-only root filesystem. A
third-party security audit is a `v1.0` criterion.

### Documentation

- [README](../README.md): overview, gap, quick start, safety model.
- [Design](design.md): architecture, state machine, invariants, crash points.
- [API reference](api.md): every field, default, condition, label, and
  finalizer.
- [Operations](operations.md): installation, monitoring, alerts, runbooks,
  upgrades, uninstall.
- [FAQ](faq.md): scope and design questions.
- [Gap analysis](cncf-gap-analysis.md): landscape survey.
- [Roadmap](../ROADMAP.md): near-term and `v1.0` criteria.

### Community

- GitHub Discussions for questions and design ideas.
- GitHub Issues for bugs and actionable work.
- No regular public call yet; one will be announced before applying.
- The project is not large enough to have a CNCF Slack channel; early
  contributors are welcome to ask for one through the CNCF process.

### Adopters

No production adopters have registered. The project is seeking design partners
in platform engineering and SRE teams that run recurring node maintenance. A
design-partner program will be published with the application.

### Release process

Releases are cut from `main` after CI passes, tagged `vX.Y.Z`, and published
with:

- source archives and multi-arch binaries with SHA-256 checksums;
- a multi-arch container image on GHCR;
- release notes generated from pull requests and edited by the release
  manager;
- a changelog entry with breaking changes and upgrade steps.

### DCO / CLA

Contributions require a Developer Certificate of Origin sign-off
(`git commit -s`). The project does not require a separate CLA. If CNCF
onboarding requires a CLA for certain assets, the maintainers will adopt it.

### Infrastructure requests

None at this stage. The project uses GitHub Actions, GHCR, and GitHub
Discussions. If accepted, it may request CNCF community infrastructure for
CI runners, a project website, or a security scan; those needs will be
documented separately.

### Trademark

The name "Quiesce" and the logo are used by the project. A trademark search and
donation plan will be completed before submission. No claim is made to the
CNCF or Kubernetes trademarks.

### TOC sponsor

Seeking a TOC sponsor. The maintainers will present the gap analysis, the
security model, and the roadmap, and will ask for a scope review against Kured
and Cluster API before requesting a vote.

### Questions for the TOC

1. Is planned maintenance orchestration considered in scope for the CNCF, or
   should it live in an existing project (Kured, Cluster API, or a SIG)?
2. What evidence of adoption would the TOC expect before Sandbox?
3. Are there overlapping projects the maintainers should approach for a joint
   design review?
4. Does the CNCF recommend a specific security self-assessment format for a
   controller with node-drain privileges?

## Maintainer checklist for submission

- [ ] Replace this draft with the official application template and current
      links.
- [ ] Add named maintainers with affiliations and GitHub handles.
- [ ] Add at least three adopters or design partners.
- [ ] Publish the security self-assessment.
- [ ] Complete the trademark search.
- [ ] Obtain a TOC sponsor.
- [ ] Announce the application in GitHub Discussions and invite review.
