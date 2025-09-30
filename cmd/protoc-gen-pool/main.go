// protoc-gen-pool is a plugin for the Google protocol buffer compiler that
// generates, for every top level message of a proto file, a pool of reusable
// message objects.
//
// Install it by building this program and making it accessible within your PATH
// with the name:
//
//	protoc-gen-pool
//
// The 'pool' suffix becomes part of the argument for the protocol compiler,
// such that it can be invoked as:
//
//	protoc --pool_out=. path/to/file.proto
//
// With that input the output is written to path/to/file.pb.pool.go.
package main

import (
	"flag"

	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"

	"github.com/soyacen/grpc-go-adapter/internal/genpool"
	"github.com/soyacen/grpc-go-adapter/internal/plugin"
)

const version = "0.0.1"

func main() {
	stripForEditionsDiff := new(bool)
	plugin.Run(plugin.Config{
		Name:    "pool",
		Version: version,
		Params: func(fs *flag.FlagSet) {
			fs.BoolVar(stripForEditionsDiff, "experimental_strip_nonfunctional_codegen", false,
				"experimental_strip_nonfunctional_codegen true means that the plugin will not emit certain parts of the generated code in order to make it possible to compare a proto2/proto3 file with its equivalent (according to proto spec) editions file. Primarily, this is the encoded descriptor.")
		},
		StripForEditionsDiff: stripForEditionsDiff,
		Features: uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL) |
			uint64(pluginpb.CodeGeneratorResponse_FEATURE_SUPPORTS_EDITIONS),
		EditionsMin: descriptorpb.Edition_EDITION_PROTO2,
		EditionsMax: descriptorpb.Edition_EDITION_2024,
		Generate:    genpool.Generate,
	})
}
