package client

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/scaleway/scaleway-sdk-go/scw"
)

var (
	// ErrNoItemFound is returned when trying to find a resource that does not exist.
	ErrNoItemFound = errors.New("no item found")
	// ErrTooManyItemsFound is returned when trying to find a resource but more than one are found.
	ErrTooManyItemsFound = errors.New("expected to find only one item")
	// ErrZoneNotServed is returned when a zone is not served by a product API.
	ErrZoneNotServed = errors.New("zone is not served")
)

func IsZoneNotServedError(err error) bool {
	return errors.Is(err, ErrZoneNotServed)
}

// zoneNotServedError is a zone validation error that matches ErrZoneNotServed
// with errors.Is, while keeping its own detailed message.
type zoneNotServedError struct {
	msg string
}

func newZoneNotServedError(format string, args ...any) error {
	return &zoneNotServedError{msg: fmt.Sprintf(format, args...)}
}

func (e *zoneNotServedError) Error() string {
	return e.msg
}

func (e *zoneNotServedError) Is(target error) bool {
	return target == ErrZoneNotServed
}

// IsForbiddenError returns true if err is an HTTP 403 error.
func IsForbiddenError(err error) bool {
	var respError *scw.ResponseError
	if !errors.As(err, &respError) {
		return false
	}

	return respError.StatusCode == http.StatusForbidden
}

// IsNotFoundError returns true if err is an HTTP 404 error or ErrNoItemFound.
func IsNotFoundError(err error) bool {
	if errors.Is(err, ErrNoItemFound) {
		return true
	}

	var notFoundError *scw.ResourceNotFoundError
	return errors.As(err, &notFoundError)
}

// IsPreconditionFailedError returns true if err is a PreconditionFailedError.
func IsPreconditionFailedError(err error) bool {
	var preconditionFailedError *scw.PreconditionFailedError
	return errors.As(err, &preconditionFailedError)
}

// isRejectedRequestError returns true if err is an error of the API rejecting the request.
func isRejectedRequestError(err error) bool {
	var (
		notFoundError       *scw.ResourceNotFoundError
		invalidArgumentsErr *scw.InvalidArgumentsError
		respError           *scw.ResponseError
	)

	switch {
	case errors.As(err, &notFoundError), errors.As(err, &invalidArgumentsErr):
		return true
	case errors.As(err, &respError):
		return respError.StatusCode >= http.StatusBadRequest && respError.StatusCode < http.StatusInternalServerError
	default:
		return false
	}
}

func newCallError(method string, err error) error {
	return fmt.Errorf("error occurred while calling %s: %w", method, err)
}
