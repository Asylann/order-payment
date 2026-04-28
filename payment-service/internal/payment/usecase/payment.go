package usecase

import (
	"context"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Asylann/payment-service/internal/payment/model"
)

type paymentUseCase struct {
	repo model.PaymentRepository
}

// NewPaymentUseCase wires the use-case to its repository.
func NewPaymentUseCase(repo model.PaymentRepository) model.PaymentUseCase {
	return &paymentUseCase{repo: repo}
}

// ProcessPayment creates and persists a new payment record.
func (uc *paymentUseCase) ProcessPayment(ctx context.Context, orderID string, amount int64, currency string) (*model.Payment, error) {
	p := &model.Payment{
		ID:        uuid.New().String(),
		OrderID:   orderID,
		Amount:    amount,
		Currency:  currency,
		Status:    "success",
		CreatedAt: time.Now().UTC(),
	}
	if err := uc.repo.Save(ctx, p); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to save payment: %v", err)
	}
	return p, nil
}

// ListPayments returns payments filtered by amount range.
// Validation: both min and max must satisfy min <= max.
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
