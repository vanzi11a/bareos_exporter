# Local and edge builds (docker compose, publish-docker.yaml).
# Release images are built by GoReleaser from goreleaser.Dockerfile.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .

ARG TARGETOS TARGETARCH
ARG VERSION=dev
ARG REVISION=unknown
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
    -ldflags "-s -w \
      -X github.com/prometheus/common/version.Version=${VERSION} \
      -X github.com/prometheus/common/version.Revision=${REVISION}" \
    -o /bareos_exporter .

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /bareos_exporter /bareos_exporter

EXPOSE 9625
USER nonroot:nonroot
ENTRYPOINT ["/bareos_exporter"]

LABEL org.opencontainers.image.source=https://github.com/vanzi11a/bareos_exporter
LABEL org.opencontainers.image.description="Bareos Exporter for Prometheus"
LABEL org.opencontainers.image.licenses=MIT
