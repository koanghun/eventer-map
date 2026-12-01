#!/usr/bin/env bash
# PostgreSQL off-site backup / restore for eventer-map.
#
#   pg-backup.sh backup  [--kind daily|pre-migrate]
#   pg-backup.sh restore --identity AGE_KEY_FILE (--latest [PREFIX] | --key S3_KEY | --file LOCAL.age)
#                        --target DB [--yes]
#
# backup : pg_dump -Fc -> pg_restore --list sanity check -> age encrypt -> S3 (Object Lock bucket).
#          The plaintext dump never leaves the temp dir and is deleted before upload.
# restore: S3/local .age -> age decrypt -> pg_restore --clean --single-transaction into DB.
#
#   pg-backup.sh drill      --identity AGE_KEY_FILE --file LOCAL.age
#   pg-backup.sh drill-pitr [--target-time 'YYYY-MM-DD HH:MM:SS+09']
#
# drill     : restore a dump into a throwaway, network-less container and compare row counts with
#             PG_CONTAINER (read-only). Never writes to PG_CONTAINER.
# drill-pitr: WAL-G backup-fetch LATEST + WAL replay into a throwaway container (archive_mode=off,
#             no published ports) using WALG_ENV_FILE / WALG_IMAGE, then the same comparison.
#
# Connection modes (config: scripts/pg-backup.env, or PG_BACKUP_CONFIG, or environment):
#   PG_CONTAINER set : run pg_dump/pg_restore inside that Docker container (NAS; versions always match).
#                      Uses PGUSER / PGDATABASE (PGPASSWORD forwarded if set). --target is a DB name.
#   otherwise        : native pg_dump/pg_restore against DATABASE_URL. --target is a connection URL.
set -Eeuo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CONFIG_FILE="${PG_BACKUP_CONFIG:-$SCRIPT_DIR/pg-backup.env}"
# shellcheck disable=SC1090
# set -a: export everything so `docker run/exec -e NAME` forwards AWS_* / PGPASSWORD values.
if [ -f "$CONFIG_FILE" ]; then set -a; . "$CONFIG_FILE"; set +a; fi

AWS_REGION="${AWS_REGION:-ap-northeast-1}"
AWS_CLI_IMAGE="${AWS_CLI_IMAGE:-amazon/aws-cli:2.17.0}"
AGE_BIN="${AGE_BIN:-age}"
WORK_DIR="${BACKUP_WORK_DIR:-${TMPDIR:-/tmp}}"
BACKUP_NAME="${BACKUP_NAME:-eventer}"

log() { printf '[%s] %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*" >&2; }
die() { log "ERROR: $*"; exit 1; }
need() { command -v "$1" >/dev/null 2>&1 || die "'$1' not found${2:+ ($2)}"; }
redact_url() { sed -E 's#(://[^:/@]+):[^@]*@#\1:***@#' <<<"$1"; }

# ---------- postgres client (container or native) ----------
pg_tool() { # pg_tool <pg_dump|pg_restore> [args...]  (stdin/stdout passed through)
  local tool="$1"; shift
  if [ -n "${PG_CONTAINER:-}" ]; then
    local envs=()
    [ -n "${PGPASSWORD:-}" ] && envs=(-e PGPASSWORD)
    docker exec -i ${envs[@]+"${envs[@]}"} "$PG_CONTAINER" "$tool" "$@"
  else
    "$tool" "$@"
  fi
}

check_pg_client() {
  if [ -n "${PG_CONTAINER:-}" ]; then
    need docker
    docker inspect -f '{{.State.Running}}' "$PG_CONTAINER" 2>/dev/null | grep -qx true \
      || die "container '$PG_CONTAINER' is not running"
    : "${PGUSER:?PGUSER is required with PG_CONTAINER}"
  else
    need pg_dump "install postgresql-client >= server major version, or set PG_CONTAINER"
    need pg_restore
  fi
}

dump_list_ok() { pg_tool pg_restore --list <"$1" >/dev/null; }

# ---------- aws cli (native, or docker fallback for NAS) ----------
aws_cli() { # aws_cli <workdir-to-mount> args...
  local mount="$1"; shift
  if command -v aws >/dev/null 2>&1; then
    aws --region "$AWS_REGION" "$@"
  else
    need docker "no aws CLI and no docker for $AWS_CLI_IMAGE"
    local extra=()
    [ -d "$HOME/.aws" ] && extra+=(-v "$HOME/.aws:/root/.aws:ro")
    # Pass credential variable *names* only so values never appear in the process list.
    # Named so a Container Manager "stopped unexpectedly" alert identifies the failing S3 call.
    docker run --rm -i --name "pg-backup-aws-${2:-cli}-$$-$RANDOM" \
      -e AWS_ACCESS_KEY_ID -e AWS_SECRET_ACCESS_KEY -e AWS_SESSION_TOKEN -e AWS_PROFILE \
      -e AWS_REGION="$AWS_REGION" ${extra[@]+"${extra[@]}"} \
      -v "$mount:$mount" -w "$mount" \
      "$AWS_CLI_IMAGE" "$@"
  fi
}

s3_put() { # s3_put <local> <key>
  # Object Lock buckets reject PUTs without an integrity header. Content-MD5 via s3api put-object
  # works on every AWS CLI version (v1 and old v2 lack `s3 cp --checksum-algorithm`).
  local md5
  md5="$(openssl dgst -md5 -binary "$1" | base64)"
  aws_cli "$(dirname "$1")" s3api put-object --bucket "$BACKUP_BUCKET" --key "$2" \
    --body "$1" --content-md5 "$md5" >/dev/null
}

s3_get() { aws_cli "$(dirname "$2")" s3 cp "s3://$BACKUP_BUCKET/$1" "$2" --only-show-errors; }

s3_latest() { # newest object key under prefix (keys embed a sortable UTC timestamp)
  aws_cli "$WORK_DIR" s3api list-objects-v2 --bucket "$BACKUP_BUCKET" --prefix "$1/" \
    --query 'Contents[].Key' --output text | tr '\t' '\n' | grep '\.dump\.age$' | sort | tail -n 1
}

new_tmp() {
  mkdir -p "$WORK_DIR"
  TMP="$(mktemp -d "$WORK_DIR/pg-backup.XXXXXX")"
  trap "rm -rf '$TMP'" EXIT
}

# ---------- backup ----------
cmd_backup() {
  local kind=daily
  while [ $# -gt 0 ]; do
    case "$1" in
      --kind) kind="${2:?}"; shift 2 ;;
      *) die "unknown backup option: $1" ;;
    esac
  done
  case "$kind" in daily|pre-migrate) ;; *) die "--kind must be daily or pre-migrate" ;; esac

  : "${BACKUP_BUCKET:?BACKUP_BUCKET is required}"
  [ -n "${AGE_RECIPIENTS:-}" ] || die "AGE_RECIPIENTS (age public key(s), space separated) is required"
  need "$AGE_BIN" "https://github.com/FiloSottile/age/releases"
  need openssl
  need base64
  check_pg_client

  local conn=()
  if [ -n "${PG_CONTAINER:-}" ]; then
    conn=(-U "$PGUSER" -d "${PGDATABASE:-$PGUSER}")
    log "source: container=$PG_CONTAINER db=${PGDATABASE:-$PGUSER}"
  else
    : "${DATABASE_URL:?DATABASE_URL is required without PG_CONTAINER}"
    conn=(-d "$DATABASE_URL")
    log "source: $(redact_url "$DATABASE_URL")"
  fi

  umask 077
  new_tmp
  local ts name dump enc
  ts="$(date -u +%Y%m%dT%H%M%SZ)"
  name="${BACKUP_NAME}_${ts}.dump"
  dump="$TMP/$name"
  enc="$dump.age"

  log "dumping ($kind)..."
  pg_tool pg_dump -Fc --no-password "${conn[@]}" >"$dump"
  [ -s "$dump" ] || die "dump is empty"
  dump_list_ok "$dump" || die "dump failed pg_restore --list validation"

  local recipients=() r
  for r in $AGE_RECIPIENTS; do recipients+=(-r "$r"); done
  "$AGE_BIN" "${recipients[@]}" -o "$enc" "$dump"
  rm -f "$dump"

  local size
  size="$(wc -c <"$enc" | tr -d ' ')"
  s3_put "$enc" "$kind/$name.age"
  log "uploaded s3://$BACKUP_BUCKET/$kind/$name.age ($size bytes)"

  if [ "$kind" = daily ] && [ "$(date -u +%d)" = 01 ]; then
    s3_put "$enc" "monthly/$name.age"
    log "uploaded s3://$BACKUP_BUCKET/monthly/$name.age"
  fi

  if [ -n "${BACKUP_LOCAL_DIR:-}" ]; then
    mkdir -p "$BACKUP_LOCAL_DIR"
    cp "$enc" "$BACKUP_LOCAL_DIR/"
    find "$BACKUP_LOCAL_DIR" -name "${BACKUP_NAME}_*.dump.age" -type f -mtime +"${BACKUP_LOCAL_KEEP_DAYS:-7}" -delete
  fi
  log "backup OK"
}

# ---------- restore ----------
cmd_restore() {
  local identity="" key="" file="" latest="" target="" yes=0
  while [ $# -gt 0 ]; do
    case "$1" in
      --identity) identity="${2:?}"; shift 2 ;;
      --key) key="${2:?}"; shift 2 ;;
      --file) file="${2:?}"; shift 2 ;;
      --latest)
        if [ -n "${2:-}" ] && [ "${2#--}" = "$2" ]; then latest="$2"; shift 2; else latest=daily; shift; fi ;;
      --target) target="${2:?}"; shift 2 ;;
      --yes) yes=1; shift ;;
      *) die "unknown restore option: $1" ;;
    esac
  done
  [ -f "$identity" ] || die "--identity <age private key file> is required"
  [ -n "$target" ] || die "--target is required (DB name with PG_CONTAINER, otherwise a connection URL)"
  local n=0 v
  for v in "$key" "$file" "$latest"; do if [ -n "$v" ]; then n=$((n + 1)); fi; done
  [ "$n" -eq 1 ] || die "pass exactly one of --latest/--key/--file"
  need "$AGE_BIN"
  check_pg_client

  umask 077
  new_tmp
  local enc="$TMP/backup.dump.age" dump="$TMP/backup.dump"
  if [ -n "$file" ]; then
    cp "$file" "$enc"; log "source: $file"
  else
    : "${BACKUP_BUCKET:?BACKUP_BUCKET is required}"
    [ -n "$latest" ] && { key="$(s3_latest "$latest")"; [ -n "$key" ] || die "no backups under $latest/"; }
    s3_get "$key" "$enc"; log "source: s3://$BACKUP_BUCKET/$key"
  fi

  "$AGE_BIN" -d -i "$identity" -o "$dump" "$enc"
  dump_list_ok "$dump" || die "decrypted file is not a valid pg_dump archive"

  local conn=() shown
  if [ -n "${PG_CONTAINER:-}" ]; then
    conn=(-U "$PGUSER" -d "$target"); shown="container=$PG_CONTAINER db=$target"
  else
    conn=(-d "$target"); shown="$(redact_url "$target")"
  fi

  if [ "$yes" -ne 1 ]; then
    [ -t 0 ] || die "refusing to overwrite $shown without --yes"
    log "This DROPS and recreates every object in: $shown"
    read -r -p "Type 'restore' to continue: " answer
    [ "$answer" = restore ] || die "aborted"
  fi

  log "restoring into $shown ..."
  pg_tool pg_restore --clean --if-exists --no-owner --no-acl --single-transaction \
    --exit-on-error --no-password "${conn[@]}" <"$dump"
  log "restore OK"
}

# ---------- restore drills (throwaway containers only) ----------
DRILL_SQL="
SELECT 'schema_migrations', version::text || CASE WHEN dirty THEN ' DIRTY' ELSE '' END FROM schema_migrations
UNION ALL SELECT 'users', count(*)::text FROM users
UNION ALL SELECT 'events', count(*)::text FROM events
UNION ALL SELECT 'artists', count(*)::text FROM artists
UNION ALL SELECT 'venues', count(*)::text FROM venues
UNION ALL SELECT 'event_threads', count(*)::text FROM event_threads
UNION ALL SELECT 'modification_requests', count(*)::text FROM modification_requests"

drill_compare() { # drill_compare <drill-container>
  local drill="$1" mine prod="" line t v p
  mine="$(docker exec -i "$drill" psql -U postgres -d postgres -X -At -F ' ' -c "$DRILL_SQL")" \
    || die "sanity queries failed on the restored database"
  if [ -n "${PG_CONTAINER:-}" ] && docker inspect -f '{{.State.Running}}' "$PG_CONTAINER" 2>/dev/null | grep -qx true; then
    prod="$(docker exec -i "$PG_CONTAINER" psql -U "${PGUSER:-postgres}" -d "${PGDATABASE:-${PGUSER:-postgres}}" \
      -X -At -F ' ' -c "$DRILL_SQL" 2>/dev/null || true)"
  fi
  printf '%-24s %-14s %s\n' TABLE RESTORED "PRODUCTION(now)" >&2
  while read -r t v; do
    p="$(awk -v t="$t" '$1==t {print $2 ($3 ? " " $3 : "")}' <<<"$prod")"
    printf '%-24s %-14s %s\n' "$t" "$v" "${p:--}" >&2
  done <<<"$mine"
  grep -q '^schema_migrations [0-9]\+$' <<<"$mine" || die "schema_migrations missing or DIRTY in restored database"
  grep -q '^users [1-9]' <<<"$mine" || die "restored database has no users"
}

wait_until() { # wait_until <seconds> <command...>   (returns 1 on timeout)
  local limit="$1" i=0; shift
  until "$@" >/dev/null 2>&1; do
    i=$((i + 2)); [ "$i" -le "$limit" ] || return 1
    sleep 2
  done
}

cmd_drill() {
  local identity="" file=""
  while [ $# -gt 0 ]; do
    case "$1" in
      --identity) identity="${2:?}"; shift 2 ;;
      --file) file="${2:?}"; shift 2 ;;
      *) die "unknown drill option: $1" ;;
    esac
  done
  [ -f "$identity" ] || die "--identity <age private key file> is required"
  [ -f "$file" ] || die "--file <backup .dump.age> is required (download it from S3 with admin credentials)"
  need docker; need "$AGE_BIN"

  umask 077
  new_tmp
  local name="pg-drill-$$" dump="$TMP/drill.dump"
  # Values are expanded now: locals are out of scope by the time the EXIT trap runs.
  trap "docker rm -f '$name' >/dev/null 2>&1 || true; rm -rf '$TMP'" EXIT

  "$AGE_BIN" -d -i "$identity" -o "$dump" "$file" || die "decryption failed (wrong key?)"
  log "decrypted $(basename "$file") ($(wc -c <"$dump" | tr -d ' ') bytes)"

  docker run -d --name "$name" --network none -e POSTGRES_HOST_AUTH_METHOD=trust "${DRILL_IMAGE:-postgres:18}" >/dev/null
  wait_until 120 sh -c \
    "docker logs '$name' 2>&1 | grep -q 'init process complete' && docker exec '$name' pg_isready -U postgres -q" \
    || die "throwaway postgres did not start"

  docker exec -i "$name" pg_restore --list <"$dump" >/dev/null || die "not a valid pg_dump archive"
  docker exec -i "$name" pg_restore -U postgres -d postgres --no-owner --no-acl \
    --single-transaction --exit-on-error <"$dump" || die "pg_restore failed"
  log "restored into throwaway container $name"
  drill_compare "$name"
  log "DRILL OK (dump restore)"
}

cmd_drill_pitr() {
  local target=""
  while [ $# -gt 0 ]; do
    case "$1" in
      --target-time) target="${2:?}"; shift 2 ;;
      *) die "unknown drill-pitr option: $1" ;;
    esac
  done
  local envf="${WALG_ENV_FILE:-}" image="${WALG_IMAGE:-eventer-postgres:18-walg}"
  [ -f "$envf" ] || die "WALG_ENV_FILE must point to the NAS walg.env"
  need docker

  if [ -n "${PG_CONTAINER:-}" ]; then # push the newest WAL so the drill can reach "now"
    local seg
    seg="$(docker exec "$PG_CONTAINER" psql -U "${PGUSER:-postgres}" -X -Atc "SELECT pg_walfile_name(pg_switch_wal())")"
    wait_until 60 sh -c \
      "docker exec '$PG_CONTAINER' psql -U '${PGUSER:-postgres}' -X -Atc 'SELECT last_archived_wal FROM pg_stat_archiver' | grep -qx '$seg'" \
      && log "archived newest WAL $seg" \
      || log "WARNING: $seg not archived within 60s; drill may stop slightly earlier"
  fi

  new_tmp
  local name="pitr-drill-$$" root="$TMP/pgroot"
  # Values are expanded now: locals are out of scope by the time the EXIT trap runs.
  trap "docker rm -f '$name' >/dev/null 2>&1 || true; rm -rf '$TMP'" EXIT
  install -d -m 755 "$root" "$root/18"
  install -d -o 999 -g 999 -m 700 "$root/18/docker"

  log "fetching LATEST base backup..."
  docker run --rm --name "pitr-fetch-$$" --env-file "$envf" -u postgres -v "$root:/var/lib/postgresql" \
    --entrypoint wal-g "$image" backup-fetch /var/lib/postgresql/18/docker LATEST
  install -o 999 -g 999 -m 600 /dev/null "$root/18/docker/recovery.signal"

  local args=(postgres -c archive_mode=off -c "restore_command=wal-g wal-fetch %f %p"
              -c recovery_target_action=promote)
  [ -n "$target" ] && args+=(-c "recovery_target_time=$target")
  # No published ports; archive_mode=off so the drill can never push WAL into the production prefix.
  docker run -d --name "$name" --env-file "$envf" -v "$root:/var/lib/postgresql" "$image" "${args[@]}" >/dev/null

  log "replaying WAL${target:+ up to $target}..."
  wait_until "${DRILL_RECOVERY_TIMEOUT:-3600}" sh -c \
    "docker inspect -f '{{.State.Running}}' '$name' | grep -qx true || exit 0;
     docker exec -u postgres '$name' psql -X -Atc 'SELECT pg_is_in_recovery()' | grep -qx f" \
    || die "recovery did not finish within ${DRILL_RECOVERY_TIMEOUT:-3600}s"
  docker inspect -f '{{.State.Running}}' "$name" | grep -qx true \
    || { docker logs --tail 30 "$name" >&2; die "recovery container exited"; }
  docker logs "$name" 2>&1 | grep -E 'last completed transaction|recovery stopping|redo done' | sed 's/^/  /' >&2 || true
  drill_compare "$name"
  log "DRILL OK (PITR)"
}

case "${1:-}" in
  backup) shift; cmd_backup "$@" ;;
  restore) shift; cmd_restore "$@" ;;
  drill) shift; cmd_drill "$@" ;;
  drill-pitr) shift; cmd_drill_pitr "$@" ;;
  *) sed -n '2,23p' "$0" | sed 's/^# \{0,1\}//'; exit 2 ;;
esac
