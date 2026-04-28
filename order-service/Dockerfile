# ── Build stage ──────────────────────────────────────────────────────────────
FROM golang:1.24-alpine AS builder

WORKDIR /app

ENV GONOSUMDB=github.com/Asylann/*
ENV GOFLAGS=-mod=mod

COPY . .
RUN go mod tidy
RUN CGO_ENABLED=0 GOOS=linux go build -o order-service ./cmd/main.go

FROM alpine:latest

WORKDIR /app
COPY --from=builder /app/order-service .
COPY .env .

EXPOSE 8080
EXPOSE 9090
CMD ["./order-service"]
