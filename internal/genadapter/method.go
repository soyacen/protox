package genadapter

import (
	"google.golang.org/protobuf/compiler/protogen"

	"github.com/soyacen/grpc-go-adapter/internal/protogenx"
)

// genUnaryMethod writes the adapter method of a unary RPC.
func genUnaryMethod(g *protogen.GeneratedFile, service *protogen.Service, method *protogen.Method, runtime protogen.GoImportPath) {
	var (
		adapterName = service.GoName + "ClientAdapter"
		fullMethod  = fullMethodName(service, method)
	)
	g.P("// ", method.GoName, " implements ", service.GoName, "Client.")
	g.P("func (a *", adapterName, ") ", method.GoName, "(ctx ", ident(g, protogenx.ContextPackage, "Context"), ", in *", method.Input.GoIdent, ", opts ...", ident(g, protogenx.GrpcPackage, "CallOption"), ") (*", method.Output.GoIdent, ", error) {")
	g.P("target, err := a.routing.Pick(ctx, ", fullMethod, ")")
	g.P("if err != nil {")
	g.P("return nil, err")
	g.P("}")
	g.P("if target == ", ident(g, runtime, "TargetServer"), " {")
	g.P("return ", ident(g, runtime, "Unary"), "(ctx, a.opts.UnaryInterceptor, ", fullMethod, ", in, opts, func(ctx ", ident(g, protogenx.ContextPackage, "Context"), ", in *", method.Input.GoIdent, ") (*", method.Output.GoIdent, ", error) {")
	g.P("return a.opts.Server.", method.GoName, "(ctx, in)")
	g.P("})")
	g.P("}")
	g.P("return a.opts.Client.", method.GoName, "(ctx, in, opts...)")
	g.P("}")
	g.P()
}
