FROM golang:1.26-alpine AS build
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY *.go index.html favicon.svg favicon.ico ./
COPY locales/ ./locales/
RUN go test ./... && go build -trimpath -ldflags="-s -w" -o /out/gibi .

FROM alpine:3.23
RUN addgroup -S -g 10001 gibi && adduser -S -D -H -u 10001 -G gibi gibi \
    && mkdir -p /data /comics && chown gibi:gibi /data
COPY --from=build /out/gibi /usr/local/bin/gibi
WORKDIR /data
ENV GIBI_LIBRARY=/comics GIBI_LISTEN=0.0.0.0:18459
USER 10001:10001
EXPOSE 18459
HEALTHCHECK --interval=30s --timeout=5s --start-period=60s --retries=3 \
    CMD wget -q -O /dev/null http://127.0.0.1:18459/health || exit 1
ENTRYPOINT ["/usr/local/bin/gibi"]
