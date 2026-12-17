# syntax=docker/dockerfile:1
# Build: docker build -t payloadfox/api:local -f deployments/docker/Dockerfile .
# Image carries all four Go binaries; compose/swarm picks the entrypoint
# (/app = api, /worker, /scheduler, /tunnel-agent).

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/app ./apps/api \
 && CGO_ENABLED=0 go build -trimpath -o /out/worker ./apps/worker \
 && CGO_ENABLED=0 go build -trimpath -o /out/scheduler ./apps/scheduler \
 && CGO_ENABLED=0 go build -trimpath -o /out/tunnel-agent ./agents/tunnel

FROM alpine:3.22
# ca-certificates: HTTPS connectors (slack/discord/webhooks) need trust roots.
# /data and /pfdata: writable homes for the tunnel CA + agent state, owned by
# the app uid so mounted named volumes inherit usable permissions.
RUN adduser -D -u 10001 app && apk add --no-cache ca-certificates \
 && mkdir -p /data /pfdata && chown -R app /data /pfdata
USER app
WORKDIR /data
COPY --from=build /out/app /out/worker /out/scheduler /out/tunnel-agent /
EXPOSE 8080
ENTRYPOINT ["/app"]
