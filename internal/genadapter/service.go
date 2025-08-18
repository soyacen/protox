package genadapter

import (
	"google.golang.org/protobuf/compiler/protogen"

	"github.com/soyacen/grpc-go-adapter/internal/protogenx"
)

// genService writes the options, the adapter type, the constructor and the
// methods of a single service.
func genService(g *protogen.GeneratedFile, service *protogen.Service, runtime protogen.GoImportPath) {
	var (
		serverName  = service.GoName + "Server"
		clientName  = service.GoName + "Client"
		adapterName = service.GoName + "ClientAdapter"
		optionsName = adapterName + "Options"
		newName     = "New" + adapterName
	)

	g.P("// ", optionsName, " configures ", adapterName, ".")
	g.P("//")
	g.P("// Server and Client are both optional. An RPC is served by the local")
	g.P("// server when Route (or UseServer) selects it and the server is set;")
	g.P("// otherwise it is forwarded to the remote client. A missing side falls")
	g.P("// back to the other one, and an adapter with neither side returns")
	g.P("// ", ident(g, runtime, "ErrNoTarget"), ".")
	g.P("type ", optionsName, " struct {")
	g.P("// Server is the local, in-process implementation.")
	g.P("Server ", serverName)
	g.P("// Client is the remote gRPC client.")
	g.P("Client ", clientName)
	g.P("// UseServer selects the local server as the default target.")
	g.P("UseServer bool")
	g.P("// Route, when non-nil, overrides UseServer for a single RPC. fullMethod")
	g.P("// has the form \"/package.Service/Method\"; returning ok == false keeps")
	g.P("// UseServer for that RPC.")
	g.P("Route func(ctx ", ident(g, protogenx.ContextPackage, "Context"), ", fullMethod string) (useServer bool, ok bool)")
	g.P("// UnaryInterceptor is applied to locally served unary RPCs only.")
	g.P("UnaryInterceptor ", ident(g, protogenx.GrpcPackage, "UnaryClientInterceptor"))
	g.P("// StreamInterceptor is applied to locally served streaming RPCs only.")
	g.P("StreamInterceptor ", ident(g, protogenx.GrpcPackage, "StreamClientInterceptor"))
	g.P("}")
	g.P()

	g.P("// ", adapterName, " implements ", clientName, " on top of the local")
	g.P("// ", serverName, ", the remote ", clientName, ", or both.")
	g.P("type ", adapterName, " struct {")
	g.P("opts    ", optionsName)
	g.P("routing ", ident(g, runtime, "Routing"))
	g.P("}")
	g.P()

	g.P("var _ ", clientName, " = (*", adapterName, ")(nil)")
	g.P()

	g.P("// ", newName, " returns a client that serves every RPC either from")
	g.P("// opts.Server, in-process and without any gRPC transport, or from")
	g.P("// opts.Client over the network.")
	g.P("func ", newName, "(opts ", optionsName, ") ", clientName, " {")
	g.P("return &", adapterName, "{")
	g.P("opts: opts,")
	g.P("routing: ", ident(g, runtime, "Routing"), "{")
	g.P("UseServer: opts.UseServer,")
	g.P("HasServer: opts.Server != nil,")
	g.P("HasClient: opts.Client != nil,")
	g.P("Route:     opts.Route,")
	g.P("},")
	g.P("}")
	g.P("}")
	g.P()

	// The index of a streaming method inside the Streams slice of the service
	// descriptor of protoc-gen-go-grpc. That slice holds the streaming
	// methods of the service in the order they are declared, so the index is
	// the number of the streaming methods that come before this one. The
	// generated code refers to the slice by that index, so it has to stay in
	// step with the layout of protoc-gen-go-grpc.
	streamIndex := 0
	for _, method := range service.Methods {
		if method.Desc.IsStreamingClient() || method.Desc.IsStreamingServer() {
			genStreamingMethod(g, newStreamMethod(service, method, runtime, streamIndex))
			streamIndex++
			continue
		}
		genUnaryMethod(g, service, method, runtime)
	}
}
