package plugin

import (
	"testing"

	"google.golang.org/protobuf/compiler/protogen"
)

// TestFileName pins the naming rule the plugins share: the output of a proto
// file is named after the proto file and the short name of the plugin.
func TestFileName(t *testing.T) {
	tests := []struct {
		prefix string
		plugin string
		want   string
	}{
		{prefix: "order/orderpb/order", plugin: "adapter", want: "order/orderpb/order.pb.adapter.go"},
		{prefix: "order/orderpb/order", plugin: "pool", want: "order/orderpb/order.pb.pool.go"},
		{prefix: "examples/status/status/status", plugin: "status", want: "examples/status/status/status.pb.status.go"},
	}
	for _, tc := range tests {
		file := &protogen.File{GeneratedFilenamePrefix: tc.prefix}
		if got := FileName(file, tc.plugin); got != tc.want {
			t.Errorf("FileName(%q, %q) = %q, want %q", tc.prefix, tc.plugin, got, tc.want)
		}
	}
}

// TestVersionLine pins the format the plugins report their version in.
func TestVersionLine(t *testing.T) {
	tests := []struct {
		name    string
		version string
		want    string
	}{
		{name: "protoc-gen-adapter", version: "0.1.0", want: "protoc-gen-adapter v0.1.0\n"},
		{name: "protoc-gen-pool", version: "0.0.1", want: "protoc-gen-pool v0.0.1\n"},
		{name: "protoc-gen-status", version: "0.0.3", want: "protoc-gen-status v0.0.3\n"},
	}
	for _, tc := range tests {
		if got := VersionLine(tc.name, tc.version); got != tc.want {
			t.Errorf("VersionLine(%q, %q) = %q, want %q", tc.name, tc.version, got, tc.want)
		}
	}
}
