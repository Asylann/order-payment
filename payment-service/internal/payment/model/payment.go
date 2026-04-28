package model

import (
	"context"
	"time"
)

// Payment is the core domain entity.
type Payment struct {
	ID        string
	OrderID   string
	Amount    int64
	Currency  string
	Status    string
	CreatedAt time.Time
}

// PaymentRepository defines the persistence contract.
type PaymentRepository interface {
	Save(ctx context.Context, p *Payment) error
	FindByAmountRange(ctx context.Context, min, max int64) ([]*Payment, error)
}

// PaymentUseCase defines the business-logic contract.
type PaymentUseCase interface {
	ProcessPayment(ctx context.Context, orderID string, amount int64, currency string) (*Payment, error)
	ListPayments(ctx context.Context, min, max int64) ([]*Payment, error)
}
