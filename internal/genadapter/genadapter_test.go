package genadapter

import (
	"os"
	"strconv"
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

	"github.com/soyacen/grpc-go-adapter/internal/plugin"
)

// TestGenerateMatchesCommittedExample regenerates the committed example from
// its compiled descriptor, without invoking protoc, and compares the result.
func TestGenerateMatchesCommittedExample(t *testing.T) {
	const (
		protoPath    = "examples/order/order.proto"
		modulePath   = "github.com/soyacen/grpc-go-adapter"
		wantFilename = "examples/order/orderpb/order.pb.adapter.go"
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
		if !f.Generate || !HasServices(f) {
			continue
		}
		g := gen.NewGeneratedFile(plugin.FileName(f, "adapter"), f.GoImportPath)
		Generate(gen, g, f, Config{Version: "devel", RuntimePackage: DefaultAdapterPackage})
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

// TestStreamIndexFollowsTheStreamingMethods pins the index a streaming method
// has inside the Streams slice of the service descriptor of protoc-gen-go-grpc.
// That slice holds the streaming methods of the service in the order they are
// declared, so a unary method in between must not shift the index.
func TestStreamIndexFollowsTheStreamingMethods(t *testing.T) {
	descriptor := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("streams.proto"),
		Package: proto.String("streams"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("example.com/streams"),
		},
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Request")},
			{Name: proto.String("Response")},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{{
			Name: proto.String("Streamer"),
			Method: []*descriptorpb.MethodDescriptorProto{
				{
					Name:       proto.String("Unary"),
					InputType:  proto.String(".streams.Request"),
					OutputType: proto.String(".streams.Response"),
				},
				{
					Name:            proto.String("Down"),
					InputType:       proto.String(".streams.Request"),
					OutputType:      proto.String(".streams.Response"),
					ServerStreaming: proto.Bool(true),
				},
				{
					Name:            proto.String("Up"),
					InputType:       proto.String(".streams.Request"),
					OutputType:      proto.String(".streams.Response"),
					ClientStreaming: proto.Bool(true),
				},
				{
					Name:            proto.String("Both"),
					InputType:       proto.String(".streams.Request"),
					OutputType:      proto.String(".streams.Response"),
					ClientStreaming: proto.Bool(true),
					ServerStreaming: proto.Bool(true),
				},
			},
		}},
	}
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
		if !f.Generate {
			continue
		}
		g := gen.NewGeneratedFile(plugin.FileName(f, "adapter"), f.GoImportPath)
		Generate(gen, g, f, Config{Version: "devel", RuntimePackage: DefaultAdapterPackage})
	}
	response := gen.Response()
	if len(response.File) != 1 {
		t.Fatalf("generated %d files, want 1", len(response.File))
	}
	content := response.File[0].GetContent()

	for i, method := range []string{"Down", "Up", "Both"} {
		want := "&Streamer_ServiceDesc.Streams[" + strconv.Itoa(i) + "]"
		if !strings.Contains(content, want) {
			t.Errorf("the adapter of %s does not refer to %s", method, want)
		}
	}
	if got := strings.Count(content, ".Streams["); got != 3 {
		t.Errorf("the adapter refers to %d stream descriptors, want 3", got)
	}
}

// TestUnexport checks that the first letter of a name is turned into a lower
// case one, whatever the letter is.
func TestUnexport(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{name: "OrderService", want: "orderService"},
		{name: "X", want: "x"},
		{name: "Écho", want: "écho"},
	}
	for _, tc := range tests {
		if got := unexport(tc.name); got != tc.want {
			t.Errorf("unexport(%q) = %q, want %q", tc.name, got, tc.want)
		}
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

// TestHasServicesSkipsFilesWithoutServices keeps the plugin from emitting an
// empty file for message-only protos.
func TestHasServicesSkipsFilesWithoutServices(t *testing.T) {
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
		if f.Generate && HasServices(f) {
			t.Fatal("HasServices: got true, want false for a file without services")
		}
	}
}
