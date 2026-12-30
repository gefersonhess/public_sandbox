# 02 · How the services communicate

Five HTTP edges and one call the analyzer should report as unresolved. Four contract breaks and one warning are seeded on purpose, mirroring scenarios 1, 2, 3 and 7 from the design doc. [`expected/communication.json`](../expected/communication.json) holds the same facts in machine-readable form, and the validator compares against it.

```mermaid
flowchart LR
  billing[billing-service<br/>Go] -->|E1 GET /orders/id| orders[orders-service<br/>Kotlin]
  billing -->|E2 GET /users/id| users[users-service<br/>Go]
  orders -->|E3 GET /users/id| users
  orders -->|E4 GET /inventory/sku| inventory[inventory-service<br/>Java]
  shipping[shipping-service<br/>Java] -->|E5 GET /orders/id| orders
  billing -.->|U1 URL from a parameter| unknown((unresolved))
```

## Edges

| Edge | Consumer → provider | Endpoint | Client style | Base URL source | Fields the consumer reads |
| --- | --- | --- | --- | --- | --- |
| E1 | billing-service → orders-service | `GET /orders/{id}` | `net/http` + `json.Decoder` | `ORDERS_URL` in `deploy.properties` | `id` string, `customerId` string, `total` string |
| E2 | billing-service → users-service | `GET /users/{id}` | `net/http` + `json.Decoder` | `USERS_URL` in `deploy.properties` | `id` string, `name` string |
| E3 | orders-service → users-service | `GET /users/{id}` | Spring HTTP interface (`@HttpExchange`) | `users.url` in `application.properties` | `id` String, `name` String, `phone` String (non-null, no default) |
| E4 | orders-service → inventory-service | `GET /inventory/{sku}` | Spring HTTP interface (`@HttpExchange`) | `inventory.url` in `application.properties` | `sku` String (non-null), `available` Int |
| E5 | shipping-service → orders-service | `GET /orders/{id}` | `RestClient` fluent calls, URL built by string concatenation | `orders.url` via `@Value` | `id` String, `status` enum(CREATED, PAID, SHIPPED) |
| U1 | billing-service → ? | `GET` on a URL passed in as a function parameter | `net/http` | none: runtime value | not analyzed |

DNS resolution: `orders.internal` → orders-service, `users.internal` → users-service, `inventory.internal` → inventory-service ([`platform/dns.json`](../platform/dns.json)).

## Compatibility rules

A consumer field is checked against the provider's response field with the same JSON name.

| Rule | Severity |
| --- | --- |
| Consumer reads a field the provider doesn't return | break |
| Consumer and provider types differ (string vs number, object vs array) | break |
| Provider field may be null or absent, and the consumer can't accept null | break |
| Provider field nullability is unknown, and the consumer can't accept null | warning |
| Provider enum has a value the consumer's enum lacks, and the consumer rejects unknown values | break |

How each language treats null and unknown values when decoding JSON:

| Consumer language | Null or missing field | Unknown enum value |
| --- | --- | --- |
| Go | Accepted: zero value | Accepted: Go enums are named strings |
| Java | Accepted for reference types. Primitives coerce to 0 by Jackson's default. | Rejected: Jackson's default fails on unknown enum constants |
| Kotlin | Rejected for non-null properties without a default | Rejected |

Provider nullability: a Go pointer or an `omitempty` tag means nullable. A Kotlin `?` type means nullable, and a non-`?` type means non-null. A Java reference type is unknown, and a Java primitive is non-null.

## Expected findings

| Edge | Field | Kind | Severity | Why |
| --- | --- | --- | --- | --- |
| E1 | `customerId` | missing-field | break | orders-service returns `clientId`, not `customerId` (scenario 1) |
| E1 | `total` | type-mismatch | break | billing decodes a string, orders returns a number (scenario 3) |
| E3 | `phone` | nullability | break | users-service `phone` is a pointer with `omitempty`. The Kotlin `phone: String` is non-null with no default (scenario 2). |
| E4 | `sku` | nullability-unknown | warning | inventory-service is Java, so `sku` nullability is unknown. The Kotlin `sku: String` is non-null. |
| E5 | `status` | enum-value | break | orders-service has `CANCELLED`, shipping's Java enum doesn't (scenario 7) |

E2 has no findings. U1 must appear in the report as an unresolved call, not as an edge.
