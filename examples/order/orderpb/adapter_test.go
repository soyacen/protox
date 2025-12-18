package orderpb_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/soyacen/grpc-go-adapter/examples/order/orderpb"
)

// ctxKey lets a unary interceptor mark the context the server observes.
type ctxKey struct{}

// testServer is an in-memory OrderServiceServer. Every identifier it returns is
// prefixed with name, so tests can tell which concrete server served a call.
//
// The SKU "boom" makes an RPC fail, and the SKU "forever" makes WatchOrders
// stream until the client goes away.
type testServer struct {
	orderpb.UnimplementedOrderServiceServer

	name string
}

func (s *testServer) CreateOrder(ctx context.Context, req *orderpb.CreateOrderRequest) (*orderpb.CreateOrderResponse, error) {
	switch req.GetSku() {
	case "boom":
		return nil, status.Error(codes.Internal, "server exploded")
	case "":
		return nil, status.Error(codes.InvalidArgument, "sku is required")
	}
	suffix := "1"
	if mark, ok := ctx.Value(ctxKey{}).(string); ok {
		suffix = mark
	}
	return &orderpb.CreateOrderResponse{OrderId: s.name + "-" + suffix}, nil
}

func (s *testServer) WatchOrders(req *orderpb.WatchOrdersRequest, stream orderpb.OrderService_WatchOrdersServer) error {
	if req.GetSku() == "boom" {
		return status.Error(codes.Internal, "server exploded")
	}
	if err := stream.SetHeader(metadata.Pairs("x-served-by", s.name)); err != nil {
		return err
	}
	stream.SetTrailer(metadata.Pairs("x-served-by", s.name))
	events := 3
	if req.GetSku() == "forever" {
		events = -1
	}
	for i := 0; events < 0 || i < events; i++ {
		event := &orderpb.OrderEvent{OrderId: s.name, Status: fmt.Sprintf("event-%d", i)}
		if err := stream.Send(event); err != nil {
			return err
		}
	}
	return nil
}

func (s *testServer) BulkCreate(stream orderpb.OrderService_BulkCreateServer) error {
	var ids []string
	for {
		req, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if req.GetSku() == "boom" {
			return status.Error(codes.Internal, "server exploded")
		}
		ids = append(ids, s.name+"-"+req.GetSku())
	}
	if len(ids) == 0 {
		return status.Error(codes.InvalidArgument, "no orders were sent")
	}
	return stream.SendAndClose(&orderpb.BulkCreateResponse{OrderIds: ids})
}

func (s *testServer) Sync(stream orderpb.OrderService_SyncServer) error {
	for {
		req, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		resp := &orderpb.SyncResponse{OrderId: req.GetOrderId(), Status: s.name + ":" + req.GetStatus()}
		if err := stream.Send(resp); err != nil {
			return err
		}
	}
}

// startRemote serves srv behind a real gRPC connection on an in-memory
// listener and returns a client for it.
func startRemote(t *testing.T, srv orderpb.OrderServiceServer) orderpb.OrderServiceClient {
	t.Helper()
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	orderpb.RegisterOrderServiceServer(server, srv)
	go func() {
		_ = server.Serve(listener)
	}()
	conn, err := grpc.NewClient("passthrough:///bufconn",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("dial remote server: %v", err)
	}
	t.Cleanup(func() {
		_ = conn.Close()
		server.Stop()
		_ = listener.Close()
	})
	return orderpb.NewOrderServiceClient(conn)
}

func localAdapter(server orderpb.OrderServiceServer) orderpb.OrderServiceClient {
	return orderpb.NewOrderServiceClientAdapter(orderpb.OrderServiceClientAdapterOptions{
		Server:    server,
		UseServer: true,
	})
}

func TestLocalAdapterServesEveryShape(t *testing.T) {
	assertEveryShape(t, localAdapter(&testServer{name: "local"}), "local")
}

func TestRemoteAdapterServesEveryShape(t *testing.T) {
	// UseServer is deliberately true: with no server configured the adapter has
	// to fall back to the gRPC client.
	client := orderpb.NewOrderServiceClientAdapter(orderpb.OrderServiceClientAdapterOptions{
		Client:    startRemote(t, &testServer{name: "remote"}),
		UseServer: true,
	})
	assertEveryShape(t, client, "remote")
}

func TestFallbackToTheOnlyAvailableSide(t *testing.T) {
	t.Run("server available", func(t *testing.T) {
		client := orderpb.NewOrderServiceClientAdapter(orderpb.OrderServiceClientAdapterOptions{
			Server:    &testServer{name: "local"},
			UseServer: false,
		})
		if got, want := createOrder(t, client, "sku-1"), "local-1"; got != want {
			t.Fatalf("CreateOrder: got %q, want %q", got, want)
		}
	})
	t.Run("client available", func(t *testing.T) {
		client := orderpb.NewOrderServiceClientAdapter(orderpb.OrderServiceClientAdapterOptions{
			Client:    startRemote(t, &testServer{name: "remote"}),
			UseServer: false,
		})
		if got, want := createOrder(t, client, "sku-1"), "remote-1"; got != want {
			t.Fatalf("CreateOrder: got %q, want %q", got, want)
		}
	})
}

func TestRouteOverridesTheDefaultTarget(t *testing.T) {
	client := orderpb.NewOrderServiceClientAdapter(orderpb.OrderServiceClientAdapterOptions{
		Server:    &testServer{name: "local"},
		Client:    startRemote(t, &testServer{name: "remote"}),
		UseServer: true,
		Route: func(_ context.Context, fullMethod string) (bool, bool) {
			if fullMethod == orderpb.OrderService_WatchOrders_FullMethodName {
				return false, true
			}
			return false, false
		},
	})
	if got, want := createOrder(t, client, "sku-1"), "local-1"; got != want {
		t.Fatalf("CreateOrder: got %q, want %q", got, want)
	}
	if got, want := watchOrders(t, client, "sku-1")[0], "remote/event-0"; got != want {
		t.Fatalf("WatchOrders: got %q, want %q", got, want)
	}
}

func TestNoTargetConfigured(t *testing.T) {
	client := orderpb.NewOrderServiceClientAdapter(orderpb.OrderServiceClientAdapterOptions{})
	tests := map[string]func() error{
		"unary": func() error {
			_, err := client.CreateOrder(t.Context(), &orderpb.CreateOrderRequest{Sku: "sku-1"})
			return err
		},
		"server streaming": func() error {
			_, err := client.WatchOrders(t.Context(), &orderpb.WatchOrdersRequest{Sku: "sku-1"})
			return err
		},
		"client streaming": func() error {
			_, err := client.BulkCreate(t.Context())
			return err
		},
		"bidi streaming": func() error {
			_, err := client.Sync(t.Context())
			return err
		},
	}
	for name, call := range tests {
		t.Run(name, func(t *testing.T) {
			if err := call(); status.Code(err) != codes.Unavailable {
				t.Fatalf("got %v, want Unavailable", err)
			}
		})
	}
}

func TestLocalUnaryInterceptor(t *testing.T) {
	var (
		methods []string
		ccs     []*grpc.ClientConn
	)
	ic := func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		methods = append(methods, method)
		ccs = append(ccs, cc)
		return invoker(context.WithValue(ctx, ctxKey{}, "marked"), method, req, reply, cc, opts...)
	}
	client := orderpb.NewOrderServiceClientAdapter(orderpb.OrderServiceClientAdapterOptions{
		Server:           &testServer{name: "local"},
		UseServer:        true,
		UnaryInterceptor: ic,
	})
	if got, want := createOrder(t, client, "sku-1"), "local-marked"; got != want {
		t.Fatalf("CreateOrder: got %q, want %q", got, want)
	}
	if len(methods) != 1 || methods[0] != orderpb.OrderService_CreateOrder_FullMethodName {
		t.Fatalf("interceptor saw %v, want [%s]", methods, orderpb.OrderService_CreateOrder_FullMethodName)
	}
	if ccs[0] != nil {
		t.Fatalf("interceptor saw ClientConn %v, want nil on the local path", ccs[0])
	}
}

func TestLocalStreamInterceptor(t *testing.T) {
	var methods []string
	sic := func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
		methods = append(methods, method)
		if cc != nil {
			t.Errorf("interceptor saw ClientConn %v, want nil on the local path", cc)
		}
		return streamer(ctx, desc, cc, method, opts...)
	}
	client := orderpb.NewOrderServiceClientAdapter(orderpb.OrderServiceClientAdapterOptions{
		Server:            &testServer{name: "local"},
		UseServer:         true,
		StreamInterceptor: sic,
	})
	if got, want := watchOrders(t, client, "sku-1")[0], "local/event-0"; got != want {
		t.Fatalf("WatchOrders: got %q, want %q", got, want)
	}
	if len(methods) != 1 || methods[0] != orderpb.OrderService_WatchOrders_FullMethodName {
		t.Fatalf("interceptor saw %v, want [%s]", methods, orderpb.OrderService_WatchOrders_FullMethodName)
	}
}

func TestInterceptorsAreNotUsedOnTheRemotePath(t *testing.T) {
	unaryCalls, streamCalls := 0, 0
	client := orderpb.NewOrderServiceClientAdapter(orderpb.OrderServiceClientAdapterOptions{
		Client:    startRemote(t, &testServer{name: "remote"}),
		UseServer: false,
		UnaryInterceptor: func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
			unaryCalls++
			return invoker(ctx, method, req, reply, cc, opts...)
		},
		StreamInterceptor: func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
			streamCalls++
			return streamer(ctx, desc, cc, method, opts...)
		},
	})
	createOrder(t, client, "sku-1")
	watchOrders(t, client, "sku-1")
	if unaryCalls != 0 || streamCalls != 0 {
		t.Fatalf("interceptors ran on the remote path: unary=%d stream=%d", unaryCalls, streamCalls)
	}
}

func TestServerErrorPropagation(t *testing.T) {
	clients := map[string]orderpb.OrderServiceClient{
		"local":  localAdapter(&testServer{name: "local"}),
		"remote": startRemote(t, &testServer{name: "remote"}),
	}
	for name, client := range clients {
		t.Run(name, func(t *testing.T) {
			_, err := client.CreateOrder(t.Context(), &orderpb.CreateOrderRequest{Sku: "boom"})
			if status.Code(err) != codes.Internal {
				t.Fatalf("CreateOrder: got %v, want Internal", err)
			}
			stream, err := client.WatchOrders(t.Context(), &orderpb.WatchOrdersRequest{Sku: "boom"})
			if err != nil {
				t.Fatalf("WatchOrders: %v", err)
			}
			if _, err := stream.Recv(); status.Code(err) != codes.Internal {
				t.Fatalf("WatchOrders.Recv: got %v, want Internal", err)
			}
		})
	}
}

func TestStreamCancellation(t *testing.T) {
	clients := map[string]orderpb.OrderServiceClient{
		"local":  localAdapter(&testServer{name: "local"}),
		"remote": startRemote(t, &testServer{name: "remote"}),
	}
	for name, client := range clients {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			stream, err := client.WatchOrders(ctx, &orderpb.WatchOrdersRequest{Sku: "forever"})
			if err != nil {
				t.Fatalf("WatchOrders: %v", err)
			}
			if _, err := stream.Recv(); err != nil {
				t.Fatalf("first Recv: %v", err)
			}
			cancel()
			// Messages that were already in flight still get delivered; the
			// stream has to end with the cancellation error.
			var lastErr error
			for {
				if _, err := stream.Recv(); err != nil {
					lastErr = err
					break
				}
			}
			if status.Code(lastErr) != codes.Canceled {
				t.Fatalf("Recv after cancel: got %v, want Canceled", lastErr)
			}
		})
	}
}

func TestBulkCreateErrorPropagation(t *testing.T) {
	client := localAdapter(&testServer{name: "local"})
	stream, err := client.BulkCreate(t.Context())
	if err != nil {
		t.Fatalf("BulkCreate: %v", err)
	}
	if err := stream.Send(&orderpb.CreateOrderRequest{Sku: "boom"}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if _, err := stream.CloseAndRecv(); status.Code(err) != codes.Internal {
		t.Fatalf("CloseAndRecv: got %v, want Internal", err)
	}
}

// copyingServer keeps the message it returned, so that a test can check that
// the caller received a copy of it.
type copyingServer struct {
	orderpb.UnimplementedOrderServiceServer

	response *orderpb.CreateOrderResponse
}

func (s *copyingServer) CreateOrder(context.Context, *orderpb.CreateOrderRequest) (*orderpb.CreateOrderResponse, error) {
	s.response = &orderpb.CreateOrderResponse{OrderId: "server-1"}
	return s.response, nil
}

// TestLocalUnaryHandsOverACopyOfTheResponse checks that the caller owns the
// message it receives from the local server, the way a gRPC client owns the
// message it decodes.
func TestLocalUnaryHandsOverACopyOfTheResponse(t *testing.T) {
	server := &copyingServer{}
	client := localAdapter(server)

	resp, err := client.CreateOrder(t.Context(), &orderpb.CreateOrderRequest{Sku: "sku-1"})
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	if resp == server.response {
		t.Fatal("CreateOrder: the caller got the message of the server")
	}
	if got, want := resp.GetOrderId(), "server-1"; got != want {
		t.Fatalf("CreateOrder: got %q, want %q", got, want)
	}
}

// assertEveryShape calls all four RPC shapes through client and checks that the
// server named want served them.
func assertEveryShape(t *testing.T, client orderpb.OrderServiceClient, want string) {
	t.Helper()

	if got, wantID := createOrder(t, client, "sku-1"), want+"-1"; got != wantID {
		t.Fatalf("CreateOrder: got %q, want %q", got, wantID)
	}

	stream, err := client.WatchOrders(t.Context(), &orderpb.WatchOrdersRequest{Sku: "sku-1"})
	if err != nil {
		t.Fatalf("WatchOrders: %v", err)
	}
	var events []string
	for {
		event, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("WatchOrders.Recv: %v", err)
		}
		events = append(events, event.GetOrderId()+"/"+event.GetStatus())
	}
	wantEvents := []string{want + "/event-0", want + "/event-1", want + "/event-2"}
	if fmt.Sprint(events) != fmt.Sprint(wantEvents) {
		t.Fatalf("WatchOrders: got %v, want %v", events, wantEvents)
	}
	header, err := stream.Header()
	if err != nil {
		t.Fatalf("Header: %v", err)
	}
	if got := header.Get("x-served-by"); len(got) != 1 || got[0] != want {
		t.Fatalf("header x-served-by: got %v, want %q", got, want)
	}
	if got := stream.Trailer().Get("x-served-by"); len(got) != 1 || got[0] != want {
		t.Fatalf("trailer x-served-by: got %v, want %q", got, want)
	}

	bulk, err := client.BulkCreate(t.Context())
	if err != nil {
		t.Fatalf("BulkCreate: %v", err)
	}
	for _, sku := range []string{"a", "b"} {
		if err := bulk.Send(&orderpb.CreateOrderRequest{Sku: sku}); err != nil {
			t.Fatalf("BulkCreate.Send(%q): %v", sku, err)
		}
	}
	bulkResp, err := bulk.CloseAndRecv()
	if err != nil {
		t.Fatalf("BulkCreate.CloseAndRecv: %v", err)
	}
	wantIDs := []string{want + "-a", want + "-b"}
	if got := bulkResp.GetOrderIds(); fmt.Sprint(got) != fmt.Sprint(wantIDs) {
		t.Fatalf("BulkCreate: got %v, want %v", got, wantIDs)
	}

	chat, err := client.Sync(t.Context())
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	// Send every request before reading any response, the way a real gRPC
	// client can.
	for _, update := range []string{"created", "paid"} {
		if err := chat.Send(&orderpb.SyncRequest{OrderId: "order-1", Status: update}); err != nil {
			t.Fatalf("Sync.Send(%q): %v", update, err)
		}
	}
	if err := chat.CloseSend(); err != nil {
		t.Fatalf("Sync.CloseSend: %v", err)
	}
	var updates []string
	for {
		update, err := chat.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("Sync.Recv: %v", err)
		}
		updates = append(updates, update.GetStatus())
	}
	wantUpdates := []string{want + ":created", want + ":paid"}
	if fmt.Sprint(updates) != fmt.Sprint(wantUpdates) {
		t.Fatalf("Sync: got %v, want %v", updates, wantUpdates)
	}
}

func createOrder(t *testing.T, client orderpb.OrderServiceClient, sku string) string {
	t.Helper()
	resp, err := client.CreateOrder(t.Context(), &orderpb.CreateOrderRequest{Sku: sku, Quantity: 1})
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	return resp.GetOrderId()
}

func watchOrders(t *testing.T, client orderpb.OrderServiceClient, sku string) []string {
	t.Helper()
	stream, err := client.WatchOrders(t.Context(), &orderpb.WatchOrdersRequest{Sku: sku})
	if err != nil {
		t.Fatalf("WatchOrders: %v", err)
	}
	var events []string
	for {
		event, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return events
		}
		if err != nil {
			t.Fatalf("WatchOrders.Recv: %v", err)
		}
		events = append(events, event.GetOrderId()+"/"+event.GetStatus())
	}
}
