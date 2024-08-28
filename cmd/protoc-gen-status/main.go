// protoc-gen-status is a plugin for the Google protocol buffer compiler that
// generates, for every enum value carrying a status annotation, the code that
// builds the matching status and the code that matches an error against it.
//
// Install it by building this program and making it accessible within your PATH
// with the name:
//
//	protoc-gen-status
//
// The 'status' suffix becomes part of the argument for the protocol compiler,
// such that it can be invoked as:
//
//	protoc --status_out=. path/to/file.proto
//
// With that input the output is written to path/to/file.pb.status.go.
package main

import (
	"google.golang.org/protobuf/types/pluginpb"

	"github.com/soyacen/grpc-go-adapter/internal/genstatus"
	"github.com/soyacen/grpc-go-adapter/internal/plugin"
)

const version = "0.0.3"

func main() {
	plugin.Run(plugin.Config{
		Name:           "status",
		Version:        version,
		Features:       uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL),
		ShouldGenerate: genstatus.HasStatusEnums,
		Generate:       genstatus.Generate,
	})
}
