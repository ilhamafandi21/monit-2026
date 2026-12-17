FROM golang:1.25-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/

RUN CGO_ENABLED=0 go test ./...
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/sshmonitor ./cmd/monitor

FROM alpine:3.22

RUN apk add --no-cache ca-certificates openssh-client sshpass \
    && addgroup -S app \
    && adduser -S -G app -h /home/app app \
    && mkdir -p /data /home/app/.ssh \
    && chown -R app:app /data /home/app

COPY --from=build /out/sshmonitor /usr/local/bin/sshmonitor

ENV HOME=/home/app \
    SSHMONITOR_ADDR=0.0.0.0:8080 \
    SSHMONITOR_DATA=/data/connections.json \
    SSH_PASSWORD_KEY_FILE=/data/ssh-password.key

VOLUME ["/data"]
EXPOSE 8080
USER app

ENTRYPOINT ["/usr/local/bin/sshmonitor"]
