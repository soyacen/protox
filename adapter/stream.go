package adapter

import (
	"context"
	"io"
	"reflect"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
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
	state := &streamState{}
	requests := make(chan any, streamBufferSize)
	requestsClosed := make(chan struct{})
	responses := make(chan any, streamBufferSize)
	done := make(chan struct{})
	return &StreamPair{
		Client: &ClientStream{
			ctx:            ctx,
			state:          state,
			requests:       requests,
			requestsClosed: requestsClosed,
			responses:      responses,
			done:           done,
		},
		Server: &ServerStream{
			ctx:            serverCtx,
			cancel:         cancel,
			state:          state,
			requests:       requests,
			requestsClosed: requestsClosed,
			responses:      responses,
			done:           done,
		},
	}
}

// streamState carries the pieces shared by the two ends of a bridge.
type streamState struct {
	mu      sync.Mutex
	header  metadata.MD
	trailer metadata.MD
	termErr error
}

func (s *streamState) mergeHeader(md metadata.MD) {
	if len(md) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.header = metadata.Join(s.header, md)
}

func (s *streamState) mergeTrailer(md metadata.MD) {
	if len(md) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trailer = metadata.Join(s.trailer, md)
}

func (s *streamState) headerCopy() metadata.MD {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.header.Copy()
}

func (s *streamState) trailerCopy() metadata.MD {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.trailer.Copy()
}

func (s *streamState) setTermError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.termErr = err
}

// terminalError reports how the local handler ended: the handler error when
// there is one, io.EOF otherwise (mirroring gRPC's OK status).
func (s *streamState) terminalError() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.termErr != nil {
		return s.termErr
	}
	return io.EOF
}

// ClientStream is the client end of a bridge. The methods added by generated
// code (Recv, Send, CloseAndRecv) are thin wrappers around SendMsg/RecvMsg.
type ClientStream struct {
	ctx   context.Context
	state *streamState

	requests       chan any
	requestsClosed chan struct{}
	closeOnce      sync.Once

	responses chan any
	done      chan struct{}
}

var _ grpc.ClientStream = (*ClientStream)(nil)

// Header returns the metadata the server set with SetHeader or SendHeader.
//
// Unlike a real gRPC stream this never blocks: it returns whatever has been set
// so far, so a caller that needs the final header must receive a message (or
// io.EOF) first.
func (c *ClientStream) Header() (metadata.MD, error) {
	return c.state.headerCopy(), nil
}

// Trailer returns the metadata the server set with SetTrailer.
func (c *ClientStream) Trailer() metadata.MD {
	return c.state.trailerCopy()
}

// CloseSend closes the request direction; the server observes io.EOF from its
// next receive. Repeated calls are no-ops.
func (c *ClientStream) CloseSend() error {
	c.closeOnce.Do(func() { close(c.requestsClosed) })
	return nil
}

// Context returns the context the client stream was created with.
func (c *ClientStream) Context() context.Context {
	return c.ctx
}

// SendMsg hands m to the server end of the bridge.
func (c *ClientStream) SendMsg(m any) error {
	select {
	case <-c.requestsClosed:
		return io.EOF
	case <-c.done:
		// The local handler already returned; the RPC status can be
		// discovered with RecvMsg.
		return io.EOF
	default:
	}
	select {
	case <-c.ctx.Done():
		return contextError(c.ctx)
	case <-c.done:
		return io.EOF
	case c.requests <- m:
		return nil
	}
}

// RecvMsg receives the next response message into m. It returns io.EOF when
// the local handler completed successfully and the handler error otherwise.
func (c *ClientStream) RecvMsg(m any) error {
	// Prefer a message that is already waiting over a terminal signal.
	select {
	case v := <-c.responses:
		return copyMessage(m, v)
	default:
	}
	select {
	case v := <-c.responses:
		return copyMessage(m, v)
	case <-c.done:
		select {
		case v := <-c.responses:
			return copyMessage(m, v)
		default:
		}
		return c.state.terminalError()
	case <-c.ctx.Done():
		return contextError(c.ctx)
	}
}

// ServerStream is the server end of a bridge, passed to the local server
// implementation in place of the gRPC transport stream.
type ServerStream struct {
	ctx    context.Context
	cancel context.CancelFunc
	state  *streamState

	requests       chan any
	requestsClosed chan struct{}

	responses chan any
	done      chan struct{}

	finishOnce sync.Once
}

var _ grpc.ServerStream = (*ServerStream)(nil)

// SetHeader merges md into the stream header metadata.
func (s *ServerStream) SetHeader(md metadata.MD) error {
	s.state.mergeHeader(md)
	return nil
}

// SendHeader merges md into the stream header metadata.
func (s *ServerStream) SendHeader(md metadata.MD) error {
	s.state.mergeHeader(md)
	return nil
}

// SetTrailer merges md into the stream trailer metadata.
func (s *ServerStream) SetTrailer(md metadata.MD) {
	s.state.mergeTrailer(md)
}

// Context returns the stream context; it is cancelled once the handler returns.
func (s *ServerStream) Context() context.Context {
	return s.ctx
}

// SendMsg hands m to the client end of the bridge.
func (s *ServerStream) SendMsg(m any) error {
	select {
	case <-s.done:
		return io.EOF
	default:
	}
	select {
	case <-s.ctx.Done():
		return contextError(s.ctx)
	case <-s.done:
		return io.EOF
	case s.responses <- m:
		return nil
	}
}

// RecvMsg receives the next request message into m. It returns io.EOF once the
// client called CloseSend.
func (s *ServerStream) RecvMsg(m any) error {
	// Prefer a request that is already waiting over the end of the request
	// direction.
	select {
	case v := <-s.requests:
		return copyMessage(m, v)
	default:
	}
	select {
	case v := <-s.requests:
		return copyMessage(m, v)
	case <-s.requestsClosed:
		select {
		case v := <-s.requests:
			return copyMessage(m, v)
		default:
		}
		return io.EOF
	case <-s.ctx.Done():
		return contextError(s.ctx)
	}
}

// Finish records the error returned by the local handler and terminates the
// stream. Generated code calls it once the handler returns; it never blocks and
// repeated calls are no-ops.
func (s *ServerStream) Finish(err error) {
	s.finishOnce.Do(func() {
		s.state.setTermError(err)
		s.cancel()
		close(s.done)
	})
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

// copyMessage copies src into dst, mimicking a gRPC codec unmarshalling a
// received message into the caller's message.
func copyMessage(dst, src any) error {
	if dstMsg, ok := dst.(proto.Message); ok {
		srcMsg, ok := src.(proto.Message)
		if !ok || reflect.TypeOf(dst) != reflect.TypeOf(src) {
			return status.Errorf(codes.Internal, "grpc-go-adapter: cannot copy %T into %T", src, dst)
		}
		proto.Reset(dstMsg)
		proto.Merge(dstMsg, srcMsg)
		return nil
	}
	dstVal, srcVal := reflect.ValueOf(dst), reflect.ValueOf(src)
	if !dstVal.IsValid() || !srcVal.IsValid() || dstVal.Kind() != reflect.Pointer || dstVal.Type() != srcVal.Type() {
		return status.Errorf(codes.Internal, "grpc-go-adapter: cannot copy %T into %T", src, dst)
	}
	dstVal.Elem().Set(srcVal.Elem())
	return nil
}
