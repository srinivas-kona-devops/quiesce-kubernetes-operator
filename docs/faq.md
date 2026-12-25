# Frequently Asked Questions

### Is this just `kubectl drain` in a loop?

No. `kubectl drain` is a one-shot imperative command. Quiesce adds a schedule,
a durable state machine, per-node holds, deadlines, a PDB-aware failure model,
an audit record, dry runs, and crash recovery. It uses the same drain library
as `kubectl`, so the eviction behavior is intentionally familiar.

### Does Quiesce reboot or patch nodes?

No. It cordons a node, drains it, holds it empty for `holdFor`, and releases
it. The actual reboot, kernel update, GPU driver install, or firmware upgrade
is performed by another system during the hold. This separation is deliberate:
Quiesce does not need SSH, host access, or privileged containers.

### How is this different from Kured?

Kured is a CNCF Sandbox daemon that watches for a reboot sentinel, takes a
lock, drains one node, reboots it, and uncordons it. It is excellent at that
job. Quiesce is a declarative maintenance orchestrator: it exposes CRDs, runs
on a schedule you define, holds nodes for an external maintenance action, and
records history. It does not reboot. Many clusters can use both: Quiesce holds
the node, Kured or an OS update agent acts while it is empty.

### Does it respect PodDisruptionBudgets?

Yes, by default it uses the Eviction API, so the API server enforces PDBs. A
blocked eviction causes the drain to retry until `drain.timeout`, then the run
fails. `disableEviction: true` exists for unusual clusters that do not serve
the eviction API, but it bypasses PDBs and is strongly discouraged. Production
policy should forbid it with admission control.

### Why one node at a time?

A bug, a stuck PDB, or an unexpected workload dependency should cost at most
one node of capacity. Sequential processing also makes the audit trail and
failure cleanup simple. Parallelism with an explicit disruption budget is on
the [roadmap](../ROADMAP.md); it will be opt-in.

### What happens if the controller crashes mid-drain?

The node phase is persisted before every action. On restart, the new leader
resumes from the persisted phase: re-applies an idempotent cordon, re-runs an
interrupted drain, or finishes a hold. Drains already accepted by the API
server are not undone. See the crash table in [design.md](design.md).

### What happens if the maintenance window closes mid-drain?

The drain timeout is capped by the remaining window time. If the window closes
first, the run fails with `DeadlineExceeded`, releases the in-flight node
according to `onFailure`, and skips pending nodes. A node that was already
drained and is in its hold is released at the deadline. Quiesce never overruns
the window silently.

### Will it uncordon a node that I cordoned myself?

No. If a node was already unschedulable before Quiesce touched it, Quiesce
drains it but never uncordons it, including on failure and deletion. This is a
hard invariant. If you want Quiesce to manage the full lifecycle, let it apply
the cordon.

### Does it work with Cluster API, Karpenter, or managed node groups?

Yes, with a division of responsibility. Quiesce selects nodes by label or name
and makes them safe to remove. Cluster API or your cloud provider can then
replace or upgrade the machine. Karpenter and Cluster Autoscaler react to
demand; Quiesce is a planned maintenance contract, not a provisioning system.
Do not point a window at nodes that an autoscaler may delete mid-run without
coordinating the two.

### Does it support Windows nodes?

The controller and drain logic are OS-agnostic; Kubernetes eviction works on
Windows nodes. The maintenance action during the hold is up to your platform.
If your Windows patching system needs a different drain policy, use a separate
window with its own `drain` settings.

### Why are the resources cluster-scoped?

Nodes are cluster-scoped. A namespaced object that drains cluster-scoped nodes
would make RBAC, ownership, and "which team may drain which node" harder to
reason about. Platform teams can still grant namespace-scoped access to a
GitOps pipeline that creates cluster-scoped windows, but the clean boundary is
the CRD itself.

### Can application teams self-service maintenance?

They can be granted `create` on `MaintenanceRun` for a one-off canary while
platform teams own windows. In practice, most organizations restrict CRD write
access to the platform team and let application teams read runs. A future
approval-gate feature will support a request/approve flow.

### Is Quiesce production-ready?

Not yet. It is alpha (`v0.1`). The API may change, and the project has no
production adopters registered. The state machine, tests, and safety defaults
are designed for production, but you should run it in staging first and review
the [security model](../SECURITY.md) before giving it cluster-wide credentials.

### Is Quiesce a CNCF project?

No. It is an independent Apache-2.0 project that is designed to fill a gap in
the CNCF landscape. The [gap analysis](cncf-gap-analysis.md) and a
[draft Sandbox application](cncf-sandbox-application.md) are public. Nothing in
this repository implies CNCF endorsement.

### Does it need Prometheus?

No. Metrics are exposed in Prometheus format, but the controller runs without
Prometheus. Kubernetes events and run conditions provide a basic audit trail.
For production, scrape the metrics and alert on failed runs and overdue
windows; see [operations.md](operations.md).

### Can it run under Pod Security `restricted`?

Yes. The provided manifests run as non-root, drop all capabilities, use a
read-only root filesystem, and set `seccompProfile: RuntimeDefault`. The
controller does not mount host paths.

### What permissions does it need?

Cluster-wide `get/list/watch` on nodes and pods, `update/patch` on nodes,
`create` on `pods/eviction`, `delete` on pods, event creation, namespaced Lease
access for leader election, and full access to the Quiesce CRDs. The generated
`config/rbac/role.yaml` is the authoritative cluster-role list; the namespaced
leader-election Role is in `config/rbac/leader_election_role.yaml`. There is no
namespace restriction for nodes because nodes are cluster-scoped.

### Why five-field cron instead of seconds?

Five fields are what most operators and change calendars use. Descriptors such
as `@daily` and `@every 24h` are also accepted. A window that needs
second-level precision is probably too short to drain a node safely. The
schedule parser is `robfig/cron`'s standard parser; six-field expressions with
seconds are rejected.

### How do I test a schedule without draining anything?

Set `spec.dryRun: true` on the window or create a run with `dryRun: true`. The
run resolves and reports the node list, marks every node `Skipped`, and
completes with reason `DryRun`. Nothing is cordoned or evicted.

### What happens to run history?

Windows keep `historyLimit` terminal runs (default 10, maximum 100) and prune
older ones after creating a new run. Standalone runs are kept until deleted.
Kubernetes events are short-lived; ship run status to your audit system if you
need long-term records.

### Does deleting a window strand nodes?

It should not. Runs are owned by the window and are deleted by the garbage
collector; each run has a finalizer that releases the nodes it cordoned before
it disappears. The dangerous operation is deleting the **CRD**, which bypasses
custom-resource finalizers. Follow the uninstall procedure in
[operations.md](operations.md).

### Can I run multiple controllers or clusters?

Run one controller per cluster with leader election enabled and two replicas
for availability. Multi-cluster fleet management is out of scope; a fleet layer
can create `MaintenanceWindow` objects in each cluster. The node lease prevents
two runs in the **same** cluster from draining the same node; it does not
coordinate across clusters.

### Why does a pre-cordoned node still get drained?

Because "already cordoned" does not mean "empty." A node may be cordoned during
an incident but still run workloads. Draining it is the only way to know it is
safe for maintenance. Quiesce records the pre-existing state and leaves the
cordon in place afterward.

### How do I report a bug or a security issue?

Bugs and feature requests go to [GitHub Issues](https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/issues).
Security issues must use the private process in [SECURITY.md](../SECURITY.md).
