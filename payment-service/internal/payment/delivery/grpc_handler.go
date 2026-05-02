package delivery

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Asylann/ap2_generated"
	"github.com/Asylann/payment-service/internal/payment/model"
)

// PaymentGRPCHandler implements ap2_generated.PaymentServiceServer.
type PaymentGRPCHandler struct {
	pb.UnimplementedPaymentServiceServer
	useCase model.PaymentUseCase
}

func NewPaymentGRPCHandler(uc model.PaymentUseCase) *PaymentGRPCHandler {
	return &PaymentGRPCHandler{useCase: uc}
}

// ProcessPayment handles the unary ProcessPayment RPC.
// req.CustomerEmail is populated by the Order Service and forwarded here.
// NOTE: requires ap2_generated to be regenerated after the proto push so
//       that pb.PaymentRequest carries the customer_email field.
func (h *PaymentGRPCHandler) ProcessPayment(ctx context.Context, req *pb.PaymentRequest) (*pb.PaymentResponse, error) {
	payment, err := h.useCase.ProcessPayment(ctx, req.OrderId, req.Amount, req.Currency, req.CustomerEmail)
	if err != nil {
		return nil, err
	}
	return &pb.PaymentResponse{
		PaymentId: payment.ID,
		Status:    payment.Status,
		CreatedAt: timestamppb.New(payment.CreatedAt),
	}, nil
}

// ListPayments handles the unary ListPayments RPC with optional amount-range filtering.
func (h *PaymentGRPCHandler) ListPayments(ctx context.Context, req *pb.ListPaymentsRequest) (*pb.ListPaymentsResponse, error) {
	payments, err := h.useCase.ListPayments(ctx, req.MinAmount, req.MaxAmount)
	if err != nil {
		return nil, err
	}
	var pbPayments []*pb.PaymentResponse
	for _, p := range payments {
		pbPayments = append(pbPayments, &pb.PaymentResponse{
			PaymentId: p.ID,
			Status:    p.Status,
			CreatedAt: timestamppb.New(p.CreatedAt),
		})
	}
	return &pb.ListPaymentsResponse{Payments: pbPayments}, nil
}
