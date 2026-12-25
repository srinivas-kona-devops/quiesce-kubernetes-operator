# Quiesce Governance

This document describes how the Quiesce project is governed. It is written to
be compatible with the [CNCF project governance requirements](https://github.com/cncf/foundation/blob/main/policies-guidance/governance.md)
and will be updated if Quiesce is accepted into the CNCF Sandbox.

## Scope

Quiesce is an independent open source project. It is not affiliated with or
endorsed by the Cloud Native Computing Foundation. The project's goal is to
provide a vendor-neutral, declarative way to perform planned Kubernetes node
maintenance.

## Principles

- **Safety before speed.** A change that can remove cluster capacity must be
  bounded, observable, and reversible.
- **Small, composable scope.** Quiesce prepares and holds a node. It does not
  patch, reboot, or upgrade the operating system; it integrates with systems
  that do.
- **Open, lazy consensus.** Decisions are made in public. Silence is consent
  for routine changes; contested changes need an explicit decision.
- **Vendor neutrality.** No feature depends on a single cloud, distribution, or
  commercial product. Integrations are optional adapters.

## Roles

| Role | Responsibilities | How to become one |
| --- | --- | --- |
| Contributor | Reports issues, writes docs, submits pull requests. | Open a pull request or discussion. |
| Reviewer | Reviews pull requests in an area of expertise. | Nominated by a maintainer after sustained, high-quality review. |
| Approver | Approves pull requests in an area; counts toward the two-approval rule for sensitive changes. | Nominated by a maintainer after sustained contributions and reviews. |
| Maintainer | Sets direction, merges code, manages releases, handles security reports, represents the project. | Nominated by an existing maintainer and approved by lazy consensus of maintainers (see below). |
| Emeritus | Former maintainer recognized for past service. | Automatically granted on stepping down in good standing. |

The current maintainers and their areas are listed in
[MAINTAINERS.md](MAINTAINERS.md). Areas are advisory; maintainers may review
outside their area.

## Decisions

### Routine changes

Pull requests are decided by lazy consensus of the maintainers:

1. A pull request is open for at least 48 hours for non-trivial changes and
   receives the required approvals.
2. If no maintainer objects with a concrete technical concern, it is merged.
3. An objection must include a reason and a proposed alternative. The
   objection is resolved by discussion or, if needed, a vote.

### Contested changes and design proposals

Changes to the API, the run state machine, security posture, or project
direction require a written proposal in `docs/proposals/`. The proposal is open
for at least seven days. Maintainers then seek consensus; if consensus is not
reached, a simple majority of maintainers decides, with the project lead's vote
breaking ties. A minimum of two maintainers must vote.

### Maintainer changes

- A contributor may be nominated as a maintainer by any maintainer. The
  nomination includes a summary of contributions and the areas the person will
  own.
- The nomination is approved if at least two-thirds of current maintainers
  vote yes and no maintainer blocks for a security or conduct reason.
- A maintainer is removed after three months of inactivity, upon their own
  request, or for a Code of Conduct violation. Removal for inactivity requires
  a private check-in first. Removal for cause follows the Code of Conduct
  process.

Maintainers are expected to recuse themselves from decisions in which they have
a financial or employment conflict.

## Releases

- The project uses [Semantic Versioning](https://semver.org/). Before `v1.0`,
  minor releases may contain breaking API changes; they are called out in
  `CHANGELOG.md` and include a migration note.
- Release candidates are cut from `main` after CI passes. A release is tagged
  `vX.Y.Z` and published with signed checksums and a multi-arch image.
- Security fixes are released as patch versions for the latest minor release.
- Release notes are generated from pull requests and edited by the release
  manager. Every release names the release manager and lists breaking changes,
  deprecations, and upgrade steps.

## Security

Security reports are handled privately under [SECURITY.md](SECURITY.md). The
maintainers act as the security response team until a separate team is
chartered. A security fix may be merged and released before public disclosure;
the normal review rules still apply, with reviewers chosen from maintainers
who are not the reporter.

## Code of Conduct

All participants follow the [CNCF Community Code of Conduct](CODE_OF_CONDUCT.md).
Incidents are handled by the maintainers, with escalation to the CNCF Code of
Conduct Committee when appropriate.

## Meetings and communication

- Asynchronous decisions happen in GitHub issues, pull requests, and
  Discussions.
- Community calls are announced at least one week in advance in
  [GitHub Discussions](https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/discussions).
  Notes and recordings are published in the repository.
- Maintainers hold a private channel only for security reports and Code of
  Conduct incidents. All technical decisions are made in public.

## Relationship to the CNCF

If Quiesce is accepted as a CNCF Sandbox project, the project will:

- adopt the CNCF Code of Conduct and IP policy;
- transfer trademark and domain assets as required;
- follow CNCF project reporting and annual review processes;
- keep technical governance independent of any single vendor; and
- publish a public roadmap and adopter list.

Until then, the maintainers operate this governance independently and welcome
CNCF community feedback.
