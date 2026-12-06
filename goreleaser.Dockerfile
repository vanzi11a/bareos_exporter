# Release image: GoReleaser puts the prebuilt binary under $TARGETPLATFORM/.
FROM gcr.io/distroless/static-debian12:nonroot

ARG TARGETPLATFORM
COPY $TARGETPLATFORM/bareos_exporter /bareos_exporter

EXPOSE 9625
USER nonroot:nonroot
ENTRYPOINT ["/bareos_exporter"]
