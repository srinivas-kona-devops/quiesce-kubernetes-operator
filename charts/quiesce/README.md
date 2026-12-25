# Quiesce Helm chart

Installs the Quiesce controller: declarative, PDB-aware maintenance windows for
Kubernetes nodes.

```bash
helm upgrade --install quiesce charts/quiesce \
  --namespace quiesce-system --create-namespace \
  --set image.repository=ghcr.io/srinivas-kona-devops/quiesce-kubernetes-operator \
  --set image.tag=0.1.0
```

The chart requires Kubernetes 1.28+ and installs two cluster-scoped CRDs. Helm
installs CRDs from `crds/` on install but does not upgrade them; apply the CRDs
explicitly before upgrading the chart. See the
[operations guide](../../docs/operations.md) for upgrades, monitoring, and a
safe uninstall procedure.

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
