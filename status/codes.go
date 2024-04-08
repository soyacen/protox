package status

import (
	"net/http"

	"google.golang.org/grpc/codes"
)

// ToHttpStatusCode returns the HTTP status code that matches the gRPC status
// code.
//
// The mapping follows the one of grpc-gateway. It is many to one: HTTP has
// fewer codes than gRPC, so several gRPC codes share an HTTP status.
//
//	400 ← InvalidArgument, FailedPrecondition, OutOfRange
//	409 ← AlreadyExists, Aborted
//	500 ← Unknown, Internal, DataLoss
func ToHttpStatusCode(code codes.Code) int {
	switch code {
	case codes.OK:
		return http.StatusOK
	case codes.Canceled:
		return 499
	case codes.Unknown:
		return http.StatusInternalServerError
	case codes.InvalidArgument:
		return http.StatusBadRequest
	case codes.DeadlineExceeded:
		return http.StatusGatewayTimeout
	case codes.NotFound:
		return http.StatusNotFound
	case codes.AlreadyExists:
		return http.StatusConflict
	case codes.PermissionDenied:
		return http.StatusForbidden
	case codes.ResourceExhausted:
		return http.StatusTooManyRequests
	case codes.FailedPrecondition:
		return http.StatusBadRequest
	case codes.Aborted:
		return http.StatusConflict
	case codes.OutOfRange:
		return http.StatusBadRequest
	case codes.Unimplemented:
		return http.StatusNotImplemented
	case codes.Internal:
		return http.StatusInternalServerError
	case codes.Unavailable:
		return http.StatusServiceUnavailable
	case codes.DataLoss:
		return http.StatusInternalServerError
	case codes.Unauthenticated:
		return http.StatusUnauthorized
	default:
		return http.StatusInternalServerError
	}
}

// ToGrpcStatusCode returns the gRPC status code that matches the HTTP status
// code.
//
// The mapping is the inverse of ToHttpStatusCode, but it cannot be exact: the
// gRPC codes that share an HTTP status are indistinguishable once the HTTP
// status is known, so every HTTP status maps back to one representative.
//
//	400 → InvalidArgument  (FailedPrecondition and OutOfRange share 400)
//	409 → AlreadyExists    (Aborted shares 409)
//	500 → Internal         (Unknown and DataLoss share 500)
//
// A status code that is not listed maps to codes.Unknown.
func ToGrpcStatusCode(code int) codes.Code {
	switch code {
	case http.StatusOK:
		return codes.OK
	case 499:
		return codes.Canceled
	case http.StatusRequestTimeout:
		return codes.DeadlineExceeded
	case http.StatusBadRequest:
		return codes.InvalidArgument
	case http.StatusGatewayTimeout:
		return codes.DeadlineExceeded
	case http.StatusNotFound:
		return codes.NotFound
	case http.StatusConflict:
		return codes.AlreadyExists
	case http.StatusForbidden:
		return codes.PermissionDenied
	case http.StatusTooManyRequests:
		return codes.ResourceExhausted
	case http.StatusNotImplemented:
		return codes.Unimplemented
	case http.StatusInternalServerError:
		return codes.Internal
	case http.StatusBadGateway:
		return codes.Unavailable
	case http.StatusServiceUnavailable:
		return codes.Unavailable
	case http.StatusUnauthorized:
		return codes.Unauthenticated
	default:
		return codes.Unknown
	}
}
