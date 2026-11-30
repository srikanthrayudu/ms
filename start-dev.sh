#!/usr/bin/env bash
# start-dev.sh — start all Swiftride services for local development
set -e
cd "$(dirname "$0")"

export CARTO_API_KEY="${CARTO_API_KEY:-cb1_5i0t_1_de47d9682e8561d087a7d341}"
export JWT_SECRET="${JWT_SECRET:-rideshare-dev-secret-key-32chars-ok!}"
export LOG_LEVEL="${LOG_LEVEL:-debug}"
export WASM_FARE_ENGINE_PATH="${WASM_FARE_ENGINE_PATH:-$(pwd)/wasm/fare-engine/fare-engine.wasm}"

mkdir -p /tmp/ms

echo "▶ Stopping any previous services..."
pkill -f "bin/(api-gateway|ride-service|driver-service|user-service|location-service|payment-service|notification-service)" 2>/dev/null || true
sleep 1

if ! pgrep -x nats-server >/dev/null 2>&1; then
  echo "▶ Starting NATS server..."
  nohup nats-server -m 8222 </dev/null >/tmp/ms/nats.log 2>&1 &
  sleep 1
fi

echo "▶ Starting microservices (WASM: $WASM_FARE_ENGINE_PATH)..."
nohup ./bin/user-service         </dev/null > /tmp/ms/user.log         2>&1 &
nohup ./bin/driver-service       </dev/null > /tmp/ms/driver.log       2>&1 &
nohup ./bin/location-service     </dev/null > /tmp/ms/location.log     2>&1 &
nohup ./bin/ride-service         </dev/null > /tmp/ms/ride.log         2>&1 &
nohup ./bin/payment-service      </dev/null > /tmp/ms/payment.log      2>&1 &
nohup ./bin/notification-service </dev/null > /tmp/ms/notification.log 2>&1 &
sleep 2

echo "▶ Starting API gateway..."
nohup ./bin/api-gateway          </dev/null > /tmp/ms/gateway.log      2>&1 &
sleep 2

echo ""
echo "✅  All services started"
echo "🌐  Gateway  → http://localhost:8080"
echo "📊  NATS mon → http://localhost:8222"
echo "📄  Logs     → /tmp/ms/*.log"
echo ""
