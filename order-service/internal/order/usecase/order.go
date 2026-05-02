package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Asylann/ap2_generated"
	"github.com/Asylann/order-service/internal/order/model"
)

type orderUseCase struct {
	repo          model.OrderRepository
	paymentClient pb.PaymentServiceClient
}

func NewOrderUseCase(repo model.OrderRepository, paymentClient pb.PaymentServiceClient) model.OrderUseCase {
	return &orderUseCase{repo: repo, paymentClient: paymentClient}
}

// CreateOrder saves the order then calls the Payment Service via gRPC, forwarding customer_email.
// NOTE: pb.PaymentRequest.CustomerEmail requires ap2_generated to be regenerated after proto push.
func (uc *orderUseCase) CreateOrder(ctx context.Context, customerID, customerEmail string, amount int64, currency string) (*model.Order, error) {
	order := &model.Order{
		ID:            uuid.New().String(),
		CustomerID:    customerID,
		CustomerEmail: customerEmail,
		Amount:        amount,
		Currency:      currency,
		Status:        "pending",
		CreatedAt:     time.Now().UTC(),
	}

	if err := uc.repo.Save(ctx, order); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to save order: %v", err)
	}

	payResp, err := uc.paymentClient.ProcessPayment(ctx, &pb.PaymentRequest{
		OrderId:       order.ID,
		Amount:        order.Amount,
		Currency:      order.Currency,
		CustomerEmail: customerEmail, // forwarded to Payment Service → published in event
	})
	if err != nil {
		return nil, fmt.Errorf("payment service error: %w", err)
	}

	newStatus := payResp.Status
	if newStatus == "success" {
		newStatus = "paid"
	}
	if err := uc.repo.UpdateStatus(ctx, order.ID, newStatus); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to update order status: %v", err)
	}
	order.Status = newStatus
	return order, nil
}

func (uc *orderUseCase) GetOrder(ctx context.Context, id string) (*model.Order, error) {
	order, err := uc.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, status.Errorf(codes.NotFound, "order %s not found", id)
		}
		return nil, status.Errorf(codes.Internal, "get order: %v", err)
	}
	return order, nil
}

func (uc *orderUseCase) CancelOrder(ctx context.Context, id string) error {
	order, err := uc.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return status.Errorf(codes.NotFound, "order %s not found", id)
		}
		return status.Errorf(codes.Internal, "find order: %v", err)
	}
	if order.Status == "cancelled" {
		return status.Errorf(codes.FailedPrecondition, "order %s is already cancelled", id)
	}
	if err := uc.repo.UpdateStatus(ctx, id, "cancelled"); err != nil {
		return status.Errorf(codes.Internal, "cancel order: %v", err)
	}
	return nil
}

func (uc *orderUseCase) GetRevenueByCustomer(ctx context.Context, customerID string) (*model.RevenueResult, error) {
	if customerID == "" {
		return nil, status.Error(codes.InvalidArgument, "customer_id is required")
	}
	result, err := uc.repo.GetRevenueByCustomer(ctx, customerID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "get revenue: %v", err)
	}
	return result, nil
}
