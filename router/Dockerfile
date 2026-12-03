# syntax=docker/dockerfile:1

# Build from the repository root, because the router uses the SDK in ../ through a replace directive:
#   docker build -f router/Dockerfile -t ami-router .
# compose.yaml in this folder does that for you.

FROM golang:1.27 AS build
WORKDIR /src

# Download modules in their own layer, so code changes don't download them again.
COPY go.mod ./
COPY router/go.mod router/go.sum ./router/
RUN cd router && go mod download

COPY . .
# PocketBase uses a pure-Go SQLite, so the binary is static.
RUN cd router && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ami-router .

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
