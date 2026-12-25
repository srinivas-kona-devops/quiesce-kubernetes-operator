# When a disruption budget blocks maintenance

A platform engineer needs to empty one worker for maintenance. A single web
replica is running there. What happens if Kubernetes refuses to evict it?

![Manual recovery versus Quiesce handling blocked and successful drains](quiesce-workflow.svg)

## Before automation

In a manual runbook, an operator checks workloads, cordons the worker and
requests a drain. If the disruption budget blocks eviction, the operator
must decide whether to restore scheduling or leave the node cordoned. This
is a conceptual baseline. The timings below come from running Quiesce.

## With Quiesce

On 25 December 2026 we installed the public 0.1.1 chart with Helm 3.16.2 in
a disposable KodeKloud K3s 1.30.0 cluster. One controller ran on a separate
worker. We disabled the controller's own disruption budget for this
single-replica lab. A separate PodDisruptionBudget protected the test pod.

The two real runs used the same target, a 20-second drain timeout,
a five-second hold and `onFailure: Uncordon`. Only the test budget changed.

| Run | What Kubernetes allowed | Result |
| --- | --- | --- |
| `lab-plan` | Preview only | Dry run succeeded without modifying nodes. |
| `lab-blocked` | One of one replicas had to stay available | Eviction timed out after 20 seconds. The original pod stayed ready and scheduling resumed. |
| `lab-allowed` | The lab budget permitted one disruption | The node drained in one second, stayed empty for five seconds and returned to service. A replacement pod became ready. |

![Recorded times for both runs and the timeout message](quiesce-timing.jpg)

The failed run is the expected safety outcome. Quiesce left the original
budget intact. We explicitly changed the lab budget before the second run.
That allowed a service interruption for the single replica. In production,
provide enough replicas and spare capacity to satisfy the application budget.

## Verify recovery

The terminal shows the retained run records after removal of the disposable
Deployment and budget. All three nodes are Ready. The target has neither a
cordon nor a Quiesce lease.

![All three nodes Ready, controller running, no remaining cordon or lease](quiesce-summary.jpg)

Use these read-only commands in a cluster with retained runs. Replace the
worker name with the node that was tested.

```sh
kubectl get maintenanceruns
kubectl get maintenancerun lab-allowed -o yaml
kubectl get node cluster1-node02 -o custom-columns='NODE:.metadata.name,CORDON:.spec.unschedulable,LEASE:.metadata.annotations.quiesce\.dev/held-by'
```

## Repeat the safety check locally

With Docker, kind, kubectl, Helm and Go installed, run `make test-e2e`
from the repository root. The [automated test](../../test/e2e/pdb_drain_test.go)
uses its own disposable kind cluster, three replicas and a spare worker.
It verifies both outcomes while allowing at most one disruption in the
second run. Its workload and timings differ from the single-replica lab.
