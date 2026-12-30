# Contract check report

**Result: PASS.** Extracted edges, unresolved calls and findings match `expected/communication.json`.

## Edges

| Edge | Consumer → provider | Endpoint | Fields read | Call site |
| --- | --- | --- | --- | --- |
| E1 | billing-service → orders-service | `GET /orders/{}` | customerId, id, total | `billing-service/clients.go:24` |
| E2 | billing-service → users-service | `GET /users/{}` | id, name | `billing-service/clients.go:44` |
| E4 | orders-service → inventory-service | `GET /inventory/{}` | available, sku | `orders-service/Clients.kt#getStock` |
| E3 | orders-service → users-service | `GET /users/{}` | id, name, phone | `orders-service/Clients.kt#getUser` |
| E5 | shipping-service → orders-service | `GET /orders/{}` | id, status | `shipping-service/OrdersClient.java:18` |

## Findings

| Edge | Field | Kind | Severity | Detail |
| --- | --- | --- | --- | --- |
| E1 | `customerId` | missing-field | break | provider does not return this field |
| E1 | `total` | type-mismatch | break | consumer string, provider number |
| E4 | `sku` | nullability-unknown | warning | provider nullability unknown; consumer requires a value |
| E3 | `phone` | nullability | break | provider may return null or omit it; consumer requires a value |
| E5 | `status` | enum-value | break | consumer rejects provider values CANCELLED |

## Unresolved calls

| Consumer | Method | Reason | Call site |
| --- | --- | --- | --- |
| billing-service | GET | base URL comes from parameter "auditURL" of notifyAudit | `billing-service/clients.go:61` |
