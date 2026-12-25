# Quiesce Helm chart

Installs the Quiesce controller: declarative, PDB-aware maintenance windows for
Kubernetes nodes.

Install from the free public OCI registry (published on each release tag):

```bash
helm upgrade --install quiesce oci://ghcr.io/srinivas-kona-devops/charts/quiesce \
  --version 0.1.2 --namespace quiesce-system --create-namespace
```

Or from a local checkout:

```bash
helm upgrade --install quiesce charts/quiesce \
  --namespace quiesce-system --create-namespace \
  --set image.repository=ghcr.io/srinivas-kona-devops/quiesce-kubernetes-operator \
  --set image.tag=0.1.2
```

Platform profiles (`values-eks.yaml`, `values-gke.yaml`, `values-aks.yaml`) and
the [EKS/GKE/AKS guide](https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/blob/main/docs/platforms.md) cover free open-source
deployment on managed clouds. The chart requires Kubernetes 1.28+ (1.30+ for
the admission policy bundle) and installs two cluster-scoped CRDs. Helm
installs CRDs from `crds/` on install but does not upgrade them; apply the CRDs
explicitly before upgrading the chart. See the
[operations guide](https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/blob/main/docs/operations.md) for upgrades, monitoring, and a
safe uninstall procedure.

## Test results

[See the K3s walkthrough](https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/blob/main/docs/demo/README.md)
for the dry run, a blocked eviction and automatic restoration of scheduling.

## Values

| Value | Default | Description |
| --- | --- | --- |
| `replicaCount` | `2` | Controller replicas. Leader election keeps one active. |
| `image.repository` | `ghcr.io/srinivas-kona-devops/quiesce-kubernetes-operator` | Image repository. |
| `image.tag` | chart `appVersion` | Image tag. Ignored when `image.digest` is set. |
| `image.digest` | empty | Image digest (`sha256:...`); takes precedence over the tag. |
| `image.pullPolicy` | `IfNotPresent` | Image pull policy. |
| `imagePullSecrets` | `[]` | Pull secrets for private registries. |
| `leaderElection` | `true` | Enable leader election. Keep enabled with multiple replicas. |
| `extraArgs` | `--zap-log-level=info` | Additional manager flags. |
| `metrics.bindAddress` | `:8080` | Metrics listen address. |
| `metrics.service.enabled` | `true` | Create a metrics Service. |
| `metrics.serviceMonitor.enabled` | `false` | Create a Prometheus Operator ServiceMonitor. |
| `healthProbe.bindAddress` | `:8081` | Health probe listen address. |
| `serviceAccount.create` | `true` | Create a ServiceAccount. |
| `serviceAccount.annotations` | `{}` | ServiceAccount annotations (for example IRSA). |
| `rbac.create` | `true` | Create ClusterRole/Role and bindings. |
| `admissionPolicy.enabled` | `true` | Install ValidatingAdmissionPolicy guardrails (Kubernetes 1.30+). |
| `admissionPolicy.maxNodes` | `100` | Maximum nodes in `spec.nodes`. |
| `admissionPolicy.maxWindowDuration` / `maxRunTimeout` | `24h` | Maximum window and run durations. |
| `admissionPolicy.maxDrainTimeout` / `maxHoldFor` | `1h` / `2h` | Maximum per-drain timeout and hold. |
| `podAnnotations` / `podLabels` | `{}` | Extra pod metadata. |
| `podSecurityContext` | non-root, `RuntimeDefault` | Pod security context. |
| `securityContext` | no capabilities, read-only root | Container security context. |
| `resources` | 100m/128Mi requests, 500m/256Mi limits | Controller resources. |
| `nodeSelector` / `tolerations` / `affinity` | empty | Scheduling constraints. |
| `topologySpreadConstraints` | `[]` | Topology spread constraints. |
| `priorityClassName` | empty | Priority class for the controller. |
| `podDisruptionBudget.enabled` | `true` | Protect the controller during drains. |
| `podDisruptionBudget.maxUnavailable` | `1` | Controller replicas that may be evicted at once. |
| `podDisruptionBudget.minAvailable` | empty | When set, rendered instead of `maxUnavailable`. |

## CRDs

The CRDs are in [`crds/`](crds/). Manage them with `kubectl apply --server-side`
before a chart upgrade. Deleting a CRD bypasses custom-resource finalizers and
can leave nodes cordoned; read the uninstall section of the operations guide
first.

## License

Apache-2.0.


## Reading the run history

In this Quiesce 0.1.1 K3s test, `lab-blocked` failed because the application
budget protected its only replica. Quiesce restored scheduling after the
timeout. The worker is Ready and has no remaining cordon or lease.

![Run outcomes and worker recovery](https://raw.githubusercontent.com/srinivas-kona-devops/quiesce-kubernetes-operator/86c0beded2c71f0e404c5faeb7387f5bb09bb43d/docs/demo/quiesce-summary.jpg)

We allowed disruption only for the disposable workload before running
`lab-allowed`. The timestamps show a one-second drain and five-second hold.
The test allowed downtime.

![Drain and release timestamps](https://raw.githubusercontent.com/srinivas-kona-devops/quiesce-kubernetes-operator/86c0beded2c71f0e404c5faeb7387f5bb09bb43d/docs/demo/quiesce-timing.jpg)
