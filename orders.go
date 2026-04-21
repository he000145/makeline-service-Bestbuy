package main

import (
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
)

type Order struct {
	OrderID    string `json:"orderId"`
	CustomerID string `json:"customerId"`
	Items      []Item `json:"items"`
	Status     Status `json:"status"`
}

func (o *Order) UnmarshalJSON(data []byte) error {
	type rawOrder struct {
		ID         json.RawMessage `json:"id"`
		OrderID    json.RawMessage `json:"orderId"`
		CustomerID json.RawMessage `json:"customerId"`
		Items      []Item          `json:"items"`
		Status     Status          `json:"status"`
	}

	var raw rawOrder
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	orderID, err := parseFlexibleStringField("orderId", raw.OrderID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(orderID) == "" {
		orderID, err = parseFlexibleStringField("id", raw.ID)
		if err != nil {
			return err
		}
	}

	customerID, err := parseFlexibleStringField("customerId", raw.CustomerID)
	if err != nil {
		return err
	}

	o.OrderID = orderID
	o.CustomerID = customerID
	o.Items = raw.Items
	o.Status = normalizeStatus(raw.Status)

	return nil
}

type Status int

const (
	Pending Status = iota
	Processing
	Completed
)

const Complete = Completed

func (s *Status) UnmarshalJSON(data []byte) error {
	var statusAsInt int
	if err := json.Unmarshal(data, &statusAsInt); err == nil {
		*s = normalizeStatus(Status(statusAsInt))
		return nil
	}

	var statusAsString string
	if err := json.Unmarshal(data, &statusAsString); err == nil {
		switch strings.ToLower(strings.TrimSpace(statusAsString)) {
		case "", "pending":
			*s = Pending
		case "processing":
			*s = Processing
		case "completed", "complete":
			*s = Completed
		default:
			return fmt.Errorf("invalid status value %q", statusAsString)
		}
		return nil
	}

	return fmt.Errorf("invalid status payload: %s", string(data))
}

func (s Status) String() string {
	switch s {
	case Pending:
		return "pending"
	case Processing:
		return "processing"
	case Completed:
		return "completed"
	default:
		return "unknown"
	}
}

func normalizeStatus(status Status) Status {
	if status < Pending || status > Completed {
		return Pending
	}
	return status
}

type Item struct {
	Product  int     `json:"productId"`
	Quantity int     `json:"quantity"`
	Price    float64 `json:"price"`
}

type OrderRepo interface {
	GetOrdersByStatus(status Status) ([]Order, error)
	GetPendingOrders() ([]Order, error)
	GetOrder(id string) (Order, error)
	InsertOrders(orders []Order) error
	UpdateOrder(order Order) error
}

type OrderStatusSyncer interface {
	SyncOrderStatus(order Order) error
}

type OrderService struct {
	repo         OrderRepo
	statusSyncer OrderStatusSyncer
}

func NewOrderService(repo OrderRepo) *OrderService {
	return &OrderService{
		repo:         repo,
		statusSyncer: newOrderStatusSyncerFromEnv(),
	}
}

func (s *OrderService) UpdateOrder(order Order) error {
	if err := s.repo.UpdateOrder(order); err != nil {
		return err
	}

	if s.statusSyncer == nil {
		return nil
	}

	if err := s.statusSyncer.SyncOrderStatus(order); err != nil {
		log.Printf("Failed to sync order %s status %s to order-service: %v", order.OrderID, order.Status.String(), err)
		return nil
	}

	log.Printf("Synced order %s status %s to order-service", order.OrderID, order.Status.String())
	return nil
}

func parseFlexibleStringField(name string, data json.RawMessage) (string, error) {
	if len(data) == 0 {
		return "", nil
	}

	var value interface{}
	if err := json.Unmarshal(data, &value); err != nil {
		return "", fmt.Errorf("invalid %s: %w", name, err)
	}

	switch typed := value.(type) {
	case nil:
		return "", nil
	case string:
		return strings.TrimSpace(typed), nil
	case float64:
		return strconv.FormatInt(int64(typed), 10), nil
	default:
		return "", fmt.Errorf("invalid %s type %T", name, typed)
	}
}
