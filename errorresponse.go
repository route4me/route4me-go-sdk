package route4me

import "strconv"

// ErrorResponse contains the error messages returned by the API.
type ErrorResponse struct {
	Errors []string `json:"errors"`
}

// HTTPError retains a complete non-200 response from Client.DoWithHTTPError.
// Body contains the original bytes and may include sensitive data. Error
// reports only the HTTP status.
type HTTPError struct {
	StatusCode int
	Body       []byte
}

func (err *HTTPError) Error() string {
	return "route4me: HTTP status " + strconv.Itoa(err.StatusCode)
}

// Unwrap lets callers check errors.Is(err, InvalidStatusCode).
func (err *HTTPError) Unwrap() error { return InvalidStatusCode }
