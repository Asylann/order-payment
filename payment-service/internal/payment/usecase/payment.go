package usecase

import (
	"context"
	"log"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Asylann/payment-service/internal/payment/model"
)

type paymentUseCase struct {
	repo      model.PaymentRepository
	publisher model.EventPublisher // may be nil in tests
}

// NewPaymentUseCase wires the use-case to its repository and optional publisher.
func NewPaymentUseCase(repo model.PaymentRepository, publisher model.EventPublisher) model.PaymentUseCase {
	return &paymentUseCase{repo: repo, publisher: publisher}
}

// ProcessPayment creates and persists a new payment, then publishes the event.
func (uc *paymentUseCase) ProcessPayment(ctx context.Context, orderID string, amount int64, currency, customerEmail string) (*model.Payment, error) {
	p := &model.Payment{
		ID:            uuid.New().String(),
		OrderID:       orderID,
		Amount:        amount,
		Currency:      currency,
		CustomerEmail: customerEmail,
		Status:        "success",
		CreatedAt:     time.Now().UTC(),
	}

	if err := uc.repo.Save(ctx, p); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to save payment: %v", err)
	}

	// Publish event after successful DB commit — fire-and-forget so gRPC never fails due to broker.
	if uc.publisher != nil {
		event := model.PaymentEvent{
			MessageID:     p.ID, // payment UUID doubles as idempotency key
			OrderID:       p.OrderID,
			Amount:        p.Amount,
			CustomerEmail: p.CustomerEmail,
			Status:        p.Status,
		}
		if err := uc.publisher.PublishPaymentCompleted(ctx, event); err != nil {
			log.Printf("[PaymentUseCase] WARNING: failed to publish event for %s: %v", p.ID, err)
		}
	}

	return p, nil
}

// ListPayments returns payments filtered by amount range.
// Validation: min <= max when both are specified.
func (uc *paymentUseCase) ListPayments(ctx context.Context, min, max int64) ([]*model.Payment, error) {
	if min > 0 && max > 0 && min > max {
		return nil, status.Error(codes.InvalidArgument, "min_amount must be less than or equal to max_amount")
	}
	payments, err := uc.repo.FindByAmountRange(ctx, min, max)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list payments: %v", err)
	}
	return payments, nil
}
