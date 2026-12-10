package igaming

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
)

var (
	// ErrContentType indicates an unexpected or malformed response media type.
	ErrContentType = errors.New("unexpected response content type")
	// ErrResponseTooLarge indicates that the decoded body exceeded its limit.
	ErrResponseTooLarge = errors.New("response body exceeds size limit")
	// ErrInvalidJSON indicates invalid JSON or a violation of the response schema.
	ErrInvalidJSON = errors.New("invalid JSON response")
)

// ResponseValidationError reports an invalid response without exposing its contents.
type ResponseValidationError struct{ reason string }

// Error describes a response validation failure.
func (e *ResponseValidationError) Error() string {
	return "igaming: invalid response: " + e.reason
}

// Unwrap returns ErrInvalidJSON.
func (e *ResponseValidationError) Unwrap() error { return ErrInvalidJSON }

// ValidationError identifies a client configuration or request validation failure.
type ValidationError struct {
	Field  string
	Reason string
}

// Error describes the invalid field without including its value.
func (e *ValidationError) Error() string { return fmt.Sprintf("igaming: %s %s", e.Field, e.Reason) }

// APIError reports an unexpected HTTP status and an optional error reading the body.
type APIError struct {
	StatusCode int
	cause      error
}

// Error describes the HTTP status without exposing the response body.
func (e *APIError) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("igaming: HTTP %d: %v", e.StatusCode, e.cause)
	}
	return fmt.Sprintf("igaming: HTTP %d", e.StatusCode)
}

// Unwrap returns the error encountered reading the bounded error response, if any.
func (e *APIError) Unwrap() error { return e.cause }

// NetworkError reports a failed HTTP exchange or response read.
type NetworkError struct{ cause error }

// Error describes a failed network operation without exposing request data.
func (e *NetworkError) Error() string { return "igaming: HTTP exchange failed" }

// Unwrap returns a safe standard-library sentinel for recognized error categories.
func (e *NetworkError) Unwrap() error { return e.cause }

// Timeout reports whether the exchange exceeded a deadline or timed out.
func (e *NetworkError) Timeout() bool {
	return e.cause == context.DeadlineExceeded || e.cause == os.ErrDeadlineExceeded
}

// Temporary reports false. The client makes no decision about retryability.
func (e *NetworkError) Temporary() bool { return false }

func exchangeError(ctx context.Context, err error) *NetworkError {
	// Transport errors may contain a caller-supplied cancellation cause.
	if ctxErr := ctx.Err(); ctxErr != nil {
		err = ctxErr
	}
	return newNetworkError(err)
}

func newNetworkError(err error) *NetworkError {
	// Keep only fixed sentinels, even when the original error wraps one.
	switch {
	case errors.Is(err, context.Canceled):
		return &NetworkError{context.Canceled}
	case errors.Is(err, context.DeadlineExceeded):
		return &NetworkError{context.DeadlineExceeded}
	case errors.Is(err, io.ErrUnexpectedEOF):
		return &NetworkError{io.ErrUnexpectedEOF}
	case errors.Is(err, io.EOF):
		return &NetworkError{io.EOF}
	}
	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() {
		return &NetworkError{os.ErrDeadlineExceeded}
	}
	return &NetworkError{}
}
