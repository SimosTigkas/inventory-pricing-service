package main

import (
	"context"
	"fmt"
	"net"
	"sync"
	"testing"

	inventoryv1 "github.com/SimosTigkas/inventory-pricing-service/backend/gen/inventory/v1"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

func newGRPCClient(t *testing.T, s *server) inventoryv1.InventoryServiceClient {
	t.Helper()

	lis := bufconn.Listen(1024 * 1024)
	gs := grpc.NewServer()
	inventoryv1.RegisterInventoryServiceServer(gs, &grpcServer{s: s})
	go gs.Serve(lis)
	t.Cleanup(gs.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("create grpc client: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return inventoryv1.NewInventoryServiceClient(conn)
}

func wantStatus(t *testing.T, err error, wantCode codes.Code, wantMsg string) {
	t.Helper()

	st := status.Convert(err)
	if st.Code() != wantCode {
		t.Fatalf("code = %v, want %v (message %q)", st.Code(), wantCode, st.Message())
	}
	if st.Message() != wantMsg {
		t.Errorf("message = %q, want %q", st.Message(), wantMsg)
	}
}

func reservationCount(t *testing.T, s *server) int {
	t.Helper()

	var n int
	if err := s.pool.QueryRow(t.Context(), "SELECT count(*) FROM reservations").Scan(&n); err != nil {
		t.Fatalf("count reservations: %v", err)
	}
	return n
}

func grpcFinish(t *testing.T, client inventoryv1.InventoryServiceClient, action, orderID string) error {
	t.Helper()

	var err error
	switch action {
	case "confirm":
		_, err = client.Confirm(t.Context(), &inventoryv1.ConfirmRequest{OrderId: orderID})
	case "release":
		_, err = client.Release(t.Context(), &inventoryv1.ReleaseRequest{OrderId: orderID})
	default:
		t.Fatalf("unknown action %q", action)
	}
	return err
}

func TestGRPCReserveSuccess(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)
	client := newGRPCClient(t, s)

	breadID := createItemWithStock(t, s, "BREAD-1", 5)
	oatID := createItemWithStock(t, s, "OAT-1", 5)
	resp, err := client.Reserve(t.Context(), &inventoryv1.ReserveRequest{
		OrderId: "ord-1",
		Lines: []*inventoryv1.ReserveLine{
			{ItemId: oatID, Quantity: 1},
			{ItemId: breadID, Quantity: 2},
		},
	})
	wantStatus(t, err, codes.OK, "")
	if resp.GetReservationId() == 0 {
		t.Fatalf("reservation_id = 0, want a real id")
	}
	if got := statusOf(t, s, resp.GetReservationId()); got != "pending" {
		t.Errorf("db status = %q, want %q", got, "pending")
	}
	onHand1, reserved1 := stockOf(t, s, oatID)
	if onHand1 != 5 || reserved1 != 1 {
		t.Errorf("item %d: on_hand = %d, reserved = %d, want 5 and 1", oatID, onHand1, reserved1)
	}
	onHand2, reserved2 := stockOf(t, s, breadID)
	if onHand2 != 5 || reserved2 != 2 {
		t.Errorf("item %d: on_hand = %d, reserved = %d, want 5 and 2", breadID, onHand2, reserved2)
	}
}

func TestGRPCReserveValidation(t *testing.T) {
	s := newTestServer(t)
	client := newGRPCClient(t, s)

	tests := []struct {
		name    string
		orderID string
		lines   []*inventoryv1.ReserveLine
		wantMsg string
	}{
		{"empty order_id", "", []*inventoryv1.ReserveLine{{ItemId: 1, Quantity: 1}}, "order_id is required"},
		{"no lines", "ord-1", nil, "items are required"},
		{"quantity zero", "ord-1", []*inventoryv1.ReserveLine{{ItemId: 1, Quantity: 0}}, "quantity for item 1 must be positive"},
		{"repeated item", "ord-1", []*inventoryv1.ReserveLine{{ItemId: 1, Quantity: 1}, {ItemId: 1, Quantity: 2}}, "item 1 appears more than once"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetDB(t, s)
			oatID := createItemWithStock(t, s, "OAT-1", 5)

			_, err := client.Reserve(t.Context(), &inventoryv1.ReserveRequest{OrderId: tt.orderID, Lines: tt.lines})
			wantStatus(t, err, codes.InvalidArgument, tt.wantMsg)
			onHand, reserved := stockOf(t, s, oatID)
			if onHand != 5 || reserved != 0 {
				t.Errorf("on_hand = %d, reserved = %d, want 5 and 0", onHand, reserved)
			}
			if n := reservationCount(t, s); n != 0 {
				t.Errorf("got %d reservations, want 0", n)
			}
		})
	}
}

func TestGRPCReserveNotFound(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)
	client := newGRPCClient(t, s)

	breadID := createItemWithStock(t, s, "BREAD-1", 5)
	_, err := client.Reserve(t.Context(), &inventoryv1.ReserveRequest{
		OrderId: "ord-1",
		Lines: []*inventoryv1.ReserveLine{
			{ItemId: breadID, Quantity: 1},
			{ItemId: 999999, Quantity: 2},
		},
	})
	wantStatus(t, err, codes.NotFound, "item 999999 not found")
	onHand, reserved := stockOf(t, s, breadID)
	if onHand != 5 || reserved != 0 {
		t.Errorf("on_hand = %d, reserved = %d, want 5 and 0", onHand, reserved)
	}
	if n := reservationCount(t, s); n != 0 {
		t.Errorf("got %d reservations, want 0", n)
	}
}

func TestGRPCReserveNotEnoughStock(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)
	client := newGRPCClient(t, s)

	itemA := createItemWithStock(t, s, "BREAD-1", 5)
	itemB := createItemWithStock(t, s, "OAT-1", 1)
	_, err := client.Reserve(t.Context(), &inventoryv1.ReserveRequest{
		OrderId: "ord-1",
		Lines: []*inventoryv1.ReserveLine{
			{ItemId: itemB, Quantity: 3},
			{ItemId: itemA, Quantity: 2},
		},
	})
	wantStatus(t, err, codes.FailedPrecondition, fmt.Sprintf("not enough stock for item %d", itemB))
	onHand1, reserved1 := stockOf(t, s, itemA)
	if onHand1 != 5 || reserved1 != 0 {
		t.Errorf("item %d: on_hand = %d, reserved = %d, want 5 and 0", itemA, onHand1, reserved1)
	}
	onHand2, reserved2 := stockOf(t, s, itemB)
	if onHand2 != 1 || reserved2 != 0 {
		t.Errorf("item %d: on_hand = %d, reserved = %d, want 1 and 0", itemB, onHand2, reserved2)
	}
	if n := reservationCount(t, s); n != 0 {
		t.Errorf("got %d reservations, want 0", n)
	}
}

func TestGRPCReserveDuplicateOrder(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)
	client := newGRPCClient(t, s)

	breadID := createItemWithStock(t, s, "BREAD-1", 5)
	req := &inventoryv1.ReserveRequest{
		OrderId: "ord-1",
		Lines:   []*inventoryv1.ReserveLine{{ItemId: breadID, Quantity: 2}},
	}
	_, err := client.Reserve(t.Context(), req)
	wantStatus(t, err, codes.OK, "")
	_, err = client.Reserve(t.Context(), req)
	wantStatus(t, err, codes.AlreadyExists, "reservation request already exists")
	onHand, reserved := stockOf(t, s, breadID)
	if onHand != 5 || reserved != 2 {
		t.Errorf("on_hand = %d, reserved = %d, want 5 and 2", onHand, reserved)
	}
	if n := reservationCount(t, s); n != 1 {
		t.Errorf("got %d reservations, want 1", n)
	}
}

func TestGRPCReserveRace(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)
	client := newGRPCClient(t, s)

	oatID := createItemWithStock(t, s, "OAT-1", 1)
	var wg sync.WaitGroup
	got := make([]codes.Code, 10)
	var countOK, countFailed int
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
			_, err := client.Reserve(t.Context(), &inventoryv1.ReserveRequest{
				OrderId: fmt.Sprintf("ord-%d", i),
				Lines:   []*inventoryv1.ReserveLine{{ItemId: oatID, Quantity: 1}},
			})
			got[i] = status.Code(err)
		})
	}
	close(start)
	wg.Wait()
	for i := 0; i < 10; i++ {
		switch got[i] {
		case codes.OK:
			countOK++
		case codes.FailedPrecondition:
			countFailed++
		default:
			t.Errorf("got code %v, want OK or FailedPrecondition", got[i])
		}
	}
	if countOK != 1 || countFailed != 9 {
		t.Fatalf("got %d OK and %d FailedPrecondition, codes = %v", countOK, countFailed, got)
	}
	onHand, reserved := stockOf(t, s, oatID)
	if onHand != 1 || reserved != 1 {
		t.Errorf("on_hand = %d, reserved = %d, want 1 and 1", onHand, reserved)
	}
	if n := reservationCount(t, s); n != 1 {
		t.Errorf("got %d reservations, want 1", n)
	}
}

func TestGRPCConfirm(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)
	client := newGRPCClient(t, s)

	oatID := createItemWithStock(t, s, "OAT-1", 5)
	id := createReservation(t, s, "ord-1", oatID, 2)
	_, err := client.Confirm(t.Context(), &inventoryv1.ConfirmRequest{OrderId: "ord-1"})
	wantStatus(t, err, codes.OK, "")
	onHand, reserved := stockOf(t, s, oatID)
	if onHand != 3 || reserved != 0 {
		t.Errorf("on_hand = %d, reserved = %d, want 3 and 0", onHand, reserved)
	}
	if got := statusOf(t, s, id); got != "confirmed" {
		t.Errorf("db status = %q, want %q", got, "confirmed")
	}
}

func TestGRPCRelease(t *testing.T) {
	s := newTestServer(t)
	resetDB(t, s)
	client := newGRPCClient(t, s)

	oatID := createItemWithStock(t, s, "OAT-1", 5)
	id := createReservation(t, s, "ord-1", oatID, 2)
	_, err := client.Release(t.Context(), &inventoryv1.ReleaseRequest{OrderId: "ord-1"})
	wantStatus(t, err, codes.OK, "")
	onHand, reserved := stockOf(t, s, oatID)
	if onHand != 5 || reserved != 0 {
		t.Errorf("on_hand = %d, reserved = %d, want 5 and 0", onHand, reserved)
	}
	if got := statusOf(t, s, id); got != "released" {
		t.Errorf("db status = %q, want %q", got, "released")
	}
}

func TestGRPCFinishErrors(t *testing.T) {
	s := newTestServer(t)
	client := newGRPCClient(t, s)

	for _, action := range []string{"confirm", "release"} {
		t.Run(action+" unknown order", func(t *testing.T) {
			resetDB(t, s)

			err := grpcFinish(t, client, action, "ord-404")
			wantStatus(t, err, codes.NotFound, "reservation for order ord-404 not found")
		})
	}

	tests := []struct {
		first, second string
		wantDBStatus  string
		wantOnHand    int
		wantCode      codes.Code
	}{
		{"confirm", "confirm", "confirmed", 3, codes.OK},
		{"confirm", "release", "confirmed", 3, codes.FailedPrecondition},
		{"release", "confirm", "released", 5, codes.FailedPrecondition},
		{"release", "release", "released", 5, codes.OK},
	}
	for _, tt := range tests {
		t.Run(tt.second+" after "+tt.first, func(t *testing.T) {
			resetDB(t, s)

			oatID := createItemWithStock(t, s, "OAT-1", 5)
			id := createReservation(t, s, "ord-1", oatID, 2)
			wantStatus(t, grpcFinish(t, client, tt.first, "ord-1"), codes.OK, "")
			err := grpcFinish(t, client, tt.second, "ord-1")
			msg := ""
			if tt.wantCode != codes.OK {
				msg = fmt.Sprintf("reservation %d is already %s", id, tt.wantDBStatus)
			}
			wantStatus(t, err, tt.wantCode, msg)
			onHand, reserved := stockOf(t, s, oatID)
			if onHand != tt.wantOnHand || reserved != 0 {
				t.Errorf("on_hand = %d, reserved = %d, want %d and 0", onHand, reserved, tt.wantOnHand)
			}
			if got := statusOf(t, s, id); got != tt.wantDBStatus {
				t.Errorf("db status = %q, want %q", got, tt.wantDBStatus)
			}
		})
	}
}
