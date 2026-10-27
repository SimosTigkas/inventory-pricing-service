# Design: inventory-pricing-service

The service is the bakery's single source of truth for what it sells, how many it has, and what each item costs. The merchant uses it through the dashboard, and the order service (Project 2) uses it to reserve stock for orders.

## Items

- **Fields:** `id`, `sku` (unique), `name`, `price_cents`, `created_at`, `updated_at`.
- The price is stored in cents but displayed in euros in the frontend.
- Two items can't share a SKU. If someone tries to create a second item with the same SKU, the API refuses with `409 Conflict` and a message like "SKU already exists".
- Example items: soft cookie, cinnamon roll, pizza slice, carrot cake, cheesecake, blueberry pie, strawberry donut.

## Stock

Stock has its own table, so it's clear what is reserved, what is on hand (physically in the bakery) and what is available. Only `on_hand` and `reserved` are stored. `available` is computed as `on_hand - reserved`. All three are integers.

| Number | Meaning | Stored? |
| --- | --- | --- |
| `on_hand` | how many are physically in the bakery | yes |
| `reserved` | how many units can't be sold to other customers until they are no longer reserved | yes |
| `available` | how many can still be sold: `on_hand - reserved` | no, computed |

**Rules that must always be true** (stock can never go below zero). Postgres enforces them with `CHECK` constraints:

1. `on_hand >= 0`
2. `reserved >= 0`
3. `reserved <= on_hand`

**Operations**, starting from `on_hand = 10, reserved = 2` (available 8):

| Operation | When | `on_hand` | `reserved` | `available` |
| --- | --- | --- | --- | --- |
| Reserve 2 | an order reserves 2 units | 10 | 4 | 6 |
| Confirm 2 | the order is delivered | 8 | 0 | 8 |
| Release 2 | the order is cancelled | 10 | 0 | 10 |
| Restock +50 | the supplier arrives | 60 | 2 | 58 |
| Adjust −3 | items get damaged | 7 | 2 | 5 |

When a new item is added to the menu, it's created with `POST /items` and its stock starts at 0.

## Pricing rules

Example: every Monday, the cheesecake is 20% off.

- **Fields:** `id`, `item_id`, `weekday` (Monday), `percent_off` (20), `active`.
- The rule doesn't change `price_cents`; the API computes the effective price when it's requested:
  `effective = price_cents × (100 − percent_off) / 100`, e.g. on a Monday 450 → 360.

## Audit log

Every manual change of an item's base price is recorded so we can answer "who changed it, when, from what, to what".

- **Each entry:** `item_id`, `old_price_cents`, `new_price_cents`, `changed_by` (who; for now just a name, since there are no logins), `changed_at`.

## API

**Merchant (dashboard):**

| Method | Path | What it does |
| --- | --- | --- |
| `POST` | `/items` | create an item (`409` if the SKU exists) |
| `GET` | `/items` | list items with stock and effective price (paginated) |
| `GET` | `/items/{id}` | one item |
| `PATCH` | `/items/{id}` | change name or price (a price change writes an audit entry) |
| `POST` | `/items/{id}/stock-adjustments` | restock (+50) or remove (−3, reason "damaged") |
| `GET` | `/items/{id}/price-history` | the audit log for one item |
| `POST` | `/pricing-rules` | create a weekday discount |

**Order service (Project 2):**

| Method | Path | What it does |
| --- | --- | --- |
| `POST` | `/reservations` | reserve items for an order (`409` if not enough stock) |
| `POST` | `/reservations/{id}/confirm` | delivered: the stock leaves for good |
| `POST` | `/reservations/{id}/release` | cancelled: the units become available again |

## Data model

```text
items              id, sku (unique), name, price_cents, created_at, updated_at
stock              item_id, on_hand, reserved      CHECK on_hand >= 0, reserved >= 0, reserved <= on_hand
reservations       id, order_id (unique), status (pending | confirmed | released), created_at
reservation_lines  reservation_id, item_id, quantity
price_changes      id, item_id, old_price_cents, new_price_cents, changed_by, changed_at
pricing_rules      id, item_id, weekday, percent_off, active
```

- `item_id` columns are foreign keys to `items.id`.
- One reservation can contain several items, so its lines live in their own table.

## Scope

- One merchant (the bakery).
- No logins: `changed_by` comes from a request header.
- No item photos.

## Decisions

1. **Reservations don't expire.** This keeps it simple. Trade-off: if the order service never confirms or releases a reservation, its units stay reserved until someone releases them manually.
2. **The effective price is always rounded down** (integer division truncates): 333 × 80 / 100 = 266.4 → 266. Rounding always favours the customer, by less than 1 cent.
3. **An item can have at most one active rule per weekday.** Postgres enforces it with a unique index on `(item_id, weekday)` for active rules; a duplicate gets `409 Conflict`.
