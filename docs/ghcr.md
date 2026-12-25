# Publish Quiesce to GitHub Container Registry

The [Release workflow](../.github/workflows/release.yml) publishes both packages.
Use an unused version on a reviewed commit after CI passes. For example, if
0.1.2 is the next release, run the following from that commit.

```sh
git tag -a v0.1.2 -m "Release v0.1.2"
git push origin refs/tags/v0.1.2
```

Never move a published tag. The workflow tests the commit, pushes and signs
the Linux amd64 and arm64 image, then packages and pushes the chart with the
same version and appVersion. Binary archives publish separately after tests.
The Helm push destination ends in /charts because Helm appends the chart name.

## Credentials and permissions

GitHub supplies GITHUB_TOKEN for each job. Docker and Helm use the workflow
actor as the username and the temporary token as the password. No stored
repository password, cloud account or personal token is needed for releases.
Only the image and chart jobs get packages write access. Restrict creation
of release tags to trusted maintainers through GitHub rulesets.

For a denied push, open each package under GitHub Packages, select Package
settings, and check Manage Actions access. Grant this repository Write
if needed. Check visibility separately for each package. Public packages
allow anonymous downloads. Review package contents before making them public.

## Verify a release without a cluster

Run Verify GHCR in Actions with the version number. It also runs after chart
publication and checks both Linux architectures and the rendered image.
Every Wednesday at 06:23 UTC the same read-only check tests the version
in `charts/quiesce/Chart.yaml` on main. A pull request changing the
verification workflow runs that check against its chart version too.

If the weekly check fails, compare the chart version with the latest
[successful release](https://github.com/srinivas-kona-devops/quiesce-kubernetes-operator/actions/workflows/release.yml).
Check both packages for anonymous read access. If a release is still running,
wait for it to finish and run Verify GHCR again with that version. If a
published chart points at the wrong image, fix it in a reviewed patch release.
Keep the original tag intact.

Use Helm 3.18.4 as in CI. Older Helm clients can request an extra user/image
scope and receive a 403 even for a public chart.

```sh
helm pull oci://ghcr.io/srinivas-kona-devops/charts/quiesce --version 0.1.2
helm template quiesce ./quiesce-0.1.2.tgz --kube-version 1.34.0
docker buildx imagetools inspect ghcr.io/srinivas-kona-devops/quiesce-kubernetes-operator:0.1.2
```

For private mirrors only, use a short-lived GitHub personal access token
(classic) with read:packages for pulls or write:packages for authorized
manual pushes. Use a credential helper or an isolated temporary config.
In Bash, enter the token at the hidden prompt. Keep tracing disabled.

```bash
set +x
read -rp 'GitHub username: ' username
read -rsp 'GitHub package token: ' token
echo
printf '%s' "$token" | docker login ghcr.io -u "$username" --password-stdin
printf '%s' "$token" | helm registry login ghcr.io -u "$username" --password-stdin
unset token
# Perform authorized registry operations, then clear both logins.
helm registry logout ghcr.io
docker logout ghcr.io
```

For private Kubernetes pulls, provision a read-only registry secret in the
release namespace and pass `--set 'imagePullSecrets[0].name=ghcr-pull'`.
Never commit tokens, Docker config files or Kubernetes Secret manifests.

See [GitHub registry authentication](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry)
and [package permissions](https://docs.github.com/en/packages/learn-github-packages/configuring-a-packages-access-control-and-visibility).
