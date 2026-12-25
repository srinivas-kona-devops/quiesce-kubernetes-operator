# Examples

The manifests in [`config/samples`](../config/samples) are the canonical
starting points:

- [`quiesce_v1alpha1_maintenancewindow.yaml`](../config/samples/quiesce_v1alpha1_maintenancewindow.yaml)
  schedules a recurring window over labeled worker nodes.
- [`quiesce_v1alpha1_maintenancerun.yaml`](../config/samples/quiesce_v1alpha1_maintenancerun.yaml)
  runs a one-off maintenance operation on explicit nodes.

## Local cluster walkthrough

Create a four-node [kind](https://kind.sigs.k8s.io/) cluster:

```bash
kind create cluster --config examples/kind-config.yaml
kubectl label node \
  "$(kind get nodes --name quiesce | grep worker | head -n1)" \
  "$(kind get nodes --name quiesce | grep worker | sed -n 2p)" \
  "$(kind get nodes --name quiesce | grep worker | sed -n 3p)" \
  pool=workers
```

Install the operator from the local chart:

```bash
docker build -t quiesce:dev .
kind load docker-image quiesce:dev --name quiesce

helm upgrade --install quiesce charts/quiesce \
  --namespace quiesce-system --create-namespace \
  --set image.repository=quiesce \
  --set image.tag=dev \
  --set replicaCount=1
```

Deploy a workload with a PodDisruptionBudget so the drain has something to
respect:

```bash
kubectl create deployment web --image=nginx:1.27 --replicas=6
kubectl create pdb web --selector=app=web --min-available=4
```

Create a dry-run window first, then inspect the plan:

```bash
kubectl apply -f - <<'EOF'
apiVersion: quiesce.dev/v1alpha1
kind: MaintenanceWindow
metadata:
  name: kind-demo
spec:
  schedule:
    cron: "*/5 * * * *"
    timeZone: UTC
    duration: 20m
  nodeSelector:
    matchLabels:
      pool: workers
  holdFor: 2m
  dryRun: true
  drain:
    timeout: 5m
    ignoreAllDaemonSets: true
EOF

kubectl get maintenancewindows
kubectl get maintenanceruns -w
```

Once the dry run looks correct, set `spec.dryRun: false`, or create a
one-off run for a single node:

```bash
kubectl apply -f config/samples/quiesce_v1alpha1_maintenancerun.yaml
kubectl describe maintenancerun canary-worker-1
```

Delete the cluster when finished:

```bash
kind delete cluster --name quiesce
```
