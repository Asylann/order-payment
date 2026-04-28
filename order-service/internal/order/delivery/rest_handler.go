package delivery

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Asylann/order-service/internal/order/model"
)

// RestHandler holds REST (Gin) handlers for the Order Service.
type RestHandler struct {
	useCase model.OrderUseCase
}

func NewRestHandler(uc model.OrderUseCase) *RestHandler {
	return &RestHandler{useCase: uc}
}

// createOrderRequest is the JSON body for POST /orders.
type createOrderRequest struct {
	CustomerID string `json:"customer_id" binding:"required"`
	Amount     int64  `json:"amount"      binding:"required,gt=0"`
	Currency   string `json:"currency"    binding:"required"`
}

// CreateOrder godoc
// POST /orders
func (h *RestHandler) CreateOrder(c *gin.Context) {
	var req createOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	order, err := h.useCase.CreateOrder(c.Request.Context(), req.CustomerID, req.Amount, req.Currency)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusCreated, order)
}

// GetOrder godoc
// GET /orders/:id
func (h *RestHandler) GetOrder(c *gin.Context) {
	order, err := h.useCase.GetOrder(c.Request.Context(), c.Param("id"))
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, order)
}

// CancelOrder godoc
// PATCH /orders/:id/cancel
func (h *RestHandler) CancelOrder(c *gin.Context) {
	if err := h.useCase.CancelOrder(c.Request.Context(), c.Param("id")); err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "order cancelled successfully"})
}

// GetRevenueByCustomer godoc
// GET /revenue?customer_id=<id>
func (h *RestHandler) GetRevenueByCustomer(c *gin.Context) {
	customerID := c.Query("customer_id")
	if customerID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "customer_id query param is required"})
		return
	}
	result, err := h.useCase.GetRevenueByCustomer(c.Request.Context(), customerID)
	if err != nil {
		handleError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"customer_id":  result.CustomerID,
		"total_amount": result.TotalAmount,
		"orders_count": result.OrdersCount,
	})
}

// handleError maps gRPC status codes to HTTP status codes.
func handleError(c *gin.Context, err error) {
	st, ok := status.FromError(err)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	switch st.Code() {
	case codes.NotFound:
		c.JSON(http.StatusNotFound, gin.H{"error": st.Message()})
	case codes.InvalidArgument:
		c.JSON(http.StatusBadRequest, gin.H{"error": st.Message()})
	case codes.FailedPrecondition:
		c.JSON(http.StatusConflict, gin.H{"error": st.Message()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": st.Message()})
	}
}
