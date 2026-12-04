package routing

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// V5BaseURL is the published host and base path for API v5 routes.
const V5BaseURL = "https://wh.route4me.com/modules"

// V5Service provides API v5 route resources. Legacy v4 methods remain on Service.
type V5Service struct {
	Client *route4me.Client
}

// NewV5Service creates a route service with the API v5 host and default timeout.
func NewV5Service(apiKey string) *V5Service {
	return NewV5ServiceWithOptions(apiKey, route4me.DefaultTimeout, V5BaseURL)
}

// NewV5ServiceWithOptions uses the supplied timeout and base URL.
func NewV5ServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *V5Service {
	return &V5Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// v5JSONRequest sends a request with query-key authentication and no default
// format parameter. The caller owns query and payload. Redirects are returned
// as errors so the configured client cannot replay a write on another endpoint.
func (s *V5Service) v5JSONRequest(method, path string, query url.Values, payload []byte) ([]byte, error) {
	var reader io.Reader
	if payload != nil {
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequest(method, s.Client.BaseURL+path, reader)
	if err != nil {
		return nil, err
	}
	if len(query) == 0 {
		req.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey)
	} else {
		query.Set("api_key", s.Client.APIKey)
		req.URL.RawQuery = query.Encode()
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		var requestErr *url.Error
		if errors.As(err, &requestErr) {
			return nil, requestErr.Err
		}
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("routing: HTTP status %d: %w", resp.StatusCode, route4me.InvalidStatusCode)
	}
	return body, nil
}
