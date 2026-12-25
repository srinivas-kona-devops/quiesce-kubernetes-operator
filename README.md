<div align="center">
  <img src="docs/logo.svg" alt="Quiesce logo" width="112" />
  <h1>Quiesce</h1>
  <p><strong>Planned node maintenance for Kubernetes.<br/>Declarative, PDB-aware, auditable.</strong></p>
  <p>
    <a href="LICENSE"><img alt="License: Apache-2.0" src="https://img.shields.io/badge/license-Apache--2.0-blue.svg"></a>
    <img alt="Status: alpha" src="https://img.shields.io/badge/status-alpha-orange.svg">
    <img alt="Kubernetes 1.28+" src="https://img.shields.io/badge/Kubernetes-1.28%2B-326CE5.svg">
    <img alt="Go 1.27+" src="https://img.shields.io/badge/Go-1.27%2B-00ADD8.svg">
    <a href="https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/actions/workflows/ci.yml/badge.svg"></a>
    <a href="https://www.bestpractices.dev/en/projects/18692"><img alt="OpenSSF Best Practices assessment" src="https://www.bestpractices.dev/projects/18692/badge"></a>
    <a href="https://artifacthub.io/packages/helm/quiesce/quiesce"><img alt="Artifact Hub" src="https://img.shields.io/endpoint?url=https://artifacthub.io/badge/repository/quiesce"></a>
    <a href="https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/pkgs/container/quiesce-kubernetes-operator"><img alt="GHCR image" src="https://img.shields.io/badge/GHCR-controller-24292f?logo=github"></a>
    <a href="https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/srinivas-kona-devops/quiesce-kubernetes-operator"></a>
  </p>
</div>

> **Status: alpha (`v0.1.2`).** The API may change before `v1`. Quiesce is an
> independent Apache-2.0 project and is **not** a CNCF project. All artifacts are
> open source and hosted for free on public GHCR (see
> [Deploying on EKS, GKE, and AKS](#deploying-on-eks-gke-and-aks)).

Quiesce (pronounced *kwē-ES*) is a Kubernetes operator that turns planned node
maintenance from a runbook of imperative `kubectl` commands into a **declarative,
reviewable, auditable API**. Schedule a change window, select nodes, cordon and
drain them one at a time through the Eviction API (so PodDisruptionBudgets are
honored), hold each node empty for a bounded period while another system patches
or reboots it, then uncordon — or restore capacity automatically on failure.

```yaml
apiVersion: quiesce.dev/v1alpha1
kind: MaintenanceWindow
metadata:
  name: sunday-workers
spec:
  schedule:
    cron: "0 2 * * 0"          # every Sunday at 02:00
    timeZone: Europe/Berlin
    duration: 2h               # hard upper bound for the run
  nodeSelector:
    matchLabels:
      node-role.kubernetes.io/worker: ""
  holdFor: 15m                 # leave each node empty while it is upgraded
  drain:
    timeout: 15m
    ignoreAllDaemonSets: true
  onFailure: Uncordon
```

[See the before-and-after diagram and live K3s results](docs/demo/README.md)
for a blocked eviction and a successful drain.

## Problem statement

> **Kubernetes provides safe primitives (`cordon`, `drain`, `Eviction API`,
> `PodDisruptionBudgets`) but no declarative, durable controller that composes
> them into a scheduled, bounded, auditable maintenance operation.** Platform
> teams still run imperative runbooks or CronJobs calling `kubectl drain`:
> check the change calendar → pick a node → cordon → drain → wait for the OS
> team to patch or reboot → uncordon → update the ticket.
>
> Every step has a failure mode: a forgotten `uncordon` silently removes
> capacity; `--force` or `delete-emptydir-data` destroys bare pods or local data;
> a PDB-blocked eviction loops forever or overruns the change window; a restart
> loses track of which node was cordoned; overlapping runs drain multiple nodes
> at once; and nothing produces a reliable audit record.

| Need | Existing tool | What was missing |
| --- | --- | --- |
| PDB-aware node drain | `kubectl drain` | Imperative; no schedule, hold, audit trail, or crash recovery. |
| Scheduled reboots | [Kured](https://github.com/kubereboot/kured) | Reboot agent, not a window/drain orchestrator with run history. |
| Machine lifecycle | [Cluster API](https://cluster-api.sigs.k8s.io/) | Replaces machines; no app-aware, PDB-bound maintenance windows. |
| Node maintenance CRs | [medik8s/node-maintenance-operator](https://github.com/medik8s/node-maintenance-operator) | Taint-based maintenance; no cron windows, hold phase, or run history. |
| GitOps | Argo CD, Flux | Applies objects; does not execute multi-step node maintenance. |

## The fix Quiesce provides

| Problem | Implementation |
| --- | --- |
| No declarative schedule or window | `MaintenanceWindow` CRD: cron + IANA time zone + window duration, `suspend`, `historyLimit` |
| Imperative, unauditable drain | `MaintenanceRun` CRD: one bounded run per occurrence with per-node phases, timestamps, `Ready`/`Completed` conditions, events, metrics, and retained history |
| PDB bypass and accidental data loss | Conservative `DrainSpec` defaults + `k8s.io/kubectl/pkg/drain` (Eviction API, DaemonSet filtering); `force`, `deleteEmptyDirData`, and `disableEviction` are explicit opt-ins; CEL rejects empty node selectors |
| Unbounded blast radius and overruns | Sequential one-node-at-a-time state machine, per-drain timeout, and a run deadline bounded by the remaining window time |
| Restart stranding cordoned nodes | Intent persisted before every disruptive action, finalizer cleanup, and terminal release retries |
| Overlapping drains / admin cordons | Advisory `quiesce.dev/held-by` node lease and `AlreadyCordoned` protection |
| No bounded hold / recovery | `holdFor`, `onFailure: Uncordon \| LeaveCordoned`, dry-run plans, and owner-reference garbage collection |

Quiesce deliberately stops at *"this node is empty and will stay empty for N
minutes"* and composes with Kured, Cluster API, OS patch pipelines, GPU driver
operators, and GitOps. See [docs/design.md](docs/design.md) and
[docs/cncf-gap-analysis.md](docs/cncf-gap-analysis.md) for the full rationale.

## What happens when a drain is blocked?

These screenshots show Quiesce 0.1.1 on a three-node KodeKloud K3s cluster.
The lab used shorter timeouts than the weekly schedule above.

**1. Check the worker after a blocked drain.** The preview changed no nodes.
In `lab-blocked`, the only web replica had to stay available. Kubernetes
refused eviction. After 20 seconds Quiesce marked the run as failed and
restored scheduling. All three nodes were Ready. The target had no cordon
or remaining Quiesce lease.

![Run history, controller status and recovered worker](https://raw.githubusercontent.com/srinivas-kona-devops/quiesce-kubernetes-operator/86c0beded2c71f0e404c5faeb7387f5bb09bb43d/docs/demo/quiesce-summary.jpg)

**2. Compare the timestamps.** For `lab-allowed`, we explicitly changed
the disposable workload’s disruption budget to allow eviction. The drain
took one second. Five seconds later Quiesce released the worker. A replacement
pod became ready. This single-replica test allowed downtime.

![Blocked eviction timeout and successful drain and release times](https://raw.githubusercontent.com/srinivas-kona-devops/quiesce-kubernetes-operator/86c0beded2c71f0e404c5faeb7387f5bb09bb43d/docs/demo/quiesce-timing.jpg)

## Features

- **Scheduled windows** — standard five-field cron (plus descriptors), IANA time
  zones, explicit window duration, suspend, and missed-occurrence handling.
- **Safe node selection** — explicit ordered list or non-empty label selector;
  an empty selector that would target every node is rejected by CEL.
- **PDB-aware sequential drain** — cordon and evict one node at a time using the
  `kubectl drain` library, so blast radius is at most one node.
- **Bounded execution** — per-drain timeout, whole-run deadline, and a hold
  period that cannot overrun the maintenance window.
- **Crash-safe state machine** — every disruptive action is preceded by a
  persisted intent; a controller restart resumes from status without stranding a
  node. A finalizer releases nodes on deletion.
- **Pre-cordoned node protection & node lease** — never uncordons a node that was
  already unschedulable; an advisory `quiesce.dev/held-by` annotation prevents
  two Quiesce runs from draining the same node concurrently.
- **Dry runs & audit trail** — validate the resolved plan without touching nodes;
  every run records per-node timestamps, `Ready` / `Completed` conditions,
  Kubernetes events, bounded history, and Prometheus metrics.
- **Failure policy** — `Uncordon` (default) restores capacity on failure;
  `LeaveCordoned` keeps a failed node out of service intentionally.

## How it works

```mermaid
flowchart LR
    A[MaintenanceWindow<br/>cron + policy] -->|one run per occurrence| B[MaintenanceRun<br/>bounded execution]
    B --> C{For each node,<br/>in order}
    C --> D[Cordon]
    D --> E[Drain<br/>eviction API / PDB]
    E --> F[Hold<br/>holdFor]
    F --> G[Uncordon]
    G --> C
    C -->|done| H[(Status, events,<br/>metrics, history)]
    E -->|PDB timeout / error| I[Fail + release<br/>blast radius = 1 node]
    C -->|window deadline| J[Expire + release<br/>remaining nodes skipped]
```

Two cluster-scoped CRDs: `MaintenanceWindow` (recurring schedule and policy)
creates one `MaintenanceRun` (bounded execution with per-node status) per
occurrence. Runs can also be created directly for one-off operations.

## Quick start

**Prerequisites:** Kubernetes 1.28+, `kubectl` 1.28+, Docker, Go 1.27+ (for
building), and Helm 3.14+ *or* `make` + Kustomize.

### 1. Get the source and build the image

```bash
git clone https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator.git
cd quiesce-kubernetes-operator

docker build -t quiesce:dev .
# For a local kind cluster:
# kind load docker-image quiesce:dev --name quiesce
```

### 2. Install the operator

With Helm:

```bash
helm upgrade --install quiesce charts/quiesce \
  --namespace quiesce-system --create-namespace \
  --set image.repository=quiesce --set image.tag=dev
```

Or with Kustomize:

```bash
make deploy IMG=quiesce:dev
```

### 3. Validate with a dry run, then schedule maintenance

```bash
# Dry run first: resolves nodes and reports the plan without modifying anything.
kubectl apply -f - <<'EOF'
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
  dryRun: true
EOF

kubectl get maintenancewindows
kubectl get maintenanceruns -w
```

Once the plan looks right, set `spec.dryRun: false` or apply the full sample:

```bash
kubectl apply -f config/samples/quiesce_v1alpha1_maintenancewindow.yaml
kubectl get mw
kubectl get mr
kubectl describe maintenancerun <run-name>
```

### 4. One-off maintenance

```bash
kubectl apply -f - <<'EOF'
apiVersion: quiesce.dev/v1alpha1
kind: MaintenanceRun
metadata:
  name: canary-worker-1
spec:
  nodes: [worker-1]
  holdFor: 30m
  timeout: 1h
  drain:
    timeout: 10m
EOF
```

For a full local kind walkthrough — including a Deployment with a real
PodDisruptionBudget — see [examples/README.md](examples/README.md).

## Deploying on EKS, GKE, and AKS

Everything needed for production deployment is **open source and free of cost**:

| Artifact | Free public location |
| --- | --- |
| Multi-arch controller image | `ghcr.io/srinivas-kona-devops/quiesce-kubernetes-operator:0.1.2` |
| OCI Helm chart | `oci://ghcr.io/srinivas-kona-devops/charts/quiesce` |
| Platform value profiles | `charts/quiesce/values-{eks,gke,aks}.yaml` |

See [GHCR publishing, authentication and verification](docs/ghcr.md).

Both artifacts are published by `.github/workflows/release.yml` on every `v*`
tag. No paid registry, commercial operator, or cloud IAM role is needed.

```bash
helm upgrade --install quiesce oci://ghcr.io/srinivas-kona-devops/charts/quiesce \
  --version 0.1.2 --namespace quiesce-system --create-namespace \
  -f charts/quiesce/values-eks.yaml   # or values-gke.yaml / values-aks.yaml
```

Each profile enables leader election, 2 replicas, a PodDisruptionBudget, zone
spread, and the `ValidatingAdmissionPolicy` bundle. Platform-specific notes,
open-source observability (Prometheus + ServiceMonitor), and air-gapped mirroring
are in [docs/platforms.md](docs/platforms.md).

## Safety model

| Behavior | Default | Why |
| --- | --- | --- |
| Nodes per active step | 1, sequential | Limits blast radius to one node. |
| Eviction mechanism | Eviction API | PodDisruptionBudgets are enforced. |
| DaemonSet pods | Ignored | They cannot be evicted; they restart with the node. |
| Bare / unmanaged pods | Not force-deleted | `force` must be set explicitly. |
| `emptyDir` data | Preserved | `deleteEmptyDirData` must be set explicitly. |
| Node selection | Explicit list or non-empty selector | An empty selector is rejected by CEL. |
| Pre-cordoned nodes | Drained, never uncordoned | Quiesce never undoes an administrator's decision. |
| Window overrun | Deadline enforced | Pending nodes are skipped; held nodes are released. |
| Failure | Uncordon | Failed maintenance should not silently remove capacity. |
| Stuck PDB | Drain timeout + run failure | No infinite reconciliation loop. |
| Controller restart | State resumed from status | Phases are persisted before actions. |
| Window deletion | Owner references + run finalizer | Deleting a window deletes its runs, and their finalizers release nodes regardless of `onFailure`. Suspend instead if you need to preserve a held state. |

Quiesce needs cluster-wide permissions for nodes, pods, and evictions. It does
**not** run privileged containers, mount host paths, or write to nodes beyond
`spec.unschedulable`. See [SECURITY.md](SECURITY.md) for the threat model.

## API and observability

| Resource | Scope | Purpose |
| --- | --- | --- |
| [`MaintenanceWindow`](docs/api.md#maintenancewindow) | Cluster | Recurring schedule, node selection, drain policy, history (`mw`). |
| [`MaintenanceRun`](docs/api.md#maintenancerun) | Cluster | One bounded execution with per-node status (`mr`). |

Prometheus metrics are exposed on `:8080/metrics`:

| Metric | Type | Labels |
| --- | --- | --- |
| `quiesce_runs_total` | counter | `result` |
| `quiesce_run_duration_seconds` | histogram | `result` |
| `quiesce_nodes_drained_total` | counter | — |
| `quiesce_node_drain_duration_seconds` | histogram | — |
| `quiesce_window_next_run_timestamp_seconds` | gauge | `window` |

Every run emits normal and warning events; `.status.conditions` answer the
question *"did this actually complete?"* See [docs/operations.md](docs/operations.md)
for alert rules and runbooks.

## Development and testing

```bash
make help              # all targets
make verify            # fmt-check, vet, unit tests (-race), build
make test              # unit tests with race detector and coverage
make test-integration  # envtest: real API server + CRDs + CEL + admission policies
make test-e2e          # kind E2E with a real PDB blocking then allowing a drain
make manifests         # regenerate DeepCopy, CRDs, RBAC, Helm CRDs
make lint              # golangci-lint (if installed)
make helm-lint         # helm lint charts/quiesce
```

CI runs formatting, vet, unit tests, envtest integration tests, golangci-lint,
manifest regeneration checks, Helm lint/render, and `govulncheck` on every push
and pull request. Read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a PR;
design proposals live in [docs/proposals](docs/proposals).

## Documentation

- [Design and invariants](docs/design.md)
- [API reference](docs/api.md)
- [Operations guide](docs/operations.md)
- [EKS / GKE / AKS deployment guide](docs/platforms.md)
- [FAQ](docs/faq.md)
- [Roadmap](ROADMAP.md)
- [CNCF landscape gap analysis](docs/cncf-gap-analysis.md) and
  [draft Sandbox application](docs/cncf-sandbox-application.md) *(not submitted)*
- [Helm chart](charts/quiesce/README.md)

## Community

- [Code of Conduct](CODE_OF_CONDUCT.md) (CNCF Community Code of Conduct)
- [Governance](GOVERNANCE.md) and [maintainers](MAINTAINERS.md)
- [Security policy](SECURITY.md) and [support](SUPPORT.md)
- [GitHub Discussions](https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/discussions)
  and [Issues](https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/issues)

Quiesce is built in the open with the hope of becoming a CNCF Sandbox project,
but is not affiliated with or endorsed by the CNCF.

## License

Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
