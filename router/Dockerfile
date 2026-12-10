# syntax=docker/dockerfile:1

# Build from the repository root, because the router uses the SDK in ../ through a replace directive:
#   docker build -f router/Dockerfile -t ami-router .
# compose.yaml in this folder does that for you.

# The build stage runs on the build machine's platform and cross-compiles, so building
# for another architecture (an amd64 server from an arm64 Mac) needs no emulation:
#   docker buildx build --platform linux/amd64 -f router/Dockerfile -t ami-router .
FROM --platform=$BUILDPLATFORM golang:1.27 AS build
ARG TARGETOS TARGETARCH
WORKDIR /src

# Download modules in their own step, into a build cache that code changes don't invalidate.
COPY go.mod ./
COPY router/go.mod router/go.sum ./router/
RUN --mount=type=cache,target=/go/pkg/mod \
    cd router && go mod download

COPY . .
# PocketBase uses a pure-Go SQLite, so the binary is static.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd router && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/ami-router .

FROM alpine:3
# ca-certificates for HTTPS calls to providers, tzdata for log times.
RUN apk add --no-cache ca-certificates tzdata \
    && adduser -D -H -u 10001 ami \
    && mkdir /pb_data \
    && chown ami /pb_data

COPY --from=build /out/ami-router /usr/local/bin/ami-router

USER ami
VOLUME /pb_data
EXPOSE 8090

HEALTHCHECK --interval=30s --timeout=3s --start-period=10s \
    CMD wget -qO- http://127.0.0.1:8090/api/health || exit 1

ENTRYPOINT ["ami-router"]
CMD ["serve", "--http=0.0.0.0:8090", "--dir=/pb_data"]
