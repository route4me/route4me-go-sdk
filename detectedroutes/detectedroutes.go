package detectedroutes

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// BaseURL is the published Route4Me OA audit API host.
const BaseURL = "https://oa.route4me.com"

// Service reads detected routes for OA members. Construction performs no
// authentication exchange, route detection or other network request.
type Service struct {
	Client *route4me.Client
}

// NewService selects the default OA host and HTTP timeout.
func NewService(apiKey string) *Service {
	return NewServiceWithOptions(apiKey, route4me.DefaultTimeout, BaseURL)
}

// NewServiceWithOptions selects a custom host and HTTP timeout.
func NewServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *Service {
	return &Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// Query selects timestamp_from and timestamp_to without numeric conversion.
// Nil fields are omitted by Get; List requires both fields. Non-nil zero values
// are sent. Member IDs and timestamps must be signed decimal JSON integer tokens:
// fractions, exponents, whitespace and leading zeros are rejected. Integer
// width is unrestricted; no date conversion, range or ordering rule is imposed.
type Query struct {
	TimestampFrom *json.Number
	TimestampTo   *json.Number
}

// Response retains the actual status, copied headers and unchanged body bytes.
// Both published responses contain a data array, including the single-route
// lookup. No row is silently selected and no response schema is forced, so
// exact numbers, optional values and unknown fields remain available to callers.
// A 2xx status means HTTP success only. Other statuses return the response with
// route4me.InvalidStatusCode; read failures retain partial bytes and their cause.
// Responses may contain account data and should not be logged indiscriminately.
type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// Get reads /api/v1/audit/members/{member_id}/detected-routes/{internal_route_id}.
// The schema permits omitted timestamps, so a nil query sends neither bound.
// Member IDs are exact decimal integers as described by Query, without width
// limits. The internal route ID is an opaque string, as in the published request
// and response. It is escaped as one path segment; empty/dot-only IDs are rejected.
func (s *Service) Get(memberID json.Number, internalRouteID string, query *Query) (*Response, error) {
	member, err := integerText(memberID)
	if err != nil {
		return nil, err
	}
	if internalRouteID == "" || internalRouteID == "." || internalRouteID == ".." {
		return nil, errors.New("detectedroutes: internal route ID is required")
	}
	return s.read("/api/v1/audit/members/"+member+"/detected-routes/"+url.PathEscape(internalRouteID), query)
}

// List reads /api/v1/audit/members/{member_id}/detected-routes. Both timestamp
// bounds are required by the published list schema. Zero is an explicit bound.
// The response is returned without pagination, detection or follow-up requests.
func (s *Service) List(memberID json.Number, query *Query) (*Response, error) {
	member, err := integerText(memberID)
	if err != nil {
		return nil, err
	}
	if query == nil || query.TimestampFrom == nil || query.TimestampTo == nil {
		return nil, errors.New("detectedroutes: both timestamp bounds are required for listing")
	}
	return s.read("/api/v1/audit/members/"+member+"/detected-routes", query)
}

func integerText(value json.Number) (string, error) {
	text := value.String()
	start := 0
	if len(text) > 0 && text[0] == '-' {
		start = 1
	}
	if start == len(text) || (text[start] == '0' && len(text)-start > 1) {
		return "", errors.New("detectedroutes: expected a decimal integer")
	}
	for i := start; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			return "", errors.New("detectedroutes: expected a decimal integer")
		}
	}
	return text, nil
}

type requestError struct{ cause error }

func (err *requestError) Error() string { return "detectedroutes: OA request failed" }
func (err *requestError) Unwrap() error { return err.cause }
func (err *requestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

// A private client copy retains the configured transport and timeout, refusing
// redirects without changing the caller's policy. The SDK adds no retry or login.
func (s *Service) read(path string, query *Query) (*Response, error) {
	if s.Client.APIKey == "" {
		return nil, errors.New("detectedroutes: OA API key is required")
	}
	values := url.Values{"api_key": {s.Client.APIKey}}
	if query != nil {
		for name, value := range map[string]*json.Number{"timestamp_from": query.TimestampFrom, "timestamp_to": query.TimestampTo} {
			if value != nil {
				text, err := integerText(*value)
				if err != nil {
					return nil, err
				}
				values.Set(name, text)
			}
		}
	}
	request, err := http.NewRequest(http.MethodGet, s.Client.BaseURL+path, nil)
	if err != nil {
		return nil, &requestError{cause: err}
	}
	request.URL.RawQuery = values.Encode()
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
		return result, &requestError{cause: err}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return result, route4me.InvalidStatusCode
	}
	return result, nil
}
