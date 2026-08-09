FROM docker.io/library/golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/dappy ./cmd/dappy

FROM docker.io/library/alpine:3.23
RUN apk add --no-cache su-exec && addgroup -S dappy && adduser -S -G dappy dappy
COPY --from=build /out/dappy /usr/local/bin/dappy
COPY deploy/app/entrypoint.sh /usr/local/bin/dappy-entrypoint
RUN chmod 755 /usr/local/bin/dappy-entrypoint
EXPOSE 8443
HEALTHCHECK --interval=30s --timeout=3s CMD wget --no-check-certificate -q -O - https://127.0.0.1:8443/healthz || exit 1
ENTRYPOINT ["dappy-entrypoint"]
