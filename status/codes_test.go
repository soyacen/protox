package status

import (
	"net/http"
	"testing"

	"google.golang.org/grpc/codes"
)

func TestToHttpStatusCode(t *testing.T) {
	tests := []struct {
		code codes.Code
		want int
	}{
		{code: codes.OK, want: http.StatusOK},
		{code: codes.Canceled, want: 499},
		{code: codes.Unknown, want: http.StatusInternalServerError},
		{code: codes.InvalidArgument, want: http.StatusBadRequest},
		{code: codes.DeadlineExceeded, want: http.StatusGatewayTimeout},
		{code: codes.NotFound, want: http.StatusNotFound},
		{code: codes.AlreadyExists, want: http.StatusConflict},
		{code: codes.PermissionDenied, want: http.StatusForbidden},
		{code: codes.ResourceExhausted, want: http.StatusTooManyRequests},
		{code: codes.FailedPrecondition, want: http.StatusBadRequest},
		{code: codes.Aborted, want: http.StatusConflict},
		{code: codes.OutOfRange, want: http.StatusBadRequest},
		{code: codes.Unimplemented, want: http.StatusNotImplemented},
		{code: codes.Internal, want: http.StatusInternalServerError},
		{code: codes.Unavailable, want: http.StatusServiceUnavailable},
		{code: codes.DataLoss, want: http.StatusInternalServerError},
		{code: codes.Unauthenticated, want: http.StatusUnauthorized},
		{code: codes.Code(100), want: http.StatusInternalServerError},
	}
	for _, tc := range tests {
		if got := ToHttpStatusCode(tc.code); got != tc.want {
			t.Errorf("ToHttpStatusCode(%v) = %d, want %d", tc.code, got, tc.want)
		}
	}
}

func TestToGrpcStatusCode(t *testing.T) {
	tests := []struct {
		status int
		want   codes.Code
	}{
		{status: http.StatusOK, want: codes.OK},
		{status: 499, want: codes.Canceled},
		{status: http.StatusRequestTimeout, want: codes.DeadlineExceeded},
		{status: http.StatusBadRequest, want: codes.InvalidArgument},
		{status: http.StatusGatewayTimeout, want: codes.DeadlineExceeded},
		{status: http.StatusNotFound, want: codes.NotFound},
		{status: http.StatusConflict, want: codes.AlreadyExists},
		{status: http.StatusForbidden, want: codes.PermissionDenied},
		{status: http.StatusTooManyRequests, want: codes.ResourceExhausted},
		{status: http.StatusNotImplemented, want: codes.Unimplemented},
		{status: http.StatusInternalServerError, want: codes.Internal},
		{status: http.StatusBadGateway, want: codes.Unavailable},
		{status: http.StatusServiceUnavailable, want: codes.Unavailable},
		{status: http.StatusUnauthorized, want: codes.Unauthenticated},
		{status: http.StatusTeapot, want: codes.Unknown},
	}
	for _, tc := range tests {
		if got := ToGrpcStatusCode(tc.status); got != tc.want {
			t.Errorf("ToGrpcStatusCode(%d) = %v, want %v", tc.status, got, tc.want)
		}
	}
}

// TestStatusCodeRoundTrip checks that the mapping back and forth is stable:
// the gRPC code of an HTTP status maps onto the same HTTP status.
func TestStatusCodeRoundTrip(t *testing.T) {
	codes := []codes.Code{
		codes.OK,
		codes.Canceled,
		codes.Unknown,
		codes.InvalidArgument,
		codes.DeadlineExceeded,
		codes.NotFound,
		codes.AlreadyExists,
		codes.PermissionDenied,
		codes.ResourceExhausted,
		codes.FailedPrecondition,
		codes.Aborted,
		codes.OutOfRange,
		codes.Unimplemented,
		codes.Internal,
		codes.Unavailable,
		codes.DataLoss,
		codes.Unauthenticated,
	}
	for _, code := range codes {
		httpStatus := ToHttpStatusCode(code)
		grpcCode := ToGrpcStatusCode(httpStatus)
		if got := ToHttpStatusCode(grpcCode); got != httpStatus {
			t.Errorf("the round trip of %v changed the HTTP status: %d -> %v -> %d", code, httpStatus, grpcCode, got)
		}
	}
}
