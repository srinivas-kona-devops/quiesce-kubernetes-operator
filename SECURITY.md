# Security Policy

Quiesce intentionally holds a cluster-wide credential that can cordon and
evict workloads. Treat it as a privileged platform component.

## Supported versions

| Version | Supported |
| --- | --- |
| `0.1.x` | Yes (best effort while alpha) |
| `< 0.1` | No |

Before `v1.0`, only the latest release receives security fixes. After `v1.0`,
the latest two minor releases will receive fixes for at least 90 days.

## Reporting a vulnerability

**Do not open a public issue.** Use GitHub's private vulnerability reporting:

1. [Report a vulnerability privately](https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/security/advisories/new).
2. Select the affected release and component.
3. Include the affected version, a reproduction, the impact, and any suggested
   mitigation.

If you cannot use GitHub, email the maintainers listed in
[MAINTAINERS.md](MAINTAINERS.md) through the contact address on their GitHub
profile. Encrypt sensitive details if possible.

### What to expect

- Acknowledgement within **2 business days**.
- Triage and severity assessment within **7 business days**.
- A fix or mitigation plan within **30 days** for high severity issues.
- Immediate priority for suspected critical issues, with the targets below.
- Coordinated disclosure within **90 days** of the report, or sooner by
  agreement. We will credit reporters unless they prefer to remain anonymous.
- A GitHub Security Advisory and a patched release. If the issue is already
  public, we will publish a mitigation as soon as possible.

Please give us a reasonable opportunity to fix the issue before publishing
details. We will not pursue legal action against good-faith research that
follows this policy and does not access data or systems it does not own.

## Critical vulnerability response

For a credible report of critical impact, start a private advisory and
assign a maintainer immediately. Measure elapsed time from the first
report, including weekends. These are response targets for the volunteer
team.

- Within 24 hours, acknowledge the report, assess the affected versions
  and identify a safe workaround or containment step.
- Aim to ship a tested fix within seven calendar days. Expedite actively
  exploited issues. If the target is at risk, escalate to all maintainers,
  document the blocker privately and update the reporter daily until fixed.
- Add a regression test, review the patch privately and verify the fixed
  release on a disposable cluster. Coordinate disclosure with the reporter.
  Publish the affected versions, upgrade instructions and any residual risk.

Record receipt, acknowledgement, mitigation, release and disclosure times
in UTC in the private advisory. A workaround does not end the time-to-fix
measurement. After disclosure, link the advisory and patched release in
the changelog and review any missed target.

## Threat model

### Assets

- Cluster capacity and workload availability.
- Node schedulability state.
- PodDisruptionBudget guarantees.
- The controller's service account token and image supply chain.

### Trust boundaries

| Boundary | Trust assumption |
| --- | --- |
| Kubernetes API server | Trusted; enforces authentication, authorization, admission, and PDBs. |
| `MaintenanceWindow` / `MaintenanceRun` authors | Trusted platform engineers. Anyone who can create or update these resources can schedule a drain. |
| Nodes and kubelets | Cluster infrastructure; assumed healthy but not trusted with secrets. |
| Container image | Built from this repository by CI; verify the digest before production use. |
| External maintenance systems | Out of scope. Quiesce only leaves the node empty and cordoned; it does not invoke them. |

### Primary risks and mitigations

| Risk | Mitigation |
| --- | --- |
| A user drains nodes they should not control | Kubernetes RBAC on the CRDs is the boundary. Restrict `create`/`update` on `maintenancewindows` and `maintenanceruns` to the platform team. |
| A malicious run sets a huge node list | The shipped `ValidatingAdmissionPolicy` bundle caps `spec.nodes` (100), run/window timeouts (24h), drain timeout (1h), and hold (2h); `config/policy/` and the Helm chart install it by default on Kubernetes 1.30+. |
| PDBs are bypassed | `disableEviction` defaults to `false` and the admission policy forbids `true`; `force` / `deleteEmptyDirData` require the `quiesce.dev/allow-unsafe-drain=true` break-glass label. Quiesce uses the Eviction API otherwise. |
| A run is left holding a node forever | `timeout` is required by default (`1h`) and enforced; the run fails and releases nodes according to `onFailure`. |
| A controller bug uncordons an administrator's node | Pre-existing cordons are recorded and never auto-uncordoned, including on deletion. |
| Two runs drain the same node | A node annotation lease is acquired with optimistic concurrency; a conflicting run skips the node. The lease is advisory, not a security control. |
| Stolen service account token | The controller has cluster-wide node and pod permissions. Use short-lived tokens, audit logs, and a dedicated namespace; do not run it with a human's credentials. |
| Supply-chain compromise | Multi-stage builds, pinned tool versions, dependency updates, CodeQL, OpenSSF Scorecard, and signed release checksums. Verify image digests in production. |
| Metrics leak topology | Metrics expose window names and aggregate counts, not pod contents. Restrict the metrics endpoint with a NetworkPolicy or authenticated proxy. |
| CRD deletion strands nodes | Deleting a CRD bypasses custom-resource finalizers. Always delete windows and runs, and verify nodes are released, before uninstalling. |

### Out of scope

- Vulnerabilities in Kubernetes, the container runtime, or the operating system.
- The security of third-party reboot, patch, or upgrade systems.
- Denial of service by someone who already has cluster-admin.
- Physical access to nodes.

## Hardening checklist

- Install into a dedicated namespace with Pod Security `restricted`.
- Run the controller as non-root with a read-only root filesystem and no
  capabilities (the provided manifests do this).
- Restrict CRD write access to a platform team; give application teams
  read-only access.
- Pin the image by digest and verify the release checksum.
- Enable Kubernetes audit logging for `quiesce.dev` resources and evictions.
- Keep the shipped `ValidatingAdmissionPolicy` bundle enabled (`config/policy/`,
  or `admissionPolicy.enabled=true` in Helm) and protect the
  `quiesce.dev/allow-unsafe-drain` label with RBAC if you use the break-glass
  escape hatch.
- Protect the metrics endpoint with a NetworkPolicy.
- Monitor failed runs and window drift (see [docs/operations.md](docs/operations.md)).
- Keep `onFailure: Uncordon` unless a failed maintenance procedure must leave
  the node unschedulable.

## Dependency and release security

- Go modules are pinned in `go.sum`; Dependabot opens weekly update pull
  requests.
- CI runs `go vet`, the race detector, envtest, CodeQL, and `govulncheck`.
- Release archives include SHA-256 checksums. Container images are published
  to GHCR with provenance attestations where the builder supports them.
- The project aims to complete an OpenSSF Best Practices badge and a third-party
  security audit before `v1.0`.
