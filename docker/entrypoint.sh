#!/bin/sh
# Запускает встроенный PostgreSQL, если внешняя база не задана.
# Это делает контейнер самодостаточным для демо и проверок, где нет
# отдельного сервиса БД: DATABASE_URL можно не передавать.
set -eu

if [ -z "${DATABASE_URL:-}" ]; then
    PGDATA="${PGDATA:-/var/lib/postgresql/data}"
    PGLOG="${PGLOG:-/tmp/postgres.log}"
    export PGDATA

    if [ ! -s "$PGDATA/PG_VERSION" ]; then
        echo "entrypoint: initializing embedded PostgreSQL in $PGDATA" >&2
        initdb \
            --username=app \
            --auth-local=trust \
            --auth-host=trust \
            --encoding=UTF8 \
            --locale=C \
            >/dev/null
    fi

    echo "entrypoint: starting embedded PostgreSQL" >&2
    pg_ctl -D "$PGDATA" -l "$PGLOG" -w \
        -o "-c listen_addresses=127.0.0.1 -c port=5432 -c unix_socket_directories=/tmp" \
        start >/dev/null

    DATABASE_URL="postgres://app@127.0.0.1:5432/postgres?sslmode=disable"
    export DATABASE_URL
fi

exec /server
