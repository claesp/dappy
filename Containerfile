ARG GO_VERSION=1.26
ARG ALPINE_VERSION=3.23

FROM --platform=$BUILDPLATFORM docker.io/library/golang:${GO_VERSION}-alpine AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN dappy_arch="${TARGETARCH:-$(go env GOARCH)}" && \
    CGO_ENABLED=0 GOOS="${TARGETOS:-linux}" GOARCH="${dappy_arch}" go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/dappy ./cmd/dappy

FROM docker.io/library/alpine:${ALPINE_VERSION}
ARG VERSION=dev
ARG REVISION=unknown
ARG BUILD_DATE=unknown
LABEL org.opencontainers.image.title="Dappy" \
      org.opencontainers.image.description="LDAP Directory Manager. Made in Sweden." \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}" \
      org.opencontainers.image.created="${BUILD_DATE}" \
      org.opencontainers.image.source="https://github.com/claesp/dappy" \
      org.opencontainers.image.licenses="MIT"
RUN apk add --no-cache su-exec && addgroup -S dappy && adduser -S -G dappy dappy
COPY --from=build /out/dappy /usr/local/bin/dappy
COPY deploy/app/entrypoint.sh /usr/local/bin/dappy-entrypoint
RUN chmod 755 /usr/local/bin/dappy-entrypoint
EXPOSE 8443
HEALTHCHECK --interval=30s --timeout=3s CMD wget --no-check-certificate -q -O - https://127.0.0.1:8443/healthz || exit 1
ENTRYPOINT ["dappy-entrypoint"]
