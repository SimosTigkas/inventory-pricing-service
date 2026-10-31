package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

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
