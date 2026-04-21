package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type remoteOrderStatusSyncer struct {
	baseURL string
	client  *http.Client
}

type orderStatusPatch struct {
	Status Status `json:"status"`
}

func newOrderStatusSyncerFromEnv() OrderStatusSyncer {
	baseURL := strings.TrimSpace(os.Getenv("ORDER_SERVICE_URL"))
	if baseURL == "" {
		log.Printf("Order status sync to order-service is disabled because ORDER_SERVICE_URL is not set")
		return nil
	}

	trimmedBaseURL := strings.TrimRight(baseURL, "/")
	log.Printf("Order status sync to order-service is enabled at %s", trimmedBaseURL)

	return &remoteOrderStatusSyncer{
		baseURL: trimmedBaseURL,
		client: &http.Client{
			Timeout: 5 * time.Second,
		},
	}
}

func (s *remoteOrderStatusSyncer) SyncOrderStatus(order Order) error {
	orderID := strings.TrimSpace(order.OrderID)
	if orderID == "" {
		return fmt.Errorf("order id is required")
	}

	endpoint, err := url.JoinPath(s.baseURL, "orders", orderID)
	if err != nil {
		return fmt.Errorf("build sync URL: %w", err)
	}

	payload, err := json.Marshal(orderStatusPatch{Status: order.Status})
	if err != nil {
		return fmt.Errorf("marshal order payload: %w", err)
	}

	request, err := http.NewRequest(http.MethodPatch, endpoint, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create sync request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")

	response, err := s.client.Do(request)
	if err != nil {
		return fmt.Errorf("send sync request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		responseBody, readErr := io.ReadAll(io.LimitReader(response.Body, 1024))
		if readErr != nil {
			return fmt.Errorf("order-service returned %s", response.Status)
		}

		details := strings.TrimSpace(string(responseBody))
		if details == "" {
			return fmt.Errorf("order-service returned %s", response.Status)
		}

		return fmt.Errorf("order-service returned %s: %s", response.Status, details)
	}

	return nil
}
