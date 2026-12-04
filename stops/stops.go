package stops

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// BaseURL is the published OA stop-detection host.
const BaseURL = "https://oa.route4me.com"

// Service submits stop-detection requests using the configured OA API key.
// Construction makes no authentication or provider requests.
type Service struct {
	Client *route4me.Client
}

// NewService selects the OA host and default timeout.
func NewService(apiKey string) *Service {
	return NewServiceWithOptions(apiKey, route4me.DefaultTimeout, BaseURL)
}

// NewServiceWithOptions uses the supplied host and HTTP timeout.
func NewServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *Service {
	return &Service{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// Response retains the HTTP status, independent response headers and raw bytes.
// A 2xx status indicates HTTP success only; the caller may decode Body to read
// the stops result. Other statuses return this response with InvalidStatusCode.
// A read failure returns the partial response and an error preserving its cause.
type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

type requestError struct{ cause error }

func (err *requestError) Error() string { return "stops: OA request failed" }
func (err *requestError) Unwrap() error { return err.cause }
func (err *requestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

// Detect sends POST /api/v1/stops/detect with api_key as the only query
// parameter and the supplied JSON object as its body. The published payload
// contains vehicle_median_int, max_distance and trace; trace contains ordered
// numeric tuples. No additional payload wrapper, provider credentials, default
// algorithm values or format query is added. The service validates the fields.
//
// Parameters are copied and sent without numeric conversion. This preserves
// tuple order, exact numeric text, explicit zero and empty arrays/objects.
// The published response contains stops with index, point, timestamp,
// timestamp_next and stop_duration. Body remains undecoded to preserve those
// values and any additional metadata, including on an unsuccessful response.
//
// The configured transport and timeout are retained. A private client copy
// refuses redirects so the SDK does not replay the request; the caller's
// redirect policy is unchanged. There is no login, retry or provider fallback.
func (s *Service) Detect(params json.RawMessage) (*Response, error) {
	trimmed := bytes.TrimSpace(params)
	if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(trimmed) {
		return nil, errors.New("stops: detection parameters must be a JSON object")
	}
	if s.Client.APIKey == "" {
		return nil, errors.New("stops: OA API key is required")
	}
	body := append([]byte(nil), params...)
	request, err := http.NewRequest(http.MethodPost, s.Client.BaseURL+"/api/v1/stops/detect", bytes.NewReader(body))
	if err != nil {
		return nil, &requestError{cause: err}
	}
	request.URL.RawQuery = url.Values{"api_key": {s.Client.APIKey}}.Encode()
	request.Header.Set("Content-Type", "application/json")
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
