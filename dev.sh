#!/bin/sh
set -eu
if [ ! -e .env ]; then
    umask 077
    db=$(openssl rand -hex 24)
    jwt=$(openssl rand -hex 32)
    seed=$(openssl rand -hex 12)
    admin=$(openssl rand -hex 12)
    sed -e "s/^POSTGRES_PASSWORD=$/POSTGRES_PASSWORD=$db/" \
        -e "s/^JWT_SECRET=$/JWT_SECRET=$jwt/" \
        -e "s/^SEED_PASSWORD=$/SEED_PASSWORD=$seed/" \
        -e "s/^SEED_ADMIN_PASSWORD=$/SEED_ADMIN_PASSWORD=$admin/" .env.example > .env
fi
exec docker compose up --build "$@"
