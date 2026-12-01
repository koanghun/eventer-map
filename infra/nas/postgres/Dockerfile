# Production PostgreSQL for the Synology NAS: official image pinned to a MAJOR version + WAL-G.
# Never use postgres:latest — since 18 the data dir is /var/lib/postgresql/<major>/docker, so an
# unplanned major bump starts a NEW EMPTY cluster next to the old one. Major upgrades = pg_upgrade.
FROM postgres:18

# Raw release binary pinned by the digest GitHub publishes for the asset
# (https://github.com/wal-g/wal-g/releases). Bump version + digest together.
ARG WALG_VERSION=v3.0.9
ARG WALG_ASSET=wal-g-pg-22.04-amd64
ARG WALG_SHA256=d6795c663894d836ba20840bffe8970aed81bbe25d3151bd4951f6f9c362def9

RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends ca-certificates curl; \
    curl -fsSL -o /usr/local/bin/wal-g \
      "https://github.com/wal-g/wal-g/releases/download/${WALG_VERSION}/${WALG_ASSET}"; \
    echo "${WALG_SHA256}  /usr/local/bin/wal-g" | sha256sum -c -; \
    chmod 0755 /usr/local/bin/wal-g; \
    apt-get purge -y --auto-remove curl; \
    rm -rf /var/lib/apt/lists/*; \
    wal-g --version
