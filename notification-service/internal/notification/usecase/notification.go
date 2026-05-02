package usecase

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/Asylann/notification-service/internal/notification/model"
)

// DLQTriggerEmail is the sentinel value used to demonstrate DLQ movement during the defense.
// Send an order with customer_email = "fail@test.com" to trigger it.
const DLQTriggerEmail = "fail@test.com"

type notificationUseCase struct {
	repo model.MessageRepository
}

func NewNotificationUseCase(repo model.MessageRepository) model.NotificationUseCase {
	return &notificationUseCase{repo: repo}
}

// Handle is the core business logic:
// 1. Idempotency check using message_id as the primary key.
// 2. DLQ simulation trigger (for defense demo).
// 3. Log the email notification.
// 4. Mark message as processed ONLY after successful logging.
func (uc *notificationUseCase) Handle(ctx context.Context, event model.PaymentEvent) error {
	// --- 1. Idempotency check ---
	alreadyDone, err := uc.repo.IsProcessed(ctx, event.MessageID)
	if err != nil {
		return fmt.Errorf("idempotency check failed: %w", err)
	}
	if alreadyDone {
		log.Printf("[Notification] Duplicate message_id=%s — skipped (already processed)", event.MessageID)
		return nil // ACK without re-processing
	}

	// --- 2. DLQ simulation trigger ---
	// During defense: POST /orders with customer_email="fail@test.com"
	// The consumer will Nack this message 3 times → it moves to payment.completed.dlq
	if event.CustomerEmail == DLQTriggerEmail {
		return errors.New("DLQ simulation: triggered by customer_email=fail@test.com")
	}

	// --- 3. Log the email notification ---
	dollars := float64(event.Amount) / 100.0
	log.Printf("[Notification] Sent email to %s for Order #%s. Amount: $%.2f",
		event.CustomerEmail, event.OrderID, dollars)

	// --- 4. Mark as processed — ONLY after the log succeeds ---
	if err := uc.repo.MarkProcessed(ctx, event.MessageID); err != nil {
		return fmt.Errorf("mark processed failed: %w", err)
	}

	return nil
}
