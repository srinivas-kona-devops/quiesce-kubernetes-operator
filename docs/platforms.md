# Deploying Quiesce on EKS, GKE, and AKS

All artifacts and tooling in this guide are **open source and free of cost**:

| Artifact / tool | Free public host | License / cost |
| --- | --- | --- |
| Controller container image (`linux/amd64`, `linux/arm64`) | `ghcr.io/srinivas-kona-devops/quiesce-kubernetes-operator` | GHCR public packages free; Apache-2.0 |
| Helm chart (OCI artifact) | `oci://ghcr.io/srinivas-kona-devops/charts/quiesce` | GHCR public packages free; Apache-2.0 |
| `helm`, `kubectl`, `kind`, Prometheus, Kured, Cluster API, Argo CD | Upstream open-source projects | Free / permissive licenses |
| Release signatures and provenance | Sigstore keyless (`cosign`) | Free public transparency log |

Quiesce needs **no paid registry, no commercial operator, and no cloud IAM
roles**: it authenticates through its in-cluster `ServiceAccount` and uses
standard Kubernetes RBAC to update nodes and create evictions.

## Prerequisites

- Kubernetes 1.30+ recommended (1.28+ works, but the admission policy bundle
  requires 1.30+ for `ValidatingAdmissionPolicy`).
- `kubectl` and `helm` 3.14+ installed.
- Cluster admin access to install CRDs, RBAC, and the controller Deployment.
- Cloud CLI (`aws`, `gcloud`, or `az`) only to obtain kubeconfig — all are free.

## Install from the free OCI chart

The profiles use the chart appVersion. If you copied a profile from an
earlier release, remove its old `image.tag` override or update it deliberately.
Check any `image.digest` override too, since a digest takes precedence.

Published on each `v*` release tag by `.github/workflows/release.yml`.

```bash
# Amazon EKS
helm upgrade --install quiesce oci://ghcr.io/srinivas-kona-devops/charts/quiesce \
  --version 0.1.2 --namespace quiesce-system --create-namespace \
  -f charts/quiesce/values-eks.yaml

# Google GKE
helm upgrade --install quiesce oci://ghcr.io/srinivas-kona-devops/charts/quiesce \
  --version 0.1.2 --namespace quiesce-system --create-namespace \
  -f charts/quiesce/values-gke.yaml

# Azure AKS
helm upgrade --install quiesce oci://ghcr.io/srinivas-kona-devops/charts/quiesce \
  --version 0.1.2 --namespace quiesce-system --create-namespace \
  -f charts/quiesce/values-aks.yaml
```

To install from a local checkout instead (for example before a release or in
an air-gapped environment):

```bash
helm upgrade --install quiesce charts/quiesce \
  --namespace quiesce-system --create-namespace \
  --set image.repository=quiesce --set image.tag=dev \
  -f charts/quiesce/values-eks.yaml
```

For air-gapped clusters, mirror the multi-arch image to your own registry
(open-source [Harbor](https://goharbor.io/) works well) and set
`image.repository` and `image.digest`. Pin by digest for production.

## Platform notes

### Amazon EKS

- **IAM:** no IRSA role is required. Quiesce calls only the Kubernetes API.
- **Node pools:** label managed node group or Karpenter nodes (for example
  `node-role.kubernetes.io/worker: ""` or `pool=workers`) and reference the
  label in `MaintenanceWindow.spec.nodeSelector`.
- **Integration:** pair with open-source [Kured](https://github.com/kubereboot/kured)
  (reboot during `holdFor`) or [Cluster API](https://cluster-api.sigs.k8s.io/)
  / Karpenter for machine replacement.
- **Availability:** `replicaCount: 2`, leader election, a PDB
  (`maxUnavailable: 1`), and zone spread are set in `values-eks.yaml`.

### Google GKE

- **Identity:** no Workload Identity binding is required.
- **Standard clusters:** scheduled `MaintenanceWindow`s work as documented.
- **Autopilot:** GKE manages node upgrades; use one-off `MaintenanceRun`s for
  controlled holds rather than recurring full-pool schedules.
- **Release channels:** keep `admissionPolicy.enabled=true` to prevent unsafe
  drain options regardless of channel.

### Azure AKS

- **Identity:** no managed identity or workload identity binding is required.
- **Node pools:** target labeled pools; exclude system pool nodes that host the
  Quiesce controller unless `replicaCount >= 2` and the PDB are retained.
- **Integration:** pair with an open-source OS patch/reboot agent during the
  `holdFor` window.

## Verify the installation

```bash
kubectl -n quiesce-system rollout status deployment/quiesce
kubectl get validatingadmissionpolicy | grep quiesce
kubectl get crd | grep quiesce.dev

# Safe first step: dry run resolves the node list without touching any node.
kubectl apply -f config/samples/quiesce_v1alpha1_maintenancewindow.yaml
kubectl get mw
kubectl get mr
```

See [operations.md](operations.md) for alert rules, runbooks, break-glass
policy, and the safe uninstall procedure (delete runs and windows before CRDs
so finalizers can release nodes).

## Open-source observability

Enable the `ServiceMonitor` when the open-source
[kube-prometheus-stack](https://github.com/prometheus-community/helm-charts)
is installed:

```bash
helm upgrade --install quiesce oci://ghcr.io/srinivas-kona-devops/charts/quiesce \
  --version 0.1.2 --namespace quiesce-system \
  -f charts/quiesce/values-eks.yaml \
  --set metrics.serviceMonitor.enabled=true
```

No commercial monitoring SaaS is required; see [operations.md](operations.md)
for example Prometheus alert rules.
