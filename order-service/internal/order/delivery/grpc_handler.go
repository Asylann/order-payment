package delivery

import (
	"log"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Asylann/ap2_generated"
	"github.com/Asylann/order-service/internal/order/model"
)

// OrderGRPCHandler implements ap2_generated.OrderServiceServer.
type OrderGRPCHandler struct {
	pb.UnimplementedOrderServiceServer
	repo model.OrderRepository
}

func NewOrderGRPCHandler(repo model.OrderRepository) *OrderGRPCHandler {
	return &OrderGRPCHandler{repo: repo}
}

// SubscribeToOrderUpdates is a server-side streaming RPC.
func (h *OrderGRPCHandler) SubscribeToOrderUpdates(req *pb.OrderRequest, stream pb.OrderService_SubscribeToOrderUpdatesServer) error {
	ctx := stream.Context()

	ch := make(chan *model.OrderStatusUpdate, 16)
	errCh := make(chan error, 1)

	go h.repo.ListenForUpdates(ctx, req.OrderId, ch, errCh)

	for {
		select {
		case update := <-ch:
			if err := stream.Send(&pb.OrderStatusUpdate{
				OrderId: update.OrderID,
				Status:  update.Status,
				Message: update.Message,
			}); err != nil {
				log.Printf("[gRPC stream] send error: %v", err)
				return status.Errorf(codes.Internal, "stream send error: %v", err)
			}

		case err := <-errCh:
			if err == nil {
				// Clean shutdown (context cancelled by client).
				return nil
			}
			return status.Errorf(codes.Internal, "notification listener error: %v", err)

		case <-ctx.Done():
			return nil
		}
	}
}
