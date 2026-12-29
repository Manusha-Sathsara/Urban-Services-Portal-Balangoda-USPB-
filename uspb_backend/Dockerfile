# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS builder

WORKDIR /src

RUN apk add --no-cache git ca-certificates

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/uspb-server ./cmd/server
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/seed-admin ./cmd/seed_admin

# Use postgres:18-alpine as the runtime base so pg_dump, pg_restore, and psql
# exactly match the PostgreSQL 18 server in docker-compose.prod.yml.
FROM postgres:18-alpine

RUN apk add --no-cache ca-certificates tzdata wget \
    && addgroup -S uspb \
    && adduser -S -G uspb -H -D uspb

WORKDIR /app

COPY --from=builder /out/uspb-server /app/uspb-server
COPY --from=builder /out/seed-admin /app/seed-admin
COPY migrations/*.up.sql /app/migrations/
COPY migrations/bootstrap_db.sql /app/migrations/bootstrap_db.sql
COPY scripts/setup_backup_role.sql /app/scripts/setup_backup_role.sql
COPY scripts/temp_render_init.sh /app/scripts/temp_render_init.sh

RUN mkdir -p /data/backups \
    && chown uspb:uspb /data/backups \
    && chmod 0700 /data/backups \
    && chmod 0755 /app /app/uspb-server /app/seed-admin /app/migrations /app/scripts /app/scripts/temp_render_init.sh \
    && chmod 0644 /app/migrations/*.sql /app/scripts/*.sql

USER uspb

EXPOSE 8080

STOPSIGNAL SIGTERM

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8080/api/v1/ready >/dev/null || exit 1

ENTRYPOINT ["/app/scripts/temp_render_init.sh"]
CMD []
