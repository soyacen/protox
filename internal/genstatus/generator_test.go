package genstatus

import (
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/code"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"

	statuspb "github.com/soyacen/grpc-go-adapter/status/proto/leo/status"
)

// enumOptions returns the options of an enum with the given default status.
func enumOptions(defaultRPC *code.Code, defaultHTTP *int32) *descriptorpb.EnumOptions {
	options := &descriptorpb.EnumOptions{}
	if defaultRPC != nil {
		proto.SetExtension(options, statuspb.E_DefaultRpcStatus, *defaultRPC)
	}
	if defaultHTTP != nil {
		proto.SetExtension(options, statuspb.E_DefaultHttpStatus, *defaultHTTP)
	}
	return options
}

// valueOptions returns the options of an enum value with the given status.
func valueOptions(rpc *code.Code, http *int32) *descriptorpb.EnumValueOptions {
	options := &descriptorpb.EnumValueOptions{}
	if rpc != nil {
		proto.SetExtension(options, statuspb.E_RpcStatus, *rpc)
	}
	if http != nil {
		proto.SetExtension(options, statuspb.E_HttpStatus, *http)
	}
	return options
}

// errorsFile returns the descriptor of a proto file with one error enum.
func errorsFile(enumOpts *descriptorpb.EnumOptions, values ...*descriptorpb.EnumValueDescriptorProto) *descriptorpb.FileDescriptorProto {
	return &descriptorpb.FileDescriptorProto{
		Name:    proto.String("errors.proto"),
		Package: proto.String("errors"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("example.com/errors"),
		},
		EnumType: []*descriptorpb.EnumDescriptorProto{{
			Name:    proto.String("Errors"),
			Options: enumOpts,
			Value:   values,
		}},
	}
}

// enumValue returns the descriptor of an enum value.
func enumValue(name string, number int32, opts *descriptorpb.EnumValueOptions) *descriptorpb.EnumValueDescriptorProto {
	return &descriptorpb.EnumValueDescriptorProto{
		Name:    proto.String(name),
		Number:  proto.Int32(number),
		Options: opts,
	}
}

// generateFiles runs the generator over the given proto file and returns the
// content of the generated files.
func generateFiles(t *testing.T, descriptor *descriptorpb.FileDescriptorProto) []string {
	t.Helper()
	request := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{descriptor.GetName()},
		Parameter:      proto.String("paths=source_relative"),
		ProtoFile:      []*descriptorpb.FileDescriptorProto{descriptor},
	}
	gen, err := protogen.Options{}.New(request)
	if err != nil {
		t.Fatalf("protogen: %v", err)
	}
	for _, f := range gen.Files {
		if !f.Generate || !HasStatusEnums(f) {
			continue
		}
		g := gen.NewGeneratedFile(f.GeneratedFilenamePrefix+".pb.status.go", f.GoImportPath)
		Generate(gen, g, f)
	}
	response := gen.Response()
	contents := make([]string, 0, len(response.File))
	for _, file := range response.File {
		contents = append(contents, file.GetContent())
	}
	return contents
}

// TestGenerateWritesTheStatusHelpers checks the code generated for an enum
// with a default status.
func TestGenerateWritesTheStatusHelpers(t *testing.T) {
	descriptor := errorsFile(
		enumOptions(ptr(code.Code(13)), ptr(int32(500))), // INTERNAL
		enumValue("Default", 0, valueOptions(nil, nil)),
		enumValue("JustRpcStatus", 1, valueOptions(ptr(code.Code(3)), nil)), // INVALID_ARGUMENT
	)
	files := generateFiles(t, descriptor)
	if len(files) != 1 {
		t.Fatalf("generated %d files, want 1", len(files))
	}
	got := files[0]

	for _, want := range []string{
		"var clean_ErrDefault = ErrDefault()",
		"func ErrDefault(opts ...status.Option) status.Status {",
		"func IsDefault(err error) (status.Status, bool) {",
		"status.New(codes.Internal,",
		"status.New(codes.InvalidArgument,",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the generated code is missing %q", want)
		}
	}
}

// TestCodeOutsideTheKnownRangeFallsBackToUnknown checks that a status code
// that has no Go identifier does not break the plugin.
func TestCodeOutsideTheKnownRangeFallsBackToUnknown(t *testing.T) {
	descriptor := errorsFile(
		enumOptions(nil, ptr(int32(500))),
		enumValue("Broken", 0, valueOptions(ptr(code.Code(999)), nil)),
	)
	files := generateFiles(t, descriptor)
	if len(files) != 1 {
		t.Fatalf("generated %d files, want 1", len(files))
	}
	if !strings.Contains(files[0], "codes.Unknown") {
		t.Errorf("the generated code does not fall back to the unknown code:\n%s", files[0])
	}
}

// TestHasDefaultStatusAcceptsEitherDefault checks that an enum with only one
// of the two default statuses is still generated, and that an enum without any
// is left out.
func TestHasDefaultStatusAcceptsEitherDefault(t *testing.T) {
	tests := []struct {
		name        string
		defaultRPC  *code.Code
		defaultHTTP *int32
		wantFile    bool
	}{
		{name: "both defaults", defaultRPC: ptr(code.Code(13)), defaultHTTP: ptr(int32(500)), wantFile: true},
		{name: "only the rpc status", defaultRPC: ptr(code.Code(13)), wantFile: true},
		{name: "only the http status", defaultHTTP: ptr(int32(500)), wantFile: true},
		{name: "no default at all", wantFile: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			files := generateFiles(t, errorsFile(enumOptions(tc.defaultRPC, tc.defaultHTTP), enumValue("Default", 0, valueOptions(nil, nil))))
			if !tc.wantFile {
				if len(files) != 0 {
					t.Fatalf("generated %d files, want none", len(files))
				}
				return
			}
			if len(files) != 1 {
				t.Fatalf("generated %d files, want 1", len(files))
			}
			if !strings.Contains(files[0], "func ErrDefault(") {
				t.Errorf("the generated code is missing the status helper:\n%s", files[0])
			}
		})
	}
}

// ptr returns a pointer to the value.
func ptr[T any](v T) *T {
	return &v
}
