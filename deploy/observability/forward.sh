#!/usr/bin/env bash
set -euo pipefail

children=()
forward() {
  local service=$1 local_port=$2 remote_port=$3
  printf '%s → http://localhost:%s\n' "$service" "$local_port"
  kubectl -n rideshare port-forward "svc/$service" "$local_port:$remote_port" &
  children+=("$!")
}

cleanup() {
  if (("${#children[@]}")); then
    kill "${children[@]}" 2>/dev/null || true
  fi
}

trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
forward grafana "${GRAFANA_PORT:-3000}" 3000
forward prometheus "${PROMETHEUS_PORT:-9094}" 9090
forward jaeger "${JAEGER_PORT:-16686}" 16686
forward alertmanager "${ALERTMANAGER_PORT:-9095}" 9093
wait -n "${children[@]}"
