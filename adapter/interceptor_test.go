package adapter

import (
	"context"
	"errors"
	"io"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/anypb"
)

type ctxKey struct{}

type fakeRequest struct {
	value string
}

type fakeResponse struct {
	value string
}

func TestUnaryWithoutInterceptor(t *testing.T) {
	called := false
	got, err := Unary(t.Context(), nil, "/pkg.Service/Method", &fakeRequest{value: "in"}, nil,
		func(_ context.Context, in *fakeRequest) (*fakeResponse, error) {
			called = true
			return &fakeResponse{value: in.value + "-out"}, nil
		})
	if err != nil {
		t.Fatalf("Unary: %v", err)
	}
	if !called {
		t.Fatal("the local call was not invoked")
	}
	if got.value != "in-out" {
		t.Fatalf("Unary: got %q", got.value)
	}
}

func TestUnaryInterceptor(t *testing.T) {
	var (
		gotMethod string
		gotCC     *grpc.ClientConn
	)
	ic := func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		gotMethod, gotCC = method, cc
		return invoker(context.WithValue(ctx, ctxKey{}, "marked"), method, req, reply, cc, opts...)
	}
	got, err := Unary(t.Context(), ic, "/pkg.Service/Method", &fakeRequest{value: "in"}, nil,
		func(ctx context.Context, in *fakeRequest) (*fakeResponse, error) {
			mark, _ := ctx.Value(ctxKey{}).(string)
			return &fakeResponse{value: in.value + "-" + mark}, nil
		})
	if err != nil {
		t.Fatalf("Unary: %v", err)
	}
	if gotMethod != "/pkg.Service/Method" {
		t.Fatalf("interceptor saw method %q", gotMethod)
	}
	if gotCC != nil {
		t.Fatalf("interceptor saw ClientConn %v, want nil", gotCC)
	}
	if got.value != "in-marked" {
		t.Fatalf("Unary: got %q, want %q", got.value, "in-marked")
	}
}

func TestUnaryInterceptorError(t *testing.T) {
	want := errors.New("rejected by interceptor")
	ic := func(context.Context, string, any, any, *grpc.ClientConn, grpc.UnaryInvoker, ...grpc.CallOption) error {
		return want
	}
	_, err := Unary(t.Context(), ic, "/pkg.Service/Method", &fakeRequest{}, nil,
		func(context.Context, *fakeRequest) (*fakeResponse, error) {
			t.Error("the local call must not run when the interceptor fails")
			return nil, nil
		})
	if !errors.Is(err, want) {
		t.Fatalf("Unary: got %v, want %v", err, want)
	}
}

// TestUnaryCopiesTheResponse checks that the caller owns the message it
// receives, so that the server stays free to reuse the one it returned.
func TestUnaryCopiesTheResponse(t *testing.T) {
	tests := []struct {
		name string
		ic   grpc.UnaryClientInterceptor
	}{
		{name: "without interceptor"},
		{
			name: "with interceptor",
			ic: func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
				return invoker(ctx, method, req, reply, cc, opts...)
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			serverResponse := &anypb.Any{TypeUrl: "type", Value: []byte("original")}
			got, err := Unary(t.Context(), tc.ic, "/pkg.Service/Method", (*anypb.Any)(nil), nil,
				func(context.Context, *anypb.Any) (*anypb.Any, error) {
					return serverResponse, nil
				})
			if err != nil {
				t.Fatalf("Unary: %v", err)
			}
			if got == serverResponse {
				t.Fatal("Unary: the caller got the message of the server")
			}
			// The server reuses the message it returned; the caller must not
			// see the change.
			serverResponse.Value[0] = 'X'
			if want := "original"; string(got.GetValue()) != want {
				t.Fatalf("Unary: got %q, want %q", got.GetValue(), want)
			}
		})
	}
}

func TestStreamInterceptor(t *testing.T) {
	pair := NewStreamPair(t.Context())
	go func() {
		if err := send(t, pair.Server, "payload"); err != nil {
			t.Errorf("server send: %v", err)
		}
		pair.Server.Finish(nil)
	}()

	var (
		called    bool
		gotMethod string
		gotCC     *grpc.ClientConn
	)
	ic := func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
		called, gotMethod, gotCC = true, method, cc
		return streamer(ctx, desc, cc, method, opts...)
	}
	cs, err := Stream(t.Context(), ic, &grpc.StreamDesc{}, "/pkg.Service/Stream", nil,
		func(context.Context) (grpc.ClientStream, error) { return pair.Client, nil },
		func(cs grpc.ClientStream) grpc.ClientStream { return cs })
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if !called {
		t.Fatal("the stream interceptor was not called")
	}
	if gotMethod != "/pkg.Service/Stream" {
		t.Fatalf("interceptor saw method %q", gotMethod)
	}
	if gotCC != nil {
		t.Fatalf("interceptor saw ClientConn %v, want nil", gotCC)
	}
	m := new(fakeMessage)
	if err := cs.RecvMsg(m); err != nil {
		t.Fatalf("recv: %v", err)
	}
	if m.value != "payload" {
		t.Fatalf("recv: got %q, want %q", m.value, "payload")
	}
	if err := cs.RecvMsg(new(fakeMessage)); !errors.Is(err, io.EOF) {
		t.Fatalf("after payload: got %v, want io.EOF", err)
	}
}
