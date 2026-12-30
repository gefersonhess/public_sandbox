# 01 · Scenario and endpoints

A small e-commerce platform with five microservices in Go, Java and Kotlin. It exists to check whether static analysis can recover each service's endpoints and outgoing calls with enough detail to validate the contracts in [02-communication.md](02-communication.md).

## Services

| Service | Language | Framework | Role |
| --- | --- | --- | --- |
| `users-service` | Go | `net/http` (Go 1.22 patterns) | Provider |
| `billing-service` | Go | `net/http` | Provider and consumer |
| `orders-service` | Kotlin | Spring Boot (Spring MVC + HTTP interface clients) | Provider and consumer |
| `inventory-service` | Java | Spring Boot (Spring MVC) | Provider |
| `shipping-service` | Java | Spring Boot (Spring MVC + `RestClient`) | Provider and consumer |

Each service is resolved through a DNS name in [`platform/dns.json`](../platform/dns.json), standing in for the central DNS repo and the Istio VirtualService names. Consumers read base URLs from their own config: `deploy.properties` for Go (standing in for Helm env values) and `application.properties` for Spring.

## Endpoints

Types use these shorthands: `string`, `integer`, `number`, `boolean`, `array<T>`, `enum(...)`. A `?` after a type means the field may be null or absent.

### users-service (Go)

`GET /users/{id}` → `User`

| Field | Type |
| --- | --- |
| `id` | string |
| `name` | string |
| `email` | string |
| `phone` | string? (pointer, `omitempty`) |
| `tier` | enum(BASIC, PREMIUM) |

### billing-service (Go)

`GET /invoices/{orderId}` → `Invoice`

| Field | Type |
| --- | --- |
| `orderId` | string |
| `customerName` | string |
| `amount` | string |
| `issuedAt` | string |

### orders-service (Kotlin)

`GET /orders/{id}` → `OrderResponse`

| Field | Type |
| --- | --- |
| `id` | string |
| `clientId` | string |
| `items` | array<OrderItem> |
| `total` | number |
| `status` | enum(CREATED, PAID, SHIPPED, CANCELLED) |

`OrderItem`: `sku` string, `quantity` integer.

`POST /orders` with body `CreateOrderRequest` (`clientId` string, `items` array<OrderItem>) → `OrderResponse`

### inventory-service (Java)

`GET /inventory/{sku}` → `StockLevel` (a Java record)

| Field | Type |
| --- | --- |
| `sku` | string (Java reference: nullability unknown) |
| `available` | integer (primitive `int`) |
| `warehouse` | string (Java reference: nullability unknown) |

### shipping-service (Java)

`GET /shipments/{orderId}` → `Shipment` (a Java record)

| Field | Type |
| --- | --- |
| `orderId` | string |
| `carrier` | string |
| `trackingCode` | string |

## Simplifications

- Services compile but aren't deployed or run. The MVP only validates static analysis.
- Config is one file per service instead of Helm charts. DNS is one JSON map instead of the DNS repo plus VirtualServices: no path routing and no rewrites.
- No auth, headers or error responses. Only response bodies and request bodies are compared.
