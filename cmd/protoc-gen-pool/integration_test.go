package main_test

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// testProto is the proto file the plugin is run against.
const testProto = `syntax = "proto3";

package test;

option go_package = "./test";

message TestMessage {
  string name = 1;
  int32 id = 2;
}

message AnotherMessage {
  bool active = 1;
  string description = 2;
}`

// buildPlugin builds the plugin and returns the path of the binary.
func buildPlugin(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "protoc-gen-pool")
	cmd := exec.Command("go", "build", "-o", binary, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build the plugin: %v\n%s", err, out)
	}
	return binary
}

// TestIntegration runs the plugin through protoc and checks the pool file it
// generates.
func TestIntegration(t *testing.T) {
	if _, err := exec.LookPath("protoc"); err != nil {
		t.Skip("protoc is not available")
	}

	tempDir := t.TempDir()
	protoFilePath := filepath.Join(tempDir, "test.proto")
	if err := os.WriteFile(protoFilePath, []byte(testProto), 0o644); err != nil {
		t.Fatalf("write the proto file: %v", err)
	}

	pluginBinary := buildPlugin(t)

	outputDir := filepath.Join(tempDir, "output")
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		t.Fatalf("create the output directory: %v", err)
	}

	cmd := exec.Command("protoc",
		"--plugin=protoc-gen-pool="+pluginBinary,
		"--pool_out="+outputDir,
		"-I"+tempDir,
		"test.proto")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("protoc: %v\n%s", err, out)
	}

	// The plugin names its output after the proto file, so the pool file is
	// found by walking the output directory.
	var poolFile string
	err := filepath.WalkDir(outputDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".pb.pool.go") {
			poolFile = path
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk the output directory: %v", err)
	}
	if poolFile == "" {
		t.Fatalf("no pool file was generated in %s", outputDir)
	}

	content, err := os.ReadFile(poolFile)
	if err != nil {
		t.Fatalf("read the pool file: %v", err)
	}
	contentStr := string(content)

	// The pool file must hold the pool of every top level message.
	expectedElements := []string{
		"TestMessagePool",    // Pool variable for TestMessage
		"GetTestMessage",     // Get function for TestMessage
		"PutTestMessage",     // Put function for TestMessage
		"AnotherMessagePool", // Pool variable for AnotherMessage
		"GetAnotherMessage",  // Get function for AnotherMessage
		"PutAnotherMessage",  // Put function for AnotherMessage
		"sync.Pool",          // Uses sync.Pool
	}
	for _, expected := range expectedElements {
		if !strings.Contains(contentStr, expected) {
			t.Errorf("generated pool file missing expected element: %s", expected)
		}
	}
}

// TestPluginVersion checks that the plugin reports its version.
func TestPluginVersion(t *testing.T) {
	cmd := exec.Command(buildPlugin(t), "--version")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("run the plugin with --version: %v", err)
	}
	outputStr := string(out)
	if !strings.Contains(outputStr, "protoc-gen-pool") {
		t.Errorf("version output doesn't contain plugin name: %s", outputStr)
	}
	if !strings.Contains(outputStr, "v0.0.1") {
		t.Errorf("version output doesn't contain expected version: %s", outputStr)
	}
}
