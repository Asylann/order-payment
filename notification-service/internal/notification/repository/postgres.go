package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Asylann/notification-service/internal/notification/model"
)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) model.MessageRepository {
	return &PostgresRepository{pool: pool}
}

// IsProcessed returns true if the message_id already exists in processed_messages.
func (r *PostgresRepository) IsProcessed(ctx context.Context, messageID string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM processed_messages WHERE message_id = $1)`,
		messageID,
	).Scan(&exists)
	return exists, err
}

// MarkProcessed inserts the message_id; ON CONFLICT DO NOTHING ensures idempotency.
func (r *PostgresRepository) MarkProcessed(ctx context.Context, messageID string) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO processed_messages (message_id) VALUES ($1) ON CONFLICT DO NOTHING`,
		messageID,
	)
	return err
}
