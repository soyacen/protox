package adapter

import (
	"context"
	"io"
	"sync"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// streamBufferSize is how many messages each direction of a bridge may hold
// before the sender blocks.
//
// A real gRPC stream lets a sender run ahead of the receiver until the
// transport flow-control window is exhausted, so a client may send every
// request before it starts reading the responses. Buffering a bounded number of
// messages gives local streams the same freedom while keeping memory bounded;
// once the buffer is full the sender blocks, exactly like gRPC does when the
// flow-control window runs out.
const streamBufferSize = 64

// StreamPair is a connected client/server stream pair carrying messages over
// in-memory channels instead of a gRPC transport.
type StreamPair struct {
	// Client is the stream handed back to the generated client adapter; it
	// implements grpc.ClientStream.
	Client *ClientStream
	// Server is the stream passed to the local server implementation; it
	// implements grpc.ServerStream.
	Server *ServerStream
}

// NewStreamPair creates a connected pair bound to ctx.
//
// The server side sees a context derived from ctx; it is cancelled once
// Finish is called or ctx is cancelled. Cancelling ctx unblocks every pending
// send and receive on both sides.
func NewStreamPair(ctx context.Context) *StreamPair {
	serverCtx, cancel := context.WithCancel(ctx)
	shared := &bridge{
		state:          &streamState{},
		requests:       make(chan any, streamBufferSize),
		requestsClosed: make(chan struct{}),
		responses:      make(chan any, streamBufferSize),
		done:           make(chan struct{}),
	}
	return &StreamPair{
		Client: &ClientStream{ctx: ctx, bridge: shared},
		Server: &ServerStream{ctx: serverCtx, cancel: cancel, bridge: shared},
	}
}

// bridge carries the pieces shared by the two ends of a stream. Both ends
// work on the same channels, so they cannot drift apart.
type bridge struct {
	state *streamState

	requests       chan any
	requestsClosed chan struct{}

	responses chan any
	done      chan struct{}
}

// streamState carries the metadata and the terminal error of a stream.
type streamState struct {
	mu      sync.RWMutex
	header  metadata.MD
	trailer metadata.MD
	termErr error
}

// mergeHeader adds md to the header metadata.
func (s *streamState) mergeHeader(md metadata.MD) {
	if len(md) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.header = metadata.Join(s.header, md)
}

// mergeTrailer adds md to the trailer metadata.
func (s *streamState) mergeTrailer(md metadata.MD) {
	if len(md) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trailer = metadata.Join(s.trailer, md)
}

// headerCopy returns a copy of the header metadata.
func (s *streamState) headerCopy() metadata.MD {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.header.Copy()
}

// trailerCopy returns a copy of the trailer metadata.
func (s *streamState) trailerCopy() metadata.MD {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.trailer.Copy()
}

// setTermError records the error the local handler ended with.
func (s *streamState) setTermError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.termErr = err
}

// terminalError reports how the local handler ended: the handler error when
// there is one, io.EOF otherwise (mirroring gRPC's OK status).
func (s *streamState) terminalError() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.termErr != nil {
		return s.termErr
	}
	return io.EOF
}

// contextError maps a context failure onto the status code a real gRPC client
// would report.
func contextError(ctx context.Context) error {
	switch ctx.Err() {
	case context.DeadlineExceeded:
		return status.Error(codes.DeadlineExceeded, "grpc-go-adapter: context deadline exceeded")
	case context.Canceled:
		return status.Error(codes.Canceled, "grpc-go-adapter: context canceled")
	default:
		return status.Error(codes.Canceled, "grpc-go-adapter: stream is done")
	}
}
