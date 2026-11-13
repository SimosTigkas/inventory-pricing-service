package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/SimosTigkas/inventory-pricing-service/backend/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"
)

func newTestServer(t *testing.T) *server {
	t.Helper()

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("TEST_DATABASE_URL is not set")
	}

	if !strings.Contains(url, "_test") {
		t.Fatalf("TEST_DATABASE_URL must point at a test database, got %q", url)
	}

	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatalf("open migration db: %v", err)
	}
	defer db.Close()

	goose.SetBaseFS(migrations.FS)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatalf("set goose dialect: %v", err)
	}
	if err := goose.Up(db, "."); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("create pool: %v", err)
	}
	t.Cleanup(pool.Close)

	return &server{pool: pool}
}

func resetDB(t *testing.T, s *server) {
	t.Helper()

	_, err := s.pool.Exec(context.Background(), `TRUNCATE items, reservations RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatalf("reset database: %v", err)
	}
}

func postItem(t *testing.T, s *server, body string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest("POST", "/items", strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.handleCreateItem(rec, req)
	return rec
}

func getItems(t *testing.T, s *server, query string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest("GET", "/items"+query, nil)
	rec := httptest.NewRecorder()
	s.handleListItems(rec, req)
	return rec
}

func postReservation(t *testing.T, s *server, body string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest("POST", "/reservations", strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.handleCreateReservation(rec, req)
	return rec
}

func createItemWithStock(t *testing.T, s *server, sku string, onHand int) int64 {
	t.Helper()

	rec := postItem(t, s, fmt.Sprintf(`{"sku":%q,"name":"test item","price_cents":100}`, sku))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create item %s: status %d, body %s", sku, rec.Code, rec.Body)
	}
	var created item
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatalf("decode created item: %v", err)
	}
	_, err := s.pool.Exec(context.Background(), `UPDATE stock SET on_hand = $1 WHERE item_id = $2`, onHand, created.ID)
	if err != nil {
		t.Fatalf("set stock for %s: %v", sku, err)
	}
	return created.ID
}

func stockOf(t *testing.T, s *server, itemID int64) (onHand, reserved int) {
	t.Helper()

	err := s.pool.QueryRow(context.Background(),
		`SELECT on_hand, reserved FROM stock WHERE item_id = $1`, itemID).Scan(&onHand, &reserved)
	if err != nil {
		t.Fatalf("read stock for item %d: %v", itemID, err)
	}
	return onHand, reserved
}

func postReservationAction(t *testing.T, s *server, id, action string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest("POST", "/reservations/"+id+"/"+action, nil)
	req.SetPathValue("id", id)
	rec := httptest.NewRecorder()
	switch action {
	case "confirm":
		s.handleConfirmReservation(rec, req)
	case "release":
		s.handleReleaseReservation(rec, req)
	default:
		t.Fatalf("unknown action %q", action)
	}
	return rec
}

func createReservation(t *testing.T, s *server, orderID string, itemID int64, quantity int) int64 {
	t.Helper()

	body := fmt.Sprintf(`{"order_id":%q,"items":[{"item_id":%d,"quantity":%d}]}`, orderID, itemID, quantity)
	rec := postReservation(t, s, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create reservation %s: status %d, body %s", orderID, rec.Code, rec.Body)
	}
	var res reservation
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("decode created reservation: %v", err)
	}
	return res.ID
}

func statusOf(t *testing.T, s *server, id int64) string {
	t.Helper()

	var status string
	err := s.pool.QueryRow(context.Background(),
		`SELECT status FROM reservations WHERE id = $1`, id).Scan(&status)
	if err != nil {
		t.Fatalf("read status for reservation %d: %v", id, err)
	}
	return status
}
