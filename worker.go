package main

import (
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

var orderImportLock sync.Mutex
var orderStatusLock sync.Mutex

func startOrderWorker(orderService *OrderService) {
	if strings.EqualFold(os.Getenv("ORDER_WORKER_ENABLED"), "false") {
		log.Printf("Automatic order processing is disabled")
		return
	}

	startQueueImportWorker(orderService)
	startOrderStatusWorker(orderService)
}

func startQueueImportWorker(orderService *OrderService) {
	intervalSeconds := getEnvInt("ORDER_QUEUE_POLL_INTERVAL_SECONDS", 5)
	log.Printf("Starting background queue import worker with a %d second polling interval", intervalSeconds)

	go func() {
		if err := runQueueImportCycle(orderService); err != nil {
			log.Printf("Initial background queue import failed: %v", err)
		}

		ticker := time.NewTicker(time.Duration(intervalSeconds) * time.Second)
		defer ticker.Stop()

		for range ticker.C {
			if err := runQueueImportCycle(orderService); err != nil {
				log.Printf("Background queue import failed: %v", err)
			}
		}
	}()
}

func startOrderStatusWorker(orderService *OrderService) {
	intervalSeconds := getEnvInt("ORDER_WORKER_INTERVAL_SECONDS", 10)
	log.Printf("Starting electronics order status worker with a %d second polling interval", intervalSeconds)

	go func() {
		ticker := time.NewTicker(time.Duration(intervalSeconds) * time.Second)
		defer ticker.Stop()

		for range ticker.C {
			if err := runOrderProcessingCycle(orderService); err != nil {
				log.Printf("Order status worker cycle failed: %v", err)
			}
		}
	}()
}

func runOrderProcessingCycle(orderService *OrderService) error {
	orderStatusLock.Lock()
	defer orderStatusLock.Unlock()

	completedCount, err := moveOrders(orderService, Processing, Completed)
	if err != nil {
		return err
	}
	if completedCount > 0 {
		log.Printf("Completed %d electronics order(s)", completedCount)
	}

	processingCount, err := moveOrders(orderService, Pending, Processing)
	if err != nil {
		return err
	}
	if processingCount > 0 {
		log.Printf("Moved %d order(s) from pending to processing", processingCount)
	}

	return nil
}

func runQueueImportCycle(orderService *OrderService) error {
	orderImportLock.Lock()
	defer orderImportLock.Unlock()

	importedCount, err := syncOrdersFromQueue(orderService)
	if err != nil {
		return err
	}
	if importedCount > 0 {
		log.Printf("Imported %d new electronics order(s) from the queue", importedCount)
	}

	return nil
}

func syncOrdersFromQueue(orderService *OrderService) (int, error) {
	orders, err := getOrdersFromQueue()
	if err != nil {
		return 0, err
	}

	if err := orderService.repo.InsertOrders(orders); err != nil {
		return 0, err
	}

	return len(orders), nil
}

func moveOrders(orderService *OrderService, from Status, to Status) (int, error) {
	orders, err := orderService.repo.GetOrdersByStatus(from)
	if err != nil {
		return 0, err
	}

	var moved int
	for _, order := range orders {
		order.Status = to
		if err := orderService.UpdateOrder(order); err != nil {
			return moved, err
		}
		moved++
	}

	return moved, nil
}

func getEnvInt(varName string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(varName))
	if value == "" {
		return fallback
	}

	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		log.Printf("Invalid value for %s=%q, using %d", varName, value, fallback)
		return fallback
	}

	return parsed
}
