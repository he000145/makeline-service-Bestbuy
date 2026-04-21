package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/messaging/azservicebus"
	"github.com/Azure/go-amqp"
)

func getOrdersFromQueue() ([]Order, error) {
	ctx := context.Background()

	var orders []Order

	// Get queue name from environment variable
	orderQueueName := os.Getenv("ORDER_QUEUE_NAME")
	if orderQueueName == "" {
		log.Printf("ORDER_QUEUE_NAME is not set")
		return nil, errors.New("ORDER_QUEUE_NAME is not set")
	}

	// check if USE_WORKLOAD_IDENTITY_AUTH is set
	useWorkloadIdentityAuth := os.Getenv("USE_WORKLOAD_IDENTITY_AUTH")
	if useWorkloadIdentityAuth == "" {
		useWorkloadIdentityAuth = "false"
	}

	orderQueueHostName := os.Getenv("AZURE_SERVICEBUS_FULLYQUALIFIEDNAMESPACE")
	if orderQueueHostName == "" {
		orderQueueHostName = os.Getenv("ORDER_QUEUE_HOSTNAME")
	}

	if orderQueueHostName != "" && useWorkloadIdentityAuth == "true" {
		cred, err := azidentity.NewDefaultAzureCredential(nil)
		if err != nil {
			log.Printf("failed to obtain a workload identity credential: %v", err)
			return nil, err
		}

		client, err := azservicebus.NewClient(orderQueueHostName, cred, nil)
		if err != nil {
			log.Printf("failed to obtain a service bus client with workload identity credential: %v", err)
			return nil, err
		}
		log.Printf("Connected to Azure Service Bus with workload identity")

		receiver, err := client.NewReceiverForQueue(orderQueueName, nil)
		if err != nil {
			log.Printf("failed to create receiver: %v", err)
			return nil, err
		}
		defer receiver.Close(context.TODO())

		messages, err := receiver.ReceiveMessages(context.TODO(), 10, nil)
		if err != nil {
			log.Printf("failed to receive messages: %v", err)
			return nil, err
		}

		for _, message := range messages {
			order, err := unmarshalOrderFromQueue(message.Body)
			if err != nil {
				log.Printf("failed to unmarshal message: %v", err)
				return nil, err
			}

			orders = append(orders, order)

			err = receiver.CompleteMessage(context.TODO(), message, nil)
			if err != nil {
				log.Printf("failed to complete message: %v", err)
				return nil, err
			}
		}
	} else {
		// Get order queue connection string from environment variable
		orderQueueUri := os.Getenv("ORDER_QUEUE_URI")
		if orderQueueUri == "" {
			log.Printf("ORDER_QUEUE_URI is not set")
			return nil, errors.New("ORDER_QUEUE_URI is not set")
		}

		// Get queue username from environment variable
		orderQueueUsername := os.Getenv("ORDER_QUEUE_USERNAME")
		if orderQueueUsername == "" {
			log.Printf("ORDER_QUEUE_USERNAME is not set")
			return nil, errors.New("ORDER_QUEUE_USERNAME is not set")
		}

		// Get queue password from environment variable
		orderQueuePassword := os.Getenv("ORDER_QUEUE_PASSWORD")
		if orderQueuePassword == "" {
			log.Printf("ORDER_QUEUE_PASSWORD is not set")
			return nil, errors.New("ORDER_QUEUE_PASSWORD is not set")
		}

		// Connect to order queue
		conn, err := amqp.Dial(ctx, orderQueueUri, &amqp.ConnOptions{
			SASLType: amqp.SASLTypePlain(orderQueueUsername, orderQueuePassword),
		})
		if err != nil {
			log.Printf("%s: %s", "failed to connect to order queue", err)
			return nil, err
		}
		defer conn.Close()

		session, err := conn.NewSession(ctx, nil)
		if err != nil {
			log.Printf("unable to create a new session")
			return nil, err
		}

		{
			// create a receiver
			receiver, err := session.NewReceiver(ctx, orderQueueName, nil)
			if err != nil {
				log.Printf("creating receiver link: %s", err)
				return nil, err
			}
			defer func() {
				ctx, cancel := context.WithTimeout(ctx, 1*time.Second)
				receiver.Close(ctx)
				cancel()
			}()

			for {
				ctx, cancel := context.WithTimeout(ctx, 1*time.Second)

				// receive next message
				msg, err := receiver.Receive(ctx, nil)
				cancel()
				if err != nil {
					if err.Error() == "context deadline exceeded" {
						break
					} else {
						return nil, err
					}
				}

				log.Printf("Received queue message for electronics order processing")

				order, err := unmarshalOrderFromQueue(msg.GetData())
				if err != nil {
					log.Printf("failed to unmarshal message: %s", err)
					return nil, err
				}

				orders = append(orders, order)

				// accept message
				if err = receiver.AcceptMessage(context.TODO(), msg); err != nil {
					log.Printf("failure accepting message: %s", err)
					orders = orders[:len(orders)-1]
				}
			}
		}
	}
	return orders, nil
}

func unmarshalOrderFromQueue(data []byte) (Order, error) {
	normalizedPayload, err := normalizeQueuedPayload(data)
	if err != nil {
		return Order{}, err
	}

	var order Order

	err = json.Unmarshal(normalizedPayload, &order)
	if err != nil {
		log.Printf("failed to unmarshal order: %v\n", err)
		return Order{}, err
	}

	order.OrderID = strings.TrimSpace(order.OrderID)
	if order.OrderID == "" {
		log.Printf("Queue payload did not include id/orderId, generating a local order id")
		order.OrderID = strconv.FormatInt(time.Now().UnixNano(), 10)
	}

	order.Status = Pending

	return order, nil
}

func normalizeQueuedPayload(data []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, errors.New("empty order payload")
	}

	if trimmed[0] != '"' {
		return trimmed, nil
	}

	var jsonPayload string
	if err := json.Unmarshal(trimmed, &jsonPayload); err != nil {
		return nil, err
	}

	return []byte(strings.TrimSpace(jsonPayload)), nil
}
