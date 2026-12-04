package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/route4me/route4me-go-sdk"
)

// RouteGeometryResponse retains the complete response and private header copy.
type RouteGeometryResponse struct {
	Body       json.RawMessage
	StatusCode int
	Header     http.Header
}

// CompressedRouteAddress retains the compressed leg for a destination. The
// encoded path is opaque; no codec or coordinate interpretation is assumed.
type CompressedRouteAddress struct {
	ID         json.Number `json:"route_destination_id"`
	PathToNext *string     `json:"path_to_next"`
}

// CompressedRoutePath represents the string geometry returned with compression
// enabled. Nil path pointers preserve absent/null strings; Body retains every
// original field. This type does not change Route or its point-array fields.
type CompressedRoutePath struct {
	RouteGeometryResponse `json:"-"`
	ID                    string                   `json:"route_id"`
	Path                  *string                  `json:"path"`
	Addresses             []CompressedRouteAddress `json:"addresses"`
}

// RouteRecomputeResult contains the updated route and full server response.
type RouteRecomputeResult struct {
	RouteGeometryResponse
	Route *Route
}

// GetCompressedRoutePath sends the published bodyless GET with
// route_path_output=Points and compress_path_points=true. It is separate from
// POST examples that send a full route body. The configured host is preserved;
// select https://api.route4me.com to use the published v4 host. No decompression
// or follow-up request is performed.
func (s *Service) GetCompressedRoutePath(routeID string) (*CompressedRoutePath, error) {
	if routeID == "" {
		return nil, errors.New("routing: a route ID is required")
	}
	query := url.Values{"route_id": {routeID}, "route_path_output": {"Points"}, "compress_path_points": {"true"}}
	response, err := s.routeGeometryRequest(http.MethodGet, query, nil)
	if err != nil {
		return nil, err
	}
	var result *CompressedRoutePath
	if err := json.Unmarshal(response.Body, &result); err != nil {
		return nil, &routeGeometryError{err}
	}
	if result == nil {
		return nil, errors.New("routing: expected a compressed route object")
	}
	result.RouteGeometryResponse = *response
	return result, nil
}

// RecomputeRouteDirections sends one PUT with recompute_directions=1 and a
// parameters JSON object. The public cURL request supplies member_id inside
// parameters. The caller supplies that object; no member or route defaults are
// inferred. Raw JSON preserves exact IDs, explicit zero/false and additional
// route options; RouteParameters can also be marshaled with its usual omission
// behavior. The SDK does not send reoptimize, replay the update, follow a redirect
// or change the configured host/client. Select https://api.route4me.com for the
// published host. Existing GetRouteDirections remains a GET without this update.
func (s *Service) RecomputeRouteDirections(routeID string, parameters json.RawMessage) (*RouteRecomputeResult, error) {
	if routeID == "" || !isJSONObject(parameters) {
		return nil, errors.New("routing: a route ID and parameters JSON object are required")
	}
	input := struct {
		Parameters json.RawMessage `json:"parameters"`
	}{Parameters: parameters}
	response, err := s.routeGeometryRequest(http.MethodPut, url.Values{"route_id": {routeID}, "recompute_directions": {"1"}}, &input)
	if err != nil {
		return nil, err
	}
	result := &RouteRecomputeResult{RouteGeometryResponse: *response}
	if err := json.Unmarshal(response.Body, &result.Route); err != nil {
		return nil, &routeGeometryError{err}
	}
	if result.Route == nil {
		return nil, errors.New("routing: expected an updated route object")
	}
	return result, nil
}

// RouteGeometryHTTPError preserves an unexpected response without including its
// contents or the credential-bearing URL in the ordinary error text.
type RouteGeometryHTTPError struct {
	RouteGeometryResponse
}

func (err *RouteGeometryHTTPError) Error() string {
	return fmt.Sprintf("routing: route geometry HTTP status %d", err.StatusCode)
}
func (err *RouteGeometryHTTPError) Unwrap() error { return route4me.InvalidStatusCode }

type routeGeometryError struct{ cause error }

func (err *routeGeometryError) Error() string { return "routing: route geometry request failed" }
func (err *routeGeometryError) Unwrap() error { return err.cause }
func (err *routeGeometryError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

func (s *Service) routeGeometryRequest(method string, query url.Values, input interface{}) (*RouteGeometryResponse, error) {
	var body io.Reader
	var length int
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return nil, &routeGeometryError{err}
		}
		body, length = io.NopCloser(bytes.NewReader(data)), len(data)
	}
	request, err := http.NewRequest(method, s.Client.BaseURL+routeEndpoint, body)
	if err != nil {
		return nil, &routeGeometryError{err}
	}
	query.Set("api_key", s.Client.APIKey)
	request.URL.RawQuery = query.Encode()
	request.Header.Set("Accept", "application/json")
	if input != nil {
		request.Header.Set("Content-Type", "application/json")
		request.ContentLength = int64(length)
	}
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &routeGeometryError{err}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, &routeGeometryError{err}
	}
	result := &RouteGeometryResponse{Body: data, StatusCode: response.StatusCode, Header: response.Header.Clone()}
	if response.StatusCode != http.StatusOK {
		return nil, &RouteGeometryHTTPError{RouteGeometryResponse: *result}
	}
	return result, nil
}
