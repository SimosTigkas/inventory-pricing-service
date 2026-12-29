# Inventory & Pricing Service

> Concurrency-safe inventory and pricing API for merchants, built in Go, with a React + TypeScript dashboard.

![CI](https://github.com/SimosTigkas/inventory-pricing-service/actions/workflows/ci.yml/badge.svg)
![Go version](https://img.shields.io/badge/go-1.27-blue)

**Status:** ✅ Core complete (1 December 2026). Weekday pricing rules are a stretch goal for January.

## Demo

![Merchant dashboard: the stock table with each item's SKU, price, and on-hand, reserved and available units](docs/images/dashboard.png)

There is no hosted demo: `docker compose up --build` starts the whole stack locally (see [Getting started](#getting-started)).

## The problem

Merchants need to track stock and change prices while many orders arrive at the same time. The hard part is correctness: two orders must never reserve the last item together, and every price change must be traceable.

## Key features

- [x] Create, list, view and rename items via a REST API, each with its own stock row
- [x] Stock adjustments (restock or remove units), refused with `409` when they would remove reserved units
- [x] Concurrency-safe stock reservation, confirm and release (transactions and `SELECT ... FOR UPDATE`)
- [x] gRPC API for the order service (Reserve, Confirm and Release on port 9090), using the same reservation code as the REST routes
- [x] Audit log of every price change (who, when, old and new price), written in the same transaction as the change
- [x] Keyset pagination for the item list (`limit` and `after`)
- [x] OpenAPI 3.1 documentation, linted in CI
- [x] React + TypeScript merchant dashboard: stock table with an out-of-stock badge, item page with price and stock forms, and price history
- [ ] Weekday pricing rules (stretch goal)

## Architecture

```mermaid
flowchart LR
    Browser["React dashboard<br/>(nginx, :3000)"] -- "/api/* proxied" --> API["Go API<br/>(REST :8080, gRPC :9090)"]
    Orders["Order service<br/>(Project 2)"] -- "gRPC: Reserve / Confirm / Release" --> API
    API -- "pgxpool" --> DB[("PostgreSQL 17")]
```

A request arrives at a handler registered on Go's standard `net/http` router (method and path patterns such as `POST /items/{id}/stock-adjustments`). The handler parses and validates the input (`400` with a message on bad input), then talks to Postgres through a `pgxpool` connection pool. Anything that reads a value and then writes based on it runs in a transaction that locks the affected row with `SELECT ... FOR UPDATE`; Postgres `CHECK` and `UNIQUE` constraints act as a second safety net. Errors become JSON `{"error": "..."}` responses; database details are logged, never returned.

The same process also runs a gRPC server on its own port (`9090`), started by `main` in a goroutine, for the order service. The REST reservation handlers and the gRPC methods call the same functions in `reservations.go` (`reserve` and `finishReservation`), so the validation, the row locking and the stock rules are written once. These functions return a `reservationError` with a kind (invalid, not found, not enough stock, already exists, wrong state), and each side turns it into its own kind of error: an HTTP status with a JSON body for REST (`writeReservationError`), a gRPC status code for gRPC (`reservationStatus` in `grpc.go`). There is no repository layer: the item handlers still own their SQL, which keeps a small API easy to follow.

**Part of a larger platform:** this service is the first of three projects. The second, `fulfillment-dispatch-engine` (in progress), reserves stock from this service over gRPC: it calls `Reserve` when an order is created. The third, `event-pipeline-ops` (planned), will consume the order events.

## Tech stack

| Layer | Choice | Why |
| --- | --- | --- |
| Backend | Go (standard `net/http`) | The Go 1.22+ router handles methods and path parameters, so no web framework is needed. |
| Database | PostgreSQL 17 | Transactions, row locking and `CHECK`/`UNIQUE` constraints are what keep stock correct under concurrent requests. |
| DB access | pgx v5 (`pgxpool`) | The service is Postgres-only, so `database/sql`'s portability adds nothing. pgx gives direct access to Postgres error codes (e.g. `23505` → 409) and native types for transactions and row locking. |
| Service-to-service | gRPC + Protocol Buffers (`grpc-go`) | The order service gets a typed contract ([`inventory.proto`](proto/inventory/v1/inventory.proto)) and generated client code instead of hand-written JSON requests. The Go code is generated with `protoc` and committed in `backend/gen/`. |
| Migrations | goose | Plain SQL files, embedded in the binary and applied at startup. |
| Frontend | React 19 + TypeScript (Vite), React Router | Typed API responses, plain `fetch` + `useEffect` (no data library needed for two screens), and URLs that survive a refresh. |
| Local environment | Docker Compose | One command starts Postgres, the API and the dashboard. |
| CI | GitHub Actions | Every push runs `gofmt`, `go vet` and `go test -race` against a real Postgres, lints and builds the frontend, and lints the OpenAPI spec. |

## Getting started

**Prerequisites:** Docker and Docker Compose. To run without Docker: Go 1.27 and Node.js 22.12 or newer.

```bash
git clone https://github.com/SimosTigkas/inventory-pricing-service.git
cd inventory-pricing-service
docker compose up --build
```

Then open:

- Dashboard: http://localhost:3000
- API: http://localhost:8080 (e.g. http://localhost:8080/health)
- gRPC: `localhost:9090` (see [gRPC API](#grpc-api))
- API docs: [`docs/openapi.yaml`](docs/openapi.yaml)

The database starts empty. To load 21 demo items with stock, run this in a second terminal once the API is up (the API creates the tables at startup):

```bash
docker compose exec -T db psql -U inventory -d inventory < backend/seed/seed.sql
```

It is safe to run more than once. Or create your own items with `POST /items` (see below).

### Development without the full stack

```bash
cp .env.example .env
docker compose up -d db              # only Postgres
cd backend
set -a; source ../.env; set +a
go run ./cmd/api                     # API on :8080, gRPC on :9090, migrations run at startup
```

In a second terminal, the dashboard with hot reload (its dev server proxies `/api` to `:8080`):

```bash
cd frontend
npm install
npm run dev                          # http://localhost:5173
```

If the full Compose stack is running, stop its API first (`docker compose stop api`), because both use ports 8080 and 9090.

## API overview

| Method | Path | Description |
| --- | --- | --- |
| `GET` | `/health` | `200` if the database answers a ping within 2 s, otherwise `503` |
| `POST` | `/items` | Create an item (its stock starts at 0). `400` for invalid input, `409` for a duplicate SKU |
| `GET` | `/items` | List items with `on_hand`, `reserved` and `available`. Query params: `limit` (1-100, default 20) and `after` (the last id seen); `next_after` is the cursor for the next page |
| `GET` | `/items/{id}` | One item with its stock. `404` if unknown |
| `PATCH` | `/items/{id}` | Change the name and/or price. A price change needs `changed_by` and writes one price-history row; sending the current price is a no-op |
| `POST` | `/items/{id}/stock-adjustments` | Add (`delta` > 0) or remove (`delta` < 0) units. `409` if it would leave fewer units than are reserved |
| `GET` | `/items/{id}/price-history` | The item's price changes, newest first (`[]` if none) |
| `POST` | `/reservations` | Reserve units of one or more items for an order. `409` if any item lacks stock or the `order_id` was already used |
| `POST` | `/reservations/{id}/confirm` | Delivered: the units leave stock. Confirming again returns `200` and changes nothing; `409` if already released |
| `POST` | `/reservations/{id}/release` | Cancelled: the units become available again. Releasing again returns `200` and changes nothing; `409` if already confirmed |

Example: removing more units than are free (item 1 has 10 on hand, 8 reserved).

```bash
curl -X POST localhost:8080/items/1/stock-adjustments -d '{"delta": -5}'
```

```json
{"error": "only 2 units can be removed from item 1"}
```

Full OpenAPI 3.1 spec: [`docs/openapi.yaml`](docs/openapi.yaml).

### gRPC API

The order service (Project 2) uses gRPC instead of REST. The contract is [`proto/inventory/v1/inventory.proto`](proto/inventory/v1/inventory.proto) (service `inventory.v1.InventoryService`). The server listens on port `9090` by default; set `GRPC_PORT` to change it.

| Method | Request | Response |
| --- | --- | --- |
| `Reserve` | `order_id` and `lines` (`item_id`, `quantity`) | `reservation_id` |
| `Confirm` | `order_id` | empty |
| `Release` | `order_id` | empty |

Confirm and Release take the `order_id`, while the REST routes take the reservation `id` (`/reservations/{id}/confirm`). The order service already knows its own order ID, so it doesn't have to store this service's reservation id. `order_id` is `UNIQUE`, so it always finds exactly one reservation.

Errors carry the same messages as REST, with a gRPC status code instead of an HTTP status:

| gRPC code | REST | When |
| --- | --- | --- |
| `InvalidArgument` | `400` | Empty `order_id`, no lines, a quantity of 0 or less, or an item listed twice |
| `NotFound` | `404` | Unknown item, or no reservation for the `order_id` |
| `FailedPrecondition` | `409` | Not enough stock, or the reservation is already in the other final state (confirm after release, or release after confirm) |
| `AlreadyExists` | `409` | The `order_id` already has a reservation |

REST uses `409` for all three conflicts; gRPC gives a repeated `order_id` its own code, so the caller can tell it apart from "out of stock".

## Design decisions and trade-offs

- **Money as `price_cents`:** prices are stored as an integer number of cents, not a float. Floats can't store most decimals exactly: `0.1 + 0.2` gives `0.30000000000000004`, not `0.3`. Integer cents are always exact. The dashboard divides by 100 only to display (`4,50 €`) and converts input back to cents before sending.
- **Duplicate SKUs:** the handler doesn't SELECT first to check whether the SKU exists, because of timing. If two requests for SKU `A` arrive at the same moment, both SELECT checks pass and both requests go on to INSERT. What stops the second INSERT is the `UNIQUE` constraint on `sku` in the migration. Postgres checks it inside the INSERT itself, so two requests can't both pass it. The handler gets a unique_violation (`23505`) and turns it into a `409 Conflict`.
- **Keyset pagination:** the item list uses `WHERE id > after`, not `OFFSET`. Say there are items 1, 2, 3 and 4, with 2 items per page. With `OFFSET`, page 1 returns items 1 and 2. If someone deletes item 1 before page 2 is requested, the table holds 2, 3 and 4, and page 2 (`OFFSET 2 LIMIT 2`) skips 2 and 3 and returns only 4, so the client never sees item 3. With keyset, page 2 asks for `id > 2` and returns 3 and 4. Trade-off: there is no "jump to page 7", and a last page that is exactly full costs one extra call that returns an empty list.
- **Preventing overselling: row locking (pessimistic), not optimistic concurrency.** A reservation reads `on_hand` and `reserved`, decides, then writes. Without a lock, two requests can both read "1 available" and both reserve it. Each reservation therefore locks the stock rows with `SELECT ... FOR UPDATE` inside a transaction, so concurrent requests for the same item take turns. Optimistic concurrency (a version column and retry on conflict) was rejected: contention on popular items is exactly the case that matters here, and with optimistic locking every loser would have to retry.
- **Deadlock avoidance:** a reservation can contain several items, so it locks several rows. `reserve` sorts the lines by `item_id` before locking, so every transaction locks rows in the same order and two multi-item reservations can't wait on each other forever.
- **The handler checks first, constraints are the safety net:** the stock rules (`on_hand >= 0`, `reserved >= 0`, `reserved <= on_hand`) are Postgres `CHECK` constraints, but the handlers check them first so the client gets a helpful `409` ("only 2 units can be removed") instead of a `500`.
- **Audit log in the same transaction:** a price change locks the item row (`FOR UPDATE`), reads the old price, updates it and inserts the `price_changes` row in one transaction. Either both happen or neither does. The lock matters: without it, concurrent price changes all read the same "old" price and the history becomes wrong (shown by a test, see below). A database trigger was the alternative; application code was chosen because the change and its author (`changed_by`) are already in the handler.
- **Migrations:** goose SQL files, embedded into the binary with `//go:embed` and applied at startup, so the API and its schema can never be out of step. The tests apply the same migrations to the test database.
- **Known limitations:**
  - Stock adjustments are not audited (price changes are).
  - Reservations don't expire: if the order service never confirms or releases one, its units stay reserved until someone releases them.
  - There is no authentication: one merchant, and `changed_by` is a name typed by the user.

## Testing

```bash
docker compose up -d db
docker compose exec db createdb -U inventory inventory_test   # first time only
cd backend
set -a; source ../.env; set +a
go test ./... -race
```

The tests (37 test functions, 9 of them for gRPC) run against a real Postgres, in a separate `inventory_test` database (`TEST_DATABASE_URL`). The tests empty the tables, so the helper refuses any URL without `_test` in it. They cover every REST endpoint and gRPC method: validation and error messages, the stock rules at their boundaries (removing exactly the free units passes, one more is refused), the price-history order, and reservation create, confirm and release. CI runs the same suite on every push.

**gRPC tests** (`grpc_test.go`) call the service through a real gRPC client. The client and server are connected in memory with `bufconn` instead of a TCP port, so every call goes through real protobuf encoding and gRPC status codes, but no port has to be free. Each test checks the status code and then the stock and reservation rows in the database; failed calls must leave the stock unchanged.

**Concurrency tests.** Four tests fire 10 requests at the same moment (all goroutines wait on a channel that is closed at once, after the connection pool is warmed up) and then check the database, not just the status codes:

- `TestCreateReservationRace`: 10 orders for an item with 1 unit in stock. Exactly one gets `201`, nine get `409`, and the stock shows 1 reserved.
- `TestGRPCReserveRace`: the same race through the gRPC client. Exactly one gets `OK`, nine get `FailedPrecondition`, and the stock shows 1 reserved.
- `TestConfirmReservationRace`: 10 concurrent confirms of the same reservation. All succeed (confirm is idempotent), and the units leave stock exactly once.
- `TestUpdateItemPriceRace`: 10 concurrent price changes. The history must form an unbroken chain (each row's old price equals the previous row's new price). With `FOR UPDATE` removed, 8 of the 10 rows recorded the same old price, which is how the test proves the lock is needed.

## Project structure

```text
proto/
  inventory/v1/     inventory.proto: the gRPC contract
backend/
  cmd/api/          HTTP handlers, the gRPC server (grpc.go), main.go and the tests
  gen/inventory/v1/ Go code generated from the proto file (committed)
  migrations/       goose SQL migrations (embedded into the binary)
  seed/seed.sql     optional demo data (21 items with stock), run by hand
  Dockerfile
frontend/
  src/pages/        ItemsPage (stock table) and ItemDetailPage (forms, history)
  design-system/    MASTER.md: design tokens and why each was chosen
  Dockerfile, nginx.conf
docs/
  openapi.yaml      API specification
  design.md         original design notes
  images/           README screenshot
docker-compose.yml  Postgres + API + dashboard
.github/workflows/  CI
```

## License

MIT. See [LICENSE](LICENSE).
