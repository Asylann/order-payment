package model

import (
	"context"
	"time"
)

// Payment is the core domain entity.
type Payment struct {
	ID            string
	OrderID       string
	Amount        int64
	Currency      string
	CustomerEmail string
	Status        string
	CreatedAt     time.Time
}

// PaymentEvent is the JSON payload published to RabbitMQ after a successful payment.
// The fields mirror the PaymentCompletedEvent proto contract.
type PaymentEvent struct {
	MessageID     string `json:"message_id"`     // payment.ID — idempotency key
	OrderID       string `json:"order_id"`
	Amount        int64  `json:"amount"`         // cents
	CustomerEmail string `json:"customer_email"`
	Status        string `json:"status"`
}

// EventPublisher is the messaging contract used by the use-case layer.
// Keeping it as an interface lets us swap RabbitMQ for any broker in tests.
type EventPublisher interface {
	PublishPaymentCompleted(ctx context.Context, event PaymentEvent) error
	Close() error
}

// PaymentRepository defines the persistence contract.
type PaymentRepository interface {
	Save(ctx context.Context, p *Payment) error
	FindByAmountRange(ctx context.Context, min, max int64) ([]*Payment, error)
}

// PaymentUseCase defines the business-logic contract.
type PaymentUseCase interface {
	ProcessPayment(ctx context.Context, orderID string, amount int64, currency, customerEmail string) (*Payment, error)
	ListPayments(ctx context.Context, min, max int64) ([]*Payment, error)
}
