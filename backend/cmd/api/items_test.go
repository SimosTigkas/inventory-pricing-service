package main

import (
	"context"
	"encoding/json"
	"testing"
)

func TestCreateItem(t *testing.T) {
	s := newTestServer(t)

	tests := []struct {
		name       string
		body       string
		wantStatus int
	}{
		{"valid item", `{"sku":"A","name":"Cake","price_cents":250}`, 201},
		{"price of 0", `{"sku":"B", "name":"Soft cookie", "price_cents":0}`, 201},
		{"negative price", `{"sku":"C", "name":"Cheesecake", "price_cents":-350}`, 400},
		{"missing price", `{"sku":"D", "name":"Blueberry pie"}`, 400},
		{"missing sku", `{"name":"Cinnamon roll", "price_cents":400}`, 400},
		{"missing name", `{"sku":"F", "price_cents":200}`, 400},
		{"malformed JSON", `not a JSON`, 400},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetDB(t, s)
			rec := postItem(t, s, tt.body)
			if rec.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestCreateItemDuplicateSKU(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	rec := postItem(t, s, `{"sku":"A","name":"Cake","price_cents":250}`)
	if rec.Code != 201 {
		t.Fatalf("first create: got status %d, want 201", rec.Code)
	}

	rec = postItem(t, s, `{"sku":"A","name":"Soft cookie","price_cents":150}`)
	if rec.Code != 409 {
		t.Errorf("duplicate: got status %d, want 409", rec.Code)
	}
}

func TestCreateItemCreatesStock(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	rec := postItem(t, s, `{"sku":"A","name":"Cake","price_cents":250}`)
	if rec.Code != 201 {
		t.Fatalf("first create: got status %d, want 201", rec.Code)
	}

	var created item
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	var onHand, reserved int32
	err := s.pool.QueryRow(context.Background(),
		`SELECT on_hand, reserved FROM stock WHERE item_id = $1`,
		created.ID,
	).Scan(&onHand, &reserved)
	if err != nil {
		t.Fatalf("query stock: %v", err)
	}
	if onHand != 0 || reserved != 0 {
		t.Errorf("got on_hand %d, reserved %d, want 0 and 0", onHand, reserved)
	}
}
