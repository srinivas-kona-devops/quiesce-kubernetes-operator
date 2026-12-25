# syntax=docker/dockerfile:1

# Build the manager for the target platform. Buildx supplies TARGETOS and
# TARGETARCH so multi-arch builds do not need QEMU for compilation.
FROM --platform=$BUILDPLATFORM golang:1.27 AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG GIT_COMMIT=unknown
ARG BUILD_DATE=unknown
WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags "-s -w \
      -X github.com/srinivas-kona-devops/quiesce-kubernetes-operator/internal/version.Version=${VERSION} \
      -X github.com/srinivas-kona-devops/quiesce-kubernetes-operator/internal/version.GitCommit=${GIT_COMMIT} \
      -X github.com/srinivas-kona-devops/quiesce-kubernetes-operator/internal/version.BuildDate=${BUILD_DATE}" \
    -o /out/manager ./cmd

FROM gcr.io/distroless/static:nonroot
WORKDIR /
COPY --from=build /out/manager /manager
USER 65532:65532
ENTRYPOINT ["/manager"]
