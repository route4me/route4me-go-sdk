package routing

import (
	"encoding/json"
	"errors"
	"net/http"
)

// RouteCustomDataResult is the bare dictionary returned by route custom-data
// reads and updates. Values preserves strings, empty strings and null separately.
// Raw retains the complete JSON response without interpreting custom field names.
type RouteCustomDataResult struct {
	Values map[string]*string
	Raw    json.RawMessage
}

// UpdateRouteCustomData sends PUT /api/v5.0/routes/{route_id}/custom-data with
// the supplied string dictionary as the entire JSON body. It is distinct from
// the v4 destination custom-field methods and does not add a custom_data wrapper.
//
// The reference requires a 32-character hexadecimal route ID and a non-nil
// dictionary. An explicit empty dictionary sends {}; empty string values are
// retained. No clearing, replacement or deletion semantics are inferred.
//
// The configured v5 host, HTTP client and timeout are retained. Authentication
// uses the API-key query demonstrated by the published cURL request. Redirects
// are refused, and no readback or fallback request is made. The shared v5
// transport accepts successful HTTP statuses; a dictionary response is required.
func (s *V5Service) UpdateRouteCustomData(routeID string, customData map[string]string) (*RouteCustomDataResult, error) {
	if err := validateRouteCustomDataID(routeID); err != nil {
		return nil, err
	}
	if customData == nil {
		return nil, errors.New("routing: a non-nil route custom-data dictionary is required")
	}
	payload, err := json.Marshal(customData)
	if err != nil {
		return nil, &routeCustomDataError{cause: err}
	}
	body, err := s.v5JSONRequest(http.MethodPut, "/api/v5.0/routes/"+routeID+"/custom-data", nil, payload)
	if err != nil {
		return nil, &routeCustomDataError{cause: err}
	}
	return decodeRouteCustomData(body)
}

func validateRouteCustomDataID(routeID string) error {
	if len(routeID) != 32 {
		return errors.New("routing: route custom data requires a 32-character hexadecimal route ID")
	}
	for i := 0; i < len(routeID); i++ {
		c := routeID[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return errors.New("routing: route custom data requires a 32-character hexadecimal route ID")
		}
	}
	return nil
}

func decodeRouteCustomData(body []byte) (*RouteCustomDataResult, error) {
	var values map[string]*string
	if err := json.Unmarshal(body, &values); err != nil {
		return nil, &routeCustomDataError{cause: err}
	}
	if values == nil {
		return nil, errors.New("routing: expected a route custom-data dictionary")
	}
	return &RouteCustomDataResult{Values: values, Raw: body}, nil
}

type routeCustomDataError struct{ cause error }

func (err *routeCustomDataError) Error() string { return "routing: route custom-data request failed" }
func (err *routeCustomDataError) Unwrap() error { return err.cause }
func (err *routeCustomDataError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err.cause, &timeout) && timeout.Timeout()
}
