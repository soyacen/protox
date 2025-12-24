package adapter

import (
	"context"
	"io"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// ClientStream is the client end of a bridge. The methods added by generated
// code (Recv, Send, CloseAndRecv) are thin wrappers around SendMsg/RecvMsg.
type ClientStream struct {
	ctx context.Context
	*bridge

	closeOnce sync.Once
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
