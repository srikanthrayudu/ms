# RideShare observability lab

Grafana brings the three signals together. The dashboard shows request rate, status codes, latency, resource use, scrape health, and recent warning and error logs. Use Explore to investigate a single ride or compare the two metrics stores.

| Signal | Collection and storage | Grafana data source |
| --- | --- | --- |
| Metrics | Prometheus scrapes seven Go services, the NATS exporter, and the telemetry stack. It keeps seven days locally and writes samples to VictoriaMetrics for 14 days. | Prometheus, VictoriaMetrics |
| Logs | Vector collects container stdout and stderr and sends it to VictoriaLogs for seven days. | VictoriaLogs |
| Traces | The OpenTelemetry Collector sends spans from the gateway, gRPC calls, and ride event handlers to VictoriaTraces and Jaeger. VictoriaTraces keeps seven days. Jaeger uses memory for the demo. | VictoriaTraces, Jaeger |

## Run on Kind

From the project root, with the Kind context selected and its node running, rebuild and deploy the services. Images built before this change lack the new trace exporter.

```bash
kubectl get nodes
task k8s:deploy
task k8s:status
task k8s:check:obs
task k8s:forward:obs
```

The smoke check opens temporary port forwards, makes a read-only surge request, and checks that telemetry is queryable.

Kind needs a default StorageClass to bind the observability volumes. Grafana downloads the VictoriaLogs plugin on startup, so it needs access to the Grafana plugin catalog. Vector reads Kubernetes pod logs in the `rideshare` namespace.

## Run with Compose

For rootless Podman on Fedora, start the user socket before running the Compose task. Vector uses the container engine API to stream logs.

```bash
systemctl --user start podman.socket
export VECTOR_CONTAINER_SOCKET="$XDG_RUNTIME_DIR/podman/podman.sock"
task compose:obs:up
```

On Docker with the default local socket, run `task compose:obs:up`. If the engine uses a different socket, set `VECTOR_CONTAINER_SOCKET` to its path. The socket grants container engine access to Vector. Use this setup on your local lab machine.

Open Grafana at http://localhost:3000 (default lab login `admin` / `admin`), Prometheus at http://localhost:9094, and Jaeger at http://localhost:16686. The Prometheus service still listens on 9090 inside the stack. Set the environment variable `PROMETHEUS_PORT` before starting Compose or port forwarding to use another host port. The Kind ingress can keep host port 9093.

Stop the Compose lab with `task compose:obs:down`. Docker or Podman named volumes preserve the data. On Kubernetes the Victoria stores and Prometheus use persistent volume claims. Grafana dashboards and data sources are provisioned from the repository.

## Inspect alerts

Alertmanager receives and groups firing alerts from Prometheus. Open it at
http://localhost:9095. The local lab receiver appears in the UI and has no external
notification destination. Set `ALERTMANAGER_PORT` to change the host port.
The included rules cover unavailable scrape targets, elevated gateway 5xx responses,
and a remote write backlog.

## Follow a ride across signals

1. Open the RideShare app, request a ride, accept it as a driver, and complete it. Payment and notification processing are asynchronous.
2. In Grafana, open **Dashboards → RideShare Microservices** and look for gateway HTTP and backend gRPC activity. In **Explore → VictoriaMetrics**, run `up{job="ride-service"}` to confirm that remote write is receiving samples. The Prometheus **Targets** and **Alerts** pages show scrape status and the demo alert rules.
3. In **Explore → VictoriaLogs**, query `service:="ride-service"` or `service:="payment-service" AND "auto-charged ride"`. Expand an entry with a `trace_id` and use **View trace** to see the related spans. To view all matching log entries, run `trace_id:="<trace-id>"`.
4. In **Explore → VictoriaTraces**, search for the `api-gateway` service. The completion trace links the HTTP request to the ride gRPC call, the NATS publish, and the payment and notification consumers.

This lab is wired into Compose and the Kind/Kustomize deployment. The standalone Podman Play Kube manifest and the Helm chart have their own deployment configurations.
