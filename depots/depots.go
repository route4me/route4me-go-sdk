package depots

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// BaseURL is the published Route4Me OA depot API host.
const BaseURL = "https://oa.route4me.com"

// Service reads OA depots separately from address-book or optimization depots.
// Constructing a service performs no authentication or other network request.
type Service struct {
	Client *route4me.Client
}

// NewService creates an OA depot service with the default host and timeout.
func NewService(apiKey string) *Service {
	return NewServiceWithOptions(apiKey, route4me.DefaultTimeout, BaseURL)
}

// NewServiceWithOptions selects a custom API host and HTTP timeout.
func NewServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *Service {
	return &Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// ListOptions selects the optional algorithm filter. Nil omits algo_id; a
// non-nil pointer sends its exact string, including empty or zero-like values.
type ListOptions struct {
	AlgorithmID *string
}

// Response retains the actual status, copied headers and unchanged body bytes.
// This preserves depot/job IDs, coordinates, metadata and unknown fields without
// assuming identical schemas for depot, job, list and download responses. The body
// can contain account data and should not be logged. A 2xx status is an HTTP
// success, not an inferred application result. Other statuses return the
// response with route4me.InvalidStatusCode. A read failure returns partial bytes
// with the read error. Empty and non-JSON bodies are retained without decoding.
type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// Get reads GET /api/v1/depot/{depot_id}. Empty IDs and dot path segments are
// rejected before transport. Other IDs are escaped as one path segment.
func (s *Service) Get(id string) (*Response, error) {
	if id == "" || id == "." || id == ".." {
		return nil, errors.New("depots: depot ID is required")
	}
	return s.read("/api/v1/depot/"+url.PathEscape(id), nil)
}

// List reads GET /api/v1/depot/ for the required member ID and optional algorithm
// filter. IDs are strings, preserving leading zeros and arbitrary precision.
// A nil options pointer omits the algorithm filter. Empty member IDs are rejected.
func (s *Service) List(memberID string, options *ListOptions) (*Response, error) {
	if memberID == "" {
		return nil, errors.New("depots: member ID is required")
	}
	query := url.Values{"member_id": {memberID}}
	if options != nil && options.AlgorithmID != nil {
		query.Set("algo_id", *options.AlgorithmID)
	}
	return s.read("/api/v1/depot/", query)
}

type requestError struct{ cause error }

func (err *requestError) Error() string { return "depots: OA request failed" }
func (err *requestError) Unwrap() error { return err.cause }
func (err *requestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

// Reads use the caller's transport and timeout through a private client copy.
// Redirects are returned to the caller; there are no probes, retries or logins.
func (s *Service) read(path string, query url.Values) (*Response, error) {
	if s.Client.APIKey == "" {
		return nil, errors.New("depots: OA API key is required")
	}
	request, err := http.NewRequest(http.MethodGet, s.Client.BaseURL+path, nil)
	if err != nil {
		return nil, &requestError{cause: err}
	}
	if query == nil {
		query = url.Values{}
	}
	query.Set("api_key", s.Client.APIKey)
	request.URL.RawQuery = query.Encode()
	request.Header.Set("Accept", "application/json")
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &requestError{cause: err}
	}
	defer response.Body.Close()
	result := &Response{StatusCode: response.StatusCode, Header: response.Header.Clone()}
	result.Body, err = io.ReadAll(response.Body)
	if err != nil {
		return result, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return result, route4me.InvalidStatusCode
	}
	return result, nil
}
