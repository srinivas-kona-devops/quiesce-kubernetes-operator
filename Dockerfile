# syntax=docker/dockerfile:1

# Build the manager for the target platform. Buildx supplies TARGETOS and
# TARGETARCH so multi-arch builds do not need QEMU for compilation.
FROM --platform=$BUILDPLATFORM golang:1.27@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS build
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

FROM gcr.io/distroless/static:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
WORKDIR /
COPY --from=build /out/manager /manager
USER 65532:65532
ENTRYPOINT ["/manager"]
