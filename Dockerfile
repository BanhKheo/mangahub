# One image holds the MangaHub server programs; docker-compose.yml picks
# which one each container runs (catalog or backend). The SQLite driver is
# pure Go, so CGO is off and the binaries run on a plain Alpine image.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ \
    ./cmd/catalog ./cmd/backend ./cmd/tui ./cmd/mangahub

FROM alpine:3
RUN adduser -D -H mangahub && mkdir -p /app/db && chown mangahub /app/db
WORKDIR /app
COPY --from=build /out/ /usr/local/bin/
COPY data/ /app/data/
USER mangahub
ENV MANGAHUB_DATA_DIR=/app/data \
    MANGAHUB_DB_PATH=/app/db/mangahub.db \
    MANGAHUB_CATALOG_DB_PATH=/app/db/catalog.db
EXPOSE 9092 8080 9090 9091/udp
CMD ["mangahub", "server", "start"]
