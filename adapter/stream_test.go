package adapter

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// fakeMessage stands in for a generated request/response message.
type fakeMessage struct {
	value string
}

type otherMessage struct {
	value string
}

func recv(t *testing.T, cs *ClientStream) (fakeMessage, error) {
	t.Helper()
	m := new(fakeMessage)
	err := cs.RecvMsg(m)
	return *m, err
}

func send(t *testing.T, ss *ServerStream, value string) error {
	t.Helper()
	return ss.SendMsg(&fakeMessage{value: value})
}

func TestServerStreaming(t *testing.T) {
	pair := NewStreamPair(t.Context())
	go func() {
		for i := range 3 {
			if err := send(t, pair.Server, fmt.Sprintf("m%d", i)); err != nil {
				t.Errorf("server send: %v", err)
				return
			}
		}
		pair.Server.Finish(nil)
	}()

	for i := range 3 {
		got, err := recv(t, pair.Client)
		if err != nil {
			t.Fatalf("recv %d: %v", i, err)
		}
		if want := fmt.Sprintf("m%d", i); got.value != want {
			t.Fatalf("recv %d: got %q, want %q", i, got.value, want)
		}
	}
	if _, err := recv(t, pair.Client); !errors.Is(err, io.EOF) {
		t.Fatalf("after last message: got %v, want io.EOF", err)
	}
}

func TestClientStreaming(t *testing.T) {
	pair := NewStreamPair(t.Context())
	go func() {
		var got []string
		for {
			m := new(fakeMessage)
			err := pair.Server.RecvMsg(m)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Errorf("server recv: %v", err)
				return
			}
			got = append(got, m.value)
		}
		if err := send(t, pair.Server, strings.Join(got, ",")); err != nil {
			t.Errorf("server send: %v", err)
		}
		pair.Server.Finish(nil)
	}()

	for i := range 3 {
		if err := pair.Client.SendMsg(&fakeMessage{value: fmt.Sprintf("m%d", i)}); err != nil {
			t.Fatalf("send %d: %v", i, err)
		}
	}
	if err := pair.Client.CloseSend(); err != nil {
		t.Fatalf("CloseSend: %v", err)
	}
	got, err := recv(t, pair.Client)
	if err != nil {
		t.Fatalf("recv response: %v", err)
	}
	if want := "m0,m1,m2"; got.value != want {
		t.Fatalf("response: got %q, want %q", got.value, want)
	}
	if _, err := recv(t, pair.Client); !errors.Is(err, io.EOF) {
		t.Fatalf("after response: got %v, want io.EOF", err)
	}
	// CloseSend is idempotent.
	if err := pair.Client.CloseSend(); err != nil {
		t.Fatalf("second CloseSend: %v", err)
	}
}

func TestBidiStreaming(t *testing.T) {
	pair := NewStreamPair(t.Context())
	go func() {
		for {
			m := new(fakeMessage)
			err := pair.Server.RecvMsg(m)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Errorf("server recv: %v", err)
				return
			}
			if err := send(t, pair.Server, "echo:"+m.value); err != nil {
				t.Errorf("server send: %v", err)
				return
			}
		}
		pair.Server.Finish(nil)
	}()

	for i := range 3 {
		if err := pair.Client.SendMsg(&fakeMessage{value: fmt.Sprintf("m%d", i)}); err != nil {
			t.Fatalf("send %d: %v", i, err)
		}
		got, err := recv(t, pair.Client)
		if err != nil {
			t.Fatalf("recv %d: %v", i, err)
		}
		if want := fmt.Sprintf("echo:m%d", i); got.value != want {
			t.Fatalf("recv %d: got %q, want %q", i, got.value, want)
		}
	}
	if err := pair.Client.CloseSend(); err != nil {
		t.Fatalf("CloseSend: %v", err)
	}
	if _, err := recv(t, pair.Client); !errors.Is(err, io.EOF) {
		t.Fatalf("after CloseSend: got %v, want io.EOF", err)
	}
}

func TestServerErrorIsReportedToClient(t *testing.T) {
	pair := NewStreamPair(t.Context())
	want := status.Error(codes.Internal, "boom")
	go func() {
		if err := send(t, pair.Server, "first"); err != nil {
			t.Errorf("server send: %v", err)
		}
		pair.Server.Finish(want)
	}()

	got, err := recv(t, pair.Client)
	if err != nil {
		t.Fatalf("recv: %v", err)
	}
	if got.value != "first" {
		t.Fatalf("recv: got %q, want %q", got.value, "first")
	}
	if _, err := recv(t, pair.Client); status.Code(err) != codes.Internal {
		t.Fatalf("after handler error: got %v, want Internal", err)
	}
}

func TestSendAfterHandlerReturned(t *testing.T) {
	pair := NewStreamPair(t.Context())
	pair.Server.Finish(nil)
	if err := pair.Client.SendMsg(&fakeMessage{value: "late"}); !errors.Is(err, io.EOF) {
		t.Fatalf("SendMsg after Finish: got %v, want io.EOF", err)
	}
}

func TestCloseSendUnblocksServerRecv(t *testing.T) {
	pair := NewStreamPair(t.Context())
	errCh := make(chan error, 1)
	go func() { errCh <- pair.Server.RecvMsg(new(fakeMessage)) }()

	if err := pair.Client.CloseSend(); err != nil {
		t.Fatalf("CloseSend: %v", err)
	}
	if err := <-errCh; !errors.Is(err, io.EOF) {
		t.Fatalf("server recv after CloseSend: got %v, want io.EOF", err)
	}
}

func TestServerSendBlocksUntilContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	pair := NewStreamPair(ctx)

	// Fill the response buffer so the next send has to wait for the client.
	for range streamBufferSize {
		if err := pair.Server.SendMsg(&fakeMessage{value: "buffered"}); err != nil {
			t.Fatalf("buffering send: %v", err)
		}
	}
	sendErr := make(chan error, 1)
	go func() { sendErr <- pair.Server.SendMsg(&fakeMessage{value: "blocked"}) }()

	cancel()

	if err := <-sendErr; status.Code(err) != codes.Canceled {
		t.Fatalf("server send: got %v, want Canceled", err)
	}
}

func TestClientRecvReturnsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	pair := NewStreamPair(ctx)
	cancel()

	if err := pair.Client.RecvMsg(new(fakeMessage)); status.Code(err) != codes.Canceled {
		t.Fatalf("client recv: got %v, want Canceled", err)
	}
}

// TestClientCanSendBeforeReceiving guards the buffered bridge against the
// deadlock a client would hit if every send had to be received immediately: a
// real gRPC client may send all of its requests before reading any response.
func TestClientCanSendBeforeReceiving(t *testing.T) {
	pair := NewStreamPair(t.Context())
	go func() {
		for {
			m := new(fakeMessage)
			err := pair.Server.RecvMsg(m)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Errorf("server recv: %v", err)
				return
			}
			if err := send(t, pair.Server, "echo:"+m.value); err != nil {
				t.Errorf("server send: %v", err)
				return
			}
		}
		pair.Server.Finish(nil)
	}()

	const count = 10
	for i := range count {
		if err := pair.Client.SendMsg(&fakeMessage{value: fmt.Sprintf("m%d", i)}); err != nil {
			t.Fatalf("send %d: %v", i, err)
		}
	}
	if err := pair.Client.CloseSend(); err != nil {
		t.Fatalf("CloseSend: %v", err)
	}
	for i := range count {
		got, err := recv(t, pair.Client)
		if err != nil {
			t.Fatalf("recv %d: %v", i, err)
		}
		if want := fmt.Sprintf("echo:m%d", i); got.value != want {
			t.Fatalf("recv %d: got %q, want %q", i, got.value, want)
		}
	}
	if _, err := recv(t, pair.Client); !errors.Is(err, io.EOF) {
		t.Fatalf("after last response: got %v, want io.EOF", err)
	}
}

func TestHeaderAndTrailer(t *testing.T) {
	pair := NewStreamPair(t.Context())
	if err := pair.Server.SetHeader(metadata.Pairs("x-a", "1")); err != nil {
		t.Fatalf("SetHeader: %v", err)
	}
	if err := pair.Server.SendHeader(metadata.Pairs("x-b", "2")); err != nil {
		t.Fatalf("SendHeader: %v", err)
	}
	pair.Server.SetTrailer(metadata.Pairs("x-t", "3"))

	header, err := pair.Client.Header()
	if err != nil {
		t.Fatalf("Header: %v", err)
	}
	if got := header.Get("x-a"); len(got) != 1 || got[0] != "1" {
		t.Fatalf("header x-a: got %v", got)
	}
	if got := header.Get("x-b"); len(got) != 1 || got[0] != "2" {
		t.Fatalf("header x-b: got %v", got)
	}
	if got := pair.Client.Trailer().Get("x-t"); len(got) != 1 || got[0] != "3" {
		t.Fatalf("trailer x-t: got %v", got)
	}
}

func TestHeaderAndTrailerAreSafeForConcurrentUse(t *testing.T) {
	pair := NewStreamPair(t.Context())
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := pair.Server.SetHeader(metadata.Pairs("x-key", fmt.Sprintf("value-%d", i))); err != nil {
				t.Errorf("SetHeader: %v", err)
				return
			}
			pair.Server.SetTrailer(metadata.Pairs("x-key", fmt.Sprintf("value-%d", i)))
			if _, err := pair.Client.Header(); err != nil {
				t.Errorf("Header: %v", err)
				return
			}
			_ = pair.Client.Trailer()
		}(i)
	}
	wg.Wait()
}

func TestCopyMessageTypeMismatch(t *testing.T) {
	pair := NewStreamPair(t.Context())
	go func() {
		if err := pair.Server.SendMsg(&otherMessage{value: "wrong"}); err != nil {
			t.Errorf("server send: %v", err)
		}
		pair.Server.Finish(nil)
	}()
	if _, err := recv(t, pair.Client); status.Code(err) != codes.Internal {
		t.Fatalf("recv: got %v, want Internal", err)
	}
}

func TestClientStreamSatisfiesGRPCInterfaces(t *testing.T) {
	var (
		_ grpc.ClientStream = (*ClientStream)(nil)
		_ grpc.ServerStream = (*ServerStream)(nil)
	)
}
