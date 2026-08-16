# Fulfillment Service

A self-contained Go backend that models an order-fulfillment domain with
state-machine workflows, a concurrent in-memory job queue, retry and
circuit-breaker recovery, and a small HTTP API. It depends only on the Go
standard library and requires no external accounts, hardware, or services.

## Assigned service port

This project is assigned the fixed service port **58272**. The HTTP server
listens on `:58272` by default (see `internal/config/config.go`). Override it
with the `FULFILLMENT_PORT` environment variable.

## Build and run locally

```sh
go build ./...
go run .
```

The server starts on `http://localhost:58272`.

## Docker

The root `Dockerfile` is a multi-stage build using `golang:1.26` (never
`latest`) for compilation and a `scratch` runtime image, and it `EXPOSE`s port
`58272`.

Build the image:

```sh
docker build -t fulfillment:1.26 .
```

Run the container, publishing the assigned port:

```sh
docker run --rm -p 58272:58272 fulfillment:1.26
```

## HTTP API

| Method | Path                  | Description                  |
|--------|-----------------------|------------------------------|
| GET    | /healthz              | Health check                 |
| POST   | /orders               | Create an order              |
| GET    | /orders               | List orders                  |
| GET    | /orders/{id}          | Get an order                 |
| POST   | /orders/{id}/pay      | Charge and mark order paid   |
| POST   | /orders/{id}/advance  | Advance order to next status |

Create an order:

```sh
curl -X POST http://localhost:58272/orders \
  -H 'Content-Type: application/json' \
  -d '{"id":"o1","customer_id":"c1","items":[{"sku":"x","price":100,"qty":2}]}'
```

Pay and advance it:

```sh
curl -X POST http://localhost:58272/orders/o1/pay
curl -X POST http://localhost:58272/orders/o1/advance
```

## Architecture

- `internal/model` - domain types: `Order`, `Item`, `Job`, `Status`.
- `internal/workflow` - four related state machines: order, payment, shipment, return.
- `internal/store` - concurrency-safe in-memory order store (`sync.RWMutex`).
- `internal/queue` - concurrent worker pool over channels (`sync.WaitGroup`).
- `internal/recovery` - retry with exponential backoff and a circuit breaker.
- `internal/service` - orchestration wiring store + workflows + recovery.
- `internal/server` - HTTP API bound to port 58272.
- `internal/config` - configuration; default port 58272.

### Concurrency boundaries

1. `store.Store` guards order data with `sync.RWMutex`.
2. `queue.Queue` coordinates workers with channels and `sync.WaitGroup`.
3. `recovery.CircuitBreaker` serializes its state with `sync.Mutex`.

### Failure recovery paths

1. `recovery.Retry` - exponential backoff for transient failures.
2. `recovery.CircuitBreaker` - opens under sustained failure, half-open to recover.
3. Dead-letter counter in `service.Service` for work that exhausts retries.

## Testing

```sh
go test -count=1 ./...
```

## Go version

Built and tested with Go 1.26.
