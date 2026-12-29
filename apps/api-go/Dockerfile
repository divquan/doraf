# syntax=docker/dockerfile:1.7
# One static binary and the certificate authorities it trusts. Nothing else.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
  CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/dashchecker ./cmd/dashchecker
RUN mkdir /out/data

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/dashchecker /dashchecker
# HTTPS certificates are the only thing the service keeps on disk.
COPY --from=build --chown=65532:65532 /out/data /data
USER 65532:65532
# Collect garbage harder before the container's 64 MB limit is reached.
ENV APP_ENV=production PORT=8080 GOMEMLIMIT=48MiB
EXPOSE 8080 8443
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s CMD ["/dashchecker", "healthcheck"]
ENTRYPOINT ["/dashchecker"]
CMD ["serve"]
