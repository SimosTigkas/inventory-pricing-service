package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type reservation struct {
	ID        int64     `json:"id"`
	OrderID   string    `json:"order_id"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type reservationLineRequest struct {
	ItemID   int64 `json:"item_id"`
	Quantity int   `json:"quantity"`
}

type reservationRequest struct {
	OrderID string                   `json:"order_id"`
	Items   []reservationLineRequest `json:"items"`
}

func (s *server) handleCreateReservation(w http.ResponseWriter, r *http.Request) {
	var req reservationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if req.OrderID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "order_id is required"})
		return
	}
	if len(req.Items) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "items are required"})
		return
	}
	seen := map[int64]bool{}
	for _, line := range req.Items {
		if line.Quantity <= 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("quantity for item %d must be positive", line.ItemID)})
			return
		}
		if seen[line.ItemID] {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("item %d appears more than once", line.ItemID)})
			return
		}
		seen[line.ItemID] = true
	}
	ctx := r.Context()
	slices.SortFunc(req.Items, func(a, b reservationLineRequest) int {
		return cmp.Compare(a.ItemID, b.ItemID)
	})
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	for _, line := range req.Items {
		var onHand, reserved int
		err := tx.QueryRow(ctx,
			`SELECT on_hand, reserved FROM stock WHERE item_id = $1 FOR UPDATE`, line.ItemID).Scan(&onHand, &reserved)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": fmt.Sprintf("item %d not found", line.ItemID)})
				return
			}
			writeInternalError(w, err)
			return
		}
		if onHand-reserved < line.Quantity {
			writeJSON(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("not enough stock for item %d", line.ItemID)})
			return
		}
		_, err = tx.Exec(ctx, `UPDATE stock SET reserved = reserved + $1, updated_at = now() WHERE item_id = $2`, line.Quantity, line.ItemID)
		if err != nil {
			writeInternalError(w, err)
			return
		}
	}
	var res reservation
	err = tx.QueryRow(ctx,
		`INSERT INTO reservations (order_id) VALUES ($1)
		RETURNING id, order_id, status, created_at, updated_at`, req.OrderID).Scan(&res.ID, &res.OrderID, &res.Status, &res.CreatedAt, &res.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "reservation request already exists"})
			return
		}
		writeInternalError(w, err)
		return
	}
	for _, line := range req.Items {
		_, err = tx.Exec(ctx, `INSERT INTO reservation_lines (reservation_id, item_id, quantity) VALUES ($1, $2, $3)`, res.ID, line.ItemID, line.Quantity)
		if err != nil {
			writeInternalError(w, err)
			return
		}
	}
	if err = tx.Commit(ctx); err != nil {
		writeInternalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}
