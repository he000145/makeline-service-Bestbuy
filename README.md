# makeline-service

`makeline-service` is the background order-processing service for the CST8915 final project. It is themed as a Best Buy-inspired electronics fulfillment worker that receives new orders from a queue, stores them in a document database, and advances them through a simple demo-friendly workflow.

## What This Service Does

- Receives electronics order messages from a queue.
- Stores newly received orders in MongoDB or Azure Cosmos DB.
- Treats all newly imported orders as `pending`.
- Moves saved orders through `pending -> processing -> completed`.
- Exposes small REST endpoints used by `order-service` and `store-admin`.

## Current Processing Model

This service keeps the existing queue-based integration style.

1. A lightweight worker loop starts automatically when the service boots.
2. A background queue importer polls for new messages after startup and stores them as `pending`.
3. A separate status worker advances saved orders from `pending` to `processing` to `completed`.
4. The default queue polling interval is `5` seconds and can be changed with `ORDER_QUEUE_POLL_INTERVAL_SECONDS`.
5. The default status worker interval is `10` seconds and can be changed with `ORDER_WORKER_INTERVAL_SECONDS`.
6. `GET /order/fetch` is still available as a manual/debug endpoint, but it is no longer required for normal operation.

This makes the demo story easy to explain:

- order created
- makeline-service picks it up from the queue
- order becomes `pending`
- next worker cycle moves it to `processing`
- next worker cycle moves it to `completed`

## Routes

- `GET /health`
  - health check endpoint
- `GET /order/fetch`
  - optional manual/debug endpoint that pulls new orders from the queue and returns current pending orders
- `GET /order/:id`
  - returns a single order by `orderId`
- `PUT /order`
  - updates an existing order status

## Order Payload Shape

The service preserves the existing payload field names:

```json
{
  "orderId": "BB-10001",
  "customerId": "CUST-2048",
  "items": [
    {
      "productId": 501001,
      "quantity": 1,
      "price": 1299.99
    },
    {
      "productId": 502315,
      "quantity": 2,
      "price": 39.99
    }
  ],
  "status": 0
}
```

Notes:

- Incoming queue messages are normalized to `pending`.
- Incoming queue messages accept either `orderId` or `id` as the upstream order identifier. When present, that value is preserved for local storage and status syncs back to `order-service`.
- `status` values are:
  - `0` = `pending`
  - `1` = `processing`
  - `2` = `completed`
- `PUT /order` accepts either numeric status values or the strings `pending`, `processing`, and `completed`.
- `orderId` and `customerId` can be provided as strings. Numeric JSON values are also accepted and normalized to strings.

## Configuration

### Common

- `ORDER_DB_NAME`
- `ORDER_WORKER_INTERVAL_SECONDS`
  - optional, defaults to `10`
- `ORDER_QUEUE_POLL_INTERVAL_SECONDS`
  - optional, defaults to `5`
- `ORDER_WORKER_ENABLED`
  - optional, set to `false` to disable automatic processing
- `ORDER_SERVICE_URL`
  - optional, set to your `order-service` base URL to sync status changes back through `PATCH /orders/:id`
- `APP_VERSION`
  - optional, returned by `/health`

### Queue Configuration

Use one of the following queue options.

#### RabbitMQ over AMQP 1.0

- `ORDER_QUEUE_URI`
- `ORDER_QUEUE_USERNAME`
- `ORDER_QUEUE_PASSWORD`
- `ORDER_QUEUE_NAME`

#### Azure Service Bus

- `ORDER_QUEUE_NAME`
- `USE_WORKLOAD_IDENTITY_AUTH=true`
- `AZURE_SERVICEBUS_FULLYQUALIFIEDNAMESPACE`

If you are not using workload identity, you can also use:

- `ORDER_QUEUE_URI`
- `ORDER_QUEUE_USERNAME`
- `ORDER_QUEUE_PASSWORD`

### Database Configuration

#### MongoDB

- `ORDER_DB_URI`
- `ORDER_DB_NAME`
- `ORDER_DB_COLLECTION_NAME`
- `ORDER_DB_USERNAME`
  - optional
- `ORDER_DB_PASSWORD`
  - optional

#### Azure Cosmos DB SQL API

- `ORDER_DB_API=cosmosdbsql`
- `AZURE_COSMOS_RESOURCEENDPOINT`
- `ORDER_DB_NAME`
- `ORDER_DB_CONTAINER_NAME`
- `ORDER_DB_PARTITION_KEY`
- `ORDER_DB_PARTITION_VALUE`
  - use a project-appropriate value such as `electronics`
- `ORDER_DB_PASSWORD`
  - required when not using workload identity

## Local Run

### 1. Start supporting services

The included [`docker-compose.yml`](./docker-compose.yml) is now limited to supporting infrastructure only:

- MongoDB
- RabbitMQ

Start them with:

```bash
docker compose up -d mongodb rabbitmq
```

Important:

- This service uses AMQP 1.0 for RabbitMQ.
- If you use the included RabbitMQ compose service, make sure the `rabbitmq_amqp1_0` plugin is enabled in your local setup.

### 2. Set environment variables

Example local MongoDB + RabbitMQ configuration:

```bash
export ORDER_DB_URI=mongodb://localhost:27017
export ORDER_DB_NAME=orderdb
export ORDER_DB_COLLECTION_NAME=orders
export ORDER_QUEUE_URI=amqp://localhost
export ORDER_QUEUE_USERNAME=username
export ORDER_QUEUE_PASSWORD=password
export ORDER_QUEUE_NAME=orders
export ORDER_QUEUE_POLL_INTERVAL_SECONDS=5
export ORDER_WORKER_INTERVAL_SECONDS=10
export ORDER_SERVICE_URL=http://localhost:3000
```

### 3. Run the service

```bash
go run .
```

The service listens on port `3001`.

## Build

Build the binary locally with:

```bash
go build -o makeline-service .
```

## Docker

Build the container image with:

```bash
docker build -t makeline-service-bestbuy .
```

Run the container with your environment variables:

```bash
docker run --rm -p 3001:3001 \
  -e ORDER_DB_URI=mongodb://host.docker.internal:27017 \
  -e ORDER_DB_NAME=orderdb \
  -e ORDER_DB_COLLECTION_NAME=orders \
  -e ORDER_QUEUE_URI=amqp://host.docker.internal \
  -e ORDER_QUEUE_USERNAME=username \
  -e ORDER_QUEUE_PASSWORD=password \
  -e ORDER_QUEUE_NAME=orders \
  -e ORDER_SERVICE_URL=http://host.docker.internal:3000 \
  makeline-service-bestbuy
```

## Demo Notes

- The service is intentionally lightweight and does not introduce a new persistence layer.
- Existing route names, queue names, and payload field names are preserved.
- Manual status updates through `PUT /order` still work for store-admin scenarios.
- Queue import now happens automatically in the background, so `/order/fetch` is mainly useful for manual checks and debugging.
- Automatic status progression makes it easier to demonstrate backend processing during the final project.
- When `ORDER_SERVICE_URL` is set, local status changes are also synced back to `order-service` so `store-admin` can keep reading the canonical order list there.
