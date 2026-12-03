package route4me

// ErrorResponse contains the error messages returned by the API.
type ErrorResponse struct {
	Errors []string `json:"errors"`
}
