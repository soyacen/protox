package adapter

import (
	"reflect"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// copyMessage copies src into dst, mimicking a gRPC codec unmarshalling a
// received message into the caller's message.
//
// A protobuf message is copied field by field, so that the caller owns the
// message it receives and the sender stays free to reuse the one it handed
// over. Any other message is copied by value.
func copyMessage(dst, src any) error {
	if dstMsg, ok := dst.(proto.Message); ok {
		srcMsg, ok := src.(proto.Message)
		if !ok || reflect.TypeOf(dst) != reflect.TypeOf(src) {
			return status.Errorf(codes.Internal, "grpc-go-adapter: cannot copy %T into %T", src, dst)
		}
		proto.Reset(dstMsg)
		proto.Merge(dstMsg, srcMsg)
		return nil
	}
	dstVal, srcVal := reflect.ValueOf(dst), reflect.ValueOf(src)
	if !dstVal.IsValid() || !srcVal.IsValid() || dstVal.Kind() != reflect.Pointer || dstVal.Type() != srcVal.Type() {
		return status.Errorf(codes.Internal, "grpc-go-adapter: cannot copy %T into %T", src, dst)
	}
	dstVal.Elem().Set(srcVal.Elem())
	return nil
}
