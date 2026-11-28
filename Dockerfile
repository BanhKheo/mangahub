# One image holds every MangaHub program; docker-compose.yml picks which
# one each container runs. The SQLite driver is pure Go, so CGO is off and
# the binaries run on a plain Alpine image.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ \
    ./cmd/grpc-server ./cmd/api-server ./cmd/tcp-server ./cmd/udp-server ./cmd/mangahub

FROM alpine:3
RUN adduser -D -H mangahub && mkdir -p /app/db && chown mangahub /app/db
WORKDIR /app
COPY --from=build /out/ /usr/local/bin/
COPY data/ /app/data/
USER mangahub
ENV MANGAHUB_DATA_DIR=/app/data \
    MANGAHUB_DB_PATH=/app/db/mangahub.db
EXPOSE 50051 8080 9090 9091/udp
CMD ["mangahub", "server", "start"]
