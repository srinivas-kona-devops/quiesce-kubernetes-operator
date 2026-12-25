# Maintainers

Quiesce is maintained by the project maintainers listed below. Maintainer
areas are advisory: any maintainer may review any change, but the listed area
is the default reviewer.

| Maintainer | GitHub | Areas |
| --- | --- | --- |
| Srinivas Kona | [@srinivas-kona-devops](https://github.com/srinivas-kona-devops) | All areas |

## Area ownership

| Area | Paths |
| --- | --- |
| API and CRDs | `api/`, `config/crd/` |
| Scheduling | `internal/controller/maintenancewindow_controller.go`, `internal/controller/schedule.go` |
| Run state machine | `internal/controller/maintenancerun_controller.go` |
| Drain and eviction | `internal/drainer/` |
| Packaging | `charts/`, `config/`, `Dockerfile`, `Makefile` |
| CI, release, security | `.github/`, `SECURITY.md` |
| Documentation | `README.md`, `docs/` |

## Becoming a maintainer

See [GOVERNANCE.md](GOVERNANCE.md). In short: sustained, high-quality
contributions and reviews, a nomination by an existing maintainer, and
two-thirds approval of the current maintainers.

## Emeritus maintainers

None yet.

## Contact

- Technical questions: [GitHub Discussions](https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/discussions)
- Security reports: use GitHub's private vulnerability reporting, as described
  in [SECURITY.md](SECURITY.md)
- Code of Conduct: see [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)
