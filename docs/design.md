# Design

This document explains why Quiesce exists, how it is built, and the invariants
that keep a maintenance operation safe. It is written for contributors and for
platform engineers who need to reason about failure modes before trusting the
operator with production nodes.

## Problem

Planned node maintenance is still largely a runbook:

```text
1. Check the change calendar.
2. Pick a node.
3. kubectl cordon
4. kubectl drain --ignore-daemonsets --delete-emptydir-data --timeout=...
5. Wait for the OS team to patch/reboot.
6. kubectl uncordon
7. Update the ticket.
```

Every step has a failure mode. A forgotten `uncordon` removes capacity. A
`--force` drains a database pod. A PDB blocks an eviction and the script loops
forever. A controller restart loses track of which node was being worked on.
Two engineers drain overlapping nodes. The ticket says the window ended at
02:00 but the script is still running at 03:30.

Kubernetes provides the primitives (cordon, eviction, PDBs) but not the
orchestration. Quiesce makes the runbook a declarative object with a durable
state machine.

## Goals

- A single declarative object describes **when**, **which nodes**, **for how
  long**, and **what happens on failure**.
- Every disruptive action is preceded by a persisted intent, so a controller
  restart or crash never loses track of a node.
- PodDisruptionBudgets are honored by default; unsafe overrides are explicit.
- A run has a hard deadline and a bounded blast radius (one node at a time in
  v0.1).
- Every run is auditable after the fact through status, conditions, events,
  and history.
- The operator is small enough to audit and composes with reboot, patch, and
  provisioning systems instead of replacing them.

## Non-goals

- Rebooting, patching, or upgrading nodes.
- Provisioning or replacing machines.
- Workload progressive delivery.
- A general job scheduler or a workflow engine.
- Hiding Kubernetes concepts behind a proprietary API.

## API model

Two cluster-scoped resources:

| Resource | Lifetime | Purpose |
| --- | --- | --- |
| `MaintenanceWindow` | Long-lived | Recurring schedule and policy. Creates one `MaintenanceRun` per occurrence. |
| `MaintenanceRun` | One occurrence | Bounded execution with per-node status. Can also be created directly for a one-off operation. |

Both are cluster-scoped because nodes are cluster-scoped, and a namespaced
object that drains cluster-scoped nodes would make RBAC and ownership
confusing.

Splitting schedule from execution has three benefits:

1. **Audit history.** Runs are immutable records of what happened. A window's
   status stays small and stable.
2. **One-off operations.** A run can be created without a window, using the
   same state machine and safety rules.
3. **Retention.** Runs can be pruned independently (`historyLimit`) without
   touching the schedule.

### Why not annotate nodes?

A node annotation such as `quiesce.dev/window: "0 2 * * 0"` is simple, but:

- There is no place for a cluster-wide policy or a resolved node list.
- Validation is weak; a typo silently changes behavior.
- History and per-node status would need another object anyway.
- Node objects are written by kubelets and controllers; adding scheduling
  state increases conflict and privilege scope.

### Why not one object with embedded run status?

A single `MaintenanceWindow` with `status.lastRun` would lose history, make
concurrent occurrence handling ambiguous, and prevent one-off runs. Separate
run objects also let the Kubernetes garbage collector handle window deletion
cleanly.

## Architecture

```mermaid
flowchart TB
    subgraph Control plane
        W[MaintenanceWindow reconciler]
        R[MaintenanceRun reconciler]
        D[Drainer abstraction]
        K[kubectl drain library]
        API[(Kubernetes API)]
        M[Prometheus registry]
    end

    W -->|creates, owns| API
    API -->|watch| R
    R --> D
    D --> K
    K -->|cordon, evict, uncordon| API
    W --> M
    R --> M
```

- `MaintenanceWindowReconciler` evaluates cron schedules and creates runs.
- `MaintenanceRunReconciler` executes the node state machine.
- `internal/drainer` abstracts cordon/drain/uncordon. The production
  implementation wraps the `k8s.io/kubectl/pkg/drain` library, so behavior
  matches `kubectl drain`, including PDB handling and DaemonSet filtering.
- `internal/metrics` registers Prometheus collectors with controller-runtime's
  registry.
- Leader election ensures a single active controller. The manager uses a
  Lease in its namespace.

## Scheduling semantics

A `MaintenanceWindow` defines a cron expression, an IANA time zone, and a
duration. The window for an occurrence is the half-open interval
`[scheduledAt, scheduledAt + duration)`.

On each reconcile:

1. Parse the schedule. Invalid cron, time zone, or duration sets
   `Ready=False, reason=InvalidSchedule` and stops.
2. If `spec.suspend` is true, report `Suspended`, clear `nextRunTime`, and do
   not create runs. An in-flight run is allowed to finish.
3. If `status.nextRunTime` is empty, compute the first occurrence strictly
   after now. A newly created window does not backfill an occurrence that
   already passed.
4. If the window's generation differs from the previously observed generation,
   recompute `nextRunTime` from now. This prevents an old schedule from holding
   the window after an edit; an occurrence that is already open is skipped.
5. If the entire window has already expired (`now >= scheduledAt + duration`),
   skip it, emit `MissedSchedule`, and compute the next occurrence.
6. If the window has not opened, requeue at `nextRunTime`.
7. If the window is open and a run from the same window is still active, skip
   the occurrence (`SkippedActiveRun`) and advance. This is the `Forbid`
   concurrency policy.
8. Resolve nodes:
   - explicit `spec.nodes`, in order, deduplicated; or
   - `spec.nodeSelector`, sorted by name for determinism.
   If no nodes match, emit `NoMatchingNodes` and advance without creating a
   run.
9. Create a `MaintenanceRun` with:
   - a copy of the drain policy, hold period, dry-run flag, and failure policy;
   - `timeout` equal to the time remaining in the window;
   - labels `quiesce.dev/window-uid` and `quiesce.dev/scheduled-at` (Unix
     seconds) for idempotency;
   - an owner reference to the window.
10. Advance `status.nextRunTime`, set `status.lastRunTime`, and prune terminal
    runs beyond `historyLimit`.

### Idempotency

Run creation is not transactional with the window status update. If the create
succeeds and the status update fails, the next reconcile sees the same
`scheduledAt` and finds the existing run by its UID + scheduled-at labels. It
does not create a duplicate. `GenerateName` gives runs a human-readable prefix
based on the window name.

If two controller instances race (for example during a leader-election
transition), both may try to create a run. The label lookup narrows the race,
but Kubernetes does not enforce uniqueness on labels. The window status update
uses optimistic concurrency, so one instance loses and retries; the retry finds
the winner's run. In the worst case, a duplicate run is created, and the node
lease prevents both runs from draining the same node concurrently. Duplicate
runs are an accepted alpha limitation; a future version can use a
deterministic run name.

### Time zones and daylight saving time

Schedules are evaluated in the requested IANA zone using `robfig/cron`'s
standard parser. Absolute times are stored in UTC. DST transitions can skip or
repeat a local wall-clock time; Quiesce schedules the absolute instants the
cron library returns. Avoid scheduling inside the 01:00–03:00 local window on
transition days for critical maintenance, and test those dates in staging. The
schedule tests cover a spring-forward transition.

### Missed windows

If the controller is down past an entire window, the occurrence is skipped and
an event is emitted. Quiesce never opens a window in the past: starting a run
late could overlap the next change freeze or run with less time than the
operator expected. The run that is created late gets only the remaining
window time as its timeout.

## Run state machine

```mermaid
stateDiagram-v2
    [*] --> Pending
    Pending --> Cordoning: persist intent + acquire node lease
    Cordoning --> Cordoned: cordon applied
    Cordoning --> Failed: cordon error
    Cordoned --> Drained: pods evicted
    Cordoned --> Failed: drain error or deadline
    Drained --> Complete: hold elapsed + uncordon
    Drained --> Complete: window deadline (released on terminal reconcile)
    Pending --> Skipped: dry run, missing node, or window expired
    Failed --> [*]: terminal cleanup honors onFailure
    Complete --> [*]
    Skipped --> [*]
```

The run phase is coarser: `Pending`, `Draining`, `Holding`, `Succeeded`,
`Failed`. Per-node phases carry the detail.

### Step-by-step

1. **Finalizer.** On the first reconcile, add
   `quiesce.dev/maintenance-run`. The finalizer guarantees that deleting a run
   releases nodes it cordoned before the object disappears.
2. **Initialize.** Set `startTime`, phase `Draining`, and one status entry per
   unique node in `Pending`. For a dry run, mark every node `Skipped` and
   complete with `Completed=True, reason=DryRun`.
3. **Deadline check.** Compute `startTime + timeout` (default `1h`). If the
   deadline has passed, expire the run.
4. **Select the next node.** The first status entry whose phase is not
   terminal (`Complete`, `Skipped`, `Failed`). If none exists, succeed, unless
   a node failed, in which case fail.
5. **Pending → Cordoning.**
   - Read the node through the uncached API reader (avoid a stale cache for
     lease decisions).
   - If another run's UID is in `quiesce.dev/held-by`, skip the node and emit
     `NodeHeld`.
   - Record whether the node was already unschedulable.
   - Acquire the lease by setting `quiesce.dev/held-by` to this run's UID with
     an optimistic update.
   - Set `Cordoning`, `cordonedAt`, and persist status **before** touching the
     node.
6. **Cordoning → Cordoned.** Call `Drainer.Cordon`. If the node disappeared,
   skip it. On error, fail the node and the run.
7. **Cordoned → Drained.** Call `Drainer.Drain` with a timeout capped by the
   remaining run deadline. The drain uses the Eviction API unless
   `disableEviction` is true. On success, set `Drained`, `drainedAt`,
   `holdUntil`, increment metrics, and requeue at `min(holdUntil, deadline)`.
8. **Drained → Complete.** Wait until `holdUntil` (capped by the deadline).
   Then uncordon only if the node was not already cordoned before the run,
   remove the lease, set `Complete`, and move to the next node.
9. **Terminal cleanup.** A succeeded or failed run is reconciled again to
   release any node that still has `cordonedAt` but no `releasedAt`. This
   retries transient uncordon failures and handles nodes released at the
   deadline. For a failed run with `onFailure: LeaveCordoned`, cleanup is
   intentionally skipped. Deletion always releases, regardless of policy.
10. **Deletion.** The finalizer releases nodes (ignoring `onFailure`), removes
    leases, updates status, and removes the finalizer.

### Crash points

| Crash after... | State on restart | Recovery |
| --- | --- | --- |
| Lease acquired, before status persisted | Node annotated, status `Pending` | Re-read sees this run's UID; continue. |
| Status `Cordoning`, before cordon | Intent persisted | Re-apply cordon (idempotent). |
| Cordon applied, before status update | Status `Cordoning` | Re-apply cordon; it reports already cordoned. |
| Drain started, before completion | Status `Cordoned` | Re-run drain; already-evicted pods are gone. |
| Drain complete, before status update | Status `Cordoned`, node empty | Re-run drain quickly, then hold. |
| Hold complete, before uncordon | Status `Drained` | Re-check hold; uncordon. |
| Uncordon applied, before status update | Status `Drained` | Uncordon is idempotent. |
| Run terminal, release pending | Terminal phase, node unreleased | Terminal reconcile retries release. |
| Finalizer removed, then crash | Object deleted | Lease was removed before the finalizer. |

The key invariant: **persist the intent before the action, and make the action
idempotent.** The state machine never assumes an external action succeeded
unless it recorded the result.

## Invariants

1. **One node at a time per run.** The next node is not selected until the
   current one is terminal.
2. **No automatic uncordon of a pre-existing cordon.** If
   `alreadyCordoned=true`, Quiesce drains but never releases the node. This
   includes failure cleanup and deletion.
3. **No unbounded operation.** A drain timeout and a run deadline are always
   in effect. A window-created run's deadline is at most the window end.
4. **No silent PDB bypass.** Eviction is the default. Direct deletion requires
   `disableEviction: true`, which is documented as unsafe.
5. **No orphaned lease.** The lease is removed before the node is marked
   complete and before the finalizer is removed. If removal fails, the
   controller retries rather than losing the lease.
6. **No duplicate maintenance of the same node by two runs.** The lease
   annotation is advisory but enforced by every Quiesce run. It is not a
   security boundary.
7. **Status is the source of truth for progress.** Specs are treated as
   desired policy; changing a run's spec mid-flight does not reset status.
8. **History is bounded.** Terminal runs beyond `historyLimit` are deleted
   after a new run is created.

## Failure handling

| Failure | Run result | Node handling | Capacity impact |
| --- | --- | --- | --- |
| Cordon error | `Failed`, reason `CordonFailed` | Node `Failed`; terminal cleanup uncordons if Quiesce cordoned it. | None if the cordon did not apply. |
| Drain error | `Failed`, reason `DrainFailed` | Node `Failed`; cleanup follows `onFailure`. | One node until cleanup. |
| Drain timeout | `Failed`, reason `DrainFailed` (or `DeadlineExceeded`) | Cleanup follows `onFailure`. | One node until cleanup. |
| Run deadline | `Failed`, reason `DeadlineExceeded` | In-flight node `Failed`; released according to `onFailure`. Pending nodes `Skipped`; drained nodes `Complete`. | Returns to baseline unless `LeaveCordoned`. |
| Window closes during final hold | `Succeeded`, reason `WindowExpired` if every node was drained; otherwise `Failed`. | Drained node released at deadline. | Returns to baseline. |
| Missing node | Node `Skipped` | Nothing to do. | None. |
| Node held by another run | Node `Skipped` | Nothing to do; warning event. | None. |
| Pre-cordoned node | Node `Complete` after drain | Left cordoned. | Pre-existing. |
| Uncordon error | Terminal run retries; no new node starts | Node remains `Drained` until release succeeds. | One node. |
| Controller crash | Resumes from status | See crash table. | Bounded by deadline. |

`onFailure: LeaveCordoned` is for cases where a failed maintenance action must
not receive workloads (for example, a failed kernel upgrade). It does not
prevent an operator from uncordoning manually, and deleting the run forces
release.

## Node lease

`quiesce.dev/held-by: <run-uid>` is written to the node before cordon and
removed after release. It solves a narrow problem: two `MaintenanceRun`
objects (from different windows, or a standalone run and a window) targeting
the same node. Kubernetes has no built-in "drain lock"; the annotation plus
optimistic concurrency provides one.

Limitations:

- It is advisory. A non-Quiesce actor can ignore it.
- It is not a security control; anyone who can update nodes can change it.
- If the controller is deleted permanently, leases remain until manually
  removed. The operations guide includes a cleanup command.

A future version may use a Lease object per node for better observability, but
that adds API objects and garbage-collection complexity. The annotation keeps
the common case simple.

## History and garbage collection

- Runs created by a window have an owner reference with
  `controller=true`. Deleting the window causes Kubernetes to delete its runs.
- Each run's finalizer releases nodes before deletion. This is why deleting a
  window does not strand nodes, but it also means deleting a window releases
  nodes even for a failed run with `onFailure: LeaveCordoned`. Use
  `spec.suspend` to stop scheduling while preserving a deliberately cordoned
  node, or delete the window only after the maintenance is complete.
- The window keeps at most `historyLimit` terminal runs. Pruning happens after
  a new run is created and is best effort; a prune failure does not fail
  scheduling.
- A terminal run that still has a cordoned, unreleased node is **never pruned
  automatically**. Deleting it would run the finalizer, which releases nodes
  regardless of the failure policy and would silently override
  `LeaveCordoned`. Such runs are retained beyond the limit until an operator
  deletes them deliberately.
- Standalone runs are not owned by a window. They are retained until the user
  deletes them or applies an external cleanup policy.

## Metrics and observability

The controller exposes:

| Metric | Type | Meaning |
| --- | --- | --- |
| `quiesce_runs_total{result}` | counter | Completed runs by `succeeded` / `failed`. |
| `quiesce_run_duration_seconds{result}` | histogram | Wall-clock run duration. |
| `quiesce_nodes_drained_total` | counter | Nodes successfully drained. |
| `quiesce_node_drain_duration_seconds` | histogram | Per-node drain time. |
| `quiesce_window_next_run_timestamp_seconds{window}` | gauge | Next scheduled Unix time per window. |

Every state transition that matters emits a Kubernetes event. Conditions are
the durable, queryable summary:

- Window `Ready`: `Scheduled`, `Suspended`, `InvalidSchedule`.
- Run `Completed`: `InProgress`, `Succeeded`, `WindowExpired`, `DryRun`,
  `CordonFailed`, `DrainFailed`, `DeadlineExceeded`, `NodeFailed`,
  `UnknownNodePhase`.

Metrics are process-local. With multiple replicas, only the leader reconciles,
but all replicas expose metrics; scrape the leader or aggregate carefully. A
future version may expose a leader-only metrics endpoint.

## Security model

Quiesce's service account can update nodes, list pods, and create evictions
cluster-wide. That is inherent to the problem. The security boundary is:

- Who can create or modify `MaintenanceWindow` and `MaintenanceRun` objects.
- Who can modify the controller Deployment and its service account.
- Whether admission policy constrains dangerous fields (`disableEviction`,
  huge node lists, long timeouts).

The controller does not run privileged, mount host paths, or execute commands
on nodes. It changes only `spec.unschedulable` and deletes/evicts pods through
the API. See [SECURITY.md](../SECURITY.md) for the full threat model.

## Alternatives considered

| Alternative | Why not |
| --- | --- |
| DaemonSet that watches a reboot sentinel (Kured model) | Excellent for reboots, but not a general declarative maintenance API, no run history, and no per-node hold orchestration. Quiesce can be paired with Kured. |
| CronJob that runs `kubectl drain` | No durable state, no PDB-aware retry loop, no crash recovery, no audit object, and credentials in a job pod. |
| Ansible/SSH runbook | Outside the Kubernetes API, no PDB integration, hard to audit and RBAC. |
| Argo Workflows | A general workflow engine can call `kubectl`, but the maintenance state machine, node leases, and status would be reimplemented in YAML. Quiesce is a focused controller. |
| Node annotations with a schedule | Weak validation, no cluster policy, no history, and writes to kubelet-owned objects. |
| A single CRD with embedded run status | Loses history and one-off runs; makes concurrency and retention harder. |
| Parallel drains by default | Faster, but a stuck PDB or bug can take many nodes out at once. Sequential is the safe default; parallelism is on the roadmap with an explicit budget. |

## Future work

- Parallelism with a disruption budget.
- A `kubectl quiesce` plugin for plans and explanations.
- Approval gates and notification sinks.
- Integrations that trigger the maintenance action during the hold, rather
  than only waiting for an external system.
- Conversion webhooks and a stable `v1` API.

See [ROADMAP.md](../ROADMAP.md) for sequencing.
