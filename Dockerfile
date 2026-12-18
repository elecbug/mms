# syntax=docker/dockerfile:1
FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download || (GODEBUG=http2client=0 go mod download)
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web
RUN GOPROXY=off CGO_ENABLED=0 GOOS=linux go build -mod=readonly -trimpath -ldflags="-s -w" -o /out/mms ./cmd/server

FROM alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
RUN apk add --no-cache ca-certificates \
    && addgroup -S -g 10001 mms && adduser -S -D -H -u 10001 -G mms mms \
    && mkdir -p /app/var && chown mms:mms /app/var
WORKDIR /app
COPY --from=build /out/mms /usr/local/bin/mms
COPY LICENSE /usr/share/licenses/mms/LICENSE
USER 10001:10001
ENV PORT=8080
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/mms"]
