package routing

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
)

type destinationCustomDataRequest struct {
	RouteID            string `http:"route_id"`
	RouteDestinationID *int64 `http:"route_destination_id"`
	fields             map[string]string
	wrapped            bool
}

func (request *destinationCustomDataRequest) MarshalJSON() ([]byte, error) {
	fields := request.fields
	if fields == nil {
		fields = map[string]string{}
	}
	if request.wrapped {
		return json.Marshal(struct {
			Fields map[string]string `json:"custom_fields"`
		}{Fields: fields})
	}
	return json.Marshal(fields)
}

// UpdateAddressCustomFields updates a route destination using the .NET/cURL
// request shape: PUT /api.v4/address.php with route_id and route_destination_id
// in the query and a JSON object containing the custom_fields dictionary.
// A nil or empty map sends {"custom_fields":{}}. This transmits an empty object;
// it does not promise that the service clears existing fields.
//
// The response is the raw address JSON object, retaining unknown fields,
// exact numbers and differing custom_fields_config representations. Use
// json.Unmarshal to decode selected fields. Existing UpdateAddress is unchanged.
// Redirects are returned as HTTP errors instead of replaying the update. The
// caller's HTTP client is not modified; its transport and timeout are retained.
func (s *Service) UpdateAddressCustomFields(routeID string, destinationID int64, fields map[string]string) (json.RawMessage, error) {
	return s.updateAddressCustomData(routeID, destinationID, fields, true)
}

// UpdateAddressCustomData uses the Node request shape for the same destination
// endpoint: the supplied string dictionary is the entire JSON body, with no
// custom_fields wrapper. A nil or empty map sends {}. Route and destination IDs
// are query parameters, even if the dictionary contains keys with those names.
// It makes one request and never probes or retries with the wrapped shape.
// The raw address response and empty-map semantics match UpdateAddressCustomFields.
func (s *Service) UpdateAddressCustomData(routeID string, destinationID int64, fields map[string]string) (json.RawMessage, error) {
	return s.updateAddressCustomData(routeID, destinationID, fields, false)
}

func (s *Service) updateAddressCustomData(routeID string, destinationID int64, fields map[string]string, wrapped bool) (json.RawMessage, error) {
	if routeID == "" {
		return nil, errors.New("routing: a route ID is required for destination custom data")
	}
	request := &destinationCustomDataRequest{RouteID: routeID, RouteDestinationID: &destinationID, fields: fields, wrapped: wrapped}
	client := *s.Client
	httpClient := *s.Client.Client
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	client.Client = &httpClient
	var response json.RawMessage
	if err := client.Do(http.MethodPut, addressEndpoint, request, &response); err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(response)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, errors.New("routing: expected a destination custom-data address object")
	}
	return response, nil
}
