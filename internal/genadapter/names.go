package genadapter

import (
	"unicode"
	"unicode/utf8"

	"google.golang.org/protobuf/compiler/protogen"
)

// inParams renders the request parameter of a client method ("in *Req, " for
// server-streaming and unary, nothing for client-streaming and bidi).
func inParams(g *protogen.GeneratedFile, method *protogen.Method) string {
	if method.Desc.IsStreamingClient() {
		return ""
	}
	return "in *" + g.QualifiedGoIdent(method.Input.GoIdent) + ", "
}

// inArgs renders the request argument forwarded to the remote client.
func inArgs(method *protogen.Method) string {
	if method.Desc.IsStreamingClient() {
		return ""
	}
	return "in, "
}

// serverCallArgs renders the arguments of the local server method.
func serverCallArgs(method *protogen.Method, serverWrapper string) string {
	stream := "&" + serverWrapper + "{pair.Server}"
	if method.Desc.IsStreamingClient() {
		return stream
	}
	return "in, " + stream
}

// fullMethodName returns the name of the constant that holds the full method
// name of the method, the one protoc-gen-go-grpc declares.
func fullMethodName(service *protogen.Service, method *protogen.Method) string {
	return service.GoName + "_" + method.GoName + "_FullMethodName"
}

// ident returns the qualified name of an identifier of the given package.
func ident(g *protogen.GeneratedFile, path protogen.GoImportPath, name string) string {
	return g.QualifiedGoIdent(path.Ident(name))
}

// unexport turns the first letter of a Go identifier into a lower case one.
// It works on any letter, not only on the ASCII ones.
func unexport(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToLower(r)) + s[size:]
}
