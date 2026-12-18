package main

import (
	"context"
	"errors"
	inventoryv1 "github.com/SimosTigkas/inventory-pricing-service/backend/gen/inventory/v1"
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
