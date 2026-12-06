package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
)

// RouteCustomDataCollection retains the bulk endpoint's complete envelope.
// Data may be an object mapping route IDs to dictionaries, or an array of such
// objects. Keeping it raw preserves array order, repeated IDs, null dictionaries
// and exact values instead of merging entries. Nil means absent; JSON null is
// retained separately. Raw includes all other envelope fields.
type RouteCustomDataCollection struct {
	Data json.RawMessage `json:"data"`
	Raw  json.RawMessage `json:"-"`
}

// RouteCustomDataKeys retains the bare key-name array. Keys preserves order,
// duplicates, empty strings and null elements; Raw is the unchanged array JSON.
type RouteCustomDataKeys struct {
	Keys []*string
	Raw  json.RawMessage
}

// GetRouteCustomData reads the bare custom-data dictionary for a 32-character
// hexadecimal route ID using GET /api/v5.0/routes/{route_id}/custom-data. It uses
// the same validation and response representation as UpdateRouteCustomData.
// The configured v5 host, timeout and transport are retained. Authentication is
// the api_key query demonstrated by the published cURL reads. Redirects are
// refused, and no follow-up requests are inferred.
func (s *V5Service) GetRouteCustomData(routeID string) (*RouteCustomDataResult, error) {
	if err := validateRouteCustomDataID(routeID); err != nil {
		return nil, err
	}
	body, err := s.v5JSONRequest(http.MethodGet, "/api/v5.0/routes/"+routeID+"/custom-data", nil, nil)
	if err != nil {
		return nil, &routeCustomDataError{cause: err}
	}
	return decodeRouteCustomData(body)
}

// GetBulkRouteCustomData posts {"route_ids":[...]} to
// /api/v5.0/routes/custom-data/bulk. A nonempty slice is required. As in the
// reference bulk method, individual strings are left to API validation; they
// are not normalized, sorted or deduplicated. The caller's slice is unchanged.
// The response supports both the object and array data variants documented by
// the reference SDK. Client and HTTP behavior match GetRouteCustomData.
func (s *V5Service) GetBulkRouteCustomData(routeIDs []string) (*RouteCustomDataCollection, error) {
	if len(routeIDs) == 0 {
		return nil, errors.New("routing: at least one route ID is required for bulk custom data")
	}
	payload, err := json.Marshal(struct {
		RouteIDs []string `json:"route_ids"`
	}{RouteIDs: routeIDs})
	if err != nil {
		return nil, &routeCustomDataError{cause: err}
	}
	body, err := s.v5JSONRequest(http.MethodPost, "/api/v5.0/routes/custom-data/bulk", nil, payload)
	if err != nil {
		return nil, &routeCustomDataError{cause: err}
	}
	if !isJSONObject(body) {
		return nil, errors.New("routing: expected a bulk custom-data envelope object")
	}
	result := &RouteCustomDataCollection{}
	if err := json.Unmarshal(body, result); err != nil {
		return nil, &routeCustomDataError{cause: err}
	}
	data := bytes.TrimSpace(result.Data)
	if len(data) != 0 && data[0] != '{' && data[0] != '[' && !bytes.Equal(data, []byte("null")) {
		return nil, errors.New("routing: expected custom-data object or array")
	}
	result.Raw = body
	return result, nil
}

// GetRouteCustomDataKeys reads GET /api/v5.0/routes/custom-data/keys. It returns
// the bare array as supplied, without sorting or deduplicating keys. An empty
// array remains non-nil. A non-array top-level response is an error. Client and
// HTTP behavior match GetRouteCustomData; the GET request has no body.
func (s *V5Service) GetRouteCustomDataKeys() (*RouteCustomDataKeys, error) {
	body, err := s.v5JSONRequest(http.MethodGet, "/api/v5.0/routes/custom-data/keys", nil, nil)
	if err != nil {
		return nil, &routeCustomDataError{cause: err}
	}
	var keys []*string
	if err := json.Unmarshal(body, &keys); err != nil {
		return nil, &routeCustomDataError{cause: err}
	}
	if keys == nil {
		return nil, errors.New("routing: expected a route custom-data keys array")
	}
	return &RouteCustomDataKeys{Keys: keys, Raw: body}, nil
}
