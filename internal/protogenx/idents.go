// Package protogenx holds the pieces the code generators of this repository
// share: the import paths their output refers to and the ways they walk a
// compiled proto file.
package protogenx

import "google.golang.org/protobuf/compiler/protogen"

// The import paths the generated code refers to.
var (
	ContextPackage = protogen.GoImportPath("context")
	GrpcPackage    = protogen.GoImportPath("google.golang.org/grpc")
	CodesPackage   = protogen.GoImportPath("google.golang.org/grpc/codes")
	SyncPackage    = protogen.GoImportPath("sync")
)

// Codes lists the Go identifiers of the gRPC status codes in the order of
// their numeric code, so that the index of a code in the list is the code
// itself.
var Codes = []protogen.GoIdent{
	CodesPackage.Ident("OK"),
	CodesPackage.Ident("Canceled"),
	CodesPackage.Ident("Unknown"),
	CodesPackage.Ident("InvalidArgument"),
	CodesPackage.Ident("DeadlineExceeded"),
	CodesPackage.Ident("NotFound"),
	CodesPackage.Ident("AlreadyExists"),
	CodesPackage.Ident("PermissionDenied"),
	CodesPackage.Ident("ResourceExhausted"),
	CodesPackage.Ident("FailedPrecondition"),
	CodesPackage.Ident("Aborted"),
	CodesPackage.Ident("OutOfRange"),
	CodesPackage.Ident("Unimplemented"),
	CodesPackage.Ident("Internal"),
	CodesPackage.Ident("Unavailable"),
	CodesPackage.Ident("DataLoss"),
	CodesPackage.Ident("Unauthenticated"),
}
