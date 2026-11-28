package core

import (
	"log/slog"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "mangahub/gen/mangahubpb"
	"mangahub/internal/auth"
)

const (
	// backlogSize events are kept so a subscriber that reconnects can catch up.
	backlogSize = 256
	// subscriberBuffer events may wait for a subscriber before it is cut off.
	subscriberBuffer = 128
)

// Broker fans events out to the Subscribe streams. Every event gets the next
// sequence number; the last backlogSize events are kept for replay.
type Broker struct {
	mu      sync.Mutex
	seq     int64
	backlog []*pb.Event
	subs    map[chan *pb.Event]struct{}
	closed  bool
	log     *slog.Logger
}

func NewBroker(log *slog.Logger) *Broker {
	return &Broker{subs: map[chan *pb.Event]struct{}{}, log: log}
}

// Publish numbers e and hands it to every subscriber without blocking. A
// subscriber whose buffer is full is disconnected; it can resubscribe with
// its last seq and replay what it missed.
func (b *Broker) Publish(e *pb.Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	b.seq++
	e.Seq = b.seq
	b.backlog = append(b.backlog, e)
	if len(b.backlog) > backlogSize {
		b.backlog = b.backlog[len(b.backlog)-backlogSize:]
	}
	for ch := range b.subs {
		select {
		case ch <- e:
		default:
			b.log.Warn("event subscriber too slow, disconnecting it", "seq", e.Seq)
			delete(b.subs, ch)
			close(ch)
		}
	}
}

// Subscribe returns the buffered events after afterSeq and a channel for new
// ones. The channel is closed when the broker closes or the subscriber falls
// behind; cancel unsubscribes.
func (b *Broker) Subscribe(afterSeq int64) (backlog []*pb.Event, events <-chan *pb.Event, cancel func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	ch := make(chan *pb.Event, subscriberBuffer)
	if b.closed {
		close(ch)
		return nil, ch, func() {}
	}
	// A seq from before a restart of the core is larger than ours: ignore it.
	if afterSeq > 0 && afterSeq < b.seq {
		for _, e := range b.backlog {
			if e.Seq > afterSeq {
				backlog = append(backlog, e)
			}
		}
	}
	b.subs[ch] = struct{}{}
	return backlog, ch, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if _, ok := b.subs[ch]; ok {
			delete(b.subs, ch)
			close(ch)
		}
	}
}

// Close ends every subscription; later Publish calls are ignored.
func (b *Broker) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	for ch := range b.subs {
		delete(b.subs, ch)
		close(ch)
	}
}

// Subscribers returns how many streams are open.
func (b *Broker) Subscribers() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.subs)
}

type eventServer struct {
	pb.UnimplementedEventServiceServer
	*Service
}

// Subscribe streams events to an internal server (server-side streaming).
func (s *eventServer) Subscribe(req *pb.SubscribeRequest, stream grpc.ServerStreamingServer[pb.Event]) error {
	if _, err := requireRole(stream.Context(), auth.RoleService, auth.RoleAdmin); err != nil {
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
