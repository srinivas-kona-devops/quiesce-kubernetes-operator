# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Nothing yet.

## [0.1.2]

### Fixed

- EKS, GKE and AKS profiles inherit the chart appVersion. Earlier profiles
  pinned the controller to 0.1.0. Check saved values for stale image overrides.
- Include the Helm README in the published archive and verify it in CI.

### Added

- A K3s walkthrough of blocked eviction, automatic recovery and successful drain.
- Weekly anonymous registry checks and vulnerability scans for both Linux architectures.
- Tests for drain safety, scheduled retries and API defaults, with cross-package coverage.
- Maintainer guidance for issue triage and critical vulnerability response.

### Security

- Pin the build and runtime images by digest and narrow workflow permissions.

## [0.1.1] - 2026-12-25

### Fixed

- Allow the drain helper to read DaemonSet ownership before skipping managed pods.
- Keep the test controller off the drain target and allow replacement pods on a spare worker.

### Added

- Artifact Hub chart metadata and automated publication of the repository ID.
- Public GHCR checks for the chart, rendered image tag and both Linux architectures.

## [0.1.0] - 2026-12-08

The first alpha release. The API may change before `v1.0`; pin a version and
read the release notes before upgrading.

### Added

- `MaintenanceWindow` and `MaintenanceRun` cluster-scoped CRDs in the
  `quiesce.dev/v1alpha1` group.
- Cron scheduling with IANA time zones, window durations, suspension, and
  missed-occurrence handling.
- Sequential cordon, drain, hold, and release state machine with a persisted
  intent before every disruptive action.
- Eviction-API draining that honors PodDisruptionBudgets, with opt-in overrides
  for force deletion, emptyDir data, and direct eviction.
- Per-node hold periods, whole-run deadlines, drain timeouts, and safe failure
  handling (`Uncordon` or `LeaveCordoned`).
- Protection for nodes that were already cordoned: they are drained but never
  automatically uncordoned.
- An advisory node lease annotation that prevents two Quiesce runs from
  draining the same node.
- Dry-run windows and runs.
- Run history pruning and owner-reference garbage collection.
- Finalizer cleanup that releases nodes when a run is deleted.
- Prometheus metrics for runs, drains, durations, and next-run timestamps.
- Kubernetes events and `Ready` / `Completed` conditions.
- Helm chart, Kustomize overlays, samples, and a kind walkthrough.
- Unit tests, envtest CRD validation tests, CI, CodeQL, and OpenSSF Scorecard.
- Apache-2.0 license, governance, security policy, and CNCF gap analysis.

### Known limitations

- Nodes are maintained one at a time. There is no parallel mode yet.
- No approval gate or notification integration; alerts must come from
  Prometheus or GitOps.
- CRD deletion bypasses finalizers, so uninstall requires a deliberate
  node-release check.
- The admission webhook is not included; CEL handles structural validation.
- The project is not yet a CNCF project.

[Unreleased]: https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/compare/v0.1.2...HEAD
[0.1.2]: https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/releases/tag/v0.1.1
[0.1.0]: https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/releases/tag/v0.1.0
