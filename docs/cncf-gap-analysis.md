# The CNCF landscape gap Quiesce fills

> **Status:** this is an independent analysis, not a CNCF publication. Quiesce
> is not a CNCF project and nothing here implies CNCF endorsement. Project
> statuses were checked against public project documentation in December 2026;
> correct us with a pull request if something has changed.

## The short version

The cloud native landscape has excellent **primitives** for node maintenance
(cordon, eviction, PodDisruptionBudgets) and excellent **specialized
controllers** for rebooting nodes, replacing machines, delivering workloads,
and injecting chaos. It does not have a vendor-neutral project whose job is
**planned, declarative, application-aware, auditable node maintenance
orchestration**.

That is the gap Quiesce targets. It is the layer between "GitOps applied a
maintenance policy" and "a node is safely empty for a bounded period."

## What counts as a gap?

A gap is not "no tool can drain a node." `kubectl drain` can. A gap exists when:

1. A common operational need has no declarative, cluster-native API.
2. The need is not owned by an existing project's scope, and stretching that
   project would change its architecture or trigger model.
3. The missing layer causes real incidents: forgotten uncordons, PDB fights,
   overlapping drains, maintenance that overruns a change window, and audits
   reconstructed from chat logs.
4. The need is vendor-neutral and benefits from a shared API rather than a
   provider-specific feature.

Quiesce is designed against those four tests.

## Landscape survey

### Node reboot and OS update agents

**Kured (CNCF Sandbox)** is the closest neighbor. It is a DaemonSet that
watches for a reboot sentinel (for example `/var/run/reboot-required`), takes a
cluster-wide lock, cordons and drains a node, reboots it, and uncordons it. It
supports time windows, time zones, Prometheus alert deferral, and blocking-pod
selectors.

What Kured does well: reboot automation with a long production track record.

Why it is not the same gap:

- Kured is **triggered by a reboot sentinel**, not by an arbitrary declarative
  maintenance schedule. Its policy lives in DaemonSet flags, not a CRD.
- There is no first-class **hold phase** for an external system to patch
  firmware or a GPU driver while the node stays empty.
- There is no per-occurrence **run object** with per-node timestamps,
  conditions, dry-run plans, and history.
- It is a reboot agent, not a general "prepare this set of nodes for
  maintenance" API. Kured should keep doing reboots; Quiesce can hold the node
  while Kured acts.

Other OS update agents (unattended-upgrades, Windows Update, provider agents)
are node-local and do not expose a cluster-wide maintenance API either.

### Node maintenance operators

**medik8s/node-maintenance-operator** (forked from
`kubevirt/node-maintenance-operator`) manages a `NodeMaintenance` custom
resource that marks a node for maintenance with a taint. It is a proven
building block for KubeVirt-style node lifecycle workflows, but it does not
provide cron-scheduled windows, a post-drain hold phase for external patchers,
PDB-aware sequential drain orchestration, or a per-occurrence audit/run record.

**node-maintenance-orchestrator** (2026) is a smaller project describing
scheduling and orchestration of cordon, drain, and PDB-aware eviction. Its
published scope does not include bounded change windows, a durable per-node
hold/release state machine, node leases, dry-run plans, or run history with
retention. It is listed here for completeness so the gap claim can be checked
against neighboring work rather than assumed.

### Machine lifecycle and provisioning

**Cluster API (CNCF)** manages machines and machine deployments. It can drain
a node before replacing it and is the right tool for rolling machine images.
Its scope is machine lifecycle: provisioning, health, and replacement.

The distinction:

- Cluster API's drain is part of **replacing a machine**, not a platform team's
  recurring maintenance window over an arbitrary node pool.
- It does not give application teams a small object that says "hold these
  nodes empty from 02:00 to 04:00 so the storage team can upgrade a driver."
- Planned maintenance often happens **without** replacing the machine.

The two compose: Quiesce prepares and holds a node; Cluster API or a cloud
provider replaces it afterward.

**Karpenter and Cluster Autoscaler** react to demand and consolidate capacity.
They are not scheduled maintenance contracts, and pointing a maintenance
window at nodes an autoscaler may delete needs coordination. Quiesce's explicit
node list and lease make that coordination visible.

**OpenShift Machine Config Operator** and managed node-upgrade features in
GKE, EKS, and AKS solve parts of the problem inside one distribution or cloud.
They are not portable, and they generally own the whole upgrade workflow rather
than exposing a neutral maintenance window API.

### Workload delivery

**Argo Rollouts** and **Flagger** (part of the graduated Argo and Flux
projects) progressively shift traffic between workload versions. They do not
cordon or drain nodes. A node maintenance window and a canary release solve
different problems, although both care about availability.

**Argo CD** and **Flux** apply the objects. They do not execute a multi-step
node operation, hold a node, or retry an eviction. Quiesce is designed to be
applied by them.

### Chaos engineering

**Chaos Mesh** and **LitmusChaos** (CNCF projects) inject faults to test
resilience. Some experiments can drain or delete pods and nodes. They are
explicitly **unplanned** and experiment-oriented: a hypothesis, a steady-state
check, and a rollback. Planned maintenance is the opposite: a known change, a
known window, and an audit requirement. Using a chaos tool for routine patching
would invert its safety model.

### Autoscaling, descheduling, and node health

- **Descheduler** evicts pods to improve balance. It is reactive and
  workload-centric; it does not hold a node empty for maintenance.
- **Node Problem Detector** reports node problems. It does not orchestrate
  maintenance.
- **Draino** and similar repair controllers react to node failures. They are
  not planned maintenance.
- **Velero** protects data; it is not a capacity or maintenance orchestrator.

### The primitive: `kubectl drain`

`kubectl drain` is the reference implementation of safe eviction, and Quiesce
uses its library. The primitive is not the gap. The gap is everything around
it: schedule, policy, state, deadline, audit, history, and failure handling.
A CronJob that shells out to `kubectl drain` reimplements a worse version of
that state machine with cluster credentials in a job pod.

## Capability matrix

| Capability | `kubectl drain` | Kured | Cluster API | Argo Rollouts / Flagger | Chaos Mesh / Litmus | Quiesce |
| --- | --- | --- | --- | --- | --- | --- |
| Declarative Kubernetes API for a maintenance schedule | No | Flags | Machine objects | Workload objects | Experiment objects | **CRDs** |
| Planned recurring window | No | Time-of-day flags | No | No | Schedule for experiments | **Cron + IANA zone + duration** |
| PDB-aware eviction | Yes | Yes | Yes | N/A | Some experiments | **Yes, default** |
| Hold a node empty for an external action | Manual | Reboot immediately | No | N/A | No | **`holdFor`** |
| Per-node and per-run audit record | No | Logs | Machine status | Rollout status | Experiment result | **Run status + conditions + events** |
| Dry-run plan | `--dry-run` prints some steps | No | No | Analysis runs | No | **`dryRun`** |
| Deadline and safe expiry | Timeout per drain | Time window | Controller-specific | N/A | Experiment duration | **Per-node + whole-run deadline** |
| Protection for pre-cordoned nodes | No | No | Controller-specific | N/A | N/A | **Never auto-uncordon** |
| One-off run without a schedule | Yes (imperative) | No | No | No | Yes (experiment) | **`MaintenanceRun`** |
| Reboots or patches the node | No | **Yes** | Replaces machines | No | Injects faults | **No, by design** |
| Vendor-neutral / portable | Yes (CLI) | Yes | Yes | Yes | Yes | **Yes** |

The matrix is intentionally about **scope**, not quality. Each project is good
at its own job. The empty column is the orchestration layer.

## Why not add this to Kured?

It is a fair question, and the projects should collaborate. The architectural
difference is real:

- Kured is a **DaemonSet with a reboot trigger**. It needs a sentinel on every
  node and a lock to serialize reboots. Its natural extension is "reboot more
  safely," not "expose a general maintenance API."
- Quiesce is a **controller with an API**. It needs no node-local agent, and its
  natural extension is "prepare any set of nodes for any bounded maintenance
  action."
- Adding a CRD, run history, dry-run plans, and a hold phase to Kured would
  turn a small, reliable reboot agent into a different project. Keeping them
  separate lets each optimize for its trigger and failure model.
- They compose: a Quiesce window can hold a node drained while Kured reboots it
  when the sentinel appears, or Kured can be disabled for pools managed by a
  different update system.

If the CNCF community prefers a single project, the APIs can converge. Quiesce
is deliberately small enough to be absorbed or to call into other projects.

## Why would this benefit from CNCF stewardship?

- **Vendor neutrality.** Maintenance policy is infrastructure policy. It should
  not depend on one cloud's node-upgrade feature or one vendor's platform.
- **Shared vocabulary.** `MaintenanceWindow`, `MaintenanceRun`, and a hold
  phase give platform teams, SREs, and auditors a common object to discuss.
- **Integration surface.** A neutral API can be consumed by Kured, Cluster
  API, GitOps controllers, and OS patch systems. A CNCF project is a safer
  long-term dependency for that interface.
- **Adjacent community.** The project touches concerns discussed in CNCF TAG
  Runtime (node lifecycle) and TAG App Delivery (GitOps and progressive
  delivery). It is a natural place for cross-project review.
- **Security expectations.** A controller that can drain nodes deserves public
  threat modeling, coordinated disclosure, and supply-chain transparency. CNCF
  processes reinforce those norms.

These are reasons to apply, not claims of acceptance. The
[draft Sandbox application](cncf-sandbox-application.md) is public so the
community can critique the case.

## Evidence and validation

As of December 2026, a review of the CNCF landscape and the projects above
found no project with the combination of: a declarative maintenance-window API,
PDB-aware drains, a per-node hold phase, per-run audit status, and a
vendor-neutral controller. That is a **desk analysis**, not proof of demand.

The project will validate the gap through:

- design-partner interviews with platform and SRE teams that run recurring node
  maintenance;
- public issue reports describing the runbooks Quiesce replaces;
- adoption stories in [ADOPTERS.md](../ADOPTERS.md);
- a documented comparison update whenever a neighboring project adds
  overlapping functionality.

If an existing CNCF project adopts this scope, Quiesce should either contribute
the implementation upstream or narrow to the complementary pieces. The goal is
a solved problem, not a permanent gap.

## What success looks like

- A platform team deletes its "drain nodes" runbook and applies a
  `MaintenanceWindow`.
- A failed drain is visible in `kubectl get mr` and in Prometheus before an
  on-call engineer notices missing capacity.
- Kured, Cluster API, or an OS patch system consumes the held-node state
  instead of guessing when a node is safe.
- An auditor can answer "which nodes were drained, when, by which schedule, and
  what happened?" from Kubernetes objects rather than chat history.

That is the layer Quiesce exists to provide.
