# Roadmap

Quiesce is an alpha project. This roadmap describes direction, not a promise.
Priorities are revisited after each release and in public discussions. Items
move when someone has time to design, implement, and test them.

## Now: v0.1 (alpha)

- [x] `MaintenanceWindow` and `MaintenanceRun` CRDs.
- [x] Cron + IANA time zone scheduling with missed-window handling.
- [x] Sequential cordon, drain, hold, release state machine.
- [x] PDB-aware eviction, drain timeout, run deadline, failure policy.
- [x] Pre-cordoned node protection and a node lease annotation.
- [x] Dry runs, run history, events, conditions, and metrics.
- [x] Helm chart, Kustomize, CI, envtest, security policy, governance.

## Next: v0.2 (hardening)

- [ ] Parallel maintenance with an explicit `maxUnavailable` or per-window
  disruption budget. Sequential remains the default.
- [ ] `kubectl quiesce` plugin: `plan`, `runs`, `explain`, `resume`.
- [x] A `ValidatingAdmissionPolicy` bundle for node-count/duration caps,
  break-glass labeling of unsafe drain options, and forbidding
  `disableEviction` (`config/policy/`, enabled by default in the Helm chart).
- [ ] Schedule allowlists and a reusable policy library for multi-tenant clusters.
- [ ] Notification sinks for Slack, Microsoft Teams, and generic webhooks,
  configured with an optional `NotificationPolicy` CRD.
- [x] End-to-end tests on kind in CI (`test/e2e`), including a real PDB that
  blocks and then allows an eviction.
- [ ] Fuzz tests for schedule parsing and the run state machine.
- [ ] ARM64 and multi-arch release verification.

## Later: v0.3 (integration)

- [ ] First-class adapters for Kured sentinels, Cluster API machine rollouts,
  and OS patch pipelines, so the hold period can trigger the maintenance action
  instead of merely waiting for it.
- [ ] Maintenance approval gates: a run can wait in `PendingApproval` until a
  named approver or an external system annotates it.
- [ ] Window groups and maintenance calendars (for example "patch week", with
  per-pool ordering).
- [ ] Budget-aware scheduling across pools so two windows never drain the same
  failure domain at once.
- [ ] A read-only web view of windows and runs for on-call engineers.

## v1.0 criteria

We will call the API stable when all of these are true:

- [ ] The CRD schema has been unchanged (or converted) for at least two minor
  releases.
- [ ] At least three independent production adopters are listed in
  [ADOPTERS.md](ADOPTERS.md).
- [ ] A documented upgrade and rollback path exists for every supported
  version.
- [ ] The state machine has crash-recovery tests for every phase, including
  controller restarts during a drain.
- [ ] A third-party security review is complete, with findings resolved.
- [ ] OpenSSF Best Practices badge (passing) and a release provenance policy.
- [ ] An API deprecation policy and conversion strategy are published.
- [ ] At least two maintainers from different organizations.

## Non-goals

Quiesce will not:

- reboot, patch, or upgrade operating systems;
- provision or replace machines (use Cluster API, Karpenter, or your cloud
  provider);
- replace a workload progressive-delivery controller;
- provide a general-purpose job scheduler;
- bypass PodDisruptionBudgets silently;
- manage nodes across clusters from a single control plane (a fleet layer is
  welcome to consume the API).

## How to influence the roadmap

Open a discussion with the problem you are trying to solve, not only the
feature you want. Concrete failure stories and environments are the most
useful input. Design proposals for large items live in `docs/proposals/`.
