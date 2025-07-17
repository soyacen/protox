package protogenx

import (
	"slices"

	"google.golang.org/protobuf/compiler/protogen"
)

// AnyEnum reports whether the proto file declares an enum that satisfies pred.
func AnyEnum(file *protogen.File, pred func(*protogen.Enum) bool) bool {
	return slices.ContainsFunc(file.Enums, pred)
}
