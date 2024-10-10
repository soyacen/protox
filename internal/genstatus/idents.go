package genstatus

import (
	"google.golang.org/protobuf/compiler/protogen"

	"github.com/soyacen/grpc-go-adapter/internal/protogenx"
)

// StatusPackage is the import path of the status runtime package that the
// generated code builds upon.
var StatusPackage = protogen.GoImportPath("github.com/soyacen/grpc-go-adapter/status")

// The identifiers of the status package used by the generated code.
var (
	NewIdent        = StatusPackage.Ident("New")
	OptionIdent     = StatusPackage.Ident("Option")
	IdentifierIdent = StatusPackage.Ident("Identifier")
	HttpStatusIdent = StatusPackage.Ident("HttpStatus")
	MessageIdent    = StatusPackage.Ident("Message")
	StatusIdent     = StatusPackage.Ident("Status")
	FromIdent       = StatusPackage.Ident("From")
)

// UnknownIdent is the Go identifier of the unknown gRPC status code, the
// fallback of a code that has no identifier of its own.
var UnknownIdent = protogenx.CodesPackage.Ident("Unknown")
