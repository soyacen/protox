package genadapter

import (
	"google.golang.org/protobuf/compiler/protogen"

	"github.com/soyacen/grpc-go-adapter/internal/protogenx"
)

// streamMethod holds the names of a streaming method and the index it has in
// the Streams slice of the service descriptor.
type streamMethod struct {
	service *protogen.Service
	method  *protogen.Method
	runtime protogen.GoImportPath
	index   int

	adapterName   string
	clientStream  string
	serverStream  string
	serviceDesc   string
	fullMethod    string
	clientWrapper string
	serverWrapper string
	clientStreams bool
	serverStreams bool
}

// newStreamMethod collects the names of a streaming method.
func newStreamMethod(service *protogen.Service, method *protogen.Method, runtime protogen.GoImportPath, index int) streamMethod {
	return streamMethod{
		service:       service,
		method:        method,
		runtime:       runtime,
		index:         index,
		adapterName:   service.GoName + "ClientAdapter",
		clientStream:  service.GoName + "_" + method.GoName + "Client",
		serverStream:  service.GoName + "_" + method.GoName + "Server",
		serviceDesc:   service.GoName + "_ServiceDesc",
		fullMethod:    fullMethodName(service, method),
		clientWrapper: unexport(service.GoName) + method.GoName + "ClientAdapter",
		serverWrapper: unexport(service.GoName) + method.GoName + "ServerAdapter",
		clientStreams: method.Desc.IsStreamingClient(),
		serverStreams: method.Desc.IsStreamingServer(),
	}
}

// genStreamingMethod writes the wrappers and the adapter method of a streaming
// RPC.
func genStreamingMethod(g *protogen.GeneratedFile, m streamMethod) {
	genClientStreamWrapper(g, m)
	genServerStreamWrapper(g, m)
	genStreamAdapterMethod(g, m)
}

// genClientStreamWrapper writes the client side wrapper of a streaming RPC.
//
// The wrapper adds the typed methods that the runtime ClientStream (a plain
// grpc.ClientStream) cannot provide.
func genClientStreamWrapper(g *protogen.GeneratedFile, m streamMethod) {
	method := m.method

	g.P("type ", m.clientWrapper, " struct {")
	g.P(ident(g, protogenx.GrpcPackage, "ClientStream"))
	g.P("}")
	g.P()
	g.P("var _ ", m.clientStream, " = (*", m.clientWrapper, ")(nil)")
	g.P()
	if m.clientStreams {
		g.P("// Send sends one request message to the server.")
		g.P("func (x *", m.clientWrapper, ") Send(m *", method.Input.GoIdent, ") error {")
		g.P("return x.ClientStream.SendMsg(m)")
		g.P("}")
		g.P()
	}
	if m.serverStreams {
		g.P("// Recv receives the next response message from the server.")
		g.P("func (x *", m.clientWrapper, ") Recv() (*", method.Output.GoIdent, ", error) {")
		g.P("m := new(", method.Output.GoIdent, ")")
		g.P("if err := x.ClientStream.RecvMsg(m); err != nil {")
		g.P("return nil, err")
		g.P("}")
		g.P("return m, nil")
		g.P("}")
		g.P()
	} else {
		g.P("// CloseAndRecv closes the request direction and receives the response.")
		g.P("func (x *", m.clientWrapper, ") CloseAndRecv() (*", method.Output.GoIdent, ", error) {")
		g.P("if err := x.ClientStream.CloseSend(); err != nil {")
		g.P("return nil, err")
		g.P("}")
		g.P("m := new(", method.Output.GoIdent, ")")
		g.P("if err := x.ClientStream.RecvMsg(m); err != nil {")
		g.P("return nil, err")
		g.P("}")
		g.P("return m, nil")
		g.P("}")
		g.P()
	}
}

// genServerStreamWrapper writes the server side wrapper of a streaming RPC.
//
// The wrapper adds the typed methods that the runtime ServerStream (a plain
// grpc.ServerStream) cannot provide.
func genServerStreamWrapper(g *protogen.GeneratedFile, m streamMethod) {
	method := m.method

	g.P("type ", m.serverWrapper, " struct {")
	g.P("*", ident(g, m.runtime, "ServerStream"))
	g.P("}")
	g.P()
	g.P("var _ ", m.serverStream, " = (*", m.serverWrapper, ")(nil)")
	g.P()
	if m.serverStreams {
		g.P("// Send sends one response message to the client.")
		g.P("func (x *", m.serverWrapper, ") Send(m *", method.Output.GoIdent, ") error {")
		g.P("return x.ServerStream.SendMsg(m)")
		g.P("}")
		g.P()
	}
	if m.clientStreams && !m.serverStreams {
		g.P("// SendAndClose sends the single response message and closes the stream.")
		g.P("func (x *", m.serverWrapper, ") SendAndClose(m *", method.Output.GoIdent, ") error {")
		g.P("return x.ServerStream.SendMsg(m)")
		g.P("}")
		g.P()
	}
	if m.clientStreams {
		g.P("// Recv receives the next request message from the client.")
		g.P("func (x *", m.serverWrapper, ") Recv() (*", method.Input.GoIdent, ", error) {")
		g.P("m := new(", method.Input.GoIdent, ")")
		g.P("if err := x.ServerStream.RecvMsg(m); err != nil {")
		g.P("return nil, err")
		g.P("}")
		g.P("return m, nil")
		g.P("}")
		g.P()
	}
}

// genStreamAdapterMethod writes the adapter method of a streaming RPC.
func genStreamAdapterMethod(g *protogen.GeneratedFile, m streamMethod) {
	method := m.method

	g.P("// ", method.GoName, " implements ", m.service.GoName, "Client.")
	g.P("func (a *", m.adapterName, ") ", method.GoName, "(ctx ", ident(g, protogenx.ContextPackage, "Context"), ", ", inParams(g, method), "opts ...", ident(g, protogenx.GrpcPackage, "CallOption"), ") (", m.clientStream, ", error) {")
	g.P("target, err := a.routing.Pick(ctx, ", m.fullMethod, ")")
	g.P("if err != nil {")
	g.P("return nil, err")
	g.P("}")
	g.P("if target == ", ident(g, m.runtime, "TargetClient"), " {")
	g.P("return a.opts.Client.", method.GoName, "(ctx, ", inArgs(method), "opts...)")
	g.P("}")
	g.P("return ", ident(g, m.runtime, "Stream"), "(ctx, a.opts.StreamInterceptor, &", m.serviceDesc, ".Streams[", m.index, "], ", m.fullMethod, ", opts,")
	g.P("func(ctx ", ident(g, protogenx.ContextPackage, "Context"), ") (", ident(g, protogenx.GrpcPackage, "ClientStream"), ", error) {")
	g.P("pair := ", ident(g, m.runtime, "NewStreamPair"), "(ctx)")
	g.P("go func() {")
	g.P("pair.Server.Finish(a.opts.Server.", method.GoName, "(", serverCallArgs(method, m.serverWrapper), "))")
	g.P("}()")
	g.P("return pair.Client, nil")
	g.P("},")
	g.P("func(cs ", ident(g, protogenx.GrpcPackage, "ClientStream"), ") ", m.clientStream, " {")
	g.P("return &", m.clientWrapper, "{ClientStream: cs}")
	g.P("})")
	g.P("}")
	g.P()
}
