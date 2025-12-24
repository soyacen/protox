package adapter

import (
	"context"
	"io"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// ServerStream is the server end of a bridge, passed to the local server
// implementation in place of the gRPC transport stream.
type ServerStream struct {
	ctx    context.Context
	cancel context.CancelFunc
	*bridge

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
