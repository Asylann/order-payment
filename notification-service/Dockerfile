# ── Build stage ───────────────────────────────────────────────────────────────
FROM golang:1.24-alpine AS builder

WORKDIR /app
ENV GONOSUMDB=github.com/Asylann/*
ENV GOFLAGS=-mod=mod

COPY . .
RUN go mod tidy
RUN CGO_ENABLED=0 GOOS=linux go build -o notification-service ./cmd/main.go

# ── Runtime stage ─────────────────────────────────────────────────────────────
FROM alpine:latest

WORKDIR /app
COPY --from=builder /app/notification-service .
COPY .env .

CMD ["./notification-service"]
