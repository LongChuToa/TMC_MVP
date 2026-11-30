#!/usr/bin/env bash
# Start PostgreSQL 16, apply migrations V001..V007, load SQL fixtures, run checks.
# Usage (from backend/db/):  ./scripts/setup.sh
set -euo pipefail
cd "$(dirname "$0")/.."

docker compose up -d --wait postgres

PSQL=(docker exec -i tmc-pg psql -U postgres -d tmc -v ON_ERROR_STOP=1 -q)

for f in migrations/V001__create_user_qr_schema.sql \
         migrations/V002__reference_data.sql \
         migrations/V003__interface_views.sql \
         migrations/V004__db_roles_and_grants.sql \
         migrations/V005__align_credential_device_views.sql \
         migrations/V006__edge_feed_retention.sql \
         migrations/V007__qr_verification_nonces.sql \
         seed/sample_data.sql; do
  echo ">> $f"
  "${PSQL[@]}" -f "/work/$f"
done

echo ">> tests/verify.sql  (Part B and C are expected to print ERROR lines)"
docker exec -i tmc-pg psql -U postgres -d tmc -f /work/tests/verify.sql
