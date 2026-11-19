package dto4videostreaming

import (
	"errors"
	"fmt"
)

// Error is a fixed, client-safe error code. Wrapped details (fmt %w) never
// reach a client: the API answers with Code only.
type Error struct {
	Code   string
	Status int // HTTP status the API answers with
}

func (e *Error) Error() string { return e.Code }

// The fixed error codes. The go-live ones (channel_not_linked,
// channel_not_found, stream_key_unreadable) are the codes of lane contract §3.
var (
	ErrBadRequest          = &Error{Code: "bad_request", Status: 400}
	ErrUnauthorized        = &Error{Code: "unauthorized", Status: 401}
	ErrForbidden           = &Error{Code: "forbidden", Status: 403}
	ErrNotFound            = &Error{Code: "not_found", Status: 404}
	ErrChannelNotFound     = &Error{Code: "channel_not_found", Status: 404}
	ErrChannelNotLinked    = &Error{Code: "channel_not_linked", Status: 409}
	ErrChannelNotVerified  = &Error{Code: "channel_not_verified", Status: 409}
	ErrAlreadyVerified     = &Error{Code: "channel_already_verified", Status: 409}
	ErrClaimNotFound       = &Error{Code: "claim_not_found", Status: 409}
	ErrClaimExpired        = &Error{Code: "claim_expired", Status: 409}
	ErrCodeNotInChannel    = &Error{Code: "code_not_in_description", Status: 409}
	ErrLimitReached        = &Error{Code: "limit_reached", Status: 409}
	ErrLastOwner           = &Error{Code: "last_owner", Status: 409}
	ErrBackgroundInvalid   = &Error{Code: "background_invalid", Status: 422}
	ErrStreamKeyUnreadable = &Error{Code: "stream_key_unreadable", Status: 409}
	ErrYouTubeUnavailable  = &Error{Code: "youtube_unavailable", Status: 503}
	ErrUnavailable         = &Error{Code: "unavailable", Status: 503}
)

// Invalid wraps ErrBadRequest with a server-side reason.
func Invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrBadRequest, fmt.Sprintf(format, args...))
}

// CodeOf returns the fixed Error of err, or ErrUnavailable for anything else
// (a store or cipher failure never reaches a client verbatim).
func CodeOf(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return ErrUnavailable
}
