package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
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

func (s *server) finishReservation(w http.ResponseWriter, r *http.Request, newStatus, stockSQL string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id must be a number"})
		return
	}
	ctx := r.Context()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	var status string
	err = tx.QueryRow(ctx,
		`SELECT status FROM reservations WHERE id = $1 FOR UPDATE`, id).Scan(&status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": fmt.Sprintf("reservation %d not found", id)})
			return
		}
		writeInternalError(w, err)
		return
	}
	if status != "pending" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("reservation %d is already %s", id, status)})
		return
	}
	var lines []reservationLineRequest
	rows, err := tx.Query(ctx, `SELECT item_id, quantity FROM reservation_lines WHERE reservation_id = $1 ORDER BY item_id`, id)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var l reservationLineRequest
		if err := rows.Scan(&l.ItemID, &l.Quantity); err != nil {
			writeInternalError(w, err)
			return
		}
		lines = append(lines, l)
	}
	if err := rows.Err(); err != nil {
		writeInternalError(w, err)
		return
	}
	for _, line := range lines {
		_, err = tx.Exec(ctx, stockSQL, line.Quantity, line.ItemID)
		if err != nil {
			writeInternalError(w, err)
			return
		}
	}
	var res reservation
	err = tx.QueryRow(ctx,
		`UPDATE reservations SET status = $2, updated_at = now() WHERE id = $1 RETURNING id, order_id, status, created_at, updated_at`, id, newStatus).Scan(&res.ID, &res.OrderID, &res.Status, &res.CreatedAt, &res.UpdatedAt)
	if err != nil {
		writeInternalError(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeInternalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) handleConfirmReservation(w http.ResponseWriter, r *http.Request) {
	s.finishReservation(w, r, "confirmed",
		`UPDATE stock SET on_hand = on_hand - $1, reserved = reserved - $1, updated_at = now() WHERE item_id = $2`)
}
func (s *server) handleReleaseReservation(w http.ResponseWriter, r *http.Request) {
	s.finishReservation(w, r, "released",
		`UPDATE stock SET reserved = reserved - $1, updated_at = now() WHERE item_id = $2`)
}
