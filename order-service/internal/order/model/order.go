package model

import (
	"context"
	"time"
)

// Order is the core domain entity.
type Order struct {
	ID            string    `json:"id"`
	CustomerID    string    `json:"customer_id"`
	CustomerEmail string    `json:"customer_email"`
	Amount        int64     `json:"amount"`
	Currency      string    `json:"currency"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
}

// OrderStatusUpdate is used to push streaming notifications.
type OrderStatusUpdate struct {
	OrderID string
	Status  string
	Message string
}

// RevenueResult holds aggregated revenue data for a customer.
type RevenueResult struct {
	CustomerID  string
	TotalAmount int64
	OrdersCount int64
}

// OrderCache defines the caching contract used by the use-case layer.
// Implementations must not be imported directly; use this interface.
type OrderCache interface {
	Get(ctx context.Context, id string) (*Order, error)                // nil, nil = cache miss
	Set(ctx context.Context, order *Order, ttl time.Duration) error
	Del(ctx context.Context, id string) error
}

// OrderRepository defines the persistence contract.
type OrderRepository interface {
	Save(ctx context.Context, order *Order) error
	FindByID(ctx context.Context, id string) (*Order, error)
	UpdateStatus(ctx context.Context, id, status string) error
	GetRevenueByCustomer(ctx context.Context, customerID string) (*RevenueResult, error)
	ListenForUpdates(ctx context.Context, orderID string, ch chan<- *OrderStatusUpdate, errCh chan<- error)
}

// OrderUseCase defines the business-logic contract.
type OrderUseCase interface {
	CreateOrder(ctx context.Context, customerID, customerEmail string, amount int64, currency string) (*Order, error)
	GetOrder(ctx context.Context, id string) (*Order, error)
	CancelOrder(ctx context.Context, id string) error
	GetRevenueByCustomer(ctx context.Context, customerID string) (*RevenueResult, error)
}
