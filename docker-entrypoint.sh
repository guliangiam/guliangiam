#!/usr/bin/env bash
# ============================================================
# GuliangIAM Docker Entrypoint
#
# Startup flow:
#   1. Wait for PostgreSQL to become available (port 5432)
#   2. Structure migration is NOT run by default; only when AUTO_MIGRATE is
#      truthy (true/1/yes/on). The server binary additionally accepts
#      -migrate (flag > env > default-off); this entrypoint does not parse it.
#   3. Seed import is NOT run by default; only when AUTO_SEED is truthy, and
#      AUTO_SEED implies AUTO_MIGRATE. The server binary additionally accepts
#      -seed (flag > env > default-off).
#   4. Exec the server
#
# Production (APP_ENV=production):
#   - AUTO_MIGRATE and AUTO_SEED are ignored here (always skip auto migrate/seed)
#   - Migration MUST be done via an explicit Job or a one-off container that
#     bypasses this entrypoint and invokes /app/migrate directly:
#       docker compose run --rm --no-deps --entrypoint /app/migrate app up --seed
#     Kubernetes uses the guliangiam-migrate Job in k8s.yaml (command ["/app/migrate","up"]).
#
# Manual operations (pass as args):
#   migrate up [--seed]     Compatibility form; the leading "migrate" word is
#                           peeled off (shift) before exec /app/migrate, so the
#                           binary receives `up [--seed]`, never `migrate up`.
#   migrate status          Show migration ledger (same peeling applies)
#   <anything else>         Pass through to server binary
#
# Environment variables consumed:
#   DB_DSN / POSTGRES_DSN / DATABASE_URL   — DB connection string
#   DB_HOST / DB_PORT                       — (fallback) compose-style host:port
#   AUTO_MIGRATE, AUTO_SEED                 — migration control
#   APP_ENV                                 — environment (production|development|...)
#   DB_WAIT_TIMEOUT                         — seconds to wait for DB (default 60)
#   DB_WAIT_INTERVAL                        — retry interval seconds (default 2)
# ============================================================

set -euo pipefail

# ---------- Helper Functions ----------

log() {
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] $*"
}

wait_for_db() {
    local dsn="${DB_DSN:-${POSTGRES_DSN:-${DATABASE_URL:-}}}"
    local host="${DB_HOST:-${db_host:-db}}"
    local port="${DB_PORT:-${db_port:-5432}}"
    local timeout="${DB_WAIT_TIMEOUT:-60}"
    local interval="${DB_WAIT_INTERVAL:-2}"
    local elapsed=0

    # Extract host:port from DSN if set, override DB_HOST/DB_PORT
    if [[ -n "$dsn" ]]; then
        # Try to parse postgres://user:pass@host:port/dbname?sslmode=...
        if [[ "$dsn" =~ postgres://([^:@]+):?([^@]*)@([^:/]+):?([0-9]*)/ ]]; then
            host="${BASH_REMATCH[3]}"
            [[ -n "${BASH_REMATCH[4]}" ]] && port="${BASH_REMATCH[4]}"
        # Try key=value format: host=xxx port=xxx
        elif [[ "$dsn" =~ host=([^\ ]+) ]]; then
            host="${BASH_REMATCH[1]}"
            [[ "$dsn" =~ port=([^\ ]+) ]] && port="${BASH_REMATCH[1]}"
        fi
    fi

    log "Waiting for PostgreSQL at ${host}:${port} (timeout=${timeout}s)..."

    while (( elapsed < timeout )); do
        if (echo > "/dev/tcp/${host}/${port}") 2>/dev/null; then
            log "✓ PostgreSQL is available at ${host}:${port}"
            return 0
        fi
        sleep "${interval}"
        elapsed=$((elapsed + interval))
    done

    log "✗ PostgreSQL not reachable at ${host}:${port} after ${timeout}s"
    return 1
}

# Check if a boolean env var is truthy
is_truthy() {
    local val="${!1:-false}"
    case "${val,,}" in
        true|1|yes|on) return 0 ;;
        *) return 1 ;;
    esac
}

# ---------- Parse Arguments ----------

# Compatibility branch: peel the leading "migrate" subcommand word before
# forwarding. Without the shift, `entrypoint.sh migrate up` would exec
# `/app/migrate migrate up` (duplicate command word; migrate CLI rejects the
# unknown command "migrate").
if [[ "${1:-}" == "migrate" ]]; then
    shift
    log "Executing: /app/migrate $*"
    exec /app/migrate "$@"
fi

# ---------- Wait for Dependencies ----------

wait_for_db

# ---------- Auto-Migration / Auto-Seed (default off; explicit truthy env only) ----------

app_env="${APP_ENV:-development}"

# Production guard: never auto-migrate/auto-seed in production, even if the
# explicit env switches are set; use the standalone migrate Job instead.
if [[ "${app_env}" == "production" ]]; then
    log "APP_ENV=production — skipping auto-migration/seed (use explicit Job)"
else
    need_migrate=false
    need_seed=false

    if is_truthy AUTO_MIGRATE; then
        need_migrate=true
        log "AUTO_MIGRATE=true — will run migration"
    fi
    if is_truthy AUTO_SEED; then
        need_migrate=true  # seed implies migration
        need_seed=true
        log "AUTO_SEED=true — will run seed import"
    fi

    if $need_migrate; then
        log "Running structure migration..."
        migrate_args=("up")
        $need_seed && migrate_args+=("--seed")

        if /app/migrate "${migrate_args[@]}"; then
            log "✓ Migration completed successfully"
        else
            log "✗ Migration FAILED — refusing to start"
            exit 1
        fi
    fi
fi

# ---------- Start Server ----------

log "Starting GuliangIAM server (APP_ENV=${app_env})..."
exec /app/server "$@"
