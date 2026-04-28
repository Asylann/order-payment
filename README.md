# Order Payment Microservices

A two-service backend system built with Go, gRPC, Gin, and PostgreSQL following Clean Architecture and a Contract-First approach.

---

## Architecture

The system consists of two independent microservices:

**Order Service** exposes a REST API on port 8080 and a gRPC streaming server on port 9090. It handles order lifecycle management and communicates with the Payment Service over gRPC to process payments when an order is created. Real-time order status updates are pushed to gRPC stream subscribers using PostgreSQL LISTEN/NOTIFY, with no polling.

**Payment Service** exposes a gRPC server on port 9091. It processes payments and supports listing payments filtered by an amount range. All gRPC calls are wrapped by a logging interceptor that records the method name and execution duration.

Each service has its own PostgreSQL database. There are no shared databases or shared Go modules between them.

---

## Directory Structure

```
order_payment/
  docker-compose.yml
  scripts/
    order_notify.sql       SQL init for order_db: table + NOTIFY trigger
    payment_init.sql       SQL init for payment_db: table
  order-service/
    cmd/main.go            Entry point: starts HTTP and gRPC servers
    pkg/db/postgres.go     pgx/v5 connection pool
    internal/order/
      model/               Order entity and repository/usecase interfaces
      repository/          pgx/v5 Postgres implementation + LISTEN/NOTIFY
      usecase/             Business logic, calls Payment Service via gRPC
      delivery/
        rest_handler.go    Gin HTTP handlers
        grpc_handler.go    gRPC streaming handler
    .env  go.mod  Dockerfile
  payment-service/
    cmd/main.go            Entry point: starts gRPC server with interceptor
    pkg/db/postgres.go     pgx/v5 connection pool
    internal/payment/
      model/               Payment entity and repository/usecase interfaces
      repository/          pgx/v5 Postgres implementation
      usecase/             Business logic with amount range validation
      delivery/
        grpc_handler.go    gRPC handlers for ProcessPayment and ListPayments
        interceptor.go     Logging interceptor (method name + duration)
    .env  go.mod  Dockerfile
```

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
```

---

## Running

```bash
cd order_payment
docker compose up --build
```

This starts two Postgres instances, the Payment Service, and the Order Service. The SQL init scripts run automatically on first startup to create tables and the NOTIFY trigger.

---

## REST Endpoints (Order Service, port 8080)

| Method | Path | Description |
|--------|------|-------------|
| POST | /orders | Create an order. Calls Payment Service internally via gRPC. |
| GET | /orders/:id | Get a single order by ID. |
| PATCH | /orders/:id/cancel | Cancel an order. |
| GET | /revenue?customer_id= | Get total paid amount and order count for a customer. |

**POST /orders request body**
```json
{ "customer_id": "c1", "amount": 15000, "currency": "USD" }
```

**GET /revenue response**
```json
{ "customer_id": "c1", "total_amount": 40000, "orders_count": 2 }
```

Amount values are in cents (integer).

---

## gRPC Methods

**Payment Service (port 9091)**

`ProcessPayment` - processes a payment for a given order ID and amount.

`ListPayments` - returns all payments, optionally filtered by amount range. Set `min_amount` or `max_amount` to 0 to skip that bound. If both are provided and `min_amount > max_amount`, the call returns a gRPC `InvalidArgument` error.

**Order Service (port 9090)**

`SubscribeToOrderUpdates` - server-side streaming RPC. The client sends an order ID and receives a stream of status update messages in real time. Updates are triggered by PostgreSQL NOTIFY, which fires on every INSERT or UPDATE to the orders table.

---

## Generated Protobuf Contract

Both services import `github.com/Asylann/ap2_generated` directly with no replace directives. The proto definitions are maintained in a separate repository (`ap2_protoc`) and the generated Go code is published automatically via GitHub Actions.

---

## Error Codes

| Situation | gRPC code | HTTP status |
|-----------|-----------|-------------|
| Order not found | NotFound | 404 |
| min_amount > max_amount | InvalidArgument | 400 |
| Order already cancelled | FailedPrecondition | 409 |
| Database or internal failure | Internal | 500 |

---

## Testing

Run the services with Docker Compose, then use curl for REST and grpcurl for gRPC calls.

```bash
# Create order
curl -s -X POST http://localhost:8080/orders \
  -H "Content-Type: application/json" \
  -d '{"customer_id":"c1","amount":15000,"currency":"USD"}' | jq .

# Get order
curl -s http://localhost:8080/orders/<id> | jq .

# Cancel order
curl -s -X PATCH http://localhost:8080/orders/<id>/cancel | jq .

# Revenue
curl -s "http://localhost:8080/revenue?customer_id=c1" | jq .

# List payments with range filter
grpcurl -plaintext \
  -d '{"min_amount":5000,"max_amount":30000}' \
  localhost:9091 payment.PaymentService/ListPayments

# Subscribe to order updates (streams until cancelled)
grpcurl -plaintext \
  -d '{"order_id":"<id>"}' \
  localhost:9090 order.OrderService/SubscribeToOrderUpdates
```

Payment Service logs interceptor output for every call:
```
[gRPC] method=/payment.PaymentService/ProcessPayment duration=2.1ms error=<nil>
```
