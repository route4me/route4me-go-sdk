package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
)

// MoveAddressesToRouteJSON sends the current Python move-addresses variant:
// PUT /api.v4/route.php with route_id and api_key in the query and the caller's
// complete JSON object as the body. Typically the object contains addresses
// with route_destination_id, sequence_no and optionally is_depot. It is separate
// from MoveDestinationToRoute and the narrower SetDestinationSequence.
//
// The body must be a JSON object; {} is retained without inferring any mutation
// semantics. Its original bytes, property presence, exact numbers, order and
// additional fields are preserved on a private copy. The route ID is sent as
// supplied, including an empty string; it is not inserted into the body.
//
// Configure Client.BaseURL as https://api.route4me.com for the published host,
// or use a custom base URL. The configured transport and timeout are preserved.
// Redirects are refused, and no replayable body or follow-up lookup is provided.
// Successful 2xx responses are returned as complete bytes/status/headers without
// inferring an application acknowledgment or discarding future route fields.
// Read failures retain partial bytes and take precedence over HTTP errors.
func (s *Service) MoveAddressesToRouteJSON(routeID string, body json.RawMessage) (*RouteJSONResponse, error) {
	if !isJSONObject(body) {
		return nil, errors.New("routing: move addresses requires a JSON object")
	}
	payload := append([]byte(nil), body...)
	request, err := http.NewRequest(http.MethodPut, s.Client.BaseURL+routeEndpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, &routeJSONRequestError{cause: err}
	}
	request.GetBody = nil
	request.URL.RawQuery = "api_key=" + url.QueryEscape(s.Client.APIKey) + "&route_id=" + url.QueryEscape(routeID)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	return s.doRouteJSONRequest(request)
}
