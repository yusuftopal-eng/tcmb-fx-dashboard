# syntax=docker/dockerfile:1
FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/fxd ./cmd/fxd

FROM alpine:3.21 AS certs
RUN apk add --no-cache ca-certificates

# Static binary with embedded UI and time-zone data: the final image is the binary plus CA roots.
FROM scratch
COPY --from=certs /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/fxd /fxd
USER 65534:65534
VOLUME ["/data"]
ENV FXD_DATA=/data FXD_ADDR=:8080
EXPOSE 8080
ENTRYPOINT ["/fxd"]
