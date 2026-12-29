package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCreateReservationValidation(t *testing.T) {
	s := newTestServer(t)

	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantError  string
	}{
		{"malformed JSON", `not a JSON`, 400, "invalid request body"},
		{"missing order_id", `{"order_id":"", "items":[{"item_id":1, "quantity":1}]}`, 400, "order_id is required"},
		{"empty items", `{"order_id":"ord-1", "items":[]}`, 400, "items are required"},
		{"quantity zero", `{"order_id":"ord-1","items":[{"item_id":1,"quantity":0}]}`, 400, "quantity for item 1 must be positive"},
		{"duplicate item", `{"order_id":"ord-1","items":[{"item_id":1, "quantity":1}, {"item_id":1, "quantity":2}]}`, 400, "item 1 appears more than once"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetDB(t, s)
			rec := postReservation(t, s, tt.body)
			if rec.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", rec.Code, tt.wantStatus)
			}
			var got map[string]string
			if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if got["error"] != tt.wantError {
				t.Errorf("got error %q, want %q", got["error"], tt.wantError)
			}
		})

	}
}

func TestCreateReservationSuccess(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	breadID := createItemWithStock(t, s, "BREAD-1", 5)
	oatID := createItemWithStock(t, s, "OAT-1", 5)
	body := fmt.Sprintf(`{"order_id":"ord-1","items":[{"item_id":%d,"quantity":1},{"item_id":%d,"quantity":2}]}`, oatID, breadID)
	rec := postReservation(t, s, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201, body: %s", rec.Code, rec.Body)
	}
	var res reservation
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if res.Status != "pending" {
		t.Errorf("status = %q, want %q", res.Status, "pending")
	}
	if res.OrderID != "ord-1" {
		t.Errorf("order_id = %q, want %q", res.OrderID, "ord-1")
	}
	onHand1, reserved1 := stockOf(t, s, oatID)
	if onHand1 != 5 {
		t.Errorf("on_hand for item %d = %d, want %d", oatID, onHand1, 5)
	}
	if reserved1 != 1 {
		t.Errorf("reserved for item %d = %d, want %d", oatID, reserved1, 1)
	}
	onHand2, reserved2 := stockOf(t, s, breadID)
	if onHand2 != 5 {
		t.Errorf("on_hand for item %d = %d, want %d", breadID, onHand2, 5)
	}
	if reserved2 != 2 {
		t.Errorf("reserved for item %d = %d, want %d", breadID, reserved2, 2)
	}
}

func TestCreateReservationNotFound(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	breadID := createItemWithStock(t, s, "BREAD-1", 5)
	body := fmt.Sprintf(`{"order_id":"ord-1","items":[{"item_id":%d,"quantity":1},{"item_id":%d,"quantity":2}]}`, breadID, 999999)
	rec := postReservation(t, s, body)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404, body: %s", rec.Code, rec.Body)
	}
	var got map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if want := "item 999999 not found"; got["error"] != want {
		t.Errorf("got error %q, want %q", got["error"], want)
	}
	onHand1, reserved1 := stockOf(t, s, breadID)
	if onHand1 != 5 {
		t.Errorf("on_hand for item %d = %d, want %d", breadID, onHand1, 5)
	}
	if reserved1 != 0 {
		t.Errorf("reserved for item %d = %d, want %d", breadID, reserved1, 0)
	}
	var n int
	if err := s.pool.QueryRow(t.Context(), "SELECT count(*) FROM reservations").Scan(&n); err != nil {
		t.Fatalf("count reservations: %v", err)
	}
	if n != 0 {
		t.Errorf("got %d reservations, want 0", n)
	}
}

func TestCreateReservationNotEnoughStock(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	itemA := createItemWithStock(t, s, "BREAD-1", 5)
	itemB := createItemWithStock(t, s, "OAT-1", 1)
	body := fmt.Sprintf(`{"order_id":"ord-1","items":[{"item_id":%d,"quantity":3},{"item_id":%d,"quantity":2}]}`, itemB, itemA)
	rec := postReservation(t, s, body)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409, body: %s", rec.Code, rec.Body)
	}
	var got map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if want := fmt.Sprintf("not enough stock for item %d", itemB); got["error"] != want {
		t.Errorf("got error %q, want %q", got["error"], want)
	}
	onHand1, reserved1 := stockOf(t, s, itemA)
	if onHand1 != 5 {
		t.Errorf("on_hand for item %d = %d, want %d", itemA, onHand1, 5)
	}
	if reserved1 != 0 {
		t.Errorf("reserved for item %d = %d, want %d", itemA, reserved1, 0)
	}
	onHand2, reserved2 := stockOf(t, s, itemB)
	if onHand2 != 1 {
		t.Errorf("on_hand for item %d = %d, want %d", itemB, onHand2, 1)
	}
	if reserved2 != 0 {
		t.Errorf("reserved for item %d = %d, want %d", itemB, reserved2, 0)
	}
	var n int
	if err := s.pool.QueryRow(t.Context(), "SELECT count(*) FROM reservations").Scan(&n); err != nil {
		t.Fatalf("count reservations: %v", err)
	}
	if n != 0 {
		t.Errorf("got %d reservations, want 0", n)
	}
}

func TestCreateReservationDuplicateOrder(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	breadID := createItemWithStock(t, s, "BREAD-1", 5)
	body := fmt.Sprintf(`{"order_id":"ord-1","items":[{"item_id":%d,"quantity":2}]}`, breadID)
	rec := postReservation(t, s, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201, body: %s", rec.Code, rec.Body)
	}
	rec = postReservation(t, s, body)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409, body: %s", rec.Code, rec.Body)
	}
	var got map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if want := "reservation request already exists"; got["error"] != want {
		t.Errorf("got error %q, want %q", got["error"], want)
	}
	onHand1, reserved1 := stockOf(t, s, breadID)
	if onHand1 != 5 {
		t.Errorf("on_hand for item %d = %d, want %d", breadID, onHand1, 5)
	}
	if reserved1 != 2 {
		t.Errorf("reserved for item %d = %d, want %d", breadID, reserved1, 2)
	}
	var n int
	if err := s.pool.QueryRow(t.Context(), "SELECT count(*) FROM reservations").Scan(&n); err != nil {
		t.Fatalf("count reservations: %v", err)
	}
	if n != 1 {
		t.Errorf("got %d reservations, want 1", n)
	}
}

func TestCreateReservationRace(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	oatID := createItemWithStock(t, s, "OAT-1", 1)
	var wg sync.WaitGroup
	codes := make([]int, 10)
	var count201, count409 int
	var conns []*pgxpool.Conn
	for range s.pool.Config().MaxConns {
		c, err := s.pool.Acquire(t.Context())
		if err != nil {
			t.Fatalf("warm pool: %v", err)
		}
		conns = append(conns, c)
	}
	for _, c := range conns {
		c.Release()
	}
	start := make(chan struct{})
	for i := 0; i < 10; i++ {
		wg.Go(func() {
			<-start
			body := fmt.Sprintf(`{"order_id":"ord-%d","items":[{"item_id":%d,"quantity":1}]}`, i, oatID)
			rec := postReservation(t, s, body)
			codes[i] = rec.Code
		})
	}
	close(start)
	wg.Wait()
	for i := 0; i < 10; i++ {
		switch codes[i] {
		case 201:
			count201++
		case 409:
			count409++
		default:
			t.Errorf("got code %d, want 201 or 409", codes[i])
		}
	}
	if count201 != 1 || count409 != 9 {
		t.Fatalf("got %d 201s and %d 409s, codes = %v", count201, count409, codes)
	}
	onHand1, reserved1 := stockOf(t, s, oatID)
	if onHand1 != 1 {
		t.Errorf("on_hand for item %d = %d, want %d", oatID, onHand1, 1)
	}
	if reserved1 != 1 {
		t.Errorf("reserved for item %d = %d, want %d", oatID, reserved1, 1)
	}
	var n int
	if err := s.pool.QueryRow(t.Context(), "SELECT count(*) FROM reservations").Scan(&n); err != nil {
		t.Fatalf("count reservations: %v", err)
	}
	if n != 1 {
		t.Errorf("got %d reservations, want 1", n)
	}
}

func TestConfirmReservation(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	oatID := createItemWithStock(t, s, "OAT-1", 5)
	id := createReservation(t, s, "ord-1", oatID, 2)
	onHand1, reserved1 := stockOf(t, s, oatID)
	if onHand1 != 5 {
		t.Errorf("on_hand for item %d = %d, want %d", oatID, onHand1, 5)
	}
	if reserved1 != 2 {
		t.Errorf("reserved for item %d = %d, want %d", oatID, reserved1, 2)
	}
	rec := postReservationAction(t, s, fmt.Sprint(id), "confirm")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body: %s", rec.Code, rec.Body)
	}
	var res reservation
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if res.Status != "confirmed" {
		t.Errorf("status = %q, want %q", res.Status, "confirmed")
	}
	if res.ID != id {
		t.Errorf("id = %d, want %d", res.ID, id)
	}
	onHand1, reserved1 = stockOf(t, s, oatID)
	if onHand1 != 3 {
		t.Errorf("on_hand for item %d = %d, want %d", oatID, onHand1, 3)
	}
	if reserved1 != 0 {
		t.Errorf("reserved for item %d = %d, want %d", oatID, reserved1, 0)
	}
	statusRes := statusOf(t, s, id)
	if statusRes != "confirmed" {
		t.Errorf("db status = %q, want %q", statusRes, "confirmed")
	}
}

func TestReleaseReservation(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	oatID := createItemWithStock(t, s, "OAT-1", 5)
	id := createReservation(t, s, "ord-1", oatID, 2)
	onHand1, reserved1 := stockOf(t, s, oatID)
	if onHand1 != 5 {
		t.Errorf("on_hand for item %d = %d, want %d", oatID, onHand1, 5)
	}
	if reserved1 != 2 {
		t.Errorf("reserved for item %d = %d, want %d", oatID, reserved1, 2)
	}
	rec := postReservationAction(t, s, fmt.Sprint(id), "release")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body: %s", rec.Code, rec.Body)
	}
	var res reservation
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if res.Status != "released" {
		t.Errorf("status = %q, want %q", res.Status, "released")
	}
	if res.ID != id {
		t.Errorf("id = %d, want %d", res.ID, id)
	}
	onHand1, reserved1 = stockOf(t, s, oatID)
	if onHand1 != 5 {
		t.Errorf("on_hand for item %d = %d, want %d", oatID, onHand1, 5)
	}
	if reserved1 != 0 {
		t.Errorf("reserved for item %d = %d, want %d", oatID, reserved1, 0)
	}
	statusRes := statusOf(t, s, id)
	if statusRes != "released" {
		t.Errorf("db status = %q, want %q", statusRes, "released")
	}
}

func TestFinishReservationErrors(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	t.Run("invalid id", func(t *testing.T) {
		resetDB(t, s)

		rec := postReservationAction(t, s, "abc", "confirm")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400, body: %s", rec.Code, rec.Body)
		}
		var got map[string]string
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if want := "id must be a number"; got["error"] != want {
			t.Errorf("got error %q, want %q", got["error"], want)
		}
	})

	t.Run("reservation not found", func(t *testing.T) {
		resetDB(t, s)

		rec := postReservationAction(t, s, "999999", "confirm")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404, body: %s", rec.Code, rec.Body)
		}
		var got map[string]string
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if want := "reservation 999999 not found"; got["error"] != want {
			t.Errorf("got error %q, want %q", got["error"], want)
		}
	})

	t.Run("release after confirm", func(t *testing.T) {
		resetDB(t, s)

		oatID := createItemWithStock(t, s, "OAT-1", 5)
		id := createReservation(t, s, "ord-1", oatID, 2)
		rec := postReservationAction(t, s, fmt.Sprint(id), "confirm")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body: %s", rec.Code, rec.Body)
		}
		rec = postReservationAction(t, s, fmt.Sprint(id), "release")
		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d, want 409, body: %s", rec.Code, rec.Body)
		}
		var got map[string]string
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if want := fmt.Sprintf("reservation %d is already confirmed", id); got["error"] != want {
			t.Errorf("got error %q, want %q", got["error"], want)
		}
		onHand1, reserved1 := stockOf(t, s, oatID)
		if onHand1 != 3 {
			t.Errorf("on_hand for item %d = %d, want %d", oatID, onHand1, 3)
		}
		if reserved1 != 0 {
			t.Errorf("reserved for item %d = %d, want %d", oatID, reserved1, 0)
		}
		statusRes := statusOf(t, s, id)
		if statusRes != "confirmed" {
			t.Errorf("db status = %q, want %q", statusRes, "confirmed")
		}
	})

	t.Run("confirm after release", func(t *testing.T) {
		resetDB(t, s)

		oatID := createItemWithStock(t, s, "OAT-1", 5)
		id := createReservation(t, s, "ord-1", oatID, 2)
		rec := postReservationAction(t, s, fmt.Sprint(id), "release")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200, body: %s", rec.Code, rec.Body)
		}
		rec = postReservationAction(t, s, fmt.Sprint(id), "confirm")
		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d, want 409, body: %s", rec.Code, rec.Body)
		}
		var got map[string]string
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if want := fmt.Sprintf("reservation %d is already released", id); got["error"] != want {
			t.Errorf("got error %q, want %q", got["error"], want)
		}
		onHand1, reserved1 := stockOf(t, s, oatID)
		if onHand1 != 5 {
			t.Errorf("on_hand for item %d = %d, want %d", oatID, onHand1, 5)
		}
		if reserved1 != 0 {
			t.Errorf("reserved for item %d = %d, want %d", oatID, reserved1, 0)
		}
		statusRes := statusOf(t, s, id)
		if statusRes != "released" {
			t.Errorf("db status = %q, want %q", statusRes, "released")
		}
	})
}

func TestConfirmReservationRace(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	oatID := createItemWithStock(t, s, "OAT-1", 5)
	id := createReservation(t, s, "ord-1", oatID, 2)
	var wg sync.WaitGroup
	codes := make([]int, 10)
	var count200, count409 int
	var conns []*pgxpool.Conn
	for range s.pool.Config().MaxConns {
		c, err := s.pool.Acquire(t.Context())
		if err != nil {
			t.Fatalf("warm pool: %v", err)
		}
		conns = append(conns, c)
	}
	for _, c := range conns {
		c.Release()
	}
	start := make(chan struct{})
	for i := 0; i < 10; i++ {
		wg.Go(func() {
			<-start
			rec := postReservationAction(t, s, fmt.Sprint(id), "confirm")
			codes[i] = rec.Code
		})
	}
	close(start)
	wg.Wait()
	for i := 0; i < 10; i++ {
		switch codes[i] {
		case 200:
			count200++
		case 409:
			count409++
		default:
			t.Errorf("got code %d, want 200 or 409", codes[i])
		}
	}
	if count200 != 10 || count409 != 0 {
		t.Fatalf("got %d 200s and %d 409s, codes = %v", count200, count409, codes)
	}
	onHand1, reserved1 := stockOf(t, s, oatID)
	if onHand1 != 3 {
		t.Errorf("on_hand for item %d = %d, want %d", oatID, onHand1, 3)
	}
	if reserved1 != 0 {
		t.Errorf("reserved for item %d = %d, want %d", oatID, reserved1, 0)
	}
	var n int
	if err := s.pool.QueryRow(t.Context(), "SELECT count(*) FROM reservations").Scan(&n); err != nil {
		t.Fatalf("count reservations: %v", err)
	}
	if n != 1 {
		t.Errorf("got %d reservations, want 1", n)
	}
	statusRes := statusOf(t, s, id)
	if statusRes != "confirmed" {
		t.Errorf("db status = %q, want %q", statusRes, "confirmed")
	}
}
