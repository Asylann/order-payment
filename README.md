# Order Payment Microservices

A three-service backend system built with Go, gRPC, Gin, RabbitMQ, and PostgreSQL following Clean Architecture and a Contract-First approach.

---

## Architecture Overview

```
HTTP Client
    |
    | POST /orders (REST)
    v
Order Service (:8080 REST / :9090 gRPC)
    |
    | gRPC: ProcessPayment (synchronous)
    v
Payment Service (:9091 gRPC)
    |-- Writes to payment_db
    |
    | Publishes JSON event to RabbitMQ (async, after DB commit)
    v
RabbitMQ (:5672)
  exchange: payment.events (direct, durable)
  queue:    payment.completed (durable)
       |
       | On failure x3
       v
  queue: payment.completed.dlq (Dead Letter Queue)
    |
    | Consumes with Manual ACK
    v
Notification Service
    |-- Idempotency check -> notification_db (processed_messages)
    |-- Logs: [Notification] Sent email to X for Order #Y. Amount: $Z
    |-- d.Ack(false) ONLY after log succeeds
```

Each service has its own independent PostgreSQL database. No shared modules, no shared databases.

---

## Directory Structure

```
order_payment/
  docker-compose.yml
  scripts/
    order_notify.sql          order_db: orders table + NOTIFY trigger
    payment_init.sql          payment_db: payments table
    notification_init.sql     notification_db: processed_messages table
  order-service/
    cmd/main.go               Starts HTTP :8080 and gRPC :9090
    pkg/db/postgres.go        pgx/v5 connection pool
    internal/order/
      model/                  Order entity, interfaces
      repository/             pgx/v5 + LISTEN/NOTIFY (no polling)
      usecase/                Business logic, gRPC client to Payment Service
      delivery/
        rest_handler.go       POST /orders, GET /orders/:id, PATCH cancel, GET /revenue
        grpc_handler.go       SubscribeToOrderUpdates (server streaming)
    .env  go.mod  Dockerfile
  payment-service/
    cmd/main.go               Starts gRPC :9091 with logging interceptor
    pkg/db/postgres.go        pgx/v5 connection pool
    internal/payment/
      model/                  Payment entity, EventPublisher interface
      repository/             pgx/v5 Postgres
      usecase/                ProcessPayment + ListPayments (min<=max validation)
      messaging/
        rabbitmq_publisher.go Declares topology, publishes durable JSON events
      delivery/
        grpc_handler.go       ProcessPayment, ListPayments handlers
        interceptor.go        Logging interceptor (method + duration)
    .env  go.mod  Dockerfile
  notification-service/
    cmd/main.go               Wires layers, starts consumer, handles OS signals
    pkg/db/postgres.go        pgx/v5 connection pool
    internal/notification/
      model/                  PaymentEvent struct, MessageRepository interface
      repository/             IsProcessed + MarkProcessed (notification_db)
      usecase/                Handle: idempotency -> log -> mark -> ACK
      delivery/
        consumer.go           AMQP consumer loop, manual ACK, 3-retry DLQ logic
    .env  go.mod  Dockerfile
```

---

## Event-Driven Flow (Assignment 3)

### Idempotency Strategy

Every payment has a unique UUID (`payment.ID`) that is used as `message_id` in the published event. The Notification Service stores every successfully processed `message_id` in a dedicated `processed_messages` table in its own database.

Before processing any message, the consumer calls `IsProcessed(messageID)`. If the record exists, the message is acknowledged and skipped without printing the log. If not, the full processing runs, and `MarkProcessed(messageID)` is called with `ON CONFLICT DO NOTHING` to handle any race conditions.

This means:
- The same payment event can be delivered multiple times by RabbitMQ (at-least-once delivery).
- The email log will be printed exactly once per payment.
- The idempotency check survives service restarts because the store is PostgreSQL, not in-memory.

### ACK Logic

Manual acknowledgment is explicitly configured (`autoAck: false`). The ACK flow is:

```
1. Receive message from RabbitMQ
2. JSON decode the payload
3. Call usecase.Handle(ctx, event)
   a. IsProcessed(messageID) check — if true: Ack, return
   b. Check DLQ trigger condition
   c. log.Printf("[Notification] Sent email to ...")   <-- this line must succeed
   d. MarkProcessed(messageID)                          <-- only after log
4. d.Ack(false)                                         <-- only after Handle returns nil
```

If `Handle` returns an error at any step, `d.Ack` is never called. RabbitMQ will redeliver the message. After 3 failures, `d.Nack(false, false)` routes the message to the Dead Letter Queue.

### Dead Letter Queue (DLQ) — Bonus

The main queue is configured with `x-dead-letter-exchange: payment.events.dlx`. After 3 failed attempts tracked via an in-memory counter (`sync.Map` keyed by `message_id`), the consumer calls `d.Nack(false, false)` (requeue=false), which routes the message to `payment.completed.dlq`.

To trigger the DLQ during a demo, use `customer_email: fail@test.com`. The use case returns an error for this sentinel value every time.

---

## Configuration

All configuration is read from `.env` files. No values are hardcoded.

**order-service/.env**
```
HTTP_PORT=8080
GRPC_PORT=9090
DATABASE_URL=postgres://postgres:postgres@order-db:5432/order_db?sslmode=disable
PAYMENT_SERVICE_ADDR=payment-service:9091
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
```

---

## Running

```bash
cd order_payment
docker compose up --build
```

This starts all databases, RabbitMQ, and all three services. SQL init scripts run automatically on first startup. To reset the databases completely:

```bash
docker compose down -v
docker compose up --build
```

---

## REST Endpoints (Order Service, port 8080)

| Method | Path | Description |
|--------|------|-------------|
| POST | /orders | Create order. Calls Payment Service via gRPC. Triggers notification event. |
| GET | /orders/:id | Get a single order by ID. |
| PATCH | /orders/:id/cancel | Cancel an order. |
| GET | /revenue?customer_id= | Aggregated paid order total for a customer. |

**POST /orders request body**
```json
{
  "customer_id": "c1",
  "customer_email": "alice@example.com",
  "amount": 9999,
  "currency": "USD"
}
```

**GET /revenue response**
```json
{ "customer_id": "c1", "total_amount": 40000, "orders_count": 2 }
```

Amount values are always in cents (integer).

---

## gRPC Methods

**Payment Service (port 9091)**

`ProcessPayment` — processes a payment, saves to DB, publishes a `PaymentCompletedEvent` to RabbitMQ.

`ListPayments` — returns payments filtered by optional amount range. `min_amount > max_amount` returns `codes.InvalidArgument`.

**Order Service (port 9090)**

`SubscribeToOrderUpdates` — server-side streaming. Subscribes to PostgreSQL LISTEN/NOTIFY on the `order_updates` channel. No polling. Updates arrive immediately on INSERT or UPDATE to the orders table.

---

## RabbitMQ Topology

| Component | Name | Type | Durable |
|---|---|---|---|
| Main exchange | `payment.events` | direct | yes |
| DLX exchange | `payment.events.dlx` | direct | yes |
| Main queue | `payment.completed` | — | yes |
| Dead letter queue | `payment.completed.dlq` | — | yes |

Management UI: `http://localhost:15672` (guest / guest)

---

## Error Codes

| Situation | gRPC code | HTTP status |
|---|---|---|
| Order not found | NotFound | 404 |
| min_amount > max_amount | InvalidArgument | 400 |
| Order already cancelled | FailedPrecondition | 409 |
| Database or internal failure | Internal | 500 |

---

## Testing

```bash
# Normal order — creates order, processes payment, triggers notification log
curl -X POST http://localhost:8080/orders \
  -H "Content-Type: application/json" \
  -d '{"customer_id":"c1","customer_email":"alice@example.com","amount":9999,"currency":"USD"}'

# Get order
curl http://localhost:8080/orders/<id>

# Cancel order
curl -X PATCH http://localhost:8080/orders/<id>/cancel

# Revenue
curl "http://localhost:8080/revenue?customer_id=c1"

# List payments with amount range
grpcurl -plaintext -d '{"min_amount":5000,"max_amount":30000}' \
  localhost:9091 payment.PaymentService/ListPayments

# Subscribe to order updates (server streaming)
grpcurl -plaintext -d '{"order_id":"<id>"}' \
  localhost:9090 order.OrderService/SubscribeToOrderUpdates

# DLQ demo — fails 3 times, message moves to payment.completed.dlq
curl -X POST http://localhost:8080/orders \
  -H "Content-Type: application/json" \
  -d '{"customer_id":"c1","customer_email":"fail@test.com","amount":500,"currency":"USD"}'

# Watch notification logs
docker logs notification-service -f
```

**Payment Service logs interceptor output for every gRPC call:**
```
[gRPC] method=/payment.PaymentService/ProcessPayment duration=2.1ms error=<nil>
```

**Notification Service expected output:**
```
[Notification] Sent email to alice@example.com for Order #<uuid>. Amount: $99.99
[Consumer] Retry 1/3 for msg_id=...: DLQ simulation
[Consumer] Retry 2/3 for msg_id=...: DLQ simulation
[Consumer] Max retries (3) reached for msg_id=... — sending to DLQ
```


## Author: Usen Asylan
### for the assignment3 of Advance programming 2