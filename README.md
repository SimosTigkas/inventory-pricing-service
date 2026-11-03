# Inventory & Pricing Service

> Concurrency-safe inventory and pricing API for merchants, built in Go, with a React + TypeScript dashboard.

<!-- TODO: add badges once CI exists -->
<!-- ![CI](https://github.com/SimosTigkas/inventory-pricing-service/actions/workflows/ci.yml/badge.svg) -->
<!-- ![Go version](https://img.shields.io/badge/go-1.2x-blue) -->

**Status:** 🚧 In progress (target: mid-November 2026)

## Demo

<!-- TODO: replace with a screenshot or GIF of the merchant dashboard -->

- Live demo: _TODO_
- 2-minute video walkthrough: _TODO_

## The problem

Merchants need to track stock and change prices while many orders arrive at the same time. The hard part is correctness: two orders must never reserve the last item together, and every price change must be traceable.

_TODO: add 2-3 sentences in your own words about what you found hard and why it matters._

## Key features

Planned (tick off as they are built):

- [x] Create and list items via a REST API, each with its own stock row
- [ ] Stock adjustments and pricing rules via the API
- [ ] Concurrency-safe stock reservation (transactions and row locking)
- [ ] Audit log for every price and stock change
- [x] Keyset pagination for the item list (`limit` and `after`)
- [ ] Filtering
- [ ] OpenAPI documentation
- [ ] React + TypeScript merchant dashboard (stock table, adjustments, low-stock alerts)

## Architecture

<!-- TODO: add a diagram (e.g. Mermaid or an exported image) -->

```text
React dashboard  -->  Go REST API  -->  PostgreSQL
```

_TODO: one paragraph describing how a request flows through the system (handler, service layer, repository, database)._

**Part of a larger platform:** this service is the first of three projects. The second, [fulfillment-dispatch-engine](https://github.com/SimosTigkas/fulfillment-dispatch-engine), reserves stock from this service over gRPC. The third, [event-pipeline-ops](https://github.com/SimosTigkas/event-pipeline-ops), consumes the events.

## Tech stack

| Layer | Choice | Why |
| --- | --- | --- |
| Backend | Go | _TODO_ |
| Database | PostgreSQL | _TODO_ |
| DB access | pgx v5 (`pgxpool`) | The service is Postgres-only, so `database/sql`'s portability adds nothing. pgx gives direct access to Postgres error codes (e.g. `23505` → 409) and native types for transactions and row locking. |
| Migrations | goose | Plain SQL files, embedded in the binary and applied at startup. |
| Frontend | React + TypeScript | _TODO_ |
| Local environment | Docker Compose | One-command setup |
| CI | GitHub Actions | _TODO_ |

## Getting started

**Prerequisites:** Docker and Docker Compose. _TODO: add Go and Node versions if running without Docker._

```bash
git clone https://github.com/SimosTigkas/inventory-pricing-service.git
cd inventory-pricing-service
docker compose up
```

Then open:

- Dashboard: _TODO (e.g. http://localhost:5173)_
- API: _TODO (e.g. http://localhost:8080)_
- API docs: _TODO_

> Test this on a fresh clone before every release. A broken quickstart is the fastest way to lose a reviewer.

### Running the backend without the full stack

Until the API runs in Docker Compose, start Postgres in Docker and the API with Go:

```bash
cp .env.example .env
docker compose up -d db
cd backend
set -a; source ../.env; set +a
go run ./cmd/api
```

Migrations run at startup. The API listens on http://localhost:8080.

## API overview

_TODO: list the main endpoints with one example request and response each._

| Method | Path | Description |
| --- | --- | --- |
| `GET` | `/health` | 200 if the database answers within 2 s, otherwise 503 |
| `POST` | `/items` | Create an item and its stock row. 400 for invalid input, 409 for a duplicate SKU |
| `GET` | `/items` | List items with `on_hand`, `reserved` and `available`. Query params: `limit` (1-100, default 20) and `after` (the last ID seen); the response's `next_after` is the bookmark for the next page |

Full OpenAPI spec: _TODO link_

## Design decisions and trade-offs

- **Money as `price_cents`:** prices are stored as an integer number of cents, not a float. Floats can't store most decimals exactly: `0.1 + 0.2` gives `0.30000000000000004`, not `0.3`. Integer cents are always exact.
- **Duplicate SKUs:** the handler doesn't SELECT first to check whether the SKU exists, because of timing. If two requests for SKU `A` arrive at the same moment, both SELECT checks pass and both requests go on to INSERT. What stops the second INSERT is the `UNIQUE` constraint on `sku` in the migration. Postgres checks it inside the INSERT itself, so two requests can't both pass it. The handler gets a unique_violation (`23505`) and turns it into a `409 Conflict`.
- **Keyset pagination:** the item list uses `WHERE id > after`, not `OFFSET`. Say there are items 1, 2, 3 and 4, with 2 items per page. With `OFFSET`, page 1 returns items 1 and 2. If someone deletes item 1 before page 2 is requested, the table holds 2, 3 and 4, and page 2 (`OFFSET 2 LIMIT 2`) skips 2 and 3 and returns only 4, so the client never sees item 3. With keyset, page 2 asks for `id > 2` and returns 3 and 4.

_Still to answer as they're built:_

- How do you prevent overselling? Row-level locking vs optimistic concurrency, and why did you choose one?
- How is the audit log recorded (same transaction, trigger, or application code)?
- How do you handle migrations?
- What did you consider and reject?
- What are the known limitations?

## Testing

```bash
docker compose up -d db
docker compose exec db createdb -U inventory inventory_test   # first time only
cd backend
set -a; source ../.env; set +a
go test ./... -race
```

The handler tests run against a real Postgres, in a separate `inventory_test` database (`TEST_DATABASE_URL`). The tests empty the tables, so the helper refuses any URL without `_test` in it. Covered so far: `POST /items` (validation, duplicate SKU, stock row created) and `GET /items` (parameter validation, walking the pages, empty list, available stock).

_TODO: how concurrent reservations are tested._

## What I learned / what I'd do next

_TODO: an honest short section written at the end of the project._

## Project structure

<!-- TODO: add a short folder tree if the layout is not obvious -->

## License

_TODO_