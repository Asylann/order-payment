package usecase

import (
	"context"
	"errors"
	"fmt"
	"log"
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
	cache         model.OrderCache  // nil-safe; may be absent in tests
	cacheTTL      time.Duration
}

func NewOrderUseCase(
	repo model.OrderRepository,
	paymentClient pb.PaymentServiceClient,
	cache model.OrderCache,
	cacheTTL time.Duration,
) model.OrderUseCase {
	return &orderUseCase{
		repo:          repo,
		paymentClient: paymentClient,
		cache:         cache,
		cacheTTL:      cacheTTL,
	}
}

// CreateOrder saves the order, calls Payment Service via gRPC, then invalidates any stale cache.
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
		CustomerEmail: customerEmail,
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

	// Invalidate cache — order status has changed from "pending" to "paid".
	uc.cacheDelete(ctx, order.ID)

	return order, nil
}

// GetOrder implements the Cache-aside pattern:
// 1. Check Redis → hit → return immediately.
// 2. Miss → query Postgres → store in Redis with TTL → return.
func (uc *orderUseCase) GetOrder(ctx context.Context, id string) (*model.Order, error) {
	if uc.cache != nil {
		if order, err := uc.cache.Get(ctx, id); err == nil && order != nil {
			log.Printf("[Cache] HIT  order:%s", id)
			return order, nil
		}
	}

	order, err := uc.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, status.Errorf(codes.NotFound, "order %s not found", id)
		}
		return nil, status.Errorf(codes.Internal, "get order: %v", err)
	}

	if uc.cache != nil {
		if err := uc.cache.Set(ctx, order, uc.cacheTTL); err != nil {
			log.Printf("[Cache] SET failed for order:%s: %v", id, err)
		} else {
			log.Printf("[Cache] MISS order:%s — cached for %s", id, uc.cacheTTL)
		}
	}

	return order, nil
}

// CancelOrder cancels an order and immediately deletes the cache key.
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

	// Atomic invalidation — delete immediately after the DB update.
	uc.cacheDelete(ctx, id)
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

// cacheDelete is nil-safe and logs on error without propagating it.
func (uc *orderUseCase) cacheDelete(ctx context.Context, id string) {
	if uc.cache == nil {
		return
	}
	if err := uc.cache.Del(ctx, id); err != nil {
		log.Printf("[Cache] DEL failed for order:%s: %v", id, err)
	} else {
		log.Printf("[Cache] DEL  order:%s — invalidated", id)
	}
}
