# API Reference

**API group:** `quiesce.dev`  
**Version:** `v1alpha1`  
**Scope:** Cluster

Both resources are cluster-scoped. `kubectl get mw`, `kubectl get mr`, and the
categories `quiesce` and `maintenance` work in addition to the full names.

> The API is alpha. Fields may be added, renamed, or removed before `v1.0`.
> Deprecations will be called out in the changelog with a migration path.

## MaintenanceWindow

A recurring maintenance schedule. Each occurrence creates one
`MaintenanceRun`.

```yaml
apiVersion: quiesce.dev/v1alpha1
kind: MaintenanceWindow
metadata:
  name: sunday-workers
spec:
  schedule:
    cron: "0 2 * * 0"
    timeZone: Europe/Berlin
    duration: 2h
  nodeSelector:
    matchLabels:
      node-role.kubernetes.io/worker: ""
  holdFor: 15m
  drain:
    timeout: 15m
    ignoreAllDaemonSets: true
  historyLimit: 10
  dryRun: false
  onFailure: Uncordon
```

### `spec`

| Field | Type | Default | Required | Description |
| --- | --- | --- | --- | --- |
| `suspend` | boolean | `false` | No | Pauses new runs. An in-flight run may finish. |
| `schedule.cron` | string (1–128 chars) | — | Yes | Five-field cron expression or descriptor (`@weekly`, `@every 24h`). Evaluated in `schedule.timeZone`. |
| `schedule.timeZone` | string | `UTC` | No | IANA time zone name, for example `Europe/Berlin`. |
| `schedule.duration` | duration | — | Yes | Length of the window. Must be greater than zero. A late run is capped at the remaining time. |
| `nodeSelector` | label selector | — | One of | Selects nodes by label. Must contain at least one `matchLabels` entry or `matchExpressions` entry. |
| `nodes` | []string | — | One of | Explicit node names, processed in order. Duplicates are removed. |
| `holdFor` | duration | `10m` | No | How long each drained node is held before release. `0` releases immediately. Must be non-negative. |
| `drain.gracePeriodSeconds` | integer ≥ 0 | — | No | Overrides the pod's termination grace period during eviction. |
| `drain.timeout` | duration | `10m` | No | Per-node drain timeout. Must be greater than zero. |
| `drain.ignoreAllDaemonSets` | boolean | `true` | No | Ignores DaemonSet-managed pods, which cannot be evicted. |
| `drain.force` | boolean | `false` | No | Allows eviction of bare pods. This permanently deletes them. |
| `drain.deleteEmptyDirData` | boolean | `false` | No | Allows eviction of pods using `emptyDir`; their data is lost. |
| `drain.disableEviction` | boolean | `false` | No | Deletes pods directly, bypassing PodDisruptionBudgets. Strongly discouraged. |
| `historyLimit` | integer (1–100) | `10` | No | Terminal runs retained per window. Older runs are pruned after a new run is created. Runs that still hold a cordoned node (for example a `LeaveCordoned` failure) are retained until deleted explicitly. |
| `dryRun` | boolean | `false` | No | Runs report the resolved node list without cordoning or draining. |
| `onFailure` | `Uncordon` \| `LeaveCordoned` | `Uncordon` | No | What to do with a node Quiesce cordoned when a run fails. |

Exactly one of `nodes` or `nodeSelector` must be set. An empty selector is
rejected by a CEL rule because it would select every node.

### `status`

| Field | Type | Description |
| --- | --- | --- |
| `observedGeneration` | integer | Last generation reconciled. |
| `phase` | `Idle` \| `Active` \| `Suspended` | High-level state. `Active` means a run for this window is not terminal. |
| `nextRunTime` | timestamp | Next scheduled occurrence, in UTC. Empty while suspended or invalid. |
| `lastRunTime` | timestamp | Scheduled start of the most recent run created. |
| `activeRun` | string | Name of the non-terminal run, if any. |
| `conditions` | []Condition | Latest observations; see below. |

`Ready` condition:

| Status | Reason | Meaning |
| --- | --- | --- |
| `True` | `Scheduled` | The schedule is valid and the next occurrence is known. |
| `True` | `Suspended` | `spec.suspend` is true; no new runs will be created. |
| `False` | `InvalidSchedule` | The cron expression, time zone, or duration is invalid. |

### Print columns

`Schedule`, `Timezone`, `Phase`, `Next Run`, `Active Run`, `Age`.

## MaintenanceRun

One bounded maintenance operation over an ordered set of nodes. Usually
created by a window; can be created directly for a one-off operation.

```yaml
apiVersion: quiesce.dev/v1alpha1
kind: MaintenanceRun
metadata:
  name: canary-worker-1
spec:
  nodes:
  - worker-1
  holdFor: 30m
  timeout: 1h
  drain:
    timeout: 10m
    ignoreAllDaemonSets: true
  onFailure: Uncordon
```

### `spec`

| Field | Type | Default | Required | Description |
| --- | --- | --- | --- | --- |
| `windowName` | string | — | No | Informational; set by the window controller. Leave empty for standalone runs. |
| `nodes` | []string | — | Yes | Ordered node names. At least one. Duplicates are removed. |
| `drain.*` | object | — | No | Same fields and defaults as `MaintenanceWindow.spec.drain`. |
| `holdFor` | duration | `10m` | No | Per-node hold after a successful drain. `0` releases immediately. |
| `timeout` | duration | `1h` | No | Whole-run deadline, including all holds. Must be greater than zero. |
| `dryRun` | boolean | `false` | No | Resolves nodes and marks them `Skipped` without modifying anything. |
| `onFailure` | `Uncordon` \| `LeaveCordoned` | `Uncordon` | No | Failure policy for nodes Quiesce cordoned. |

### `status`

| Field | Type | Description |
| --- | --- | --- |
| `observedGeneration` | integer | Last generation reconciled. |
| `phase` | `Pending` \| `Draining` \| `Holding` \| `Succeeded` \| `Failed` | Run lifecycle. `Pending` is the zero value before initialization. |
| `startTime` | timestamp | When the controller began executing. |
| `completionTime` | timestamp | When the run reached a terminal phase. |
| `nodes` | []NodeStatus | Per-node record, in spec order. |
| `conditions` | []Condition | Latest observations; see below. |

#### Node status

| Field | Type | Description |
| --- | --- | --- |
| `name` | string | Node name. |
| `phase` | `Pending` \| `Cordoning` \| `Cordoned` \| `Drained` \| `Complete` \| `Skipped` \| `Failed` | Per-node stage. |
| `message` | string | Human-readable detail, including the hold deadline or failure cause. |
| `alreadyCordoned` | boolean | Node was unschedulable before Quiesce touched it. Such nodes are never auto-uncordoned. |
| `cordonedAt` | timestamp | When Quiesce recorded or applied the cordon. |
| `drainedAt` | timestamp | When the drain completed. |
| `holdUntil` | timestamp | When the hold expires. Capped by the run deadline. |
| `releasedAt` | timestamp | When the node was uncordoned or deliberately left cordoned. |

`Completed` condition:

| Status | Reason | Meaning |
| --- | --- | --- |
| `False` | `InProgress` | The run is executing. |
| `True` | `Succeeded` | Every node completed successfully. |
| `True` | `WindowExpired` | The window closed after all nodes were drained; no node was left mid-drain. |
| `True` | `DryRun` | The plan was resolved; nothing was modified. |
| `False` | `CordonFailed` | A node could not be cordoned. |
| `False` | `DrainFailed` | A node could not be drained, including drain timeouts. |
| `False` | `DeadlineExceeded` | The run deadline expired. |
| `False` | `NodeFailed` | A node was failed by an earlier step. |
| `False` | `UnknownNodePhase` | A status value was not recognized; the run stopped rather than wedging. |

### Print columns

`Window`, `Phase`, `Nodes` (priority), `Started`, `Completed`, `Age`.

## Labels, annotations, and finalizers

| Key | Object | Purpose |
| --- | --- | --- |
| `quiesce.dev/window-uid` | Run label | Owner window UID; used to list and prune runs. |
| `quiesce.dev/scheduled-at` | Run label | Unix timestamp of the window occurrence; makes creation idempotent. |
| `quiesce.dev/held-by` | Node annotation | UID of the run that holds the node. Advisory maintenance lease. |
| `quiesce.dev/maintenance-run` | Run finalizer | Ensures nodes are released before the run object is deleted. |

Do not edit these values by hand unless you are following the emergency
runbook in [operations.md](operations.md). Removing a lease while a run is
active can allow two runs to drain the same node.

## Validation summary

Structural validation is performed by the API server using the generated CRD
schema and CEL rules:

- Exactly one of `nodes` or `nodeSelector`.
- A non-empty selector.
- Positive window duration, run timeout, and drain timeout.
- Non-negative hold period.
- `historyLimit` between 1 and 100.
- `onFailure` is one of the two supported values.
- At least one node in a run.

Semantic validation that needs cluster state (does the node exist, is it held,
does it match the selector) happens in the controller and is reported in
status and events.
