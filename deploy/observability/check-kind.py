"""Check the live Kind observability pipeline without writing application data."""
import json
import secrets
import subprocess
import time
import urllib.parse
import urllib.request
from contextlib import ExitStack

SERVICES = {
    "api-gateway": 8080,
    "prometheus": 9090,
    "victoriametrics": 8428,
    "victorialogs": 9428,
    "victoriatraces": 10428,
    "jaeger": 16686,
    "alertmanager": 9093,
    "grafana": 3000,
}


def connect(stack, service, port):
    process = stack.enter_context(subprocess.Popen(
        ["kubectl", "-n", "rideshare", "port-forward", f"svc/{service}", f":{port}",
         "--pod-running-timeout=15s"],
        stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True,
    ))
    stack.callback(process.terminate)
    for line in process.stdout:
        if line.startswith("Forwarding from 127.0.0.1:"):
            return "http://" + line.split()[2]
        if line.startswith("error:"):
            raise RuntimeError(f"{service}: {line.strip()}")
    raise RuntimeError(f"Port forwarding exited for {service}")


def get(base, path, *, headers=None, **params):
    query = "?" + urllib.parse.urlencode(params) if params else ""
    request = urllib.request.Request(base + path + query, headers=headers or {})
    with urllib.request.urlopen(request, timeout=5) as response:
        return response.read()


def eventually(description, check):
    deadline = time.monotonic() + 75
    while True:
        try:
            if check():
                print(f"OK  {description}", flush=True)
                return
        except (OSError, ValueError, KeyError) as error:
            last_error = str(error)
        else:
            last_error = "expected data has not arrived"
        if time.monotonic() >= deadline:
            raise RuntimeError(f"{description}: {last_error}")
        time.sleep(3)


def main():
    with ExitStack() as stack:
        urls = {service: connect(stack, service, port) for service, port in SERVICES.items()}
        trace_id = secrets.token_hex(16)
        get(urls["api-gateway"], "/api/surge",
            headers={"traceparent": f"00-{trace_id}-{secrets.token_hex(8)}-01"})
        eventually("all seven application targets up in Prometheus", lambda: (
            len(samples := json.loads(get(
                urls["prometheus"], "/api/v1/query",
                query='up{job=~"api-gateway|.*-service"}',
            ))["data"]["result"]) == 7 and all(sample["value"][1] == "1" for sample in samples)
        ))
        for store in ("prometheus", "victoriametrics"):
            eventually(f"gateway HTTP request metrics in {store}", lambda: json.loads(
                get(urls[store], "/api/v1/query", query="http_server_request_duration_seconds_count")
            )["data"]["result"])
        eventually("gateway logs in VictoriaLogs", lambda: get(
            urls["victorialogs"], "/select/logsql/query", query='service:="api-gateway"', limit=1,
        ).strip())
        for store, prefix in (("victoriatraces", "/select/jaeger"), ("jaeger", "")):
            eventually(f"gateway → ride-service trace in {store}", lambda: any(
                {"api-gateway", "ride-service"}.issubset(
                    process["serviceName"] for process in trace["processes"].values()
                )
                for trace in json.loads(get(urls[store], prefix + f"/api/traces/{trace_id}"))["data"] or []
            ))
        eventually("Prometheus discovered Alertmanager", lambda: json.loads(
            get(urls["prometheus"], "/api/v1/alertmanagers")
        )["data"]["activeAlertmanagers"])
        eventually("Alertmanager reachable", lambda: "cluster" in json.loads(
            get(urls["alertmanager"], "/api/v2/status")
        ))
        eventually("Grafana database healthy", lambda: json.loads(
            get(urls["grafana"], "/api/health")
        )["database"] == "ok")


if __name__ == "__main__":
    main()
