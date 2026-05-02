package model

import "context"

// PaymentEvent mirrors the PaymentCompletedEvent proto contract.
// Received as JSON from the RabbitMQ queue payment.completed.
type PaymentEvent struct {
	MessageID     string `json:"message_id"`     // idempotency key — stored in processed_messages
	OrderID       string `json:"order_id"`
	Amount        int64  `json:"amount"`         // cents
	CustomerEmail string `json:"customer_email"`
	Status        string `json:"status"`
}

// MessageRepository tracks which message_ids have already been processed.
type MessageRepository interface {
	IsProcessed(ctx context.Context, messageID string) (bool, error)
	MarkProcessed(ctx context.Context, messageID string) error
}

// NotificationUseCase is the business-logic contract.
type NotificationUseCase interface {
	Handle(ctx context.Context, event PaymentEvent) error
}
