package main

import (
	"cmp"
	"context"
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

type errKind int

const (
	kindInvalid errKind = iota
	kindNotFound
	kindNotEnoughStock
	kindAlreadyExists
	kindWrongState
)

type reservationError struct {
	kind errKind
	msg  string
}

func (e *reservationError) Error() string {
	return e.msg
}

func newReservationError(kind errKind, format string, args ...any) error {
	return &reservationError{kind: kind, msg: fmt.Sprintf(format, args...)}
}

func (s *server) handleCreateReservation(w http.ResponseWriter, r *http.Request) {
	var req reservationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	res, err := s.reserve(r.Context(), req.OrderID, req.Items)
	if err != nil {
		writeReservationError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func writeReservationError(w http.ResponseWriter, err error) {
	var rerr *reservationError
	if !errors.As(err, &rerr) {
		writeInternalError(w, err)
		return
	}
	status := http.StatusInternalServerError
	switch rerr.kind {
	case kindInvalid:
		status = http.StatusBadRequest
	case kindNotFound:
		status = http.StatusNotFound
	case kindNotEnoughStock, kindAlreadyExists, kindWrongState:
		status = http.StatusConflict
	}
	writeJSON(w, status, map[string]string{"error": rerr.msg})
}

func (s *server) reserve(ctx context.Context, orderID string, lines []reservationLineRequest) (reservation, error) {
	if orderID == "" {
		return reservation{}, newReservationError(kindInvalid, "order_id is required")
	}
	if len(lines) == 0 {
		return reservation{}, newReservationError(kindInvalid, "items are required")
	}
	seen := map[int64]bool{}
	for _, line := range lines {
		if line.Quantity <= 0 {
			return reservation{}, newReservationError(kindInvalid, "quantity for item %d must be positive", line.ItemID)
		}
		if seen[line.ItemID] {
			return reservation{}, newReservationError(kindInvalid, "item %d appears more than once", line.ItemID)
		}
		seen[line.ItemID] = true
	}
	lines = slices.Clone(lines)
	slices.SortFunc(lines, func(a, b reservationLineRequest) int {
		return cmp.Compare(a.ItemID, b.ItemID)
	})
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return reservation{}, fmt.Errorf("reserve: begin: %w", err)
	}
	defer tx.Rollback(ctx)
	for _, line := range lines {
		var onHand, reserved int
		err := tx.QueryRow(ctx,
			`SELECT on_hand, reserved FROM stock WHERE item_id = $1 FOR UPDATE`, line.ItemID).Scan(&onHand, &reserved)
		if errors.Is(err, pgx.ErrNoRows) {
			return reservation{}, newReservationError(kindNotFound, "item %d not found", line.ItemID)
		}
		if err != nil {
			return reservation{}, fmt.Errorf("reserve: lock stock of item %d: %w", line.ItemID, err)
		}
		if onHand-reserved < line.Quantity {
			return reservation{}, newReservationError(kindNotEnoughStock, "not enough stock for item %d", line.ItemID)
		}
		_, err = tx.Exec(ctx, `UPDATE stock SET reserved = reserved + $1, updated_at = now() WHERE item_id = $2`, line.Quantity, line.ItemID)
		if err != nil {
			return reservation{}, fmt.Errorf("reserve: update stock of item %d: %w", line.ItemID, err)
		}
	}
	var res reservation
	err = tx.QueryRow(ctx,
		`INSERT INTO reservations (order_id) VALUES ($1)
		RETURNING id, order_id, status, created_at, updated_at`, orderID).Scan(&res.ID, &res.OrderID, &res.Status, &res.CreatedAt, &res.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return reservation{}, newReservationError(kindAlreadyExists, "reservation request already exists")
		}
		return reservation{}, fmt.Errorf("reserve: insert reservation: %w", err)
	}
	for _, line := range lines {
		_, err = tx.Exec(ctx, `INSERT INTO reservation_lines (reservation_id, item_id, quantity) VALUES ($1, $2, $3)`, res.ID, line.ItemID, line.Quantity)
		if err != nil {
			return reservation{}, fmt.Errorf("reserve: insert line for item %d: %w", line.ItemID, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return reservation{}, fmt.Errorf("reserve: commit: %w", err)
	}
	return res, nil
}

const (
	confirmStockSQL = `UPDATE stock SET on_hand = on_hand - $1, reserved = reserved - $1, updated_at = now() WHERE item_id = $2`
	releaseStockSQL = `UPDATE stock SET reserved = reserved - $1, updated_at = now() WHERE item_id = $2`
)

func (s *server) handleConfirmReservation(w http.ResponseWriter, r *http.Request) {
	s.handleFinishReservation(w, r, "confirmed", confirmStockSQL)
}

func (s *server) handleReleaseReservation(w http.ResponseWriter, r *http.Request) {
	s.handleFinishReservation(w, r, "released", releaseStockSQL)
}

func (s *server) handleFinishReservation(w http.ResponseWriter, r *http.Request, newStatus, stockSQL string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id must be a number"})
		return
	}
	res, err := s.finishReservation(r.Context(), id, newStatus, stockSQL)
	if err != nil {
		writeReservationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) finishReservation(ctx context.Context, id int64, newStatus, stockSQL string) (reservation, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return reservation{}, fmt.Errorf("finish reservation: begin: %w", err)
	}
	defer tx.Rollback(ctx)
	var res reservation
	err = tx.QueryRow(ctx,
		`SELECT id, order_id, status, created_at, updated_at FROM reservations WHERE id = $1 FOR UPDATE`, id).Scan(&res.ID, &res.OrderID, &res.Status, &res.CreatedAt, &res.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return reservation{}, newReservationError(kindNotFound, "reservation %d not found", id)
	}
	if err != nil {
		return reservation{}, fmt.Errorf("finish reservation: lock reservation %d: %w", id, err)
	}
	if res.Status == newStatus {
		return res, nil
	}
	if res.Status != "pending" {
		return reservation{}, newReservationError(kindWrongState, "reservation %d is already %s", id, res.Status)
	}
	rows, err := tx.Query(ctx, `SELECT item_id, quantity FROM reservation_lines WHERE reservation_id = $1 ORDER BY item_id`, id)
	if err != nil {
		return reservation{}, fmt.Errorf("finish reservation: read lines: %w", err)
	}
	lines, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (reservationLineRequest, error) {
		var l reservationLineRequest
		err := row.Scan(&l.ItemID, &l.Quantity)
		return l, err
	})
	if err != nil {
		return reservation{}, fmt.Errorf("finish reservation: read lines: %w", err)
	}
	for _, line := range lines {
		if _, err := tx.Exec(ctx, stockSQL, line.Quantity, line.ItemID); err != nil {
			return reservation{}, fmt.Errorf("finish reservation: update stock of item %d: %w", line.ItemID, err)
		}
	}
	err = tx.QueryRow(ctx,
		`UPDATE reservations SET status = $2, updated_at = now() WHERE id = $1 RETURNING id, order_id, status, created_at, updated_at`, id, newStatus).Scan(&res.ID, &res.OrderID, &res.Status, &res.CreatedAt, &res.UpdatedAt)
	if err != nil {
		return reservation{}, fmt.Errorf("finish reservation: update status: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return reservation{}, fmt.Errorf("finish reservation: commit: %w", err)
	}
	return res, nil
}
