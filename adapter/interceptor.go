package adapter

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Unary calls call, which performs a local (in-process) unary RPC, through the
// client interceptor ic when ic is non-nil.
//
// The local path does not own a grpc.ClientConn, so interceptors see a nil
// *grpc.ClientConn.
func Unary[Req, Res any](ctx context.Context, ic grpc.UnaryClientInterceptor, fullMethod string, in *Req, opts []grpc.CallOption, call func(ctx context.Context, in *Req) (*Res, error)) (*Res, error) {
	if ic == nil {
		return call(ctx, in)
	}
	out := new(Res)
	invoker := func(ctx context.Context, _ string, req, reply any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
		reqTyped, ok := req.(*Req)
		if !ok {
			return status.Errorf(codes.Internal, "grpc-go-adapter: unexpected request type %T for %s", req, fullMethod)
		}
		replyTyped, ok := reply.(*Res)
		if !ok {
			return status.Errorf(codes.Internal, "grpc-go-adapter: unexpected response type %T for %s", reply, fullMethod)
		}
		res, err := call(ctx, reqTyped)
		if err != nil {
			return err
		}
		if res != nil {
			*replyTyped = *res
		}
		return nil
	}
	if err := ic(ctx, fullMethod, in, out, nil, invoker, opts...); err != nil {
		return nil, err
	}
	return out, nil
}

// Stream creates the local client stream returned to the caller, running it
// through the stream interceptor ic when ic is non-nil.
//
// newLocal builds the in-process bridge and wrap converts the resulting
// grpc.ClientStream into the typed client stream returned by the adapter. The
// local path does not own a grpc.ClientConn, so interceptors see a nil
// *grpc.ClientConn.
func Stream[T any](ctx context.Context, ic grpc.StreamClientInterceptor, desc *grpc.StreamDesc, fullMethod string, opts []grpc.CallOption, newLocal func(ctx context.Context) (grpc.ClientStream, error), wrap func(cs grpc.ClientStream) T) (T, error) {
	var zero T
	streamer := func(ctx context.Context, _ *grpc.StreamDesc, _ *grpc.ClientConn, _ string, _ ...grpc.CallOption) (grpc.ClientStream, error) {
		return newLocal(ctx)
	}
	if ic == nil {
		cs, err := streamer(ctx, desc, nil, fullMethod, opts...)
		if err != nil {
			return zero, err
		}
		return wrap(cs), nil
	}
	cs, err := ic(ctx, desc, nil, fullMethod, streamer, opts...)
	if err != nil {
		return zero, err
	}
	return wrap(cs), nil
}
