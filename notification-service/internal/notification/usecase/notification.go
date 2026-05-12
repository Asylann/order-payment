package usecase

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/Asylann/notification-service/internal/notification/model"
)

// DLQTriggerEmail is the sentinel email used to demonstrate DLQ movement during defense.
const DLQTriggerEmail = "fail@test.com"

// backoffDelays defines the wait time before each retry attempt.
// attempt 1 fails → wait 2s → attempt 2 fails → wait 4s → attempt 3 fails → error → DLQ
var backoffDelays = []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second}

type notificationUseCase struct {
	repo   model.MessageRepository // Redis-backed idempotency store
	sender model.EmailSender       // Simulated or Real SMTP adapter
}

func NewNotificationUseCase(repo model.MessageRepository, sender model.EmailSender) model.NotificationUseCase {
	return &notificationUseCase{repo: repo, sender: sender}
}

// Handle is the core business logic for processing a PaymentEvent:
// 1. Redis idempotency check (fast path).
// 2. DLQ simulation trigger.
// 3. Send email via adapter with exponential backoff.
// 4. Mark as processed in Redis ONLY after successful send.
func (uc *notificationUseCase) Handle(ctx context.Context, event model.PaymentEvent) error {
	// --- 1. Idempotency check (Redis) ---
	alreadyDone, err := uc.repo.IsProcessed(ctx, event.MessageID)
	if err != nil {
		return fmt.Errorf("idempotency check failed: %w", err)
	}
	if alreadyDone {
		log.Printf("[Notification] Duplicate message_id=%s — skipped (Redis hit)", event.MessageID)
		return nil // ACK without re-processing
	}

	// --- 2. DLQ simulation trigger ---
	if event.CustomerEmail == DLQTriggerEmail {
		return errors.New("DLQ simulation: triggered by customer_email=fail@test.com")
	}

	// --- 3. Send email with Exponential Backoff ---
	dollars := float64(event.Amount) / 100.0
	subject := fmt.Sprintf("Payment Confirmation for Order #%s", event.OrderID)
	body := fmt.Sprintf(
		"[Notification] Sent email to %s for Order #%s. Amount: $%.2f",
		event.CustomerEmail, event.OrderID, dollars,
	)

	var sendErr error
	for attempt := 0; attempt < len(backoffDelays); attempt++ {
		sendErr = uc.sender.Send(ctx, event.CustomerEmail, subject, body)
		if sendErr == nil {
			break
		}
		delay := backoffDelays[attempt]
		log.Printf("[Worker] Attempt %d/%d failed: %v — retrying in %s",
			attempt+1, len(backoffDelays), sendErr, delay)
		time.Sleep(delay)
	}
	if sendErr != nil {
		return fmt.Errorf("all provider attempts failed: %w", sendErr)
	}

	// --- 4. Log confirmation and mark as processed (ONLY after successful send) ---
	log.Printf(body)

	if err := uc.repo.MarkProcessed(ctx, event.MessageID); err != nil {
		return fmt.Errorf("mark processed failed: %w", err)
	}

	return nil
}
