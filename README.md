# Order Payment Microservices

A three-service backend built across 4 assignments, evolving from REST → gRPC → Event-Driven → Redis-optimized.

---

## Stack

Go, Gin, gRPC, PostgreSQL (pgx/v5), RabbitMQ, Redis, Docker Compose, Clean Architecture.

---

## Services

| Service | Ports | Role |
|---|---|---|
| Order Service | :8080 (REST), :9090 (gRPC) | Orders, streaming, caching |
| Payment Service | :9091 (gRPC) | Payment processing, event publishing |
| Notification Service | — | Background worker, email notifications |

---

## Assignment 2 — gRPC + Contract-First

- Contract defined in `github.com/Asylann/ap2_generated` (no `replace` directives)
- Payment Service: `ProcessPayment` (unary), `ListPayments` with `min_amount`/`max_amount` filter
- Order Service: REST CRUD + `SubscribeToOrderUpdates` server-side streaming
- Real-time updates via PostgreSQL `LISTEN/NOTIFY` (no polling)
- gRPC Logging Interceptor on Payment Service (logs method + duration) — +10% bonus
- Dual independent databases: `order_db`, `payment_db`

---

## Assignment 3 — Event-Driven Architecture (RabbitMQ)

After a payment is committed to the DB, Payment Service publishes a JSON event to RabbitMQ.

```
Payment Service → payment.events (exchange) → payment.completed (queue) → Notification Service
                                                                        ↓ on 3 failures
                                                           payment.completed.dlq (Dead Letter Queue)
```

- **Manual ACKs**: `d.Ack(false)` called only after `log.Printf` succeeds
- **Idempotency**: `message_id` (payment UUID) stored in `processed_messages` (Postgres) — `ON CONFLICT DO NOTHING`
- **DLQ**: 3-retry counter via `sync.Map`, then `d.Nack(false, false)` → DLX → DLQ — +10% bonus
- **Graceful Shutdown**: `os/signal` → `ch.Close()` then `conn.Close()`
- **DLQ demo**: use `customer_email: fail@test.com`

---

## Assignment 4 — Redis Caching + Resilient Worker

### Order Service — Cache-Aside + Rate Limiter

```
GET /orders/:id  →  Redis HIT?  →  return cached order
                 →  Redis MISS  →  Postgres  →  cache with 5min TTL  →  return
PATCH /cancel    →  UpdateStatus  →  Redis DEL (atomic invalidation)
POST /orders     →  payment gRPC  →  UpdateStatus  →  Redis DEL
```

- Key pattern: `order:<id>`, TTL from `CACHE_TTL_SECONDS` (default 300s)
- **Rate Limiter middleware** (bonus): Fixed-Window via Redis `INCR`, 10 req/min per IP → HTTP 429

### Notification Service — Adapter Pattern + Exponential Backoff

- `EmailSender` interface — switch providers via `PROVIDER_MODE=SIMULATED|REAL`
- **Simulated**: 100ms latency + 30% random failure (tests retry logic)
- **Real**: SMTP via `net/smtp`, configured from `SMTP_*` env vars
- **Exponential Backoff**: attempt 1 → wait 2s → attempt 2 → wait 4s → attempt 3 → wait 8s → error
- **Redis Idempotency**: replaces Postgres check — `notification:processed:<id>` with 24h TTL

---

## Architecture Flow

```
Client
  │ POST /orders
  ▼
Order Service (:8080)
  │ gRPC ProcessPayment
  ▼
Payment Service (:9091) ──► payment_db
  │ publish JSON event (after DB commit)
  ▼
RabbitMQ: payment.completed
  │ consume (manual ACK)
  ▼
Notification Service
  ├── Redis: idempotency check
  ├── EmailSender.Send() with exponential backoff
  └── log: [Notification] Sent email to X for Order #Y. Amount: $Z

Order Service (:9090 gRPC)
  └── SubscribeToOrderUpdates ──► pg LISTEN/NOTIFY (real-time stream)

Redis
  ├── order:<id>          cache-aside for GET /orders/:id
  ├── ratelimit:<ip>:<min> rate limiter counters
  └── notification:processed:<id>  idempotency store
```

---

## Running

```bash
docker compose down -v   # wipe old volumes if upgrading
docker compose up --build
```

Services, databases, RabbitMQ, and Redis all start automatically.

---

## Configuration

All config via `.env` files — nothing hardcoded.

**order-service/.env**
```
HTTP_PORT=8080
GRPC_PORT=9090
DATABASE_URL=postgres://postgres:postgres@order-db:5432/order_db?sslmode=disable
PAYMENT_SERVICE_ADDR=payment-service:9091
REDIS_URL=redis://redis:6379/0
CACHE_TTL_SECONDS=300
RATE_LIMIT_RPM=10
```

**payment-service/.env**
```
GRPC_PORT=9091
DATABASE_URL=postgres://postgres:postgres@payment-db:5432/payment_db?sslmode=disable
RABBITMQ_URL=amqp://guest:guest@rabbitmq:5672/
```

**notification-service/.env**
```
RABBITMQ_URL=amqp://guest:guest@rabbitmq:5672/
DATABASE_URL=postgres://postgres:postgres@notification-db:5432/notification_db?sslmode=disable
REDIS_URL=redis://redis:6379/0
PROVIDER_MODE=SIMULATED        # or REAL
IDEMPOTENCY_TTL_HOURS=24
SMTP_HOST=smtp.gmail.com       # used only when PROVIDER_MODE=REAL
SMTP_PORT=587
SMTP_USER=
SMTP_PASS=
SMTP_FROM=
```

---

## REST Endpoints

| Method | Path | Description |
|---|---|---|
| POST | /orders | Create order → gRPC payment → RabbitMQ event |
| GET | /orders/:id | Get order (Redis cache-aside) |
| PATCH | /orders/:id/cancel | Cancel + invalidate cache |
| GET | /revenue?customer_id= | Aggregated paid revenue |

**POST /orders body**
```json
{ "customer_id": "c1", "customer_email": "alice@example.com", "amount": 9999, "currency": "USD" }
```

---

## gRPC Methods

| Service | Method | Type |
|---|---|---|
| Payment (:9091) | ProcessPayment | Unary |
| Payment (:9091) | ListPayments | Unary (min/max filter) |
| Order (:9090) | SubscribeToOrderUpdates | Server Streaming |

---

## Key Test Commands

```bash
# Create order (triggers payment + RabbitMQ event + notification)
$body = '{"customer_id":"c1","customer_email":"alice@example.com","amount":9999,"currency":"USD"}'
Invoke-RestMethod -Method POST -Uri http://localhost:8080/orders -ContentType "application/json" -Body $body

# GET twice — first MISS, second HIT
Invoke-RestMethod http://localhost:8080/orders/<id>
Invoke-RestMethod http://localhost:8080/orders/<id>

# Cancel → cache invalidated → next GET reads fresh from DB
Invoke-RestMethod -Method PATCH http://localhost:8080/orders/<id>/cancel

# Rate limiter (11+ requests → HTTP 429)
1..12 | ForEach-Object { try { (Invoke-WebRequest http://localhost:8080/orders/x).StatusCode } catch { $_.Exception.Response.StatusCode.Value__ } }

# DLQ demo (fails 3x → moves to payment.completed.dlq)
$body = '{"customer_id":"c1","customer_email":"fail@test.com","amount":500,"currency":"USD"}'
Invoke-RestMethod -Method POST -Uri http://localhost:8080/orders -ContentType "application/json" -Body $body

# gRPC: list payments with amount range
grpcurl -plaintext -d '{"min_amount":5000,"max_amount":30000}' localhost:9091 payment.PaymentService/ListPayments

# gRPC: subscribe to order updates (streaming)
grpcurl -plaintext -d '{"order_id":"<id>"}' localhost:9090 order.OrderService/SubscribeToOrderUpdates
```

---

## Watch Logs

```bash
docker logs order-service -f        # [Cache] HIT/MISS/DEL
docker logs notification-service -f # [Notification] email log + retry backoff
docker logs payment-service -f      # [gRPC] interceptor duration logs
```

RabbitMQ UI: `http://localhost:15672` (guest/guest) — verify `payment.completed` and `payment.completed.dlq` queues.

## Author: Usen Asylan
### for the assignment 4 of Advance programming 2