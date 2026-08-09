FROM docker.io/library/golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/dappy ./cmd/dappy

FROM docker.io/library/alpine:3.23
RUN addgroup -S dappy && adduser -S -G dappy dappy
COPY --from=build /out/dappy /usr/local/bin/dappy
USER dappy
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s CMD wget -q -O - http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["dappy"]
