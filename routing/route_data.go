package routing

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/route4me/route4me-go-sdk"
)

// OABaseURL is the published OA route-data proxy host.
const OABaseURL = "https://oa.route4me.com"

// OAService reads route-data proxy resources separately from Service and
// V5Service. It uses the published api_key query authentication; alternative
// schema authentication modes are not selected automatically.
type OAService struct {
	Client *route4me.Client
}

// NewOAService selects the OA host and default timeout without making requests.
func NewOAService(apiKey string) *OAService {
	return NewOAServiceWithOptions(apiKey, route4me.DefaultTimeout, OABaseURL)
}

// NewOAServiceWithOptions selects a custom host and timeout without requests.
func NewOAServiceWithOptions(apiKey string, timeout time.Duration, baseURL string) *OAService {
	return &OAService{Client: route4me.NewClientWithOptions(apiKey, timeout, baseURL)}
}

// RouteDataResponse retains the actual HTTP status, copied headers and unchanged
// body. The three resources have different response shapes; raw bytes preserve
// IDs, coordinates, metadata and unknown fields without numeric conversion.
// Empty or non-JSON bodies are retained. A 2xx status is HTTP success, not an
// inferred application result. Other statuses return the response together with
// route4me.InvalidStatusCode. Read failures retain partial bytes and their cause.
type RouteDataResponse struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// GetRouteData reads /api/v1/route-data-proxy/{route_id}. The published response
// is a route object. This is distinct from the legacy Service.GetRoute endpoint.
func (s *OAService) GetRouteData(routeID string) (*RouteDataResponse, error) {
	return s.readRouteData("", routeID)
}

// GetActualRouteData reads /api/v1/route-data-proxy/actual/{analyzed_route_id}.
// It takes an analyzed-route ID, not a regular route ID. The published response
// contains actual addresses, vehicle information and track/summary fields.
func (s *OAService) GetActualRouteData(analyzedRouteID string) (*RouteDataResponse, error) {
	return s.readRouteData("actual/", analyzedRouteID)
}

// GetCombinedRouteData reads /api/v1/route-data-proxy/combined/{analyzed_route_id}.
// It takes an analyzed-route ID. The published response has data and metadata;
// the data includes routes, depots, vehicle information and savings. No links
// are followed and no additional resources are fetched.
func (s *OAService) GetCombinedRouteData(analyzedRouteID string) (*RouteDataResponse, error) {
	return s.readRouteData("combined/", analyzedRouteID)
}

type routeDataRequestError struct{ cause error }

func (err *routeDataRequestError) Error() string { return "routing: OA route-data request failed" }
func (err *routeDataRequestError) Unwrap() error { return err.cause }
func (err *routeDataRequestError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

// Preserve the configured transport and timeout through a private client copy.
// Refuse redirects and add no login, fallback, retry, or response normalization.
func (s *OAService) readRouteData(resource, id string) (*RouteDataResponse, error) {
	if id == "" || id == "." || id == ".." {
		return nil, errors.New("routing: a route-data ID without dot segments is required")
	}
	if s.Client.APIKey == "" {
		return nil, errors.New("routing: an OA API key is required")
	}
	path := "/api/v1/route-data-proxy/" + resource + url.PathEscape(id)
	request, err := http.NewRequest(http.MethodGet, s.Client.BaseURL+path, nil)
	if err != nil {
		return nil, &routeDataRequestError{cause: err}
	}
	request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey)
	request.Header.Set("Accept", "application/json")
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &routeDataRequestError{cause: err}
	}
	defer response.Body.Close()
	result := &RouteDataResponse{StatusCode: response.StatusCode, Header: response.Header.Clone()}
	result.Body, err = io.ReadAll(response.Body)
	if err != nil {
		return result, &routeDataRequestError{cause: err}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return result, route4me.InvalidStatusCode
	}
	return result, nil
}
