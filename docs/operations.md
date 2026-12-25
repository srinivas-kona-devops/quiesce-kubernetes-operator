# Operations Guide

This guide is for platform engineers who run Quiesce in a real cluster. It
covers installation, monitoring, runbooks for the failure modes you will
actually see, capacity planning, and safe uninstall.

If you are still evaluating, read the [safety model](../README.md#safety-model)
and [design](design.md) first.

## Prerequisites

- Kubernetes 1.28 or newer.
- A dedicated namespace. The examples use `quiesce-system`.
- Permission to create cluster-scoped CRDs, ClusterRoles, and ClusterRoleBindings.
- Nodes that are safe to cordon and drain. Quiesce is not a substitute for
  understanding your workloads' disruption budgets.
- A container registry if you build your own image.

The controller requires cluster-wide access to nodes, pods, evictions, events,
and the Quiesce CRDs. Leader-election Leases are namespaced. It does not require
host access or privileged containers.

## Install

### Helm (recommended)

```bash
helm upgrade --install quiesce charts/quiesce \
  --namespace quiesce-system --create-namespace \
  --set image.repository=ghcr.io/srinivas-kona-devops/quiesce-kubernetes-operator \
  --set image.tag=0.1.2
```

Useful values:

| Value | Default | Notes |
| --- | --- | --- |
| `replicaCount` | `2` | Leader election keeps one active controller. |
| `leaderElection` | `true` | Keep enabled with more than one replica. |
| `image.tag` | chart `appVersion` | Pin a version or digest in production. |
| `image.digest` | empty | When set (`sha256:...`), takes precedence over the tag and pins the image by digest. |
| `metrics.serviceMonitor.enabled` | `false` | Enable if Prometheus Operator is installed. |
| `podDisruptionBudget.enabled` | `true` | Protects the controller during node drains. |
| `resources` | 100m/128Mi requests | Increase for very large clusters. |
| `nodeSelector` / `tolerations` | empty | Schedule the controller on a management pool if you have one. |

The chart installs CRDs from `charts/quiesce/crds/`. Helm installs
files in `crds/` on install but **does not upgrade them** on `helm upgrade`.
Upgrade CRDs explicitly before upgrading the chart (see [Upgrades](#upgrades)).

### Kustomize

```bash
make deploy IMG=ghcr.io/srinivas-kona-devops/quiesce-kubernetes-operator:0.1.2
```

This applies the namespace, CRDs, RBAC, and Deployment from `config/default`.
`make undeploy` removes them, including the CRDs. Read
[Uninstall](#uninstall) before running it.

### Verify

```bash
kubectl -n quiesce-system rollout status deploy/quiesce
kubectl get crds | grep quiesce.dev
kubectl get maintenancewindows,maintenanceruns
kubectl -n quiesce-system logs deploy/quiesce --tail=20
```

The manager logs its version and leader-election status. The `/readyz` and
`/healthz` endpoints are on port 8081; `/metrics` is on 8080.

## First run

1. Start with a dry run:

   ```bash
   kubectl apply -f - <<'EOF'
   apiVersion: quiesce.dev/v1alpha1
   kind: MaintenanceWindow
   metadata:
     name: smoke-test
   spec:
     schedule:
       cron: "*/10 * * * *"
       timeZone: UTC
       duration: 15m
     nodeSelector:
       matchLabels:
         kubernetes.io/os: linux
     dryRun: true
     holdFor: 0s
   EOF
   ```

   A dry run creates a `MaintenanceRun`, resolves nodes, marks each `Skipped`,
   and completes with `Completed=True, reason=DryRun`. No node is modified.

2. Inspect the run:

   ```bash
   kubectl get mr
   kubectl describe mr smoke-test-...
   ```

3. Set `dryRun: false` (or create a one-off run for one canary node), then
   watch the first real drain:

   ```bash
   kubectl get mr -w
   kubectl get nodes -w
   ```

4. Confirm the node returns to `Ready,SchedulingDisabled` → `Ready` after the
   hold, and that the run's `Completed` condition is `True`.

## Monitoring

### Metrics

| Metric | Type | Labels | Use |
| --- | --- | --- | --- |
| `quiesce_runs_total` | counter | `result` (`succeeded`, `failed`) | Failure rate, change volume. |
| `quiesce_run_duration_seconds` | histogram | `result` | Window sizing. |
| `quiesce_nodes_drained_total` | counter | — | Maintenance throughput. |
| `quiesce_node_drain_duration_seconds` | histogram | — | PDB and eviction latency. |
| `quiesce_window_next_run_timestamp_seconds` | gauge | `window` | Schedule drift and missed runs. |

Metrics are process-local. With two replicas, both expose metrics; only the
leader reconciles. Scrape both and use `max by (window)` for the next-run
gauge, or scrape the leader. Do not alert on `rate(quiesce_runs_total[5m])`
from a single replica without accounting for leader failover.

### Example alerts

Adapt the `job` and labels to your Prometheus setup. The rules assume one
series per window for the gauge.

```yaml
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: quiesce
  namespace: quiesce-system
spec:
  groups:
  - name: quiesce.rules
    rules:
    - alert: QuiesceRunFailed
      expr: increase(quiesce_runs_total{result="failed"}[1h]) > 0
      labels:
        severity: warning
      annotations:
        summary: A Quiesce maintenance run failed
        description: >-
          {{ $value | humanize }} run(s) failed in the last hour.
          Inspect `kubectl get mr` and the controller events. Capacity may be
          reduced until the run's cleanup completes.

    - alert: QuiesceWindowOverdue
      expr: time() - max by (window) (quiesce_window_next_run_timestamp_seconds) > 900
      for: 5m
      labels:
        severity: warning
      annotations:
        summary: Maintenance window {{ $labels.window }} is overdue
        description: >-
          The next scheduled run for {{ $labels.window }} is more than
          15 minutes in the past. Check the window's Ready condition, the
          controller logs, and whether an earlier run is still active.

    - alert: QuiesceNodeDrainSlow
      expr: >-
        histogram_quantile(0.95,
          sum by (le) (rate(quiesce_node_drain_duration_seconds_bucket[30m]))
        ) > 600
      for: 10m
      labels:
        severity: info
      annotations:
        summary: Node drains are taking longer than 10 minutes (p95)
        description: >-
          Check PodDisruptionBudgets, pending evictions, and the drain timeout.
          The run will fail when its drain timeout expires.

    - alert: QuiesceRunsFailingRepeatedly
      expr: increase(quiesce_runs_total{result="failed"}[6h]) >= 3
      labels:
        severity: critical
      annotations:
        summary: Multiple Quiesce runs failed in six hours
        description: >-
          Repeated failures usually mean a PDB is too strict, a workload has no
          controller, or the maintenance window is too short for the node count.
```

Add a scrape-down alert using your normal `up{job="quiesce"}` expression or a
`absent()` rule for the job.

### Events and conditions

- `kubectl get events --field-selector involvedObject.kind=MaintenanceRun`
- `kubectl get mr <name> -o jsonpath='{range .status.conditions[*]}{.type}={.status} {.reason}: {.message}{"\n"}{end}'`
- `kubectl get mw <name> -o jsonpath='{.status.conditions[?(@.type=="Ready")]}'`

Events are short-lived (usually one hour). Conditions and run status are
durable for as long as the run is retained. Ship `MaintenanceRun` status to
your audit system if you need long-term records beyond `historyLimit`.

## Capacity planning

Runs are sequential. The worst-case time for a window is approximately:

```text
duration >= nodes × (drain_time + hold_time) + scheduling overhead
```

- `drain_time` is bounded by `spec.drain.timeout`, not the typical drain time.
  If a PDB blocks for the full timeout, the run fails rather than overrunning.
- A window-created run gets `timeout = remaining window time`. If the run
  starts late, it has less time and may skip nodes.
- A run that hits its deadline while cordoning or draining fails with
  `DeadlineExceeded` and releases the in-flight node according to `onFailure`;
  pending nodes are skipped. If the deadline arrives during the final hold,
  the run succeeds with `WindowExpired` and releases the drained node.

Example: 20 nodes, 10-minute drain timeout, 15-minute hold, 2-hour window:
`20 × 25m = 500m` (8h20m), which does **not** fit. Either split the window
across pools/nights, reduce the hold, or wait for parallel maintenance.
Quiesce does not silently parallelize to meet a deadline.

Set `drain.timeout` to a value that is generous for normal evictions but below
the window duration. A timeout equal to the window duration leaves no room for
the hold and guarantees a late failure.

## Day-2 operations

### Suspend a window

```bash
kubectl patch mw sunday-workers --type=merge -p '{"spec":{"suspend":true}}'
```

An in-flight run is allowed to finish. New occurrences are skipped. Resume with
`false`; the controller computes the next future occurrence and does not
backfill the suspended period.

### Change a schedule or policy

Edit the window. The new policy applies to runs created after the change. An
in-flight run keeps the policy copy it started with. Changing `spec.nodes` does
not change an existing run's resolved node list.

Changing any part of the spec recomputes `status.nextRunTime` from the current
time, so the old schedule cannot hold the window for days. An occurrence that is
already open when the change lands is skipped rather than started under the new
policy. Suspend the window first if you need to pause without skipping.

### Inspect history

```bash
kubectl get mr -l quiesce.dev/window-uid=<uid> --sort-by=.metadata.creationTimestamp
kubectl get mr -o custom-columns=NAME:.metadata.name,WINDOW:.spec.windowName,PHASE:.status.phase,START:.status.startTime,END:.status.completionTime
```

Find the window UID with:

```bash
kubectl get mw sunday-workers -o jsonpath='{.metadata.uid}'
```

### Delete a window

Deleting a `MaintenanceWindow` deletes its runs, and their finalizers release
any nodes still cordoned, regardless of `onFailure`. If maintenance is still in
progress or a `LeaveCordoned` state must be preserved, suspend the window
instead:

```bash
kubectl patch mw sunday-workers --type=merge -p '{"spec":{"suspend":true}}'
```

Delete the window only after the runs are complete and the nodes are in the
state you want.

### Force a node release

Only do this when the run is gone or the controller cannot reconcile. First
check that the node is not being actively maintained.

```bash
# Show any node held by a run.
kubectl get nodes -o json | jq -r '
  .items[]
  | select(.metadata.annotations["quiesce.dev/held-by"] != null)
  | [.metadata.name, .metadata.annotations["quiesce.dev/held-by"], .spec.unschedulable]
  | @tsv'

# Remove a stale lease and restore scheduling.
kubectl annotate node worker-1 quiesce.dev/held-by-
kubectl uncordon worker-1
```

Removing a lease while a run is active defeats the protection against two runs
draining the same node. Prefer deleting the `MaintenanceRun` and letting its
finalizer clean up.

## Runbooks

### A run failed with `DrainFailed`

1. Inspect the node and the run:

   ```bash
   kubectl describe mr <run>
   kubectl get mr <run> -o yaml
   kubectl get events --field-selector reason=DrainFailed
   ```

2. Find the blocking PDB:

   ```bash
   kubectl get pdb -A
   kubectl describe pdb -n <namespace> <name>
   ```

   `DisruptionsAllowed: 0` means the PDB has no budget. Scale the workload up,
   wait for a healthy replica, or schedule the maintenance for a quieter time.
   Do **not** set `disableEviction: true` to "fix" this; that bypasses the
   availability contract the PDB represents.

3. If the run used `onFailure: Uncordon`, the terminal cleanup uncordons the
   node. Verify:

   ```bash
   kubectl get node <node> -o jsonpath='{.spec.unschedulable}{"\n"}'
   ```

   If the node is still cordoned after a minute, check controller logs for
   `UncordonFailed`.

4. If the run used `onFailure: LeaveCordoned`, the node stays cordoned by
   design. Complete or roll back the maintenance, then uncordon it manually or
   delete the run (deletion releases regardless of policy).

### A PDB blocks eviction repeatedly

Quiesce reports `DrainFailed` and stops after the drain timeout; it does not
retry forever. This is intentional. Options:

- Increase capacity or `minAvailable` headroom.
- Give the workload more replicas across failure domains.
- Move the window to a time when the workload can lose a replica.
- Use a maintenance-specific PDB or `maxUnavailable` policy in the workload.
- If the workload is genuinely disposable, set `force`/`deleteEmptyDirData`
  explicitly and document why.

A blocked drain usually indicates the PDB is doing its job, not that Quiesce
is broken.

### A `LeaveCordoned` run is retained past `historyLimit`

This is intentional. A failed run that still holds a cordoned node is not
pruned, because deleting it would run the finalizer and release the node,
silently overriding `LeaveCordoned`. Once the maintenance is complete, either
uncordon the node manually or delete the run to release it. The run disappears
from history at that point.

### A window is not creating runs

Check in this order:

```bash
kubectl get mw <name> -o yaml
kubectl describe mw <name>
kubectl -n quiesce-system logs deploy/quiesce --tail=100
```

- `Ready=False, reason=InvalidSchedule`: the cron, time zone, or duration is
  invalid. The condition message contains the parser error.
- `spec.suspend: true`: the phase is `Suspended`.
- `status.activeRun` is set: the previous run is still non-terminal. Fix that
  run first; overlapping runs are forbidden per window.
- `status.nextRunTime` is in the future: the window has not opened yet.
- No matching nodes: look for a `NoMatchingNodes` event. The selector may be
  wrong, or the nodes may be tainted/unlabeled.
- The controller is down or not the leader: check `/readyz`, logs, and the
  Lease `quiesce-system/quiesce.quiesce.dev`.
- The controller clock is wrong: schedules are evaluated against the
  controller's clock. Use NTP.

An occurrence that expired while the controller was down is skipped with a
`MissedSchedule` event. Quiesce never opens a window in the past.

### A run is stuck in `Draining`

1. Check the run deadline: `status.startTime + spec.timeout`.
2. Check the current node phase and message:

   ```bash
   kubectl get mr <run> -o jsonpath='{range .status.nodes[*]}{.name}{"\t"}{.phase}{"\t"}{.message}{"\n"}{end}'
   ```

3. Check controller logs and events for errors. A drain call can block until
   its timeout; the run controller is single-threaded per run, so a stuck drain
   delays that run, not other runs.
4. If the controller is crashing, fix the crash. Status is durable, so the run
   resumes from the current node.
5. If the deadline has passed and the controller is healthy, it will expire on
   the next reconcile (or when the queued work fires). Force a reconcile by
   annotating the run with a harmless annotation if needed.
6. Do not delete the run unless you intend to release its node immediately.
   Deletion runs the finalizer and uncordons nodes Quiesce cordoned.

### A node is held by another run

The node annotation contains the holding run's UID. Find it:

```bash
uid=$(kubectl get node worker-1 -o jsonpath='{.metadata.annotations.quiesce\.dev/held-by}')
kubectl get mr -o custom-columns=NAME:.metadata.name,UID:.metadata.uid,PHASE:.status.phase | grep "$uid"
```

- If the run exists and is active, let it finish or fix it.
- If the run is terminal but the lease remains, the cleanup is retrying; check
  logs for `failed to remove maintenance lease`.
- If the run no longer exists, the lease is stale (for example, the controller
  was uninstalled mid-run). Remove the annotation and uncordon only after
  verifying that the maintenance is complete.

Quiesce skips a held node with a `NodeHeld` warning event rather than waiting.

### Emergency stop

1. Suspend every window that could start a new run:

   ```bash
   kubectl get mw -o name | xargs -r -n1 kubectl patch --type=merge -p '{"spec":{"suspend":true}}'
   ```

2. Stop an active run. Deleting it triggers the finalizer, which releases the
   nodes it cordoned, regardless of `onFailure`:

   ```bash
   kubectl delete mr <run>
   ```

   If the controller is down, the finalizer cannot run and the delete hangs.
   Restore the controller first, or follow the manual release procedure above
   with care.

3. Verify every node:

   ```bash
   kubectl get nodes -o wide
   kubectl get nodes -o json | jq -r '.items[] | select(.spec.unschedulable) | .metadata.name'
   ```

4. Confirm the cause before resuming. Suspend is a pause, not a rollback; it
   does not undo a partial maintenance action.

### Controller restart or leader failover

Status is the source of truth. A new leader lists non-terminal runs and
resumes each at its persisted node phase. No manual action is required. During
a failover, in-flight kubectl drain calls are canceled; the new leader
re-issues them. Evictions already accepted by the API server are not undone.

If the controller was down longer than a run's timeout, the run expires on the
next reconcile and cleans up. If a window occurrence expired entirely, it is
skipped.

### Clock skew

- Window starts are evaluated on the controller's clock.
- Run deadlines use `status.startTime` (set by the controller) and are compared
  with the controller's clock. A backward clock jump extends a deadline; a
  forward jump expires it.
- Node conditions and kubelet timestamps are not used for scheduling.

Run NTP on control-plane and controller nodes. If you observe windows firing at
the wrong local time, check the controller pod's time zone data and clock first,
then the IANA zone name.

## Upgrades

1. Read the release notes and `CHANGELOG.md`. Before `v1.0`, minor releases may
   contain breaking API changes.
2. Back up your manifests (GitOps is ideal). Do not snapshot a live
   `MaintenanceRun` and restore it later; finish or delete in-flight runs first.
3. Apply CRDs explicitly:

   ```bash
   kubectl apply --server-side -f charts/quiesce/crds/
   ```

   For Kustomize: `kubectl apply -f config/crd/bases/`.
4. Upgrade the controller:

   ```bash
   helm upgrade quiesce charts/quiesce \
     --namespace quiesce-system \
     --set image.tag=<new-version>
   ```

5. Watch the rollout and the first run in a non-production cluster. Check the
   `Ready` conditions and the controller logs for deprecation warnings.

Rollback is the reverse: install the previous image and re-apply the previous
CRDs. CRD schema changes are usually additive; if a release removes a field,
follow its migration note rather than downgrading blindly.

### Verify a release

Release checksums and the multi-arch image are signed with Sigstore keyless
signing by the release workflow. Verification requires
[cosign](https://docs.sigstore.dev/cosign/installation/):

```bash
cosign verify-blob \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/.github/workflows/release.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  checksums.txt
sha256sum -c checksums.txt

cosign verify ghcr.io/srinivas-kona-devops/quiesce-kubernetes-operator:0.1.2 \
  --certificate-identity-regexp '^https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/.github/workflows/release.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Pin the verified digest in production:

```bash
helm upgrade quiesce charts/quiesce \
  --namespace quiesce-system \
  --set image.repository=ghcr.io/srinivas-kona-devops/quiesce-kubernetes-operator \
  --set image.digest=sha256:<verified-digest>
```

Signing proves the artifact came from this repository's release workflow; it is
not a substitute for reviewing the release notes.

## Uninstall

**Read this before deleting the release.** Deleting the CRDs deletes all
`MaintenanceWindow` and `MaintenanceRun` objects. Kubernetes does not run
custom-resource finalizers when the CRD itself is deleted, so a node can be
left cordoned and a lease annotation can be left behind.

Safe order:

1. Suspend all windows and wait for active runs to finish, or delete them and
   wait for their finalizers:

   ```bash
   kubectl get mw -o name | xargs -r -n1 kubectl patch --type=merge -p '{"spec":{"suspend":true}}'
   kubectl get mr
   # Wait until every run is Succeeded or Failed and nodes are released.
   ```

2. Verify no node is held:

   ```bash
   kubectl get nodes -o json | jq -r '
     .items[]
     | select(.metadata.annotations["quiesce.dev/held-by"] != null)
     | .metadata.name'
   ```

3. Remove the controller but keep the CRDs long enough to clean up runs:

   ```bash
   helm uninstall quiesce --namespace quiesce-system
   ```

   Helm does not delete the CRDs in `crds/`.

4. Delete remaining runs and windows, then the CRDs:

   ```bash
   kubectl delete mr --all
   kubectl delete mw --all
   kubectl delete crd maintenancewindows.quiesce.dev maintenanceruns.quiesce.dev
   ```

5. Confirm every formerly maintained node is schedulable. If maintenance is
   still in progress, leave it cordoned intentionally and record why.

`make undeploy` applies `config/default` in reverse and therefore deletes the
CRDs in one step. Do not use it on a cluster with active runs unless you accept
the risk above.

## Admission policy guardrails

The shipped `ValidatingAdmissionPolicy` bundle (`config/policy/`, enabled by
default in the Helm chart via `admissionPolicy.enabled=true` on Kubernetes 1.30+)
enforces operational limits that CRD schema validation alone cannot express:

| Guard | Default limit |
| --- | --- |
| `spec.nodes` count | 100 |
| `schedule.duration` / `spec.timeout` | 24h |
| `spec.drain.timeout` | 1h |
| `spec.holdFor` | 2h |
| `spec.drain.disableEviction` | forbidden (protects PDBs) |
| `spec.drain.force`, `deleteEmptyDirData` | require label `quiesce.dev/allow-unsafe-drain: "true"` |

Inspect the installed policies with `kubectl get validatingadmissionpolicy,validatingadmissionpolicybinding`.
Adjust the Helm values under `admissionPolicy` to change the limits, or set
`admissionPolicy.enabled=false` if your cluster provides equivalent governance.
Treat the break-glass label as a privileged control: restrict who can set it
with RBAC or an additional admission policy.

## Troubleshooting quick reference

| Symptom | Likely cause | First check |
| --- | --- | --- |
| Window `Ready=False` | Invalid cron/time zone/duration | `kubectl describe mw` condition message |
| No runs created | Suspended, active run, no matching nodes, controller down | `status`, events, logs |
| Run `Failed` / `DrainFailed` | PDB, bare pod, `emptyDir`, timeout | `kubectl describe mr`, `kubectl get pdb -A` |
| Run `Failed` / `DeadlineExceeded` | Window too short, slow drain | `status.nodes`, window duration, capacity formula |
| Node stays cordoned | `LeaveCordoned`, pre-existing cordon, uncordon error | `status.nodes[].message`, logs |
| Node skipped / `NodeHeld` | Another run's lease | node annotation, find run by UID |
| Run stuck `Pending` | Controller not running, finalizer/status issue | controller logs, `status.startTime` |
| Metrics missing | Scrape target, NetworkPolicy, non-leader replica | `/metrics`, ServiceMonitor |
| Object denied on create/update | Admission policy guardrail | `kubectl describe mw/mr` or API server error message; see [Admission policy guardrails](#admission-policy-guardrails) |

## Getting help

Open a [GitHub Discussion](https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/discussions)
with the run YAML, node state, controller version, and relevant logs. For
security issues, follow [SECURITY.md](../SECURITY.md), not a public issue.
