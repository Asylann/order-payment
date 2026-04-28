package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Asylann/order-service/internal/order/model"
)

// PostgresRepository is the pgx/v5-backed repository for orders.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

// Save inserts a new order record.
func (r *PostgresRepository) Save(ctx context.Context, order *model.Order) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO orders (id, customer_id, amount, currency, status, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		order.ID, order.CustomerID, order.Amount, order.Currency, order.Status, order.CreatedAt,
	)
	return err
}

// FindByID retrieves an order by primary key.
func (r *PostgresRepository) FindByID(ctx context.Context, id string) (*model.Order, error) {
	row := r.pool.QueryRow(ctx,
		`SELECT id, customer_id, amount, currency, status, created_at FROM orders WHERE id = $1`,
		id,
	)
	o := &model.Order{}
	if err := row.Scan(&o.ID, &o.CustomerID, &o.Amount, &o.Currency, &o.Status, &o.CreatedAt); err != nil {
		return nil, err
	}
	return o, nil
}

// UpdateStatus changes an order's status field.
func (r *PostgresRepository) UpdateStatus(ctx context.Context, id, status string) error {
	result, err := r.pool.Exec(ctx,
		`UPDATE orders SET status = $1 WHERE id = $2`,
		status, id,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("order %s not found", id)
	}
	return nil
}

// GetRevenueByCustomer aggregates paid order amounts for a customer.
// Always returns a result (zero values if no paid orders exist).
func (r *PostgresRepository) GetRevenueByCustomer(ctx context.Context, customerID string) (*model.RevenueResult, error) {
	row := r.pool.QueryRow(ctx,
		`SELECT $1::TEXT,
		        COALESCE(SUM(amount), 0)::BIGINT,
		        COUNT(*)::BIGINT
		 FROM orders
		 WHERE customer_id = $1 AND status = 'paid'`,
		customerID,
	)
	res := &model.RevenueResult{}
	if err := row.Scan(&res.CustomerID, &res.TotalAmount, &res.OrdersCount); err != nil {
		return nil, err
	}
	return res, nil
}

// notifyPayload mirrors the row_to_json(NEW) shape pushed via pg_notify.
type notifyPayload struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// ListenForUpdates subscribes to the `order_updates` Postgres NOTIFY channel
// and streams matching updates without any time.Sleep polling.
func (r *PostgresRepository) ListenForUpdates(ctx context.Context, orderID string, ch chan<- *model.OrderStatusUpdate, errCh chan<- error) {
	// Acquire a dedicated connection for LISTEN (must not return it to the pool
	// until we're done streaming).
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		errCh <- fmt.Errorf("acquire connection: %w", err)
		return
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "LISTEN order_updates"); err != nil {
		errCh <- fmt.Errorf("LISTEN failed: %w", err)
		return
	}

	for {
		// WaitForNotification blocks until a NOTIFY arrives or ctx is cancelled —
		// no time.Sleep required.
		notification, err := conn.Conn().WaitForNotification(ctx)
		if err != nil {
			// Context cancelled means client disconnected — not an error.
			if ctx.Err() != nil {
				errCh <- nil
				return
			}
			errCh <- fmt.Errorf("wait for notification: %w", err)
			return
		}

		var payload notifyPayload
		if err := json.Unmarshal([]byte(notification.Payload), &payload); err != nil {
			// Ignore malformed payloads.
			continue
		}

		// Filter by order ID when specified.
		if orderID != "" && payload.ID != orderID {
			continue
		}

		ch <- &model.OrderStatusUpdate{
			OrderID: payload.ID,
			Status:  payload.Status,
			Message: fmt.Sprintf("Order %s status changed to %s", payload.ID, payload.Status),
		}
	}
}
