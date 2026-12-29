# TraceFlow

A local trace explorer for finding which service slowed down a request. Send OTLP spans to the Go collector, select a request in the dashboard and compare the time spent inside each service with similar successful requests.

Maintained by [Ankit Pal](https://github.com/ankit1710pal-gif). This is a new implementation built with Codex assistance. It uses the public OpenTelemetry protocol.

## Run locally

Use Go 1.27.5 or newer, Node.js 24 and npm. From the repository root, start the collector in one terminal.

```sh
go run .
```

In a second terminal, send a demo batch and start the UI.

```sh
go run ./cmd/demo
npm ci
npm run build
npm start -- -H 127.0.0.1
```

Open http://127.0.0.1:3000. Expect 36 requests, 144 spans, six failures and a failed trace rate of 16.7%. Choose **Alerts only** and select a slow order. The waterfall should point to the warehouse operation. Change the latency threshold to 100 ms to flag all 36 requests.

For your own instrumented app, configure its OTLP exporter for plaintext gRPC at 127.0.0.1:4317. Set service.name on the resource. TraceFlow reads span names, IDs, timestamps, parents and error status. It discards other attributes. The dashboard polls /api/spans every five seconds.

## Run with persistence

Set POSTGRES_PASSWORD in the shell to a unique alphanumeric local password. From the root run:

```sh
docker compose up --build -d
docker compose exec collector /demo
docker compose down
```

Visit the dashboard before stopping the stack. The dashboard shares the collector's network namespace. Redis queues ingestion batches and a single Go worker writes them to PostgreSQL. Pending entries are replayed after restart. A crash between save and acknowledgment can duplicate data. The in-memory view holds up to 3,000 spans and reloads up to 100 batches on startup. Traces at the edge of the window can be incomplete.

## How to read the results

- Duration spans the earliest start to the latest end in a trace. P95 uses nearest rank. A single error marks the whole request failed.
- The service map lists directed edges between parent and child services. Alerts appear in this browser for failed or over-threshold requests.
- The investigation hint subtracts overlapping child intervals once to calculate self time. It compares each operation with its five nearest self-time samples from other successful traces of the same service and operation. Errors rank first, then excess self time. This is a local nearest-neighbor heuristic, not a confirmed cause. It needs five samples for comparison and can miss recurring slowdowns.

## Checks and limitations

Run `go test ./...` and `npm run build`. GitHub Actions also starts the Compose stack and checks that the demo reaches the dashboard API.

For trusted local use only. No authentication, TLS, automatic database retention or multi-worker coordination. Use synthetic data and keep ports private. The default mode loses data on exit. The dashboard does not send external notifications.
