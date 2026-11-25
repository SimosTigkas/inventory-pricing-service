package main

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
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

func TestListItemsParams(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	tests := []struct {
		name       string
		query      string
		wantStatus int
	}{
		{"no params", "", 200},
		{"limit is 100", "?limit=100", 200},
		{"limit is 0", "?limit=0", 400},
		{"limit is 101", "?limit=101", 400},
		{"limit is abc", "?limit=abc", 400},
		{"after is 0", "?after=0", 200},
		{"after is -1", "?after=-1", 400},
		{"after is abc", "?after=abc", 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := getItems(t, s, tt.query)
			if rec.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestListItemsPagination(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	rec := postItem(t, s, `{"sku":"A","name":"Soft cookie","price_cents":250}`)
	if rec.Code != 201 {
		t.Fatalf("create A: got status %d, want 201", rec.Code)
	}
	rec = postItem(t, s, `{"sku":"B","name":"Cheesecake","price_cents":450}`)
	if rec.Code != 201 {
		t.Fatalf("create B: got status %d, want 201", rec.Code)
	}
	rec = postItem(t, s, `{"sku":"C","name":"Blueberry pie","price_cents":300}`)
	if rec.Code != 201 {
		t.Fatalf("create C: got status %d, want 201", rec.Code)
	}
	rec = getItems(t, s, "?limit=2")
	if rec.Code != 200 {
		t.Fatalf("first page: got status %d, want 200", rec.Code)
	}
	var first listItemsResponse
	if err := json.NewDecoder(rec.Body).Decode(&first); err != nil {
		t.Fatalf("decode first page: %v", err)
	}
	if len(first.Items) != 2 {
		t.Fatalf("first page has %d items, want 2", len(first.Items))
	}
	if first.NextAfter == nil {
		t.Fatal("first page: next_after is nil, want a value")
	}
	query := fmt.Sprintf("?limit=2&after=%d", *first.NextAfter)
	rec = getItems(t, s, query)
	if rec.Code != 200 {
		t.Fatalf("second page: got status %d, want 200", rec.Code)
	}
	var second listItemsResponse
	if err := json.NewDecoder(rec.Body).Decode(&second); err != nil {
		t.Fatalf("decode second page: %v", err)
	}
	if len(second.Items) != 1 {
		t.Fatalf("Page two has %v items instead of 1", len(second.Items))
	}
	if second.Items[0].SKU != "C" {
		t.Errorf("last item's sku is: %v while it should be C", second.Items[0].SKU)
	}
	if second.NextAfter != nil {
		t.Errorf("second page: next_after is %d, want nil", *second.NextAfter)
	}
}

func TestListItemsEmpty(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	rec := getItems(t, s, "")
	if rec.Code != 200 {
		t.Fatalf("got status %d, wanted 200", rec.Code)
	}
	var page listItemsResponse
	if err := json.NewDecoder(rec.Body).Decode(&page); err != nil {
		t.Fatalf("decode page: %v", err)
	}
	if page.Items == nil {
		t.Fatalf("items is nil, want an empty slice")
	}
	if len(page.Items) != 0 {
		t.Errorf("got %d items, want 0", len(page.Items))
	}
	if page.NextAfter != nil {
		t.Errorf("next_after is %d, want nil", *page.NextAfter)
	}
}

func TestListItemsAvailable(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	rec := postItem(t, s, `{"sku":"one","name":"Soft cookie","price_cents":250}`)
	if rec.Code != 201 {
		t.Fatalf("create one: got status %d, want 201", rec.Code)
	}
	_, err := s.pool.Exec(context.Background(),
		`UPDATE stock SET on_hand = 10, reserved = 3`)
	if err != nil {
		t.Fatalf("set stock: %v", err)
	}
	rec = getItems(t, s, "")
	if rec.Code != 200 {
		t.Fatalf("got status %d, want 200", rec.Code)
	}
	var page listItemsResponse
	if err := json.NewDecoder(rec.Body).Decode(&page); err != nil {
		t.Fatalf("decode page: %v", err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("got %d items, want 1", len(page.Items))
	}
	got := page.Items[0]
	if got.OnHand != 10 {
		t.Errorf("on_hand: got %d, want 10", got.OnHand)
	}
	if got.Reserved != 3 {
		t.Errorf("reserved: got %d, want 3", got.Reserved)
	}
	if got.Available != 7 {
		t.Errorf("available: got %d, want 7", got.Available)
	}
}

func TestUpdateItemValidation(t *testing.T) {
	s := newTestServer(t)

	tests := []struct {
		name       string
		id         string
		body       string
		wantStatus int
		wantError  string
	}{
		{"malformed JSON", "1", `not a JSON`, 400, "invalid request body"},
		{"empty body", "1", `{}`, 400, "name or price_cents is required"},
		{"empty name", "1", `{"name":"", "price_cents":410, "changed_by":"Simos"}`, 400, "name must not be empty"},
		{"missing changed_by", "1", `{"name":"cheesecake", "price_cents":250}`, 400, "changed_by is required for a price change"},
		{"negative price", "1", `{"name":"oat-milk", "price_cents":-320, "changed_by":"Simos"}`, 400, "price_cents should be non-negative"},
		{"malformed id", "abc", `{"name":"soft-cookie", "price_cents":220, "changed_by":"Anna"}`, 400, "id must be a number"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetDB(t, s)
			rec := patchItem(t, s, tt.id, tt.body)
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

func TestUpdateItemPrice(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	itemID := createItemWithStock(t, s, "OAT-MILK", 3)
	rec := patchItem(t, s, fmt.Sprint(itemID), `{"price_cents":250,"changed_by":"anna"}`)
	if rec.Code != 200 {
		t.Fatalf("got status %d, want %d", rec.Code, 200)
	}
	var it itemWithStock
	if err := json.NewDecoder(rec.Body).Decode(&it); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if it.PriceCents != 250 {
		t.Fatalf("price_cents: %d, want 250", it.PriceCents)
	}
	changes := priceChangesOf(t, s, itemID)
	if len(changes) != 1 {
		t.Fatalf("got %d price changes, want 1", len(changes))
	}
	want := priceChange{OldPriceCents: 100, NewPriceCents: 250, ChangedBy: "anna"}
	if changes[0] != want {
		t.Fatalf("got: %+v, want: %v", changes, want)
	}
}

func TestUpdateItemSamePrice(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	itemID := createItemWithStock(t, s, "OAT-MILK", 3)
	rec := patchItem(t, s, fmt.Sprint(itemID), `{"price_cents":100,"changed_by":"anna"}`)
	if rec.Code != 200 {
		t.Fatalf("got status %d, want %d", rec.Code, 200)
	}
	var it itemWithStock
	if err := json.NewDecoder(rec.Body).Decode(&it); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if it.PriceCents != 100 {
		t.Fatalf("price_cents: %d, want 100", it.PriceCents)
	}
	changes := priceChangesOf(t, s, itemID)
	if len(changes) != 0 {
		t.Fatalf("got %d price changes, want 0", len(changes))
	}
}

func TestUpdateItemName(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	itemID := createItemWithStock(t, s, "OAT-MILK", 3)
	rec := patchItem(t, s, fmt.Sprint(itemID), `{"name":"Oat Milk 1L"}`)
	if rec.Code != 200 {
		t.Fatalf("got status %d, want %d", rec.Code, 200)
	}
	var it itemWithStock
	if err := json.NewDecoder(rec.Body).Decode(&it); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if it.Name != "Oat Milk 1L" {
		t.Fatalf("got name: %q, want Oat Milk 1L", it.Name)
	}
	if it.PriceCents != 100 {
		t.Fatalf("price_cents: %d, want 100", it.PriceCents)
	}
	changes := priceChangesOf(t, s, itemID)
	if len(changes) != 0 {
		t.Fatalf("got %d price changes, want 0", len(changes))
	}
}

func TestUpdateItemNotFound(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	rec := patchItem(t, s, "999999", `{"price_cents":100,"changed_by":"anna"}`)
	if rec.Code != 404 {
		t.Fatalf("got status %d, want 404", rec.Code)
	}
	var got map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if want := "item 999999 not found"; got["error"] != want {
		t.Errorf("got error %q, want %q", got["error"], want)
	}
}

func TestUpdateItemPriceRace(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	oatID := createItemWithStock(t, s, "OAT-1", 5)
	var wg sync.WaitGroup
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
			body := fmt.Sprintf(`{"price_cents":%d,"changed_by":"user-%d"}`, 101+i, i)
			rec := patchItem(t, s, fmt.Sprint(oatID), body)
			if rec.Code != 200 {
				t.Errorf("got code %d, want 200", rec.Code)
			}
		})
	}
	close(start)
	wg.Wait()
	changes := priceChangesOf(t, s, oatID)
	if len(changes) != 10 {
		t.Fatalf("got %d price changes, want 10", len(changes))
	}
	if changes[0].OldPriceCents != 100 {
		t.Errorf("row 0 old price = %d, want 100", changes[0].OldPriceCents)
	}
	for i := 1; i < len(changes); i++ {
		if changes[i].OldPriceCents != changes[i-1].NewPriceCents {
			t.Errorf("row %d old price = %d, want row %d new price %d; rows = %+v", i, changes[i].OldPriceCents, i-1, changes[i-1].NewPriceCents, changes)
		}
	}
	var price int32
	if err := s.pool.QueryRow(t.Context(), `SELECT price_cents FROM items WHERE id = $1`, oatID).Scan(&price); err != nil {
		t.Fatalf("read item price: %v", err)
	}
	if last := changes[len(changes)-1].NewPriceCents; price != last {
		t.Errorf("item price = %d, want last audit row's new price %d", price, last)
	}
}

func TestAdjustStockRestock(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	oatID := createItemWithStock(t, s, "OAT-1", 5)
	rec := adjustStock(t, s, fmt.Sprint(oatID), `{"delta":10}`)
	if rec.Code != 200 {
		t.Fatalf("got code %d, want 200; body %s", rec.Code, rec.Body)
	}
	var it itemWithStock
	if err := json.NewDecoder(rec.Body).Decode(&it); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if it.OnHand != 15 {
		t.Errorf("on_hand for item %d = %d, want %d", oatID, it.OnHand, 15)
	}
	if it.Available != 15 {
		t.Errorf("available for item %d = %d, want %d", oatID, it.Available, 15)
	}
	onHandRes, reservedRes := stockOf(t, s, oatID)
	if onHandRes != 15 {
		t.Errorf("db on_hand = %d, want 15", onHandRes)
	}
	if reservedRes != 0 {
		t.Errorf("db reserved = %d, want 0", reservedRes)
	}
}

func TestAdjustStockNotEnough(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	oatID := createItemWithStock(t, s, "OAT-1", 10)
	order1 := createReservation(t, s, "ord-1", oatID, 8)
	rec := adjustStock(t, s, fmt.Sprint(oatID), `{"delta":-5}`)
	if rec.Code != 409 {
		t.Fatalf("got code %d, want 409; body %s", rec.Code, rec.Body)
	}
	var got map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if want := fmt.Sprintf("only %d units can be removed from item %d", 2, oatID); got["error"] != want {
		t.Errorf("got error %q, want %q", got["error"], want)
	}
	if got := statusOf(t, s, order1); got != "pending" {
		t.Errorf("reservation status = %q, want %q", got, "pending")
	}
	onHandRes, reservedRes := stockOf(t, s, oatID)
	if onHandRes != 10 {
		t.Errorf("db on_hand = %d, want 10", onHandRes)
	}
	if reservedRes != 8 {
		t.Errorf("db reserved = %d, want 8", reservedRes)
	}
}

func TestAdjustStockBoundary(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	oatID := createItemWithStock(t, s, "OAT-1", 10)
	order1 := createReservation(t, s, "ord-1", oatID, 8)
	rec := adjustStock(t, s, fmt.Sprint(oatID), `{"delta":-2}`)
	if rec.Code != 200 {
		t.Fatalf("got code %d, want 200; body %s", rec.Code, rec.Body)
	}
	var it itemWithStock
	if err := json.NewDecoder(rec.Body).Decode(&it); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if it.OnHand != 8 {
		t.Errorf("on_hand for item %d = %d, want %d", oatID, it.OnHand, 8)
	}
	if it.Available != 0 {
		t.Errorf("available for item %d = %d, want %d", oatID, it.Available, 0)
	}
	if got := statusOf(t, s, order1); got != "pending" {
		t.Errorf("reservation status = %q, want %q", got, "pending")
	}
	onHandRes, reservedRes := stockOf(t, s, oatID)
	if onHandRes != 8 {
		t.Errorf("db on_hand = %d, want 8", onHandRes)
	}
	if reservedRes != 8 {
		t.Errorf("db reserved = %d, want 8", reservedRes)
	}
}

func TestAdjustStockValidation(t *testing.T) {
	s := newTestServer(t)

	tests := []struct {
		name       string
		id         string
		body       string
		wantStatus int
		wantError  string
	}{
		{"malformed JSON", "1", `{"delta":`, 400, "invalid request body"},
		{"empty body", "1", `{}`, 400, "delta must not be zero"},
		{"zero delta", "1", `{"delta":0}`, 400, "delta must not be zero"},
		{"malformed id", "abc", `{"delta":1}`, 400, "id must be a number"},
		{"unknown item", "999999", `{"delta":1}`, 404, "item 999999 not found"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetDB(t, s)
			rec := adjustStock(t, s, tt.id, tt.body)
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

func TestGetPriceHistory(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)

	itemID := createItemWithStock(t, s, "OAT-MILK", 3)
	rec := patchItem(t, s, fmt.Sprint(itemID), `{"price_cents":250,"changed_by":"anna"}`)
	if rec.Code != 200 {
		t.Fatalf("got status %d, want %d", rec.Code, 200)
	}
	rec = patchItem(t, s, fmt.Sprint(itemID), `{"price_cents":300,"changed_by":"ben"}`)
	if rec.Code != 200 {
		t.Fatalf("got status %d, want %d", rec.Code, 200)
	}
	rec = getPriceHistory(t, s, fmt.Sprint(itemID))
	if rec.Code != 200 {
		t.Fatalf("got status %d, want %d", rec.Code, 200)
	}
	var res []priceChangeResponse
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(res) != 2 {
		t.Fatalf("got %d price changes, want 2", len(res))
	}
	want := []priceChange{
		{OldPriceCents: 250, NewPriceCents: 300, ChangedBy: "ben"},
		{OldPriceCents: 100, NewPriceCents: 250, ChangedBy: "anna"},
	}
	for i, w := range want {
		got := priceChange{OldPriceCents: res[i].OldPriceCents, NewPriceCents: res[i].NewPriceCents, ChangedBy: res[i].ChangedBy}
		if got != w {
			t.Errorf("row %d = %+v, want %+v", i, got, w)
		}
	}
}
