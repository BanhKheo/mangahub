package eventstream

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"google.golang.org/grpc"

	"mangahub/backend/auth"
	pb "mangahub/gen/mangahubpb"
	"mangahub/pkg/grpcclient"
)

// Subscribe keeps an event stream open until ctx is cancelled and calls
// handle for every event. When the stream breaks it reconnects with growing
// pauses and asks for the events it missed. name identifies the subscriber
// in the core's logs; tokens signs the service token the stream needs.
func Subscribe(ctx context.Context, events pb.EventServiceClient, name string, tokens *auth.TokenManager, log *slog.Logger, handle func(*pb.Event)) {
	var lastSeq int64
	backoff := time.Second
	for ctx.Err() == nil {
		start := time.Now()
		err := stream(ctx, events, name, tokens, lastSeq, func(e *pb.Event) {
			lastSeq = e.GetSeq()
			handle(e)
		})
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > 30*time.Second {
			backoff = time.Second
		}
		log.Warn("event stream lost, retrying", "error", err, "retry_in", backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 10*time.Second)
	}
}

// stream runs one subscription until it breaks.
func stream(ctx context.Context, events pb.EventServiceClient, name string, tokens *auth.TokenManager, after int64, handle func(*pb.Event)) error {
	token, err := tokens.Issue(0, name, auth.RoleService)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := events.Subscribe(grpcclient.WithToken(ctx, token), &pb.SubscribeRequest{Subscriber: name, AfterSeq: after},
		grpc.WaitForReady(true))
	if err != nil {
		return err
	}
	for {
		e, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return errors.New("core closed the stream")
		}
		if err != nil {
			return err
		}
		handle(e)
	}
}
