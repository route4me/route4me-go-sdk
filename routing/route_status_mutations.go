package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
)

// RouteStatusUpdateOptions selects the optional device_id query parameter.
// Nil omits it; a non-nil pointer preserves even an empty string.
type RouteStatusUpdateOptions struct {
	DeviceID *string
}

// Update posts the supplied JSON object to /api/v5.0/route-status/{routeId}.
// The published fields include status, lat, lng and event_timestamp, with
// optional reason and reason_code. The caller controls field presence and
// values; no current timestamp, status value or other default is inserted.
// Raw JSON preserves exact coordinate and timestamp numbers. Parameters are
// copied before transport; options select query values independently of them.
func (s *RouteStatusService) Update(routeID string, params json.RawMessage, options *RouteStatusUpdateOptions) (*RouteStatus, error) {
	path, err := routeStatusPath(routeID)
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(params)
	if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(params) {
		return nil, errors.New("routing: route status parameters must be a JSON object")
	}
	query := "api_key=" + url.QueryEscape(s.Client.APIKey)
	if options != nil && options.DeviceID != nil {
		query += "&device_id=" + url.QueryEscape(*options.DeviceID)
	}
	body, err := s.mutateRouteStatus(http.MethodPost, path, query, append([]byte(nil), params...))
	if err != nil {
		return nil, err
	}
	return decodeMutatedRouteStatus(body)
}

// Rollback requests the published GET /api/v5.0/route-status/{routeId}/rollback
// mutation and returns the resulting route status. The GET has no request body.
// The route ID is escaped as one path segment; no id-less rollback is attempted.
func (s *RouteStatusService) Rollback(routeID string) (*RouteStatus, error) {
	path, err := routeStatusPath(routeID)
	if err != nil {
		return nil, err
	}
	body, err := s.mutateRouteStatus(http.MethodGet, path+"/rollback", "api_key="+url.QueryEscape(s.Client.APIKey), nil)
	if err != nil {
		return nil, err
	}
	return decodeMutatedRouteStatus(body)
}

// SetPlanned posts route_ids to /api/v5.0/route-status/planned and returns the
// response's data array in server order. A non-empty list is required, matching
// the current Python reference. ID order and duplicates are sent unchanged.
// Missing or null data returns nil; an empty response array remains non-nil.
func (s *RouteStatusService) SetPlanned(routeIDs []string) ([]RouteStatus, error) {
	if len(routeIDs) == 0 {
		return nil, errors.New("routing: at least one route ID is required for planned status")
	}
	payload, err := json.Marshal(struct {
		RouteIDs []string `json:"route_ids"`
	}{RouteIDs: routeIDs})
	if err != nil {
		return nil, err
	}
	body, err := s.mutateRouteStatus(http.MethodPost, routeStatusEndpoint+"/planned", "api_key="+url.QueryEscape(s.Client.APIKey), payload)
	if err != nil {
		return nil, err
	}
	var result *struct {
		Data []RouteStatus `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, &routeStatusMutationError{cause: err}
	}
	if result == nil {
		return nil, errors.New("routing: expected a planned route status object")
	}
	return result.Data, nil
}

type routeStatusMutationError struct{ cause error }

func (err *routeStatusMutationError) Error() string { return "routing: route status mutation failed" }
func (err *routeStatusMutationError) Unwrap() error { return err.cause }
func (err *routeStatusMutationError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}

func decodeMutatedRouteStatus(body []byte) (*RouteStatus, error) {
	var result *RouteStatus
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, &routeStatusMutationError{cause: err}
	}
	if result == nil {
		return nil, errors.New("routing: expected a route status object")
	}
	return result, nil
}

// Mutations use the configured transport and timeout through a private client
// copy. Redirects are errors; the SDK does not retry, probe another path or
// poll a status endpoint. Existing reads and SetStopStatus keep their behavior.
func (s *RouteStatusService) mutateRouteStatus(method, path, query string, payload []byte) ([]byte, error) {
	var input io.Reader
	if payload != nil {
		input = bytes.NewReader(payload)
	}
	request, err := http.NewRequest(method, s.Client.BaseURL+path, input)
	if err != nil {
		return nil, &routeStatusMutationError{cause: err}
	}
	request.URL.RawQuery = query
	request.Header.Set("Accept", "application/json")
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	client := *s.Client.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, &routeStatusMutationError{cause: err}
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, &routeStatusMutationError{cause: err}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, &RouteStatusHTTPError{StatusCode: response.StatusCode, Body: body}
	}
	return body, nil
}
