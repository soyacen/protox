// Package plugin provides the skeleton shared by the protoc plugins of this
// repository.
//
// Every plugin assembles the same command line, reports its version the same
// way and emits one file per input proto. What distinguishes the plugins lives
// in their configuration: the name that identifies the generated file, the
// version, the generator parameters and the code that writes the file.
package plugin

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Config describes a protoc plugin.
type Config struct {
	// Name is the short name of the plugin. It becomes the suffix of the
	// generated file names, see FileName.
	Name string

	// Version is the version of the plugin. Run reports it with a "v"
	// prefix, so the version itself is stored without one.
	Version string

	// Params registers the generator parameters of the plugin. It receives
	// the flag set that collects the parameters protoc sends along with the
	// code generator request.
	Params func(fs *flag.FlagSet)

	// StripForEditionsDiff enables the experimental stripping of the
	// non-functional parts of the generated code, so that a proto2 or proto3
	// file can be compared with its editions equivalent. It stays nil for
	// the plugins that do not take part in the experiment.
	StripForEditionsDiff *bool

	// Features declares the protobuf features the plugin supports.
	Features uint64

	// EditionsMin and EditionsMax declare the editions the plugin supports.
	// They are ignored when EditionsMax is the unknown edition.
	EditionsMin descriptorpb.Edition
	EditionsMax descriptorpb.Edition

	// ShouldGenerate reports whether the plugin emits a file for the given
	// proto file. A nil value means that every input file is generated.
	ShouldGenerate func(file *protogen.File) bool

	// Generate writes the content of the generated file. Run has already
	// created the file with the name derived from Name.
	Generate func(gen *protogen.Plugin, g *protogen.GeneratedFile, file *protogen.File)
}

// Run parses the command line and runs the plugin.
func Run(cfg Config) {
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Print(VersionLine(filepath.Base(os.Args[0]), cfg.Version))
		return
	}

	// The generator parameters reach the plugin inside the code generator
	// request, not on the command line, so they get their own flag set.
	params := flag.NewFlagSet(filepath.Base(os.Args[0]), flag.ContinueOnError)
	if cfg.Params != nil {
		cfg.Params(params)
	}

	options := protogen.Options{
		ParamFunc:                    params.Set,
		InternalStripForEditionsDiff: cfg.StripForEditionsDiff,
	}
	options.Run(func(gen *protogen.Plugin) error {
		gen.SupportedFeatures = cfg.Features
		if cfg.EditionsMax != descriptorpb.Edition_EDITION_UNKNOWN {
			gen.SupportedEditionsMinimum = cfg.EditionsMin
			gen.SupportedEditionsMaximum = cfg.EditionsMax
		}
		for _, file := range gen.Files {
			if !file.Generate {
				continue
			}
			if cfg.ShouldGenerate != nil && !cfg.ShouldGenerate(file) {
				continue
			}
			g := gen.NewGeneratedFile(FileName(file, cfg.Name), file.GoImportPath)
			cfg.Generate(gen, g, file)
		}
		return nil
	})
}

// FileName returns the name of the file that the plugin generates for file.
//
// All plugins of this repository name their output the same way:
// <proto prefix>.pb.<plugin name>.go. The name is derived from the proto file
// and the short name of the plugin, so it never needs a special case.
func FileName(file *protogen.File, plugin string) string {
	return file.GeneratedFilenamePrefix + ".pb." + plugin + ".go"
}

// VersionLine returns the line a plugin prints for --version.
func VersionLine(name, version string) string {
	return fmt.Sprintf("%s v%s\n", name, version)
}
