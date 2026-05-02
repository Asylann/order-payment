package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Asylann/payment-service/internal/payment/model"
)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

// Save persists a Payment record including customer_email.
func (r *PostgresRepository) Save(ctx context.Context, p *model.Payment) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO payments (id, order_id, amount, currency, customer_email, status, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		p.ID, p.OrderID, p.Amount, p.Currency, p.CustomerEmail, p.Status, p.CreatedAt,
	)
	return err
}

// FindByAmountRange returns payments filtered by optional min/max (0 = no limit).
func (r *PostgresRepository) FindByAmountRange(ctx context.Context, min, max int64) ([]*model.Payment, error) {
	query := `SELECT id, order_id, amount, currency, customer_email, status, created_at FROM payments WHERE TRUE`
	args := []any{}
	argIdx := 1

	if min > 0 {
		query += fmt.Sprintf(" AND amount >= $%d", argIdx)
		args = append(args, min)
		argIdx++
	}
	if max > 0 {
		query += fmt.Sprintf(" AND amount <= $%d", argIdx)
		args = append(args, max)
	}

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var payments []*model.Payment
	for rows.Next() {
		p := &model.Payment{}
		if err := rows.Scan(&p.ID, &p.OrderID, &p.Amount, &p.Currency, &p.CustomerEmail, &p.Status, &p.CreatedAt); err != nil {
			return nil, err
		}
		payments = append(payments, p)
	}
	return payments, rows.Err()
}
