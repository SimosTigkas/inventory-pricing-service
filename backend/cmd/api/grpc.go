package main

import (
	"context"
	"errors"
	"fmt"
	inventoryv1 "github.com/SimosTigkas/inventory-pricing-service/backend/gen/inventory/v1"
	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"log"
)

func reservationStatus(err error) error {
	var rerr *reservationError
	if !errors.As(err, &rerr) {
		log.Printf("error: %v", err)
		return status.Error(codes.Internal, "internal server error")
	}
	code := codes.Internal
	switch rerr.kind {
	case kindInvalid:
		code = codes.InvalidArgument
	case kindNotFound:
		code = codes.NotFound
	case kindNotEnoughStock:
		code = codes.FailedPrecondition
	case kindAlreadyExists:
		code = codes.AlreadyExists
	case kindWrongState:
		code = codes.FailedPrecondition
	}
	return status.Error(code, rerr.msg)
}

type grpcServer struct {
	inventoryv1.UnimplementedInventoryServiceServer
	s *server
}

func (g *grpcServer) Reserve(ctx context.Context, req *inventoryv1.ReserveRequest) (*inventoryv1.ReserveResponse, error) {
	lines := make([]reservationLineRequest, 0, len(req.GetLines()))
	for _, l := range req.GetLines() {
		lines = append(lines, reservationLineRequest{ItemID: l.GetItemId(), Quantity: int(l.GetQuantity())})
	}
	res, err := g.s.reserve(ctx, req.GetOrderId(), lines)
	if err != nil {
		return nil, reservationStatus(err)
	}
	return &inventoryv1.ReserveResponse{ReservationId: res.ID}, nil
}

func (g *grpcServer) reservationIDForOrder(ctx context.Context, orderID string) (int64, error) {
	var id int64
	err := g.s.pool.QueryRow(ctx, `SELECT id FROM reservations WHERE order_id = $1`, orderID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, newReservationError(kindNotFound, "reservation for order %s not found", orderID)
	}
	if err != nil {
		return 0, fmt.Errorf("reservation id for order %s: %w", orderID, err)
	}
	return id, nil
}

func (g *grpcServer) Confirm(ctx context.Context, req *inventoryv1.ConfirmRequest) (*inventoryv1.ConfirmResponse, error) {
	id, err := g.reservationIDForOrder(ctx, req.GetOrderId())
	if err != nil {
		return nil, reservationStatus(err)
	}
	_, err = g.s.finishReservation(ctx, id, "confirmed", confirmStockSQL)
	if err != nil {
		return nil, reservationStatus(err)
	}
	return &inventoryv1.ConfirmResponse{}, nil
}

func (g *grpcServer) Release(ctx context.Context, req *inventoryv1.ReleaseRequest) (*inventoryv1.ReleaseResponse, error) {
	id, err := g.reservationIDForOrder(ctx, req.GetOrderId())
	if err != nil {
		return nil, reservationStatus(err)
	}
	_, err = g.s.finishReservation(ctx, id, "released", releaseStockSQL)
	if err != nil {
		return nil, reservationStatus(err)
	}
	return &inventoryv1.ReleaseResponse{}, nil
}
