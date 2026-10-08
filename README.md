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

- [ ] Items, stock levels and pricing rules via a REST API
- [ ] Concurrency-safe stock reservation (transactions and row locking)
- [ ] Audit log for every price and stock change
- [ ] Cursor or offset pagination and filtering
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
| DB access | _TODO (database/sql or pgx)_ | _TODO_ |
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

## API overview

_TODO: list the main endpoints with one example request and response each._

| Method | Path | Description |
| --- | --- | --- |
| _TODO_ | _TODO_ | _TODO_ |

Full OpenAPI spec: _TODO link_

## Design decisions and trade-offs

_Write these as you build, while the reasoning is fresh. Questions to answer:_

- How do you prevent overselling? Row-level locking vs optimistic concurrency, and why did you choose one?
- How is money stored (e.g. integer cents) and why?
- How is the audit log recorded (same transaction, trigger, or application code)?
- How do you handle migrations?
- What did you consider and reject?
- What are the known limitations?

## Testing

```bash
# TODO: add the real commands, for example:
# go test ./... -race
```

_TODO: describe what is covered, how the database is set up for tests, and how you tested concurrent reservations._

## What I learned / what I'd do next

_TODO: an honest short section written at the end of the project._

## Project structure

<!-- TODO: add a short folder tree if the layout is not obvious -->

## License

_TODO_