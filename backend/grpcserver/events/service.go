package events

import (
	"log/slog"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"mangahub/backend/auth"
	"mangahub/backend/grpcserver/internal/rpc"
	pb "mangahub/gen/mangahubpb"
)

type Service struct {
	pb.UnimplementedEventServiceServer
	broker *Broker
	log    *slog.Logger
}

func New(broker *Broker, log *slog.Logger) *Service {
	return &Service{broker: broker, log: log}
}

// Subscribe streams events to an internal server (server-side streaming).
func (s *Service) Subscribe(req *pb.SubscribeRequest, stream grpc.ServerStreamingServer[pb.Event]) error {
	if _, err := rpc.RequireRole(stream.Context(), auth.RoleService, auth.RoleAdmin); err != nil {
		return err
	}
	backlog, events, cancel := s.broker.Subscribe(req.GetAfterSeq())
	defer cancel()
	log := s.log.With("subscriber", req.GetSubscriber())
	log.Info("event subscriber connected", "after_seq", req.GetAfterSeq(), "replayed", len(backlog))
	defer log.Info("event subscriber disconnected")

	for _, e := range backlog {
		if err := stream.Send(e); err != nil {
			return err
		}
	}
	for {
		select {
		case <-stream.Context().Done():
			return nil
		case e, ok := <-events:
			if !ok {
				return status.Error(codes.Unavailable, "event stream closed, resubscribe")
			}
			if err := stream.Send(e); err != nil {
				return err
			}
		}
	}
}
