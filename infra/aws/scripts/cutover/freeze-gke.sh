#!/usr/bin/env bash
# Write freeze for the cutover: makes the GKE prod mark8ly databases read-only (reads keep working,
# every write fails) and ends open sessions so they reconnect under the setting.
#   bash freeze-gke.sh on     # before the final copy
#   bash freeze-gke.sh off    # rollback: GKE takes writes again
set -euo pipefail
mode=${1:?usage: freeze-gke.sh on|off}
case "$mode" in on) v=on ;; off) v=off ;; *) echo "on or off" >&2; exit 2 ;; esac
[ "$(kubectl config current-context)" = gke_tesseracthub-480811_asia-south1_tesseract-prod-in-gke ] || { echo "not the prod GKE context" >&2; exit 1; }
pod=$(kubectl -n mark8ly get cluster.postgresql.cnpg.io mark8ly-postgres -o jsonpath='{.status.currentPrimary}')
q() { kubectl -n mark8ly exec -i "$pod" -c postgres -- psql -U postgres -X -qAt -v ON_ERROR_STOP=1 -d postgres -c "$1"; }
for db in mark8ly_marketplace_api mark8ly_platform_api mark8ly_openfga; do
  q "ALTER DATABASE $db SET default_transaction_read_only = $v"
done
# Existing sessions keep the old default; end them (apps and the pooler reconnect at once).
q "SELECT count(pg_terminate_backend(pid)) FROM pg_stat_activity WHERE datname IN ('mark8ly_marketplace_api','mark8ly_platform_api','mark8ly_openfga') AND pid <> pg_backend_pid() AND usename <> 'postgres'" >/dev/null
sleep 3
ro=$(kubectl -n mark8ly exec -i "$pod" -c postgres -- psql -U postgres -X -qAt -d mark8ly_marketplace_api -c "SHOW default_transaction_read_only")
echo "GKE mark8ly databases read-only: $ro"
[ "$ro" = "$v" ] || { echo "setting did not take" >&2; exit 1; }
