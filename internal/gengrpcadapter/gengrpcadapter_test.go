package gengrpcadapter

import (
	"os"
	"strings"
	"testing"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"

	// Registers the descriptor of the example service.
	_ "github.com/soyacen/grpc-go-adapter/examples/order/orderpb"
)

// TestGenerateMatchesCommittedExample regenerates the committed example from
// its compiled descriptor, without invoking protoc, and compares the result.
func TestGenerateMatchesCommittedExample(t *testing.T) {
	const (
		protoPath    = "examples/order/order.proto"
		modulePath   = "github.com/soyacen/grpc-go-adapter"
		wantFilename = "examples/order/orderpb/order_grpc_adapter.pb.go"
		wantPath     = "../../" + wantFilename
	)

	file, err := protoregistry.GlobalFiles.FindFileByPath(protoPath)
	if err != nil {
		t.Fatalf("find %s: %v", protoPath, err)
	}
	request := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{protoPath},
		Parameter:      proto.String("module=" + modulePath),
		ProtoFile:      []*descriptorpb.FileDescriptorProto{protodesc.ToFileDescriptorProto(file)},
	}
	gen, err := protogen.Options{}.New(request)
	if err != nil {
		t.Fatalf("protogen: %v", err)
	}
	for _, f := range gen.Files {
		if !f.Generate {
			continue
		}
		GenerateFile(gen, f, "devel", DefaultAdapterPackage)
	}

	response := gen.Response()
	if len(response.File) != 1 {
		t.Fatalf("generated %d files, want 1", len(response.File))
	}
	if got := response.File[0].GetName(); got != wantFilename {
		t.Fatalf("generated %q, want %q", got, wantFilename)
	}
	want, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatalf("read %s: %v", wantPath, err)
	}
	if got := stripVersions(response.File[0].GetContent()); got != stripVersions(string(want)) {
		t.Errorf("generated code differs from %s; run `make generate`", wantPath)
	}
}

// stripVersions drops the tool version lines, which depend on the protoc and
// plugin versions in use.
func stripVersions(content string) string {
	var kept []string
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, "// - ") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

// TestGenerateFileSkipsFilesWithoutServices keeps the plugin from emitting an
// empty file for message-only protos.
func TestGenerateFileSkipsFilesWithoutServices(t *testing.T) {
	file, err := protoregistry.GlobalFiles.FindFileByPath("examples/order/order.proto")
	if err != nil {
		t.Fatalf("find proto: %v", err)
	}
	descriptor := protodesc.ToFileDescriptorProto(file)
	descriptor.Service = nil
	request := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{descriptor.GetName()},
		Parameter:      proto.String("module=github.com/soyacen/grpc-go-adapter"),
		ProtoFile:      []*descriptorpb.FileDescriptorProto{descriptor},
	}
	gen, err := protogen.Options{}.New(request)
	if err != nil {
		t.Fatalf("protogen: %v", err)
	}
	for _, f := range gen.Files {
		if f.Generate {
			GenerateFile(gen, f, "devel", DefaultAdapterPackage)
		}
	}
	if got := len(gen.Response().File); got != 0 {
		t.Fatalf("generated %d files, want none", got)
	}
}
