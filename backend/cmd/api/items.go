package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const defaultLimit = 20
const maxLimit = 100

type item struct {
	ID         int64     `json:"id"`
	SKU        string    `json:"sku"`
	Name       string    `json:"name"`
	PriceCents int32     `json:"price_cents"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type createItemRequest struct {
	SKU        string `json:"sku"`
	Name       string `json:"name"`
	PriceCents *int32 `json:"price_cents"`
}

type updateItemRequest struct {
	Name       *string `json:"name"`
	PriceCents *int32  `json:"price_cents"`
	ChangedBy  string  `json:"changed_by"`
}

type itemWithStock struct {
	item
	OnHand    int32 `json:"on_hand"`
	Reserved  int32 `json:"reserved"`
	Available int32 `json:"available"`
}

type listItemsResponse struct {
	Items     []itemWithStock `json:"items"`
	NextAfter *int64          `json:"next_after"`
}

type adjustStockRequest struct {
	Delta int32 `json:"delta"`
}

type priceChangeResponse struct {
	ID            int64     `json:"id"`
	OldPriceCents int32     `json:"old_price_cents"`
	NewPriceCents int32     `json:"new_price_cents"`
	ChangedBy     string    `json:"changed_by"`
	ChangedAt     time.Time `json:"changed_at"`
}

func writeInternalError(w http.ResponseWriter, err error) {
	log.Printf("internal error: %v", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write response: %v", err)
	}
}

func (s *server) handleCreateItem(w http.ResponseWriter, r *http.Request) {
	var req createItemRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if req.SKU == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "sku is required"})
		return
	}
	if req.Name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name is required"})
		return
	}
	if req.PriceCents == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "price_cents is required"})
		return
	}
	if *req.PriceCents < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "price_cents must not be negative"})
		return
	}
	ctx := r.Context()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	created := item{SKU: req.SKU, Name: req.Name, PriceCents: *req.PriceCents}
	err = tx.QueryRow(ctx,
		`INSERT INTO items (sku, name, price_cents)
		VALUES ($1, $2, $3)
		RETURNING id, created_at, updated_at`,
		created.SKU, created.Name, created.PriceCents,
	).Scan(&created.ID, &created.CreatedAt, &created.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "SKU already exists"})
			return
		}
		writeInternalError(w, err)
		return
	}
	_, err = tx.Exec(ctx, `INSERT INTO stock (item_id) VALUES ($1)`, created.ID)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeInternalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *server) handleListItems(w http.ResponseWriter, r *http.Request) {
	limit := defaultLimit
	if v := r.URL.Query().Get("limit"); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil || parsed < 1 || parsed > maxLimit {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "limit must be between 1 and 100"})
			return
		}
		limit = parsed
	}
	var after int64
	if v := r.URL.Query().Get("after"); v != "" {
		parsed, err := strconv.ParseInt(v, 10, 64)
		if err != nil || parsed < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "after must be a non-negative integer"})
			return
		}
		after = parsed
	}
	rows, err := s.pool.Query(r.Context(),
		`SELECT items.id, items.sku, items.name, items.price_cents, items.created_at, items.updated_at, stock.on_hand, stock.reserved
		FROM items JOIN stock ON stock.item_id = items.id
		WHERE items.id > $1
		ORDER BY items.id
		LIMIT $2`,
		after, limit,
	)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	defer rows.Close()
	items := []itemWithStock{}
	for rows.Next() {
		var row itemWithStock
		err = rows.Scan(
			&row.ID, &row.SKU, &row.Name, &row.PriceCents, &row.CreatedAt, &row.UpdatedAt, &row.OnHand, &row.Reserved,
		)
		if err != nil {
			writeInternalError(w, err)
			return
		}
		row.Available = row.OnHand - row.Reserved
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		writeInternalError(w, err)
		return
	}
	resp := listItemsResponse{Items: items}
	if len(items) == limit {
		last := items[len(items)-1].ID
		resp.NextAfter = &last
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *server) handleGetItem(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id must be a number"})
		return
	}
	var it itemWithStock
	ctx := r.Context()
	err = s.pool.QueryRow(ctx,
		`SELECT items.id, items.sku, items.name, items.price_cents, items.created_at, items.updated_at, stock.on_hand, stock.reserved
		FROM items JOIN stock ON stock.item_id = items.id
		WHERE items.id = $1`, id).Scan(&it.ID, &it.SKU, &it.Name, &it.PriceCents, &it.CreatedAt, &it.UpdatedAt, &it.OnHand, &it.Reserved)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": fmt.Sprintf("item %d not found", id)})
			return
		}
		writeInternalError(w, err)
		return
	}
	it.Available = it.OnHand - it.Reserved
	writeJSON(w, http.StatusOK, it)
}

func (s *server) handleUpdateItem(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id must be a number"})
		return
	}
	var req updateItemRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if req.Name == nil && req.PriceCents == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name or price_cents is required"})
		return
	}
	if req.Name != nil && *req.Name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name must not be empty"})
		return
	}
	if req.PriceCents != nil && *req.PriceCents < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "price_cents should be non-negative"})
		return
	}
	if req.PriceCents != nil && req.ChangedBy == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "changed_by is required for a price change"})
		return
	}
	ctx := r.Context()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	var oldPrice int32
	err = tx.QueryRow(ctx,
		`SELECT price_cents FROM items WHERE id = $1 FOR UPDATE`, id).Scan(&oldPrice)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": fmt.Sprintf("item %d not found", id)})
			return
		}
		writeInternalError(w, err)
		return
	}
	if req.Name != nil {
		_, err = tx.Exec(ctx, `UPDATE items SET name = $1, updated_at = now() WHERE id = $2`, *req.Name, id)
		if err != nil {
			writeInternalError(w, err)
			return
		}
	}
	if req.PriceCents != nil && *req.PriceCents != oldPrice {
		_, err = tx.Exec(ctx, `UPDATE items SET price_cents = $1, updated_at = now() WHERE id = $2`, *req.PriceCents, id)
		if err != nil {
			writeInternalError(w, err)
			return
		}
		_, err = tx.Exec(ctx, `INSERT INTO price_changes (item_id, old_price_cents, new_price_cents, changed_by) VALUES ($1, $2, $3, $4)`, id, oldPrice, *req.PriceCents, req.ChangedBy)
		if err != nil {
			writeInternalError(w, err)
			return
		}
	}
	var it itemWithStock
	err = tx.QueryRow(ctx,
		`SELECT items.id, items.sku, items.name, items.price_cents, items.created_at, items.updated_at, stock.on_hand, stock.reserved
		FROM items JOIN stock ON stock.item_id = items.id
		WHERE items.id = $1`, id).Scan(&it.ID, &it.SKU, &it.Name, &it.PriceCents, &it.CreatedAt, &it.UpdatedAt, &it.OnHand, &it.Reserved)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": fmt.Sprintf("item %d not found", id)})
			return
		}
		writeInternalError(w, err)
		return
	}
	it.Available = it.OnHand - it.Reserved
	if err := tx.Commit(ctx); err != nil {
		writeInternalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (s *server) handleAdjustStock(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id must be a number"})
		return
	}
	var req adjustStockRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if req.Delta == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "delta must not be zero"})
		return
	}
	ctx := r.Context()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	var onHand, reserved int32
	err = tx.QueryRow(ctx, "SELECT on_hand, reserved FROM stock WHERE item_id = $1 FOR UPDATE", id).Scan(&onHand, &reserved)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": fmt.Sprintf("item %d not found", id)})
			return
		}
		writeInternalError(w, err)
		return
	}
	if onHand+req.Delta < reserved {
		writeJSON(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("only %d units can be removed from item %d", onHand-reserved, id)})
		return
	}
	var it itemWithStock
	_, err = tx.Exec(ctx, `UPDATE stock SET on_hand = on_hand + $1, updated_at = now() WHERE item_id = $2`, req.Delta, id)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	err = tx.QueryRow(ctx,
		`SELECT items.id, items.sku, items.name, items.price_cents, items.created_at, items.updated_at, stock.on_hand, stock.reserved
		FROM items JOIN stock ON stock.item_id = items.id
		WHERE items.id = $1`, id).Scan(&it.ID, &it.SKU, &it.Name, &it.PriceCents, &it.CreatedAt, &it.UpdatedAt, &it.OnHand, &it.Reserved)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": fmt.Sprintf("item %d not found", id)})
			return
		}
		writeInternalError(w, err)
		return
	}
	it.Available = it.OnHand - it.Reserved
	if err := tx.Commit(ctx); err != nil {
		writeInternalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (s *server) handleGetPriceHistory(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id must be a number"})
		return
	}
	var exists int
	ctx := r.Context()
	err = s.pool.QueryRow(ctx, "SELECT 1 FROM items WHERE id = $1", id).Scan(&exists)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": fmt.Sprintf("item %d not found", id)})
			return
		}
		writeInternalError(w, err)
		return
	}
	rows, err := s.pool.Query(ctx, `
	SELECT id, old_price_cents, new_price_cents, changed_by, changed_at
	FROM price_changes
	WHERE item_id = $1
	ORDER BY changed_at DESC, id DESC`, id)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	defer rows.Close()
	changes := []priceChangeResponse{}
	for rows.Next() {
		var c priceChangeResponse
		err = rows.Scan(
			&c.ID, &c.OldPriceCents, &c.NewPriceCents, &c.ChangedBy, &c.ChangedAt,
		)
		if err != nil {
			writeInternalError(w, err)
			return
		}
		changes = append(changes, c)
	}
	if err := rows.Err(); err != nil {
		writeInternalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, changes)
}
